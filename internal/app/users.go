package app

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// User is an account of this program's own login. Its diary is everything stored under its name.
type User struct {
	Name    string `json:"name"`
	Admin   bool   `json:"admin"`
	Config  bool   `json:"config"` // named in the configuration, which also holds its password
	Locked  bool   `json:"locked"` // has no password and cannot sign in
	Created string `json:"created"`
}

// refusal is an answer the interface has words for.
type refusal struct {
	status int
	Code   string `json:"code"`
}

func (r refusal) Error() string { return r.Code }

const maxPasswordLen = 200 // hashing a novel on every attempt would be an invitation

var (
	// passwordWork is the number of rounds of PBKDF2-HMAC-SHA256 for new hashes, the number OWASP asks for.
	passwordWork = 600_000
	userName     = regexp.MustCompile(`^[a-z0-9][a-z0-9._@-]{0,63}$`)
)

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordWork, 32)
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", passwordWork, encode(salt), encode(key)), err
}

// passwordMatches uses the number of rounds the hash was made with, so that number can grow later.
func passwordMatches(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	rounds, err := strconv.Atoi(parts[1])
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[2])
	want, wantErr := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || saltErr != nil || wantErr != nil || rounds < 1 || rounds > 10_000_000 || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, rounds, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// nobody is checked when a name is unknown, so that the answer takes as long as for a wrong password.
var nobody = sync.OnceValue(func() string {
	hash, _ := hashPassword(rand.Text())
	return hash
})

func validPassword(password string) bool {
	length := utf8.RuneCountInString(password)
	return length >= minPasswordLen && length <= maxPasswordLen
}

// user also returns the password hash, which never leaves the server.
func (s *Store) user(name string) (hash string, user User, found bool, err error) {
	var admin, config int
	err = s.queryRow("SELECT name, password_hash, admin, config, created FROM users WHERE name = ?", name).
		Scan(&user.Name, &hash, &admin, &config, &user.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return "", user, false, nil
	}
	user.Admin, user.Config, user.Locked = admin != 0, config != 0, hash == ""
	return hash, user, err == nil, err
}

func (s *Store) Users() ([]User, error) {
	rows, err := s.query("SELECT name, password_hash, admin, config, created FROM users ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []User{}
	for rows.Next() {
		var user User
		var hash string
		var admin, config int
		if err := rows.Scan(&user.Name, &hash, &admin, &config, &user.Created); err != nil {
			return nil, err
		}
		user.Locked, user.Admin, user.Config = hash == "", admin != 0, config != 0
		list = append(list, user)
	}
	return list, rows.Err()
}

func (s *Store) AddUser(name, hash string, admin bool) error {
	_, err := s.exec("INSERT INTO users (name, password_hash, admin, config, created) VALUES (?, ?, ?, 0, ?)", name, hash, flag(admin), timestamp())
	return err
}

func flag(on bool) int {
	if on {
		return 1
	}
	return 0
}

// SetPassword signs the account out everywhere, a stolen session must not outlive the password.
func (s *Store) SetPassword(name, hash string) error {
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(s.sql("UPDATE users SET password_hash = ? WHERE name = ?"), hash, name); err != nil {
			return err
		}
		_, err := tx.Exec(s.sql("DELETE FROM sessions WHERE owner = ?"), name)
		return err
	})
}

func (s *Store) SetAdmin(name string, admin bool) error {
	_, err := s.exec("UPDATE users SET admin = ? WHERE name = ?", flag(admin), name)
	return err
}

// DeleteUser removes the account and its whole diary. Otherwise the next person with that name would inherit it.
func (s *Store) DeleteUser(name string) error {
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(s.sql("DELETE FROM users WHERE name = ?"), name); err != nil {
			return err
		}
		for _, table := range ownerTables {
			if _, err := tx.Exec(s.sql("DELETE FROM "+table+" WHERE owner = ?"), name); err != nil {
				return err
			}
		}
		return s.forgetUsageOf(tx, name)
	})
}

// ownerTables are all places where a diary is stored under its owner's name.
var ownerTables = []string{"sessions", "entries", "goals", "workout_sets", "workouts", "preferences", "measurements", "avatars", "access_keys"}

// RenameUser refuses a name under which anything is stored already, with or without an account: a login proxy may have
// left a diary there, and it must not fall to whoever picks that name.
func (s *Store) RenameUser(from, to string) error {
	return s.inTx(func(tx *sql.Tx) error {
		for _, table := range append([]string{"users"}, ownerTables...) {
			column := "owner"
			if table == "users" {
				column = "name"
			}
			var taken int
			if err := tx.QueryRow(s.sql("SELECT COUNT(*) FROM "+table+" WHERE "+column+" = ?"), to).Scan(&taken); err != nil {
				return err
			}
			if taken > 0 {
				return refusal{http.StatusConflict, "user_exists"}
			}
		}
		if _, err := tx.Exec(s.sql("UPDATE users SET name = ? WHERE name = ?"), to, from); err != nil {
			return err
		}
		for _, table := range append([]string{"ai_usage"}, ownerTables...) { // the numbers of the model follow, though they are no diary
			if _, err := tx.Exec(s.sql("UPDATE "+table+" SET owner = ? WHERE owner = ?"), to, from); err != nil {
				return err
			}
		}
		return nil
	})
}

// SyncConfigUser makes the account of the configuration exist as an admin with the password of the configuration.
// Whoever the configuration named before keeps the diary, but can no longer sign in until an admin sets a password.
func (s *Store) SyncConfigUser(name, password string) error {
	hash, _, found, err := s.user(name)
	if err != nil {
		return err
	}
	changed := !found || !passwordMatches(hash, password)
	if changed {
		if hash, err = hashPassword(password); err != nil {
			return err
		}
	}
	return s.inTx(func(tx *sql.Tx) error {
		statements := [][]any{
			{"DELETE FROM sessions WHERE owner IN (SELECT name FROM users WHERE config = 1 AND name <> ?)", name},
			{"UPDATE users SET config = 0, admin = 0, password_hash = '' WHERE config = 1 AND name <> ?", name},
			{"UPDATE users SET password_hash = ?, admin = 1, config = 1 WHERE name = ?", hash, name},
		}
		if !found {
			statements[2] = []any{"INSERT INTO users (name, password_hash, admin, config, created) VALUES (?, ?, 1, 1, ?)", name, hash, timestamp()}
		} else if changed {
			statements = append(statements, []any{"DELETE FROM sessions WHERE owner = ?", name})
		}
		for _, statement := range statements {
			if _, err := tx.Exec(s.sql(statement[0].(string)), statement[1:]...); err != nil {
				return err
			}
		}
		return nil
	})
}

// admins lets only admins through.
func (a *App) admins(next endpoint) endpoint {
	return func(owner string, r *http.Request) (int, any, error) {
		_, user, _, err := a.store.user(owner)
		if err != nil {
			return 0, nil, err
		}
		if !user.Admin {
			return 0, nil, refusal{http.StatusForbidden, "forbidden"}
		}
		return next(owner, r)
	}
}

func (a *App) getUsers(string, *http.Request) (int, any, error) {
	users, err := a.store.Users()
	return http.StatusOK, users, err
}

func (a *App) postUser(_ string, r *http.Request) (int, any, error) {
	var given struct {
		Name     string `json:"name"`
		Password string `json:"password"`
		Admin    bool   `json:"admin"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	name := strings.ToLower(strings.TrimSpace(given.Name))
	switch _, _, taken, err := a.store.user(name); {
	case err != nil:
		return 0, nil, err
	case !userName.MatchString(name):
		return 0, nil, refusal{http.StatusBadRequest, "name_invalid"}
	case taken:
		return 0, nil, refusal{http.StatusConflict, "user_exists"}
	case !validPassword(given.Password):
		return 0, nil, refusal{http.StatusBadRequest, "password_invalid"}
	}
	hash, err := hashPassword(given.Password)
	if err != nil {
		return 0, nil, err
	}
	if err := a.store.AddUser(name, hash, given.Admin); err != nil {
		return 0, nil, err
	}
	_, user, _, err := a.store.user(name)
	return http.StatusCreated, user, err
}

// other finds the account an admin wants to change. Neither the own one nor the one of the configuration can be.
func (a *App) other(owner string, r *http.Request) (User, error) {
	_, user, found, err := a.store.user(strings.ToLower(r.PathValue("name")))
	switch {
	case err != nil:
		return user, err
	case !found:
		return user, ErrNotFound
	case user.Config:
		return user, refusal{http.StatusBadRequest, "user_config"}
	case user.Name == owner:
		return user, refusal{http.StatusBadRequest, "user_self"}
	}
	return user, nil
}

func (a *App) putUser(owner string, r *http.Request) (int, any, error) {
	var given struct {
		Password *string `json:"password"`
		Admin    *bool   `json:"admin"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	user, err := a.other(owner, r)
	if err != nil {
		return 0, nil, err
	}
	if given.Password != nil {
		if !validPassword(*given.Password) {
			return 0, nil, refusal{http.StatusBadRequest, "password_invalid"}
		}
		hash, err := hashPassword(*given.Password)
		if err != nil {
			return 0, nil, err
		}
		if err := a.store.SetPassword(user.Name, hash); err != nil {
			return 0, nil, err
		}
	}
	if given.Admin != nil {
		if err := a.store.SetAdmin(user.Name, *given.Admin); err != nil {
			return 0, nil, err
		}
	}
	return http.StatusNoContent, nil, nil
}

func (a *App) deleteUser(owner string, r *http.Request) (int, any, error) {
	user, err := a.other(owner, r)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.DeleteUser(user.Name)
}

// confirm lets somebody change the own account after giving the current password. The account of the configuration is
// changed there. The password could be guessed here just as well as at the login, so the same brake applies.
func (a *App) confirm(owner, current string) error {
	hash, user, _, err := a.store.user(owner)
	switch {
	case err != nil:
		return err
	case user.Config:
		return refusal{http.StatusBadRequest, "user_config"}
	}
	return a.knows(hash, current)
}

// knows checks the current password against its hash, slowly and one at a time like a login.
func (a *App) knows(hash, current string) error {
	if !a.loginBusy.TryLock() {
		return refusal{http.StatusTooManyRequests, "login_busy"}
	}
	defer a.loginBusy.Unlock()
	if !passwordMatches(hash, current) {
		time.Sleep(loginDelay)
		return refusal{http.StatusBadRequest, "password_wrong"}
	}
	return nil
}

// changePassword keeps the browser that asked signed in and signs out every other one.
func (a *App) changePassword(w http.ResponseWriter, r *http.Request) {
	a.handle(func(owner string, r *http.Request) (int, any, error) {
		var given struct {
			Current string `json:"current"`
			New     string `json:"new"`
		}
		if err := readJSON(r, &given); err != nil {
			return 0, nil, err
		}
		if err := a.confirm(owner, given.Current); err != nil {
			return 0, nil, err
		}
		if !validPassword(given.New) {
			return 0, nil, refusal{http.StatusBadRequest, "password_invalid"}
		}
		hash, err := hashPassword(given.New)
		if err != nil {
			return 0, nil, err
		}
		if err := a.store.SetPassword(owner, hash); err != nil {
			return 0, nil, err
		}
		return http.StatusNoContent, nil, a.signIn(w, r, owner)
	})(w, r)
}

// putAccount gives the own account a new name. Diary and sessions come along.
func (a *App) putAccount(owner string, r *http.Request) (int, any, error) {
	var given struct {
		Current string `json:"current"`
		Name    string `json:"name"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	if err := a.confirm(owner, given.Current); err != nil {
		return 0, nil, err
	}
	name := strings.ToLower(strings.TrimSpace(given.Name))
	if !userName.MatchString(name) {
		return 0, nil, refusal{http.StatusBadRequest, "name_invalid"}
	}
	if name == owner {
		return http.StatusNoContent, nil, nil
	}
	return http.StatusNoContent, nil, a.store.RenameUser(owner, name)
}

func (a *App) deleteAccount(owner string, r *http.Request) (int, any, error) {
	var given struct {
		Current string `json:"current"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	if err := a.confirm(owner, given.Current); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.DeleteUser(owner)
}

// deleteOtherSessions signs the account out everywhere but in the browser that asks.
func (a *App) deleteOtherSessions(owner string, r *http.Request) (int, any, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return 0, nil, err
	}
	_, err = a.store.exec("DELETE FROM sessions WHERE owner = ? AND id <> ?", owner, sessionID(cookie.Value))
	return http.StatusNoContent, nil, err
}

// Export is everything one person has entered, in the shape the API uses elsewhere.
type Export struct {
	Format   int       `json:"format"` // see exportFormat; files from before it was counted have none
	Exported string    `json:"exported"`
	User     string    `json:"user"`
	Entries  []Entry   `json:"entries"`
	Goals    []Goal    `json:"goals"`
	Workouts []Workout `json:"workouts"`
	Language string    `json:"language,omitempty"`

	Height       *float64      `json:"height,omitempty"` // centimetres
	Measurements []Measurement `json:"measurements"`
	Picture      string        `json:"picture,omitempty"` // the profile picture as a data URL
	Born         *int          `json:"born,omitempty"`
	Sex          string        `json:"sex,omitempty"`
	Activity     string        `json:"activity,omitempty"`
}

const forever = "9999-12-31"

func (a *App) getExport(owner string, _ *http.Request) (int, any, error) {
	export := Export{Format: exportFormat, Exported: timestamp(), User: owner}
	var err error
	if export.Entries, err = a.store.entries("SELECT "+entryColumns+" FROM entries WHERE owner = ? ORDER BY day, time, id", owner); err != nil {
		return 0, nil, err
	}
	if export.Goals, err = a.store.GoalsUntil(owner, forever); err != nil {
		return 0, nil, err
	}
	if export.Workouts, err = a.store.WorkoutsBetween(owner, "", forever); err != nil {
		return 0, nil, err
	}
	if export.Measurements, err = a.store.MeasurementsBetween(owner, "", "", forever); err != nil {
		return 0, nil, err
	}
	if export.Picture, err = a.store.pictureForExport(owner); err != nil {
		return 0, nil, err
	}
	set, err := a.store.Preferences(owner)
	export.Language, export.Height, export.Born, export.Sex, export.Activity = set.Language, set.Height, set.Born, set.Sex, set.Activity
	return http.StatusOK, export, err
}

// download makes the browser save the answer instead of showing it.
func download(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="fit-for-duty-%s.json"`, time.Now().Format(dayLayout)))
		next(w, r)
	}
}

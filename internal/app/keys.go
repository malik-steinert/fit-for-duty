package app

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Access keys let another program reach the diary of one person: Home Assistant, a script, an agent. A key is
// sent as "Authorization: Bearer ffd_…". It reads the diary, the export included, and changes it if it was made
// so. It changes nothing else: no account, no password, no settings, no other key. The database keeps a hash, the
// key itself is shown once.

const (
	keyPrefix  = "ffd_"
	maxKeys    = 20 // per person
	maxKeyName = 60 // characters
)

// keyRoutes is all a key may ask for. true marks what changes the diary and needs a key that may write. A route
// that is not listed is closed to keys, so a new route is closed until somebody opens it here.
var keyRoutes = map[string]bool{
	"GET /api/session":      false,
	"GET /api/days/{day}":   false,
	"GET /api/history":      false,
	"GET /api/suggestions":  false,
	"GET /api/exercises":    false,
	"GET /api/workouts":     false,
	"GET /api/training":     false,
	"GET /api/progress":     false,
	"GET /api/measurements": false,
	"GET /api/export":       false,

	"POST /api/entries":             true,
	"PUT /api/entries/{id}":         true,
	"DELETE /api/entries/{id}":      true,
	"POST /api/workouts":            true,
	"PUT /api/workouts/{id}":        true,
	"POST /api/workouts/{id}/join":  true,
	"POST /api/workouts/{id}/sets":  true,
	"DELETE /api/workouts/{id}":     true,
	"POST /api/measurements":        true,
	"PUT /api/measurements/{id}":    true,
	"DELETE /api/measurements/{id}": true,
	"PUT /api/goals/{day}":          true,
}

// AccessKey is what is known about a key. Token is filled once, in the answer that makes it.
type AccessKey struct {
	ID      int64  `json:"id"`
	Owner   string `json:"-"`
	Name    string `json:"name"`
	Write   bool   `json:"write"`
	Created string `json:"created"`
	Used    string `json:"used"` // the last day it was used, empty before the first time
	Token   string `json:"token,omitempty"`
}

// sentKey returns the key a request carries. Any other kind of Authorization is none: a proxy in front may use it.
func sentKey(r *http.Request) (token string, sent bool) {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(token, keyPrefix) {
		return "", false
	}
	return token, true
}

// keyOf returns the key a request was sent with, nil for a request without one, and a refusal for a key that is
// unknown or belongs to an account that cannot sign in.
func (a *App) keyOf(r *http.Request) (*AccessKey, error) {
	token, sent := sentKey(r)
	if !sent {
		return nil, nil
	}
	invalid := refusal{http.StatusUnauthorized, "key_invalid"}
	key, err := a.store.keyByHash(sessionID(token))
	switch {
	case err != nil:
		return nil, err
	case key == nil:
		return nil, invalid
	case a.auth.User == "":
		return key, nil
	}
	// With the own login a diary belongs to an account, and the key is worth what the account is.
	if _, user, found, err := a.store.user(key.Owner); err != nil {
		return nil, err
	} else if !found || user.Locked {
		return nil, invalid
	}
	return key, nil
}

// who names the person a request comes from: by its key if it carries one, else by the way people sign in. A key
// is never topped up by a session that comes with it.
func (a *App) who(r *http.Request) (owner string, err error) {
	key, err := a.keyOf(r)
	if err != nil || key == nil {
		if err != nil {
			return "", err
		}
		return a.owner(r)
	}
	return key.Owner, a.mayAsk(key, r)
}

// mayAsk says whether the key may ask for what the request asks, and notes the day.
func (a *App) mayAsk(key *AccessKey, r *http.Request) error {
	writes, open := keyRoutes[r.Pattern]
	switch {
	case !open:
		return refusal{http.StatusForbidden, "key_forbidden"}
	case writes && !key.Write:
		return refusal{http.StatusForbidden, "key_read_only"}
	}
	if today := time.Now().Format(dayLayout); key.Used != today { // once a day, not with every request
		if _, err := a.store.exec("UPDATE access_keys SET used = ? WHERE id = ?", today, key.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) keyByHash(hash string) (*AccessKey, error) {
	key, write := AccessKey{}, 0
	err := s.queryRow("SELECT id, owner, name, may_write, created, used FROM access_keys WHERE token_hash = ?", hash).
		Scan(&key.ID, &key.Owner, &key.Name, &write, &key.Created, &key.Used)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	key.Write = write != 0
	return &key, err
}

// Keys lists the keys of one person, oldest first.
func (s *Store) Keys(owner string) ([]AccessKey, error) {
	rows, err := s.query("SELECT id, name, may_write, created, used FROM access_keys WHERE owner = ? ORDER BY id", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []AccessKey{}
	for rows.Next() {
		key, write := AccessKey{}, 0
		if err := rows.Scan(&key.ID, &key.Name, &write, &key.Created, &key.Used); err != nil {
			return nil, err
		}
		key.Write = write != 0
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (a *App) getKeys(owner string, _ *http.Request) (int, any, error) {
	keys, err := a.store.Keys(owner)
	return http.StatusOK, keys, err
}

// postKey makes a key and answers with it, the only time it is ever shown. With the own login it asks for the
// password: a key outlasts a session, so a session somebody else got hold of must not be able to make one.
func (a *App) postKey(owner string, r *http.Request) (int, any, error) {
	var given struct {
		Name    string `json:"name"`
		Write   bool   `json:"write"`
		Current string `json:"current"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	if a.auth.User != "" {
		hash, _, _, err := a.store.user(owner)
		if err != nil {
			return 0, nil, err
		}
		if err := a.knows(hash, given.Current); err != nil {
			return 0, nil, err
		}
	}
	key := AccessKey{Name: strings.Join(strings.Fields(given.Name), " "), Write: given.Write, Created: timestamp(), Token: keyPrefix + rand.Text()}
	if key.Name == "" || utf8.RuneCountInString(key.Name) > maxKeyName || !printable(given.Name) {
		return 0, nil, refusal{http.StatusBadRequest, "key_name_invalid"}
	}
	err := a.store.inTx(func(tx *sql.Tx) error {
		var held int
		if err := tx.QueryRow(a.store.sql("SELECT COUNT(*) FROM access_keys WHERE owner = ?"), owner).Scan(&held); err != nil {
			return err
		}
		if held >= maxKeys {
			return refusal{http.StatusConflict, "keys_full"}
		}
		var err error
		key.ID, err = a.store.insertInto(tx, "INSERT INTO access_keys (owner, name, token_hash, may_write, created, used) VALUES (?, ?, ?, ?, ?, '')",
			owner, key.Name, sessionID(key.Token), flag(key.Write), key.Created)
		return err
	})
	return http.StatusCreated, key, err
}

func (a *App) deleteKey(owner string, r *http.Request) (int, any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, nil, ErrNotFound
	}
	result, err := a.store.exec("DELETE FROM access_keys WHERE id = ? AND owner = ?", id, owner)
	if err != nil {
		return 0, nil, err
	}
	if gone, err := result.RowsAffected(); err != nil {
		return 0, nil, err
	} else if gone == 0 {
		return 0, nil, ErrNotFound
	}
	return http.StatusNoContent, nil, nil
}

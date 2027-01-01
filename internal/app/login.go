package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	sessionCookie  = "ffd_session"
	sessionLength  = 30 * 24 * time.Hour
	minPasswordLen = 10
)

// loginDelay follows every wrong password. Only one attempt runs at a time, so guessing is limited to one per second in total.
var loginDelay = time.Second

// Auth knows three ways to sign in. authFromEnv makes sure that exactly one is active.
type Auth struct {
	TrustedProxies []netip.Prefix // they did the login and send Remote-User
	User, Password string         // the first admin of this program's own login, further accounts live in the database
	DevUser        string         // preview, everyone is this person
}

func authFromEnv(proxies, user, password, devUser string) (Auth, error) {
	auth := Auth{User: strings.ToLower(strings.TrimSpace(user)), Password: password, DevUser: devUser}
	for _, field := range strings.FieldsFunc(proxies, func(r rune) bool { return r == ',' || r == ' ' }) {
		prefix, err := netip.ParsePrefix(field)
		if err != nil {
			return auth, fmt.Errorf("FFD_TRUSTED_PROXIES: %w", err)
		}
		auth.TrustedProxies = append(auth.TrustedProxies, prefix)
	}
	if (auth.User == "") != (password == "") {
		return auth, errors.New("FFD_USER and FFD_PASSWORD belong together")
	}
	if password != "" && utf8.RuneCountInString(password) < minPasswordLen {
		return auth, fmt.Errorf("FFD_PASSWORD needs at least %d characters", minPasswordLen)
	}
	ways := 0
	for _, active := range []bool{auth.User != "", len(auth.TrustedProxies) > 0, devUser != ""} {
		if active {
			ways++
		}
	}
	if ways != 1 {
		return auth, errors.New("set exactly one: FFD_USER with FFD_PASSWORD (own login), " +
			"FFD_TRUSTED_PROXIES (behind a login proxy) or FFD_DEV_USER (preview without login)")
	}
	if devUser != "" {
		log.Printf("WARNING: no login, everyone is %q", devUser)
	}
	return auth, nil
}

// prepare brings the database in line with the configuration.
func (a Auth) prepare(store *Store) error {
	if a.User == "" {
		return nil
	}
	return store.SyncConfigUser(a.User, a.Password)
}

// owner returns an empty name for somebody who is not signed in.
func (a *App) owner(r *http.Request) (string, error) {
	if a.auth.DevUser != "" {
		return a.auth.DevUser, nil
	}
	if a.auth.User != "" {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			return "", nil
		}
		return a.store.SessionOwner(sessionID(cookie.Value), time.Now())
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "", nil
	}
	for _, prefix := range a.auth.TrustedProxies {
		if prefix.Contains(peer.Addr().Unmap()) {
			return strings.ToLower(strings.TrimSpace(r.Header.Get("Remote-User"))), nil
		}
	}
	return "", nil
}

// sessionID is what the database stores, so that a copy of it does not hold a single usable cookie.
func sessionID(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var given struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := readJSON(r, &given); err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !a.loginBusy.TryLock() {
		reply(w, http.StatusTooManyRequests, map[string]string{"code": "login_busy"})
		return
	}
	defer a.loginBusy.Unlock()
	hash, user, found, err := a.store.user(strings.ToLower(strings.TrimSpace(given.User)))
	if err == nil {
		if !found || user.Locked {
			hash = nobody()
		}
		if !passwordMatches(hash, given.Password) || !found || user.Locked {
			log.Printf("failed login from %s", r.RemoteAddr)
			time.Sleep(loginDelay)
			reply(w, http.StatusUnauthorized, map[string]string{"code": "login_failed"})
			return
		}
		err = a.signIn(w, r, user.Name)
	}
	if err != nil {
		log.Printf("login: %v", err)
		reply(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// signIn starts a session and hands its cookie to the browser.
func (a *App) signIn(w http.ResponseWriter, r *http.Request, owner string) error {
	token, now := rand.Text(), time.Now()
	if err := a.store.AddSession(sessionID(token), owner, now, now.Add(sessionLength)); err != nil {
		return err
	}
	setSession(w, r, token, int(sessionLength/time.Second))
	return nil
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := a.store.DeleteSession(sessionID(cookie.Value)); err != nil {
			log.Printf("logout: %v", err)
			reply(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			return
		}
	}
	setSession(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func setSession(w http.ResponseWriter, r *http.Request, token string, seconds int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", MaxAge: seconds, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
}

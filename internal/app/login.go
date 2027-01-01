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
)

const (
	sessionCookie  = "ffd_session"
	sessionLength  = 30 * 24 * time.Hour
	minPasswordLen = 10
)

// loginDelay follows every wrong password. Only one attempt runs at a time, so guessing is limited to one per second in total.
var loginDelay = time.Second

// Auth says how people sign in. Without any setting it is the program's own login: accounts live in the database, and
// the first one is created in the browser, see setup. Either of the other two ways takes its place.
type Auth struct {
	TrustedProxies []netip.Prefix // they did the login and send Remote-User
	DevUser        string         // preview, everyone is this person
}

// own says whether the program's own login is in charge.
func (a Auth) own() bool { return len(a.TrustedProxies) == 0 && a.DevUser == "" }

func authFromEnv(proxies, devUser string) (Auth, error) {
	auth := Auth{DevUser: devUser}
	for _, field := range strings.FieldsFunc(proxies, func(r rune) bool { return r == ',' || r == ' ' }) {
		prefix, err := netip.ParsePrefix(field)
		if err != nil {
			return auth, fmt.Errorf("FFD_TRUSTED_PROXIES: %w", err)
		}
		auth.TrustedProxies = append(auth.TrustedProxies, prefix)
	}
	if len(auth.TrustedProxies) > 0 && devUser != "" {
		return auth, errors.New("set at most one: FFD_TRUSTED_PROXIES (behind a login proxy) or FFD_DEV_USER (preview without login)")
	}
	if devUser != "" {
		log.Printf("WARNING: no login, everyone is %q", devUser)
	}
	return auth, nil
}

// owner returns an empty name for somebody who is not signed in.
func (a *App) owner(r *http.Request) (string, error) {
	if a.auth.DevUser != "" {
		return a.auth.DevUser, nil
	}
	if a.auth.own() {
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

// setup creates the first account, an admin, and signs it in. Nobody can be asked for a password before there is an
// account, so this is open to whoever gets here first, and it answers only as long as there is no account at all.
func (a *App) setup(w http.ResponseWriter, r *http.Request) {
	var given struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := readJSON(r, &given); err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.loginBusy.Lock() // one at a time: of two who arrive together only one finds the place empty
	defer a.loginBusy.Unlock()
	name := strings.ToLower(strings.TrimSpace(given.User))
	err := func() error {
		switch empty, err := a.store.noAccounts(); {
		case err != nil:
			return err
		case !empty:
			return refusal{http.StatusConflict, "setup_done"}
		case !userName.MatchString(name):
			return refusal{http.StatusBadRequest, "name_invalid"}
		case !validPassword(given.Password):
			return refusal{http.StatusBadRequest, "password_invalid"}
		}
		hash, err := hashPassword(given.Password)
		if err != nil {
			return err
		}
		if err := a.store.AddUser(name, hash, true); err != nil {
			return err
		}
		return a.signIn(w, r, name)
	}()
	var refused refusal
	switch {
	case errors.As(err, &refused):
		reply(w, refused.status, refused)
	case err != nil:
		log.Printf("setup: %v", err)
		reply(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
	default:
		w.WriteHeader(http.StatusNoContent)
	}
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

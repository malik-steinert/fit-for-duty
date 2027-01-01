package app

import (
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

const secret = "correct horse battery"

// withAdmin puts a first admin into the store, as the setup in the browser leaves one. Served with Auth{}, that is the
// program's own login. A store that has the account already is left as it is.
func withAdmin(t *testing.T, store *Store, user, password string) *Store {
	t.Helper()
	name := strings.ToLower(strings.TrimSpace(user))
	if _, _, found, err := store.user(name); err != nil {
		t.Fatal(err)
	} else if found {
		return store
	}
	hash, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddUser(name, hash, true); err != nil {
		t.Fatal(err)
	}
	return store
}

// browser keeps cookies and never sends an identity header by itself.
type browser struct {
	client
	http *http.Client
}

func newBrowser(c client) browser {
	jar, _ := cookiejar.New(nil)
	return browser{c, &http.Client{Jar: jar}}
}

func (b browser) send(method, path, body string, header ...string) *http.Response {
	b.t.Helper()
	request, _ := http.NewRequest(method, b.base+path, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	response, err := b.http.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	response.Body.Close()
	return response
}

func (b browser) want(status int, method, path, body string, header ...string) *http.Response {
	b.t.Helper()
	response := b.send(method, path, body, header...)
	if response.StatusCode != status {
		b.t.Fatalf("%s %s: status %d, want %d", method, path, response.StatusCode, status)
	}
	return response
}

const today27 = "/api/days/2026-12-27"

func TestPasswordLoginOpensAndClosesTheDiary(t *testing.T) {
	loginDelay = time.Millisecond
	b := newBrowser(serve(t, withAdmin(t, openTestStore(t), "Morgan", secret), Auth{}, AISettings{}))
	b.want(401, "GET", today27, "")
	b.want(401, "GET", today27, "", "Remote-User", "morgan") // only a trusted proxy may say that
	for _, wrong := range []string{`{"user":"morgan","password":"wrong"}`, `{"user":"eve","password":"` + secret + `"}`, `{"user":"","password":""}`} {
		b.want(401, "POST", "/api/login", wrong)
	}
	b.want(401, "GET", today27, "")

	response := b.want(204, "POST", "/api/login", `{"user":" morgan ","password":"`+secret+`"}`)
	cookie := response.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure || cookie.Path != "/" || cookie.MaxAge < 86400 {
		t.Fatalf("cookie %+v", cookie)
	}
	b.want(200, "GET", today27, "")
	b.want(201, "POST", "/api/entries", oats)
	b.want(204, "POST", "/api/logout", "")
	b.want(401, "GET", today27, "")

	stolen := newBrowser(b.client)
	stolen.want(401, "GET", today27, "", "Cookie", cookie.Name+"="+cookie.Value) // signing out ends the session on the server
}

func TestCookieIsSecureBehindHTTPS(t *testing.T) {
	b := newBrowser(serve(t, withAdmin(t, openTestStore(t), "morgan", secret), Auth{}, AISettings{}))
	response := b.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+secret+`"}`, "X-Forwarded-Proto", "https")
	if !response.Cookies()[0].Secure {
		t.Fatal("cookie would also travel over plain HTTP")
	}
}

func TestSessionsSurviveARestartUntilTheyExpire(t *testing.T) {
	store := openTestStore(t)
	first := newBrowser(serve(t, withAdmin(t, store, "morgan", secret), Auth{}, AISettings{}))
	cookie := first.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+secret+`"}`).Cookies()[0]
	pair := cookie.Name + "=" + cookie.Value
	newBrowser(serve(t, withAdmin(t, store, "morgan", secret), Auth{}, AISettings{})).want(200, "GET", today27, "", "Cookie", pair)

	if _, err := store.exec("UPDATE sessions SET expires = ?", time.Now().Unix()-1); err != nil {
		t.Fatal(err)
	}
	first.want(401, "GET", today27, "")
}

func TestGuessingPasswordsIsSlow(t *testing.T) {
	loginDelay = 5 * time.Second // long enough for the others to arrive on a busy machine
	defer func() { loginDelay = time.Second }()
	b := newBrowser(serve(t, withAdmin(t, openTestStore(t), "morgan", secret), Auth{}, AISettings{}))
	results := make(chan int, 10)
	start := time.Now()
	for range 10 {
		go func() { results <- b.send("POST", "/api/login", `{"user":"morgan","password":"guess"}`).StatusCode }()
	}
	count := map[int]int{}
	for range 10 {
		count[<-results]++
	}
	if count[401] != 1 || count[429] != 9 || time.Since(start) < loginDelay {
		t.Fatalf("got %v after %v", count, time.Since(start))
	}
}

func TestTheOwnLoginIsInChargeUnlessOneOtherWayIsSet(t *testing.T) {
	for _, bad := range [][2]string{{"10.0.0.1/32", "morgan"}, {"10.0.0.1", ""}, {"10.0.0.1/32 nonsense", ""}} {
		if _, err := authFromEnv(bad[0], bad[1]); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if auth, err := authFromEnv("", ""); err != nil || !auth.own() {
		t.Errorf("without a setting people sign in to the program itself: %+v, %v", auth, err)
	}
	if auth, err := authFromEnv("10.0.0.1/32, 10.0.0.2/32", ""); err != nil || len(auth.TrustedProxies) != 2 || auth.own() {
		t.Errorf("got %+v, %v", auth, err)
	}
	if auth, err := authFromEnv("", "morgan"); err != nil || auth.DevUser != "morgan" || auth.own() {
		t.Errorf("got %+v, %v", auth, err)
	}
}

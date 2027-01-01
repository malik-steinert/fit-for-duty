package app

import (
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

const secret = "correct horse battery"

func passwordAuth(t *testing.T, user, password string) Auth {
	t.Helper()
	auth, err := authFromEnv("", user, password, "")
	if err != nil {
		t.Fatal(err)
	}
	return auth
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
	b := newBrowser(serve(t, openTestStore(t), passwordAuth(t, "Morgan", secret), AISettings{}))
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
	b := newBrowser(serve(t, openTestStore(t), passwordAuth(t, "morgan", secret), AISettings{}))
	response := b.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+secret+`"}`, "X-Forwarded-Proto", "https")
	if !response.Cookies()[0].Secure {
		t.Fatal("cookie would also travel over plain HTTP")
	}
}

func TestSessionsSurviveARestartButNotANewPassword(t *testing.T) {
	store := openTestStore(t)
	first := newBrowser(serve(t, store, passwordAuth(t, "morgan", secret), AISettings{}))
	cookie := first.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+secret+`"}`).Cookies()[0]
	pair := cookie.Name + "=" + cookie.Value
	newBrowser(serve(t, store, passwordAuth(t, "morgan", secret), AISettings{})).want(200, "GET", today27, "", "Cookie", pair)
	newBrowser(serve(t, store, passwordAuth(t, "morgan", "a new password"), AISettings{})).want(401, "GET", today27, "", "Cookie", pair)

	if _, err := store.exec("UPDATE sessions SET expires = ?", time.Now().Unix()-1); err != nil {
		t.Fatal(err)
	}
	first.want(401, "GET", today27, "")
}

func TestGuessingPasswordsIsSlow(t *testing.T) {
	loginDelay = 5 * time.Second // long enough for the others to arrive on a busy machine
	defer func() { loginDelay = time.Second }()
	b := newBrowser(serve(t, openTestStore(t), passwordAuth(t, "morgan", secret), AISettings{}))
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

func TestStartNeedsExactlyOneSignInMode(t *testing.T) {
	for _, bad := range [][4]string{
		{"", "", "", ""}, {"10.0.0.1/32", "", "", "morgan"}, {"10.0.0.1", "", "", ""},
		{"10.0.0.1/32", "morgan", secret, ""}, {"", "morgan", secret, "morgan"},
		{"", "morgan", "", ""}, {"", "", secret, ""}, {"", "morgan", "short", ""},
	} {
		if _, err := authFromEnv(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("%q must be refused", bad)
		} else if strings.Contains(err.Error(), secret) {
			t.Errorf("the message shows the password: %v", err)
		}
	}
	if auth, err := authFromEnv("10.0.0.1/32, 10.0.0.2/32", "", "", ""); err != nil || len(auth.TrustedProxies) != 2 {
		t.Errorf("got %+v, %v", auth, err)
	}
}

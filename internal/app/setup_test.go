package app

import (
	"net/netip"
	"testing"
	"time"
)

type door struct{ Login, Setup bool }

// A new installation has nobody who could be asked for a password. Whoever opens it first creates the first account,
// which is an admin, and after that nobody can do so again.
func TestWhoeverComesFirstCreatesTheFirstAdmin(t *testing.T) {
	loginDelay = time.Millisecond
	store := openTestStore(t)
	first := newBrowser(serve(t, store, Auth{}, AISettings{}))
	var closed door
	first.call(401, "GET", "/api/session", "", &closed)
	if closed != (door{Login: true, Setup: true}) {
		t.Fatalf("the interface must learn that nobody has an account yet: %+v", closed)
	}
	first.want(401, "POST", "/api/login", asMorgan) // there is nobody to sign in as

	var problem struct{ Code string }
	for body, code := range map[string]string{
		`{"user":"mor gan","password":"` + secret + `"}`: "name_invalid",
		`{"user":"","password":"` + secret + `"}`:        "name_invalid",
		`{"user":"morgan","password":"short"}`:           "password_invalid",
		`{"user":"morgan"}`:                              "password_invalid",
	} {
		problem.Code = ""
		first.call(400, "POST", "/api/setup", body, &problem)
		if problem.Code != code {
			t.Fatalf("%s: code %q, want %q", body, problem.Code, code)
		}
	}
	first.want(400, "POST", "/api/setup", `{"user":`)
	first.call(401, "GET", "/api/session", "", &closed)
	if !closed.Setup {
		t.Fatal("a refused attempt used up the chance")
	}

	cookie := first.want(204, "POST", "/api/setup", `{"user":" Morgan ","password":"`+secret+`"}`).Cookies()[0]
	if !cookie.HttpOnly || cookie.Name != sessionCookie || cookie.MaxAge < 86400 {
		t.Fatalf("cookie %+v", cookie)
	}
	var me sessionInfo
	first.call(200, "GET", "/api/session", "", &me) // signed in at once
	if me != (sessionInfo{"morgan", true, true}) {
		t.Fatalf("session %+v", me)
	}
	first.want(201, "POST", "/api/entries", oats)
	first.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)

	// Whoever comes next finds the door closed, whatever they send.
	second := newBrowser(first.client)
	second.call(401, "GET", "/api/session", "", &closed)
	if closed != (door{Login: true, Setup: false}) {
		t.Fatalf("%+v", closed)
	}
	for _, body := range []string{`{"user":"eve","password":"` + secondSecret + `"}`, `{"user":"morgan","password":"` + secondSecret + `"}`, `{"user":"x","password":""}`} {
		problem.Code = ""
		second.call(409, "POST", "/api/setup", body, &problem)
		if problem.Code != "setup_done" {
			t.Fatalf("%s: code %q", body, problem.Code)
		}
		second.want(401, "GET", today27, "")
	}
	first.want(409, "POST", "/api/setup", `{"user":"eve","password":"`+secondSecret+`"}`) // not even the admin
	var users []User
	first.call(200, "GET", "/api/users", "", &users)
	if len(users) != 2 || users[1].Name != "morgan" || !users[1].Admin || users[0].Admin {
		t.Fatalf("users %+v", users)
	}
	second.want(401, "POST", "/api/login", `{"user":"morgan","password":"`+secondSecret+`"}`)
	second.want(204, "POST", "/api/login", asMorgan) // the password given at the setup is the password

	// The account and the closed door are in the database, not in the running program.
	later := newBrowser(serve(t, store, Auth{}, AISettings{}))
	later.want(409, "POST", "/api/setup", `{"user":"eve","password":"`+secondSecret+`"}`)
	later.want(204, "POST", "/api/login", asMorgan)
}

func TestOfManyWhoComeAtOnceOnlyOneIsFirst(t *testing.T) {
	passwordWork = 100_000 // slow enough that all of them are between looking and writing at the same time
	defer func() { passwordWork = 1000 }()
	store := openTestStore(t)
	b := newBrowser(serve(t, store, Auth{}, AISettings{}))
	names := []string{"ash", "blake", "casey", "drew", "eden", "finley", "gray", "harper"}
	results := make(chan int, len(names))
	for _, name := range names {
		go func() {
			results <- newBrowser(b.client).send("POST", "/api/setup", `{"user":"`+name+`","password":"`+secret+`"}`).StatusCode
		}()
	}
	count := map[int]int{}
	for range names {
		count[<-results]++
	}
	users, err := store.Users()
	if err != nil || count[204] != 1 || count[409] != len(names)-1 || len(users) != 1 || !users[0].Admin {
		t.Fatalf("got %v, users %+v, %v", count, users, err)
	}
}

// Behind a login proxy and in a preview there are no accounts, so there is no first one either.
func TestTheFirstAccountBelongsToTheOwnLoginOnly(t *testing.T) {
	proxy := Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	for name, auth := range map[string]Auth{"proxy": proxy, "preview": {DevUser: "morgan"}} {
		store := openTestStore(t)
		c := serve(t, store, auth, AISettings{})
		c.user = ""
		c.do("POST", "/api/setup", `{"user":"morgan","password":"`+secret+`"}`, 404, nil)
		if users, err := store.Users(); err != nil || len(users) != 0 {
			t.Fatalf("%s: %+v, %v", name, users, err)
		}
		if name == "proxy" {
			var closed door
			c.do("GET", "/api/session", "", 401, &closed)
			if closed != (door{}) {
				t.Fatalf("%s: nothing the interface could do about it: %+v", name, closed)
			}
		}
	}
}

// Without an admin nobody could add people or give them a new password, and without any account the installation
// would belong to whoever opens it next. So the last admin stays.
func TestTheLastAdminCannotLeave(t *testing.T) {
	loginDelay = time.Millisecond
	store := openTestStore(t)
	morgan := newBrowser(serve(t, store, Auth{}, AISettings{}))
	morgan.want(204, "POST", "/api/setup", asMorgan)
	var problem struct{ Code string }
	leave := func(status int, code string) {
		t.Helper()
		problem.Code = ""
		if status == 204 {
			morgan.want(status, "DELETE", "/api/account", `{"current":"`+secret+`"}`)
		} else {
			morgan.call(status, "DELETE", "/api/account", `{"current":"`+secret+`"}`, &problem)
		}
		if problem.Code != code {
			t.Fatalf("code %q, want %q", problem.Code, code)
		}
	}
	leave(409, "last_admin") // alone
	morgan.call(400, "DELETE", "/api/account", `{"current":"wrong"}`, &problem)
	if problem.Code != "password_wrong" {
		t.Fatalf("the password is asked for first: %q", problem.Code)
	}
	morgan.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	leave(409, "last_admin") // somebody else is there, but no admin

	jordan := newBrowser(morgan.client)
	jordan.want(204, "POST", "/api/login", asJordan)
	morgan.want(201, "POST", "/api/users", `{"name":"robin","password":"`+secondSecret+`"}`)
	robin := newBrowser(morgan.client)
	robin.want(204, "POST", "/api/login", `{"user":"robin","password":"`+secondSecret+`"}`)
	robin.want(204, "DELETE", "/api/account", `{"current":"`+secondSecret+`"}`) // whoever is no admin may always leave

	morgan.want(204, "PUT", "/api/users/jordan", `{"admin":true}`)
	if _, err := store.exec("UPDATE users SET password_hash = '' WHERE name = 'jordan'"); err != nil {
		t.Fatal(err)
	}
	leave(409, "last_admin") // an admin who cannot sign in is of no help
	morgan.want(204, "PUT", "/api/users/jordan", `{"password":"`+secondSecret+`"}`)
	jordan.want(204, "POST", "/api/login", asJordan)
	leave(204, "")
	jordan.want(200, "GET", "/api/users", "")
	problem.Code = ""
	jordan.call(409, "DELETE", "/api/account", `{"current":"`+secondSecret+`"}`, &problem) // and now she is the last
	if problem.Code != "last_admin" {
		t.Fatalf("code %q", problem.Code)
	}
	jordan.want(409, "POST", "/api/setup", asMorgan)
}

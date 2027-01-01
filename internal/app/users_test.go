package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func init() { passwordWork = 1000 } // the real number of rounds would make every login in a test take a moment

const (
	secondSecret = "a second long password"
	asMorgan     = `{"user":"morgan","password":"` + secret + `"}`
	asJordan     = `{"user":"jordan","password":"` + secondSecret + `"}`
)

// call is want with a JSON answer.
func (b browser) call(status int, method, path, body string, out any) {
	b.t.Helper()
	request, _ := http.NewRequest(method, b.base+path, strings.NewReader(body))
	response, err := b.http.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != status {
		b.t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.StatusCode, status, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			b.t.Fatalf("%v in %s", err, raw)
		}
	}
}

type sessionInfo struct {
	User   string
	Login  bool
	Admin  bool
	Config bool
}

// household starts a server with the admin from the configuration, signed in.
func household(t *testing.T) (admin browser) {
	t.Helper()
	loginDelay = time.Millisecond
	admin = newBrowser(serve(t, openTestStore(t), passwordAuth(t, "morgan", secret), AISettings{}))
	admin.want(204, "POST", "/api/login", asMorgan)
	return admin
}

func TestAdminAddsPeopleWhoKeepTheirOwnDiary(t *testing.T) {
	admin := household(t)
	var me sessionInfo
	admin.call(200, "GET", "/api/session", "", &me)
	if me != (sessionInfo{"morgan", true, true, true}) {
		t.Fatalf("the account from the configuration is the first admin: %+v", me)
	}
	admin.want(201, "POST", "/api/users", `{"name":" Jordan ","password":"`+secondSecret+`"}`)
	admin.want(201, "POST", "/api/entries", oats)

	jordan := newBrowser(admin.client)
	jordan.want(401, "POST", "/api/login", `{"user":"jordan","password":"`+secret+`"}`) // not the admin's password
	jordan.want(204, "POST", "/api/login", asJordan)
	jordan.call(200, "GET", "/api/session", "", &me)
	if me != (sessionInfo{"jordan", true, false, false}) {
		t.Fatalf("jordan: %+v", me)
	}
	var day Day
	jordan.call(200, "GET", today27, "", &day)
	if len(day.Entries) != 0 {
		t.Fatal("she reads his diary")
	}
	jordan.want(403, "GET", "/api/users", "")
	jordan.want(403, "POST", "/api/users", `{"name":"eve","password":"`+secondSecret+`"}`)
	jordan.want(403, "PUT", "/api/users/morgan", `{"password":"`+secondSecret+`"}`)
	jordan.want(403, "DELETE", "/api/users/morgan", "")
	newBrowser(admin.client).want(401, "GET", "/api/users", "")

	var users []User
	admin.call(200, "GET", "/api/users", "", &users)
	if len(users) != 2 || users[0].Name != "jordan" || users[0].Admin || users[0].Config || users[0].Locked || users[0].Created == "" ||
		users[1].Name != "morgan" || !users[1].Admin || !users[1].Config {
		t.Fatalf("users %+v", users)
	}
	raw, _ := json.Marshal(users)
	if strings.Contains(string(raw), "pbkdf2") || strings.Contains(strings.ToLower(string(raw)), "password") {
		t.Fatalf("the list reveals something about passwords: %s", raw)
	}
}

func TestNewAccountsAreChecked(t *testing.T) {
	admin := household(t)
	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`","admin":true}`)
	for name, test := range map[string]struct{ body, code string }{
		"taken":              {`{"name":"JORDAN","password":"` + secondSecret + `"}`, "user_exists"},
		"the admin's name":   {`{"name":"morgan","password":"` + secondSecret + `"}`, "user_exists"},
		"empty name":         {`{"name":" ","password":"` + secondSecret + `"}`, "name_invalid"},
		"name with a space":  {`{"name":"jean luc","password":"` + secondSecret + `"}`, "name_invalid"},
		"name with a slash":  {`{"name":"a/b","password":"` + secondSecret + `"}`, "name_invalid"},
		"very long name":     {`{"name":"` + strings.Repeat("a", 65) + `","password":"` + secondSecret + `"}`, "name_invalid"},
		"short password":     {`{"name":"guest","password":"too short"}`, "password_invalid"},
		"no password":        {`{"name":"guest"}`, "password_invalid"},
		"very long password": {`{"name":"guest","password":"` + strings.Repeat("a", 201) + `"}`, "password_invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			admin.t = t
			var problem struct{ Code string }
			status := 400
			if test.code == "user_exists" {
				status = 409
			}
			admin.call(status, "POST", "/api/users", test.body, &problem)
			if problem.Code != test.code {
				t.Fatalf("code %q, want %q", problem.Code, test.code)
			}
		})
	}
	second := newBrowser(admin.client)
	second.want(204, "POST", "/api/login", asJordan)
	second.want(200, "GET", "/api/users", "") // she was made an admin

	// An admin cannot lock herself out by accident, somebody else has to do it.
	var problem struct{ Code string }
	second.call(400, "DELETE", "/api/users/jordan", "", &problem)
	if problem.Code != "user_self" {
		t.Fatalf("code %q", problem.Code)
	}
	second.want(400, "PUT", "/api/users/Jordan", `{"admin":false}`)
	second.want(200, "GET", "/api/users", "")
}

func TestAdminResetsPasswordsAndRoles(t *testing.T) {
	admin := household(t)
	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	jordan := newBrowser(admin.client)
	jordan.want(204, "POST", "/api/login", asJordan)

	admin.want(400, "PUT", "/api/users/jordan", `{"password":"short"}`)
	admin.want(404, "PUT", "/api/users/nobody", `{"admin":true}`)
	admin.want(204, "PUT", "/api/users/jordan", `{"password":"a third long password"}`)
	jordan.want(401, "GET", today27, "") // a new password signs out everywhere
	jordan.want(401, "POST", "/api/login", asJordan)
	jordan.want(204, "POST", "/api/login", `{"user":"jordan","password":"a third long password"}`)
	jordan.want(403, "GET", "/api/users", "")

	admin.want(204, "PUT", "/api/users/jordan", `{"admin":true}`)
	jordan.want(200, "GET", "/api/users", "")
	jordan.want(200, "GET", today27, "") // a new role does not sign out
	admin.want(204, "PUT", "/api/users/jordan", `{"admin":false}`)
	jordan.want(403, "GET", "/api/users", "")

	var problem struct{ Code string }
	admin.call(400, "PUT", "/api/users/morgan", `{"password":"`+secondSecret+`"}`, &problem)
	if problem.Code != "user_config" {
		t.Fatalf("the password from the configuration cannot be changed here: %q", problem.Code)
	}
	admin.call(400, "PUT", "/api/users/morgan", `{"admin":false}`, &problem)
	admin.want(204, "POST", "/api/login", asMorgan)
}

func TestDeletingAnAccountDeletesItsDiary(t *testing.T) {
	admin := household(t)
	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	jordan := newBrowser(admin.client)
	jordan.want(204, "POST", "/api/login", asJordan)
	jordan.want(201, "POST", "/api/entries", oats)
	jordan.want(200, "PUT", "/api/goals/2026-12-01", `{"kcal":2000}`)
	jordan.want(201, "POST", "/api/workouts", upperBody)
	admin.want(201, "POST", "/api/entries", oats)

	jordan.want(403, "DELETE", "/api/users/jordan", "")
	admin.want(400, "DELETE", "/api/users/morgan", "") // neither oneself nor the account from the configuration
	admin.want(404, "DELETE", "/api/users/nobody", "")
	admin.want(204, "DELETE", "/api/users/jordan", "")
	jordan.want(401, "GET", today27, "")
	jordan.want(401, "POST", "/api/login", asJordan)

	// Somebody new with the same name starts empty.
	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	jordan.want(204, "POST", "/api/login", asJordan)
	var day Day
	jordan.call(200, "GET", today27, "", &day)
	var found []Exercise
	jordan.call(200, "GET", "/api/exercises?today=2026-12-28", "", &found)
	if len(day.Entries) != 0 || len(day.Workouts) != 0 || day.Goal != nil || len(found) != 0 {
		t.Fatalf("the old diary is still there: %+v, %+v", day, found)
	}
	admin.call(200, "GET", today27, "", &day)
	if len(day.Entries) != 1 {
		t.Fatal("the admin lost his own entries")
	}
}

func TestEverybodyChangesTheirOwnPassword(t *testing.T) {
	admin := household(t)
	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	phone, laptop := newBrowser(admin.client), newBrowser(admin.client)
	phone.want(204, "POST", "/api/login", asJordan)
	laptop.want(204, "POST", "/api/login", asJordan)

	var problem struct{ Code string }
	phone.call(400, "PUT", "/api/password", `{"current":"wrong","new":"a third long password"}`, &problem)
	if problem.Code != "password_wrong" {
		t.Fatalf("code %q", problem.Code)
	}
	phone.call(400, "PUT", "/api/password", `{"current":"`+secondSecret+`","new":"short"}`, &problem)
	if problem.Code != "password_invalid" {
		t.Fatalf("code %q", problem.Code)
	}
	phone.want(204, "PUT", "/api/password", `{"current":"`+secondSecret+`","new":"a third long password"}`)
	phone.want(200, "GET", today27, "")  // stays signed in where the change was made
	laptop.want(401, "GET", today27, "") // and nowhere else
	laptop.want(401, "POST", "/api/login", asJordan)
	laptop.want(204, "POST", "/api/login", `{"user":"jordan","password":"a third long password"}`)

	admin.call(400, "PUT", "/api/password", `{"current":"`+secret+`","new":"a third long password"}`, &problem)
	if problem.Code != "user_config" {
		t.Fatalf("code %q", problem.Code)
	}
	newBrowser(admin.client).want(401, "PUT", "/api/password", `{"current":"`+secret+`","new":"a third long password"}`)
}

func TestConfigurationStaysInChargeOfItsAccount(t *testing.T) {
	loginDelay = time.Millisecond
	store := openTestStore(t)
	first := newBrowser(serve(t, store, passwordAuth(t, "morgan", secret), AISettings{}))
	first.want(204, "POST", "/api/login", asMorgan)
	first.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	first.want(201, "POST", "/api/entries", oats)

	// The configuration now names somebody else. The old admin keeps the diary but can no longer sign in.
	renamed := newBrowser(serve(t, store, passwordAuth(t, "captain", secret), AISettings{}))
	renamed.want(401, "POST", "/api/login", asMorgan)
	renamed.want(204, "POST", "/api/login", `{"user":"captain","password":"`+secret+`"}`)
	var users []User
	renamed.call(200, "GET", "/api/users", "", &users)
	if len(users) != 3 || users[0].Name != "captain" || !users[0].Config || !users[0].Admin ||
		users[2].Name != "morgan" || users[2].Config || users[2].Admin || !users[2].Locked || users[1].Locked {
		t.Fatalf("users %+v", users)
	}
	jordan := newBrowser(renamed.client)
	jordan.want(204, "POST", "/api/login", asJordan) // everybody else is untouched

	renamed.want(204, "PUT", "/api/users/morgan", `{"password":"`+secondSecret+`"}`) // a password unlocks
	old := newBrowser(renamed.client)
	old.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+secondSecret+`"}`)
	var day Day
	old.call(200, "GET", today27, "", &day)
	if len(day.Entries) != 1 {
		t.Fatal("the diary of the former admin is gone")
	}

	// A name that already exists as an ordinary account is taken over with the password from the configuration.
	taken := newBrowser(serve(t, store, passwordAuth(t, "jordan", secret), AISettings{}))
	taken.want(401, "POST", "/api/login", asJordan)
	taken.want(204, "POST", "/api/login", `{"user":"jordan","password":"`+secret+`"}`)
	taken.want(200, "GET", "/api/users", "")
}

func TestOtherSignInModesHaveNoAccounts(t *testing.T) {
	c := newClient(t) // behind a login proxy
	var me sessionInfo
	c.do("GET", "/api/session", "", 200, &me)
	if me != (sessionInfo{"morgan", false, false, false}) {
		t.Fatalf("session %+v", me)
	}
	c.do("GET", "/api/users", "", 404, nil)
	c.do("POST", "/api/users", `{"name":"eve","password":"`+secondSecret+`"}`, 404, nil)
	c.do("PUT", "/api/password", `{"current":"x","new":"`+secondSecret+`"}`, 404, nil)
}

func TestPasswordsAreStoredAsSlowSaltedHashes(t *testing.T) {
	first, err := hashPassword(secret)
	second, _ := hashPassword(secret)
	if err != nil || first == second || !strings.HasPrefix(first, "pbkdf2-sha256$1000$") || strings.Contains(first, secret) {
		t.Fatalf("hash %q, %q, %v", first, second, err)
	}
	if !passwordMatches(first, secret) || passwordMatches(first, secret+"x") || passwordMatches("", secret) || passwordMatches("", "") ||
		passwordMatches("pbkdf2-sha256$0$AAAA$AAAA", secret) || passwordMatches("pbkdf2-sha256$99999999999$AAAA$AAAA", secret) {
		t.Fatal("verification is wrong")
	}
	passwordWork = 600_000
	defer func() { passwordWork = 1000 }()
	if slow, _ := hashPassword(secret); !strings.HasPrefix(slow, "pbkdf2-sha256$600000$") || !passwordMatches(slow, secret) {
		t.Fatal("the real number of rounds does not work")
	}
	if !passwordMatches(first, secret) {
		t.Fatal("a hash made with another number of rounds stopped working")
	}
}

// twoDevices adds jordan and signs her in on a phone and a laptop.
func twoDevices(t *testing.T) (admin, phone, laptop browser, store *Store) {
	t.Helper()
	loginDelay = time.Millisecond
	store = openTestStore(t)
	admin = newBrowser(serve(t, store, passwordAuth(t, "morgan", secret), AISettings{}))
	admin.want(204, "POST", "/api/login", asMorgan)
	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	phone, laptop = newBrowser(admin.client), newBrowser(admin.client)
	phone.want(204, "POST", "/api/login", asJordan)
	laptop.want(204, "POST", "/api/login", asJordan)
	return admin, phone, laptop, store
}

func TestNewNameTakesTheDiaryAlong(t *testing.T) {
	admin, phone, laptop, store := twoDevices(t)
	phone.want(201, "POST", "/api/entries", oats)
	phone.want(200, "PUT", "/api/goals/2026-12-01", `{"kcal":2000}`)
	phone.want(201, "POST", "/api/workouts", upperBody)
	if _, err := store.AddEntry("ghost", Entry{Day: "2026-12-27", Time: "08:00", Name: "Tee", Unit: "ml", Kcal: new(float64), Source: "manual"}); err != nil {
		t.Fatal(err) // a diary without an account, as a login proxy leaves it behind
	}

	for name, test := range map[string]struct {
		body, code string
		status     int
	}{
		"wrong password":       {`{"current":"wrong","name":"robin"}`, "password_wrong", 400},
		"invalid name":         {`{"current":"` + secondSecret + `","name":"ni na"}`, "name_invalid", 400},
		"somebody else":        {`{"current":"` + secondSecret + `","name":"Morgan"}`, "user_exists", 409},
		"somebody else's data": {`{"current":"` + secondSecret + `","name":"ghost"}`, "user_exists", 409},
	} {
		t.Run(name, func(t *testing.T) {
			phone.t = t
			var problem struct{ Code string }
			phone.call(test.status, "PUT", "/api/account", test.body, &problem)
			if problem.Code != test.code {
				t.Fatalf("code %q, want %q", problem.Code, test.code)
			}
		})
	}
	phone.t = t
	phone.want(204, "PUT", "/api/account", `{"current":"`+secondSecret+`","name":" Robin "}`)

	var me sessionInfo
	laptop.call(200, "GET", "/api/session", "", &me) // stays signed in everywhere
	if me.User != "robin" {
		t.Fatalf("session %+v", me)
	}
	var day Day
	laptop.call(200, "GET", today27, "", &day)
	var found []Exercise
	laptop.call(200, "GET", "/api/exercises?today=2026-12-28", "", &found)
	if len(day.Entries) != 1 || len(day.Workouts) != 1 || len(day.Workouts[0].Sets) != 4 || day.Goal == nil || len(found) != 3 {
		t.Fatalf("the diary did not come along: %+v, %+v", day, found)
	}
	fresh := newBrowser(admin.client)
	fresh.want(401, "POST", "/api/login", asJordan)
	fresh.want(204, "POST", "/api/login", `{"user":"robin","password":"`+secondSecret+`"}`)
	var users []User
	admin.call(200, "GET", "/api/users", "", &users)
	if len(users) != 2 || users[1].Name != "robin" {
		t.Fatalf("users %+v", users)
	}
	var problem struct{ Code string }
	admin.call(400, "PUT", "/api/account", `{"current":"`+secret+`","name":"captain"}`, &problem)
	if problem.Code != "user_config" {
		t.Fatalf("the name from the configuration is changed there: %q", problem.Code)
	}
	newBrowser(admin.client).want(401, "PUT", "/api/account", `{"current":"`+secondSecret+`","name":"eve"}`)
}

func TestEverybodyCanDeleteTheirOwnAccount(t *testing.T) {
	admin, phone, laptop, _ := twoDevices(t)
	phone.want(201, "POST", "/api/entries", oats)
	phone.want(201, "POST", "/api/workouts", upperBody)
	admin.want(201, "POST", "/api/entries", oats)

	var problem struct{ Code string }
	phone.call(400, "DELETE", "/api/account", `{"current":"wrong"}`, &problem)
	if problem.Code != "password_wrong" {
		t.Fatalf("code %q", problem.Code)
	}
	phone.want(200, "GET", today27, "")
	phone.want(204, "DELETE", "/api/account", `{"current":"`+secondSecret+`"}`)
	phone.want(401, "GET", today27, "")
	laptop.want(401, "GET", today27, "")
	laptop.want(401, "POST", "/api/login", asJordan)

	admin.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`","admin":true}`)
	laptop.want(204, "POST", "/api/login", asJordan)
	var day Day
	laptop.call(200, "GET", today27, "", &day)
	if len(day.Entries) != 0 || len(day.Workouts) != 0 {
		t.Fatalf("the diary outlived its account: %+v", day)
	}
	laptop.want(204, "DELETE", "/api/account", `{"current":"`+secondSecret+`"}`) // an admin may leave as well

	admin.call(400, "DELETE", "/api/account", `{"current":"`+secret+`"}`, &problem)
	if problem.Code != "user_config" {
		t.Fatalf("the account of the configuration cannot delete itself: %q", problem.Code)
	}
	admin.call(200, "GET", today27, "", &day)
	if len(day.Entries) != 1 {
		t.Fatal("somebody else lost entries")
	}
}

func TestSigningOutEverywhereElse(t *testing.T) {
	admin, phone, laptop, _ := twoDevices(t)
	phone.want(204, "DELETE", "/api/sessions/others", "")
	phone.want(200, "GET", today27, "")
	laptop.want(401, "GET", today27, "")
	admin.want(200, "GET", today27, "")
	admin.want(204, "DELETE", "/api/sessions/others", "") // also for the account of the configuration
	admin.want(200, "GET", today27, "")
	laptop.want(401, "DELETE", "/api/sessions/others", "")
}

func TestExportHoldsTheWholeDiaryOfOnePerson(t *testing.T) {
	c := newClient(t) // behind a login proxy, there it is the only thing to do with an account
	c.do("POST", "/api/entries", oats, 201, nil)
	c.do("POST", "/api/entries", strings.Replace(cola, "2026-12-27", "2025-01-02", 1), 201, nil)
	c.do("PUT", "/api/goals/2026-12-01", `{"kcal":2000,"protein":120}`, 200, nil)
	c.do("POST", "/api/workouts", upperBody, 201, nil)
	c.do("POST", "/api/workouts", strings.Replace(upperBody, "2026-12-27", "2025-03-04", 1), 201, nil)
	c.user = "jordan"
	c.do("POST", "/api/entries", oats, 201, nil)
	c.user = "morgan"

	request, _ := http.NewRequest("GET", c.base+"/api/export", nil)
	request.Header.Set("Remote-User", "morgan")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != 200 || !strings.HasPrefix(response.Header.Get("Content-Disposition"), `attachment; filename="fit-for-duty-`) ||
		response.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, headers %v", response.StatusCode, response.Header)
	}
	var export Export
	if err := json.Unmarshal(raw, &export); err != nil {
		t.Fatal(err)
	}
	if export.User != "morgan" || export.Exported == "" || len(export.Entries) != 2 || export.Entries[0].Day != "2025-01-02" || *export.Entries[0].Caffeine != 33 ||
		len(export.Goals) != 1 || *export.Goals[0].Protein != 120 ||
		len(export.Workouts) != 2 || export.Workouts[0].Day != "2025-03-04" || len(export.Workouts[1].Sets) != 4 || *export.Workouts[1].Sets[3].Kcal != 180 {
		t.Fatalf("export %s", raw)
	}
	c.user = ""
	c.do("GET", "/api/export", "", 401, nil)
}

func TestExportWithTheOwnLoginHoldsNothingButTheDiary(t *testing.T) {
	_, phone, _, _ := twoDevices(t)
	phone.want(201, "POST", "/api/entries", oats)
	var export Export
	phone.call(200, "GET", "/api/export", "", &export)
	if export.User != "jordan" || len(export.Entries) != 1 {
		t.Fatalf("export %+v", export)
	}
	text, _ := json.Marshal(export)
	if strings.Contains(string(text), "pbkdf2") || strings.Contains(string(text), "session") {
		t.Fatalf("the export holds more than the diary: %s", text)
	}
}

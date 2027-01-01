package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// keyInfo is what the list says about a key, and once, after making it, the key itself.
type keyInfo struct {
	ID      int64
	Name    string
	Write   bool
	Created string
	Used    string
	Token   string
}

// script asks the way a program does: no cookie, nothing a browser adds, only the key.
func (c client) script(token, method, path, body string) (status int, raw []byte) {
	c.t.Helper()
	request, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ = io.ReadAll(response.Body)
	return response.StatusCode, raw
}

// scripted is script with the status that is wanted and, for a refusal, its code.
func (c client) scripted(token, method, path, body string, wantStatus int, wantCode string) []byte {
	c.t.Helper()
	status, raw := c.script(token, method, path, body)
	var said struct{ Code string }
	_ = json.Unmarshal(raw, &said)
	if status != wantStatus || said.Code != wantCode {
		c.t.Fatalf("%s %s: status %d code %q, want %d %q: %s", method, path, status, said.Code, wantStatus, wantCode, raw)
	}
	return raw
}

func (b browser) newKey(name string, write bool, password string) keyInfo {
	b.t.Helper()
	var key keyInfo
	body, _ := json.Marshal(map[string]any{"name": name, "write": write, "current": password})
	b.call(201, "POST", "/api/keys", string(body), &key)
	if !strings.HasPrefix(key.Token, "ffd_") || len(key.Token) < 26 || key.ID == 0 {
		b.t.Fatalf("new key: %+v", key)
	}
	return key
}

func (b browser) keys() (keys []keyInfo) {
	b.t.Helper()
	b.call(200, "GET", "/api/keys", "", &keys)
	return keys
}

func TestAKeyReadsTheDiaryAndWritesOnlyIfItMay(t *testing.T) {
	admin, store := adminOf(t, AISettings{}, appKey)
	admin.want(201, "POST", "/api/entries", oats)
	reader := admin.newKey("  Home   Assistant ", false, secret)
	writer := admin.newKey("Waage", true, secret)

	// The list names the keys and never holds one, and neither does the database.
	keys := admin.keys()
	if len(keys) != 2 || keys[0].Name != "Home Assistant" || keys[0].Write || keys[1].Name != "Waage" || !keys[1].Write ||
		keys[0].Token != "" || keys[0].Created == "" || keys[0].Used != "" || keys[0].ID != reader.ID {
		t.Fatalf("keys: %+v", keys)
	}
	rows, err := store.query("SELECT owner, name, token_hash FROM access_keys")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var owner, name, hash string
		if err := rows.Scan(&owner, &name, &hash); err != nil {
			t.Fatal(err)
		}
		if owner != "morgan" || len(hash) != 64 || strings.Contains(reader.Token+writer.Token, hash) || strings.Contains(hash, reader.Token[4:]) {
			t.Fatalf("stored: %s %s %s", owner, name, hash)
		}
	}
	rows.Close()

	// Reading works with either key, without a cookie.
	c := admin.client
	var day Day
	if err := json.Unmarshal(c.scripted(reader.Token, "GET", today27, "", 200, ""), &day); err != nil || len(day.Entries) != 1 || day.Entries[0].Name != "Haferflocken" {
		t.Fatalf("day read with a key: %+v %v", day, err)
	}
	for _, path := range []string{"/api/history?today=2026-12-27&days=7", "/api/workouts?today=2026-12-27", "/api/measurements?kind=weight&today=2026-12-27&days=30",
		"/api/training?today=2026-12-27&days=7", "/api/progress?exercise=Bankdr%C3%BCcken&today=2026-12-27&days=30", "/api/suggestions?today=2026-12-27&q=hafer",
		"/api/exercises?today=2026-12-27&q=bank", "/api/export"} {
		c.scripted(reader.Token, "GET", path, "", 200, "")
	}
	// Who am I, and what may this key do?
	var me struct {
		User string
		Key  *struct {
			Name  string
			Write bool
		}
	}
	if err := json.Unmarshal(c.scripted(reader.Token, "GET", "/api/session", "", 200, ""), &me); err != nil || me.User != "morgan" || me.Key == nil || me.Key.Name != "Home Assistant" || me.Key.Write {
		t.Fatalf("session of a key: %+v", me)
	}
	admin.call(200, "GET", "/api/session", "", &me)
	if me.Key != nil {
		t.Fatalf("a browser is no key: %+v", me.Key)
	}

	// Writing needs the key that may.
	for _, change := range [][3]string{{"POST", "/api/entries", cola}, {"PUT", "/api/entries/1", cola}, {"DELETE", "/api/entries/1", ""},
		{"POST", "/api/workouts", upperBody}, {"POST", "/api/measurements", weight("2026-12-27", "07:00", "80")}, {"PUT", "/api/goals/2026-12-01", `{"kcal":2000}`}} {
		c.scripted(reader.Token, change[0], change[1], change[2], 403, "key_read_only")
	}
	var entry Entry
	if err := json.Unmarshal(c.scripted(writer.Token, "POST", "/api/entries", cola, 201, ""), &entry); err != nil {
		t.Fatal(err)
	}
	var workout Workout
	if err := json.Unmarshal(c.scripted(writer.Token, "POST", "/api/workouts", upperBody, 201, ""), &workout); err != nil {
		t.Fatal(err)
	}
	c.scripted(writer.Token, "POST", "/api/measurements", weight("2026-12-27", "07:00", "80"), 201, "")
	c.scripted(writer.Token, "PUT", "/api/goals/2026-12-01", `{"kcal":2000}`, 200, "")
	c.scripted(writer.Token, "PUT", "/api/entries/"+itoa(entry.ID), strings.Replace(cola, "Cola", "Cola Zero", 1), 200, "")
	c.scripted(writer.Token, "DELETE", "/api/workouts/"+itoa(workout.ID), "", 204, "")
	c.scripted(writer.Token, "GET", today27, "", 200, "")
	// It all went into the diary the browser shows.
	admin.call(200, "GET", today27, "", &day)
	if len(day.Entries) != 2 || day.Entries[1].Name != "Cola Zero" || len(day.Workouts) != 0 || day.Goal == nil {
		t.Fatalf("the diary after the key wrote: %+v", day)
	}
	// The list says on which day a key was last used, not more.
	keys = admin.keys()
	today := time.Now().Format("2006-01-02")
	if keys[0].Used != today || keys[1].Used != today {
		t.Fatalf("last used: %+v, want %s", keys, today)
	}
}

func TestAKeyOpensTheDiaryAndNothingElse(t *testing.T) {
	admin, _ := adminOf(t, AISettings{}, appKey)
	key := admin.newKey("Agent", true, secret)
	c := admin.client
	for _, closed := range [][3]string{
		{"GET", "/api/keys", ""}, {"POST", "/api/keys", `{"name":"more","write":true,"current":"` + secret + `"}`}, {"DELETE", "/api/keys/1", ""},
		{"PUT", "/api/password", `{"current":"` + secret + `","new":"a third long password"}`}, {"PUT", "/api/account", `{"current":"` + secret + `","name":"eve"}`},
		{"DELETE", "/api/account", `{"current":"` + secret + `"}`}, {"DELETE", "/api/sessions/others", ""},
		{"GET", "/api/users", ""}, {"POST", "/api/users", `{"name":"eve","password":"` + secondSecret + `","admin":true}`},
		{"PUT", "/api/users/morgan", `{"password":"` + secondSecret + `"}`}, {"DELETE", "/api/users/morgan", ""},
		{"GET", "/api/admin/ai", ""}, {"PUT", "/api/admin/ai", `{}`}, {"DELETE", "/api/admin/ai", ""}, {"POST", "/api/admin/ai/test", `{}`}, {"GET", "/api/admin/usage?today=2026-12-27", ""},
		{"GET", "/api/ai", ""}, {"POST", "/api/estimates", ""}, {"POST", "/api/workout-estimates", ""}, {"POST", "/api/products", ""},
		{"POST", "/api/import", `{}`}, {"PUT", "/api/language", `{"language":"de"}`}, {"PUT", "/api/basics", `{"height":180}`},
		{"GET", "/api/avatar", ""}, {"PUT", "/api/avatar", "x"}, {"DELETE", "/api/avatar", ""},
	} {
		c.scripted(key.Token, closed[0], closed[1], closed[2], 403, "key_forbidden")
	}
	// Nothing of it happened.
	if keys := admin.keys(); len(keys) != 1 {
		t.Fatalf("keys: %+v", keys)
	}
	admin.want(204, "POST", "/api/logout", "")
	admin.want(204, "POST", "/api/login", asMorgan)

	// Without a key, with a wrong one or with something that only looks like one, nobody is signed in.
	c.scripted("", "GET", today27, "", 401, "")
	for _, wrong := range []string{"ffd_" + strings.Repeat("A", 26), key.Token + "x", key.Token[:len(key.Token)-1], strings.ToLower(key.Token), "ffd_"} {
		c.scripted(wrong, "GET", today27, "", 401, "key_invalid")
	}
	// A key counts only where a key belongs.
	if status, _ := c.script("", "GET", today27+"?key="+key.Token, ""); status != 401 {
		t.Fatalf("a key in the address was taken: %d", status)
	}
	request, _ := http.NewRequest("GET", c.base+today27, nil)
	request.Header.Set("Authorization", "Basic "+key.Token)
	if response, err := http.DefaultClient.Do(request); err != nil || response.StatusCode != 401 {
		t.Fatalf("a key sent as something else was taken: %v %v", response, err)
	}
	// A wrong key is not made up for by a session: whoever sends a key is that key.
	request, _ = http.NewRequest("PUT", c.base+"/api/language", strings.NewReader(`{"language":"de"}`))
	request.Header.Set("Authorization", "Bearer "+key.Token)
	response, err := admin.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 403 {
		t.Fatalf("a session beside a key lifted its limits: %d", response.StatusCode)
	}
}

func TestMakingAKeyAsksForThePassword(t *testing.T) {
	admin, _ := adminOf(t, AISettings{}, appKey)
	jordan := admin.join("jordan", secondSecret)
	for _, body := range []string{`{"name":"Agent","write":true}`, `{"name":"Agent","write":true,"current":"wrong"}`, `{"name":"Agent","write":true,"current":"` + secret + `"}`} {
		jordan.refused("POST", "/api/keys", body, "password_wrong") // a session somebody else got hold of makes no key
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", 61), "two\nlines"} {
		body, _ := json.Marshal(map[string]any{"name": name, "current": secondSecret})
		jordan.refused("POST", "/api/keys", string(body), "key_name_invalid")
	}
	hers := jordan.newKey("Kurzbefehl", false, secondSecret)
	mine := admin.newKey("Home Assistant", true, secret) // the account of the configuration can make one too

	// Everybody sees and deletes only their own.
	if keys := jordan.keys(); len(keys) != 1 || keys[0].ID != hers.ID {
		t.Fatalf("keys of jordan: %+v", keys)
	}
	jordan.want(404, "DELETE", "/api/keys/"+itoa(mine.ID), "")
	admin.want(404, "DELETE", "/api/keys/"+itoa(hers.ID), "")
	c := admin.client
	c.scripted(mine.Token, "GET", today27, "", 200, "")

	// A deleted key is over at once.
	jordan.want(204, "DELETE", "/api/keys/"+itoa(hers.ID), "")
	c.scripted(hers.Token, "GET", today27, "", 401, "key_invalid")
	if keys := jordan.keys(); len(keys) != 0 {
		t.Fatalf("keys after deleting: %+v", keys)
	}
	// There is an end to how many one person keeps.
	for n := range maxKeys {
		jordan.newKey("Key "+itoa(int64(n)), false, secondSecret)
	}
	var full struct{ Code string }
	jordan.call(409, "POST", "/api/keys", `{"name":"one more","current":"`+secondSecret+`"}`, &full)
	if full.Code != "keys_full" {
		t.Fatalf("too many keys: %+v", full)
	}
}

func TestAKeyFollowsItsAccount(t *testing.T) {
	admin, store := adminOf(t, AISettings{}, appKey)
	jordan := admin.join("jordan", secondSecret)
	jordan.want(201, "POST", "/api/entries", oats)
	key := jordan.newKey("Agent", true, secondSecret)
	c := admin.client

	// A new password ends the sessions, not the keys: they are ended one by one.
	jordan.want(204, "PUT", "/api/password", `{"current":"`+secondSecret+`","new":"a third long password"}`)
	c.scripted(key.Token, "GET", today27, "", 200, "")
	// A new name takes the key along with the diary.
	jordan.want(204, "PUT", "/api/account", `{"current":"a third long password","name":"harper"}`)
	var day Day
	if err := json.Unmarshal(c.scripted(key.Token, "GET", today27, "", 200, ""), &day); err != nil || len(day.Entries) != 1 {
		t.Fatalf("the diary behind the key after the new name: %+v", day)
	}
	// An account that cannot sign in has no keys that work, and gets them back with a password.
	if _, err := store.exec("UPDATE users SET password_hash = '' WHERE name = 'harper'"); err != nil {
		t.Fatal(err)
	}
	c.scripted(key.Token, "GET", today27, "", 401, "key_invalid")
	admin.want(204, "PUT", "/api/users/harper", `{"password":"`+secondSecret+`"}`)
	c.scripted(key.Token, "GET", today27, "", 200, "")
	// Deleting the account deletes its keys, so that nobody who takes the name later is reached by them.
	admin.want(204, "DELETE", "/api/users/harper", "")
	c.scripted(key.Token, "GET", today27, "", 401, "key_invalid")
	admin.want(201, "POST", "/api/users", `{"name":"harper","password":"`+secondSecret+`"}`)
	c.scripted(key.Token, "GET", today27, "", 401, "key_invalid")
	var left int
	if err := store.queryRow("SELECT COUNT(*) FROM access_keys").Scan(&left); err != nil || left != 0 {
		t.Fatalf("keys left behind: %d %v", left, err)
	}
}

func TestKeysBehindALoginProxyNeedNoPassword(t *testing.T) {
	store := openTestStore(t)
	c := serve(t, store, Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}, AISettings{})
	c.user = "jordan"
	var key keyInfo
	c.do("POST", "/api/keys", `{"name":"Agent","write":true}`, 201, &key)
	c.do("POST", "/api/entries", oats, 201, nil)
	// The proxy let a request through without naming anybody: the key says whose diary it is.
	var day Day
	if err := json.Unmarshal(c.scripted(key.Token, "GET", today27, "", 200, ""), &day); err != nil || len(day.Entries) != 1 {
		t.Fatalf("day: %+v", day)
	}
	// through sends what a proxy would pass on: whom it signed in, and an Authorization header.
	through := func(authorization string) (int, Day) {
		t.Helper()
		request, _ := http.NewRequest("GET", c.base+today27, nil)
		request.Header.Set("Remote-User", "morgan")
		request.Header.Set("Authorization", authorization)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var day Day
		_ = json.NewDecoder(response.Body).Decode(&day)
		return response.StatusCode, day
	}
	// Where the proxy names somebody and there is a key as well, the key decides.
	if status, day := through("Bearer " + key.Token); status != 200 || len(day.Entries) != 1 {
		t.Fatalf("the key did not decide: %d %+v", status, day)
	}
	// Any other Authorization belongs to the proxy and is none of the app's business.
	for _, theirs := range []string{"Basic bW9yZ2FuOng=", "Bearer eyJhbGciOiJIUzI1NiJ9.e30.x", "Basic " + key.Token} {
		if status, day := through(theirs); status != 200 || len(day.Entries) != 0 {
			t.Fatalf("%s got in the way: %d %+v", theirs, status, day)
		}
	}

	// The same database with the own login: a diary now needs an account, and so does its key.
	loginDelay = time.Millisecond
	own := newBrowser(serve(t, withAdmin(t, store, "morgan", secret), Auth{}, AISettings{}))
	own.client.scripted(key.Token, "GET", today27, "", 401, "key_invalid")
	own.want(204, "POST", "/api/login", asMorgan)
	own.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	own.client.scripted(key.Token, "GET", today27, "", 200, "")
}

func TestEveryRouteOfAKeyExists(t *testing.T) {
	// A pattern in the list that the server does not know would be a right nobody can use, most likely a typo.
	admin, _ := adminOf(t, AISettings{}, appKey)
	key := admin.newKey("Agent", true, secret)
	for pattern := range keyRoutes {
		method, path, _ := strings.Cut(pattern, " ")
		path = strings.NewReplacer("{day}", "2026-12-27", "{id}", "999999").Replace(path)
		if status, raw := admin.client.script(key.Token, method, path, ""); status == 403 || status == 405 || (status == 404 && !strings.Contains(string(raw), "not found")) {
			t.Errorf("%s: %d %s", pattern, status, raw)
		}
	}
}

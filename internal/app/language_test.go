package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type spoken struct{ User, Language string }

func TestEverybodyChoosesTheirOwnLanguage(t *testing.T) {
	c := newClient(t) // behind a login proxy there is no account, the choice is kept all the same
	var me spoken
	c.do("GET", "/api/session", "", 200, &me)
	if me != (spoken{"morgan", ""}) {
		t.Fatalf("nobody chose yet, the interface decides by the browser: %+v", me)
	}
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil)
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil) // choosing the same again is not an error
	c.do("GET", "/api/session", "", 200, &me)
	if me.Language != "de" {
		t.Fatalf("session %+v", me)
	}
	c.user = "jordan"
	c.do("GET", "/api/session", "", 200, &me)
	if me != (spoken{"jordan", ""}) {
		t.Fatalf("the choice of one person reached another: %+v", me)
	}
	c.do("PUT", "/api/language", `{"language":"en"}`, 204, nil)
	c.user = "morgan"
	c.do("GET", "/api/session", "", 200, &me)
	if me.Language != "de" {
		t.Fatalf("session %+v", me)
	}
	c.do("PUT", "/api/language", `{"language":""}`, 204, nil) // back to what the browser asks for
	c.do("GET", "/api/session", "", 200, &me)
	if me.Language != "" {
		t.Fatalf("session %+v", me)
	}
}

func TestUnknownLanguagesAreRefused(t *testing.T) {
	c := newClient(t)
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil)
	for _, body := range []string{`{"language":"tlh"}`, `{"language":"DE"}`, `{"language":"de-DE"}`, `{"language":5}`, `{}x`, ``} {
		var problem struct{ Code string }
		c.do("PUT", "/api/language", body, 400, &problem)
		if strings.Contains(body, `"language":"`) && problem.Code != "language_invalid" {
			t.Fatalf("%s: code %q", body, problem.Code)
		}
	}
	var me spoken
	c.do("GET", "/api/session", "", 200, &me)
	if me.Language != "de" {
		t.Fatalf("a refused choice changed something: %+v", me)
	}
	c.user = ""
	c.do("PUT", "/api/language", `{"language":"en"}`, 401, nil)
}

func TestTheLanguageBelongsToTheAccount(t *testing.T) {
	admin, phone, laptop, store := twoDevices(t)
	phone.want(204, "PUT", "/api/language", `{"language":"de"}`)
	var me spoken
	laptop.call(200, "GET", "/api/session", "", &me)
	if me != (spoken{"jordan", "de"}) {
		t.Fatalf("the other device does not follow: %+v", me)
	}
	var export Export
	phone.call(200, "GET", "/api/export", "", &export)
	if export.Language != "de" {
		t.Fatalf("export %+v", export)
	}
	phone.want(204, "PUT", "/api/account", `{"current":"`+secondSecret+`","name":"robin"}`)
	laptop.call(200, "GET", "/api/session", "", &me)
	if me != (spoken{"robin", "de"}) {
		t.Fatalf("the new name lost the language: %+v", me)
	}
	admin.want(204, "DELETE", "/api/users/robin", "")
	if language, err := store.Language("robin"); err != nil || language != "" {
		t.Fatalf("a deleted account left its language behind: %q, %v", language, err)
	}
	// A choice taken back leaves nothing behind: whatever is stored under a name keeps others from taking that name.
	admin.want(204, "PUT", "/api/language", `{"language":"de"}`)
	admin.want(204, "PUT", "/api/language", `{"language":""}`)
	var kept int
	if err := store.queryRow("SELECT COUNT(*) FROM preferences").Scan(&kept); err != nil || kept != 0 {
		t.Fatalf("%d choices are still stored, %v", kept, err)
	}
}

func TestTheModelWritesInTheLanguageOfThePerson(t *testing.T) {
	p := newProvider(t, meal)
	c := newClient(t, p.settings(t, `{}`))
	text := func() string {
		return p.body["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	c.estimate(nil, map[string]string{"hint": "Tasse Kaffee", "language": "de"}, 200, nil)
	if got := text(); !strings.Contains(got, `"name" and "note" in German`) || !strings.Contains(got, "usual portions in Germany") {
		t.Fatalf("food, German: %s", got)
	}
	// Without a language, and with one the server does not know, the model writes English and assumes no country.
	for _, language := range []string{"", "tlh"} {
		c.estimate(nil, map[string]string{"hint": "cup of coffee", "language": language}, 200, nil)
		if got := text(); !strings.Contains(got, `"name" and "note" in English`) || strings.Contains(got, "German") {
			t.Fatalf("food, %q: %s", language, got)
		}
	}
	p.answer = session
	c.upload("/api/workout-estimates", nil, map[string]string{"hint": "Crosstrainer", "language": "de"}, 200, nil)
	if got := text(); !strings.Contains(got, `"name" and "note" in German`) {
		t.Fatalf("workout, German: %s", got)
	}
	c.upload("/api/workout-estimates", nil, map[string]string{"hint": "cross trainer"}, 200, nil)
	if got := text(); !strings.Contains(got, `"name" and "note" in English`) || strings.Contains(got, "German") {
		t.Fatalf("workout, English: %s", got)
	}
}

// The interface offers what lies in ui/src/locales; a language the server does not know could be chosen but not kept.
func TestServerKnowsEveryLanguageOfTheInterface(t *testing.T) {
	files, err := filepath.Glob(root + "ui/src/locales/*.ts")
	if err != nil || len(files) == 0 {
		t.Fatalf("no languages found: %v", err)
	}
	var offered, known []string
	for _, file := range files {
		offered = append(offered, strings.TrimSuffix(filepath.Base(file), ".ts"))
	}
	for code := range languages {
		known = append(known, code)
	}
	slices.Sort(known)
	if !slices.Equal(offered, known) {
		t.Fatalf("interface %v, server %v", offered, known)
	}
	if _, err := os.Stat(root + "ui/src/locales/" + defaultLanguage + ".ts"); err != nil {
		t.Fatal(err)
	}
}

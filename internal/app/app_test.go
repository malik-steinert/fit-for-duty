package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"
)

type client struct {
	t    *testing.T
	base string
	user string
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(testDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

const appKey = "an app key of at least 32 characters"

func serve(t *testing.T, store *Store, auth Auth, ai AISettings) client {
	t.Helper()
	return serveSealed(t, store, auth, ai, appKey)
}

// serveSealed starts a server with the given app key, or without one.
func serveSealed(t *testing.T, store *Store, auth Auth, ai AISettings, key string) client {
	t.Helper()
	if err := auth.prepare(store); err != nil {
		t.Fatal(err)
	}
	sealer, err := newSealer(key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewApp(store, auth, ai, sealer, ProductSettings{}))
	t.Cleanup(server.Close)
	return client{t, server.URL, "morgan"}
}

// newClient runs without AI unless settings are given.
func newClient(t *testing.T, ai ...AISettings) client {
	t.Helper()
	proxy := Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	return serve(t, openTestStore(t), proxy, append(ai, AISettings{})[0])
}

func (c client) do(method, path, body string, wantStatus int, out any) {
	c.t.Helper()
	request, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if c.user != "" {
		request.Header.Set("Remote-User", c.user)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.StatusCode, wantStatus, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%v in %s", err, raw)
		}
	}
}

const oats = `{"day":"2026-12-27","time":"08:10","name":"Haferflocken","amount":80,"unit":"g","kcal":298,"protein":10.8,"carbs":47,"fat":5.6}`

func TestSavedEntryAppearsOnItsDay(t *testing.T) {
	c := newClient(t)
	var saved Entry
	c.do("POST", "/api/entries", oats, 201, &saved)

	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Entries) != 1 || day.Entries[0].ID != saved.ID || day.Entries[0].Name != "Haferflocken" || *day.Entries[0].Amount != 80 {
		t.Fatalf("got %+v", day)
	}
	if day.Total.Kcal != 298 || *day.Total.Protein != 10.8 {
		t.Fatalf("total %+v", day.Total)
	}
	var other Day
	c.do("GET", "/api/days/2026-12-26", "", 200, &other)
	if len(other.Entries) != 0 {
		t.Fatalf("entry leaked into another day: %+v", other)
	}
}

func TestUnknownNutrientsAreCountedInsteadOfTreatedAsZero(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/entries", oats, 201, nil)
	c.do("POST", "/api/entries", `{"day":"2026-12-27","time":"13:00","name":"Kantine","kcal":700}`, 201, nil)
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if day.Total.Kcal != 998 || *day.Total.Protein != 10.8 || day.Total.MissingProtein != 1 {
		t.Fatalf("total %+v", day.Total)
	}

	c.do("POST", "/api/entries", `{"day":"2026-12-26","time":"13:00","name":"Kantine","kcal":700}`, 201, nil)
	c.do("GET", "/api/days/2026-12-26", "", 200, &day)
	if day.Total.Protein != nil {
		t.Fatalf("protein must stay unknown, got %v", *day.Total.Protein)
	}
}

const cola = `{"day":"2026-12-27","time":"15:00","name":"Cola","amount":330,"unit":"ml","kcal":139,"protein":0,"carbs":35,"sugar":35,"fat":0,"caffeine":33}`

func TestSugarAndCaffeineAreKeptAndSummedLikeTheOtherNutrients(t *testing.T) {
	c := newClient(t)
	var saved Entry
	c.do("POST", "/api/entries", cola, 201, &saved)
	c.do("POST", "/api/entries", oats, 201, nil) // says nothing about sugar or caffeine
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if day.Entries[0].Sugar != nil || day.Entries[0].Caffeine != nil || *day.Entries[1].Sugar != 35 || *day.Entries[1].Caffeine != 33 {
		t.Fatalf("entries %+v", day.Entries)
	}
	if total := day.Total; *total.Sugar != 35 || total.MissingSugar != 1 || *total.Caffeine != 33 || total.MissingCaffeine != 1 {
		t.Fatalf("total %+v", total)
	}

	c.do("PUT", "/api/entries/"+itoa(saved.ID), strings.Replace(cola, `"caffeine":33`, `"caffeine":0`, 1), 200, &saved)
	if *saved.Caffeine != 0 || *saved.Sugar != 35 {
		t.Fatalf("zero is a value and must not turn into unknown: %+v", saved)
	}
	var found []Entry
	c.do("GET", "/api/suggestions?today=2026-12-28&q=cola", "", 200, &found)
	if len(found) != 1 || *found[0].Sugar != 35 || *found[0].Caffeine != 0 {
		t.Fatalf("suggestions %+v", found)
	}

	c.do("POST", "/api/entries", `{"day":"2026-12-27","time":"16:00","name":"Bonbon","kcal":20,"sugar":5}`, 201, nil) // carbs unknown
	for name, body := range map[string]string{
		"more sugar than carbs": strings.Replace(cola, `"sugar":35`, `"sugar":36`, 1),
		"negative sugar":        strings.Replace(cola, `"sugar":35`, `"sugar":-1`, 1),
		"negative caffeine":     strings.Replace(cola, `"caffeine":33`, `"caffeine":-1`, 1),
		"absurd caffeine":       strings.Replace(cola, `"caffeine":33`, `"caffeine":5001`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			c.t = t
			c.do("POST", "/api/entries", body, 400, nil)
		})
	}
}

func TestEntryCanBeCorrectedAndDeleted(t *testing.T) {
	c := newClient(t)
	var saved Entry
	c.do("POST", "/api/entries", oats, 201, &saved)
	path := "/api/entries/" + itoa(saved.ID)
	c.do("PUT", path, strings.Replace(oats, `"kcal":298`, `"kcal":310`, 1), 200, nil)
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Entries) != 1 || day.Total.Kcal != 310 {
		t.Fatalf("got %+v", day)
	}
	c.do("DELETE", path, "", 204, nil)
	c.do("DELETE", path, "", 404, nil)
}

func TestInvalidEntriesAreRejected(t *testing.T) {
	c := newClient(t)
	for name, body := range map[string]string{
		"empty name":     strings.Replace(oats, "Haferflocken", "  ", 1),
		"negative":       strings.Replace(oats, `"kcal":298`, `"kcal":-1`, 1),
		"absurd energy":  strings.Replace(oats, `"kcal":298`, `"kcal":1e9`, 1),
		"missing energy": `{"day":"2026-12-27","time":"08:10","name":"Tee"}`,
		"bad day":        strings.Replace(oats, "2026-12-27", "2026-02-30", 1),
		"bad time":       strings.Replace(oats, "08:10", "25:10", 1),
		"bad unit":       strings.Replace(oats, `"unit":"g"`, `"unit":"cup"`, 1),
		"unknown field":  strings.Replace(oats, `"fat"`, `"fett"`, 1),
		"not json":       "{",
		"control char":   strings.Replace(oats, "Haferflocken", `Hafer\u0000flocken`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			c.t = t
			c.do("POST", "/api/entries", body, 400, nil)
		})
	}
}

func TestPeopleOnlySeeTheirOwnEntries(t *testing.T) {
	morgan := newClient(t)
	var saved Entry
	morgan.do("POST", "/api/entries", oats, 201, &saved)
	jordan := morgan
	jordan.user = "jordan"
	var day Day
	jordan.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Entries) != 0 {
		t.Fatalf("foreign entries visible: %+v", day.Entries)
	}
	jordan.do("PUT", "/api/entries/"+itoa(saved.ID), oats, 404, nil)
	jordan.do("DELETE", "/api/entries/"+itoa(saved.ID), "", 404, nil)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

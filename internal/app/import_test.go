package app

import (
	"encoding/base64"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
)

// diary fills the account of the client with something of everything an export holds.
func diary(t *testing.T, c client) {
	t.Helper()
	c.do("POST", "/api/entries", oats, 201, nil)
	c.do("POST", "/api/entries", cola, 201, nil)
	c.do("POST", "/api/entries", strings.Replace(cola, "2026-12-27", "2025-01-02", 1), 201, nil)
	c.do("PUT", "/api/goals/2026-12-01", `{"kcal":2000,"protein":120}`, 200, nil)
	c.do("PUT", "/api/goals/2026-12-20", `{"kcal":2150.5}`, 200, nil)
	c.do("POST", "/api/workouts", upperBody, 201, nil)
	c.do("POST", "/api/workouts", visit("2026-12-21", `,"ended":"08:05","kcal":412`), 201, nil)
	c.do("POST", "/api/measurements", weight("2026-12-20", "07:00", "80.4"), 201, nil)
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:10", "79.9"), 201, nil)
	c.do("POST", "/api/measurements", taken("2026-12-28", "07:00", "blood_pressure", "124/81"), 201, nil)
	c.do("POST", "/api/measurements", taken("2026-12-28", "07:00", "resting_pulse", "58"), 201, nil)
	c.do("PUT", "/api/basics", `{"height":181.5,"born":1986,"sex":"m","activity":"mixed"}`, 204, nil)
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil)
	if got, raw := c.send("PUT", "/api/avatar", picture(t, 64, 10, false)); got.StatusCode != 204 {
		t.Fatalf("picture: %d %s", got.StatusCode, raw)
	}
}

func (c client) export() (Export, []byte) {
	c.t.Helper()
	got, raw := c.send("GET", "/api/export", nil)
	var export Export
	if err := json.Unmarshal(raw, &export); err != nil || got.StatusCode != 200 {
		c.t.Fatalf("export: %d %v", got.StatusCode, err)
	}
	return export, raw
}

// take sends a file to be read in, or only to be looked at.
func (c client) take(file []byte, onlyLook bool, wantStatus int) (result Imported, refused struct{ Code, Detail string }) {
	c.t.Helper()
	path := "/api/import"
	if onlyLook {
		path += "?check=1"
	}
	got, raw := c.send("POST", path, file, "Content-Type", "application/json")
	if got.StatusCode != wantStatus {
		c.t.Fatalf("import: status %d, want %d: %s", got.StatusCode, wantStatus, raw)
	}
	if wantStatus == 200 {
		if err := json.Unmarshal(raw, &result); err != nil {
			c.t.Fatal(err)
		}
	} else {
		_ = json.Unmarshal(raw, &refused)
	}
	return result, refused
}

// content is an export without what differs between two accounts that hold the same: who, when, and the numbers the
// database gave the rows.
func content(export Export) string {
	export.User, export.Exported = "", ""
	if export.Picture != "" { // encoded anew on the way in, so its bytes may differ
		export.Picture = "a picture"
	}
	for i := range export.Entries {
		export.Entries[i].ID = 0
	}
	for i := range export.Workouts {
		export.Workouts[i].ID = 0
	}
	for i := range export.Measurements {
		export.Measurements[i].ID = 0
	}
	raw, _ := json.Marshal(export)
	return string(raw)
}

func TestAnExportReadInElsewhereGivesTheSameDiary(t *testing.T) {
	c := newClient(t)
	diary(t, c)
	theirs, file := c.export()
	if theirs.Format != 2 || len(theirs.Measurements) != 4 || theirs.Measurements[2].Lower == nil || *theirs.Measurements[2].Lower != 81 {
		t.Fatalf("an export says which format it has: %d", theirs.Format)
	}

	c.user = "jordan"
	empty, _ := c.export()
	// Looking first: what would come, and nothing is written.
	seen, _ := c.take(file, true, 200)
	want := Imported{From: "morgan", Exported: theirs.Exported, Entries: Tally{New: 3}, Workouts: Tally{New: 2}, Measurements: Tally{New: 4}, Goals: Tally{New: 2},
		Settings: []string{"language", "height", "born", "sex", "activity", "picture"}}
	if got, _ := json.Marshal(seen); string(got) != string(must(json.Marshal(want))) {
		t.Fatalf("looked at:\n%s\nwant\n%s", got, must(json.Marshal(want)))
	}
	if still, _ := c.export(); content(still) != content(empty) {
		t.Fatalf("looking wrote something: %s", content(still))
	}

	done, _ := c.take(file, false, 200)
	want.Saved = true
	if got, _ := json.Marshal(done); string(got) != string(must(json.Marshal(want))) {
		t.Fatalf("read in:\n%s", got)
	}
	mine, _ := c.export()
	if mine.User != "jordan" || content(mine) != content(theirs) {
		t.Fatalf("the diary differs after the import:\n%s\nwant\n%s", content(mine), content(theirs))
	}
	// What the server works out is there too, not only what was stored: the workout burned something, the day adds up.
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if day.Total.Entries != 2 || len(day.Workouts) != 1 || day.Workouts[0].Burned == nil || day.Goal == nil || !near(day.Goal.Kcal, 2150.5) {
		t.Fatalf("the day after the import: %+v", day)
	}

	// A second time changes nothing: everything is known.
	again, _ := c.take(file, false, 200)
	if again.Entries != (Tally{Known: 3}) || again.Workouts != (Tally{Known: 2}) || again.Measurements != (Tally{Known: 4}) || again.Goals != (Tally{Known: 2}) ||
		len(again.Settings) != 0 || !again.Saved {
		t.Fatalf("second import: %+v", again)
	}
	if twice, _ := c.export(); content(twice) != content(theirs) {
		t.Fatal("the second import changed the diary")
	}
	// And the diary it came from is as it was.
	c.user = "morgan"
	if after, _ := c.export(); content(after) != content(theirs) {
		t.Fatal("the import of jordan changed the diary of morgan")
	}
}

func must(raw []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return raw
}

func TestAnImportOnlyAddsWhatIsMissing(t *testing.T) {
	c := newClient(t)
	diary(t, c)
	c.do("POST", "/api/entries", cola, 201, nil) // a second cola at the same minute, as alike as two can be
	_, file := c.export()

	c.user = "jordan"
	c.do("POST", "/api/entries", cola, 201, nil)                                   // one of the two is here already
	c.do("POST", "/api/entries", strings.Replace(oats, "298", "301", 1), 201, nil) // nearly the oats of the file, but not them
	var own Workout
	c.do("POST", "/api/workouts", upperBody, 201, &own)
	c.do("POST", "/api/workouts", strings.Replace(visit("2026-12-21", `,"ended":"08:05","kcal":412`), `"reps":8`, `"reps":9`, 1), 201, nil) // one set differs
	c.do("POST", "/api/measurements", weight("2026-12-20", "07:00", "80.4"), 201, nil)
	c.do("PUT", "/api/goals/2026-12-01", `{"kcal":1800}`, 200, nil) // her own goal from the same day
	c.do("PUT", "/api/basics", `{"height":168,"sex":"f"}`, 204, nil)
	before, _ := c.export()

	done, _ := c.take(file, false, 200)
	if done.Entries != (Tally{New: 3, Known: 1}) || done.Workouts != (Tally{New: 1, Known: 1}) || done.Measurements != (Tally{New: 3, Known: 1}) ||
		done.Goals != (Tally{New: 1, Known: 1}) || strings.Join(done.Settings, " ") != "language born activity picture" {
		t.Fatalf("merged: %+v", done)
	}
	after, _ := c.export()
	colas := 0
	for _, entry := range after.Entries {
		if entry.Name == "Cola" && entry.Day == "2026-12-27" {
			colas++
		}
	}
	if len(after.Entries) != len(before.Entries)+3 || colas != 2 || len(after.Workouts) != 3 || len(after.Measurements) != 4 {
		t.Fatalf("after merging: %d entries with %d colas, %d workouts, %d measurements", len(after.Entries), colas, len(after.Workouts), len(after.Measurements))
	}
	// What was hers stays hers: the goal of that day, height and sex.
	if len(after.Goals) != 2 || !near(after.Goals[0].Kcal, 1800) || after.Goals[0].Protein != nil || !near(after.Height, 168) || after.Sex != "f" ||
		after.Born == nil || *after.Born != 1986 || after.Activity != "mixed" || after.Language != "de" || after.Picture == "" {
		t.Fatalf("settings after merging: goals %+v, %+v", after.Goals, after)
	}
	// Her workout was not touched, and a picture she has is kept.
	var same Workout
	c.do("GET", "/api/days/2026-12-27", "", 200, &struct{ Workouts []*Workout }{[]*Workout{&same}})
	if same.ID != own.ID {
		t.Fatalf("her own workout was replaced: %d, was %d", same.ID, own.ID)
	}
	if got, _ := c.send("PUT", "/api/avatar", picture(t, 64, 200, false)); got.StatusCode != 204 {
		t.Fatal("new picture")
	}
	hers, _ := c.export()
	if done, _ := c.take(file, false, 200); len(done.Settings) != 0 {
		t.Fatalf("settings that were set were offered again: %v", done.Settings)
	}
	if kept, _ := c.export(); kept.Picture != hers.Picture {
		t.Fatal("the import replaced her picture")
	}
}

func TestAFileWithAMistakeIsNotReadInAtAll(t *testing.T) {
	c := newClient(t)
	diary(t, c)
	good, _ := c.export()
	c.user = "jordan"
	empty, _ := c.export()

	spoil := func(change func(*Export)) []byte {
		var file Export
		if err := json.Unmarshal(must(json.Marshal(good)), &file); err != nil {
			t.Fatal(err)
		}
		change(&file)
		return must(json.Marshal(file))
	}
	for where, file := range map[string][]byte{
		"entry 3":       spoil(func(e *Export) { e.Entries[2].Kcal = nil }),
		"entry 1":       spoil(func(e *Export) { e.Entries[0].Day = "2026-02-30" }),
		"workout 2":     spoil(func(e *Export) { e.Workouts[1].Sets = nil }),
		"workout 1":     spoil(func(e *Export) { e.Workouts[0].Sets[1].Kind = "yoga" }),
		"measurement 2": spoil(func(e *Export) { e.Measurements[1].Value = 3 }),
		"measurement 3": spoil(func(e *Export) { e.Measurements[2].Lower = nil }), // half a blood pressure
		"measurement 4": spoil(func(e *Export) { e.Measurements[3].Kind = "mood" }),
		"goal 1":        spoil(func(e *Export) { e.Goals[0].Kcal = nil }),
		"goal 2":        spoil(func(e *Export) { e.Goals[1].ValidFrom = e.Goals[0].ValidFrom }), // two goals from one day
		"height":        spoil(func(e *Export) { *e.Height = 900 }),
		"born":          spoil(func(e *Export) { *e.Born = 2030 }),
		"sex":           spoil(func(e *Export) { e.Sex = "x" }),
		"activity":      spoil(func(e *Export) { e.Activity = "flying" }),
		"language":      spoil(func(e *Export) { e.Language = "tlh" }),
		"picture":       spoil(func(e *Export) { e.Picture = "data:image/jpeg;base64,AAAA" }),
		"picture ":      spoil(func(e *Export) { e.Picture = "https://example.org/me.jpg" }),
	} {
		for _, onlyLook := range []bool{true, false} {
			_, refused := c.take(file, onlyLook, 400)
			if refused.Code != "import_invalid" || !strings.HasPrefix(refused.Detail, strings.TrimSpace(where)) {
				t.Errorf("%s: %+v", where, refused)
			}
		}
	}
	if still, _ := c.export(); content(still) != content(empty) {
		t.Fatalf("a refused file left something behind: %s", content(still))
	}
}

func TestOnlyAnExportIsReadIn(t *testing.T) {
	c := newClient(t)
	for name, file := range map[string]string{"nothing": "", "text": "Liebes Tagebuch", "a list": "[]", "another object": `{"entries":[]}`,
		"cut off":     `{"exported":"2026-12-29T10:00:00.000Z","user":"morgan","entries":[{"day":"2026-12-27"`,
		"wrong types": `{"exported":"2026-12-29T10:00:00.000Z","user":"morgan","entries":{"day":"2026-12-27"}}`} {
		if _, refused := c.take([]byte(file), false, 400); refused.Code != "import_invalid" {
			t.Errorf("%s: %+v", name, refused)
		}
	}
	// A file of a later format is named as such, instead of being read as far as it is understood.
	if _, refused := c.take([]byte(`{"format":3,"exported":"2027-06-01T10:00:00.000Z","user":"morgan","entries":[]}`), false, 400); refused.Code != "import_newer" {
		t.Errorf("newer format: %+v", refused)
	}
	// One of an earlier format is read: what it does not know about is simply not in it.
	if done, _ := c.take([]byte(`{"format":1,"exported":"2026-12-29T10:00:00.000Z","user":"morgan","measurements":[`+weight("2026-12-27", "07:00", "80")+`]}`), false, 200); done.Measurements != (Tally{New: 1}) {
		t.Errorf("format 1: %+v", done)
	}
	// One from before the format had a number is the first format.
	if done, _ := c.take([]byte(`{"exported":"2026-12-01T10:00:00.000Z","user":"morgan","entries":[`+oats+`]}`), false, 200); done.Entries != (Tally{New: 1}) || done.From != "morgan" {
		t.Errorf("old export: %+v", done)
	}
	huge := `{"exported":"2026-12-29T10:00:00.000Z","user":"morgan","note":"` + strings.Repeat("x", maxImportBytes) + `"}`
	if _, refused := c.take([]byte(huge), false, 413); refused.Code != "import_too_large" {
		t.Errorf("too large: %+v", refused)
	}
	c.user = ""
	c.take([]byte(`{}`), false, 401)
}

func TestAFileDecidesNothingButTheDiary(t *testing.T) {
	store := openTestStore(t)
	c := serve(t, store, Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}, AISettings{})
	// Names the rows of another person by number, carries what only a model writes, and what only the server works out.
	file := `{"format":1,"exported":"2026-12-29T10:00:00.000Z","user":"jordan","admin":true,
		"entries":[{"id":1,"owner":"jordan","day":"2026-12-27","time":"08:10","name":"  Hafer   flocken ","kcal":298,"source":"ai","estimate":{"secret":"x"}}],
		"workouts":[{"id":1,"day":"2026-12-27","time":"07:00","name":"Lauf","estimate":{"secret":"x"},"burned":{"kcal":9999,"complete":true},
			"sets":[{"exercise":"Laufen","kind":"cardio","duration":1800}]}],
		"measurements":[{"id":1,"day":"2026-12-27","time":"07:00","kind":"weight","value":80}],
		"picture":"data:image/png;base64,` + base64.StdEncoding.EncodeToString(picture(t, 64, 10, true)) + `"}`
	c.user = "jordan"
	c.do("POST", "/api/entries", oats, 201, nil) // her row number 1
	c.user = "morgan"
	done, _ := c.take([]byte(file), false, 200)
	if done.Entries != (Tally{New: 1}) || done.Workouts != (Tally{New: 1}) || done.From != "jordan" {
		t.Fatalf("read in: %+v", done)
	}
	mine, raw := c.export()
	if len(mine.Entries) != 1 || mine.Entries[0].Name != "Hafer flocken" || mine.Entries[0].Unit != "g" || mine.Entries[0].Source != "ai" ||
		strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "9999") || !strings.HasPrefix(mine.Picture, "data:image/jpeg;base64,/9j/") {
		t.Fatalf("export after the import: %s", raw)
	}
	var kept int
	if err := store.queryRow("SELECT (SELECT COUNT(*) FROM entries WHERE estimate IS NOT NULL) + (SELECT COUNT(*) FROM workouts WHERE estimate IS NOT NULL)").Scan(&kept); err != nil || kept != 0 {
		t.Fatalf("what a model is said to have read was kept: %d %v", kept, err)
	}
	c.user = "jordan"
	if hers, _ := c.export(); len(hers.Entries) != 1 || hers.Entries[0].Name != "Haferflocken" || len(hers.Workouts) != 0 {
		t.Fatalf("the diary of jordan after the import of morgan: %+v", hers)
	}
}

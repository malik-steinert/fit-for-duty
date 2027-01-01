package app

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

const pullUps = `{"sets":[
	{"exercise":"Klimmzüge","kind":"strength","assist":30,"reps":15},
	{"exercise":"Dips","kind":"strength","assist":30,"reps":15},
	{"exercise":"Klimmzüge","kind":"strength","assist":30,"reps":12}]}`

func TestExercisesAreAddedToARunningWorkout(t *testing.T) {
	c := newClient(t)
	var first, grown Workout
	c.do("POST", "/api/workouts", `{"day":"2026-12-29","time":"18:10","name":"Crosstrainer","sets":[
		{"exercise":"Crosstrainer","kind":"cardio","duration":720,"kcal":130}]}`, 201, &first)
	path := "/api/workouts/" + itoa(first.ID) + "/sets"
	c.do("POST", path, pullUps, 200, &grown)
	if grown.ID != first.ID || grown.Name != "Crosstrainer" || grown.Time != "18:10" || grown.Source != "manual" || len(grown.Sets) != 4 {
		t.Fatalf("grown %+v", grown)
	}
	c.do("POST", path, `{"name":"  Oberkörper ","sets":[{"exercise":"Stretching","kind":"functional","duration":600}]}`, 200, &grown)
	var day Day
	c.do("GET", "/api/days/2026-12-29", "", 200, &day)
	if len(day.Workouts) != 1 || day.Workouts[0].Name != "Oberkörper" {
		t.Fatalf("one visit to the gym is one workout: %+v", day.Workouts)
	}
	var order []string
	for _, set := range day.Workouts[0].Sets {
		order = append(order, set.Exercise)
	}
	if got := strings.Join(order, ","); got != "Crosstrainer,Klimmzüge,Dips,Klimmzüge,Stretching" {
		t.Fatalf("what was added comes last, in its order: %s", got)
	}
	if b := day.Burned; b.Workouts != 1 || *b.Kcal != 130 || b.Missing != 1 {
		t.Fatalf("burned %+v", b)
	}

	// Nothing is added in halves, and nobody adds to the workout of somebody else.
	for _, body := range []string{`{"sets":[]}`, `{}`, `{"sets":[{"exercise":"Dips","kind":"strength","reps":0}]}`,
		`{"sets":[{"exercise":"Dips","kind":"strength","reps":8},{"exercise":"","kind":"strength"}]}`,
		`{"name":"` + strings.Repeat("x", 121) + `","sets":[{"exercise":"Dips","kind":"strength","reps":8}]}`,
		`{"day":"2026-12-30","sets":[{"exercise":"Dips","kind":"strength","reps":8}]}`, `{"estimate":[],"sets":[{"exercise":"Dips","kind":"strength","reps":8}]}`} {
		c.do("POST", path, body, 400, nil)
	}
	c.do("POST", "/api/workouts/999/sets", pullUps, 404, nil)
	c.do("POST", "/api/workouts/x/sets", pullUps, 404, nil)
	c.user = "jordan"
	c.do("POST", path, pullUps, 404, nil)
	c.user = "morgan"
	c.do("GET", "/api/days/2026-12-29", "", 200, &day)
	if len(day.Workouts[0].Sets) != 5 {
		t.Fatalf("a refused addition changed the workout: %d sets", len(day.Workouts[0].Sets))
	}

	many := `{"sets":[` + strings.TrimSuffix(strings.Repeat(`{"exercise":"Seilspringen","kind":"functional","reps":50},`, maxSets-5), ",") + `]}`
	c.do("POST", path, many, 200, &grown)
	if len(grown.Sets) != maxSets {
		t.Fatalf("%d sets", len(grown.Sets))
	}
	c.do("POST", path, `{"sets":[{"exercise":"Dips","kind":"strength","reps":8}]}`, 400, nil) // a workout holds 200 sets, however they arrive
}

func TestWhatAModelReadForAnAdditionIsKeptWithTheRest(t *testing.T) {
	store := openTestStore(t)
	c := serve(t, store, Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}, AISettings{})
	var first Workout
	c.do("POST", "/api/workouts", `{"day":"2026-12-29","time":"18:10","name":"Crosstrainer","sets":[{"exercise":"Crosstrainer","kind":"cardio","duration":720}]}`, 201, &first)
	path := "/api/workouts/" + itoa(first.ID) + "/sets"
	kept := func() (source, estimate string) {
		t.Helper()
		var raw *string
		if err := store.queryRow("SELECT source, estimate FROM workouts WHERE id = ?", first.ID).Scan(&source, &raw); err != nil {
			t.Fatal(err)
		}
		if raw != nil {
			estimate = strings.Join(strings.Fields(*raw), "")
		}
		return source, estimate
	}
	add := func(estimate string) {
		t.Helper()
		c.do("POST", path, `{"sets":[{"exercise":"Dips","kind":"strength","reps":8}]`+estimate+`}`, 200, nil)
	}
	add("")
	if source, estimate := kept(); source != "manual" || estimate != "" {
		t.Fatalf("typed in: %s, %q", source, estimate)
	}
	add(`,"estimate":{"name":"one"}`)
	if source, estimate := kept(); source != "ai" || estimate != `{"parts":[{"name":"one"}]}` {
		t.Fatalf("first reading: %s, %s", source, estimate)
	}
	add("") // typing something in afterwards does not forget what a model read before
	add(`,"estimate":{"name":"two"}`)
	if source, estimate := kept(); source != "ai" || estimate != `{"parts":[{"name":"one"},{"name":"two"}]}` {
		t.Fatalf("second reading: %s, %s", source, estimate)
	}

	// A workout that started with a reading keeps that one as the first part.
	var read Workout
	c.do("POST", "/api/workouts", `{"day":"2026-12-28","time":"07:00","name":"Abends","source":"ai","estimate":{"name":"zero"},"sets":[{"exercise":"Dips","kind":"strength","reps":8}]}`, 201, &read)
	first = read
	path = "/api/workouts/" + itoa(first.ID) + "/sets"
	add(`,"estimate":{"name":"one"}`)
	if _, estimate := kept(); estimate != `{"parts":[{"name":"zero"},{"name":"one"}]}` {
		t.Fatalf("readings %s", estimate)
	}
	// Readings are for looking at later; when they outgrow their column, the oldest ones go.
	big := `,"estimate":{"name":"` + strings.Repeat("x", 11000) + `"}`
	for range 7 {
		add(big)
	}
	if _, estimate := kept(); len(estimate) > maxEstimates || !strings.HasSuffix(estimate, `xx"}]}`) || strings.Contains(estimate, "zero") {
		t.Fatalf("%d bytes kept, starting with %.60s", len(estimate), estimate)
	}
}

func TestHelpFromAMachineIsNotWeightMoved(t *testing.T) {
	c := newClient(t)
	var saved Workout
	c.do("POST", "/api/workouts", `{"day":"2026-12-29","time":"18:25","name":"Klimmzüge",`+strings.TrimPrefix(pullUps, "{"), 201, &saved)
	set := saved.Sets[0]
	if set.Assist == nil || *set.Assist != 30 || set.Weight != nil || *set.Reps != 15 {
		t.Fatalf("set %+v", set)
	}
	var day Day
	c.do("GET", "/api/days/2026-12-29", "", 200, &day)
	if got := day.Workouts[0].Sets[2]; got.Assist == nil || *got.Assist != 30 || *got.Reps != 12 {
		t.Fatalf("read back %+v", got)
	}
	var known []Exercise
	c.do("GET", "/api/exercises?today=2026-12-30&q=klimm", "", 200, &known)
	if len(known) != 1 || len(known[0].Sets) != 2 || known[0].Sets[0].Assist == nil || *known[0].Sets[0].Assist != 30 {
		t.Fatalf("last time %+v", known)
	}
	var export Export
	c.do("GET", "/api/export", "", 200, &export)
	if got := export.Workouts[0].Sets[1]; got.Assist == nil || *got.Assist != 30 {
		t.Fatalf("export %+v", got)
	}
	for _, assist := range []string{"-1", "500.1", `"30"`} {
		c.do("POST", "/api/workouts", strings.Replace(`{"day":"2026-12-29","time":"18:25","name":"x","sets":[{"exercise":"Dips","kind":"strength","assist":30}]}`, `"assist":30`, `"assist":`+assist, 1), 400, nil)
	}
}

func TestTheModelIsToldAboutHelpAndAboutNotes(t *testing.T) {
	text := workoutPrompt("Klimmzüge", 0, "en")
	for _, part := range []string{`"assist_kg"`, "counterweight", "first set only", "superset"} {
		if !strings.Contains(text, part) {
			t.Fatalf("the prompt does not mention %q:\n%s", part, text)
		}
	}
	estimate, err := readWorkoutEstimate(`{"name":"Klimmzüge","kcal":null,"note":"","sets":[
		{"exercise":"Klimmzüge","kind":"strength","weight_kg":null,"assist_kg":30,"reps":15,"note":""}]}`)
	if err != nil || len(estimate.Sets) != 1 || estimate.Sets[0].Assist == nil || *estimate.Sets[0].Assist != 30 || estimate.Sets[0].Weight != nil {
		t.Fatalf("estimate %+v, %v", estimate, err)
	}
	if _, err := readWorkoutEstimate(`{"name":"x","sets":[{"exercise":"Dips","kind":"strength","assist_kg":900}]}`); err == nil {
		t.Fatal("an impossible counterweight was accepted")
	}
}

func TestWorkoutsOfOneVisitCanBeJoinedAfterwards(t *testing.T) {
	store := openTestStore(t)
	c := serve(t, store, Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}, AISettings{})
	post := func(body string) (w Workout) {
		t.Helper()
		c.do("POST", "/api/workouts", body, 201, &w)
		return w
	}
	cross := post(`{"day":"2026-12-29","time":"18:10","name":"Crosstrainer","note":"Intervalle","source":"ai","estimate":{"name":"a"},"sets":[{"exercise":"Crosstrainer","kind":"cardio","duration":720,"kcal":130}]}`)
	dips := post(`{"day":"2026-12-29","time":"18:25","name":"Dips","sets":[{"exercise":"Dips","kind":"strength","assist":30,"reps":15},{"exercise":"Dips","kind":"strength","assist":30,"reps":12}]}`)
	stretch := post(`{"day":"2026-12-29","time":"19:16","name":"Stretching","note":"kurz","source":"ai","estimate":{"name":"c"},"sets":[{"exercise":"Stretching","kind":"functional","duration":600}]}`)
	other := post(`{"day":"2026-12-28","time":"08:00","name":"Gestern","sets":[{"exercise":"Dips","kind":"strength","reps":5}]}`)

	// The later one goes into the earlier one, and the earlier one into a later one: the order of the clock decides.
	var joined Workout
	c.do("POST", "/api/workouts/"+itoa(stretch.ID)+"/join", `{"into":`+itoa(dips.ID)+`,"name":"Oberkörper"}`, 200, &joined)
	if joined.ID != dips.ID || joined.Name != "Oberkörper" || joined.Time != "18:25" || joined.Note != "kurz" || joined.Source != "ai" || len(joined.Sets) != 3 || joined.Sets[2].Exercise != "Stretching" {
		t.Fatalf("joined %+v", joined)
	}
	c.do("POST", "/api/workouts/"+itoa(cross.ID)+"/join", `{"into":`+itoa(dips.ID)+`}`, 200, &joined)
	if joined.ID != dips.ID || joined.Name != "Oberkörper" || joined.Time != "18:10" || joined.Note != "Intervalle · kurz" || len(joined.Sets) != 4 ||
		joined.Sets[0].Exercise != "Crosstrainer" || *joined.Sets[1].Reps != 15 || *joined.Sets[2].Reps != 12 || joined.Sets[3].Exercise != "Stretching" || joined.Kcal != nil {
		t.Fatalf("joined %+v", joined)
	}
	var day Day
	c.do("GET", "/api/days/2026-12-29", "", 200, &day)
	if len(day.Workouts) != 1 || day.Burned.Workouts != 1 || *day.Burned.Kcal != 130 || day.Burned.Missing != 1 {
		t.Fatalf("day %+v, burned %+v", day.Workouts, day.Burned)
	}
	var read string
	var left int
	if err := store.queryRow("SELECT estimate, (SELECT COUNT(*) FROM workout_sets WHERE workout_id NOT IN (SELECT id FROM workouts)) FROM workouts WHERE id = ?", dips.ID).Scan(&read, &left); err != nil ||
		strings.Join(strings.Fields(read), "") != `{"parts":[{"name":"a"},{"name":"c"}]}` || left != 0 {
		t.Fatalf("readings %s, %d sets without a workout, %v", read, left, err)
	}

	for _, body := range []string{`{"into":` + itoa(dips.ID) + `}`, `{"into":999}`, `{"into":` + itoa(other.ID) + `}`, `{}`, `{"into":"x"}`} {
		status := 400
		if strings.Contains(body, "999") {
			status = 404
		}
		c.do("POST", "/api/workouts/"+itoa(dips.ID)+"/join", body, status, nil) // itself, unknown, another day
	}
	c.do("POST", "/api/workouts/999/join", `{"into":`+itoa(dips.ID)+`}`, 404, nil)
	c.user = "jordan"
	mine := post(`{"day":"2026-12-29","time":"09:00","name":"Jordan","sets":[{"exercise":"Dips","kind":"strength","reps":5}]}`)
	c.do("POST", "/api/workouts/"+itoa(mine.ID)+"/join", `{"into":`+itoa(dips.ID)+`}`, 404, nil)
	c.do("POST", "/api/workouts/"+itoa(dips.ID)+"/join", `{"into":`+itoa(mine.ID)+`}`, 404, nil)
	c.user = "morgan"
	c.do("GET", "/api/days/2026-12-29", "", 200, &day)
	if len(day.Workouts) != 1 || len(day.Workouts[0].Sets) != 4 {
		t.Fatalf("a refused join changed something: %+v", day.Workouts)
	}
}

func TestJoinedWorkoutsAddUpWhatAWatchMeasured(t *testing.T) {
	c := newClient(t)
	post := func(time, kcal, setKcal string) (w Workout) {
		t.Helper()
		c.do("POST", "/api/workouts", `{"day":"2026-12-29","time":"`+time+`","name":"x"`+kcal+`,"sets":[{"exercise":"Lauf","kind":"cardio","duration":600`+setKcal+`}]}`, 201, &w)
		return w
	}
	join := func(from, into Workout) (w Workout) {
		t.Helper()
		c.do("POST", "/api/workouts/"+itoa(from.ID)+"/join", `{"into":`+itoa(into.ID)+`}`, 200, &w)
		return w
	}
	// Two measured sessions are one measured session. Where only one was measured, the other counts with what its sets say.
	got := join(post("07:00", `,"kcal":300`, ""), post("08:00", `,"kcal":120`, ""))
	if got.Kcal == nil || *got.Kcal != 420 {
		t.Fatalf("both measured: %v", got.Kcal)
	}
	c.do("DELETE", "/api/workouts/"+itoa(got.ID), "", 204, nil)
	got = join(post("07:00", `,"kcal":300`, `,"kcal":999`), post("08:00", "", `,"kcal":80`))
	if got.Kcal == nil || *got.Kcal != 380 {
		t.Fatalf("one measured: %v", got.Kcal)
	}
	c.do("DELETE", "/api/workouts/"+itoa(got.ID), "", 204, nil)
	if got := join(post("07:00", "", `,"kcal":50`), post("08:00", "", "")); got.Kcal != nil {
		t.Fatalf("none measured, the sets keep speaking for themselves: %v", *got.Kcal)
	}
}

func TestEarlierWorkoutsAreOfferedForRepeating(t *testing.T) {
	c := newClient(t)
	for day := 1; day <= 12; day++ {
		c.do("POST", "/api/workouts", fmt.Sprintf(`{"day":"2026-12-%02d","time":"07:00","name":"Tag %d","sets":[
			{"exercise":"Dips","kind":"strength","assist":30,"reps":%d},{"exercise":"Lauf","kind":"cardio","duration":600,"kcal":90}]}`, day, day, day), 201, nil)
	}
	c.do("POST", "/api/workouts", `{"day":"2026-12-12","time":"19:00","name":"Abends","sets":[{"exercise":"Beat Saber","kind":"other"}]}`, 201, nil)
	c.do("POST", "/api/workouts", `{"day":"2026-12-04","time":"19:00","name":"Abends am 4.","sets":[{"exercise":"Beat Saber","kind":"other"}]}`, 201, nil)
	c.do("POST", "/api/workouts", `{"day":"2026-12-20","time":"07:00","name":"Später","sets":[{"exercise":"Dips","kind":"strength","reps":1}]}`, 201, nil)
	var list []Workout
	c.do("GET", "/api/workouts?today=2026-12-12", "", 200, &list)
	if len(list) != recentWorkouts || list[0].Name != "Abends" || list[1].Name != "Tag 12" || list[9].Name != "Abends am 4." { // the morning of the 4th is the eleventh
		t.Fatalf("the latest ten up to that day, newest first: %d, %s, %s, %s", len(list), list[0].Name, list[1].Name, list[len(list)-1].Name)
	}
	if got := list[1].Sets; len(got) != 2 || *got[0].Assist != 30 || *got[0].Reps != 12 || *got[1].Kcal != 90 {
		t.Fatalf("they come with their sets: %+v", got)
	}
	c.do("GET", "/api/workouts?today=2026-12-03", "", 200, &list)
	if len(list) != 3 || list[0].Name != "Tag 3" || list[2].Name != "Tag 1" {
		t.Fatalf("until the 3rd: %+v", list)
	}
	for _, query := range []string{"", "?today=3.12.2026", "?today="} {
		c.do("GET", "/api/workouts"+query, "", 400, nil)
	}
	// A workout done every week is one entry, the latest version of it. So the list stays short however long the diary gets.
	for _, day := range []string{"2026-12-14", "2026-12-21", "2026-12-28"} {
		c.do("POST", "/api/workouts", `{"day":"`+day+`","time":"07:00","name":"Oberkörper","sets":[{"exercise":"Schulterdrücken","kind":"strength","weight":12.5,"reps":`+day[8:]+`}]}`, 201, nil)
	}
	c.do("POST", "/api/workouts", `{"day":"2026-12-27","time":"07:00","name":"OBERKÖRPER","sets":[{"exercise":"Dips","kind":"strength","reps":3}]}`, 201, nil)
	c.do("GET", "/api/workouts?today=2026-12-31", "", 200, &list)
	if len(list) != recentWorkouts || list[0].Name != "Oberkörper" || *list[0].Sets[0].Reps != 28 || list[1].Name != "Später" || list[2].Name != "Abends" {
		t.Fatalf("one entry per title: %s (%v), %s, %s", list[0].Name, *list[0].Sets[0].Reps, list[1].Name, list[2].Name)
	}
	// Anything older is found by a part of its title or of one of its exercises, whatever the case.
	names := func(query string) (found []string) {
		t.Helper()
		c.do("GET", "/api/workouts?today=2026-12-31&q="+url.QueryEscape(query), "", 200, &list)
		for _, w := range list {
			found = append(found, w.Day+" "+w.Name)
		}
		return found
	}
	if got := names("tag 1"); len(got) != 4 || got[0] != "2026-12-12 Tag 12" || got[3] != "2026-12-01 Tag 1" {
		t.Fatalf("by title: %v", got)
	}
	if got := names("SCHULTER"); len(got) != 1 || got[0] != "2026-12-28 Oberkörper" {
		t.Fatalf("by exercise: %v", got)
	}
	if got := names(" beat saber "); len(got) != 2 || got[0] != "2026-12-12 Abends" || got[1] != "2026-12-04 Abends am 4." {
		t.Fatalf("by exercise: %v", got)
	}
	if got := names("rudern"); len(got) != 0 {
		t.Fatalf("nothing: %v", got)
	}
	if got := names("\x00"); len(got) != 0 {
		t.Fatalf("unprintable: %v", got)
	}
	c.user = "jordan"
	var raw json.RawMessage
	c.do("GET", "/api/workouts?today=2026-12-31", "", 200, &raw)
	if string(raw) != "[]" {
		t.Fatalf("jordan is offered the workouts of morgan: %s", raw)
	}
	c.do("GET", "/api/workouts?today=2026-12-31&q=dips", "", 200, &raw)
	if string(raw) != "[]" {
		t.Fatalf("jordan finds the exercises of morgan: %s", raw)
	}
	c.user = ""
	c.do("GET", "/api/workouts?today=2026-12-31", "", 401, nil)
}

func TestWhatAnExerciseWasLikeLastTime(t *testing.T) {
	c := newClient(t)
	post := func(day, sets string) {
		t.Helper()
		c.do("POST", "/api/workouts", `{"day":"`+day+`","time":"07:30","name":"Oberkörper","sets":[`+sets+`]}`, 201, nil)
	}
	post("2026-12-14", `{"exercise":"Dips","kind":"strength","assist":30,"reps":15},{"exercise":"Dips","kind":"strength","assist":30,"reps":12}`)
	post("2026-12-21", `{"exercise":"dips","kind":"strength","assist":24,"reps":15},{"exercise":"Dips an Ringen","kind":"functional","reps":10}`)
	post("2026-12-28", `{"exercise":"Dips","kind":"strength","assist":18,"reps":9}`)
	last := func(day, name string) []Exercise {
		t.Helper()
		var found []Exercise
		c.do("GET", "/api/exercises?last=1&today="+day+"&q="+url.QueryEscape(name), "", 200, &found)
		return found
	}
	// The exercise of exactly that name, from the latest workout before the day: logging today does not compare with today.
	if got := last("2026-12-28", " DIPS "); len(got) != 1 || got[0].Day != "2026-12-21" || len(got[0].Sets) != 1 || *got[0].Sets[0].Assist != 24 {
		t.Fatalf("on the 28th: %+v", got)
	}
	if got := last("2026-12-29", "Dips"); len(got) != 1 || got[0].Day != "2026-12-28" || *got[0].Sets[0].Reps != 9 {
		t.Fatalf("on the 29th: %+v", got)
	}
	if got := last("2026-12-21", "Dips"); len(got) != 1 || got[0].Day != "2026-12-14" || len(got[0].Sets) != 2 {
		t.Fatalf("on the 21st: %+v", got)
	}
	for _, nothing := range [][2]string{{"2026-12-14", "Dips"}, {"2026-12-29", "Dip"}, {"2026-12-29", ""}, {"2026-12-29", "Rudern"}} {
		if got := last(nothing[0], nothing[1]); got == nil || len(got) != 0 {
			t.Fatalf("%v: %+v", nothing, got)
		}
	}
	c.user = "jordan"
	if got := last("2026-12-29", "Dips"); len(got) != 0 {
		t.Fatalf("jordan sees the sets of morgan: %+v", got)
	}
}

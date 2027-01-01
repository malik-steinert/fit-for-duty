package app

import (
	"math"
	"strings"
	"testing"
)

// One visit: 12 minutes on a machine that says what it burned, three sets of strength, ten minutes of stretching.
func visit(day, clock string) string {
	return `{"day":"` + day + `","time":"07:00"` + clock + `,"name":"Training","sets":[
		{"exercise":"Crosstrainer","kind":"cardio","duration":720,"kcal":130},
		{"exercise":"Bankdrücken","kind":"strength","weight":60,"reps":10},
		{"exercise":"Bankdrücken","kind":"strength","weight":60,"reps":10},
		{"exercise":"Bankdrücken","kind":"strength","weight":60,"reps":8},
		{"exercise":"Stretching","kind":"functional","duration":600}]}`
}

func near(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 0.01 }

func TestWhatAWorkoutDoesNotSayIsEstimatedFromTimeAndBodyWeight(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/measurements", weight("2026-12-20", "07:00", "80"), 201, nil)
	c.do("POST", "/api/entries", oats, 201, nil) // 2026-12-27
	var saved Workout
	c.do("POST", "/api/workouts", visit("2026-12-27", `,"ended":"08:00"`), 201, &saved)
	if saved.Ended == nil || *saved.Ended != "08:00" {
		t.Fatalf("saved %+v", saved)
	}
	// Stretching: 3.8 MET x 80 kg x 10 min = 50.67. The 38 minutes nothing else accounts for are strength: 3.5 x 80 x 38/60 = 177.33.
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	got := day.Workouts[0].Burned
	if got == nil || !near(got.Kcal, 358) || math.Abs(got.Estimated-228) > 0.01 || !got.Complete {
		t.Fatalf("workout %+v", got)
	}
	if b := day.Burned; !near(b.Kcal, 358) || math.Abs(b.Estimated-228) > 0.01 || b.Missing != 0 {
		t.Fatalf("day %+v", b)
	}
	var history History
	c.do("GET", "/api/history?today=2026-12-27&days=7", "", 200, &history)
	if b := history.Days[7].Burned; b == nil || !near(b.Kcal, 358) || math.Abs(b.Estimated-228) > 0.01 || b.Missing != 0 {
		t.Fatalf("history %+v", b)
	}

	change := func(body string) WorkoutBurned {
		t.Helper()
		c.do("PUT", "/api/workouts/"+itoa(saved.ID), body, 200, nil)
		c.do("GET", "/api/days/2026-12-27", "", 200, &day)
		return *day.Workouts[0].Burned
	}
	// Without an end only the sets that say how long they took can be estimated; the day stays a lower bound.
	if day.Burned.Needs != "" {
		t.Fatalf("nothing is needed for a complete estimate: %q", day.Burned.Needs)
	}
	if got := change(visit("2026-12-27", "")); !near(got.Kcal, 180.67) || math.Abs(got.Estimated-50.67) > 0.01 || got.Complete || day.Burned.Missing != 1 || day.Burned.Needs != "end" {
		t.Fatalf("no end: %+v, day %+v", got, day.Burned)
	}
	// An end before the sets are over leaves no time for the rest.
	if got := change(visit("2026-12-27", `,"ended":"07:20"`)); !near(got.Kcal, 180.67) || got.Complete {
		t.Fatalf("short: %+v", got)
	}
	// What a watch measured for all of it is not estimated on top.
	if got := change(strings.Replace(visit("2026-12-27", `,"ended":"08:00"`), `"name"`, `"kcal":300,"name"`, 1)); !near(got.Kcal, 300) || got.Estimated != 0 || !got.Complete {
		t.Fatalf("watch: %+v", got)
	}
	// Nothing left to estimate: exact.
	all := `{"day":"2026-12-27","time":"07:00","ended":"08:00","name":"Lauf","sets":[{"exercise":"Lauf","kind":"cardio","duration":1800,"kcal":400}]}`
	if got := change(all); !near(got.Kcal, 400) || got.Estimated != 0 || !got.Complete {
		t.Fatalf("exact: %+v", got)
	}
	// A game without any number, an hour long: 4.0 x 80 x 1.
	game := `{"day":"2026-12-27","time":"07:00","ended":"08:00","name":"Beat Saber","sets":[{"exercise":"Beat Saber","kind":"other"}]}`
	if got := change(game); !near(got.Kcal, 320) || !got.Complete {
		t.Fatalf("game: %+v", got)
	}
}

func TestTheEstimateUsesTheBodyWeightOfThatTime(t *testing.T) {
	c := newClient(t)
	hour := func(day string) string {
		return `{"day":"` + day + `","time":"07:00","ended":"08:00","name":"Kraft","sets":[{"exercise":"Kniebeuge","kind":"strength","reps":10}]}`
	}
	burned := func(day string) Burned {
		t.Helper()
		var d Day
		c.do("GET", "/api/days/"+day, "", 200, &d)
		return d.Burned
	}
	c.do("POST", "/api/workouts", hour("2026-12-10"), 201, nil)
	if b := burned("2026-12-10"); b.Kcal != nil || b.Missing != 1 || b.Estimated != 0 || b.Needs != "weight" {
		t.Fatalf("without a body weight nothing is estimated, and the day says so: %+v", b)
	}
	c.do("POST", "/api/measurements", weight("2026-12-20", "07:00", "80"), 201, nil)
	c.do("POST", "/api/measurements", weight("2026-12-20", "21:00", "81"), 201, nil)
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:00", "90"), 201, nil)
	c.do("POST", "/api/workouts", hour("2026-12-26"), 201, nil)
	c.do("POST", "/api/workouts", hour("2026-12-28"), 201, nil)
	if b := burned("2026-12-10"); !near(b.Kcal, 3.5*80) || b.Missing != 0 { // the first weight ever, for what was before it
		t.Fatalf("before the first weight: %+v", b)
	}
	if b := burned("2026-12-26"); !near(b.Kcal, 3.5*81) { // the last one up to that day
		t.Fatalf("between: %+v", b)
	}
	if b := burned("2026-12-28"); !near(b.Kcal, 3.5*90) {
		t.Fatalf("after: %+v", b)
	}
	c.do("POST", "/api/workouts", hour("2026-12-27"), 201, nil)
	if b := burned("2026-12-27"); !near(b.Kcal, 3.5*90) { // weighed that very day
		t.Fatalf("the same day: %+v", b)
	}
	var history History
	c.do("GET", "/api/history?today=2026-12-28&days=20", "", 200, &history)
	if a, b := history.Days[2].Burned, history.Days[18].Burned; a == nil || b == nil || !near(a.Kcal, 3.5*80) || !near(b.Kcal, 3.5*81) {
		t.Fatalf("history: %+v, %+v", a, b)
	}
	c.user = "jordan"
	c.do("POST", "/api/workouts", hour("2026-12-28"), 201, nil)
	c.do("POST", "/api/workouts", strings.Replace(hour("2026-12-28"), `"ended":"08:00",`, "", 1), 201, nil) // lacks both: the weight comes first
	if b := burned("2026-12-28"); b.Kcal != nil || b.Missing != 2 || b.Needs != "weight" {
		t.Fatalf("the body weight of somebody else was used: %+v", b)
	}
}

func TestAWorkoutEndsAfterItBegan(t *testing.T) {
	c := newClient(t)
	for _, ended := range []string{`"07:00"`, `"06:59"`, `"8:00"`, `"24:00"`, `800`} {
		c.do("POST", "/api/workouts", visit("2026-12-27", `,"ended":`+ended), 400, nil)
	}
	var saved, grown Workout
	c.do("POST", "/api/workouts", visit("2026-12-27", `,"ended":""`), 201, &saved) // an emptied field
	if saved.Ended != nil {
		t.Fatalf("ended %q", *saved.Ended)
	}
	// Adding the next exercise tells how long the visit has lasted so far; the end never moves back.
	add := func(ended string, want any) {
		t.Helper()
		c.do("POST", "/api/workouts/"+itoa(saved.ID)+"/sets", `{"sets":[{"exercise":"Dips","kind":"strength","reps":8}]`+ended+`}`, 200, &grown)
		if (want == nil) != (grown.Ended == nil) || want != nil && *grown.Ended != want {
			t.Fatalf("after %s: ended %v, want %v", ended, grown.Ended, want)
		}
	}
	add("", nil)
	add(`,"ended":"06:30"`, nil)
	add(`,"ended":"07:40"`, "07:40")
	add(`,"ended":"07:30"`, "07:40")
	add(`,"ended":"08:10"`, "08:10")
	c.do("POST", "/api/workouts/"+itoa(saved.ID)+"/sets", `{"sets":[{"exercise":"Dips","kind":"strength","reps":8}],"ended":"25:00"}`, 400, nil)

	// Joined workouts end when the later one ended, or at least when it began.
	var late, later, joined Workout
	c.do("POST", "/api/workouts", `{"day":"2026-12-27","time":"08:30","name":"Dips","sets":[{"exercise":"Dips","kind":"strength","reps":8}]}`, 201, &late)
	c.do("POST", "/api/workouts/"+itoa(late.ID)+"/join", `{"into":`+itoa(saved.ID)+`}`, 200, &joined)
	if joined.Time != "07:00" || joined.Ended == nil || *joined.Ended != "08:30" {
		t.Fatalf("joined %s to %v", joined.Time, joined.Ended)
	}
	c.do("POST", "/api/workouts", `{"day":"2026-12-27","time":"08:10","ended":"09:15","name":"Lauf","sets":[{"exercise":"Lauf","kind":"cardio","duration":600}]}`, 201, &later)
	c.do("POST", "/api/workouts/"+itoa(saved.ID)+"/join", `{"into":`+itoa(later.ID)+`}`, 200, &joined)
	if joined.Time != "07:00" || joined.Ended == nil || *joined.Ended != "09:15" {
		t.Fatalf("joined %s to %v", joined.Time, joined.Ended)
	}
	var export Export
	c.do("GET", "/api/export", "", 200, &export)
	if got := export.Workouts[0]; got.Ended == nil || *got.Ended != "09:15" || got.Burned != nil {
		t.Fatalf("export %+v", got)
	}
}

package app

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

// What a man of 80 kg and 40 years burns at rest by the formula the DGE gives, in kcal a day.
const restingAt80 = (0.047*80 + 1.009 - 0.01452*40 + 3.21) * 239

func TestADayNeedsWhatBodyAndEverydayLifeBurn(t *testing.T) {
	c := newClient(t)
	on := func(day string) (got Day) {
		t.Helper()
		c.do("GET", "/api/days/"+day, "", 200, &got)
		return got
	}
	if d := on("2026-12-27"); d.Need.Kcal != nil || d.Need.Everyday != nil || d.Balance != nil || !slices.Equal(d.Need.Missing, []string{"weight", "born", "sex"}) {
		t.Fatalf("nothing is known yet: %+v, balance %v", d.Need, d.Balance)
	}
	c.do("PUT", "/api/basics", `{"born":1986,"sex":"m"}`, 204, nil)
	if d := on("2026-12-27"); d.Need.Kcal != nil || !slices.Equal(d.Need.Missing, []string{"weight"}) {
		t.Fatalf("without a weight: %+v", d.Need)
	}
	c.do("POST", "/api/measurements", weight("2026-12-20", "07:00", "80"), 201, nil)

	// Everyday life at a desk is 1.4 times resting. Without logged food there is no balance: forgotten is not fasted.
	d := on("2026-12-27")
	if !near(d.Need.Everyday, restingAt80*1.4) || !near(d.Need.Kcal, restingAt80*1.4) || !d.Need.Complete || d.Need.Missing == nil || len(d.Need.Missing) != 0 || d.Balance != nil {
		t.Fatalf("desk: %+v, balance %v", d.Need, d.Balance)
	}
	c.do("POST", "/api/entries", oats, 201, nil) // 298 kcal on the 27th
	if d := on("2026-12-27"); !near(d.Balance, 298-restingAt80*1.4) {
		t.Fatalf("balance: %v", d.Balance)
	}

	for _, level := range []struct {
		name   string
		factor float64
	}{{"sitting", 1.4}, {"mixed", 1.6}, {"standing", 1.8}, {"heavy", 2.0}, {"", 1.4}} { // the last one stays for what follows
		c.do("PUT", "/api/basics", `{"activity":"`+level.name+`"}`, 204, nil)
		if d := on("2026-12-27"); !near(d.Need.Everyday, restingAt80*level.factor) {
			t.Fatalf("%q: %v, want %v", level.name, *d.Need.Everyday, restingAt80*level.factor)
		}
	}
	c.do("PUT", "/api/basics", `{"sex":"f"}`, 204, nil)
	if d := on("2026-12-27"); !near(d.Need.Everyday, (0.047*80-0.01452*40+3.21)*239*1.4) {
		t.Fatalf("women: %v", *d.Need.Everyday)
	}
	c.do("PUT", "/api/basics", `{"sex":"m"}`, 204, nil)

	// A year later the body is a year older; the weight is the one of that time, as for workouts.
	c.do("POST", "/api/measurements", weight("2026-12-28", "07:00", "90"), 201, nil)
	if d := on("2027-12-27"); !near(d.Need.Everyday, (0.047*90+1.009-0.01452*41+3.21)*239*1.4) {
		t.Fatalf("a year later: %v", *d.Need.Everyday)
	}
	if a, b := on("2026-12-27"), on("2026-12-10"); !near(a.Need.Everyday, restingAt80*1.4) || !near(b.Need.Everyday, (0.047*80+1.009-0.01452*40+3.21)*239*1.4) {
		t.Fatalf("the weight of that time: %v, before the first one: %v", *a.Need.Everyday, *b.Need.Everyday)
	}

	// A workout is added, and its hour is not counted twice: what it burned includes what the body burns anyway.
	var saved Workout
	c.do("POST", "/api/workouts", visit("2026-12-27", `,"ended":"08:00"`), 201, &saved) // burns 358, see the test of the estimate
	d = on("2026-12-27")
	if want := restingAt80*1.4*23/24 + 358; !near(d.Need.Kcal, want) || !near(d.Need.Everyday, restingAt80*1.4) || !d.Need.Complete || !near(d.Balance, 298-want) {
		t.Fatalf("with a workout: %+v, want %v, balance %v", d.Need, want, d.Balance)
	}
	// Without an end nobody knows how long it took, and a part of it could not be estimated: a lower bound.
	c.do("PUT", "/api/workouts/"+itoa(saved.ID), visit("2026-12-27", ""), 200, nil)
	if d := on("2026-12-27"); !near(d.Need.Kcal, restingAt80*1.4+180.67) || d.Need.Complete {
		t.Fatalf("workout without an end: %+v", d.Need)
	}

	var history History
	c.do("GET", "/api/history?today=2026-12-27&days=7", "", 200, &history)
	if last, before := history.Days[7], history.Days[6]; !near(last.Need.Kcal, restingAt80*1.4+180.67) || !near(last.Balance, 298-restingAt80*1.4-180.67) ||
		!near(before.Need.Kcal, restingAt80*1.4) || before.Balance != nil {
		t.Fatalf("history: %+v %v, the day before %+v %v", last.Need, last.Balance, before.Need, before.Balance)
	}

	var me struct {
		Born     *int
		Sex      string
		Activity string
		Height   *float64
	}
	c.do("PUT", "/api/basics", `{"height":183,"activity":"mixed"}`, 204, nil)
	c.do("GET", "/api/session", "", 200, &me)
	if me.Born == nil || *me.Born != 1986 || me.Sex != "m" || me.Activity != "mixed" || me.Height == nil || *me.Height != 183 {
		t.Fatalf("session: %+v", me)
	}
	var export struct {
		Born     int
		Sex      string
		Activity string
	}
	c.do("GET", "/api/export", "", 200, &export)
	if export.Born != 1986 || export.Sex != "m" || export.Activity != "mixed" {
		t.Fatalf("export: %+v", export)
	}

	adult := strconv.Itoa(time.Now().Year() - 18)
	tooYoung := strconv.Itoa(time.Now().Year() - 17)
	c.do("PUT", "/api/basics", `{"born":`+adult+`}`, 204, nil)
	for _, body := range []string{`{"born":1899}`, `{"born":` + tooYoung + `}`, `{"born":1986.5}`, `{"born":"1986"}`} {
		var problem struct{ Code string }
		c.do("PUT", "/api/basics", body, 400, &problem)
		if problem.Code != "born_invalid" {
			t.Fatalf("%s: code %q", body, problem.Code)
		}
	}
	for _, body := range []string{`{"sex":"x"}`, `{"sex":1}`, `{"activity":"flying"}`, `{}`, `{"age":40}`} {
		c.do("PUT", "/api/basics", body, 400, nil)
	}
	c.do("GET", "/api/session", "", 200, &me)
	if *me.Born != time.Now().Year()-18 || me.Sex != "m" || me.Activity != "mixed" {
		t.Fatalf("what was refused changed something: %+v", me)
	}

	c.do("PUT", "/api/basics", `{"born":null,"sex":""}`, 204, nil)
	if d := on("2026-12-27"); d.Need.Kcal != nil || d.Balance != nil || !slices.Equal(d.Need.Missing, []string{"born", "sex"}) {
		t.Fatalf("taken back: %+v %v", d.Need, d.Balance)
	}
	c.do("PUT", "/api/basics", `{"born":1986,"sex":"m"}`, 204, nil)
	c.user = "jordan"
	if d := on("2026-12-27"); d.Need.Kcal != nil || len(d.Need.Missing) != 3 {
		t.Fatalf("jordan's need comes from morgan's body: %+v", d.Need)
	}
}

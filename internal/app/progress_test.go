package app

import (
	"net/url"
	"testing"
)

func TestProgressOfAnExerciseIsItsBestSetPerDay(t *testing.T) {
	c := newClient(t)
	post := func(day, sets string) {
		t.Helper()
		c.do("POST", "/api/workouts", `{"day":"`+day+`","time":"07:30","name":"Oberkörper","sets":[`+sets+`]}`, 201, nil)
	}
	bench := func(kg string, reps string) string {
		return `{"exercise":"Bankdrücken","kind":"strength","weight":` + kg + `,"reps":` + reps + `}`
	}
	post("2026-12-07", bench("12.5", "15")+","+bench("12.5", "15")+","+bench("12.5", "12")+
		`,{"exercise":"Klimmzüge","kind":"strength","assist":30,"reps":15},{"exercise":"Liegestütze","kind":"functional","reps":20}`)
	post("2026-12-14", bench("12.5", "15")+","+bench("20", "12")+","+bench("20", "10")+
		`,{"exercise":"Klimmzüge","kind":"strength","assist":24,"reps":12},{"exercise":"Klimmzüge","kind":"strength","assist":30,"reps":15}`+
		`,{"exercise":"Plank","kind":"functional","duration":60},{"exercise":"Plank","kind":"functional","duration":90}`+
		`,{"exercise":"Liegestütze","kind":"functional","reps":25},{"exercise":"Lauf","kind":"cardio","duration":1800,"distance":5000}`)
	post("2026-12-21", `{"exercise":"bankdrücken","kind":"strength","weight":20,"reps":15},`+bench("12.5", "15"))
	post("2026-12-14", `{"exercise":"Lauf","kind":"cardio","duration":600,"distance":1500}`) // a second workout that day

	of := func(exercise, today, days string) (got Progress) {
		t.Helper()
		c.do("GET", "/api/progress?exercise="+url.QueryEscape(exercise)+"&today="+today+"&days="+days, "", 200, &got)
		return got
	}
	got := of(" BANKDRÜCKEN ", "2026-12-21", "14")
	if got.Exercise != "Bankdrücken" || got.Measure != "weight" || len(got.Days) != 15 || got.Days[0].Day != "2026-12-07" || got.Days[14].Day != "2026-12-21" {
		t.Fatalf("bench: %q %q, %d days", got.Exercise, got.Measure, len(got.Days))
	}
	first, second, third := got.Days[0], got.Days[7], got.Days[14]
	if !near(first.Value, 12.5) || *first.Top.Reps != 15 || len(first.Sets) != 3 ||
		!near(second.Value, 20) || *second.Top.Reps != 12 || len(second.Sets) != 3 ||
		!near(third.Value, 20) || *third.Top.Reps != 15 || len(third.Sets) != 2 {
		t.Fatalf("the heaviest set of each day, with more repetitions where the weight is the same: %+v %+v %+v", first, second, third)
	}
	if got.Days[1].Value != nil || got.Days[1].Top != nil || len(got.Days[1].Sets) != 0 {
		t.Fatalf("a day without the exercise: %+v", got.Days[1])
	}
	// The same weight with more repetitions is the better day.
	if got.Best == nil || got.Best.Day != "2026-12-21" || got.Latest == nil || got.Latest.Day != "2026-12-21" {
		t.Fatalf("best %+v, latest %+v", got.Best, got.Latest)
	}
	// Looking from an earlier day, what came later is not known; the best and the latest may lie before the period.
	if got := of("Bankdrücken", "2026-12-20", "3"); got.Best.Day != "2026-12-14" || got.Latest.Day != "2026-12-14" || len(got.Days) != 4 || got.Days[3].Value != nil {
		t.Fatalf("from the 20th: best %+v, latest %+v", got.Best, got.Latest)
	}

	// Help from a machine: less of it is better.
	if got := of("Klimmzüge", "2026-12-21", "14"); got.Measure != "assist" || !near(got.Days[0].Value, 30) || !near(got.Days[7].Value, 24) || *got.Days[7].Top.Reps != 12 ||
		got.Best.Day != "2026-12-14" || got.Latest.Day != "2026-12-14" {
		t.Fatalf("pull-ups: %+v", got)
	}
	if got := of("Liegestütze", "2026-12-21", "14"); got.Measure != "reps" || !near(got.Days[0].Value, 20) || !near(got.Days[7].Value, 25) || got.Best.Day != "2026-12-14" {
		t.Fatalf("push-ups: %+v", got)
	}
	// What is held or run adds up over the day, also across workouts.
	if got := of("Plank", "2026-12-21", "14"); got.Measure != "duration" || !near(got.Days[7].Value, 150) || got.Days[7].Top != nil || len(got.Days[7].Sets) != 2 {
		t.Fatalf("plank: %+v", got.Days[7])
	}
	if got := of("Lauf", "2026-12-21", "14"); got.Measure != "distance" || !near(got.Days[7].Value, 6500) || len(got.Days[7].Sets) != 2 {
		t.Fatalf("run: %+v", got.Days[7])
	}

	// A weaker day later is the latest, not the best.
	post("2026-12-28", bench("15", "20"))
	if got := of("Bankdrücken", "2026-12-28", "7"); got.Latest.Day != "2026-12-28" || got.Best.Day != "2026-12-21" || !near(got.Best.Value, 20) || *got.Best.Top.Reps != 15 {
		t.Fatalf("after a weaker day: best %+v, latest %+v", got.Best, got.Latest)
	}

	if got := of("Rudern", "2026-12-21", "7"); got.Measure != "" || got.Best != nil || got.Latest != nil || len(got.Days) != 8 || got.Days[7].Value != nil || got.Days[7].Sets == nil {
		t.Fatalf("never done: %+v", got)
	}
	for _, query := range []string{"exercise=&today=2026-12-21&days=7", "exercise=Plank&today=gestern&days=7", "exercise=Plank&today=2026-12-21&days=0", "exercise=Plank&today=2026-12-21&days=367", "today=2026-12-21&days=7"} {
		c.do("GET", "/api/progress?"+query, "", 400, nil)
	}
	c.user = "jordan"
	if got := of("Bankdrücken", "2026-12-21", "14"); got.Measure != "" || got.Best != nil {
		t.Fatalf("jordan sees the progress of morgan: %+v", got)
	}
}

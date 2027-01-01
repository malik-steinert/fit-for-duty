package app

import "testing"

func TestTheHistoryOfWorkoutsCountsThemAndTheirTime(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/measurements", weight("2026-11-01", "07:00", "80"), 201, nil)
	evening := func(day string) string {
		return `{"day":"` + day + `","time":"18:00","ended":"18:30","name":"Abends","sets":[
			{"exercise":"Bankdrücken","kind":"strength","weight":60,"reps":10},{"exercise":"bankdrücken","kind":"strength","weight":60,"reps":8}]}`
	}
	c.do("POST", "/api/workouts", visit("2026-11-20", `,"ended":"08:00"`), 201, nil) // before both periods
	c.do("POST", "/api/workouts", visit("2026-12-05", `,"ended":"08:00"`), 201, nil) // in the period before
	c.do("POST", "/api/workouts", visit("2026-12-14", `,"ended":"08:00"`), 201, nil)
	c.do("POST", "/api/workouts", evening("2026-12-21"), 201, nil)
	c.do("POST", "/api/workouts", visit("2026-12-21", ""), 201, nil) // nobody said when it ended
	c.do("POST", "/api/workouts", visit("2026-12-27", ""), 201, nil)
	c.do("POST", "/api/workouts", visit("2026-12-28", `,"ended":"08:00"`), 201, nil) // after the day of the reader

	var got Trained
	c.do("GET", "/api/training?today=2026-12-27&days=14", "", 200, &got)
	if got.Workouts != 4 || got.TrainedDays != 3 || got.Seconds != 5400 || got.Untimed != 2 || got.Previous != 1 || len(got.Days) != 15 {
		t.Fatalf("sums: %+v", got)
	}
	first, rest, double, last := got.Days[1], got.Days[2], got.Days[8], got.Days[14]
	if first.Day != "2026-12-14" || !near(first.Seconds, 3600) || first.Untimed != 0 || len(first.Workouts) != 1 {
		t.Fatalf("the 14th: %+v", first)
	}
	if w := first.Workouts[0]; w.Name != "Training" || w.Time != "07:00" || w.Ended == nil || *w.Ended != "08:00" || !near(w.Seconds, 3600) ||
		w.Exercises != 3 || w.Sets != 5 || !near(w.Burned.Kcal, 358) || !w.Burned.Complete {
		t.Fatalf("its workout: %+v %+v", w, w.Burned)
	}
	if rest.Seconds != nil || rest.Workouts == nil || len(rest.Workouts) != 0 {
		t.Fatalf("a day without a workout: %+v", rest)
	}
	// Two workouts on a day, in the order they began. The time of the day is that of the one with an end.
	if !near(double.Seconds, 1800) || double.Untimed != 1 || len(double.Workouts) != 2 || double.Workouts[0].Seconds != nil || double.Workouts[1].Name != "Abends" ||
		double.Workouts[1].Exercises != 1 || double.Workouts[1].Sets != 2 {
		t.Fatalf("the 21st: %+v", double)
	}
	if last.Day != "2026-12-27" || last.Seconds != nil || last.Untimed != 1 || len(last.Workouts) != 1 {
		t.Fatalf("a day whose only workout has no end has no time: %+v", last)
	}

	c.do("GET", "/api/training?today=2026-12-12&days=7", "", 200, &got)
	if got.Workouts != 1 || got.Previous != 0 || got.Seconds != 3600 || got.Untimed != 0 || len(got.Days) != 8 {
		t.Fatalf("a week from the 12th: %+v", got)
	}
	for _, query := range []string{"today=gestern&days=7", "today=2026-12-27&days=0", "today=2026-12-27&days=367", "days=7"} {
		c.do("GET", "/api/training?"+query, "", 400, nil)
	}
	c.user = "jordan"
	c.do("GET", "/api/training?today=2026-12-27&days=14", "", 200, &got)
	if got.Workouts != 0 || got.Previous != 0 || got.TrainedDays != 0 || len(got.Days[1].Workouts) != 0 {
		t.Fatalf("jordan sees the workouts of morgan: %+v", got)
	}
}

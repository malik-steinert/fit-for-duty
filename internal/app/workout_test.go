package app

import (
	"encoding/json"
	"strings"
	"testing"
)

const upperBody = `{"day":"2026-12-27","time":"07:30","name":"Oberkörper","note":"mit Kim","sets":[
	{"exercise":"Bankdrücken","kind":"strength","weight":60,"reps":10},
	{"exercise":"Bankdrücken","kind":"strength","weight":60,"reps":8},
	{"exercise":"Plank","kind":"functional","duration":45},
	{"exercise":"Crosstrainer","kind":"cardio","duration":1200,"distance":3100,"level":8,"heart_rate":142,"kcal":180,"note":"Intervall"}]}`

func TestWorkoutIsStoredWithItsSetsAndCountsAgainstTheFood(t *testing.T) {
	c := newClient(t)
	var day Day
	c.do("POST", "/api/entries", oats, 201, nil) // 298 kcal
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if day.Workouts == nil || len(day.Workouts) != 0 || day.Burned.Kcal != nil || day.Balance != nil {
		t.Fatalf("a day without training has nothing to offset: %+v %+v %v", day.Workouts, day.Burned, day.Balance)
	}

	var saved Workout
	c.do("POST", "/api/workouts", upperBody, 201, &saved)
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Workouts) != 1 || day.Workouts[0].ID != saved.ID || saved.ID == 0 {
		t.Fatalf("workouts %+v, saved %+v", day.Workouts, saved)
	}
	w := day.Workouts[0]
	if w.Name != "Oberkörper" || w.Note != "mit Kim" || w.Time != "07:30" || w.Source != "manual" || w.Kcal != nil || len(w.Sets) != 4 {
		t.Fatalf("workout %+v", w)
	}
	bench, plank, cross := w.Sets[1], w.Sets[2], w.Sets[3]
	if bench.Exercise != "Bankdrücken" || *bench.Weight != 60 || *bench.Reps != 8 || bench.Duration != nil || bench.Kcal != nil {
		t.Fatalf("second set %+v", bench)
	}
	if plank.Kind != "functional" || *plank.Duration != 45 || plank.Weight != nil || plank.Reps != nil {
		t.Fatalf("third set %+v", plank)
	}
	if cross.Kind != "cardio" || *cross.Distance != 3100 || *cross.Level != 8 || *cross.HeartRate != 142 || *cross.Kcal != 180 || cross.Note != "Intervall" || cross.Speed != nil || cross.Ascent != nil {
		t.Fatalf("fourth set %+v", cross)
	}
	if b := day.Burned; b.Workouts != 1 || *b.Kcal != 180 || b.Missing != 1 {
		t.Fatalf("only the cross trainer told its energy, so the sum is a lower bound: %+v", b)
	}
	if day.Total.Kcal != 298 || day.Balance != nil { // a workout alone is not what the day cost
		t.Fatalf("eaten %v, balance %v", day.Total.Kcal, day.Balance)
	}

	// A watch that measured the whole session knows better than the sum of some sets.
	c.do("POST", "/api/workouts", strings.Replace(upperBody, `"name":"Oberkörper"`, `"name":"Abends","kcal":420`, 1), 201, nil)
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if b := day.Burned; b.Workouts != 2 || *b.Kcal != 600 || b.Missing != 1 {
		t.Fatalf("burned %+v", b)
	}
	c.user = "jordan"
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Workouts) != 0 {
		t.Fatal("somebody else sees the training")
	}
}

func TestWorkoutCanBeCorrectedAndDeleted(t *testing.T) {
	c := newClient(t)
	var saved, changed Workout
	c.do("POST", "/api/workouts", upperBody, 201, &saved)
	path := "/api/workouts/" + itoa(saved.ID)
	shorter := `{"day":"2026-12-26","time":"18:00","name":"  Nur   Ausdauer ","kcal":0,"sets":[{"exercise":"Laufband","kind":"cardio","duration":1800,"speed":9.5}]}`

	c.user = "jordan"
	c.do("PUT", path, shorter, 404, nil)
	c.do("DELETE", path, "", 404, nil)
	c.user = "morgan"
	c.do("PUT", path, shorter, 200, &changed)
	if changed.ID != saved.ID || changed.Name != "Nur Ausdauer" || *changed.Kcal != 0 || len(changed.Sets) != 1 {
		t.Fatalf("changed %+v", changed)
	}
	var old, day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &old)
	c.do("GET", "/api/days/2026-12-26", "", 200, &day)
	if len(old.Workouts) != 0 || len(day.Workouts) != 1 || len(day.Workouts[0].Sets) != 1 || *day.Workouts[0].Sets[0].Speed != 9.5 {
		t.Fatalf("old day %+v, new day %+v", old.Workouts, day.Workouts)
	}
	if b := day.Burned; *b.Kcal != 0 || b.Missing != 0 {
		t.Fatalf("zero is a value: %+v", b)
	}

	c.do("DELETE", path, "", 204, nil)
	c.do("DELETE", path, "", 404, nil)
	c.do("PUT", path, shorter, 404, nil)
	c.do("PUT", "/api/workouts/x", shorter, 404, nil)
	c.do("GET", "/api/days/2026-12-26", "", 200, &day)
	if len(day.Workouts) != 0 || day.Burned.Workouts != 0 {
		t.Fatalf("after deleting: %+v", day)
	}
}

func TestWorkoutsAreChecked(t *testing.T) {
	c := newClient(t)
	one := `{"day":"2026-12-27","time":"07:30","name":"Beine","sets":[{"exercise":"Kniebeuge","kind":"strength","weight":80,"reps":5}]}`
	c.do("POST", "/api/workouts", one, 201, nil)
	many := `{"day":"2026-12-27","time":"07:30","name":"Beine","sets":[` + strings.Repeat(`{"exercise":"Kniebeuge","kind":"strength"},`, 200) + `{"exercise":"Kniebeuge","kind":"strength"}]}`
	full := `{"exercise":"Kniebeuge am Multipress-Gerät","kind":"strength","weight":82.5,"reps":12,"duration":90,"heart_rate":131,"kcal":14.5,"note":"sauber bis zum Schluss"},`
	c.do("POST", "/api/workouts", `{"day":"2026-12-27","time":"07:30","name":"Lang","sets":[`+strings.Repeat(full, 199)+strings.TrimSuffix(full, ",")+`]}`, 201, nil)
	for name, body := range map[string]string{
		"no name":            strings.Replace(one, `"name":"Beine"`, `"name":" "`, 1),
		"control character":  strings.Replace(one, `Beine`, `Be\u0007ine`, 1),
		"impossible day":     strings.Replace(one, `2026-12-27`, `2026-02-30`, 1),
		"impossible time":    strings.Replace(one, `07:30`, `7:30`, 1),
		"unknown source":     strings.Replace(one, `"name"`, `"source":"watch","name"`, 1),
		"negative energy":    strings.Replace(one, `"name"`, `"kcal":-1,"name"`, 1),
		"no sets":            strings.Replace(one, `{"exercise":"Kniebeuge","kind":"strength","weight":80,"reps":5}`, ``, 1),
		"too many sets":      many,
		"exercise missing":   strings.Replace(one, `Kniebeuge`, ``, 1),
		"unknown kind":       strings.Replace(one, `strength`, `yoga`, 1),
		"negative weight":    strings.Replace(one, `"weight":80`, `"weight":-1`, 1),
		"half a repetition":  strings.Replace(one, `"reps":5`, `"reps":5.5`, 1),
		"no repetition":      strings.Replace(one, `"reps":5`, `"reps":0`, 1),
		"endless duration":   strings.Replace(one, `"reps":5`, `"duration":200000`, 1),
		"fraction of second": strings.Replace(one, `"reps":5`, `"duration":1.5`, 1),
		"negative distance":  strings.Replace(one, `"reps":5`, `"distance":-5`, 1),
		"absurd speed":       strings.Replace(one, `"reps":5`, `"speed":500`, 1),
		"absurd pulse":       strings.Replace(one, `"reps":5`, `"heart_rate":400`, 1),
		"negative ascent":    strings.Replace(one, `"reps":5`, `"ascent":-1`, 1),
		"negative level":     strings.Replace(one, `"reps":5`, `"level":-1`, 1),
		"absurd set energy":  strings.Replace(one, `"reps":5`, `"kcal":30000`, 1),
		"long set note":      strings.Replace(one, `"reps":5`, `"note":"`+strings.Repeat("x", 201)+`"`, 1),
		"long note":          strings.Replace(one, `"name"`, `"note":"`+strings.Repeat("x", 501)+`","name"`, 1),
		"unknown field":      strings.Replace(one, `"reps":5`, `"sets":3`, 1),
		"broken estimate":    strings.Replace(one, `"name"`, `"estimate":[1],"name"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			c.t = t
			c.do("POST", "/api/workouts", body, 400, nil)
		})
	}
}

func TestKnownExercisesComeBackWithTheSetsOfLastTime(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/workouts", upperBody, 201, nil) // 27th: bench press 60 kg, 10 and 8
	c.do("POST", "/api/workouts", `{"day":"2026-12-20","time":"07:30","name":"Oberkörper","sets":[
		{"exercise":"bankdrücken","kind":"strength","weight":55,"reps":10},
		{"exercise":"Rudern am Kabel","kind":"strength","weight":40,"reps":12}]}`, 201, nil)
	c.do("POST", "/api/workouts", `{"day":"2026-06-01","time":"07:30","name":"Lange her","sets":[{"exercise":"Beinpresse","kind":"strength","weight":100,"reps":10}]}`, 201, nil)

	var found []Exercise
	c.do("GET", "/api/exercises?today=2026-12-28", "", 200, &found)
	names := ""
	for _, exercise := range found {
		names += exercise.Exercise + ","
	}
	if names != "Bankdrücken,Plank,Crosstrainer,Rudern am Kabel," {
		t.Fatalf("the newest first, in the order of their session, nothing older than half a year: %s", names)
	}
	bench := found[0]
	if bench.Kind != "strength" || bench.Day != "2026-12-27" || len(bench.Sets) != 2 || *bench.Sets[0].Reps != 10 || *bench.Sets[1].Reps != 8 || *bench.Sets[1].Weight != 60 {
		t.Fatalf("bench press %+v", bench)
	}
	c.do("GET", "/api/exercises?today=2026-12-28&q=DRÜ", "", 200, &found)
	if len(found) != 1 || found[0].Exercise != "Bankdrücken" {
		t.Fatalf("search %+v", found)
	}
	c.do("GET", "/api/exercises?today=2026-12-28&q=%00", "", 200, &found)
	if len(found) != 0 {
		t.Fatalf("control characters %+v", found)
	}
	c.do("GET", "/api/exercises?today=gestern", "", 400, nil)
	c.user = "jordan"
	c.do("GET", "/api/exercises?today=2026-12-28", "", 200, &found)
	if found == nil || len(found) != 0 {
		t.Fatalf("somebody else: %+v", found)
	}
}

func TestHistoryShowsWhatWasBurnedAndWhatIsLeft(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/entries", oats, 201, nil)                                                          // 27th, 298 kcal
	c.do("POST", "/api/workouts", strings.Replace(upperBody, `"name"`, `"kcal":250,"name"`, 1), 201, nil) // 27th
	c.do("POST", "/api/workouts", strings.Replace(upperBody, `2026-12-27`, `2026-12-25`, 1), 201, nil)    // no food logged that day
	c.do("POST", "/api/entries", strings.Replace(oats, `2026-12-27`, `2026-12-26`, 1), 201, nil)          // food, no training
	var h History
	c.do("GET", "/api/history?today=2026-12-28&days=3", "", 200, &h)
	d25, d26, d27, d28 := h.Days[0], h.Days[1], h.Days[2], h.Days[3]
	if d27.Burned == nil || *d27.Burned.Kcal != 250 || d27.Burned.Missing != 0 {
		t.Fatalf("27th: %+v", d27.Burned)
	}
	if d25.Total != nil || *d25.Burned.Kcal != 180 || d25.Burned.Missing != 1 || d25.Balance != nil {
		t.Fatalf("a day without logged food has no balance: %+v %v", d25.Burned, d25.Balance)
	}
	if d26.Burned != nil || d26.Balance != nil || d28.Burned != nil {
		t.Fatalf("days without training: %+v %+v", d26, d28)
	}
	if *h.Average != 298 || h.LoggedDays != 2 {
		t.Fatalf("the average stays what was eaten: %v on %d days", *h.Average, h.LoggedDays)
	}
	var day Day
	c.do("GET", "/api/days/2026-12-25", "", 200, &day)
	if day.Balance != nil || *day.Burned.Kcal != 180 {
		t.Fatalf("day without food: %+v %v", day.Burned, day.Balance)
	}
}

const session = "Here it is: ```json\n" + `{"name":"Oberkörper und Ausdauer","kcal":null,"sets":[
	{"exercise":"Bankdrücken","kind":"strength","weight_kg":60,"reps":10,"duration_s":null,"note":""},
	{"exercise":"Bankdrücken","kind":"strength","weight_kg":60,"reps":10.0},
	{"exercise":"","kind":"strength","reps":3},
	{"exercise":"Crosstrainer","kind":"elliptical","duration_s":1200.4,"distance_m":3100,"level":8,"heart_rate":142,"kcal":180,"speed_kmh":null,"ascent_m":null,"note":"Intervall"}],
	"note":"Puls nur teilweise lesbar"}` + "\n```"

func TestWorkoutIsReadFromPhotosAndDescriptionAndNothingIsStored(t *testing.T) {
	p := newProvider(t, session)
	c := newClient(t, p.settings(t, `{}`))
	said := "2 Sätze Bankdrücken 60 kg je 10, dann Crosstrainer"
	var got WorkoutEstimate
	c.upload("/api/workout-estimates", [][]byte{photo(t), photo(t)}, map[string]string{"hint": said}, 200, &got)
	if got.Name != "Oberkörper und Ausdauer" || got.Kcal != nil || got.Note != "Puls nur teilweise lesbar" || got.Model != "some-model" || len(got.Sets) != 3 {
		t.Fatalf("got %+v", got)
	}
	bench, cross := got.Sets[1], got.Sets[2]
	if bench.Exercise != "Bankdrücken" || *bench.Weight != 60 || *bench.Reps != 10 || bench.Duration != nil {
		t.Fatalf("bench press %+v", bench)
	}
	if cross.Kind != "other" || *cross.Duration != 1200 || *cross.Distance != 3100 || *cross.Kcal != 180 || cross.Speed != nil || cross.Note != "Intervall" {
		t.Fatalf("an unknown kind becomes other, seconds are whole: %+v", cross)
	}
	sent, _ := json.Marshal(p.body)
	for _, expected := range []string{said, "2 photos", "Never guess a number", "data:image/jpeg;base64,"} {
		if !strings.Contains(string(sent), expected) {
			t.Fatalf("the request lacks %q", expected)
		}
	}
	if strings.Count(string(sent), "data:image/jpeg") != 2 || strings.Contains(string(sent), "GPS") {
		t.Fatal("two clean photos expected")
	}
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Workouts) != 0 {
		t.Fatal("an unconfirmed proposal was stored")
	}

	c.upload("/api/workout-estimates", nil, map[string]string{"hint": said}, 200, &got)
	if sent, _ := json.Marshal(p.body); !strings.Contains(string(sent), "There is no photo") {
		t.Fatal("the model is not told that there is no photo")
	}
	calls := p.calls
	c.upload("/api/workout-estimates", nil, nil, 400, nil)
	c.upload("/api/workout-estimates", nil, map[string]string{"hint": strings.Repeat("x", 501)}, 400, nil)
	if p.calls != calls {
		t.Fatal("a refused request reached the service")
	}
}

func TestUnusableWorkoutAnswersAreRefused(t *testing.T) {
	p := newProvider(t, "")
	c := newClient(t, p.settings(t, `{}`))
	for name, test := range map[string]struct{ answer, code string }{
		"no training":      {`{"name":"","sets":[],"note":"Das ist ein Teller Nudeln."}`, "ai_no_workout"},
		"only empty sets":  {`{"name":"x","sets":[{"exercise":" ","kind":"strength"}]}`, "ai_no_workout"},
		"not JSON":         {`I cannot read this.`, "ai_unreadable"},
		"absurd weight":    {`{"name":"x","sets":[{"exercise":"Bankdrücken","kind":"strength","weight_kg":60000}]}`, "ai_unreadable"},
		"negative energy":  {`{"name":"x","kcal":-5,"sets":[{"exercise":"Bankdrücken","kind":"strength"}]}`, "ai_unreadable"},
		"far too many":     {`{"name":"x","sets":[` + strings.Repeat(`{"exercise":"a","kind":"other"},`, 200) + `{"exercise":"a","kind":"other"}]}`, "ai_unreadable"},
		"half a rep":       {`{"name":"x","sets":[{"exercise":"Bankdrücken","kind":"strength","reps":7.5}]}`, "ai_unreadable"},
		"zero as a number": {`{"name":"x","sets":[{"exercise":"Bankdrücken","kind":"strength","reps":0}]}`, "ai_unreadable"},
	} {
		t.Run(name, func(t *testing.T) {
			c.t = t
			p.answer = test.answer
			var problem aiError
			c.upload("/api/workout-estimates", nil, map[string]string{"hint": "Training"}, 502, &problem)
			if problem.Code != test.code {
				t.Fatalf("code %q, want %q", problem.Code, test.code)
			}
		})
	}
	off := newClient(t)
	off.upload("/api/workout-estimates", nil, map[string]string{"hint": "Training"}, 409, nil)
}

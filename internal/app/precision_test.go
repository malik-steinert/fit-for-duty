package app

import (
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"testing"
	"testing/quick"
)

// Every quantity is kept as fine as it is usually given: a nutrient to a tenth of a gram, a weight to ten grams, a
// distance to the metre, a pulse in whole beats. The forms show a stored number in full, so opening a record and
// saving it untouched changes nothing; a finer number would be cut by its field and saved changed.

func TestWhatIsStoredIsWhatAFormCanShow(t *testing.T) {
	c := newClient(t)
	same := func(what string, got *float64, want float64) {
		t.Helper()
		if got == nil {
			t.Errorf("%s: nothing stored, want %v", what, want)
		} else if *got != want {
			t.Errorf("%s: stored %v, want %v", what, *got, want)
		}
	}

	fine := `{"day":"2026-12-27","time":"08:10","name":"Oats","amount":80.12345,"unit":"g","kcal":298.4567,"protein":10.85674,"carbs":47.0004,"sugar":1.23456,"fat":5.6789,"caffeine":0.0004}`
	var entry Entry
	c.do("POST", "/api/entries", fine, 201, &entry)
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	for _, e := range []Entry{entry, day.Entries[0]} {
		same("amount", e.Amount, 80.1)
		same("kcal", e.Kcal, 298.5)
		same("protein", e.Protein, 10.9)
		same("carbs", e.Carbs, 47)
		same("sugar", e.Sugar, 1.2)
		same("fat", e.Fat, 5.7)
		same("caffeine", e.Caffeine, 0)
	}
	c.do("PUT", "/api/entries/"+itoa(entry.ID), `{"day":"2026-12-27","time":"08:10","name":"Oats","kcal":300.049}`, 200, &entry)
	same("kcal after a change", entry.Kcal, 300)

	var goal Goal
	c.do("PUT", "/api/goals/2026-12-27", `{"kcal":2000.4444,"protein":150.5555,"carbs":null,"fat":70.0001}`, 200, &goal)
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	for _, g := range []Goal{goal, *day.Goal} {
		same("goal kcal", g.Kcal, 2000.4)
		same("goal protein", g.Protein, 150.6)
		same("goal fat", g.Fat, 70)
	}

	var weighed, pressure Measurement
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:00", "80.12345"), 201, &weighed)
	same("weight", &weighed.Value, 80.12)
	c.do("POST", "/api/measurements", `{"day":"2026-12-27","time":"07:05","kind":"blood_pressure","value":120.4996,"lower":80.0004}`, 201, &pressure)
	same("upper pressure", &pressure.Value, 120)
	same("lower pressure", pressure.Lower, 80)
	// Each kind of body value has its own: a temperature two decimals, a waist one, a pulse none.
	for kind, kept := range map[string][2]string{"temperature": {"36.6549", "36.65"}, "waist": {"92.449", "92.4"}, "body_fat": {"18.25", "18.3"}, "resting_pulse": {"57.6", "58"}} {
		var taken Measurement
		c.do("POST", "/api/measurements", `{"day":"2026-12-27","time":"07:10","kind":"`+kind+`","value":`+kept[0]+`}`, 201, &taken)
		if got := strconv.FormatFloat(taken.Value, 'f', -1, 64); got != kept[1] {
			t.Errorf("%s %s: stored %s, want %s", kind, kept[0], got, kept[1])
		}
	}
	c.do("PUT", "/api/measurements/"+itoa(weighed.ID), weight("2026-12-27", "07:00", "79.9951"), 200, &weighed)
	same("weight after a change", &weighed.Value, 80)

	var workout Workout
	c.do("POST", "/api/workouts", `{"day":"2026-12-27","time":"18:00","name":"Run","kcal":312.4567,"sets":[
		{"exercise":"Run","kind":"cardio","distance":5234.5,"speed":7.1254,"ascent":12.0006,"heart_rate":140.4},
		{"exercise":"Press","kind":"strength","weight":62.37512,"assist":12.6254,"reps":8,"level":3.049,"kcal":20.5555}]}`, 201, &workout)
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	for _, w := range []Workout{workout, day.Workouts[0]} {
		same("workout kcal", w.Kcal, 312.5)
		same("distance in whole metres", w.Sets[0].Distance, 5235)
		same("speed", w.Sets[0].Speed, 7.13)
		same("ascent", w.Sets[0].Ascent, 12)
		same("heart rate", w.Sets[0].HeartRate, 140)
		same("weight lifted", w.Sets[1].Weight, 62.38)
		same("assist", w.Sets[1].Assist, 12.63)
		same("level", w.Sets[1].Level, 3)
		same("kcal of a set", w.Sets[1].Kcal, 20.6)
	}
	c.do("POST", "/api/workouts/"+itoa(workout.ID)+"/sets", `{"sets":[{"exercise":"Row","kind":"strength","weight":40.0051,"reps":10}]}`, 200, &workout)
	same("weight of an added set", workout.Sets[2].Weight, 40.01)

	c.do("PUT", "/api/basics", `{"height":180.12345}`, 204, nil)
	var me struct{ Height *float64 }
	c.do("GET", "/api/session", "", 200, &me)
	same("height", me.Height, 180.1)

	// A value that is only in range before it is tidied is not let in by the tidying, and the other way round.
	c.do("POST", "/api/entries", `{"day":"2026-12-27","time":"08:10","name":"Crumb","amount":0.096,"kcal":1}`, 201, nil)
	c.do("POST", "/api/entries", `{"day":"2026-12-27","time":"08:10","name":"Crumb","amount":0.04,"kcal":1}`, 400, nil)
	c.do("POST", "/api/entries", `{"day":"2026-12-27","time":"08:10","name":"Feast","kcal":20000.04}`, 201, nil)
	c.do("POST", "/api/entries", `{"day":"2026-12-27","time":"08:10","name":"Feast","kcal":20000.06}`, 400, nil)
}

// Any number in range, however fine, is stored the same way, and what was stored once is stored unchanged again:
// that is what makes opening and saving harmless, for forms and for programs with a key alike.
func TestSavingWhatWasSavedChangesNothing(t *testing.T) {
	in := func(raw, low, high float64) *float64 {
		value := low + math.Mod(math.Abs(raw), high-low)
		if math.IsNaN(value) || math.IsInf(value, 0) {
			value = low
		}
		return &value
	}
	kept := func(digits float64, values ...*float64) bool {
		for _, value := range values {
			if scaled := *value * math.Pow(10, digits); math.Abs(scaled-math.Round(scaled)) > 1e-6 {
				return false
			}
		}
		return true
	}
	rules := map[string]any{
		"entry": func(raw [7]float64) bool {
			e := Entry{Day: "2026-12-27", Time: "08:10", Name: "x", Amount: in(raw[0], 0.1, 20000), Kcal: in(raw[1], 0, 20000), Protein: in(raw[2], 0, 2000),
				Carbs: in(raw[3], 1000, 2000), Sugar: in(raw[4], 0, 1000), Fat: in(raw[5], 0, 2000), Caffeine: in(raw[6], 0, 5000)}
			if e.check() != nil {
				return true // tidied out of range, refused
			}
			once := copyOf(e)
			return e.check() == nil && reflect.DeepEqual(once, copyOf(e)) && kept(1, e.Amount, e.Kcal, e.Protein, e.Carbs, e.Sugar, e.Fat, e.Caffeine)
		},
		"set": func(raw [9]float64) bool {
			one := 1.0
			s := Set{Exercise: "x", Kind: "cardio", Weight: in(raw[0], 0, 1000), Assist: in(raw[1], 0, 500), Reps: &one, Distance: in(raw[2], 0, 1_000_000),
				Speed: in(raw[3], 0, 200), Level: in(raw[4], 0, 1000), Ascent: in(raw[5], 0, 20000), HeartRate: in(raw[6], 20, 250), Kcal: in(raw[7], 0, 20000)}
			if s.check() != "" {
				return true
			}
			once := copyOf(s)
			return s.check() == "" && reflect.DeepEqual(once, copyOf(s)) && kept(2, s.Weight, s.Assist, s.Speed) && kept(1, s.Level, s.Kcal) && kept(0, s.Distance, s.Ascent, s.HeartRate)
		},
		"measurement": func(raw [2]float64) bool {
			m := Measurement{Day: "2026-12-27", Time: "07:00", Kind: "blood_pressure", Value: *in(raw[0], 150, 300), Lower: in(raw[1], 20, 140)}
			if m.check() != nil {
				return true
			}
			once := copyOf(m)
			return m.check() == nil && reflect.DeepEqual(once, copyOf(m)) && kept(0, &m.Value, m.Lower)
		},
		"goal": func(raw [4]float64) bool {
			g := Goal{ValidFrom: "2026-12-27", Kcal: in(raw[0], 500, 10000), Protein: in(raw[1], 0, 1000), Carbs: in(raw[2], 0, 2000), Fat: in(raw[3], 0, 1000)}
			if g.check() != nil {
				return true
			}
			once := copyOf(g)
			return g.check() == nil && reflect.DeepEqual(once, copyOf(g)) && kept(1, g.Kcal, g.Protein, g.Carbs, g.Fat)
		},
	}
	for name, rule := range rules {
		if err := quick.Check(rule, &quick.Config{MaxCount: 2000}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// copyOf follows the pointers, so that two records can be compared by what they say.
func copyOf[T any](record T) T {
	fresh := reflect.New(reflect.TypeOf(record)).Elem()
	source := reflect.ValueOf(record)
	for i := range source.NumField() {
		field := source.Field(i)
		if field.Kind() == reflect.Pointer && !field.IsNil() {
			value := reflect.New(field.Type().Elem())
			value.Elem().Set(field.Elem())
			fresh.Field(i).Set(value)
		} else {
			fresh.Field(i).Set(field)
		}
	}
	return fresh.Interface().(T)
}

// The form for sets has the same table and saves only what the server keeps. One side changed without the other
// would let the form show something else than was saved. For body values the server says in the session how fine
// each kind is kept.
func TestTheInterfaceKeepsNumbersAsFineAsTheServer(t *testing.T) {
	table := func(file, name string) map[string]int {
		t.Helper()
		raw, err := os.ReadFile(root + file)
		if err != nil {
			t.Fatal(err)
		}
		body := regexp.MustCompile(`(?s)export const ` + name + `\b.*?= \{\n(.*?)\n\}`).FindSubmatch(raw)
		if body == nil {
			t.Fatalf("no table %s in %s", name, file)
		}
		found := map[string]int{}
		for _, line := range regexp.MustCompile(`(?m)^  (\w+): \{.*?\bdecimals: (\d)`).FindAllSubmatch(body[1], -1) {
			found[string(line[1])], _ = strconv.Atoi(string(line[2]))
		}
		return found
	}
	sets := table("ui/src/training.ts", "measures")
	delete(sets, "reps") // whole by nature, and a number that is not is refused on both sides
	delete(sets, "duration")
	if !reflect.DeepEqual(sets, setDecimals) {
		t.Errorf("sets: the interface keeps %v, the server %v", sets, setDecimals)
	}
}

package app

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

// taken is a measurement of any kind as a request body; a blood pressure is written "124/81".
func taken(day, time, kind, value string) string {
	upper, lower, pair := strings.Cut(value, "/")
	body := `{"day":"` + day + `","time":"` + time + `","kind":"` + kind + `","value":` + upper
	if pair {
		body += `,"lower":` + lower
	}
	return body + `}`
}

func TestEveryKindOfMeasurementIsKeptWithinWhatAPersonCanHave(t *testing.T) {
	c := newClient(t)
	for kind, values := range map[string]struct{ fine, wrong []string }{
		"weight":         {[]string{"20", "79.6", "500"}, []string{"19.9", "500.1", "79.6/70"}},
		"waist":          {[]string{"30", "92.5", "300"}, []string{"29.9", "300.1", "92/90"}},
		"blood_pressure": {[]string{"124/81", "50/20", "300/200", "90.5/60.5"}, []string{"124", "49/30", "301/80", "124/19", "250/201", "80/80", "80/95", "124/null"}},
		"resting_pulse":  {[]string{"20", "58", "250"}, []string{"19", "251", "58/40"}},
		"temperature":    {[]string{"30", "36.8", "45"}, []string{"29.9", "45.1", "368", "36.8/36"}},
		"body_fat":       {[]string{"1", "18.5", "75"}, []string{"0.9", "75.1", "0", "18/17"}},
	} {
		for _, value := range values.wrong {
			c.do("POST", "/api/measurements", taken("2026-12-27", "07:05", kind, value), 400, nil)
		}
		for _, value := range values.fine {
			var saved Measurement
			c.do("POST", "/api/measurements", taken("2026-12-27", "07:05", kind, value), 201, &saved)
			if saved.Kind != kind || (saved.Lower != nil) != (kind == "blood_pressure") {
				t.Errorf("%s %s: saved %+v", kind, value, saved)
			}
		}
	}
	var day bodyDay
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 19 {
		t.Fatalf("the day holds %d measurements", len(day.Measurements))
	}
	// A pair comes back as a pair, a single value without a second one.
	raw, _ := json.Marshal(day.Measurements)
	if got := strings.Count(string(raw), `"lower"`); got != 4 || !strings.Contains(string(raw), `"kind":"blood_pressure","value":124,"lower":81}`) {
		t.Fatalf("lower values in the answer: %d in %s", got, raw)
	}
}

func TestBloodPressureStaysAPairWhenItIsChanged(t *testing.T) {
	c := newClient(t)
	var saved Measurement
	c.do("POST", "/api/measurements", taken("2026-12-27", "07:05", "blood_pressure", "124/81"), 201, &saved)
	for _, half := range []string{taken("2026-12-27", "07:05", "blood_pressure", "130"), taken("2026-12-27", "07:05", "blood_pressure", "130/140")} {
		c.do("PUT", "/api/measurements/"+itoa(saved.ID), half, 400, nil)
	}
	var changed Measurement
	c.do("PUT", "/api/measurements/"+itoa(saved.ID), taken("2026-12-27", "07:10", "blood_pressure", "118/76"), 200, &changed)
	if changed.Value != 118 || changed.Lower == nil || *changed.Lower != 76 || changed.Time != "07:10" {
		t.Fatalf("changed: %+v", changed)
	}
	var kept bodyDay
	c.do("GET", "/api/days/2026-12-27", "", 200, &kept)
	if len(kept.Measurements) != 1 || kept.Measurements[0].Value != 118 || kept.Measurements[0].Lower == nil || *kept.Measurements[0].Lower != 76 {
		t.Fatalf("kept after the change: %+v", kept.Measurements)
	}
	// Turned into a weight, it leaves no second value behind.
	c.do("PUT", "/api/measurements/"+itoa(saved.ID), weight("2026-12-27", "07:10", "80"), 200, nil)
	var day bodyDay
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 1 || day.Measurements[0].Kind != "weight" || day.Measurements[0].Lower != nil {
		t.Fatalf("after the change of kind: %+v", day.Measurements[0])
	}
}

func TestEveryKindHasItsOwnHistory(t *testing.T) {
	c := newClient(t)
	for _, m := range []string{
		taken("2026-12-24", "07:00", "blood_pressure", "130/86"), taken("2026-12-26", "07:00", "blood_pressure", "140/95"),
		taken("2026-12-26", "21:00", "blood_pressure", "122/80"), // the later one of the day counts
		taken("2026-12-27", "07:00", "blood_pressure", "120/77"),
		taken("2026-12-25", "07:00", "resting_pulse", "61"), taken("2026-12-27", "07:00", "resting_pulse", "57"),
		weight("2026-12-27", "07:00", "80"),
	} {
		c.do("POST", "/api/measurements", m, 201, nil)
	}
	var series Series
	c.do("GET", "/api/measurements?kind=blood_pressure&today=2026-12-27&days=3", "", 200, &series)
	raw, _ := json.Marshal(series.Days)
	if string(raw) != `[{"day":"2026-12-24","value":130,"lower":86},{"day":"2026-12-25","value":null},{"day":"2026-12-26","value":122,"lower":80},{"day":"2026-12-27","value":120,"lower":77}]` {
		t.Fatalf("days: %s", raw)
	}
	if series.Latest == nil || series.Latest.Value != 120 || *series.Latest.Lower != 77 || series.Measured != 3 ||
		series.Mean == nil || !near(series.Mean, 124) || series.MeanLower == nil || !near(series.MeanLower, 81) || !near(series.Change, -10) {
		t.Fatalf("blood pressure over three days: %+v, mean %v/%v", series, deref64(series.Mean), deref64(series.MeanLower))
	}
	series = Series{}
	c.do("GET", "/api/measurements?kind=resting_pulse&today=2026-12-27&days=3", "", 200, &series)
	if series.Measured != 2 || !near(series.Mean, 59) || series.MeanLower != nil || !near(series.Change, -4) || series.Latest.Lower != nil {
		t.Fatalf("pulse: %+v", series)
	}
	series = Series{}
	c.do("GET", "/api/measurements?kind=waist&today=2026-12-27&days=3", "", 200, &series)
	if series.Measured != 0 || series.Mean != nil || series.Latest != nil || len(series.Days) != 4 {
		t.Fatalf("nothing measured: %+v", series)
	}
}

func deref64(value *float64) float64 {
	if value == nil {
		return -1
	}
	return *value
}

func TestOnlyAWeightIsTakenForTheWeight(t *testing.T) {
	c := newClient(t)
	c.do("PUT", "/api/basics", `{"height":181,"born":1986,"sex":"m","activity":"sitting"}`, 204, nil)
	// Numbers that would pass for a weight, of kinds that are none.
	c.do("POST", "/api/measurements", taken("2026-12-27", "07:00", "waist", "92"), 201, nil)
	c.do("POST", "/api/measurements", taken("2026-12-27", "07:00", "blood_pressure", "124/81"), 201, nil)
	c.do("POST", "/api/measurements", taken("2026-12-27", "07:00", "resting_pulse", "58"), 201, nil)
	c.do("POST", "/api/workouts", visit("2026-12-27", `,"ended":"08:05"`), 201, nil) // timed, so its cost can be estimated from a weight
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if day.Need.Kcal != nil || len(day.Need.Missing) != 1 || day.Need.Missing[0] != "weight" || day.Burned.Missing != 1 || day.Burned.Needs != "weight" {
		t.Fatalf("something else was taken for the weight: need %+v, burned %+v", day.Need, day.Burned)
	}
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:00", "80"), 201, nil)
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if day.Need.Kcal == nil || day.Burned.Missing != 0 {
		t.Fatalf("with a weight: need %+v, burned %+v", day.Need, day.Burned)
	}
}

func TestTheSessionSaysWhatCanBeMeasured(t *testing.T) {
	c := newClient(t)
	var session struct {
		Kinds []struct {
			Kind      string
			Low, High float64
			Lower     *struct{ Low, High float64 }
		} `json:"body_kinds"`
	}
	c.do("GET", "/api/session", "", 200, &session)
	var names []string
	for _, kind := range session.Kinds {
		names = append(names, kind.Kind)
		if kind.Low >= kind.High || (kind.Lower != nil) != (kind.Kind == "blood_pressure") {
			t.Errorf("%+v", kind)
		}
	}
	if strings.Join(names, " ") != "weight waist blood_pressure resting_pulse temperature body_fat" || session.Kinds[2].Lower.High != 200 {
		t.Fatalf("kinds: %+v", session.Kinds)
	}
	// The interface has its texts by these names. A kind it does not know could be saved by a program and shown by nothing.
	source, err := os.ReadFile(root + "ui/src/api.ts")
	if err != nil {
		t.Fatal(err)
	}
	union := regexp.MustCompile(`export type BodyKind = ([^\n]+)`).FindSubmatch(source)
	if union == nil || strings.Join(regexp.MustCompile(`'([a-z_]+)'`).FindAllString(string(union[1]), -1), " ") != "'"+strings.Join(names, "' '")+"'" {
		t.Fatalf("the interface knows %s, the server %v", union, names)
	}
}

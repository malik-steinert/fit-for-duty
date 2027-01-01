package app

import (
	"strings"
	"testing"
)

func weight(day, time string, kg string) string {
	return `{"day":"` + day + `","time":"` + time + `","kind":"weight","value":` + kg + `}`
}

type bodyDay struct {
	Measurements []Measurement
}

func TestWeightIsKeptWithDayAndTime(t *testing.T) {
	c := newClient(t)
	var saved Measurement
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:05", "82.4"), 201, &saved)
	if saved.ID == 0 || saved.Day != "2026-12-27" || saved.Time != "07:05" || saved.Kind != "weight" || saved.Value != 82.4 {
		t.Fatalf("saved %+v", saved)
	}
	c.do("POST", "/api/measurements", weight("2026-12-27", "06:30", "82.9"), 201, nil)
	c.do("POST", "/api/measurements", weight("2026-12-26", "07:00", "83"), 201, nil)
	var day bodyDay
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 2 || day.Measurements[0].Value != 82.9 || day.Measurements[1] != saved {
		t.Fatalf("the day lists its measurements in the order of the clock: %+v", day.Measurements)
	}
	c.do("GET", "/api/days/2026-12-25", "", 200, &day)
	if day.Measurements == nil || len(day.Measurements) != 0 {
		t.Fatalf("a day without measurements has an empty list: %#v", day.Measurements)
	}

	var changed Measurement
	c.do("PUT", "/api/measurements/"+itoa(saved.ID), weight("2026-12-26", "21:00", "82.1"), 200, &changed)
	if changed != (Measurement{saved.ID, "2026-12-26", "21:00", "weight", 82.1, nil}) {
		t.Fatalf("changed %+v", changed)
	}
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 1 {
		t.Fatalf("the corrected measurement stayed on its old day: %+v", day.Measurements)
	}
	c.do("DELETE", "/api/measurements/"+itoa(saved.ID), "", 204, nil)
	c.do("DELETE", "/api/measurements/"+itoa(saved.ID), "", 404, nil)
	c.do("PUT", "/api/measurements/"+itoa(saved.ID), weight("2026-12-26", "21:00", "82.1"), 404, nil)
	c.do("PUT", "/api/measurements/x", weight("2026-12-26", "21:00", "82.1"), 404, nil)
	c.do("GET", "/api/days/2026-12-26", "", 200, &day)
	if len(day.Measurements) != 1 || day.Measurements[0].Value != 83 {
		t.Fatalf("day %+v", day.Measurements)
	}
}

func TestPeopleOnlySeeAndChangeTheirOwnMeasurements(t *testing.T) {
	c := newClient(t)
	var mine Measurement
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:05", "82.4"), 201, &mine)
	c.user = "jordan"
	var day bodyDay
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 0 {
		t.Fatalf("jordan sees the weight of morgan: %+v", day.Measurements)
	}
	c.do("PUT", "/api/measurements/"+itoa(mine.ID), weight("2026-12-27", "07:05", "60"), 404, nil)
	c.do("DELETE", "/api/measurements/"+itoa(mine.ID), "", 404, nil)
	var series Series
	c.do("GET", "/api/measurements?kind=weight&today=2026-12-27&days=7", "", 200, &series)
	if series.Latest != nil || series.Days[7].Value != nil {
		t.Fatalf("jordan sees the history of morgan: %+v", series)
	}
	c.user = "morgan"
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 1 || day.Measurements[0] != mine {
		t.Fatalf("somebody else changed the weight of morgan: %+v", day.Measurements)
	}
	c.user = ""
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:05", "82.4"), 401, nil)
	c.do("GET", "/api/measurements?kind=weight&today=2026-12-27&days=7", "", 401, nil)
}

func TestImplausibleMeasurementsAreRejected(t *testing.T) {
	c := newClient(t)
	for _, body := range []string{
		weight("2026-12-27", "07:05", "19.9"), weight("2026-12-27", "07:05", "500.1"), weight("2026-12-27", "07:05", "-80"),
		weight("2026-12-27", "07:05", "null"), weight("2026-12-27", "07:05", `"82"`),
		weight("2026-13-27", "07:05", "82"), weight("27.12.2026", "07:05", "82"), weight("2026-12-27", "7:05", "82"), weight("2026-12-27", "24:00", "82"),
		strings.Replace(weight("2026-12-27", "07:05", "82"), `"weight"`, `"mood"`, 1),
		strings.Replace(weight("2026-12-27", "07:05", "82"), `"kind":"weight",`, ``, 1),
		strings.Replace(weight("2026-12-27", "07:05", "82"), `"value":82`, `"value":82,"owner":"jordan"`, 1),
		`{"day":"2026-12-27","time":"07:05","kind":"weight"}`, `[]`, ``,
	} {
		c.do("POST", "/api/measurements", body, 400, nil)
	}
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:05", "20"), 201, nil)
	var top Measurement
	c.do("POST", "/api/measurements", weight("2026-12-27", "07:06", "500"), 201, &top)
	c.do("PUT", "/api/measurements/"+itoa(top.ID), weight("2026-12-27", "07:06", "501"), 400, nil)
	var day bodyDay
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Measurements) != 2 || day.Measurements[1].Value != 500 {
		t.Fatalf("a refused value changed something: %+v", day.Measurements)
	}
}

func values(series Series) (list []float64) {
	for _, day := range series.Days {
		if day.Value == nil {
			list = append(list, 0)
		} else {
			list = append(list, *day.Value)
		}
	}
	return list
}

func TestHistoryOfAMeasurementShowsOneValuePerMeasuredDay(t *testing.T) {
	c := newClient(t)
	var series Series
	get := func(today string, days int) {
		t.Helper()
		series = Series{}
		c.do("GET", "/api/measurements?kind=weight&today="+today+"&days="+itoa(int64(days)), "", 200, &series)
	}
	get("2026-12-27", 3)
	if series.Kind != "weight" || len(series.Days) != 4 || series.Days[0].Day != "2026-12-24" || series.Days[3].Day != "2026-12-27" ||
		series.Latest != nil || series.Change != nil || series.Days[3].Value != nil {
		t.Fatalf("nothing measured: %+v", series)
	}

	c.do("POST", "/api/measurements", weight("2026-11-01", "07:00", "85"), 201, nil) // long before
	get("2026-12-27", 3)
	if series.Latest == nil || series.Latest.Value != 85 || series.Latest.Day != "2026-11-01" || series.Change != nil {
		t.Fatalf("the last known weight counts, however old: %+v", series)
	}

	c.do("POST", "/api/measurements", weight("2026-12-24", "07:00", "84"), 201, nil)
	get("2026-12-27", 3)
	if series.Change != nil {
		t.Fatalf("one measured day is not a change: %+v", series)
	}
	c.do("POST", "/api/measurements", weight("2026-12-26", "21:30", "83.6"), 201, nil) // the later one of the day counts,
	c.do("POST", "/api/measurements", weight("2026-12-26", "07:00", "83.1"), 201, nil) // whichever was typed in last
	c.do("POST", "/api/measurements", weight("2026-12-28", "07:00", "70"), 201, nil)   // tomorrow, seen from the 27th
	get("2026-12-27", 3)
	if got := values(series); len(got) != 4 || got[0] != 84 || got[1] != 0 || got[2] != 83.6 || got[3] != 0 {
		t.Fatalf("days %v", got)
	}
	if series.Latest.Value != 83.6 || series.Latest.Time != "21:30" || series.Change == nil || *series.Change < -0.4001 || *series.Change > -0.3999 {
		t.Fatalf("latest %+v, change %v", series.Latest, series.Change)
	}
	get("2026-12-27", 1) // the window holds one measured day only
	if got := values(series); len(got) != 2 || got[0] != 83.6 || series.Change != nil {
		t.Fatalf("days %v, change %v", got, series.Change)
	}
	get("2026-12-28", 90)
	if len(series.Days) != 91 || series.Latest.Value != 70 || *series.Change != -15 {
		t.Fatalf("90 days: latest %+v, change %v", series.Latest, *series.Change)
	}

	for _, query := range []string{"kind=mood&today=2026-12-27&days=7", "today=2026-12-27&days=7", "kind=weight&today=27.12.2026&days=7",
		"kind=weight&today=2026-12-27&days=0", "kind=weight&today=2026-12-27&days=367", "kind=weight&today=2026-12-27"} {
		c.do("GET", "/api/measurements?"+query, "", 400, nil)
	}
}

type body struct {
	User     string
	Language string
	Height   *float64
}

func TestHeightIsSetOnceInTheAccount(t *testing.T) {
	c := newClient(t)
	var me body
	c.do("GET", "/api/session", "", 200, &me)
	if me.Height != nil {
		t.Fatalf("nobody said a height yet: %v", *me.Height)
	}
	c.do("PUT", "/api/basics", `{"height":183.5}`, 204, nil)
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil)
	c.do("GET", "/api/session", "", 200, &me)
	if me.Height == nil || *me.Height != 183.5 || me.Language != "de" {
		t.Fatalf("height and language live side by side: %+v", me)
	}
	c.do("PUT", "/api/language", `{"language":""}`, 204, nil)
	c.do("GET", "/api/session", "", 200, &me)
	if me.Height == nil || *me.Height != 183.5 || me.Language != "" {
		t.Fatalf("taking the language back took the height along: %+v", me)
	}
	for _, body := range []string{`{"height":49.9}`, `{"height":272.1}`, `{"height":"183"}`, `{}`, `{"height":183,"owner":"x"}`, ``} {
		var problem struct{ Code string }
		c.do("PUT", "/api/basics", body, 400, &problem)
		if strings.HasPrefix(body, `{"height":4`) || strings.HasPrefix(body, `{"height":2`) {
			if problem.Code != "height_invalid" {
				t.Fatalf("%s: code %q", body, problem.Code)
			}
		}
	}
	c.user = "jordan"
	me = body{}
	c.do("GET", "/api/session", "", 200, &me)
	if me.Height != nil {
		t.Fatalf("the height of one person reached another: %v", *me.Height)
	}
	c.user = "morgan"
	c.do("PUT", "/api/language", `{"language":"en"}`, 204, nil)
	c.do("PUT", "/api/basics", `{"height":null}`, 204, nil)
	me = body{}
	c.do("GET", "/api/session", "", 200, &me)
	if me.Height != nil || me.Language != "en" {
		t.Fatalf("taking the height back: %+v", me)
	}
	c.user = ""
	c.do("PUT", "/api/basics", `{"height":180}`, 401, nil)
}

func TestBodyValuesBelongToTheAccount(t *testing.T) {
	admin, phone, laptop, store := twoDevices(t)
	phone.want(204, "PUT", "/api/basics", `{"height":168}`)
	phone.want(201, "POST", "/api/measurements", weight("2026-12-27", "07:05", "61.5"))
	admin.want(201, "POST", "/api/measurements", weight("2026-12-27", "07:05", "82.4"))
	var export Export
	phone.call(200, "GET", "/api/export", "", &export)
	if export.Height == nil || *export.Height != 168 || len(export.Measurements) != 1 || export.Measurements[0].Value != 61.5 {
		t.Fatalf("export %+v", export)
	}
	phone.want(204, "PUT", "/api/account", `{"current":"`+secondSecret+`","name":"robin"}`)
	var me body
	var series Series
	laptop.call(200, "GET", "/api/session", "", &me)
	laptop.call(200, "GET", "/api/measurements?kind=weight&today=2026-12-27&days=7", "", &series)
	if me.User != "robin" || me.Height == nil || *me.Height != 168 || series.Latest == nil || series.Latest.Value != 61.5 {
		t.Fatalf("the new name lost body values: %+v, %+v", me, series)
	}
	admin.want(204, "DELETE", "/api/users/robin", "")
	var left int
	if err := store.queryRow("SELECT (SELECT COUNT(*) FROM measurements WHERE owner <> 'morgan') + (SELECT COUNT(*) FROM preferences)").Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted account left %d body values behind, %v", left, err)
	}
	admin.call(200, "GET", "/api/measurements?kind=weight&today=2026-12-27&days=7", "", &series)
	if series.Latest == nil || series.Latest.Value != 82.4 {
		t.Fatalf("deleting one account took the weight of another: %+v", series)
	}
}

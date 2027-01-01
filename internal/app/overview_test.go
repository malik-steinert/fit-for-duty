package app

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

// Like the workouts: whatever was logged last comes first, however often something else was eaten before.
func TestSuggestionsOfferFoodsByWhenTheyWereLastLogged(t *testing.T) {
	c := newClient(t)
	for _, day := range []string{"2026-12-20", "2026-12-21", "2026-12-22"} {
		c.do("POST", "/api/entries", `{"day":"`+day+`","time":"12:00","name":"Linsensuppe","kcal":400}`, 201, nil)
	}
	c.do("POST", "/api/entries", `{"day":"2026-12-24","time":"08:00","name":"Äpfel","amount":100,"kcal":52}`, 201, nil)
	c.do("POST", "/api/entries", `{"day":"2026-12-26","time":"08:00","name":"äpfel","amount":200,"kcal":104}`, 201, nil)
	c.do("POST", "/api/entries", `{"day":"2026-12-26","time":"07:30","name":"Kaffee","kcal":2}`, 201, nil)
	c.do("POST", "/api/entries", oats, 201, nil) // 2026-12-27
	c.do("POST", "/api/entries", `{"day":"2026-09-01","time":"12:00","name":"Sommersalat","kcal":250}`, 201, nil)

	names := func(query string) string {
		t.Helper()
		var found []Entry
		c.do("GET", "/api/suggestions?today=2026-12-27"+query, "", 200, &found)
		var names []string
		for _, entry := range found {
			names = append(names, entry.Name)
		}
		return strings.Join(names, ", ")
	}
	if got := names(""); got != "Haferflocken, äpfel, Kaffee, Linsensuppe, Sommersalat" {
		t.Fatalf("newest first, one line per name: %s", got)
	}
	if got := names("&q=S"); got != "Linsensuppe, Sommersalat" {
		t.Fatalf("a search is in the same order: %s", got)
	}
	var found []Entry
	c.do("GET", "/api/suggestions?today=2026-12-27&q=pfel", "", 200, &found)
	if len(found) != 1 || *found[0].Kcal != 104 || *found[0].Amount != 200 {
		t.Fatalf("a name stands for its latest entry: %+v", found)
	}
	// Up to the day that is asked for, as for workouts: what is planned for later is not an earlier meal.
	c.do("GET", "/api/suggestions?today=2026-12-25", "", 200, &found)
	if len(found) != 3 || found[0].Name != "Äpfel" || *found[0].Kcal != 52 || found[1].Name != "Linsensuppe" {
		t.Fatalf("until the 25th: %+v", found)
	}
	c.do("GET", "/api/suggestions?today=2026-12-27&q=HAFER", "", 200, &found)
	if len(found) != 1 || found[0].Name != "Haferflocken" {
		t.Fatalf("got %+v", found)
	}
	c.do("GET", "/api/suggestions?today=2026-12-27&q=%25", "", 200, &found)
	if len(found) != 0 {
		t.Fatalf("a percent sign must not act as a wildcard: %+v", found)
	}
}

func TestGoalAppliesFromItsStartUntilTheNextOne(t *testing.T) {
	c := newClient(t)
	c.do("PUT", "/api/goals/2026-12-01", `{"kcal":2400}`, 200, nil)
	c.do("PUT", "/api/goals/2026-12-20", `{"kcal":2200,"protein":140}`, 200, nil)
	c.do("PUT", "/api/goals/2026-12-20", `{"kcal":2100,"protein":140}`, 200, nil)
	for day, want := range map[string]float64{"2026-11-30": 0, "2026-12-19": 2400, "2026-12-20": 2100, "2026-12-31": 2100} {
		var got Day
		c.do("GET", "/api/days/"+day, "", 200, &got)
		if want == 0 && got.Goal != nil || want != 0 && (got.Goal == nil || *got.Goal.Kcal != want) {
			t.Fatalf("%s: goal %+v, want %v", day, got.Goal, want)
		}
	}
	c.do("PUT", "/api/goals/2026-12-20", `{"kcal":0}`, 400, nil)
	c.do("PUT", "/api/goals/2026-12-20", `{"protein":100}`, 400, nil)
}

func TestHistoryAveragesOnlyFinishedDaysWithEntries(t *testing.T) {
	c := newClient(t)
	c.do("PUT", "/api/goals/2026-12-01", `{"kcal":2000}`, 200, nil)
	for day, kcal := range map[string]string{
		"2026-12-13": "3000", "2026-12-12": "9000", // first day of the previous week and the day before it
		"2026-12-20": "1800", "2026-12-23": "2200", "2026-12-27": "300", // today is still running
	} {
		c.do("POST", "/api/entries", `{"day":"`+day+`","time":"12:00","name":"Essen","kcal":`+kcal+`}`, 201, nil)
	}
	var h History
	c.do("GET", "/api/history?today=2026-12-27&days=7", "", 200, &h)
	if len(h.Days) != 8 || h.Days[0].Day != "2026-12-20" || h.Days[7].Day != "2026-12-27" || h.Days[7].Total.Kcal != 300 {
		t.Fatalf("range %+v", h.Days)
	}
	if h.Days[1].Total != nil {
		t.Fatalf("a day without entries must stay empty, got %+v", h.Days[1].Total)
	}
	if h.LoggedDays != 2 || *h.Average != 2000 || *h.PreviousAverage != 3000 || *h.Days[0].Goal != 2000 {
		t.Fatalf("got %d days, average %v, previous %v", h.LoggedDays, *h.Average, *h.PreviousAverage)
	}
	c.do("GET", "/api/history?today=2026-12-27&days=367", "", 400, nil)
}

func TestIdentityHeaderFromStrangersIsIgnored(t *testing.T) {
	c := newClient(t)
	c.user = ""
	c.do("GET", "/api/days/2026-12-27", "", 401, nil)

	outside := App{auth: Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/32")}}}
	request, _ := http.NewRequest("GET", "/", nil)
	request.RemoteAddr = "192.168.1.50:1234"
	request.Header.Set("Remote-User", "morgan")
	if owner, _ := outside.owner(request); owner != "" {
		t.Fatalf("spoofed header accepted as %q", owner)
	}
}

func TestForeignWebsitesCannotWrite(t *testing.T) {
	c := newClient(t)
	request, _ := http.NewRequest("POST", c.base+"/api/entries", strings.NewReader(oats))
	request.Header.Set("Remote-User", "morgan")
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", response.StatusCode)
	}
}

func TestEveryRouteThatLooksBackNamesItsDayTheSame(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/entries", oats, 201, nil)
	for _, path := range []string{"/api/suggestions?q=hafer", "/api/exercises?q=bank", "/api/workouts?q=bank", "/api/history?days=7", "/api/training?days=7",
		"/api/measurements?kind=weight&days=7", "/api/progress?exercise=Bank&days=7"} {
		c.do("GET", path+"&today=2026-12-27", "", 200, nil)
		// Without the day, with a day that is none, and with the names some of these routes had before.
		for _, wrong := range []string{"", "&today=27.12.2026", "&today=", "&day=2026-12-27", "&until=2026-12-27"} {
			var said struct{ Error string }
			c.do("GET", path+wrong, "", 400, &said)
			if said.Error != "today must be a day like 2026-12-27" {
				t.Errorf("%s%s: %q", path, wrong, said.Error)
			}
		}
	}
	// Where a period is asked for, its length is checked the same way everywhere.
	for _, path := range []string{"/api/history", "/api/training", "/api/measurements?kind=weight", "/api/progress?exercise=Bank"} {
		for _, wrong := range []string{"", "&days=0", "&days=367", "&days=week"} {
			var said struct{ Error string }
			c.do("GET", path+strings.Replace("&today=2026-12-27"+wrong, "&", map[bool]string{true: "&", false: "?"}[strings.Contains(path, "?")], 1), "", 400, &said)
			if said.Error != "days must be between 1 and 366" {
				t.Errorf("%s %s: %q", path, wrong, said.Error)
			}
		}
	}
}

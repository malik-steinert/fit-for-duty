package app

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

type counting struct {
	User     string
	CarbUnit string `json:"carb_unit"`
}

// Units for insulin are shown to nobody who did not ask for them, and the choice of one person is not another's.
func TestEverybodyChoosesTheirOwnCarbUnit(t *testing.T) {
	c := newClient(t)
	var me counting
	c.do("GET", "/api/session", "", 200, &me)
	if me != (counting{"morgan", ""}) {
		t.Fatalf("nobody chose yet: %+v", me)
	}
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"ke"}`, 204, nil)
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"ke"}`, 204, nil) // choosing the same again is not an error
	c.do("GET", "/api/session", "", 200, &me)
	if me.CarbUnit != "ke" {
		t.Fatalf("session %+v", me)
	}
	c.user = "jordan"
	c.do("GET", "/api/session", "", 200, &me)
	if me != (counting{"jordan", ""}) {
		t.Fatalf("the choice of one person reached another: %+v", me)
	}
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"be"}`, 204, nil)
	c.user = "morgan"
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil) // another choice leaves this one alone
	c.do("GET", "/api/session", "", 200, &me)
	if me.CarbUnit != "ke" {
		t.Fatalf("session %+v", me)
	}
	c.do("PUT", "/api/carb-unit", `{"carb_unit":""}`, 204, nil)
	c.do("GET", "/api/session", "", 200, &me)
	if me.CarbUnit != "" {
		t.Fatalf("taken back, and still %+v", me)
	}
	var spoken struct{ Language string }
	if c.do("GET", "/api/session", "", 200, &spoken); spoken.Language != "de" {
		t.Fatalf("taking the unit back took the language along: %+v", spoken)
	}
}

func TestUnknownCarbUnitsAreRefused(t *testing.T) {
	c := newClient(t)
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"be"}`, 204, nil)
	for _, body := range []string{`{"carb_unit":"cu"}`, `{"carb_unit":"KE"}`, `{"carb_unit":"10"}`, `{"carb_unit":10}`, `{"unit":"ke"}`, `{}`, ``} {
		var problem struct{ Code string }
		c.do("PUT", "/api/carb-unit", body, 400, &problem)
		if (strings.Contains(body, `"carb_unit":"`) || body == `{}`) && problem.Code != "carb_unit_invalid" {
			t.Fatalf("%s: code %q", body, problem.Code)
		}
	}
	var me counting
	c.do("GET", "/api/session", "", 200, &me)
	if me.CarbUnit != "be" {
		t.Fatalf("a refused choice changed something: %+v", me)
	}
	c.user = ""
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"ke"}`, 401, nil)
}

// The choice is one of the person, like the language: it follows a new name, moves with an export and is gone with
// the account.
func TestTheCarbUnitBelongsToTheAccount(t *testing.T) {
	admin, phone, laptop, store := twoDevices(t)
	phone.want(204, "PUT", "/api/carb-unit", `{"carb_unit":"ke"}`)
	var me counting
	laptop.call(200, "GET", "/api/session", "", &me)
	if me != (counting{"jordan", "ke"}) {
		t.Fatalf("the other device does not follow: %+v", me)
	}
	phone.want(204, "PUT", "/api/account", `{"current":"`+secondSecret+`","name":"robin"}`)
	laptop.call(200, "GET", "/api/session", "", &me)
	if me != (counting{"robin", "ke"}) {
		t.Fatalf("the new name lost the unit: %+v", me)
	}
	admin.want(204, "DELETE", "/api/users/robin", "")
	if set, err := store.Preferences("robin"); err != nil || set != (Preferences{}) {
		t.Fatalf("a deleted account left its choice behind: %+v, %v", set, err)
	}
	admin.want(204, "PUT", "/api/carb-unit", `{"carb_unit":"be"}`)
	admin.want(204, "PUT", "/api/carb-unit", `{"carb_unit":""}`)
	var kept int
	if err := store.queryRow("SELECT COUNT(*) FROM preferences").Scan(&kept); err != nil || kept != 0 {
		t.Fatalf("%d choices are still stored, %v", kept, err)
	}
}

func TestTheCarbUnitMovesWithTheDiary(t *testing.T) {
	c := newClient(t)
	c.do("POST", "/api/entries", oats, 201, nil)
	if without, file := c.export(); without.CarbUnit != "" || strings.Contains(string(file), "carb_unit") {
		t.Fatalf("an export names a unit nobody chose: %s", file)
	}
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"be"}`, 204, nil)
	c.do("PUT", "/api/language", `{"language":"de"}`, 204, nil)
	export, file := c.export()
	if export.CarbUnit != "be" {
		t.Fatalf("the export says %q", export.CarbUnit)
	}
	chosen := func() (me counting) {
		c.do("GET", "/api/session", "", 200, &me)
		return me
	}

	c.user = "jordan" // nothing chosen: a look at the file says what would come along, reading it in brings it
	if looked, _ := c.take(file, true, 200); !slices.Contains(looked.Settings, "carb_unit") || chosen().CarbUnit != "" {
		t.Fatalf("a look at the file: %+v, chosen %+v", looked, chosen())
	}
	if done, _ := c.take(file, false, 200); !slices.Contains(done.Settings, "carb_unit") || chosen().CarbUnit != "be" {
		t.Fatalf("read in: %+v, chosen %+v", done, chosen())
	}

	c.user = "robin" // an own choice stays, also while something else comes along
	c.do("PUT", "/api/carb-unit", `{"carb_unit":"ke"}`, 204, nil)
	if done, _ := c.take(file, false, 200); strings.Join(done.Settings, " ") != "language" || chosen().CarbUnit != "ke" {
		t.Fatalf("read in: %+v, chosen %+v", done, chosen())
	}

	c.user = "ash" // a unit nobody counts in is a damaged file, as an unknown language is
	strange := strings.Replace(string(file), `"carb_unit":"be"`, `"carb_unit":"15"`, 1)
	if strange == string(file) {
		t.Fatal("the file does not name the unit as expected")
	}
	if _, problem := c.take([]byte(strange), false, 400); !strings.Contains(problem.Detail, "carb_unit") || chosen().CarbUnit != "" {
		t.Fatalf("refused with %+v, chosen %+v", problem, chosen())
	}
}

// The server keeps the choice, the interface does the counting: both must know the same units.
func TestServerAndInterfaceKnowTheSameCarbUnits(t *testing.T) {
	table := regexp.MustCompile(`export const carbUnits = \{ ([^}]+) \} as const`).FindStringSubmatch(read(t, "ui/src/insulin.ts"))
	if table == nil {
		t.Fatal("ui/src/insulin.ts has no table of units")
	}
	var offered, known []string
	for _, unit := range regexp.MustCompile(`(\w+): \d+`).FindAllStringSubmatch(table[1], -1) {
		offered = append(offered, unit[1])
	}
	for unit := range carbUnits {
		known = append(known, unit)
	}
	slices.Sort(offered)
	slices.Sort(known)
	if len(known) == 0 || !slices.Equal(offered, known) {
		t.Fatalf("interface %v, server %v", offered, known)
	}
}

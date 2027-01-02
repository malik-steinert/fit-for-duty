package app

import "net/http"

// carbUnits are the two ways people who work out insulin for a meal count its carbohydrates: in units of 10 grams
// (KE) or of 12 (BE). The server only keeps which one a person chose. The interface knows the grams and does the
// counting, also of the fat-protein units that go with them (ui/src/insulin.ts): it has to while a food is typed.
var carbUnits = map[string]bool{"ke": true, "be": true}

// putCarbUnit keeps the choice with the person. Empty takes it back, and nothing of this is shown.
func (a *App) putCarbUnit(owner string, r *http.Request) (int, any, error) {
	var given struct {
		CarbUnit *string `json:"carb_unit"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	if given.CarbUnit == nil || (*given.CarbUnit != "" && !carbUnits[*given.CarbUnit]) {
		return 0, nil, refusal{http.StatusBadRequest, "carb_unit_invalid"}
	}
	return http.StatusNoContent, nil, a.store.changePreferences(owner, func(p *Preferences) { p.CarbUnit = *given.CarbUnit })
}

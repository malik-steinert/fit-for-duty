package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"
)

// everyday is the level of physical activity without sport, as the DGE lists it for kinds of work (reference values
// for energy, question 9 of its FAQ on energy intake). The lower end of each range, because workouts are logged and
// added on their own. Nobody having chosen means a desk.
var everyday = map[string]float64{"": 1.4, "sitting": 1.4, "mixed": 1.6, "standing": 1.8, "heavy": 2.0}

const firstBirthYear, adultAge = 1900, 18 // the formula is one for adults

// resting is what a body burns in a day without doing anything, in kcal, by the formula the DGE gives (question 6 of
// the same FAQ). It asks for weight, age and sex, not for the height.
func resting(kg float64, age int, sex string) float64 {
	megajoules := 0.047*kg - 0.01452*float64(age) + 3.21
	if sex == "m" {
		megajoules += 1.009
	}
	return megajoules * 239
}

// Need is what a day costs. Everyday is resting times the level of everyday activity; Kcal adds the workouts.
// Both are missing while Missing names what the estimate waits for: weight, born, sex.
// Complete is false while a workout has a part nobody could estimate, which makes Kcal a lower bound.
type Need struct {
	Everyday *float64 `json:"everyday"`
	Kcal     *float64 `json:"kcal"`
	Complete bool     `json:"complete"`
	Missing  []string `json:"missing"`
}

// need puts a day together. What a workout burned includes what the body burns anyway in that time, so the time of
// the workouts is taken out of everyday life instead of being counted twice.
func (p Preferences) need(day string, kg *float64, burned Burned) Need {
	need := Need{Missing: []string{}}
	if kg == nil {
		need.Missing = append(need.Missing, "weight")
	}
	if p.Born == nil {
		need.Missing = append(need.Missing, "born")
	}
	if p.Sex == "" {
		need.Missing = append(need.Missing, "sex")
	}
	year, err := strconv.Atoi(day[:min(4, len(day))])
	if len(need.Missing) > 0 || err != nil {
		return need
	}
	base := resting(*kg, year-*p.Born, p.Sex) * everyday[p.Activity]
	total := base * (1 - min(burned.Seconds, 86400)/86400)
	if burned.Kcal != nil {
		total += *burned.Kcal
	}
	need.Everyday, need.Kcal, need.Complete = &base, &total, burned.Missing == 0
	return need
}

// balance is what was eaten minus what the day cost: negative is a deficit. A day without logged food has none,
// forgotten is not fasted; and without a known need there is nothing to compare with.
func balance(eaten Total, need Need) *float64 {
	if need.Kcal == nil || eaten.Entries == 0 {
		return nil
	}
	left := eaten.Kcal - *need.Kcal
	return &left
}

// weightOn picks the last body weight up to a day, or the first one ever for what was before it. The weights come in
// the order of their days.
func weightOn(weights []Measurement, day string) *float64 {
	if len(weights) == 0 {
		return nil
	}
	after := sort.Search(len(weights), func(i int) bool { return weights[i].Day > day })
	return &weights[max(after-1, 0)].Value
}

// putBasics sets what does not change from day to day: height, year of birth, sex and the level of everyday activity.
// Only what is named changes; null or an empty text takes a value back.
func (a *App) putBasics(owner string, r *http.Request) (int, any, error) {
	var given struct {
		Height   json.RawMessage `json:"height"`
		Born     json.RawMessage `json:"born"`
		Sex      *string         `json:"sex"`
		Activity *string         `json:"activity"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	if given.Height == nil && given.Born == nil && given.Sex == nil && given.Activity == nil {
		return 0, nil, badRequest("nothing to change")
	}
	null := []byte("null")
	var height *float64
	if given.Height != nil && !bytes.Equal(given.Height, null) {
		if err := json.Unmarshal(given.Height, &height); err != nil {
			return 0, nil, badRequest("height must be a number")
		}
		keep(1, height) // centimetres
		if !within(height, minHeight, maxHeight) {
			return 0, nil, refusal{http.StatusBadRequest, "height_invalid"}
		}
	}
	var born *int
	if given.Born != nil && !bytes.Equal(given.Born, null) {
		if err := json.Unmarshal(given.Born, &born); err != nil || !adultBorn(*born) {
			return 0, nil, refusal{http.StatusBadRequest, "born_invalid"}
		}
	}
	if given.Sex != nil && *given.Sex != "" && *given.Sex != "f" && *given.Sex != "m" {
		return 0, nil, badRequest("sex must be f, m or empty")
	}
	if _, known := everyday[deref(given.Activity)]; !known {
		return 0, nil, badRequest("unknown level of activity")
	}
	return http.StatusNoContent, nil, a.store.changePreferences(owner, func(p *Preferences) {
		if given.Height != nil {
			p.Height = height
		}
		if given.Born != nil {
			p.Born = born
		}
		if given.Sex != nil {
			p.Sex = *given.Sex
		}
		if given.Activity != nil {
			p.Activity = *given.Activity
		}
	})
}

// adultBorn says whether somebody born in that year can be an adult today; the estimate holds for adults.
func adultBorn(year int) bool { return year >= firstBirthYear && year <= time.Now().Year()-adultAge }

func deref(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

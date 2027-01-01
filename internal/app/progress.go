package app

import (
	"net/http"
	"strings"
)

// Progress is one exercise over time: for every day of a period the best it reached, plus the best day ever and
// the latest one, which may both lie before the period.
type Progress struct {
	Exercise string        `json:"exercise"` // as it was written last
	Measure  string        `json:"measure"`  // what Value counts: weight, assist, reps, distance or duration; empty if never done
	Days     []ProgressDay `json:"days"`
	Best     *ProgressDay  `json:"best"`
	Latest   *ProgressDay  `json:"latest"`
}

// ProgressDay is what was done of the exercise on one day. Value is the best set in the measure, or the sum of the
// day for distance and duration; Top is that best set and missing where the value is a sum.
type ProgressDay struct {
	Day   string   `json:"day"`
	Value *float64 `json:"value"`
	Top   *Set     `json:"top"`
	Sets  []Set    `json:"sets"`
}

// measureOf picks what progress in an exercise is counted by, from everything ever logged for it: the weight moved,
// else the help of a machine, else how far, else how long, else how often.
func measureOf(sets []Set) string {
	has := map[string]bool{}
	for _, set := range sets {
		has["weight"] = has["weight"] || set.Weight != nil
		has["assist"] = has["assist"] || set.Assist != nil
		has["distance"] = has["distance"] || set.Distance != nil
		has["duration"] = has["duration"] || set.Duration != nil
		has["reps"] = has["reps"] || set.Reps != nil
	}
	for _, measure := range []string{"weight", "assist", "distance", "duration", "reps"} {
		if has[measure] {
			return measure
		}
	}
	return ""
}

// summed measures add up over a day; the others take the best set.
var summed = map[string]bool{"distance": true, "duration": true}

func (set Set) in(measure string) *float64 {
	return map[string]*float64{"weight": set.Weight, "assist": set.Assist, "distance": set.Distance, "duration": set.Duration, "reps": set.Reps}[measure]
}

// better says whether a beats b in a measure. Less help of a machine is better, more of everything else; where the
// value is the same, more repetitions decide.
func better(measure string, a, b float64, repsA, repsB *float64) bool {
	if measure == "assist" {
		a, b = -a, -b
	}
	if a != b {
		return a > b
	}
	return repsA != nil && (repsB == nil || *repsA > *repsB)
}

func reduce(measure, day string, sets []Set) ProgressDay {
	result := ProgressDay{Day: day, Sets: sets}
	for i, set := range sets {
		value := set.in(measure)
		switch {
		case value == nil:
		case summed[measure]:
			sum := *value
			if result.Value != nil {
				sum += *result.Value
			}
			result.Value = &sum
		case result.Value == nil || better(measure, *value, *result.Value, set.Reps, result.Top.Reps):
			result.Value, result.Top = value, &sets[i]
		}
	}
	return result
}

func (d ProgressDay) beats(measure string, other *ProgressDay) bool {
	if d.Value == nil {
		return false
	}
	if other == nil {
		return true
	}
	var mine, theirs *float64
	if d.Top != nil && other.Top != nil {
		mine, theirs = d.Top.Reps, other.Top.Reps
	}
	return better(measure, *d.Value, *other.Value, mine, theirs)
}

// ProgressOf reads every set of exactly this exercise up to a day, in the order they were done.
func (s *Store) ProgressOf(owner, exercise string, day func(offset int) string, count int) (Progress, error) {
	progress := Progress{Exercise: strings.TrimSpace(exercise), Days: make([]ProgressDay, 0, count+1)}
	rows, err := s.query(`SELECT w.day, s.`+strings.ReplaceAll(setColumns, ", ", ", s.")+`
		FROM workout_sets s JOIN workouts w ON w.id = s.workout_id
		WHERE s.owner = ? AND s.exercise_key = ? AND w.day <= ?
		ORDER BY w.day, w.time, w.id, s.place`, owner, nameKey(exercise), day(0))
	if err != nil {
		return progress, err
	}
	defer rows.Close()
	var all []Set
	byDay := map[string][]Set{}
	var order []string
	for rows.Next() {
		var on string
		set, err := scanSet(rows, &on)
		if err != nil {
			return progress, err
		}
		if _, seen := byDay[on]; !seen {
			order = append(order, on)
		}
		byDay[on] = append(byDay[on], set)
		all = append(all, set)
		progress.Exercise = set.Exercise
	}
	if err := rows.Err(); err != nil {
		return progress, err
	}
	progress.Measure = measureOf(all)
	for _, on := range order {
		reduced := reduce(progress.Measure, on, byDay[on])
		if reduced.beats(progress.Measure, progress.Best) {
			progress.Best = &reduced
		}
		progress.Latest = &reduced
	}
	for offset := -count; offset <= 0; offset++ {
		on := day(offset)
		if sets, done := byDay[on]; done {
			progress.Days = append(progress.Days, reduce(progress.Measure, on, sets))
		} else {
			progress.Days = append(progress.Days, ProgressDay{Day: on, Sets: []Set{}})
		}
	}
	return progress, nil
}

func (a *App) getProgress(owner string, r *http.Request) (int, any, error) {
	exercise := strings.TrimSpace(r.FormValue("exercise"))
	if exercise == "" || !printable(exercise) {
		return 0, nil, badRequest("exercise is missing")
	}
	today, count, err := period(r)
	if err != nil {
		return 0, nil, err
	}
	progress, err := a.store.ProgressOf(owner, exercise, func(offset int) string { return today.AddDate(0, 0, offset).Format(dayLayout) }, count)
	return http.StatusOK, progress, err
}

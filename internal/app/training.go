package app

import (
	"net/http"
)

// Trained is the workouts of a period: one entry per day, and what they add up to. Previous counts the workouts of
// the period of the same length right before, to compare with.
type Trained struct {
	Days        []TrainedDay `json:"days"`
	Workouts    int          `json:"workouts"`
	TrainedDays int          `json:"trained_days"`
	Seconds     float64      `json:"seconds"` // of the workouts with an end
	Untimed     int          `json:"untimed"` // workouts without an end, which Seconds leaves out
	Previous    int          `json:"previous"`
}

type TrainedDay struct {
	Day      string           `json:"day"`
	Seconds  *float64         `json:"seconds"` // nil while no workout of the day has an end
	Untimed  int              `json:"untimed"`
	Workouts []TrainedWorkout `json:"workouts"`
}

// TrainedWorkout is a workout in short: when, how long, how much, and what it burned.
type TrainedWorkout struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	Time      string        `json:"time"`
	Ended     *string       `json:"ended"`
	Seconds   *float64      `json:"seconds"`
	Exercises int           `json:"exercises"` // different ones
	Sets      int           `json:"sets"`
	Burned    WorkoutBurned `json:"burned"`
}

func (w Workout) inShort() TrainedWorkout {
	short := TrainedWorkout{ID: w.ID, Name: w.Name, Time: w.Time, Ended: w.Ended, Sets: len(w.Sets)}
	if seconds := w.seconds(); seconds > 0 {
		short.Seconds = &seconds
	}
	different := map[string]bool{}
	for _, set := range w.Sets {
		different[nameKey(set.Exercise)] = true
	}
	short.Exercises = len(different)
	if w.Burned != nil {
		short.Burned = *w.Burned
	}
	return short
}

func (a *App) getTraining(owner string, r *http.Request) (int, any, error) {
	today, count, err := period(r)
	if err != nil {
		return 0, nil, err
	}
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format(dayLayout) }
	weights, err := a.store.MeasurementsBetween(owner, "weight", "", forever)
	if err != nil {
		return 0, nil, err
	}
	workouts, _, err := a.store.BurnedBetween(owner, day(-2*count-1), day(0), weights)
	if err != nil {
		return 0, nil, err
	}
	trained := Trained{Days: make([]TrainedDay, 0, count+1)}
	at := map[string]int{}
	for offset := -count; offset <= 0; offset++ {
		at[day(offset)] = len(trained.Days)
		trained.Days = append(trained.Days, TrainedDay{Day: day(offset), Workouts: []TrainedWorkout{}})
	}
	for _, w := range workouts {
		i, inPeriod := at[w.Day]
		if !inPeriod {
			trained.Previous++
			continue
		}
		on, short := &trained.Days[i], w.inShort()
		if len(on.Workouts) == 0 {
			trained.TrainedDays++
		}
		on.Workouts = append(on.Workouts, short)
		trained.Workouts++
		if short.Seconds == nil {
			on.Untimed++
			trained.Untimed++
			continue
		}
		sum := *short.Seconds
		if on.Seconds != nil {
			sum += *on.Seconds
		}
		on.Seconds = &sum
		trained.Seconds += *short.Seconds
	}
	return http.StatusOK, trained, nil
}

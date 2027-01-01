package app

import "time"

// met is what a kind of exercise costs in multiples of resting, taken from the 2024 Adult Compendium of Physical
// Activities (pacompendium.com): 02054 resistance training with several exercises, 02022 calisthenics at moderate effort,
// 02048 elliptical trainer at moderate effort, 02143 exercise to a video at moderate effort. They are rough on purpose:
// the app knows the kind of a set, not how hard it was.
var met = map[string]float64{"strength": 3.5, "functional": 3.8, "cardio": 5.0, "other": 4.0}

// WorkoutBurned is the energy of one workout: what was measured plus what is estimated for the rest.
// Complete is false while a part of the workout has neither; Needs then names what an estimate of it waits for:
// "weight" for a body weight, "end" for the end of the workout.
type WorkoutBurned struct {
	Kcal      *float64 `json:"kcal"`
	Estimated float64  `json:"estimated"`
	Complete  bool     `json:"complete"`
	Needs     string   `json:"needs"`
}

// burned adds up what a workout tells and estimates the rest as MET x body weight x hours, which includes what the body
// burns at rest in that time, as the displays of machines do.
//
// A value for the whole session wins. Else every set counts with its own value. A set without one is estimated from its
// duration; sets without a duration, as in strength training, share the time of the session that no set accounts for.
// Without a body weight, or without an end of the session for those sets, there is nothing to estimate from.
func (w Workout) burned(kg *float64) WorkoutBurned {
	if w.Kcal != nil {
		return WorkoutBurned{Kcal: w.Kcal, Complete: true}
	}
	var measured, estimated, timed, openMET float64
	var known, open, unknown int
	for _, set := range w.Sets {
		if set.Duration != nil {
			timed += *set.Duration
		}
		switch {
		case set.Kcal != nil:
			measured += *set.Kcal
			known++
		case kg == nil:
			unknown++
		case set.Duration != nil:
			estimated += met[set.Kind] * *kg * *set.Duration / 3600
		default:
			openMET += met[set.Kind]
			open++
		}
	}
	if open > 0 {
		if left := w.seconds() - timed; left > 0 {
			estimated += openMET / float64(open) * *kg * left / 3600
		} else {
			unknown += open
		}
	}
	burned := WorkoutBurned{Estimated: estimated, Complete: unknown == 0}
	if unknown > 0 {
		if burned.Needs = "end"; kg == nil {
			burned.Needs = "weight"
		}
	}
	if known > 0 || estimated > 0 {
		sum := measured + estimated
		burned.Kcal = &sum
	}
	return burned
}

// seconds is how long the workout lasted, 0 if nobody said when it ended.
func (w Workout) seconds() float64 {
	if w.Ended == nil {
		return 0
	}
	from, err := time.Parse("15:04", w.Time)
	to, err2 := time.Parse("15:04", *w.Ended)
	if err != nil || err2 != nil {
		return 0
	}
	return to.Sub(from).Seconds()
}

// BurnedBetween returns the workouts of these days, each with what it burned, and one sum per day with a workout.
// Estimates use the body weight of that time, see weightOn; weights are all weights of the owner.
func (s *Store) BurnedBetween(owner, from, to string, weights []Measurement) ([]Workout, map[string]Burned, error) {
	workouts, err := s.WorkoutsBetween(owner, from, to)
	if err != nil {
		return nil, nil, err
	}
	days := map[string]Burned{}
	for i := range workouts {
		w := &workouts[i]
		burned := w.burned(weightOn(weights, w.Day))
		w.Burned = &burned
		day := days[w.Day]
		day.Workouts++
		day.Seconds += max(w.seconds(), 0)
		day.Estimated += burned.Estimated
		if !burned.Complete {
			day.Missing++
			day.Needs = burned.Needs // the same for every workout of a day: either there is a body weight or not
		}
		if burned.Kcal != nil {
			sum := *burned.Kcal
			if day.Kcal != nil {
				sum += *day.Kcal
			}
			day.Kcal = &sum
		}
		days[w.Day] = day
	}
	return workouts, days, nil
}

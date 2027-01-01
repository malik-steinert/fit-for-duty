package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// Workout is one training session. It is made of sets like a meal is made of foods.
type Workout struct {
	ID     int64    `json:"id"`
	Day    string   `json:"day"`
	Time   string   `json:"time"`
	Name   string   `json:"name"`
	Note   string   `json:"note"`
	Ended  *string  `json:"ended"`  // when it was over, HH:MM; nil if nobody said
	Kcal   *float64 `json:"kcal"`   // energy of the whole session as a watch or an app measured it; replaces the sum of the sets
	Source string   `json:"source"` // manual or ai
	Sets   []Set    `json:"sets"`

	Estimate json.RawMessage `json:"estimate,omitempty"` // write only, what the model read
	Burned   *WorkoutBurned  `json:"burned,omitempty"`   // read only, see energy.go
}

// Set is one set of an exercise, or one go on a cardio machine, one walk, one game session.
// The kind only tells the form which fields to offer; any value may be given and a nil one is unknown.
type Set struct {
	Exercise  string   `json:"exercise"`
	Kind      string   `json:"kind"`       // strength, functional, cardio or other
	Weight    *float64 `json:"weight"`     // kilograms
	Assist    *float64 `json:"assist"`     // kilograms a machine takes off the body weight
	Reps      *float64 `json:"reps"`       // repetitions
	Duration  *float64 `json:"duration"`   // seconds
	Distance  *float64 `json:"distance"`   // metres
	Speed     *float64 `json:"speed"`      // kilometres per hour
	Level     *float64 `json:"level"`      // level or resistance of a machine
	Ascent    *float64 `json:"ascent"`     // metres climbed
	HeartRate *float64 `json:"heart_rate"` // average beats per minute
	Kcal      *float64 `json:"kcal"`
	Note      string   `json:"note"`
}

// Exercise is something done before, with the sets of the last time.
type Exercise struct {
	Exercise string `json:"exercise"`
	Kind     string `json:"kind"`
	Day      string `json:"day"`
	Sets     []Set  `json:"sets"`
}

const (
	recentWorkouts = 10 // how many earlier workouts are offered for repeating
	exerciseDays   = 183
	exerciseLimit  = 12
)

// Burned sums the energy that is known. Missing counts the workouts that did not tell all of theirs,
// so with a missing one the sum is a lower bound.
type Burned struct {
	Workouts  int      `json:"workouts"`
	Kcal      *float64 `json:"kcal"`
	Estimated float64  `json:"estimated"` // the part of Kcal that nobody measured
	Missing   int      `json:"missing"`
	Needs     string   `json:"needs"` // what an estimate of the missing part waits for: weight, end, or nothing
	Seconds   float64  `json:"-"`     // how long the workouts took that have an end
}

const setColumns = "exercise, kind, weight, assist, reps, duration, distance, speed, level, ascent, heart_rate, kcal, note"

// inTx runs the statements of one change together. Inside, only tx may be used: SQLite has a single connection.
func (s *Store) inTx(change func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AddWorkout(owner string, w Workout) (Workout, error) {
	err := s.inTx(func(tx *sql.Tx) (err error) {
		w.ID, err = s.addWorkout(tx, owner, w)
		return err
	})
	w.Estimate = nil
	return w, err
}

func (s *Store) addWorkout(tx *sql.Tx, owner string, w Workout) (id int64, err error) {
	now := timestamp()
	id, err = s.insertInto(tx, `INSERT INTO workouts (owner, day, time, ended, name, note, kcal, source, estimate, created, updated)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, owner, w.Day, w.Time, w.Ended, w.Name, w.Note, w.Kcal, w.Source, rawText(w.Estimate), now, now)
	if err != nil {
		return 0, err
	}
	return id, s.addSets(tx, owner, id, 0, w.Sets)
}

// Addition is what joins a workout that is already there: the next exercise of the same visit to the gym.
type Addition struct {
	Name     string          `json:"name"` // a new title for the whole workout, or empty to keep the old one
	Sets     []Set           `json:"sets"`
	Estimate json.RawMessage `json:"estimate"`
	Ended    *string         `json:"ended"` // the clock of the person while adding: the workout has lasted at least until now
}

// ExtendWorkout appends the sets and returns the whole workout. What a model read is kept next to what it read before.
func (s *Store) ExtendWorkout(owner string, id int64, add Addition) (Workout, error) {
	var day string
	err := s.inTx(func(tx *sql.Tx) error {
		var name, began string
		var read, ended *string
		var sets int
		err := tx.QueryRow(s.sql("SELECT day, time, ended, name, estimate, (SELECT COUNT(*) FROM workout_sets WHERE workout_id = ?) FROM workouts WHERE id = ? AND owner = ?"),
			id, id, owner).Scan(&day, &began, &ended, &name, &read, &sets)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if sets+len(add.Sets) > maxSets {
			return badRequest("a workout has 1 to 200 sets")
		}
		if add.Name != "" {
			name = add.Name
		}
		if add.Ended != nil && *add.Ended > began && (ended == nil || *add.Ended > *ended) { // the end never moves back
			ended = add.Ended
		}
		if _, err := tx.Exec(s.sql("UPDATE workouts SET name = ?, ended = ?, updated = ? WHERE id = ?"), name, ended, timestamp(), id); err != nil {
			return err
		}
		if add.Estimate != nil {
			if _, err := tx.Exec(s.sql("UPDATE workouts SET source = 'ai', estimate = ? WHERE id = ?"), readings(read, add.Estimate), id); err != nil {
				return err
			}
		}
		return s.addSets(tx, owner, id, sets, add.Sets)
	})
	if err != nil {
		return Workout{}, err
	}
	return s.workout(owner, day, id)
}

// JoinWorkouts moves everything of one workout into another one of the same day and deletes the first. The sets stand in
// the order of the clock, the joined workout begins when the earlier one began. name is its new title, or empty to keep it.
func (s *Store) JoinWorkouts(owner string, from, into int64, name string) (Workout, error) {
	type part struct {
		day, time, name, note, source string
		kcal, sets                    *float64
		read, ended                   *string
		count                         int
	}
	var day string
	err := s.inTx(func(tx *sql.Tx) error {
		load := func(id int64) (p part, err error) {
			err = tx.QueryRow(s.sql(`SELECT day, time, ended, name, note, source, kcal, estimate,
				(SELECT SUM(kcal) FROM workout_sets WHERE workout_id = ?), (SELECT COUNT(*) FROM workout_sets WHERE workout_id = ?)
				FROM workouts WHERE id = ? AND owner = ?`), id, id, id, owner).Scan(&p.day, &p.time, &p.ended, &p.name, &p.note, &p.source, &p.kcal, &p.read, &p.sets, &p.count)
			if errors.Is(err, sql.ErrNoRows) {
				err = ErrNotFound
			}
			return p, err
		}
		a, err := load(from)
		if err != nil {
			return err
		}
		b, err := load(into)
		if err != nil {
			return err
		}
		switch {
		case a.day != b.day:
			return badRequest("only workouts of the same day can be joined")
		case a.count+b.count > maxSets:
			return badRequest("a workout has 1 to 200 sets")
		}
		day = b.day
		first, second, secondID := a, b, into // by the clock; of two at the same minute the one that stays comes first
		if b.time <= a.time {
			first, second, secondID = b, a, from
		}
		// Make room behind the first one's sets, then let them follow each other under the id that stays.
		if _, err := tx.Exec(s.sql("UPDATE workout_sets SET place = place + ? WHERE workout_id = ?"), first.count, secondID); err != nil {
			return err
		}
		if _, err := tx.Exec(s.sql("UPDATE workout_sets SET workout_id = ? WHERE workout_id = ?"), into, from); err != nil {
			return err
		}
		joined := b
		joined.time = first.time
		// It lasted until the later one was over, or at least until that one began.
		end := second.time
		for _, p := range []part{first, second} {
			if p.ended != nil && *p.ended > end {
				end = *p.ended
			}
		}
		if joined.ended = nil; end > joined.time {
			joined.ended = &end
		}
		if name != "" {
			joined.name = name
		}
		joined.note = shorten(strings.Join(nonEmpty(first.note, second.note), " · "), 500)
		joined.kcal = nil
		if a.kcal != nil || b.kcal != nil { // what a watch measured for one of them, plus what the other one knows
			sum := 0.0
			for _, p := range []part{a, b} {
				if p.kcal != nil {
					sum += *p.kcal
				} else if p.sets != nil {
					sum += *p.sets
				}
			}
			joined.kcal = &sum
		}
		var read *string
		for _, p := range []part{first, second} {
			if p.read != nil {
				text := readings(read, json.RawMessage(*p.read))
				read = &text
			}
		}
		if a.source == "ai" {
			joined.source = "ai"
		}
		if _, err := tx.Exec(s.sql("UPDATE workouts SET time = ?, ended = ?, name = ?, note = ?, kcal = ?, source = ?, estimate = ?, updated = ? WHERE id = ?"),
			joined.time, joined.ended, joined.name, joined.note, joined.kcal, joined.source, read, timestamp(), into); err != nil {
			return err
		}
		_, err = tx.Exec(s.sql("DELETE FROM workouts WHERE id = ?"), from)
		return err
	})
	if err != nil {
		return Workout{}, err
	}
	return s.workout(owner, day, into)
}

func nonEmpty(texts ...string) (kept []string) {
	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}
	return kept
}

func (s *Store) workout(owner, day string, id int64) (Workout, error) {
	list, err := s.WorkoutsOn(owner, day)
	for _, w := range list {
		if w.ID == id {
			return w, err
		}
	}
	return Workout{}, errors.Join(err, ErrNotFound)
}

// readings puts what a model read for an addition behind what is kept already, as {"parts":[...]}. They are only there
// to be looked at later, so the oldest ones go when the column would overflow.
func readings(kept *string, next json.RawMessage) string {
	var parts []json.RawMessage
	if kept != nil {
		var several struct {
			Parts []json.RawMessage `json:"parts"`
		}
		if json.Unmarshal([]byte(*kept), &several) == nil && several.Parts != nil {
			parts = several.Parts
		} else {
			parts = []json.RawMessage{json.RawMessage(*kept)}
		}
	}
	var several struct {
		Parts []json.RawMessage `json:"parts"`
	}
	if json.Unmarshal(next, &several) == nil && several.Parts != nil { // what was kept for a workout that is joined to this one
		parts = append(parts, several.Parts...)
	} else {
		parts = append(parts, next)
	}
	for {
		joined, err := json.Marshal(map[string][]json.RawMessage{"parts": parts})
		if err == nil && len(joined) <= maxEstimates || len(parts) == 1 {
			return string(joined)
		}
		parts = parts[1:]
	}
}

func (s *Store) UpdateWorkout(owner string, id int64, w Workout) (Workout, error) {
	w.ID = id
	err := s.inTx(func(tx *sql.Tx) error {
		if err := oneRow(tx.Exec(s.sql(`UPDATE workouts SET day = ?, time = ?, ended = ?, name = ?, note = ?, kcal = ?, source = ?,
			estimate = COALESCE(?, estimate), updated = ? WHERE id = ? AND owner = ?`),
			w.Day, w.Time, w.Ended, w.Name, w.Note, w.Kcal, w.Source, rawText(w.Estimate), timestamp(), id, owner)); err != nil {
			return err
		}
		if _, err := tx.Exec(s.sql("DELETE FROM workout_sets WHERE workout_id = ?"), id); err != nil {
			return err
		}
		return s.addSets(tx, owner, id, 0, w.Sets)
	})
	w.Estimate = nil
	return w, err
}

func (s *Store) DeleteWorkout(owner string, id int64) error {
	return s.inTx(func(tx *sql.Tx) error {
		if err := oneRow(tx.Exec(s.sql("DELETE FROM workouts WHERE id = ? AND owner = ?"), id, owner)); err != nil {
			return err
		}
		_, err := tx.Exec(s.sql("DELETE FROM workout_sets WHERE workout_id = ?"), id)
		return err
	})
}

// addSets puts the sets behind the ones that are there already; first is the place of the first new one.
func (s *Store) addSets(tx *sql.Tx, owner string, workout int64, first int, sets []Set) error {
	for place, set := range sets {
		if _, err := tx.Exec(s.sql(`INSERT INTO workout_sets (workout_id, owner, place, exercise_key, `+setColumns+`)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), workout, owner, first+place, nameKey(set.Exercise), set.Exercise, set.Kind,
			set.Weight, set.Assist, set.Reps, set.Duration, set.Distance, set.Speed, set.Level, set.Ascent, set.HeartRate, set.Kcal, set.Note); err != nil {
			return err
		}
	}
	return nil
}

func scanSet(row interface{ Scan(...any) error }, extra ...any) (Set, error) {
	var set Set
	err := row.Scan(append(extra, &set.Exercise, &set.Kind, &set.Weight, &set.Assist, &set.Reps, &set.Duration, &set.Distance, &set.Speed,
		&set.Level, &set.Ascent, &set.HeartRate, &set.Kcal, &set.Note)...)
	return set, err
}

// RecentWorkouts returns workouts up to a day to be repeated, newest first. A title that was used several times stands
// for its latest workout, so the list does not grow with every week. A query narrows them down to those that have it in
// their title or in the name of an exercise.
func (s *Store) RecentWorkouts(owner, until, query string) ([]Workout, error) {
	query = nameKey(query)
	matching := map[int64]bool{}
	if query != "" {
		ids, err := s.query("SELECT DISTINCT workout_id FROM workout_sets WHERE owner = ? AND "+s.speaks.position+"(exercise_key, ?) > 0", owner, query)
		if err != nil {
			return nil, err
		}
		defer ids.Close()
		for ids.Next() {
			var id int64
			if err := ids.Scan(&id); err != nil {
				return nil, err
			}
			matching[id] = true
		}
		if err := ids.Err(); err != nil {
			return nil, err
		}
		ids.Close() // SQLite has one connection, the next query needs it
	}
	rows, err := s.query("SELECT id, day, name FROM workouts WHERE owner = ? AND day <= ? ORDER BY day DESC, time DESC, id DESC", owner, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type found struct {
		id  int64
		day string
	}
	var latest []found
	seen := map[string]bool{}
	for rows.Next() && len(latest) < recentWorkouts {
		var f found
		var name string
		if err := rows.Scan(&f.id, &f.day, &name); err != nil {
			return nil, err
		}
		key := nameKey(name)
		if seen[key] || query != "" && !strings.Contains(key, query) && !matching[f.id] {
			continue
		}
		seen[key] = true
		latest = append(latest, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	list := []Workout{}
	for _, f := range latest {
		w, err := s.workout(owner, f.day, f.id)
		if err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, nil
}

func (a *App) getWorkouts(owner string, r *http.Request) (int, any, error) {
	today, err := lookBack(r)
	if err != nil {
		return 0, nil, err
	}
	query := strings.TrimSpace(r.FormValue("q"))
	if !printable(query) { // no name can contain it, and some databases refuse to look
		return http.StatusOK, []Workout{}, nil
	}
	list, err := a.store.RecentWorkouts(owner, today.Format(dayLayout), query)
	return http.StatusOK, list, err
}

func (s *Store) WorkoutsOn(owner, day string) ([]Workout, error) {
	return s.WorkoutsBetween(owner, day, day)
}

func (s *Store) WorkoutsBetween(owner, from, to string) ([]Workout, error) {
	rows, err := s.query(`SELECT id, day, time, ended, name, note, kcal, source FROM workouts
		WHERE owner = ? AND day BETWEEN ? AND ? ORDER BY day, time, id`, owner, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, at := []Workout{}, map[int64]int{}
	for rows.Next() {
		w := Workout{Sets: []Set{}}
		if err := rows.Scan(&w.ID, &w.Day, &w.Time, &w.Ended, &w.Name, &w.Note, &w.Kcal, &w.Source); err != nil {
			return nil, err
		}
		at[w.ID] = len(list)
		list = append(list, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // SQLite has one connection, the next query needs it
	sets, err := s.query(`SELECT workout_id, `+setColumns+` FROM workout_sets
		WHERE workout_id IN (SELECT id FROM workouts WHERE owner = ? AND day BETWEEN ? AND ?) ORDER BY workout_id, place`, owner, from, to)
	if err != nil {
		return nil, err
	}
	defer sets.Close()
	for sets.Next() {
		var id int64
		set, err := scanSet(sets, &id)
		if err != nil {
			return nil, err
		}
		list[at[id]].Sets = append(list[at[id]].Sets, set)
	}
	return list, sets.Err()
}

// Exercises lists what was done since the given day, most recent first, each with the sets of its latest session.
func (s *Store) Exercises(owner, query, since string) ([]Exercise, error) {
	return s.exercises(`w.day >= ? AND `+s.speaks.position+`(s.exercise_key, ?) > 0`, owner, since, nameKey(query))
}

// LastTime returns the sets of the exercise of exactly this name from the latest workout before a day, or nothing.
// What is being logged for that day is thereby never compared with itself.
func (s *Store) LastTime(owner, name, before string) ([]Exercise, error) {
	return s.exercises(`w.day < ? AND s.exercise_key = ?`, owner, before, nameKey(name))
}

func (s *Store) exercises(where, owner, day, key string) ([]Exercise, error) {
	rows, err := s.query(`SELECT s.workout_id, w.day, s.`+strings.ReplaceAll(setColumns, ", ", ", s.")+`
		FROM workout_sets s JOIN workouts w ON w.id = s.workout_id
		WHERE s.owner = ? AND `+where+`
		ORDER BY w.day DESC, w.time DESC, w.id DESC, s.place LIMIT 1000`, owner, day, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Exercise{}
	type latest struct {
		workout int64
		at      int
	}
	seen := map[string]latest{}
	for rows.Next() {
		var workout int64
		var day string
		set, err := scanSet(rows, &workout, &day)
		if err != nil {
			return nil, err
		}
		key := nameKey(set.Exercise)
		known, ok := seen[key]
		switch {
		case !ok && len(list) < exerciseLimit:
			seen[key] = latest{workout, len(list)}
			list = append(list, Exercise{set.Exercise, set.Kind, day, []Set{set}})
		case ok && known.workout == workout:
			list[known.at].Sets = append(list[known.at].Sets, set)
		}
	}
	return list, rows.Err()
}

func (a *App) getExercises(owner string, r *http.Request) (int, any, error) {
	today, err := lookBack(r)
	if err != nil {
		return 0, nil, err
	}
	query := strings.TrimSpace(r.FormValue("q"))
	if !printable(query) { // no name can contain it, and some databases refuse to look
		return http.StatusOK, []Exercise{}, nil
	}
	if r.FormValue("last") != "" {
		found, err := a.store.LastTime(owner, query, today.Format(dayLayout))
		return http.StatusOK, found, err
	}
	found, err := a.store.Exercises(owner, query, today.AddDate(0, 0, -exerciseDays).Format(dayLayout))
	return http.StatusOK, found, err
}

func (a *App) postWorkout(owner string, r *http.Request) (int, any, error) {
	workout, err := readWorkout(r)
	if err != nil {
		return 0, nil, err
	}
	saved, err := a.store.AddWorkout(owner, workout)
	return http.StatusCreated, saved, err
}

func (a *App) putWorkout(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	workout, err := readWorkout(r)
	if err != nil {
		return 0, nil, err
	}
	saved, err := a.store.UpdateWorkout(owner, id, workout)
	return http.StatusOK, saved, err
}

// postWorkoutSets adds to a workout what was done next, so that one visit to the gym stays one workout.
func (a *App) postWorkoutSets(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	var add Addition
	if err := readJSON(r, &add); err != nil {
		return 0, nil, err
	}
	add.Name = strings.Join(strings.Fields(add.Name), " ")
	switch {
	case utf8.RuneCountInString(add.Name) > 120 || !printable(add.Name):
		return 0, nil, badRequest("name must have at most 120 printable characters")
	case add.Estimate != nil && (len(add.Estimate) > 12<<10 || add.Estimate[0] != '{'):
		return 0, nil, badRequest("invalid estimate")
	case add.Ended != nil && !validClock(*add.Ended):
		return 0, nil, badRequest("invalid time")
	case len(add.Sets) == 0 || len(add.Sets) > maxSets:
		return 0, nil, badRequest("a workout has 1 to 200 sets")
	}
	for i := range add.Sets {
		if problem := add.Sets[i].check(); problem != "" {
			return 0, nil, badRequest(fmt.Sprintf("set %d: %s", i+1, problem))
		}
	}
	grown, err := a.store.ExtendWorkout(owner, id, add)
	return http.StatusOK, grown, err
}

// postWorkoutJoin lets one workout become part of another one: exercises logged one by one are one visit to the gym.
func (a *App) postWorkoutJoin(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	var given struct {
		Into int64  `json:"into"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	given.Name = strings.Join(strings.Fields(given.Name), " ")
	switch {
	case given.Into <= 0 || given.Into == id:
		return 0, nil, badRequest("into must name another workout")
	case utf8.RuneCountInString(given.Name) > 120 || !printable(given.Name):
		return 0, nil, badRequest("name must have at most 120 printable characters")
	}
	joined, err := a.store.JoinWorkouts(owner, id, given.Into, given.Name)
	return http.StatusOK, joined, err
}

func (a *App) deleteWorkout(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.DeleteWorkout(owner, id)
}

const (
	maxEstimates    = 60_000
	maxSets         = 200
	maxWorkoutBytes = 128 << 10 // a long session with every field filled, plus what the model read
)

var setKinds = map[string]bool{"strength": true, "functional": true, "cardio": true, "other": true}

// validClock accepts HH:MM, the only form in which two times of a day compare as texts.
func validClock(text string) bool {
	clock, err := time.Parse("15:04", text)
	return err == nil && clock.Format("15:04") == text
}

func readWorkout(r *http.Request) (Workout, error) {
	var w Workout
	if err := readJSON(r, &w); err != nil {
		return w, err
	}
	err := w.check() // tidies w, so before w is handed back
	return w, err
}

// check tidies a workout and says what is wrong with it, in words that are safe to show.
func (w *Workout) check() error {
	w.Name, w.Note = strings.Join(strings.Fields(w.Name), " "), strings.Join(strings.Fields(w.Note), " ")
	if w.Source == "" {
		w.Source = "manual"
	}
	if w.Ended != nil && *w.Ended == "" {
		w.Ended = nil
	}
	w.Burned = nil
	keep(1, w.Kcal)
	switch {
	case w.Name == "" || utf8.RuneCountInString(w.Name) > 120 || !printable(w.Name):
		return badRequest("name must have 1 to 120 printable characters")
	case utf8.RuneCountInString(w.Note) > 500 || !printable(w.Note):
		return badRequest("note must have at most 500 printable characters")
	case !validDay(w.Day):
		return badRequest("invalid day")
	case !validClock(w.Time):
		return badRequest("invalid time")
	case w.Ended != nil && (!validClock(*w.Ended) || *w.Ended <= w.Time):
		return badRequest("ended must be a time after the beginning")
	case w.Source != "manual" && w.Source != "ai":
		return badRequest("source must be manual or ai")
	case w.Estimate != nil && (len(w.Estimate) > 12<<10 || w.Estimate[0] != '{'):
		return badRequest("invalid estimate")
	case !within(w.Kcal, 0, 20000):
		return badRequest("kcal must be between 0 and 20000")
	case len(w.Sets) == 0 || len(w.Sets) > maxSets:
		return badRequest("a workout has 1 to 200 sets")
	}
	for i := range w.Sets {
		if problem := w.Sets[i].check(); problem != "" {
			return badRequest(fmt.Sprintf("set %d: %s", i+1, problem))
		}
	}
	return nil
}

// setDecimals is how fine each number of a set is kept, in the unit it is stored in: kilograms to ten grams, metres
// whole (the form shows them as kilometres with three decimals), km/h to a hundredth. Repetitions and seconds are
// whole by nature, and one that is not is refused. measures in ui/src/training.ts says the same for the form.
var setDecimals = map[string]int{"weight": 2, "assist": 2, "distance": 0, "speed": 2, "level": 1, "ascent": 0, "heart_rate": 0, "kcal": 1}

// check tidies the set and returns what is wrong with it, in words that are safe to show.
func (set *Set) check() string {
	set.Exercise, set.Note = strings.Join(strings.Fields(set.Exercise), " "), strings.Join(strings.Fields(set.Note), " ")
	whole := func(value *float64) bool { return value == nil || *value == math.Trunc(*value) }
	keep(setDecimals["weight"], set.Weight)
	keep(setDecimals["assist"], set.Assist)
	keep(setDecimals["distance"], set.Distance)
	keep(setDecimals["speed"], set.Speed)
	keep(setDecimals["level"], set.Level)
	keep(setDecimals["ascent"], set.Ascent)
	keep(setDecimals["heart_rate"], set.HeartRate)
	keep(setDecimals["kcal"], set.Kcal)
	switch {
	case set.Exercise == "" || utf8.RuneCountInString(set.Exercise) > 120 || !printable(set.Exercise):
		return "exercise must have 1 to 120 printable characters"
	case !setKinds[set.Kind]:
		return "kind must be strength, functional, cardio or other"
	case utf8.RuneCountInString(set.Note) > 200 || !printable(set.Note):
		return "note must have at most 200 printable characters"
	case !within(set.Weight, 0, 1000):
		return "weight must be between 0 and 1000 kg"
	case !within(set.Assist, 0, 500):
		return "assist must be between 0 and 500 kg"
	case !within(set.Reps, 1, 10000) || !whole(set.Reps):
		return "reps must be a whole number between 1 and 10000"
	case !within(set.Duration, 1, 48*3600) || !whole(set.Duration):
		return "duration must be whole seconds, at most two days"
	case !within(set.Distance, 0, 1_000_000):
		return "distance must be between 0 and 1000 km"
	case !within(set.Speed, 0, 200):
		return "speed must be between 0 and 200 km/h"
	case !within(set.Level, 0, 1000):
		return "level must be between 0 and 1000"
	case !within(set.Ascent, 0, 20000):
		return "ascent must be between 0 and 20000 m"
	case !within(set.HeartRate, 20, 250):
		return "heart rate must be between 20 and 250"
	case !within(set.Kcal, 0, 20000):
		return "kcal must be between 0 and 20000"
	}
	return ""
}

// WorkoutEstimate is what the model read from photos and description. It is only stored once somebody confirms it.
type WorkoutEstimate struct {
	Name  string   `json:"name"`
	Kcal  *float64 `json:"kcal"`
	Sets  []Set    `json:"sets"`
	Note  string   `json:"note"`
	Model string   `json:"model"`
}

func (a *App) postWorkoutEstimate(owner string, r *http.Request) (int, any, error) {
	state, err := a.aiOn()
	if err != nil {
		return 0, nil, err
	}
	hint, pictures, err := estimateForm(r)
	if err != nil {
		return 0, nil, err
	}
	answer, err := a.ask(r.Context(), owner, state, workoutPrompt(hint, len(pictures), spokenIn(r)), pictures)
	if err != nil {
		return 0, nil, err
	}
	estimate, err := readWorkoutEstimate(answer)
	estimate.Model = state.Model
	return http.StatusOK, estimate, err
}

func workoutPrompt(hint string, photos int, language string) string {
	var b strings.Builder
	b.WriteString("You fill in a training diary from what a person shows or tells about one workout.\n")
	if photos > 0 {
		fmt.Fprintf(&b, `There are %d photos. They may show the summary screen of a cardio machine, a watch or an app, a training plan or
handwritten notes. Read the values that are written there.
`, photos)
	} else {
		b.WriteString("There is no photo.\n")
	}
	if hint != "" {
		fmt.Fprintf(&b, "The person describes the workout as: %q\n", hint)
		if photos > 0 {
			b.WriteString("The description names what was done; the photos give the numbers, unless the description states them.\n")
		}
	}
	b.WriteString(`Rules:
- One element of "sets" per set: "3 sets of 10 at 60 kg" are three elements. One go on a cardio machine, a run, a walk, a hike
  or a game session (for example Beat Saber) is one element.
- "kind" is "strength" for machines and free weights, "functional" for bodyweight and functional exercises, "cardio" for
  endurance including walking and hiking, "other" for games and anything else.
- Use null for every value that is neither shown nor told. Never guess a number, least of all "kcal".
- "assist_kg" is the counterweight of an assisted machine, for example assisted pull-ups or dips: the kilograms it takes
  off the body weight. Such a set has no "weight_kg".
- A superset is written as its sets in the order they were done, alternating between its exercises. The order says it,
  so do not number the rounds in notes.
- "note" of a set is for what the other fields cannot say. What holds for every set of an exercise ("per dumbbell",
  "each side") goes on its first set only.
- weight_kg in kilograms, duration_s in seconds, distance_m in metres, speed_kmh in km/h, ascent_m in metres climbed,
  heart_rate as the average in beats per minute, "level" for the level or resistance of a machine.
- The outer "kcal" is the energy of the whole workout, only if a watch or an app states one for all of it; "kcal" of a set
  is what a machine states for that go.
`)
	fmt.Fprintf(&b, "- Write \"name\" and \"note\" in %s and keep the names of exercises the way the person wrote them. ", languages[language].name)
	b.WriteString(`"name" is a short title
  for the workout. The outer "note" is one short sentence about what could not be read, or empty.
- If nothing about training can be recognised, return an empty "sets" list.
Reply with JSON only, no prose, no code fence:
{"name":"...","kcal":null,"sets":[{"exercise":"...","kind":"strength","weight_kg":null,"assist_kg":null,"reps":null,"duration_s":null,"distance_m":null,"speed_kmh":null,"level":null,"ascent_m":null,"heart_rate":null,"kcal":null,"note":""}],"note":""}`)
	return b.String()
}

// readWorkoutEstimate accepts JSON wrapped in prose or a code fence, but no implausible numbers.
func readWorkoutEstimate(answer string) (WorkoutEstimate, error) {
	var raw struct {
		Name string   `json:"name"`
		Kcal *float64 `json:"kcal"`
		Note string   `json:"note"`
		Sets []struct {
			Exercise  string   `json:"exercise"`
			Kind      string   `json:"kind"`
			Weight    *float64 `json:"weight_kg"`
			Assist    *float64 `json:"assist_kg"`
			Reps      *float64 `json:"reps"`
			Duration  *float64 `json:"duration_s"`
			Distance  *float64 `json:"distance_m"`
			Speed     *float64 `json:"speed_kmh"`
			Level     *float64 `json:"level"`
			Ascent    *float64 `json:"ascent_m"`
			HeartRate *float64 `json:"heart_rate"`
			Kcal      *float64 `json:"kcal"`
			Note      string   `json:"note"`
		} `json:"sets"`
	}
	unreadable := aiError{"ai_unreadable", ""}
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start || json.Unmarshal([]byte(answer[start:end+1]), &raw) != nil || len(raw.Sets) > maxSets || !within(raw.Kcal, 0, 20000) {
		return WorkoutEstimate{}, unreadable
	}
	estimate := WorkoutEstimate{Name: shorten(raw.Name, 120), Kcal: raw.Kcal, Note: shorten(raw.Note, 300), Sets: []Set{}}
	for _, read := range raw.Sets {
		set := Set{shorten(read.Exercise, 120), read.Kind, read.Weight, read.Assist, read.Reps, read.Duration, read.Distance, read.Speed, read.Level,
			read.Ascent, read.HeartRate, read.Kcal, shorten(read.Note, 200)}
		if set.Exercise == "" {
			continue
		}
		if !setKinds[set.Kind] {
			set.Kind = "other"
		}
		if set.Duration != nil { // machines show seconds, models sometimes calculate
			*set.Duration = math.Round(*set.Duration)
		}
		if set.check() != "" {
			return WorkoutEstimate{}, unreadable
		}
		estimate.Sets = append(estimate.Sets, set)
	}
	if len(estimate.Sets) == 0 {
		return WorkoutEstimate{}, aiError{"ai_no_workout", ""}
	}
	if estimate.Name == "" {
		estimate.Name = estimate.Sets[0].Exercise
	}
	return estimate, nil
}

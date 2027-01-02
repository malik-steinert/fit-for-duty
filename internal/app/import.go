package app

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Reading an export in again, here or on another server. An import only adds: what the diary holds is neither
// changed nor removed, and what it holds already is not added a second time. So a file can be read in twice, into
// an empty account or into one that is in use, and a wrong file can do no more than add entries.

const (
	exportFormat   = 2 // 2: measurements of more kinds than the weight, a blood pressure with its lower value
	maxImportBytes = 16 << 20
	importTime     = 5 * time.Minute // a diary of years, row by row, on a slow database
)

// Tally counts the records of one kind in a file: those that are new here, and those the diary holds already.
type Tally struct {
	New   int `json:"new"`
	Known int `json:"known"`
}

// Imported says what a file holds for this diary, and whether it was written.
type Imported struct {
	From         string   `json:"from"` // the account the file was exported from
	Exported     string   `json:"exported"`
	Entries      Tally    `json:"entries"`
	Workouts     Tally    `json:"workouts"`
	Measurements Tally    `json:"measurements"`
	Goals        Tally    `json:"goals"`
	Settings     []string `json:"settings"` // what was not set here and comes from the file
	Saved        bool     `json:"saved"`
}

// problem is a refusal that names the place, for a file nobody can look through by hand.
type problem struct {
	status int
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

func (p problem) Error() string { return p.Code + ": " + p.Detail }

func notAnExport(where string, err error) problem {
	detail := where
	var said badRequest
	if errors.As(err, &said) {
		detail += ": " + said.Error()
	}
	return problem{http.StatusBadRequest, "import_invalid", detail}
}

// postImport reads an export in, or with ?check=1 only says what it would add.
func (a *App) postImport(owner string, r *http.Request) (int, any, error) {
	var file Export
	if err := json.NewDecoder(r.Body).Decode(&file); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return 0, nil, problem{http.StatusRequestEntityTooLarge, "import_too_large", ""}
		}
		return 0, nil, notAnExport("", nil)
	}
	switch {
	case file.Format > exportFormat:
		return 0, nil, problem{http.StatusBadRequest, "import_newer", ""}
	case file.Format < 0 || file.Exported == "" || !printable(file.Exported) || len(file.Exported) > 40 || !printable(file.User) || len(file.User) > 200:
		return 0, nil, notAnExport("", nil) // every export says when it was made
	}
	picture, err := file.check()
	if err != nil {
		return 0, nil, err
	}
	result, err := a.store.Import(owner, file, picture, r.FormValue("check") == "")
	return http.StatusOK, result, err
}

// check tidies everything in the file the way the forms do, and refuses the file with the first record that is
// wrong. It returns the profile picture, re-encoded like any other.
func (file *Export) check() (picture []byte, err error) {
	for i := range file.Entries {
		file.Entries[i].ID, file.Entries[i].Estimate = 0, nil // what a model read is not part of an export
		if err := file.Entries[i].check(); err != nil {
			return nil, notAnExport(fmt.Sprintf("entry %d", i+1), err)
		}
	}
	for i := range file.Workouts {
		file.Workouts[i].ID, file.Workouts[i].Estimate = 0, nil
		if err := file.Workouts[i].check(); err != nil {
			return nil, notAnExport(fmt.Sprintf("workout %d", i+1), err)
		}
	}
	for i := range file.Measurements {
		file.Measurements[i].ID = 0
		if err := file.Measurements[i].check(); err != nil {
			return nil, notAnExport(fmt.Sprintf("measurement %d", i+1), err)
		}
	}
	days := map[string]bool{}
	for i := range file.Goals {
		goal := &file.Goals[i]
		if err := goal.check(); err != nil {
			return nil, notAnExport(fmt.Sprintf("goal %d", i+1), err)
		}
		if days[goal.ValidFrom] {
			return nil, notAnExport(fmt.Sprintf("goal %d", i+1), badRequest("a second goal from the same day"))
		}
		days[goal.ValidFrom] = true
	}
	_, activity := everyday[file.Activity]
	switch {
	case file.Language != "" && languages[file.Language].name == "":
		return nil, notAnExport("language", nil)
	case !within(file.Height, minHeight, maxHeight):
		return nil, notAnExport("height", nil)
	case file.Born != nil && !adultBorn(*file.Born):
		return nil, notAnExport("born", nil)
	case file.Sex != "" && file.Sex != "f" && file.Sex != "m":
		return nil, notAnExport("sex", nil)
	case !activity:
		return nil, notAnExport("activity", nil)
	case file.CarbUnit != "" && !carbUnits[file.CarbUnit]:
		return nil, notAnExport("carb_unit", nil)
	case file.Picture == "":
		return nil, nil
	}
	_, encoded, _ := strings.Cut(file.Picture, ";base64,") // anything else leaves nothing to decode, which is no picture
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > maxAvatarBytes {
		return nil, notAnExport("picture", nil)
	}
	if picture, err = cleanAvatar(bytes.NewReader(raw)); err != nil {
		return nil, notAnExport("picture", nil)
	}
	return picture, nil
}

// same is what makes two records the same one: everything a person entered, without the number of the row.
func same(record any) string {
	raw, err := json.Marshal(record)
	if err != nil {
		panic(err) // plain values only
	}
	return string(raw)
}

// missing returns the records of a file that the diary does not hold. A record that stands in the file more often
// than in the diary is missing that many times: two coffees of the same minute are two coffees.
func missing[T any](file, here []T, strip func(T) T) (add []T, tally Tally) {
	held := map[string]int{}
	for _, record := range here {
		held[same(strip(record))]++
	}
	for _, record := range file {
		if key := same(strip(record)); held[key] > 0 {
			held[key]--
			tally.Known++
			continue
		}
		add = append(add, record)
		tally.New++
	}
	return add, tally
}

// Import adds what the checked file holds and the diary of the owner does not. Without write it only counts.
// Everything is written together or not at all.
func (s *Store) Import(owner string, file Export, picture []byte, write bool) (Imported, error) {
	result := Imported{From: file.User, Exported: file.Exported, Settings: []string{}}
	// Read first, write after: a query next to an open transaction would wait for it for good.
	entries, err := s.entries("SELECT "+entryColumns+" FROM entries WHERE owner = ?", owner)
	if err != nil {
		return result, err
	}
	workouts, err := s.WorkoutsBetween(owner, "", forever)
	if err != nil {
		return result, err
	}
	measurements, err := s.MeasurementsBetween(owner, "", "", forever)
	if err != nil {
		return result, err
	}
	goals, err := s.GoalsUntil(owner, forever)
	if err != nil {
		return result, err
	}
	set, err := s.Preferences(owner)
	if err != nil {
		return result, err
	}
	hasPicture, err := s.avatarVersion(owner)
	if err != nil {
		return result, err
	}

	var newEntries []Entry
	newEntries, result.Entries = missing(file.Entries, entries, func(e Entry) Entry { e.ID, e.Estimate = 0, nil; return e })
	var newWorkouts []Workout
	newWorkouts, result.Workouts = missing(file.Workouts, workouts, func(w Workout) Workout { w.ID, w.Estimate, w.Burned = 0, nil, nil; return w })
	var newMeasurements []Measurement
	newMeasurements, result.Measurements = missing(file.Measurements, measurements, func(m Measurement) Measurement { m.ID = 0; return m })
	// A day has one goal. The one that is here stays, whatever the file says about that day.
	var newGoals []Goal
	newGoals, result.Goals = missing(file.Goals, goals, func(g Goal) Goal { return Goal{ValidFrom: g.ValidFrom} })

	// What is set here stays as well; the file only fills what is empty.
	fill := Preferences{}
	if set.Language == "" && file.Language != "" {
		fill.Language, result.Settings = file.Language, append(result.Settings, "language")
	}
	if set.Height == nil && file.Height != nil {
		fill.Height, result.Settings = file.Height, append(result.Settings, "height")
	}
	if set.Born == nil && file.Born != nil {
		fill.Born, result.Settings = file.Born, append(result.Settings, "born")
	}
	if set.Sex == "" && file.Sex != "" {
		fill.Sex, result.Settings = file.Sex, append(result.Settings, "sex")
	}
	if set.Activity == "" && file.Activity != "" {
		fill.Activity, result.Settings = file.Activity, append(result.Settings, "activity")
	}
	if set.CarbUnit == "" && file.CarbUnit != "" {
		fill.CarbUnit, result.Settings = file.CarbUnit, append(result.Settings, "carb_unit")
	}
	if hasPicture != "" {
		picture = nil
	}
	if picture != nil {
		result.Settings = append(result.Settings, "picture")
	}
	if !write {
		return result, nil
	}

	err = s.inTx(func(tx *sql.Tx) error {
		for _, entry := range newEntries {
			if _, err := s.addEntry(tx, owner, entry); err != nil {
				return err
			}
		}
		for _, workout := range newWorkouts {
			if _, err := s.addWorkout(tx, owner, workout); err != nil {
				return err
			}
		}
		for _, measurement := range newMeasurements {
			if _, err := s.addMeasurement(tx, owner, measurement); err != nil {
				return err
			}
		}
		for _, g := range newGoals {
			if _, err := tx.Exec(s.sql("INSERT INTO goals (owner, valid_from, kcal, protein, carbs, fat) VALUES (?, ?, ?, ?, ?, ?)"),
				owner, g.ValidFrom, g.Kcal, g.Protein, g.Carbs, g.Fat); err != nil {
				return err
			}
		}
		if fill != (Preferences{}) {
			err := s.changePreferencesIn(tx, owner, func(p *Preferences) {
				if p.Language == "" {
					p.Language = fill.Language
				}
				if p.Height == nil {
					p.Height = fill.Height
				}
				if p.Born == nil {
					p.Born = fill.Born
				}
				if p.Sex == "" {
					p.Sex = fill.Sex
				}
				if p.Activity == "" {
					p.Activity = fill.Activity
				}
				if p.CarbUnit == "" {
					p.CarbUnit = fill.CarbUnit
				}
			})
			if err != nil {
				return err
			}
		}
		if picture != nil {
			return s.setAvatarIn(tx, owner, picture)
		}
		return nil
	})
	result.Saved = err == nil
	return result, err
}

package app

import (
	"fmt"
	"net/http"
)

// Measurement is one value of the body at one moment. A blood pressure is one measurement of two values: Value is
// the upper one and Lower the lower one. No other kind has a Lower.
type Measurement struct {
	ID    int64    `json:"id"`
	Day   string   `json:"day"`
	Time  string   `json:"time"`
	Kind  string   `json:"kind"`
	Value float64  `json:"value"`
	Lower *float64 `json:"lower,omitempty"`
}

// Limits are what is plausible for a person.
type Limits struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

// BodyKind is something that can be measured. Lower is set for the one kind that has two values. Decimals is how
// fine it is kept: what a scale, a tape or a thermometer shows. The session tells the interface.
type BodyKind struct {
	Kind string `json:"kind"`
	Limits
	Lower    *Limits `json:"lower"`
	Decimals int     `json:"decimals"`
}

// bodyKinds are the values that can be measured, in the order the interface offers them. A further one is a line here,
// its name in BodyKind of ui/src/api.ts and its texts in the catalogs; the table holds any kind.
var bodyKinds = []BodyKind{
	{"weight", Limits{20, 500}, nil, 2},                      // kilograms
	{"waist", Limits{30, 300}, nil, 1},                       // centimetres
	{"blood_pressure", Limits{50, 300}, &Limits{20, 200}, 0}, // mmHg
	{"resting_pulse", Limits{20, 250}, nil, 0},               // beats per minute
	{"temperature", Limits{30, 45}, nil, 2},                  // degrees Celsius
	{"body_fat", Limits{1, 75}, nil, 1},                      // per cent
}

func bodyKind(name string) (BodyKind, bool) {
	for _, kind := range bodyKinds {
		if kind.Kind == name {
			return kind, true
		}
	}
	return BodyKind{}, false
}

const minHeight, maxHeight = 50, 272 // centimetres

// MeasuredDay has no value on a day without a measurement: nothing is filled in between two measurements.
type MeasuredDay struct {
	Day   string   `json:"day"`
	Value *float64 `json:"value"`
	Lower *float64 `json:"lower,omitempty"`
}

// Series is one kind of measurement over the days up to today.
type Series struct {
	Kind string        `json:"kind"`
	Days []MeasuredDay `json:"days"`
	// Latest is the last measurement up to today, however long ago.
	Latest *Measurement `json:"latest"`
	// Change is the last value of these days minus their first, nil unless two of the days were measured.
	Change *float64 `json:"change"`
	// Measured is how many of these days have a value, Mean the mean of those values, nil without one.
	Measured  int      `json:"measured"`
	Mean      *float64 `json:"mean"`
	MeanLower *float64 `json:"mean_lower,omitempty"`
}

const measurementColumns = "id, day, time, kind, value, value2"

func (s *Store) measurements(query string, args ...any) ([]Measurement, error) {
	rows, err := s.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Measurement{}
	for rows.Next() {
		var m Measurement
		if err := rows.Scan(&m.ID, &m.Day, &m.Time, &m.Kind, &m.Value, &m.Lower); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *Store) AddMeasurement(owner string, m Measurement) (Measurement, error) {
	return s.addMeasurement(s.db, owner, m)
}

func (s *Store) addMeasurement(run runner, owner string, m Measurement) (Measurement, error) {
	now, err := timestamp(), error(nil)
	m.ID, err = s.insertInto(run, "INSERT INTO measurements (owner, day, time, kind, value, value2, created, updated) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		owner, m.Day, m.Time, m.Kind, m.Value, m.Lower, now, now)
	return m, err
}

func (s *Store) UpdateMeasurement(owner string, id int64, m Measurement) (Measurement, error) {
	m.ID = id
	return m, oneRow(s.exec("UPDATE measurements SET day = ?, time = ?, kind = ?, value = ?, value2 = ?, updated = ? WHERE id = ? AND owner = ?",
		m.Day, m.Time, m.Kind, m.Value, m.Lower, timestamp(), id, owner))
}

func (s *Store) DeleteMeasurement(owner string, id int64) error {
	return oneRow(s.exec("DELETE FROM measurements WHERE id = ? AND owner = ?", id, owner))
}

func (s *Store) MeasurementsOn(owner, day string) ([]Measurement, error) {
	return s.measurements("SELECT "+measurementColumns+" FROM measurements WHERE owner = ? AND day = ? ORDER BY time, id", owner, day)
}

// MeasurementsBetween returns one kind, or all of them for an empty kind, in the order they were taken.
func (s *Store) MeasurementsBetween(owner, kind, from, to string) ([]Measurement, error) {
	return s.measurements("SELECT "+measurementColumns+` FROM measurements
		WHERE owner = ? AND (kind = ? OR ? = '') AND day BETWEEN ? AND ? ORDER BY day, time, id`, owner, kind, kind, from, to)
}

func readMeasurement(r *http.Request) (Measurement, error) {
	var given struct {
		Day   string   `json:"day"`
		Time  string   `json:"time"`
		Kind  string   `json:"kind"`
		Value *float64 `json:"value"`
		Lower *float64 `json:"lower"`
	}
	if err := readJSON(r, &given); err != nil {
		return Measurement{}, err
	}
	if given.Value == nil {
		return Measurement{}, badRequest("value is missing")
	}
	m := Measurement{Day: given.Day, Time: given.Time, Kind: given.Kind, Value: *given.Value, Lower: given.Lower}
	err := m.check() // tidies m, so before m is handed back
	return m, err
}

// check tidies a measurement and says what is wrong with it, in words that are safe to show.
func (m *Measurement) check() error {
	kind, known := bodyKind(m.Kind)
	keep(kind.Decimals, &m.Value, m.Lower)
	switch {
	case !validDay(m.Day):
		return badRequest("invalid day")
	case !validClock(m.Time):
		return badRequest("invalid time")
	case !known:
		return badRequest("unknown kind of measurement")
	case !within(&m.Value, kind.Low, kind.High):
		return badRequest(fmt.Sprintf("value must be between %v and %v", kind.Low, kind.High))
	case kind.Lower == nil && m.Lower != nil:
		return badRequest("only a blood pressure has a lower value")
	case kind.Lower == nil:
		return nil
	case m.Lower == nil || !within(m.Lower, kind.Lower.Low, kind.Lower.High):
		return badRequest(fmt.Sprintf("lower must be between %v and %v", kind.Lower.Low, kind.Lower.High))
	case *m.Lower >= m.Value:
		return badRequest("lower must be below value")
	}
	return nil
}

func (a *App) postMeasurement(owner string, r *http.Request) (int, any, error) {
	m, err := readMeasurement(r)
	if err != nil {
		return 0, nil, err
	}
	saved, err := a.store.AddMeasurement(owner, m)
	return http.StatusCreated, saved, err
}

func (a *App) putMeasurement(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	m, err := readMeasurement(r)
	if err != nil {
		return 0, nil, err
	}
	saved, err := a.store.UpdateMeasurement(owner, id, m)
	return http.StatusOK, saved, err
}

func (a *App) deleteMeasurement(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.DeleteMeasurement(owner, id)
}

// getMeasurements answers with one value per day: the last one taken on it.
func (a *App) getMeasurements(owner string, r *http.Request) (int, any, error) {
	kind := r.FormValue("kind")
	if _, known := bodyKind(kind); !known {
		return 0, nil, badRequest("unknown kind of measurement")
	}
	today, count, err := period(r)
	if err != nil {
		return 0, nil, err
	}
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format(dayLayout) }
	taken, err := a.store.MeasurementsBetween(owner, kind, day(-count), day(0))
	if err != nil {
		return 0, nil, err
	}
	last := map[string]Measurement{}
	for _, m := range taken {
		last[m.Day] = m // in the order of the clock, so the last one of a day stays
	}
	series := Series{Kind: kind, Days: make([]MeasuredDay, 0, count+1)}
	var first, latest *float64
	var sum, sumLower float64
	for offset := -count; offset <= 0; offset++ {
		d := MeasuredDay{Day: day(offset)}
		if m, measured := last[d.Day]; measured {
			d.Value, d.Lower = &m.Value, m.Lower
			if first == nil {
				first = &m.Value
			} else {
				latest = &m.Value
			}
			series.Measured++
			sum += m.Value
			if m.Lower != nil {
				sumLower += *m.Lower
			}
		}
		series.Days = append(series.Days, d)
	}
	if latest != nil {
		change := *latest - *first
		series.Change = &change
	}
	if series.Measured > 0 {
		mean := sum / float64(series.Measured)
		series.Mean = &mean
		if known, _ := bodyKind(kind); known.Lower != nil {
			meanLower := sumLower / float64(series.Measured)
			series.MeanLower = &meanLower
		}
	}
	before, err := a.store.measurements("SELECT "+measurementColumns+` FROM measurements
		WHERE owner = ? AND kind = ? AND day <= ? ORDER BY day DESC, time DESC, id DESC LIMIT 1`, owner, kind, day(0))
	if len(before) > 0 {
		series.Latest = &before[0]
	}
	return http.StatusOK, series, err
}

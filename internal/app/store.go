package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db     *sql.DB
	speaks dialect
}

// Entry is one thing eaten or drunk. A nil nutrient is unknown, which is not the same as zero.
type Entry struct {
	ID       int64    `json:"id"`
	Day      string   `json:"day"`
	Time     string   `json:"time"`
	Name     string   `json:"name"`
	Amount   *float64 `json:"amount"`
	Unit     string   `json:"unit"`
	Kcal     *float64 `json:"kcal"`
	Protein  *float64 `json:"protein"`
	Carbs    *float64 `json:"carbs"`
	Sugar    *float64 `json:"sugar"` // grams, part of the carbohydrates
	Fat      *float64 `json:"fat"`
	Caffeine *float64 `json:"caffeine"` // milligrams
	Source   string   `json:"source"`   // manual or ai

	Estimate json.RawMessage `json:"estimate,omitempty"` // write only, see migrations
}

// Total sums known values. The missing counters tell how many entries lack a nutrient.
type Total struct {
	Entries        int      `json:"entries"`
	Kcal           float64  `json:"kcal"`
	Protein        *float64 `json:"protein"`
	Carbs          *float64 `json:"carbs"`
	Sugar          *float64 `json:"sugar"`
	Fat            *float64 `json:"fat"`
	Caffeine       *float64 `json:"caffeine"`
	MissingProtein int      `json:"missing_protein"`
	MissingCarbs   int      `json:"missing_carbs"`
	MissingSugar   int      `json:"missing_sugar"`
	MissingFat     int      `json:"missing_fat"`

	MissingCaffeine int `json:"missing_caffeine"`
}

const entryColumns = "id, day, time, name, amount, unit, kcal, protein, carbs, sugar, fat, caffeine, source"

func scanEntry(row interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	err := row.Scan(&e.ID, &e.Day, &e.Time, &e.Name, &e.Amount, &e.Unit, &e.Kcal, &e.Protein, &e.Carbs, &e.Sugar, &e.Fat, &e.Caffeine, &e.Source)
	return e, err
}

func (s *Store) AddEntry(owner string, e Entry) (Entry, error) { return s.addEntry(s.db, owner, e) }

// addEntry works on the database or within a transaction.
func (s *Store) addEntry(run runner, owner string, e Entry) (Entry, error) {
	now, err := timestamp(), error(nil)
	e.ID, err = s.insertInto(run, `INSERT INTO entries (owner, day, time, name, name_key, amount, unit, kcal, protein, carbs, sugar, fat, caffeine,
		source, estimate, created, updated) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		owner, e.Day, e.Time, e.Name, nameKey(e.Name), e.Amount, e.Unit, e.Kcal, e.Protein, e.Carbs, e.Sugar, e.Fat, e.Caffeine,
		e.Source, estimateText(e), now, now)
	e.Estimate = nil
	return e, err
}

func timestamp() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func estimateText(e Entry) any { return rawText(e.Estimate) }

func rawText(raw json.RawMessage) any {
	if raw == nil {
		return nil
	}
	return string(raw)
}

func (s *Store) UpdateEntry(owner string, id int64, e Entry) (Entry, error) {
	err := oneRow(s.exec(`UPDATE entries SET day = ?, time = ?, name = ?, name_key = ?, amount = ?, unit = ?,
		kcal = ?, protein = ?, carbs = ?, sugar = ?, fat = ?, caffeine = ?, source = ?, estimate = COALESCE(?, estimate), updated = ?
		WHERE id = ? AND owner = ?`,
		e.Day, e.Time, e.Name, nameKey(e.Name), e.Amount, e.Unit, e.Kcal, e.Protein, e.Carbs, e.Sugar, e.Fat, e.Caffeine,
		e.Source, estimateText(e), timestamp(), id, owner))
	e.ID, e.Estimate = id, nil
	return e, err
}

func (s *Store) DeleteEntry(owner string, id int64) error {
	return oneRow(s.exec("DELETE FROM entries WHERE id = ? AND owner = ?", id, owner))
}

func oneRow(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

func (s *Store) EntriesOn(owner, day string) ([]Entry, error) {
	return s.entries("SELECT "+entryColumns+" FROM entries WHERE owner = ? AND day = ? ORDER BY time, id", owner, day)
}

func (s *Store) entries(query string, args ...any) ([]Entry, error) {
	rows, err := s.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (s *Store) TotalOn(owner, day string) (Total, error) {
	totals, err := s.Totals(owner, day, day)
	return totals[day], err
}

// Totals returns one sum per day with entries; days without entries are absent.
func (s *Store) Totals(owner, from, to string) (map[string]Total, error) {
	rows, err := s.query(`SELECT day, COUNT(*), SUM(kcal), SUM(protein), SUM(carbs), SUM(sugar), SUM(fat), SUM(caffeine),
		COUNT(*) - COUNT(protein), COUNT(*) - COUNT(carbs), COUNT(*) - COUNT(sugar), COUNT(*) - COUNT(fat), COUNT(*) - COUNT(caffeine)
		FROM entries WHERE owner = ? AND day BETWEEN ? AND ? GROUP BY day`, owner, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	totals := map[string]Total{}
	for rows.Next() {
		var day string
		var t Total
		if err := rows.Scan(&day, &t.Entries, &t.Kcal, &t.Protein, &t.Carbs, &t.Sugar, &t.Fat, &t.Caffeine,
			&t.MissingProtein, &t.MissingCarbs, &t.MissingSugar, &t.MissingFat, &t.MissingCaffeine); err != nil {
			return nil, err
		}
		totals[day] = t
	}
	return totals, rows.Err()
}

// nameKey groups spellings. The databases disagree about lower case, so it is done here.
func nameKey(name string) string { return strings.ToLower(name) }

// AddSession also clears out the expired ones.
func (s *Store) AddSession(id, owner string, now, expires time.Time) error {
	if _, err := s.exec("DELETE FROM sessions WHERE expires <= ?", now.Unix()); err != nil {
		return err
	}
	_, err := s.exec("INSERT INTO sessions (id, owner, expires) VALUES (?, ?, ?)", id, owner, expires.Unix())
	return err
}

// SessionOwner returns an empty name for an unknown or expired session.
func (s *Store) SessionOwner(id string, now time.Time) (owner string, err error) {
	err = s.queryRow("SELECT owner FROM sessions WHERE id = ? AND expires > ?", id, now.Unix()).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return owner, err
}

func (s *Store) DeleteSession(id string) error {
	_, err := s.exec("DELETE FROM sessions WHERE id = ?", id)
	return err
}

package app

import (
	"database/sql"
	"errors"
)

// Preferences are the few things a person sets once. They are kept under the owner's name, because behind a login
// proxy there is no account to keep them with.
type Preferences struct {
	Language string   // empty: the interface follows the browser
	Height   *float64 // centimetres
	Born     *int     // year of birth
	Sex      string   // f or m, for the estimate of the resting energy; empty: not said
	Activity string   // the level of everyday activity, see everyday; empty: not chosen
	CarbUnit string   // how carbohydrates are counted for insulin, see carbUnits; empty: not shown
}

const preferenceColumns = "language, height, born, sex, activity, carb_unit"

func (s *Store) Preferences(owner string) (p Preferences, err error) {
	return readPreferences(s.queryRow("SELECT "+preferenceColumns+" FROM preferences WHERE owner = ?", owner))
}

func readPreferences(row *sql.Row) (p Preferences, err error) {
	if err = row.Scan(&p.Language, &p.Height, &p.Born, &p.Sex, &p.Activity, &p.CarbUnit); errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	return p, err
}

// changePreferences leaves no row behind once nothing is set: whatever is stored under a name keeps others from
// taking that name.
func (s *Store) changePreferences(owner string, change func(*Preferences)) error {
	return s.inTx(func(tx *sql.Tx) error { return s.changePreferencesIn(tx, owner, change) })
}

func (s *Store) changePreferencesIn(tx *sql.Tx, owner string, change func(*Preferences)) error {
	p, err := readPreferences(tx.QueryRow(s.sql("SELECT "+preferenceColumns+" FROM preferences WHERE owner = ?"), owner))
	if err != nil {
		return err
	}
	change(&p)
	if _, err := tx.Exec(s.sql("DELETE FROM preferences WHERE owner = ?"), owner); err != nil || p == (Preferences{}) {
		return err
	}
	_, err = tx.Exec(s.sql("INSERT INTO preferences (owner, "+preferenceColumns+") VALUES (?, ?, ?, ?, ?, ?, ?)"),
		owner, p.Language, p.Height, p.Born, p.Sex, p.Activity, p.CarbUnit)
	return err
}

package app

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Goal applies from its start day until a later goal replaces it, so old days keep their old target.
type Goal struct {
	ValidFrom string   `json:"valid_from"`
	Kcal      *float64 `json:"kcal"`
	Protein   *float64 `json:"protein"`
	Carbs     *float64 `json:"carbs"`
	Fat       *float64 `json:"fat"`
}

type HistoryDay struct {
	Day     string   `json:"day"`
	Total   *Total   `json:"total"`
	Goal    *float64 `json:"goal"`
	Burned  *Burned  `json:"burned"` // nil without a workout
	Need    Need     `json:"need"`
	Balance *float64 `json:"balance"` // eaten minus need
}

// History lists the finished days plus today. Averages leave today out because it is still running.
type History struct {
	Days            []HistoryDay `json:"days"`
	LoggedDays      int          `json:"logged_days"`
	Average         *float64     `json:"average"`
	PreviousAverage *float64     `json:"previous_average"`
}

const (
	maxHistoryDays  = 366
	suggestionLimit = 12
)

func (s *Store) SetGoal(owner string, g Goal) error {
	_, err := s.exec("INSERT INTO goals (owner, valid_from, kcal, protein, carbs, fat) VALUES (?, ?, ?, ?, ?, ?)"+s.speaks.upsertGoal,
		owner, g.ValidFrom, g.Kcal, g.Protein, g.Carbs, g.Fat)
	return err
}

// GoalsUntil returns every goal that started on or before the day, oldest first.
func (s *Store) GoalsUntil(owner, day string) ([]Goal, error) {
	rows, err := s.query(`SELECT valid_from, kcal, protein, carbs, fat FROM goals
		WHERE owner = ? AND valid_from <= ? ORDER BY valid_from`, owner, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var goals []Goal
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.ValidFrom, &g.Kcal, &g.Protein, &g.Carbs, &g.Fat); err != nil {
			return nil, err
		}
		goals = append(goals, g)
	}
	return goals, rows.Err()
}

// goalOn expects goals sorted by start day.
func goalOn(goals []Goal, day string) *Goal {
	for i := len(goals) - 1; i >= 0; i-- {
		if goals[i].ValidFrom <= day {
			return &goals[i]
		}
	}
	return nil
}

// Suggestions are the foods offered for repeating: one entry per name, the latest one up to the day until, newest
// first, as RecentWorkouts does for workouts. What was eaten last is most likely what is eaten again, and a list in
// the order of the diary is one that can be foreseen.
func (s *Store) Suggestions(owner, query, until string) ([]Entry, error) {
	rows, err := s.query(`WITH ranked AS (
			SELECT `+entryColumns+`,
				ROW_NUMBER() OVER (PARTITION BY name_key ORDER BY day DESC, time DESC, id DESC) AS version
			FROM entries WHERE owner = ? AND day <= ? AND `+s.speaks.position+`(name_key, ?) > 0)
		SELECT `+entryColumns+` FROM ranked WHERE version = 1
		ORDER BY day DESC, time DESC, id DESC LIMIT ?`, owner, until, nameKey(query), suggestionLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Entry{}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, entry)
	}
	return list, rows.Err()
}

func (a *App) getSuggestions(owner string, r *http.Request) (int, any, error) {
	today, err := lookBack(r)
	if err != nil {
		return 0, nil, err
	}
	query := strings.TrimSpace(r.FormValue("q"))
	if !printable(query) { // no name can contain it, and some databases refuse to look
		return http.StatusOK, []Entry{}, nil
	}
	found, err := a.store.Suggestions(owner, query, today.Format(dayLayout))
	return http.StatusOK, found, err
}

func (a *App) putGoal(owner string, r *http.Request) (int, any, error) {
	var g Goal
	if err := readJSON(r, &g); err != nil {
		return 0, nil, err
	}
	g.ValidFrom = r.PathValue("day")
	if err := g.check(); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, g, a.store.SetGoal(owner, g)
}

// check tidies a goal and says what is wrong with it, in words that are safe to show.
func (g *Goal) check() error {
	keep(1, g.Kcal, g.Protein, g.Carbs, g.Fat)
	switch {
	case !validDay(g.ValidFrom):
		return badRequest("invalid day")
	case g.Kcal == nil || !within(g.Kcal, 500, 10000):
		return badRequest("kcal must be between 500 and 10000")
	case !within(g.Protein, 0, 1000) || !within(g.Carbs, 0, 2000) || !within(g.Fat, 0, 1000):
		return badRequest("nutrient goal out of range")
	}
	return nil
}

// lookBack reads the day a request looks back from. Every route that looks back calls it "today" and gets it from
// the caller, because the server does not know the caller's time zone. It need not be the current day: the forms
// send the day an entry is for.
func lookBack(r *http.Request) (time.Time, error) {
	today, err := time.Parse(dayLayout, r.FormValue("today"))
	if err != nil {
		return today, badRequest("today must be a day like 2026-12-27")
	}
	return today, nil
}

// period reads the day a request looks back from and how many days it looks back.
func period(r *http.Request) (today time.Time, days int, err error) {
	if today, err = lookBack(r); err != nil {
		return today, 0, err
	}
	days, err = strconv.Atoi(r.FormValue("days"))
	if err != nil || days < 1 || days > maxHistoryDays {
		return today, 0, badRequest("days must be between 1 and 366")
	}
	return today, days, nil
}

func (a *App) getHistory(owner string, r *http.Request) (int, any, error) {
	today, count, err := period(r)
	if err != nil {
		return 0, nil, err
	}
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format(dayLayout) }
	totals, err := a.store.Totals(owner, day(-2*count), day(0))
	if err != nil {
		return 0, nil, err
	}
	goals, err := a.store.GoalsUntil(owner, day(0))
	if err != nil {
		return 0, nil, err
	}
	weights, err := a.store.MeasurementsBetween(owner, "weight", "", forever)
	if err != nil {
		return 0, nil, err
	}
	_, burned, err := a.store.BurnedBetween(owner, day(-count), day(0), weights)
	if err != nil {
		return 0, nil, err
	}
	set, err := a.store.Preferences(owner)
	if err != nil {
		return 0, nil, err
	}
	h := History{Days: make([]HistoryDay, 0, count+1)}
	for offset := -count; offset <= 0; offset++ {
		d := HistoryDay{Day: day(offset)}
		if total, logged := totals[d.Day]; logged {
			d.Total = &total
		}
		if trained, ok := burned[d.Day]; ok {
			d.Burned = &trained
		}
		d.Need = set.need(d.Day, weightOn(weights, d.Day), burned[d.Day])
		d.Balance = balance(totals[d.Day], d.Need)
		if goal := goalOn(goals, d.Day); goal != nil {
			d.Goal = goal.Kcal
		}
		h.Days = append(h.Days, d)
	}
	h.Average, h.LoggedDays = average(totals, day, -count, -1)
	h.PreviousAverage, _ = average(totals, day, -2*count, -count-1)
	return http.StatusOK, h, nil
}

// average ignores days without entries: a forgotten day is not a day of fasting.
func average(totals map[string]Total, day func(int) string, from, to int) (*float64, int) {
	sum, logged := 0.0, 0
	for offset := from; offset <= to; offset++ {
		if total, ok := totals[day(offset)]; ok {
			sum += total.Kcal
			logged++
		}
	}
	if logged == 0 {
		return nil, 0
	}
	mean := sum / float64(logged)
	return &mean, logged
}

package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What the admin area keeps for the whole installation lives in the table settings, one row per subject.

func (s *Store) Setting(name string) (content string, found bool, err error) {
	err = s.queryRow("SELECT content FROM settings WHERE name = ?", name).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return content, err == nil, err
}

func (s *Store) SetSetting(name, content string) error {
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(s.sql("DELETE FROM settings WHERE name = ?"), name); err != nil {
			return err
		}
		_, err := tx.Exec(s.sql("INSERT INTO settings (name, content) VALUES (?, ?)"), name, content)
		return err
	})
}

func (s *Store) DeleteSetting(name string) error {
	_, err := s.exec("DELETE FROM settings WHERE name = ?", name)
	return err
}

const (
	aiSetting   = "ai"
	keyPurpose  = "ai key"
	maxModelLen = 190 // the model is part of a key in the table of the usage
	maxPrice    = 100_000
)

// storedAI is the AI service as an admin saved it. The key is sealed, see Sealer.
type storedAI struct {
	URL      string         `json:"url"`
	Model    string         `json:"model"`
	Key      string         `json:"key,omitempty"`
	Extra    map[string]any `json:"extra,omitempty"`
	PriceIn  *float64       `json:"price_in"`
	PriceOut *float64       `json:"price_out"`
}

// AIState is the service in force and where it comes from: what an admin saved, else the environment, else nothing.
type AIState struct {
	AISettings
	Source            string   // admin, environment, or empty without a service
	PriceIn, PriceOut *float64 // US dollars per million tokens, for services that do not say what a request cost
	KeyUnreadable     bool     // a key is stored, but not with the app key of today
}

// aiNow reads the settings on every request: they change rarely, and whoever changes them expects it to hold at once.
// Without accounts there is no admin area, so nobody could change what is stored; the environment decides alone then.
func (a *App) aiNow() (AIState, error) {
	fromEnvironment := AIState{AISettings: a.ai}
	if a.ai.BaseURL != "" {
		fromEnvironment.Source = "environment"
	}
	if a.auth.User == "" {
		return fromEnvironment, nil
	}
	content, found, err := a.store.Setting(aiSetting)
	if err != nil || !found {
		return fromEnvironment, err
	}
	var stored storedAI
	if err := json.Unmarshal([]byte(content), &stored); err != nil {
		return AIState{}, err
	}
	state := AIState{AISettings: AISettings{BaseURL: stored.URL, Model: stored.Model, Extra: stored.Extra},
		Source: "admin", PriceIn: stored.PriceIn, PriceOut: stored.PriceOut}
	if stored.Key != "" {
		if a.sealer == nil {
			state.KeyUnreadable = true
		} else if state.APIKey, err = a.sealer.open(stored.Key, keyPurpose); err != nil {
			state.KeyUnreadable = true
		}
	}
	return state, nil
}

// aiOn is aiNow for what needs a model.
func (a *App) aiOn() (AIState, error) {
	state, err := a.aiNow()
	if err == nil && state.BaseURL == "" {
		err = aiError{Code: "ai_off"}
	}
	return state, err
}

// ask puts a question to the model and counts what it took, whether the answer is of any use or not.
func (a *App) ask(ctx context.Context, owner string, state AIState, text string, pictures [][]byte) (string, error) {
	answer, usage, err := state.AISettings.ask(ctx, text, pictures)
	a.count(owner, state, usage, err != nil)
	return answer, err
}

// UsageRow is what the model was asked for: by one person with one model on one day, or a sum of such rows.
type UsageRow struct {
	Requests  int64   `json:"requests"`
	Failed    int64   `json:"failed"` // of the requests: without an answer
	TokensIn  int64   `json:"tokens_in"`
	TokensOut int64   `json:"tokens_out"`
	Cost      float64 `json:"cost"`   // US dollars, of the requests counted in Costed
	Costed    int64   `json:"costed"` // of the requests: with a known cost
}

func (u *UsageRow) add(other UsageRow) {
	u.Requests += other.Requests
	u.Failed += other.Failed
	u.TokensIn += other.TokensIn
	u.TokensOut += other.TokensOut
	u.Cost += other.Cost
	u.Costed += other.Costed
}

// count keeps numbers only, never what was asked or answered. The cost is fixed at this moment: what the service says
// it charged, else tokens times the price an admin entered, else unknown. Without accounts nobody could look at the
// numbers, so none are kept.
func (a *App) count(owner string, state AIState, usage Usage, failed bool) {
	if a.auth.User == "" {
		return
	}
	row := UsageRow{Requests: 1}
	if failed {
		row.Failed = 1
	}
	cost := usage.Cost
	if cost == nil && usage.In != nil && usage.Out != nil && state.PriceIn != nil && state.PriceOut != nil {
		priced := (float64(*usage.In)**state.PriceIn + float64(*usage.Out)**state.PriceOut) / 1e6
		cost = &priced
	}
	if usage.In != nil {
		row.TokensIn = *usage.In
	}
	if usage.Out != nil {
		row.TokensOut = *usage.Out
	}
	if cost != nil {
		row.Cost, row.Costed = *cost, 1
	}
	if err := a.store.AddUsage(time.Now().Format(dayLayout), owner, shorten(state.Model, maxModelLen), row); err != nil {
		log.Printf("count usage: %v", err) // the estimate is worth more than its bookkeeping
	}
}

func (s *Store) AddUsage(day, owner, model string, add UsageRow) error {
	var err error
	for range 2 { // two first requests of a day may both find no row; the one that loses the insert finds one then
		if err = s.inTx(func(tx *sql.Tx) error { return s.addUsage(tx, day, owner, model, add) }); err == nil {
			return nil
		}
	}
	return err
}

func (s *Store) addUsage(tx *sql.Tx, day, owner, model string, add UsageRow) error {
	result, err := tx.Exec(s.sql(`UPDATE ai_usage SET requests = requests + ?, failed = failed + ?, tokens_in = tokens_in + ?,
		tokens_out = tokens_out + ?, cost = cost + ?, costed = costed + ? WHERE day = ? AND owner = ? AND model = ?`),
		add.Requests, add.Failed, add.TokensIn, add.TokensOut, add.Cost, add.Costed, day, owner, model)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed > 0 {
		return err
	}
	_, err = tx.Exec(s.sql(`INSERT INTO ai_usage (day, owner, model, requests, failed, tokens_in, tokens_out, cost, costed)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`), day, owner, model, add.Requests, add.Failed, add.TokensIn, add.TokensOut, add.Cost, add.Costed)
	return err
}

// UsageOn is one row of the table: the numbers of one person with one model on one day.
type UsageOn struct {
	Day, Owner, Model string
	UsageRow
}

type rowsQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func (s *Store) usageWhere(from rowsQuerier, condition string, args ...any) ([]UsageOn, error) {
	rows, err := from.Query(s.sql("SELECT day, owner, model, requests, failed, tokens_in, tokens_out, cost, costed FROM ai_usage WHERE "+condition), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []UsageOn
	for rows.Next() {
		var u UsageOn
		if err := rows.Scan(&u.Day, &u.Owner, &u.Model, &u.Requests, &u.Failed, &u.TokensIn, &u.TokensOut, &u.Cost, &u.Costed); err != nil {
			return nil, err
		}
		found = append(found, u)
	}
	return found, rows.Err()
}

// UsageSince returns the rows from a day on. The sums are made here, not in the database: the four of them disagree on
// the type of a sum.
func (s *Store) UsageSince(day string) ([]UsageOn, error) {
	return s.usageWhere(s.db, "day >= ?", day)
}

// forgetUsageOf keeps the numbers of a deleted account without its name: what was spent stays spent.
func (s *Store) forgetUsageOf(tx *sql.Tx, owner string) error {
	rows, err := s.usageWhere(tx, "owner = ?", owner)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := s.addUsage(tx, row.Day, "", row.Model, row.UsageRow); err != nil {
			return err
		}
	}
	_, err = tx.Exec(s.sql("DELETE FROM ai_usage WHERE owner = ?"), owner)
	return err
}

type usageOf struct {
	Name string `json:"name"` // a model, or a person; empty for accounts that were deleted
	UsageRow
}

// sumUsage adds the rows up by a name they carry, the busiest first.
func sumUsage(rows []UsageOn, name func(UsageOn) string) []usageOf {
	sums := []usageOf{}
	at := map[string]int{}
	for _, row := range rows {
		i, known := at[name(row)]
		if !known {
			i, at[name(row)] = len(sums), len(sums)
			sums = append(sums, usageOf{Name: name(row)})
		}
		sums[i].add(row.UsageRow)
	}
	slices.SortFunc(sums, func(a, b usageOf) int {
		return cmp.Or(cmp.Compare(b.Requests, a.Requests), cmp.Compare(a.Name, b.Name))
	})
	return sums
}

// getUsage tells an admin what the model was asked for in a period. Numbers only: there is nothing else in the table.
func (a *App) getUsage(_ string, r *http.Request) (int, any, error) {
	today, count, err := period(r)
	if err != nil {
		return 0, nil, err
	}
	from := today.AddDate(0, 0, -count).Format(dayLayout)
	rows, err := a.store.UsageSince(from)
	if err != nil {
		return 0, nil, err
	}
	var total UsageRow
	for _, row := range rows {
		total.add(row.UsageRow)
	}
	var ever int
	if err := a.store.queryRow("SELECT COUNT(*) FROM ai_usage").Scan(&ever); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, map[string]any{
		"from": from, "recorded": ever > 0, "total": total,
		"models": sumUsage(rows, func(u UsageOn) string { return u.Model }),
		"people": sumUsage(rows, func(u UsageOn) string { return u.Owner }),
	}, nil
}

// getAdminAI shows the service in force. The key itself never leaves the server again.
func (a *App) getAdminAI(string, *http.Request) (int, any, error) {
	state, err := a.aiNow()
	if err != nil {
		return 0, nil, err
	}
	extra := ""
	if len(state.Extra) > 0 {
		raw, err := json.Marshal(state.Extra)
		if err != nil {
			return 0, nil, err
		}
		extra = string(raw)
	}
	return http.StatusOK, map[string]any{
		"source": state.Source, "url": state.BaseURL, "model": state.Model, "extra": extra,
		"key": state.APIKey != "", "key_unreadable": state.KeyUnreadable,
		"price_in": state.PriceIn, "price_out": state.PriceOut,
		"keeps_keys": a.sealer != nil, "fallback": a.ai.BaseURL != "",
	}, nil
}

// proposedAI reads the service an admin wants to save or to try. A key that is not given stays the one in force, but
// only for the address it was saved for: a changed address would otherwise be handed a key that is not meant for it.
func (a *App) proposedAI(r *http.Request) (AIState, error) {
	var given struct {
		URL      string   `json:"url"`
		Model    string   `json:"model"`
		Key      *string  `json:"key"`
		Extra    string   `json:"extra"`
		PriceIn  *float64 `json:"price_in"`
		PriceOut *float64 `json:"price_out"`
	}
	if err := readJSON(r, &given); err != nil {
		return AIState{}, err
	}
	keep(6, given.PriceIn, given.PriceOut) // dollars per million tokens: the form shows six decimals
	settings, problem := parseAI(given.URL, given.Model, "", given.Extra)
	switch {
	case problem != "":
		return AIState{}, refusal{http.StatusBadRequest, "ai_" + problem}
	case settings.BaseURL == "":
		return AIState{}, refusal{http.StatusBadRequest, "ai_incomplete"}
	case len(settings.Model) > maxModelLen || !printable(settings.Model) || len(settings.BaseURL) > 500:
		return AIState{}, refusal{http.StatusBadRequest, "ai_model_invalid"}
	case (given.PriceIn == nil) != (given.PriceOut == nil) || !within(given.PriceIn, 0, maxPrice) || !within(given.PriceOut, 0, maxPrice):
		return AIState{}, refusal{http.StatusBadRequest, "price_invalid"}
	}
	if given.Key != nil {
		settings.APIKey = strings.TrimSpace(*given.Key)
	} else {
		current, err := a.aiNow()
		if err != nil {
			return AIState{}, err
		}
		if current.APIKey != "" && current.BaseURL != settings.BaseURL {
			return AIState{}, refusal{http.StatusBadRequest, "key_needed"}
		}
		settings.APIKey = current.APIKey
	}
	return AIState{AISettings: settings, Source: "admin", PriceIn: given.PriceIn, PriceOut: given.PriceOut}, nil
}

func (a *App) putAdminAI(_ string, r *http.Request) (int, any, error) {
	state, err := a.proposedAI(r)
	if err != nil {
		return 0, nil, err
	}
	stored := storedAI{URL: state.BaseURL, Model: state.Model, Extra: state.Extra, PriceIn: state.PriceIn, PriceOut: state.PriceOut}
	if state.APIKey != "" {
		if a.sealer == nil { // a key in plain text would be readable in every copy of the database
			return 0, nil, refusal{http.StatusBadRequest, "app_key_missing"}
		}
		stored.Key = a.sealer.seal(state.APIKey, keyPurpose)
	}
	content, err := json.Marshal(stored)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.SetSetting(aiSetting, string(content))
}

// deleteAdminAI gives the word back to the environment.
func (a *App) deleteAdminAI(string, *http.Request) (int, any, error) {
	return http.StatusNoContent, nil, a.store.DeleteSetting(aiSetting)
}

// postAdminAITest asks the proposed service for its list of models: that costs nothing, proves address and key, and
// with some services tells the price.
func (a *App) postAdminAITest(_ string, r *http.Request) (int, any, error) {
	state, err := a.proposedAI(r)
	if err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	listed, err := state.AISettings.listed(ctx)
	return http.StatusOK, listed, err
}

// Listed is what the list of models of a service says about one model.
type Listed struct {
	Listed   *bool    `json:"listed"`   // nil: the service answers, but not with a list anybody could read
	PriceIn  *float64 `json:"price_in"` // US dollars per million tokens, where the list names prices
	PriceOut *float64 `json:"price_out"`
}

func (s AISettings) listed(ctx context.Context) (Listed, error) {
	raw, err := s.get(ctx, "/models")
	if err != nil {
		return Listed{}, err
	}
	pricing, found, readable := findModel(raw, s.Model)
	if !readable {
		return Listed{}, nil
	}
	result := Listed{Listed: &found}
	if !found {
		return result, nil
	}
	if result.PriceIn, result.PriceOut = readPrices(pricing); result.PriceIn == nil {
		// Some services keep the prices for a second look.
		if raw, err := s.get(ctx, "/models?detailed=true"); err == nil {
			if pricing, found, _ := findModel(raw, s.Model); found {
				result.PriceIn, result.PriceOut = readPrices(pricing)
			}
		}
	}
	return result, nil
}

func (s AISettings) get(ctx context.Context, path string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	if s.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+s.APIKey)
	}
	response, err := aiClient.Do(request)
	if err != nil {
		return nil, unreachable(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16<<20)) // the lists of the large services take a few megabytes
	if err != nil {
		return nil, aiError{"ai_unreachable", ""}
	}
	if response.StatusCode != http.StatusOK {
		return nil, s.refusal(response.StatusCode, raw)
	}
	return raw, nil
}

// unreachable says why no answer came. The log names the address, never key or photo.
func unreachable(err error) aiError {
	log.Printf("ai service: %v", err)
	var network *url.Error
	if errors.As(err, &network) && network.Timeout() {
		return aiError{"ai_timeout", ""}
	}
	return aiError{"ai_unreachable", ""}
}

// findModel looks a model up in a list as OpenAI-compatible services give it: {"data": [{"id": …}]}, or the bare array.
func findModel(raw []byte, model string) (pricing json.RawMessage, found, readable bool) {
	type entry struct {
		ID      string          `json:"id"`
		Pricing json.RawMessage `json:"pricing"`
	}
	var wrapped struct {
		Data []entry `json:"data"`
	}
	entries := wrapped.Data
	if json.Unmarshal(raw, &wrapped) == nil && wrapped.Data != nil {
		entries = wrapped.Data
	} else if json.Unmarshal(raw, &entries) != nil {
		return nil, false, false
	}
	for _, e := range entries {
		if e.ID == model {
			return e.Pricing, true, true
		}
	}
	return nil, false, true
}

// readPrices understands the two ways prices are published: per token without a unit, as numbers or as text, and
// per million tokens where the unit says so. Anything else is no price.
func readPrices(raw json.RawMessage) (in, out *float64) {
	var pricing struct {
		Prompt     any    `json:"prompt"`
		Completion any    `json:"completion"`
		Unit       string `json:"unit"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &pricing) != nil {
		return nil, nil
	}
	factor := 1e6
	switch pricing.Unit {
	case "":
	case "per_million_tokens":
		factor = 1
	default:
		return nil, nil
	}
	price := func(value any) *float64 {
		var number float64
		switch v := value.(type) {
		case float64:
			number = v
		case string:
			parsed, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return nil
			}
			number = parsed
		default:
			return nil
		}
		number = math.Round(number*factor*1e6) / 1e6
		if !within(&number, 0, maxPrice) {
			return nil
		}
		return &number
	}
	if in, out = price(pricing.Prompt), price(pricing.Completion); in == nil || out == nil {
		return nil, nil
	}
	return in, out
}

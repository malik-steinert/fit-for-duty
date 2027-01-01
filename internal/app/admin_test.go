package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// adminOf starts a server with the admin from the configuration signed in, and hands out its database.
func adminOf(t *testing.T, ai AISettings, key string) (browser, *Store) {
	t.Helper()
	loginDelay = time.Millisecond
	store := openTestStore(t)
	admin := newBrowser(serveSealed(t, store, passwordAuth(t, "morgan", secret), ai, key))
	admin.want(204, "POST", "/api/login", asMorgan)
	return admin, store
}

func (b browser) join(name, password string) browser {
	b.t.Helper()
	b.want(201, "POST", "/api/users", `{"name":"`+name+`","password":"`+password+`"}`)
	other := newBrowser(b.client)
	other.want(204, "POST", "/api/login", `{"user":"`+name+`","password":"`+password+`"}`)
	return other
}

// describe asks the model about a description, the way the sheets for food and workouts do.
func (b browser) describe(status int, path, hint string) {
	b.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("hint", hint)
	form.Close()
	request, _ := http.NewRequest("POST", b.base+path, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := b.http.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	defer response.Body.Close()
	if raw, _ := io.ReadAll(response.Body); response.StatusCode != status {
		b.t.Fatalf("POST %s: status %d, want %d: %s", path, response.StatusCode, status, raw)
	}
}

type modelView struct {
	Source        string
	URL           string
	Model         string
	Key           bool
	KeyUnreadable bool `json:"key_unreadable"`
	Extra         string
	PriceIn       *float64 `json:"price_in"`
	PriceOut      *float64 `json:"price_out"`
	KeepsKeys     bool     `json:"keeps_keys"`
	Fallback      bool
}

func (b browser) model() (view modelView) {
	b.t.Helper()
	b.call(200, "GET", "/api/admin/ai", "", &view)
	return view
}

func (b browser) refused(method, path, body, code string) {
	b.t.Helper()
	var problem struct{ Code string }
	b.call(400, method, path, body, &problem)
	if problem.Code != code {
		b.t.Fatalf("%s %s %s: code %q, want %q", method, path, body, problem.Code, code)
	}
}

func TestSecretsAreSealedWithTheAppKey(t *testing.T) {
	if none, err := newSealer(""); none != nil || err != nil {
		t.Fatalf("without an app key there is nothing to seal with: %v %v", none, err)
	}
	if _, err := newSealer("too short to be a key"); err == nil {
		t.Fatal("a short app key must be refused")
	}
	sealer, _ := newSealer(appKey)
	sealed, again := sealer.seal("sk-secret", "ai key"), sealer.seal("sk-secret", "ai key")
	if strings.Contains(sealed, "sk-secret") || sealed == again {
		t.Fatalf("sealed %q, again %q", sealed, again)
	}
	if plain, err := sealer.open(sealed, "ai key"); err != nil || plain != "sk-secret" {
		t.Fatalf("opened %q, %v", plain, err)
	}
	other, _ := newSealer(appKey + "!")
	if _, err := other.open(sealed, "ai key"); err == nil {
		t.Fatal("another app key opened it")
	}
	if _, err := sealer.open(sealed, "something else"); err == nil {
		t.Fatal("it opened for another purpose")
	}
	// One changed bit, made in the bytes: changing the text could by chance write the letters that were there.
	raw, _ := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(sealed, "v1."))
	raw[len(raw)-1] ^= 1
	for _, broken := range []string{"", "v1.", "v1.AAAA", "v1." + base64.RawStdEncoding.EncodeToString(raw), "plain text"} {
		if _, err := sealer.open(broken, "ai key"); err == nil {
			t.Fatalf("%q opened", broken)
		}
	}
}

func TestAdminSetsUpTheModelInTheApp(t *testing.T) {
	p := newProvider(t, meal)
	admin, store := adminOf(t, AISettings{}, appKey)
	jordan := admin.join("jordan", secondSecret)

	var seen map[string]any
	if view := admin.model(); view != (modelView{KeepsKeys: true}) {
		t.Fatalf("nothing is set up yet: %+v", view)
	}
	jordan.call(200, "GET", "/api/ai", "", &seen)
	if seen["model"] != "" {
		t.Fatalf("no model yet: %v", seen)
	}
	jordan.describe(409, "/api/estimates", "Apfel")

	for body, code := range map[string]string{
		`{"url":"","model":"m"}`:                                                "ai_incomplete",
		`{"url":"` + p.URL + `/v1","model":" "}`:                                "ai_incomplete",
		`{"url":"ftp://host/v1","model":"m"}`:                                   "ai_url_invalid",
		`{"url":"https://user:pass@host/v1","model":"m"}`:                       "ai_url_invalid",
		`{"url":"https://host/v1?key=1","model":"m"}`:                           "ai_url_invalid",
		`{"url":"` + p.URL + `/v1","model":"m","extra":"[1]"}`:                  "ai_extra_invalid",
		`{"url":"` + p.URL + `/v1","model":"m","price_in":-1,"price_out":2}`:    "price_invalid",
		`{"url":"` + p.URL + `/v1","model":"m","price_in":4}`:                   "price_invalid",
		`{"url":"` + p.URL + `/v1","model":"` + strings.Repeat("m", 191) + `"}`: "ai_model_invalid",
	} {
		admin.refused("PUT", "/api/admin/ai", body, code)
	}
	if view := admin.model(); view.Source != "" {
		t.Fatalf("what was refused set something up: %+v", view)
	}

	admin.want(204, "PUT", "/api/admin/ai", `{"url":" `+p.URL+`/v1/ ","model":" some-model ","key":" secret-9 ","extra":"{\"temperature\":0.2}","price_in":4,"price_out":20}`)
	view := admin.model()
	if view.Source != "admin" || view.URL != p.URL+"/v1" || view.Model != "some-model" || !view.Key || view.KeyUnreadable ||
		view.Extra != `{"temperature":0.2}` || !near(view.PriceIn, 4) || !near(view.PriceOut, 20) || view.Fallback {
		t.Fatalf("after saving: %+v", view)
	}
	// Everybody can use it at once, and nobody is shown the key again.
	jordan.call(200, "GET", "/api/ai", "", &seen)
	if len(seen) != 1 || seen["model"] != "some-model" {
		t.Fatalf("jordan learns %v", seen)
	}
	jordan.describe(200, "/api/estimates", "Hähnchen mit Reis")
	if p.auth != "Bearer secret-9" || p.path != "/v1/chat/completions" || p.body["model"] != "some-model" || p.body["temperature"] != 0.2 {
		t.Fatalf("the provider got %q %q %v", p.auth, p.path, p.body["temperature"])
	}
	var whole json.RawMessage
	admin.call(200, "GET", "/api/admin/ai", "", &whole)
	stored, found, err := store.Setting("ai")
	if err != nil || !found || strings.Contains(stored, "secret-9") || strings.Contains(string(whole), "secret-9") {
		t.Fatalf("the key can be read: database %q, answer %s, %v", stored, whole, err)
	}

	// Without a new key the old one stays, as long as it goes to the same address.
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"other-model"}`)
	jordan.describe(200, "/api/estimates", "Apfel")
	if view := admin.model(); p.auth != "Bearer secret-9" || p.body["model"] != "other-model" || !view.Key || view.Extra != "" || view.PriceIn != nil {
		t.Fatalf("after changing the model: %q %v %+v", p.auth, p.body["model"], view)
	}
	elsewhere := newProvider(t, meal)
	admin.refused("PUT", "/api/admin/ai", `{"url":"`+elsewhere.URL+`/v1","model":"other-model"}`, "key_needed")
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+elsewhere.URL+`/v1","model":"other-model","key":""}`)
	jordan.describe(200, "/api/estimates", "Apfel")
	if view := admin.model(); elsewhere.calls != 1 || elsewhere.auth != "" || view.Key {
		t.Fatalf("a new address got the old key: %d calls, %q, %+v", elsewhere.calls, elsewhere.auth, view)
	}

	for _, request := range [][2]string{{"GET", "/api/admin/ai"}, {"PUT", "/api/admin/ai"}, {"DELETE", "/api/admin/ai"}, {"POST", "/api/admin/ai/test"}, {"GET", "/api/admin/usage?today=2026-12-29&days=7"}} {
		jordan.want(403, request[0], request[1], `{"url":"`+p.URL+`/v1","model":"hers"}`)
		newBrowser(admin.client).want(401, request[0], request[1], "")
	}

	admin.want(204, "DELETE", "/api/admin/ai", "")
	jordan.call(200, "GET", "/api/ai", "", &seen)
	if view := admin.model(); view != (modelView{KeepsKeys: true}) || seen["model"] != "" {
		t.Fatalf("after removing: %+v, %v", view, seen)
	}
	jordan.describe(409, "/api/estimates", "Apfel")
}

func TestTheEnvironmentIsWhatAppliesUntilTheAdminSavesSomething(t *testing.T) {
	p := newProvider(t, meal)
	admin, _ := adminOf(t, p.settings(t, `{"temperature":0.2}`), appKey)
	view := admin.model()
	if view.Source != "environment" || view.URL != p.URL+"/v1" || view.Model != "some-model" || !view.Key || view.Extra != `{"temperature":0.2}` || !view.Fallback {
		t.Fatalf("from the environment: %+v", view)
	}
	// Saving takes the key along, so that moving the settings into the app does not ask for it again.
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"cheaper-model","price_in":1,"price_out":2}`)
	admin.describe(200, "/api/estimates", "Apfel")
	if view := admin.model(); view.Source != "admin" || !view.Key || !view.Fallback || p.auth != "Bearer secret-1" || p.body["model"] != "cheaper-model" || p.body["temperature"] != nil {
		t.Fatalf("after saving: %+v, %q %v", view, p.auth, p.body)
	}
	// A price is kept with the six decimals its field shows: cheap models cost fractions of a cent per million tokens.
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"cheaper-model","price_in":0.07500049,"price_out":0.3}`)
	if view := admin.model(); view.PriceIn == nil || *view.PriceIn != 0.075 || *view.PriceOut != 0.3 {
		t.Fatalf("prices: %v %v", view.PriceIn, view.PriceOut)
	}
	admin.want(204, "DELETE", "/api/admin/ai", "")
	admin.describe(200, "/api/estimates", "Apfel")
	if view := admin.model(); view.Source != "environment" || p.body["model"] != "some-model" || p.body["temperature"] != 0.2 {
		t.Fatalf("back to the environment: %+v, %v", view, p.body)
	}
}

func TestWithoutAnAppKeyTheAppKeepsNoKey(t *testing.T) {
	p := newProvider(t, meal)
	admin, store := adminOf(t, p.settings(t, ""), "")
	if view := admin.model(); view.KeepsKeys || view.Source != "environment" {
		t.Fatalf("%+v", view)
	}
	admin.refused("PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"m","key":"secret-9"}`, "app_key_missing")
	admin.refused("PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"m"}`, "app_key_missing") // the key of the environment would have to be kept
	if _, found, _ := store.Setting("ai"); found {
		t.Fatal("something was stored")
	}
	// A service that asks for no key can still be set up.
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"local-model","key":""}`)
	admin.describe(200, "/api/estimates", "Apfel")
	if p.auth != "" || p.body["model"] != "local-model" {
		t.Fatalf("%q %v", p.auth, p.body["model"])
	}
}

func TestAStoredKeyIsLostWithItsAppKey(t *testing.T) {
	p := newProvider(t, meal)
	admin, store := adminOf(t, AISettings{}, appKey)
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"m","key":"secret-9"}`)

	later := newBrowser(serveSealed(t, store, passwordAuth(t, "morgan", secret), AISettings{}, "another app key, just as long as the first"))
	later.want(204, "POST", "/api/login", asMorgan)
	if view := later.model(); view.Source != "admin" || view.Key || !view.KeyUnreadable || view.Model != "m" {
		t.Fatalf("with another app key: %+v", view)
	}
	later.describe(200, "/api/estimates", "Apfel")
	if p.auth != "" {
		t.Fatalf("something was sent as a key: %q", p.auth)
	}
	// The key that cannot be read is nothing to keep: the same address may be saved with a new one.
	later.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"m","key":"secret-10"}`)
	later.describe(200, "/api/estimates", "Apfel")
	if view := later.model(); p.auth != "Bearer secret-10" || !view.Key || view.KeyUnreadable {
		t.Fatalf("%q %+v", p.auth, view)
	}
}

func TestBehindALoginProxyOnlyTheEnvironmentCounts(t *testing.T) {
	p := newProvider(t, meal)
	store := openTestStore(t)
	if err := store.SetSetting("ai", `{"url":"https://stored.example/v1","model":"stored-model"}`); err != nil {
		t.Fatal(err) // left behind by a time with the own login
	}
	proxy := Auth{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
	c := serve(t, store, proxy, p.settings(t, ""))
	var seen map[string]any
	c.do("GET", "/api/ai", "", 200, &seen)
	if seen["model"] != "some-model" {
		t.Fatalf("nobody could change what was stored, so it must not apply: %v", seen)
	}
	c.do("GET", "/api/admin/ai", "", 404, nil)
	c.do("GET", "/api/admin/usage?today=2026-12-29&days=7", "", 404, nil)
	c.estimate(nil, map[string]string{"hint": "Apfel"}, 200, nil)
	if rows, err := store.UsageSince(""); err != nil || len(rows) != 0 {
		t.Fatalf("what nobody can look at was counted: %v %v", rows, err)
	}
}

type usageView struct {
	From     string
	Recorded bool
	Total    UsageRow
	Models   []usageOf
	People   []usageOf
}

func (b browser) usage(days string) (view usageView, raw string) {
	b.t.Helper()
	var whole json.RawMessage
	b.call(200, "GET", "/api/admin/usage?today="+time.Now().Format(dayLayout)+"&days="+days, "", &whole)
	if err := json.Unmarshal(whole, &view); err != nil {
		b.t.Fatal(err)
	}
	return view, string(whole)
}

func sameUsage(got, want UsageRow) bool {
	return got.Requests == want.Requests && got.Failed == want.Failed && got.TokensIn == want.TokensIn && got.TokensOut == want.TokensOut &&
		got.Costed == want.Costed && near(&got.Cost, want.Cost)
}

func TestUsageIsCountedPerDayPersonAndModel(t *testing.T) {
	p := newProvider(t, meal)
	admin, store := adminOf(t, AISettings{}, appKey)
	if view, raw := admin.usage("7"); view.Recorded || view.Total != (UsageRow{}) || !strings.Contains(raw, `"models":[]`) || !strings.Contains(raw, `"people":[]`) {
		t.Fatalf("before the first request: %s", raw)
	}
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"some-model","key":"secret-9","price_in":4,"price_out":20}`)
	jordan := admin.join("jordan", secondSecret)
	tokens := func(in, out int) map[string]any { return map[string]any{"prompt_tokens": in, "completion_tokens": out} }

	// Tokens times the price of that moment: 1000 × 4 $ + 200 × 20 $ per million.
	p.extra = map[string]any{"usage": tokens(1000, 200)}
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	jordan.describe(200, "/api/estimates", "Geheimes Essen")
	// What the service says it charged counts before the own arithmetic.
	p.extra = map[string]any{"usage": map[string]any{"prompt_tokens": 1000, "completion_tokens": 200, "cost": 0.5}}
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	// Another service puts it elsewhere, and an odd usage must not take the estimate away.
	p.extra = map[string]any{"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "cost": "n/a"},
		"x_someservice_pricing": map[string]any{"cost": 0.25, "currency": "USD"}}
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	// A charge in another currency is no number of dollars.
	p.extra = map[string]any{"usage": tokens(100, 100), "x_someservice_pricing": map[string]any{"cost": 3, "currency": "EUR"}}
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	// No answer at all, and an answer without any count.
	p.status, p.extra = 500, nil
	admin.describe(502, "/api/estimates", "Geheimes Essen")
	p.status = 200
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	// Workouts are read by the same model. An answer the app cannot use was paid for all the same.
	p.answer, p.extra = "no workout in here", map[string]any{"usage": tokens(1000, 200)}
	admin.describe(502, "/api/workout-estimates", "Geheimes Training")
	p.answer = meal

	all := UsageRow{Requests: 9, Failed: 1, TokensIn: 5110, TokensOut: 1105, Cost: 0.7844, Costed: 7}
	hers := UsageRow{Requests: 1, TokensIn: 1000, TokensOut: 200, Cost: 0.008, Costed: 1}
	his := UsageRow{Requests: 8, Failed: 1, TokensIn: 4110, TokensOut: 905, Cost: 0.7764, Costed: 6}
	view, raw := admin.usage("7")
	if !view.Recorded || !sameUsage(view.Total, all) {
		t.Fatalf("total: %+v, want %+v", view.Total, all)
	}
	if len(view.Models) != 1 || view.Models[0].Name != "some-model" || !sameUsage(view.Models[0].UsageRow, all) {
		t.Fatalf("models: %+v", view.Models)
	}
	if len(view.People) != 2 || view.People[0].Name != "morgan" || !sameUsage(view.People[0].UsageRow, his) || view.People[1].Name != "jordan" || !sameUsage(view.People[1].UsageRow, hers) {
		t.Fatalf("people: %+v", view.People)
	}
	if strings.Contains(raw, "Geheim") || strings.Contains(raw, "Hähnchen") {
		t.Fatalf("the numbers carry what was asked or answered: %s", raw)
	}
	if rows, err := store.UsageSince(""); err != nil || len(rows) != 2 {
		t.Fatalf("one row per day, person and model, not one per request: %+v %v", rows, err)
	}

	// Without a price there are tokens, but no cost. Another model is another line, the busier one first.
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"other-model"}`)
	admin.describe(200, "/api/estimates", "Geheimes Essen")
	if view, _ := admin.usage("7"); len(view.Models) != 2 || view.Models[0].Name != "some-model" || view.Models[1].Name != "other-model" ||
		!sameUsage(view.Models[1].UsageRow, UsageRow{Requests: 1, TokensIn: 1000, TokensOut: 200}) || view.Total.Requests != 10 || view.Total.Costed != 7 {
		t.Fatalf("after another model: %+v", view)
	}

	// Only the days asked for, counted from the day of the reader.
	if err := store.AddUsage("2020-01-01", "morgan", "old-model", UsageRow{Requests: 3, Cost: 9, Costed: 3}); err != nil {
		t.Fatal(err)
	}
	if view, _ := admin.usage("7"); view.Total.Requests != 10 || len(view.Models) != 2 || view.From != time.Now().AddDate(0, 0, -7).Format(dayLayout) {
		t.Fatalf("an old day was counted: %+v", view)
	}
	for _, query := range []string{"today=gestern&days=7", "today=2026-12-29&days=0", "today=2026-12-29&days=367", "days=7"} {
		admin.want(400, "GET", "/api/admin/usage?"+query, "")
	}

	// A new name takes the numbers along. A deleted account leaves them without a name, so that the sum stays true.
	jordan.want(204, "PUT", "/api/account", `{"current":"`+secondSecret+`","name":"robin"}`)
	if view, _ := admin.usage("7"); len(view.People) != 2 || view.People[1].Name != "robin" || !sameUsage(view.People[1].UsageRow, hers) {
		t.Fatalf("after the new name: %+v", view.People)
	}
	worf := admin.join("worf", secondSecret)
	worf.describe(200, "/api/estimates", "Geheimes Essen")
	admin.want(204, "DELETE", "/api/users/robin", "")
	admin.want(204, "DELETE", "/api/users/worf", "")
	view, _ = admin.usage("7")
	gone := UsageRow{Requests: 2, TokensIn: 2000, TokensOut: 400, Cost: 0.008, Costed: 1}
	if len(view.People) != 2 || view.People[1].Name != "" || !sameUsage(view.People[1].UsageRow, gone) || view.Total.Requests != 11 {
		t.Fatalf("after deleting two accounts: %+v", view.People)
	}
	admin.want(201, "POST", "/api/users", `{"name":"robin","password":"`+secondSecret+`"}`) // the name is free again
}

func TestCountingNeverTakesAnEstimateAway(t *testing.T) {
	p := newProvider(t, meal)
	admin, store := adminOf(t, AISettings{}, appKey)
	admin.want(204, "PUT", "/api/admin/ai", `{"url":"`+p.URL+`/v1","model":"some-model","key":""}`)
	if _, err := store.exec("DROP TABLE ai_usage"); err != nil {
		t.Fatal(err)
	}
	admin.describe(200, "/api/estimates", "Apfel")
}

const (
	listPerToken = `{"data":[{"id":"cheap-model","pricing":{"prompt":"0.0000003","completion":"0.0000012"}},
		{"id":"some-model","pricing":{"prompt":"0.000004","completion":"0.00002","web_search":"0.01"}}]}`
	listPlain      = `{"object":"list","data":[{"id":"some-model","owned_by":"x"},{"id":"cheap-model"}]}`
	listPerMillion = `{"object":"list","data":[{"id":"some-model","pricing":{"prompt":0.25,"completion":1,"currency":"USD","unit":"per_million_tokens"}}]}`
)

func TestTheServiceIsAskedWhetherItAnswersAndWhatItCharges(t *testing.T) {
	p := newProvider(t, meal)
	admin, _ := adminOf(t, AISettings{}, appKey)
	body := `{"url":"` + p.URL + `/v1","model":"some-model","key":"secret-9"}`
	type probe struct {
		Listed   *bool
		PriceIn  *float64 `json:"price_in"`
		PriceOut *float64 `json:"price_out"`
	}
	test := func(body string) (got probe) {
		t.Helper()
		p.asked = nil
		admin.call(200, "POST", "/api/admin/ai/test", body, &got)
		return got
	}

	// Prices per token, as text.
	p.models = map[string]string{"": listPerToken}
	if got := test(body); got.Listed == nil || !*got.Listed || !near(got.PriceIn, 4) || !near(got.PriceOut, 20) || len(p.asked) != 1 || p.asked[0] != "/v1/models?" || p.listAuth != "Bearer secret-9" {
		t.Fatalf("per token: %+v, asked %v with %q", got, p.asked, p.listAuth)
	}
	// Prices per million, and only in the detailed list.
	p.models = map[string]string{"": listPlain, "detailed=true": listPerMillion}
	if got := test(body); !*got.Listed || !near(got.PriceIn, 0.25) || !near(got.PriceOut, 1) || len(p.asked) != 2 || p.asked[1] != "/v1/models?detailed=true" {
		t.Fatalf("per million: %+v, asked %v", got, p.asked)
	}
	// No prices anywhere: the service answers, that is all there is to learn.
	p.models = map[string]string{"": listPlain}
	if got := test(body); !*got.Listed || got.PriceIn != nil || got.PriceOut != nil {
		t.Fatalf("without prices: %+v", got)
	}
	p.models = map[string]string{"": `{"data":[{"id":"some-model","pricing":{"prompt":"0.000001","completion":"0.000002","unit":"per_fortnight"}}]}`}
	if got := test(body); got.PriceIn != nil {
		t.Fatalf("a unit nobody knows was read as a price: %+v", got)
	}
	// A model the list does not name may still exist, so that is said, not refused.
	p.models = map[string]string{"": listPerToken}
	if got := test(`{"url":"` + p.URL + `/v1","model":"unlisted","key":"secret-9"}`); got.Listed == nil || *got.Listed || got.PriceIn != nil {
		t.Fatalf("unlisted: %+v", got)
	}
	p.models = map[string]string{"": `<html>welcome</html>`}
	if got := test(body); got.Listed != nil {
		t.Fatalf("a list nobody can read: %+v", got)
	}
	// Nothing of this was saved or counted, and no model was asked anything.
	if view, usage := admin.model(), p.calls; view.Source != "" || usage != 0 {
		t.Fatalf("testing changed something: %+v, %d calls", view, usage)
	}

	var failure struct{ Code, Detail string }
	p.models = nil
	admin.call(502, "POST", "/api/admin/ai/test", body, &failure)
	if failure.Code != "ai_failed" || !strings.Contains(failure.Detail, "404") {
		t.Fatalf("no list: %+v", failure)
	}
	p.status = 401
	admin.call(502, "POST", "/api/admin/ai/test", body, &failure)
	if failure.Code != "ai_auth" {
		t.Fatalf("wrong key: %+v", failure)
	}
	p.status = 200
	admin.call(502, "POST", "/api/admin/ai/test", `{"url":"http://127.0.0.1:1/v1","model":"m"}`, &failure)
	if failure.Code != "ai_unreachable" {
		t.Fatalf("nobody there: %+v", failure)
	}
	admin.refused("POST", "/api/admin/ai/test", `{"url":"nonsense","model":"m"}`, "ai_url_invalid")

	// The stored key is tried where it belongs, and never sent to an address it was not saved for.
	p.models = map[string]string{"": listPerToken}
	admin.want(204, "PUT", "/api/admin/ai", body)
	if test(`{"url":"` + p.URL + `/v1","model":"some-model"}`); p.listAuth != "Bearer secret-9" {
		t.Fatalf("the stored key was not used: %q", p.listAuth)
	}
	elsewhere := newProvider(t, meal)
	elsewhere.models = map[string]string{"": listPerToken}
	admin.refused("POST", "/api/admin/ai/test", `{"url":"`+elsewhere.URL+`/v1","model":"some-model"}`, "key_needed")
	if len(elsewhere.asked) != 0 {
		t.Fatalf("another address was asked: %v", elsewhere.asked)
	}
}

func TestAReceiptIsFoundUnderTheNameAServiceGivesIt(t *testing.T) {
	for answer, found := range map[string]string{
		`{"choices":[],"usage":{},"x_someservice_pricing":{"cost":0.25}}`:            `{"cost":0.25}`,
		`{"x_b_pricing":{"cost":2},"x_a_pricing":{"cost":1}}`:                        `{"cost":1}`, // always the same one of two
		`{"choices":[],"usage":{"cost":1}}`:                                          ``,
		`{"pricing":{"cost":9},"x_pricing_plan":{"cost":9},"someservice_pricing":1}`: ``, // other members are no receipt
		`not JSON`: ``,
	} {
		if got := string(receipt([]byte(answer))); got != found {
			t.Errorf("%s: found %q", answer, got)
		}
	}
}

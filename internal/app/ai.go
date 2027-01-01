package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	_ "image/png"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxPhotos      = 6
	maxPhotoBytes  = 8 << 20 // all photos of one request together
	maxPhotoPixels = 24_000_000
	aiTimeout      = 2 * time.Minute
)

// AISettings describe any service with an OpenAI-compatible chat endpoint. Without them the app works, just without estimates.
type AISettings struct {
	BaseURL string
	Model   string
	APIKey  string
	Extra   map[string]any // merged into every request, for what only some services understand
}

type Item struct {
	Name    string   `json:"name"`
	Grams   float64  `json:"grams"`
	Kcal    float64  `json:"kcal"`
	Protein *float64 `json:"protein"`
	Carbs   *float64 `json:"carbs"`
	Sugar   *float64 `json:"sugar"`
	Fat     *float64 `json:"fat"`

	Caffeine *float64 `json:"caffeine"` // milligrams, everything else in grams
}

// Estimate is a proposal. It is only stored once somebody confirms it as an entry.
type Estimate struct {
	Name  string `json:"name"`
	Items []Item `json:"items"`
	Note  string `json:"note"`
	Model string `json:"model"`
}

// aiError tells the interface what went wrong with the configured service.
type aiError struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (e aiError) Error() string { return e.Code + ": " + e.Detail }

var aiClient = &http.Client{
	Timeout: aiTimeout,
	// A redirect could carry photo and key to an address nobody configured.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// parseAI reads the three things that name a service, and what is merged into its requests. An empty problem with an
// empty address means: nothing is configured. The problems are incomplete, url_invalid and extra_invalid.
func parseAI(baseURL, model, key, extra string) (settings AISettings, problem string) {
	settings = AISettings{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Model:   strings.TrimSpace(model),
		APIKey:  strings.TrimSpace(key),
	}
	extra = strings.TrimSpace(extra)
	if settings.BaseURL == "" && settings.Model == "" && settings.APIKey == "" && extra == "" {
		return settings, ""
	}
	if settings.BaseURL == "" || settings.Model == "" {
		return settings, "incomplete"
	}
	address, err := url.Parse(settings.BaseURL)
	if err != nil || address.Scheme != "http" && address.Scheme != "https" || address.Host == "" || address.User != nil || address.RawQuery != "" {
		return settings, "url_invalid"
	}
	if extra != "" && (json.Unmarshal([]byte(extra), &settings.Extra) != nil || settings.Extra == nil) {
		return settings, "extra_invalid"
	}
	return settings, ""
}

// aiFromEnv refuses half a configuration. Its messages never repeat a value, because any of them could hold a key.
func aiFromEnv(baseURL, model, key, extra string) (AISettings, error) {
	settings, problem := parseAI(baseURL, model, key, extra)
	switch problem {
	case "incomplete":
		return settings, errors.New("FFD_AI_URL and FFD_AI_MODEL must both be set, or all FFD_AI_* left empty")
	case "url_invalid":
		return settings, errors.New("FFD_AI_URL must look like https://host/v1, without credentials or parameters")
	case "extra_invalid":
		return settings, errors.New("FFD_AI_EXTRA must be a JSON object")
	}
	return settings, nil
}

// getAI tells the interface whether estimates are available and who makes them.
func (a *App) getAI(string, *http.Request) (int, any, error) {
	state, err := a.aiNow()
	return http.StatusOK, map[string]string{"model": state.Model}, err
}

func (a *App) postEstimate(owner string, r *http.Request) (int, any, error) {
	state, err := a.aiOn()
	if err != nil {
		return 0, nil, err
	}
	hint, pictures, err := estimateForm(r)
	if err != nil {
		return 0, nil, err
	}
	var grams float64
	if text := r.FormValue("grams"); text != "" {
		var err error
		if grams, err = strconv.ParseFloat(text, 64); err != nil || !within(&grams, 1, 20000) {
			return 0, nil, badRequest("invalid weight")
		}
	}
	answer, err := a.ask(r.Context(), owner, state, prompt(hint, grams, len(pictures), spokenIn(r)), pictures)
	if err != nil {
		return 0, nil, err
	}
	estimate, err := readEstimate(answer, grams)
	estimate.Model = state.Model
	return http.StatusOK, estimate, err
}

// estimateForm reads what every estimate starts from: photos, a description, or both.
func estimateForm(r *http.Request) (hint string, pictures [][]byte, err error) {
	// The limit equals the body limit, so the form never spills into a temporary file.
	if err := r.ParseMultipartForm(maxPhotoBytes); err != nil {
		return "", nil, badRequest("the photos are too large or the form is broken")
	}
	hint = strings.TrimSpace(r.FormValue("hint"))
	if utf8.RuneCountInString(hint) > 500 {
		return "", nil, badRequest("the hint is too long")
	}
	if pictures, err = cleanPhotos(r); err != nil {
		return "", nil, err
	}
	if pictures == nil && hint == "" {
		return "", nil, badRequest("a photo or a description is required")
	}
	return hint, pictures, nil
}

// cleanPhotos expects a parsed form.
func cleanPhotos(r *http.Request) ([][]byte, error) {
	files := r.MultipartForm.File["photo"]
	if len(files) > maxPhotos {
		return nil, badRequest("too many photos")
	}
	var pictures [][]byte
	for _, header := range files {
		file, err := header.Open()
		if err != nil {
			return nil, err
		}
		picture, err := cleanPhoto(file)
		file.Close()
		if err != nil {
			return nil, err
		}
		pictures = append(pictures, picture)
	}
	return pictures, nil
}

// cleanPhoto re-encodes the picture. Only pixels survive, so place and device never leave the server.
func cleanPhoto(file io.ReadSeeker) ([]byte, error) {
	picture, err := decodePhoto(file)
	if err != nil {
		return nil, err
	}
	var clean bytes.Buffer
	err = jpeg.Encode(&clean, picture, &jpeg.Options{Quality: 88})
	return clean.Bytes(), err
}

// prompt asks in English whatever the person speaks; language only says how to write what the person will read.
func prompt(hint string, grams float64, photos int, language string) string {
	var b strings.Builder
	b.WriteString("You estimate the nutrition of a meal or drink for a food diary.\n")
	if photos > 0 {
		b.WriteString(`Identify every visible food, estimate its edible weight in grams, then derive energy and macronutrients.
Judge portion size from the plate or cup and typical densities. Do not inflate portions.
If a nutrition label is readable, use its values.
`)
		if photos > 1 {
			fmt.Fprintf(&b, `The %d photos show one and the same meal or drink. Count every food once, even if several photos show it.
A photo of a package or its nutrition table is there to name the product and to give its values per 100 g or 100 ml;
the amount still comes from the photo of the served food, not from the size of the package.
`, photos)
		}
	} else if country := languages[language].portions; country != "" {
		fmt.Fprintf(&b, "There is no photo. Assume usual portions in %s where the description gives no amount.\n", country)
	} else {
		b.WriteString("There is no photo. Assume usual portions where the description gives no amount.\n")
	}
	b.WriteString("For drinks, 1 ml counts as 1 g.\n")
	if grams > 0 {
		fmt.Fprintf(&b, "Everything together weighs %.0f g (kitchen scale, without plate or cup).\n", grams)
	}
	if hint != "" {
		fmt.Fprintf(&b, "The person who eats it describes it as: %q\n", hint)
		if photos > 0 {
			b.WriteString("The description decides what it is and names what cannot be seen; the photo decides how much of it there is, unless the description gives an amount.\n")
		}
	}
	fmt.Fprintf(&b, "Write \"name\" and \"note\" in %s. ", languages[language].name)
	b.WriteString(`"name" is a short title for the whole meal. "note" is one short sentence about the
biggest uncertainty, or empty. If there is no food or drink, return an empty "items" list.
"sugar_g" is the sugar within "carbs_g", natural and added, never more than "carbs_g".
"caffeine_mg" is the caffeine in milligrams: 0 for anything without coffee, tea, cola, energy drink, mate, guarana or cocoa.
Reply with JSON only, no prose, no code fence:
{"name":"...","items":[{"name":"...","grams":0,"kcal":0,"protein_g":0,"carbs_g":0,"sugar_g":0,"fat_g":0,"caffeine_mg":0}],"note":""}`)
	return b.String()
}

// Usage is what a request took, as far as the service says: tokens, and with some services the charge in US dollars.
type Usage struct {
	In, Out *int64
	Cost    *float64
}

// receipt finds what some services add beside the usage to say what a request cost: a member under a name of their
// own, x_<service>_pricing, that holds a cost and its currency. Nil where an answer has none.
func receipt(answer []byte) json.RawMessage {
	var members map[string]json.RawMessage
	json.Unmarshal(answer, &members)
	for _, name := range slices.Sorted(maps.Keys(members)) {
		if strings.HasPrefix(name, "x_") && strings.HasSuffix(name, "_pricing") {
			return members[name]
		}
	}
	return nil
}

// readUsage never fails: services differ in what they report, and an estimate must not be lost over its bookkeeping.
// The charge is taken from usage.cost, else from the receipt some services add next to it.
func readUsage(usage, receipt json.RawMessage) (u Usage) {
	var counts, charged map[string]any
	json.Unmarshal(usage, &counts)
	json.Unmarshal(receipt, &charged)
	tokens := func(name string) *int64 {
		if number, ok := counts[name].(float64); ok && number >= 0 && number < 1e12 {
			whole := int64(number)
			return &whole
		}
		return nil
	}
	dollars := func(value any) *float64 {
		if number, ok := value.(float64); ok && number >= 0 && number < 1e6 {
			return &number
		}
		return nil
	}
	u.In, u.Out = tokens("prompt_tokens"), tokens("completion_tokens")
	if u.Cost = dollars(counts["cost"]); u.Cost == nil && (charged["currency"] == nil || charged["currency"] == "USD") {
		u.Cost = dollars(charged["cost"])
	}
	return u
}

func (s AISettings) ask(ctx context.Context, text string, pictures [][]byte) (string, Usage, error) {
	content := []any{map[string]any{"type": "text", "text": text}}
	for _, picture := range pictures {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]any{
			"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(picture)}})
	}
	message := map[string]any{}
	maps.Copy(message, s.Extra)
	message["model"] = s.Model
	message["stream"] = false
	message["messages"] = []any{map[string]any{"role": "user", "content": content}}
	body, err := json.Marshal(message)
	if err != nil {
		return "", Usage{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	if s.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+s.APIKey)
	}
	response, err := aiClient.Do(request)
	if err != nil {
		return "", Usage{}, unreachable(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", Usage{}, aiError{"ai_unreachable", ""}
	}
	if response.StatusCode != http.StatusOK {
		return "", Usage{}, s.refusal(response.StatusCode, raw)
	}
	var reply struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage json.RawMessage `json:"usage"`
	}
	if json.Unmarshal(raw, &reply) != nil {
		return "", Usage{}, aiError{"ai_unreadable", ""}
	}
	usage := readUsage(reply.Usage, receipt(raw))
	if len(reply.Choices) == 0 || strings.TrimSpace(reply.Choices[0].Message.Content) == "" {
		return "", usage, aiError{"ai_unreadable", ""}
	}
	return reply.Choices[0].Message.Content, usage, nil
}

func (s AISettings) refusal(status int, raw []byte) aiError {
	code := "ai_failed"
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		code = "ai_auth"
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		code = "ai_limit"
	}
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	json.Unmarshal(raw, &body) // some services answer in another shape, the status is enough then
	reason := body.Error.Message
	if s.APIKey != "" {
		reason = strings.ReplaceAll(reason, s.APIKey, "…")
	}
	if runes := []rune(reason); len(runes) > 200 {
		reason = string(runes[:200]) + "…"
	}
	return aiError{code, strings.TrimSpace(fmt.Sprintf("HTTP %d %s", status, reason))}
}

// readEstimate accepts JSON wrapped in prose or a code fence, but no implausible numbers.
func readEstimate(answer string, grams float64) (Estimate, error) {
	var raw struct {
		Name  string `json:"name"`
		Note  string `json:"note"`
		Items []struct {
			Name    string   `json:"name"`
			Grams   float64  `json:"grams"`
			Kcal    float64  `json:"kcal"`
			Protein *float64 `json:"protein_g"`
			Carbs   *float64 `json:"carbs_g"`
			Sugar   *float64 `json:"sugar_g"`
			Fat     *float64 `json:"fat_g"`

			Caffeine *float64 `json:"caffeine_mg"`
		} `json:"items"`
	}
	unreadable := aiError{"ai_unreadable", ""}
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start || json.Unmarshal([]byte(answer[start:end+1]), &raw) != nil || len(raw.Items) > 40 {
		return Estimate{}, unreadable
	}
	estimate := Estimate{Name: shorten(raw.Name, 120), Note: shorten(raw.Note, 300)}
	sum := 0.0
	for _, item := range raw.Items {
		if !within(&item.Grams, 0, 20000) || !within(&item.Kcal, 0, 20000) ||
			!within(item.Protein, 0, 2000) || !within(item.Carbs, 0, 2000) || !within(item.Sugar, 0, 2000) ||
			!within(item.Fat, 0, 2000) || !within(item.Caffeine, 0, 5000) {
			return Estimate{}, unreadable
		}
		if item.Sugar != nil && item.Carbs != nil && *item.Sugar > *item.Carbs {
			capped := *item.Carbs // models round both on their own; the entry would be refused otherwise
			item.Sugar = &capped
		}
		if item.Grams == 0 {
			continue
		}
		sum += item.Grams
		estimate.Items = append(estimate.Items, Item{Name: shorten(item.Name, 120), Grams: item.Grams, Kcal: item.Kcal,
			Protein: item.Protein, Carbs: item.Carbs, Sugar: item.Sugar, Fat: item.Fat, Caffeine: item.Caffeine})
	}
	if len(estimate.Items) == 0 {
		return Estimate{}, aiError{"ai_no_food", ""}
	}
	if estimate.Name == "" {
		estimate.Name = estimate.Items[0].Name
	}
	factor := 1.0
	if grams > 0 {
		factor = grams / sum // the kitchen scale is right, the model is not
	}
	for i := range estimate.Items {
		estimate.Items[i].scale(factor)
	}
	return estimate, nil
}

func (item *Item) scale(factor float64) {
	tenth := func(v float64) float64 { return math.Round(v*factor*10) / 10 }
	item.Grams, item.Kcal = tenth(item.Grams), tenth(item.Kcal)
	for _, value := range []*float64{item.Protein, item.Carbs, item.Sugar, item.Fat, item.Caffeine} {
		if value != nil {
			*value = tenth(*value)
		}
	}
}

func shorten(text string, limit int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	return string(runes[:min(len(runes), limit)])
}

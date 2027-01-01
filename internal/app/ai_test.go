package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// provider imitates an OpenAI-compatible service and records what it receives.
type provider struct {
	*httptest.Server
	status int
	answer string
	auth   string
	path   string
	body   map[string]any
	calls  int

	extra    map[string]any    // added to every answer: usage, receipts
	models   map[string]string // the list of models by the query it is asked with; missing: 404
	asked    []string          // the queries the list was asked with
	listAuth string
}

func newProvider(t *testing.T, answer string) *provider {
	p := &provider{status: 200, answer: answer}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet { // the admin area asks for the list of models
			p.asked, p.listAuth = append(p.asked, r.URL.Path+"?"+r.URL.RawQuery), r.Header.Get("Authorization")
			list, known := p.models[r.URL.RawQuery]
			switch {
			case p.status != 200:
				w.WriteHeader(p.status)
				io.WriteString(w, `{"error":{"message":"no credit left"}}`)
			case !known:
				http.NotFound(w, r)
			default:
				io.WriteString(w, list)
			}
			return
		}
		p.calls++
		p.auth, p.path, p.body = r.Header.Get("Authorization"), r.URL.Path, nil
		json.NewDecoder(r.Body).Decode(&p.body)
		w.WriteHeader(p.status)
		if p.status != 200 {
			io.WriteString(w, `{"error":{"message":"no credit left"}}`)
			return
		}
		answer := map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": p.answer}}}}
		for name, value := range p.extra {
			answer[name] = value
		}
		json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(p.Close)
	return p
}

func (p *provider) settings(t *testing.T, extra string) AISettings {
	t.Helper()
	settings, err := aiFromEnv(p.URL+"/v1/", "some-model", "secret-1", extra)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

// photo is a JPEG with an EXIF block that names a place.
func photo(t *testing.T) []byte {
	picture := image.NewRGBA(image.Rect(0, 0, 40, 30))
	picture.Set(3, 3, color.RGBA{200, 30, 30, 255})
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, picture, nil); err != nil {
		t.Fatal(err)
	}
	exif := "Exif\x00\x00GPS-SECRET-PLACE"
	segment := append([]byte{0xFF, 0xE1, 0, byte(len(exif) + 2)}, exif...)
	return append(append([]byte{0xFF, 0xD8}, segment...), plain.Bytes()[2:]...)
}

func (c client) estimate(picture []byte, fields map[string]string, wantStatus int, out any) {
	c.t.Helper()
	var pictures [][]byte
	if picture != nil {
		pictures = [][]byte{picture}
	}
	c.upload("/api/estimates", pictures, fields, wantStatus, out)
}

func (c client) upload(path string, pictures [][]byte, fields map[string]string, wantStatus int, out any) {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, picture := range pictures {
		part, _ := form.CreateFormFile("photo", "IMG.jpg")
		part.Write(picture)
	}
	for name, value := range fields {
		form.WriteField(name, value)
	}
	form.Close()
	request, _ := http.NewRequest("POST", c.base+path, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Remote-User", c.user)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	if response.StatusCode != wantStatus {
		c.t.Fatalf("status %d, want %d: %s", response.StatusCode, wantStatus, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatal(err)
		}
	}
}

const meal = "Sure! ```json\n" + `{"name":"Hähnchen mit Reis","items":[
	{"name":"Hähnchenbrust","grams":150,"kcal":240,"protein_g":45,"carbs_g":0,"fat_g":5},
	{"name":"Reis","grams":200,"kcal":260,"protein_g":5,"carbs_g":56,"fat_g":0.6}],"note":"Öl nicht sichtbar"}` + "\n```"

func TestPhotoBecomesAProposalAndNothingIsStored(t *testing.T) {
	p := newProvider(t, meal)
	c := newClient(t, p.settings(t, `{"temperature":0.2}`))
	var got Estimate
	c.estimate(photo(t), map[string]string{"hint": "ohne Soße"}, 200, &got)
	if got.Name != "Hähnchen mit Reis" || len(got.Items) != 2 || got.Items[1].Grams != 200 || got.Model != "some-model" {
		t.Fatalf("got %+v", got)
	}
	if p.path != "/v1/chat/completions" || p.auth != "Bearer secret-1" || p.body["model"] != "some-model" || p.body["temperature"] != 0.2 {
		t.Fatalf("request %s %s %v", p.path, p.auth, p.body["temperature"])
	}
	sent, _ := json.Marshal(p.body)
	if !strings.Contains(string(sent), "ohne Soße") {
		t.Fatal("hint is missing")
	}
	var day Day
	c.do("GET", "/api/days/2026-12-27", "", 200, &day)
	if len(day.Entries) != 0 {
		t.Fatal("an unconfirmed proposal was stored")
	}
}

func TestDescriptionAndPhotoTravelTogetherAndEitherIsEnough(t *testing.T) {
	p := newProvider(t, meal)
	c := newClient(t, p.settings(t, `{}`))
	parts := func() (text string, pictures int) {
		for _, part := range p.body["messages"].([]any)[0].(map[string]any)["content"].([]any) {
			if part := part.(map[string]any); part["type"] == "image_url" {
				pictures++
			} else {
				text += part["text"].(string)
			}
		}
		return text, pictures
	}
	c.estimate(photo(t), map[string]string{"hint": "Tasse Kaffee"}, 200, nil)
	if text, pictures := parts(); pictures != 1 || !strings.Contains(text, `"Tasse Kaffee"`) || !strings.Contains(text, "description decides what") {
		t.Fatalf("%d pictures, text %s", pictures, text)
	}
	c.estimate(nil, map[string]string{"hint": "Tasse Kaffee"}, 200, nil)
	if text, pictures := parts(); pictures != 0 || !strings.Contains(text, "There is no photo") {
		t.Fatalf("%d pictures, text %s", pictures, text)
	}
	c.estimate(photo(t), nil, 200, nil)
	if text, _ := parts(); strings.Contains(text, "description") {
		t.Fatal("an absent description is mentioned")
	}
}

func TestSeveralPhotosOfOneMealTravelTogether(t *testing.T) {
	p := newProvider(t, meal)
	c := newClient(t, p.settings(t, `{}`))
	bowl, box := photo(t), photo(t)
	c.upload("/api/estimates", [][]byte{bowl, box, box}, map[string]string{"hint": "Müsli"}, 200, nil)
	text, pictures := "", 0
	for _, part := range p.body["messages"].([]any)[0].(map[string]any)["content"].([]any) {
		if part := part.(map[string]any); part["type"] == "image_url" {
			pictures++
			if raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(part["image_url"].(map[string]any)["url"].(string), "data:image/jpeg;base64,")); len(raw) == 0 || bytes.Contains(raw, []byte("GPS")) {
				t.Fatal("a photo was forwarded with its metadata or not at all")
			}
		} else {
			text += part["text"].(string)
		}
	}
	if pictures != 3 || !strings.Contains(text, "3 photos show one and the same meal") || !strings.Contains(text, "nutrition table") {
		t.Fatalf("%d pictures, text %s", pictures, text)
	}

	calls := p.calls
	c.upload("/api/estimates", [][]byte{bowl, bowl, bowl, bowl, bowl, bowl, bowl}, nil, 400, nil)
	c.upload("/api/estimates", [][]byte{bowl, []byte("not a picture")}, nil, 400, nil)
	if p.calls != calls {
		t.Fatal("a refused upload reached the service")
	}
}

func TestPhotoMetadataNeverLeavesTheServer(t *testing.T) {
	p := newProvider(t, meal)
	c := newClient(t, p.settings(t, `{}`))
	original := photo(t)
	if !bytes.Contains(original, []byte("GPS-SECRET-PLACE")) {
		t.Fatal("test photo carries no metadata")
	}
	c.estimate(original, nil, 200, nil)
	content := p.body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	address := content[1].(map[string]any)["image_url"].(map[string]any)["url"].(string)
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(address, "data:image/jpeg;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("GPS")) || bytes.Contains(raw, []byte("Exif")) {
		t.Fatal("metadata was forwarded")
	}
	if _, err := jpeg.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestWeighedAmountWinsOverTheModel(t *testing.T) {
	p := newProvider(t, meal) // the model claims 350 g
	c := newClient(t, p.settings(t, `{}`))
	var got Estimate
	c.estimate(photo(t), map[string]string{"grams": "700"}, 200, &got)
	if got.Items[0].Grams != 300 || got.Items[0].Kcal != 480 || *got.Items[1].Carbs != 112 {
		t.Fatalf("got %+v", got.Items)
	}
}

func TestSugarAndCaffeineAreEstimatedAndScaledWithTheRest(t *testing.T) {
	drink := `{"name":"Cola","items":[{"name":"Cola","grams":330,"kcal":139,"protein_g":0,"carbs_g":35,"sugar_g":36,"fat_g":0,"caffeine_mg":33}],"note":""}`
	p := newProvider(t, drink)
	c := newClient(t, p.settings(t, `{}`))
	var got Estimate
	c.estimate(photo(t), map[string]string{"grams": "660"}, 200, &got)
	if item := got.Items[0]; *item.Sugar != 70 || *item.Carbs != 70 || *item.Caffeine != 66 {
		t.Fatalf("sugar is part of the carbohydrates and both scale with the weight: %+v", item)
	}
	sent, _ := json.Marshal(p.body)
	if !strings.Contains(string(sent), "sugar_g") || !strings.Contains(string(sent), "caffeine_mg") {
		t.Fatal("the model is not asked for sugar and caffeine")
	}

	p.answer = meal // an older or forgetful model leaves them out
	c.estimate(photo(t), nil, 200, &got)
	if got.Items[0].Sugar != nil || got.Items[0].Caffeine != nil {
		t.Fatalf("missing values must stay unknown: %+v", got.Items[0])
	}
	p.answer = strings.Replace(drink, `"caffeine_mg":33`, `"caffeine_mg":-5`, 1)
	c.estimate(photo(t), nil, 502, nil)
}

func TestTheInterfaceLearnsOnlyTheModel(t *testing.T) {
	p := newProvider(t, meal)
	var seen map[string]any
	newClient(t, p.settings(t, "")).do("GET", "/api/ai", "", 200, &seen)
	if len(seen) != 1 || seen["model"] != "some-model" {
		t.Fatalf("got %v", seen)
	}
	newClient(t).do("GET", "/api/ai", "", 200, &seen)
	if len(seen) != 1 || seen["model"] != "" {
		t.Fatalf("without configuration AI must be off, got %v", seen)
	}
}

func TestAIConfigurationIsCompleteOrOff(t *testing.T) {
	if settings, err := aiFromEnv("", " ", "", ""); err != nil || settings.BaseURL != "" {
		t.Errorf("got %+v, %v", settings, err)
	}
	if settings, err := aiFromEnv(" http://10.0.0.5:8080/v1/ ", "local", "", ""); err != nil || settings.BaseURL != "http://10.0.0.5:8080/v1" {
		t.Errorf("a local service without a key must work, got %+v, %v", settings, err)
	}
	for _, bad := range [][4]string{
		{"https://ai.example/v1", "", "", ""}, {"", "model", "", ""}, {"", "", "secret-1", ""},
		{"file:///etc/passwd", "m", "", ""}, {"ai.example/v1", "m", "", ""},
		{"https://me:secret-1@ai.example/v1", "m", "", ""}, {"https://ai.example/v1?key=secret-1", "m", "", ""},
		{"https://ai.example/v1", "m", "secret-1", "[1]"}, {"https://ai.example/v1", "m", "secret-1", "null"}, {"https://ai.example/v1", "m", "secret-1", "{"},
	} {
		if _, err := aiFromEnv(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("%q must be refused", bad)
		} else if strings.Contains(err.Error(), "secret-1") {
			t.Errorf("the message shows the key: %v", err)
		}
	}
}

func TestRedirectsOfTheProviderAreNotFollowed(t *testing.T) {
	target := newProvider(t, meal)
	hop := httptest.NewServer(http.RedirectHandler(target.URL+"/v1/chat/completions", http.StatusTemporaryRedirect))
	defer hop.Close()
	settings, err := aiFromEnv(hop.URL, "m", "secret-1", "")
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, settings)
	c.estimate(photo(t), nil, 502, nil)
	if target.calls != 0 {
		t.Fatal("photo and key followed a redirect")
	}
}

func TestEstimateFailuresAreExplained(t *testing.T) {
	c := newClient(t)
	var failure struct{ Code, Detail string }
	c.estimate(photo(t), nil, 409, &failure)
	if failure.Code != "ai_off" {
		t.Fatalf("got %+v", failure)
	}
	p := newProvider(t, meal)
	c = newClient(t, p.settings(t, ""))
	c.estimate(nil, nil, 400, nil)
	c.estimate([]byte("GIF89a not a photo"), nil, 400, nil)
	for _, broken := range []struct {
		status       int
		answer, code string
	}{
		{429, "", "ai_limit"}, {401, "", "ai_auth"}, {500, "", "ai_failed"},
		{200, "I cannot help with that.", "ai_unreadable"},
		{200, `{"name":"Tisch","items":[]}`, "ai_no_food"},
		{200, `{"name":"x","items":[{"name":"x","grams":100,"kcal":-5}]}`, "ai_unreadable"},
	} {
		p.status, p.answer = broken.status, broken.answer
		c.estimate(photo(t), nil, 502, &failure)
		if failure.Code != broken.code {
			t.Errorf("%+v: got %+v", broken, failure)
		}
	}
	p.status = 429
	c.estimate(photo(t), nil, 502, &failure)
	if !strings.Contains(failure.Detail, "no credit left") {
		t.Errorf("the reason given by the provider is missing: %+v", failure)
	}
}

func TestAConfirmedEstimateKeepsItsOrigin(t *testing.T) {
	c := newClient(t)
	body := strings.TrimSuffix(oats, "}") + `,"source":"ai","estimate":{"model":"some-model","items":[]}}`
	var saved Entry
	c.do("POST", "/api/entries", body, 201, &saved)
	c.do("PUT", "/api/entries/"+itoa(saved.ID), strings.TrimSuffix(oats, "}")+`,"source":"ai"}`, 200, &saved)
	if saved.Source != "ai" {
		t.Fatalf("got %+v", saved)
	}
	c.do("POST", "/api/entries", strings.TrimSuffix(oats, "}")+`,"source":"oracle"}`, 400, nil)
	c.do("POST", "/api/entries", strings.TrimSuffix(oats, "}")+`,"estimate":"text"}`, 400, nil)
}

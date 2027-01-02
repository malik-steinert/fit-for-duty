package app

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const dayLayout = "2006-01-02"

// sourceURL is where the source of this program is. The interface links to it, because the licence wants everybody
// who uses a changed version over a network to be offered its source: a fork puts its own address here, in go.mod
// and in deploy/image.py.
const sourceURL = "https://github.com/malik-steinert/fit-for-duty"

type App struct {
	store    *Store
	auth     Auth
	ai       AISettings // from the environment; what an admin saved comes first, see aiNow
	sealer   *Sealer    // nil without an app key
	products ProductSettings
	events   *hub // the open pages that follow a diary, see events.go

	loginBusy sync.Mutex
}

// Site is the app as the server runs it.
type Site struct {
	http.Handler
	events *hub
}

// Close ends what would outlast a server that stops: the streams open pages follow their diary with.
func (s *Site) Close() { s.events.close() }

type Day struct {
	Day      string    `json:"day"`
	Goal     *Goal     `json:"goal"`
	Total    Total     `json:"total"`
	Entries  []Entry   `json:"entries"`
	Workouts []Workout `json:"workouts"`
	Burned   Burned    `json:"burned"`
	Need     Need      `json:"need"`
	Balance  *float64  `json:"balance"` // eaten minus need

	Measurements []Measurement `json:"measurements"`
}

const maxEntryName = 120 // characters

// badRequest carries a message that is safe to show.
type badRequest string

func (b badRequest) Error() string { return string(b) }

type endpoint func(owner string, r *http.Request) (status int, body any, err error)

func NewApp(store *Store, auth Auth, ai AISettings, sealer *Sealer, products ProductSettings) *Site {
	app := &App{store: store, auth: auth, ai: ai, sealer: sealer, products: products, events: newHub()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/days/{day}", app.handle(app.getDay))
	mux.HandleFunc("POST /api/entries", app.handle(app.postEntry))
	mux.HandleFunc("PUT /api/entries/{id}", app.handle(app.putEntry))
	mux.HandleFunc("DELETE /api/entries/{id}", app.handle(app.deleteEntry))
	mux.HandleFunc("GET /api/suggestions", app.handle(app.getSuggestions))
	mux.HandleFunc("GET /api/exercises", app.handle(app.getExercises))
	mux.HandleFunc("GET /api/progress", app.handle(app.getProgress))
	mux.HandleFunc("GET /api/training", app.handle(app.getTraining))
	mux.HandleFunc("GET /api/workouts", app.handle(app.getWorkouts))
	mux.HandleFunc("POST /api/workouts", app.serve(app.postWorkout, maxWorkoutBytes))
	mux.HandleFunc("PUT /api/workouts/{id}", app.serve(app.putWorkout, maxWorkoutBytes))
	mux.HandleFunc("POST /api/workouts/{id}/join", app.handle(app.postWorkoutJoin))
	mux.HandleFunc("POST /api/workouts/{id}/sets", app.serve(app.postWorkoutSets, maxWorkoutBytes))
	mux.HandleFunc("DELETE /api/workouts/{id}", app.handle(app.deleteWorkout))
	mux.HandleFunc("PUT /api/goals/{day}", app.handle(app.putGoal))
	mux.HandleFunc("GET /api/history", app.handle(app.getHistory))
	mux.HandleFunc("GET /api/ai", app.handle(app.getAI))
	mux.HandleFunc("POST /api/estimates", app.slow(app.postEstimate))
	mux.HandleFunc("POST /api/workout-estimates", app.slow(app.postWorkoutEstimate))
	mux.HandleFunc("POST /api/products", app.serve(app.postProduct, maxPhotoBytes))
	mux.HandleFunc("GET /api/session", app.handle(app.getSession))
	mux.HandleFunc("GET /api/events", app.getEvents)
	mux.HandleFunc("PUT /api/language", app.handle(app.putLanguage))
	mux.HandleFunc("PUT /api/basics", app.handle(app.putBasics))
	mux.HandleFunc("PUT /api/carb-unit", app.handle(app.putCarbUnit))
	mux.HandleFunc("GET /api/avatar", app.getAvatar)
	mux.HandleFunc("PUT /api/avatar", app.serve(app.putAvatar, maxAvatarBytes))
	mux.HandleFunc("DELETE /api/avatar", app.handle(app.deleteAvatar))
	mux.HandleFunc("GET /api/measurements", app.handle(app.getMeasurements))
	mux.HandleFunc("POST /api/measurements", app.handle(app.postMeasurement))
	mux.HandleFunc("PUT /api/measurements/{id}", app.handle(app.putMeasurement))
	mux.HandleFunc("DELETE /api/measurements/{id}", app.handle(app.deleteMeasurement))
	mux.HandleFunc("GET /api/export", download(app.handle(app.getExport)))
	mux.HandleFunc("POST /api/import", app.patient(app.postImport, maxImportBytes, importTime))
	mux.HandleFunc("GET /api/keys", app.handle(app.getKeys))
	mux.HandleFunc("POST /api/keys", app.handle(app.postKey))
	mux.HandleFunc("DELETE /api/keys/{id}", app.handle(app.deleteKey))
	if auth.own() {
		mux.HandleFunc("POST /api/setup", app.setup)
		mux.HandleFunc("POST /api/login", app.login)
		mux.HandleFunc("POST /api/logout", app.logout)
		mux.HandleFunc("PUT /api/password", app.changePassword)
		mux.HandleFunc("PUT /api/account", app.handle(app.putAccount))
		mux.HandleFunc("DELETE /api/account", app.handle(app.deleteAccount))
		mux.HandleFunc("DELETE /api/sessions/others", app.handle(app.deleteOtherSessions))
		mux.HandleFunc("GET /api/users", app.handle(app.admins(app.getUsers)))
		mux.HandleFunc("POST /api/users", app.handle(app.admins(app.postUser)))
		mux.HandleFunc("PUT /api/users/{name}", app.handle(app.admins(app.putUser)))
		mux.HandleFunc("DELETE /api/users/{name}", app.handle(app.admins(app.deleteUser)))
		mux.HandleFunc("GET /api/admin/ai", app.handle(app.admins(app.getAdminAI)))
		mux.HandleFunc("PUT /api/admin/ai", app.handle(app.admins(app.putAdminAI)))
		mux.HandleFunc("DELETE /api/admin/ai", app.handle(app.admins(app.deleteAdminAI)))
		mux.HandleFunc("POST /api/admin/ai/test", app.handle(app.admins(app.postAdminAITest)))
		mux.HandleFunc("GET /api/admin/usage", app.handle(app.admins(app.getUsage)))
	}
	mux.HandleFunc("/api/", http.NotFound)
	mux.HandleFunc("GET /healthz", app.health)
	mux.Handle("/", static())
	return &Site{secure(http.NewCrossOriginProtection().Handler(mux)), app.events}
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	if err := a.store.db.PingContext(r.Context()); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("fit-for-duty " + Version + "\n")) // what runs here, for whoever just updated
}

func (a *App) handle(next endpoint) http.HandlerFunc { return a.serve(next, 16<<10) }

// slow is for requests that carry a photo and wait for a model.
func (a *App) slow(next endpoint) http.HandlerFunc {
	return a.patient(next, maxPhotoBytes, aiTimeout+30*time.Second)
}

// patient is for requests that may be large and take longer than the server otherwise waits.
func (a *App) patient(next endpoint, bodyLimit int64, wait time.Duration) http.HandlerFunc {
	serve := a.serve(next, bodyLimit)
	return func(w http.ResponseWriter, r *http.Request) {
		control := http.NewResponseController(w)
		if err := errors.Join(control.SetReadDeadline(time.Now().Add(wait)), control.SetWriteDeadline(time.Now().Add(wait))); err != nil {
			log.Printf("extend deadline: %v", err)
		}
		serve(w, r)
	}
}

// signedIn names who asks, or answers that nobody is signed in.
func (a *App) signedIn(w http.ResponseWriter, r *http.Request) (owner string, ok bool) {
	w.Header().Set("Cache-Control", "no-store")
	owner, err := a.who(r)
	var refused refusal
	if errors.As(err, &refused) { // a key that is unknown, or not for this
		reply(w, refused.status, refused)
		return "", false
	}
	if err != nil {
		log.Printf("session: %v", err)
		reply(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return "", false
	}
	if owner == "" { // login tells the interface whether it can do something about it, setup that nobody has an account yet
		empty := false
		if a.auth.own() {
			if empty, err = a.store.noAccounts(); err != nil {
				log.Printf("session: %v", err)
			}
		}
		reply(w, http.StatusUnauthorized, map[string]any{"error": "not signed in", "login": a.auth.own(), "setup": empty})
		return "", false
	}
	return owner, true
}

func (a *App) serve(next endpoint, bodyLimit int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner, ok := a.signedIn(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
		status, body, err := next(owner, r)
		var bad badRequest
		var ai aiError
		var refused refusal
		var named problem
		switch {
		case err == nil:
			reply(w, status, body)
			if r.Method != http.MethodGet && !quietRoutes[r.Pattern] { // the other open pages of this person show something that is out of date now
				a.events.changed(owner, r.Header.Get("X-FFD-Page"))
			}
		case errors.As(err, &named):
			reply(w, named.status, named)
		case errors.As(err, &refused):
			reply(w, refused.status, refused)
		case errors.As(err, &bad):
			reply(w, http.StatusBadRequest, map[string]string{"error": bad.Error()})
		case errors.As(err, &ai) && ai.Code == "ai_off":
			reply(w, http.StatusConflict, ai)
		case errors.As(err, &ai):
			reply(w, http.StatusBadGateway, ai)
		case errors.Is(err, ErrNotFound):
			reply(w, http.StatusNotFound, map[string]string{"error": "not found"})
		default:
			log.Printf("%s %s: %v", r.Method, r.Pattern, err) // the pattern, not the path: no personal data in logs
			reply(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		}
	}
}

// getSession tells who is signed in, with which key if any, what this person may do and what was set once: language, what
// the estimates ask about the body and whether there is a profile picture. Without the own login there is nothing to sign out of and no account to manage.
func (a *App) getSession(owner string, r *http.Request) (int, any, error) {
	set, err := a.store.Preferences(owner)
	session := map[string]any{"user": owner, "login": a.auth.own(), "admin": false, "products": a.products.BaseURL != "",
		"language": set.Language, "height": set.Height, "born": set.Born, "sex": set.Sex, "activity": set.Activity, "carb_unit": set.CarbUnit, "avatar": "", "key": nil, "body_kinds": bodyKinds, "source": sourceURL, "version": Version}
	if key, _ := a.keyOf(r); key != nil { // a program asks what its key is good for
		session["key"] = map[string]any{"name": key.Name, "write": key.Write}
	}
	if err == nil {
		session["avatar"], err = a.store.avatarVersion(owner)
	}
	if err != nil || !a.auth.own() {
		return http.StatusOK, session, err
	}
	_, user, _, err := a.store.user(owner)
	session["admin"] = user.Admin
	return http.StatusOK, session, err
}

func reply(w http.ResponseWriter, status int, body any) {
	if body == nil {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write response: %v", err)
	}
}

func (a *App) getDay(owner string, r *http.Request) (int, any, error) {
	day := r.PathValue("day")
	if !validDay(day) {
		return 0, nil, badRequest("invalid day")
	}
	entries, err := a.store.EntriesOn(owner, day)
	if err != nil {
		return 0, nil, err
	}
	total, err := a.store.TotalOn(owner, day)
	if err != nil {
		return 0, nil, err
	}
	goals, err := a.store.GoalsUntil(owner, day)
	if err != nil {
		return 0, nil, err
	}
	weights, err := a.store.MeasurementsBetween(owner, "weight", "", forever)
	if err != nil {
		return 0, nil, err
	}
	workouts, burned, err := a.store.BurnedBetween(owner, day, day, weights)
	if err != nil {
		return 0, nil, err
	}
	set, err := a.store.Preferences(owner)
	if err != nil {
		return 0, nil, err
	}
	need := set.need(day, weightOn(weights, day), burned[day])
	measured, err := a.store.MeasurementsOn(owner, day)
	return http.StatusOK, Day{day, goalOn(goals, day), total, entries, workouts, burned[day], need, balance(total, need), measured}, err
}

func (a *App) postEntry(owner string, r *http.Request) (int, any, error) {
	entry, err := readEntry(r)
	if err != nil {
		return 0, nil, err
	}
	saved, err := a.store.AddEntry(owner, entry)
	return http.StatusCreated, saved, err
}

func (a *App) putEntry(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	entry, err := readEntry(r)
	if err != nil {
		return 0, nil, err
	}
	saved, err := a.store.UpdateEntry(owner, id, entry)
	return http.StatusOK, saved, err
}

func (a *App) deleteEntry(owner string, r *http.Request) (int, any, error) {
	id, err := entryID(r)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, a.store.DeleteEntry(owner, id)
}

func entryID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, ErrNotFound
	}
	return id, nil
}

func readJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return badRequest("invalid JSON body")
	}
	return nil
}

func readEntry(r *http.Request) (Entry, error) {
	var e Entry
	if err := readJSON(r, &e); err != nil {
		return e, err
	}
	err := e.check() // tidies e, so before e is handed back
	return e, err
}

// check tidies an entry and says what is wrong with it, in words that are safe to show.
func (e *Entry) check() error {
	e.Name = strings.Join(strings.Fields(e.Name), " ")
	if e.Unit == "" {
		e.Unit = "g"
	}
	if e.Source == "" {
		e.Source = "manual"
	}
	keep(1, e.Amount, e.Kcal, e.Protein, e.Carbs, e.Sugar, e.Fat, e.Caffeine)
	switch {
	case e.Name == "" || utf8.RuneCountInString(e.Name) > maxEntryName || !printable(e.Name):
		return badRequest("name must have 1 to 120 printable characters")
	case !validDay(e.Day):
		return badRequest("invalid day")
	case !validClock(e.Time):
		return badRequest("invalid time")
	case e.Source != "manual" && e.Source != "ai":
		return badRequest("source must be manual or ai")
	case e.Estimate != nil && (len(e.Estimate) > 8<<10 || e.Estimate[0] != '{'):
		return badRequest("invalid estimate")
	case e.Unit != "g" && e.Unit != "ml":
		return badRequest("unit must be g or ml")
	case e.Kcal == nil || !within(e.Kcal, 0, 20000):
		return badRequest("kcal must be between 0 and 20000")
	case !within(e.Amount, 0.1, 20000):
		return badRequest("amount must be between 0.1 and 20000")
	case !within(e.Protein, 0, 2000) || !within(e.Carbs, 0, 2000) || !within(e.Sugar, 0, 2000) || !within(e.Fat, 0, 2000):
		return badRequest("nutrients must be between 0 and 2000 g")
	case e.Sugar != nil && e.Carbs != nil && *e.Sugar > *e.Carbs:
		return badRequest("sugar is part of the carbohydrates and cannot exceed them")
	case !within(e.Caffeine, 0, 5000):
		return badRequest("caffeine must be between 0 and 5000 mg")
	}
	return nil
}

func printable(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, unicode.IsControl)
}

// within accepts unknown values.
// keep rounds numbers to the decimals their quantity is kept with: as fine as it is usually given, a nutrient to a
// tenth, a weight to a hundredth of a kilogram, a distance to the metre. The forms show a stored number in full; a
// finer one would be cut by its field, and opening a record and saving it untouched would change it. Whoever sends
// the number, a form, a program with a key, an import or a model, it is rounded before the limits are checked, so
// what is stored is what was checked.
func keep(digits int, values ...*float64) {
	scale := math.Pow10(digits)
	for _, value := range values {
		if value != nil {
			*value = math.Round(*value*scale) / scale
		}
	}
}

func within(value *float64, low, high float64) bool {
	return value == nil || !math.IsNaN(*value) && *value >= low && *value <= high
}

func validDay(day string) bool {
	parsed, err := time.Parse(dayLayout, day)
	return err == nil && parsed.Format(dayLayout) == day && parsed.Year() >= 2000 && parsed.Year() < 2100
}

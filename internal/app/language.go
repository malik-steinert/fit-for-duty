package app

import "net/http"

// languages are the ones the interface speaks. A new one needs a file in ui/src/locales as well, see the README.
var languages = map[string]struct {
	name     string // how a model is told to write
	portions string // where a model may assume usual portions; empty where the language does not tell the country
}{
	"en": {name: "English"},
	"de": {name: "German", portions: "Germany"},
}

// defaultLanguage is what the interface is written in and what applies when nothing else is known.
const defaultLanguage = "en"

// spokenIn reads the language the interface shows from a form, so that a model answers in it.
func spokenIn(r *http.Request) string {
	if language := r.FormValue("language"); languages[language].name != "" {
		return language
	}
	return defaultLanguage
}

// Language is empty as long as the person has not chosen; the interface then follows the browser.
func (s *Store) Language(owner string) (string, error) {
	p, err := s.Preferences(owner)
	return p.Language, err
}

// putLanguage keeps the choice with the person, not with the browser. Empty takes the choice back.
func (a *App) putLanguage(owner string, r *http.Request) (int, any, error) {
	var given struct {
		Language *string `json:"language"`
	}
	if err := readJSON(r, &given); err != nil {
		return 0, nil, err
	}
	if given.Language == nil || (*given.Language != "" && languages[*given.Language].name == "") {
		return 0, nil, refusal{http.StatusBadRequest, "language_invalid"}
	}
	return http.StatusNoContent, nil, a.store.changePreferences(owner, func(p *Preferences) { p.Language = *given.Language })
}

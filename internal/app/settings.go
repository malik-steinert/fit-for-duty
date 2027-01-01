package app

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Settings struct {
	Addr     string
	Database DatabaseConfig
	Auth     Auth
	AI       AISettings
	Sealer   *Sealer // nil without FFD_APP_KEY
	Products ProductSettings
}

// loadSettings reads everything from the environment. NAME_FILE names a file that holds the value of NAME, for Docker secrets.
func loadSettings() (Settings, error) {
	var problems []error
	get := func(name string) string {
		value, path := os.Getenv(name), os.Getenv(name+"_FILE")
		if path == "" {
			return value
		}
		if value != "" {
			problems = append(problems, fmt.Errorf("set either %s or %s_FILE", name, name))
			return ""
		}
		content, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s_FILE: %w", name, err))
		}
		return strings.TrimRight(string(content), "\r\n")
	}
	or := func(value, fallback string) string {
		if value == "" {
			return fallback
		}
		return value
	}

	s := Settings{Addr: or(get("FFD_ADDR"), "127.0.0.1:8080")}
	s.Database = DatabaseConfig{Type: strings.ToLower(or(get("FFD_DB_TYPE"), "sqlite")), Host: get("FFD_DB_HOST")}
	if s.Database.Type == "sqlite" {
		s.Database.Path = or(get("FFD_DB_PATH"), "fit-for-duty.db")
	} else {
		s.Database.Name, s.Database.User = or(get("FFD_DB_NAME"), "fitforduty"), or(get("FFD_DB_USER"), "fitforduty")
		s.Database.Password = get("FFD_DB_PASSWORD")
		tls, err := strconv.ParseBool(or(get("FFD_DB_TLS"), "false"))
		if err != nil {
			problems = append(problems, errors.New("FFD_DB_TLS must be true or false"))
		}
		s.Database.TLS = tls
	}
	problems = append(problems, s.Database.validate())
	var err error
	s.Auth, err = authFromEnv(get("FFD_TRUSTED_PROXIES"), get("FFD_USER"), get("FFD_PASSWORD"), get("FFD_DEV_USER"))
	problems = append(problems, err)
	s.AI, err = aiFromEnv(get("FFD_AI_URL"), get("FFD_AI_MODEL"), get("FFD_AI_KEY"), get("FFD_AI_EXTRA"))
	problems = append(problems, err)
	s.Sealer, err = newSealer(get("FFD_APP_KEY"))
	problems = append(problems, err)
	s.Products, err = productsFromEnv(get("FFD_PRODUCTS_URL"))
	problems = append(problems, err)
	return s, errors.Join(problems...)
}

package app

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testDatabase gives every test its own empty database. FFD_TEST_DB selects the kind, see dev/test-databases.sh.
func testDatabase(t *testing.T) DatabaseConfig {
	t.Helper()
	kind := os.Getenv("FFD_TEST_DB")
	if kind == "" || kind == "sqlite" {
		return DatabaseConfig{Type: "sqlite", Path: filepath.Join(t.TempDir(), "fit-for-duty.db")}
	}
	config := DatabaseConfig{Type: kind, Host: os.Getenv("FFD_TEST_" + strings.ToUpper(kind)), User: "root", Password: "test"}
	if config.Host == "" {
		t.Fatalf("no server for %s", kind)
	}
	admin := config
	admin.Name = map[string]string{"postgres": "postgres"}[kind]
	db, _, err := admin.connect()
	if err != nil {
		t.Fatal(err)
	}
	config.Name = "ffd_" + strings.ToLower(rand.Text())
	if _, err := db.Exec("CREATE DATABASE " + config.Name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // runs after the store was closed
		defer db.Close()
		if _, err := db.Exec("DROP DATABASE " + config.Name); err != nil {
			t.Error(err)
		}
	})
	return config
}

func TestDataSurvivesARestart(t *testing.T) {
	config := testDatabase(t)
	for start := range 3 {
		store, err := OpenStore(config)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := store.EntriesOn("morgan", "2026-12-27")
		if err != nil || len(entries) != start {
			t.Fatalf("start %d: %+v, %v", start, entries, err)
		}
		c := serve(t, store, Auth{DevUser: "morgan"}, AISettings{})
		c.do("POST", "/api/entries", oats, 201, nil)
		c.do("PUT", "/api/goals/2026-12-01", `{"kcal":2000}`, 200, nil)
		store.Close()
	}
}

func TestSimilarNamesStayDifferentFoods(t *testing.T) {
	c := newClient(t)
	names := []string{"Apfel", "Äpfel", "apfel ", "Crème brûlée", "Creme brulee", "Müsli 🥣", "100 % Saft_x"}
	for _, name := range names {
		c.do("POST", "/api/entries", `{"day":"2026-12-26","time":"08:00","name":"`+name+`","kcal":50}`, 201, nil)
	}
	var found []Entry
	c.do("GET", "/api/suggestions?today=2026-12-27", "", 200, &found)
	if len(found) != len(names)-1 { // only Apfel and apfel are the same food
		t.Fatalf("got %d: %+v", len(found), found)
	}
	c.do("GET", "/api/suggestions?today=2026-12-27&q=%F0%9F%A5%A3", "", 200, &found)
	if len(found) != 1 || found[0].Name != "Müsli 🥣" {
		t.Fatalf("got %+v", found)
	}
	for _, odd := range []string{"%00", "%FF", "_", "%27%3B"} {
		c.do("GET", "/api/suggestions?today=2026-12-27&q="+odd, "", 200, &found)
	}
}

func TestSavingWithoutAChangeIsNotAMissingEntry(t *testing.T) {
	c := newClient(t)
	var saved Entry
	c.do("POST", "/api/entries", oats, 201, &saved)
	for range 2 {
		var again Entry
		c.do("PUT", "/api/entries/"+itoa(saved.ID), oats, 200, &again)
		if again.ID != saved.ID || *again.Protein != 10.8 {
			t.Fatalf("got %+v", again)
		}
	}
}

func TestDatabaseConfiguration(t *testing.T) {
	good := DatabaseConfig{Type: "mariadb", Host: "db", Name: "fitforduty", User: "fitforduty", Password: "p@ss:w/ord?"}
	if err := good.validate(); err != nil {
		t.Error(err)
	}
	for _, bad := range []DatabaseConfig{
		{Type: "oracle", Host: "db", Name: "r", User: "r"}, {Type: "postgres", Name: "r", User: "r"},
		{Type: "postgres", Host: "db", User: "r"}, {Type: "mariadb", Host: "db", Name: "r"}, {Type: "sqlite"},
		{Type: "sqlite", Path: "x.db", Host: "db"}, // somebody forgot to set the type and would write to the wrong place
	} {
		if err := bad.validate(); err == nil {
			t.Errorf("%+v must be refused", bad)
		}
	}
}

func TestServerSchemaOfAnOlderVersionIsUpgradedEvenAfterAnInterruptedAttempt(t *testing.T) {
	config := testDatabase(t)
	if config.Type == "sqlite" {
		t.Skip("see TestMigrationKeepsDataAndLeavesACopy")
	}
	db, speaks, err := config.connect()
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{"CREATE TABLE schema_version (version INT PRIMARY KEY)"}
	for i, step := range serverMigrations[:3] { // the schema of version 0.2
		statements = append(statements, speaks.types.Replace(step.apply), fmt.Sprintf("INSERT INTO schema_version (version) VALUES (%d)", i+1))
	}
	statements = append(statements, `INSERT INTO entries (owner, day, time, name, name_key, unit, kcal, source, created, updated)
		VALUES ('morgan', '2026-12-27', '08:00', 'Tee', 'tee', 'ml', 2, 'manual', 'then', 'then')`,
		serverMigrations[3].apply) // the next step ran, but the program stopped before it could record that
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%v: %s", err, statement)
		}
	}
	db.Close()
	for start := range 2 {
		store, err := OpenStore(config)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := store.EntriesOn("morgan", "2026-12-27")
		if err != nil || len(entries) != 1+start || entries[0].Sugar != nil || entries[0].Caffeine != nil {
			t.Fatalf("start %d: %+v, %v", start, entries, err)
		}
		serve(t, store, Auth{DevUser: "morgan"}, AISettings{}).do("POST", "/api/entries", cola, 201, nil)
		store.Close()
	}
}

// Until the first account was created in the browser, the configuration named it and the database marked it. Such an
// account stays what it was, with its password, and the mark is gone: also when the step ran without being recorded.
func TestAnAccountFromTheConfigurationBecomesOneLikeAnyOther(t *testing.T) {
	loginDelay = time.Millisecond
	hash, err := hashPassword(secret)
	if err != nil {
		t.Fatal(err)
	}
	people := `INSERT INTO users (name, password_hash, admin, config, created) VALUES ('morgan', '` + hash + `', 1, 1, 'then'), ('jordan', '` + hash + `', 0, 0, 'then')`
	for _, interrupted := range []bool{false, true} {
		t.Run(fmt.Sprintf("interrupted=%v", interrupted), func(t *testing.T) {
			config := testDatabase(t)
			var statements []string
			if config.Type == "sqlite" {
				if interrupted {
					t.Skip("a file takes a step and its number in one transaction")
				}
				at := slices.IndexFunc(sqliteMigrations, func(step string) bool { return strings.Contains(step, "DROP COLUMN config") })
				statements = append(slices.Clone(sqliteMigrations[:at]), fmt.Sprintf("PRAGMA user_version = %d", at), people)
			} else {
				at := slices.IndexFunc(serverMigrations, func(step serverStep) bool { return strings.Contains(step.apply, "DROP COLUMN config") })
				statements = []string{"CREATE TABLE schema_version (version INT PRIMARY KEY)"}
				for i, step := range serverMigrations[:at] {
					statements = append(statements, step.apply, fmt.Sprintf("INSERT INTO schema_version (version) VALUES (%d)", i+1))
				}
				statements = append(statements, people)
				if interrupted {
					statements = append(statements, serverMigrations[at].apply)
				}
			}
			db, speaks, err := config.connect()
			if err != nil {
				t.Fatal(err)
			}
			for _, statement := range statements {
				if speaks.types != nil { // a file needs no translation
					statement = speaks.types.Replace(statement)
				}
				if _, err := db.Exec(statement); err != nil {
					t.Fatalf("%v: %.80s", err, statement)
				}
			}
			db.Close()
			for range 2 { // the second start must be a no-op
				store, err := OpenStore(config)
				if err != nil {
					t.Fatal(err)
				}
				if rows, err := store.db.Query("SELECT config FROM users"); err == nil {
					rows.Close()
					t.Fatal("the mark is still there")
				}
				b := newBrowser(serve(t, store, Auth{}, AISettings{}))
				b.want(409, "POST", "/api/setup", asJordan) // there are accounts, so nobody is the first
				b.want(204, "POST", "/api/login", asMorgan)
				var users []User
				b.call(200, "GET", "/api/users", "", &users)
				if len(users) != 2 || users[0].Name != "jordan" || users[0].Admin || users[1].Name != "morgan" || !users[1].Admin || users[1].Locked {
					t.Fatalf("users %+v", users)
				}
				b.want(204, "PUT", "/api/password", `{"current":"`+secret+`","new":"`+secret+`"}`) // and it can be changed in the app now
				store.Close()
			}
		})
	}
}

// The remaining tests are about SQLite files only.

func TestMigrationKeepsDataAndLeavesACopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fit-for-duty.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(sqliteMigrations[0] + `; PRAGMA user_version = 1;
		INSERT INTO entries (owner, day, time, name, name_key, unit, kcal) VALUES ('morgan', '2026-12-27', '08:00', 'Tee', 'tee', 'ml', 2)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 { // the second start must be a no-op
		store, err := OpenStore(DatabaseConfig{Type: "sqlite", Path: path})
		if err != nil {
			t.Fatal(err)
		}
		entries, err := store.EntriesOn("morgan", "2026-12-27")
		store.Close()
		if err != nil || len(entries) != 1 || entries[0].Sugar != nil {
			t.Fatalf("entries %+v, %v", entries, err)
		}
	}
	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var leftover int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_schema WHERE name = 'ai_settings'").Scan(&leftover); err != nil || leftover != 0 {
		t.Fatalf("the key belongs to the environment, not to the database (%d, %v)", leftover, err)
	}
	if _, err := os.Stat(path + ".before-v" + strconv.Itoa(len(sqliteMigrations))); err != nil {
		t.Fatal(err)
	}
}

// openTestStoreInEnvironment is openTestStore with the settings in the environment that lead a second start of the
// program to the same database, whichever kind the tests run against.
func openTestStoreInEnvironment(t *testing.T) *Store {
	t.Helper()
	config := testDatabase(t)
	store, err := OpenStore(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	for name, value := range map[string]string{"FFD_DB_TYPE": config.Type, "FFD_DB_PATH": config.Path, "FFD_DB_HOST": config.Host,
		"FFD_DB_NAME": config.Name, "FFD_DB_USER": config.User, "FFD_DB_PASSWORD": config.Password} {
		t.Setenv(name, value)
	}
	return store
}

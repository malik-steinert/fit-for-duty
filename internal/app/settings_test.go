package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettingsComeFromTheEnvironmentOrFromFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte("from a file!\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FFD_USER", "morgan")
	t.Setenv("FFD_PASSWORD_FILE", path)
	t.Setenv("FFD_DB_TYPE", "Postgres")
	t.Setenv("FFD_DB_HOST", "db")
	t.Setenv("FFD_DB_PASSWORD_FILE", path)
	t.Setenv("FFD_AI_URL", "https://ai.example/v1")
	t.Setenv("FFD_AI_MODEL", "m")
	t.Setenv("FFD_AI_KEY_FILE", path)
	t.Setenv("FFD_PRODUCTS_URL", "https://products.example/")
	settings, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Auth.Password != "from a file!" || settings.Database.Password != "from a file!" || settings.AI.APIKey != "from a file!" {
		t.Fatalf("got %+v", settings)
	}
	if settings.Products.BaseURL != "https://products.example" {
		t.Fatalf("products: %+v", settings.Products)
	}
	if db := settings.Database; db.Type != "postgres" || db.Name != "fitforduty" || db.User != "fitforduty" || db.Path != "" {
		t.Fatalf("got %+v", db)
	}

	t.Setenv("FFD_AI_KEY", "also here")
	if _, err := loadSettings(); err == nil {
		t.Error("a value given twice must be refused")
	}
	t.Setenv("FFD_AI_KEY", "")
	t.Setenv("FFD_AI_KEY_FILE", path+".missing")
	if _, err := loadSettings(); err == nil {
		t.Error("a missing file must be refused")
	}
}

func TestDefaultsAreASingleFileOnLoopback(t *testing.T) {
	t.Setenv("FFD_DEV_USER", "demo")
	settings, err := loadSettings()
	if err != nil || settings.Addr != "127.0.0.1:8080" || settings.Database != (DatabaseConfig{Type: "sqlite", Path: "fit-for-duty.db"}) ||
		settings.Products.BaseURL != "https://world.openfoodfacts.org" {
		t.Fatalf("got %+v, %v", settings, err)
	}
}

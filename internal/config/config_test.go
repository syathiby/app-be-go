package config

import (
	"os"
	"path/filepath"
	"testing"
)

func tulisFile(t *testing.T, path, isi string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(isi), 0o600); err != nil {
		t.Fatalf("tulis %s: %v", path, err)
	}
}

func TestOverlayMenimpaNilaiDasar(t *testing.T) {
	dir := t.TempDir()
	dasar := filepath.Join(dir, ".env")
	tulisFile(t, dasar, "DB_HOST=localhost\nDB_NAME=aplikasi\nDB_PASS=rahasia\nWIFI_ALLOWED_IP=1.1.1.1\n")
	tulisFile(t, filepath.Join(dir, ".env.production"), "DB_HOST=db-server\nDB_NAME=hestiaadmin_aplikasi\n")

	os.Setenv("API_GO_APP_ENV", "production")
	defer os.Unsetenv("API_GO_APP_ENV")

	cfg, err := Load(dasar)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DBHost != "db-server" {
		t.Fatalf("DB_HOST: dapat %q, harus ikut overlay", cfg.DBHost)
	}
	if cfg.DBName != "hestiaadmin_aplikasi" {
		t.Fatalf("DB_NAME: dapat %q, harus ikut overlay", cfg.DBName)
	}
	if cfg.DBPass != "rahasia" {
		t.Fatalf("DB_PASS: dapat %q, harus tetap dari .env", cfg.DBPass)
	}
	if cfg.WifiAllowedIP != "1.1.1.1" {
		t.Fatalf("WIFI_ALLOWED_IP: dapat %q, harus tetap dari .env", cfg.WifiAllowedIP)
	}
	if cfg.AppEnv != "production" {
		t.Fatalf("AppEnv: dapat %q", cfg.AppEnv)
	}
}

func TestLingkunganMengalahkanNilaiDasar(t *testing.T) {
	dir := t.TempDir()
	dasar := filepath.Join(dir, ".env")
	tulisFile(t, dasar, "DB_HOST=localhost\nDB_NAME=aplikasi\n")

	os.Setenv("API_GO_APP_ENV", "staging")
	defer os.Unsetenv("API_GO_APP_ENV")
	os.Setenv("DB_NAME", "aplikasi_stg")
	defer os.Unsetenv("DB_NAME")

	cfg, err := Load(dasar)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DBName != "aplikasi_stg" {
		t.Fatalf("DB_NAME: dapat %q, harus dari lingkungan", cfg.DBName)
	}
	if cfg.DBHost != "localhost" {
		t.Fatalf("DB_HOST: dapat %q, harus dari .env", cfg.DBHost)
	}
}

func TestOverlayHanyaDibacaSesuaiEnvironment(t *testing.T) {
	dir := t.TempDir()
	dasar := filepath.Join(dir, ".env")
	tulisFile(t, dasar, "DB_NAME=aplikasi\n")
	tulisFile(t, filepath.Join(dir, ".env.staging"), "DB_NAME=aplikasi_stg\n")

	os.Setenv("API_GO_APP_ENV", "staging")
	defer os.Unsetenv("API_GO_APP_ENV")

	cfg, err := Load(dasar)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.DBName != "aplikasi_stg" {
		t.Fatalf("DB_NAME: dapat %q, harus dari .env.staging", cfg.DBName)
	}
}

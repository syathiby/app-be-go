package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DBHost         string
	DBUser         string
	DBPass         string
	DBName         string
	WifiAllowedIP  string
	Listen         string
	PublicBaseURL  string
	AppEnv         string
	DebugTimeAllow bool
}

func parseEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	isi := map[string]string{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		baris := strings.TrimSpace(sc.Text())
		if baris == "" || strings.HasPrefix(baris, "#") {
			continue
		}
		pos := strings.Index(baris, "=")
		if pos < 0 {
			continue
		}
		kunci := strings.TrimSpace(baris[:pos])
		nilai := strings.TrimSpace(baris[pos+1:])
		nilai = strings.Trim(nilai, "\"'")
		isi[kunci] = nilai
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return isi, nil
}

func Load(envFile string) (*Config, error) {
	isi, err := parseEnvFile(envFile)
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", envFile, err)
	}

	ambil := func(kunci, bawaan string) string {
		if v, ok := isi[kunci]; ok && v != "" {
			return v
		}
		if v := strings.TrimSpace(os.Getenv(kunci)); v != "" {
			return v
		}
		return bawaan
	}

	debug, _ := strconv.ParseBool(ambil("APP_DEBUG_TIME", "false"))

	cfg := &Config{
		DBHost:         ambil("DB_HOST", "localhost"),
		DBUser:         ambil("DB_USER", "root"),
		DBPass:         ambil("DB_PASS", ""),
		DBName:         ambil("DB_NAME", "aplikasi"),
		WifiAllowedIP:  ambil("WIFI_ALLOWED_IP", "103.178.146.98"),
		Listen:         ambil("API_GO_LISTEN", "127.0.0.1:8095"),
		PublicBaseURL:  ambil("API_GO_PUBLIC_BASE", "https://aplikasi.syathiby.id"),
		AppEnv:         ambil("APP_ENV", "production"),
		DebugTimeAllow: debug,
	}

	if cfg.DBName == "" {
		return nil, fmt.Errorf("DB_NAME kosong di %s", envFile)
	}
	return cfg, nil
}

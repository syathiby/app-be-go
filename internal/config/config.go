package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	DBHost            string
	DBUser            string
	DBPass            string
	DBName            string
	WifiAllowedIP     string
	FCMServiceAccount string
	WifiEnforce       bool
	ProductionOrigins []string
	AppDebug          bool
	AppDebugTime      bool
	AppDebugNow       string
	Listen            string
	AppEnv            string
	PHPBaseURL        string
	PHPHost           string
	WPBaseAPI         string
	WPBaseUpload      string
	WPProxyHost       string
	WPProxyPath       string
	WPCacheTTL        int
	WPImageTTL        int
	WPImageCacheItems int
}

func parseEnvFile(path string) (map[string]string, error) {
	isi := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return isi, nil
		}
		return nil, err
	}
	defer f.Close()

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
		if len(nilai) >= 2 {
			depan, belakang := nilai[0], nilai[len(nilai)-1]
			if (depan == '"' && belakang == '"') || (depan == '\'' && belakang == '\'') {
				nilai = nilai[1 : len(nilai)-1]
			}
		}
		isi[kunci] = nilai
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return isi, nil
}

func appEnvDariLingkungan() string {
	for _, kunci := range []string{"API_GO_APP_ENV", "APP_ENV"} {
		if v := strings.TrimSpace(os.Getenv(kunci)); v != "" {
			return strings.ToLower(v)
		}
	}
	return "production"
}

func Load(envFile string) (*Config, error) {
	dasar, err := parseEnvFile(envFile)
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", envFile, err)
	}

	appEnv := appEnvDariLingkungan()
	overlay, err := parseEnvFile(filepath.Join(filepath.Dir(envFile), ".env."+appEnv))
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", envFile, err)
	}

	ambil := func(kunci, bawaan string) string {
		if v, ok := overlay[kunci]; ok {
			return v
		}
		if v, ok := os.LookupEnv(kunci); ok {
			return v
		}
		if v, ok := dasar[kunci]; ok {
			return v
		}
		return bawaan
	}

	ambilAngka := func(kunci string, bawaan int) int {
		teks := strings.TrimSpace(ambil(kunci, ""))
		if teks == "" {
			return bawaan
		}
		nilai, err := strconv.Atoi(teks)
		if err != nil {
			return bawaan
		}
		return nilai
	}

	cfg := &Config{
		DBHost:            ambil("DB_HOST", "localhost"),
		DBUser:            ambil("DB_USER", "root"),
		DBPass:            ambil("DB_PASS", ""),
		DBName:            ambil("DB_NAME", "aplikasi"),
		WifiAllowedIP:     ambil("WIFI_ALLOWED_IP", ""),
		FCMServiceAccount: ambil("FCM_SERVICE_ACCOUNTS", ""),
		WifiEnforce:       ambil("WIFI_ENFORCE", "") == "1",
		ProductionOrigins: strings.Split(ambil("APP_PRODUCTION_ORIGINS", ""), ","),
		AppDebug:          ambil("APP_DEBUG", "") == "true",
		AppDebugTime:      ambil("APP_DEBUG_TIME", "") == "true",
		AppDebugNow:       ambil("APP_DEBUG_NOW", ""),
		Listen:            ambil("API_GO_LISTEN", "127.0.0.1:8095"),
		AppEnv:            appEnv,
		PHPBaseURL:        ambil("API_GO_PHP_BASE_URL", ""),
		PHPHost:           ambil("API_GO_PHP_HOST", ""),
		WPBaseAPI:         ambil("WP_BASE_API", "https://syathiby.id/wp-json/wp/v2"),
		WPBaseUpload:      ambil("WP_BASE_UPLOAD", "https://syathiby.id/wp-content/uploads"),
		WPProxyHost:       ambil("WP_PROXY_HOST", "aplikasi.syathiby.id"),
		WPProxyPath:       ambil("WP_PROXY_PATH", "/wordpress_images.php"),
		WPCacheTTL:        ambilAngka("WP_CACHE_TTL", 60),
		WPImageTTL:        ambilAngka("WP_IMAGE_TTL", 3600),
		WPImageCacheItems: ambilAngka("WP_IMAGE_CACHE_ITEMS", 60),
	}

	if cfg.DBName == "" {
		return nil, fmt.Errorf("DB_NAME kosong di %s", envFile)
	}
	return cfg, nil
}

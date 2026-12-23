package wifi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/config"
)

func hostPHPLokal() string {
	if v := strings.TrimSpace(os.Getenv("API_GO_PHP_URL")); v != "" {
		return v
	}
	return "http://192.168.50.100/aplikasi/geten/"
}

func ambil(t *testing.T, req *http.Request) string {
	t.Helper()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("ambil: %v", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("baca: %v", err)
	}
	return string(data)
}

func TestKontrakDenganPHP(t *testing.T) {
	cfg, err := config.Load(filepath.Join("..", "..", "..", "aplikasi", ".env"))
	if err != nil {
		t.Fatalf("baca .env: %v", err)
	}
	wf := &Wifi{DaftarIP: cfg.WifiAllowedIP}
	srv := httptest.NewServer(http.HandlerFunc(wf.Konfigurasi))
	defer srv.Close()

	for _, ip := range []string{"203.0.113.9", cfg.WifiAllowedIP} {
		reqPHP, err := http.NewRequest(http.MethodGet, hostPHPLokal()+"settings/wificonfig.php", nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		reqPHP.Header.Set("X-Forwarded-For", ip)
		php := ambil(t, reqPHP)

		reqGo, err := http.NewRequest(http.MethodGet, srv.URL+"/geten/settings/wificonfig.php", nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		reqGo.Header.Set("X-Forwarded-For", ip)
		jawGo := ambil(t, reqGo)

		if php != jawGo {
			t.Fatalf("ip %s:\nphp: %s\ngo : %s", ip, php, jawGo)
		}
	}
}

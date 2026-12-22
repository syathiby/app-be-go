package wifi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
	wf := &Wifi{DaftarIP: "103.178.146.98"}
	srv := httptest.NewServer(http.HandlerFunc(wf.Konfigurasi))
	defer srv.Close()

	for _, ip := range []string{"203.0.113.9", "103.178.146.98"} {
		reqPHP, err := http.NewRequest(http.MethodGet, "http://192.168.50.100/aplikasi/geten/settings/wificonfig.php", nil)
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

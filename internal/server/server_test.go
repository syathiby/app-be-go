package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSUntukOriginDev(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8095/geten/settings/wificonfig.php", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()

	withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), []string{"https://aplikasi.syathiby.id"}).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("origin: dapat %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != headerCORS {
		t.Fatalf("header: dapat %q", got)
	}
}

func TestCORSUntukOriginProd(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8095/geten/settings/wificonfig.php", nil)
	req.Header.Set("Origin", "https://aplikasi.syathiby.id")
	rec := httptest.NewRecorder()

	withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), []string{"https://aplikasi.syathiby.id"}).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://aplikasi.syathiby.id" {
		t.Fatalf("origin: dapat %q", got)
	}
}

func TestCORSPreflightDijawabKosong(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "http://127.0.0.1:8095/geten/attendance/presencenormal.php", nil)
	req.Header.Set("Origin", "https://aplikasi.syathiby.id")
	rec := httptest.NewRecorder()

	dipanggil := false
	withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dipanggil = true
	}), []string{"https://aplikasi.syathiby.id"}).ServeHTTP(rec, req)

	if dipanggil {
		t.Fatal("preflight tidak boleh diteruskan ke handler")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("kode: %d", rec.Code)
	}
}

func TestCORSOriginLainDapatOriginUtama(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8095/geten/settings/wificonfig.php", nil)
	req.Header.Set("Origin", "https://contoh-penyerang.test")
	rec := httptest.NewRecorder()

	withCORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}), []string{"https://aplikasi.syathiby.id"}).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://aplikasi.syathiby.id" {
		t.Fatalf("origin: dapat %q", got)
	}
}

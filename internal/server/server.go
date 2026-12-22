package server

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/syathiby/api-go/internal/absensi"
	"github.com/syathiby/api-go/internal/config"
	"github.com/syathiby/api-go/internal/wifi"
)

func Handler(cfg *config.Config, db *sql.DB) http.Handler {
	abs := &absensi.Absensi{DB: db, DaftarWifiIP: cfg.WifiAllowedIP}
	wf := &wifi.Wifi{DaftarIP: cfg.WifiAllowedIP}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /geten/attendance/presencenormal.php", abs.PresenNormal)
	mux.HandleFunc("GET /geten/settings/wificonfig.php", wf.Konfigurasi)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"false","errCode":"99","msg":"database tidak terjangkau"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"status":"true","errCode":"01","msg":"ok"}`))
	})

	return withRecover(withTimeout(mux))
}

func withTimeout(next http.Handler) http.Handler {
	return http.TimeoutHandler(next, 30*time.Second, `{"status":"false","errCode":"99","msg":"waktu habis"}`)
}

func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if pulih := recover(); pulih != nil {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"status":"false","errCode":"99","msg":"kesalahan internal"}`))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

package server

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/absensi"
	"github.com/syathiby/app-be-go/internal/config"
	"github.com/syathiby/app-be-go/internal/dataakun"
	"github.com/syathiby/app-be-go/internal/datastaff"
	"github.com/syathiby/app-be-go/internal/fcm"
	"github.com/syathiby/app-be-go/internal/gedung"
	"github.com/syathiby/app-be-go/internal/kiosk"
	"github.com/syathiby/app-be-go/internal/notifikasi"
	"github.com/syathiby/app-be-go/internal/toko"
	"github.com/syathiby/app-be-go/internal/wali"
	"github.com/syathiby/app-be-go/internal/wifi"
	"github.com/syathiby/app-be-go/internal/wordpress"
)

const headerCORS = "Content-Type, Authorization, X-Requested-With, X-Auth-Token, X-App-Version, X-App-Build, X-Platform, X-Device-Model, X-Device-Brand, X-OS-Version, X-Device-Id, X-Is-Physical"

func Handler(cfg *config.Config, db *sql.DB) http.Handler {
	pengirim := fcm.New()
	pengirim.MuatDaftarAkun(cfg.FCMServiceAccount)

	abs := &absensi.Absensi{
		DB:           db,
		DaftarWifiIP: cfg.WifiAllowedIP,
		WifiEnforce:  cfg.WifiEnforce,
		AppDebug:     cfg.AppDebug,
		AppDebugTime: cfg.AppDebugTime,
		AppDebugNow:  cfg.AppDebugNow,
		Pengirim:     pengirim,
		PHPBaseURL:   cfg.PHPBaseURL,
		PHPHost:      cfg.PHPHost,
	}
	wf := &wifi.Wifi{DaftarIP: cfg.WifiAllowedIP}
	ds := &datastaff.DataStaff{DB: db}
	gd := &gedung.Gedung{DB: db}
	wl := &wali.Wali{DB: db}
	ks := &kiosk.Kiosk{DB: db}
	nt := &notifikasi.Notifikasi{DB: db}
	da := &dataakun.DataAkun{DB: db}
	tk := &toko.Toko{
		DB:           db,
		AppDebug:     cfg.AppDebug,
		AppDebugTime: cfg.AppDebugTime,
		AppDebugNow:  cfg.AppDebugNow,
	}
	wp := &wordpress.Proxy{
		BaseAPI:    cfg.WPBaseAPI,
		BaseUpload: cfg.WPBaseUpload,
		PublicHost: cfg.WPProxyHost,
		PublicPath: cfg.WPProxyPath,
		CacheREST:  wordpress.NewCache(20, time.Duration(cfg.WPCacheTTL)*time.Second),
		CacheImage: wordpress.NewCache(cfg.WPImageCacheItems, time.Duration(cfg.WPImageTTL)*time.Second),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/geten/attendance/presencenormal.php", abs.PresenNormal)
	mux.HandleFunc("/geten/profile/logout.php", abs.Pulang)
	mux.HandleFunc("/geten/attendance/presence.php", abs.Presence)
	mux.HandleFunc("/geten/attendance/finish.php", abs.Finish)
	mux.HandleFunc("/geten/attendance/reasonfinish.php", abs.ReasonFinish)
	mux.HandleFunc("/geten/settings/wificonfig.php", wf.Konfigurasi)
	mux.HandleFunc("/geten/settings/datastaff.php", ds.Setting)
	mux.HandleFunc("/geten/kelas/listgedung.php", gd.Daftar)
	mux.HandleFunc("/geten/kelas/listgedungasrama.php", gd.DaftarAsrama)
	mux.HandleFunc("/geten/kelas/listgedungpresensi.php", gd.DaftarPresensi)
	mux.HandleFunc("/geten/kelas/listgedungkelas.php", gd.DaftarKelas)
	mux.HandleFunc("/geten/kelas/listgedungmakan.php", gd.DaftarMakan)
	mux.HandleFunc("/geten/attendance/datastaff.php", ds.Attendance)
	mux.HandleFunc("/geten/wali/notifikasi.php", wl.Notifikasi)
	mux.HandleFunc("/geten/notifikasi/unread.php", nt.Unread)
	mux.HandleFunc("/geten/profile/dataaccount.php", da.Data)
	mux.HandleFunc("/geten/settings/detailstore.php", tk.Detail)
	mux.HandleFunc("/geten/wali/kantin.php", wl.Kantin)
	mux.HandleFunc("/tap/get_status_makan.php", ks.StatusMakan)
	mux.HandleFunc("/tap/get_status.php", ks.StatusIzin)
	mux.HandleFunc("/geten/wordpress_proxy.php", wp.REST)
	mux.HandleFunc("/geten/wordpress_proxy.php/", wp.REST)
	mux.HandleFunc("/wordpress_images.php", wp.Image)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"false","errCode":"99","msg":"database tidak terjangkau"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"status":"true","errCode":"01","msg":"ok"}`))
	})

	return withRecover(withTimeout(withCORS(mux, cfg.ProductionOrigins)))
}

func withCORS(next http.Handler, productionOrigins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wordpress.IsProxyPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		asal := r.Header.Get("Origin")
		izinkan := ""
		for _, dev := range []string{"http://localhost", "http://127.0.0.1"} {
			if strings.HasPrefix(asal, dev) {
				izinkan = asal
				break
			}
		}
		if izinkan == "" {
			for _, origin := range productionOrigins {
				if origin != "" && origin == asal {
					izinkan = asal
					break
				}
			}
		}
		if izinkan == "" {
			if len(productionOrigins) > 0 && productionOrigins[0] != "" {
				izinkan = productionOrigins[0]
			} else {
				izinkan = "https://aplikasi.syathiby.id"
			}
		}

		w.Header().Set("Access-Control-Allow-Origin", izinkan)
		w.Header().Set("Access-Control-Allow-Headers", headerCORS)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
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

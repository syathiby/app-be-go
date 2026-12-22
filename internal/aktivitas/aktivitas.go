package aktivitas

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"
)

type Catatan struct {
	Event        string
	Result       string
	Reason       string
	Endpoint     string
	PhoneNumber  string
	User         string
	IDStore      int
	Latitude     string
	Longitude    string
	MockLocation bool
	Distance     *int
	IDAttendance *int64
}

func ClientIP(r *http.Request) (string, string) {
	if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); v != "" {
		return potong(v, 45), "cf"
	}
	if v := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); v != "" {
		rantai := strings.Split(v, ",")
		return potong(strings.TrimSpace(rantai[0]), 45), "xff"
	}
	if v := strings.TrimSpace(r.Header.Get("X-Real-IP")); v != "" {
		return potong(v, 45), "xreal"
	}
	return potong(r.RemoteAddr, 45), "remote"
}

func IPWiFiPondok(ip string, daftar string) bool {
	if strings.TrimSpace(ip) == "" {
		return false
	}
	if strings.TrimSpace(daftar) == "" {
		daftar = "103.178.146.98"
	}
	for _, izin := range strings.Split(daftar, ",") {
		if strings.TrimSpace(izin) != "" && strings.TrimSpace(izin) == ip {
			return true
		}
	}
	return false
}

func potong(v string, panjang int) string {
	v = strings.TrimSpace(v)
	if len(v) > panjang {
		return v[:panjang]
	}
	return v
}

func headerAtau(r *http.Request, nama string) string {
	if v := strings.TrimSpace(r.Header.Get(nama)); v != "" {
		return v
	}
	return ""
}

func Catat(ctx context.Context, db *sql.DB, r *http.Request, daftarWifi string, c Catatan) {
	if db == nil || c.Event == "" || c.Result == "" {
		return
	}

	ip, ipSumber := ClientIP(r)
	wifi := 0
	if IPWiFiPondok(ip, daftarWifi) {
		wifi = 1
	}

	mock := 0
	if c.MockLocation {
		mock = 1
	}

	isFisikal := any(nil)
	if v := headerAtau(r, "X-Is-Physical"); v != "" {
		if v == "false" || v == "0" {
			isFisikal = 0
		} else {
			isFisikal = 1
		}
	}

	var jarak any
	if c.Distance != nil {
		jarak = *c.Distance
	}
	var idAbsensi any
	if c.IDAttendance != nil {
		idAbsensi = *c.IDAttendance
	}

	_, _ = db.ExecContext(ctx, `INSERT INTO activity_log
		(created_at, phone_number, user, id_store, event, result, reason, endpoint,
		 ip_address, ip_source, is_wifi_pondok, platform, device_model, device_brand,
		 os_version, device_id, app_version, app_build, user_agent,
		 latitude, longitude, mock_location, is_physical, distance, id_attendance)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		time.Now().Format("2006-01-02 15:04:05"),
		potong(c.PhoneNumber, 20), potong(c.User, 20), c.IDStore,
		potong(c.Event, 30), potong(c.Result, 15), potong(c.Reason, 255), potong(c.Endpoint, 60),
		potong(ip, 45), potong(ipSumber, 20), wifi,
		potong(headerAtau(r, "X-Platform"), 15), potong(headerAtau(r, "X-Device-Model"), 80),
		potong(headerAtau(r, "X-Device-Brand"), 50), potong(headerAtau(r, "X-OS-Version"), 30),
		potong(headerAtau(r, "X-Device-Id"), 64), potong(headerAtau(r, "X-App-Version"), 20),
		potong(headerAtau(r, "X-App-Build"), 10), potong(r.UserAgent(), 255),
		potong(c.Latitude, 30), potong(c.Longitude, 30), mock, isFisikal, jarak, idAbsensi,
	)
}

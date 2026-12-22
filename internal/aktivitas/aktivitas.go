package aktivitas

import (
	"context"
	"database/sql"
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/syathiby/api-go/internal/waktu"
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
	WifiPondok   bool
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
	return potong(alamatTanpaPorta(r.RemoteAddr), 45), "remote"
}

func alamatTanpaPorta(remote string) string {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return remote
	}
	if host, _, err := net.SplitHostPort(remote); err == nil {
		return host
	}
	return remote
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

func nilaiPerangkat(r *http.Request, header, kolom string) string {
	if v := strings.TrimSpace(r.Header.Get(header)); v != "" {
		return v
	}
	if r.Form != nil {
		if v := strings.TrimSpace(r.PostFormValue(kolom)); v != "" {
			return v
		}
	}
	return ""
}

func Catat(ctx context.Context, db *sql.DB, r *http.Request, daftarWifi string, c Catatan) {
	if db == nil || c.Event == "" || c.Result == "" {
		return
	}

	ip, ipSumber := ClientIP(r)
	wifi := 0
	if c.WifiPondok || IPWiFiPondok(ip, daftarWifi) {
		wifi = 1
	}

	mock := 0
	if c.MockLocation {
		mock = 1
	}

	isFisikal := any(nil)
	if v := nilaiPerangkat(r, "X-Is-Physical", "is_physical"); v != "" {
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
	if c.IDAttendance != nil && *c.IDAttendance != 0 {
		idAbsensi = *c.IDAttendance
	}

	konteks := context.WithoutCancel(ctx)

	_, err := db.ExecContext(konteks, `INSERT INTO activity_log
		(created_at, phone_number, user, id_store, event, result, reason, endpoint,
		 ip_address, ip_source, is_wifi_pondok, platform, device_model, device_brand,
		 os_version, device_id, app_version, app_build, user_agent,
		 latitude, longitude, mock_location, is_physical, distance, id_attendance)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		waktu.Sekarang().Format("2006-01-02 15:04:05"),
		potong(c.PhoneNumber, 20), potong(c.User, 20), c.IDStore,
		potong(c.Event, 30), potong(c.Result, 15), potong(c.Reason, 255), potong(c.Endpoint, 60),
		potong(ip, 45), potong(ipSumber, 20), wifi,
		potong(nilaiPerangkat(r, "X-Platform", "platform"), 15),
		potong(nilaiPerangkat(r, "X-Device-Model", "device_model"), 80),
		potong(nilaiPerangkat(r, "X-Device-Brand", "device_brand"), 50),
		potong(nilaiPerangkat(r, "X-OS-Version", "os_version"), 30),
		potong(nilaiPerangkat(r, "X-Device-Id", "device_id"), 64),
		potong(nilaiPerangkat(r, "X-App-Version", "app_version"), 20),
		potong(nilaiPerangkat(r, "X-App-Build", "app_build"), 10), potong(r.UserAgent(), 255),
		potong(c.Latitude, 30), potong(c.Longitude, 30), mock, isFisikal, jarak, idAbsensi,
	)
	if err != nil {
		log.Printf("activity_log gagal: %v", err)
	}
}

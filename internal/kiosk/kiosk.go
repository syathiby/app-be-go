package kiosk

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type Kiosk struct {
	DB *sql.DB
}

type gedung struct {
	nama string
	ssid string
}

var petaGedung = []gedung{
	{nama: "ikhwan", ssid: "syathiby @ ikhwan"},
	{nama: "ikhwan", ssid: "syathiby security"},
	{nama: "akhwat", ssid: "syathibynet"},
}

func buildingFrom(r *http.Request) string {
	gedung := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("gedung")))
	if gedung == "ikhwan" || gedung == "akhwat" {
		return gedung
	}
	ssid := strings.ToLower(strings.Join(strings.Fields(r.URL.Query().Get("ssid")), " "))
	for _, peta := range petaGedung {
		if peta.ssid == ssid {
			return peta.nama
		}
	}
	return ""
}

func genderFilter(gedung string) string {
	switch gedung {
	case "ikhwan":
		return " AND UPPER(s.gender) LIKE '%LAKI%'"
	case "akhwat":
		return " AND UPPER(s.gender) LIKE '%PEREMPUAN%'"
	}
	return ""
}

func jamTeks(nilai string) any {
	var kosong any
	teks := strings.TrimSpace(nilai)
	if teks == "" {
		return kosong
	}
	for _, layout := range []string{"15:04:05", "15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if parsed, err := time.Parse(layout, teks); err == nil {
			return parsed.Format("15:04")
		}
	}
	return kosong
}

func tanggalTeks(nilai string) any {
	var kosong any
	teks := strings.TrimSpace(nilai)
	if teks == "" {
		return kosong
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if parsed, err := time.Parse(layout, teks); err == nil {
			return parsed.Format("02 Jan 15:04")
		}
	}
	return kosong
}

func (k *Kiosk) StatusMakan(handler http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	hari := waktu.Sekarang().Format("2006-01-02")
	gedung := buildingFrom(r)
	filter := genderFilter(gedung)
	joinSiswa := ""
	if filter != "" {
		joinSiswa = " INNER JOIN siswa s ON s.id_siswa = am.id_siswa"
	}

	counters := balas.Objek{}
	total := 0
	rows, err := k.DB.QueryContext(ctx,
		"SELECT am.jenis, COUNT(*) AS cnt, MAX(am.hour) AS terakhir FROM absensi_makan am"+joinSiswa+
			" WHERE am.date=?"+filter+" GROUP BY am.jenis", hari)
	if err == nil {
		for rows.Next() {
			var jenis string
			var jumlah int
			var terakhir sql.NullString
			if rows.Scan(&jenis, &jumlah, &terakhir) != nil {
				continue
			}
			total += jumlah
			var nilai any
			if terakhir.Valid {
				nilai = terakhir.String
			}
			counters = append(counters, balas.New(jenis, balas.Objek{
				balas.New("jumlah", jumlah),
				balas.New("terakhir", nilai),
			}))
		}
		rows.Close()
	}

	activities := []balas.Objek{}
	lastID := 0
	rows, err = k.DB.QueryContext(ctx,
		"SELECT am.id_absensi_makan AS id, am.jenis, am.hour, s.nama_lengkap, s.nis, k.name_kelas"+
			" FROM absensi_makan am"+
			" INNER JOIN siswa s ON s.id_siswa = am.id_siswa"+
			" LEFT JOIN kelas k ON k.id_kelas = am.id_kelas"+
			" WHERE am.date=?"+filter+
			" ORDER BY am.id_absensi_makan DESC LIMIT 10", hari)
	if err == nil {
		for rows.Next() {
			var id int
			var jenis, jam, nama, nis string
			var kelas sql.NullString
			if rows.Scan(&id, &jenis, &jam, &nama, &nis, &kelas) != nil {
				continue
			}
			var kelasNilai any
			if kelas.Valid {
				kelasNilai = kelas.String
			}
			activities = append(activities, balas.Objek{
				balas.New("id", id),
				balas.New("nama", nama),
				balas.New("nis", nis),
				balas.New("kelas", kelasNilai),
				balas.New("jenis", jenis),
				balas.New("time", jamTeks(jam)),
			})
			lastID = id
		}
		rows.Close()
	}

	ditolak := 0
	joinLog := ""
	if filter != "" {
		joinLog = " INNER JOIN siswa s ON s.id_siswa = l.id_siswa"
	}
	row := k.DB.QueryRowContext(ctx,
		"SELECT COUNT(*) AS n FROM activity_log l"+joinLog+
			" WHERE l.event='tap_makan' AND l.result<>'sukses' AND DATE(l.created_at)=?"+filter, hari)
	if row != nil {
		if err := row.Scan(&ditolak); err != nil {
			ditolak = 0
		}
	}

	var isiCounters any = counters
	if len(counters) == 0 {
		isiCounters = []balas.Objek{}
	}

	balas.KirimPasangan(handler,
		balas.Field("errCode", "01"),
		balas.Field("data", balas.Objek{
			balas.New("total", total),
			balas.New("ditolak", ditolak),
			balas.New("counters", isiCounters),
			balas.New("activities", activities),
			balas.New("lastId", lastID),
		}),
	)
}

func (k *Kiosk) StatusIzin(handler http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	since := waktu.Sekarang().Add(-24 * time.Hour).Format("2006-01-02 15:04:05")
	gedung := buildingFrom(r)
	filter := genderFilter(gedung)
	joinSiswa := ""
	if filter != "" {
		joinSiswa = " INNER JOIN siswa s ON s.id_siswa = ai.id_siswa"
	}

	counterKeluar, counterMasuk, counterTelat := 0, 0, 0
	var lastKeluar, lastMasuk, lastTelat sql.NullString
	rows, err := k.DB.QueryContext(ctx,
		"SELECT ai.status, COUNT(*) AS cnt, MAX(ai.tap_keluar) AS max_tap_keluar, MAX(ai.tap_masuk) AS max_tap_masuk"+
			" FROM absensi_izin ai"+joinSiswa+
			" WHERE ai.tap_keluar >= ?"+filter+" GROUP BY ai.status", since)
	if err == nil {
		for rows.Next() {
			var status string
			var jumlah int
			var maxKeluar, maxMasuk sql.NullString
			if rows.Scan(&status, &jumlah, &maxKeluar, &maxMasuk) != nil {
				continue
			}
			eventTime := maxKeluar
			if maxMasuk.Valid && maxMasuk.String != "" {
				eventTime = maxMasuk
			}
			switch status {
			case "keluar":
				counterKeluar = jumlah
				lastKeluar = eventTime
			case "masuk":
				counterMasuk = jumlah
				lastMasuk = eventTime
			case "terlambat":
				counterTelat = jumlah
				lastTelat = eventTime
			}
		}
		rows.Close()
	}

	activities := []balas.Objek{}
	lastID := 0
	rows, err = k.DB.QueryContext(ctx,
		"SELECT ai.id, ai.status, s.nama_lengkap, s.nis,"+
			" CASE WHEN ai.tap_masuk IS NOT NULL THEN ai.tap_masuk ELSE ai.tap_keluar END AS event_time"+
			" FROM absensi_izin ai"+
			" INNER JOIN siswa s ON ai.id_siswa = s.id_siswa"+
			" WHERE ai.tap_keluar >= ?"+filter+
			" ORDER BY ai.id DESC LIMIT 10", since)
	if err == nil {
		for rows.Next() {
			var id int
			var status, nama, nis string
			var eventTime sql.NullString
			if rows.Scan(&id, &status, &nama, &nis, &eventTime) != nil {
				continue
			}
			activities = append(activities, balas.Objek{
				balas.New("id", id),
				balas.New("nama", nama),
				balas.New("nis", nis),
				balas.New("status", status),
				balas.New("time", tanggalTeks(eventTime.String)),
			})
			lastID = id
		}
		rows.Close()
	}

	balas.KirimPasangan(handler,
		balas.Field("errCode", "01"),
		balas.Field("data", balas.Objek{
			balas.New("counters", balas.Objek{
				balas.New("keluar", counterKeluar),
				balas.New("masuk", counterMasuk),
				balas.New("terlambat", counterTelat),
			}),
			balas.New("lastAt", balas.Objek{
				balas.New("keluar", tanggalTeks(lastKeluar.String)),
				balas.New("masuk", tanggalTeks(lastMasuk.String)),
				balas.New("terlambat", tanggalTeks(lastTelat.String)),
			}),
			balas.New("activities", activities),
			balas.New("lastId", lastID),
		}),
	)
}

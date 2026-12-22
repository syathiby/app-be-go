package absensi

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/api-go/internal/aktivitas"
	"github.com/syathiby/api-go/internal/balasan"
)

type Absensi struct {
	DB           *sql.DB
	DaftarWifiIP string
}

type Pengguna struct {
	PhoneNumber    string
	IDSession      string
	Master         string
	IDStore        int
	IDJenisAbsensi int
	TanpaAbsen     bool
	Kinerja        int
	Nama           string
}

type Gedung struct {
	Nama          string
	Location      string
	AreaLogin     float64
	IDJenisAsrama int
}

func HariIndonesia(t time.Time) string {
	hari := []string{"Ahad", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	return hari[int(t.Weekday())]
}

func JarakMeter(lat1, lon1, lat2, lon2 float64) float64 {
	derajat := func(v float64) float64 { return v * math.Pi / 180 }
	theta := derajat(lon1) - derajat(lon2)
	cos := math.Sin(derajat(lat1))*math.Sin(derajat(lat2)) +
		math.Cos(derajat(lat1))*math.Cos(derajat(lat2))*math.Cos(theta)
	if cos > 1 {
		cos = 1
	}
	if cos < -1 {
		cos = -1
	}
	miles := (math.Acos(cos) * 180 / math.Pi) * 60 * 1.1515
	return miles * 1.609344 * 1000
}

func (a *Absensi) PresenNormal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	endpoint := "attendance/presencenormal.php"

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		balas.Kirim(w, "false", "99", "Bad request: "+err.Error(), nil)
		return
	}

	key := strings.TrimSpace(r.FormValue("key"))
	latitude, _ := strconv.ParseFloat(strings.TrimSpace(r.FormValue("latitude")), 64)
	longitude, _ := strconv.ParseFloat(strings.TrimSpace(r.FormValue("longitude")), 64)
	mock := r.FormValue("mock")
	tipe := strings.TrimSpace(r.FormValue("type"))

	wifiMode := math.Abs(latitude) < 0.000001 && math.Abs(longitude) < 0.000001

	now := time.Now().In(waktuJakarta())
	today := now.Format("2006-01-02")
	jam := now.Format("15:04")
	hari := HariIndonesia(now)

	mockLokasi := mock == "true" || mock == "1"

	user, err := a.ambilPengguna(ctx, key)
	if err != nil {
		balas.Kirim(w, "false", "99", "Query error: "+err.Error(), nil)
		return
	}
	if user == nil {
		balas.Kirim(w, "false", "03", "Invalid user or session", nil)
		return
	}
	if user.TanpaAbsen {
		balas.Kirim(w, "false", "04", "Akun ini tidak memiliki kewajiban absen", nil)
		return
	}

	catatan := aktivitas.Catatan{
		Event:        "absen_masuk",
		Endpoint:     endpoint,
		PhoneNumber:  user.PhoneNumber,
		User:         user.Master,
		IDStore:      user.IDStore,
		Latitude:     fmt.Sprintf("%v", latitude),
		Longitude:    fmt.Sprintf("%v", longitude),
		MockLocation: mockLokasi,
	}

	if !(mock == "false" || wifiMode) {
		balas.Kirim(w, "true", "02", "Lokasi terdeteksi palsu", map[string]any{
			"staff": user.PhoneNumber,
			"date":  today,
		})
		aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
		return
	}

	gedung, err := a.ambilGedung(ctx, tipe)
	if err != nil {
		balas.Kirim(w, "false", "99", "Query error: "+err.Error(), nil)
		return
	}

	jadwal, err := a.ambilJadwal(ctx, user, today, hari)
	if err != nil {
		balas.Kirim(w, "false", "99", "Schedule query error", nil)
		return
	}
	if jadwal == nil {
		balas.Kirim(w, "true", "02", "Tidak Bisa Absen, Tidak ada jadwal kerja untuk "+hari, map[string]any{
			"staff": user.PhoneNumber,
			"date":  today,
		})
		aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
		return
	}

	mulai := jadwal.Mulai
	if mulai == "" {
		mulai = jadwal.MulaiJam
	}

	jarak := 0
	if !wifiMode && gedung != nil && gedung.Location != "" {
		bagian := strings.Split(gedung.Location, ",")
		if len(bagian) == 2 {
			latGedung, err1 := strconv.ParseFloat(strings.TrimSpace(bagian[0]), 64)
			lonGedung, err2 := strconv.ParseFloat(strings.TrimSpace(bagian[1]), 64)
			if err1 == nil && err2 == nil {
				jarak = int(math.Round(JarakMeter(latGedung, lonGedung, latitude, longitude)))
			}
		}
		if float64(jarak) >= gedung.AreaLogin {
			balas.Kirim(w, "true", "02",
				fmt.Sprintf("Presensi di %s gagal, lokasi terlalu jauh dari kantor (%dm > %dm)", gedung.Nama, jarak, int(gedung.AreaLogin)),
				map[string]any{
					"staff":    user.PhoneNumber,
					"date":     today,
					"distance": jarak,
				})
			catatan.Distance = &jarak
			aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
			return
		}
	}

	sesiTerbuka, err := a.sesiAktif(ctx, user.PhoneNumber, now)
	if err != nil {
		balas.Kirim(w, "false", "99", "Query error: "+err.Error(), nil)
		return
	}
	if sesiTerbuka {
		balas.Kirim(w, "true", "02", "Anda sudah absen masuk dan belum absen keluar. Silakan lakukan absen keluar terlebih dahulu.",
			map[string]any{
				"staff": user.PhoneNumber,
				"date":  today,
			})
		aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
		return
	}

	jumlahSesi, err := a.hitungSesiHariIni(ctx, user.PhoneNumber, today)
	if err != nil {
		balas.Kirim(w, "false", "99", "Query error: "+err.Error(), nil)
		return
	}

	if jumlahSesi > 0 {
		statusLogout, err := a.statusLogoutTerakhir(ctx, user.PhoneNumber, today)
		if err != nil {
			balas.Kirim(w, "false", "99", "Query error: "+err.Error(), nil)
			return
		}
		if statusLogout != "before the time" {
			balas.Kirim(w, "true", "02", "Absensi hari ini sudah lengkap (absen masuk dan pulang sudah tercatat). Absen berikutnya bisa dilakukan besok.",
				map[string]any{
					"staff": user.PhoneNumber,
					"date":  today,
				})
			aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
			return
		}
		if jumlahSesi > 1 {
			balas.Kirim(w, "true", "02", "Batas koreksi absen harian sudah tercapai. Hubungi admin bila perlu koreksi.",
				map[string]any{
					"staff": user.PhoneNumber,
					"date":  today,
				})
			aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
			return
		}
	}

	sesiPertama := jumlahSesi == 0

	uid := fmt.Sprintf("%d", time.Now().UnixNano())
	sesi := fmt.Sprintf("%d", time.Now().UnixNano())

	status := "late"
	if jam <= mulai {
		status = "ontime"
	}

	pegawai, parentGroup, groupID, err := a.ambilPegawai(ctx, user.PhoneNumber)
	if err != nil {
		balas.Kirim(w, "false", "99", "Query error: "+err.Error(), nil)
		return
	}

	lokasiType := ""
	if gedung != nil {
		lokasiType = gedung.Nama
	}

	res, err := a.DB.ExecContext(ctx, `INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, sesi, distance, type, user, pegawai, id_divisi, id_subdivisi, id_unitdivisi)
		VALUES (?, ?, ?, ?, ?, ?, 'login', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.PhoneNumber, today, jam, latitude, longitude, uid, status, sesi, jarak,
		lokasiType, user.Master, pegawai, parentGroup, groupID, groupID,
	)
	if err != nil {
		balas.Kirim(w, "false", "99", "Insert error: "+err.Error(), nil)
		return
	}
	idAbsensi, _ := res.LastInsertId()

	if sesiPertama {
		idKinerja := 1
		if status == "late" {
			idKinerja = 2
		}
		bobot, ada, err := a.bobotKinerja(ctx, idKinerja)
		if err == nil && ada {
			bobotTerakhir := user.Kinerja + bobot
			_, _ = a.DB.ExecContext(ctx, `UPDATE users SET kinerja = ? WHERE phone_number = ?`, bobotTerakhir, user.PhoneNumber)
			_, _ = a.DB.ExecContext(ctx, `INSERT INTO laporan_kinerja
				(staff, date, hour, id_jenis_kinerja, bobot, bobot_terakhir, status, id_store, id_groups)
				VALUES (?, ?, ?, ?, ?, ?, '0', ?, ?)`,
				user.PhoneNumber, today, jam, idKinerja, bobot, bobotTerakhir, user.IDStore, groupID)
		}
	}

	catatan.IDAttendance = &idAbsensi
	aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)

	balas.Kirim(w, "true", "01", "Success", map[string]any{
		"staff":  user.PhoneNumber,
		"date":   today,
		"status": status,
	})
}

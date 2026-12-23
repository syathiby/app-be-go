package absensi

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/aktivitas"
	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/fcm"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type Absensi struct {
	DB           *sql.DB
	DaftarWifiIP string
	WifiEnforce  bool
	AppDebug     bool
	AppDebugTime bool
	AppDebugNow  string
	Pengirim     *fcm.Pengirim
	PHPBaseURL   string
	PHPHost      string
	HTTPClient   *http.Client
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
	Token          string
}

type Gedung struct {
	Nama          string
	Location      string
	AreaLogin     float64
	AreaLoginText string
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

func phpFloat(kasir string) float64 {
	kasir = strings.TrimSpace(kasir)
	if kasir == "" {
		return 0
	}
	akhir := 0
	for akhir < len(kasir) {
		c := kasir[akhir]
		if (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '+' || c == 'e' || c == 'E' {
			akhir++
			continue
		}
		break
	}
	bagian := kasir[:akhir]
	if bagian == "" || bagian == "-" || bagian == "+" || bagian == "." || bagian == "-." {
		return 0
	}
	nilai, err := strconv.ParseFloat(bagian, 64)
	if err != nil || math.IsNaN(nilai) || math.IsInf(nilai, 0) {
		return 0
	}
	return nilai
}

func idAcak(jumlah int) string {
	mentah := make([]byte, jumlah)
	if _, err := rand.Read(mentah); err != nil {
		return strings.Repeat("0", jumlah*2)
	}
	return hex.EncodeToString(mentah)
}

func (a *Absensi) PresenNormal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	endpoint := "presencenormal.php"

	form := r.Form
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		if err := r.ParseForm(); err != nil {
			form = urlValuesKosong()
		} else {
			form = r.Form
		}
	} else {
		form = r.Form
	}

	key := strings.TrimSpace(formValue(form, "key"))
	latitude := phpFloat(formValue(form, "latitude"))
	longitude := phpFloat(formValue(form, "longitude"))
	mock := strings.TrimSpace(formValue(form, "mock"))
	if mock == "" {
		mock = "false"
	}
	tipe := strings.TrimSpace(formValue(form, "type"))

	wifiMode := math.Abs(latitude) < 0.000001 && math.Abs(longitude) < 0.000001

	now := a.waktuEffective(r)
	today := now.Format("2006-01-02")
	jam := now.Format("15:04")
	hari := HariIndonesia(now)

	mockLokasi := mock == "true" || mock == "1"

	catatan := aktivitas.Catatan{
		Event:        "absen_masuk",
		Endpoint:     endpoint,
		Latitude:     strconv.FormatFloat(latitude, 'f', -1, 64),
		Longitude:    strconv.FormatFloat(longitude, 'f', -1, 64),
		MockLocation: mockLokasi,
	}

	if wifiMode {
		ip, _ := aktivitas.ClientIP(r)
		catatan.WifiPondok = aktivitas.IPWiFiPondok(ip, a.DaftarWifiIP)
	}

	user, err := a.ambilPengguna(ctx, key)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if user == nil {
		a.balas(w, r, catatan, "false", "03", "Invalid user or session")
		return
	}
	if user.TanpaAbsen {
		a.balas(w, r, catatan, "false", "04", "Akun ini tidak memiliki kewajiban absen")
		return
	}

	catatan.PhoneNumber = user.PhoneNumber
	catatan.User = user.Master
	catatan.IDStore = user.IDStore

	if wifiMode && !catatan.WifiPondok {
		if a.WifiEnforce {
			_, sumber := aktivitas.ClientIP(r)
			a.balas(w, r, catatan, "true", "03",
				"Presensi Wi-Fi gagal: perangkat tidak sedang terhubung ke jaringan pondok. Gunakan absensi lokasi (GPS), atau hubungkan ke Wi-Fi pondok.",
				balas.Field("wifi_mode", true),
				balas.Field("ip_source", sumber))
			return
		}
		catatan.Reason = "wifi_ip_luar"
	}

	if !(mock == "false" || wifiMode) {
		a.balas(w, r, catatan, "true", "02", "Lokasi terdeteksi palsu",
			balas.Field("staff", user.PhoneNumber),
			balas.Field("date", today))
		return
	}

	gedung, err := a.ambilGedung(ctx, tipe)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}

	jadwal, err := a.ambilJadwal(ctx, user, today, hari)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Schedule query error")
		return
	}
	if jadwal == nil {
		a.balas(w, r, catatan, "true", "02", "Tidak Bisa Absen, Tidak ada jadwal kerja untuk "+hari,
			balas.Field("staff", user.PhoneNumber),
			balas.Field("date", today))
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
			latGedung := phpFloat(bagian[0])
			lonGedung := phpFloat(bagian[1])
			jarak = int(math.Round(JarakMeter(latGedung, lonGedung, latitude, longitude)))
		}
		if float64(jarak) >= gedung.AreaLogin {
			a.balas(w, r, catatan, "true", "02",
				fmt.Sprintf("Presensi di %s gagal, lokasi terlalu jauh dari kantor (%dm > %sm)", gedung.Nama, jarak, gedung.AreaLoginText),
				balas.Field("staff", user.PhoneNumber),
				balas.Field("date", today),
				balas.Field("distance", jarak))
			return
		}
	}

	_, sesiTerbuka, err := a.sesiAktif(ctx, user.PhoneNumber, now)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if sesiTerbuka {
		a.balas(w, r, catatan, "true", "02", "Anda sudah absen masuk dan belum absen keluar. Silakan lakukan absen keluar terlebih dahulu.",
			balas.Field("staff", user.PhoneNumber),
			balas.Field("date", today))
		return
	}

	jumlahSesi, err := a.hitungSesiHariIni(ctx, user.PhoneNumber, today)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}

	if jumlahSesi > 0 {
		statusLogout, err := a.statusLogoutTerakhir(ctx, user.PhoneNumber, today)
		if err != nil {
			a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
			return
		}
		if statusLogout != "before the time" {
			a.balas(w, r, catatan, "true", "02", "Absensi hari ini sudah lengkap (absen masuk dan pulang sudah tercatat). Absen berikutnya bisa dilakukan besok.",
				balas.Field("staff", user.PhoneNumber),
				balas.Field("date", today))
			return
		}
		if jumlahSesi > 1 {
			a.balas(w, r, catatan, "true", "02", "Batas koreksi absen harian sudah tercapai. Hubungi admin bila perlu koreksi.",
				balas.Field("staff", user.PhoneNumber),
				balas.Field("date", today))
			return
		}
	}

	sesiPertama := jumlahSesi == 0

	uid := idAcak(16)
	sesi := idAcak(6) + "0"

	status := "late"
	if jam <= mulai {
		status = "ontime"
	}

	pegawai, parentGroup, groupID, err := a.ambilPegawai(ctx, user.PhoneNumber)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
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
		a.balas(w, r, catatan, "false", "99", "Insert error: "+err.Error())
		return
	}
	idAbsensi, err := res.LastInsertId()
	if err != nil {
		idAbsensi = 0
	}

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
	catatan.Distance = &jarak

	a.balas(w, r, catatan, "true", "01", "Success",
		balas.Field("staff", user.PhoneNumber),
		balas.Field("date", today),
		balas.Field("status", status))
}

func (a *Absensi) balas(w http.ResponseWriter, r *http.Request, catatan aktivitas.Catatan, status, errCode, msg string, extra ...balas.Pasangan) {
	catatan.Result = hasilDariKode(errCode)
	if catatan.Result != "sukses" {
		catatan.Reason = msg
	}
	for _, pasangan := range extra {
		if pasangan.Kunci == "distance" {
			if nilai, ok := pasangan.Nilai.(int); ok {
				catatan.Distance = &nilai
			}
		}
	}
	aktivitas.Catat(r.Context(), a.DB, r, a.DaftarWifiIP, catatan)
	balas.Kirim(w, status, errCode, msg, extra...)
}

func hasilDariKode(errCode string) string {
	switch errCode {
	case "01":
		return "sukses"
	case "99":
		return "gagal"
	default:
		return "ditolak"
	}
}

func (a *Absensi) waktuEffective(r *http.Request) time.Time {
	sekarang := waktu.Sekarang()
	if !(a.AppDebug || a.AppDebugTime) {
		return sekarang
	}
	ip, _ := aktivitas.ClientIP(r)
	if !ipLokalAtauPrivat(ip) {
		return sekarang
	}
	if r.Header.Get("CF-Connecting-IP") == "" && r.Header.Get("X-Forwarded-For") == "" &&
		r.Header.Get("X-Real-IP") == "" {
		return sekarang
	}
	mentah := strings.TrimSpace(formValue(r.Form, "debug_now"))
	if mentah == "" {
		mentah = strings.TrimSpace(a.AppDebugNow)
	}
	if mentah == "" {
		return sekarang
	}
	for _, format := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if parsed, err := time.ParseInLocation(format, mentah, waktu.Jakarta()); err == nil {
			return parsed
		}
	}
	return sekarang
}

func ipLokalAtauPrivat(ip string) bool {
	if ip == "" || ip == "127.0.0.1" || ip == "::1" || ip == "localhost" {
		return true
	}
	return strings.HasPrefix(ip, "10.") || strings.HasPrefix(ip, "192.168.") ||
		strings.HasPrefix(ip, "172.16.") || strings.HasPrefix(ip, "172.17.") ||
		strings.HasPrefix(ip, "172.18.") || strings.HasPrefix(ip, "172.19.") ||
		strings.HasPrefix(ip, "172.2") || strings.HasPrefix(ip, "172.30.") ||
		strings.HasPrefix(ip, "172.31.")
}

func formValue(form map[string][]string, kunci string) string {
	if form == nil {
		return ""
	}
	values, ada := form[kunci]
	if !ada || len(values) == 0 {
		return ""
	}
	return values[0]
}

func urlValuesKosong() map[string][]string {
	return map[string][]string{}
}

package datastaff

import (
	"database/sql"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
	"github.com/syathiby/app-be-go/internal/waktu"
)

const (
	teleponAnggota  = "089999990903"
	teleponPimpinan = "089999990904"
	alamatPublik    = "192.168.50.100"
	prefixPublik    = "/aplikasi"
)

type alamatLokal struct {
	asal http.RoundTripper
}

func (a alamatLokal) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasPrefix(req.URL.Path, "/geten/") {
		salin := req.Clone(req.Context())
		salin.URL.Path = prefixPublik + salin.URL.Path
		salin.Host = alamatPublik
		req = salin
	}
	return a.asal.RoundTrip(req)
}

func TestKontrakDataStaff(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji tidak siap: %s", alasan)
	}

	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	defer db.Close()

	for _, telepon := range []string{teleponAnggota, teleponPimpinan} {
		if err := ujikontrak.BuatAkunUji(db, telepon); err != nil {
			t.Fatalf("buat akun %s: %v", telepon, err)
		}
		defer ujikontrak.BersihkanAkunUji(db, telepon)
	}

	siapkanPimpinan(t, db, teleponPimpinan)
	siapkanJadwal(t, db, masterPengguna(t, db, teleponPimpinan), hariAbsen(hariIni()))

	siapkanAbsensi(t, db, teleponAnggota, jamMasukAnggota, jamKeluarAnggota,
		"-6.395146713873731", "106.96224919301048", "ontime", "dev-uji-anggota", "tepat waktu")
	siapkanAbsensi(t, db, teleponPimpinan, jamMasukPimpinan, jamKeluarPimpinan,
		"-6.395246713873731", "106.96224919301048", "late", "", "")

	asal := http.DefaultClient
	transport := asal.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	http.DefaultClient = &http.Client{Transport: alamatLokal{asal: transport}}
	defer func() { http.DefaultClient = asal }()

	data := &DataStaff{DB: db}

	keyAnggota := ujikontrak.MD5(teleponAnggota)
	keyPimpinan := ujikontrak.MD5(teleponPimpinan)

	t.Run("kunci tidak dikenal", func(t *testing.T) {
		for _, jalur := range []string{"settings/datastaff.php", "attendance/datastaff.php"} {
			php := kirimPHP(t, jalur, map[string]string{"key": "kunci-tidak-dikenal-2026"})
			goJaw := kirimGo(t, data, jalur, map[string]string{"key": "kunci-tidak-dikenal-2026"})
			bandingkan(t, "kunci tidak dikenal "+jalur, php, goJaw)
		}
	})

	t.Run("kunci valid", func(t *testing.T) {
		php := kirimPHP(t, "settings/datastaff.php", map[string]string{"key": keyPimpinan})
		goJaw := kirimGo(t, data, "settings/datastaff.php", map[string]string{"key": keyPimpinan})
		bandingkan(t, "settings kunci valid", php, goJaw)

		php = kirimPHP(t, "attendance/datastaff.php", map[string]string{"key": keyAnggota})
		goJaw = kirimGo(t, data, "attendance/datastaff.php", map[string]string{"key": keyAnggota})
		bandingkan(t, "attendance kunci valid", php, goJaw)

		php = kirimPHP(t, "attendance/datastaff.php", map[string]string{"key": keyPimpinan})
		goJaw = kirimGo(t, data, "attendance/datastaff.php", map[string]string{"key": keyPimpinan})
		bandingkan(t, "attendance kunci valid pimpinan", php, goJaw)
	})

	t.Run("parameter tidak lengkap", func(t *testing.T) {
		php := kirimPHP(t, "attendance/datastaff.php", map[string]string{"id_store": "17", "tanggal": hariIni()})
		goJaw := kirimGo(t, data, "attendance/datastaff.php", map[string]string{"id_store": "17", "tanggal": hariIni()})
		bandingkan(t, "tanpa kunci", php, goJaw)

		php = kirimPHP(t, "settings/datastaff.php", map[string]string{"key": keyPimpinan, "id_store": "17"})
		goJaw = kirimGo(t, data, "settings/datastaff.php", map[string]string{"key": keyPimpinan, "id_store": "17"})
		bandingkan(t, "parameter tambahan", php, goJaw)
	})
}

const (
	jamMasukAnggota   = "07:30"
	jamKeluarAnggota  = "15:00"
	jamMasukPimpinan  = "08:15"
	jamKeluarPimpinan = "16:30"
)

func hariIni() string {
	return waktu.Sekarang().Format("2006-01-02")
}

func masterPengguna(t *testing.T, db *sql.DB, telepon string) string {
	t.Helper()
	var master string
	if err := db.QueryRow("SELECT master FROM users WHERE phone_number = ?", telepon).Scan(&master); err != nil {
		t.Fatalf("master %s: %v", telepon, err)
	}
	return master
}

func siapkanPimpinan(t *testing.T, db *sql.DB, telepon string) {
	t.Helper()
	if _, err := db.Exec("UPDATE employees SET type = 'Pimpinan', semua_akses = 1, perizinan = 'TIDAK' WHERE name = ?", telepon); err != nil {
		t.Fatalf("jadikan pimpinan %s: %v", telepon, err)
	}
}

func siapkanJadwal(t *testing.T, db *sql.DB, master, hari string) {
	t.Helper()
	var ada int
	if err := db.QueryRow("SELECT COUNT(*) FROM days WHERE id_jenis_absensi = 4 AND name_days = ?", hari).Scan(&ada); err != nil {
		t.Fatalf("cek jadwal: %v", err)
	}
	if ada > 0 {
		return
	}
	hasil, err := db.Exec("INSERT INTO days (user, staff, id_jenis_absensi, id_store, name_days, start_working, finish_working, status) VALUES (?, '', 4, 17, ?, '08:00', '16:00', 0)", master, hari)
	if err != nil {
		t.Fatalf("buat jadwal %s: %v", hari, err)
	}
	id, err := hasil.LastInsertId()
	if err != nil {
		t.Fatalf("id jadwal: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM days WHERE id_days = ?", id)
	})
}

func siapkanAbsensi(t *testing.T, db *sql.DB, telepon, jamMasuk, jamKeluar, lat, lon, status, device, statusKeluar string) {
	t.Helper()
	var grup int
	if err := db.QueryRow("SELECT group_id FROM employees WHERE name = ?", telepon).Scan(&grup); err != nil {
		t.Fatalf("group_id %s: %v", telepon, err)
	}
	tanggal := hariIni()
	if _, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, sesi, distance, type, user, pegawai, id_divisi, id_subdivisi, id_unitdivisi)
		VALUES (?, ?, ?, ?, ?, ?, 'login', ?, ?, 0, '', ?, '', 0, ?, ?)`,
		telepon, tanggal, jamMasuk, lat, lon, device, status, "sesi-uji-"+telepon, telepon, grup, grup); err != nil {
		t.Fatalf("absen masuk %s: %v", telepon, err)
	}
	var statusKeluarArg any = statusKeluar
	if _, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, sesi, distance, type, user, pegawai, id_divisi, id_subdivisi, id_unitdivisi)
		VALUES (?, ?, ?, ?, ?, ?, 'logout', ?, ?, 0, '', ?, '', 0, ?, ?)`,
		telepon, tanggal, jamKeluar, lat, lon, device, statusKeluarArg, "sesi-uji-"+telepon, telepon, grup, grup); err != nil {
		t.Fatalf("absen keluar %s: %v", telepon, err)
	}
}

func kirimPHP(t *testing.T, jalur string, fields map[string]string) string {
	t.Helper()
	_, body, err := ujikontrak.KirimPHP(ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   jalur,
		Fields: fields,
	})
	if err != nil {
		t.Fatalf("php %s: %v", jalur, err)
	}
	return string(body)
}

func kirimGo(t *testing.T, data *DataStaff, jalur string, fields map[string]string) string {
	t.Helper()
	var handler http.HandlerFunc
	if strings.HasPrefix(jalur, "settings/") {
		handler = data.Setting
	} else {
		handler = data.Attendance
	}
	_, body, err := ujikontrak.KirimGo(handler, ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   jalur,
		Fields: fields,
	})
	if err != nil {
		t.Fatalf("go %s: %v", jalur, err)
	}
	return string(body)
}

func bandingkan(t *testing.T, nama, php, goJaw string) {
	t.Helper()
	isiPHP := isiJSON(php)
	if !strings.HasPrefix(isiPHP, `{"status"`) {
		t.Fatalf("%s: jawaban PHP bukan JSON: %s", nama, php)
	}
	if err := ujikontrak.Samakan(nama, isiPHP, goJaw); err != nil {
		t.Errorf("%v", err)
	}
}

func isiJSON(body string) string {
	awal := strings.Index(body, `{"status"`)
	if awal < 0 {
		return strings.TrimSpace(body)
	}
	return strings.TrimSpace(body[awal:])
}

func TestHelperJarakDanToleransi(t *testing.T) {
	jarak := hitungJarak("-6.395146713873731", " 106.96224919301048", "-6.395146713873731", "106.96224919301048")
	if !math.IsNaN(jarak) {
		t.Fatalf("jarak identik harus NaN, dapat %v", jarak)
	}
	if got := angkaPHP(jarak); got != "NAN" {
		t.Fatalf("angka NaN harus NAN, dapat %s", got)
	}

	jarak = hitungJarak("-6.395146713873731", " 106.96224919301048", "-6.395246713873731", "106.96224919301048")
	if got := math.Round(jarak); got != 11 {
		t.Fatalf("jarak dekat harus 11 meter, dapat %v", jarak)
	}

	if got := toleransiJadwal("08:00", "5"); got != "08:05:00" {
		t.Fatalf("toleransi harus 08:05:00, dapat %s", got)
	}
	if got := gmdate("08:00"); got != "08:00" {
		t.Fatalf("gmdate harus 08:00, dapat %s", got)
	}
	if got := hariAbsen("2026-12-23"); got != "Rabu" {
		t.Fatalf("hari 2026-12-23 harus Rabu, dapat %s", got)
	}
}

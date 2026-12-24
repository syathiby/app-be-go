package toko

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
	"github.com/syathiby/app-be-go/internal/waktu"
)

const (
	teleponUji   = "089999990963"
	alamatPublik = "localhost"
	prefixPublik = "/aplikasi"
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

func TestKontrakDetailStoreDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji tidak siap: %s", alasan)
	}

	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	defer db.Close()

	if err := ujikontrak.BuatAkunUji(db, teleponUji); err != nil {
		t.Fatalf("buat akun uji: %v", err)
	}
	defer ujikontrak.BersihkanAkunUji(db, teleponUji)

	asal := http.DefaultClient
	transport := asal.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	http.DefaultClient = &http.Client{Transport: alamatLokal{asal: transport}}
	defer func() { http.DefaultClient = asal }()

	toko := &Toko{DB: db}
	kunci := ujikontrak.MD5(teleponUji)

	skenario := []struct {
		nama   string
		fields map[string]string
	}{
		{nama: "tanpa key"},
		{nama: "key tidak dikenal", fields: map[string]string{"key": "kunci-tidak-dikenal-2026"}},
		{nama: "key staff", fields: map[string]string{"key": kunci}},
	}

	for _, tc := range skenario {
		t.Run(tc.nama, func(t *testing.T) {
			p := ujikontrak.Permintaan{
				Metode: http.MethodGet,
				Path:   "settings/detailstore.php",
				Fields: tc.fields,
			}
			_, php, err := ujikontrak.KirimPHP(p)
			if err != nil {
				t.Fatalf("PHP gagal: %v", err)
			}
			_, jawGo, err := ujikontrak.KirimGo(toko.Detail, p)
			if err != nil {
				t.Fatalf("Go gagal: %v", err)
			}
			if err := ujikontrak.Samakan(tc.nama, string(php), string(jawGo)); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("absen masuk tanpa pulang", func(t *testing.T) {
		siapkanAbsensi(t, db, teleponUji, "07:30", "")
		bandingkanDetailStore(t, toko, kunci, "absen masuk tanpa pulang")
	})

	t.Run("absen masuk dan pulang", func(t *testing.T) {
		siapkanAbsensi(t, db, teleponUji, "07:30", "15:00")
		bandingkanDetailStore(t, toko, kunci, "absen masuk dan pulang")
	})

	t.Run("absen masuk basi tanpa pulang", func(t *testing.T) {
		siapkanAbsensiBasi(t, db, teleponUji, 3, "07:30")
		bandingkanDetailStore(t, toko, kunci, "absen masuk basi tanpa pulang")
	})

	t.Run("admin utama", func(t *testing.T) {
		if _, err := db.Exec("UPDATE employees SET semua_akses = 1 WHERE name = ?", teleponUji); err != nil {
			t.Fatalf("set semua_akses: %v", err)
		}
		defer db.Exec("UPDATE employees SET semua_akses = 0 WHERE name = ?", teleponUji)
		bandingkanDetailStore(t, toko, kunci, "admin utama")
	})

	t.Run("tanpa toko", func(t *testing.T) {
		var tokoAsli string
		if err := db.QueryRow("SELECT id_store FROM users WHERE phone_number = ?", teleponUji).Scan(&tokoAsli); err != nil {
			t.Fatalf("baca id_store: %v", err)
		}
		if _, err := db.Exec("UPDATE users SET id_store = 999999 WHERE phone_number = ?", teleponUji); err != nil {
			t.Fatalf("set id_store: %v", err)
		}
		defer db.Exec("UPDATE users SET id_store = ? WHERE phone_number = ?", tokoAsli, teleponUji)
		bandingkanDetailStore(t, toko, kunci, "tanpa toko")
	})

	t.Run("tukar shift", func(t *testing.T) {
		tanggal := waktu.Sekarang().Format("2006-01-02")
		if _, err := db.Exec(`INSERT INTO ubah_jadwal (date, detail, user, staff, staff2, status, position, alasan, id_groups)
			VALUES (?, 'uji', ?, ?, ?, 'Disetujui', 'Uji', 'uji', 0)`,
			tanggal, teleponUji, teleponUji, teleponUji); err != nil {
			t.Fatalf("insert tukar jadwal: %v", err)
		}
		defer db.Exec("DELETE FROM ubah_jadwal WHERE staff = ? AND staff2 = ? AND detail = 'uji'", teleponUji, teleponUji)
		bandingkanDetailStore(t, toko, kunci, "tukar shift")
	})
}

func bandingkanDetailStore(t *testing.T, toko *Toko, kunci, nama string) {
	t.Helper()
	p := ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   "settings/detailstore.php",
		Fields: map[string]string{"key": kunci},
	}
	_, php, err := ujikontrak.KirimPHP(p)
	if err != nil {
		t.Fatalf("PHP gagal: %v", err)
	}
	_, jawGo, err := ujikontrak.KirimGo(toko.Detail, p)
	if err != nil {
		t.Fatalf("Go gagal: %v", err)
	}
	if err := ujikontrak.Samakan(nama, string(php), string(jawGo)); err != nil {
		t.Fatal(err)
	}
}

func siapkanAbsensi(t *testing.T, db *sql.DB, telepon, jamMasuk, jamKeluar string) {
	t.Helper()
	var grup int
	if err := db.QueryRow("SELECT group_id FROM employees WHERE name = ?", telepon).Scan(&grup); err != nil {
		t.Fatalf("group_id %s: %v", telepon, err)
	}
	tanggal := waktu.Sekarang().Format("2006-01-02")
	sesi := "sesi-uji-" + telepon
	if _, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, sesi, distance, type, user, pegawai, id_divisi, id_subdivisi, id_unitdivisi)
		VALUES (?, ?, ?, '', '', '', 'login', 'ontime', ?, 0, '', ?, '', 0, ?, ?)`,
		telepon, tanggal, jamMasuk, sesi, telepon, grup, grup); err != nil {
		t.Fatalf("absen masuk %s: %v", telepon, err)
	}
	if jamKeluar == "" {
		return
	}
	if _, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, sesi, distance, type, user, pegawai, id_divisi, id_subdivisi, id_unitdivisi)
		VALUES (?, ?, ?, '', '', '', 'logout', 'ontime', ?, 0, '', ?, '', 0, ?, ?)`,
		telepon, tanggal, jamKeluar, sesi, telepon, grup, grup); err != nil {
		t.Fatalf("absen keluar %s: %v", telepon, err)
	}
}

func siapkanAbsensiBasi(t *testing.T, db *sql.DB, telepon string, hariLalu int, jamMasuk string) {
	t.Helper()
	var grup int
	if err := db.QueryRow("SELECT group_id FROM employees WHERE name = ?", telepon).Scan(&grup); err != nil {
		t.Fatalf("group_id %s: %v", telepon, err)
	}
	tanggal := waktu.Sekarang().AddDate(0, 0, -hariLalu).Format("2006-01-02")
	sesi := "sesi-basi-" + telepon
	if _, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, sesi, distance, type, user, pegawai, id_divisi, id_subdivisi, id_unitdivisi)
		VALUES (?, ?, ?, '', '', '', 'login', 'ontime', ?, 0, '', ?, '', 0, ?, ?)`,
		telepon, tanggal, jamMasuk, sesi, telepon, grup, grup); err != nil {
		t.Fatalf("absen basi %s: %v", telepon, err)
	}
}

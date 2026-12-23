package kiosk

import (
	"database/sql"
	"net/http"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

var sqlBersihMock = []string{
	"DELETE FROM absensi_makan WHERE id_absensi_makan BETWEEN 900000001 AND 900000009",
	"DELETE FROM absensi_izin WHERE id BETWEEN 900000001 AND 900000009",
	"DELETE FROM activity_log WHERE id BETWEEN 900000001 AND 900000009",
}

var sqlIsiMock = []string{
	`INSERT INTO absensi_makan (id_absensi_makan, id_store, date, hour, nis, status, id_kelas, user, id_card, jenis, id_jenis_asrama, id_siswa, tahun_ajaran)
	 SELECT 900000001, am.id_store, CURDATE(), '07:10', am.nis, am.status, am.id_kelas, am.user, am.id_card, 'pagi', am.id_jenis_asrama, am.id_siswa, am.tahun_ajaran
	 FROM absensi_makan am
	 WHERE am.id_siswa = (SELECT s.id_siswa FROM siswa s JOIN absensi_makan x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%LAKI%' GROUP BY s.id_siswa LIMIT 1)
	 ORDER BY am.id_absensi_makan DESC LIMIT 1`,
	`INSERT INTO absensi_makan (id_absensi_makan, id_store, date, hour, nis, status, id_kelas, user, id_card, jenis, id_jenis_asrama, id_siswa, tahun_ajaran)
	 SELECT 900000002, am.id_store, CURDATE(), '12:30', am.nis, am.status, am.id_kelas, am.user, am.id_card, 'siang', am.id_jenis_asrama, am.id_siswa, am.tahun_ajaran
	 FROM absensi_makan am
	 WHERE am.id_siswa = (SELECT s.id_siswa FROM siswa s JOIN absensi_makan x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%LAKI%' GROUP BY s.id_siswa LIMIT 1 OFFSET 1)
	 ORDER BY am.id_absensi_makan DESC LIMIT 1`,
	`INSERT INTO absensi_makan (id_absensi_makan, id_store, date, hour, nis, status, id_kelas, user, id_card, jenis, id_jenis_asrama, id_siswa, tahun_ajaran)
	 SELECT 900000003, am.id_store, CURDATE(), '18:45', am.nis, am.status, am.id_kelas, am.user, am.id_card, 'malam', am.id_jenis_asrama, am.id_siswa, am.tahun_ajaran
	 FROM absensi_makan am
	 WHERE am.id_siswa = (SELECT s.id_siswa FROM siswa s JOIN absensi_makan x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%LAKI%' GROUP BY s.id_siswa LIMIT 1 OFFSET 2)
	 ORDER BY am.id_absensi_makan DESC LIMIT 1`,
	`INSERT INTO absensi_makan (id_absensi_makan, id_store, date, hour, nis, status, id_kelas, user, id_card, jenis, id_jenis_asrama, id_siswa, tahun_ajaran)
	 SELECT 900000004, am.id_store, CURDATE(), '07:25', am.nis, am.status, am.id_kelas, am.user, am.id_card, 'pagi', am.id_jenis_asrama, am.id_siswa, am.tahun_ajaran
	 FROM absensi_makan am
	 WHERE am.id_siswa = (SELECT s.id_siswa FROM siswa s JOIN absensi_makan x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%PEREMPUAN%' GROUP BY s.id_siswa LIMIT 1)
	 ORDER BY am.id_absensi_makan DESC LIMIT 1`,
	`INSERT INTO absensi_izin (id, id_siswa, id_card, id_izin_santri, tap_keluar, tap_masuk, jam_izin_from, jam_izin_until, status, tahun_ajaran, id_store)
	 SELECT 900000001,
	  (SELECT s.id_siswa FROM siswa s JOIN absensi_izin x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%LAKI%' GROUP BY s.id_siswa LIMIT 1),
	  '0002894119', 3448, NOW(), NULL, NOW(), NOW(), 'keluar', '2026-2027', 17
	 FROM absensi_izin LIMIT 1`,
	`INSERT INTO absensi_izin (id, id_siswa, id_card, id_izin_santri, tap_keluar, tap_masuk, jam_izin_from, jam_izin_until, status, tahun_ajaran, id_store)
	 SELECT 900000002,
	  (SELECT s.id_siswa FROM siswa s JOIN absensi_izin x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%PEREMPUAN%' GROUP BY s.id_siswa LIMIT 1),
	  '0002894119', 3448, NOW(), NOW(), NOW(), NOW(), 'masuk', '2026-2027', 17
	 FROM absensi_izin LIMIT 1`,
	`INSERT INTO absensi_izin (id, id_siswa, id_card, id_izin_santri, tap_keluar, tap_masuk, jam_izin_from, jam_izin_until, status, tahun_ajaran, id_store)
	 SELECT 900000003,
	  (SELECT s.id_siswa FROM siswa s JOIN absensi_izin x ON x.id_siswa = s.id_siswa WHERE UPPER(s.gender) LIKE '%LAKI%' GROUP BY s.id_siswa LIMIT 1 OFFSET 1),
	  '0002894119', 3448, NOW(), NULL, NOW(), NOW(), 'terlambat', '2026-2027', 17
	 FROM absensi_izin LIMIT 1`,
	`INSERT INTO activity_log (id, created_at, phone_number, user, id_store, event, result, reason, endpoint, ip_address, ip_source, is_wifi_pondok, platform, device_model, device_brand, os_version, device_id, app_version, app_build, user_agent, latitude, longitude, mock_location, nis, id_siswa)
	 SELECT 900000001, NOW(), '000000000000', '', 17, 'tap_makan', 'ditolak', 'kartu tidak terdaftar', 'api.php', '103.178.146.98', 'wifi', 1, 'android', 'Raspberry Pi', 'Raspberry Pi', 'Debian', 'mock-device-1', '1.0.15', '15', 'mock', '-6.2000', '106.8000', 0, s.nis, s.id_siswa
	 FROM siswa s WHERE UPPER(s.gender) LIKE '%LAKI%' ORDER BY s.id_siswa LIMIT 1`,
	`INSERT INTO activity_log (id, created_at, phone_number, user, id_store, event, result, reason, endpoint, ip_address, ip_source, is_wifi_pondok, platform, device_model, device_brand, os_version, device_id, app_version, app_build, user_agent, latitude, longitude, mock_location, nis, id_siswa)
	 SELECT 900000002, NOW(), '000000000000', '', 17, 'tap_makan', 'gagal', 'kartu tidak terdaftar', 'api.php', '103.178.146.98', 'wifi', 1, 'android', 'Raspberry Pi', 'Raspberry Pi', 'Debian', 'mock-device-2', '1.0.15', '15', 'mock', '-6.2000', '106.8000', 0, s.nis, s.id_siswa
	 FROM siswa s WHERE UPPER(s.gender) LIKE '%PEREMPUAN%' ORDER BY s.id_siswa LIMIT 1`,
}

func siapkanKiosk(t *testing.T) *Kiosk {
	t.Helper()
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Skip("lewat: " + alasan)
	}
	t.Setenv("API_GO_PHP_URL", "http://localhost/aplikasi/tap/")
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Skip("lewat: database lokal tidak terbuka: " + err.Error())
	}
	sisipMockKiosk(t, db)
	return &Kiosk{DB: db}
}

func sisipMockKiosk(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, stmt := range sqlBersihMock {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("bersihkan mock: %v", err)
		}
	}
	for _, stmt := range sqlIsiMock {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("sisip mock: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, stmt := range sqlBersihMock {
			_, _ = db.Exec(stmt)
		}
	})
	var jumlah int
	if err := db.QueryRow("SELECT COUNT(*) FROM absensi_makan WHERE id_absensi_makan BETWEEN 900000001 AND 900000009").Scan(&jumlah); err != nil {
		t.Fatalf("hitung mock: %v", err)
	}
	if jumlah == 0 {
		t.Skip("lewat: tidak ada baris acuan absensi_makan di database lokal")
	}
}

var skenarioGedung = []struct {
	nama   string
	fields map[string]string
}{
	{nama: "tanpa filter"},
	{nama: "gedung ikhwan", fields: map[string]string{"gedung": "ikhwan"}},
	{nama: "gedung akhwat", fields: map[string]string{"gedung": "akhwat"}},
	{nama: "gedung tidak dikenal", fields: map[string]string{"gedung": "entah"}},
	{nama: "ssid akhwat", fields: map[string]string{"ssid": "SyathibyNet"}},
	{nama: "ssid ikhwan", fields: map[string]string{"ssid": "Syathiby @ ikhwan"}},
	{nama: "ssid security", fields: map[string]string{"ssid": "Syathiby Security"}},
	{nama: "ssid tidak dikenal", fields: map[string]string{"ssid": "RumahSakit"}},
}

func TestKontrakStatusMakan(t *testing.T) {
	ks := siapkanKiosk(t)
	for _, tc := range skenarioGedung {
		t.Run(tc.nama, func(t *testing.T) {
			p := ujikontrak.Permintaan{
				Metode: http.MethodGet,
				Path:   "get_status_makan.php",
				Prefix: "/tap/",
				Fields: tc.fields,
			}
			_, php, err := ujikontrak.KirimPHP(p)
			if err != nil {
				t.Fatalf("PHP gagal: %v", err)
			}
			_, jawGo, err := ujikontrak.KirimGo(ks.StatusMakan, p)
			if err != nil {
				t.Fatalf("Go gagal: %v", err)
			}
			if err := ujikontrak.Samakan(tc.nama, string(php), string(jawGo)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestKontrakStatusIzin(t *testing.T) {
	ks := siapkanKiosk(t)
	for _, tc := range skenarioGedung {
		t.Run(tc.nama, func(t *testing.T) {
			p := ujikontrak.Permintaan{
				Metode: http.MethodGet,
				Path:   "get_status.php",
				Prefix: "/tap/",
				Fields: tc.fields,
			}
			_, php, err := ujikontrak.KirimPHP(p)
			if err != nil {
				t.Fatalf("PHP gagal: %v", err)
			}
			_, jawGo, err := ujikontrak.KirimGo(ks.StatusIzin, p)
			if err != nil {
				t.Fatalf("Go gagal: %v", err)
			}
			if err := ujikontrak.Samakan(tc.nama, string(php), string(jawGo)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

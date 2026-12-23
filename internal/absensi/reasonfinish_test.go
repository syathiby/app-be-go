package absensi

import (
	"database/sql"
	"net/http"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
	"github.com/syathiby/app-be-go/internal/waktu"
)

const (
	akunAlasanPHP = "089999990931"
	akunAlasanGo  = "089999990932"
)

func kirimAlasanPHP(t *testing.T, fields map[string]string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimPHP(ujikontrak.Permintaan{
		Metode: http.MethodPost,
		Path:   "attendance/reasonfinish.php",
		Fields: fields,
	})
	if err != nil {
		t.Fatalf("php: %v", err)
	}
	return string(data)
}

func kirimAlasanGo(t *testing.T, abs *Absensi, fields map[string]string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimGo(abs.ReasonFinish, ujikontrak.Permintaan{
		Metode: http.MethodPost,
		Path:   "attendance/reasonfinish.php",
		Fields: fields,
	})
	if err != nil {
		t.Fatalf("go: %v", err)
	}
	return string(data)
}

func TestKontrakReasonFinishDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji kontrak belum siap: %s", alasan)
	}
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	defer db.Close()

	if err := ujikontrak.BuatAkunUji(db, akunAlasanPHP); err != nil {
		t.Fatalf("akun uji php: %v", err)
	}
	if err := ujikontrak.BuatAkunUji(db, akunAlasanGo); err != nil {
		t.Fatalf("akun uji go: %v", err)
	}
	defer ujikontrak.BersihkanAkunUji(db, akunAlasanPHP)
	defer ujikontrak.BersihkanAkunUji(db, akunAlasanGo)

	_, _ = db.Exec(`UPDATE users SET token = 'null' WHERE phone_number IN (?, ?)`, akunAlasanPHP, akunAlasanGo)

	abs := &Absensi{DB: db}

	t.Run("sesi tidak valid", func(t *testing.T) {
		php := kirimAlasanPHP(t, map[string]string{"alasan": "Izin keluar"})
		jawGo := kirimAlasanGo(t, abs, map[string]string{"alasan": "Izin keluar"})
		bandingkanJawaban(t, "sesi tidak valid", php, jawGo)
	})

	t.Run("kunci tidak dikenal", func(t *testing.T) {
		php := kirimAlasanPHP(t, map[string]string{
			"key":    ujikontrak.MD5("089999999995"),
			"alasan": "Izin keluar",
		})
		jawGo := kirimAlasanGo(t, abs, map[string]string{
			"key":    ujikontrak.MD5("089999999995"),
			"alasan": "Izin keluar",
		})
		bandingkanJawaban(t, "kunci tidak dikenal", php, jawGo)
	})

	t.Run("alasan wajib diisi", func(t *testing.T) {
		php := kirimAlasanPHP(t, map[string]string{"key": ujikontrak.MD5(akunAlasanPHP)})
		jawGo := kirimAlasanGo(t, abs, map[string]string{"key": ujikontrak.MD5(akunAlasanGo)})
		bandingkanJawaban(t, "alasan wajib diisi", php, jawGo)
	})

	t.Run("alasan kosong", func(t *testing.T) {
		php := kirimAlasanPHP(t, map[string]string{
			"key":    ujikontrak.MD5(akunAlasanPHP),
			"alasan": "   ",
		})
		jawGo := kirimAlasanGo(t, abs, map[string]string{
			"key":    ujikontrak.MD5(akunAlasanGo),
			"alasan": "   ",
		})
		bandingkanJawaban(t, "alasan kosong", php, jawGo)
	})

	t.Run("data absen pulang tidak ditemukan", func(t *testing.T) {
		php := kirimAlasanPHP(t, map[string]string{
			"key":    ujikontrak.MD5(akunAlasanPHP),
			"alasan": "Izin keluar",
		})
		jawGo := kirimAlasanGo(t, abs, map[string]string{
			"key":    ujikontrak.MD5(akunAlasanGo),
			"alasan": "Izin keluar",
		})
		bandingkanJawaban(t, "data absen pulang tidak ditemukan", php, jawGo)
	})

	t.Run("berhasil", func(t *testing.T) {
		sisipLogoutAlasan(t, db, akunAlasanPHP)
		sisipLogoutAlasan(t, db, akunAlasanGo)

		php := kirimAlasanPHP(t, map[string]string{
			"key":    ujikontrak.MD5(akunAlasanPHP),
			"alasan": "Izin keluar",
		})
		jawGo := kirimAlasanGo(t, abs, map[string]string{
			"key":    ujikontrak.MD5(akunAlasanGo),
			"alasan": "Izin keluar",
		})
		bandingkanJawaban(t, "berhasil", php, jawGo)

		alasanPHP := bacaAlasanAbsensi(t, db, akunAlasanPHP)
		alasanGo := bacaAlasanAbsensi(t, db, akunAlasanGo)
		if alasanPHP != "Izin keluar" || alasanGo != "Izin keluar" {
			t.Errorf("alasan tersimpan berbeda\nphp: %q\ngo : %q", alasanPHP, alasanGo)
		}
	})
}

func sisipLogoutAlasan(t *testing.T, db *sql.DB, staf string) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, name_attendance, status, sesi, device)
		VALUES (?, ?, '11:30', 'logout', 'before the time', 'sesi-alasan-uji', 'uji-kontrak')`,
		staf, waktu.Sekarang().Format("2006-01-02"))
	if err != nil {
		t.Fatalf("sisip baris logout %s: %v", staf, err)
	}
}

func bacaAlasanAbsensi(t *testing.T, db *sql.DB, staf string) string {
	t.Helper()
	var alasan string
	err := db.QueryRow(`SELECT alasan FROM attendance WHERE staff = ? AND name_attendance = 'logout'
		ORDER BY id_attendance DESC LIMIT 1`, staf).Scan(&alasan)
	if err != nil {
		t.Fatalf("baca alasan %s: %v", staf, err)
	}
	return alasan
}

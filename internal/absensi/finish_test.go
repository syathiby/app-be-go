package absensi

import (
	"database/sql"
	"net/http"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

const (
	akunFinishPHP = "089999990921"
	akunFinishGo  = "089999990922"
)

func kirimFinishPHP(t *testing.T, fields map[string]string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimPHP(ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   "attendance/finish.php",
		Fields: fields,
	})
	if err != nil {
		t.Fatalf("php: %v", err)
	}
	return string(data)
}

func kirimFinishGo(t *testing.T, abs *Absensi, fields map[string]string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimGo(abs.Finish, ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   "attendance/finish.php",
		Fields: fields,
	})
	if err != nil {
		t.Fatalf("go: %v", err)
	}
	return string(data)
}

func potongJSON(isi string) string {
	idx := strings.Index(isi, "{")
	if idx < 0 {
		return isi
	}
	return isi[idx:]
}

func bandingkanJawaban(t *testing.T, nama, php, jawGo string) {
	t.Helper()
	bersih := potongJSON(php)
	if bersih != jawGo {
		t.Errorf("%s: jawaban tidak sama byte per byte\nphp: %s\ngo : %s", nama, bersih, jawGo)
	}
	if err := ujikontrak.Samakan(nama, bersih, jawGo); err != nil {
		t.Error(err)
	}
}

func TestKontrakFinishDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji kontrak belum siap: %s", alasan)
	}
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	defer db.Close()

	if err := ujikontrak.BuatAkunUji(db, akunFinishPHP); err != nil {
		t.Fatalf("akun uji php: %v", err)
	}
	if err := ujikontrak.BuatAkunUji(db, akunFinishGo); err != nil {
		t.Fatalf("akun uji go: %v", err)
	}
	defer ujikontrak.BersihkanAkunUji(db, akunFinishPHP)
	defer ujikontrak.BersihkanAkunUji(db, akunFinishGo)

	_, _ = db.Exec(`UPDATE users SET token = 'null' WHERE phone_number IN (?, ?)`, akunFinishPHP, akunFinishGo)

	abs := &Absensi{DB: db}

	t.Run("kunci tidak dikenal", func(t *testing.T) {
		fields := map[string]string{
			"key":          ujikontrak.MD5("089999999997"),
			"phone_number": "089999999997",
		}
		php := kirimFinishPHP(t, fields)
		jawGo := kirimFinishGo(t, abs, fields)
		bandingkanJawaban(t, "kunci tidak dikenal", php, jawGo)
	})

	t.Run("param wajib tidak ada", func(t *testing.T) {
		php := kirimFinishPHP(t, map[string]string{})
		jawGo := kirimFinishGo(t, abs, map[string]string{})
		bandingkanJawaban(t, "param wajib tidak ada", php, jawGo)
	})

	t.Run("telepon tidak dikenal", func(t *testing.T) {
		fields := map[string]string{
			"key":          ujikontrak.MD5(akunFinishPHP),
			"phone_number": "089999999996",
		}
		php := kirimFinishPHP(t, fields)
		jawGo := kirimFinishGo(t, abs, map[string]string{
			"key":          ujikontrak.MD5(akunFinishGo),
			"phone_number": "089999999996",
		})
		bandingkanJawaban(t, "telepon tidak dikenal", php, jawGo)
	})

	t.Run("alur berhasil", func(t *testing.T) {
		php := kirimFinishPHP(t, map[string]string{
			"key":          ujikontrak.MD5(akunFinishPHP),
			"phone_number": akunFinishPHP,
		})
		jawGo := kirimFinishGo(t, abs, map[string]string{
			"key":          ujikontrak.MD5(akunFinishGo),
			"phone_number": akunFinishGo,
		})
		bandingkanJawaban(t, "alur berhasil", php, jawGo)
	})

	t.Run("sesi sudah tertutup", func(t *testing.T) {
		php := kirimFinishPHP(t, map[string]string{
			"key":          ujikontrak.MD5(akunFinishPHP),
			"phone_number": akunFinishPHP,
		})
		jawGo := kirimFinishGo(t, abs, map[string]string{
			"key":          ujikontrak.MD5(akunFinishGo),
			"phone_number": akunFinishGo,
		})
		bandingkanJawaban(t, "sesi sudah tertutup", php, jawGo)
	})

	t.Run("baris database sama", func(t *testing.T) {
		barisPHP := bacaLogoutAbsensi(t, db, akunFinishPHP)
		barisGo := bacaLogoutAbsensi(t, db, akunFinishGo)
		if barisPHP != barisGo {
			t.Errorf("baris absensi keluar berbeda\nphp: %s\ngo : %s", barisPHP, barisGo)
		}
	})
}

func bacaLogoutAbsensi(t *testing.T, db *sql.DB, staf string) string {
	t.Helper()
	var tanggal, jam, namaAbsen, status, latitude, longitude, perangkat, pengguna string
	err := db.QueryRow(`SELECT date, hour, name_attendance, status, latitude, longitude, device, user
		FROM attendance WHERE staff = ? AND name_attendance = 'logout'
		ORDER BY id_attendance DESC LIMIT 1`, staf).
		Scan(&tanggal, &jam, &namaAbsen, &status, &latitude, &longitude, &perangkat, &pengguna)
	if err != nil {
		t.Fatalf("baca baris absensi keluar %s: %v", staf, err)
	}
	if status != "ontime" && status != "before the time" {
		t.Errorf("status absensi keluar %s: dapat %q", staf, status)
	}
	if len(jam) != 5 || jam[2] != ':' {
		t.Errorf("jam absensi keluar %s: dapat %q", staf, jam)
	}
	return strings.Join([]string{tanggal, namaAbsen, latitude, longitude, perangkat, pengguna}, "|")
}

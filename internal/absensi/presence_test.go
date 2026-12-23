package absensi

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

func absenPresenceFields(telepon, lat, lon, mock, tipe string) map[string]string {
	return map[string]string{
		"key":       ujikontrak.MD5(telepon),
		"latitude":  lat,
		"longitude": lon,
		"mock":      mock,
		"type":      tipe,
	}
}

func presenceKePHP(t *testing.T, telepon, lat, lon, mock, tipe string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimPHP(ujikontrak.Permintaan{
		Metode: "POST",
		Path:   "attendance/presence.php",
		Fields: absenPresenceFields(telepon, lat, lon, mock, tipe),
	})
	if err != nil {
		t.Fatalf("php: %v", err)
	}
	return string(data)
}

func presenceKeGo(t *testing.T, abs *Absensi, telepon, lat, lon, mock, tipe string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimGo(abs.Presence, ujikontrak.Permintaan{
		Metode: "POST",
		Path:   "attendance/presence.php",
		Fields: absenPresenceFields(telepon, lat, lon, mock, tipe),
	})
	if err != nil {
		t.Fatalf("go: %v", err)
	}
	return string(data)
}

func TestKontrakPresenceDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji tidak siap: %s", alasan)
	}
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	defer db.Close()

	akunPHP := "089999990911"
	akunGo := "089999990912"
	if err := ujikontrak.BuatAkunUji(db, akunPHP); err != nil {
		t.Fatalf("akun uji php: %v", err)
	}
	if err := ujikontrak.BuatAkunUji(db, akunGo); err != nil {
		t.Fatalf("akun uji go: %v", err)
	}
	defer ujikontrak.BersihkanAkunUji(db, akunPHP)
	defer ujikontrak.BersihkanAkunUji(db, akunGo)

	abs := &Absensi{DB: db}

	t.Run("kunci tidak dikenal", func(t *testing.T) {
		php := presenceKePHP(t, "089999999998", "-6.395146713873731", "106.96224919301048", "false", "3")
		goJaw := presenceKeGo(t, abs, "089999999998", "-6.395146713873731", "106.96224919301048", "false", "3")
		if err := ujikontrak.Samakan("kunci tidak dikenal", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("lokasi palsu", func(t *testing.T) {
		php := presenceKePHP(t, akunPHP, "-6.395", "106.962", "true", "3")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.395", "106.962", "true", "3")
		if err := ujikontrak.Samakan("lokasi palsu", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("mock tidak dikirim", func(t *testing.T) {
		php := presenceKePHP(t, akunPHP, "-6.395146713873731", "106.96224919301048", "", "3")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.395146713873731", "106.96224919301048", "", "3")
		if err := ujikontrak.Samakan("mock tidak dikirim", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("jauh dari gedung", func(t *testing.T) {
		php := presenceKePHP(t, akunPHP, "-6.9", "107.5", "false", "3")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.9", "107.5", "false", "3")
		if err := ujikontrak.Samakan("jauh dari gedung", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("tipe gedung tidak dikenal", func(t *testing.T) {
		php := presenceKePHP(t, akunPHP, "-6.395146713873731", "106.96224919301048", "false", "999")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.395146713873731", "106.96224919301048", "false", "999")
		if err := ujikontrak.Samakan("tipe gedung tidak dikenal", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("berhasil", func(t *testing.T) {
		php := presenceKePHP(t, akunPHP, "-6.395146713873731", "106.96224919301048", "false", "3")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.395146713873731", "106.96224919301048", "false", "3")
		if err := ujikontrak.Samakan("berhasil", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("absen kedua ditolak", func(t *testing.T) {
		php := presenceKePHP(t, akunPHP, "-6.395146713873731", "106.96224919301048", "false", "3")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.395146713873731", "106.96224919301048", "false", "3")
		if err := ujikontrak.Samakan("absen kedua ditolak", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("sudah absen masuk dan keluar", func(t *testing.T) {
		today := time.Now().Format("2006-01-02")
		for _, telepon := range []string{akunPHP, akunGo} {
			_, _ = db.Exec(`INSERT INTO attendance (staff, date, hour, name_attendance, sesi)
				VALUES (?, ?, '12:00', 'logout', 'sesi-uji-keluar')`, telepon, today)
		}
		php := presenceKePHP(t, akunPHP, "-6.395146713873731", "106.96224919301048", "false", "3")
		goJaw := presenceKeGo(t, abs, akunGo, "-6.395146713873731", "106.96224919301048", "false", "3")
		if err := ujikontrak.Samakan("sudah absen masuk dan keluar", php, goJaw); err != nil {
			t.Error(err)
		}
	})

	t.Run("baris database sama", func(t *testing.T) {
		barisPHP := bacaBarisAbsensi(t, db, akunPHP)
		barisGo := bacaBarisAbsensi(t, db, akunGo)
		if barisPHP != barisGo {
			t.Errorf("baris absensi berbeda\nphp: %s\ngo : %s", barisPHP, barisGo)
		}
		var perangkat, sesi sql.NullString
		err := db.QueryRow(`SELECT device, sesi FROM attendance WHERE staff = ? AND name_attendance = 'login'
			ORDER BY id_attendance DESC LIMIT 1`, akunGo).Scan(&perangkat, &sesi)
		if err != nil {
			t.Fatalf("baca device dan sesi: %v", err)
		}
		if len(perangkat.String) != 32 {
			t.Errorf("device harus 32 hex, dapat %q", perangkat.String)
		}
		if strings.TrimSpace(sesi.String) == "" {
			t.Error("sesi kosong")
		}
	})
}

func bacaBarisAbsensi(t *testing.T, db *sql.DB, staff string) string {
	t.Helper()
	var tanggal, jam, namaAbsen, status, folder, log, pegawai, tipe, img sql.NullString
	var jarak sql.NullInt64
	err := db.QueryRow(`SELECT date, hour, name_attendance, status, folder, distance, log, pegawai, type, img
		FROM attendance WHERE staff = ? AND name_attendance = 'login' ORDER BY id_attendance DESC LIMIT 1`, staff).
		Scan(&tanggal, &jam, &namaAbsen, &status, &folder, &jarak, &log, &pegawai, &tipe, &img)
	if err != nil {
		if err == sql.ErrNoRows {
			return ""
		}
		t.Fatalf("baca baris absensi: %v", err)
	}
	bagian := []string{
		tanggal.String, jam.String, namaAbsen.String, status.String, folder.String,
		strconv.FormatInt(jarak.Int64, 10), log.String, pegawai.String, tipe.String, img.String,
	}
	return strings.Join(bagian, "|")
}

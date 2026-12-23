package absensi

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/syathiby/app-be-go/internal/waktu"
)

func kirimPulangPHP(t *testing.T, urlDasar, telepon, lat, lon, lokasi string) string {
	t.Helper()
	badan, _ := json.Marshal(map[string]any{
		"key":       md5Hex(telepon),
		"latitude":  lat,
		"longitude": lon,
		"device":    "uji-kontrak",
		"lokasi":    lokasi,
	})
	res, err := http.Post(urlDasar+"profile/logout.php", "application/json", bytes.NewReader(badan))
	if err != nil {
		t.Fatalf("php: %v", err)
	}
	defer res.Body.Close()
	data := make([]byte, 0)
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		data = append(data, buf[:n]...)
		if err != nil {
			break
		}
	}
	return string(data)
}

func kirimPulangGo(t *testing.T, srv *httptest.Server, telepon, lat, lon, lokasi string) string {
	t.Helper()
	badan, _ := json.Marshal(map[string]any{
		"key":       md5Hex(telepon),
		"latitude":  lat,
		"longitude": lon,
		"device":    "uji-kontrak",
		"lokasi":    lokasi,
	})
	res, err := http.Post(srv.URL+"/geten/profile/logout.php", "application/json", bytes.NewReader(badan))
	if err != nil {
		t.Fatalf("go: %v", err)
	}
	defer res.Body.Close()
	data := make([]byte, 0)
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		data = append(data, buf[:n]...)
		if err != nil {
			break
		}
	}
	return string(data)
}

func sisipSesiLogin(t *testing.T, db *sql.DB, telepon string) {
	t.Helper()
	now := waktu.Sekarang()
	_, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, name_attendance, status, sesi, device)
		VALUES (?, ?, ?, 'login', 'ontime', ?, 'uji-kontrak')`,
		telepon, now.Format("2006-01-02"), now.Format("15:04"), "sesi"+telepon)
	if err != nil {
		t.Fatalf("sisip sesi login: %v", err)
	}
}

func sisipSesiLoginBasi(t *testing.T, db *sql.DB, telepon string) {
	t.Helper()
	lama := waktu.Sekarang().AddDate(0, 0, -2)
	_, err := db.Exec(`INSERT INTO attendance
		(staff, date, hour, name_attendance, status, sesi, device)
		VALUES (?, ?, '08:00', 'login', 'ontime', ?, 'uji-kontrak')`,
		telepon, lama.Format("2006-01-02"), "sesi-basi-"+telepon)
	if err != nil {
		t.Fatalf("sisip sesi login basi: %v", err)
	}
}

func TestKontrakPulangDenganPHP(t *testing.T) {
	db := bukaDBLokal(t)
	defer db.Close()

	buatAkunUji(t, db, akunPHP)
	buatAkunUji(t, db, akunGo)
	defer bersihkanAkunUji(t, db, akunPHP)
	defer bersihkanAkunUji(t, db, akunGo)

	abs := &Absensi{DB: db, DaftarWifiIP: daftarWifiLokal(t)}
	srv := httptest.NewServer(http.HandlerFunc(abs.Pulang))
	defer srv.Close()

	urlPHP := hostPHPLokal()

	t.Run("tanpa sesi login", func(t *testing.T) {
		php := kirimPulangPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "3")
		jawGo := kirimPulangGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "3")
		samakan(t, "tanpa sesi login", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("lokasi kantor tidak dikenal", func(t *testing.T) {
		sisipSesiLogin(t, db, akunPHP)
		sisipSesiLogin(t, db, akunGo)
		php := kirimPulangPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "9999")
		jawGo := kirimPulangGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "9999")
		samakan(t, "lokasi kantor tidak dikenal", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("terlalu jauh", func(t *testing.T) {
		php := kirimPulangPHP(t, urlPHP, akunPHP, "-6.9", "107.5", "3")
		jawGo := kirimPulangGo(t, srv, akunGo, "-6.9", "107.5", "3")
		samakan(t, "terlalu jauh", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("berhasil", func(t *testing.T) {
		php := kirimPulangPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "3")
		jawGo := kirimPulangGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "3")
		samakan(t, "berhasil", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("sesi login basi menawarkan pulang susulan", func(t *testing.T) {
		for _, telepon := range []string{akunPHP, akunGo} {
			_, _ = db.Exec(`DELETE FROM attendance WHERE staff = ?`, telepon)
			sisipSesiLoginBasi(t, db, telepon)
		}
		php := kirimPulangPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "3")
		jawGo := kirimPulangGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "3")
		samakan(t, "sesi login basi menawarkan pulang susulan", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("absen pulang kedua ditolak", func(t *testing.T) {
		php := kirimPulangPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "3")
		jawGo := kirimPulangGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "3")
		samakan(t, "absen pulang kedua ditolak", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})
}

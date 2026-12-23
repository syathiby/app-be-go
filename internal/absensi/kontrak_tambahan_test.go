package absensi

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func kirimPHPForm(t *testing.T, urlDasar, telepon string, isi url.Values) string {
	t.Helper()
	res, err := http.PostForm(urlDasar+"attendance/presencenormal.php", isi)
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

func kirimGoForm(t *testing.T, srv *httptest.Server, isi url.Values) string {
	t.Helper()
	res, err := http.PostForm(srv.URL+"/geten/attendance/presencenormal.php", isi)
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

func TestKontrakMasukanAneh(t *testing.T) {
	db := bukaDBLokal(t)
	defer db.Close()

	buatAkunUji(t, db, akunPHP)
	buatAkunUji(t, db, akunGo)
	defer bersihkanAkunUji(t, db, akunPHP)
	defer bersihkanAkunUji(t, db, akunGo)

	abs := &Absensi{DB: db, DaftarWifiIP: daftarWifiLokal(t)}
	srv := httptest.NewServer(http.HandlerFunc(abs.PresenNormal))
	defer srv.Close()

	urlPHP := hostPHPLokal()

	t.Run("mock tidak dikirim", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "false", "3")
		jawGo := kirimGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "false", "3")
		samakan(t, "mock tidak dikirim", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("body urlencoded", func(t *testing.T) {
		isiPHP := url.Values{}
		isiPHP.Set("key", md5Hex(akunPHP))
		isiPHP.Set("latitude", "-6.9")
		isiPHP.Set("longitude", "107.5")
		isiPHP.Set("mock", "false")
		isiPHP.Set("type", "3")
		php := kirimPHPForm(t, urlPHP, akunPHP, isiPHP)

		isiGo := url.Values{}
		isiGo.Set("key", md5Hex(akunGo))
		isiGo.Set("latitude", "-6.9")
		isiGo.Set("longitude", "107.5")
		isiGo.Set("mock", "false")
		isiGo.Set("type", "3")
		jawGo := kirimGoForm(t, srv, isiGo)
		samakan(t, "body urlencoded", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("koordinat bukan angka", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, akunPHP, "NaN", "NaN", "false", "3")
		jawGo := kirimGo(t, srv, akunGo, "NaN", "NaN", "false", "3")
		samakan(t, "koordinat bukan angka", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("key kosong", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, "", "-6.395146713873731", "106.96224919301048", "false", "3")
		jawGo := kirimGo(t, srv, "", "-6.395146713873731", "106.96224919301048", "false", "3")
		samakan(t, "key kosong", php, jawGo)
	})
}

func TestLogAktivitasTerTulis(t *testing.T) {
	db := bukaDBLokal(t)
	defer db.Close()

	buatAkunUji(t, db, akunGo)
	defer bersihkanAkunUji(t, db, akunGo)

	abs := &Absensi{DB: db, DaftarWifiIP: daftarWifiLokal(t)}
	srv := httptest.NewServer(http.HandlerFunc(abs.PresenNormal))
	defer srv.Close()

	_, _ = db.Exec("DELETE FROM activity_log WHERE phone_number = ?", akunGo)

	kirimGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "false", "3")

	var hasil, alasan, endpoint, ip, lat string
	err := db.QueryRow(`SELECT result, reason, endpoint, ip_address, latitude FROM activity_log
		WHERE phone_number = ? ORDER BY id DESC LIMIT 1`, akunGo).
		Scan(&hasil, &alasan, &endpoint, &ip, &lat)
	if err != nil {
		t.Fatalf("tidak ada baris activity_log: %v", err)
	}
	if hasil != "sukses" {
		t.Fatalf("result: dapat %q, harus sukses", hasil)
	}
	if endpoint != "presencenormal.php" {
		t.Fatalf("endpoint: dapat %q", endpoint)
	}
	if strings.Contains(ip, ":") {
		t.Fatalf("ip_address masih ada port: %q", ip)
	}
	if lat != "-6.395146713873731" {
		t.Fatalf("latitude: dapat %q", lat)
	}
}

func TestLogAktivitasUntukJawabanDitolak(t *testing.T) {
	db := bukaDBLokal(t)
	defer db.Close()

	buatAkunUji(t, db, akunGo)
	defer bersihkanAkunUji(t, db, akunGo)

	abs := &Absensi{DB: db, DaftarWifiIP: daftarWifiLokal(t)}
	srv := httptest.NewServer(http.HandlerFunc(abs.PresenNormal))
	defer srv.Close()

	_, _ = db.Exec("DELETE FROM activity_log WHERE phone_number = ?", akunGo)

	kirimGo(t, srv, akunGo, "-6.9", "107.5", "false", "3")

	var hasil, alasan string
	err := db.QueryRow(`SELECT result, reason FROM activity_log
		WHERE phone_number = ? ORDER BY id DESC LIMIT 1`, akunGo).Scan(&hasil, &alasan)
	if err != nil {
		t.Fatalf("tidak ada baris activity_log: %v", err)
	}
	if hasil != "ditolak" {
		t.Fatalf("result: dapat %q, harus ditolak", hasil)
	}
	if !strings.Contains(alasan, "terlalu jauh") {
		t.Fatalf("reason: dapat %q", alasan)
	}
}

func bersihkanLogAktivitas(t *testing.T, db *sql.DB, telepon string) {
	t.Helper()
	_, _ = db.Exec("DELETE FROM activity_log WHERE phone_number = ?", telepon)
}

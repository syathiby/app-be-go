package absensi

import (
	"bytes"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/syathiby/app-be-go/internal/config"
)

const (
	akunPHP  = "089999990901"
	akunGo   = "089999990902"
	sandiUji = "UjiAbsensi2026"
)

func envLokal() map[string]string {
	isi := map[string]string{}
	path := filepath.Join("..", "..", "..", "aplikasi", ".env")
	f, err := os.Open(path)
	if err != nil {
		return isi
	}
	defer f.Close()
	data, _ := io.ReadAll(f)
	for _, baris := range strings.Split(string(data), "\n") {
		baris = strings.TrimSpace(baris)
		if baris == "" || strings.HasPrefix(baris, "#") {
			continue
		}
		pos := strings.Index(baris, "=")
		if pos < 0 {
			continue
		}
		isi[strings.TrimSpace(baris[:pos])] = strings.Trim(strings.TrimSpace(baris[pos+1:]), "\"'")
	}
	return isi
}

func hostPHPLokal() string {
	if v := strings.TrimSpace(os.Getenv("API_GO_PHP_URL")); v != "" {
		return v
	}
	return "http://192.168.50.100/aplikasi/geten/"
}

func daftarWifiLokal(t *testing.T) string {
	t.Helper()
	cfg, err := config.Load(filepath.Join("..", "..", "..", "aplikasi", ".env"))
	if err != nil {
		t.Fatalf("baca .env: %v", err)
	}
	return cfg.WifiAllowedIP
}

func lewatiJikaLingkungLokal(t *testing.T) {
	t.Helper()
	env := envLokal()
	host := strings.TrimSpace(env["DB_HOST"])
	if host != "" && host != "localhost" && host != "127.0.0.1" && host != "::1" {
		t.Skipf("database uji bukan lokal (DB_HOST=%s), dilewati", host)
	}
	res, err := http.Get(hostPHPLokal() + "settings/wificonfig.php")
	if err != nil {
		t.Skipf("PHP lokal tidak terjangkau: %v", err)
	}
	defer res.Body.Close()
}

func bukaDBLokal(t *testing.T) *sql.DB {
	t.Helper()
	lewatiJikaLingkungLokal(t)
	env := envLokal()
	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?parseTime=true&loc=Asia%%2FJakarta&charset=utf8mb4&sql_mode=''",
		env["DB_USER"], env["DB_PASS"], env["DB_HOST"], env["DB_NAME"])
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	return db
}

func buatAkunUji(t *testing.T, db *sql.DB, telepon string) {
	t.Helper()
	_, _ = db.Exec("DELETE FROM attendance WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM laporan_kinerja WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM users WHERE phone_number = ?", telepon)

	var kolom []string
	var namaTemplate string
	rows, err := db.Query(`SELECT * FROM users WHERE level = 'staff' AND blokir = 'N' AND tanpa_absen = 0 AND id_jenis_absensi > 0 LIMIT 1`)
	if err != nil {
		t.Fatalf("template: %v", err)
	}
	defer rows.Close()
	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		t.Fatalf("tipe kolom: %v", err)
	}
	for _, tc := range tipeKolom {
		kolom = append(kolom, tc.Name())
	}
	ruang := make([]any, len(tipeKolom))
	for i := range ruang {
		ruang[i] = new(sql.RawBytes)
	}
	if !rows.Next() {
		t.Fatal("tidak ada akun template")
	}
	if err := rows.Scan(ruang...); err != nil {
		t.Fatalf("scan template: %v", err)
	}
	for i, nama := range kolom {
		if nama == "phone_number" {
			if v, ok := ruang[i].(*sql.RawBytes); ok && v != nil {
				namaTemplate = string(*v)
			}
		}
	}
	if namaTemplate == "" {
		t.Fatal("nama template kosong")
	}

	tuka := map[string]bool{"phone_number": true, "full_name": true, "email": true, "password": true,
		"id_session": true, "id_jenis_absensi": true, "tanpa_absen": true, "img": true, "date": true, "date_update": true}

	for i, nama := range kolom {
		if !tuka[nama] {
			if v, ok := ruang[i].(*sql.RawBytes); ok && v != nil {
				ruang[i] = []byte(string(*v))
			}
			continue
		}
		switch nama {
		case "phone_number":
			ruang[i] = []byte(telepon)
		case "full_name":
			ruang[i] = []byte("Uji Kontrak Go")
		case "email":
			ruang[i] = []byte("uji.kontrak@example.test")
		case "password":
			ruang[i] = []byte(md5Hex(sandiUji))
		case "id_session":
			ruang[i] = []byte(md5Hex(telepon))
		case "id_jenis_absensi":
			ruang[i] = 4
		case "tanpa_absen":
			ruang[i] = 0
		case "img":
			ruang[i] = []byte("")
		case "date":
			ruang[i] = time.Now().Format("2006-01-02")
		case "date_update":
			ruang[i] = time.Now().Format("2006-01-02 15:04:05")
		}
	}

	tanda := make([]string, len(kolom))
	for i, nama := range kolom {
		tanda[i] = "`" + nama + "`"
	}
	placeholder := make([]string, len(kolom))
	for i := range kolom {
		placeholder[i] = "?"
	}
	perintah := fmt.Sprintf("INSERT INTO users (%s) VALUES (%s)", strings.Join(tanda, ","), strings.Join(placeholder, ","))
	if _, err := db.Exec(perintah, ruang...); err != nil {
		t.Fatalf("buat akun %s: %v", telepon, err)
	}

	salinPegawai(t, db, namaTemplate, telepon)
}

func salinPegawai(t *testing.T, db *sql.DB, namaAsal, namaBaru string) {
	t.Helper()
	rows, err := db.Query("SELECT * FROM employees WHERE name = ? LIMIT 1", namaAsal)
	if err != nil {
		t.Fatalf("pegawai template: %v", err)
	}
	defer rows.Close()
	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		t.Fatalf("tipe kolom pegawai: %v", err)
	}
	var kolom []string
	for _, tc := range tipeKolom {
		kolom = append(kolom, tc.Name())
	}
	ruang := make([]any, len(tipeKolom))
	for i := range ruang {
		ruang[i] = new(sql.RawBytes)
	}
	if !rows.Next() {
		return
	}
	if err := rows.Scan(ruang...); err != nil {
		t.Fatalf("scan pegawai: %v", err)
	}
	for i, nama := range kolom {
		if nama == "name" {
			ruang[i] = []byte(namaBaru)
			continue
		}
		if nama == "id" {
			ruang[i] = nil
			continue
		}
		if v, ok := ruang[i].(*sql.RawBytes); ok && v != nil {
			ruang[i] = []byte(string(*v))
		}
	}
	tanda := make([]string, len(kolom))
	for i, nama := range kolom {
		tanda[i] = "`" + nama + "`"
	}
	placeholder := make([]string, len(kolom))
	for i := range kolom {
		placeholder[i] = "?"
	}
	perintah := fmt.Sprintf("INSERT INTO employees (%s) VALUES (%s)", strings.Join(tanda, ","), strings.Join(placeholder, ","))
	if _, err := db.Exec(perintah, ruang...); err != nil {
		t.Fatalf("salin pegawai %s: %v", namaBaru, err)
	}
}

func md5Hex(v string) string {
	sum := md5.Sum([]byte(v))
	return hex.EncodeToString(sum[:])
}

func bersihkanAkunUji(t *testing.T, db *sql.DB, telepon string) {
	t.Helper()
	_, _ = db.Exec("DELETE FROM attendance WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM laporan_kinerja WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM activity_log WHERE phone_number = ?", telepon)
	_, _ = db.Exec("DELETE FROM employees WHERE name = ?", telepon)
	_, _ = db.Exec("DELETE FROM users WHERE phone_number = ?", telepon)
}

func kirimPHP(t *testing.T, urlDasar, telepon, lat, lon, mock, tipe string) string {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("key", md5Hex(telepon))
	_ = writer.WriteField("latitude", lat)
	_ = writer.WriteField("longitude", lon)
	_ = writer.WriteField("mock", mock)
	_ = writer.WriteField("type", tipe)
	writer.Close()

	res, err := http.Post(urlDasar+"attendance/presencenormal.php", writer.FormDataContentType(), body)
	if err != nil {
		t.Fatalf("php: %v", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("php baca: %v", err)
	}
	return string(data)
}

func kirimGo(t *testing.T, srv *httptest.Server, telepon, lat, lon, mock, tipe string) string {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("key", md5Hex(telepon))
	_ = writer.WriteField("latitude", lat)
	_ = writer.WriteField("longitude", lon)
	_ = writer.WriteField("mock", mock)
	_ = writer.WriteField("type", tipe)
	writer.Close()

	res, err := http.Post(srv.URL+"/geten/attendance/presencenormal.php", writer.FormDataContentType(), body)
	if err != nil {
		t.Fatalf("go: %v", err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("go baca: %v", err)
	}
	return string(data)
}

func bacaJSON(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("baca: %v", err)
	}
	var isi map[string]any
	if err := json.Unmarshal(data, &isi); err != nil {
		t.Fatalf("json %s: %v", string(data), err)
	}
	return isi
}

func samakan(t *testing.T, nama, php, jawGo string, abaikan ...string) {
	t.Helper()
	if php == jawGo {
		return
	}
	mapPHP := parseJSON(t, php)
	mapGo := parseJSON(t, jawGo)
	for kunci, nilaiPHP := range mapPHP {
		if contains(abaikan, kunci) {
			continue
		}
		nilaiGo, ada := mapGo[kunci]
		if !ada {
			t.Errorf("%s: kunci %q tidak ada di jawaban Go", nama, kunci)
			continue
		}
		if fmt.Sprintf("%v", nilaiPHP) != fmt.Sprintf("%v", nilaiGo) {
			t.Errorf("%s: kunci %q php=%v go=%v", nama, kunci, nilaiPHP, nilaiGo)
		}
	}
	for kunci := range mapGo {
		if _, ada := mapPHP[kunci]; !ada && !contains(abaikan, kunci) {
			t.Errorf("%s: kunci %q hanya ada di jawaban Go", nama, kunci)
		}
	}
	t.Errorf("%s: jawaban tidak sama persis\nphp: %s\ngo : %s", nama, php, jawGo)
}

func parseJSON(t *testing.T, isi string) map[string]any {
	t.Helper()
	var hasil map[string]any
	if err := json.Unmarshal([]byte(isi), &hasil); err != nil {
		t.Fatalf("json %s: %v", isi, err)
	}
	return hasil
}

func contains(daftar []string, kunci string) bool {
	for _, item := range daftar {
		if item == kunci {
			return true
		}
	}
	return false
}

func TestKontrakDenganPHP(t *testing.T) {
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

	t.Run("kunci tidak dikenal", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, "089999999999", "0", "0", "false", "3")
		jawGo := kirimGo(t, srv, "089999999999", "0", "0", "false", "3")
		samakan(t, "kunci tidak dikenal", php, jawGo)
	})

	t.Run("lokasi palsu", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, akunPHP, "-6.395", "106.962", "true", "3")
		jawGo := kirimGo(t, srv, akunGo, "-6.395", "106.962", "true", "3")
		samakan(t, "lokasi palsu", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("jauh dari gedung", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, akunPHP, "-6.9", "107.5", "false", "3")
		jawGo := kirimGo(t, srv, akunGo, "-6.9", "107.5", "false", "3")
		samakan(t, "jauh dari gedung", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})

	t.Run("berhasil", func(t *testing.T) {
		php := kirimPHP(t, urlPHP, akunPHP, "-6.395146713873731", "106.96224919301048", "false", "3")
		jawGo := kirimGo(t, srv, akunGo, "-6.395146713873731", "106.96224919301048", "false", "3")
		samakan(t, "berhasil", samakanStaff(php, akunPHP), samakanStaff(jawGo, akunGo))
	})
}

func samakanStaff(jawaban, telepon string) string {
	return strings.ReplaceAll(jawaban, telepon, "089999990000")
}

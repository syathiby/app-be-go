package ujikontrak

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
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

type IsiFile struct {
	Nama string
	Data []byte
	Tipe string
}

type Permintaan struct {
	Metode string
	Path   string
	Prefix string
	Fields map[string]string
	Files  map[string]IsiFile
}

// Prefix awalan path untuk request ke server uji (bawaan "/geten/").
func (p Permintaan) prefix() string {
	if p.Prefix == "" {
		return "/geten/"
	}
	return p.Prefix
}

func Env() map[string]string {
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

func HostPHP() string {
	if v := strings.TrimSpace(os.Getenv("API_GO_PHP_URL")); v != "" {
		return v
	}
	return "http://localhost/aplikasi/geten/"
}

func AlasanLewati() string {
	env := Env()
	host := strings.TrimSpace(env["DB_HOST"])
	if host != "" && host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return "database uji bukan lokal (DB_HOST=" + host + ")"
	}
	res, err := http.Get(HostPHP() + "settings/wificonfig.php")
	if err != nil {
		return "PHP lokal tidak terjangkau: " + err.Error()
	}
	defer res.Body.Close()
	return ""
}

func DaftarWifiIP() (string, error) {
	env := Env()
	if v := strings.TrimSpace(env["WIFI_ALLOWED_IP"]); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("WIFI_ALLOWED_IP tidak ada di .env lokal")
}

func BukaDB() (*sql.DB, error) {
	env := Env()
	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?parseTime=true&loc=Asia%%2FJakarta&charset=utf8mb4&sql_mode=''",
		env["DB_USER"], env["DB_PASS"], env["DB_HOST"], env["DB_NAME"])
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func MD5(v string) string {
	sum := md5.Sum([]byte(v))
	return hex.EncodeToString(sum[:])
}

func BuatAkunUji(db *sql.DB, telepon string) error {
	_, _ = db.Exec("DELETE FROM attendance WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM laporan_kinerja WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM users WHERE phone_number = ?", telepon)

	var kolom []string
	var namaTemplate string
	rows, err := db.Query(`SELECT * FROM users WHERE level = 'staff' AND blokir = 'N' AND tanpa_absen = 0 AND id_jenis_absensi > 0 LIMIT 1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	for _, tc := range tipeKolom {
		kolom = append(kolom, tc.Name())
	}
	ruang := make([]any, len(tipeKolom))
	for i := range ruang {
		ruang[i] = new(sql.RawBytes)
	}
	if !rows.Next() {
		return fmt.Errorf("tidak ada akun template")
	}
	if err := rows.Scan(ruang...); err != nil {
		return err
	}
	for i, nama := range kolom {
		if nama == "phone_number" {
			if v, ok := ruang[i].(*sql.RawBytes); ok && v != nil {
				namaTemplate = string(*v)
			}
		}
	}
	if namaTemplate == "" {
		return fmt.Errorf("nama template kosong")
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
			ruang[i] = []byte(MD5("UjiAbsensi2026"))
		case "id_session":
			ruang[i] = []byte(MD5(telepon))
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
	for i := range placeholder {
		placeholder[i] = "?"
	}
	perintah := fmt.Sprintf("INSERT INTO users (%s) VALUES (%s)", strings.Join(tanda, ","), strings.Join(placeholder, ","))
	if _, err := db.Exec(perintah, ruang...); err != nil {
		return fmt.Errorf("buat akun %s: %w", telepon, err)
	}

	return salinPegawai(db, namaTemplate, telepon)
}

func salinPegawai(db *sql.DB, namaAsal, namaBaru string) error {
	rows, err := db.Query("SELECT * FROM employees WHERE name = ? LIMIT 1", namaAsal)
	if err != nil {
		return err
	}
	defer rows.Close()
	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	var kolom []string
	for _, tc := range tipeKolom {
		kolom = append(kolom, tc.Name())
	}
	ruang := make([]any, len(kolom))
	for i := range ruang {
		ruang[i] = new(sql.RawBytes)
	}
	if !rows.Next() {
		return nil
	}
	if err := rows.Scan(ruang...); err != nil {
		return err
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
	for i := range placeholder {
		placeholder[i] = "?"
	}
	perintah := fmt.Sprintf("INSERT INTO employees (%s) VALUES (%s)", strings.Join(tanda, ","), strings.Join(placeholder, ","))
	if _, err := db.Exec(perintah, ruang...); err != nil {
		return fmt.Errorf("salin pegawai %s: %w", namaBaru, err)
	}
	return nil
}

func BersihkanAkunUji(db *sql.DB, telepon string) {
	_, _ = db.Exec("DELETE FROM attendance WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM laporan_kinerja WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM activity_log WHERE phone_number = ?", telepon)
	_, _ = db.Exec("DELETE FROM notifikasi WHERE staff = ?", telepon)
	_, _ = db.Exec("DELETE FROM employees WHERE name = ?", telepon)
	_, _ = db.Exec("DELETE FROM users WHERE phone_number = ?", telepon)
}

func KirimPHP(p Permintaan) (int, []byte, error) {
	method := p.Metode
	if method == "" {
		method = http.MethodPost
	}
	if len(p.Files) == 0 && method == http.MethodPost {
		form := urlEncode(p.Fields)
		res, err := http.Post(HostPHP()+p.Path, "application/x-www-form-urlencoded", strings.NewReader(form))
		if err != nil {
			return 0, nil, err
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		return res.StatusCode, normalizeJSON(data), err
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for nama, nilai := range p.Fields {
		_ = writer.WriteField(nama, nilai)
	}
	for nama, isi := range p.Files {
		tipe := isi.Tipe
		if tipe == "" {
			tipe = "application/octet-stream"
		}
		part, err := writer.CreateFormFile(nama, isi.Nama)
		if err != nil {
			return 0, nil, err
		}
		if _, err := part.Write(isi.Data); err != nil {
			return 0, nil, err
		}
	}
	writer.Close()

	url := HostPHP() + p.Path
	if method == http.MethodGet {
		if len(p.Fields) > 0 {
			url += "?" + urlEncode(p.Fields)
		}
		res, err := http.Get(url)
		if err != nil {
			return 0, nil, err
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		return res.StatusCode, normalizeJSON(data), err
	}

	res, err := http.Post(url, writer.FormDataContentType(), body)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	return res.StatusCode, normalizeJSON(data), err
}

func normalizeJSON(data []byte) []byte {
	teks := strings.TrimSpace(string(data))
	if teks == "" {
		return data
	}
	if json.Valid([]byte(teks)) {
		return []byte(teks)
	}
	awal := strings.Index(teks, "{")
	akhir := strings.LastIndex(teks, "}")
	if awal < 0 || akhir <= awal {
		return data
	}
	return []byte(teks[awal : akhir+1])
}

func KirimGo(handler http.HandlerFunc, p Permintaan) (int, []byte, error) {
	method := p.Metode
	if method == "" {
		method = http.MethodPost
	}

	srv := httptest.NewServer(handler)
	defer srv.Close()

	var req *http.Request
	var err error
	if len(p.Files) == 0 && method == http.MethodPost {
		req, err = http.NewRequest(method, srv.URL+p.prefix()+p.Path, strings.NewReader(urlEncode(p.Fields)))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		for nama, nilai := range p.Fields {
			_ = writer.WriteField(nama, nilai)
		}
		for nama, isi := range p.Files {
			tipe := isi.Tipe
			if tipe == "" {
				tipe = "application/octet-stream"
			}
			part, err := writer.CreateFormFile(nama, isi.Nama)
			if err != nil {
				return 0, nil, err
			}
			if _, err := part.Write(isi.Data); err != nil {
				return 0, nil, err
			}
		}
		writer.Close()
		tujuan := srv.URL + p.prefix() + p.Path
		if method == http.MethodGet {
			if len(p.Fields) > 0 {
				tujuan += "?" + urlEncode(p.Fields)
			}
			req, err = http.NewRequest(method, tujuan, nil)
			if err != nil {
				return 0, nil, err
			}
		} else {
			req, err = http.NewRequest(method, tujuan, body)
			if err != nil {
				return 0, nil, err
			}
			req.Header.Set("Content-Type", writer.FormDataContentType())
		}
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	return res.StatusCode, data, err
}

func urlEncode(fields map[string]string) string {
	nilai := url.Values{}
	for nama, isi := range fields {
		nilai.Set(nama, isi)
	}
	return nilai.Encode()
}

type Selisih struct {
	Pesan []string
}

func (s *Selisih) Error() string {
	return strings.Join(s.Pesan, "\n")
}

func Samakan(nama, php, jawGo string, abaikan ...string) error {
	if php == jawGo {
		return nil
	}
	mapPHP := parseJSON(php)
	mapGo := parseJSON(jawGo)
	selisih := &Selisih{}
	for kunci, nilaiPHP := range mapPHP {
		if ada(abaikan, kunci) {
			continue
		}
		nilaiGo, adaDiGo := mapGo[kunci]
		if !adaDiGo {
			selisih.Pesan = append(selisih.Pesan, fmt.Sprintf("%s: kunci %q tidak ada di jawaban Go", nama, kunci))
			continue
		}
		if fmt.Sprintf("%v", nilaiPHP) != fmt.Sprintf("%v", nilaiGo) {
			selisih.Pesan = append(selisih.Pesan, fmt.Sprintf("%s: kunci %q php=%v go=%v", nama, kunci, nilaiPHP, nilaiGo))
		}
	}
	for kunci := range mapGo {
		if _, adaDiPHP := mapPHP[kunci]; !adaDiPHP && !ada(abaikan, kunci) {
			selisih.Pesan = append(selisih.Pesan, fmt.Sprintf("%s: kunci %q hanya ada di jawaban Go", nama, kunci))
		}
	}
	selisih.Pesan = append(selisih.Pesan, fmt.Sprintf("%s: jawaban tidak sama persis\nphp: %s\ngo : %s", nama, php, jawGo))
	return selisih
}

func parseJSON(isi string) map[string]any {
	hasil := map[string]any{}
	if err := json.Unmarshal([]byte(isi), &hasil); err != nil {
		return map[string]any{"__json_error": err.Error()}
	}
	return hasil
}

func ada(daftar []string, kunci string) bool {
	for _, item := range daftar {
		if item == kunci {
			return true
		}
	}
	return false
}

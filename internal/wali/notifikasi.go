package wali

import (
	"bytes"
	"context"
	"database/sql"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/balasan"
)

type Wali struct {
	DB *sql.DB
}

type bidang struct {
	kunci string
	nilai any
}

type objek []bidang

func (o objek) MarshalJSON() ([]byte, error) {
	return o.Bytes(), nil
}

func (o objek) Bytes() []byte {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		kunci, err := nilaiJSON(o[i].kunci)
		if err != nil {
			continue
		}
		nilai, err := nilaiJSON(o[i].nilai)
		if err != nil {
			nilai = []byte("null")
		}
		buf.Write(kunci)
		buf.WriteByte(':')
		buf.Write(nilai)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func nilaiJSON(nilai any) ([]byte, error) {
	switch v := nilai.(type) {
	case objek:
		return v.Bytes(), nil
	case []objek:
		var buf bytes.Buffer
		buf.WriteByte('[')
		for i := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.Write(v[i].Bytes())
		}
		buf.WriteByte(']')
		return buf.Bytes(), nil
	default:
		return balas.MarshalNilai(nilai)
	}
}

func kirimBalasan(handler http.ResponseWriter, errCode, msg string, isi objek) {
	status := "false"
	if errCode == "01" {
		status = "true"
	}
	if len(isi) == 0 {
		balas.Kirim(handler, status, errCode, msg)
		return
	}
	balas.Kirim(handler, status, errCode, msg, balas.Field("data", balas.NilaiMentah(isi.Bytes())))
}

func param(r *http.Request, nama string) (string, bool) {
	_ = r.ParseForm()
	if nilai, ada := r.PostForm[nama]; ada && len(nilai) > 0 {
		return nilai[0], true
	}
	if nilai, ada := r.Form[nama]; ada && len(nilai) > 0 {
		return nilai[0], true
	}
	return "", false
}

func paramBawaan(r *http.Request, nama, bawaan string) string {
	if nilai, ada := param(r, nama); ada {
		return nilai
	}
	return bawaan
}

func toInt(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if angka, err := strconv.ParseFloat(v, 64); err == nil && !math.IsInf(angka, 0) && !math.IsNaN(angka) {
		return int(angka)
	}
	awal := 0
	if v[0] == '+' || v[0] == '-' {
		awal = 1
	}
	akhir := awal
	for akhir < len(v) && v[akhir] >= '0' && v[akhir] <= '9' {
		akhir++
	}
	if akhir == awal {
		return 0
	}
	angka, err := strconv.Atoi(v[awal:akhir])
	if err != nil {
		return 0
	}
	if v[0] == '-' {
		return -angka
	}
	return angka
}

func waktuTeks(src any, layout string) string {
	switch v := src.(type) {
	case nil:
		return ""
	case time.Time:
		return v.Format(layout)
	case []byte:
		return string(v)
	case string:
		return v
	}
	return ""
}

type anak struct {
	ID       int
	Nama     string
	NIS      string
	Tabungan int
	IDKartu  string
}

type sesi struct {
	Nomor   string
	SiswaID int
	Anak    []*anak
	indeks  map[int]int
}

func (w *Wali) bukaSesi(handler http.ResponseWriter, r *http.Request) (*sesi, bool) {
	ctx := r.Context()
	key := strings.TrimSpace(paramBawaan(r, "key", ""))
	if key == "" {
		kirimBalasan(handler, "00", "User Not Found", nil)
		return nil, false
	}

	var idSiswa int
	err := w.DB.QueryRowContext(ctx, "SELECT id_siswa FROM siswa WHERE id_session = ? LIMIT 1", key).Scan(&idSiswa)
	if err != nil {
		kirimBalasan(handler, "00", "User Not Found", nil)
		return nil, false
	}

	telp := strings.TrimSpace(paramBawaan(r, "phone_number", ""))
	if telp == "" {
		kirimBalasan(handler, "03", "Nomor wali tidak terdaftar untuk santri ini. Masuk ulang ke aplikasi.", nil)
		return nil, false
	}

	var nomor string
	err = w.DB.QueryRowContext(ctx, `SELECT w.phone_number FROM wali_siswa w
			INNER JOIN siswa_wali sw ON sw.no_wali = w.phone_number
			WHERE sw.id_siswa = ? AND sw.is_active = 1 AND w.phone_number = ? LIMIT 1`, idSiswa, telp).Scan(&nomor)
	if err != nil {
		kirimBalasan(handler, "03", "Nomor wali tidak terdaftar untuk santri ini. Masuk ulang ke aplikasi.", nil)
		return nil, false
	}

	hasil := &sesi{Nomor: nomor, SiswaID: idSiswa, Anak: make([]*anak, 0), indeks: map[int]int{}}
	rows, err := w.DB.QueryContext(ctx, `SELECT s.id_siswa, s.nama_lengkap, s.nis, s.tabungan, s.id_card
			FROM siswa_wali sw INNER JOIN siswa s ON s.id_siswa = sw.id_siswa
			WHERE sw.no_wali = ? AND sw.is_active = 1 AND s.status = 'Aktiv'
			ORDER BY s.nama_lengkap`, telp)
	if err != nil {
		return hasil, true
	}
	defer rows.Close()
	for rows.Next() {
		var a anak
		var id, tabungan sql.NullInt64
		var nama, nis, idKartu sql.NullString
		if err := rows.Scan(&id, &nama, &nis, &tabungan, &idKartu); err != nil {
			return hasil, true
		}
		a.ID = int(id.Int64)
		a.Nama = nama.String
		a.NIS = nis.String
		a.Tabungan = int(tabungan.Int64)
		a.IDKartu = idKartu.String
		if pos, ada := hasil.indeks[a.ID]; ada {
			hasil.Anak[pos] = &a
			continue
		}
		hasil.indeks[a.ID] = len(hasil.Anak)
		hasil.Anak = append(hasil.Anak, &a)
	}
	return hasil, true
}

func (w *Wali) Notifikasi(handler http.ResponseWriter, r *http.Request) {
	sesi, ok := w.bukaSesi(handler, r)
	if !ok {
		return
	}
	ctx := r.Context()
	act := paramBawaan(r, "act", "list")
	nomor := sesi.Nomor

	if !w.adaNotifikasi(ctx) {
		kirimBalasan(handler, "01", "Success", objek{
			{"notifikasi", make([]objek, 0)},
			{"total", 0},
			{"unread", 0},
			{"page", 1},
		})
		return
	}

	adaJenis := w.adaKolomJenis(ctx)

	switch act {
	case "list":
		page := max(1, toInt(paramBawaan(r, "page", "1")))
		per := 20
		offset := (page - 1) * per
		minggu, ada := param(r, "week")
		if ada && minggu != "" {
			hasil := w.ambilMinggu(ctx, nomor, adaJenis, toInt(minggu), 100)
			kirimBalasan(handler, "01", "Success", objek{
				{"notifikasi", hasil.Items},
				{"total", hasil.Total},
				{"unread", hasil.Unread},
				{"page", page},
				{"week", hasil.Week},
				{"label", hasil.Label},
				{"ada_lagi", hasil.AdaLagi},
			})
			return
		}
		kirimBalasan(handler, "01", "Success", objek{
			{"notifikasi", w.ambilNotifikasi(ctx, nomor, adaJenis, "", "", offset, per)},
			{"total", w.hitungNotifikasi(ctx, nomor, adaJenis, "")},
			{"unread", w.belumDibaca(ctx, nomor, adaJenis)},
			{"page", page},
		})
	case "detail":
		id := toInt(paramBawaan(r, "id", "0"))
		if id <= 0 {
			kirimBalasan(handler, "02", "Parameter tidak lengkap", nil)
			return
		}
		item, ada := w.notifikasiDetail(ctx, nomor, adaJenis, id)
		if !ada {
			kirimBalasan(handler, "02", "Notifikasi tidak ditemukan", nil)
			return
		}
		kirimBalasan(handler, "01", "Success", item)
	case "unread":
		kirimBalasan(handler, "01", "Success", objek{
			{"unread", w.belumDibaca(ctx, nomor, adaJenis)},
		})
	case "read":
		id := toInt(paramBawaan(r, "id", "0"))
		if id > 0 && !w.notifikasiAda(ctx, nomor, adaJenis, id) {
			kirimBalasan(handler, "02", "Notifikasi tidak ditemukan", nil)
			return
		}
		kirimBalasan(handler, "01", "Success", objek{
			{"updated", w.tandaiDibaca(ctx, nomor, adaJenis, id)},
			{"unread", w.belumDibaca(ctx, nomor, adaJenis)},
		})
	default:
		kirimBalasan(handler, "02", "Aksi tidak dikenal", nil)
	}
}

func (w *Wali) adaNotifikasi(ctx context.Context) bool {
	rows, err := w.DB.QueryContext(ctx, "SHOW TABLES LIKE 'notifikasi'")
	if err != nil {
		return false
	}
	defer rows.Close()
	return rows.Next()
}

func (w *Wali) adaKolomJenis(ctx context.Context) bool {
	rows, err := w.DB.QueryContext(ctx, "SHOW COLUMNS FROM notifikasi LIKE 'jenis'")
	if err != nil {
		return false
	}
	defer rows.Close()
	return rows.Next()
}

func (w *Wali) ambilNotifikasi(ctx context.Context, nomor string, adaJenis bool, mulai, selesai string, offset, limit int) []objek {
	hasil := make([]objek, 0)
	query := "SELECT id, judul, pesan, source, ref_id, status, created_at, read_at FROM notifikasi WHERE staff = ?"
	args := []any{nomor}
	if adaJenis {
		query += " AND jenis = 'wali'"
	}
	if mulai != "" {
		query += " AND created_at >= ?"
		args = append(args, mulai)
	}
	if selesai != "" {
		query += " AND created_at <= ?"
		args = append(args, selesai)
	}
	query += " ORDER BY id DESC LIMIT ?, ?"
	args = append(args, offset, limit)

	rows, err := w.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return hasil
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var judul, pesan, source, refID, status sql.NullString
		var dibuat, dibaca any
		if err := rows.Scan(&id, &judul, &pesan, &source, &refID, &status, &dibuat, &dibaca); err != nil {
			return hasil
		}
		hasil = append(hasil, objek{
			{"id", id},
			{"judul", judul.String},
			{"pesan", pesan.String},
			{"source", source.String},
			{"ref_id", refID.String},
			{"status", status.String},
			{"created_at", waktuTeks(dibuat, "2006-01-02 15:04:05")},
			{"read_at", waktuTeks(dibaca, "2006-01-02 15:04:05")},
		})
	}
	return hasil
}

func (w *Wali) hitungNotifikasi(ctx context.Context, nomor string, adaJenis bool, sebelum string) int {
	query := "SELECT COUNT(*) AS c FROM notifikasi WHERE staff = ?"
	args := []any{nomor}
	if adaJenis {
		query += " AND jenis = 'wali'"
	}
	if sebelum != "" {
		query += " AND created_at < ?"
		args = append(args, sebelum)
	}
	var c int
	if err := w.DB.QueryRowContext(ctx, query, args...).Scan(&c); err != nil {
		return 0
	}
	return c
}

func (w *Wali) belumDibaca(ctx context.Context, nomor string, adaJenis bool) int {
	query := "SELECT COUNT(*) AS c FROM notifikasi WHERE staff = ?"
	args := []any{nomor}
	if adaJenis {
		query += " AND jenis = 'wali'"
	}
	query += " AND status = 'baru'"
	var c int
	if err := w.DB.QueryRowContext(ctx, query, args...).Scan(&c); err != nil {
		return 0
	}
	return c
}

func (w *Wali) notifikasiAda(ctx context.Context, nomor string, adaJenis bool, id int) bool {
	query := "SELECT id FROM notifikasi WHERE id = ? AND staff = ?"
	args := []any{id, nomor}
	if adaJenis {
		query += " AND jenis = 'wali'"
	}
	query += " LIMIT 1"
	var ditemukan int
	return w.DB.QueryRowContext(ctx, query, args...).Scan(&ditemukan) == nil
}

func (w *Wali) notifikasiDetail(ctx context.Context, nomor string, adaJenis bool, id int) (objek, bool) {
	query := "SELECT id, judul, pesan, source, ref_id, status, created_at, read_at FROM notifikasi WHERE id = ? AND staff = ?"
	args := []any{id, nomor}
	if adaJenis {
		query += " AND jenis = 'wali'"
	}
	query += " LIMIT 1"

	var nomorID int
	var judul, pesan, source, refID, status sql.NullString
	var dibuat, dibaca any
	if err := w.DB.QueryRowContext(ctx, query, args...).Scan(&nomorID, &judul, &pesan, &source, &refID, &status, &dibuat, &dibaca); err != nil {
		return nil, false
	}
	return objek{
		{"id", nomorID},
		{"judul", judul.String},
		{"pesan", pesan.String},
		{"source", source.String},
		{"ref_id", refID.String},
		{"status", status.String},
		{"created_at", waktuTeks(dibuat, "2006-01-02 15:04:05")},
		{"read_at", waktuTeks(dibaca, "2006-01-02 15:04:05")},
	}, true
}

func (w *Wali) tandaiDibaca(ctx context.Context, nomor string, adaJenis bool, id int) int {
	query := "UPDATE notifikasi SET status = 'dibaca', read_at = NOW() WHERE staff = ?"
	args := []any{nomor}
	if adaJenis {
		query += " AND jenis = 'wali'"
	}
	query += " AND status = 'baru'"
	if id > 0 {
		query += " AND id = ?"
		args = append(args, id)
	}
	hasil, err := w.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return 0
	}
	jumlah, err := hasil.RowsAffected()
	if err != nil {
		return 0
	}
	return int(jumlah)
}

type hasilMinggu struct {
	Items   []objek
	Total   int
	Unread  int
	Week    int
	Label   string
	AdaLagi bool
}

func (w *Wali) ambilMinggu(ctx context.Context, nomor string, adaJenis bool, week int, per int) hasilMinggu {
	week = max(0, week)
	hasil := hasilMinggu{
		Items: make([]objek, 0),
		Week:  week,
		Label: labelMinggu(week),
	}
	if nomor == "" {
		return hasil
	}
	per = max(1, per)
	mulai, selesai := batasMinggu(week)
	hasil.Items = w.ambilNotifikasi(ctx, nomor, adaJenis, mulai, selesai, 0, per)
	hasil.Total = w.hitungNotifikasi(ctx, nomor, adaJenis, "")
	hasil.Unread = w.belumDibaca(ctx, nomor, adaJenis)
	hasil.AdaLagi = w.hitungNotifikasi(ctx, nomor, adaJenis, mulai) > 0
	return hasil
}

func labelMinggu(week int) string {
	switch week {
	case 0:
		return "Pekan ini"
	case 1:
		return "Pekan lalu"
	}
	return strconv.Itoa(week) + " minggu lalu"
}

func batasMinggu(week int) (string, string) {
	now := time.Now().UTC()
	hari := int(now.Weekday())
	if hari == 0 {
		hari = 7
	}
	senin := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if hari > 1 {
		senin = senin.AddDate(0, 0, -(hari - 1))
	}
	if week > 0 {
		senin = senin.AddDate(0, 0, -7*week)
	}
	mulai := senin.Format("2006-01-02 15:04:05")
	akhir := senin.AddDate(0, 0, 6)
	selesai := time.Date(akhir.Year(), akhir.Month(), akhir.Day(), 23, 59, 59, 0, time.UTC).Format("2006-01-02 15:04:05")
	if week == 0 {
		selesai = now.Format("2006-01-02 15:04:05")
	}
	return mulai, selesai
}

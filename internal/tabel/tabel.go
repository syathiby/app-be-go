package tabel

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
)

// Baris holds one database row as a map of column name to value. Reading
// columns by name keeps the ported PHP logic intact: PHP reads the same rows
// through mysqli_fetch_array, so a column that does not exist in one
// environment must not break the query.
type Baris struct {
	Nilai map[string]sql.NullString
}

func (b Baris) Teks(nama string) string {
	v, ada := b.Nilai[nama]
	if !ada || !v.Valid {
		return ""
	}
	return v.String
}

func (b Baris) AdaNilai(nama string) bool {
	v, ada := b.Nilai[nama]
	return ada && v.Valid
}

func (b Baris) NilaiJSON(nama string) any {
	if !b.AdaNilai(nama) {
		return nil
	}
	return b.Teks(nama)
}

func SemuaBaris(ctx context.Context, db *sql.DB, kueri string, args ...any) []Baris {
	rows, err := db.QueryContext(ctx, kueri, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()

	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		return nil
	}

	kolom := make([]string, len(tipeKolom))
	tipe := make([]string, len(tipeKolom))
	for i, tc := range tipeKolom {
		kolom[i] = tc.Name()
		tipe[i] = strings.ToUpper(tc.DatabaseTypeName())
	}

	var hasil []Baris
	for rows.Next() {
		ruang := make([]sql.NullString, len(kolom))
		waktuKolom := make([]sql.NullTime, len(kolom))
		tujuan := make([]any, len(kolom))
		for i := range kolom {
			if kolomWaktu(tipe[i]) {
				tujuan[i] = &waktuKolom[i]
			} else {
				tujuan[i] = &ruang[i]
			}
		}
		if err := rows.Scan(tujuan...); err != nil {
			return hasil
		}
		item := Baris{Nilai: make(map[string]sql.NullString, len(kolom))}
		for i, nama := range kolom {
			if kolomWaktu(tipe[i]) {
				if waktuKolom[i].Valid {
					item.Nilai[nama] = sql.NullString{String: teksWaktuMySQL(waktuKolom[i].Time, tipe[i]), Valid: true}
				}
				continue
			}
			item.Nilai[nama] = ruang[i]
		}
		hasil = append(hasil, item)
	}
	return hasil
}

func SatuBaris(ctx context.Context, db *sql.DB, kueri string, args ...any) Baris {
	hasil := SemuaBaris(ctx, db, kueri, args...)
	if len(hasil) == 0 {
		return Baris{Nilai: map[string]sql.NullString{}}
	}
	return hasil[0]
}

func HitungBaris(ctx context.Context, db *sql.DB, kueri string, args ...any) int {
	jumlah, _ := HitungBarisOK(ctx, db, kueri, args...)
	return jumlah
}

// HitungBarisOK counts the rows and reports whether the query could run at
// all. PHP 7.4 answers null when mysqli_num_rows() gets a failed query, so
// the second value matters for the endpoints that count that way.
func HitungBarisOK(ctx context.Context, db *sql.DB, kueri string, args ...any) (int, bool) {
	var jumlah int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+kueri+") AS hitungan", args...).Scan(&jumlah); err != nil {
		return 0, false
	}
	return jumlah, true
}

func kolomWaktu(tipe string) bool {
	switch tipe {
	case "DATE", "DATETIME", "TIMESTAMP":
		return true
	}
	return false
}

// Angka reads the leading number of a value, the way PHP intval() does.
func Angka(v string) float64 {
	v = strings.TrimSpace(v)
	for panjang := len(v); panjang > 0; panjang-- {
		if n, err := strconv.ParseFloat(v[:panjang], 64); err == nil {
			return n
		}
	}
	return 0
}

// Bulat reads the leading integer of a value, the way PHP intval() does.
func Bulat(v string) int {
	return int(Angka(v))
}

func teksWaktuMySQL(t time.Time, tipe string) string {
	if tipe == "DATE" {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04:05.999999")
}

package wali

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/aktivitas"
	"github.com/syathiby/app-be-go/internal/waktu"
)

func (w *Wali) Kantin(handler http.ResponseWriter, r *http.Request) {
	sesi, ok := w.bukaSesi(handler, r)
	if !ok {
		return
	}
	ctx := r.Context()
	act := paramBawaan(r, "act", "anak")
	nomor := sesi.Nomor

	switch act {
	case "anak":
		batasHutang := w.settingInt(ctx, "hutang_maks", 0)
		topupMin := w.settingInt(ctx, "topup_min", 10000)
		daftar := make([]objek, 0, len(sesi.Anak))
		for _, a := range sesi.Anak {
			hutang := max(0, -a.Tabungan)
			efektif := topupMin
			if hutang > 0 {
				efektif = min(topupMin, hutang)
			}
			daftar = append(daftar, objek{
				{"id_siswa", a.ID},
				{"nama_santri", a.Nama},
				{"nis", a.NIS},
				{"saldo", a.Tabungan},
				{"ada_kartu", strings.TrimSpace(a.IDKartu) != ""},
				{"hutang", hutang},
				{"batas_hutang", batasHutang},
				{"topup_min_efektif", efektif},
			})
		}
		kirimBalasan(handler, "01", "Success", objek{{"anak", daftar}})
	case "riwayat":
		idSiswa := toInt(paramBawaan(r, "id_siswa", "0"))
		pos, ada := sesi.indeks[idSiswa]
		if idSiswa <= 0 || !ada {
			kirimBalasan(handler, "03", "Santri ini tidak tertaut dengan akun Anda", nil)
			return
		}
		hariIni := waktu.Sekarang().Format("2006-01-02")
		sampai := tanggalValid(paramBawaan(r, "sampai", ""), hariIni)
		dari := tanggalValid(paramBawaan(r, "dari", ""), waktu.Sekarang().AddDate(0, 0, -30).Format("2006-01-02"))
		page := max(1, toInt(paramBawaan(r, "page", "1")))
		per := 30
		offset := (page - 1) * per

		totalBelanja := 0
		jumlah := 0
		var totalSQL, jumlahSQL sql.NullInt64
		err := w.DB.QueryRowContext(ctx, `SELECT COUNT(*) AS n, COALESCE(SUM(total),0) AS t
			FROM kantin_transaksi
			WHERE id_siswa = ? AND status = 'selesai' AND tanggal BETWEEN ? AND ?`, idSiswa, dari, sampai).Scan(&jumlahSQL, &totalSQL)
		if err == nil {
			jumlah = int(jumlahSQL.Int64)
			totalBelanja = int(totalSQL.Int64)
		}

		daftar, err := w.ambilTransaksi(ctx, idSiswa, dari, sampai, offset, per)
		if err != nil {
			daftar = make([]objek, 0)
		}

		saldo := sesi.Anak[pos].Tabungan
		kirimBalasan(handler, "01", "Success", objek{
			{"saldo", saldo},
			{"hutang", max(0, -saldo)},
			{"batas_hutang", w.settingInt(ctx, "hutang_maks", 0)},
			{"total_belanja", totalBelanja},
			{"jumlah", jumlah},
			{"page", page},
			{"transaksi", daftar},
		})
	case "katalog":
		kirimBalasan(handler, "01", "Success", objek{{"produk", w.ambilKatalog(ctx)}})
	case "batas", "batas_set":
		idSiswa := toInt(paramBawaan(r, "id_siswa", "0"))
		if idSiswa <= 0 {
			kirimBalasan(handler, "03", "Santri ini tidak tertaut dengan akun Anda", nil)
			return
		}
		if _, ada := sesi.indeks[idSiswa]; !ada {
			kirimBalasan(handler, "03", "Santri ini tidak tertaut dengan akun Anda", nil)
			return
		}
		if act == "batas_set" {
			batas := toInt(digitSaja(paramBawaan(r, "batas", "0")))
			pondok := w.settingInt(ctx, "batas_harian", 0)
			if pondok > 0 && batas > pondok {
				kirimBalasan(handler, "02", "Batas dari wali tidak boleh melebihi batas pondok ("+rupiah(pondok)+" per hari)", nil)
				return
			}
			if batas > 100000000 {
				kirimBalasan(handler, "02", "Nominal batas terlalu besar", nil)
				return
			}
			_, err := w.DB.ExecContext(ctx, `INSERT INTO kantin_batas_wali (id_siswa, batas_harian, diubah_oleh, diubah_pada)
				VALUES (?, ?, ?, NOW()) ON DUPLICATE KEY UPDATE batas_harian = ?, diubah_oleh = ?, diubah_pada = NOW()`,
				idSiswa, batas, nomor, batas, nomor)
			if err != nil {
				kirimBalasan(handler, "04", "Batas gagal disimpan", nil)
				return
			}
			aktivitas.Catat(ctx, w.DB, r, "", aktivitas.Catatan{
				Event:       "kantin_batas_wali",
				Result:      "sukses",
				Reason:      fmt.Sprintf("santri=%d batas=%d", idSiswa, batas),
				Endpoint:    "fungsi_topup",
				PhoneNumber: nomor,
			})
		}
		batas := w.batasInfo(ctx, idSiswa)
		kirimBalasan(handler, "01", "Success", objek{
			{"batas_pondok", batas.Pondok},
			{"batas_wali", batas.Wali},
			{"batas_efektif", batas.Efektif},
			{"terpakai_hari_ini", batas.Terpakai},
		})
	default:
		kirimBalasan(handler, "00", "Aksi tidak dikenal", nil)
	}
}

func tanggalValid(v string, bawaan string) string {
	v = strings.TrimSpace(v)
	if len(v) != 10 {
		return bawaan
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return bawaan
	}
	return v
}

func digitSaja(v string) string {
	var hasil strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] >= '0' && v[i] <= '9' {
			hasil.WriteByte(v[i])
		}
	}
	return hasil.String()
}

func rupiah(n int) string {
	teks := strconv.Itoa(n)
	negatif := n < 0
	if negatif {
		teks = teks[1:]
	}
	var hasil strings.Builder
	for i := 0; i < len(teks); i++ {
		if i > 0 && (len(teks)-i)%3 == 0 {
			hasil.WriteByte('.')
		}
		hasil.WriteByte(teks[i])
	}
	if negatif {
		return "-Rp " + hasil.String()
	}
	return "Rp " + hasil.String()
}

func (w *Wali) settingInt(ctx context.Context, kunci string, bawaan int) int {
	var nilai sql.NullString
	if err := w.DB.QueryRowContext(ctx, "SELECT nilai FROM kantin_pengaturan WHERE kunci = ? LIMIT 1", kunci).Scan(&nilai); err != nil {
		return bawaan
	}
	if !nilai.Valid {
		return bawaan
	}
	return toInt(nilai.String)
}

type barisTransaksi struct {
	nomorNota string
	tanggal   string
	jam       string
	total     int
	metode    string
	saldo     int
	items     []objek
}

func (w *Wali) ambilTransaksi(ctx context.Context, idSiswa int, dari, sampai string, offset, limit int) ([]objek, error) {
	rows, err := w.DB.QueryContext(ctx, `SELECT id_transaksi, no_nota, tanggal, jam, total, metode, saldo_sesudah
		FROM kantin_transaksi
		WHERE id_siswa = ? AND status = 'selesai' AND tanggal BETWEEN ? AND ?
		ORDER BY tanggal DESC, id_transaksi DESC LIMIT ?, ?`, idSiswa, dari, sampai, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	baris := make([]barisTransaksi, 0)
	urutan := map[int]int{}
	ids := make([]string, 0)
	for rows.Next() {
		var id int
		var nomorNota, jam, metode sql.NullString
		var tanggal any
		var total, saldo sql.NullInt64
		if err := rows.Scan(&id, &nomorNota, &tanggal, &jam, &total, &metode, &saldo); err != nil {
			return nil, err
		}
		urutan[id] = len(baris)
		baris = append(baris, barisTransaksi{
			nomorNota: nomorNota.String,
			tanggal:   waktuTeks(tanggal, "2006-01-02"),
			jam:       jam.String,
			total:     int(total.Int64),
			metode:    metode.String,
			saldo:     int(saldo.Int64),
			items:     make([]objek, 0),
		})
		ids = append(ids, strconv.Itoa(id))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) > 0 {
		itemRows, err := w.DB.QueryContext(ctx, `SELECT id_transaksi, nama, harga, jumlah, subtotal
			FROM kantin_transaksi_item WHERE id_transaksi IN (`+strings.Join(ids, ",")+`) ORDER BY id_transaksi`)
		if err != nil {
			return nil, err
		}
		defer itemRows.Close()
		for itemRows.Next() {
			var id int
			var nama sql.NullString
			var harga, jumlah, subtotal sql.NullInt64
			if err := itemRows.Scan(&id, &nama, &harga, &jumlah, &subtotal); err != nil {
				return nil, err
			}
			pos, ada := urutan[id]
			if !ada {
				continue
			}
			baris[pos].items = append(baris[pos].items, objek{
				{"nama", nama.String},
				{"harga", int(harga.Int64)},
				{"jumlah", int(jumlah.Int64)},
				{"subtotal", int(subtotal.Int64)},
			})
		}
		if err := itemRows.Err(); err != nil {
			return nil, err
		}
	}

	daftar := make([]objek, 0, len(baris))
	for _, b := range baris {
		daftar = append(daftar, objek{
			{"no_nota", b.nomorNota},
			{"tanggal", b.tanggal},
			{"jam", b.jam},
			{"total", b.total},
			{"metode", b.metode},
			{"saldo_sesudah", b.saldo},
			{"item", b.items},
		})
	}
	return daftar, nil
}

func (w *Wali) ambilKatalog(ctx context.Context) []objek {
	daftar := make([]objek, 0)
	rows, err := w.DB.QueryContext(ctx, `SELECT p.nama, p.harga, p.stok, k.nama_kategori
		FROM kantin_produk p LEFT JOIN kantin_kategori k ON k.id_kategori = p.id_kategori
		WHERE p.status = 1 ORDER BY k.nama_kategori, p.nama`)
	if err != nil {
		return daftar
	}
	defer rows.Close()
	for rows.Next() {
		var nama, kategori sql.NullString
		var harga, stok sql.NullInt64
		if err := rows.Scan(&nama, &harga, &stok, &kategori); err != nil {
			return daftar
		}
		daftar = append(daftar, objek{
			{"nama", nama.String},
			{"harga", int(harga.Int64)},
			{"kategori", kategori.String},
			{"tersedia", int(stok.Int64) > 0},
		})
	}
	return daftar
}

type batasHarian struct {
	Pondok   int
	Wali     int
	Efektif  int
	Terpakai int
}

func (w *Wali) batasInfo(ctx context.Context, idSiswa int) batasHarian {
	hasil := batasHarian{}
	hasil.Pondok = w.settingInt(ctx, "batas_harian", 0)

	var wali sql.NullInt64
	if err := w.DB.QueryRowContext(ctx, "SELECT batas_harian FROM kantin_batas_wali WHERE id_siswa = ? LIMIT 1", idSiswa).Scan(&wali); err == nil {
		hasil.Wali = int(wali.Int64)
	}
	if hasil.Pondok > 0 && hasil.Wali > 0 {
		hasil.Efektif = min(hasil.Pondok, hasil.Wali)
	} else {
		hasil.Efektif = max(hasil.Pondok, hasil.Wali)
	}

	var terpakai sql.NullInt64
	if err := w.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(total),0) AS t FROM kantin_transaksi
		WHERE id_siswa = ? AND tanggal = ? AND status = 'selesai'`, idSiswa, waktu.Sekarang().Format("2006-01-02")).Scan(&terpakai); err == nil {
		hasil.Terpakai = int(terpakai.Int64)
	}
	return hasil
}

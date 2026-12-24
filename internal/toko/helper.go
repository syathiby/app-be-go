package toko

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/tabel"
	"github.com/syathiby/app-be-go/internal/waktu"
)

// notifPelanggaran counts the violation reports waiting for the group of the
// staff member, but only when the staff member handles violations at all.
func (t *Toko) notifPelanggaran(ctx context.Context, u tabel.Baris, grup tabel.Baris) int {
	jumlah := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM perizinan WHERE staff = ? AND type = 'pelanggaran_santri' AND id_jenis_asrama = ?", u.Teks("phone_number"), grup.Teks("id_store"))
	if jumlah == 0 {
		return 0
	}
	hasil := 0
	for _, dps := range tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM pelanggaran WHERE status = 'Laporan Masuk' AND id_jenis_asrama = ?", grup.Teks("id_store")) {
		if dps.Teks("id_jenis_asrama") == grup.Teks("id_store") {
			hasil = tabel.HitungBaris(ctx, t.DB, "SELECT * FROM pelanggaran WHERE id_groups = ? AND status = 'Laporan Masuk'", grup.Teks("group_id"))
		}
	}
	return hasil
}

// notifIzinSantri counts the permissions of the children waiting for approval.
func (t *Toko) notifIzinSantri(ctx context.Context, u tabel.Baris) int {
	jumlah := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM perizinan WHERE staff = ? AND type = 'izin_santri' AND id_jenis_asrama = ?", u.Teks("phone_number"), u.Teks("id_store"))
	if jumlah == 0 {
		return 0
	}
	return tabel.HitungBaris(ctx, t.DB, "SELECT * FROM izin_santri WHERE status = 'Menunggu Persetujuan' AND id_store = ?", u.Teks("id_store"))
}

// notifIzin counts the requests waiting for the approval of the leader.
func (t *Toko) notifIzin(ctx context.Context, u tabel.Baris) int {
	pimpinan := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", u.Teks("phone_number"))
	if len(pimpinan.Nilai) == 0 {
		return 0
	}
	return tabel.HitungBaris(ctx, t.DB, "SELECT * FROM permit WHERE status = 'Menunggu Persetujuan' AND ((level = 'NO' AND id_subdivisi = ?) OR (level = 'YES' AND id_divisi = ?))", pimpinan.Teks("group_id"), pimpinan.Teks("group_id"))
}

// notifPengadaan counts the procurement items of one stage, but only when the
// staff member holds the permission of that stage.
func (t *Toko) notifPengadaan(ctx context.Context, u tabel.Baris, izin string, kueri string) int {
	jumlah := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM perizinan WHERE staff = ? AND type = ?", u.Teks("phone_number"), izin)
	if jumlah == 0 {
		return 0
	}
	if tabel.HitungBaris(ctx, t.DB, kueri) == 0 {
		return 0
	}
	return tabel.HitungBaris(ctx, t.DB, kueri)
}

// flagGrup merges the menu flags of every group the staff member belongs to.
func (t *Toko) flagGrup(ctx context.Context, telepon string) map[string]int {
	hasil := map[string]int{
		"kepengasuhan":    0,
		"kependidikan":    0,
		"tahfidz":         0,
		"kerumahtanggaan": 0,
		"permohonan":      0,
		"kesehatan":       0,
		"keuangan":        0,
		"unitusaha":       0,
	}

	var ids []string
	for _, mp := range tabel.SemuaBaris(ctx, t.DB, "SELECT DISTINCT group_id FROM employees WHERE name = ?", telepon) {
		mentah := mp.Teks("group_id")
		if mentah == "" {
			continue
		}
		ids = append(ids, strconv.Itoa(tabel.Bulat(mentah)))
	}
	if len(ids) == 0 {
		return hasil
	}

	for _, mg := range tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM `groups` WHERE id IN ("+strings.Join(ids, ",")+")") {
		hasil["kepengasuhan"] |= tabel.Bulat(mg.Teks("menu_kepengasuhan"))
		hasil["kependidikan"] |= tabel.Bulat(mg.Teks("menu_kependidikan"))
		hasil["tahfidz"] |= tabel.Bulat(mg.Teks("menu_tahfidz"))
		hasil["kerumahtanggaan"] |= tabel.Bulat(mg.Teks("menu_kerumahtanggaan"))
		hasil["permohonan"] |= tabel.Bulat(mg.Teks("menu_permohonan"))
		hasil["kesehatan"] |= tabel.Bulat(mg.Teks("menu_kesehatan"))
		hasil["keuangan"] |= tabel.Bulat(mg.Teks("menu_keuangan"))
		hasil["unitusaha"] |= tabel.Bulat(mg.Teks("menu_unitusaha"))
	}
	return hasil
}

// menuEfektif merges the catalog of menus, the grants of the staff member and
// the roles of the staff member into one flag per menu.
func (t *Toko) menuEfektif(ctx context.Context, telepon string, flagGrup map[string]int) map[string]int {
	hasil := map[string]int{}
	admin := t.adminUtama(ctx, telepon)
	hasil["admin_utama"] = 0
	if admin {
		hasil["admin_utama"] = 1
	}

	hibah := map[string]int{}
	peran := map[string]bool{}
	if !admin && telepon != "" {
		for _, r := range tabel.SemuaBaris(ctx, t.DB, "SELECT menu_kode, akses FROM staff_menu WHERE phone_number = ?", telepon) {
			hibah[r.Teks("menu_kode")] = tabel.Bulat(r.Teks("akses"))
		}
		for _, r := range tabel.SemuaBaris(ctx, t.DB, "SELECT DISTINCT type FROM perizinan WHERE staff = ?", telepon) {
			peran[r.Teks("type")] = true
		}
	}

	for _, m := range t.katalog(ctx) {
		if admin {
			hasil[m.Kode] = 1
			continue
		}
		if nilai, ada := hibah[m.Kode]; ada {
			hasil[m.Kode] = 0
			if nilai != 0 {
				hasil[m.Kode] = 1
			}
			continue
		}
		punyaPeran := false
		for _, p := range strings.Split(m.Peran, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if peran[p] {
				punyaPeran = true
				break
			}
		}
		if punyaPeran || m.Bawaan == "semua" {
			hasil[m.Kode] = 1
			continue
		}
		if m.Bawaan == "grup" {
			hasil[m.Kode] = 0
			if flagGrup[m.Kode] != 0 {
				hasil[m.Kode] = 1
			}
			continue
		}
		hasil[m.Kode] = 0
	}
	return hasil
}

// katalog reads the menu catalog, and falls back to the built-in one when the
// table is missing or empty.
func (t *Toko) katalog(ctx context.Context) []entriKatalog {
	rows := tabel.SemuaBaris(ctx, t.DB, "SELECT kode, label, kelompok, bawaan, peran, urutan FROM menu_katalog ORDER BY urutan, kode")
	if len(rows) == 0 {
		return []entriKatalog{
			{Kode: "pengadaan", Bawaan: "semua", Peran: ""},
			{Kode: "perbaikan", Bawaan: "semua", Peran: ""},
			{Kode: "kantin", Bawaan: "terpilih", Peran: "kasir_kantin,pengadaan_keuangan"},
		}
	}
	hasil := make([]entriKatalog, 0, len(rows))
	for _, r := range rows {
		hasil = append(hasil, entriKatalog{
			Kode:   r.Teks("kode"),
			Bawaan: r.Teks("bawaan"),
			Peran:  r.Teks("peran"),
		})
	}
	return hasil
}

// adminUtama tells whether the staff member has full access.
func (t *Toko) adminUtama(ctx context.Context, telepon string) bool {
	if telepon == "" {
		return false
	}
	var nilai sql.NullInt64
	if err := t.DB.QueryRowContext(ctx, "SELECT MAX(semua_akses) AS s FROM employees WHERE name = ?", telepon).Scan(&nilai); err != nil {
		return false
	}
	return nilai.Valid && nilai.Int64 == 1
}

// bolehUang tells whether the staff member may touch money in the canteen
// module: the finance role or full access.
func (t *Toko) bolehUang(ctx context.Context, telepon string) bool {
	if telepon == "" {
		return false
	}
	for _, r := range tabel.SemuaBaris(ctx, t.DB, "SELECT type FROM perizinan WHERE staff = ?", telepon) {
		if strings.TrimSpace(r.Teks("type")) == "pengadaan_keuangan" {
			return true
		}
	}
	return t.adminUtama(ctx, telepon)
}

// sesiTertinggal returns the check-in that is stale and was never closed,
// the one the staff member can still close as a late check-out.
func (t *Toko) sesiTertinggal(ctx context.Context, telepon string, sekarang time.Time) (tabel.Baris, bool) {
	batas := sekarang.AddDate(0, 0, -7).Format("2006-01-02")
	for _, r := range tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM attendance WHERE staff = ? AND name_attendance = 'login' AND date >= ? ORDER BY date DESC, hour DESC LIMIT 10", telepon, batas) {
		if !waktu.LoginBasi(r.Teks("date"), r.Teks("hour"), sekarang, 18) {
			continue
		}
		if !t.sudahLogout(ctx, telepon, r) {
			return r, true
		}
	}
	return tabel.Baris{}, false
}

// sudahLogout tells whether the check-in row already has its check-out,
// matched by the session column and by the date when the session is empty.
func (t *Toko) sudahLogout(ctx context.Context, telepon string, login tabel.Baris) bool {
	if login.Teks("sesi") != "" {
		return tabel.HitungBaris(ctx, t.DB, "SELECT id_attendance FROM attendance WHERE staff = ? AND name_attendance = 'logout' AND sesi = ? LIMIT 1", telepon, login.Teks("sesi")) > 0
	}
	return tabel.HitungBaris(ctx, t.DB, "SELECT id_attendance FROM attendance WHERE staff = ? AND name_attendance = 'logout' AND date = ? LIMIT 1", telepon, login.Teks("date")) > 0
}

// jamKerja returns the scheduled hours of one staff member on one date.
func (t *Toko) jamKerja(ctx context.Context, u tabel.Baris, tanggal string) (string, string, bool) {
	jamKerja := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM jam_kerja WHERE staff = ? AND date = ? LIMIT 1", u.Teks("phone_number"), tanggal)
	if len(jamKerja.Nilai) > 0 {
		return jamKerja.Teks("start_hour"), jamKerja.Teks("finish_hour"), true
	}
	minggu := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM days WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", u.Teks("id_jenis_absensi"), hariIndonesia(tanggal))
	if len(minggu.Nilai) > 0 {
		return minggu.Teks("start_working"), minggu.Teks("finish_working"), true
	}
	return "", "", false
}

package notifikasi

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"github.com/syathiby/app-be-go/internal/balasan"
)

type Notifikasi struct {
	DB *sql.DB
}

type keadaan struct {
	tabelAda    *bool
	kolomJenis  *bool
	kolomPangan map[string]bool
}

var judulAbsensi = []string{
	"Absensi Keluar Sukses",
	"Absensi Sukses",
	"Presensi Masuk Sukses",
}

func (k *keadaan) adaTabel(ctx context.Context, db *sql.DB) bool {
	if k.tabelAda != nil {
		return *k.tabelAda
	}
	var jumlah int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'notifikasi'").Scan(&jumlah); err != nil {
		jumlah = 0
	}
	ada := jumlah > 0
	k.tabelAda = &ada
	return ada
}

func (k *keadaan) adaKolomJenis(ctx context.Context, db *sql.DB) bool {
	if k.kolomJenis != nil {
		return *k.kolomJenis
	}
	var jumlah int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'notifikasi' AND column_name = 'jenis'").Scan(&jumlah); err != nil {
		jumlah = 0
	}
	ada := jumlah > 0
	k.kolomJenis = &ada
	return ada
}

func (k *keadaan) kolomPengadaan(ctx context.Context, db *sql.DB) map[string]bool {
	if k.kolomPangan != nil {
		return k.kolomPangan
	}
	hasil := map[string]bool{}
	rows, err := db.QueryContext(ctx, "SELECT column_name FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'pengadaan_data'")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var nama string
			if rows.Scan(&nama) == nil {
				hasil[nama] = true
			}
		}
	}
	k.kolomPangan = hasil
	return hasil
}

func (n *Notifikasi) Unread(handler http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if key == "" {
		balas.KirimPasangan(handler,
			balas.Field("status", "true"),
			balas.Field("errCode", "00"),
			balas.Field("msg", "User Not Found"),
		)
		return
	}

	var telepon string
	err := n.DB.QueryRowContext(ctx, "SELECT phone_number FROM users WHERE id_session = ? LIMIT 1", key).Scan(&telepon)
	if err != nil {
		balas.KirimPasangan(handler,
			balas.Field("status", "true"),
			balas.Field("errCode", "00"),
			balas.Field("msg", "User Not Found"),
		)
		return
	}

	keadaan := &keadaan{}
	n.sinkronPengajuan(ctx, keadaan, telepon)
	unread := n.belumDibaca(ctx, keadaan, telepon)

	balas.KirimPasangan(handler,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("unread", unread),
	)
}

func (n *Notifikasi) sinkronPengajuan(ctx context.Context, k *keadaan, staff string) int {
	staff = strings.TrimSpace(staff)
	if staff == "" || !k.adaTabel(ctx, n.DB) {
		return 0
	}
	kolom := k.kolomPengadaan(ctx, n.DB)
	if len(kolom) == 0 {
		return 0
	}
	pilih := "no_invoice, operator"
	if kolom["jeniskegiatan"] {
		pilih += ", jeniskegiatan"
	}
	query := "SELECT " + pilih + " FROM pengadaan_data WHERE status = 'pengajuan' AND atasan = ?"
	if kolom["atasan_otomatis"] {
		query += " AND atasan_otomatis = 0"
	}
	query += " ORDER BY id_pengadaan_data DESC LIMIT 100"

	rows, err := n.DB.QueryContext(ctx, query, staff)
	if err != nil {
		return 0
	}
	defer rows.Close()

	jumlah := 0
	for rows.Next() {
		var nomor, applicant string
		var jenisKegiatan sql.NullString
		var kolomExtra []any
		if kolom["jeniskegiatan"] {
			kolomExtra = append(kolomExtra, &jenisKegiatan)
		}
		tujuan := []any{&nomor, &applicant}
		tujuan = append(tujuan, kolomExtra...)
		if rows.Scan(tujuan...) != nil {
			continue
		}
		ref := strings.TrimSpace(nomor)
		if ref == "" {
			continue
		}
		if n.notifikasiAda(ctx, staff, ref) {
			continue
		}
		nama := ""
		var namaRow sql.NullString
		if err := n.DB.QueryRowContext(ctx, "SELECT full_name FROM users WHERE phone_number = ? LIMIT 1", applicant).Scan(&namaRow); err == nil {
			nama = strings.TrimSpace(namaRow.String)
		}
		jenis := "Pengajuan"
		if jenisKegiatan.Valid {
			if jenisKegiatan.String == "Perbaikan" || jenisKegiatan.String == "Jasa" {
				jenis = jenisKegiatan.String
			}
		}
		teks := jenis + " Nomor: " + ref + " diajukan oleh " + nama + ", Silahkan Periksa dan lakukan proses berikutnya"
		if n.simpan(ctx, k, staff, "Info Pengajuan baru", teks, "get_pengadaan", ref) {
			jumlah++
		}
	}
	return jumlah
}

func (n *Notifikasi) notifikasiAda(ctx context.Context, staff, ref string) bool {
	var id int
	err := n.DB.QueryRowContext(ctx, "SELECT id FROM notifikasi WHERE staff = ? AND ref_id = ? LIMIT 1", staff, ref).Scan(&id)
	return err == nil
}

func (n *Notifikasi) simpan(ctx context.Context, k *keadaan, staff, judul, pesan, source, refID string) bool {
	staff = strings.TrimSpace(staff)
	judul = strings.TrimSpace(judul)
	if staff == "" || judul == "" {
		return false
	}
	for _, teks := range judulAbsensi {
		if teks == judul {
			return false
		}
	}
	if !k.adaTabel(ctx, n.DB) {
		return false
	}
	var pemilik sql.NullString
	if err := n.DB.QueryRowContext(ctx, "SELECT master FROM users WHERE phone_number = ? LIMIT 1", staff).Scan(&pemilik); err != nil {
		pemilik = sql.NullString{}
	}
	if k.adaKolomJenis(ctx, n.DB) {
		_, err := n.DB.ExecContext(ctx,
			"INSERT INTO notifikasi (user, staff, judul, pesan, source, ref_id, status, jenis) VALUES (?, ?, ?, ?, ?, ?, 'baru', 'staff')",
			pemilik.String, staff, judul, pesan, source, refID)
		return err == nil
	}
	_, err := n.DB.ExecContext(ctx,
		"INSERT INTO notifikasi (user, staff, judul, pesan, source, ref_id, status) VALUES (?, ?, ?, ?, ?, ?, 'baru')",
		pemilik.String, staff, judul, pesan, source, refID)
	return err == nil
}

func (n *Notifikasi) belumDibaca(ctx context.Context, k *keadaan, staff string) int {
	staff = strings.TrimSpace(staff)
	if staff == "" || !k.adaTabel(ctx, n.DB) {
		return 0
	}
	query := "SELECT COUNT(*) AS c FROM notifikasi WHERE staff = ?"
	if k.adaKolomJenis(ctx, n.DB) {
		query += " AND jenis = 'staff'"
	}
	query += " AND judul NOT IN (?, ?, ?)"
	query += " AND status = 'baru'"
	var jumlah int
	err := n.DB.QueryRowContext(ctx, query, staff, judulAbsensi[0], judulAbsensi[1], judulAbsensi[2]).Scan(&jumlah)
	if err != nil {
		return 0
	}
	return jumlah
}

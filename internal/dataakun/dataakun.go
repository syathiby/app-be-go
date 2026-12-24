package dataakun

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/syathiby/app-be-go/internal/absensi"
	"github.com/syathiby/app-be-go/internal/alamat"
	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/tabel"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type DataAkun struct {
	DB *sql.DB
}

// Data answers GET /geten/profile/dataaccount.php: the account data of the
// session key plus the sales summary of the store.
func (d *DataAkun) Data(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")

	sekarang := waktu.Sekarang()
	tanggal := sekarang.Format("2006-01-02")
	day := absensi.HariIndonesia(sekarang)

	setting := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM setting")

	pengguna := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM users WHERE id_session = ?", key)
	if len(pengguna) == 0 {
		balas.KirimPasangan(w,
			balas.Field("status", "true"),
			balas.Field("errCode", "00"),
			balas.Field("msg", "User Not Found"),
		)
		return
	}
	u := pengguna[0]

	master := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM users WHERE phone_number = ?", u.Teks("master"))
	tipe := "free"
	if master.Teks("packages") == "1" {
		tipe = "premium"
	}

	var gid int
	level := "admin"
	pegawai := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND perizinan = 'YA'", u.Teks("phone_number"))
	if len(pegawai) > 0 {
		gid = tabel.Bulat(pegawai[0].Teks("group_id"))
		switch pegawai[0].Teks("type") {
		case "Anggota":
			level = "staff"
		case "Pengabdian":
			level = "pengabdian"
		default:
			level = "admin"
		}
	} else {
		pimpinan := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", u.Teks("phone_number"))
		gid = tabel.Bulat(pimpinan.Teks("group_id"))
	}
	grup := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM `groups` WHERE id = ?", gid)

	startHour, finishHour := d.jadwal(ctx, u, day, tanggal)

	toko := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM store WHERE id_store = ?", u.Teks("id_store"))

	omset := d.jumlah(ctx, "SELECT SUM(totalorder) AS total FROM sales_data WHERE operator = ? AND status NOT IN ('cancel')", u.Teks("phone_number"))
	transaksi := d.jumlah(ctx, "SELECT SUM(totalorder) AS totalod FROM sales_data WHERE id_store = ? AND status NOT IN ('cancel') AND date >= ? AND date <= ?",
		u.Teks("id_store"), tanggal[:7]+"-01", tanggal[:7]+"-31")
	order := d.jumlah(ctx, "SELECT SUM(amount) AS amounts FROM sales WHERE id_store = ? AND status NOT IN ('cancel') AND date >= ? AND date <= ?",
		u.Teks("id_store"), tanggal[:7]+"-01", tanggal[:7]+"-31")

	hasil := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM users WHERE id_session = ?", u.Teks("id_session"))
	if len(hasil) == 0 {
		balas.KirimPasangan(w,
			balas.Field("status", "true"),
			balas.Field("errCode", "02"),
			balas.Field("msg", "no data"),
		)
		return
	}

	data := make([]balas.Objek, 0, len(hasil))
	for _, x := range hasil {
		var position any
		if len(grup.Nilai) > 0 {
			position = grup.Teks("name")
		}
		data = append(data, balas.Objek{
			balas.Field("full_name", x.Teks("full_name")),
			balas.Field("address", x.Teks("address")),
			balas.Field("email", x.Teks("email")),
			balas.Field("phone_number", x.Teks("phone_number")),
			balas.Field("key", x.Teks("id_session")),
			balas.Field("afiliasi", x.NilaiJSON("afiliasi")),
			balas.Field("omset", omset),
			balas.Field("saldo", ""),
			balas.Field("subdomain", alamat.Basis(r)+"/office/geten/profile/verify.php?key="),
			balas.Field("point", ""),
			balas.Field("transaksi", transaksi),
			balas.Field("order", order),
			balas.Field("type", tipe),
			balas.Field("system_point", setting.NilaiJSON("point_system")),
			balas.Field("img", alamat.Geten(r)+"/images/foto/"+x.Teks("img")),
			balas.Field("signup", nil),
			balas.Field("name_store", toko.Teks("name_store")),
			balas.Field("id_staff", u.Teks("id_staff")),
			balas.Field("level", level),
			balas.Field("position", position),
			balas.Field("date", tanggal),
			balas.Field("absensi", startHour+" s/d "+finishHour),
		})
	}

	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("data", data),
	)
}

// jadwal returns the start and finish hours of the day. The PHP source picks
// the shift rows first and falls back to the weekly schedule, and it keeps
// that order: a swapped shift uses the schedule of the other staff member.
func (d *DataAkun) jadwal(ctx context.Context, u tabel.Baris, day, tanggal string) (string, string) {
	tukar := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM ubah_jadwal WHERE staff = ? AND date = ?", u.Teks("phone_number"), tanggal)
	if len(tukar) > 0 {
		tj := tukar[0]
		usertukar := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM users WHERE phone_number = ?", tj.Teks("staff2"))
		jamKerja := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM jam_kerja WHERE staff = ? AND date = ? LIMIT 1", tj.Teks("staff2"), tanggal)
		if len(jamKerja.Nilai) > 0 {
			return jamKerja.Teks("start_hour"), jamKerja.Teks("finish_hour")
		}
		minggu := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM days WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", usertukar.Teks("id_jenis_absensi"), day)
		return minggu.Teks("start_working"), minggu.Teks("finish_working")
	}

	minggu := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM days WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", u.Teks("id_jenis_absensi"), day)
	if len(minggu.Nilai) > 0 {
		return minggu.Teks("start_working"), minggu.Teks("finish_working")
	}
	jamKerja := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM jam_kerja WHERE staff = ? AND date = ? LIMIT 1", u.Teks("phone_number"), tanggal)
	return jamKerja.Teks("start_hour"), jamKerja.Teks("finish_hour")
}

// jumlah returns the sum of a query, or the number 0 when the sum is empty.
func (d *DataAkun) jumlah(ctx context.Context, kueri string, args ...any) any {
	var nilai sql.NullString
	if err := d.DB.QueryRowContext(ctx, kueri, args...).Scan(&nilai); err != nil {
		return 0
	}
	if !nilai.Valid || nilai.String == "" {
		return 0
	}
	return nilai.String
}

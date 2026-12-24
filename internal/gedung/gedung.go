package gedung

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/tabel"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type Gedung struct {
	DB *sql.DB
}

// Daftar answers GET /geten/kelas/listgedung.php: the buildings with the
// children of each of them and the pickups of one event.
func (g *Gedung) Daftar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")
	id := r.URL.Query().Get("id")
	tanggal := waktu.Sekarang().Format("2006-01-02")

	if !g.adaPengguna(ctx, key) {
		kirimTidakDitemukan(w)
		return
	}

	toko := tabel.SemuaBaris(ctx, g.DB, "SELECT * FROM store ORDER BY id_store ASC")
	if len(toko) == 0 {
		kirimTidakAda(w)
		return
	}

	event := tabel.SatuBaris(ctx, g.DB, "SELECT * FROM event WHERE id_event = ?", id)

	data := make([]balas.Objek, 0, len(toko))
	for _, x := range toko {
		musrif := g.musrif(ctx, x.Teks("id_store"))
		data = append(data, balas.Objek{
			balas.Field("id_asrama", x.Teks("id_store")),
			balas.Field("nama_asrama", x.Teks("name_store")),
			balas.Field("jumlah_santri", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM siswa WHERE id_store = ? AND status = 'Aktiv'", x.Teks("id_store"))),
			balas.Field("musrif", musrif),
			balas.Field("date", tanggal),
			balas.Field("status", event.NilaiJSON("name_event")),
			balas.Field("dijemput", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM penjemputan WHERE status = 'Sudah Dijemput' AND id_event = ? AND id_jenis_asrama = ?", id, x.Teks("id_store"))),
			balas.Field("dikembalikan", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM penjemputan WHERE status = 'Sudah Dikembalikan' AND id_event = ? AND id_jenis_asrama = ?", id, x.Teks("id_store"))),
		})
	}

	kirimSukses(w, data)
}

// DaftarAsrama answers GET /geten/kelas/listgedungasrama.php: the buildings
// with the attendance of the children of each of them.
func (g *Gedung) DaftarAsrama(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")
	tanggal := waktu.Sekarang().Format("2006-01-02")

	if !g.adaPengguna(ctx, key) {
		kirimTidakDitemukan(w)
		return
	}

	toko := tabel.SemuaBaris(ctx, g.DB, "SELECT * FROM store ORDER BY id_store ASC")
	if len(toko) == 0 {
		kirimTidakAda(w)
		return
	}

	data := make([]balas.Objek, 0, len(toko))
	for _, x := range toko {
		musrif := g.musrif(ctx, x.Teks("id_store"))
		data = append(data, balas.Objek{
			balas.Field("id_asrama", x.Teks("id_store")),
			balas.Field("nama_asrama", x.Teks("name_store")),
			balas.Field("jumlah_santri", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM siswa WHERE id_store = ? AND status = 'Aktiv'", x.Teks("id_store"))),
			balas.Field("musrif", musrif),
			balas.Field("date", tanggal),
			balas.Field("status", nil),
			balas.Field("dijemput", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM absensi_asrama WHERE status = 'Ada' AND date = ? AND id_jenis_asrama = ?", tanggal, x.Teks("id_store"))),
			balas.Field("dikembalikan", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM absensi_asrama WHERE status = 'Tidak Ada' AND date = ? AND id_jenis_asrama = ?", tanggal, x.Teks("id_store"))),
		})
	}

	kirimSukses(w, data)
}

// DaftarPresensi answers GET /geten/kelas/listgedungpresensi.php: the types of
// dormitory with the attendance of the children of each of them.
func (g *Gedung) DaftarPresensi(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")
	tanggal := waktu.Sekarang().Format("2006-01-02")

	if !g.adaPengguna(ctx, key) {
		kirimTidakDitemukan(w)
		return
	}

	jenis := tabel.SemuaBaris(ctx, g.DB, "SELECT * FROM jenis_asrama ORDER BY id_jenis_asrama ASC")
	if len(jenis) == 0 {
		kirimTidakAda(w)
		return
	}

	data := make([]balas.Objek, 0, len(jenis))
	for _, x := range jenis {
		asrama := tabel.SatuBaris(ctx, g.DB, "SELECT * FROM asrama WHERE id_jenis_asrama = ?", x.Teks("id_jenis_asrama"))
		musrif := tabel.SatuBaris(ctx, g.DB, "SELECT * FROM users WHERE phone_number = ?", asrama.Teks("staff"))
		data = append(data, balas.Objek{
			balas.Field("id_asrama", x.Teks("id_jenis_asrama")),
			balas.Field("nama_asrama", x.Teks("name_jenis_asrama")),
			balas.Field("jumlah_santri", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM siswa WHERE id_jenis_asrama = ? AND status = 'Aktiv'", x.Teks("id_jenis_asrama"))),
			balas.Field("musrif", musrif.NilaiJSON("full_name")),
			balas.Field("date", tanggal),
			balas.Field("status", nil),
			balas.Field("dijemput", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM absensi_asrama WHERE status = 'Ada' AND date = ? AND id_jenis_asrama = ?", tanggal, x.Teks("id_jenis_asrama"))),
			balas.Field("dikembalikan", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM absensi_asrama WHERE status = 'Tidak Ada' AND date = ? AND id_jenis_asrama = ?", tanggal, x.Teks("id_jenis_asrama"))),
		})
	}

	kirimSukses(w, data)
}

// DaftarKelas answers GET /geten/kelas/listgedungkelas.php: the buildings with
// the number of classes of each of them.
func (g *Gedung) DaftarKelas(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")
	tanggal := waktu.Sekarang().Format("2006-01-02")

	if !g.adaPengguna(ctx, key) {
		kirimTidakDitemukan(w)
		return
	}

	toko := tabel.SemuaBaris(ctx, g.DB, "SELECT * FROM store ORDER BY id_store ASC")
	if len(toko) == 0 {
		kirimTidakAda(w)
		return
	}

	data := make([]balas.Objek, 0, len(toko))
	for _, x := range toko {
		musrif := g.musrif(ctx, x.Teks("id_store"))
		data = append(data, balas.Objek{
			balas.Field("id_asrama", x.Teks("id_store")),
			balas.Field("nama_asrama", x.Teks("name_store")),
			balas.Field("jumlah_santri", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM siswa WHERE id_store = ? AND status = 'Aktiv'", x.Teks("id_store"))),
			balas.Field("musrif", musrif),
			balas.Field("date", tanggal),
			balas.Field("status", nil),
			balas.Field("dijemput", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM kelas WHERE id_jenis_asrama = ?", x.Teks("id_store"))),
			balas.Field("dikembalikan", tabel.HitungBaris(ctx, g.DB, "SELECT * FROM absensi_asrama WHERE status = 'Tidak Ada' AND date = ? AND id_jenis_asrama = ?", tanggal, x.NilaiJSON("id_jenis_asrama"))),
		})
	}

	kirimSukses(w, data)
}

// DaftarMakan answers GET /geten/kelas/listgedungmakan.php: the buildings with
// the canteen attendance of the children of each of them.
func (g *Gedung) DaftarMakan(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")
	awal := r.URL.Query().Get("awal")

	if !g.adaPengguna(ctx, key) {
		kirimTidakDitemukan(w)
		return
	}

	toko := tabel.SemuaBaris(ctx, g.DB, "SELECT * FROM store ORDER BY id_store ASC")
	if len(toko) == 0 {
		kirimTidakAda(w)
		return
	}

	data := make([]balas.Objek, 0, len(toko))
	for _, x := range toko {
		musrif := g.musrif(ctx, x.Teks("id_store"))
		jumlahSantri, santriAda := tabel.HitungBarisOK(ctx, g.DB, "SELECT * FROM siswa WHERE id_store = ? AND status = 'Aktiv'", x.Teks("id_store"))
		absenPagi, pagiAda := tabel.HitungBarisOK(ctx, g.DB, "SELECT * FROM absensi_makan WHERE status = 'hadir' AND jenis = 'pagi' AND id_jenis_asrama = ? AND date = ?", x.Teks("id_store"), awal)
		absenSiang, siangAda := tabel.HitungBarisOK(ctx, g.DB, "SELECT * FROM absensi_makan WHERE status = 'hadir' AND jenis = 'siang' AND id_jenis_asrama = ? AND date = ?", x.Teks("id_store"), awal)
		absenMalam, malamAda := tabel.HitungBarisOK(ctx, g.DB, "SELECT * FROM absensi_makan WHERE status = 'hadir' AND jenis = 'malam' AND id_jenis_asrama = ? AND date = ?", x.Teks("id_store"), awal)
		data = append(data, balas.Objek{
			balas.Field("id_asrama", x.Teks("id_store")),
			balas.Field("nama_asrama", x.Teks("name_store")),
			balas.Field("jumlah_santri", nilaiHitung(jumlahSantri, santriAda)),
			balas.Field("musrif", musrif),
			balas.Field("date", awal),
			balas.Field("absenpagi", nilaiHitung(absenPagi, pagiAda)),
			balas.Field("tidakabsenpagi", jumlahSantri-absenPagi),
			balas.Field("absensiang", nilaiHitung(absenSiang, siangAda)),
			balas.Field("tidakabsensiang", jumlahSantri-absenSiang),
			balas.Field("absenmalam", nilaiHitung(absenMalam, malamAda)),
			balas.Field("tidakabsenmalam", jumlahSantri-absenMalam),
		})
	}

	kirimSukses(w, data)
}

// musrif returns the name of the staff member in charge of one dormitory
// type, or null when there is none.
func (g *Gedung) musrif(ctx context.Context, idJenisAsrama string) any {
	asrama := tabel.SatuBaris(ctx, g.DB, "SELECT * FROM asrama WHERE id_jenis_asrama = ?", idJenisAsrama)
	pengguna := tabel.SatuBaris(ctx, g.DB, "SELECT * FROM users WHERE phone_number = ?", asrama.Teks("staff"))
	return pengguna.NilaiJSON("full_name")
}

func (g *Gedung) adaPengguna(ctx context.Context, key string) bool {
	return len(tabel.SemuaBaris(ctx, g.DB, "SELECT * FROM users WHERE id_session = ?", key)) > 0
}

// nilaiHitung keeps the null of PHP 7.4, where a failed query leaves
// mysqli_num_rows() empty.
func nilaiHitung(jumlah int, ok bool) any {
	if !ok {
		return nil
	}
	return jumlah
}

func kirimSukses(w http.ResponseWriter, data []balas.Objek) {
	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("data", data),
	)
}

func kirimTidakAda(w http.ResponseWriter) {
	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "02"),
		balas.Field("msg", "no data"),
	)
}

func kirimTidakDitemukan(w http.ResponseWriter) {
	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "00"),
		balas.Field("msg", "User Not Found"),
	)
}

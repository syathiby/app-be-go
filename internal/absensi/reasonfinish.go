package absensi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/syathiby/app-be-go/internal/aktivitas"
	"github.com/syathiby/app-be-go/internal/waktu"
)

func (a *Absensi) ReasonFinish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	key := r.PostFormValue("key")
	alasan := trimPHP(r.PostFormValue("alasan"))

	sekarang := waktu.Sekarang()
	jam := sekarang.Format("15:04")
	hari := HariIndonesia(sekarang)

	catatan := aktivitas.Catatan{
		Event:    "absen_pulang_alasan",
		Endpoint: "reasonfinish.php",
	}

	if key == "" {
		a.balas(w, r, catatan, "false", "02", "Sesi tidak valid")
		return
	}

	akun, err := a.ambilPengguna(ctx, key)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if akun == nil {
		a.balas(w, r, catatan, "false", "00", "User Not Found")
		return
	}

	catatan.PhoneNumber = akun.PhoneNumber
	catatan.User = akun.Master
	catatan.IDStore = akun.IDStore

	if alasan == "" {
		a.balas(w, r, catatan, "false", "02", "Alasan wajib diisi")
		return
	}

	idAbsensi, ada, err := a.barisAbsenTerakhir(ctx, akun.PhoneNumber, "logout")
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if !ada {
		a.balas(w, r, catatan, "false", "02", "Data absen pulang tidak ditemukan")
		return
	}

	if _, err := a.DB.ExecContext(ctx, `UPDATE attendance SET alasan = ?
		WHERE id_attendance = ? AND name_attendance = 'logout'`, alasan, idAbsensi); err != nil {
		a.balas(w, r, catatan, "false", "02", "Gagal menyimpan alasan, coba lagi")
		return
	}

	if a.Pengirim != nil {
		judul := "Absensi Sukses"
		pesan := "Absens Pulang Pada hari " + hari + " jam " + jam +
			" telah sukses, status: Pulang sebelum waktunya dengan alasan: " + alasan
		a.Pengirim.Kirim(ctx, akun.Token, judul, pesan, "")
	}

	a.balas(w, r, catatan, "true", "01", "Success")
}

func (a *Absensi) barisAbsenTerakhir(ctx context.Context, staf, jenis string) (int64, bool, error) {
	batas := waktu.Sekarang().AddDate(0, 0, -2).Format("2006-01-02")
	var idAbsensi int64
	err := a.DB.QueryRowContext(ctx, `SELECT id_attendance FROM attendance
		WHERE staff = ? AND name_attendance = ? AND date >= ?
		ORDER BY date DESC, hour DESC, id_attendance DESC LIMIT 1`, staf, jenis, batas).Scan(&idAbsensi)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return idAbsensi, true, nil
}

func trimPHP(v string) string {
	return strings.Trim(v, " \t\n\r\x00\x0B")
}

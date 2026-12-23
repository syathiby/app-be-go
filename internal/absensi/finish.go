package absensi

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/aktivitas"
	"github.com/syathiby/app-be-go/internal/waktu"
)

func (a *Absensi) Finish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	query := r.URL.Query()
	key := query.Get("key")
	telepon := query.Get("phone_number")

	sekarang := a.waktuSelesai(r)
	tanggal := sekarang.Format("2006-01-02")
	jam := sekarang.Format("15:04")
	hari := HariIndonesia(sekarang)

	catatan := aktivitas.Catatan{
		Event:    "absen_keluar",
		Endpoint: "finish.php",
	}

	akun, guru, err := a.akunSesi(ctx, key)
	if err != nil {
		a.balas(w, r, catatan, "true", "99", "Query error: "+err.Error())
		return
	}

	if akun != nil && akun.TanpaAbsen {
		a.balas(w, r, catatan, "false", "04", "Akun ini tidak memiliki kewajiban absen")
		return
	}

	if akun == nil {
		a.balas(w, r, catatan, "true", "00", "User Not Found")
		return
	}

	catatan.PhoneNumber = akun.PhoneNumber
	catatan.User = akun.Master
	catatan.IDStore = akun.IDStore

	ada, err := a.pegawaiAda(ctx, telepon)
	if err != nil {
		a.balas(w, r, catatan, "true", "99", "Query error: "+err.Error())
		return
	}
	if !ada {
		a.balas(w, r, catatan, "true", "02", "no data")
		return
	}

	selesai, err := a.logoutSudahAda(ctx, telepon, tanggal)
	if err != nil {
		a.balas(w, r, catatan, "true", "99", "Query error: "+err.Error())
		return
	}

	status := "ontime"
	statusText := "Tepat Waktu"
	errCode := "01"
	msg := "Success"

	if selesai {
		errCode = "02"
		msg = "Gagal, Pegawai Sudah Selesai Absen"
	} else {
		status, statusText, err = a.statusKeluar(ctx, akun, guru, hari, jam)
		if err != nil {
			a.balas(w, r, catatan, "true", "99", "Query error: "+err.Error())
			return
		}
		if err = a.simpanLogout(ctx, telepon, tanggal, jam, status, akun.Master); err != nil {
			log.Printf("finish: simpan absensi keluar gagal: %v", err)
		}
	}

	if a.Pengirim != nil {
		judul := "Absensi Keluar Sukses"
		pesan := "Absensi keluar Pada hari " + hari + " jam " + jam + " telah sukses dilakukan, status: " + statusText
		a.Pengirim.Kirim(ctx, key, judul, pesan, "")
	}

	_, _ = a.DB.ExecContext(ctx, `UPDATE users SET login = '0' WHERE phone_number = ?`, akun.PhoneNumber)

	a.balas(w, r, catatan, "true", errCode, msg)
}

func (a *Absensi) akunSesi(ctx context.Context, key string) (*Pengguna, string, error) {
	akun, err := a.ambilPengguna(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if akun == nil && key == "" {
		akun, err = a.ambilPenggunaSesiKosong(ctx)
		if err != nil {
			return nil, "", err
		}
	}
	if akun == nil {
		return nil, "", nil
	}
	guru, err := a.ambilGuru(ctx, key)
	if err != nil {
		return nil, "", err
	}
	return akun, guru, nil
}

func (a *Absensi) ambilPenggunaSesiKosong(ctx context.Context) (*Pengguna, error) {
	var p Pengguna
	var master, nama, token sql.NullString
	var idStore, idJenis, tanpaAbsen, kinerja sql.NullInt64
	err := a.DB.QueryRowContext(ctx, `SELECT phone_number, id_session, master, id_store,
		id_jenis_absensi, tanpa_absen, kinerja, full_name, token FROM users WHERE id_session = '' LIMIT 1`).
		Scan(&p.PhoneNumber, &p.IDSession, &master, &idStore, &idJenis, &tanpaAbsen, &kinerja, &nama, &token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Master = master.String
	p.Nama = nama.String
	p.IDStore = int(idStore.Int64)
	p.IDJenisAbsensi = int(idJenis.Int64)
	p.TanpaAbsen = tanpaAbsen.Int64 != 0
	p.Kinerja = int(kinerja.Int64)
	p.Token = strings.TrimSpace(token.String)
	return &p, nil
}

func (a *Absensi) ambilGuru(ctx context.Context, key string) (string, error) {
	var guru sql.NullString
	err := a.DB.QueryRowContext(ctx, `SELECT guru FROM users WHERE id_session = ? LIMIT 1`, key).Scan(&guru)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return guru.String, nil
}

func (a *Absensi) pegawaiAda(ctx context.Context, telepon string) (bool, error) {
	var jumlah int
	err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE phone_number = ?`, telepon).Scan(&jumlah)
	if err != nil {
		return false, err
	}
	return jumlah > 0, nil
}

func (a *Absensi) logoutSudahAda(ctx context.Context, staf, tanggal string) (bool, error) {
	var jumlah int
	err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attendance
		WHERE staff = ? AND date = ? AND name_attendance = 'logout'`, staf, tanggal).Scan(&jumlah)
	if err != nil {
		return false, err
	}
	return jumlah > 0, nil
}

func (a *Absensi) statusKeluar(ctx context.Context, akun *Pengguna, guru, hari, jam string) (string, string, error) {
	batas := ""
	if guru == "YES" {
		finishHour, err := a.ambilFinishHourJadwalMengajar(ctx, akun.PhoneNumber, hari)
		if err != nil {
			return "", "", err
		}
		if finishHour == "14:10" {
			batas = "14:10:00"
		} else {
			batas = "12:30:00"
		}
	} else {
		finishWorking, err := a.ambilFinishWorkingHariKerja(ctx, akun.Master, akun.IDStore, hari)
		if err != nil {
			return "", "", err
		}
		batas = finishWorking
	}
	if strings.Compare(jam+":00", batas) < 0 {
		return "before the time", "Pulang sebelum waktunya", nil
	}
	return "ontime", "Tepat Waktu", nil
}

func (a *Absensi) ambilFinishHourJadwalMengajar(ctx context.Context, staf, hari string) (string, error) {
	var finishHour sql.NullString
	err := a.DB.QueryRowContext(ctx, `SELECT finish_hour FROM timetable
		WHERE staff = ? AND name_days = ? ORDER BY finish_hour DESC LIMIT 1`, staf, hari).Scan(&finishHour)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return finishHour.String, nil
}

func (a *Absensi) ambilFinishWorkingHariKerja(ctx context.Context, master string, idStore int, hari string) (string, error) {
	var finishWorking sql.NullString
	err := a.DB.QueryRowContext(ctx, `SELECT finish_working FROM days
		WHERE user = ? AND id_store = ? AND name_days = ? ORDER BY id_days LIMIT 1`, master, idStore, hari).Scan(&finishWorking)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return finishWorking.String, nil
}

func (a *Absensi) simpanLogout(ctx context.Context, staf, tanggal, jam, status, master string) error {
	_, err := a.DB.ExecContext(ctx, `INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, distance, user)
		VALUES (?, ?, ?, '', '', '', 'logout', ?, 0, ?)`, staf, tanggal, jam, status, master)
	return err
}

func (a *Absensi) waktuSelesai(r *http.Request) time.Time {
	sekarang := waktu.Sekarang()
	if !(a.AppDebug || a.AppDebugTime) {
		return sekarang
	}
	if !ipLokalAtauPrivat(alamatPeer(r)) {
		return sekarang
	}
	mentah := strings.TrimSpace(r.URL.Query().Get("debug_now"))
	if mentah == "" && r.Method == http.MethodPost {
		mentah = strings.TrimSpace(r.PostFormValue("debug_now"))
	}
	if mentah == "" {
		mentah = strings.TrimSpace(a.AppDebugNow)
	}
	if mentah == "" {
		return sekarang
	}
	for _, format := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if parsed, err := time.ParseInLocation(format, mentah, waktu.Jakarta()); err == nil {
			return parsed
		}
	}
	return sekarang
}

func alamatPeer(r *http.Request) string {
	peer := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(peer); err == nil {
		return host
	}
	return peer
}

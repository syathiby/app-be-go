package absensi

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/waktu"
)

type Jadwal struct {
	Mulai      string
	MulaiJam   string
	Selesai    string
	SelesaiJam string
}

func (a *Absensi) ambilPengguna(ctx context.Context, key string) (*Pengguna, error) {
	if key == "" {
		return nil, nil
	}
	row := a.DB.QueryRowContext(ctx, `SELECT phone_number, id_session, master, id_store,
		id_jenis_absensi, tanpa_absen, kinerja, full_name, token FROM users WHERE id_session = ? LIMIT 1`, key)

	var p Pengguna
	var master, nama sql.NullString
	var idStore sql.NullInt64
	var idJenis sql.NullInt64
	var tanpaAbsen sql.NullInt64
	var kinerja sql.NullInt64
	var token sql.NullString
	err := row.Scan(&p.PhoneNumber, &p.IDSession, &master, &idStore, &idJenis, &tanpaAbsen, &kinerja, &nama, &token)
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

func (a *Absensi) ambilGedung(ctx context.Context, tipe string) (*Gedung, error) {
	row := a.DB.QueryRowContext(ctx, `SELECT id_jenis_asrama, name_jenis_asrama, location, area_login
		FROM jenis_asrama WHERE id_jenis_asrama = ? LIMIT 1`, tipe)

	var g Gedung
	var lokasi sql.NullString
	var area sql.NullString
	err := row.Scan(&g.IDJenisAsrama, &g.Nama, &lokasi, &area)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	g.Location = lokasi.String
	g.AreaLoginText = strings.TrimSpace(area.String)
	if nilai, err := strconv.ParseFloat(g.AreaLoginText, 64); err == nil {
		g.AreaLogin = nilai
	}
	return &g, nil
}

func (a *Absensi) ambilJadwal(ctx context.Context, user *Pengguna, today, hari string) (*Jadwal, error) {
	var staffPengganti string
	err := a.DB.QueryRowContext(ctx, `SELECT staff2 FROM ubah_jadwal WHERE staff = ? AND date = ? LIMIT 1`,
		user.PhoneNumber, today).Scan(&staffPengganti)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if staffPengganti != "" {
		j, err := a.jamKerja(ctx, staffPengganti, today)
		if err != nil {
			return nil, err
		}
		return j, nil
	}

	j, err := a.hariKerja(ctx, user.IDJenisAbsensi, hari)
	if err != nil {
		return nil, err
	}
	if j != nil {
		return j, nil
	}
	return a.jamKerja(ctx, user.PhoneNumber, today)
}

func (a *Absensi) hariKerja(ctx context.Context, idJenis int, hari string) (*Jadwal, error) {
	row := a.DB.QueryRowContext(ctx, `SELECT start_working, finish_working FROM days
		WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1`, idJenis, hari)

	var j Jadwal
	var mulai, selesai sql.NullString
	err := row.Scan(&mulai, &selesai)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	j.Mulai = mulai.String
	j.Selesai = selesai.String
	return &j, nil
}

func (a *Absensi) jamKerja(ctx context.Context, staff, today string) (*Jadwal, error) {
	row := a.DB.QueryRowContext(ctx, `SELECT start_hour, finish_hour FROM jam_kerja
		WHERE staff = ? AND date = ? LIMIT 1`, staff, today)

	var j Jadwal
	var mulai, selesai sql.NullString
	err := row.Scan(&mulai, &selesai)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	j.MulaiJam = mulai.String
	j.SelesaiJam = selesai.String
	return &j, nil
}

func (a *Absensi) sesiAktif(ctx context.Context, staff string, now time.Time) (string, bool, error) {
	batas := now.AddDate(0, 0, -2).Format("2006-01-02")
	row := a.DB.QueryRowContext(ctx, `SELECT date, hour, sesi FROM attendance
		WHERE staff = ? AND name_attendance = 'login' AND date >= ?
		ORDER BY date DESC, hour DESC LIMIT 1`, staff, batas)

	var tanggal sql.NullTime
	var jam, sesi string
	var sesiNull sql.NullString
	err := row.Scan(&tanggal, &jam, &sesiNull)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	sesi = strings.TrimSpace(sesiNull.String)
	tanggalTeks := tanggalAbsensi(tanggal)

	if loginBasi(tanggalTeks, jam, now) {
		return "", false, nil
	}

	ada, err := a.sudahLogout(ctx, staff, tanggalTeks, sesi)
	if err != nil {
		return "", false, err
	}
	return sesi, !ada, nil
}

func tanggalAbsensi(nilai sql.NullTime) string {
	if !nilai.Valid {
		return ""
	}
	return nilai.Time.In(waktu.Jakarta()).Format("2006-01-02")
}

func loginBasi(tanggal, jam string, now time.Time) bool {
	if strings.TrimSpace(tanggal) == "" {
		return false
	}
	masuk, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(tanggal+" "+jam), waktu.Jakarta())
	if err != nil {
		return false
	}
	sekarang := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), 0, 0, waktu.Jakarta())
	return sekarang.Sub(masuk) > 18*time.Hour
}

func (a *Absensi) sudahLogout(ctx context.Context, staff, tanggal, sesi string) (bool, error) {
	var ada int
	var err error
	if sesi != "" {
		err = a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attendance
			WHERE staff = ? AND name_attendance = 'logout' AND sesi = ? LIMIT 1`, staff, sesi).Scan(&ada)
	} else {
		err = a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attendance
			WHERE staff = ? AND name_attendance = 'logout' AND date = ? LIMIT 1`, staff, tanggal).Scan(&ada)
	}
	if err != nil {
		return false, err
	}
	return ada > 0, nil
}

func (a *Absensi) hitungSesiHariIni(ctx context.Context, staff, today string) (int, error) {
	var jml int
	err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attendance
		WHERE staff = ? AND date = ? AND name_attendance = 'login'`, staff, today).Scan(&jml)
	if err != nil {
		return 0, err
	}
	return jml, nil
}

func (a *Absensi) statusLogoutTerakhir(ctx context.Context, staff, today string) (string, error) {
	var status sql.NullString
	err := a.DB.QueryRowContext(ctx, `SELECT status FROM attendance
		WHERE staff = ? AND date = ? AND name_attendance = 'logout'
		ORDER BY id_attendance DESC LIMIT 1`, staff, today).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(status.String), nil
}

func (a *Absensi) ambilPegawai(ctx context.Context, nama string) (string, string, string, error) {
	var groupID sql.NullString
	err := a.DB.QueryRowContext(ctx, `SELECT group_id FROM employees WHERE name = ? AND perizinan = 'YA' LIMIT 1`, nama).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		err = a.DB.QueryRowContext(ctx, `SELECT group_id FROM employees WHERE name = ? AND type = 'Pimpinan' LIMIT 1`, nama).Scan(&groupID)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", "", err
	}

	pegawai := "YES"
	var tipe sql.NullString
	err2 := a.DB.QueryRowContext(ctx, `SELECT type FROM employees WHERE name = ? AND type = 'pengabdian' LIMIT 1`, nama).Scan(&tipe)
	if err2 == nil && strings.EqualFold(strings.TrimSpace(tipe.String), "pengabdian") {
		pegawai = "NO"
	}

	group := strings.TrimSpace(groupID.String)
	parent := ""
	if group != "" {
		var parentID sql.NullString
		err3 := a.DB.QueryRowContext(ctx, `SELECT parent_group_id FROM employees WHERE group_id = ? LIMIT 1`, group).Scan(&parentID)
		if err3 == nil {
			parent = strings.TrimSpace(parentID.String)
		}
	}
	return pegawai, parent, group, nil
}

func (a *Absensi) bobotKinerja(ctx context.Context, idJenis int) (int, bool, error) {
	var bobot int
	err := a.DB.QueryRowContext(ctx, `SELECT bobot FROM jenis_kinerja WHERE id_jenis_kinerja = ? LIMIT 1`, idJenis).Scan(&bobot)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return bobot, true, nil
}

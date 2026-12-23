package absensi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/aktivitas"
	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type PermintaanPulang struct {
	Key       string `json:"key"`
	Latitude  string `json:"latitude"`
	Longitude string `json:"longitude"`
	Device    string `json:"device"`
	Lokasi    string `json:"lokasi"`
}

func (a *Absensi) Pulang(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req PermintaanPulang
	_ = json.NewDecoder(r.Body).Decode(&req)

	key := strings.TrimSpace(req.Key)
	latitude := phpFloat(req.Latitude)
	longitude := phpFloat(req.Longitude)
	wifiMode := math.Abs(latitude) < 0.000001 && math.Abs(longitude) < 0.000001

	now := waktu.Sekarang()
	today := now.Format("2006-01-02")
	jam := now.Format("15:04")
	hari := HariIndonesia(now)

	catatan := aktivitas.Catatan{
		Event:     "absen_pulang",
		Endpoint:  "logout.php",
		Latitude:  req.Latitude,
		Longitude: req.Longitude,
	}

	user, err := a.ambilPengguna(ctx, key)
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}
	if user != nil && user.TanpaAbsen {
		balas.Kirim(w, "false", "04", "Akun ini tidak memiliki kewajiban absen")
		return
	}

	if user == nil {
		catatan.Result = "ditolak"
		catatan.Reason = "Sesi tidak dikenal (User Not Found)"
		aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
		balas.Kirim(w, "true", "00", "User Not Found")
		return
	}

	catatan.PhoneNumber = user.PhoneNumber
	catatan.User = user.Master
	catatan.IDStore = user.IDStore

	sesiID, sesiAktif, err := a.sesiAktif(ctx, user.PhoneNumber, now)
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}

	sudahLogoutHariIni := false
	adaSesiTertinggal := false
	if !sesiAktif {
		sudahLogoutHariIni, err = a.sudahLogoutHariIni(ctx, user.PhoneNumber, today)
		if err != nil {
			balas.Kirim(w, "true", "99", "Query error: "+err.Error())
			return
		}
		adaSesiTertinggal, err = a.sesiTertinggal(ctx, user.PhoneNumber, now)
		if err != nil {
			balas.Kirim(w, "true", "99", "Query error: "+err.Error())
			return
		}
	}

	gedung, err := a.ambilGedung(ctx, strings.TrimSpace(req.Lokasi))
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}

	jarak := 0
	if !wifiMode {
		if gedung == nil {
			catatan.Result = "ditolak"
			catatan.Reason = fmt.Sprintf("Lokasi kantor tidak dikenal (lokasi=%s)", req.Lokasi)
			aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
			balas.Kirim(w, "true", "01", "Absensi gagal, lokasi kantor tidak dikenali. Hubungi admin.",
				balas.Field("data", map[string]any{"status": "nodistance"}))
			return
		}
		if gedung.Location != "" {
			bagian := strings.Split(gedung.Location, ",")
			if len(bagian) == 2 {
				jarak = int(math.Round(JarakMeter(phpFloat(bagian[0]), phpFloat(bagian[1]), latitude, longitude)))
			}
		}
		if float64(jarak) >= gedung.AreaLogin {
			catatan.Result = "ditolak"
			catatan.Reason = fmt.Sprintf("Lokasi terlalu jauh dari kantor (%dm >= %sm)", jarak, gedung.AreaLoginText)
			catatan.Distance = &jarak
			aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
			balas.Kirim(w, "true", "01", "Absensi gagal, Lokasi Anda terlalu jauh dari kantor",
				balas.Field("data", map[string]any{"status": "nodistance"}))
			return
		}
	}

	if !sesiAktif {
		pesan := "Gagal, Anda belum melakukan absen masuk"
		statusGagal := "nologin"
		if sudahLogoutHariIni {
			pesan = "Gagal, Anda sudah absen pulang hari ini"
			statusGagal = "noneed"
		} else if adaSesiTertinggal {
			pesan = "Absen masuk Anda yang belum ditutup sudah lewat batas waktu. Silakan pakai Absen Pulang Susulan"
			statusGagal = "susulan"
		}
		catatan.Result = "ditolak"
		catatan.Reason = pesan
		aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)
		balas.Kirim(w, "true", "01", pesan,
			balas.Field("data", map[string]any{"status": statusGagal}))
		return
	}

	jadwal, err := a.ambilJadwalPulang(ctx, user, today, hari)
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}
	selesai := jadwal.Selesai
	if selesai == "" {
		selesai = jadwal.SelesaiJam
	}

	pegawai, parentGroup, groupID, err := a.ambilPegawai(ctx, user.PhoneNumber)
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}

	status := "ontime"
	idKinerja := 4
	if jam < selesai {
		status = "before the time"
		idKinerja = 3
	}

	bobot, ada, err := a.bobotKinerja(ctx, idKinerja)
	if err == nil && ada {
		bobotTerakhir := user.Kinerja + bobot
		_, _ = a.DB.ExecContext(ctx, `UPDATE users SET kinerja = ? WHERE phone_number = ?`, bobotTerakhir, user.PhoneNumber)
		_, _ = a.DB.ExecContext(ctx, `INSERT INTO laporan_kinerja
			(staff, date, hour, id_jenis_kinerja, bobot, bobot_terakhir, status, id_store, id_groups)
			VALUES (?, ?, ?, ?, ?, ?, '0', ?, ?)`,
			user.PhoneNumber, today, jam, idKinerja, bobot, bobotTerakhir, user.IDStore, groupID)
	}

	lokasiType := ""
	if gedung != nil {
		lokasiType = gedung.Nama
	}

	logPush := ""
	if status == "ontime" && a.Pengirim != nil {
		judul := "Absensi Keluar Sukses"
		pesan := "Absen keluar Pada hari " + hari + " jam " + jam + " telah sukses dilakukan, status: Tepat Waktu"
		if a.Pengirim.Kirim(ctx, user.Token, judul, pesan, "") {
			logPush = "1"
		}
	}

	res, err := a.DB.ExecContext(ctx, `INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, status, distance,
		 id_divisi, id_subdivisi, id_unitdivisi, log, pegawai, type, sesi, user)
		VALUES (?, ?, ?, ?, ?, ?, 'logout', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.PhoneNumber, today, jam, req.Latitude, req.Longitude, req.Device, status, jarak,
		parentGroup, groupID, groupID, logPush, pegawai, lokasiType, sesiID, user.Master)
	if err != nil {
		balas.Kirim(w, "true", "99", "Insert error: "+err.Error())
		return
	}
	idAbsensi, err := res.LastInsertId()
	if err != nil {
		idAbsensi = 0
	}

	_, _ = a.DB.ExecContext(ctx, `UPDATE users SET login = '0' WHERE phone_number = ?`, user.PhoneNumber)

	catatan.Result = "sukses"
	catatan.Distance = &jarak
	catatan.IDAttendance = &idAbsensi
	aktivitas.Catat(ctx, a.DB, r, a.DaftarWifiIP, catatan)

	balas.Kirim(w, "true", "01", "Success",
		balas.Field("data", map[string]any{"status": status}))
}

func (a *Absensi) sudahLogoutHariIni(ctx context.Context, staff, today string) (bool, error) {
	var ada int
	err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attendance
		WHERE staff = ? AND date = ? AND name_attendance = 'logout' LIMIT 1`, staff, today).Scan(&ada)
	if err != nil {
		return false, err
	}
	return ada > 0, nil
}

func (a *Absensi) sesiTertinggal(ctx context.Context, staff string, now time.Time) (bool, error) {
	batas := now.AddDate(0, 0, -7).Format("2006-01-02")
	rows, err := a.DB.QueryContext(ctx, `SELECT date, hour, sesi FROM attendance
		WHERE staff = ? AND name_attendance = 'login' AND date >= ?
		ORDER BY date DESC, hour DESC LIMIT 10`, staff, batas)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var tanggal sql.NullTime
		var jam string
		var sesiNull sql.NullString
		if err := rows.Scan(&tanggal, &jam, &sesiNull); err != nil {
			return false, err
		}
		if !loginBasi(tanggalAbsensi(tanggal), jam, now) {
			continue
		}
		ada, err := a.sudahLogout(ctx, staff, tanggalAbsensi(tanggal), strings.TrimSpace(sesiNull.String))
		if err != nil {
			return false, err
		}
		if !ada {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (a *Absensi) ambilJadwalPulang(ctx context.Context, user *Pengguna, today, hari string) (*Jadwal, error) {
	var staffPengganti string
	err := a.DB.QueryRowContext(ctx, `SELECT staff2 FROM ubah_jadwal WHERE staff = ? AND date = ? LIMIT 1`,
		user.PhoneNumber, today).Scan(&staffPengganti)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if strings.TrimSpace(staffPengganti) != "" {
		j, err := a.jamKerja(ctx, staffPengganti, today)
		if err != nil {
			return nil, err
		}
		if j != nil {
			return j, nil
		}
		var jenisPengganti int
		err2 := a.DB.QueryRowContext(ctx, `SELECT id_jenis_absensi FROM users WHERE phone_number = ? LIMIT 1`,
			staffPengganti).Scan(&jenisPengganti)
		if err2 != nil && !errors.Is(err2, sql.ErrNoRows) {
			return nil, err2
		}
		if jenisPengganti != 0 {
			j, err := a.hariKerja(ctx, jenisPengganti, hari)
			if err != nil {
				return nil, err
			}
			if j != nil {
				return j, nil
			}
		}
		return &Jadwal{}, nil
	}

	j, err := a.hariKerja(ctx, user.IDJenisAbsensi, hari)
	if err != nil {
		return nil, err
	}
	if j != nil {
		return j, nil
	}
	j, err = a.jamKerja(ctx, user.PhoneNumber, today)
	if err != nil {
		return nil, err
	}
	if j == nil {
		return &Jadwal{}, nil
	}
	return j, nil
}

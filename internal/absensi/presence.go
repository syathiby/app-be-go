package absensi

import (
	"bytes"
	"context"
	"crypto/md5"
	"database/sql"
	"encoding/hex"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/aktivitas"
	"github.com/syathiby/app-be-go/internal/balasan"
)

type jadwalPresence struct {
	Ada   bool
	Mulai string
}

func (a *Absensi) Presence(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	endpoint := "presence.php"

	mentah, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(mentah))

	form, adaBerkas := parsingForm(r)

	key := strings.TrimSpace(formValue(form, "key"))
	latMentah := formValue(form, "latitude")
	lonMentah := formValue(form, "longitude")
	mock := formValue(form, "mock")
	tipe := strings.TrimSpace(formValue(form, "type"))

	latitude := phpFloat(latMentah)
	longitude := phpFloat(lonMentah)
	wifiMode := math.Abs(latitude) < 0.000001 && math.Abs(longitude) < 0.000001

	if adaBerkas {
		if strings.TrimSpace(a.PHPBaseURL) == "" {
			log.Printf("peringatan: unggahan foto absen tidak disimpan, API_GO_PHP_BASE_URL belum diisi")
		} else {
			a.teruskanKePHP(w, r, mentah)
			return
		}
	}

	now := a.waktuEffective(r)
	today := now.Format("2006-01-02")
	jam := now.Format("15:04")
	hari := HariIndonesia(now)

	catatan := aktivitas.Catatan{
		Event:        "absen_masuk",
		Endpoint:     endpoint,
		Latitude:     latMentah,
		Longitude:    lonMentah,
		MockLocation: mock == "true" || mock == "1",
	}
	if wifiMode {
		ip, _ := aktivitas.ClientIP(r)
		catatan.WifiPondok = aktivitas.IPWiFiPondok(ip, a.DaftarWifiIP)
	}

	user, err := a.ambilPengguna(ctx, key)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if user != nil && user.TanpaAbsen {
		a.balas(w, r, catatan, "false", "04", "Akun ini tidak memiliki kewajiban absen")
		return
	}

	staff := ""
	idJenis := 0
	master := ""
	idStore := 0
	if user != nil {
		staff = user.PhoneNumber
		idJenis = user.IDJenisAbsensi
		master = user.Master
		idStore = user.IDStore
		catatan.PhoneNumber = user.PhoneNumber
		catatan.User = user.Master
		catatan.IDStore = user.IDStore
	}

	if !(mock == "false" || wifiMode) {
		a.balas(w, r, catatan, "true", "00", "Tidak Bisa Absen, Lokasi Anda terdeteksi palsu")
		return
	}

	jadwal, err := a.jadwalPresence(ctx, staff, idJenis, today, hari)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if !jadwal.Ada {
		a.balas(w, r, catatan, "true", "00",
			"Tidak Bisa Absen, Tidak ada jadwal kerja untuk "+hari+". Minta admin mengisi Jenis Absensi di menu Data Pegawai.")
		return
	}

	gedung, err := a.ambilGedung(ctx, tipe)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	namaGedung := ""
	areaLogin := ""
	if gedung != nil {
		namaGedung = gedung.Nama
		areaLogin = gedung.AreaLoginText
	}

	jarak := 0
	if !wifiMode {
		latGedung, lonGedung := 0.0, 0.0
		if gedung != nil && gedung.Location != "" {
			bagian := strings.Split(gedung.Location, ",")
			latGedung = phpFloat(bagian[0])
			if len(bagian) > 1 {
				lonGedung = phpFloat(bagian[1])
			}
		}
		jarak = int(math.Round(JarakMeter(latGedung, lonGedung, latitude, longitude)))
		if bandingAngkaTeks(jarak, areaLogin) {
			a.balas(w, r, catatan, "true", "00",
				"Presensi di "+namaGedung+" gagal, Lokasi Anda terlalu jauh dari kantor")
			return
		}
	}

	jumlahSesi, err := a.hitungSesiHariIni(ctx, staff, today)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	if jumlahSesi > 0 {
		adaLogout, err := a.sudahLogoutHariIni(ctx, staff, today)
		if err != nil {
			a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
			return
		}
		if adaLogout {
			a.balas(w, r, catatan, "true", "00",
				"Anda sudah melakukan absen masuk dan absen keluar hari ini. Absen berikutnya bisa dilakukan besok.")
			return
		}
		a.balas(w, r, catatan, "true", "00",
			"Anda sudah absen masuk hari ini. Silakan lakukan absen keluar terlebih dahulu.")
		return
	}

	_, _ = a.DB.ExecContext(ctx, `UPDATE users SET login = '1' WHERE phone_number = ?`, staff)

	toleransi, err := a.toleransiToko(ctx, idStore)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}
	batas := batasToleransi(jadwal.Mulai, toleransi)

	var status *string
	var idKinerja int
	var statusTeks string
	if jam+":00" <= batas {
		nilStatus := "ontime"
		status = &nilStatus
		idKinerja = 1
		statusTeks = "Tepat Waktu"
	} else if jam+":00" > jadwal.Mulai+":00" {
		nilStatus := "late"
		status = &nilStatus
		idKinerja = 2
		statusTeks = "Telat"
	}

	pegawai, parentGroup, groupID, err := a.ambilPegawai(ctx, staff)
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Query error: "+err.Error())
		return
	}

	logPush := ""
	if status != nil {
		bobot, ada, err := a.bobotKinerja(ctx, idKinerja)
		if err == nil && ada {
			bobotTerakhir := 0
			if user != nil {
				bobotTerakhir = user.Kinerja + bobot
			} else {
				bobotTerakhir = bobot
			}
			_, _ = a.DB.ExecContext(ctx, `UPDATE users SET kinerja = ? WHERE phone_number = ?`, bobotTerakhir, staff)
			_, _ = a.DB.ExecContext(ctx, `INSERT INTO laporan_kinerja
				(staff, date, hour, id_jenis_kinerja, bobot, bobot_terakhir, status, id_store, id_groups)
				VALUES (?, ?, ?, ?, ?, ?, '0', ?, ?)`,
				staff, today, jam, idKinerja, bobot, bobotTerakhir, idStore, groupID)
		}
		if a.Pengirim != nil {
			judul := "Presensi Masuk Sukses"
			pesan := "Presensi Masuk Pada hari " + hari + " jam " + jam + " telah sukses dilakukan, status: " + statusTeks
			if a.Pengirim.Kirim(ctx, tokenPengguna(user), judul, pesan, "") {
				logPush = "1"
			}
		}
	}

	sesi := idAcak(7)[:13]
	perangkat := md5UTC("021504")
	folder := now.Format("01-02-06-15")

	var statusDB any
	if status != nil {
		statusDB = *status
	}

	res, err := a.DB.ExecContext(ctx, `INSERT INTO attendance
		(staff, date, hour, latitude, longitude, device, name_attendance, user, id_divisi, id_subdivisi,
		 id_unitdivisi, status, folder, distance, log, pegawai, type, sesi, id_store, img)
		VALUES (?, ?, ?, ?, ?, ?, 'login', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		staff, today, jam, latMentah, lonMentah, perangkat, master, parentGroup, groupID, groupID,
		statusDB, folder, jarak, logPush, pegawai, namaGedung, sesi, idStore, "comp_")
	if err != nil {
		a.balas(w, r, catatan, "false", "99", "Insert error: "+err.Error())
		return
	}
	idAbsensi, err := res.LastInsertId()
	if err != nil {
		idAbsensi = 0
	}

	catatan.IDAttendance = &idAbsensi
	catatan.Distance = &jarak

	var dataStatus any
	if status != nil {
		dataStatus = *status
	}
	a.balas(w, r, catatan, "true", "01", "Success",
		balas.Field("data", map[string]any{"status": dataStatus}))
}

func tokenPengguna(user *Pengguna) string {
	if user == nil {
		return ""
	}
	return user.Token
}

func parsingForm(r *http.Request) (map[string][]string, bool) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			return map[string][]string{}, false
		}
		adaBerkas := false
		if r.MultipartForm != nil {
			for _, daftar := range r.MultipartForm.File {
				for _, berkas := range daftar {
					if strings.TrimSpace(berkas.Filename) != "" {
						adaBerkas = true
					}
				}
			}
		}
		return r.Form, adaBerkas
	}
	_ = r.ParseForm()
	return r.Form, false
}

func (a *Absensi) teruskanKePHP(w http.ResponseWriter, r *http.Request, mentah []byte) {
	tujuan := strings.TrimRight(a.PHPBaseURL, "/") + "/geten/attendance/presence.php"
	req, err := http.NewRequestWithContext(r.Context(), r.Method, tujuan, bytes.NewReader(mentah))
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}
	if v := r.Header.Get("Content-Type"); v != "" {
		req.Header.Set("Content-Type", v)
	}
	if v := r.Header.Get("Accept"); v != "" {
		req.Header.Set("Accept", v)
	}
	if strings.TrimSpace(a.PHPHost) != "" {
		req.Host = a.PHPHost
	}
	client := a.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		balas.Kirim(w, "true", "99", "Query error: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(res.StatusCode)
	_, _ = w.Write(data)
}

func (a *Absensi) jadwalPresence(ctx context.Context, staff string, idJenis int, today, hari string) (jadwalPresence, error) {
	var jumlahTukar int
	err := a.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM ubah_jadwal WHERE staff = ? AND date = ?`, staff, today).Scan(&jumlahTukar)
	if err != nil {
		return jadwalPresence{}, err
	}

	if jumlahTukar > 0 {
		var staffPengganti string
		_ = a.DB.QueryRowContext(ctx, `SELECT staff2 FROM ubah_jadwal WHERE staff = ? AND date = ? LIMIT 1`, staff, today).Scan(&staffPengganti)
		jamPengganti, err := a.jamKerja(ctx, staffPengganti, today)
		if err != nil {
			return jadwalPresence{}, err
		}
		if jamPengganti != nil && jamPengganti.MulaiJam != "" {
			return jadwalPresence{Ada: true, Mulai: jamPengganti.MulaiJam}, nil
		}
		var jenisPengganti int
		_ = a.DB.QueryRowContext(ctx, `SELECT id_jenis_absensi FROM users WHERE phone_number = ? LIMIT 1`, staffPengganti).Scan(&jenisPengganti)
		hariPengganti, err := a.hariKerja(ctx, jenisPengganti, hari)
		if err != nil {
			return jadwalPresence{}, err
		}
		if hariPengganti != nil {
			return jadwalPresence{Ada: true, Mulai: hariPengganti.Mulai}, nil
		}
		return jadwalPresence{}, nil
	}

	hariKerja, err := a.hariKerja(ctx, idJenis, hari)
	if err != nil {
		return jadwalPresence{}, err
	}
	if hariKerja != nil {
		return jadwalPresence{Ada: true, Mulai: hariKerja.Mulai}, nil
	}

	jamKerja, err := a.jamKerja(ctx, staff, today)
	if err != nil {
		return jadwalPresence{}, err
	}
	if jamKerja != nil {
		return jadwalPresence{Ada: true, Mulai: jamKerja.MulaiJam}, nil
	}
	return jadwalPresence{}, nil
}

func (a *Absensi) toleransiToko(ctx context.Context, idStore int) (string, error) {
	var toleransi sql.NullString
	err := a.DB.QueryRowContext(ctx, `SELECT tolerance FROM store WHERE id_store = ? LIMIT 1`, idStore).Scan(&toleransi)
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}
	return strings.TrimSpace(toleransi.String), nil
}

func batasToleransi(mulai, toleransi string) string {
	menit, err := strconv.Atoi(strings.TrimSpace(toleransi))
	if err != nil {
		menit = 0
	}
	dasar, ok := parseJam(mulai)
	if !ok {
		return ""
	}
	return dasar.Add(time.Duration(menit) * time.Minute).Format("15:04:05")
}

func parseJam(nilai string) (time.Time, bool) {
	nilai = strings.TrimSpace(nilai)
	if nilai == "" {
		return time.Time{}, false
	}
	for _, format := range []string{"15:04:05", "15:04"} {
		if parsed, err := time.ParseInLocation(format, nilai, time.UTC); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func md5UTC(format string) string {
	sum := md5.Sum([]byte(time.Now().UTC().Format(format)))
	return hex.EncodeToString(sum[:])
}

func bandingAngkaTeks(angka int, teks string) bool {
	teks = strings.TrimSpace(teks)
	if teks == "" {
		return true
	}
	if nilai, err := strconv.ParseFloat(teks, 64); err == nil {
		return float64(angka) >= nilai
	}
	return strconv.Itoa(angka) >= teks
}

package datastaff

import (
	"context"
	"database/sql"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/absensi"
	"github.com/syathiby/app-be-go/internal/alamat"
	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/otentikasi"
	"github.com/syathiby/app-be-go/internal/tabel"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type DataStaff struct {
	DB *sql.DB
}

type entriGrup struct {
	FullName    any `json:"full_name"`
	PhoneNumber any `json:"phone_number"`
}

type entriStaff struct {
	FullName    any `json:"full_name"`
	City        any `json:"city"`
	Address     any `json:"address"`
	Email       any `json:"email"`
	Level       any `json:"level"`
	Master      any `json:"master"`
	PhoneNumber any `json:"phone_number"`
	Key         any `json:"key"`
	Salary      any `json:"salary"`
	Commission  any `json:"commission"`
	Allowance   any `json:"allowance"`
	Piece       any `json:"piece"`
	IDStore     any `json:"id_store"`
	NameStore   any `json:"name_store"`
	TotalWork   any `json:"total_work"`
	WorkProcces any `json:"work_procces"`
	WorkFinish  any `json:"work_finish"`
	WorkPaid    any `json:"work_paid"`
	Position    any `json:"position"`
	Type        any `json:"type"`
	Img         any `json:"img"`
	DateUpdate  any `json:"date_update"`
}

type entriAbsensi struct {
	IDAttendance   any `json:"id_attendance"`
	Staff          any `json:"staff"`
	Date           any `json:"date"`
	Hour           any `json:"hour"`
	Location       any `json:"location"`
	Device         any `json:"device"`
	Status         any `json:"status"`
	Img            any `json:"img"`
	NameStaff      any `json:"name_staff"`
	Attandence     any `json:"attandence"`
	Job            any `json:"job"`
	Workhour       any `json:"workhour"`
	Timeattand     any `json:"timeattand"`
	During         any `json:"during"`
	Late           any `json:"late"`
	Done           any `json:"done"`
	Locationfinish any `json:"locationfinish"`
	Distance       any `json:"distance"`
	Overtime       any `json:"overtime"`
	Overtime2      any `json:"overtime2"`
}

func (d *DataStaff) cariPengguna(ctx context.Context, key string) (*otentikasi.Pengguna, bool) {
	if key != "" {
		pengguna, err := otentikasi.Cari(ctx, d.DB, key)
		if err != nil || pengguna == nil {
			return nil, false
		}
		return pengguna, true
	}

	baris := tabel.SemuaBaris(ctx, d.DB, "SELECT phone_number, id_session, master, id_store, id_jenis_absensi, full_name FROM users WHERE id_session = ''")
	if len(baris) == 0 {
		return nil, false
	}
	b := baris[0]
	return &otentikasi.Pengguna{
		PhoneNumber:    b.Teks("phone_number"),
		IDSession:      b.Teks("id_session"),
		Master:         b.Teks("master"),
		IDStore:        bulat(b.Teks("id_store")),
		IDJenisAbsensi: bulat(b.Teks("id_jenis_absensi")),
		Nama:           b.Teks("full_name"),
	}, true
}

func (d *DataStaff) Setting(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")

	pengguna, ada := d.cariPengguna(ctx, key)
	if !ada {
		balas.Kirim(w, "true", "00", "User Not Found")
		return
	}

	toko := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM store WHERE id_store = ?", pengguna.IDStore)

	grupID := ""
	pegawaiIzin := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND perizinan = 'YA'", pengguna.PhoneNumber)
	if len(pegawaiIzin) > 0 {
		grupID = pegawaiIzin[0].Teks("group_id")
	} else {
		pimpinan := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", pengguna.PhoneNumber)
		if len(pimpinan) > 0 {
			grupID = pimpinan[0].Teks("group_id")
		}
	}
	grup := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM groups WHERE id = ?", grupID)

	pimpinan := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", pengguna.PhoneNumber)
	jumlahIzin := len(pimpinan)
	semuaAkses := 0
	grupPimpinan := ""
	if jumlahIzin > 0 {
		semuaAkses = bulat(pimpinan[0].Teks("semua_akses"))
		grupPimpinan = pimpinan[0].Teks("group_id")
	}

	var kueri string
	var args []any
	switch {
	case jumlahIzin > 0 && semuaAkses == 1:
		kueri = "SELECT *, MIN(group_id) as group_id FROM employees WHERE type NOT IN ('Pengabdian') GROUP BY name ORDER BY id ASC"
	case jumlahIzin > 0 && semuaAkses == 0:
		kueri = "SELECT *, MIN(group_id) as group_id FROM employees WHERE group_id = ? OR parent_group_id = ? AND type NOT IN ('Pengabdian') GROUP BY name ORDER BY id ASC"
		args = []any{grupPimpinan, grupPimpinan}
	default:
		kueri = "SELECT * FROM employees AND type NOT IN ('Pengabdian') ORDER BY id ASC"
	}

	hasil := tabel.SemuaBaris(ctx, d.DB, kueri, args...)
	if len(hasil) == 0 {
		balas.Kirim(w, "true", "02", "no data")
		return
	}

	basis := alamat.Geten(r)
	data := []any{}

	if jumlahIzin > 0 && semuaAkses == 1 {
		data = append(data, entriGrup{
			FullName:    "Pegawai di " + toko.Teks("name_store"),
			PhoneNumber: "Undang semua pegawai",
		})
		for _, g := range tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM groups WHERE name NOT IN ('MUDIR','Yayasan') ORDER BY id DESC") {
			data = append(data, entriGrup{
				FullName:    "Semua Pegawai " + g.Teks("name"),
				PhoneNumber: g.Teks("name"),
			})
		}
	} else if jumlahIzin > 0 && semuaAkses == 0 {
		grupTeks := grup.Teks("id")
		for _, g := range tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM groups WHERE id = ? OR parent_group_id = ? ORDER BY id DESC", grupTeks, grupTeks) {
			data = append(data, entriGrup{
				FullName:    g.Teks("name"),
				PhoneNumber: "Undang Semua Pegawai " + g.Teks("name"),
			})
		}
	}

	for _, x := range hasil {
		du := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM users WHERE phone_number = ?", x.Teks("name"))
		t := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM store WHERE id_store = ?", x.Teks("id_store"))

		operator := x.Teks("phone_number")
		totalWork := tabel.HitungBaris(ctx, d.DB, "SELECT * FROM history_job WHERE operator = ? AND status NOT IN ('cancel')", operator)
		workProcces := tabel.HitungBaris(ctx, d.DB, "SELECT * FROM history_job WHERE operator = ? AND status IN ('pending')", operator)
		workFinish := tabel.HitungBaris(ctx, d.DB, "SELECT * FROM history_job WHERE operator = ? AND status IN ('billing', 'process')", operator)
		workPaid := tabel.HitungBaris(ctx, d.DB, "SELECT * FROM history_job WHERE operator = ? AND status IN ('finish')", operator)

		data = append(data, entriStaff{
			FullName:    du.NilaiJSON("full_name"),
			City:        du.NilaiJSON("city"),
			Address:     du.NilaiJSON("address"),
			Email:       du.NilaiJSON("email"),
			Level:       du.NilaiJSON("level"),
			Master:      du.NilaiJSON("master"),
			PhoneNumber: du.NilaiJSON("phone_number"),
			Key:         du.NilaiJSON("id_session"),
			Salary:      du.NilaiJSON("salary_fixed"),
			Commission:  du.NilaiJSON("commission"),
			Allowance:   du.NilaiJSON("allowance"),
			Piece:       du.NilaiJSON("piece"),
			IDStore:     du.NilaiJSON("id_store"),
			NameStore:   t.NilaiJSON("name_store"),
			TotalWork:   totalWork,
			WorkProcces: workProcces,
			WorkFinish:  workFinish,
			WorkPaid:    workPaid,
			Position:    du.NilaiJSON("position"),
			Type:        du.NilaiJSON("pay_per"),
			Img:         basis + "/images/foto/" + x.Teks("img"),
			DateUpdate:  x.NilaiJSON("date_update"),
		})
	}

	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("data", data))
}

func (d *DataStaff) Attendance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")

	sekarang := waktu.Sekarang()
	tanggal := sekarang.Format("2006-01-02")
	jam := sekarang.Format("15:04")

	pengguna, ada := d.cariPengguna(ctx, key)
	if !ada {
		balas.Kirim(w, "true", "00", "User Not Found")
		return
	}

	grupID := ""
	pegawaiIzin := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND perizinan = 'YA'", pengguna.PhoneNumber)
	if len(pegawaiIzin) > 0 {
		grupID = pegawaiIzin[0].Teks("group_id")
	} else {
		pimpinan := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", pengguna.PhoneNumber)
		if len(pimpinan) > 0 {
			grupID = pimpinan[0].Teks("group_id")
		}
	}

	hasil := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM attendance WHERE id_subdivisi = ? AND name_attendance = 'login' AND date >= ? ORDER BY date DESC", grupID, tanggal)
	if len(hasil) == 0 {
		balas.Kirim(w, "true", "02", "no data")
		return
	}

	basis := alamat.Geten(r)
	bulanAwal := sekarang.Format("2006-01") + "-01"
	bulanAkhir := sekarang.Format("2006-01") + "-31"
	data := []any{}

	for _, x := range hasil {
		staff := x.Teks("staff")
		tanggalAbsen := x.Teks("date")

		us := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM users WHERE phone_number = ?", staff)
		hari := hariAbsen(tanggalAbsen)

		jadwal := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM days WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", bulat(us.Teks("id_jenis_absensi")), hari)
		if len(jadwal.Nilai) == 0 {
			jadwal = tabel.SatuBaris(ctx, d.DB, "SELECT * FROM days WHERE user = ? AND id_store = ? AND name_days = ? LIMIT 1", pengguna.Master, pengguna.IDStore, hari)
		}

		toko := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM store WHERE id_store = ? AND status = '0'", us.Teks("id_store"))

		at := tabel.SatuBaris(ctx, d.DB, "SELECT * FROM attendance WHERE staff = ? AND name_attendance = 'login' AND date = ?", staff, tanggalAbsen)
		at2 := tabel.SemuaBaris(ctx, d.DB, "SELECT * FROM attendance WHERE staff = ? AND name_attendance = 'logout' AND date = ?", staff, tanggalAbsen)

		status2 := "-"
		locationFinish := ", "
		last := tanggal + " " + jam
		lastde := "Still Working"
		if len(at2) > 0 {
			if v := at2[0].Teks("status"); v != "" {
				status2 = v
			}
			locationFinish = at2[0].Teks("latitude") + ", " + at2[0].Teks("longitude")
			last = at2[0].Teks("date") + " " + at2[0].Teks("hour")
			lastde = at2[0].Teks("hour") + ":00"
		}

		first := stempel(at.Teks("date") + " " + at.Teks("hour"))
		now := stempel(last)
		diff := now - first
		hour := int64(math.Floor(float64(diff) / 3600))
		minute := diff - hour*3600
		during := strconv.FormatInt(hour, 10) + " hours " + strconv.FormatInt(int64(math.Floor(float64(minute)/60)), 10) + "  minutes"

		firstLate := stempel(tanggalAbsen + " " + jadwal.Teks("start_working"))
		diffLate := first - firstLate
		hourLate := int64(math.Floor(float64(diffLate) / 3600))
		minuteLate := diffLate - hourLate*3600
		lateText := strconv.FormatInt(hourLate, 10) + " jam " + strconv.FormatInt(int64(math.Floor(float64(minuteLate)/60)), 10) + "  menit"

		tolerance := toleransiJadwal(jadwal.Teks("start_working"), toko.Teks("tolerance"))

		statusSimpan := strings.TrimSpace(at.Teks("status"))
		adaJadwal := len(jadwal.Nilai) > 0 && strings.TrimSpace(jadwal.Teks("start_working")) != ""

		late := "-"
		switch {
		case statusSimpan == "late" && adaJadwal:
			late = lateText
		case statusSimpan != "":
			late = "-"
		case adaJadwal && at.Teks("hour") <= tolerance:
			late = "-"
		case adaJadwal:
			late = lateText
		}

		attandence := tabel.HitungBaris(ctx, d.DB, "SELECT * FROM attendance WHERE staff = ? AND date >= ? AND date <= ? AND name_attendance = 'login'", staff, bulanAwal, bulanAkhir)
		job := tabel.HitungBaris(ctx, d.DB, "SELECT * FROM history_job WHERE operator = ? AND date >= ? AND date <= ?", staff, bulanAwal+" 00:00:00", bulanAkhir+" 00:00:00")

		device := any(x.Teks("device"))
		if x.Teks("device") == "" {
			device = 0
		}

		bagian := strings.Split(toko.Teks("location"), ",")
		bujur := ""
		if len(bagian) > 1 {
			bujur = bagian[1]
		}
		jarak := math.Round(hitungJarak(bagian[0], bujur, x.Teks("latitude"), x.Teks("longitude")))
		distances := angkaPHP(jarak) + " Meters Near the office"
		if jarak > 20 {
			distances = angkaPHP(jarak) + " Meters from Office"
		}

		data = append(data, entriAbsensi{
			IDAttendance:   x.NilaiJSON("id_attendance"),
			Staff:          x.NilaiJSON("staff"),
			Date:           x.NilaiJSON("date"),
			Hour:           x.NilaiJSON("hour"),
			Location:       x.Teks("latitude") + ", " + x.Teks("longitude"),
			Device:         device,
			Status:         "hadir",
			Img:            basis + "/images/attandence/" + x.Teks("folder") + "/" + x.Teks("img"),
			NameStaff:      us.Teks("full_name"),
			Attandence:     attandence,
			Job:            job,
			Workhour:       jadwal.NilaiJSON("start_working"),
			Timeattand:     at.Teks("hour") + ":00",
			During:         during,
			Late:           late,
			Done:           lastde,
			Locationfinish: locationFinish,
			Distance:       distances,
			Overtime:       x.NilaiJSON("status"),
			Overtime2:      status2,
		})
	}

	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("data", data))
}

func hariAbsen(tanggal string) string {
	parsed, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(tanggal), waktu.Jakarta())
	if err != nil {
		parsed = time.Unix(0, 0).In(waktu.Jakarta())
	}
	return absensi.HariIndonesia(parsed)
}

func stempel(teks string) int64 {
	teks = strings.TrimSpace(teks)
	if teks == "" {
		return 0
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if parsed, err := time.ParseInLocation(layout, teks, waktu.Jakarta()); err == nil {
			return parsed.Unix()
		}
	}
	return 0
}

func toleransiJadwal(mulai, toleransi string) string {
	jam := gmdate(mulai)
	if jam == "" {
		return ""
	}
	menit := bulat(toleransi)
	parsed, err := time.ParseInLocation("15:04:05", strings.TrimSpace(jam), waktu.Jakarta())
	if err != nil {
		if parsed, err = time.ParseInLocation("15:04", strings.TrimSpace(jam), waktu.Jakarta()); err != nil {
			return ""
		}
	}
	sekarang := waktu.Sekarang()
	dasar := time.Date(sekarang.Year(), sekarang.Month(), sekarang.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), 0, waktu.Jakarta())
	return dasar.Add(time.Duration(menit) * time.Minute).Format("15:04:05")
}

func gmdate(pola string) string {
	if !strings.ContainsAny(pola, "dDjlNSwzWFmMntYyaABghHiIsuveIOPpTZcrUxXR") {
		return pola
	}
	sekarang := waktu.Sekarang().UTC()
	var bangun strings.Builder
	for _, huruf := range pola {
		switch huruf {
		case 'd':
			bangun.WriteString(sekarang.Format("02"))
		case 'j':
			bangun.WriteString(strconv.Itoa(sekarang.Day()))
		case 'H':
			bangun.WriteString(sekarang.Format("15"))
		case 'G':
			bangun.WriteString(strconv.Itoa(sekarang.Hour()))
		case 'h':
			bangun.WriteString(sekarang.Format("03"))
		case 'i':
			bangun.WriteString(sekarang.Format("04"))
		case 's':
			bangun.WriteString(sekarang.Format("05"))
		case 'm':
			bangun.WriteString(sekarang.Format("01"))
		case 'n':
			bangun.WriteString(strconv.Itoa(int(sekarang.Month())))
		case 'Y':
			bangun.WriteString(sekarang.Format("2006"))
		case 'y':
			bangun.WriteString(sekarang.Format("06"))
		case 'D':
			bangun.WriteString(sekarang.Format("Mon"))
		case 'l':
			bangun.WriteString(sekarang.Format("Monday"))
		case 'N':
			bangun.WriteString(strconv.Itoa(int(sekarang.Weekday())))
		case 'S':
			bangun.WriteString(sekarang.Format("MST"))
		case 'w':
			bangun.WriteString(strconv.Itoa(int(sekarang.Weekday())))
		case 'W':
			bangun.WriteString(sekarang.Format("01"))
		case 'z':
			bangun.WriteString(strconv.Itoa(sekarang.YearDay() - 1))
		case 'F':
			bangun.WriteString(sekarang.Format("January"))
		case 'M':
			bangun.WriteString(sekarang.Format("Jan"))
		case 't':
			bangun.WriteString(strconv.Itoa(sekarang.Day()))
		case 'L':
			bangun.WriteString("0")
		case 'a':
			bangun.WriteString(sekarang.Format("PM"))
		case 'A':
			bangun.WriteString(sekarang.Format("PM"))
		case 'g':
			bangun.WriteString(strconv.Itoa(sekarang.Hour() % 12))
		case 'u':
			bangun.WriteString(strconv.FormatInt(sekarang.Unix(), 10))
		case 'v':
			bangun.WriteString(strconv.FormatInt(sekarang.Unix(), 10))
		case 'e':
			bangun.WriteString(sekarang.Format("01"))
		case 'T':
			bangun.WriteString("UTC")
		case 'Z':
			bangun.WriteString(sekarang.Format("-0700"))
		case 'O':
			bangun.WriteString(sekarang.Format("-0700"))
		case 'P':
			bangun.WriteString(sekarang.Format("-07:00"))
		case 'I':
			bangun.WriteString(sekarang.Format("01"))
		case 'c':
			bangun.WriteString(sekarang.Format("2006-01-02T15:04:05Z"))
		case 'r':
			bangun.WriteString(sekarang.Format("Mon, 02 Jan 2006 15:04:05 -0700"))
		case 'p':
			bangun.WriteString(sekarang.Format("PM"))
		case 'x':
			bangun.WriteString(sekarang.Format("15"))
		case 'X':
			bangun.WriteString(strconv.Itoa(sekarang.Hour()))
		default:
			bangun.WriteRune(huruf)
		}
	}
	return bangun.String()
}

func hitungJarak(lat1, lon1, lat2, lon2 string) float64 {
	latitud1 := angka(lat1)
	longitud1 := angka(lon1)
	latitud2 := angka(lat2)
	longitud2 := angka(lon2)

	derajat := func(v float64) float64 { return v * math.Pi / 180 }
	theta := longitud1 - longitud2
	cos := math.Sin(derajat(latitud1))*math.Sin(derajat(latitud2)) +
		math.Cos(derajat(latitud1))*math.Cos(derajat(latitud2))*math.Cos(derajat(theta))
	miles := math.Acos(cos)
	miles = miles * 180 / math.Pi
	miles = miles * 60 * 1.1515
	kilometer := miles * 1.609344
	return kilometer * 1000
}

func angka(v string) float64 {
	v = strings.TrimSpace(v)
	for panjang := len(v); panjang > 0; panjang-- {
		if n, err := strconv.ParseFloat(v[:panjang], 64); err == nil {
			return n
		}
	}
	return 0
}

func bulat(v string) int {
	return tabel.Bulat(v)
}

func angkaPHP(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NAN"
	case math.IsInf(v, 1):
		return "INF"
	case math.IsInf(v, -1):
		return "-INF"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

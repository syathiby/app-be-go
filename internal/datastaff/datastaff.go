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
	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/otentikasi"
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

type baris struct {
	nilai map[string]sql.NullString
}

func (b baris) teks(nama string) string {
	v, ada := b.nilai[nama]
	if !ada || !v.Valid {
		return ""
	}
	return v.String
}

func (b baris) adaNilai(nama string) bool {
	v, ada := b.nilai[nama]
	return ada && v.Valid
}

func (b baris) nilaiJSON(nama string) any {
	if !b.adaNilai(nama) {
		return nil
	}
	return b.teks(nama)
}

func (d *DataStaff) semuaBaris(ctx context.Context, kueri string, args ...any) []baris {
	rows, err := d.DB.QueryContext(ctx, kueri, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()

	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		return nil
	}

	kolom := make([]string, len(tipeKolom))
	tipe := make([]string, len(tipeKolom))
	for i, tc := range tipeKolom {
		kolom[i] = tc.Name()
		tipe[i] = strings.ToUpper(tc.DatabaseTypeName())
	}

	var hasil []baris
	for rows.Next() {
		ruang := make([]sql.NullString, len(kolom))
		waktuKolom := make([]sql.NullTime, len(kolom))
		tujuan := make([]any, len(kolom))
		for i := range kolom {
			if kolomWaktu(tipe[i]) {
				tujuan[i] = &waktuKolom[i]
			} else {
				tujuan[i] = &ruang[i]
			}
		}
		if err := rows.Scan(tujuan...); err != nil {
			return hasil
		}
		item := baris{nilai: make(map[string]sql.NullString, len(kolom))}
		for i, nama := range kolom {
			if kolomWaktu(tipe[i]) {
				if waktuKolom[i].Valid {
					item.nilai[nama] = sql.NullString{String: teksWaktuMySQL(waktuKolom[i].Time, tipe[i]), Valid: true}
				}
				continue
			}
			item.nilai[nama] = ruang[i]
		}
		hasil = append(hasil, item)
	}
	return hasil
}

func kolomWaktu(tipe string) bool {
	switch tipe {
	case "DATE", "DATETIME", "TIMESTAMP":
		return true
	}
	return false
}

func teksWaktuMySQL(t time.Time, tipe string) string {
	if tipe == "DATE" {
		return t.Format("2006-01-02")
	}
	return t.Format("2006-01-02 15:04:05.999999")
}

func (d *DataStaff) satuBaris(ctx context.Context, kueri string, args ...any) baris {
	hasil := d.semuaBaris(ctx, kueri, args...)
	if len(hasil) == 0 {
		return baris{nilai: map[string]sql.NullString{}}
	}
	return hasil[0]
}

func (d *DataStaff) hitungBaris(ctx context.Context, kueri string, args ...any) int {
	var jumlah int
	if err := d.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+kueri+") AS hitungan", args...).Scan(&jumlah); err != nil {
		return 0
	}
	return jumlah
}

func (d *DataStaff) cariPengguna(ctx context.Context, key string) (*otentikasi.Pengguna, bool) {
	if key != "" {
		pengguna, err := otentikasi.Cari(ctx, d.DB, key)
		if err != nil || pengguna == nil {
			return nil, false
		}
		return pengguna, true
	}

	baris := d.semuaBaris(ctx, "SELECT phone_number, id_session, master, id_store, id_jenis_absensi, full_name FROM users WHERE id_session = ''")
	if len(baris) == 0 {
		return nil, false
	}
	b := baris[0]
	return &otentikasi.Pengguna{
		PhoneNumber:    b.teks("phone_number"),
		IDSession:      b.teks("id_session"),
		Master:         b.teks("master"),
		IDStore:        bulat(b.teks("id_store")),
		IDJenisAbsensi: bulat(b.teks("id_jenis_absensi")),
		Nama:           b.teks("full_name"),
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

	toko := d.satuBaris(ctx, "SELECT * FROM store WHERE id_store = ?", pengguna.IDStore)

	grupID := ""
	pegawaiIzin := d.semuaBaris(ctx, "SELECT * FROM employees WHERE name = ? AND perizinan = 'YA'", pengguna.PhoneNumber)
	if len(pegawaiIzin) > 0 {
		grupID = pegawaiIzin[0].teks("group_id")
	} else {
		pimpinan := d.semuaBaris(ctx, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", pengguna.PhoneNumber)
		if len(pimpinan) > 0 {
			grupID = pimpinan[0].teks("group_id")
		}
	}
	grup := d.satuBaris(ctx, "SELECT * FROM groups WHERE id = ?", grupID)

	pimpinan := d.semuaBaris(ctx, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", pengguna.PhoneNumber)
	jumlahIzin := len(pimpinan)
	semuaAkses := 0
	grupPimpinan := ""
	if jumlahIzin > 0 {
		semuaAkses = bulat(pimpinan[0].teks("semua_akses"))
		grupPimpinan = pimpinan[0].teks("group_id")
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

	hasil := d.semuaBaris(ctx, kueri, args...)
	if len(hasil) == 0 {
		balas.Kirim(w, "true", "02", "no data")
		return
	}

	basis := basisGeten(r)
	data := []any{}

	if jumlahIzin > 0 && semuaAkses == 1 {
		data = append(data, entriGrup{
			FullName:    "Pegawai di " + toko.teks("name_store"),
			PhoneNumber: "Undang semua pegawai",
		})
		for _, g := range d.semuaBaris(ctx, "SELECT * FROM groups WHERE name NOT IN ('MUDIR','Yayasan') ORDER BY id DESC") {
			data = append(data, entriGrup{
				FullName:    "Semua Pegawai " + g.teks("name"),
				PhoneNumber: g.teks("name"),
			})
		}
	} else if jumlahIzin > 0 && semuaAkses == 0 {
		grupTeks := grup.teks("id")
		for _, g := range d.semuaBaris(ctx, "SELECT * FROM groups WHERE id = ? OR parent_group_id = ? ORDER BY id DESC", grupTeks, grupTeks) {
			data = append(data, entriGrup{
				FullName:    g.teks("name"),
				PhoneNumber: "Undang Semua Pegawai " + g.teks("name"),
			})
		}
	}

	for _, x := range hasil {
		du := d.satuBaris(ctx, "SELECT * FROM users WHERE phone_number = ?", x.teks("name"))
		t := d.satuBaris(ctx, "SELECT * FROM store WHERE id_store = ?", x.teks("id_store"))

		operator := x.teks("phone_number")
		totalWork := d.hitungBaris(ctx, "SELECT * FROM history_job WHERE operator = ? AND status NOT IN ('cancel')", operator)
		workProcces := d.hitungBaris(ctx, "SELECT * FROM history_job WHERE operator = ? AND status IN ('pending')", operator)
		workFinish := d.hitungBaris(ctx, "SELECT * FROM history_job WHERE operator = ? AND status IN ('billing', 'process')", operator)
		workPaid := d.hitungBaris(ctx, "SELECT * FROM history_job WHERE operator = ? AND status IN ('finish')", operator)

		data = append(data, entriStaff{
			FullName:    du.nilaiJSON("full_name"),
			City:        du.nilaiJSON("city"),
			Address:     du.nilaiJSON("address"),
			Email:       du.nilaiJSON("email"),
			Level:       du.nilaiJSON("level"),
			Master:      du.nilaiJSON("master"),
			PhoneNumber: du.nilaiJSON("phone_number"),
			Key:         du.nilaiJSON("id_session"),
			Salary:      du.nilaiJSON("salary_fixed"),
			Commission:  du.nilaiJSON("commission"),
			Allowance:   du.nilaiJSON("allowance"),
			Piece:       du.nilaiJSON("piece"),
			IDStore:     du.nilaiJSON("id_store"),
			NameStore:   t.nilaiJSON("name_store"),
			TotalWork:   totalWork,
			WorkProcces: workProcces,
			WorkFinish:  workFinish,
			WorkPaid:    workPaid,
			Position:    du.nilaiJSON("position"),
			Type:        du.nilaiJSON("pay_per"),
			Img:         basis + "/images/foto/" + x.teks("img"),
			DateUpdate:  x.nilaiJSON("date_update"),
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
	pegawaiIzin := d.semuaBaris(ctx, "SELECT * FROM employees WHERE name = ? AND perizinan = 'YA'", pengguna.PhoneNumber)
	if len(pegawaiIzin) > 0 {
		grupID = pegawaiIzin[0].teks("group_id")
	} else {
		pimpinan := d.semuaBaris(ctx, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", pengguna.PhoneNumber)
		if len(pimpinan) > 0 {
			grupID = pimpinan[0].teks("group_id")
		}
	}

	hasil := d.semuaBaris(ctx, "SELECT * FROM attendance WHERE id_subdivisi = ? AND name_attendance = 'login' AND date >= ? ORDER BY date DESC", grupID, tanggal)
	if len(hasil) == 0 {
		balas.Kirim(w, "true", "02", "no data")
		return
	}

	basis := basisGeten(r)
	bulanAwal := sekarang.Format("2006-01") + "-01"
	bulanAkhir := sekarang.Format("2006-01") + "-31"
	data := []any{}

	for _, x := range hasil {
		staff := x.teks("staff")
		tanggalAbsen := x.teks("date")

		us := d.satuBaris(ctx, "SELECT * FROM users WHERE phone_number = ?", staff)
		hari := hariAbsen(tanggalAbsen)

		jadwal := d.satuBaris(ctx, "SELECT * FROM days WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", bulat(us.teks("id_jenis_absensi")), hari)
		if len(jadwal.nilai) == 0 {
			jadwal = d.satuBaris(ctx, "SELECT * FROM days WHERE user = ? AND id_store = ? AND name_days = ? LIMIT 1", pengguna.Master, pengguna.IDStore, hari)
		}

		toko := d.satuBaris(ctx, "SELECT * FROM store WHERE id_store = ? AND status = '0'", us.teks("id_store"))

		at := d.satuBaris(ctx, "SELECT * FROM attendance WHERE staff = ? AND name_attendance = 'login' AND date = ?", staff, tanggalAbsen)
		at2 := d.semuaBaris(ctx, "SELECT * FROM attendance WHERE staff = ? AND name_attendance = 'logout' AND date = ?", staff, tanggalAbsen)

		status2 := "-"
		locationFinish := ", "
		last := tanggal + " " + jam
		lastde := "Still Working"
		if len(at2) > 0 {
			if v := at2[0].teks("status"); v != "" {
				status2 = v
			}
			locationFinish = at2[0].teks("latitude") + ", " + at2[0].teks("longitude")
			last = at2[0].teks("date") + " " + at2[0].teks("hour")
			lastde = at2[0].teks("hour") + ":00"
		}

		first := stempel(at.teks("date") + " " + at.teks("hour"))
		now := stempel(last)
		diff := now - first
		hour := int64(math.Floor(float64(diff) / 3600))
		minute := diff - hour*3600
		during := strconv.FormatInt(hour, 10) + " hours " + strconv.FormatInt(int64(math.Floor(float64(minute)/60)), 10) + "  minutes"

		firstLate := stempel(tanggalAbsen + " " + jadwal.teks("start_working"))
		diffLate := first - firstLate
		hourLate := int64(math.Floor(float64(diffLate) / 3600))
		minuteLate := diffLate - hourLate*3600
		lateText := strconv.FormatInt(hourLate, 10) + " jam " + strconv.FormatInt(int64(math.Floor(float64(minuteLate)/60)), 10) + "  menit"

		tolerance := toleransiJadwal(jadwal.teks("start_working"), toko.teks("tolerance"))

		statusSimpan := strings.TrimSpace(at.teks("status"))
		adaJadwal := len(jadwal.nilai) > 0 && strings.TrimSpace(jadwal.teks("start_working")) != ""

		late := "-"
		switch {
		case statusSimpan == "late" && adaJadwal:
			late = lateText
		case statusSimpan != "":
			late = "-"
		case adaJadwal && at.teks("hour") <= tolerance:
			late = "-"
		case adaJadwal:
			late = lateText
		}

		attandence := d.hitungBaris(ctx, "SELECT * FROM attendance WHERE staff = ? AND date >= ? AND date <= ? AND name_attendance = 'login'", staff, bulanAwal, bulanAkhir)
		job := d.hitungBaris(ctx, "SELECT * FROM history_job WHERE operator = ? AND date >= ? AND date <= ?", staff, bulanAwal+" 00:00:00", bulanAkhir+" 00:00:00")

		device := any(x.teks("device"))
		if x.teks("device") == "" {
			device = 0
		}

		bagian := strings.Split(toko.teks("location"), ",")
		bujur := ""
		if len(bagian) > 1 {
			bujur = bagian[1]
		}
		jarak := math.Round(hitungJarak(bagian[0], bujur, x.teks("latitude"), x.teks("longitude")))
		distances := angkaPHP(jarak) + " Meters Near the office"
		if jarak > 20 {
			distances = angkaPHP(jarak) + " Meters from Office"
		}

		data = append(data, entriAbsensi{
			IDAttendance:   x.nilaiJSON("id_attendance"),
			Staff:          x.nilaiJSON("staff"),
			Date:           x.nilaiJSON("date"),
			Hour:           x.nilaiJSON("hour"),
			Location:       x.teks("latitude") + ", " + x.teks("longitude"),
			Device:         device,
			Status:         "hadir",
			Img:            basis + "/images/attandence/" + x.teks("folder") + "/" + x.teks("img"),
			NameStaff:      us.teks("full_name"),
			Attandence:     attandence,
			Job:            job,
			Workhour:       jadwal.nilaiJSON("start_working"),
			Timeattand:     at.teks("hour") + ":00",
			During:         during,
			Late:           late,
			Done:           lastde,
			Locationfinish: locationFinish,
			Distance:       distances,
			Overtime:       x.nilaiJSON("status"),
			Overtime2:      status2,
		})
	}

	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("data", data))
}

func basisGeten(r *http.Request) string {
	skema := "http"
	switch {
	case strings.Contains(r.Header.Get("CF-Visitor"), `"scheme":"https"`):
		skema = "https"
	case strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https"):
		skema = "https"
	case r.TLS != nil:
		skema = "https"
	case portDariHost(r.Host) == "443":
		skema = "https"
	}

	prefix := ""
	if pos := strings.Index(r.URL.Path, "/geten"); pos >= 0 {
		prefix = r.URL.Path[:pos]
	}
	return skema + "://" + r.Host + prefix + "/geten"
}

func portDariHost(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") {
		if pos := strings.LastIndex(host, "]"); pos >= 0 {
			return strings.TrimPrefix(host[pos+1:], ":")
		}
		return ""
	}
	if pos := strings.LastIndex(host, ":"); pos >= 0 {
		return host[pos+1:]
	}
	return ""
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
	return int(angka(v))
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

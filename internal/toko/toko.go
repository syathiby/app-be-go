package toko

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/syathiby/app-be-go/internal/alamat"
	"github.com/syathiby/app-be-go/internal/balasan"
	"github.com/syathiby/app-be-go/internal/tabel"
	"github.com/syathiby/app-be-go/internal/waktu"
)

type Toko struct {
	DB           *sql.DB
	AppDebug     bool
	AppDebugTime bool
	AppDebugNow  string
}

type entriKatalog struct {
	Kode   string
	Bawaan string
	Peran  string
}

// Detail answers GET /geten/settings/detailstore.php: the store data, the
// attendance state of the staff member, the notification counters and the
// menu flags of the home screen.
func (t *Toko) Detail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	key := r.URL.Query().Get("key")

	sekarang := t.waktuSekarang(r)
	tanggal := sekarang.Format("2006-01-02")
	jam := sekarang.Format("15:04")
	day := waktu.HariIndonesia(tanggal)
	yesterday := sekarang.AddDate(0, 0, -1).Format("2006-01-02")
	bulanAwal := sekarang.Format("2006-01") + "-01"
	bulanAkhir := sekarang.AddDate(0, 1, -1).Format("2006-01-02")

	pengguna := tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM users WHERE id_session = ?", key)
	if len(pengguna) == 0 {
		balas.KirimPasangan(w,
			balas.Field("status", "true"),
			balas.Field("errCode", "00"),
			balas.Field("msg", "User Not Found"),
		)
		return
	}
	u := pengguna[0]
	telepon := u.Teks("phone_number")

	master := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM users WHERE phone_number = ?", u.Teks("master"))
	tipe := "free"
	if master.Teks("packages") == "1" {
		tipe = "premium"
	}

	var gid int
	tipePegawai := ""
	pegawai := tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM employees WHERE name = ? AND perizinan = 'YA'", telepon)
	if len(pegawai) > 0 {
		gid = tabel.Bulat(pegawai[0].Teks("group_id"))
		tipePegawai = pegawai[0].Teks("type")
	} else {
		pimpinan := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM employees WHERE name = ? AND type = 'Pimpinan'", telepon)
		gid = tabel.Bulat(pimpinan.Teks("group_id"))
		tipePegawai = pimpinan.Teks("type")
	}
	level := "pengabdian"
	switch tipePegawai {
	case "Anggota":
		level = "staff"
	case "Pimpinan", "Wakil Pimpinan":
		level = "admin"
	}
	grup := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `groups` WHERE id = ?", gid)

	tokoBaris := tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM store WHERE id_store = ? AND status = '0'", u.Teks("id_store"))
	if len(tokoBaris) == 0 {
		balas.KirimPasangan(w,
			balas.Field("status", "true"),
			balas.Field("errCode", "02"),
			balas.Field("msg", "no data"),
		)
		return
	}
	x := tokoBaris[0]

	omset := 0
	if x.AdaNilai("total") && x.Teks("total") != "" {
		omset = tabel.Bulat(x.Teks("total"))
	}

	attendance := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM `attendance` WHERE staff = ? AND date >= ? AND date <= ? AND name_attendance = 'login'", telepon, bulanAwal, bulanAkhir)
	job := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM `history_job` WHERE operator = ? AND date >= ? AND date <= ?", telepon, bulanAwal+" 00:00:00", bulanAkhir+" 00:00:00")

	login := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `attendance` WHERE staff = ? AND name_attendance = 'login' AND date >= ? ORDER BY date DESC, hour DESC LIMIT 1", telepon, yesterday)
	sesi := login.Teks("sesi")
	if sesi != "" && waktu.LoginBasi(login.Teks("date"), login.Teks("hour"), sekarang, 18) {
		sesi = ""
	}

	logoutHour := ""
	logoutDate := ""
	ambil := 0
	if sesi != "" {
		logout := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `attendance` WHERE staff = ? AND name_attendance = 'logout' AND sesi = ? ORDER BY date DESC, hour DESC LIMIT 1", telepon, sesi)
		if len(logout.Nilai) > 0 {
			logoutHour = logout.Teks("hour")
			logoutDate = logout.Teks("date")
			ambil = 1
		}
	}

	absen := "1"
	if sesi != "" && ambil == 0 {
		absen = "0"
	}

	absenSelesai := "0"
	if tabel.HitungBaris(ctx, t.DB, "SELECT id_attendance FROM attendance WHERE staff = ? AND date = ? AND name_attendance = 'login' LIMIT 1", telepon, tanggal) > 0 {
		if tabel.HitungBaris(ctx, t.DB, "SELECT id_attendance FROM attendance WHERE staff = ? AND date = ? AND name_attendance = 'logout' LIMIT 1", telepon, tanggal) > 0 {
			absenSelesai = "1"
		}
	}

	at := login
	atAda := len(at.Nilai) > 0
	if atAda && waktu.LoginBasi(at.Teks("date"), at.Teks("hour"), sekarang, 18) {
		atAda = false
	}

	startHour, finishHour := t.jadwal(ctx, u, day, tanggal)
	notif := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM `history_job` WHERE operator = ? AND status = 'pending'", telepon)

	notifPelanggaran := t.notifPelanggaran(ctx, u, grup)
	notifIzinSantri := t.notifIzinSantri(ctx, u)
	notifIzin := t.notifIzin(ctx, u)
	notifManager := t.notifPengadaan(ctx, u, "pengadaan_wakil_mudir", "SELECT * FROM `pengadaan_data` WHERE status = 'pengajuan'")
	notifMudir := t.notifPengadaan(ctx, u, "pengadaan_mudir", "SELECT * FROM `pengadaan_data` WHERE status = 'disetujui'")
	notifKeuangan := t.notifPengadaan(ctx, u, "pengadaan_keuangan", "SELECT * FROM `pengadaan_data` WHERE status = 'disetujui mudir'")
	notifLogistik := t.notifPengadaan(ctx, u, "pengadaan_logistik", "SELECT * FROM `pengadaan_data` WHERE status IN ('diproses','diorder')")
	notifUKP := t.notifPengadaan(ctx, u, "pengadaanobat_logistik", "SELECT * FROM `permintaanobat_data` WHERE status = 'disetujui'")

	notifPermintaanObat := 0
	if u.Teks("level") == "admin" && u.Teks("position") == "Manager" {
		notifPermintaanObat = tabel.HitungBaris(ctx, t.DB, "SELECT * FROM permintaanobat_data WHERE status = 'pengajuan'")
	}

	meeting := tabel.HitungBaris(ctx, t.DB, "SELECT * FROM `meeting` WHERE meeting_for IN ('Semua Bagian', ?) AND date >= ? AND hour_start >= ?", grup.Teks("name"), tanggal, jam)

	flagGrup := t.flagGrup(ctx, telepon)
	menu := t.menuEfektif(ctx, telepon, flagGrup)
	for _, kmenu := range []string{"kepengasuhan", "kependidikan", "tahfidz", "kerumahtanggaan", "kesehatan", "keuangan", "unitusaha", "permohonan"} {
		if nilai, ada := menu[kmenu]; ada {
			flagGrup[kmenu] = nilai
		}
	}

	during, late := t.durasi(sekarang, tanggal, jam, startHour, at, atAda, logoutDate, logoutHour, x.Teks("tolerance"))

	tertinggal, adaTertinggal := t.sesiTertinggal(ctx, telepon, sekarang)
	var pulangTertinggalDate, pulangTertinggalDay, pulangTertinggalMasuk, pulangTertinggalFinish any
	pulangTertinggal := 0
	if adaTertinggal {
		pulangTertinggal = 1
		pulangTertingguMasukValue := tertinggal.Teks("hour")
		pulangTertinggalMasuk = pulangTertingguMasukValue
		pulangTertinggalDate = tertinggal.Teks("date")
		pulangTertinggalDay = waktu.HariIndonesia(tertinggal.Teks("date"))
		_, jamSelesai, adaJamKerja := t.jamKerja(ctx, u, tertinggal.Teks("date"))
		if adaJamKerja {
			pulangTertinggalFinish = jamSelesai
		} else {
			pulangTertinggalFinish = ""
		}
	}

	var position any
	if grup.Teks("name") != "" {
		position = grup.Teks("name")
	} else if u.Teks("position") != "" {
		position = u.Teks("position")
	} else {
		position = "-"
	}

	var timeattand, timeattandDate, timeattandOut, timeattandOutDate any = "--:--", nil, "--:--", nil
	if atAda && at.Teks("hour") != "" {
		timeattand = at.Teks("hour") + ":00"
		if at.Teks("date") != "" {
			timeattandDate = at.Teks("date")
		}
	}
	if logoutHour != "" {
		timeattandOut = logoutHour + ":00"
		if logoutDate != "" {
			timeattandOutDate = logoutDate
		}
	}

	data := make([]balas.Objek, 0, len(tokoBaris))
	for _, baris := range tokoBaris {
		data = append(data, balas.Objek{
			balas.Field("id_store", baris.Teks("id_store")),
			balas.Field("name_store", baris.Teks("name_store")),
			balas.Field("number_store", baris.Teks("number_store")),
			balas.Field("address", baris.Teks("address")),
			balas.Field("email", baris.Teks("email")),
			balas.Field("nohp", baris.Teks("nohp")),
			balas.Field("tax", baris.Teks("tax")),
			balas.Field("service_charge", baris.Teks("service_charge")),
			balas.Field("saldo", ""),
			balas.Field("point", ""),
			balas.Field("order", ""),
			balas.Field("type", tipe),
			balas.Field("omset", omset),
			balas.Field("level", level),
			balas.Field("position", position),
			balas.Field("shift", baris.Teks("shift")),
			balas.Field("notifikasi_masuk", notifikasiBawaan(baris, "notifikasi_masuk", 3)),
			balas.Field("notifikasi_pulang", notifikasiBawaan(baris, "notifikasi_pulang", 3)),
			balas.Field("initial", nil),
			balas.Field("footer", nil),
			balas.Field("photo", alamat.Geten(r)+"/images/foto/"+u.Teks("img")),
			balas.Field("name_staff", u.Teks("full_name")),
			balas.Field("attandence", attendance),
			balas.Field("job", job),
			balas.Field("today", tanggal+" "+jam),
			balas.Field("workhour", startHour+" s/d "+finishHour),
			balas.Field("timeattand", timeattand),
			balas.Field("timeattand_date", timeattandDate),
			balas.Field("timeattand_out", timeattandOut),
			balas.Field("timeattand_out_date", timeattandOutDate),
			balas.Field("during", during),
			balas.Field("late", late),
			balas.Field("notif", notif),
			balas.Field("notifpelanggaran", notifPelanggaran),
			balas.Field("notifizin", notifIzin),
			balas.Field("notifizinsantri", notifIzinSantri),
			balas.Field("notifmudir", notifMudir),
			balas.Field("notifmanager", notifManager),
			balas.Field("notifkeuangan", notifKeuangan),
			balas.Field("notiflogistik", notifLogistik),
			balas.Field("notifpermintaanobatmanager", notifPermintaanObat),
			balas.Field("notifukp", notifUKP),
			balas.Field("absen", absen),
			balas.Field("absen_selesai", absenSelesai),
			balas.Field("pulang_tertinggal", pulangTertinggal),
			balas.Field("pulang_tertinggal_date", pulangTertinggalDate),
			balas.Field("pulang_tertinggal_day", pulangTertinggalDay),
			balas.Field("pulang_tertinggal_masuk", pulangTertinggalMasuk),
			balas.Field("pulang_tertinggal_finish", pulangTertinggalFinish),
			balas.Field("guru", u.Teks("guru")),
			balas.Field("holiday", baris.Teks("holiday")),
			balas.Field("chat", 0),
			balas.Field("kepengasuhan", flagGrup["kepengasuhan"]),
			balas.Field("kependidikan", flagGrup["kependidikan"]),
			balas.Field("kerumahtanggaan", flagGrup["kerumahtanggaan"]),
			balas.Field("tahfidz", flagGrup["tahfidz"]),
			balas.Field("kesehatan", flagGrup["kesehatan"]),
			balas.Field("permohonan", flagGrup["permohonan"]),
			balas.Field("keuangan", flagGrup["keuangan"]),
			balas.Field("meeting", meeting),
			balas.Field("unitusaha", flagGrup["unitusaha"]),
			balas.Field("admin_utama", menu["admin_utama"]),
			balas.Field("menu_pengadaan", nilaiMenu(menu, "pengadaan", 1)),
			balas.Field("menu_perbaikan", nilaiMenu(menu, "perbaikan", 1)),
			balas.Field("menu_kantin", nilaiMenu(menu, "kantin", 0)),
			balas.Field("admin_kantin", boolAngka(t.bolehUang(ctx, telepon))),
			balas.Field("tanpa_absen", tabel.Bulat(u.Teks("tanpa_absen"))),
		})
	}

	balas.KirimPasangan(w,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("msg", "Success"),
		balas.Field("data", data),
	)
}

// waktuSekarang returns the current time, or the moment the caller asked for
// with debug_now. The PHP source only honours that parameter when the debug
// flag is on and the request comes from the machine itself or a private
// network, and the same rule applies here.
func (t *Toko) waktuSekarang(r *http.Request) time.Time {
	sekarang := waktu.Sekarang()
	if !(t.AppDebug || t.AppDebugTime) {
		return sekarang
	}
	if !waktu.AlamatLokalAtauPrivat(waktu.PeerIP(r)) {
		return sekarang
	}
	mentah := strings.TrimSpace(r.FormValue("debug_now"))
	if mentah == "" {
		mentah = strings.TrimSpace(t.AppDebugNow)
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

// jadwal returns the start and finish hours of the day for the staff member.
func (t *Toko) jadwal(ctx context.Context, u tabel.Baris, day, tanggal string) (string, string) {
	tukar := tabel.SemuaBaris(ctx, t.DB, "SELECT * FROM ubah_jadwal WHERE staff = ? AND date = ?", u.Teks("phone_number"), tanggal)
	if len(tukar) > 0 {
		tj := tukar[0]
		usertukar := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM users WHERE phone_number = ?", tj.Teks("staff2"))
		jamKerja := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `jam_kerja` WHERE staff = ? AND date = ? LIMIT 1", tj.Teks("staff2"), tanggal)
		if len(jamKerja.Nilai) > 0 {
			return jamKerja.Teks("start_hour"), jamKerja.Teks("finish_hour")
		}
		minggu := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `days` WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", usertukar.Teks("id_jenis_absensi"), day)
		return minggu.Teks("start_working"), minggu.Teks("finish_working")
	}

	minggu := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `days` WHERE id_jenis_absensi = ? AND name_days = ? LIMIT 1", u.Teks("id_jenis_absensi"), day)
	if len(minggu.Nilai) > 0 {
		return minggu.Teks("start_working"), minggu.Teks("finish_working")
	}

	jamKerja := tabel.SatuBaris(ctx, t.DB, "SELECT * FROM `jam_kerja` WHERE staff = ? AND date = ? LIMIT 1", u.Teks("phone_number"), tanggal)
	if len(jamKerja.Nilai) > 0 {
		return jamKerja.Teks("start_hour"), jamKerja.Teks("finish_hour")
	}
	return "08:00", "16:00"
}

// durasi returns the working time since the last check-in and the late note.
func (t *Toko) durasi(sekarang time.Time, tanggal, jam, startHour string, at tabel.Baris, atAda bool, logoutDate, logoutHour, toleransi string) (string, string) {
	masuk, masukOke := waktu.ParseTanggalJam(at.Teks("date"), at.Teks("hour"))
	keluar, keluarOke := waktu.ParseTanggalJam(logoutDate, logoutHour)

	selesai, _ := waktu.ParseTanggalJam(tanggal, jam)
	if keluarOke && masukOke && !keluar.Before(masuk) {
		selesai = keluar
	}

	during := "--:--"
	if masukOke {
		selisih := int64(selesai.Sub(masuk).Seconds())
		if selisih < 0 {
			selisih = 0
		}
		jamKerja := floorDiv(selisih, 3600)
		menit := selisih - jamKerja*3600
		during = fmt.Sprintf("%d hours %d  minutes", jamKerja, floorDiv(menit, 60))
	}

	late := "-"
	jamMasuk := ""
	if atAda {
		jamMasuk = at.Teks("hour")
	}
	batas := toleransiMulai(startHour, toleransi)
	if !(jamMasuk <= batas) {
		var selisih int64
		if awal, ok := waktu.ParseTanggalJam(tanggal, startHour); ok {
			if masukOke {
				selisih = int64(masuk.Sub(awal).Seconds())
			} else {
				selisih = -awal.Unix()
			}
		}
		jamTelat := floorDiv(selisih, 3600)
		menitTelat := selisih - jamTelat*3600
		late = fmt.Sprintf("%d hours %d  minutes", jamTelat, floorDiv(menitTelat, 60))
	}
	return during, late
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func toleransiMulai(startHour, toleransi string) string {
	menit := tabel.Bulat(toleransi)
	awal, err := time.ParseInLocation("15:04", strings.TrimSpace(startHour), waktu.Jakarta())
	if err != nil {
		return "00:00:00"
	}
	hasil := awal.Add(time.Duration(menit) * time.Minute)
	return hasil.Format("15:04:05")
}

func notifikasiBawaan(baris tabel.Baris, nama string, bawaan int) int {
	if !baris.AdaNilai(nama) {
		return bawaan
	}
	return tabel.Bulat(baris.Teks(nama))
}

func nilaiMenu(menu map[string]int, kode string, bawaan int) int {
	if nilai, ada := menu[kode]; ada {
		return nilai
	}
	return bawaan
}

func boolAngka(v bool) int {
	if v {
		return 1
	}
	return 0
}

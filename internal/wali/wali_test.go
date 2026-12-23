package wali

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
	"github.com/syathiby/app-be-go/internal/waktu"
)

const (
	teleponUji  = "089999990903"
	teleponLain = "089999990904"
	nisUji      = "9988776603"
)

func TestKontrakWaliDenganPHP(t *testing.T) {
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka database uji: %v", err)
	}
	defer db.Close()
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji belum siap: %s", alasan)
	}

	if err := ujikontrak.BuatAkunUji(db, teleponUji); err != nil {
		t.Fatalf("buat akun uji: %v", err)
	}
	defer ujikontrak.BersihkanAkunUji(db, teleponUji)

	kunci := ujikontrak.MD5(teleponUji)
	idSantri := buatSantriUji(t, db, kunci)
	defer hapusSantriUji(t, db, idSantri)
	buatWaliUji(t, db, teleponUji, kunci, idSantri)
	defer hapusWaliUji(t, db, teleponUji, idSantri)
	idNotifikasi := buatNotifikasiUji(t, db, teleponUji)
	defer hapusNotifikasiUji(t, db, idNotifikasi)

	w := &Wali{DB: db}
	kunciSalah := ujikontrak.MD5("089999999999")

	t.Run("kunci tidak dikenal", func(t *testing.T) {
		isi := fieldsWali(kunciSalah, teleponUji, "anak", nil)
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("kunci tidak dikenal", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("wali tidak terdaftar", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponLain, "anak", nil)
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("wali tidak terdaftar", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("anak", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "anak", nil)
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("anak", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("riwayat", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "riwayat", map[string]string{"id_siswa": strconv.FormatInt(idSantri, 10)})
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("riwayat", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("riwayatSantriLain", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "riwayat", map[string]string{"id_siswa": "999999999"})
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("riwayatSantriLain", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("katalog", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "katalog", nil)
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("katalog", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("batas", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "batas", map[string]string{"id_siswa": strconv.FormatInt(idSantri, 10)})
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("batas", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("batas_set melebihi pondok", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "batas_set", map[string]string{
			"id_siswa": strconv.FormatInt(idSantri, 10),
			"batas":    "999999999",
		})
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("batas_set melebihi pondok", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("aksi tidak dikenal", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "entah", nil)
		php := kirimPHP(t, "wali/kantin.php", isi)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		if err := ujikontrak.Samakan("aksi tidak dikenal", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi daftar", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "list", nil)
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		if err := ujikontrak.Samakan("notifikasi daftar", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("batas_set", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "batas_set", map[string]string{
			"id_siswa": strconv.FormatInt(idSantri, 10),
			"batas":    "50000",
		})
		php := kirimPHP(t, "wali/kantin.php", isi)
		hapusBatasUji(t, db, idSantri)
		jawGo := kirimGo(t, w.Kantin, "wali/kantin.php", isi)
		hapusBatasUji(t, db, idSantri)
		if err := ujikontrak.Samakan("batas_set", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi per minggu", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "list", map[string]string{"week": "0"})
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		if err := ujikontrak.Samakan("notifikasi per minggu", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi belum dibaca", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "unread", nil)
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		if err := ujikontrak.Samakan("notifikasi belum dibaca", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi detail", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "detail", map[string]string{"id": strconv.FormatInt(idNotifikasi, 10)})
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		if err := ujikontrak.Samakan("notifikasi detail", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi detail milik orang lain", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "detail", map[string]string{"id": "1"})
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		if err := ujikontrak.Samakan("notifikasi detail milik orang lain", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi aksi tidak dikenal", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "entah", nil)
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		if err := ujikontrak.Samakan("notifikasi aksi tidak dikenal", php, jawGo); err != nil {
			t.Error(err)
		}
	})

	t.Run("notifikasi tandai dibaca", func(t *testing.T) {
		isi := fieldsWali(kunci, teleponUji, "read", map[string]string{"id": strconv.FormatInt(idNotifikasi, 10)})
		php := kirimPHP(t, "wali/notifikasi.php", isi)
		setelNotifikasiUji(t, db, idNotifikasi)
		jawGo := kirimGo(t, w.Notifikasi, "wali/notifikasi.php", isi)
		setelNotifikasiUji(t, db, idNotifikasi)
		if err := ujikontrak.Samakan("notifikasi tandai dibaca", php, jawGo); err != nil {
			t.Error(err)
		}
	})
}

func fieldsWali(kunci, telepon, act string, tambahan map[string]string) map[string]string {
	isi := map[string]string{
		"key":          kunci,
		"phone_number": telepon,
		"act":          act,
	}
	for nama, nilai := range tambahan {
		isi[nama] = nilai
	}
	return isi
}

func kirimPHP(t *testing.T, path string, isi map[string]string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimPHP(ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   path,
		Fields: isi,
	})
	if err != nil {
		t.Fatalf("kirim php: %v", err)
	}
	return string(data)
}

func kirimGo(t *testing.T, handler http.HandlerFunc, path string, isi map[string]string) string {
	t.Helper()
	_, data, err := ujikontrak.KirimGo(handler, ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   path,
		Fields: isi,
	})
	if err != nil {
		t.Fatalf("kirim go: %v", err)
	}
	return string(data)
}

func buatSantriUji(t *testing.T, db *sql.DB, kunci string) int64 {
	t.Helper()
	var idTemplate int
	if err := db.QueryRow("SELECT id_siswa FROM siswa WHERE status = 'Aktiv' ORDER BY id_siswa DESC LIMIT 1").Scan(&idTemplate); err != nil {
		t.Fatalf("cari template santri: %v", err)
	}
	rows, err := db.Query("SELECT * FROM siswa WHERE id_siswa = ?", idTemplate)
	if err != nil {
		t.Fatalf("baca template santri: %v", err)
	}
	defer rows.Close()
	tipeKolom, err := rows.ColumnTypes()
	if err != nil {
		t.Fatalf("tipe kolom santri: %v", err)
	}
	kolom := make([]string, 0, len(tipeKolom))
	for _, tc := range tipeKolom {
		kolom = append(kolom, tc.Name())
	}
	ruang := make([]any, len(kolom))
	for i := range ruang {
		ruang[i] = new(any)
	}
	if !rows.Next() {
		t.Fatal("template santri kosong")
	}
	if err := rows.Scan(ruang...); err != nil {
		t.Fatalf("scan template santri: %v", err)
	}

	timpa := map[string]any{
		"nis":          nisUji,
		"nama_lengkap": "Uji Kontrak Wali Santri",
		"id_session":   kunci,
		"tabungan":     50000,
		"id_card":      nisUji,
		"status":       "Aktiv",
		"no_wali":      "",
		"phone_number": teleponUji,
		"tahun_ajaran": "2026-2027",
	}

	tanda := make([]string, 0, len(kolom))
	placeholder := make([]string, 0, len(kolom))
	args := make([]any, 0, len(kolom))
	for i, nama := range kolom {
		if nama == "id_siswa" {
			continue
		}
		nilai, ada := timpa[nama]
		if !ada {
			nilai = *(ruang[i].(*any))
		}
		tanda = append(tanda, "`"+nama+"`")
		placeholder = append(placeholder, "?")
		args = append(args, nilai)
	}
	perintah := fmt.Sprintf("INSERT INTO siswa (%s) VALUES (%s)", strings.Join(tanda, ","), strings.Join(placeholder, ","))
	hasil, err := db.Exec(perintah, args...)
	if err != nil {
		t.Fatalf("buat santri uji: %v", err)
	}
	id, err := hasil.LastInsertId()
	if err != nil {
		t.Fatalf("id santri uji: %v", err)
	}
	return id
}

func hapusSantriUji(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	if _, err := db.Exec("DELETE FROM siswa WHERE id_siswa = ?", id); err != nil {
		t.Errorf("hapus santri uji: %v", err)
	}
}

func buatWaliUji(t *testing.T, db *sql.DB, telepon, kunci string, idSantri int64) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO wali_siswa
		(password, full_name, id_store, packages, date, address, email, phone_number, blokir, id_session, img, token, status_pendaftaran)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ujikontrak.MD5("UjiWaliKontrak2026"), "Uji Kontrak Wali", 1, 1,
		waktu.Sekarang().Format("2006-01-02"), "Alamat uji kontrak", "uji.wali.kontrak@example.test",
		telepon, "N", kunci, "", "", "aktif")
	if err != nil {
		t.Fatalf("buat wali uji: %v", err)
	}
	_, err = db.Exec("INSERT INTO siswa_wali (id_siswa, no_wali, hubungan, is_active) VALUES (?, ?, ?, 1)", idSantri, telepon, "Ayah")
	if err != nil {
		t.Fatalf("taut wali Santri uji: %v", err)
	}
}

func hapusWaliUji(t *testing.T, db *sql.DB, telepon string, idSantri int64) {
	t.Helper()
	if _, err := db.Exec("DELETE FROM siswa_wali WHERE id_siswa = ? OR no_wali = ?", idSantri, telepon); err != nil {
		t.Errorf("hapus tautan wali uji: %v", err)
	}
	if _, err := db.Exec("DELETE FROM wali_siswa WHERE phone_number = ?", telepon); err != nil {
		t.Errorf("hapus wali uji: %v", err)
	}
}

func buatNotifikasiUji(t *testing.T, db *sql.DB, telepon string) int64 {
	t.Helper()
	kolom := "user, staff, judul, pesan, source, ref_id, status"
	nilai := "?, ?, ?, ?, ?, ?, 'baru'"
	args := []any{"", telepon, "Uji Kontrak Wali", "Pesan uji kontrak wali", "uji_kontrak", "UJI-KONTRAK-903"}
	if adaKolomNotifikasi(db, "jenis") {
		kolom += ", jenis"
		nilai += ", 'wali'"
	}
	hasil, err := db.Exec("INSERT INTO notifikasi ("+kolom+", created_at) VALUES ("+nilai+", NOW())", args...)
	if err != nil {
		t.Fatalf("buat notifikasi uji: %v", err)
	}
	id, err := hasil.LastInsertId()
	if err != nil {
		t.Fatalf("id notifikasi uji: %v", err)
	}
	return id
}

func hapusNotifikasiUji(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	if _, err := db.Exec("DELETE FROM notifikasi WHERE id = ?", id); err != nil {
		t.Errorf("hapus notifikasi uji: %v", err)
	}
}

func setelNotifikasiUji(t *testing.T, db *sql.DB, id int64) {
	t.Helper()
	if _, err := db.Exec("UPDATE notifikasi SET status = 'baru', read_at = NULL WHERE id = ?", id); err != nil {
		t.Fatalf("reset notifikasi uji: %v", err)
	}
}

func hapusBatasUji(t *testing.T, db *sql.DB, idSantri int64) {
	t.Helper()
	if _, err := db.Exec("DELETE FROM kantin_batas_wali WHERE id_siswa = ?", idSantri); err != nil {
		t.Fatalf("hapus batas uji: %v", err)
	}
}

func adaKolomNotifikasi(db *sql.DB, kolom string) bool {
	rows, err := db.Query("SHOW COLUMNS FROM notifikasi LIKE '" + kolom + "'")
	if err != nil {
		return false
	}
	defer rows.Close()
	return rows.Next()
}

func TestEscapingSamaDenganPHP(t *testing.T) {
	isi := objek{
		bidang{"judul", "a/b"},
		bidang{"pesan", "caf\u00e9 \u2603 <b>&"},
		bidang{"daftar", []objek{objek{{"nama", "santri/1"}}}},
	}
	harapan := `{"judul":"a\/b","pesan":"caf\u00e9 \u2603 <b>&","daftar":[{"nama":"santri\/1"}]}`
	hasil := string(isi.Bytes())
	if hasil != harapan {
		t.Errorf("escaping tidak sama dengan PHP\ndapat: %s\nharap: %s", hasil, harapan)
	}
}

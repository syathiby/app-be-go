package notifikasi

import (
	"net/http"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

func siapkanNotifikasi(t *testing.T) (*Notifikasi, *string) {
	t.Helper()
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Skip("lewat: " + alasan)
	}
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Skip("lewat: database lokal tidak terbuka: " + err.Error())
	}
	telepon := "089999990960"
	if err := ujikontrak.BuatAkunUji(db, telepon); err != nil {
		t.Fatalf("akun uji: %v", err)
	}
	t.Cleanup(func() { ujikontrak.BersihkanAkunUji(db, telepon) })
	return &Notifikasi{DB: db}, &telepon
}

func TestKontrakUnreadDenganPHP(t *testing.T) {
	nt, telepon := siapkanNotifikasi(t)
	kunci := ujikontrak.MD5(*telepon)

	skenario := []struct {
		nama   string
		fields map[string]string
	}{
		{nama: "tanpa key"},
		{nama: "key tidak dikenal", fields: map[string]string{"key": "keyngasal"}},
		{nama: "key staff", fields: map[string]string{"key": kunci}},
	}

	for _, tc := range skenario {
		t.Run(tc.nama, func(t *testing.T) {
			p := ujikontrak.Permintaan{
				Metode: http.MethodGet,
				Path:   "notifikasi/unread.php",
				Fields: tc.fields,
			}
			_, php, err := ujikontrak.KirimPHP(p)
			if err != nil {
				t.Fatalf("PHP gagal: %v", err)
			}
			_, jawGo, err := ujikontrak.KirimGo(nt.Unread, p)
			if err != nil {
				t.Fatalf("Go gagal: %v", err)
			}
			if err := ujikontrak.Samakan(tc.nama, string(php), string(jawGo)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestKontrakUnreadDenganNotifikasiBaru(t *testing.T) {
	nt, telepon := siapkanNotifikasi(t)
	kunci := ujikontrak.MD5(*telepon)
	db := nt.DB

	_, _ = db.Exec("INSERT INTO notifikasi (user, staff, judul, pesan, source, ref_id, status, jenis) VALUES (?, ?, ?, ?, ?, ?, 'baru', 'staff')",
		*telepon, *telepon, "Info Pengajuan baru", "Pengajuan Nomor: UJI-1 diajukan oleh Uji", "get_pengadaan", "UJI-1")
	_, _ = db.Exec("INSERT INTO notifikasi (user, staff, judul, pesan, source, ref_id, status, jenis) VALUES (?, ?, ?, ?, ?, ?, 'baru', 'staff')",
		*telepon, *telepon, "Absensi Sukses", "Absen masuk tercatat", "absensi", "UJI-2")
	_, _ = db.Exec("INSERT INTO notifikasi (user, staff, judul, pesan, source, ref_id, status, jenis) VALUES (?, ?, ?, ?, ?, ?, 'dibaca', 'staff')",
		*telepon, *telepon, "Info lama", "Sudah dibaca", "get_pengadaan", "UJI-3")
	_, _ = db.Exec("INSERT INTO notifikasi (user, staff, judul, pesan, source, ref_id, status, jenis) VALUES (?, ?, ?, ?, ?, ?, 'baru', 'wali')",
		*telepon, *telepon, "Info wali", "Milik wali", "get_pengadaan", "UJI-4")

	p := ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   "notifikasi/unread.php",
		Fields: map[string]string{"key": kunci},
	}
	_, php, err := ujikontrak.KirimPHP(p)
	if err != nil {
		t.Fatalf("PHP gagal: %v", err)
	}
	_, jawGo, err := ujikontrak.KirimGo(nt.Unread, p)
	if err != nil {
		t.Fatalf("Go gagal: %v", err)
	}
	if err := ujikontrak.Samakan("notifikasi belum dibaca", string(php), string(jawGo)); err != nil {
		t.Fatal(err)
	}
}

package dataakun

import (
	"net/http"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

const (
	teleponUji   = "089999990962"
	alamatPublik = "localhost"
	prefixPublik = "/aplikasi"
)

type alamatLokal struct {
	asal http.RoundTripper
}

func (a alamatLokal) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasPrefix(req.URL.Path, "/geten/") {
		salin := req.Clone(req.Context())
		salin.URL.Path = prefixPublik + salin.URL.Path
		salin.Host = alamatPublik
		req = salin
	}
	return a.asal.RoundTrip(req)
}

func TestKontrakDataAccountDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Fatalf("lingkungan uji tidak siap: %s", alasan)
	}

	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	defer db.Close()

	if err := ujikontrak.BuatAkunUji(db, teleponUji); err != nil {
		t.Fatalf("buat akun uji: %v", err)
	}
	defer ujikontrak.BersihkanAkunUji(db, teleponUji)

	asal := http.DefaultClient
	transport := asal.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	http.DefaultClient = &http.Client{Transport: alamatLokal{asal: transport}}
	defer func() { http.DefaultClient = asal }()

	data := &DataAkun{DB: db}
	kunci := ujikontrak.MD5(teleponUji)

	skenario := []struct {
		nama   string
		fields map[string]string
	}{
		{nama: "tanpa key"},
		{nama: "key tidak dikenal", fields: map[string]string{"key": "kunci-tidak-dikenal-2026"}},
		{nama: "key staff", fields: map[string]string{"key": kunci}},
	}

	for _, tc := range skenario {
		t.Run(tc.nama, func(t *testing.T) {
			bandingkanDataAkun(t, data, tc.nama, tc.fields)
		})
	}

	t.Run("jabatan pengabdian", func(t *testing.T) {
		if _, err := db.Exec("UPDATE employees SET type = 'Pengabdian' WHERE name = ?", teleponUji); err != nil {
			t.Fatalf("set type: %v", err)
		}
		defer db.Exec("UPDATE employees SET type = 'Anggota' WHERE name = ?", teleponUji)
		bandingkanDataAkun(t, data, "jabatan pengabdian", map[string]string{"key": kunci})
	})

	t.Run("pimpinan", func(t *testing.T) {
		if _, err := db.Exec("UPDATE employees SET type = 'Pimpinan' WHERE name = ?", teleponUji); err != nil {
			t.Fatalf("set type: %v", err)
		}
		defer db.Exec("UPDATE employees SET type = 'Anggota' WHERE name = ?", teleponUji)
		bandingkanDataAkun(t, data, "pimpinan", map[string]string{"key": kunci})
	})
}

func bandingkanDataAkun(t *testing.T, data *DataAkun, nama string, fields map[string]string) {
	t.Helper()
	p := ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   "profile/dataaccount.php",
		Fields: fields,
	}
	_, php, err := ujikontrak.KirimPHP(p)
	if err != nil {
		t.Fatalf("PHP gagal: %v", err)
	}
	_, jawGo, err := ujikontrak.KirimGo(data.Data, p)
	if err != nil {
		t.Fatalf("Go gagal: %v", err)
	}
	if err := ujikontrak.Samakan(nama, string(php), string(jawGo)); err != nil {
		t.Fatal(err)
	}
}

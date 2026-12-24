package gedung

import (
	"net/http"
	"strings"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
	"github.com/syathiby/app-be-go/internal/waktu"
)

const (
	teleponUji   = "089999990964"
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

func TestKontrakGedungDenganPHP(t *testing.T) {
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

	gedung := &Gedung{DB: db}
	kunci := ujikontrak.MD5(teleponUji)
	tanggal := waktu.Sekarang().Format("2006-01-02")

	jalur := []struct {
		nama    string
		path    string
		handler http.HandlerFunc
		fields  map[string]string
	}{
		{nama: "listgedung", path: "kelas/listgedung.php", handler: gedung.Daftar, fields: map[string]string{"id": "1"}},
		{nama: "listgedung tanpa id", path: "kelas/listgedung.php", handler: gedung.Daftar},
		{nama: "listgedungasrama", path: "kelas/listgedungasrama.php", handler: gedung.DaftarAsrama},
		{nama: "listgedungpresensi", path: "kelas/listgedungpresensi.php", handler: gedung.DaftarPresensi},
		{nama: "listgedungkelas", path: "kelas/listgedungkelas.php", handler: gedung.DaftarKelas},
		{nama: "listgedungmakan", path: "kelas/listgedungmakan.php", handler: gedung.DaftarMakan, fields: map[string]string{"awal": tanggal, "akhir": tanggal}},
	}

	for _, j := range jalur {
		t.Run(j.nama+" tanpa key", func(t *testing.T) {
			bandingkan(t, j.path, j.handler, j.nama+" tanpa key", j.fields)
		})
		t.Run(j.nama+" key asing", func(t *testing.T) {
			bandingkan(t, j.path, j.handler, j.nama+" key asing", map[string]string{"key": "kunci-tidak-dikenal-2026"})
		})
		t.Run(j.nama+" key staff", func(t *testing.T) {
			fields := map[string]string{"key": kunci}
			for nama, nilai := range j.fields {
				fields[nama] = nilai
			}
			bandingkan(t, j.path, j.handler, j.nama+" key staff", fields)
		})
	}
}

func bandingkan(t *testing.T, path string, handler http.HandlerFunc, nama string, fields map[string]string) {
	t.Helper()
	p := ujikontrak.Permintaan{
		Metode: http.MethodGet,
		Path:   path,
		Fields: fields,
	}
	_, php, err := ujikontrak.KirimPHP(p)
	if err != nil {
		t.Fatalf("PHP gagal: %v", err)
	}
	_, jawGo, err := ujikontrak.KirimGo(handler, p)
	if err != nil {
		t.Fatalf("Go gagal: %v", err)
	}
	if err := ujikontrak.Samakan(nama, string(php), string(jawGo)); err != nil {
		t.Fatal(err)
	}
}

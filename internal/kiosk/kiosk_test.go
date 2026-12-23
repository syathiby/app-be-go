package kiosk

import (
	"net/http"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

func siapkanKiosk(t *testing.T) *Kiosk {
	t.Helper()
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Skip("lewat: " + alasan)
	}
	t.Setenv("API_GO_PHP_URL", "http://localhost/aplikasi/tap/")
	db, err := ujikontrak.BukaDB()
	if err != nil {
		t.Skip("lewat: database lokal tidak terbuka: " + err.Error())
	}
	return &Kiosk{DB: db}
}

var skenarioGedung = []struct {
	nama   string
	fields map[string]string
}{
	{nama: "tanpa filter"},
	{nama: "gedung ikhwan", fields: map[string]string{"gedung": "ikhwan"}},
	{nama: "gedung akhwat", fields: map[string]string{"gedung": "akhwat"}},
	{nama: "gedung tidak dikenal", fields: map[string]string{"gedung": "entah"}},
	{nama: "ssid akhwat", fields: map[string]string{"ssid": "SyathibyNet"}},
	{nama: "ssid ikhwan", fields: map[string]string{"ssid": "Syathiby @ ikhwan"}},
	{nama: "ssid security", fields: map[string]string{"ssid": "Syathiby Security"}},
	{nama: "ssid tidak dikenal", fields: map[string]string{"ssid": "RumahSakit"}},
}

func TestKontrakStatusMakan(t *testing.T) {
	ks := siapkanKiosk(t)
	for _, tc := range skenarioGedung {
		t.Run(tc.nama, func(t *testing.T) {
			p := ujikontrak.Permintaan{
				Metode: http.MethodGet,
				Path:   "get_status_makan.php",
				Prefix: "/tap/",
				Fields: tc.fields,
			}
			_, php, err := ujikontrak.KirimPHP(p)
			if err != nil {
				t.Fatalf("PHP gagal: %v", err)
			}
			_, jawGo, err := ujikontrak.KirimGo(ks.StatusMakan, p)
			if err != nil {
				t.Fatalf("Go gagal: %v", err)
			}
			if err := ujikontrak.Samakan(tc.nama, string(php), string(jawGo)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestKontrakStatusIzin(t *testing.T) {
	ks := siapkanKiosk(t)
	for _, tc := range skenarioGedung {
		t.Run(tc.nama, func(t *testing.T) {
			p := ujikontrak.Permintaan{
				Metode: http.MethodGet,
				Path:   "get_status.php",
				Prefix: "/tap/",
				Fields: tc.fields,
			}
			_, php, err := ujikontrak.KirimPHP(p)
			if err != nil {
				t.Fatalf("PHP gagal: %v", err)
			}
			_, jawGo, err := ujikontrak.KirimGo(ks.StatusIzin, p)
			if err != nil {
				t.Fatalf("Go gagal: %v", err)
			}
			if err := ujikontrak.Samakan(tc.nama, string(php), string(jawGo)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

package wifi

import (
	"net/http"
	"strings"

	"github.com/syathiby/api-go/internal/aktivitas"
	"github.com/syathiby/api-go/internal/balasan"
)

type Wifi struct {
	DaftarIP string
}

func (w *Wifi) Konfigurasi(handler http.ResponseWriter, r *http.Request) {
	daftar := strings.TrimSpace(w.DaftarIP)
	if daftar == "" {
		daftar = "103.178.146.98"
	}

	ip, _ := aktivitas.ClientIP(r)
	diizinkan := aktivitas.IPWiFiPondok(ip, daftar)

	hasil := daftar
	if diizinkan {
		hasil = ip
	}

	daftarPisah := make([]string, 0, 4)
	for _, item := range strings.Split(daftar, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			daftarPisah = append(daftarPisah, trimmed)
		}
	}
	if len(daftarPisah) == 0 {
		daftarPisah = []string{"103.178.146.98"}
	}

	balas.KirimPasangan(handler,
		balas.Field("status", "true"),
		balas.Field("errCode", "01"),
		balas.Field("wifi_allowed_ip", hasil),
		balas.Field("your_ip", ip),
		balas.Field("allowed_list", daftarPisah))
}

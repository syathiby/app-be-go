package waktu

import (
	"net/http"
	"strings"
	"time"
)

func Jakarta() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func Sekarang() time.Time {
	return time.Now().In(Jakarta())
}

// LoginBasi tells whether a check-in is left behind: the session is stale when
// it started more than batasJam hours ago. The PHP rule drops the seconds of
// the current time, so the same is done here.
func LoginBasi(tanggal, jam string, now time.Time, batasJam int) bool {
	if strings.TrimSpace(tanggal) == "" {
		return false
	}
	masuk, ok := ParseTanggalJam(tanggal, jam)
	if !ok {
		return false
	}
	sekarang := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), 0, 0, Jakarta())
	return sekarang.Sub(masuk) > time.Duration(batasJam)*time.Hour
}

// ParseTanggalJam reads a date and an hour of the day as one moment in
// Jakarta time. The PHP source uses strtotime, which is more forgiving than
// a strict date format: an empty hour means midnight, a single digit hour is
// accepted, and seconds are optional. The same shapes are accepted here.
func ParseTanggalJam(tanggal, jam string) (time.Time, bool) {
	tanggal = strings.TrimSpace(tanggal)
	jam = strings.TrimSpace(jam)
	if tanggal == "" {
		return time.Time{}, false
	}
	teks := tanggal + " " + jam
	for _, format := range []string{
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:4",
		"2006-01-02 3:04",
		"2006-01-02 3:04:05",
	} {
		if hasil, err := time.ParseInLocation(format, strings.TrimSpace(teks), Jakarta()); err == nil {
			return hasil, true
		}
	}
	if hasil, err := time.ParseInLocation("2006-01-02", tanggal, Jakarta()); err == nil {
		return hasil, true
	}
	return time.Time{}, false
}

// HariIndonesia returns the Indonesian day name of a date, the same list the
// PHP helper format_hari_tanggal() uses.
func HariIndonesia(tanggal string) string {
	parsed, ok := ParseTanggalJam(tanggal, "")
	if !ok {
		parsed = Sekarang()
	}
	hari := []string{"Ahad", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
	return hari[int(parsed.Weekday())]
}

// PeerIP returns the address of the client that opened the connection, the
// same value the PHP source reads from REMOTE_ADDR.
func PeerIP(r *http.Request) string {
	alamat := strings.TrimSpace(r.RemoteAddr)
	if pos := strings.LastIndex(alamat, ":"); pos > 0 && !strings.Contains(alamat[pos:], "]") {
		return strings.Trim(alamat[:pos], "[]")
	}
	return alamat
}

// AlamatLokalAtauPrivat tells whether the address is the machine itself or a
// private network, the same range the PHP helper accepts for debug features.
func AlamatLokalAtauPrivat(ip string) bool {
	if ip == "" || ip == "127.0.0.1" || ip == "::1" || ip == "localhost" {
		return true
	}
	return strings.HasPrefix(ip, "10.") || strings.HasPrefix(ip, "192.168.") ||
		(strings.HasPrefix(ip, "172.16.") || strings.HasPrefix(ip, "172.17.") ||
			strings.HasPrefix(ip, "172.18.") || strings.HasPrefix(ip, "172.19.") ||
			strings.HasPrefix(ip, "172.20.") || strings.HasPrefix(ip, "172.21.") ||
			strings.HasPrefix(ip, "172.22.") || strings.HasPrefix(ip, "172.23.") ||
			strings.HasPrefix(ip, "172.24.") || strings.HasPrefix(ip, "172.25.") ||
			strings.HasPrefix(ip, "172.26.") || strings.HasPrefix(ip, "172.27.") ||
			strings.HasPrefix(ip, "172.28.") || strings.HasPrefix(ip, "172.29.") ||
			strings.HasPrefix(ip, "172.30.") || strings.HasPrefix(ip, "172.31."))
}

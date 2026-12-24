package waktu

import (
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
	masuk, err := time.ParseInLocation("2006-01-02 15:04", strings.TrimSpace(tanggal+" "+jam), Jakarta())
	if err != nil {
		return false
	}
	sekarang := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), 0, 0, Jakarta())
	return sekarang.Sub(masuk) > time.Duration(batasJam)*time.Hour
}

// ParseTanggalJam reads a date and an hour of the day as one moment in
// Jakarta time.
func ParseTanggalJam(tanggal, jam string) (time.Time, bool) {
	teks := strings.TrimSpace(tanggal + " " + jam)
	if teks == "" {
		return time.Time{}, false
	}
	hasil, err := time.ParseInLocation("2006-01-02 15:04", teks, Jakarta())
	if err != nil {
		return time.Time{}, false
	}
	return hasil, true
}

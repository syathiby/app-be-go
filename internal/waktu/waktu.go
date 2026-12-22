package waktu

import (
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

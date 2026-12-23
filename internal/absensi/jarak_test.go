package absensi

import (
	"github.com/syathiby/app-be-go/internal/waktu"
	"math"
	"testing"
	"time"
)

func TestJarakMeterSamadenganPHP(t *testing.T) {
	jarak := JarakMeter(-6.395146713873731, 106.96224919301048, -6.9, 107.5)
	if math.Abs(jarak-81721) > 5 {
		t.Fatalf("jarak = %v, PHP = 81721", jarak)
	}

	nol := JarakMeter(-6.395146713873731, 106.96224919301048, -6.395146713873731, 106.96224919301048)
	if nol > 1 {
		t.Fatalf("jarak ke diri sendiri = %v", nol)
	}
}

func TestHariIndonesia(t *testing.T) {
	if HariIndonesia(mustWaktu("2026-12-22 09:00:00")) != "Selasa" {
		t.Fatal("hari salah")
	}
	if HariIndonesia(mustWaktu("2026-12-20 09:00:00")) != "Ahad" {
		t.Fatal("hari salah")
	}
}

func mustWaktu(v string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", v, waktu.Jakarta())
	if err != nil {
		panic(err)
	}
	return t
}

package absensi

import "testing"

func TestPHPFloat(t *testing.T) {
	kasus := []struct {
		masukan string
		harapan float64
	}{
		{"", 0},
		{"0", 0},
		{"-6.395146713873731", -6.395146713873731},
		{"106.96224919301048", 106.96224919301048},
		{"NaN", 0},
		{"Inf", 0},
		{"-Inf", 0},
		{"abc", 0},
		{"12abc", 12},
		{"  -6.9  ", -6.9},
		{"1e2", 100},
		{"-", 0},
		{".", 0},
	}

	for _, k := range kasus {
		if dapat := phpFloat(k.masukan); dapat != k.harapan {
			t.Errorf("phpFloat(%q) = %v, harus %v", k.masukan, dapat, k.harapan)
		}
	}
}

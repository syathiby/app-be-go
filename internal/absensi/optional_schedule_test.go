package absensi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

func TestOptionalScheduleContractWithPHP(t *testing.T) {
	db := bukaDBLokal(t)
	defer db.Close()

	teleponPHP := "089999990921"
	teleponGo := "089999990922"
	buatAkunUji(t, db, teleponPHP)
	buatAkunUji(t, db, teleponGo)
	defer bersihkanAkunUji(t, db, teleponPHP)
	defer bersihkanAkunUji(t, db, teleponGo)

	for _, telepon := range []string{teleponPHP, teleponGo} {
		if _, err := db.Exec("UPDATE users SET id_jenis_absensi = '0' WHERE phone_number = ?", telepon); err != nil {
			t.Fatalf("set id_jenis_absensi: %v", err)
		}
		if _, err := db.Exec("DELETE FROM jam_kerja WHERE staff = ?", telepon); err != nil {
			t.Fatalf("delete jam_kerja: %v", err)
		}
	}

	abs := &Absensi{DB: db, DaftarWifiIP: daftarWifiLokal(t)}
	srv := httptest.NewServer(http.HandlerFunc(abs.PresenNormal))
	defer srv.Close()

	php := samakanStaff(kirimPHP(t, ujikontrak.HostPHP(), teleponPHP, "-6.395146713873731", "106.96224919301048", "false", "3"), teleponPHP)
	goJaw := samakanStaff(kirimGo(t, srv, teleponGo, "-6.395146713873731", "106.96224919301048", "false", "3"), teleponGo)
	t.Logf("php: %s", php)
	t.Logf("go : %s", goJaw)
	samakan(t, "no schedule", php, goJaw)

	var jml int
	if err := db.QueryRow("SELECT COUNT(*) FROM attendance WHERE staff = ? AND name_attendance = 'login'", teleponPHP).Scan(&jml); err != nil {
		t.Fatalf("check php attendance: %v", err)
	}
	if jml != 1 {
		t.Errorf("php attendance rows = %d, want 1", jml)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM attendance WHERE staff = ? AND name_attendance = 'login'", teleponGo).Scan(&jml); err != nil {
		t.Fatalf("check go attendance: %v", err)
	}
	if jml != 1 {
		t.Errorf("go attendance rows = %d, want 1", jml)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM laporan_kinerja WHERE staff = ?", teleponGo).Scan(&jml); err != nil {
		t.Fatalf("check performance rows: %v", err)
	}
	if jml != 0 {
		t.Errorf("go performance rows = %d, want 0", jml)
	}
}

package balas

import (
	"net/http/httptest"
	"testing"
)

func TestUrutanKunciSamaDenganPHP(t *testing.T) {
	rec := httptest.NewRecorder()
	Kirim(rec, "true", "01", "Success",
		Field("staff", "089999990901"),
		Field("date", "2026-12-23"),
		Field("status", "ontime"))

	harapan := `{"status":"ontime","errCode":"01","msg":"Success","staff":"089999990901","date":"2026-12-23"}`
	if rec.Body.String() != harapan {
		t.Fatalf("dapat  %s\nharus %s", rec.Body.String(), harapan)
	}
}

func TestPenulisanEscapeSamaDenganPHP(t *testing.T) {
	rec := httptest.NewRecorder()
	Kirim(rec, "true", "02", "jauh (81721m > 100m) dan a/b dan é",
		Field("jarak", 81721))

	harapan := `{"status":"true","errCode":"02","msg":"jauh (81721m > 100m) dan a\/b dan \u00e9","jarak":81721}`
	if rec.Body.String() != harapan {
		t.Fatalf("dapat  %s\nharus %s", rec.Body.String(), harapan)
	}
}

func TestNilaiKosongTidakDilewati(t *testing.T) {
	rec := httptest.NewRecorder()
	Kirim(rec, "true", "01", "",
		Field("wifi_allowed_ip", ""),
		Field("allowed_list", []string{"103.178.146.98", "36.70.99.138"}))

	harapan := `{"status":"true","errCode":"01","msg":"","wifi_allowed_ip":"","allowed_list":["103.178.146.98","36.70.99.138"]}`
	if rec.Body.String() != harapan {
		t.Fatalf("dapat  %s\nharus %s", rec.Body.String(), harapan)
	}
}

package aktivitas

import (
	"net/http"
	"testing"
)

func TestClientIPTanpaPorta(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://contoh.test/geten/settings/wificonfig.php", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.RemoteAddr = "192.168.50.100:54321"

	ip, sumber := ClientIP(req)
	if ip != "192.168.50.100" {
		t.Fatalf("ip: dapat %q, harus tanpa porta", ip)
	}
	if sumber != "remote" {
		t.Fatalf("sumber: dapat %q", sumber)
	}
}

func TestClientIPUrutanHeader(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://contoh.test/", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.RemoteAddr = "10.0.0.1:1234"
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")

	if ip, sumber := ClientIP(req); ip != "203.0.113.9" || sumber != "cf" {
		t.Fatalf("cf: dapat %q (%s)", ip, sumber)
	}

	req.Header.Del("CF-Connecting-IP")
	if ip, sumber := ClientIP(req); ip != "198.51.100.7" || sumber != "xff" {
		t.Fatalf("xff: dapat %q (%s)", ip, sumber)
	}
}

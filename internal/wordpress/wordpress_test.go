package wordpress

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/syathiby/app-be-go/internal/ujikontrak"
)

func siapkanProxy(t *testing.T) *Proxy {
	t.Helper()
	return &Proxy{
		BaseAPI:    "https://syathiby.id/wp-json/wp/v2",
		BaseUpload: "https://syathiby.id/wp-content/uploads",
		PublicHost: "aplikasi.syathiby.id",
		PublicPath: "/wordpress_images.php",
		CacheREST:  NewCache(20, time.Minute),
		CacheImage: NewCache(20, time.Hour),
	}
}

func ambilPHP(t *testing.T, url string) (int, []byte) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("PHP tidak terjangkau: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("baca body PHP: %v", err)
	}
	return resp.StatusCode, body
}

func jalankanGo(t *testing.T, p *Proxy, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil)
	rec := httptest.NewRecorder()
	switch {
	case strings.Contains(path, "wordpress_proxy.php"):
		p.REST(rec, req)
	default:
		p.Image(rec, req)
	}
	return rec
}

func TestKontrakRESTDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Skip("lewat: " + alasan)
	}
	p := siapkanProxy(t)
	urlPHP := ujikontrak.HostPHP() + "wordpress_proxy.php/posts"

	_, bodyPHP := ambilPHP(t, urlPHP)
	rec := jalankanGo(t, p, "/geten/wordpress_proxy.php/posts")

	if rec.Code != http.StatusOK {
		t.Fatalf("kode Go %d, isi: %s", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(bodyPHP, rec.Body.Bytes()) {
		t.Fatalf("body beda: PHP %d B, Go %d B", len(bodyPHP), rec.Body.Len())
	}
}

func TestKontrakGambarDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Skip("lewat: " + alasan)
	}
	p := siapkanProxy(t)
	_, bodyPHP := ambilPHP(t, ujikontrak.HostPHP()+"wordpress_proxy.php/posts")

	penanda := []byte("uploads")
	pos := bytes.Index(bodyPHP, penanda)
	if pos < 0 {
		t.Skip("lewat: tidak ada gambar di jawaban posts")
	}
	rest := bodyPHP[pos+len(penanda):]
	awal := 0
	for awal < len(rest) && (rest[awal] == '\\' || rest[awal] == '/') {
		awal++
	}
	akhir := bytes.IndexAny(rest[awal:], "\"\\ ")
	if akhir <= 0 {
		t.Skip("lewat: nama gambar tidak lengkap")
	}
	namaGambar := strings.ReplaceAll(string(rest[awal:awal+akhir]), `\`, "")

	urlPHP := "http://localhost/aplikasi/wordpress_images.php?url=" + namaGambar
	kodePHP, bodyPHPGambar := ambilPHP(t, urlPHP)
	rec := jalankanGo(t, p, "/wordpress_images.php?url="+namaGambar)

	if rec.Code != kodePHP {
		t.Fatalf("kode Go %d, PHP %d", rec.Code, kodePHP)
	}
	if !bytes.Equal(bodyPHPGambar, rec.Body.Bytes()) {
		t.Fatalf("body gambar beda: PHP %d B, Go %d B", len(bodyPHPGambar), rec.Body.Len())
	}
}

func TestJalurKosongDitolak(t *testing.T) {
	p := siapkanProxy(t)

	rec := jalankanGo(t, p, "/geten/wordpress_proxy.php")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("kode %d, harus 400", rec.Code)
	}
	harapan := `{"error":"Missing endpoint path","example":"\/geten\/wordpress_proxy.php\/posts"}`
	if rec.Body.String() != harapan {
		t.Fatalf("body: %s", rec.Body.String())
	}

	rec = jalankanGo(t, p, "/wordpress_images.php")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("kode %d, harus 400", rec.Code)
	}
	if rec.Body.String() != `{"error":"Missing url parameter"}` {
		t.Fatalf("body: %s", rec.Body.String())
	}
}

func TestGantiURLUpload(t *testing.T) {
	p := siapkanProxy(t)
	req := httptest.NewRequest(http.MethodGet, "http://localhost/geten/wordpress_proxy.php/posts", nil)

	masuk := []byte(`{"gambar":"https:\/\/syathiby.id\/wp-content\/uploads\/2025\/08\/a.webp","lain":"https://syathiby.id/wp-content/uploads/2025/08/b.webp"}`)
	hasil := string(p.gantiURLUpload(masuk, req))

	ingin := `{"gambar":"http:\/\/localhost\/aplikasi\/wordpress_images.php?url=2025\/08\/a.webp","lain":"http://localhost/aplikasi/wordpress_images.php?url=2025/08/b.webp"}`
	if hasil != ingin {
		t.Fatalf("hasil: %s", hasil)
	}
}

func TestCacheBatasJumlah(t *testing.T) {
	c := NewCache(2, time.Minute)
	c.Put("a", &CacheItem{Status: 200})
	c.Put("b", &CacheItem{Status: 200})
	c.Put("c", &CacheItem{Status: 200})
	if _, ok := c.Get("a"); ok {
		t.Fatal("entri tertua harus dikeluarkan")
	}
	if _, ok := c.Get("c"); !ok {
		t.Fatal("entri terbaru harus ada")
	}
}

package wordpress

import (
	"bytes"
	"encoding/json"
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
		Client:     &http.Client{Timeout: 30 * time.Second},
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

func cariGambar(isi any) string {
	switch nilai := isi.(type) {
	case map[string]any:
		for _, v := range nilai {
			if found := cariGambar(v); found != "" {
				return found
			}
		}
	case []any:
		for _, v := range nilai {
			if found := cariGambar(v); found != "" {
				return found
			}
		}
	case string:
		for _, penanda := range []string{"wp-content/uploads/", `wp-content\/uploads\/`} {
			pos := strings.Index(nilai, penanda)
			if pos < 0 {
				continue
			}
			sisa := nilai[pos+len(penanda):]
			if akhir := strings.IndexAny(sisa, "\" "); akhir >= 0 {
				sisa = sisa[:akhir]
			}
			return strings.TrimPrefix(strings.ReplaceAll(sisa, `\`, ""), "/")
		}
	}
	return ""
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
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type Go %q, harus application/json", got)
	}
}

func TestKontrakGambarDenganPHP(t *testing.T) {
	if alasan := ujikontrak.AlasanLewati(); alasan != "" {
		t.Skip("lewat: " + alasan)
	}
	p := siapkanProxy(t)
	_, bodyPHP := ambilPHP(t, ujikontrak.HostPHP()+"wordpress_proxy.php/posts")

	var isi any
	if err := json.Unmarshal(bodyPHP, &isi); err != nil {
		t.Skip("lewat: jawaban posts bukan JSON: " + err.Error())
	}
	namaGambar := cariGambar(isi)
	if namaGambar == "" {
		t.Skip("lewat: tidak ada gambar di jawaban posts")
	}

	urlPHP := "http://localhost/aplikasi/wordpress_images.php?url=" + namaGambar
	kodePHP, bodyPHPGambar := ambilPHP(t, urlPHP)
	if kodePHP != http.StatusOK {
		t.Skip("lewat: PHP tidak bisa mengambil gambar " + namaGambar)
	}

	rec := jalankanGo(t, p, "/wordpress_images.php?url="+namaGambar)
	if rec.Code != http.StatusOK {
		t.Fatalf("kode Go %d, PHP %d", rec.Code, kodePHP)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/") {
		t.Fatalf("content type Go %q, harus image/*", got)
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

func TestCacheKadaluarsaTidakMenghapusEntriBaru(t *testing.T) {
	c := NewCache(4, 20*time.Millisecond)
	c.Put("a", &CacheItem{Status: 200})
	time.Sleep(40 * time.Millisecond)
	if _, ok := c.Get("a"); ok {
		t.Fatal("entri kadaluarsa harus dikeluarkan")
	}
	c.Put("a", &CacheItem{Status: 200})
	if _, ok := c.Get("a"); !ok {
		t.Fatal("entri yang baru diisi harus ada")
	}
	if len(c.order) != 1 {
		t.Fatalf("daftar urutan harus satu, ada %d", len(c.order))
	}
}

func TestKunciCacheMemakaiHost(t *testing.T) {
	p := siapkanProxy(t)
	req := httptest.NewRequest(http.MethodGet, "http://aplikasi.syathiby.id/geten/wordpress_proxy.php/posts", nil)
	hostLain := httptest.NewRequest(http.MethodGet, "http://localhost/geten/wordpress_proxy.php/posts", nil)

	if p.baseImage(req) == p.baseImage(hostLain) {
		t.Fatal("alamat proxy gambar harus berbeda untuk host berbeda")
	}
}

func TestIsProxyPath(t *testing.T) {
	boleh := []string{
		"/geten/wordpress_proxy.php",
		"/geten/wordpress_proxy.php/posts",
		"/wordpress_images.php",
		"/aplikasi/wordpress_images.php",
	}
	for _, path := range boleh {
		if !IsProxyPath(path) {
			t.Fatalf("%s harus dianggap path proxy", path)
		}
	}
	tidak := []string{
		"/geten/settings/detailstore.php",
		"/geten/wordpress_proxy.php.saya",
		"/userpanel/media.php",
	}
	for _, path := range tidak {
		if IsProxyPath(path) {
			t.Fatalf("%s tidak boleh dianggap path proxy", path)
		}
	}
}

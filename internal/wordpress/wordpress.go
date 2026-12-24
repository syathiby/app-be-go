package wordpress

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/syathiby/app-be-go/internal/alamat"
)

const (
	userAgentREST  = "Syathiby-App-Proxy/1.0"
	userAgentImage = "Syathiby-Image-Proxy/1.0"

	headerCORSOrigin  = "Access-Control-Allow-Origin"
	headerCORSMethods = "Access-Control-Allow-Methods"
	headerCORSHeaders = "Access-Control-Allow-Headers"

	uploadPath      = "/wp-content/uploads/"
	uploadPathEscap = `\/wp-content\/uploads\/`

	batasBadan = 16 << 20
)

type Proxy struct {
	BaseAPI    string
	BaseUpload string
	PublicHost string
	PublicPath string
	Client     *http.Client
	CacheREST  *Cache
	CacheImage *Cache
}

type CacheItem struct {
	Status      int
	ContentType string
	Body        []byte
	ExpiresAt   time.Time
}

type Cache struct {
	mu       sync.Mutex
	items    map[string]*CacheItem
	order    []string
	MaxItems int
	TTL      time.Duration
}

type gagal struct {
	Error   string `json:"error"`
	Details string `json:"details"`
}

func NewCache(maxItems int, ttl time.Duration) *Cache {
	return &Cache{items: map[string]*CacheItem{}, MaxItems: maxItems, TTL: ttl}
}

func (c *Cache) Get(key string) (*CacheItem, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(item.ExpiresAt) {
		delete(c.items, key)
		c.removeFromOrder(key)
		return nil, false
	}
	return item, true
}

func (c *Cache) Put(key string, item *CacheItem) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[key]; ok {
		c.removeFromOrder(key)
	}
	c.order = append(c.order, key)
	item.ExpiresAt = time.Now().Add(c.TTL)
	c.items[key] = item
	for len(c.order) > c.MaxItems && len(c.order) > 0 {
		palingLama := c.order[0]
		c.order = c.order[1:]
		delete(c.items, palingLama)
	}
}

func (c *Cache) removeFromOrder(key string) {
	for i, k := range c.order {
		if k == key {
			c.order = append(c.order[:i], c.order[i+1:]...)
			return
		}
	}
}

func (p *Proxy) REST(w http.ResponseWriter, r *http.Request) {
	setCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	escaped := r.URL.EscapedPath()
	path := ""
	if pos := strings.Index(escaped, "wordpress_proxy.php"); pos >= 0 {
		path = strings.TrimPrefix(escaped[pos+len("wordpress_proxy.php"):], "/")
	}
	if path == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Missing endpoint path","example":"\/geten\/wordpress_proxy.php\/posts"}`))
		return
	}

	target := p.BaseAPI + "/" + path
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	kunci := r.Host + "|" + alamat.Skema(r) + "|" + target
	if item, ok := p.CacheREST.Get(kunci); ok {
		writeItem(w, item)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		writeGagal(w, "Failed to connect to WordPress API", err)
		return
	}
	req.Header.Set("User-Agent", userAgentREST)
	req.Header.Set("Accept", "application/json")

	resp, err := p.client().Do(req)
	if err != nil {
		writeGagal(w, "Failed to connect to WordPress API", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, batasBadan))
	if err != nil {
		writeGagal(w, "Failed to connect to WordPress API", err)
		return
	}

	if resp.StatusCode == http.StatusOK && len(body) > 0 {
		body = p.gantiURLUpload(body, r)
	}

	item := &CacheItem{Status: resp.StatusCode, ContentType: "application/json", Body: body}
	if resp.StatusCode == http.StatusOK {
		p.CacheREST.Put(kunci, item)
	}
	writeItem(w, item)
}

func (p *Proxy) Image(w http.ResponseWriter, r *http.Request) {
	setCORS(w)
	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	imagePath := strings.TrimSpace(r.URL.Query().Get("url"))
	if imagePath == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"Missing url parameter"}`))
		return
	}

	target := p.BaseUpload + "/" + strings.TrimLeft(imagePath, "/")
	kunci := r.Host + "|" + target

	if item, ok := p.CacheImage.Get(kunci); ok {
		writeItem(w, item)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		writeGagal(w, "Failed to fetch image", err)
		return
	}
	req.Header.Set("User-Agent", userAgentImage)

	resp, err := p.client().Do(req)
	if err != nil {
		writeGagal(w, "Failed to fetch image", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, batasBadan))
	if err != nil {
		writeGagal(w, "Failed to fetch image", err)
		return
	}

	contentType := resp.Header.Get("Content-Type")
	item := &CacheItem{Status: resp.StatusCode, ContentType: contentType, Body: body}
	if resp.StatusCode == http.StatusOK && strings.HasPrefix(contentType, "image/") {
		p.CacheImage.Put(kunci, item)
	}
	writeItem(w, item)
}

func (p *Proxy) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (p *Proxy) gantiURLUpload(body []byte, r *http.Request) []byte {
	base := p.baseImage(r)
	teks := string(body)
	escaped := strings.ReplaceAll(base, "/", `\/`)
	teks = strings.ReplaceAll(teks, `https:\/\/syathiby.id`+uploadPathEscap, escaped)
	teks = strings.ReplaceAll(teks, "https://syathiby.id"+uploadPath, base)
	return []byte(teks)
}

func (p *Proxy) baseImage(r *http.Request) string {
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "localhost"
	}
	proxyHost := p.PublicHost
	proxyPath := p.PublicPath
	if strings.Contains(host, "localhost") || strings.Contains(host, "127.0.0.1") || strings.Contains(host, "192.168.50.100") {
		proxyHost = host
		proxyPath = "/aplikasi/wordpress_images.php"
	}
	return alamat.Skema(r) + "://" + proxyHost + proxyPath + "?url="
}

func setCORS(w http.ResponseWriter) {
	w.Header().Set(headerCORSOrigin, "*")
	w.Header().Set(headerCORSMethods, "GET, POST, OPTIONS, HEAD")
	w.Header().Set(headerCORSHeaders, "Content-Type, Authorization")
}

// IsProxyPath reports whether the path belongs to the WordPress proxy, which
// sets its own CORS headers like the PHP script does.
func IsProxyPath(path string) bool {
	if strings.HasSuffix(path, "/wordpress_images.php") {
		return true
	}
	pos := strings.Index(path, "wordpress_proxy.php")
	if pos < 0 {
		return false
	}
	rest := path[pos+len("wordpress_proxy.php"):]
	return rest == "" || strings.HasPrefix(rest, "/")
}

func writeItem(w http.ResponseWriter, item *CacheItem) {
	if item.ContentType != "" {
		w.Header().Set("Content-Type", item.ContentType)
	}
	status := item.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(item.Body)
}

func writeGagal(w http.ResponseWriter, pesan string, err error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(gagal{Error: pesan, Details: err.Error()})
	body := bytes.TrimRight(buf.Bytes(), "\n")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	_, _ = w.Write(body)
}

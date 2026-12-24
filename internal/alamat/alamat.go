package alamat

import (
	"net/http"
	"strings"
)

// Basis returns scheme and host of the incoming request, the same way the PHP
// helper syathiby_url_dasar() reads them: the scheme the visitor really used
// (Cloudflare first, then the proxy headers) plus the host from the request.
func Basis(r *http.Request) string {
	return skema(r) + "://" + r.Host
}

// Skema returns the scheme the visitor really used, the same way the PHP
// helper reads $_SERVER['HTTPS'].
func Skema(r *http.Request) string {
	return skema(r)
}

// Geten returns the address of the geten folder, for example
// https://aplikasi.syathiby.id/geten. The folder sits under a different path
// in local development (/aplikasi/geten), so the prefix is taken from the
// request path.
func Geten(r *http.Request) string {
	prefix := ""
	if pos := strings.Index(r.URL.Path, "/geten"); pos >= 0 {
		prefix = r.URL.Path[:pos]
	}
	return Basis(r) + prefix + "/geten"
}

func skema(r *http.Request) string {
	switch {
	case strings.Contains(r.Header.Get("CF-Visitor"), `"scheme":"https"`):
		return "https"
	case strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https"):
		return "https"
	case r.TLS != nil:
		return "https"
	case PortDariHost(r.Host) == "443":
		return "https"
	}
	return "http"
}

func PortDariHost(host string) string {
	host = strings.TrimSpace(host)
	if strings.HasPrefix(host, "[") {
		if pos := strings.LastIndex(host, "]"); pos >= 0 {
			return strings.TrimPrefix(host[pos+1:], ":")
		}
		return ""
	}
	if pos := strings.LastIndex(host, ":"); pos >= 0 {
		return host[pos+1:]
	}
	return ""
}

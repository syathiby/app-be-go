package balas

import (
	"encoding/json"
	"net/http"
)

func Kirim(w http.ResponseWriter, status, errCode, msg string, extra map[string]any) {
	isi := map[string]any{
		"status":  status,
		"errCode": errCode,
		"msg":     msg,
	}
	for kunci, nilai := range extra {
		isi[kunci] = nilai
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(isi)
}

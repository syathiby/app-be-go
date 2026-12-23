package balas

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"unicode/utf8"
)

type Pasangan struct {
	Kunci string
	Nilai any
}

type NilaiMentah []byte

// Objek is an ordered JSON object: the field order is kept exactly as given,
// the way PHP keeps the order of an associative array.
type Objek []Pasangan

func (o Objek) MarshalJSON() ([]byte, error) {
	return o.Bytes(), nil
}

func (o Objek) Bytes() []byte {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		kunci, err := marshal(o[i].Kunci)
		if err != nil {
			continue
		}
		nilai, err := marshal(o[i].Nilai)
		if err != nil {
			nilai = []byte("null")
		}
		buf.Write(kunci)
		buf.WriteByte(':')
		buf.Write(nilai)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func MarshalNilai(nilai any) ([]byte, error) {
	return marshal(nilai)
}

func Field(kunci string, nilai any) Pasangan {
	return Pasangan{Kunci: kunci, Nilai: nilai}
}

func New(kunci string, nilai any) Pasangan {
	return Pasangan{Kunci: kunci, Nilai: nilai}
}

func Kirim(w http.ResponseWriter, status, errCode, msg string, extra ...Pasangan) {
	isi := []Pasangan{
		Field("status", status),
		Field("errCode", errCode),
		Field("msg", msg),
	}
	for _, pasangan := range extra {
		isi = timpa(isi, pasangan)
	}
	tulis(w, isi)
}

func KirimPasangan(w http.ResponseWriter, isi ...Pasangan) {
	tulis(w, isi)
}

func tulis(w http.ResponseWriter, isi []Pasangan) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(susun(isi))
}

func timpa(isi []Pasangan, baru Pasangan) []Pasangan {
	for i := range isi {
		if isi[i].Kunci == baru.Kunci {
			isi[i].Nilai = baru.Nilai
			return isi
		}
	}
	return append(isi, baru)
}

func susun(isi []Pasangan) []byte {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, pasangan := range isi {
		if i > 0 {
			buf.WriteByte(',')
		}
		kunci, _ := marshal(pasangan.Kunci)
		buf.Write(kunci)
		buf.WriteByte(':')
		nilai, err := marshal(pasangan.Nilai)
		if err != nil {
			nilai = []byte("null")
		}
		buf.Write(nilai)
	}
	buf.WriteByte('}')
	return buf.Bytes()
}

func marshal(nilai any) ([]byte, error) {
	switch v := nilai.(type) {
	case NilaiMentah:
		return v, nil
	case Objek:
		return v.Bytes(), nil
	case []Objek:
		var buf bytes.Buffer
		buf.WriteByte('[')
		for i := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			buf.Write(v[i].Bytes())
		}
		buf.WriteByte(']')
		return buf.Bytes(), nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(nilai); err != nil {
		return nil, err
	}
	hasil := bytes.TrimRight(buf.Bytes(), "\n")
	hasil = bytes.ReplaceAll(hasil, []byte("/"), []byte(`\/`))
	return escapeNonASCII(hasil), nil
}

func escapeNonASCII(data []byte) []byte {
	var buf bytes.Buffer
	for i := 0; i < len(data); {
		b := data[i]
		if b < 0x80 {
			buf.WriteByte(b)
			i++
			continue
		}
		r, ukuran := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && ukuran <= 1 {
			buf.WriteString(`�`)
			i++
			continue
		}
		if r > 0xFFFF {
			sisa := r - 0x10000
			buf.WriteString(fmt.Sprintf(`\u%04x\u%04x`, 0xD800+(sisa>>10), 0xDC00+(sisa&0x3FF)))
		} else {
			buf.WriteString(fmt.Sprintf(`\u%04x`, r))
		}
		i += ukuran
	}
	return buf.Bytes()
}

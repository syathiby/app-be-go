package otentikasi

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Pengguna struct {
	PhoneNumber    string
	IDSession      string
	Master         string
	IDStore        int
	IDJenisAbsensi int
	TanpaAbsen     bool
	Kinerja        int
	Nama           string
	Token          string
}

func Cari(ctx context.Context, db *sql.DB, key string) (*Pengguna, error) {
	if key == "" {
		return nil, nil
	}
	row := db.QueryRowContext(ctx, `SELECT phone_number, id_session, master, id_store,
		id_jenis_absensi, tanpa_absen, kinerja, full_name, token FROM users WHERE id_session = ? LIMIT 1`, key)

	var p Pengguna
	var master, nama, token sql.NullString
	var idStore, idJenis, tanpaAbsen, kinerja sql.NullInt64
	err := row.Scan(&p.PhoneNumber, &p.IDSession, &master, &idStore, &idJenis, &tanpaAbsen, &kinerja, &nama, &token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	p.Master = master.String
	p.Nama = nama.String
	p.Token = strings.TrimSpace(token.String)
	p.IDStore = int(idStore.Int64)
	p.IDJenisAbsensi = int(idJenis.Int64)
	p.TanpaAbsen = tanpaAbsen.Int64 != 0
	p.Kinerja = int(kinerja.Int64)
	return &p, nil
}

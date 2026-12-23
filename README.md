# app-be-go

Potongan API mobile (`geten/`) yang ditulis ulang di Go, sementara backend PHP
(`apps/aplikasi`) masih melayani bagian lain. Strategi strangler: satu endpoint
dipindah ke Go, sisanya tetap PHP, kontrak JSON tidak berubah sama sekali.

## Status

| Potongan | Endpoint | Status |
|---|---|---|
| Absensi | `POST /geten/attendance/presencenormal.php` | porting selesai, uji kontrak vs PHP lulus, sudah terpasang di staging |
| Absensi | `GET /geten/settings/wificonfig.php` | porting selesai (dipakai alur Wi-Fi dan probe fallback), sudah terpasang di staging dan produksi |
| Absensi | `POST /geten/profile/logout.php` (absen pulang) | porting selesai, uji kontrak vs PHP lulus, sudah terpasang di staging dan produksi |

Routing di produksi: `deploy/nginx-app-be-go.conf` mengalihkan dua endpoint
(absen masuk dan absen pulang) ke Go lewat `127.0.0.1:8095`, sementara
`/geten-go/` dipakai untuk perbandingan dengan PHP. Kode PHP tidak dihapus,
jadi membalikkan cukup menghapus berkas include di folder conf web lalu
reload nginx. Instansi staging berjalan di `127.0.0.1:8096` dengan berkas
`deploy/nginx-app-be-go-staging.conf`.

## Aturan yang harus dijaga saat memporting endpoint baru

1. **Kontrak JSON sama persis, byte per byte.** Balasan PHP memakai
   `json_encode(array_merge($data, $extra))`: field extra menimpa field dasar di
   tempatnya, jadi `status` pada jawaban sukses berisi `ontime`/`late`, bukan
   `true`. Balasan Go disusun berurutan (lihat `internal/balasan`), dengan
   escape `\/` dan `\uXXXX` seperti `json_encode` PHP. Uji kontrak membandingkan
   byte, bukan hanya isi field.
2. **Session SQL sama.** `geten/connection.php` menjalankan
   `SET SESSION sql_mode = ''`. Go harus melakukan hal yang sama lewat parameter
   DSN `sql_mode=''`, kalau tidak INSERT yang kolomnya tidak punya default
   akan gagal di Go tapi berhasil di PHP.
3. **Susunan `.env` sama.** `env_loader.php` memuat `.env` lalu menimpanya dengan
   `.env.<APP_ENV>`. Di produksi `DB_HOST`, `DB_USER`, dan `DB_NAME` datang dari
   `.env.production`. Go harus menirukan susunan itu, kalau tidak ia screech
   database yang salah tanpa error yang jelas.
4. **Zona waktu Asia/Jakarta** dan nama hari Indonesia (`Ahad`..`Sabtu`) sama,
   termasuk kolom `created_at` di `activity_log`.
5. **Jarak lokasi** memakai rumus PHP apa adanya, termasuk faktor 1.609344 pada
   mil laut (bukan yard). Nilai harus cocok sampai meter.
6. **Aturan sesi absen** (`fungsi_absensi.php`): sesi terbuka, absen basi (>18 jam),
   dan pasangan logout lewat kolom `sesi`.
7. **Satu request = satu tulisan.** Jangan menulis ulang request yang sama ke
   server lain setelah gagal (berisiko dobel tulis).
8. **Log aktivitas** (`activity_log`) wajib ditulis di SETIAP cabang jawaban,
   termasuk yang ditolak, dengan `result` (`sukses`/`gagal`/`ditolak`) dan
   `reason` yang sama seperti `reply()` PHP. Log hilang berarti jejak pemeriksaan
   staff hilang.
9. **Masukan tidak_valid ditiru apa adanya.** `mock` yang tidak dikirim berarti
   `false`, angka dibaca seperti `floatval` PHP (teks bukan angka berarti 0), dan
   body `application/x-www-form-urlencoded` boleh (PHP membaca `$_POST`).
10. **CORS harus ada** kalau endpointnya dipakai Flutter web: `Access-Control-Allow-Origin`,
    `Access-Control-Allow-Headers`, `Access-Control-Allow-Methods`, dan jawaban
    untuk preflight `OPTIONS`.

## Menjalankan secara lokal

```bash
go build ./cmd/app-be-go
API_GO_ENV_FILE=../aplikasi/.env ./app-be-go
```

Port default `127.0.0.1:8095`. `GET /healthz` memeriksa koneksi database.

## Uji

```bash
go test ./...
```

Uji kontrak (`internal/absensi/kontrak_test.go` dan `kontrak_tambahan_test.go`)
membandingkan byte jawaban Go dengan jawaban PHP atas request yang sama:
kunci tidak dikenal, lokasi palsu, terlalu jauh, absen berhasil, `mock` tidak
dikirim, body urlencoded, koordinat bukan angka, dan key kosong. Uji lain
memeriksa isi `activity_log`, bentuk balasan, pembacaan `.env`, dan CORS. Akun
uji sintetis dibuat dan dihapus oleh test itu sendiri. Uji kontrak dilewati
otomatis kalau PHP lokal atau database lokal tidak terjangkau.

## Deploy

Binary dikirim ke server, lalu `scripts/deploy.sh` dijalankan sebagai root:

```bash
bash deploy.sh /home/hasan/app-be-go.tar.gz staging
bash deploy.sh /home/hasan/app-be-go.tar.gz production
```

Service: `deploy/app-be-go.service` (produksi, porta 8095) dan
`deploy/app-be-go-staging.service` (staging, porta 8096). Keduanya systemd dengan
`GOMAXPROCS=2` dan batas memori 256 MB. Konfigurasi DB dan `WIFI_ALLOWED_IP`
dibaca dari `.env` docroot PHP yang sama, jadi tidak ada dua sumber kebenaran.

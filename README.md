# api-go

Potongan API mobile (`geten/`) yang ditulis ulang di Go, sementara backend PHP
(`apps/aplikasi`) masih melayani bagian lain. Strategi strangler: satu endpoint
dipindah ke Go, sisanya tetap PHP, kontrak JSON tidak berubah sama sekali.

## Status

| Potongan | Endpoint | Status |
|---|---|---|
| Absensi | `POST /geten/attendance/presencenormal.php` | porting selesai + uji kontrak vs PHP lulus |
| Absensi | `GET /geten/settings/wificonfig.php` | porting selesai (dipakai alur Wi-Fi dan probe fallback) |

## Aturan yang harus dijaga saat memporting endpoint baru

1. **Kontrak JSON sama persis.** Aplikasi membaca `status`, `errCode`, `msg`, dan
   field tambahan. Balasan PHP memakai `json_encode(array_merge($data, $extra))`:
   field extra menimpa field dasar, jadi `status` pada jawaban sukses berisi
   `ontime`/`late`, bukan `true`.
2. **Session SQL sama.** `geten/connection.php` menjalankan
   `SET SESSION sql_mode = ''`. Go harus melakukan hal yang sama lewat parameter
   DSN `sql_mode=''`, kalau tidak INSERT yang kolomnya tidak punya default
   akan gagal di Go tapi berhasil di PHP.
3. **Zona waktu Asia/Jakarta** dan nama hari Indonesia (`Ahad`..`Sabtu`) sama.
4. **Jarak lokasi** memakai rumus PHP apa adanya, termasuk faktor 1.609344 pada
   mil laut (bukan yard). Nilai harus cocok sampai meter.
5. **Aturan sesi absen** (`fungsi_absensi.php`): sesi terbuka, absen basi (>18 jam),
   dan pasangan logout lewat kolom `sesi`.
6. **Satu request = satu tulisan.** Jangan menulis ulang request yang sama ke
   server lain setelah gagal (berisiko dobel tulis).
7. **Log aktivitas** (`activity_log`) tetap ditulis dengan isi yang sama supaya
   jejak pemeriksaan staff tetap utuh.

## Menjalankan secara lokal

```bash
go build ./cmd/api-go
API_GO_ENV_FILE=../aplikasi/.env ./api-go
```

Port default `127.0.0.1:8095`. `GET /healthz` memeriksa koneksi database.

## Uji

```bash
go test ./...
```

`internal/absensi/kontrak_test.go` membandingkan jawaban Go dengan jawaban PHP
atas request yang sama (kunci tidak dikenal, lokasi palsu, lokasi terlalu jauh,
dan absen berhasil) memakai akun uji sintetis di database lokal. Akun dan baris
absensinya dihapus setelah test.

## Deploy

Binary dikirim ke server, lalu `scripts/deploy.sh` dijalankan sebagai root:

```bash
bash deploy.sh /home/hasan/api-go.tar.gz
```

Service: `deploy/api-go.service` (systemd, `GOMAXPROCS=2`, batas memori 256 MB).
Konfigurasi DB dan `WIFI_ALLOWED_IP` dibaca dari `.env` docroot PHP yang sama,
jadi tidak ada dua sumber kebenaran.

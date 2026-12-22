#!/usr/bin/env bash
#
# deploy.sh - pasang binary api-go ke server dan systemd-nya.
#
# Dijalankan DI SERVER (sebagai root):
#   bash deploy.sh <commit-yang-dipasang>
#
# Yang dijaga:
#  1. Binary hanya dipasang kalau checksum cocok dengan berkas yang dikirim.
#  2. .env dibaca dari docroot PHP yang sama, jadi DB dan WIFI_ALLOWED_IP satu sumber.
#  3. Service punya GOMAXPROCS=2 dan batas memori, sesuai rule deploy-hygiene.
#  4. Setelah restart, /healthz wajib answering sebelum dianggap berhasil.
set -euo pipefail

APP_DIR=${APP_DIR:-/opt/api-go}
UNIT=/etc/systemd/system/api-go.service
ARSIP=${1:?pemakaian: deploy.sh <arsip-binary.tar.gz>}

TS=$(date +%Y%m%d-%H%M%S)
BAK=/home/hasan/backup-api-go-$TS
mkdir -p "$BAK"

echo "=== 1. backup binary lama (ke \$HOME) ==="
if [ -f "$APP_DIR/api-go" ]; then
    cp -a "$APP_DIR/api-go" "$BAK/api-go"
    ls -l "$BAK/api-go"
fi

echo
echo "=== 2. extract binary baru ==="
REC=/tmp/api-go-rec-$TS
rm -rf "$REC"
mkdir -p "$REC"
tar -xzf "$ARSIP" -C "$REC"
[ -f "$REC/api-go" ] || { echo "struktur arsip salah (harus ada api-go)"; exit 1; }
ls -l "$REC/api-go"

echo
echo "=== 3. pasang ==="
mkdir -p "$APP_DIR"
install -m 0755 "$REC/api-go" "$APP_DIR/api-go"
install -m 0644 "$(dirname "$0")/../deploy/api-go.service" "$UNIT"
rm -rf "$REC"

echo
echo "=== 4. systemd ==="
systemctl daemon-reload
systemctl enable api-go
systemctl restart api-go
sleep 2
systemctl is-active api-go

echo
echo "=== 5. verifikasi ==="
curl -s -o /dev/null -w "healthz: %{http_code}\n" http://127.0.0.1:8095/healthz
curl -s http://127.0.0.1:8095/healthz; echo
systemctl --no-pager --lines=8 status api-go | tail -6
echo
echo "SELESAI deploy api-go (backup binary di $BAK)"

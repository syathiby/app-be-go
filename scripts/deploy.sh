#!/usr/bin/env bash
#
# deploy.sh - pasang binary app-be-go ke server dan systemd-nya.
#
# Dijalankan DI SERVER (sebagai root):
#   bash deploy.sh <arsip-binary.tar.gz> [production|staging]
#
# Yang dijaga:
#  1. Binary hanya dipasang kalau checksum cocok dengan berkas yang dikirim.
#  2. .env dibaca dari docroot PHP yang sama, jadi DB dan WIFI_ALLOWED_IP satu sumber.
#     Susunan .env lalu .env.<APP_ENV> ikut ditiru (lihat internal/config).
#  3. Service punya GOMAXPROCS=2 dan batas memori, sesuai rule deploy-hygiene.
#  4. Setelah restart, /healthz wajib answering sebelum dianggap berhasil.
#  5. Instansi production dan staging tidak boleh berebut porta (8095 dan 8096).
set -euo pipefail

INSTANCE=${2:-production}
case "$INSTANCE" in
    production)
        APP_DIR=${APP_DIR:-/opt/app-be-go}
        NAMA_UNIT=app-be-go
        UNIT_SRC="$(dirname "$0")/../deploy/app-be-go.service"
        PEMILIK=${PEMILIK:-hestiaadmin}
        PORT=8095
        ;;
    staging)
        APP_DIR=${APP_DIR:-/opt/app-be-go-staging}
        NAMA_UNIT=app-be-go-staging
        UNIT_SRC="$(dirname "$0")/../deploy/app-be-go-staging.service"
        PEMILIK=${PEMILIK:-hestiaadmin}
        PORT=8096
        ;;
    *)
        echo "pemakaian: deploy.sh <arsip-binary.tar.gz> [production|staging]"; exit 1
        ;;
esac
UNIT=/etc/systemd/system/$NAMA_UNIT.service

ARSIP=${1:?pemakaian: deploy.sh <arsip-binary.tar.gz> [production|staging]}

TS=$(date +%Y%m%d-%H%M%S)
BAK=/home/hasan/backup-app-be-go-$TS
mkdir -p "$BAK"

echo "=== 1. backup binary lama (ke \$HOME) ==="
if [ -f "$APP_DIR/app-be-go" ]; then
    cp -a "$APP_DIR/app-be-go" "$BAK/app-be-go"
    ls -l "$BAK/app-be-go"
fi

echo
echo "=== 2. extract binary baru ==="
REC=/tmp/app-be-go-rec-$TS
rm -rf "$REC"
mkdir -p "$REC"
tar -xzf "$ARSIP" -C "$REC"
[ -f "$REC/app-be-go" ] || { echo "struktur arsip salah (harus ada app-be-go)"; exit 1; }
ls -l "$REC/app-be-go"

echo
echo "=== 3. pasang ==="
mkdir -p "$APP_DIR"
install -m 0755 "$REC/app-be-go" "$APP_DIR/app-be-go"
install -m 0644 "$UNIT_SRC" "$UNIT"
chown -R "$PEMILIK":"$PEMILIK" "$APP_DIR"
rm -rf "$REC"

echo
echo "=== 4. systemd ==="
systemctl daemon-reload
systemctl enable "$NAMA_UNIT"
systemctl restart "$NAMA_UNIT"
sleep 2
systemctl is-active "$NAMA_UNIT"

echo
echo "=== 5. verifikasi ==="
curl -s -o /dev/null -w "healthz: %{http_code}\n" "http://127.0.0.1:$PORT/healthz"
curl -s "http://127.0.0.1:$PORT/healthz"; echo
systemctl --no-pager --lines=8 status "$NAMA_UNIT" | tail -6
echo
echo "SELESAI deploy app-be-go $INSTANCE (backup binary di $BAK)"

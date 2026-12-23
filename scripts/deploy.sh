#!/usr/bin/env bash
#
# deploy.sh - install the app-be-go binary on the server plus its systemd unit.
#
# Run ON THE SERVER (as root):
#   bash deploy.sh <binary-archive.tar.gz> [production|staging]
#
# What it guarantees:
#  1. The binary is installed only when its checksum matches the shipped file.
#     The optional <archive>.sha256 file is verified when it is present; the
#     deploy stops on a mismatch.
#  2. .env is read from the same PHP document root, so the database and
#     WIFI_ALLOWED_IP have a single source of truth. The .env then
#     .env.<APP_ENV> layering is mirrored (see internal/config).
#  3. The service sets GOMAXPROCS=2 and a memory cap, per the deploy-hygiene
#     rules.
#  4. After the restart, /healthz must answer before the deploy counts as
#     successful.
#  5. The production and staging instances must not fight over ports (8095
#     and 8096).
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
        echo "usage: deploy.sh <binary-archive.tar.gz> [production|staging]"; exit 1
        ;;
esac
UNIT=/etc/systemd/system/$NAMA_UNIT.service
BERKAS_FALLBACK=/etc/app-be-go/php-base.env
if [ "$INSTANCE" = "staging" ]; then
    BERKAS_FALLBACK=/etc/app-be-go/php-base-staging.env
fi

ARSIP=${1:?usage: deploy.sh <binary-archive.tar.gz> [production|staging]}

TS=$(date +%Y%m%d-%H%M%S)
BAK=/home/hasan/backup-app-be-go-$TS
mkdir -p "$BAK"

echo "=== 1. back up the old binary (into \$HOME) ==="
if [ -f "$APP_DIR/app-be-go" ]; then
    cp -a "$APP_DIR/app-be-go" "$BAK/app-be-go"
    ls -l "$BAK/app-be-go"
fi

if [ -f "$ARSIP.sha256" ]; then
    echo
    echo "=== 1b. verify checksum ==="
    ( cd "$(dirname "$ARSIP")" && sha256sum -c "$(basename "$ARSIP").sha256" ) || { echo "checksum mismatch, aborting"; exit 1; }
else
    echo
    echo "WARNING: no checksum file next to the archive, skipping the integrity check"
fi

echo
echo "=== 2. extract the new binary ==="
REC=/tmp/app-be-go-rec-$TS
rm -rf "$REC"
mkdir -p "$REC"
tar -xzf "$ARSIP" -C "$REC"
[ -f "$REC/app-be-go" ] || { echo "wrong archive layout (app-be-go must be present)"; exit 1; }
ls -l "$REC/app-be-go"

echo
echo "=== 3. install ==="
mkdir -p "$APP_DIR"
install -m 0755 "$REC/app-be-go" "$APP_DIR/app-be-go"
install -m 0644 "$UNIT_SRC" "$UNIT"
chown -R "$PEMILIK":"$PEMILIK" "$APP_DIR"
rm -rf "$REC"

if [ ! -f "$BERKAS_FALLBACK" ]; then
    echo "berkas fallback PHP tidak ada: $BERKAS_FALLBACK"
    echo "unggahan foto absen tidak akan tersimpan; buat berkas itu dulu"
    exit 1
fi

echo
echo "=== 4. systemd ==="
systemctl daemon-reload
systemctl enable "$NAMA_UNIT"
systemctl restart "$NAMA_UNIT"
sleep 2
systemctl is-active "$NAMA_UNIT"

echo
echo "=== 5. verify ==="
curl -s -o /dev/null -w "healthz: %{http_code}\n" "http://127.0.0.1:$PORT/healthz"
curl -s "http://127.0.0.1:$PORT/healthz"; echo
systemctl --no-pager --lines=8 status "$NAMA_UNIT" | tail -6
echo
echo "DONE app-be-go deploy $INSTANCE (binary backup in $BAK)"

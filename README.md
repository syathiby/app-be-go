# app-be-go

Mobile API slices (`geten/`) rewritten in Go, while the PHP backend
(`apps/aplikasi`) keeps serving everything else. Strangler strategy: one
endpoint moves to Go, the rest stay on PHP, and the JSON contract never changes.

## Repository conventions

This repository is **public**, so everything that ships with it is written in
English:

1. **Documentation, README, and inline comments** in English.
2. **Commit messages** in English, short and single-purpose.
3. **File names, package names, and identifiers** in English.
4. **Database design notes** (table purpose, column meaning, query notes) in
   English, even when the columns themselves keep their existing names.
   Exception: **API response strings stay exactly as PHP writes them** (day
   names, error messages, `result`/`reason` values). Those are contract, not
   documentation, and changing them breaks the byte-identical comparison.
5. **Credentials never enter the repository.** Database settings, tokens, and
   service account files are read from the environment at runtime.
6. **The published surface stays small.** Only the code needed to run the
   service is tracked; local notes and scratch files are ignored.

The wider Indonesian ecosystem (PHP backend, workspace docs) keeps its own
language; the rule above applies to this repository only.

## Status

| Slice | Endpoint | Status |
|---|---|---|
| Attendance | `POST /geten/attendance/presencenormal.php` | ported, contract tests against PHP pass, live in staging and production |
| Attendance | `GET /geten/settings/wificonfig.php` | ported (used by the Wi-Fi flow and the fallback probe), live in staging and production |
| Attendance | `POST /geten/profile/logout.php` (check-out) | ported, contract tests against PHP pass, live in staging and production |
| Attendance | `POST /geten/attendance/presence.php` (check-in) | ported, 8 contract scenarios byte-identical to PHP |
| Attendance | `GET /geten/attendance/finish.php` (staff check-out) | ported, 6 contract scenarios byte-identical to PHP |
| Attendance | `POST /geten/attendance/reasonfinish.php` (check-out reason) | ported, 6 contract scenarios byte-identical to PHP |
| Staff data | `GET /geten/settings/datastaff.php` | ported, contract scenarios byte-identical to PHP |
| Staff data | `GET /geten/attendance/datastaff.php` | ported, contract scenarios byte-identical to PHP |
| Wali | `GET /geten/wali/notifikasi.php` | ported, 17 contract scenarios byte-identical to PHP |
| Wali | `GET /geten/wali/kantin.php` | ported, 17 contract scenarios byte-identical to PHP |
| Notification | `GET /geten/notifikasi/unread.php` (staff badge) | ported, contract scenarios byte-identical to PHP |
| Staff data | `GET /geten/profile/dataaccount.php` | ported, 6 contract scenarios byte-identical to PHP |
| Staff data | `GET /geten/settings/detailstore.php` | ported, 9 contract scenarios byte-identical to PHP |
| Dormitory | `GET /geten/kelas/listgedung.php` | ported, contract scenarios byte-identical to PHP |
| Dormitory | `GET /geten/kelas/listgedungasrama.php` | ported, contract scenarios byte-identical to PHP |
| Dormitory | `GET /geten/kelas/listgedungpresensi.php` | ported, contract scenarios byte-identical to PHP |
| Dormitory | `GET /geten/kelas/listgedungkelas.php` | ported, contract scenarios byte-identical to PHP |
| Dormitory | `GET /geten/kelas/listgedungmakan.php` | ported, contract scenarios byte-identical to PHP |
| Kiosk | `GET /tap/get_status_makan.php` | ported, 8 contract scenarios byte-identical to PHP |
| Kiosk | `GET /tap/get_status.php` | ported, 8 contract scenarios byte-identical to PHP |
| WordPress | `GET /geten/wordpress_proxy.php/<path>` (news feed) | ported, contract scenarios byte-identical to PHP, answered from a cache |
| WordPress | `GET /wordpress_images.php?url=<path>` (news images) | ported, contract scenarios byte-identical to PHP, answered from a cache |

Production routing: `deploy/nginx-app-be-go.conf` sends the migrated
endpoints (attendance check-in and check-out, the staff dashboard and
account endpoints, the notification badge, plus the two kiosk polling
endpoints under `/tap/`) to Go on `127.0.0.1:8095`, while `/geten-go/` stays
available for A/B comparison against PHP. The PHP code is never deleted,
so reverting means removing the include file from the web conf folder and
reloading nginx. The staging instance runs on `127.0.0.1:8096` with
`deploy/nginx-app-be-go-staging.conf`. Install the binary first
(`scripts/deploy.sh`), then the nginx include: the other way round the
endpoints answer 502.

## Rules to preserve when porting a new endpoint

1. **Byte-identical JSON contract.** PHP answers with
   `json_encode(array_merge($data, $extra))`: extra fields overwrite base
   fields in place, so `status` in a successful answer holds `ontime`/`late`,
   not `true`. Go answers are assembled in order (see `internal/balasan`), with
   `\/` and `\uXXXX` escaping exactly like PHP `json_encode`. Contract tests
   compare bytes, not just field values.
2. **Same SQL session mode.** `geten/connection.php` runs
   `SET SESSION sql_mode = ''`. Go must do the same through the DSN parameter
   `sql_mode=''`; without it, INSERTs that omit columns without a default fail
   in Go but succeed in PHP.
3. **Same `.env` layering.** `env_loader.php` loads `.env` and then overrides it
   with `.env.<APP_ENV>`. In production `DB_HOST`, `DB_USER`, and `DB_NAME`
   come from `.env.production`. Go must mirror that layering, otherwise it
   silently talks to the wrong database.
4. **Asia/Jakarta timezone** and the Indonesian day names (`Ahad`..`Sabtu`),
   including the `created_at` column in `activity_log`.
5. **Location distance** uses the PHP formula as-is, including the `1.609344`
   factor applied to nautical miles (not yards). Values must match to the meter.
6. **Attendance session rules** (`fungsi_absensi.php`): open session, stale
   check-in (older than 18 hours), and check-out pairing through the `sesi`
   column.
7. **One request, one write.** Never replay the same request against another
   server after a failure (that risks a double write).
8. **Activity logging** (`activity_log`) is mandatory on EVERY answer branch,
   including rejections, with the same `result` (`sukses`/`gagal`/`ditolak`)
   and `reason` values as the PHP `reply()` helper. A missing log removes the
   audit trail of staff checks.
9. **Invalid input must behave like PHP.** A missing `mock` means `false`,
   numbers are read like PHP `floatval` (non-numeric text becomes 0), and
   `application/x-www-form-urlencoded` bodies are accepted (PHP reads
   `$_POST`).
10. **CORS is required** when the endpoint is used by the Flutter web build:
    `Access-Control-Allow-Origin`, `Access-Control-Allow-Headers`,
    `Access-Control-Allow-Methods`, and an answer for the `OPTIONS` preflight.
11. **DATE and DATETIME columns are read as time values.** The DSN sets
    `parseTime=true`, so the driver hands those columns over as `time.Time`.
    Scanning them into a string produces an RFC3339 timestamp
    (`2026-12-21T00:00:00+07:00`) where PHP reads `2026-12-21`, and any date
    comparison or format then silently drifts. Read them into `sql.NullTime`
    and format them the way PHP formats them (`2006-01-02` for a date,
    `02 Jan 15:04` for the kiosk timestamps).

## Run locally

```bash
go build ./cmd/app-be-go
API_GO_ENV_FILE=../aplikasi/.env ./app-be-go
```

Default port `127.0.0.1:8095`. `GET /healthz` checks the database connection.

## Tests

```bash
go test -p 1 -count=1 ./...
```

`-p 1` runs the packages one at a time. Several contract tests share the same
local database, and one of them answers with the full staff list, so two
packages running side by side would see different rows between the PHP call and
the Go call.

`-count=1` disables the test cache. A cached result keeps the verdict of an
earlier run, so a change that breaks a contract test can still look green.

The PHP origin is read from `API_GO_PHP_URL` and defaults to
`http://localhost/aplikasi/geten/`. The comparison is on the JSON payload: a
development PHP build prints notices before the payload, and the helper strips
that prefix before comparing. A production PHP build answers with the payload
only.

The contract tests (`internal/absensi/kontrak_test.go`,
`kontrak_tambahan_test.go`, `kontrak_pulang_test.go`) compare the bytes of the Go
answer with the bytes of the PHP answer for the same request: unknown key, fake
location, too far away, successful check-in, missing `mock`, urlencoded body,
non-numeric coordinates, and empty key. Other tests cover the `activity_log`
contents, the answer shape, `.env` parsing, and CORS. Synthetic test accounts
are created and removed by the tests themselves. The contract tests are skipped
when the local PHP runtime or the local database is unreachable.

## Photo uploads

`attendance/presence.php` accepts an optional photo. The upload path stays on
PHP: when the request carries a file, the Go service forwards the untouched
body to the PHP origin and returns its answer unchanged. The re-encoding and
payload stripping of the image therefore stay in one place.

The fallback target comes from the environment:

- `API_GO_PHP_BASE_URL` - base URL of the PHP origin, for example `http://127.0.0.1:8080`
- `API_GO_PHP_HOST` - host header sent with that request, for example `aplikasi.syathiby.id`

Without those variables the service still answers, but a request with a photo
is stored without the photo.

## Deploy

The binary is copied to the server, then `scripts/deploy.sh` runs on the server
as root. The script refuses to install when the PHP fallback file is missing,
because the attendance photo would be dropped silently:

```bash
sha256sum app-be-go.tar.gz > app-be-go.tar.gz.sha256   # optional integrity file
scp app-be-go.tar.gz app-be-go.tar.gz.sha256 server:/home/hasan/
bash deploy.sh /home/hasan/app-be-go.tar.gz staging
bash deploy.sh /home/hasan/app-be-go.tar.gz production
```

When the `.sha256` file sits next to the archive, the script verifies it and
stops on a mismatch. Without that file the deploy continues with a warning.

Services: `deploy/app-be-go.service` (production, port 8095) and
`deploy/app-be-go-staging.service` (staging, port 8096). Both are systemd units
with `GOMAXPROCS=2` and a memory cap of 256 MB. Database settings and
`WIFI_ALLOWED_IP` are read from the `.env` of the same PHP document root, so
there is a single source of truth.
12. **URLs built from the request must use the same base as PHP.** The PHP
    helpers `syathiby_url_dasar()` and `syathiby_url_geten()` build the
    address of the images and files from the scheme the visitor really used
    (Cloudflare header first, then the proxy headers) and the host of the
    request. `internal/alamat` does the same; the nginx include therefore
    passes `X-Forwarded-Proto $scheme`, because PHP also falls back to
    `SERVER_PORT=443` when no proxy header is present.
13. **`debug_now` is part of the contract.** Some endpoints let the caller
    ask for a different moment in time, used by the Flutter app to simulate
    a shift in local development. PHP only honours it when the debug flag is
    on and the request comes from the machine itself or a private network;
    the same rule applies in Go, otherwise the local simulation silently
    stops working after the endpoint moves.

14. **The WordPress proxy answers from a cache.** `geten/wordpress_proxy.php`
    and `wordpress_images.php` forward every request to syathiby.id, which
    costs one to two seconds per call on the phone. The Go version keeps the
    answer for `WP_CACHE_TTL` seconds (REST) and `WP_IMAGE_TTL` seconds
    (images). Two details stay part of the contract: the body is passed
    through unchanged, and because PHP escapes the slashes inside the JSON
    the image URLs are rewritten in the escaped form as well. The address of
    the image proxy depends on the host of the request: on localhost it points
    to `/aplikasi/wordpress_images.php`, everywhere else to
    `aplikasi.syathiby.id`.

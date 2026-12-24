#!/usr/bin/env bash
# Nightly off-host backup: pg_dump (scripts/backup.sh) -> encrypt with age -> upload to S3-compatible object storage (Vultr) -> prune.
#
#   scripts/backup-offsite.sh            # run from cron; settings come from ~/.hawkeye-host.env (written from the secret manager by
#                                        scripts/sync-secrets.sh), else ~/.hawkeye-backup.env (the older file), or the environment
#
# When this server also has credentials for the secret manager (~/.hawkeye-infisical.env), every run uploads an encrypted copy of ALL the
# settings next to the dump (secrets/hawkeye-secrets-<time>.json.age, same age key). It is the way back if the secret manager is ever lost,
# and a failure to make it is reported but never fails the database backup.
#
# Alerts: with HEALTHCHECKS_API_KEY set (a host setting in the secret manager), each run reports to two healthchecks.io checks, which this
# script creates with all your integrations attached: "HawkEye nightly backup" (the database dump) and "HawkEye settings copy". Each expects a
# report every day with 3 hours' grace, so a night that fails says what failed, and a night that never runs alerts you when the grace ends.
#
# Settings (all required unless noted):
#   AGE_RECIPIENT      age PUBLIC key (age1...). Dumps hold customer emails and monitor URLs, so they are encrypted before they leave the
#                      host. Keep the matching private key in a password manager, never on this server or in the bucket.
#   BACKUP_ENDPOINT    object storage host, e.g. ewr1.vultrobjects.com
#   BACKUP_BUCKET      bucket name (private)
#   BACKUP_ACCESS_KEY / BACKUP_SECRET_KEY
#   DB_CONTAINER       default hawkeye-db-1      DB_USER default hawkeye      DB_NAME default monitoring
#   BACKUP_DIR         local staging dir, default ~/backups (last 3 days kept)
#   RETENTION_DAYS     how long dumps stay in the bucket, default 30
# Needs: docker, age, rclone (sudo apt install age rclone).
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="${BACKUP_ENV:-$HOME/.hawkeye-backup.env}"
HOST_ENV="${HAWKEYE_HOST_ENV:-$HOME/.hawkeye-host.env}"
if [ -f "$ENV_FILE" ]; then set -a; . "$ENV_FILE"; set +a; fi
if [ -f "$HOST_ENV" ]; then set -a; . "$HOST_ENV"; set +a; fi   # the secret manager's values win over the older file

report() { # "check name" ok|fail [why]: never fails the backup, and does nothing without HEALTHCHECKS_API_KEY
  local url
  url="$(python3 "$HERE/regions.py" healthcheck "$1" 86400 10800 2>/dev/null)" || return 0
  [ -n "$url" ] || return 0
  if [ "$2" = ok ]; then curl -fsS -m 10 --retry 2 -o /dev/null "$url" || true
  else curl -fsS -m 10 --retry 2 -o /dev/null "$url/fail" --data-raw "${3:-}" || true; fi
}
# Any stop before the database backup is proven (a missing setting, the dump, the upload) reports which step it was in.
STEP="reading its settings"; DB_DONE=""
trap 'rc=$?; [ -n "$DB_DONE" ] || report "HawkEye nightly backup" fail "The nightly database backup on $(hostname) failed while $STEP. Details: ~/backups/backup.log"; exit "$rc"' EXIT
for v in AGE_RECIPIENT BACKUP_ENDPOINT BACKUP_BUCKET BACKUP_ACCESS_KEY BACKUP_SECRET_KEY; do
  [ -n "${!v:-}" ] || { STEP="reading its settings ($v is not set)"; echo "set $v" >&2; exit 1; }
done
OUT="${BACKUP_DIR:-$HOME/backups}"; RETENTION="${RETENTION_DAYS:-30}"
STEP="checking its tools"
for bin in docker age rclone; do command -v "$bin" >/dev/null || { echo "$bin is not installed" >&2; exit 1; }; done

# rclone configured entirely from the environment: no credentials file on disk beyond the env file.
export RCLONE_CONFIG_OFFSITE_TYPE=s3 RCLONE_CONFIG_OFFSITE_PROVIDER=Other
export RCLONE_CONFIG_OFFSITE_ENDPOINT="https://$BACKUP_ENDPOINT"
export RCLONE_CONFIG_OFFSITE_ACCESS_KEY_ID="$BACKUP_ACCESS_KEY" RCLONE_CONFIG_OFFSITE_SECRET_ACCESS_KEY="$BACKUP_SECRET_KEY"
DEST="offsite:$BACKUP_BUCKET/db"

STEP="taking the dump"
AGE_RECIPIENT="$AGE_RECIPIENT" "$HERE/backup.sh" --docker "${DB_CONTAINER:-hawkeye-db-1}" --user "${DB_USER:-hawkeye}" --db "${DB_NAME:-monitoring}" \
  --out "$OUT" --keep-days 3
FILE="$(ls -t "$OUT"/hawkeye-*.dump.age | head -1)"
STEP="uploading the dump"
rclone copy "$FILE" "$DEST/" --checksum
rclone copy "$FILE.sha256" "$DEST/" --checksum
# Prove it arrived with the right size before reporting success.
STEP="checking the uploaded size"
REMOTE_SIZE="$(rclone size "$DEST/$(basename "$FILE")" --json | sed -n 's/.*"bytes":\([0-9]*\).*/\1/p')"
[ "$REMOTE_SIZE" = "$(wc -c < "$FILE" | tr -d ' ')" ] || { echo "upload size mismatch (remote $REMOTE_SIZE)" >&2; exit 1; }
STEP="deleting dumps older than ${RETENTION} days"
rclone delete "$DEST/" --min-age "${RETENTION}d" --include 'hawkeye-*'
DB_DONE=1
report "HawkEye nightly backup" ok
echo "offsite backup ok: $(basename "$FILE") -> $BACKUP_BUCKET/db/ (${REMOTE_SIZE} bytes), kept ${RETENTION} days"

# The settings, encrypted, beside the dump. fetch-secrets.py hands them straight to age: the plaintext is never written anywhere.
INFISICAL_ENV="${HAWKEYE_INFISICAL_ENV:-$HOME/.hawkeye-infisical.env}"
if [ -f "$INFISICAL_ENV" ]; then
  SECRETS_FILE="$OUT/hawkeye-secrets-$(date -u +%Y%m%dT%H%M%SZ).json.age"
  why=""
  # fetch-secrets.py's messages never contain a setting's value, so its last lines can go into the alert.
  if ! err="$(HAWKEYE_INFISICAL_ENV="$INFISICAL_ENV" python3 "$HERE/fetch-secrets.py" dump --encrypt-to "$AGE_RECIPIENT" --out "$SECRETS_FILE" 2>&1 >/dev/null)"; then
    printf '%s\n' "$err" >&2
    why="reading the settings from the secret manager failed: $(printf '%s\n' "$err" | tail -n 3)"
  elif ! rclone copy "$SECRETS_FILE" "offsite:$BACKUP_BUCKET/secrets/" --checksum; then
    why="uploading the encrypted copy to $BACKUP_BUCKET/secrets/ failed"
  elif ! rclone delete "offsite:$BACKUP_BUCKET/secrets/" --min-age "${RETENTION}d" --include 'hawkeye-secrets-*'; then
    why="deleting copies older than ${RETENTION} days from $BACKUP_BUCKET/secrets/ failed"
  fi
  if [ -z "$why" ]; then
    echo "offsite settings copy ok: $(basename "$SECRETS_FILE") -> $BACKUP_BUCKET/secrets/"
    report "HawkEye settings copy" ok
  else
    echo "WARNING: the encrypted copy of the settings was not made (the database backup above is fine): $why" >&2
    report "HawkEye settings copy" fail "The nightly encrypted copy of the settings on $(hostname) was not made: $why. The database backup is fine. Details: ~/backups/backup.log"
  fi
  rm -f "$OUT"/hawkeye-secrets-*.json.age   # never keep it on this server
fi

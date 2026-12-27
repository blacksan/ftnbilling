#!/usr/bin/env bash
# Put an OLT's login back after "ftnbilling-wipe": copies the sealed login and enable passwords of an OLT from a pre-wipe
# dump to the same OLT (matched by its serial number) in the live database. The values stay encrypted with DATA_KEY,
# which a wipe keeps; nothing is decrypted or printed.
#
#   sudo bash recover-olt-login.sh <serial> [dump]     (default dump: the newest pre-wipe-*.dump)
set -euo pipefail
APP=ftnbilling
SERIAL=${1:-}
BACKDIR=${FTN_BACKUP_DIR:-/var/backups/$APP}
LIVE=${FTN_DB:-ftnbilling}
SCRATCH=${LIVE}_olt_recover
if [ "${FTN_PGRUN+set}" = set ]; then read -r -a PG <<<"$FTN_PGRUN"; else PG=(runuser -u postgres --); fi
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
sql() { "${PG[@]}" psql -X -qAt -v ON_ERROR_STOP=1 "$@"; }

[[ $SERIAL =~ ^[A-Za-z0-9-]+$ ]] || die "give the OLT's serial number"
DUMP=${2:-$(ls -1t "$BACKDIR"/pre-wipe-*.dump 2>/dev/null | head -1)}
[ -r "$DUMP" ] || die "no pre-wipe dump found in $BACKDIR (run with sudo)"

stopped=0
finish() {
  [ "$stopped" = 0 ] || systemctl start "$APP" || printf 'ERROR: start it by hand: sudo systemctl start %s\n' "$APP" >&2
  "${PG[@]}" dropdb --if-exists "$SCRATCH" >/dev/null 2>&1 || true
}
trap finish EXIT

"${PG[@]}" dropdb --if-exists "$SCRATCH" >/dev/null 2>&1
"${PG[@]}" createdb "$SCRATCH"
"${PG[@]}" pg_restore --no-owner --no-privileges -t equipment -t olt_states -d "$SCRATCH" <"$DUMP" || die "could not read $DUMP"

row=$(sql -F ' ' -d "$SCRATCH" -c "SELECT e.mgmt_user, e.mgmt_pass, s.settings->>'enable_pass' FROM equipment e JOIN olt_states s ON s.id = e.id
  WHERE e.kind = 'olt' AND e.serial = '$SERIAL' AND e.mgmt_pass <> '' AND coalesce(s.settings->>'enable_pass','') <> ''")
[ -n "$row" ] || die "the dump has no OLT $SERIAL with a stored login and enable password; nothing was changed"
[ "$(printf '%s\n' "$row" | wc -l)" = 1 ] || die "the dump has more than one OLT $SERIAL; nothing was changed"
read -r U P E extra <<<"$row"
[ -n "$U" ] && [ -n "$P" ] && [ -n "$E" ] && [ -z "$extra" ] || die "the stored login could not be read; nothing was changed"
n=$(sql -d "$LIVE" -c "SELECT count(*) FROM equipment e JOIN olt_states s ON s.id = e.id WHERE e.kind = 'olt' AND e.serial = '$SERIAL'")
[ "$n" = 1 ] || die "ODIN has $n OLTs with serial $SERIAL and saved settings (1 is needed); nothing was changed"

# The service keeps its own copy of the data and would write the old values back.
if [ "${FTN_NO_RESTART:-0}" != 1 ]; then systemctl stop "$APP"; stopped=1; fi
sql -d "$LIVE" -v u="$U" -v p="$P" -v e="$E" -v s="$SERIAL" <<'SQL'
BEGIN;
UPDATE equipment SET mgmt_user = :'u', mgmt_pass = :'p' WHERE kind = 'olt' AND serial = :'s';
UPDATE olt_states SET settings = jsonb_set(settings, '{enable_pass}', to_jsonb(:'e'::text))
  WHERE id = (SELECT id FROM equipment WHERE kind = 'olt' AND serial = :'s');
COMMIT;
SQL
echo "done: OLT $SERIAL has its login name ($U), login password and enable password back"

#!/bin/sh
set -eu

NICKEL_HS_DIR="/mnt/onboard/.adds/nickel-hs"
BACKUP_DIR="$NICKEL_HS_DIR/backup"
CALENDAR_DIR="$NICKEL_HS_DIR/reading-calendar"
DATA_DIR="$CALENDAR_DIR/data"
FBINK="$NICKEL_HS_DIR/bin/fbink"
target_month=$(date +"%Y-%m")

case "${1:-}" in
"")
	dev_mode=false
	;;
--dev)
	dev_mode=true
	;;
*)
	echo "Usage: $0 [--dev]" >&2
	exit 2
	;;
esac

if [ "$dev_mode" = true ]; then
	CALENDAR_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
	DATA_DIR="$CALENDAR_DIR/data"

	"$CALENDAR_DIR/calculateReadingStatistics.sh" "$target_month" --dev
	cd "$CALENDAR_DIR"
	go run . -preview preview -data "$DATA_DIR" -month "$target_month"
	exit 0
fi

LOG_DIR="$NICKEL_HS_DIR/logs"
LOG_FILE="$LOG_DIR/reading-calendar.log"
mkdir -p "$LOG_DIR"
exec >"$LOG_FILE" 2>&1
echo "=== Reading Calendar started: $(date) ==="

showFailure() {
	status=$?
	if [ "$status" -ne 0 ]; then
		if [ -x "$FBINK" ]; then
			"$FBINK" -qpm -y -2 "Reading Calendar failed. Check logs."
		fi
	fi
}
trap showFailure EXIT

mkdir -p "$DATA_DIR"

# Remove files left behind by older Python packages.
rm -f "$CALENDAR_DIR/readingCalendar.py"
rm -f "$CALENDAR_DIR/config.ini" "$CALENDAR_DIR/config.ini.default"
# Remove the legacy monthly image cache.
rm -rf "$CALENDAR_DIR/image"

"$FBINK" -qpm -y -2 "Checking reading data..."
"$BACKUP_DIR/sync.sh" analytics

# Upgrade existing monthly JSON files that predate IsFinished.
JSON_SCHEMA_DIR="$DATA_DIR/.json-schema-v1"
mkdir -p "$JSON_SCHEMA_DIR"
for existing_file in "$DATA_DIR"/????-??.json; do
	[ -f "$existing_file" ] || continue
	existing_name=$(basename "$existing_file")
	existing_month=${existing_name%.json}
	migration_marker="$JSON_SCHEMA_DIR/$existing_month"

	[ -f "$migration_marker" ] && continue

	if grep -q '"IsFinished"[[:space:]]*:' "$existing_file"; then
		: >"$migration_marker"
		continue
	fi

	"$CALENDAR_DIR/calculateReadingStatistics.sh" "$existing_month"
	: >"$migration_marker"
done

"$FBINK" -qpm -y -2 "Updating reading statistics..."
"$CALENDAR_DIR/calculateReadingStatistics.sh" "$target_month"

"$FBINK" -qpm -y -2 "Opening Reading Calendar..."
cd "$CALENDAR_DIR"
./reading-calendar \
	-month "$target_month" \
	-data "$DATA_DIR" \
	-log "$LOG_FILE"

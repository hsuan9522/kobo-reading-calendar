#!/bin/sh
set -eu

NICKEL_HS_DIR="/mnt/onboard/.adds/nickel-hs"
BACKUP_DIR="$NICKEL_HS_DIR/backup"
CALENDAR_DIR="$NICKEL_HS_DIR/reading-calendar"
DATA_DIR="$CALENDAR_DIR/data"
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

	cd "$CALENDAR_DIR"
	go run . -p -m "$target_month" -d clara
	exit 0
fi

LOG_DIR="$NICKEL_HS_DIR/logs"
LOG_FILE="$LOG_DIR/reading-calendar.log"
mkdir -p "$LOG_DIR"
exec >>"$LOG_FILE" 2>&1
echo "=== Reading Calendar started: $(date) ==="

export LD_LIBRARY_PATH="$NICKEL_HS_DIR/lib:${LD_LIBRARY_PATH:-}"
FBINK_NOTIFY="$NICKEL_HS_DIR/bin/fbink-notify"
FBINK_LIBRARY="$NICKEL_HS_DIR/lib/libfbink.so.0"
FBINK_UTIL="$NICKEL_HS_DIR/bin/fbink-util"
SNAPSHOT="/tmp/kobo-reading-calendar-screen.bin"
LOCK_DIR="/tmp/kobo-reading-calendar.lock"
export HS_KOBO_BACKUP_SILENT=1

snapshot_taken=0
screen_restored=0
calendar_pid=

# A leftover PID may have been reused by an unrelated process, so also check
# that it is this script. If /proc is unreadable, assume it is still running.
isCalendarRunning() {
	[ -n "$1" ] && [ "$1" != "$$" ] && kill -0 "$1" 2>/dev/null || return 1
	[ -r "/proc/$1/cmdline" ] || return 0
	tr '\000' ' ' <"/proc/$1/cmdline" 2>/dev/null | grep -q 'readingCalendar\.sh'
}

acquireLock() {
	if mkdir "$LOCK_DIR" 2>/dev/null; then
		echo "$$" >"$LOCK_DIR/pid"
		return 0
	fi

	old_pid=""
	if [ -f "$LOCK_DIR/pid" ]; then
		old_pid=$(cat "$LOCK_DIR/pid" 2>/dev/null || true)
	fi
	if isCalendarRunning "$old_pid"; then
		echo "Reading Calendar is already running (PID $old_pid)." >&2
		return 1
	fi

	# rmdir only removes an empty directory, so drop the stale PID file first.
	rm -f "$LOCK_DIR/pid"
	rmdir "$LOCK_DIR" 2>/dev/null || true
	if mkdir "$LOCK_DIR" 2>/dev/null; then
		echo "$$" >"$LOCK_DIR/pid"
		return 0
	fi
	echo "Could not acquire Reading Calendar lock." >&2
	return 1
}

releaseLock() {
	if [ -f "$LOCK_DIR/pid" ]; then
		lock_pid=$(cat "$LOCK_DIR/pid" 2>/dev/null || true)
		if [ "$lock_pid" = "$$" ]; then
			rm -f "$LOCK_DIR/pid"
			rmdir "$LOCK_DIR" 2>/dev/null || true
		fi
	fi
}

if ! acquireLock; then
	exit 1
fi

restoreScreen() {
	if [ "$snapshot_taken" = "1" ] && [ "$screen_restored" = "0" ] &&
	   [ -x "$FBINK_UTIL" ]; then
		if "$FBINK_UTIL" "$FBINK_LIBRARY" restore "$SNAPSHOT"; then
			screen_restored=1
		else
			echo "Failed to restore the pre-calendar screen." >&2
		fi
	fi
	rm -f "$SNAPSHOT"
}

cleanupOnExit() {
	if [ -n "$calendar_pid" ] && kill -0 "$calendar_pid" 2>/dev/null; then
		kill -TERM "$calendar_pid" 2>/dev/null || true
		wait "$calendar_pid" 2>/dev/null || true
	fi
	restoreScreen
	releaseLock
}
trap cleanupOnExit EXIT
trap 'snapshot_taken=0; exit 129' HUP
trap 'snapshot_taken=0; exit 130' INT
trap 'snapshot_taken=0; exit 143' TERM

mkdir -p "$DATA_DIR"

# Remove files left behind by older Python packages.
rm -f "$CALENDAR_DIR/readingCalendar.py"
rm -f "$CALENDAR_DIR/config.ini" "$CALENDAR_DIR/config.ini.default"
rm -f "$CALENDAR_DIR/requirements-preview.txt"
rm -f "$CALENDAR_DIR/_fbink.py" "$CALENDAR_DIR/_fbink.so"
find "$CALENDAR_DIR" -type f -name '_fbink*.so' -delete
find "$CALENDAR_DIR" -type f -name '*.pyc' -delete
find "$CALENDAR_DIR" -type d -name '__pycache__' -exec rmdir '{}' ';' 2>/dev/null || true
# Remove the legacy monthly image cache.
rm -rf "$CALENDAR_DIR/image"

if [ -x "$FBINK_UTIL" ] &&
   "$FBINK_UTIL" "$FBINK_LIBRARY" snapshot "$SNAPSHOT"; then
	snapshot_taken=1
	if [ -x "$FBINK_NOTIFY" ]; then
		"$FBINK_NOTIFY" "$FBINK_LIBRARY" "Starting..." || true
	fi
else
	echo "Could not snapshot the screen; continuing without a notification." >&2
fi

calendar_status=0
set +e
if [ "$snapshot_taken" = "1" ] && [ -x "$FBINK_NOTIFY" ]; then
	"$FBINK_NOTIFY" "$FBINK_LIBRARY" "Syncing..." || true
fi
"$BACKUP_DIR/sync.sh" analytics
if [ "$?" -ne 0 ]; then
	calendar_status=1
fi

if [ "$snapshot_taken" = "1" ] && [ -x "$FBINK_NOTIFY" ]; then
	"$FBINK_NOTIFY" "$FBINK_LIBRARY" "Calculating..." || true
fi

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

	if ! "$CALENDAR_DIR/calculateReadingStatistics.sh" "$existing_month"; then
		calendar_status=1
	fi
	: >"$migration_marker"
done

if ! "$CALENDAR_DIR/calculateReadingStatistics.sh" "$target_month"; then
	calendar_status=1
fi

if [ "$calendar_status" -eq 0 ]; then
	cd "$CALENDAR_DIR"
	./reading-calendar \
		-nosnapshot \
		-m "$target_month" \
		-log "$LOG_FILE" &
	calendar_pid=$!
	wait "$calendar_pid"
	calendar_status=$?
	calendar_pid=
	# The calendar exits with 75 when another app or framebuffer takeover is detected.
	# Its old framebuffer snapshot must not overwrite the newly restored view.
	if [ "$calendar_status" -eq 75 ]; then
		snapshot_taken=0
		calendar_status=0
	fi
else
	if [ "$snapshot_taken" = "1" ] &&
	   [ -x "$FBINK_NOTIFY" ]; then
		"$FBINK_NOTIFY" "$FBINK_LIBRARY" "Loading failed, please check log." || true
		sleep 3
	fi
	restoreScreen
fi
set -e

exit "$calendar_status"

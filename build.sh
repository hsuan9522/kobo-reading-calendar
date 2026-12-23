#!/bin/sh
set -eu

PROJECT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
OUTPUT_DIR="$PROJECT_DIR/dist"
STAGING_DIR=$(mktemp -d)
PACKAGE_VERSION=${PACKAGE_VERSION:-$(git -C "$PROJECT_DIR" describe --tags --exact-match 2>/dev/null || printf 'dev')}

if [ -z "${BACKUP_SOURCE:-}" ]; then
    if [ -d "$PROJECT_DIR/vendor/hs-kobo-backup" ]; then
        BACKUP_SOURCE="$PROJECT_DIR/vendor/hs-kobo-backup"
    else
        BACKUP_SOURCE="$PROJECT_DIR/../hs-kobo-backup"
    fi
fi
if [ -z "${BACKUP_VERSION:-}" ]; then
    BACKUP_VERSION=$(git -C "$BACKUP_SOURCE" describe --tags --exact-match 2>/dev/null || tr -d '[:space:]' < "$PROJECT_DIR/HS_KOBO_BACKUP_VERSION")
fi

cleanup() {
    rm -rf "$STAGING_DIR"
}
trap cleanup EXIT INT TERM

ONBOARD_DIR="$STAGING_DIR/mnt/onboard"
NM_DIR="$ONBOARD_DIR/.adds/nm"
NICKEL_HS_DIR="$ONBOARD_DIR/.adds/nickel-hs"
BACKUP_DIR="$NICKEL_HS_DIR/backup"
CALENDAR_DIR="$NICKEL_HS_DIR/reading-calendar"

if [ ! -d "$BACKUP_SOURCE" ]; then
    echo "找不到 hs-kobo-backup：$BACKUP_SOURCE" >&2
    exit 1
fi
if [ ! -f "$BACKUP_SOURCE/vendor/lib/libsqlite3.so.0" ]; then
    echo "找不到 SQLite runtime library：$BACKUP_SOURCE/vendor/lib/libsqlite3.so.0" >&2
    exit 1
fi
if [ ! -f "$BACKUP_SOURCE/vendor/lib/libfbink.so.0" ]; then
    echo "找不到 FBInk library：$BACKUP_SOURCE/vendor/lib/libfbink.so.0" >&2
    exit 1
fi

mkdir -p "$NM_DIR" "$BACKUP_DIR" "$CALENDAR_DIR" "$NICKEL_HS_DIR/bin"
mkdir -p "$OUTPUT_DIR"
printf '%s\n' "$BACKUP_VERSION" > "$BACKUP_DIR/VERSION"
printf '%s\n' "$PACKAGE_VERSION" > "$CALENDAR_DIR/VERSION"

# Ensure the shared FBInk header is available to the CGo wrapper.
if [ ! -f "$BACKUP_SOURCE/vendor/include/fbink.h" ]; then
    echo "找不到 FBInk header：$BACKUP_SOURCE/vendor/include/fbink.h" >&2
    exit 1
fi
if [ ! -f "$BACKUP_SOURCE/src/fbinkNotify.c" ]; then
    echo "找不到共用 FBInk notification helper source：$BACKUP_SOURCE/src/fbinkNotify.c" >&2
    exit 1
fi
if [ ! -f "$BACKUP_SOURCE/src/fbinkUtil.c" ]; then
    echo "找不到共用 FBInk utility source：$BACKUP_SOURCE/src/fbinkUtil.c" >&2
    exit 1
fi
if [ -n "${KOBO_CC:-}" ]; then
    CC="$KOBO_CC"
elif [ -z "${CC:-}" ]; then
    CC=arm-kobo-linux-gnueabihf-gcc
fi
if ! command -v "$CC" >/dev/null 2>&1; then
    echo "找不到 Kobo ARM CGo compiler：$CC" >&2
    echo "請設定 KOBO_CC，或加入 koxtoolchain 的 cross-compiler 到 PATH。" >&2
    exit 1
fi

# NickelMenu configuration
cp -p "$PROJECT_DIR/readingCalendar" "$NM_DIR/"
cp -p "$BACKUP_SOURCE/src/hsBackup" "$NM_DIR/"

# Application files. Mutable working files are intentionally not packaged:
# HsKobo.sqlite, data/, image/, and log.
cp -p "$BACKUP_SOURCE/assets/HsKobo.sqlite.template" "$NICKEL_HS_DIR/"
cp -p "$BACKUP_SOURCE/vendor/sqlite3"                "$NICKEL_HS_DIR/"
cp -R "$BACKUP_SOURCE/vendor/lib"                    "$NICKEL_HS_DIR/"
cp -p "$BACKUP_SOURCE/src/env.sh"                    "$BACKUP_DIR/"
cp -p "$BACKUP_SOURCE/src/sync.sh"                   "$BACKUP_DIR/"
cp -p "$BACKUP_SOURCE/src/syncBooks.sh"              "$BACKUP_DIR/"
cp -p "$BACKUP_SOURCE/src/syncAnalytics.sh"          "$BACKUP_DIR/"
cp -p "$BACKUP_SOURCE/src/syncBookmarks.sh"          "$BACKUP_DIR/"
cp -p "$BACKUP_SOURCE/src/runBackup.sh"              "$BACKUP_DIR/"

cp -p "$PROJECT_DIR/calculateReadingStatistics.sh" "$CALENDAR_DIR/"
cp -p "$PROJECT_DIR/readingCalendar.sh"            "$CALENDAR_DIR/"
cp -p "$PROJECT_DIR/settings.example.conf"         "$CALENDAR_DIR/"

cp -R "$PROJECT_DIR/fonts" "$CALENDAR_DIR/"
cp -R "$PROJECT_DIR/assets" "$CALENDAR_DIR/"

# Build the ARM Go application. It replaces the old Python renderer.
CGO_ENABLED=1 GOOS=linux GOARCH=arm GOARM=7 CC="$CC" \
    CGO_CFLAGS="-I$BACKUP_SOURCE/vendor/include" \
    CGO_LDFLAGS="-ldl" \
    go build -mod=mod -trimpath -ldflags="-s -w" -o "$CALENDAR_DIR/reading-calendar" "$PROJECT_DIR"
"$CC" -I"$BACKUP_SOURCE/vendor/include" -DFBINK_SHAREDLIB \
    -o "$NICKEL_HS_DIR/bin/fbink-notify" "$BACKUP_SOURCE/src/fbinkNotify.c" -ldl
"$CC" -I"$BACKUP_SOURCE/vendor/include" -DFBINK_SHAREDLIB \
    -o "$NICKEL_HS_DIR/bin/fbink-util" "$BACKUP_SOURCE/src/fbinkUtil.c" -ldl

if command -v readelf >/dev/null 2>&1; then
    if readelf -V "$CALENDAR_DIR/reading-calendar" | grep -Eq 'GLIBC_(2\.(3[2-9]|[4-9][0-9]))'; then
        echo "Reading Calendar binary requires GLIBC 2.32 or newer." >&2
        exit 1
    fi
fi

chmod +x "$NM_DIR/readingCalendar"
chmod +x "$NM_DIR/hsBackup"
chmod +x "$BACKUP_DIR/sync.sh"
chmod +x "$BACKUP_DIR/syncBooks.sh"
chmod +x "$BACKUP_DIR/syncAnalytics.sh"
chmod +x "$BACKUP_DIR/syncBookmarks.sh"
chmod +x "$BACKUP_DIR/runBackup.sh"
chmod +x "$CALENDAR_DIR/calculateReadingStatistics.sh"
chmod +x "$CALENDAR_DIR/readingCalendar.sh"
chmod +x "$CALENDAR_DIR/reading-calendar"
chmod 755 "$NICKEL_HS_DIR/bin/fbink-notify"
chmod 755 "$NICKEL_HS_DIR/bin/fbink-util"
chmod +x "$NICKEL_HS_DIR/sqlite3"
chmod 755 "$NICKEL_HS_DIR/lib/libsqlite3.so.0"
chmod 755 "$NICKEL_HS_DIR/lib/libfbink.so.0"

# 移除 macOS 隱藏檔案
find "$STAGING_DIR" -name ".DS_Store" -delete

OUTPUT_FILE="$OUTPUT_DIR/KoboRoot.tgz"
rm -f "$OUTPUT_FILE"

tar -C "$STAGING_DIR" -czf "$OUTPUT_FILE" mnt

echo "打包完成：$OUTPUT_FILE"

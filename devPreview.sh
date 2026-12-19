#!/bin/sh
set -eu

PROJECT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$PROJECT_DIR"

mkdir -p preview dist

go run . -p -m 2024-02 -d clara -page 1
go run . -p -m 2024-02 -d clara -page 2

# CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o ./dist/reading-calendar .
#!/bin/sh
set -eu

PROJECT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$PROJECT_DIR"

mkdir -p out dist

go run . -preview out -data data -month 2024-02 -page 1
go run . -preview out -data data -month 2024-02 -page 2

CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -o ./dist/kobo-touch-test .
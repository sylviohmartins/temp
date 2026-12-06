#!/usr/bin/env sh
set -eu

sh scripts/quality-code.sh
go test -count=1 ./...

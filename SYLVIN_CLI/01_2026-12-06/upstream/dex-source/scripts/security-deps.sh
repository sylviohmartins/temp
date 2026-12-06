#!/usr/bin/env sh
set -eu

mkdir -p reports/security
status=0
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./... > reports/security/dependencies.txt 2>&1 || status=$?
cat reports/security/dependencies.txt
exit "$status"

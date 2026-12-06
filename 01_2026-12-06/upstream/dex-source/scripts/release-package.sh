#!/usr/bin/env sh
set -eu

sh .gitlab/ci/scripts/check-release-ref.sh
goreleaser check
goreleaser release --clean --skip=publish
test -s dist/checksums.txt

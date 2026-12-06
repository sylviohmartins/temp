#!/usr/bin/env bash
set -euo pipefail
base="$(cd "$(dirname "$0")/.." && pwd)"
if [ "$#" -ne 1 ]; then echo "uso: reproduce.sh /novo/workspace" >&2; exit 2; fi
work="$1"
test ! -e "$work" || { echo "workspace deve ser novo" >&2; exit 2; }
mkdir -p "$work"
work="$(cd "$work" && pwd)"
case "$work/" in "$base/"*) echo "workspace deve ficar fora do pacote" >&2; exit 2;; esac
umask 022
cp -R "$base/upstream/dex-source" "$work/candidate"
mkdir -p "$work/evidence" "$work/tmp"
export TMPDIR="$work/tmp" GOTOOLCHAIN=local GOWORK=off
cd "$work/candidate"
git apply --check "$base/qualification-lab/candidate.patch"
git apply "$base/qualification-lab/candidate.patch"
go build -mod=readonly -o "$work/sylvin-lab" .
go test -mod=readonly -count=1 ./... > "$work/evidence/go-test.log" 2>&1
go vet -mod=readonly ./... > "$work/evidence/go-vet.log" 2>&1
for seed in 20261206 786133; do
 python3 -B "$base/qualification-lab/evaluate.py" --binary "$work/sylvin-lab" --output "$work/evidence/seed-$seed" --seed "$seed"
done

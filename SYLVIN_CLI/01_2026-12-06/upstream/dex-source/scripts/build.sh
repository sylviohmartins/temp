#!/usr/bin/env sh
set -eu

# VERSION define a versão inicial. Publicações podem sobrescrevê-la com DEX_VERSION.
version=${DEX_VERSION:-$(cat VERSION)}
if [ -z "$version" ]; then
  printf '%s\n' 'Versão não informada em VERSION ou DEX_VERSION.' >&2
  exit 1
fi
commit=$(git rev-parse --short HEAD 2>/dev/null || printf 'none')
date=$(date -u '+%Y-%m-%dT%H:%M:%SZ')

mkdir -p bin
CGO_ENABLED=0 go build -trimpath \
  -ldflags="-s -w -X main.version=$version -X main.commit=$commit -X main.date=$date" \
  -o bin/dex .

test -x bin/dex
bin/dex --version
printf 'Binário: %s/bin/dex\nVersão: %s\n' "$(pwd)" "$version"

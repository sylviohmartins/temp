#!/usr/bin/env sh
set -eu

cd docs
test -s bun.lock || {
  echo "docs/bun.lock ausente. Gere com 'cd docs && bun install --lockfile-only' e versione o arquivo." >&2
  exit 1
}
bun ci
bun audit --audit-level=high
DEX_DOCS_BASE=$(bun -e 'const url = process.env.CI_PAGES_URL; const path = url ? new URL(url).pathname : "/"; console.log(path.endsWith("/") ? path : path + "/")')
export DEX_DOCS_BASE
bun run docs:build
test -s .vitepress/dist/index.html

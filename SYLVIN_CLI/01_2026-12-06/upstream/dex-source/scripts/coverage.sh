#!/usr/bin/env sh
set -eu

sh scripts/test-unit.sh

if [ "$(uname -s)" = "Linux" ]; then
  sh scripts/test-integration.sh
else
  echo "Integração com PTY não disponível fora do Linux; cobertura apenas unitária." >&2
  bash scripts/coverage-gaps.sh \
    reports/test/unit/coverage.out \
    reports/test/unit/coverage-gaps.txt \
    reports/test/unit/coverage-uncovered.txt
fi

#!/usr/bin/env sh
set -eu
umask 077

. scripts/lint-report.sh
prepare_lint_reports
write_lint_state running preflight - - -

preflight() {
  unformatted=$(gofmt -l *.go cmd internal schemas tests) || return
  if [ -n "$unformatted" ]; then
    printf 'Arquivos Go fora do padrão gofmt:\n%s\n' "$unformatted" >&2
    return 1
  fi
  # A ordem dos testes é verificada separadamente do gofmt.
  go run ./cmd/testorder &&
    go mod verify &&
    go mod tidy -diff &&
    go vet ./... &&
    go vet -tags=integration ./tests/integration
}

status=0
preflight || status=$?
if [ "$status" -ne 0 ]; then
  write_lint_state failed preflight "$status" - -
  exit "$status"
fi

exec sh scripts/lint.sh

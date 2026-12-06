#!/bin/sh
set -eu

mkdir -p reports/test/unit
# Uma nova execução unitária invalida os resultados consolidados anteriores.
rm -rf reports/test/integration
rm -f reports/test/tests.html reports/test/editorial-audit.txt reports/test/coverage.html reports/test/coverage.xml \
  reports/test/coverage.out reports/test/summary.txt reports/test/coverage-tools.out \
  reports/test/coverage-gaps.txt reports/test/coverage-uncovered.txt
rm -f reports/test/unit/results.json reports/test/unit/tests.html \
  reports/test/unit/junit.xml reports/test/unit/coverage.out \
  reports/test/unit/coverage.xml reports/test/unit/coverage.html \
  reports/test/unit/summary.txt \
  reports/test/unit/coverage-gaps.txt reports/test/unit/coverage-uncovered.txt \
  reports/test/unit/source.sha256 reports/test/unit/source.sha256.tmp
source_identity=$(bash scripts/coverage-identity.sh)
printf '\nExecutando testes unitários\n\n'
set --
if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ] || [ -n "${CI:-}" ]; then
  set -- --no-color
fi
status=0
gotestsum "$@" --format pkgname --jsonfile reports/test/unit/results.json -- \
  -count=1 -coverprofile=reports/test/unit/coverage.out ./... || status=$?

report_status=0
report_summary=$(go run ./cmd/testreport -unit reports/test/unit/results.json -output reports/test/unit/tests.html) || report_status=$?

go run github.com/jstemmer/go-junit-report/v2@v2.1.0 -parser gojson -in reports/test/unit/results.json -out reports/test/unit/junit.xml || report_status=$?

if [ "$status" -ne 0 ]; then
  # O gotestsum já apresenta as falhas; use os eventos somente como fallback.
  if [ ! -s reports/test/unit/junit.xml ] && [ -s reports/test/unit/results.json ]; then
    grep -E '"Action":"(fail|build-output)"|--- FAIL:|build failed' reports/test/unit/results.json | head -n 30 >&2 || true
  fi
  if [ -s reports/test/unit/junit.xml ] && grep -Eq 'destino local precisa manter [0-9]+ GiB livres|espaço local abaixo da reserva de [0-9]+ GiB' reports/test/unit/junit.xml; then
    printf '\nA coleta exige reserva mínima de 5 GiB; confira o espaço livre do projeto e dos temporários:\n' >&2
    df -h . "${TMPDIR:-/tmp}" >&2 || true
    printf 'A regra de segurança permanece ativa; não reduza a reserva apenas para passar nos testes.\n' >&2
  fi
  printf '\nFalhas identificadas nos testes Go\n' >&2
  if [ -n "$report_summary" ]; then
    printf '%s\n' "$report_summary" >&2
  fi
  if [ -s reports/test/unit/junit.xml ]; then
    printf 'JUnit: reports/test/unit/junit.xml\n' >&2
  fi
  printf 'Nenhum relatório consolidado foi gerado nesta execução com falhas.\n' >&2
  exit "$status"
fi

if [ "$report_status" -ne 0 ]; then
  printf 'Falha na geração dos relatórios de testes (código %s).\n' "$report_status" >&2
  exit "$report_status"
fi

# Os artefatos obrigatórios devem existir antes de publicar a suíte.
test -s reports/test/unit/results.json
test -s reports/test/unit/tests.html
test -s reports/test/unit/junit.xml
test -s reports/test/unit/coverage.out
go tool cover -func=reports/test/unit/coverage.out > reports/test/unit/summary.txt
go run github.com/boumenot/gocover-cobertura@v1.5.0 -strict < reports/test/unit/coverage.out > reports/test/unit/coverage.xml
test -s reports/test/unit/coverage.xml

# O HTML de execução inicial permanece disponível caso a cobertura falhe.
go run ./cmd/coverreport -profile reports/test/unit/coverage.out -scope unit -output reports/test/unit/coverage.html
test -s reports/test/unit/coverage.html
# Regenera a navegação somente após a publicação da cobertura.
printf '\nResultado unitário\n'
go run ./cmd/testreport -unit reports/test/unit/results.json -output reports/test/unit/tests.html
sh scripts/coverage-verify.sh reports/test/unit
# A identidade só é publicada depois de todos os gates da suíte.
if [ "$(bash scripts/coverage-identity.sh)" != "$source_identity" ]; then
  echo 'Fontes alteradas durante os testes unitários. Execute novamente mise run test:unit.' >&2
  exit 1
fi
printf '%s\n' "$source_identity" > reports/test/unit/source.sha256.tmp
mv -f reports/test/unit/source.sha256.tmp reports/test/unit/source.sha256
printf 'JUnit: reports/test/unit/junit.xml\n'
printf '\nTestes unitários concluídos com sucesso.\n'

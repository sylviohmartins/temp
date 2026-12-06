#!/usr/bin/env sh
set -eu

[ "$(uname -s)" = "Linux" ] || {
  echo "Os testes de integração com PTY exigem Linux." >&2
  exit 2
}

mkdir -p reports/test/integration
# Não reutilize dados de integração ou consolidação de execuções anteriores.
rm -f reports/test/integration/results.json reports/test/integration/tests.html \
  reports/test/integration/junit.xml reports/test/integration/coverage.out \
  reports/test/integration/coverage.xml reports/test/integration/coverage.html \
  reports/test/integration/summary.txt
clear_combined() {
  rm -f reports/test/tests.html reports/test/editorial-audit.txt reports/test/coverage.out reports/test/coverage.xml \
    reports/test/coverage.html reports/test/summary.txt reports/test/coverage-tools.out \
    reports/test/coverage-gaps.txt reports/test/coverage-uncovered.txt
}
clear_combined

test -s reports/test/unit/coverage.out && test -s reports/test/unit/results.json || {
  echo "Resultados unitários ausentes. Execute 'mise run test:unit' antes da integração." >&2
  exit 2
}
test -s reports/test/unit/source.sha256 || {
  echo "Identidade dos resultados unitários ausente. Execute novamente mise run test:unit." >&2
  exit 2
}
source_identity=$(cat reports/test/unit/source.sha256)

verify_source_identity() {
  if ! current_identity=$(bash scripts/coverage-identity.sh) ||
     [ "$current_identity" != "$source_identity" ] ||
     [ "$(cat reports/test/unit/source.sha256)" != "$source_identity" ]; then
    clear_combined
    echo "Fontes incompatíveis com os resultados unitários. Execute novamente mise run test:unit." >&2
    exit 1
  fi
}
verify_source_identity

# Os contadores nativos do Go são temporários e nunca entram nos artefatos da CI.
coverage_dir=$(mktemp -d "${TMPDIR:-/tmp}/dex-integration-cov.XXXXXX")
trap 'rm -rf "$coverage_dir"' EXIT
printf '\nExecutando testes de integração\n\n'
set --
if [ ! -t 1 ] || [ -n "${NO_COLOR:-}" ] || [ -n "${CI:-}" ]; then
  set -- --no-color
fi
integration_status=0
DEX_INTEGRATION_COVERDIR="$coverage_dir" \
  gotestsum "$@" --format testname --jsonfile reports/test/integration/results.json -- \
  -tags=integration -count=1 -timeout=5m ./tests/integration || integration_status=$?

report_status=0
report_summary=$(go run ./cmd/testreport \
  -integration reports/test/integration/results.json \
  -output reports/test/integration/tests.html) || report_status=$?
go run github.com/jstemmer/go-junit-report/v2@v2.1.0 -parser gojson \
  -in reports/test/integration/results.json \
  -out reports/test/integration/junit.xml || report_status=$?

if [ "$integration_status" -ne 0 ]; then
  printf '\nTestes de integração falharam.\n' >&2
  if [ -n "$report_summary" ]; then
    printf '%s\n' "$report_summary" >&2
  fi
  if [ -s reports/test/integration/junit.xml ]; then
    printf 'JUnit: reports/test/integration/junit.xml\n' >&2
  fi
  printf 'Nenhum relatório consolidado foi gerado nesta execução com falhas.\n' >&2
  exit "$integration_status"
fi
if [ "$report_status" -ne 0 ]; then
  printf 'Falha na geração dos relatórios de integração (código %s).\n' "$report_status" >&2
  exit "$report_status"
fi

test -s reports/test/integration/results.json
test -s reports/test/integration/tests.html
test -s reports/test/integration/junit.xml
go tool covdata textfmt \
  -i="$coverage_dir" \
  -o=reports/test/integration/coverage.out
test -s reports/test/integration/coverage.out

# A cobertura do Dex não deve incluir dependências externas. Rejeita
# instrumentos fora do módulo antes de gerar HTML, XML ou consolidar perfis.
module=$(go list -m)
awk -v prefix="$module/" '
  NR == 1 { if ($0 != "mode: set") exit 1; next }
  index($1, prefix) != 1 {
    if (++foreign <= 3) print "Pacote externo no perfil de integração: " $1 > "/dev/stderr"
  }
  { blocks++ }
  END {
    if (!blocks || foreign) {
      print "Cobertura de integração inválida: perfil vazio ou contém dependências externas." > "/dev/stderr"
      exit 1
    }
  }
' reports/test/integration/coverage.out

# O perfil deste diretório é exclusivo da suíte de integração.
go tool cover -func=reports/test/integration/coverage.out > reports/test/integration/summary.txt
go run github.com/boumenot/gocover-cobertura@v1.5.0 -strict \
  < reports/test/integration/coverage.out \
  > reports/test/integration/coverage.xml
# Mede os entrypoints durante a geração real dos artefatos e a verificação
# de organização. Instrumenta somente os pacotes cmd, sem alterar os
# perfis exclusivos da suíte unitária e da integração PTY.
tools_dir="$coverage_dir/tools"
mkdir -p "$tools_dir/data" "$tools_dir/bin"
for tool in coverreport testreport testorder mutationreport lintreport; do
  go build -cover -covermode=set -coverpkg="./cmd/$tool" -o "$tools_dir/bin/$tool" "./cmd/$tool"
done
GOCOVERDIR="$tools_dir/data" "$tools_dir/bin/testorder"
GOCOVERDIR="$tools_dir/data" "$tools_dir/bin/coverreport" \
  -profile reports/test/integration/coverage.out -scope integration -output reports/test/integration/coverage.html
test -s reports/test/integration/coverage.xml
test -s reports/test/integration/coverage.html
printf '\nResultado da integração\n'
GOCOVERDIR="$tools_dir/data" "$tools_dir/bin/testreport" \
  -integration reports/test/integration/results.json -output reports/test/integration/tests.html
sh scripts/coverage-verify.sh reports/test/integration
printf 'JUnit: reports/test/integration/junit.xml\n'
# Exercita o entrypoint com um resultado controlado, sem executar o Gremlins.
printf '%s\n' '{"go_module":"dex","test_efficacy":100,"mutations_coverage":100,"mutants_total":1,"mutants_killed":1,"files":[{"file_name":"internal/core/size/format.go","mutations":[{"type":"CONDITIONALS_NEGATION","status":"KILLED","line":9,"column":11}]}]}' > "$tools_dir/mutation.json"
GOCOVERDIR="$tools_dir/data" "$tools_dir/bin/mutationreport" \
  -profile "$tools_dir/mutation.json" -scope full -output "$tools_dir/mutation.html"
test -s "$tools_dir/mutation.html"

# Exercita a conversão de um inventário nativo controlado, sem repetir o lint.
printf '%s\n' '{"Issues":[],"Report":{"Linters":[{"Name":"cyclop","Enabled":true}]}}' > "$tools_dir/lint.json"
GOCOVERDIR="$tools_dir/data" "$tools_dir/bin/lintreport" \
  -profile "$tools_dir/lint.json" -output-dir "$tools_dir/lint" -expect clean
test -s "$tools_dir/lint/lint.html"
test "$(cat "$tools_dir/lint/gl-code-quality-report.json")" = "[]"

go tool covdata textfmt -i="$tools_dir/data" -o="$tools_dir/coverage.out"
test -s "$tools_dir/coverage.out"
go tool cover -func="$tools_dir/coverage.out" > "$tools_dir/summary.txt"
# Exige evidência dos cinco main(), não somente a existência de metadados.
awk '
  $1 ~ /^dex\/cmd\/(coverreport|testreport|testorder|mutationreport|lintreport)\/main\.go:/ && $2 == "main" && $3 == "100.0%" { seen[$1] = 1 }
  END {
    if (length(seen) != 5) {
      print "Cobertura dos cinco entrypoints não comprovada." > "/dev/stderr"
      exit 1
    }
  }
' "$tools_dir/summary.txt"

# Somente o resultado validado de ambas as suítes produz a visão consolidada.
verify_source_identity
go run ./cmd/testreport \
  -unit reports/test/unit/results.json \
  -integration reports/test/integration/results.json \
  -output reports/test/tests.html > /dev/null
test -s reports/test/tests.html
bash scripts/coverage-merge.sh \
  reports/test/unit/coverage.out \
  reports/test/integration/coverage.out \
  "$tools_dir/base.out"
# O complemento deve conter exclusivamente blocos já presentes no perfil
# das suítes: não admite mudanças de denominador nem coordenadas divergentes.
awk '
  FNR == 1 { next }
  NR == FNR { size[$1] = $2; next }
  !($1 in size) || size[$1] != $2 {
    print "Bloco de ferramenta incompatível com o perfil das suítes: " $1 > "/dev/stderr"
    exit 1
  }
' "$tools_dir/base.out" "$tools_dir/coverage.out"
bash scripts/coverage-merge.sh \
  "$tools_dir/base.out" "$tools_dir/coverage.out" reports/test/coverage.out
cp "$tools_dir/coverage.out" reports/test/coverage-tools.out
go run github.com/boumenot/gocover-cobertura@v1.5.0 -strict \
  < reports/test/coverage.out \
  > reports/test/coverage.xml
go run ./cmd/coverreport -profile reports/test/coverage.out -scope combined -output reports/test/coverage.html
go tool cover -func=reports/test/coverage.out > reports/test/summary.txt
test -s reports/test/coverage.xml
test -s reports/test/coverage.html
# Ambos os HTMLs já existem; publica a navegação recíproca e a auditoria final.
printf '\nResultado consolidado\n'
go run ./cmd/testreport \
  -unit reports/test/unit/results.json \
  -integration reports/test/integration/results.json \
  -output reports/test/tests.html \
  -editorial-audit reports/test/editorial-audit.txt
test -s reports/test/editorial-audit.txt
sh scripts/coverage-verify.sh reports/test
bash scripts/coverage-gaps.sh \
  reports/test/coverage.out \
  reports/test/coverage-gaps.txt \
  reports/test/coverage-uncovered.txt
# Não deixa artefatos consolidados válidos se as fontes mudarem na publicação.
verify_source_identity
if [ -n "${CI:-}" ]; then
  # Preserva o formato consumido pelo indicador de cobertura do GitLab.
  awk '$1 == "total:" { print "total: (statements) " $NF }' reports/test/summary.txt
fi
printf '\nTestes e cobertura consolidados com sucesso.\n'

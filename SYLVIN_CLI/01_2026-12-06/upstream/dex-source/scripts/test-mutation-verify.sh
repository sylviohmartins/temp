#!/usr/bin/env bash
# Verifica a automação de mutação sem executar Gremlins real nem tocar nos caches do usuário.
set -euo pipefail
export LC_ALL=C
umask 077

root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
sandbox=$(mktemp -d "${TMPDIR:-/tmp}/dex-mutation-verify.XXXXXX")
trap 'rm -rf -- "$sandbox"' EXIT
repo="$sandbox/repo"
# Compila o gerador real uma vez; somente o motor de mutação é simulado.
(cd "$root" && go build -o "$sandbox/mutationreport" ./cmd/mutationreport)
export DEX_TEST_GENERATOR="$sandbox/mutationreport"
mkdir -p "$repo"/{cmd/testorder,cmd/other,internal/example,internal/other,schemas,tests,testdata,scripts} "$sandbox"/{bin,tmp,modules}
cp -- "$root/scripts/test-mutation.sh" "$root/scripts/coverage-identity.sh" "$repo/scripts/"
printf 'module example\n' > "$repo/go.mod"
touch "$repo/go.sum"
printf '0.0.0\n' > "$repo/VERSION"
printf '[tools]\n' > "$repo/.mise.toml"
printf 'package main\n' > "$repo/main.go"
printf 'package main\n' > "$repo/cmd/testorder/main.go"
printf 'package main\n' > "$repo/cmd/other/main.go"
printf 'package example\n' > "$repo/internal/example/example.go"
printf 'package example\n' > "$repo/internal/example/example_test.go"
printf 'package other\n' > "$repo/internal/other/other.go"
printf '/reports/\n/.cache/\n' > "$repo/.gitignore"

cat > "$sandbox/bin/go" <<'SH'
#!/usr/bin/env bash
case "$1" in
  env) printf '%s\n' "$DEX_TEST_MODULES" ;;
  version) if [[ ${2:-} == -m ]]; then printf '\tmod\tgithub.com/go-gremlins/gremlins\tv0.6.0\n'; else echo 'go version fake linux/amd64'; fi ;;
  run) shift; [[ $1 == ./cmd/mutationreport ]] || exit 99; shift; exec "$DEX_TEST_GENERATOR" "$@" ;;
  clean) echo 'Limpeza automática de cache não permitida.' >&2; exit 99 ;;
  *) exit 99 ;;
esac
SH
cat > "$sandbox/bin/df" <<'SH'
#!/usr/bin/env bash
printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n'
printf 'fake 67108864 0 %s 0%% /\n' "${DEX_TEST_FREE_KIB:-33554432}"
SH
cat > "$sandbox/bin/gremlins" <<'SH'
#!/usr/bin/env bash
set -eu
if [[ $1 == --version ]]; then echo 'gremlins fake'; exit 0; fi
printf '%s\n' "$@" > "$DEX_TEST_ARGS"
# Reproduz a criação de arquivos com 0640 pelos testes Go de preservação.
[[ $(umask) == 0022 ]]
# O cache de resultados não deve reutilizar execuções nem gerar testlog.txt.
[[ $GOFLAGS == "-p=1 -count=1" ]]
touch permission-fixture
chmod 0640 permission-fixture
# A máscara também deve preservar o bit de leitura do grupo na criação.
python3 - <<'PY'
import os
fd = os.open("permission-created", os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o640)
os.close(fd)
assert os.stat("permission-created").st_mode & 0o777 == 0o640
PY
source_root=$PWD
if [[ -n ${DEX_MUTATION_PACKAGE_DIR:-} ]]; then
  source_root=${PWD%/"$DEX_MUTATION_PACKAGE_DIR"}
  [[ $PWD == "$DEX_MUTATION_TMPDIR"/dex-mutation.*/source/"$DEX_MUTATION_PACKAGE_DIR" ]]
else
  [[ $PWD == "$DEX_MUTATION_TMPDIR"/dex-mutation.*/source ]]
fi
[[ ! -e $source_root/.git && ! -e $source_root/config/orgs && ! -e $source_root/node_modules ]]
[[ ! -e $source_root/internal/example/node_modules && ! -e $source_root/internal/example/.cache && ! -e $source_root/internal/example/.gitlab-ci-local ]]
[[ -f $source_root/internal/other/other.go && -f $source_root/internal/example/example_test.go ]]
[[ $GOMODCACHE == "$DEX_TEST_MODULES" ]]
[[ $GOCACHE == "$DEX_TEST_REPO/.cache/mutation/go-build" || $GOCACHE == "$DEX_MUTATION_TMPDIR"/dex-mutation.*/go-build ]]
printf 'Saída simulada do Gremlins\n'
if [[ ${DEX_TEST_EXIT:-0} != 0 ]]; then exit "$DEX_TEST_EXIT"; fi
# Aplica as regex de exclusão aos caminhos completos, como no Gremlins.
target=${DEX_TEST_TARGET:-internal/example/example.go}
python3 - "$target" "$@" <<'PY'
import re
import sys

target = sys.argv[1]
rules = [re.compile(arg.split("=", 1)[1]) for arg in sys.argv[2:] if arg.startswith("--exclude-files=")]
for path in (target, "./" + target):
    assert not any(rule.search(path) for rule in rules), f"Alvo indevidamente excluído: {path}"
if any("main\\.go$" in rule.pattern for rule in rules):
    for path in ("main.go", "./main.go", "cmd/other/main.go"):
        assert any(rule.search(path) for rule in rules), f"Arquivo fora do escopo: {path}"
PY
case "${DEX_TEST_REPORT:-normal}" in
  none) echo "No results to report."; exit 0 ;;
  missing) exit 0 ;;
esac
for arg in "$@"; do
  if [[ $arg == --output=* ]]; then output=${arg#--output=}; fi
done
# A alteração temporária deve ser restaurada antes da publicação.
cp "$source_root/internal/example/example.go" original.tmp
printf 'package example\n// mutação simulada\n' > "$source_root/internal/example/example.go"
if [[ ${DEX_TEST_DIRTY_SNAPSHOT:-0} == 0 ]]; then mv original.tmp "$source_root/internal/example/example.go"; fi
if [[ ${DEX_TEST_REPORT:-normal} == invalid ]]; then
  printf 'invalid JSON\n' > "$output"
else
  printf '{"go_module":"example","files":[{"file_name":"%s","mutations":[{"type":"ARITHMETIC_BASE","status":"KILLED","line":2,"column":13}]}],"mutants_total":1,"mutants_killed":1,"test_efficacy":100,"mutations_coverage":100}\n' "$target" > "$output"
fi
SH
chmod +x "$sandbox/bin/"*
export PATH="$sandbox/bin:$PATH"
export DEX_TEST_MODULES="$sandbox/modules" DEX_TEST_REPO="$repo" DEX_TEST_ARGS="$sandbox/args"
export DEX_MUTATION_TMPDIR="$sandbox/tmp" DEX_MUTATION_CACHE=persistent
export DEX_MUTATION_WORKERS=1 DEX_MUTATION_TEST_CPU=1 DEX_MUTATION_GOMAXPROCS=1 DEX_MUTATION_GO_PARALLEL=1
cd "$repo"
git init -q
git add -f .
# Commit exclusivo da fixture descartável, sem executar hooks do usuário.
git -c core.hooksPath=/dev/null -c user.name=Fixture -c user.email=fixture@example.invalid -c commit.gpgsign=false commit -qm fixture

run() { bash scripts/test-mutation.sh "$@"; }
expect_status() {
  local expected=$1 actual=0
  shift
  run "$@" || actual=$?
  [[ $actual == "$expected" ]]
}
assert_clean() {
  [[ -z $(find "$DEX_MUTATION_TMPDIR" -mindepth 1 -maxdepth 1 -print -quit) ]]
  [[ $(cat internal/example/example.go) == 'package example' ]]
}

# Cenário: argumentos removidos e referências inválidas não alteram relatórios.
expect_status 2 --plan
expect_status 2 --changed --base HEAD
expect_status 2 --changed nonexistent-reference
expect_status 2 --changed --path internal/example
[[ ! -e reports && ! -e .cache ]]
assert_clean

# Cenário: escopo vazio gera HTML sem JSON artificial nem execução do motor.
mkdir -p reports/test
printf "<!doctype html>" > reports/test/tests.html
printf "<!doctype html>" > reports/test/coverage.html
run --changed
latest=reports/test/mutation.html
grep -Fq 'Nenhum arquivo elegível' "$latest"
grep -Fq 'href="tests.html"' "$latest"
grep -Fq 'href="../../tests.html"' reports/test/mutation/changed/mutation.html
[[ ! -e reports/test/mutation/changed/gremlins.json ]]
grep -Fq 'Nenhum arquivo elegível' reports/test/mutation/changed/mutation.html
grep -Fq '"state": "no_candidates"' reports/test/mutation/changed/metadata.json
assert_clean

# Cenário: alterações apenas em testes selecionam o pacote correspondente.
printf '// teste alterado\n' >> internal/example/example_test.go
run --changed
grep -Fxq '  internal/example/example.go' reports/test/mutation/changed/summary.txt
! grep -Fxq '  internal/other/other.go' reports/test/mutation/changed/summary.txt
git branch fixture-base HEAD
run --changed fixture-base
run --changed "$(git rev-parse HEAD)"
grep -Fq 'Duração da análise:' reports/test/mutation/changed/mutation.html
grep -Fq 'Escopo: Incremental ·' "$latest"
grep -Fq '"reference_label":' reports/test/mutation/changed/metadata.json
# Cenário: na CI, alterações não commitadas apenas em testes não ampliam o escopo.
DEX_MUTATION_COMMITTED_ONLY=1 DEX_MUTATION_PRODUCTION_ONLY=1 run --changed fixture-base
grep -Fq '"state": "no_candidates"' reports/test/mutation/changed/metadata.json
grep -Fq 'Nenhum arquivo elegível' "$latest"
assert_clean

# Cenário: mutação incremental coleta cobertura no pacote alterado.
printf '// ajuste local\n' >> internal/example/example.go
DEX_MUTATION_PRODUCTION_ONLY=1 DEX_MUTATION_TRACKED_ONLY=1 \
  DEX_MUTATION_PACKAGE_DIR=internal/example run --changed fixture-base
grep -Fxq '  internal/example/example.go' reports/test/mutation/changed/summary.txt
grep -Fq 'Saída simulada' reports/test/mutation/changed/gremlins.txt
printf 'package example\n' > internal/example/example.go
assert_clean

# Cenário: relatório completo possui cópia própria e links adequados.
run
test -s reports/test/mutation/mutation.html
grep -Fq 'href="../tests.html"' reports/test/mutation/mutation.html
grep -Fq 'Escopo: Completo' "$latest"
cp reports/test/mutation/mutation.html "$sandbox/full.html"
assert_clean

# Cenário: dependências e caches aninhados nunca entram no snapshot, mesmo rastreados.
for dir in node_modules .cache .gitlab-ci-local; do
  mkdir -p "internal/example/$dir"
  printf 'package unwanted\n' > "internal/example/$dir/unwanted.go"
  git add -f "internal/example/$dir/unwanted.go"
done

# Cenário: a execução parcial publica resultados e preserva o código original.
run --path internal/example
report=reports/test/mutation/path
grep -Fxq -- '--exclude-files=^(\./)?internal/other/other\.go$' "$DEX_TEST_ARGS"
grep -Fq 'Saída simulada' "$report/gremlins.txt"
grep -Fq 'KILLED: 1' "$report/summary.txt"
grep -Fq 'Código de saída: 0' "$report/summary.txt"
grep -Fxq 'GOFLAGS: -p=1 -count=1' "$report/summary.txt"
grep -Fq 'Menor memória disponível observada:' "$report/summary.txt"
grep -Fq 'Paginação do sistema durante a execução' "$report/summary.txt"
test -s "$report/gremlins.json"
test -s "$report/mutation.html"
grep -Fq 'Escopo: internal/example' "$latest"
grep -Fq 'href="tests.html"' "$latest"
grep -Fq 'href="../../tests.html"' "$report/mutation.html"
cmp "$sandbox/full.html" reports/test/mutation/mutation.html
cp "$latest" "$sandbox/latest.html"
grep -Fq "Gremlins v0.6.0" "$report/mutation.html"
grep -Fq 'Verifique' "$report/mutation.html" || grep -Fq "Os testes detectaram" "$report/mutation.html"
[[ $(stat -c %a "$report/summary.txt") == 600 ]]
[[ $(stat -c %a "$report/gremlins.txt") == 600 ]]
printf 'cache preservado\n' > .cache/mutation/go-build/marker
assert_clean

# Cenário: falhas preservam o código da ferramenta e não reutilizam JSON anterior.
export DEX_TEST_EXIT=17
expect_status 17 --path internal/example
unset DEX_TEST_EXIT
[[ ! -e $report/gremlins.json && ! -e $report/mutation.html ]]
cmp "$sandbox/latest.html" "$latest"
grep -Fq '"state": "failed"' "$report/metadata.json"
grep -Fq 'Código de saída: 17' "$report/summary.txt"
assert_clean

# Cenário: espaço disponível é registrado, sem impor uma reserva arbitrária.
export DEX_TEST_FREE_KIB=4194304
run --path internal/example
unset DEX_TEST_FREE_KIB
grep -Fq 'Menor espaço livre observado: 4194304 KiB' "$report/summary.txt"
test -s "$report/gremlins.json"
grep -Fxq 'cache preservado' .cache/mutation/go-build/marker
assert_clean

# Cenário: mudanças de infraestrutura não bloqueiam a seleção incremental.
printf '# alteração da tarefa\n' >> .mise.toml
printf '// alteração estrutural\n' >> go.mod
run --changed
report=reports/test/mutation/changed
grep -Fq 'Escopo efetivo: changed' "$report/summary.txt"
grep -Fxq '  go.mod' "$report/summary.txt"
grep -Fxq '  internal/example/example.go' "$report/summary.txt"
! grep -Fxq '  internal/other/other.go' "$report/summary.txt"
test -s "$report/gremlins.json"
assert_clean
# Cenário: excluir main.go da raiz não exclui um main.go selecionado em cmd/.
export DEX_TEST_TARGET=cmd/testorder/main.go
run --path cmd/testorder
report=reports/test/mutation/path
grep -Fxq -- '--exclude-files=^(\./)?main\.go$' "$DEX_TEST_ARGS"
grep -Fq '"file_name":"cmd/testorder/main.go"' "$report/gremlins.json"
assert_clean

# Cenário: ausência legítima de mutantes não é falha nem eficácia de 100%.
export DEX_TEST_REPORT=none
run --path cmd/testorder
[[ ! -e $report/gremlins.json ]]
grep -Fq 'Eficácia e cobertura: não aplicáveis.' "$report/summary.txt"
grep -Fq 'Nenhum mutante registrado' "$report/mutation.html"
grep -Fq 'Nenhum mutante registrado' "$latest"
grep -Fq '"state": "no_mutants"' "$report/metadata.json"
grep -Fq 'Código de saída: 0' "$report/summary.txt"
assert_clean

# Cenário: JSON ausente sem confirmação, ou inválido, permanece erro.
export DEX_TEST_REPORT=missing
expect_status 2 --path cmd/testorder
[[ ! -e $report/gremlins.json ]]
export DEX_TEST_REPORT=invalid
expect_status 1 --path cmd/testorder
[[ ! -e $report/gremlins.json ]]
unset DEX_TEST_REPORT DEX_TEST_TARGET
assert_clean

# Cenário: um snapshot não restaurado nunca é apresentado como fonte original.
export DEX_TEST_DIRTY_SNAPSHOT=1
expect_status 2 --path internal/example
unset DEX_TEST_DIRTY_SNAPSHOT
[[ ! -e $report/mutation.html && ! -e $report/gremlins.json ]]
assert_clean
printf '\nVerificação da automação de mutação concluída.\n'

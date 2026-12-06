#!/usr/bin/env bash
# Executa mutações sobre uma cópia isolada do módulo Go.
set -euo pipefail
export LC_ALL=C
umask 077

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
root=$(pwd -P)
cd -- "$root"

# --ci reutiliza esta tarefa com seleção configurável do escopo.
if [[ ${1:-} == --ci ]]; then
  shift
  (($# == 0)) || { printf "Opções adicionais não são aceitas com --ci.\n" >&2; exit 2; }
  exec bash scripts/test-mutation-ci.sh
fi

mode=full
base=HEAD
scope=
while (($#)); do
  case "$1" in
    --changed)
      [[ $mode == full ]] || { echo 'Informe apenas um escopo.' >&2; exit 2; }
      mode=changed
      if (($# > 1)) && [[ $2 != -* ]]; then shift; base=$1; fi ;;
    --path)
      [[ $mode == full ]] || { echo 'Informe apenas um escopo.' >&2; exit 2; }
      shift; scope=${1:?Informe o arquivo ou diretório.}; mode=path ;;
    -h|--help)
      printf '%s\n' 'Uso: mise run test:mutation [--ci | --changed [REF] | --path CAMINHO]' \
        'Sem opções: analisa todo o módulo Go.' \
        '--ci: usa DEX_MUTATION_MODE (off, changed ou full), com limites de execução.' \
        '--changed [REF]: alterações em relação a HEAD, branch ou commit.' \
        '--path: arquivo ou diretório do módulo.' \
        'Cache de compilação temporário por padrão (cold).' \
        'Use DEX_MUTATION_CACHE=persistent para preservar o cache entre execuções locais.'
      exit 0 ;;
    *) printf 'Opção inválida: %s\n' "$1" >&2; exit 2 ;;
  esac
  shift
done
fail() { printf 'Erro: %s\n' "$*" >&2; exit 2; }
[[ $mode == path || -z $scope ]] || fail 'Não combine --path e --changed.'
[[ $(uname -s) == Linux ]] || fail 'A automação de mutação exige Linux.'
for tool in git flock setsid nproc df du realpath python3 go; do
  command -v "$tool" >/dev/null || fail "Ferramenta indisponível: $tool."
done

# Mantém o cache de módulos habitual e isola apenas a compilação de mutações.
cache_root="$root/.cache/mutation"
cache="$cache_root/go-build"
temp_base=${DEX_MUTATION_TMPDIR:-${TMPDIR:-/tmp}}
cache_mode=${DEX_MUTATION_CACHE:-cold}
cpus=$(nproc)
memory_kib=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)
swap_free_kib=$(awk '/^SwapFree:/ {print $2}' /proc/meminfo)
default_workers=$(( (cpus+1)/2 ))
if ((default_workers > 4)); then default_workers=4; fi
workers=${DEX_MUTATION_WORKERS:-$default_workers}
test_cpu=${DEX_MUTATION_TEST_CPU:-1}
default_parallel=$default_workers
procs=${DEX_MUTATION_GOMAXPROCS:-$default_parallel}
compile=${DEX_MUTATION_GO_PARALLEL:-$default_parallel}
for number in "$workers" "$test_cpu" "$procs" "$compile"; do
  [[ $number =~ ^[1-9][0-9]{0,3}$ ]] || fail 'Os parâmetros de paralelismo devem ser inteiros positivos.'
done
[[ $cache_mode == persistent || $cache_mode == cold ]] || fail 'Cache deve ser persistent ou cold.'
[[ -d $temp_base && -w $temp_base ]] || fail 'Diretório de temporários indisponível.'
temp_base=$(realpath -- "$temp_base")
case "$temp_base/" in "$root/"*) fail 'Use temporários fora do repositório.';; esac

# A seleção usa o estado atual dos arquivos, inclusive alterações não commitadas.
# No CI, DEX_MUTATION_PRODUCTION_ONLY=1 evita ampliar alterações em testes ou
# exclusões para todos os arquivos de produção de um pacote.
# Não importa o .git, inventários privados ou dependências para o snapshot.
roots=(cmd internal schemas tests testdata scripts)
work=$(mktemp -d "$temp_base/dex-mutation.XXXXXX")
runner=
logger=
report=
started=0
start=$SECONDS
started_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
analysis_state=running
identity=
gremlins_version=
go_version=
peak=0
peak_cache=0
min_free=0
cache_ready=0
min_memory=$memory_kib
min_swap=$swap_free_kib
read -r swap_in_start swap_out_start < <(awk '/^pswpin / {i=$2} /^pswpout / {o=$2} END {print i+0, o+0}' /proc/vmstat)

stop_runner() {
  if [[ -n $runner ]]; then
    kill -TERM -- "-$runner" 2>/dev/null || kill -TERM "$runner" 2>/dev/null || true
    for _ in 1 2 3 4 5; do
      kill -0 -- "-$runner" 2>/dev/null || break
      sleep 1
    done
    kill -KILL -- "-$runner" 2>/dev/null || true
    wait "$runner" 2>/dev/null || true
    runner=
  fi
}
cleanup() {
  local status=$?
  trap - EXIT
  trap '' INT TERM
  stop_runner
  if [[ -n $logger ]]; then
    kill "$logger" 2>/dev/null || true
    wait "$logger" 2>/dev/null || true
  fi
  if ((started)); then
    if [[ $analysis_state == running ]]; then
      if ((status == 130 || status == 143)); then analysis_state=interrupted; else analysis_state=failed; fi
      write_metadata "$analysis_state" "$status" || true
    fi
    if [[ -s $work/resources.txt ]]; then
      printf '\nRecursos da execução (GNU time):\n' >> "$report/summary.txt" || true
      cat "$work/resources.txt" >> "$report/summary.txt" || true
    fi
    if ((cache_ready)); then
      local modules_end
      modules_end=$(du -sk -- "$GOMODCACHE" 2>/dev/null | awk '{print $1}' || true)
      printf 'Cache de módulos ao final: %s KiB\n' "${modules_end:-indisponível}" >> "$report/summary.txt" || true
    fi
    local swap_in_end swap_out_end
    read -r swap_in_end swap_out_end < <(awk '/^pswpin / {i=$2} /^pswpout / {o=$2} END {print i+0, o+0}' /proc/vmstat)
    printf 'Código de saída: %s\nDuração total: %ss\nPico temporário observado: %s KiB\nPico do cache de compilação observado: %s KiB\nMenor espaço livre observado: %s KiB\nMenor memória disponível observada: %s KiB\nMenor swap livre observada: %s KiB\nPaginação do sistema durante a execução (páginas): entrada=%s saída=%s\n\n' \
      "$status" "$((SECONDS-start))" "$peak" "$peak_cache" "$min_free" "$min_memory" "$min_swap" "$((swap_in_end-swap_in_start))" "$((swap_out_end-swap_out_start))" >> "$report/summary.txt" || true
    if ((status != 0)); then
      printf 'Resultado incompleto ou reprovado; consulte %s.\n' "$report" >&2
    fi
  fi
  rm -rf -- "$work"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

git ls-files --cached --others --exclude-standard -z -- '*.go' go.mod go.sum VERSION .mise.toml "${roots[@]}" > "$work/files.raw"
sort -zu "$work/files.raw" > "$work/files"
declare -a candidates=() sources=() selected=() exclusions=()
declare -A changed=() packages=() structural=()
while IFS= read -r -d '' file; do
  case "$file" in
    cmd/*|internal/*|schemas/*|tests/*|testdata/*|scripts/*) ;;
    */*) continue ;;
    *.go|go.mod|go.sum|VERSION|.mise.toml) ;;
    *) continue ;;
  esac
  case "/$file/" in
    */.git/*|*/.gitlab-ci-local/*|*/node_modules/*|*/vendor/*|*/reports/*|*/.cache/*|*/__pycache__/*|*/.env/*|*/.env.*/*|*.pem/*|*.key/*|*.p12/*|*.pfx/*) continue ;;
  esac
  [[ -e $file || -L $file ]] || continue
  [[ -f $file && ! -L $file && $(realpath -- "$file") == "$root/$file" ]] ||
    fail "Entrada de snapshot inválida: $file."
  sources+=("$file")
  case "$file" in
    *_test.go|*/testdata/*|testdata/*|tests/*) ;;
    *.go) candidates+=("$file") ;;
  esac
done < "$work/files"

effective=$mode
reference=
if [[ $mode == changed ]]; then
  reference=$(git rev-parse --verify --end-of-options "$base^{commit}") || fail 'Referência Git inválida.'
  if [[ ${DEX_MUTATION_COMMITTED_ONLY:-0} == 1 ]]; then
    git diff --relative --no-renames --name-only -z "$reference" HEAD -- . > "$work/changes"
  else
    git diff --relative --no-renames --name-only -z "$reference" -- . > "$work/changes"
    if [[ ${DEX_MUTATION_TRACKED_ONLY:-0} != 1 ]]; then
      git ls-files --others --exclude-standard -z -- . >> "$work/changes"
    fi
  fi
  while IFS= read -r -d '' file; do
    case "$file" in
      docs/*|README.md|AGENTS.md|.gitlab/*|.gitlab-ci.yml|.agents/*|.gitignore|.mise.toml|scripts/*) continue ;;
      go.mod|go.sum|VERSION|testdata/*|*/testdata/*|tests/*)
        if [[ ${DEX_MUTATION_PRODUCTION_ONLY:-0} != 1 ]]; then
          structural["$file"]=1
        fi
        continue ;;
      *.go)
        if [[ ! -f $file ]]; then
          structural["$file"]=1
          if [[ ${DEX_MUTATION_PRODUCTION_ONLY:-0} != 1 ]]; then
            packages["$(dirname -- "$file")"]=1
          fi
          continue
        fi
        case "$file" in
          *_test.go)
            if [[ ${DEX_MUTATION_PRODUCTION_ONLY:-0} != 1 ]]; then
              packages["$(dirname -- "$file")"]=1
            fi ;;
          *) changed["$file"]=1 ;;
        esac ;;
      cmd/*|internal/*|schemas/*) structural["$file"]=1 ;;
    esac
  done < "$work/changes"
elif [[ $mode == path ]]; then
  scope=${scope#./}
  scope=${scope%/}
  [[ -n $scope && $scope != /* && $scope != .. && $scope != ../* && $scope != */../* ]] ||
    fail 'Escopo inválido.'
  [[ -e $scope ]] || fail 'Arquivo ou diretório não encontrado.'
fi

# O filtro do Gremlins recebe expressões regulares de exclusão, não uma
# lista de inclusão. Os arquivos fora do escopo continuam disponíveis aos testes.
exclusions+=('--exclude-files=(^|/)testdata/' '--exclude-files=(^|/)tests/')
for file in "${candidates[@]}"; do
  include=false
  case "$effective" in
    full) include=true ;;
    changed)
      if [[ ${changed[$file]+yes} || ${packages[$(dirname -- "$file")]+yes} ]]; then include=true; fi ;;
    path) if [[ $file == "$scope" || $file == "$scope/"* ]]; then include=true; fi ;;
  esac
  if "$include"; then
    selected+=("$file")
  else
    [[ $file =~ ^[a-zA-Z0-9_./-]+$ ]] || fail "Caminho não suportado pelo filtro: $file."
    escaped=${file//./\\.}
    # Caminhos relativos completos: main.go não deve excluir cmd/*/main.go.
    exclusions+=("--exclude-files=^(\\./)?$escaped$")
  fi
done

printf '\nDex CLI · Testes de mutação\n'
printf 'Escopo solicitado: %s | efetivo: %s | arquivos candidatos: %s\n' "$mode" "$effective" "${#selected[@]}"
[[ -z $reference ]] || printf 'Referência Git: %s\n' "$reference"
printf 'CPUs disponíveis: %s | memória disponível: %s MiB | swap livre: %s MiB\n' "$cpus" "$((memory_kib/1024))" "$((swap_free_kib/1024))"
printf 'Workers: %s | test CPU: %s | GOMAXPROCS: %s | compilação Go: %s\n' "$workers" "$test_cpu" "$procs" "$compile"
printf 'Cache: %s | temporários: %s\n' "$cache_mode" "$temp_base"
df -h -- "$root" "$temp_base" || true
if ((${#structural[@]})); then
  printf 'Alterações compartilhadas ou remoções: considere uma execução completa para validar seus efeitos.\n'
  printf 'Entradas que exigem revisão do escopo:\n'
  printf '  %s\n' "${!structural[@]}" | sort
fi
# A tarefa não depende da instalação automática do mise: o Gremlins é
# instalado apenas quando necessário, sempre na versão homologada.
if ! command -v gremlins >/dev/null 2>&1 ||
   ! go version -m "$(command -v gremlins)" 2>/dev/null |
      grep -Eq 'github.com/go-gremlins/gremlins[[:space:]]+v0\.6\.0'; then
  export PATH="$(go env GOPATH)/bin:$PATH"
  go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0 ||
    fail 'Não foi possível instalar Gremlins v0.6.0.'
fi
command -v gremlins >/dev/null || fail 'Gremlins indisponível.'

# Bloqueia todas as modalidades e evita reaproveitar relatórios antigos.
for dir in "$root/.cache" "$cache_root" "$cache" "$root/reports" "$root/reports/test" "$root/reports/test/mutation"; do
  [[ ! -L $dir ]] || fail "Diretório de trabalho inválido: $dir."
done
mkdir -p "$cache_root" "$root/reports/test/mutation"
[[ ! -L $cache_root/lock ]] || fail 'Arquivo de bloqueio inválido.'
exec 9>"$cache_root/lock"
flock -n 9 || fail 'Já existe uma execução de mutation testing.'
report="$root/reports/test/mutation"
if [[ $mode != full ]]; then report="$report/$mode"; fi
[[ ! -L $report ]] || fail 'Destino de relatórios inválido.'
mkdir -p "$report"
for file in gremlins.txt gremlins.json summary.txt metadata.json; do
  [[ ! -L $report/$file ]] || fail 'Artefato de relatório inválido.'
done
html="$report/mutation.html"
latest="$root/reports/test/mutation.html"
[[ ! -L $html && ! -L $latest ]] || fail 'Destino HTML inválido.'
rm -f -- "$report/gremlins.txt" "$report/gremlins.json" "$report/summary.txt" "$report/metadata.json" "$html"
# Metadados vinculam escopo, duração da análise e JSON sem interpretar o resumo.
write_metadata() {
  python3 - "$report" "$mode" "$reference" "$scope" "${#selected[@]}" "$1" "$2" \
    "$started_at" "$((SECONDS-start))" "$identity" "$gremlins_version" "$go_version" "$base" <<'PY'
import hashlib
import json
import os
import sys
import tempfile
from pathlib import Path

directory, mode, reference, scope, candidates, state, code, started, duration, identity, gremlins, go, base = sys.argv[1:]
directory = Path(directory)
profile = directory / "gremlins.json"
digest = hashlib.sha256(profile.read_bytes()).hexdigest() if state == "completed" else ""
metadata = {
    "schema_version": 1,
    "scope": {"mode": mode, "reference": reference, "reference_label": base if mode == "changed" else "",
              "path": scope, "candidate_files": int(candidates)},
    "execution": {"state": state, "suite": "unit", "started_at": started,
                  "duration_seconds": int(duration), "exit_code": int(code)},
    "toolchain": {"gremlins": gremlins, "go": go},
    "source_identity": identity,
    "profile_digest": digest,
}
with tempfile.NamedTemporaryFile(mode="w", encoding="utf-8", dir=directory, delete=False) as stream:
    name = stream.name
    json.dump(metadata, stream, ensure_ascii=False, indent=2)
    stream.write("\n")
try:
    os.replace(name, directory / "metadata.json")
finally:
    Path(name).unlink(missing_ok=True)
PY
}

publish_html() {
  local state=$1
  local -a args=(-scope "$mode" -metadata "$report/metadata.json")
  write_metadata "$state" 0
  analysis_state=$state
  if [[ $state == completed ]]; then
    args+=(-profile "$report/gremlins.json" -root "$work/source" -verified-sources)
  fi
  printf '\nGerando relatório HTML...\n'
  # O gerador é compilado a partir do repositório original, com o cache habitual.
  (
    unset GOCACHE GOFLAGS GOTMPDIR
    export GOWORK=off
    # Cada destino precisa de links relativos próprios. Publica o último por último.
    go run ./cmd/mutationreport "${args[@]}" -output "$html"
    go run ./cmd/mutationreport "${args[@]}" -output "$latest"
  )
  printf 'Relatório HTML: %s\n' "${latest#"$root/"}"
  printf 'Relatório do escopo: %s\n' "${html#"$root/"}"
}
started=1
write_metadata running 0
go_version=$(go version | awk '{print $3}')
gremlins_version=$(go version -m "$(command -v gremlins)" | awk '$1=="mod" && $2=="github.com/go-gremlins/gremlins" {print $3; exit}')
{
  printf 'Escopo solicitado: %s\nEscopo efetivo: %s\nReferência: %s\nArquivos candidatos: %s\n' "$mode" "$effective" "${reference:-não aplicável}" "${#selected[@]}"
  printf 'Workers: %s\nTest CPU: %s\nGOMAXPROCS: %s\nParalelismo Go: %s\nCache: %s\n' "$workers" "$test_cpu" "$procs" "$compile" "$cache_mode"
  printf 'CPUs disponíveis: %s\nMemória disponível inicial: %s KiB\nSwap livre inicial: %s KiB\n' "$cpus" "$memory_kib" "$swap_free_kib"
  if ((${#structural[@]})); then
    printf 'Alterações compartilhadas ou remoções (recomenda-se análise completa):\n'
    printf '  %s\n' "${!structural[@]}" | sort
  fi
  printf 'Arquivos selecionados:\n'
  printf '  %s\n' "${selected[@]}"
  go version
  gremlins --version
  go version -m "$(command -v gremlins)"
} > "$report/summary.txt"
if ((${#selected[@]} == 0)); then
  printf 'Nenhum arquivo de produção selecionado. Nenhuma mutação executada.\n' | tee -a "$report/summary.txt" "$report/gremlins.txt"
  publish_html no_candidates
  exit 0
fi

free_kib() { df -Pk -- "$1" | awk 'NR==2 {print $4}'; }
sample_space() {
  local path free
  for path in "$root" "$work" "$cache_root" "$report" "$GOMODCACHE"; do
    while [[ ! -d $path ]]; do path=$(dirname -- "$path"); done
    free=$(free_kib "$path" 2>/dev/null) || continue
    [[ $free =~ ^[0-9]+$ ]] || continue
    if ((min_free == 0 || free < min_free)); then min_free=$free; fi
  done
}
export GOMODCACHE
GOMODCACHE=$(go env GOMODCACHE)
[[ -n $GOMODCACHE ]] || fail 'Cache de módulos não identificado.'
sample_space
mkdir -p "$work/source" "$work/tmp" "$work/go-tmp"
for dir in "${roots[@]}"; do mkdir -p "$work/source/$dir"; done
identity=$(bash scripts/coverage-identity.sh)
for file in "${sources[@]}"; do cp --parents -- "$file" "$work/source/"; done
snapshot=$(cd "$work/source" && bash scripts/coverage-identity.sh)
[[ $identity == "$snapshot" && $identity == "$(bash scripts/coverage-identity.sh)" ]] ||
  fail 'O snapshot não corresponde às fontes atuais.'
printf 'Identidade das fontes: %s\n' "$identity" >> "$report/summary.txt"

export TMPDIR="$work/tmp" GOTMPDIR="$work/go-tmp" GOWORK=off GOMAXPROCS="$procs"
# Reexecuta os testes a cada mutante; mantém o cache de compilação e evita
# o testlog.txt do cache de resultados durante cenários com RLIMIT_FSIZE.
export GOFLAGS="-p=$compile -count=1"
if [[ $cache_mode == cold ]]; then
  cache="$work/go-build"
fi
mkdir -p "$cache"
export GOCACHE="$cache"
cache_ready=1
# O cache persistente segue o ciclo de vida normal do Go, sem limpeza automática.
modules_start=$(du -sk -- "$GOMODCACHE" 2>/dev/null | awk '{print $1}' || true)
printf 'GOFLAGS: %s\nGOCACHE: %s\nGOMODCACHE: %s\nCache de módulos inicial: %s KiB\n' "$GOFLAGS" "$GOCACHE" "$GOMODCACHE" "${modules_start:-indisponível}" >> "$report/summary.txt"

sample_memory() {
  local available swap
  read -r available swap < <(awk '/^MemAvailable:/ {m=$2} /^SwapFree:/ {s=$2} END {print m, s}' /proc/meminfo)
  if ((available < min_memory)); then min_memory=$available; fi
  if ((swap < min_swap)); then min_swap=$swap; fi
}
sample() {
  local size cache_size temp_size
  sample_memory
  sample_space
  # Compiladores removem arquivos durante a medição; amostras parciais são aproximadas.
  size=$(du -sk -- "$work" 2>/dev/null | awk '{print $1}' || true)
  if [[ $size =~ ^[0-9]+$ ]] && ((size > peak)); then peak=$size; fi
  cache_size=$(du -sk -- "$cache" 2>/dev/null | awk '{print $1}' || true)
  if [[ $cache_size =~ ^[0-9]+$ ]] && ((cache_size > peak_cache)); then peak_cache=$cache_size; fi
  temp_size=$(du -sk -- "$work/tmp" "$work/go-tmp" "$work/source" 2>/dev/null | tr '\n' ';' || true)
  printf 'Amostra %ss: temporários=%s KiB; cache=%s KiB; %s\n' \
    "$((SECONDS-start))" "$size" "$cache_size" "$temp_size" >> "$report/summary.txt"
}

# A seleção de arquivos também deve limitar o escopo do go test inicial.
# Com um único pacote, Gremlins coleta cobertura a partir desse diretório.
mutation_package=.
if [[ -n ${DEX_MUTATION_PACKAGE_DIR:-} ]]; then
  mutation_package=${DEX_MUTATION_PACKAGE_DIR}
  [[ ${DEX_MUTATION_PRODUCTION_ONLY:-0} == 1 && ${#selected[@]} -gt 0 ]] ||
    fail 'Diretório de cobertura permitido apenas na mutação incremental.'
  [[ $mutation_package =~ ^[a-zA-Z0-9_./-]+$ && $mutation_package != /* &&
     $mutation_package != .. && $mutation_package != ../* &&
     $mutation_package != */../* && -d $work/source/$mutation_package ]] ||
    fail 'Diretório de cobertura inválido.'
  for file in "${selected[@]}"; do
    [[ $(dirname -- "$file") == "$mutation_package" ]] ||
      fail "Arquivo selecionado fora do pacote de cobertura: $file."
  done
  # Gremlins resolve exclusões em relação ao diretório de chamada.
  if [[ $mutation_package != . ]]; then
    exclusions=('--exclude-files=(^|/)testdata/' '--exclude-files=(^|/)tests/')
    for file in "${candidates[@]}"; do
      [[ $file == "$mutation_package/"* ]] || continue
      [[ ${changed[$file]+yes} ]] && continue
      relative=${file#"$mutation_package/"}
      escaped=${relative//./\\.}
      exclusions+=("--exclude-files=^(\\./)?$escaped$")
    done
  fi
fi
printf 'Pacote de execução do Gremlins: %s\n' "$mutation_package"
printf '\nExecutando Gremlins em snapshot isolado...\n'
mkfifo "$work/output"
tee "$report/gremlins.txt" < "$work/output" &
logger=$!
# GNU time, quando disponível, mede CPU e o maior RSS individual, não o agregado.
measure=()
if [[ -x /usr/bin/time ]]; then measure=(/usr/bin/time -v -o "$work/resources.txt"); fi
# A sessão própria permite encerrar Gremlins e seus compiladores/testes.
(
  cd "$work/source/$mutation_package"
  # Os testes verificam permissões POSIX; não devem herdar a máscara privada dos relatórios.
  umask 022
  exec setsid "${measure[@]}" gremlins unleash "--workers=$workers" "--test-cpu=$test_cpu" \
    --threshold-efficacy=0 --threshold-mcover=0 "${exclusions[@]}" \
    "--output=$work/gremlins.json"
) > "$work/output" 2>&1 &
runner=$!
sample
next_sample=$((SECONDS+30))
next_resources=$((SECONDS+5))
while kill -0 "$runner" 2>/dev/null; do
  if ! kill -0 "$logger" 2>/dev/null && kill -0 "$runner" 2>/dev/null; then
    stop_runner
    fail 'Falha na captura da saída.'
  fi
  if ((SECONDS >= next_resources)); then
    sample_memory
    sample_space
    next_resources=$((SECONDS+5))
  fi
  if ((SECONDS >= next_sample)); then sample; next_sample=$((SECONDS+30)); fi
  sleep 1
done
status=0
wait "$runner" || status=$?
# Encerra descendentes residuais antes de aguardar o fechamento do pipe.
if kill -0 -- "-$runner" 2>/dev/null; then stop_runner; else runner=; fi
log_status=0
wait "$logger" || log_status=$?
logger=
sample
((status == 0)) || exit "$status"
((log_status == 0)) || fail 'Falha na publicação da saída.'
[[ $identity == "$(bash scripts/coverage-identity.sh)" ]] || fail 'As fontes mudaram durante a execução.'
[[ $identity == "$(cd "$work/source" && bash scripts/coverage-identity.sh)" ]] || fail 'O snapshot não foi restaurado após a mutação.'
# O Gremlins 0.6.0 pode terminar com sucesso sem JSON quando não encontra mutantes.
# Ausência de arquivo sem essa mensagem, JSON vazio ou inválido continuam sendo erros.
if [[ ! -e $work/gremlins.json ]] && grep -Fxq 'No results to report.' "$report/gremlins.txt"; then
  printf 'Nenhum mutante reportado pelo Gremlins. Eficácia e cobertura: não aplicáveis.\n' | tee -a "$report/summary.txt"
  publish_html no_mutants
  exit 0
fi
[[ -s $work/gremlins.json ]] || fail 'O Gremlins não produziu um JSON válido.'
printf '%s\n' "${selected[@]}" > "$work/selected"
python3 - "$work/gremlins.json" "$work/selected" "$mutation_package" <<'PY' | tee -a "$report/summary.txt"
import collections
import json
import sys
from pathlib import PurePosixPath

try:
    with open(sys.argv[1], encoding="utf-8") as stream:
        report = json.load(stream)
except (OSError, UnicodeError, json.JSONDecodeError):
    raise SystemExit("Erro: O Gremlins não produziu um JSON válido.") from None
with open(sys.argv[2], encoding="utf-8") as stream:
    selected = set(stream.read().splitlines())
counts = collections.Counter()
for file in report["files"]:
    if sys.argv[3] != ".":
        name = PurePosixPath(file["file_name"].removeprefix("./"))
        if name.is_absolute() or ".." in name.parts:
            raise SystemExit(f"Caminho de mutante inválido: {name}")
        file["file_name"] = str(PurePosixPath(sys.argv[3]) / name)
        if file["file_name"] not in selected:
            raise SystemExit(f"Arquivo fora da seleção: {file['file_name']}")
    for mutation in file["mutations"]:
        status = mutation["status"]
        if status not in {"KILLED", "LIVED", "NOT COVERED", "TIMED OUT", "NOT VIABLE", "SKIPPED"}:
            raise SystemExit(f"Status de mutação desconhecido: {status}")
        if status != "SKIPPED" and file["file_name"].removeprefix("./") not in selected:
            raise SystemExit(f"Mutante fora da seleção: {file['file_name']}")
        counts[status] += 1
print("\nResultado da mutação:")
for status in ("KILLED", "LIVED", "NOT COVERED", "TIMED OUT", "NOT VIABLE", "SKIPPED"):
    print(f"  {status}: {counts[status]}")
print(f"  Registros: {sum(counts.values())}")
print(f"  Eficácia: {report['test_efficacy']:.2f}%")
print(f"  Cobertura de mutantes: {report['mutations_coverage']:.2f}%")
if sys.argv[3] != ".":
    with open(sys.argv[1], "w", encoding="utf-8") as stream:
        json.dump(report, stream, ensure_ascii=False, indent=2)
        stream.write("\n")
PY
cp -- "$work/gremlins.json" "$report/gremlins.json"
publish_html completed
printf '\nTestes de mutação concluídos. Relatórios: %s\n' "$report"

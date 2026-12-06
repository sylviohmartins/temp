#!/usr/bin/env bash
# Seleciona a mutação incremental ou completa conforme o contexto da CI.
set -euo pipefail
export LC_ALL=C
umask 077

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
mode=${DEX_MUTATION_MODE:-changed}
case "$mode" in
  off) echo "Mutação desabilitada (DEX_MUTATION_MODE=off)."; exit 0 ;;
  changed) report="reports/test/mutation/changed"; description="incremental" ;;
  full) report="reports/test/mutation"; description="completa" ;;
  *) echo "DEX_MUTATION_MODE inválido: use off, changed ou full." >&2; exit 2 ;;
esac
latest="reports/test/mutation.html"

for path in reports reports/test reports/test/mutation "$report" "$latest"; do
  [[ ! -L $path ]] || { echo "Destino de relatório inválido: $path" >&2; exit 2; }
done
mkdir -p "$report"
for file in summary.txt metadata.json mutation.html gremlins.txt gremlins.json; do
  [[ ! -L $report/$file ]] || { echo "Artefato inválido: $file" >&2; exit 2; }
  rm -f -- "$report/$file"
done
rm -f -- "$latest"
printf 'Dex CLI · Mutação %s na CI\n' "$description" | tee "$report/summary.txt"

# Mesmo sem resultados completos, publica um HTML legível e metadados do job.
finalize() {
  local status=$?
  trap - EXIT
  if [[ ! -s $report/mutation.html || ! -s $latest ]]; then
    python3 - "$report" "$latest" "$status" "$description" <<'PY'
import html
import json
import sys
from pathlib import Path

report, latest, code, description = Path(sys.argv[1]), Path(sys.argv[2]), int(sys.argv[3]), sys.argv[4]
summary = report / "summary.txt"
text = summary.read_text(encoding="utf-8") if summary.is_file() else "Sem resumo disponível."
state = "no_candidates" if code == 0 else ("timed_out" if code in (124, 137) else "failed")
metadata = report / "metadata.json"
if not metadata.is_file():
    metadata.write_text(json.dumps({"execution": {"state": state, "exit_code": code}},
                                   ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
document = ("<!doctype html><html lang=\"pt-BR\"><meta charset=\"utf-8\">"
            f"<title>Dex · Mutação {description}</title>"
            "<style>body{font:16px system-ui;max-width:960px;margin:3rem auto;padding:1rem}"
            "pre{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.6}</style>"
            f"<h1>Mutação {description} · {html.escape(state)}</h1>"
            f"<pre>{html.escape(text)}</pre></html>")
for path in (report / "mutation.html", latest):
    if not path.is_file() or not path.stat().st_size:
        path.write_text(document, encoding="utf-8")
PY
  fi
  exit "$status"
}
trap finalize EXIT

fail() {
  printf 'Falha de preparação: %s\n' "$*" | tee -a "$report/summary.txt" >&2
  exit 2
}

[[ $(uname -s) == Linux ]] || fail "Este job exige Linux."
for program in git go timeout bash; do
  command -v "$program" >/dev/null 2>&1 || fail "Ferramenta indisponível: $program."
done

local_worktree=${DEX_MUTATION_LOCAL_WORKTREE:-0}
[[ $local_worktree == 0 || $local_worktree == 1 ]] ||
  fail "Modo de homologação local inválido."
source_kind=${CI_PIPELINE_SOURCE:-}
branch=${CI_COMMIT_BRANCH:-}
default_branch=${CI_DEFAULT_BRANCH:-}
integration=0
if [[ -n $default_branch && $branch == "$default_branch" ]]; then
  integration=1
elif [[ $branch == milestone/* || $branch == release/* ]]; then
  [[ ${CI_COMMIT_REF_PROTECTED:-} != true ]] || integration=1
fi
if [[ $mode == full ]]; then
  [[ $local_worktree == 0 && $integration == 1 &&
     ${CI_COMMIT_REF_PROTECTED:-} == true && -z ${CI_COMMIT_TAG:-} ]] ||
    fail "Mutação completa na CI exige uma branch de integração protegida."
  case "$source_kind" in
    web) ;;
    push|schedule)
      [[ $branch == "$default_branch" ]] || fail "Mutação completa em milestone/release exige evento manual." ;;
    *) fail "Evento não suportado para mutação completa." ;;
  esac
  head=${CI_COMMIT_SHA:-}
  base=
elif [[ $local_worktree == 1 ]]; then
  # O executor local pode homologar alterações rastreadas sem exigir commit.
  # O GitLab remoto nunca define este modo no YAML.
  source_kind=local_worktree
  base=HEAD
  head=$(git rev-parse --verify HEAD) ||
    fail "Não foi possível identificar o HEAD do checkout local."
else
case "$source_kind" in
  merge_request_event)
    [[ ${CI_MERGE_REQUEST_EVENT_TYPE:-} == detached ]] ||
      fail "A mutação incremental não é suportada em merged results ou merge trains."
    base=${CI_MERGE_REQUEST_DIFF_BASE_SHA:-} ;;
  push)
    [[ $integration == 1 ]] ||
      fail "Push fora de branch padrão ou integração protegida não habilita mutation na CI."
    base=${CI_COMMIT_BEFORE_SHA:-} ;;
  *) fail "Evento não suportado: ${source_kind:-ausente}." ;;
esac

head=${CI_COMMIT_SHA:-}
fi

if [[ $local_worktree == 0 ]]; then
[[ $head =~ ^[0-9a-fA-F]{40}$|^[0-9a-fA-F]{64}$ ]] ||
  fail "Commit do pipeline ausente ou inválido."
[[ $(git rev-parse --verify HEAD) == "$head" ]] ||
  fail "Checkout não corresponde ao commit do pipeline."
if [[ $mode == changed ]]; then
  [[ $base =~ ^[0-9a-fA-F]{40}$|^[0-9a-fA-F]{64}$ && $base != 0000000000000000000000000000000000000000 ]] ||
    fail "Referência-base de comparação ausente ou inválida."
  git cat-file -e "$base^{commit}" 2>/dev/null ||
    fail "Commit-base não está disponível: $base. Não execute mutation sem referência real."
  [[ $base != "$head" ]] || fail "Base e commit atual são idênticos."
else
  git diff --quiet HEAD -- . || fail "Checkout completo contém alterações fora do commit."
  [[ -z $(git ls-files --others --exclude-standard) ]] ||
    fail "Checkout completo contém arquivos novos não commitados."
fi

# Sem modificações locais: o snapshot deve representar o commit validado.
git diff --quiet HEAD -- '*.go' ||
  fail "Existem arquivos Go modificados fora do commit do pipeline."
[[ -z $(git ls-files --others --exclude-standard -- '*.go') ]] ||
  fail "Existem arquivos Go novos não commitados no checkout."
fi

args=()
if [[ $mode == full ]]; then
  budget=${DEX_MUTATION_FULL_BUDGET_SECONDS:-3000}
  [[ $budget =~ ^[1-9][0-9]*$ && $budget -ge 30 && $budget -le 3000 ]] ||
    fail "DEX_MUTATION_FULL_BUDGET_SECONDS inválido (30 a 3000)."
  printf 'Evento: %s\nCommit: %s\nOrçamento: %ss\n' "$source_kind" "$head" "$budget" | tee -a "$report/summary.txt"
else
# O Gremlins filtra arquivos, não as linhas individuais de um diff.
# Conte somente os arquivos de produção que existem e foram alterados.
changes_file=$(mktemp "$report/.changed.XXXXXX") ||
  fail "Não foi possível criar arquivo temporário para a seleção."
if [[ $local_worktree == 1 ]]; then
  git diff --name-only --no-renames --diff-filter=ACM -z HEAD -- '*.go' > "$changes_file" ||
    fail "Não foi possível calcular o delta do checkout local."
elif ! git diff --name-only --no-renames --diff-filter=ACM -z "$base" "$head" -- '*.go' > "$changes_file"; then
  rm -f -- "$changes_file"
  fail "Não foi possível calcular o delta Git; nenhuma mutação foi iniciada."
fi
mapfile -d '' -t changes < "$changes_file"
rm -f -- "$changes_file"
selected=()
for file in "${changes[@]}"; do
  case "$file" in
    *_test.go|tests/*|testdata/*|*/testdata/*) continue ;;
    *.go)
      case "$file" in
        */*) [[ $file == cmd/* || $file == internal/* ]] || continue ;;
      esac
      [[ -f $file && ! -L $file ]] || fail "Arquivo de produção inválido: $file."
      selected+=("$file") ;;
  esac
done

budget=${DEX_MUTATION_BUDGET_SECONDS:-3000}
[[ $budget =~ ^[1-9][0-9]*$ && $budget -ge 30 && $budget -le 3000 ]] ||
  fail "DEX_MUTATION_BUDGET_SECONDS inválido (30 a 3000)."

{
  printf 'Evento: %s\nBase: %s\nCommit: %s\n' "$source_kind" "$base" "$head"
  printf 'Arquivos de produção alterados: %d\n' "${#selected[@]}"
  printf 'Orçamento: %ss de mutação\n' "$budget"
  if (("${#selected[@]}")); then printf '  %s\n' "${selected[@]}"; fi
} | tee -a "$report/summary.txt"

if (("${#selected[@]}" == 0)); then
  echo "Nenhum arquivo de produção alterado; mutação dispensada." | tee -a "$report/summary.txt"
  exit 0
fi

total_lines=0
for file in "${selected[@]}"; do
  lines=$(wc -l < "$file")
  total_lines=$((total_lines+lines))
done
printf 'Linhas dos arquivos selecionados: %s\n' "$total_lines" | tee -a "$report/summary.txt"

# Colete cobertura no módulo para contemplar testes entre pacotes.
# A seleção de mutantes continua restrita ao delta de produção.
printf 'Escopo da cobertura: módulo Go\n' | tee -a "$report/summary.txt"
args=(--changed "$base")
fi

# A CI usa cobertura do módulo, sem restrição a um único pacote.
unset DEX_MUTATION_PACKAGE_DIR

# O pipeline não instala ferramentas automaticamente via mise.
# Instale o Gremlins explicitamente e preserve o cache habitual de módulos Go.
go_bin="$(go env GOPATH)/bin"
export PATH="$go_bin:$PATH"
if ! command -v gremlins >/dev/null 2>&1 ||
   ! go version -m "$(command -v gremlins)" 2>/dev/null |
      grep -Eq 'github.com/go-gremlins/gremlins[[:space:]]+v0\.6\.0'; then
  echo "Instalando Gremlins v0.6.0 (limite: 90s)..." | tee -a "$report/summary.txt"
  timeout --signal=TERM --kill-after=5s 90s \
    go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0 ||
    fail "Instalação do Gremlins falhou ou excedeu 90s."
fi
command -v gremlins >/dev/null 2>&1 || fail "Gremlins não disponível."

export DEX_MUTATION_PRODUCTION_ONLY=1
if [[ $local_worktree == 1 ]]; then
  export DEX_MUTATION_COMMITTED_ONLY=0
  export DEX_MUTATION_TRACKED_ONLY=1
else
  export DEX_MUTATION_COMMITTED_ONLY=1
fi
if [[ $mode == changed ]]; then
  if [[ $local_worktree == 1 ]]; then
    export DEX_MUTATION_WORKERS=${DEX_MUTATION_WORKERS:-1}
  else
    export DEX_MUTATION_WORKERS=${DEX_MUTATION_WORKERS:-2}
  fi
  export DEX_MUTATION_GOMAXPROCS=${DEX_MUTATION_GOMAXPROCS:-2}
  export DEX_MUTATION_GO_PARALLEL=${DEX_MUTATION_GO_PARALLEL:-2}
fi
export DEX_MUTATION_TEST_CPU=${DEX_MUTATION_TEST_CPU:-1}
export DEX_MUTATION_CACHE=cold

echo "Iniciando mutação $description com limite de ${budget}s..." | tee -a "$report/summary.txt"
status=0
timeout --signal=TERM --kill-after=10s "${budget}s" \
  bash scripts/test-mutation.sh "${args[@]}" || status=$?
case "$status" in
  0) echo "Mutação $description concluída." ;;
  124|137)
    printf 'Mutação interrompida pelo limite de %ss; resultados são parciais.\n' "$budget" |
      tee -a "$report/summary.txt" >&2 ;;
  *) printf 'Mutação interrompida com código %s.\n' "$status" |
      tee -a "$report/summary.txt" >&2 ;;
esac
exit "$status"

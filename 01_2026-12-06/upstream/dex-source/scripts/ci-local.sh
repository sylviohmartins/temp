#!/usr/bin/env sh
set -eu

usage() {
  cat <<'HELP'
Uso: mise run ci <job> [argumentos]
     mise run ci list
     mise run ci help

Executa jobs GitLab localmente com o YAML do projeto.
Use 'gitlab' como alias opcional para 'mise run ci'.

Exemplos:
  gitlab quality:code
  gitlab test:unit
  gitlab test:mutation
  gitlab security:sast
  gitlab list

Jobs de publicação remota são bloqueados.
HELP
}

# Antes de iniciar Docker, valida o contexto Git da homologação local.
# A seleção autoritativa continua em scripts/test-mutation-ci.sh, no job.
check_mutation_delta() {
  local_source=
  local_type=
  local_base=
  local_before=
  local_head=
  local_branch=
  local_default=
  local_protected=
  for variable do
    case "$variable" in
      --variable=*) variable=${variable#--variable=} ;;
    esac
    case "$variable" in
      CI_PIPELINE_SOURCE=*) local_source=${variable#*=} ;;
      CI_MERGE_REQUEST_EVENT_TYPE=*) local_type=${variable#*=} ;;
      CI_MERGE_REQUEST_DIFF_BASE_SHA=*) local_base=${variable#*=} ;;
      CI_COMMIT_BEFORE_SHA=*) local_before=${variable#*=} ;;
      CI_COMMIT_SHA=*) local_head=${variable#*=} ;;
      CI_COMMIT_BRANCH=*) local_branch=${variable#*=} ;;
      CI_DEFAULT_BRANCH=*) local_default=${variable#*=} ;;
      CI_COMMIT_REF_PROTECTED=*) local_protected=${variable#*=} ;;
    esac
  done

  case "$local_source" in
    merge_request_event)
      [ "$local_type" = detached ] || {
        echo "Mutação local exige MR do tipo detached." >&2
        return 2
      }
      ;;
    push)
      case "$local_branch" in
        milestone/*|release/*)
          [ "$local_protected" = true ] || {
            echo "Mutação local por push exige integração protegida." >&2
            return 2
          } ;;
        *)
          [ -n "$local_default" ] && [ "$local_branch" = "$local_default" ] || {
            echo "Mutação local por push exige a branch padrão ou integração protegida." >&2
            return 2
          } ;;
      esac
      local_base=$local_before
      ;;
    *)
      echo "Informe CI_PIPELINE_SOURCE=merge_request_event ou push em --variable." >&2
      return 2
      ;;
  esac
  [ -n "$local_base" ] && [ -n "$local_head" ] || {
    echo "Informe CI_MERGE_REQUEST_DIFF_BASE_SHA e CI_COMMIT_SHA em --variable." >&2
    return 2
  }
  git cat-file -e "$local_base^{commit}" 2>/dev/null &&
    [ "$(git rev-parse --verify HEAD 2>/dev/null)" = "$local_head" ] &&
    [ "$local_base" != "$local_head" ] || {
      echo "Referência Git inválida ou sem delta; mutação local não iniciada." >&2
      return 2
    }

  changed_file=$(mktemp) || return 2
  if ! GIT_PAGER=cat git --no-pager diff --name-only --no-renames \
      --diff-filter=ACM "$local_base" "$local_head" -- '*.go' > "$changed_file"; then
    rm -f "$changed_file"
    echo "Não foi possível calcular o delta Git." >&2
    return 2
  fi
  if ! changed_count=$(awk '
    /_test[.]go$/ || /^tests\// || /^testdata\// || /\/testdata\// { next }
    /^[^\/]+[.]go$/ || /^(cmd|internal)\/.*[.]go$/ { count++ }
    END { print count+0 }
  ' "$changed_file"); then
    rm -f "$changed_file"
    echo "Falha ao contabilizar arquivos Go no delta; Docker não foi iniciado." >&2
    return 2
  fi
  rm -f "$changed_file"
  printf 'Mutação local · arquivos Go de produção alterados: %s\n' "$changed_count"
}

# Homologa somente alterações Go rastreadas do checkout, sem criar commits.
# O modo local não modifica as regras de seleção utilizadas pelo GitLab remoto.
check_mutation_worktree() {
  changed_file=$(mktemp) || return 2
  if ! git --no-pager diff --name-only --no-renames --diff-filter=ACM \
      HEAD -- '*.go' > "$changed_file"; then
    rm -f "$changed_file"
    echo "Não foi possível calcular as alterações locais." >&2
    return 2
  fi
  if ! selected=$(awk '
    /_test[.]go$/ || /^tests\// || /^testdata\// || /\/testdata\// { next }
    /^[^\/]+[.]go$/ || /^(cmd|internal)\/.*[.]go$/ { print }
  ' "$changed_file"); then
    rm -f "$changed_file"
    echo "Falha na seleção de fontes Go; Docker não foi iniciado." >&2
    return 2
  fi
  rm -f "$changed_file"

  if [ -z "$selected" ]; then
    echo "Nenhum arquivo Go de produção rastreado foi modificado; Docker não foi iniciado." >&2
    return 2
  fi
  count=$(printf '%s\n' "$selected" | wc -l | tr -d ' ')
  printf 'Mutação local · %s arquivo(s) Go de produção alterado(s):\n' "$count"
  printf '  %s\n' "$selected"
  lines=0
  while IFS= read -r source; do
    [ -f "$source" ] || {
      echo "Fonte Go não encontrada: $source" >&2
      return 2
    }
    number=$(wc -l < "$source") || return 2
    lines=$((lines + number))
  done <<EOF
$selected
EOF
  printf 'Linhas dos arquivos selecionados: %s\n' "$lines"
}

# O executor Docker copia artefatos sem necessariamente remover relatórios antigos.
# Apaga apenas resultados de mutação que serão substituídos por esta execução.
clear_mutation_artifacts() {
  for path in \
    reports/test/mutation.html \
    reports/test/mutation/changed/mutation.html \
    reports/test/mutation/changed/gremlins.json \
    reports/test/mutation/changed/gremlins.txt \
    reports/test/mutation/changed/summary.txt \
    reports/test/mutation/changed/metadata.json
  do
    [ ! -L "$path" ] || {
      echo "Artefato de mutação inválido: $path" >&2
      return 2
    }
    [ ! -e "$path" ] || [ -f "$path" ] || {
      echo "Artefato de mutação não é um arquivo: $path" >&2
      return 2
    }
  done
  rm -f -- \
    reports/test/mutation.html \
    reports/test/mutation/changed/mutation.html \
    reports/test/mutation/changed/gremlins.json \
    reports/test/mutation/changed/gremlins.txt \
    reports/test/mutation/changed/summary.txt \
    reports/test/mutation/changed/metadata.json
}

# Simula a MR pretendida e, em estabilização, o contexto da próxima tag.
# As proteções abaixo são expectativas da política; confirme-as no GitLab.
check_quality_context() {
  source=$(git symbolic-ref --quiet --short HEAD 2>/dev/null) || return 0
  target=$(git config --local --get "branch.$source.dex-target" 2>/dev/null) || return 0
  default_ref=$(git symbolic-ref --quiet --short refs/remotes/origin/HEAD 2>/dev/null) || {
    echo "Branch padrão remota não identificada; atualize origin/HEAD." >&2
    return 2
  }
  default=${default_ref#origin/}
  git rev-parse --verify "refs/remotes/origin/$target^{commit}" >/dev/null 2>&1 || {
    echo "Destino da MR sem referência remota; atualize origin." >&2
    return 2
  }

  source_protected=false
  squash=true
  case "$source" in
    "$default"|milestone/*|release/*) source_protected=true; squash=false ;;
  esac

  printf 'CI local · contexto simulado: %s → %s\n' "$source" "$target"
  gitlab-ci-local quality:ci --no-evaluate-rule-changes \
    --variable "CI_PIPELINE_SOURCE=merge_request_event" \
    --variable "CI_MERGE_REQUEST_EVENT_TYPE=detached" \
    --variable "CI_DEFAULT_BRANCH=$default" \
    --variable "CI_MERGE_REQUEST_SOURCE_BRANCH_NAME=$source" \
    --variable "CI_MERGE_REQUEST_TARGET_BRANCH_NAME=$target" \
    --variable "CI_MERGE_REQUEST_TARGET_BRANCH_PROTECTED=true" \
    --variable "CI_MERGE_REQUEST_SOURCE_BRANCH_PROTECTED=$source_protected" \
    --variable "CI_MERGE_REQUEST_SQUASH_ON_MERGE=$squash" || return $?

  case "$source:$target" in
    release/*:*|*:release/*)
      tag=$(cat VERSION) || return $?
      printf 'CI local · contexto simulado de tag: %s\n' "$tag"
      gitlab-ci-local quality:ci --no-evaluate-rule-changes \
        --variable "CI_PIPELINE_SOURCE=push" \
        --variable "CI_COMMIT_TAG=$tag" \
        --variable "CI_COMMIT_BRANCH=" \
        --variable "CI_COMMIT_REF_PROTECTED=true" || return $?
      ;;
  esac
  return 0
}

command_name=${1:-help}
case "$command_name" in
  help|-h|--help)
    usage
    exit 0
    ;;
  list)
    shift
    command -v gitlab-ci-local >/dev/null 2>&1 || {
      echo "gitlab-ci-local não encontrado. Instale a versão indicada na documentação." >&2
      exit 127
    }
    exec gitlab-ci-local --list-all --no-evaluate-rule-changes "$@"
    ;;
  quality:ci|quality:code|build:cli|build:docs|test:unit|test:integration|test:race|test:mutation|security:sast|security:deps|security:secrets|security:sbom|release:package|deploy:docs)
    shift
    command -v gitlab-ci-local >/dev/null 2>&1 || {
      echo "gitlab-ci-local não encontrado. Instale a versão indicada na documentação." >&2
      exit 127
    }
    if [ "$command_name" = quality:ci ] && [ "$#" -eq 0 ]; then
      if source=$(git symbolic-ref --quiet --short HEAD 2>/dev/null) &&
          git config --local --get "branch.$source.dex-target" >/dev/null 2>&1; then
        check_quality_context
        exit $?
      fi
    fi
    if [ "$command_name" = test:mutation ]; then
      # A análise completa local usa a tarefa direta, sem iniciar Docker.
      for variable do
        case "$variable" in
          --variable=*) variable=${variable#--variable=} ;;
        esac
        case "$variable" in
          DEX_MUTATION_MODE=changed) ;;
          DEX_MUTATION_MODE=*)
            echo "A CI local homologa apenas changed. Para full, execute mise run test:mutation." >&2
            exit 2 ;;
        esac
      done
      if [ "$#" -eq 0 ]; then
        check_mutation_worktree || exit $?
        set -- \
          --variable "DEX_MUTATION_LOCAL_WORKTREE=1"
      else
        check_mutation_delta "$@" || exit $?
      fi
      clear_mutation_artifacts || exit $?
      set -- "$@" --variable "DEX_MUTATION_MODE=changed"
    fi
    exec gitlab-ci-local "$command_name" --no-evaluate-rule-changes "$@"
    ;;
  release:publish)
    echo "Publicação remota bloqueada no executor local. Use o job manual no GitLab." >&2
    exit 2
    ;;
  *)
    echo "Job não autorizado ou desconhecido: $command_name" >&2
    echo "Use 'mise run ci list' para consultar os jobs e 'mise run ci help' para ajuda." >&2
    exit 2
    ;;
esac

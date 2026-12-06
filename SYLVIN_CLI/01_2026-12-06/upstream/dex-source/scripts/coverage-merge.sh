#!/usr/bin/env bash
# Une perfis de cobertura do Go sem contar blocos repetidos entre pacotes.
# Uso: bash scripts/coverage-merge.sh unit.out integration.out coverage.out
set -euo pipefail
export LC_ALL=C

if [[ $# -ne 3 ]]; then
  printf 'Uso: bash scripts/coverage-merge.sh <unit.out> <integration.out> <resultado.out>\n' >&2
  exit 2
fi

unit="$1"
integration="$2"
output="$3"

if [[ "$output" == "$unit" || "$output" == "$integration" ]]; then
  printf 'O destino deve ser diferente dos perfis de entrada.\n' >&2
  exit 2
fi

for profile in "$unit" "$integration"; do
  if [[ ! -s "$profile" ]]; then
    printf 'Perfil de cobertura ausente ou vazio: %s\n' "$profile" >&2
    exit 1
  fi
  if [[ "$(head -n 1 "$profile")" != 'mode: set' ]]; then
    printf 'Perfil de cobertura deve utilizar mode: set: %s\n' "$profile" >&2
    exit 1
  fi
done

temp=$(mktemp "${output}.XXXXXX")
trap 'rm -f "$temp"' EXIT

# Ambos os perfis descrevem os mesmos blocos do mesmo código-fonte.
# Contar somente uma vez cada bloco e considerar descoberto apenas se
# nenhuma execução o alcançou. Uma mudança de tamanho é inconsistência.
{
  printf 'mode: set\n'
  awk '
    FNR == 1 { next }
    {
      block = $1
      if (block in size && size[block] != $2) {
        printf "Bloco com tamanhos incompatíveis: %s\n", block > "/dev/stderr"
        exit 1
      }
      size[block] = $2
      if ($3 > 0) {
        covered[block] = 1
      }
    }
    END {
      for (block in size) {
        printf "%s %d %d\n", block, size[block], covered[block] ? 1 : 0
      }
    }
  ' "$unit" "$integration" | sort -k1,1
} > "$temp"

if ! grep -qv '^mode: set$' "$temp"; then
  printf 'Nenhum bloco encontrado no perfil consolidado.\n' >&2
  exit 1
fi

mv -f "$temp" "$output"

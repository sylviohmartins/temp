#!/usr/bin/env sh
# Confere os contadores do HTML publicado com o perfil oficial do Go.
set -eu
export LC_ALL=C

if [ "$#" -ne 1 ]; then
  echo "Uso: sh scripts/coverage-verify.sh <diretório>" >&2
  exit 2
fi

dir="$1"
profile="$dir/coverage.out"
output="$dir/coverage.html"

test -s "$profile"
test -s "$dir/tests.html"
test -s "$dir/summary.txt"

test -s "$output"
grep -Fq 'href="tests.html"' "$output"
grep -Fq 'href="coverage.html"' "$dir/tests.html"

# Contagem independente, por localização distinta, sem médias de percentuais.
counts=$(awk '
  NR == 1 { next }
  { size[$1] = $2; if ($3 > 0) covered[$1] = 1; split($1, a, ":"); files[a[1]] = 1 }
  END {
    for (block in size) {
      statements += size[block]; blocks++
      if (covered[block]) { hits += size[block]; coveredBlocks++ }
    }
    for (file in files) fileCount++
    printf "%d %d %d %d %d", statements, hits, blocks, coveredBlocks, fileCount
  }
' "$profile")
# A saída contém somente cinco inteiros gerados pelo AWK.
set -- $counts
test "$#" -eq 5
total="$1"
covered="$2"
blocks="$3"
covered_blocks="$4"
files="$5"

if [ "$total" -gt 0 ]; then
  grep -Fq "aria-label=\"Instruções cobertas\" max=\"$total\" value=\"$covered\"" "$output"
fi
actual_files=$(grep -c '<details class="file" data-path=' "$output" || true)
test "$actual_files" -eq "$files"

# Compara os contadores de cada arquivo com os registros do perfil.
temp=$(mktemp -d "${TMPDIR:-/tmp}/dex-coverage-verify.XXXXXX")
trap 'rm -rf "$temp"' EXIT
awk '
  NR == 1 { next }
  { size[$1] = $2; if ($3 > 0) covered[$1] = 1; split($1, a, ":"); fileOf[$1] = a[1] }
  END {
    for (block in size) {
      file = fileOf[block]
      total[file] += size[block]
      if (!covered[block]) { missing[file] += size[block]; gaps[file]++ }
    }
    for (file in total) printf "%s %d %d %d\n", file, total[file], missing[file], gaps[file]
  }
' "$profile" | sort > "$temp/expected"
sed -n 's/.*<details class="file" data-path="\([^"]*\)" data-total="\([0-9]*\)" data-missing="\([0-9]*\)" data-gaps="\([0-9]*\)".*/\1 \2 \3 \4/p' "$output" | sort > "$temp/actual"
diff -u "$temp/expected" "$temp/actual"

warnings=$(grep -c 'Código-fonte indisponível ou incompatível:' "$output" || true)
sources=$(grep -c '<template class="source-template">' "$output" || true)
test "$((sources + warnings))" -eq "$files"
# A partição por funções já foi calculada pelo gerador a partir da AST.
# Só explica a divergência se todas as fontes estiverem disponíveis e a
# subtração dos blocos sem função reproduzir o resumo oficial.
partition=$(sed -n 's/.*<div class="coverage-total" data-unassigned-total="\([0-9]*\)" data-unassigned-covered="\([0-9]*\)">.*/\1 \2/p' "$output")
set -- $partition
if [ "$#" -ne 2 ]; then
  echo 'Partição de cobertura inválida ou ausente no HTML.' >&2
  exit 1
fi
unassigned="$1"
unassigned_covered="$2"
if ! awk -v u="$unassigned" -v h="$unassigned_covered" -v t="$total" -v c="$covered" 'BEGIN {
  exit !(h <= u && h <= c && u-h <= t-c)
}'; then
  echo 'Partição de cobertura inválida: contadores incompatíveis com o perfil.' >&2
  exit 1
fi
native_percentage=$(awk '$1 == "total:" { print $NF }' "$dir/summary.txt")
percentage=$(awk -v c="$covered" -v t="$total" 'BEGIN { if (t) printf "%.1f%%", 100*c/t; else printf "N/A" }')
named_percentage=$(awk -v c="$covered" -v t="$total" -v u="$unassigned" -v h="$unassigned_covered" 'BEGIN {
  if (t > u) printf "%.1f%%", 100*(c-h)/(t-u); else printf "0.0%%"
}')
printf 'Cobertura verificada: %s\n' "$percentage"
if [ "$native_percentage" != "$percentage" ]; then
  printf '  Funções nomeadas (Go): %s\n' "$native_percentage"
fi
if [ "$warnings" -gt 0 ]; then
  if [ "$total" -gt 0 ] && [ "$native_percentage" != "$percentage" ]; then
    printf 'Aviso: não foi possível verificar a divergência entre funções nomeadas e perfil completo; fontes indisponíveis ou incompatíveis.\n' >&2
  fi
elif [ "$native_percentage" != "$named_percentage" ]; then
  printf 'Aviso: divergência não explicada pela partição por funções (Go: %s; esperado: %s).\n' "$native_percentage" "$named_percentage" >&2
elif [ "$unassigned" -gt 0 ] && [ "$native_percentage" != "$percentage" ]; then
  printf '  Nota: instruções fora de funções nomeadas: %s (%s cobertas).\n' "$unassigned" "$unassigned_covered"
fi
printf '  Instruções: %s/%s | Blocos: %s/%s | Arquivos: %s\n' "$covered" "$total" "$covered_blocks" "$blocks" "$files"
if [ "$warnings" -gt 0 ]; then
  printf '  Fontes disponíveis: %s/%s | Avisos: %s\n' "$sources" "$files" "$warnings"
fi
printf 'Cobertura (HTML): %s\n' "$output"

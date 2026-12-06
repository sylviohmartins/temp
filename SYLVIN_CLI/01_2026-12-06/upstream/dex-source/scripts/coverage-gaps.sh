#!/usr/bin/env bash
# Diagnóstico de cobertura por função e bloco distinto do código-fonte.
# Uso: bash scripts/coverage-gaps.sh <perfil> <resumo> <lacunas>
# Não modifica arquivos de produção nem as configurações do shell do usuário.
set -euo pipefail

# Independente do locale da máquina: percentuais e ordenação precisam
# seguir o formato numérico utilizado pelo relatório do Go.
export LC_ALL=C

if [[ $# -ne 3 ]]; then
  printf 'Uso: bash scripts/coverage-gaps.sh <perfil> <resumo> <lacunas>\n' >&2
  exit 2
fi
profile="$1"
report="$2"
details="$3"

if [[ ! -f "$profile" ]]; then
  printf 'Perfil não encontrado: %s\n' "$profile" >&2
  exit 1
fi

# Em execuções com -coverpkg=./... o mesmo bloco pode aparecer em múltiplos
# pacotes de testes. Uma linha com count=0 NÃO é considerada descoberta se
# outra execução cobriu exatamente o mesmo bloco. Consolida pela localização.
{
  echo '=== COBERTURA GLOBAL (GO) ==='
  go tool cover -func="$profile" | awk '$1=="total:" { print $0 }'
  echo
  echo '=== FUNÇÕES ABAIXO DE 100% ==='
  go tool cover -func="$profile" |
    awk '
      $1 != "total:" {
        pct = $NF
        gsub(/%/, "", pct)
        if ((pct+0) < 100)
          printf "%6.1f%% | %s %s\n", pct+0, $1, $2
      }
    ' | LC_ALL=C sort -n
  echo
  echo '=== COBERTURA POR PACOTE (INSTRUÇÕES DISTINTAS) ==='
  awk '
    NR==1 { next }
    {
      size[$1]=$2
      hits[$1]+=$3
      split($1, part, ":")
      file[$1]=part[1]
    }
    END {
      for (block in size) {
        pkg=file[block]
        sub(/\/[^\/]+$/, "", pkg)
        total[pkg]+=size[block]
        if (hits[block]==0) missing[pkg]+=size[block]
      }
      for (pkg in total) {
        uncovered=missing[pkg]
        printf "%6.1f%% | %4d faltantes / %5d | %s\n", (total[pkg] ? 100*(total[pkg]-uncovered)/total[pkg] : 0), uncovered, total[pkg], pkg
      }
    }
  ' "$profile" | LC_ALL=C sort -n
  echo
  echo '=== ARQUIVOS COM INSTRUÇÕES DESCOBERTAS (BLOCOS DISTINTOS) ==='
  awk '
    NR==1 { next }
    {
      block=$1
      split(block, a, ":")
      file=a[1]
      size[block]=$2
      hits[block]+=$3
      fileOf[block]=file
    }
    END {
      for (block in size) {
        file=fileOf[block]
        total[file]+=size[block]
        if (hits[block]==0) missing[file]+=size[block]
      }
      for (file in missing)
        if (missing[file]>0)
          printf "%6d / %6d | %s\n", missing[file], total[file], file
    }
  ' "$profile" | LC_ALL=C sort -k1,1nr | sed -n '1,80p'
  echo
  echo '=== MAIORES BLOCOS EFETIVAMENTE DESCOBERTOS (SEM DUPLICAÇÃO) ==='
  awk '
    NR==1 { next }
    {
      size[$1]=$2
      hits[$1]+=$3
    }
    END {
      for (block in size)
        if (hits[block]==0)
          printf "%5d | %s\n",size[block],block
    }
  ' "$profile" | LC_ALL=C sort -k1,1nr | sed -n '1,100p'
  echo
  echo '=== TOTAL DE BLOCOS E INSTRUÇÕES DISTINTAS ==='
  awk '
    NR==1 { next }
    { size[$1]=$2; hits[$1]+=$3 }
    END {
      for (b in size) {
        blocks++
        total+=size[b]
        if (hits[b]==0) { missingBlocks++; missing+=size[b] }
      }
      printf "Blocos distintos: %d\nBlocos descobertos: %d\nInstruções distintas: %d\nInstruções descobertas: %d\n",blocks,missingBlocks,total,missing
    }
  ' "$profile"
} > "$report"

# O relatório completo permanece no disco; não despejar milhares de linhas
# no log do GitLab, pois isso aumenta o ruído e o custo de processamento.
printf 'Diagnóstico de cobertura: %s\n' "$report"

# O perfil de -coverpkg=./... repete os mesmos blocos em pacotes de teste
# distintos. Um bloco só está descoberto se a soma de hits em TODAS as
# ocorrências for zero. O layout real do coverprofile é: intervalo N hits.
# Portanto, N fica na coluna 2 e hits na coluna 3 (não existe coluna 4).
if [[ -n "$details" ]]; then
  awk '
    NR==1 { next }
    { size[$1]=$2; hits[$1]+=$3 }
    END {
      for (block in size)
        if (hits[block]==0)
          printf "%s %d\n", block, size[block]
    }
  ' "$profile" | LC_ALL=C sort -k1,1 > "$details"
  printf 'Blocos não cobertos: %s\n' "$(wc -l < "$details")"
  printf 'Lacunas de cobertura: %s\n' "$details"
fi

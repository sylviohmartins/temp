#!/usr/bin/env bash
# Identifica fontes, fixtures e entradas de build sem depender do índice Git.
set -euo pipefail
export LC_ALL=C

if command -v sha256sum >/dev/null 2>&1; then
  hash=(sha256sum)
else
  hash=(shasum -a 256)
fi

# Não segue links nem percorre diretórios de dependências, caches ou relatórios.
# Inclui arquivos novos e modificados nas áreas usadas pelas suítes atuais.
roots=(cmd internal schemas tests testdata scripts)
for dir in "${roots[@]}"; do
  if [[ ! -d "$dir" || -L "$dir" ]]; then
    printf 'Diretório de identidade inválido: %s\n' "$dir" >&2
    exit 1
  fi
done

digest=$(
  {
    for file in ./*.go ./go.mod ./go.sum ./VERSION ./.mise.toml; do
      if [[ ! -f "$file" || -L "$file" ]]; then
        printf 'Entrada de identidade inválida: %s\n' "$file" >&2
        exit 1
      fi
      "${hash[@]}" "$file" || exit 1
    done
    # BusyBox find pode omitir a execução de -exec ... {} + sob -o.
    # -print0/xargs mantém o processamento em lote e preserva nomes especiais.
    find "${roots[@]}" \
      \( -type d \( -name '.*' -o -name node_modules -o -name vendor -o -name reports -o -name __pycache__ \) -prune \) -o \
      \( -type f \( -name '*.go' -o -name '*.json' -o -name '*.yaml' -o -name '*.yml' \
        -o -name '*.html' -o -name '*.css' -o -name '*.js' -o -name '*.sh' \) \
        -print0 \) | xargs -0 -r "${hash[@]}"
  } | sort | "${hash[@]}"
)
printf '%s\n' "${digest%% *}"

#!/bin/sh
set -eu

# Os contêineres do CI já trazem Go, Bun ou GoReleaser nas versões fixadas.
# Instala somente o executor de tarefas, sem reinstalar os toolchains.
: "${CI_PROJECT_DIR:?Diretório do projeto não informado.}"

install_dir="$CI_PROJECT_DIR/.cache/mise/bin"
binary="$install_dir/mise"
version="v2026.10.4"

if [ ! -x "$binary" ]; then
  mkdir -p "$install_dir"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL https://mise.run |
      MISE_VERSION="$version" MISE_INSTALL_PATH="$binary" sh
  elif command -v wget >/dev/null 2>&1; then
    wget -qO - https://mise.run |
      MISE_VERSION="$version" MISE_INSTALL_PATH="$binary" sh
  else
    echo "curl ou wget é necessário para instalar o mise no runner." >&2
    exit 127
  fi
fi

test -x "$binary"
"$binary" --version

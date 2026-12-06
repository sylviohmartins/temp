#!/bin/sh
set -eu

: "${CI_COMMIT_TAG:?Tag da release não informada.}"
: "${CI_COMMIT_SHA:?Commit da release não informado.}"
: "${CI_DEFAULT_BRANCH:?Branch padrão não informada.}"
: "${CI_COMMIT_REF_PROTECTED:?Proteção da tag não informada.}"

[ "$CI_COMMIT_REF_PROTECTED" = "true" ] || {
  echo "Release rejeitada: a tag não está protegida." >&2
  exit 1
}

[ "$(cat VERSION)" = "$CI_COMMIT_TAG" ] || {
  echo "Release rejeitada: VERSION não corresponde à tag." >&2
  exit 1
}

git check-ref-format --branch "$CI_DEFAULT_BRANCH" >/dev/null || {
  echo "Release rejeitada: nome de branch padrão inválido." >&2
  exit 1
}

head=$(git rev-parse --verify HEAD)
[ "$head" = "$CI_COMMIT_SHA" ] || {
  echo "Release rejeitada: o commit do checkout difere do pipeline." >&2
  exit 1
}

tag_commit=$(git rev-parse --verify "refs/tags/$CI_COMMIT_TAG^{commit}") || {
  echo "Release rejeitada: a tag não está disponível neste checkout." >&2
  exit 1
}
[ "$tag_commit" = "$CI_COMMIT_SHA" ] || {
  echo "Release rejeitada: a tag não aponta para o commit do pipeline." >&2
  exit 1
}

# Busca a branch remota atual, sem aceitar um origin/main local desatualizado.
# GIT_DEPTH=0 nos jobs de release garante histórico suficiente para a comparação.
GIT_TERMINAL_PROMPT=0 git fetch --no-tags origin "refs/heads/$CI_DEFAULT_BRANCH" || {
  echo "Release rejeitada: não foi possível consultar a branch padrão no remoto." >&2
  exit 1
}

if ! git merge-base --is-ancestor "$CI_COMMIT_SHA" FETCH_HEAD; then
  echo "Release rejeitada: a tag não aponta para um commit integrado à $CI_DEFAULT_BRANCH." >&2
  exit 1
fi

echo "Origem da release validada: $CI_COMMIT_TAG · $CI_DEFAULT_BRANCH"

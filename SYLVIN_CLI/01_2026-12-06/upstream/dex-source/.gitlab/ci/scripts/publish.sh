#!/bin/sh
set -eu

: "$CI_JOB_TOKEN"
: "$CI_API_V4_URL"
: "$CI_PROJECT_ID"
: "$CI_COMMIT_TAG"
: "$CI_COMMIT_REF_PROTECTED"
test -n "$CI_JOB_TOKEN"
sh "$(dirname "$0")/check-release-ref.sh"

test -s dist/checksums.txt

set -- dist/*.tar.gz
[ "$#" -eq 2 ] && [ -f "$1" ] && [ -f "$2" ] || {
  echo "Esperados dois pacotes Linux no diretório dist." >&2
  exit 1
}

(cd dist && sha256sum -c checksums.txt)

package_url="$CI_API_V4_URL/projects/$CI_PROJECT_ID/packages/generic/dex/$CI_COMMIT_TAG"
release_url="$CI_API_V4_URL/projects/$CI_PROJECT_ID/releases/$CI_COMMIT_TAG"

check_absent() {
  status=$(curl --silent --show-error --output /dev/null --write-out '%{http_code}' \
    --header "JOB-TOKEN: $CI_JOB_TOKEN" "$1")
  case "$status" in
    404) ;;
    200) echo "Versão já publicada: $1" >&2; exit 1 ;;
    *) echo "Não foi possível verificar $1 (HTTP $status)." >&2; exit 1 ;;
  esac
}

check_absent "$release_url"
for file in "$@" dist/checksums.txt; do
  check_absent "$package_url/$(basename "$file")"
done

for file in "$@" dist/checksums.txt; do
  name=$(basename "$file")
  curl --fail-with-body --silent --show-error \
    --request PUT \
    --header "JOB-TOKEN: $CI_JOB_TOKEN" \
    --upload-file "$file" "$package_url/$name" > /dev/null
  printf 'Publicado: %s\n' "$name"
done

mkdir -p reports/release
for file in "$@" dist/checksums.txt; do basename "$file"; done |
  jq -R -s --arg base "$package_url" 'split("\n") | map(select(length > 0) | {name: ., url: ($base + "/" + .), link_type: "package"})' > reports/release/links.json

jq -n --arg tag "$CI_COMMIT_TAG" --slurpfile links reports/release/links.json \
  '{name: ("Dex CLI " + $tag), tag_name: $tag, description: ("Binários Linux e checksums da versão " + $tag + "."), assets: {links: $links[0]}}' > reports/release/release.json

curl --fail-with-body --silent --show-error \
  --request POST \
  --header "JOB-TOKEN: $CI_JOB_TOKEN" \
  --header "Content-Type: application/json" \
  --data @reports/release/release.json \
  "$CI_API_V4_URL/projects/$CI_PROJECT_ID/releases" > /dev/null

printf 'Release criada: %s/-/releases/%s\n' "$CI_PROJECT_URL" "$CI_COMMIT_TAG"

#!/usr/bin/env bash
# @@License : WTFPL
# Rebuild the embedded catalog from the checked-in, pre-rendered source corpus.
set -Eeo pipefail

PROJECT_DIR=$(git rev-parse --show-toplevel)
cd "$PROJECT_DIR"

INTERNAL_NAME=$(awk -F': *' '$1 == "internal_name" { print $2; exit }' IDEA.md)
PROJECT_ORG=$(awk -F': *' '$1 == "internal_org" { print $2; exit }' IDEA.md)
PROJECT_NAME=${PROJECT_DIR##*/}
DOCKER_NAME_SUFFIX=$(head -c6 /dev/urandom | od -An -tx1 | tr -d ' \n' | cut -c1-8)
if [[ -z "$INTERNAL_NAME" || -z "$PROJECT_ORG" ]]; then
  printf 'catalog build: internal_name and internal_org must be set in IDEA.md\n' >&2
  exit 1
fi

SOURCE_ROOT=${1:-src/data/man}
OUTPUT=${2:-src/server/data/manpages.db}
SOURCE_ROOT=$(realpath -e -- "$SOURCE_ROOT")
OUTPUT=$(realpath -m -- "$OUTPUT")
TEMP_ROOT=${TMPDIR:-$HOME/.local/tmp}/$PROJECT_ORG/$INTERNAL_NAME
mkdir -p "$TEMP_ROOT/runs"
BUILD_DIR=$(mktemp -d "$TEMP_ROOT/runs/catalog-build-XXXXXX")
OUTPUT_TMP=""
# Remove only the temporary database and replacement file created by this run.
__cleanup() {
  rm -rf -- "$BUILD_DIR"
  if [[ -n "$OUTPUT_TMP" ]]; then
    rm -f -- "$OUTPUT_TMP"
  fi
}
trap __cleanup EXIT

shopt -s nullglob
platform_dirs=("$SOURCE_ROOT"/*)
if ((${#platform_dirs[@]} == 0)); then
  printf 'catalog build: no platform sources found in %s\n' "$SOURCE_ROOT" >&2
  exit 1
fi

platform_names=()
for source in "${platform_dirs[@]}"; do
  [[ -d "$source" ]] || continue
  platform=${source##*/}
  [[ "$platform" == "_shared" || "$platform" == "_sources" ]] && continue
  platform_names+=("$platform")
done
if ((${#platform_names[@]} == 0)); then
  printf 'catalog build: no platform source directories found in %s\n' "$SOURCE_ROOT" >&2
  exit 1
fi

make -C "$PROJECT_DIR" build PLATFORMS= BINDIR="$TEMP_ROOT/go/bin"

docker run --rm \
  --name "$PROJECT_NAME-$DOCKER_NAME_SUFFIX" \
  --memory="${DOCKER_MEM:-4g}" \
  --cpus="${DOCKER_CPUS:-2}" \
  -v "$PROJECT_DIR:/workspace:ro" \
  -v "$TEMP_ROOT/go/bin:/binaries:ro" \
  -v "$SOURCE_ROOT:/catalog-source:ro" \
  -v "$BUILD_DIR:/catalog" \
  -w /workspace \
  -e SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-0}" \
  casjaysdev/go:latest sh -c '
    set -eu
    loader=/binaries/catalog-loader
    for platform in "$@"; do
      source="/catalog-source/$platform"
      printf "Importing %s catalog pages from %s\n" "$platform" "$source"
      "$loader" --db /catalog/manpages.db --source "$source" --platform "$platform"
    done
    "$loader" --db /catalog/manpages.db --compact-only
    "$loader" --db /catalog/manpages.db --verify-only
  ' sh "${platform_names[@]}"
OUTPUT_PARENT=${OUTPUT%/*}
[[ -n "$OUTPUT_PARENT" ]] || OUTPUT_PARENT=/
mkdir -p "$OUTPUT_PARENT"
OUTPUT_TMP="$OUTPUT.tmp.$$"
cp -- "$BUILD_DIR/manpages.db" "$OUTPUT_TMP"
mv -f -- "$OUTPUT_TMP" "$OUTPUT"
printf 'Catalog built and verified: %s\n' "$OUTPUT"

#!/bin/sh
# @@License : WTFPL
# Download OpenBSD man pages from official release archives
set -e

OUTPUT_DIR="${1:-/app/src/data/man}"
SCRIPT_DIR=$(CDPATH='' cd -- "${0%/*}" && pwd)
PROJECT_DIR=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
INTERNAL_NAME=$(awk -F': *' '$1 == "internal_name" { print $2; exit }' "$PROJECT_DIR/IDEA.md")
PROJECT_ORG=$(awk -F': *' '$1 == "internal_org" { print $2; exit }' "$PROJECT_DIR/IDEA.md")
if [ -z "$INTERNAL_NAME" ] || [ -z "$PROJECT_ORG" ]; then
  echo "Project INTERNAL_NAME and PROJECT_ORG must be set in IDEA.md" >&2
  exit 1
fi
TEMP_ROOT="${TMPDIR:-$HOME/.local/tmp}/$PROJECT_ORG/$INTERNAL_NAME/runs"
mkdir -p "$TEMP_ROOT"
TEMP_DIR=$(mktemp -d "$TEMP_ROOT/$INTERNAL_NAME-XXXXXX")
trap 'rm -rf -- "${TEMP_DIR:?}"' EXIT
__manifest_field() {
  awk -F '\t' -v id="$1" -v column="$2" '$1 == id { print $column; found=1; exit } END { if (!found) exit 1 }' "$SCRIPT_DIR/catalog-sources.tsv"
}

mkdir -p "$OUTPUT_DIR/_shared"
mkdir -p "$OUTPUT_DIR/openbsd"

echo "=== Downloading OpenBSD man pages ==="

# OpenBSD stable manual set
OPENBSD_VERSION=$(__manifest_field openbsd_man 3)
OPENBSD_URL=$(__manifest_field openbsd_man 4)
OPENBSD_CHECKSUM_ALGORITHM=$(__manifest_field openbsd_man 6)
OPENBSD_CHECKSUM=$(__manifest_field openbsd_man 7)
echo "Downloading OpenBSD ${OPENBSD_VERSION} man set..."
curl -L --progress-bar "$OPENBSD_URL" -o "$TEMP_DIR/man.tgz"
if [ "$OPENBSD_CHECKSUM_ALGORITHM" != sha256 ]; then
  echo "Unsupported OpenBSD checksum algorithm: $OPENBSD_CHECKSUM_ALGORITHM" >&2
  exit 1
fi
printf '%s  %s\n' "$OPENBSD_CHECKSUM" "$TEMP_DIR/man.tgz" | sha256sum --check --status

echo "Extracting man pages..."
cd "$TEMP_DIR" || exit 1
# OpenBSD uses a different archive format - try multiple approaches
gzip -dc man.tgz 2>/dev/null | tar -xf - 2>/dev/null || tar -xzf man.tgz 2>/dev/null || tar -xf man.tgz 2>/dev/null || true

echo "Processing man pages..."
for section in 1 2 3 4 5 6 7 8 9; do
  mkdir -p "$OUTPUT_DIR/openbsd/$section"

  srcdir="$TEMP_DIR/usr/share/man/man$section"
  [ -d "$srcdir" ] || continue

  for file in "$srcdir"/*; do
    [ -f "$file" ] || continue

    name=${file##*/}
    name=${name%.gz}
    name=${name%."$section"}

    case "$file" in
      *.gz)
        text=$(zcat "$file" 2>/dev/null | groff -man -Tutf8 -P-c 2>/dev/null) || continue
        ;;
      *)
        text=$(groff -man -Tutf8 -P-c "$file" 2>/dev/null) || continue
        ;;
    esac

    [ -z "$text" ] && continue

    hash=$(printf '%s' "$text" | sha256sum | cut -c1-16)
    shared="$OUTPUT_DIR/_shared/$hash"

    if [ ! -f "$shared" ]; then
      printf '%s\n' "$text" >"$shared"
    fi

    target="$OUTPUT_DIR/openbsd/$section/$name"
    rm -f "$target"
    ln -s "../../_shared/$hash" "$target"
  done

  count=$(find "$OUTPUT_DIR/openbsd/$section" -mindepth 1 -maxdepth 1 | wc -l)
  [ "$count" -gt 0 ] && echo "Section $section: $count pages"
done

echo ""
echo "=== Summary ==="
total=$(find "$OUTPUT_DIR/openbsd" -type l 2>/dev/null | wc -l)
echo "Total OpenBSD pages: $total"

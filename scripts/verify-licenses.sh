#!/bin/bash
# @@License : WTFPL
# scripts/verify-licenses.sh
#
# License compliance check for casman dependencies.
# Fails build if any GPL/AGPL/LGPL dependency is detected.
# See AI.md PART 2 for license policy.

set -Eeuo pipefail

SCRIPT_DIR=$(CDPATH='' cd -- "${0%/*}" && pwd)
PROJECT_DIR=$(git -C "$SCRIPT_DIR/.." rev-parse --show-toplevel)
PROJECT_ORG=$(awk -F': *' '$1 == "internal_org" { print $2; exit }' "$PROJECT_DIR/IDEA.md")
INTERNAL_NAME=$(awk -F': *' '$1 == "internal_name" { print $2; exit }' "$PROJECT_DIR/IDEA.md")
if [[ -z "$PROJECT_ORG" || -z "$INTERNAL_NAME" ]]; then
  printf 'ERROR: internal_org and internal_name must be set in IDEA.md\n' >&2
  exit 78
fi

if ! command -v go-licenses >/dev/null 2>&1; then
  printf 'ERROR: go-licenses not found; run this script inside casjaysdev/go:latest\n' >&2
  exit 69
fi

cd "$PROJECT_DIR"
echo "Scanning shipped dependencies..."
IGNORE_ARGS=()
OVERRIDE_ROWS=()
OVERRIDE_FILE=.github/license-overrides.txt
if [[ -f "$OVERRIDE_FILE" ]]; then
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" =~ ^[[:space:]]*# || "$line" =~ ^[[:space:]]*$ ]] && continue
    read -r module license reviewer_note <<<"$line"
    if [[ -z "$module" || -z "$license" || -z "$reviewer_note" || "$module" == *,* || "$license" == *,* ]]; then
      printf 'ERROR: invalid license override record in %s\n' "$OVERRIDE_FILE" >&2
      exit 65
    fi
    IGNORE_ARGS+=(--ignore "$module")
    OVERRIDE_ROWS+=("$module,$license")
  done <"$OVERRIDE_FILE"
fi

licenses=$(go-licenses csv ./src/... "${IGNORE_ARGS[@]}")
for row in "${OVERRIDE_ROWS[@]}"; do
  licenses+=$'\n'"$row"
done
if grep -iE -- '(^|,)(unknown|noassertion)(,|$)' <<<"$licenses"; then
  printf 'ERROR: dependency license is unknown; review its exact license or replace the dependency\n' >&2
  exit 1
fi
if grep -iE -- 'GPL|AGPL|LGPL' <<<"$licenses"; then
  printf 'ERROR: copyleft license detected in shipped dependencies\n' >&2
  printf 'Remove the dependency or obtain and document an approved exception.\n' >&2
  exit 1
fi

echo "All shipped dependency licenses are compatible"

__verify_license_attribution() {
  local report="$1" line package license source_url scanned_license table_license
  local in_table=false project_module
  local -A license_table=()

  project_module=$(sed -n 's/^module[[:space:]]\+//p' "$PROJECT_DIR/go.mod" | head -n1)
  if [[ -z "$project_module" ]]; then
    printf 'ERROR: could not read the Go module path from go.mod\n' >&2
    return 78
  fi

  while IFS= read -r line; do
    if [[ "$line" == '| Library | Version | License | Copyright |' ]]; then
      in_table=true
      continue
    fi
    [[ "$in_table" == true ]] || continue
    [[ "$line" == \|* ]] || break
    [[ "$line" == '|---------|'* ]] && continue

    IFS='|' read -r _ package _ license _ _ <<<"$line"
    package=${package#"${package%%[![:space:]]*}"}
    package=${package%"${package##*[![:space:]]}"}
    license=${license#"${license%%[![:space:]]*}"}
    license=${license%"${license##*[![:space:]]}"}
    [[ -n "$package" && -n "$license" ]] || continue
    license_table["$package"]=$license
  done <"$PROJECT_DIR/LICENSE.md"

  while IFS=, read -r package source_url scanned_license _; do
    package=${package//$'\r'/}
    scanned_license=${scanned_license//$'\r'/}
    [[ -n "$package" ]] || continue
    if [[ -z "$scanned_license" ]]; then
      scanned_license=$source_url
    fi
    [[ "$package" == "$project_module" || "$package" == "$project_module/"* ]] && continue

    table_license=${license_table["$package"]-}
    if [[ -z "$table_license" ]]; then
      printf 'ERROR: LICENSE.md has no attribution row for shipped package %s\n' "$package" >&2
      return 1
    fi

    table_license=${table_license//[[:space:]]/}
    case ";$table_license;" in
      *";$scanned_license;"*) ;;
      *)
        printf 'ERROR: LICENSE.md license for %s is %s; scanner reports %s\n' "$package" "${license_table[$package]}" "$scanned_license" >&2
        return 1
        ;;
    esac
  done <"$report"

  printf 'All shipped packages have matching LICENSE.md attribution rows\n'
}

TEMP_ROOT=${TMPDIR:-$HOME/.local/tmp}/$PROJECT_ORG/$INTERNAL_NAME/runs
mkdir -p "$TEMP_ROOT"
LICDIR=$(mktemp -d "$TEMP_ROOT/$INTERNAL_NAME-XXXXXX")
chmod 0700 "$LICDIR"
__cleanup() {
  local status=$?
  rm -rf -- "$LICDIR"
  return "$status"
}
trap __cleanup EXIT INT TERM

echo "Generating a temporary license report..."
printf '%s\n' "$licenses" >"$LICDIR/licenses.csv"
__verify_license_attribution "$LICDIR/licenses.csv"
go-licenses save ./src/... "${IGNORE_ARGS[@]}" --save_path="$LICDIR/third_party_licenses"

echo "License report generated (the temporary report is removed on exit):"
cat "$LICDIR/licenses.csv"
echo ""
echo "Update LICENSE.md with any new dependency licenses."

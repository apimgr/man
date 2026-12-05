#!/usr/bin/env bash
# @@License : WTFPL
# Import license-reviewed FreeBSD, OpenBSD, and NetBSD manual sources.
set -Eeo pipefail

SCRIPT_DIR=$(CDPATH='' cd -- "${0%/*}" && pwd)
OUTPUT_DIR=${1:-}
for source_id in freebsd_src openbsd_man netbsd_man; do
  if [[ -n "$OUTPUT_DIR" ]]; then
    "$SCRIPT_DIR/download_project_manpages.sh" "$source_id" "$OUTPUT_DIR"
  else
    "$SCRIPT_DIR/download_project_manpages.sh" "$source_id"
  fi
done

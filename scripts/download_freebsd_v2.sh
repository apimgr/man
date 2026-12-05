#!/bin/sh
# @@License : WTFPL
# Compatibility entry point for the license-reviewed FreeBSD source importer.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ "$#" -gt 0 ]; then
  exec "$SCRIPT_DIR/download_project_manpages.sh" freebsd_src "$1"
fi
exec "$SCRIPT_DIR/download_project_manpages.sh" freebsd_src

#!/bin/sh
# @@License : WTFPL
# Import license-reviewed FreeBSD manuals from the pinned source archive.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ "$#" -gt 0 ]; then
  exec "$SCRIPT_DIR/download_project_manpages.sh" freebsd_src "$1"
fi
exec "$SCRIPT_DIR/download_project_manpages.sh" freebsd_src

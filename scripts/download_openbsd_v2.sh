#!/bin/sh
# @@License : WTFPL
# Import license-reviewed OpenBSD manuals from the pinned official archive.
set -eu

SCRIPT_DIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ "$#" -gt 0 ]; then
  exec "$SCRIPT_DIR/download_project_manpages.sh" openbsd_man "$1"
fi
exec "$SCRIPT_DIR/download_project_manpages.sh" openbsd_man

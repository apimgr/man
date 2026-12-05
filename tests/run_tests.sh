#!/usr/bin/env bash
# @@License : WTFPL
set -eo pipefail

# Run the basic binary-validation tier. Full OS lifecycle checks are explicit
# and run separately through tests/incus.sh.
if ! command -v docker >/dev/null 2>&1; then
  printf '%s\n' "ERROR: Docker is required for the basic test tier" >&2
  exit 69
fi

SCRIPT_DIR=${0%/*}
[ "$SCRIPT_DIR" != "$0" ] || SCRIPT_DIR=.
exec "$SCRIPT_DIR/docker.sh"

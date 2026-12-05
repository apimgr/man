#!/bin/sh
# @@License : WTFPL
# Prevent unverified Apple manual imports until per-file terms are established.
set -eu

printf '%s\n' 'ERROR: Apple manual sources remain excluded because per-file redistribution terms and notices have not been established; no pages were written.' >&2
exit 69

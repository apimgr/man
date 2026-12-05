#!/usr/bin/env bash
# @@License : WTFPL
set -Eeo pipefail

SCRIPT_DIR=$(CDPATH='' cd -- "${0%/*}" && pwd)
PROJECT_DIR=$(CDPATH='' cd -- "$SCRIPT_DIR/.." && pwd)
# shellcheck source=./scripts/catalog_license.sh
source "$SCRIPT_DIR/catalog_license.sh"

for license in \
  MIT MIT-0 BSD-2-Clause BSD-3-Clause BSD-4-Clause-UC ISC 0BSD Zlib \
  Apache-2.0 CC0-1.0 EUPL-1.2 GPL-1.0-or-later GPL-2.0-only \
  GPL-2.0-or-later GPL-3.0-or-later LGPL-2.1-or-later GFDL-1.3-or-later \
  Linux-man-pages-copyleft Linux-man-pages-copyleft-var \
  Linux-man-pages-copyleft-2-para; do
  if ! __license_is_compatible "$license"; then
    printf 'expected SPDX license %s to be allowed\n' "$license" >&2
    exit 1
  fi
done

for license in '' NOASSERTION 'MIT OR GPL-3.0-only' 'BSD-3-Clause AND GPL-2.0-only' LicenseRef-unknown 'Public Domain'; do
  if __license_is_compatible "$license"; then
    printf 'expected SPDX license %s to be rejected\n' "${license:-<empty>}" >&2
    exit 1
  fi
done

INTERNAL_NAME=$(awk -F ': *' '$1 == "internal_name" { print $2; exit }' "$PROJECT_DIR/IDEA.md")
PROJECT_ORG=$(awk -F ': *' '$1 == "internal_org" { print $2; exit }' "$PROJECT_DIR/IDEA.md")
if [ -z "$INTERNAL_NAME" ] || [ -z "$PROJECT_ORG" ]; then
  printf 'ERROR: internal_name and internal_org must be set in IDEA.md\n' >&2
  exit 1
fi
TEMP_ROOT=${TMPDIR:-$HOME/.local/tmp}/$PROJECT_ORG/$INTERNAL_NAME/runs
mkdir -p "$TEMP_ROOT"
WORK_DIR=$(mktemp -d "$TEMP_ROOT/$INTERNAL_NAME-XXXXXX")
chmod 700 "$WORK_DIR"
trap 'rm -rf -- "$WORK_DIR"' EXIT

printf '%s\n' '." SPDX-License-Identifier: MIT' >"$WORK_DIR/page.1"
printf '%s\n' '/* SPDX-License-Identifier: GPL-3.0-only */' >"$WORK_DIR/page.1.gz.source"
gzip -c "$WORK_DIR/page.1.gz.source" >"$WORK_DIR/page.1.gz"
bzip2 -c "$WORK_DIR/page.1.gz.source" >"$WORK_DIR/page.1.bz2"
if command -v xz >/dev/null 2>&1; then
  xz -c "$WORK_DIR/page.1.gz.source" >"$WORK_DIR/page.1.xz"
fi
printf '%s\n' 'A page without an SPDX marker.' >"$WORK_DIR/page.2"
cat >"$WORK_DIR/bsd2.1" <<'EOF'
.\" Copyright (c) 2026 Example Author
.\"
.\" Redistribution and use in source and binary forms, with or without
.\" modification, are permitted provided that the following conditions
.\" are met:
.\" 1. Redistributions of source code must retain the above copyright
.\"    notice, this list of conditions and the following disclaimer.
.\" 2. Redistributions in binary form must reproduce the above copyright
.\"    notice, this list of conditions and the following disclaimer in the
.\"    documentation and/or other materials provided with the distribution.
.\"
.\" THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDER AS IS AND ANY EXPRESS
.\" OR IMPLIED WARRANTIES. IN NO EVENT SHALL THE COPYRIGHT HOLDER BE LIABLE.
EOF
{
  cat -- "$WORK_DIR/bsd2.1"
  awk 'BEGIN { for (i = 0; i < 10000; i++) print ".SH trailing section" }'
} >"$WORK_DIR/long-bsd2.1"
cat >"$WORK_DIR/bsd3.1" <<'EOF'
.\" Copyright (c) 2026 Example Author
.\"
.\" Redistribution and use in source and binary forms, with or without
.\" modification, are permitted provided that the following conditions
.\" are met:
.\" 1. Redistributions of source code must retain the above copyright
.\"    notice, this list of conditions and the following disclaimer.
.\" 2. Redistributions in binary form must reproduce the above copyright
.\"    notice, this list of conditions and the following disclaimer in the
.\"    documentation and/or other materials provided with the distribution.
.\" 3. Neither the name of the University nor the names of its contributors
.\"    may be used to endorse or promote products derived from this software
.\"    without specific prior written permission.
.\"
.\" THIS SOFTWARE IS PROVIDED BY THE REGENTS AND CONTRIBUTORS AS IS AND ANY EXPRESS
.\" OR IMPLIED WARRANTIES. IN NO EVENT SHALL THE REGENTS BE LIABLE.
EOF
cat >"$WORK_DIR/bsd4.1" <<'EOF'
.\" Copyright (c) 2026 Example Author
.\"
.\" Redistribution and use in source and binary forms, with or without
.\" modification, are permitted provided that the following conditions
.\" are met:
.\" 1. Redistributions of source code must retain the above copyright
.\" 2. Redistributions in binary form must reproduce the above copyright
.\" 3. All advertising materials mentioning features or use of this software
.\"    must display the following acknowledgement:
.\" 4. Neither the name of the project nor contributors may be used to
.\"    endorse or promote products derived from this software.
.\"
.\" THIS SOFTWARE IS PROVIDED AS IS AND ANY EXPRESS OR IMPLIED WARRANTIES.
.\" IN NO EVENT SHALL THE COPYRIGHT HOLDER BE LIABLE.
EOF
cat >"$WORK_DIR/gnu.1" <<'EOF'
.SH COPYRIGHT
Copyright \\(co 2026 Free Software Foundation, Inc.
License GPLv3+: GNU GPL version 3 or later <https://gnu.org/licenses/gpl.html>.
.br
This is free software: you are free to change and redistribute it.
There is NO WARRANTY, to the extent permitted by law.
.SH "SEE ALSO"
unrelated GPL-3.0-only text cannot alter the page license.
EOF
cat >"$WORK_DIR/gnu-incomplete.1" <<'EOF'
.SH COPYRIGHT
Copyright (c) 2026 Free Software Foundation, Inc.
License GPLv3+: GNU GPL version 3 or later.
This software is provided without a redistribution grant.
.SH "SEE ALSO"
EOF
mkdir -p "$WORK_DIR/roff"
printf '%s\n' '.TH TEST 1' '.so shared.1' >"$WORK_DIR/roff/main.1"
printf '%s\n' '.\\" SPDX-License-Identifier: GPL-3.0-or-later' '.SH NAME' >"$WORK_DIR/roff/shared.1"
printf '%s\n' '.\\" SPDX-License-Identifier: MIT' '.SH NAME' >"$WORK_DIR/roff/mismatch.1"
printf '%s\n' '.so mismatch.1' >"$WORK_DIR/roff/mismatch-main.1"
printf '%s\n' '.so ../../../../etc/passwd' >"$WORK_DIR/roff/outside-main.1"

if [ "$(__extract_source_license "$WORK_DIR/page.1")" != MIT ]; then
  printf 'failed to extract SPDX license from plain roff source\n' >&2
  exit 1
fi
if [ "$(__extract_source_license "$WORK_DIR/page.1.gz")" != GPL-3.0-only ]; then
  printf 'failed to extract SPDX license from compressed roff source\n' >&2
  exit 1
fi
if [ "$(__extract_source_license "$WORK_DIR/page.1.bz2")" != GPL-3.0-only ]; then
  printf 'failed to extract SPDX license from bzip2-compressed roff source\n' >&2
  exit 1
fi
if command -v xz >/dev/null 2>&1; then
  if [ "$(__extract_source_license "$WORK_DIR/page.1.xz")" != GPL-3.0-only ]; then
    printf 'failed to extract SPDX license from xz-compressed roff source\n' >&2
    exit 1
  fi
fi
if [ -n "$(__extract_source_license "$WORK_DIR/page.2")" ]; then
  printf 'unexpected SPDX license on a source without a marker\n' >&2
  exit 1
fi
if [ "$(__extract_page_license "$WORK_DIR/bsd2.1")" != BSD-2-Clause ]; then
  printf 'failed to recognize the complete BSD-2-Clause manual notice\n' >&2
  exit 1
fi
if [ "$(__extract_page_license "$WORK_DIR/long-bsd2.1")" != BSD-2-Clause ]; then
  printf 'failed to extract a BSD license from a long roff page under pipefail\n' >&2
  exit 1
fi
if [ "$(__extract_page_license "$WORK_DIR/bsd3.1")" != BSD-3-Clause ]; then
  printf 'failed to recognize the complete BSD-3-Clause manual notice\n' >&2
  exit 1
fi
if [ -n "$(__extract_page_license "$WORK_DIR/bsd4.1")" ]; then
  printf 'unsupported BSD-4-Clause manual notice was accepted\n' >&2
  exit 1
fi
if [ "$(__extract_page_license "$WORK_DIR/gnu.1")" != GPL-3.0-or-later ]; then
  printf 'failed to recognize GNU generated-manual license statement\n' >&2
  exit 1
fi
if [ -n "$(__extract_page_license "$WORK_DIR/gnu-incomplete.1")" ]; then
  printf 'accepted an incomplete GNU generated-manual license statement\n' >&2
  exit 1
fi
if ! __is_manual_source_path bin/ls/ls.1; then
  printf 'regular native manual source path was rejected\n' >&2
  exit 1
fi
if __is_manual_source_path usr.bin/sed/tests/regress.multitest.out/7.7; then
  printf 'test output path was treated as a manual source\n' >&2
  exit 1
fi
if ! __verify_roff_component_licenses "$WORK_DIR/roff/main.1" GPL-3.0-or-later "$WORK_DIR"; then
  printf 'same-license .so component was rejected\n' >&2
  exit 1
fi
if __verify_roff_component_licenses "$WORK_DIR/roff/mismatch-main.1" GPL-3.0-or-later "$WORK_DIR"; then
  printf 'different-license .so component was accepted\n' >&2
  exit 1
fi
if __verify_roff_component_licenses "$WORK_DIR/roff/outside-main.1" GPL-3.0-or-later "$WORK_DIR"; then
  printf '.so reference outside the source archive was accepted\n' >&2
  exit 1
fi

mkdir -p "$WORK_DIR/scripts"
for script in download_all_manpages.sh download_bsd_manpages.sh \
  download_freebsd_manpages.sh download_freebsd_v2.sh download_openbsd_v2.sh \
  download_netbsd_manpages.sh download_macos_manpages.sh; do
  cp -- "$SCRIPT_DIR/$script" "$WORK_DIR/scripts/$script"
done
cat >"$WORK_DIR/scripts/download_project_manpages.sh" <<'EOF'
#!/bin/sh
printf '%s\n' "$@" >>"$CALL_LOG"
EOF
chmod 700 "$WORK_DIR/scripts/download_project_manpages.sh"
export CALL_LOG="$WORK_DIR/importer-arguments"

bash "$WORK_DIR/scripts/download_all_manpages.sh" linux_manpages
if [ "$(cat -- "$CALL_LOG")" != linux_manpages ]; then
  printf 'download_all_manpages did not route the Linux family through the safe importer\n' >&2
  exit 1
fi
: >"$CALL_LOG"
bash "$WORK_DIR/scripts/download_all_manpages.sh" "$PROJECT_DIR/src/data/man" freebsd
if [ "$(cat -- "$CALL_LOG")" != "$(printf 'freebsd_src\n%s' "$PROJECT_DIR/src/data/man")" ]; then
  printf 'download_all_manpages did not route FreeBSD through the safe importer\n' >&2
  exit 1
fi
: >"$CALL_LOG"
for script in download_freebsd_manpages.sh download_freebsd_v2.sh; do
  sh "$WORK_DIR/scripts/$script"
done
if [ "$(cat -- "$CALL_LOG")" != "$(printf 'freebsd_src\nfreebsd_src')" ]; then
  printf 'FreeBSD compatibility entry points did not use the safe importer\n' >&2
  exit 1
fi
: >"$CALL_LOG"
bash "$WORK_DIR/scripts/download_bsd_manpages.sh"
if [ "$(cat -- "$CALL_LOG")" != "$(printf 'freebsd_src\nopenbsd_man\nnetbsd_man')" ]; then
  printf 'BSD compatibility entry point did not import the three license-reviewed families\n' >&2
  exit 1
fi
: >"$CALL_LOG"
for family in freebsd openbsd netbsd; do
  : >"$CALL_LOG"
  bash "$WORK_DIR/scripts/download_all_manpages.sh" "$family"
  case "$family" in
    freebsd) expected=freebsd_src ;;
    openbsd) expected=openbsd_man ;;
    netbsd) expected=netbsd_man ;;
  esac
  if [ "$(cat -- "$CALL_LOG")" != "$expected" ]; then
    printf '%s family did not route through the safe importer\n' "$family" >&2
    exit 1
  fi
done
for family in debian ubuntu alpine macos; do
  : >"$CALL_LOG"
  if bash "$WORK_DIR/scripts/download_all_manpages.sh" "$family" 2>"$WORK_DIR/unsupported.log"; then
    printf 'unsupported %s family was accepted for import\n' "$family" >&2
    exit 1
  else
    status=$?
    if [ "$status" -ne 69 ] || [ -s "$CALL_LOG" ] ||
      ! grep -q -- 'no pages were written' "$WORK_DIR/unsupported.log"; then
      printf 'unsupported %s family did not fail closed (status=%s)\n' "$family" "$status" >&2
      exit 1
    fi
  fi
done
if sh "$WORK_DIR/scripts/download_macos_manpages.sh" 2>"$WORK_DIR/macos.log"; then
  printf 'legacy macOS downloader did not fail closed\n' >&2
  exit 1
else
  status=$?
  if [ "$status" -ne 69 ] ||
    ! grep -q -- 'per-file redistribution terms' "$WORK_DIR/macos.log"; then
    printf 'legacy macOS downloader returned an unexpected error (status=%s)\n' "$status" >&2
    exit 1
  fi
fi

printf 'Catalog license checks passed.\n'

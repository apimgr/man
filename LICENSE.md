MIT License

Copyright (c) 2025 casapps

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

---

## Third-Party Licenses

This software includes the following third-party libraries:

| Library | Version | License | Copyright |
|---------|---------|---------|-----------|
| github.com/go-chi/chi/v5 | v5.2.0 | MIT | 2015-present Peter Kieltyka, Google Inc. |
| modernc.org/sqlite | v1.44.3 | BSD-3-Clause | 2017 The Sqlite Authors |
| golang.org/x/crypto | v0.31.0 | BSD-3-Clause | 2009 The Go Authors |
| golang.org/x/term | v0.27.0 | BSD-3-Clause | 2009 The Go Authors |
| github.com/charmbracelet/bubbletea | v1.2.4 | MIT | 2020-2024 Charmbracelet Inc. |
| github.com/charmbracelet/bubbles | v0.20.0 | MIT | 2020-2024 Charmbracelet Inc. |
| github.com/charmbracelet/lipgloss | v1.0.0 | MIT | 2021-2024 Charmbracelet Inc. |
| github.com/prometheus/client_golang | v1.20.5 | Apache-2.0 | 2012-2015 Prometheus Authors |
| github.com/oschwald/maxminddb-golang | v1.13.1 | ISC | 2015-2024 Gregory J. Oschwald |
| github.com/go-acme/lego/v4 | v4.35.2 | MIT | 2015-2024 Sebastien Estienne, contributors |
| github.com/jung-kurt/gofpdf | v1.16.2 | MIT | 2017-2019 Kurt Jung, 2017 Jia Hao Lim |
| github.com/bmaupin/go-epub | v1.1.0 | MIT | 2017-2024 Brian Maupin |
| github.com/cretz/bine | v0.2.0 | MIT | 2017-2024 Chad Retz, contributors |
| gopkg.in/yaml.v3 | v3.0.1 | MIT/Apache-2.0 | 2011-2019 Canonical Ltd. |
| github.com/google/uuid | v1.6.0 | BSD-3-Clause | 2009 Google Inc. |
| github.com/robfig/cron/v3 | v3.0.1 | MIT | 2012 Rob Figueiredo |
| github.com/pquerna/otp | v1.4.0 | Apache-2.0 | 2014-2015 Paul Querna |
| github.com/go-webauthn/webauthn | v0.10.0 | BSD-3-Clause | 2019-2024 WebAuthn Authors |
| github.com/golang-jwt/jwt/v5 | v5.2.1 | MIT | 2012 Dave Grijalva |
| github.com/gorilla/sessions | v1.2.2 | BSD-3-Clause | 2012-2023 The Gorilla Authors |
| github.com/gorilla/websocket | v1.5.3 | BSD-2-Clause | 2013-2023 The Gorilla Authors |
| github.com/rs/cors | v1.11.0 | MIT | 2014 Olivier Poitrey |
| golang.org/x/time | v0.5.0 | BSD-3-Clause | 2009 The Go Authors |
| github.com/go-playground/validator/v10 | v10.22.0 | MIT | 2015-2024 Dean Karn |

Full license texts: https://spdx.org/licenses/

### GeoIP database attribution

| Database | Source | License |
|----------|--------|---------|
| ASN and country | iptoasn.com via sapics/ip-location-db | PDDL |
| City | DB-IP via sapics/ip-location-db | CC BY 4.0 |

<a href="https://db-ip.com/">IP Geolocation by DB-IP</a>

### Man-page catalog content

Manual pages remain separate works under the exact license recorded in each
page's `source_license` metadata. Each eligible record carries a
`source_notice_id` that identifies the publisher, pinned version, source URL,
SPDX license reference, retrieval date, and catalog modifications. The source
license IDs and eligible records in the pinned Linux man-pages 6.20, FreeBSD
15.1 source, and DragonFly BSD 6.4.2 imports are:

| Publisher | Version | SPDX license | Records |
|-----------|---------|--------------|---------|
| Linux man-pages project | 6.20 | 0BSD | 1 |
| Linux man-pages project | 6.20 | BSD-2-Clause | 1 |
| Linux man-pages project | 6.20 | BSD-3-Clause | 11 |
| Linux man-pages project | 6.20 | BSD-4-Clause-UC | 45 |
| Linux man-pages project | 6.20 | GPL-1.0-or-later | 100 |
| Linux man-pages project | 6.20 | GPL-2.0-only | 8 |
| Linux man-pages project | 6.20 | GPL-2.0-or-later | 275 |
| Linux man-pages project | 6.20 | GPL-3.0-or-later | 110 |
| Linux man-pages project | 6.20 | Linux-man-pages-copyleft | 938 |
| Linux man-pages project | 6.20 | Linux-man-pages-copyleft-2-para | 1 |
| Linux man-pages project | 6.20 | Linux-man-pages-copyleft-var | 3 |
| Linux man-pages project | 6.20 | MIT | 2 |
| FreeBSD project | 15.1-RELEASE source snapshot | 0BSD | 4 |
| FreeBSD project | 15.1-RELEASE source snapshot | BSD-2-Clause | 2,255 |
| FreeBSD project | 15.1-RELEASE source snapshot | BSD-3-Clause | 866 |
| FreeBSD project | 15.1-RELEASE source snapshot | ISC | 13 |
| DragonFly BSD project | 6.4.2 | BSD-2-Clause | 2 |

These independent works remain under their listed licenses and are not
relicensed under this project's MIT license. Every catalog page retains its
original source and copyright/author notices; its rendered view links to the
raw source, publisher, exact source URL, version, revision, license, retrieval
date, and modifications. `/server/about` lists each source/license notice
actually referenced by the active catalog with its publisher, pinned source,
license reference and basis, retrieval date, and modifications. The SPDX
license texts are embedded in the server binary and displayed with each
referenced notice on `/server/about`. The exact upstream notice files are
preserved under `src/data/man/_sources/`; the embedded license text source and
checksum are documented in `src/server/data/licenses/README.md`. Pages without
established redistribution terms or complete provenance are excluded from the
embedded database.

---

### BSD-3-Clause Notice

Neither the name of the copyright holder nor the names of its contributors
may be used to endorse or promote products derived from this software
without specific prior written permission.

### Linux-man-pages-copyleft

Copyright (c) <year>, <owner>.

Permission is granted to make and distribute verbatim copies of this manual
provided the copyright notice and this permission notice are preserved on all
copies.

Permission is granted to copy and distribute modified versions of this manual
under the conditions for verbatim copying, provided that the entire resulting
derived work is distributed under the terms of a permission notice identical
to this one.

Since the Linux kernel and libraries are constantly changing, this manual page
may be incorrect or out-of-date. The author(s) assume no responsibility for
errors or omissions, or for damages resulting from the use of the information
contained herein. The author(s) may not have taken the same level of care in
the production of this manual, which is licensed free of charge, as they might
when working professionally. Formatted or processed versions of this manual,
if unaccompanied by the source, must acknowledge the copyright and authors of
this work.

### Linux-man-pages-copyleft-var

Permission is granted to make and distribute verbatim copies of this manual
provided the copyright notice and this permission notice are preserved on all
copies.

Permission is granted to copy and distribute modified versions of this manual
under the conditions for verbatim copying, provided that the entire resulting
derived work is distributed under the terms of a permission notice identical
to this one.

Since the Linux kernel and libraries are constantly changing, this manual page
may be incorrect or out-of-date. The author(s) assume no responsibility for
errors or omissions, or for damages resulting from the use of the information
contained herein.

Formatted or processed versions of this manual, if unaccompanied by the source,
must acknowledge the copyright and authors of this work.

### Linux-man-pages-copyleft-2-para

Permission is granted to make and distribute verbatim copies of this manual
provided the copyright notice and this permission notice are preserved on all
copies.

Permission is granted to copy and distribute modified versions of this manual
under the conditions for verbatim copying, provided that the entire resulting
derived work is distributed under the terms of a permission notice identical
to this one.

# Alignment Audit

This file tracks unresolved alignment findings, not the implementation backlog.
AI.md remains authoritative; project work is tracked in TODO.AI.md. Findings
below remain open until checked against their AI.md acceptance criteria, even
when related unit tests or builds pass.

## Open findings

- **Startup, configuration, and logging:** PART 5/8 configuration migration,
  reload, and startup work remains incomplete. Outstanding items include the
  remaining hot-reload categories and custom image pipeline; security-event
  routing and audit ownership/permissions; and verification of every startup
  entry path. See TODO.AI.md PART 5/8 and PART 11 entries.
- **Debug and component contract:** The gallery now covers the documented
  default and explicit sizes for buttons, controls, toggles, tiles, and badges,
  with focused browser checks in both themes and directions. The complete
  PART 6/16 contract remains open: component/style gaps, exhaustive modal and
  state assertions, responsive viewport coverage, contrast/accessibility
  checks, and an axe run are not complete. The recent focused gallery run is
  not full acceptance.
- **CLI configuration and UX:** The documented CLI config sections, complete
  flag/environment precedence and path/profile edge cases, GUI behavior,
  accessibility, and full CLI documentation still need verification.
- **Rate limiting:** Configuration and enforcement are implemented, but the
  complete endpoint-classification, persistence, and backend-failover
  acceptance matrix remains open.
- **Provider CI:** Five provider configurations and local YAML, actionlint, and
  pin-policy checks exist. Full provider parity and execution on the target
  hosted/self-hosted runners remain unverified.
- **Contact and security reports:** Most report, CAPTCHA, PGP, storage, and
  notification paths are implemented, but the complete AI.md failure and
  lifecycle matrix remains unverified. Installation-secret and encryption-key
  rotation now cover PGP private-key rewrapping, owner-token/report/contact
  ciphertext, DNS and SSL credentials, staged recovery, same-key PGP imports,
  and grace reads, with focused regression coverage and the full Docker test
  gate passing. The complete rotation failure and contact/report acceptance
  matrices remain open.
- **Audit log:** JSONL chaining, rotation, and many event paths exist. Request
  source/actor metadata is still missing from required events; audit file
  ownership/permissions, IDEA-driven policy, and integration coverage for all
  specified event families remain open. The startup-order contradiction is
  tracked in `/root/Projects/github/apimgr/TODO.API.md`.
- **API contract and serialization:** Dynamic preference cookies now
  validate, import additively, and round-trip through API reads and sync.
  OpenAPI still needs to describe dynamic preference fields and conditional
  contact fields; operation metadata remains separate from the shared route
  contract. Error and binary-route text-negotiation behavior still needs its
  acceptance matrix.
- **MCP:** The endpoint, token-scope filtering, in-process API dispatch, and
  several protocol cases are implemented. Verify per-operation audit metadata
  and the complete protocol, authorization, dispatch, error, and scope
  acceptance matrix.
- **Catalog provenance and coverage:** The catalog is reproducibly built from
  tracked sources, and the selected source families use latest-stable pins.
  Coverage is still incomplete: source families remain unpinned or unimported,
  source/license provenance and original roff/mdoc are missing for existing
  rows, and some source pins lack release/license verification.
- **Preferences, tokens, and offline/export flows:** Dynamic preference values
  now round-trip, and the public offline behavior is exercised. The full
  preferences/consent/token contract and no-JavaScript export/print matrix
  remain open, including the documented consent-form contradiction tracked in
  TODO.API.md.
- **Discovery and SEO:** Discovery uses explicit OpenAPI metadata and sitemap
  URLs use trustworthy catalog timestamps. Authoritative dates for static
  pages and complete live-route acceptance for sitemap, robots, feeds, SEO
  metadata, and verification tags remain unresolved.
- **Server pages and API references:** Page-shell and route tests cover many
  pages, but live-router rendering/error acceptance and complete route/schema
  reconciliation across OpenAPI, GraphQL, MCP, and docs remain open. The full
  server-page responsive, theme, direction, keyboard, screen-reader, and
  accessibility-tool matrix is not complete.
- **Overlay networking:** Tor and I2P implementations exist. The documented
  host/container/VM defaults, runtime health, Docker/Incus lifecycle, and
  authenticated CLI/operator-token acceptance remain to be verified.
- **Localization and accessibility:** Locale infrastructure and six catalogs
  exist, but human-facing strings remain untranslated across server, CLI, API,
  GraphQL, email, and docs. Resolved-language propagation, localized
  formatting, RTL, keyboard/screen-reader behavior, and WCAG/tool checks remain
  incomplete.

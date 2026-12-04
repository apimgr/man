# Frontend Rules (PART 16)

⚠️ **These rules are NON-NEGOTIABLE. Violations are bugs.** ⚠️

## CRITICAL - NEVER DO
- Never require JavaScript for core functionality or implement an SPA/client-side router.
- Never put business logic in JavaScript, inline CSS/JS, or leave placeholder pages.
- Never allow long tokens, IPv6, or onion addresses to overflow mobile layouts.

## CRITICAL - ALWAYS DO
- Render pages with server-side Go templates and progressive enhancement.
- Use mobile-first responsive CSS, WCAG 2.1 AA accessibility, and 44px minimum touch targets.
- Source about/help content from IDEA.md and keep every server page fully functional.
- Use `.site-main` for the single page-shell `<main>` flex item; do not style the bare `main` selector or use CSS ID selectors.
- Successful POST actions use 303 except previews, one-time-secret flows, and browser-owned working-copy actions, which return 200 with `no-store` and no server-side persistence.
- Every template class must resolve to a project stylesheet rule, a cataloged primitive/utility/component, a project component from IDEA.md, or a hook-only class beside a styled class. The CSS and embedded-template class checks are part of the Go test gate.
- Use the PART 16 class catalog exactly: copy feedback state is `.copy-btn.is-copied`; page headings use `.page-title` and optional `.page-lead`; loading hooks use `data-js-action` and `dataset.jsAction`.
- The header stays on one row at every width (`.site-header` and `.site-header-actions` use `flex-wrap: nowrap`). Cookie policy and Manage Preferences are links; decline/accept are cataloged secondary/primary small buttons.
- On service-worker navigation failure or timeout, retry once before fallback. The localized synthesized page distinguishes real offline (`navigator.onLine === false`) from an unresponsive site, includes `color-scheme: dark light`, retries by a 10-second meta refresh, and links back to the requested page.
- Use `.nav-checkbox`, `.nav-toggle`, and `.nav-panel` for the CSS navigation drawer. JavaScript hooks use `data-js-*`; keep hook-only classes off structural blocks unless a styled catalog class supplies their presentation.

## KEY DECISIONS (pre-answered)

| Question | Answer | Spec Reference |
|---|---|---|
| What governs this area? | Server pages are rendered by Go templates; page content sources and route requirements are in PART 16. | AI.md PART 16 |

## TERMINOLOGY

| Term | Meaning |
|---|---|
| AI.md | Complete implementation specification and source of truth | PART 0 |
| IDEA.md | Project-specific product behavior and identity | PART 0 |

## QUICK REFERENCE

- Read the cited AI.md PARTs before editing this area.
- Follow all referenced sections and return to the point where the reference was encountered.
- Update paired docs and tests when behavior changes.

---
For complete details, see AI.md PART 16.

# Session Handoff — 2026-12-16 — Website Architecture Mapping (Phase 1)

## 1. Program status

- Phase: 1 — Mapping (all 4 applications mapped; Phase 1 mapping coverage complete — Phase 2 assessment not started)
- Registry counts at handoff: confirmed=0 closed=0 deferred=0 unresolved=0

## 2. Session identifier

- Date / agent: 2026-12-16 / Codex (website mapping session)
- Baseline: `main...origin/main`, HEAD `23066113`; whole `docs/engineering/` directory untracked (see §13). No tracked-file modifications.

## 3. Active scope

- Issue ID + title: None — mapping scope, no implementation scope active.
- Objective: Factual architecture map of the Next.js website (`apps/web/`).
- Canonical truth / invariant: Mapping asserts what EXISTS, never what SHOULD exist (Program §C Phase 1).
- Forbidden design: N/A (no design decisions taken; no findings declared).

## 4. Completed work

- Read preflight docs: `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`, program control/registry/taxonomy/template, and Backend/Mobile/Admin mapping documents (used as depth/format references).
- Mapped `apps/web/` read-only: Next.js App Router structure, root layout/render mode, all 15 pages, errors/not-found/loading boundaries, SEO routes (robots/sitemap), single route handler `/api/search`, server actions, `lib/api.ts` public API surface, theme/client components, tests, build/env/CI facts.
- Created `docs/engineering/mappings/WEBSITE_ARCHITECTURE_MAP.md` (14 sections, file:line evidence, VERIFIED FACT / OBSERVED BEHAVIOR / UNKNOWN labels).
- Updated `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`: Website `NOT MAPPED` → `MAPPED`; mapped count 3 → 4; Backend/Mobile/Admin remain `MAPPED`; assessed count remains 0; status header says all 4 applications mapped.
- Registry, taxonomy, and template unchanged. No Phase 2 declared.

## 5. Evidence

- Root cause / authority analysis: N/A — mapping only. Authority candidates in website map §5; none declared canonical.
- Commands + results (all read-only):
  - `apps/web/src/` = 99 files (98 `.ts`/`.tsx` + `globals.css`); 15 `page.tsx`, 5 `error.tsx`, 5 `not-found.tsx`, 1 `loading.tsx`; `components/` 53 `.ts`/`.tsx`; `lib/` 7 files; `types/` 8 files; `test/` 47 `*.test.mjs` (19 `*.integration.test.mjs`).
  - `'use client'` files: 17 (boundaries + interactive widgets + `lib/use-theme.ts`); `'use server'` files: 1 (`components/user/profile-reviews-actions.ts`).
  - No `middleware.ts`/`proxy.ts` in project source; no auth/Firebase/token/cookie implementation in `src/`; `localStorage` keys only theme (`hishumi_web_theme`) and install-banner dismissal.
  - Single server fetch path `src/lib/api.ts` (`fetchPublic`, `cache: 'no-store'`, `API_BASE_URL` default `http://localhost:8080`); single client fetch path to same-origin `/api/search`; single route handler `app/api/search/route.ts`.
  - All live-data pages set `export const dynamic = 'force-dynamic'`; `generateMetadata` on detail routes; `robots.ts`/`sitemap.ts` force-dynamic with `ROBOTS_INDEXING_ENABLED`.
  - Next version installed 16.4.6 (read from `node_modules/next/package.json`); only 3 runtime deps (`next`, `react`, `react-dom`).
  - `.github/workflows/guardrail.yml` has no `apps/web` step; root `docker-compose.yml` has no web service match.
- Residue search: not applicable (no deletion scope).

## 6. Files changed

- `docs/engineering/mappings/WEBSITE_ARCHITECTURE_MAP.md` — created (website map).
- `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md` — edited (status header; Website row → MAPPED; mapped count 3 → 4).
- `docs/engineering/handoffs/2026-12-16-website-mapping.md` — created (this handoff).
- Registry, template, taxonomy, backend/mobile/admin maps and handoffs: unchanged.
- No production source, dependency, lockfile, config, build artifact, or DB files touched.

## 7. New findings (registry IDs or IDENTIFIED candidates)

- None. Factual observations recorded in map §13 only: no web step in CI workflow; no deployment config in repo; no wildcard auth; `experimental.agentUpgrade` in next.config; legal/privacy text assertions unverified at runtime — none promoted to registry entries, per mapping-only scope.

## 8. Deferred findings

- None.

## 9. Owner decisions

- Needed: None.
- Received: None pending.

## 10. Unresolved issues

- None blocking. Open knowledge gaps in map §13: build-time static/dynamic classification for non-`force-dynamic` pages; frontend endpoint ↔ current backend route correspondence; Next 16 specifics not build-verified; full component prop/state inventory; search page caching behavior; live browser/backend runtime; test assertion depth and pass status (tests not run); hosting/deployment platform and runtime proxy; font pipeline; deep internals of `format.ts`/`for-sale-stock.ts`/media viewer; deployment config absent.

## 11. Next action

- One next priority only: Phase 1 mapping is now complete for all 4 applications (Backend, Mobile, Admin, Website). Do not start Phase 2 Architectural Health Assessment in this session; next session should begin only on explicit task/authority instruction, using the four maps as the factual basis and confirming scope before any assessment.
- Explicit non-goals: no assessment/severity findings, no cleanup/refactoring, no changes to governance docs, source, dependencies, DB, migrations, or config; do not reopen backend/mobile/admin/website mapping scope.

## 12. Protected areas (do not touch without trigger)

- All production source (`backend/`, `apps/`), database/migrations, configuration/dependencies/lockfiles, build artifacts, and governance docs (`cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`) — mapping touched none and the next session must not either.
- Backend, mobile, admin, and website mapping/handoff files are filed records; do not reopen or expand their scope.
- Closed/locked scopes: none yet (no closure scopes have occurred).

## 13. Git status

- Branch: `main...origin/main`, HEAD `23066113`.
- Working tree: **whole `docs/engineering/` directory untracked** — exactly **12 untracked files** (verified via `git ls-files --others --exclude-standard docs/engineering | Measure-Object` → 12), zero tracked-file modifications (`git diff --stat` empty):
  - `docs/engineering/ANTI_PATTERN_TAXONOMY.md`
  - `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`
  - `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`
  - `docs/engineering/SESSION_HANDOFF_TEMPLATE.md`
  - `docs/engineering/handoffs/2026-12-16-backend-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-mobile-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-admin-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-website-mapping.md`
  - `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/MOBILE_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/ADMIN_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/WEBSITE_ARCHITECTURE_MAP.md`
- Nothing staged, nothing committed. Commit decision belongs to Owner/ChatGPT workflow.

## 14. Scope status

- Status: Website mapping CLOSED (map filed, program counters updated, handoff filed). No canonical-design lock applies (mapping declares no design).
- Program phase status: Phase 1 mapping complete across all four applications (Backend, Mobile, Admin, Website). Phase 2 Architectural Health Assessment has NOT started.

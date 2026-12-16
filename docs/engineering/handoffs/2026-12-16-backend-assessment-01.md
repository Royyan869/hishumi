# Session Handoff — 2026-12-16 — Backend Assessment 01: Composition Root & Dependency Wiring

## 1. Program status

- Phase: 2 — Architectural Health Assessment (active); Phase 1 mapping complete for all 4 applications
- Registry counts at handoff: identified=5, confirmed=0, closed=0, deferred=0, unresolved=0

## 2. Session identifier

- Date / agent: 2026-12-16 / Codex (backend assessment 01 session)
- Baseline: `main...origin/main`, HEAD `23066113`; whole `docs/engineering/` directory untracked (see §13). No tracked-file modifications.

## 3. Active scope

- Issue ID + title: None — assessment scope closed this session; no implementation scope active.
- Objective: Evidence-based architectural health assessment of Backend composition root & dependency wiring only.
- Canonical truth / invariant: Assessment is read-only; findings begin `IDENTIFIED`; no severity/confirmed claim without evidence; mapping files stay untouched.
- Forbidden design: N/A (no design changes made; no refactoring).

## 4. Completed work

- Read `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`, `ARCHITECTURE_HEALTH_PROGRAM.md`, `ARCHITECTURE_ISSUE_REGISTRY.md`, `ANTI_PATTERN_TAXONOMY.md`, `SESSION_HANDOFF_TEMPLATE.md`, `mappings/BACKEND_ARCHITECTURE_MAP.md`, and backend mapping handoff.
- Read actual source: `backend/cmd/core_server/main.go` (full 985 lines), `backend/internal/serverboot/dependencies.go` (5693 lines; struct, helpers, InitServices, StartWorkers, handlers, stubs), `payment_billing_intent.go` (393), `payment_intent_lifecycle.go` (123), direct consumers `backend/cmd/core_server/routes_core.go` relevant route blocks, `backend/cmd/corpus_driver/main.go`/`scenario_d11.go`, plus targeted test/source references.
- Produced Responsibility Map, Findings, Complexity Assessment, Registry entries, Program Control update, and this handoff.
- Created registry issues ARC-BE-001..ARC-BE-005 (all initial status IDENTIFIED).
- Updated `ARCHITECTURE_HEALTH_PROGRAM.md`: Phase 2 active + `(current)` marker moved from Phase 0 to Phase 2; Backend `MAPPED` → `ASSESSING` (not `ASSESSED`); other apps `MAPPED` → `AWAITING ASSESSMENT (Phase 2)` status wording; counters sentence corrected; administrative `(current)`/foundation-session inconsistencies fixed.
- No production source, test, config, DB, migration, dependency, or mapping file modified.

## 5. Evidence

### Responsibility Map (VERIFIED FACT)

| Component | Responsibility | Dependency owner / lifecycle | Main consumers |
|---|---|---|---|
| `backend/cmd/core_server/main.go` `main()` (`:59-214`) | Load config, fail-fast config/KYC/payout/Midtrans/port guards, init logger, infra (`initInfrastructure :450-499`), schema gate (`assertSchemaCurrentOrFatal :421-447`), finance bootstrap (`bootstrapFinanceOrFatal :274-327`), catalog ensure, `InitServices`+`StartWorkers` (`:203-204`), router (`setupRouter :644-681`), routes (`SetupRoutes :210`), `startServer` (`:684-985`) | Creates DB, Redis, Firebase, Midtrans as local returns then passes ownership into `InitServices`; closes DB/Redis via defers (`:157-158`) | Process entry only |
| `Startup server guards` (`main.go:224-680`, `validateMidtransConfig :592-620`, `validateMidtransNotificationURL :526-572`, `validateServerPort :629-641`, `validateProductionConfig :223-257`) | Config validation/guard policy before infra/boot | Pure functions owned by `main` | `main()` |
| `internal/serverboot/dependencies.go` `Dependencies` (`:220-383`) | Assembly result container: 113 fields total incl. handlers (`:221-296`), services/checkers (`:299-311`), ~42 `Worker` fields (`:322-374`), unexported `workerStartups []func()` (`:382`) | Owned by `serverboot` | `cmd/core_server` routes (`routes_core.go`), `cmd/core_server/main.go` shutdown, `cmd/corpus_driver` (selected fields), tests |
| `internal/serverboot/dependencies.go` `InitServices` (`:595-3863`) | Constructs repositories, services, handlers, workers; wires via constructors/setters; records worker start closures; business/handler logic also lives in same file (`CorePaymentHandler :3895-5312`, `CoreUserHandler :5314-5421`) and sibling files `payment_billing_intent.go`, `payment_intent_lifecycle.go` | Constructs graphs for production and `corpus_driver`; no goroutine started for workers until `StartWorkers` | `cmd/core_server/main.go:203`, `cmd/corpus_driver/main.go:146`, wiring/integration tests |
| `internal/serverboot/dependencies.go` `StartWorkers` (`:3864-3873`) | Drains `workerStartups` closures and invokes starts, then clears slice | Owned by `serverboot`; starts worker goroutines | `cmd/core_server/main.go:204`; tests |
| `internal/serverboot/dependencies.go` `workerEnabled` (`:429-455`), `sellerStoreImageReconciliationStartAllowed` (`:464-472`) | Env `DISABLE_<NAME>` / S3-config worker enablement gate | Read env at `InitServices` time; used by ~38 worker gates | `InitServices`; no central worker registry |
| `internal/serverboot/dependencies.go` `dangerousDormantWorkers` / guards (`:492-547`) | Intended dangerous-worker enablement guard | Empty map; no production caller (only tests call exported checker) | None production → ARC-BE-005 |
| `internal/serverboot/dependencies.go` `stubShippingService`+stub repos (`:5420-5550`) | Unused shipping test/stub scaffold | No callers anywhere | None → ARC-BE-003 |
| `internal/serverboot/chat_resource_projection_adapter.go`, `shipping_quote_projection_wiring.go`, `shipping_quote_room_getter.go`, adapters at `dependencies.go:5552+`, `canonicalPromotionOperabilityAdapterForContract :569+` | Interface adapters constructed by composition root to satisfy application ports | Owned by `serverboot`, passed into services during `InitServices` | Domain services (constructed in `InitServices`) |
| `internal/serverboot/payment_billing_intent.go` (`:1-393`), `payment_intent_lifecycle.go` (`:1-123`) | Billing payment-intent transaction protocol + reuse decides: methods on `CorePaymentHandler` | Owned by `serverboot` package; caller is `CorePaymentHandler` HTTP methods in `dependencies.go` | Payment billing handler paths; tests |
| `cmd/core_server/startServer` worker shutdown (`main.go:719-968`) | 41 hand-written `if deps.X != nil && deps.X.IsRunning() { deps.X.Stop() }` blocks in a separate order | Owned by `cmd/core_server` main, not `serverboot` | Process shutdown only → drifts vs start list (ARC-BE-002) |
| Worker implementations (`internal/worker/` etc.) | Individual background poll loops implementing `serverboot.Worker` (`Start/Stop/IsRunning`, `dependencies.go:386-390`) | Their own constructors receive dependencies from `InitServices`; membership in `Dependencies` + start closures + main.go stop list | Started by `workerStartups` closures; stopped by main.go (except drift) |

### Commands + results (all read-only)

- Line counts (UTF-8 splitlines): `dependencies.go` = 5693; `payment_billing_intent.go` = 393; `payment_intent_lifecycle.go` = 123; `cmd/core_server/main.go` = 985.
- `Dependencies` struct scan: 113 declared fields; 42 `Worker` fields (`dependencies.go:322-374`); 41 `workerStartups = append(...)` registrations in `InitServices`; 41 `deps.<Worker>.IsRunning()` checks in `main.go`; `SellerReputationRecomputeWorker` is the only Worker field absent from `main.go`; `SystemMonitoringWorker.Start()` commented out `dependencies.go:2125`.
- Field access scan across all `backend/**/*.go` (including tests, regex `\.<Field>\b`): zero matches for `.PromotionDeliveryHandoff`, `.CapabilityChecker`, `.SellerReputationRecomputeWorker`; `deps.<Field>` references outside `dependencies.go`: `OrderService` (3 refs in `cmd/corpus_driver/scenario_d11.go:146,225,229`), `ProjectionWorkerFull` (1 ref in `cmd/corpus_driver/scenario_projection.go:39`), handler/worker fields used by `routes_core.go`/`main.go`.
- Guard call scan: `dangerousDormantGuard(` only definition at `dependencies.go:532`; `CheckDangerousDormantGuard(` only definition `:514`, internal call `:533`, and test files; zero production call sites.
- Stub scan restricted to `backend/internal/serverboot/*.go`: all `stubShipping*`/`newStubShippingServiceWithRepos` occurrences are definitions/receivers inside `dependencies.go:5420-5550`; no call site. Repo-wide `newStubShippingServiceWithRepos` search returned only its definition line.
- Producer/consumer evidence: `routes_core.go:254,255,259,260,261,262` (payment routes), `:788-789` (admin role route via `deps.UserHandler.SetRole`); `corpus_driver/main.go:146` + `InitServices`; `corpus_driver/main.go:384` checks `PaymentHandler`.
- Repository baseline: `git status --short --branch` → `## main...origin/main`; `?? docs/engineering/`; `git diff --stat` empty.

### Root cause / authority analysis

- No confirmed `CONFIRMED` findings; each issue record keeps Root cause `UNKNOWN — investigating` per registry rule for IDENTIFIED.
- Authority candidates: composition root (`serverboot.InitServices`/`StartWorkers`) claims assembly; `main.go` claims startup guards, bootstrap, HTTP server lifecycle, and worker shutdown; `CorePaymentHandler`/`CoreUserHandler` and payment-intent files in `serverboot` claim payment/role HTTP + business rules; worker enablement gates claim membership; `dangerousDormantWorkers` claims safety guard. Conflicts captured in ARC-BE-001/002/005; no canonical authority decided here.

### Complexity Assessment (summary)

- **Necessary complexity:** manual dependency graph wiring (no DI framework) across many independent domains, startup fail-fast config/schema gates, deferred worker start/list for `corpus_driver` reuse, worker env kill-switches, and interface adapters for cross-domain seams — these serve current startup/assembly requirements and are not flagged as defects by size alone.
- **Likely simplifiable (pending future scope/decision):** handler/payment/role logic inside `serverboot` (ARC-BE-001) should have a separate responsibility boundary; worker lifecycle start/stop lists (ARC-BE-002) are two manually maintained authorities that already drifted; unbound guard (ARC-BE-005), dead stub block (ARC-BE-003), and unread struct fields (ARC-BE-004) are removable/decidable complexity with no active consumer evidence.
- **Not determined:** whether extracting handlers now is safe given source-text-asserting tests and cross-package tests; whether `SystemMonitoringWorker` should be active; whether per-worker `Stop()` has side effects beyond logging; full dependency-cycle analysis was not part of this scope.

### Residue search

- Not applicable for deletion (read-only assessment). Searches performed were reference/consumer proofs listed above.

## 6. Files changed

- `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md` — edited: header status to Phase 2/assessment 01; issue index populated with ARC-BE-001..005; counters updated (identified=5); issue records added (template preserved).
- `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md` — edited: status header to Phase 2; scope wording; application inventory rows (Backend ASSESSING; other apps awaiting assessment status); Phase 0 `(current)` marker removed; Phase 2 marked `(current)` with progress line; Phase 1 completion status line; counters basis sentence fixed; no-fabrication wording updated.
- `docs/engineering/handoffs/2026-12-16-backend-assessment-01.md` — created (this handoff).
- Mapping files, taxonomy, template, and all production source/tests/config/DB/migrations: unchanged.
- Diff summary: docs-only; no tracked-file modifications (`docs/engineering/` remains untracked directory); zero source changes.

## 7. New findings (registry IDs or IDENTIFIED candidates)

- ARC-BE-001 — HTTP handlers + payment/role business logic live inside `serverboot` composition root (MISPLACED RESPONSIBILITY, P2, IDENTIFIED).
- ARC-BE-002 — Worker start/stop lifecycle split across `InitServices` closure list and `main.go` manual stop list; started `SellerReputationRecomputeWorker` never stopped, `SystemMonitoringWorker` wired/stopped but never started (DUPLICATED, P2, IDENTIFIED).
- ARC-BE-003 — Dead shipping stub service + 4 stub repositories with zero consumers in `dependencies.go:5420-5550` (OBSOLETE, P3, IDENTIFIED).
- ARC-BE-004 — `Dependencies` fields `PromotionDeliveryHandoff`, `CapabilityChecker`, `SellerReputationRecomputeWorker` have zero readers anywhere (OBSOLETE, P3, IDENTIFIED).
- ARC-BE-005 — Dangerous-dormant worker guard empty + no production caller, tests only (OBSOLETE, P2, IDENTIFIED).

## 8. Deferred findings

- None deferred in this session. Out-of-scope observations not expanded: none recorded as new candidates; individual worker business correctness, all handler/service/repository domains, `corpus_driver` implementation logic, and dependency cycle inventory were outside this scope.

## 9. Owner decisions

- Needed: None at this time. All recorded issues are architecture/technical direction for ChatGPT/Codex follow-up; no Owner business-truth decision was required to complete this assessment scope.
- Received: None pending.

## 10. Unresolved issues

- None blocking. Known unknowns per issue: (a) whether extraction of handlers from `serverboot` is constrained by source-text-reading tests and any external callers beyond those inspected; (b) whether `SystemMonitoringWorker` is intentionally disabled and desired monitoring authority owner; (c) whether any worker's `Stop()` has required semantics beyond logging/in-flight handling; (d) future canonical decision on binding vs removing `dangerousDormantWorkers` guard; (e) exact root-cause history for each finding is unrecorded in inspected code, kept as `UNKNOWN — investigating`.

## 11. Next action

- One next priority only: ChatGPT triage/decision on ARC-BE-001..ARC-BE-005 (classification confirmation, canonical authority choices, and selection of a single next backend assessment or implementation scope). Do not start a new assessment scope or implementation in this handoff's session.
- Explicit non-goals: no refactoring/cleanup/renames/deletions; no changes to source, tests, dependencies, config, DB, API/business behavior; no reopening Backend/Mobile/Admin/Website mapping files; no registry severity/status upgrades without further evidence/decision.

## 12. Protected areas (do not touch without trigger)

- All production source (`backend/`, `apps/`), tests/fixtures, database/migrations, configuration/dependencies/lockfiles, build artifacts, and governance docs (`cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`) — assessment touched none and next session must not either.
- Filed mapping and handoff documents (Backend, Mobile, Admin, Website; mapping handoffs) are closed records; do not modify.
- Closed/locked domains: none yet (no implementation closures have occurred).

## 13. Git status

- Branch: `main...origin/main`, HEAD `23066113`.
- Working tree: **whole `docs/engineering/` directory untracked** — exactly **13 untracked files** (verified via `git ls-files --others --exclude-standard docs/engineering | Measure-Object` → 13), zero tracked-file modifications (`git diff --stat` empty):
  - `docs/engineering/ANTI_PATTERN_TAXONOMY.md`
  - `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`
  - `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`
  - `docs/engineering/SESSION_HANDOFF_TEMPLATE.md`
  - `docs/engineering/handoffs/2026-12-16-admin-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-backend-assessment-01.md`
  - `docs/engineering/handoffs/2026-12-16-backend-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-mobile-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-website-mapping.md`
  - `docs/engineering/mappings/ADMIN_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/MOBILE_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/WEBSITE_ARCHITECTURE_MAP.md`
- Nothing staged, nothing committed. Commit decision belongs to Owner/ChatGPT workflow.

## 14. Scope status

- Status: Backend Assessment 01 — Composition Root & Dependency Wiring scope CLOSED for evidence gathering (5 issues recorded as IDENTIFIED; no CONFIRMED/READY/CLOSED issues). No canonical-design lock applies; no implementation performed.
- Program phase status: Phase 2 active; Backend = `ASSESSING` (not `ASSESSED`); Mobile/Admin/Website = `MAPPED`, awaiting assessment. Phase 2 globally is NOT complete.

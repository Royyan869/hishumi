# Session Handoff — 2026-12-16 — Backend Assessment 02: Worker Lifecycle (ARC-BE-002)

## 1. Program status

- Phase: 2 — Architectural Health Assessment (active); Phase 1 mapping complete for all 4 applications
- Registry counts at handoff: identified=5, confirmed=0, closed=0, deferred=0, unresolved=0 (unchanged; no automatic registry edits in this session)

## 2. Session identifier

- Date / agent: 2026-12-16 / Codex (deep investigation of ARC-BE-002)
- Baseline: `main...origin/main`, HEAD `23066113`; whole `docs/engineering/` directory untracked (see §13). No tracked-file modifications.

## 3. Active scope

- Issue ID + title: ARC-BE-002 — Duplicated worker lifecycle authority (deep read-only investigation)
- Objective: Determine whether duplicated lifecycle authority is real, root cause, minimum design for one authority.
- Canonical truth / invariant: Current source is factual object; assessment read-only; no implementation; Owner business truth untouched.
- Forbidden design: assuming all workers share identical contract; changing behavior or enabling/removing `SystemMonitoringWorker` without ChatGPT decision.

## 4. Completed work

- Read mandatory governance + backend mapping map/handoff; read current `cmd/core_server/main.go`, `internal/serverboot/dependencies.go` lifecycle regions, all worker implementation `Start/Stop/IsRunning` methods, `cmd/corpus_driver/main.go` + `scenario_projection.go`, relevant lifecycle/gate/contract tests, payout config defaults.
- Re-verified all counts from current source (42 Dependencies worker fields, 41 `workerStartups` appends, 41 main stop blocks), full per-worker inventory incl. construction/field/start/stop/gate/consumer/status.
- Verified both anomalies and checked all other 40 workers for similar drift.
- Wrote report `docs/engineering/assessments/2026-12-16-backend-assessment-02-worker-lifecycle.md` with 15 required sections, worker inventory, contract groups, design recommendation, proposed registry change, proof requirements, unknowns.
- Did not modify registry or program control (proposals only; see §7 and §10).

## 5. Evidence

- Root cause / authority analysis: two independent hand-maintained membership authorities — startup closures in `dependencies.go` `InitServices` (`d:595-3863`, closures at `d:1032..3639`) vs shutdown blocks in `cmd/core_server/main.go` (`m:719-968`); 42 worker fields (`d:322-374`), 41 start registrations, 41 stop blocks. `appCtx` passed to `InitServices` (`d:596`) is never referenced in the function body; workers use `context.Background()` / private stop channels; graceful stop exists only via explicit `Stop()`.
- Anomalies verified:
  - `SellerReputationRecomputeWorker`: constructed `d:2100-2106`; default-ON gate `d:2106`; closure `d:2107-2114`; Start `d:2108`; field assigned `d:3778`; no reference in `main.go`; zero field readers anywhere; `Stop()` exists at `seller_reputation_recompute_worker.go:190-203` but no production caller → started, never stopped gracefully.
  - `SystemMonitoringWorker`: constructed `d:2120-2124`; `Start()` commented `d:2125`; no closure; field assigned `d:3758`; main stop block `m:873-876` is inert because `IsRunning()` always false; no runtime consumer; CD summary checks non-nil at `CD:404`.
  - No other worker has a start/stop membership mismatch; all other 40 have start registration and main stop block.
- Contract facts: all 42 worker types implement async `Start()` (mutex + running guard, spawns goroutine) and `Stop()` (mutex + running guard, safe before Start/idempotent, waits for loop exit with mix of direct `wg.Wait()`/done channels vs timeout selects); groups in report §4: 21 context+stopCh+10s timeout, 13 context only+unbounded wait, 3 stopCh/custom+10s timeout no context, 2 context+stopCh+unbounded wait, 1 Sweeper stopCh+unbounded, 1 PresenceSubscriber stopCh+pubsub close+unbounded, 1 MediaOrphan stopCh+30s timeout. Start/Stop interface returns no error; all workers use `context.Background()` (no `appCtx` cancellation).
- corpus_driver: `CD:146` calls `InitServices` and explicitly skips `StartWorkers` (`CD:143-145`); `scenario_projection` reads `ProjectionWorkerFull` (`SP:39`) and asserts not running (`SP:57-62`); summary reads 13 worker fields (`CD:394-406`); `scenario_d11` reads `OrderService`. Moving stop authority into serverboot does not force lifecycle onto corpus_driver if InitServices remains construction-only.
- Commands + results (read-only): line-count/inventory Python scans over current source; `Select-String` for worker fields/gates/Stops/workerEnabled/field readers; no tests/build run. Exact report references in report §15.

## 6. Files changed

- `docs/engineering/assessments/2026-12-16-backend-assessment-02-worker-lifecycle.md` — created (investigation report).
- `docs/engineering/handoffs/2026-12-16-backend-assessment-02-worker-lifecycle.md` — created (this handoff).
- `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md` — unchanged (proposed registry update in report §11, pending ChatGPT review per task instruction).
- `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md` — unchanged.
- Production source/tests/config/DB/migrations/dependencies: unchanged. No diff on tracked files; only docs additions.

## 7. New findings (registry IDs or IDENTIFIED candidates)

- ARC-BE-002 investigation result: **recommend CONFIRMED** (reasoning in report §11; existing record remains IDENTIFIED until review). No new issue IDs created in this investigation; report records minor observation (duplicate `workerEnabled("PROJECTION_WORKER", false)` calls at `d:756` and `d:1842`) as note, not a new issue.

## 8. Deferred findings

- None newly deferred. Out-of-scope: handler/payment logic, ARC-BE-001/003/004/005, individual worker business correctness, database cleanup — not investigated.

## 9. Owner decisions

- Needed: None. No Owner business-truth decision required. Architectural decision needed from ChatGPT on `SystemMonitoringWorker` disposition (start/register vs remove/disable cleanly) and approval of future implementation scope.
- Received: None pending.

## 10. Unresolved issues

- Implementation NOT allowed in this session; remains pending ChatGPT decision on: (a) confirming ARC-BE-002 status/severity and authorizing bounded implementation scope; (b) `SystemMonitoringWorker` intended behavior; (c) shutdown ordering requirement (current main order preserve vs reconsider); (d) handling of `requiredWorkerSpecs` / `CD` manual summary lists (only if included in future scope). Runtime impact of missing Stop and unbounded Stop waits is unmeasured/unproven; tests were not run by instruction.

## 11. Next action

- One next priority only: ChatGPT review of this ARC-BE-002 investigation and explicit decision on the worker lifecycle implementation scope (including `SystemMonitoringWorker` disposition); do NOT start implementation until that decision.
- Explicit non-goals: no source/config/test edits, no registry/program status auto-change, no refactoring/cleanup, no new assessment scope.

## 12. Protected areas (do not touch without trigger)

- All production source (`backend/`, `apps/`), tests/fixtures, DB/migrations, configuration/dependencies, and governance docs (`cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`) — untouched.
- Filed mapping documents and previous handoffs/report Assessment 01 are closed records; do not modify. Registry/program only via reviewed decisions.
- Closed/locked domains: none yet.

## 13. Git status

- Branch: `main...origin/main`, HEAD `23066113`.
- Working tree: **whole `docs/engineering/` directory untracked** — exactly **15 untracked files** after this report/handoff (verified via `git ls-files --others --exclude-standard docs/engineering | Measure-Object` → 15), zero tracked-file modifications (`git diff --stat` empty):
  - `docs/engineering/ANTI_PATTERN_TAXONOMY.md`
  - `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`
  - `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`
  - `docs/engineering/SESSION_HANDOFF_TEMPLATE.md`
  - `docs/engineering/assessments/2026-12-16-backend-assessment-02-worker-lifecycle.md`
  - `docs/engineering/handoffs/2026-12-16-admin-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-backend-assessment-01.md`
  - `docs/engineering/handoffs/2026-12-16-backend-assessment-02-worker-lifecycle.md`
  - `docs/engineering/handoffs/2026-12-16-backend-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-mobile-mapping.md`
  - `docs/engineering/handoffs/2026-12-16-website-mapping.md`
  - `docs/engineering/mappings/ADMIN_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/MOBILE_ARCHITECTURE_MAP.md`
  - `docs/engineering/mappings/WEBSITE_ARCHITECTURE_MAP.md`
- Nothing staged, nothing committed. Commit decision belongs to Owner/ChatGPT workflow.

## 14. Scope status

- Status: ARC-BE-002 deep investigation scope CLOSED (evidence sufficient for CONFIRMED recommendation); no implementation started; no canonical-design lock; report filed.
- Program phase status: Phase 2 active; Backend remains `ASSESSING`; registry unchanged (counts identified=5, confirmed=0, closed=0, deferred=0, unresolved=0). Next priority is ChatGPT review/decision, not implementation.

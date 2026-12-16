# Session Handoff — 2026-12-17 — ARC-BE-002 Implementation: Worker Lifecycle Authority

## 1. Program status

- Phase: 2 — Architectural Health Assessment (active); Phase 1 mapping complete for all 4 applications
- Registry counts at handoff: identified=4, confirmed=1, closed=0, deferred=0, unresolved=0
- ARC-BE-002 is `CONFIRMED` (P2, DUPLICATED); implementation complete and verified by targeted tests/build. Backend remains `ASSESSING`; Phase 2 is not complete.

## 2. Session identifier

- Date / agent: 2026-12-17 / Codex (ARC-BE-002 implementation session)
- Baseline: `main...origin/main`, HEAD `23066113`; current working tree changes listed in §6/§13.

## 3. Active scope

- Issue ID + title: `ARC-BE-002` — Duplicated worker lifecycle authority (converge to one serverboot-owned authority)
- Objective: implement authorized decision: `serverboot` owns worker lifecycle membership/start/stop; `main.go` calls one shutdown operation; SellerReputation gracefully stopped; SystemMonitoring remains disabled; exact Start/Stop orders preserved; corpus_driver remains construction-only.
- Canonical truth / invariant: locked decisions in ChatGPT authorization (§2 of task) and governance docs; no unrelated refactor; one active scope.
- Forbidden design: per-worker shutdown list in `main.go`; activating `SystemMonitoringWorker`; deleting its construction/field; new framework/generic scheduler; expanding into ARC-BE-001/003/004/005.

## 4. Completed work

- Read governance + Assessment 01/02 records and current source/tests; confirmed 42 worker fields, 41 startup registrations, 41 pre-existing main.go stop blocks, two known anomalies.
- Implemented single serverboot lifecycle authority in `backend/internal/serverboot/dependencies.go`:
  - `Dependencies.workerStartups []func()` replaced by `workerLifecycle []workerLifecycleEntry` (`entry{worker Worker, start func(), stopOrder int, started, stopped bool}`) plus `addWorkerLifecycle` helper.
  - All 41 existing startup registrations converted to one `addWorkerLifecycle(&workerLifecycle, <worker>, <stopOrder>, func(){...})` call each, preserving exact registration/start order.
  - `StartWorkers` starts entries in registration order once, marks started, retains records; second call is no-op (including after stop).
  - Added `StopWorkers`: collects started+not-stopped entries, sorts by existing-preserved `stopOrder`, calls `Worker.Stop()`, marks stopped; safe for nil deps, unstarted entries, repeated calls, nil worker guard.
  - `SellerReputationRecomputeWorker` registered under its existing default-ON gate with `stopOrder 17` (inserted before `OutboxWorker`; see §5).
  - `SystemMonitoringWorker` unchanged: construction/field/comment remain; never registered in lifecycle; no active Start call.
- `backend/cmd/core_server/main.go`: replaced entire manual worker shutdown block (`main.go:719-968` pre-change) with one `serverboot.StopWorkers(deps)` call; retained `rateLimiter.Stop()` then `srv.Shutdown(ctx)` sequence.
- Updated directly affected tests and added `backend/internal/serverboot/worker_lifecycle_test.go` covering start/stop order, idempotency, retained records, safety, and source invariants.
- Updated registry (`ARC-BE-002` CONFIRMED with refs) and program control counters/status.
- No unrelated source/handler/payment/database/mobile/admin/website changes.

## 5. Evidence

- Root cause / authority analysis: closed per Assessment 02; single authority implemented in `serverboot` and consumed by `main.go` via `serverboot.StopWorkers(deps)` at `main.go:722`; `rateLimiter.Stop()` at `:727`; `srv.Shutdown` at `:735`.
- Design evidence:
  - `dependencies.go`: `workerLifecycleEntry` (`:394-400`), `addWorkerLifecycle` (`:402-409`), `Dependencies.workerLifecycle` (`:381`), local collection (`:629`), 41 registration calls, `StartWorkers` (`:3876`), `StopWorkers` (`:3895`).
  - `SellerReputationRecomputeWorker` registration: `addWorkerLifecycle(&workerLifecycle, sellerReputationRecomputeWorker, 17, func() {` (in dependencies.go; verified source line via test/current file) and `StopWorkers` invokes `Worker.Stop()` (its Stop implementation waits via `wg.Wait()`).
  - `SystemMonitoringWorker`: construction remains, `SystemMonitoringWorker: systemMonitoringWorker` field remains (`:3777`), comment `// TEMPORARILY DISABLED: systemMonitoringWorker.Start()` remains; no lifecycle registration; no active `.Start()` call.
- Order preservation evidence:
  - Start order: 41 registration calls equal pre-change registration order exactly (source-contract test `expectedStartOrder` asserts each registration index; no reordering).
  - Stop order: existing 41-block order was mapped into unique `stopOrder` ranks; all relative order of previously active workers preserved. `SystemMonitoringWorker` (old block rank 26) was never started and remains excluded per locked decision. `SellerReputationRecomputeWorker` inserted at rank 17 immediately before `OutboxWorker` (rank 18) so this outbox-producing worker stops before outbox; all other existing relative ranks preserved (rank map asserted in `TestWorkerLifecycle_SingleAuthoritySourceContract`). `StopWorkers` sorts ascending by `stopOrder` (behavior test verifies [c,a,b] for orders c=1,a=2,b=3).
- corpus_driver evidence: `cd cmd/corpus_driver/main.go` still calls `serverboot.InitServices(` at its existing line and contains no `StartWorkers(`/`StopWorkers(` calls; source-contract test asserts this; `go build ./cmd/core_server ./cmd/corpus_driver` passed. `scenario_projection.go` unchanged (not executed; requires build/DB per its docs).
- Commands + results (targeted verification batch; all with Go test timeouts and shell timeout wrappers):
  1. `go test ./internal/serverboot -run 'Test(StartWorkersAndStopWorkers|StopWorkers|WorkerLifecycle|SellerStoreImageReconciliation|ReconciliationWorker_)' -count=1 -timeout 120s` → `ok github.com/hishumi/backend/internal/serverboot 0.159s` (PASS).
  2. `go test ./internal/worker -run '^TestPolicyFilters_ProductionWiringAndStartupOrder$' -count=1 -timeout 60s` → `ok github.com/hishumi/backend/internal/worker 0.155s` (PASS). Note: an earlier cold-cache invocation of the worker test package exceeded a 180s shell timeout before output; retried with larger shell timeout and passed (0.155s warm).
  3. `go build ./cmd/core_server ./cmd/corpus_driver` → exit 0 (no output).
- Source-invariant checks: 41 `addWorkerLifecycle` calls; 0 `workerStartups` references in production files; 0 per-worker `deps.*.Stop()` / `deps.*.IsRunning()` calls in `main.go`; `serverboot.StopWorkers(deps)` exactly once in `main.go`.
- Residue search: no legacy `workerStartups` authority remains except the test assertion string checking its absence; no old main shutdown list remains.

## 6. Files changed

- `backend/internal/serverboot/dependencies.go` — single lifecycle collection/entry/helper, 41 registrations converted, `StartWorkers` updated, `StopWorkers` added, comments/import updated.
- `backend/cmd/core_server/main.go` — manual worker shutdown block replaced with `serverboot.StopWorkers(deps)`.
- `backend/internal/serverboot/worker_lifecycle_test.go` — created (lifecycle behavior + source contract tests).
- `backend/internal/serverboot/reconciliation_worker_gate_test.go` — updated source-string gate assertion to new `addWorkerLifecycle` call (preserves gate invariant).
- `backend/internal/serverboot/seller_store_image_reconciliation_worker_gate_test.go` — updated `StartWorkers` idempotency test fixture to `workerLifecycle` and updated comment.
- `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md` — updated `ARC-BE-002` to CONFIRMED with Assessment 02/implementation handoff references, root cause/authority details, counters (identified=4, confirmed=1).
- `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md` — updated status/Backend active-scope wording/Phase 2 progress/date and Confirmed issues counter 0→1; Backend remains ASSESSING.
- `docs/engineering/handoffs/2026-12-17-backend-assessment-02-arc-be-002-implementation.md` — created (this handoff).

## 7. New findings (registry IDs or IDENTIFIED candidates)

- None new. ARC-BE-002 updated from IDENTIFIED to CONFIRMED per ChatGPT authorization and assessment 02; severity kept P2. ARC-BE-001/003/004/005 remain unchanged/open.

## 8. Deferred findings

- None newly deferred. Out-of-scope ARC-BE-001/003/004/005 and individual worker business correctness remain separate.

## 9. Owner decisions

- Needed: None.
- Received: Locked ChatGPT authorization reviewed/implemented: `serverboot` owns lifecycle; `SellerReputationRecomputeWorker` stopped; `SystemMonitoringWorker` remains disabled but construction/field retained; `corpus_driver` construction-only; exact start/stop orders preserved; no new framework.

## 10. Unresolved issues

- Remaining limitations/observations:
  1. `main.go` per-worker shutdown log lines were removed together with the manual list; worker `Stop()` implementations retain their own internal logs where they exist. No log contract test was found.
  2. `SellerReputationRecomputeWorker` was inserted into the preserved stop order at rank 17 (before `OutboxWorker`) to stop a producer before outbox; this insertion position is a documented choice for the previously unlisted worker; all pre-existing relative positions preserved.
  3. `SystemMonitoringWorker` remains constructed with its `Dependencies` field and disabled marker per locked decision; it is not stopped (no longer in main stop list) and remains unstarted. Any future activation/removal or unread-field cleanup remains separate (ARC-BE-004 / new decision).
  4. Live `core_server` graceful shutdown and `corpus_driver` scenario execution were not run against a database; verification is targeted unit/source-contract tests + compile builds. Full `go test ./...` was not run.
  5. Other manual worker enumerations (`requiredWorkerSpecs`, `corpus_driver` summary) were intentionally left unchanged (out of scope).
  6. `Dependencies.workerLifecycle` unexported entries are runtime-only state built inside `InitServices`; no exported API added beyond `StopWorkers`.

## 11. Next action

- One next priority only: ChatGPT review of this implementation handoff and explicit decision on closing/locking ARC-BE-002 or proceeding to the next authorized scope; do not start ARC-BE-003/004/005 or another assessment automatically.

## 12. Protected areas (do not touch without trigger)

- `backend/internal/serverboot/dependencies.go` worker lifecycle authority, `backend/cmd/core_server/main.go` shutdown call sequence, and new `worker_lifecycle_test.go` are now the ARC-BE-002 implementation surface; do not reopen without legitimate trigger.
- All other production source/tests/config/DB/migrations, mappings, Assessment 01/02 reports, and other issue records remain protected.
- Closed/locked domains: none beyond this implementation scope.

## 13. Git status

- Branch: `main...origin/main`, HEAD `23066113`.
- Tracked modifications (4):
  - `M backend/cmd/core_server/main.go`
  - `M backend/internal/serverboot/dependencies.go`
  - `M backend/internal/serverboot/reconciliation_worker_gate_test.go`
  - `M backend/internal/serverboot/seller_store_image_reconciliation_worker_gate_test.go`
- Untracked:
  - `?? backend/internal/serverboot/worker_lifecycle_test.go`
  - `?? docs/engineering/` (whole directory untracked: 16 files including this handoff and updated program/registry)
- Nothing staged/committed; `git diff --stat` shows the 4 tracked modified files only. Commit decision remains Owner/ChatGPT workflow.

## 14. Scope status

- Status: ARC-BE-002 bounded implementation COMPLETE (single serverboot lifecycle authority; `main.go` one stop call; SellerReputation stopped; SystemMonitoring remains disabled; Start/Stop orders preserved; corpus_driver construction-only; targeted tests/build PASS). Registry `ARC-BE-002 = CONFIRMED`, P2; Backend remains `ASSESSING`; Phase 2 not complete.

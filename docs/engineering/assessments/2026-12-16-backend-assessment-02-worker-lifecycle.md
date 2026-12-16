# Backend Assessment 02 — Worker Lifecycle Investigation (ARC-BE-002)

**Date:** 2026-12-16
**Mode:** Read-only investigation (no source, test, config, or runtime changes)
**Scope:** Backend background worker lifecycle only (construction → registration → start → runtime → shutdown → stop)
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`, and `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.
**Evidence labels:** **VERIFIED FACT** (cited source), **INFERENCE** (derived, labelled), **UNCONFIRMED** (not provable from inspected source), **DESIGN RECOMMENDATION** (proposal only).

Abbreviations used below:
- `d:` = `backend/internal/serverboot/dependencies.go`
- `m:` = `backend/cmd/core_server/main.go`
- `CD` = `backend/cmd/corpus_driver/main.go` service-graph summary (`printServiceGraphSummary`, `CD:394-406`)
- `SP` = `backend/cmd/corpus_driver/scenario_projection.go` (`deps.ProjectionWorkerFull`, `SP:39`)
- All `Start()` calls shown as closure lines are executed later by `serverboot.StartWorkers` (`d:3864-3873`), invoked only at `m:204` in production; `corpus_driver` calls `InitServices` (`CD:146`) and intentionally does not call `StartWorkers` (`CD:143-145`).

---

## 1. Executive Summary

**VERIFIED FACT:** ARC-BE-002 is a real duplicated lifecycle authority, not merely a stylistic concern.
- `Dependencies` declares **42 worker fields** (`d:322-374`; field declaration lines below).
- `InitServices` contains **41 `workerStartups = append(...)` start registrations** (one closure per worker except `SystemMonitoringWorker`).
- `main.go` contains **41 manual shutdown blocks** (`m:723-968`, 41 `IsRunning()/Stop()` pairs).
- Membership is structurally inconsistent:
  - `SellerReputationRecomputeWorker` is constructed (`d:2100-2106`), registered to start by default (`workerEnabled(..., true)` at `d:2106`; closure `d:2107-2114`; `Start()` at `d:2108`; field assignment `d:3778`) but **has no `Stop()` call in production** (zero `SellerReputationRecomputeWorker` references in `m:`; zero field readers anywhere).
  - `SystemMonitoringWorker` is constructed (`d:2120-2124`), assigned (`d:3758`), present in the stop list (`m:873-874`), but its `Start()` is commented out (`// TEMPORARILY DISABLED: systemMonitoringWorker.Start()`, `d:2125`); it never runs in production.
  - Start order (`d:1032...3639`) differs from shutdown order (`m:723...963`).
- All other 40 workers have a start registration and a corresponding main.go stop block. No second mismatch beyond the two named anomalies was found among the 42.

**Canonical lifecycle owner recommendation (DESIGN RECOMMENDATION):** `serverboot` should own worker lifecycle membership for both start and stop through one single authority; `main.go` should invoke one lifecycle operation, not enumerate worker fields. Minimal shape: serverboot records each worker's start and stop membership at the same registration point (inside the same enablement gate), `StartWorkers(deps)` starts them, a new `StopWorkers(deps)` stops them in the required order, and `main.go` replaces its 41-block worker shutdown section with `serverboot.StopWorkers(deps)`. No generic framework/new interface is needed: the existing `Worker` interface (`d:386-390`: `Start/Stop/IsRunning`) is sufficient.

**Assessment recommendation:** `CONFIRMED` for ARC-BE-002 (evidence + root cause + ownership analysis complete). **Severity recommendation:** keep `P2` — lifecycle defect is real but no evidence of data corruption, money loss, or flow-blocking failure; missing graceful stop is not proven to corrupt data and process exit terminates the goroutine. Registry is **not modified automatically** in this session; proposed changes are in §11.

---

## 2. Scope and Restrictions

### In scope (inspected)

- `backend/cmd/core_server/main.go` (full lifecycle paths)
- `backend/internal/serverboot/dependencies.go` (struct, helpers, `InitServices`, `StartWorkers`, all worker registration blocks, return/`Dependencies` construction)
- `backend/internal/serverboot/` relevant wiring/adapters only as they connect to worker construction
- Worker implementations and lifecycle methods in:
  - `backend/internal/worker/` (most workers)
  - `backend/internal/finance/worker/` (`PayoutWorker`, `PayoutReconciliationWorker`)
  - `backend/internal/commerce/negotiation/worker/` (`NegotiationExpireWorker`)
  - `backend/internal/presence/sweeper.go` (`Sweeper`)
  - `backend/internal/realtime/presence_subscriber.go` (`PresenceSubscriber`)
- `backend/cmd/corpus_driver/main.go` and `scenario_projection.go` (lifecycle reuse)
- Relevant tests read only to understand contracts/impact:
  - `backend/internal/serverboot/{reconciliation_worker_gate_test.go,auction_worker_gate_test.go,seller_store_image_reconciliation_worker_gate_test.go}`
  - `backend/internal/worker/notification_policy_filters_contract_test.go`
  - per-worker lifecycle tests (sampled/read; not run)

### Out of scope (not investigated)

- Handler/business logic and payment correctness (except observing payment worker lifecycle wiring)
- Database cleanup, migration, repository cleanup, DI framework redesign
- Mobile, Admin, Website
- Individual worker business correctness (what each worker writes/decides)
- `START`/`STOP` runtime behavior by actually running services or tests

### Read-only confirmation

No source, test, config, migration, dependency, or runtime file was modified. No formatter/linter/http server/test run was executed. All evidence comes from reading current filesystem plus read-only text searches and line counting. Git status remained clean of tracked modifications (see handoff).

---

## 3. Complete Worker Inventory

**Legend / abbreviations:**
- `Field` = `Dependencies` declaration line / literal assignment line (`d:<decl>/<assign>`).
- `Start reg.` = closure registration line in `InitServices` (`d:<append>`); all 41 closures are invoked only by `StartWorkers(deps)` (`d:3864-3873`), which production calls at `m:204`; `corpus_driver` skips it.
- `Start call` = actual `.Start()` line inside that closure (`d:<line>`), or `—` / commented line.
- `Stop reg.` = shutdown block in `main.go` (`m:<start>-<end>`); `Stop call` = exact `.Stop()` line (`m:<line>`), or `—`.
- `CD` = worker field read by corpus_driver summary (`CD:394-406`); `SP` = `scenario_projection` reads `ProjectionWorkerFull` (`SP:39`); `—` = no other consumer found.
- "Lifecycle status" describes current wiring, not whether an env gate is enabled at a specific deployment.

| Worker | Construction | Dependencies field | Start reg. | Start call | Stop reg. / call | Enable condition | Runtime consumer | Other consumer | Lifecycle status |
|---|---|---|---|---|---|---|---|---|---|
| PaymentExpiryWorker | `d:1295` | `d:323/3746` | `d:1306` | `d:1307` | `m:723-726` / `m:724` | `workerEnabled("PAYMENT_EXPIRY_WORKER", true)` (`d:1304`) | core_server (`StartWorkers`) + `m:724` | CD | default-ON gated; started when enabled; stopped by main |
| ReconciliationWorker (`ReconciliationWorkerV2`) | `d:3597` | `d:324/3747` | `d:3611` | `d:3612` | `m:741-744` / `m:742` | `workerEnabled("RECONCILIATION_WORKER", true)` (`d:3610`) | `StartWorkers` + `m:742` | CD | default-ON gated; started + stopped |
| OrderAutoCompleteWorker | `d:1359` | `d:325/3748` | `d:1366` | `d:1367` | `m:765-768` / `m:766` | `workerEnabled("ORDER_AUTO_COMPLETE_WORKER", true)` (`d:1365`) | `StartWorkers` + `m:766` | CD | default-ON gated; started + stopped |
| OutboxWorker | `d:1409` | `d:326/3749` | `d:1421` | `d:1422` | `m:819-822` / `m:820` | none (`d:1421` unconditional) | `StartWorkers` + `m:820` | CD | always registered/started/stopped |
| ProjectionWorker | `d:1834` | `d:327/3752` | `d:1843` | `d:1844` | `m:831-834` / `m:832` | `workerEnabled("PROJECTION_WORKER", false)` (`d:1842`; also evaluated `d:756` for other wiring) | `StartWorkers` + `m:832` | CD; SP (`ProjectionWorkerFull`) | default-OFF opt-in; gated; stopped by main |
| AuctionStartWorker | `d:1851` | `d:328/3753` | `d:1858` | `d:1859` | `m:837-840` / `m:838` | `workerEnabled("AUCTION_START_WORKER", true)` (`d:1857`) | `StartWorkers` + `m:838` | CD | default-ON gated; started + stopped |
| SearchUsersReconcileWorker | `d:3203` (inside gate) | `d:332/3754` | `d:3209` | `d:3210` | `m:843-846` / `m:844` | `searchESIndex != nil && workerEnabled("SEARCH_RECONCILE_WORKER", true)` (`d:3202`) | `StartWorkers` + `m:844` | — | conditional; nil/never started when ES or gate absent; stopped if nonnil |
| SearchForSaleReconcileWorker | `d:3220` (inside gate) | `d:336/3755` | `d:3226` | `d:3227` | `m:849-852` / `m:850` | `searchESIndex != nil && workerEnabled("SEARCH_FORSALE_RECONCILE_WORKER", true)` (`d:3219`) | `StartWorkers` + `m:850` | — | conditional; nil/never started when gate absent |
| SearchAuctionsReconcileWorker | `d:3239` (inside gate) | `d:341/3756` | `d:3245` | `d:3246` | `m:855-858` / `m:856` | `searchESIndex != nil && workerEnabled("SEARCH_AUCTIONS_RECONCILE_WORKER", true)` (`d:3238`) | `StartWorkers` + `m:856` | — | conditional; nil/never started when gate absent |
| AuctionEndWorker | `d:1867` | `d:342/3757` | `d:1876` | `d:1877` | `m:861-864` / `m:862` | `workerEnabled("AUCTION_END_WORKER", true)` (`d:1875`) | `StartWorkers` + `m:862` | CD | default-ON gated; started + stopped |
| SystemMonitoringWorker | `d:2120` | `d:343/3758` | **none** (`d:2125` commented) | **never** | `m:873-876` / `m:874` (inert) | none; `Start()` line commented `// TEMPORARILY DISABLED` (`d:2125`) | none | CD (field null check) | **unstarted; wired + stop block inert** |
| PayoutWorker | `d:2258` | `d:344/3759` (wrapper) | `d:2293` | `d:2294` | `m:747-750` / `m:748` | `cfg.Payout.EnableWorker` (`d:2280`; default false `config.go:467`) | `StartWorkers` when enabled + `m:748` | CD | default-OFF opt-in; constructed regardless, starts only when enabled |
| PayoutReconciliationWorker | `d:2334` (inside gate) | `d:345/3760` (noop wrapper if disabled `d:2355-2358`) | `d:2338` | `d:2339` | `m:753-756` / `m:754` | `cfg.Payout.EnableReconciliation` (`d:2333`; default false `config.go:468`) | `StartWorkers` when enabled + `m:754` | CD | default-OFF opt-in; disabled → `noopWorker` field |
| NegotiationExpireWorker | `d:1024` | `d:346/3761` | `d:1032` | `d:1033` | `m:783-786` / `m:784` | `workerEnabled("NEGOTIATION_EXPIRE_WORKER", true)` (`d:1031`) | `StartWorkers` + `m:784` | CD | default-ON gated; started + stopped |
| OrderOverdueReminderWorker | `d:1778` | `d:347/3762` | `d:1788` | `d:1789` | `m:777-780` / `m:778` | `workerEnabled("ORDER_OVERDUE_REMINDER_WORKER", true)` (`d:1787`) | `StartWorkers` + `m:778` | CD | default-ON gated; started + stopped |
| ResolutionTimeoutWorker | `d:3637` | `d:348/3763` | `d:3639` | `d:3640` | `m:801-804` / `m:802` | `workerEnabled("RESOLUTION_TIMEOUT_WORKER", true)` (`d:3638`) | `StartWorkers` + `m:802` | — | default-ON gated; started + stopped |
| AlertDetectionWorker | `d:3454` | `d:349/3764` | `d:3463` | `d:3464` | `m:795-798` / `m:796` | `workerEnabled("ALERT_DETECTION_WORKER", true)` (`d:3462`) | `StartWorkers` + `m:796` | CD | default-ON gated; started + stopped |
| SellerSubscriptionExpiryWorker | `d:1918` | `d:350/3765` | `d:1926` | `d:1927` | `m:807-810` / `m:808` | `workerEnabled("SELLER_SUBSCRIPTION_EXPIRY_WORKER", true)` (`d:1925`) | `StartWorkers` + `m:808` | — | default-ON gated; started + stopped |
| OutboxArchivalWorker | `d:1940` | `d:351/3766` | `d:1947` | `d:1948` | `m:825-828` / `m:826` | `workerEnabled("OUTBOX_ARCHIVAL_WORKER", true)` (`d:1946`) | `StartWorkers` + `m:826` | — | default-ON gated; started + stopped |
| OrderOverdueCancelWorker | `d:1962` | `d:352/3767` | `d:1970` | `d:1971` | `m:771-774` / `m:772` | `workerEnabled("ORDER_OVERDUE_CANCEL_WORKER", true)` (`d:1968`) | `StartWorkers` + `m:772` | — | default-ON gated; started + stopped |
| SubscriptionReconciliationWorker | `d:1985` | `d:353/3768` | `d:1992` | `d:1993` | `m:813-816` / `m:814` | `workerEnabled("SUBSCRIPTION_RECONCILIATION_WORKER", true)` (`d:1991`) | `StartWorkers` + `m:814` | — | default-ON gated; started + stopped |
| PaymentDiscoveryWorker | `d:2015` | `d:365/3769` | `d:2032` | `d:2033` | `m:735-738` / `m:736` | `workerEnabled("PAYMENT_DISCOVERY_WORKER", true)` (`d:2030`) | `StartWorkers` + `m:736` | — | default-ON gated; started + stopped |
| WithdrawalMonitoringWorker | `d:2079` | `d:354/3770` | `d:2085` | `d:2086` | `m:909-912` / `m:910` | `workerEnabled("WITHDRAWAL_MONITORING_WORKER", true)` (`d:2084`) | `StartWorkers` + `m:910` | — | default-ON gated; started + stopped |
| PushRetryWorker | `d:1524` | `d:355/3771` | `d:1531` | `d:1532` | `m:915-918` / `m:916` | `workerEnabled("PUSH_RETRY_WORKER", true)` (`d:1530`) | `StartWorkers` + `m:916` | — | default-ON gated; started + stopped |
| NotificationCleanupWorker (`CleanupWorker`) | `d:1547` | `d:356/3772` | `d:1549` | `d:1550` | `m:921-924` / `m:922` | `workerEnabled("NOTIFICATION_CLEANUP_WORKER", true)` (`d:1548`) | `StartWorkers` + `m:922` | — | default-ON gated; started + stopped |
| ChatMediaCleanupWorker | `d:1589` | `d:357/3773` | `d:1591` | `d:1592` | `m:927-930` / `m:928` | `workerEnabled("CHAT_MEDIA_CLEANUP_WORKER", true)` (`d:1590`) | `StartWorkers` + `m:928` | — | default-ON gated; started + stopped |
| PostTrashPurgeWorker | `d:1607` | `d:358/3774` | `d:1613` | `d:1614` | `m:963-966` / `m:964` | `workerEnabled("POST_TRASH_PURGE_WORKER", true)` (`d:1612`) | `StartWorkers` + `m:964` | — | default-ON gated; started + stopped |
| MediaReadinessWorker | `d:1630` | `d:359/3775` | `d:1636` | `d:1637` | `m:933-936` / `m:934` | `workerEnabled("MEDIA_READINESS_WORKER", true)` (`d:1635`) | `StartWorkers` + `m:934` | — | default-ON gated; started + stopped |
| EscrowIntegrityWorker | `d:3498` | `d:360/3776` | `d:3505` | `d:3506` | `m:879-882` / `m:880` | `workerEnabled("ESCROW_INTEGRITY_WORKER", true)` (`d:3504`) | `StartWorkers` + `m:880` | — | default-ON gated; started + stopped |
| TotalMoneyInvariantWorker | `d:3545` | `d:361/3777` | `d:3552` | `d:3553` | `m:885-888` / `m:886` | `workerEnabled("TOTAL_MONEY_INVARIANT_WORKER", true)` (`d:3551`) | `StartWorkers` + `m:886` | — | default-ON gated; started + stopped |
| SellerReputationRecomputeWorker | `d:2100` | `d:362/3778` | `d:2107` | `d:2108` | **none** / **—** | `workerEnabled("SELLER_REPUTATION_RECOMPUTE_WORKER", true)` (`d:2106`) | `StartWorkers` only | **no field reader anywhere** | **default-ON started; no production Stop; lifecycle gap** |
| PresenceSweeper (`presence.Sweeper`) | `d:1142` (`innerSweeper`) | `d:363/3788` | `d:1147` | `d:1148` | `m:891-894` / `m:892` | `presenceService != nil` (`d:1141`) && `workerEnabled("PRESENCE_SWEEPER", true)` (`d:1146`) | `StartWorkers` + `m:892` | — | conditional; nil when no presenceService |
| PresenceSubscriber (`realtime.PresenceSubscriber`) | `d:1143` (`innerSubscriber`) | `d:364/3789` | `d:1156` | `d:1157` | `m:897-900` / `m:898` | `presenceService != nil` (`d:1141`) && `workerEnabled("PRESENCE_SUBSCRIBER", true)` (`d:1155`) | `StartWorkers` + `m:898` | — | conditional; nil when no presenceService |
| SellerStoreImageReconciliationWorker | `d:2633` | `d:366/3779` | `d:2640` | `d:2641` | `m:903-906` / `m:904` | `sellerStoreImageReconciliationStartAllowed(cfg, log)` (`d:2639`): `cfg.Validate()` + `workerEnabled("SELLER_STORE_IMAGE_RECONCILIATION_WORKER", true)` (`d:464-472`) | `StartWorkers` + `m:904` | — | default-ON only when S3 config valid; constructed regardless |
| Rec6RefundDispatchWorker | `d:2057` | `d:367/3780` | `d:2064` | `d:2065` | `m:759-762` / `m:760` | `workerEnabled("REC6_REFUND_DISPATCH_WORKER", true)` (`d:2062`) | `StartWorkers` + `m:760` | — | default-ON gated; started + stopped |
| AuctionSettlementWorker | `d:1898` | `d:368/3781` | `d:1908` | `d:1909` | `m:867-870` / `m:868` | `workerEnabled("AUCTION_SETTLEMENT_WORKER", true)` (`d:1906`) | `StartWorkers` + `m:868` | — | default-ON gated; started + stopped |
| OrderPaymentTimeoutWorker | `d:1330` | `d:369/3782` | `d:1338` | `d:1339` | `m:729-732` / `m:730` | `workerEnabled("ORDER_PAYMENT_TIMEOUT_WORKER", true)` (`d:1336`) | `StartWorkers` + `m:730` | — | default-ON gated; started + stopped |
| SLAEscalationWorker | `d:1814` | `d:370/3783` | `d:1821` | `d:1822` | `m:789-792` / `m:790` | `workerEnabled("SLA_ESCALATION_WORKER", false)` (`d:1820`) | `StartWorkers` when enabled + `m:790` | — | default-OFF opt-in; constructed regardless |
| IdempotencyCleanupWorker | `d:1565` | `d:371/3784` | `d:1571` | `d:1572` | `m:945-948` / `m:946` | `workerEnabled("IDEMPOTENCY_CLEANUP_WORKER", true)` (`d:1570`) | `StartWorkers` + `m:946` | — | default-ON gated; started + stopped |
| MediaOrphanReconciliationWorker | `d:2660` | `d:372/3785` | `d:2667` | `d:2668` | `m:939-942` / `m:940` | `mediaOrphanReconciliationWorker.Enabled()` (`d:2665`; `Enabled()` = non-empty S3 access key + nonnil db, `media_orphan...go:96-98`) && `!strings.EqualFold(os.Getenv("DISABLE_MEDIA_ORPHAN_RECONCILIATION_WORKER"), "true")` (`d:2666`) | `StartWorkers` + `m:940` | — | conditional on S3 config/env; constructed regardless |
| RatingInvalidationWorker | `d:3013` | `d:373/3786` | `d:3019` | `d:3020` | `m:951-954` / `m:952` | `workerEnabled("RATING_INVALIDATION_WORKER", true)` (`d:3018`) | `StartWorkers` + `m:952` | — | default-ON gated; started + stopped |
| PromotionFinalizationWorker | `d:3104` | `d:374/3787` | `d:3109` | `d:3110` | `m:957-960` / `m:958` | `workerEnabled("PROMOTION_FINALIZATION_WORKER", true)` (`d:3108`) | `StartWorkers` + `m:958` | — | default-ON gated; started + stopped |

**Inventory facts (VERIFIED FACT):**
- 42 worker constructor sites exist in `InitServices`: **36 are constructed unconditionally on every `InitServices` call** and **6 conditionally** (2 presence wrappers `d:1141-1143`; 1 `PayoutReconciliationWorker` `d:2333-2334`; 3 search reconcile workers `d:3202-3203,3219-3220,3238-3239`). Therefore `Dependencies` may contain nil worker fields (presence/search) or a `noopWorker` wrapper for disabled payout reconciliation (`d:2355-2358`).
- 41 workers have a start registration in `workerStartups`; `SystemMonitoringWorker` has none. The registration is gated by the enable conditions in the table; 1 (`OutboxWorker`) is unconditional.
- 42 concrete worker types implement `Stop()` (all satisfy `Worker` interface `d:386-390`), but only 41 have a production shutdown call site in `m:` (all except `SellerReputationRecomputeWorker`; includes the never-started `SystemMonitoringWorker`).
- `appCtx` is passed to `InitServices` (`d:596`) but is **not referenced anywhere in the function body** (only occurrence of `appCtx` in `dependencies.go` is the parameter line). Workers derive cancellation from `context.Background()` or a stop channel; they have no parent `appCtx` lifecycle link.

No worker lifecycle is started implicitly by `InitServices`; worker goroutines are launched only by closures executed inside `StartWorkers` (`d:3864-3873`) — except non-worker service goroutines are outside this worker scope.

**Workers not in `Dependencies`:** All 42 concrete workers found under the inspected wiring are represented by one of the 42 `Dependencies` worker fields. Helper objects (`NewDBPushRetryQueue`, `NewProjectionAdminHandler`, `NewPayoutReconciliationService`, `NewRequiredWorkerLivenessRule`) are not standalone polling workers and are not counted. No additional background worker constructor was found in `dependencies.go` outside this set (`select-string worker.New`, `financeWorker.New`, `negotiationWorker.New`, `presence.New`, `realtime.NewPresenceSubscriber`).

---

## 4. Start and Stop Contract Analysis

All 42 worker implementations were read; exact method locations are in §15. **VERIFIED FACT** common contract:

- **Start is asynchronous and non-blocking:** every `Start()` launches a goroutine (`go w.run()` / `go w.loop()` / `go s.run()`) and returns; no worker `Start()` returns an error (interface is `Start()` only).
- **Start is guarded/idempotent:** all 42 lock a mutex and check a `running` boolean before setting state/ spawning; repeated `Start()` while running is a no-op (often with a warning log). Examples: `payment_expiry_worker.go:101-121`, `seller_reputation_recompute_worker.go:169-188`.
- **Stop is guarded/idempotent and safe before Start:** all 42 lock a mutex and return immediately when `!running`; calling Stop before Start or twice is a safe no-op (tests for many workers assert this; e.g. `escrow_integrity_worker_test.go:49-57`, `rec6_lifecycle_test.go:36-56`, `total_money_invariant_worker_test.go:49-57`).
- **Stop waits for the worker loop** to exit, either directly (`wg.Wait()` / receive done channel) or with a timeout select. `Stop()` is therefore potentially blocking.
- **No shared app context cancellation:** workers use `context.Background()` for `shutdownCtx` or a private stop channel; `appCtx` passed into `InitServices` is unused (`d:596` only). Graceful stop depends entirely on calling each worker's `Stop()`.
- **No worker-to-worker start dependency is expressed in these contracts**; each Start launches an independent goroutine that polls its own services. Shutdown order is therefore an ordering choice, not visibly enforced by a direct worker↔worker reference in the lifecycle code (see §7).

### Contract groups (VERIFIED FACT — method bodies inspected)

| Group | Count | Workers | Start behavior | Stop behavior |
|---|---:|---|---|---|
| A. Context + stopCh + bounded wait (10s) | 21 | `PaymentExpiryWorker`, `ReconciliationWorkerV2`, `OrderAutoCompleteWorker`, `OutboxWorker`, `ProjectionWorker`, `AuctionStartWorker`, `AuctionEndWorker`, `SystemMonitoringWorker`, `PayoutWorker`, `NegotiationExpireWorker`, `AlertDetectionWorker`, `SellerSubscriptionExpiryWorker`, `OutboxArchivalWorker`, `OrderOverdueCancelWorker`, `SubscriptionReconciliationWorker`, `WithdrawalMonitoringWorker`, `MediaReadinessWorker`, `PaymentDiscoveryWorker`, `AuctionSettlementWorker`, `OrderPaymentTimeoutWorker`, `IdempotencyCleanupWorker` | `context.WithCancel(context.Background())` + `stopCh`; goroutine; mutex guard | `cancelFn()` + `close(stopCh)`; waits with `select` `done` vs `time.After(10*time.Second)`; sets `running=false`; mutex guard |
| B. Context only + unbounded wait | 13 | `SearchUsersReconcileWorker`, `SearchForSaleReconcileWorker`, `SearchAuctionsReconcileWorker`, `PushRetryWorker`, `CleanupWorker` (`NotificationCleanupWorker`), `ChatMediaCleanupWorker`, `PostTrashPurgeWorker`, `EscrowIntegrityWorker`, `TotalMoneyInvariantWorker`, `SellerReputationRecomputeWorker`, `SellerStoreImageReconciliationWorker`, `RatingInvalidationWorker`, `PromotionFinalizationWorker` | `context.WithCancel(context.Background())`; goroutine; mutex guard | `cancelFn()`; `w.wg.Wait()` directly (no timeout); sets `running=false`; mutex guard |
| C. Stop channel/custom stop + bounded wait (10s), no context | 3 | `PayoutReconciliationWorker`, `ResolutionTimeoutWorker`, `Rec6RefundDispatchWorker` | no context; `stopCh` or custom `stop/done` channels; goroutine; mutex guard | close stop channel; wait via `done`/`wg` with `time.After(10*time.Second)`; mutex guard |
| D. Context + stopCh + unbounded direct wait | 2 | `OrderOverdueReminderWorker`, `SLAEscalationWorker` | context + stopCh; goroutine; mutex guard | `cancelFn()` + `close(stopCh)`; `w.wg.Wait()` directly; mutex guard |
| E. Stop channel only + unbounded direct wait | 1 | `Sweeper` (`presence.Sweeper`) | stopCh; goroutine; mutex guard | close stopCh; `s.wg.Wait()`; sets `running=false`; mutex guard |
| F. Stop channel only + pubsub cleanup + unbounded wait | 1 | `PresenceSubscriber` (`realtime.PresenceSubscriber`) | stopCh; goroutine; mutex guard | close stopCh; close pubsub (`_ = s.pubsub.Close()`); `s.wg.Wait()`; resets `pubsub`/version map; mutex guard |
| G. Stop channel + custom stopped channel + 30s bounded wait | 1 | `MediaOrphanReconciliationWorker` | `stopCh` + `stopped`; goroutine when `Enabled()`; mutex guard | close stopCh; wait `<-stopped` with `time.After(30*time.Second)`; sets `running=false`; mutex guard |

**Contract consequences (INFERENCE from code, no runtime execution):**
- Every worker's Stop is safe to invoke even when not started (guard returns immediately); calling Stop on all registered workers unconditionally is behavior-safe from the interface viewpoint.
- Main's shutdown is sequential, one worker at a time (`m:723-968`); timeout groups can add up to 10s/30s per worker in worst case; 17 workers (groups B, D, E, F = 13+2+1+1) wait without a timeout. Actual duration not measured.
- Startup errors from `Start()` cannot be reported via the interface (void); individual worker constructors/validation may fatal earlier (e.g. `PayoutWorker` constructor error is fatal at `d:2260-2262`), but worker `Start()` failures are not surfaced as errors; this is a contract fact, not an assessment of individual worker correctness.

---

## 5. SellerReputationRecomputeWorker Analysis

**VERIFIED FACT:**
- **Construction:** `sellerReputationRecomputeWorker := worker.NewSellerReputationRecomputeWorker(db, sellerRepository, outboxRepository, log.Logger)` at `d:2100-2106`.
- **Start path:** `if workerEnabled("SELLER_REPUTATION_RECOMPUTE_WORKER", true, log.Logger)` at `d:2106`; appends `workerStartups` closure at `d:2107-2114`; calls `sellerReputationRecomputeWorker.Start()` at `d:2108`; logs start at `d:2109-2113`; `StartWorkers(deps)` executes the closure (`d:3864-3873`, production call `m:204`). Default condition is ON unless env disables it.
- **Dependencies field:** declared `SellerReputationRecomputeWorker Worker` `d:362`, assigned `d:3778`; repository-wide scan of `.SellerReputationRecomputeWorker` found **zero field readers anywhere** (no tests, routes, or corpus_driver). This does not mean the worker is unnecessary; the worker runs through the startup closure and has real write surfaces documented in `seller_reputation_recompute_worker.go:105-123` (`seller_reputation_state`, `seller_profiles.tier`, outbox). Field being unread is a separate residue detail (`ARC-BE-004`), while the lifecycle defect is the missing stop call.
- **Stop path:** `main.go` contains no `SellerReputationRecomputeWorker` reference; `SellerReputationRecomputeWorker` has no other production consumer or alternative shutdown path; repo-wide search for `sellerReputationRecomputeWorker.Stop` yields no production call. Its `Stop()` implementation exists at `seller_reputation_recompute_worker.go:190-203` (`cancelFn()` then `w.wg.Wait()`, logs stopped).
- **Internal stop mechanism:** Start creates `w.shutdownCtx, w.cancelFn = context.WithCancel(context.Background())` at `seller_reputation_recompute_worker.go:179`, `go w.run()` at `:181`; loop selects `<-w.shutdownCtx.Done()` at `:224` vs ticker `:226` and invokes `RecomputeAllSellers(w.shutdownCtx)` (`:217,227`). Since context is derived from `context.Background()` and `appCtx` is unused by `InitServices` (`d:596` only), nothing cancels it during `core_server` graceful shutdown unless `Stop()` is called.
- **Conclusion:** **VERIFIED lifecycle gap** — default-ON worker starts, performs periodic work, but graceful `core_server` shutdown neither calls `Stop()` nor logs its shutdown; its goroutine has no parent-context cancellation; it ends only when the process exits. No evidence of data corruption from this gap was sought/proven (out of scope).

---

## 6. SystemMonitoringWorker Analysis

**VERIFIED FACT:**
- **Construction:** `systemMonitoringWorker := worker.NewSystemMonitoringWorker(db.Pgx().Pool(), log.Logger, worker.DefaultSystemMonitoringConfig())` at `d:2120-2124`.
- **Start path:** no active start. Line `d:2125` is `// TEMPORARILY DISABLED: systemMonitoringWorker.Start()`. No `workerStartups` append for it; no `workerEnabled` gate; repository-wide search finds no other `systemMonitoringWorker.Start()` call. `Start()` implementation exists at `system_monitoring_worker.go:83-103` and would spawn goroutine if called.
- **Dependencies field / stop path:** declared `SystemMonitoringWorker Worker` `d:343`, assigned `d:3758`; field read by `corpus_driver` summary (`CD:404`) and by `main.go` shutdown check `m:873-876`. Stop block at `m:873-876` is inert because `deps.SystemMonitoringWorker.IsRunning()` is always false (never started). `SystemMonitoringWorker.Stop()` (`system_monitoring_worker.go:105-129`) is safe no-op if `!running`; therefore even if called directly it would do nothing.
- **Consumer / function:** no production runtime consumer; the constructed worker never executes its monitoring loop. `corpus_driver` only checks non-nil for its inventory (`CD:404`); `internal/worker/system_monitoring_worker_test.go` tests standalone worker behavior, not production wiring.
- **Conclusion:** **VERIFIED inconsistent wiring** — worker is constructed, stored, exposed, and listed for shutdown but cannot run; the only disabling mechanism is a source comment. Whether this is intentional temporary disablement or abandoned wiring is **UNCONFIRMED**; no documented decision found in inspected files beyond the comment `TEMPORARILY DISABLED`.

---

## 7. Lifecycle Ownership Map

### Current flow (VERIFIED FACT)

```text
Construction
  InitServices(d:595-3863): per-worker constructor sites (42 sites; 36 unconditional, 6 conditional)
  -> local variables (e.g. d:1295, d:2100, d:2120, d:2334, d:3203...)

Registration
  InitServices: if/gate checks (workerEnabled / cfg / presence / S3 / ES)
  -> workerStartups = append(...) closures (41 sites d:1032...3639) + logs
  -> worker fields assigned in one struct literal (d:3648-3792; 42 worker fields)

Start
  m:203 deps := serverboot.InitServices(...)
  m:204 serverboot.StartWorkers(deps) -> drains workerStartups, calls closure .Start() (d:3864-3873)
  -> each worker.Start() creates goroutine + own shutdown context/stop channel

Runtime
  independent worker goroutines polling/reading/writing (internal/worker etc.)
  core_server serves HTTP; appCtx (m:160 signal.NotifyContext) passed to InitServices at d:596
  but NEVER used inside InitServices -> workers not linked to appCtx

Shutdown
  m:715 <-appCtx.Done()
  m:719-968: 41 hand-written `if deps.X != nil && deps.X.IsRunning() { deps.X.Stop(); log... }`
  m:972 rateLimiter.Stop()
  m:977-982 srv.Shutdown(ctx 30s)
  m:984 log "Server exited"

Stop
  Worker.Stop() called only from those 41 main.go blocks (or tests)
  -> SellerReputationRecomputeWorker: NO call anywhere in production
  -> SystemMonitoringWorker: block exists m:873-876 but IsRunning() always false
```

### Ownership answers (VERIFIED FACT)

- **Who owns the worker list?** Split: `InitServices` owns construction + start registration (`workerStartups` closures + `Dependencies` fields); `cmd/core_server/main.go` independently owns shutdown membership/order via hardcoded field checks. There is no single list of workers in one place. `Dependencies.workerStartups` is unexported (`d:382`) and consumed only by `StartWorkers`.
- **Who decides a worker may start?** `InitServices` inline gate (`workerEnabled`, `cfg.Payout.*`, `presenceService != nil`, `searchESIndex != nil`, S3 config checks, `Enabled()`, or unconditional), at each construction site. `StartWorkers` itself makes no enable decision; it executes already-recorded closures.
- **Who decides a worker must stop?** `cmd/core_server/main.go` startServer's manual block (`m:719-968`), with its own `IsRunning()` pre-check.
- **Are startup and shutdown decisions in two different locations?** YES: `dependencies.go` (InitServices) vs `main.go` (startServer); exact membership and order differ.
- **Is there a third worker list?** `requiredWorkerSpecs` (`d:3800-3840+`; 6 entries: PaymentExpiry, OrderPaymentTimeout, PaymentDiscovery, Rec6RefundDispatch, OrderOverdueCancel, AuctionSettlement) is a third, separate *liveness inspection* list (for monitoring/alerting), not a start/stop authority but another hand-maintained list of worker names/checks (`workerLivenessProvider`, `d:3828-3840`). Also `corpus_driver` has its own summary list of 13 worker fields (`CD:394-406`) — a fourth read-only inventory. Neither owns start/stop, but they show additional manual enumeration.
- **Any worker with self-managed lifecycle?** No worker starts/stops another; each worker only owns its own goroutine/stop signal after explicit Start/Stop calls. No background goroutine auto-starts workers in `InitServices`.
- **Does `Dependencies` only store references or act as lifecycle owner?** It stores 42 worker fields/lifecycle closures; `StartWorkers` operates on `workerStartups` (start authority). It has no stop list/method; effective stop authority is in `main.go`. So `Dependencies` is partial state carrier with no symmetric lifecycle contract.
- **Does `main.go` know worker details belonging elsewhere?** YES: `main.go` explicitly knows all 41 worker field names, shutdown order, and `IsRunning()` checks (`m:719-968`); this duplicates worker-membership knowledge that belongs with construction/start in `serverboot`.

### Shutdown ordering fact

- Start registration order (`d:1032` NegotiationExpire → ... → `d:3639` ResolutionTimeout) and shutdown order (`m:723` PaymentExpiry → ... → `m:963` PostTrashPurge) are different. `main.go` comment says "Shutdown all workers in dependency order" (`m:719-720`) but no explicit worker-to-worker dependency declaration/test proving a required order was found in lifecycle code. **UNCONFIRMED** whether order is behaviorally required; preserve existing order in any convergence unless ChatGPT directs otherwise.

---

## 8. corpus_driver Impact

**VERIFIED FACT:**
- `corpus_driver` calls `serverboot.InitServices(context.Background(), db, firebaseClient, midtransClient, redisClient, log, cfg, true)` at `CD:146`.
- It explicitly does **not** call `serverboot.StartWorkers`: comment `CD:143-145` states the point is to leave worker goroutines dormant for deterministic timing; it also prints `"Worker goroutines: NOT STARTED (corpus_driver intentionally skips StartWorkers)."` at `CD:421`.
- `scenario_projection` uses `deps.ProjectionWorkerFull` (`SP:39`) and calls synchronous methods (`GetProjectionStatus`, `RebuildAll`, etc.) without starting the worker; its step 1 asserts `pw.IsRunning()` is false (`SP:57-62`). `scenario_d11` uses `deps.OrderService` (`CD` sibling `scenario_d11.go:146,225,229`), not a worker.
- `printServiceGraphSummary` reads 13 worker fields as non-nil booleans (`CD:394-406`); it does not call Start/Stop.
- There is no `corpus_driver`-specific worker start/stop lifecycle; it shares `InitServices` construction graph only and relies on workers being dormant.
- **Impact of a single-authority design:** because `InitServices` is already construction-only and `StartWorkers`/new `StopWorkers` are explicit methods, moving stop membership into `serverboot` does not force production startup/shutdown onto `corpus_driver` as long as `InitServices` does not auto-start workers and `corpus_driver` continues not to call `StartWorkers`/`StopWorkers`. `ProjectionWorkerFull` and the summary fields must remain readable for corpus_driver or its summary must be updated in the same scope; otherwise compile/test impact. No behavior change to `scenario_projection` step 1 is intended.

---

## 9. Root Cause

**VERIFIED structural root cause:**
1. **Two manually maintained membership authorities:** start membership is encoded as inline closures appended inside `InitServices` (`d:1032...3639`), while shutdown membership is encoded as a second hardcoded sequence of `deps.X.IsRunning()/Stop()` blocks in `main.go` (`m:723-968`). Nothing links them mechanically; no parity check/test exists.
2. **Asymmetric edits:** `SellerReputationRecomputeWorker` was added to construction/start/field (`d:2100-2114,3778`) without adding a corresponding `main.go` stop block; `SystemMonitoringWorker` had its Start line commented out (`d:2125`) while construction (`d:2120`), field assignment (`d:3758`), corpus summary read (`CD:404`), and main stop block (`m:873-876`) remained.
3. **No shared cancellation path that would compensate:** `InitServices` accepts `appCtx` but never uses it (`d:596`), and all worker implementations derive shutdown from `context.Background()`/private stop channels. Calling `Stop()` is the only graceful signal; missing stop call is therefore not masked by context cancellation.
4. **Why drift persisted:** **UNCONFIRMED** historical reason. Current code has no record of why `SystemMonitoringWorker` was temporarily disabled (source comment only `d:2125`) or when SellerReputation stop was omitted. No tests found asserting start/stop membership parity; existing tests check gate source strings for some workers and StartWorkers idempotence, not shutdown completeness.

**INFERENCE:** Multiple independent inventory lists (`main` stop list, `requiredWorkerSpecs` liveness list, `CD` summary list) increase the chance of divergence; the concrete two mismatches prove divergence has already occurred.

---

## 10. Canonical Design Recommendation

**DESIGN RECOMMENDATION (not implemented):** Make `serverboot` the single lifecycle owner for workers it constructs. Keep it small; no new framework, no generic registry abstraction, no new worker interface.

Minimum design shape:
1. **One serverboot-owned lifecycle collection** (unexported in `serverboot`), populated at the same point where a worker passes its start gate in `InitServices`. Each registered entry carries the worker reference (existing `Worker` interface `d:386-390`) and the existing `Start` closure/log (or a small start/stop pair if the closure form is kept). Do not maintain a second separate hand-written list in `main.go`.
2. **Preserve current start semantics:** `StartWorkers(deps)` continues to invoke recorded starts in registration order, is a no-op for nil deps and consumes registrations (existing idempotency at `d:3864-3873`). `corpus_driver` continues to call only `InitServices` and never auto-starts.
3. **Add one stop operation owned by `serverboot`:** e.g. `StopWorkers(deps *Dependencies)` (name is a recommendation) invoked once by `main.go` during shutdown. It stops the registered/started workers in the single authoritative order. **Preserve the existing `main.go` shutdown order** (or have ChatGPT explicitly decide that an ordering change is safe); do not silently switch to reverse-start without a decision, because dependency-order necessity is **UNCONFIRMED**. `main.go` replaces the entire `m:719-968` worker block with this one call, retaining `rateLimiter.Stop()` (`m:972`) and `srv.Shutdown` (`m:977-982`) ordering unchanged unless separately decided.
4. **Worker safety already supports unconditional Stop:** all 42 concrete `Stop()` implementations guard with `if !running { return }`; therefore stopping registered entries is safe even if an entry was registered but not started (e.g. disabled at runtime). Register lifecycle membership only inside the existing gate (when the gate passes) for clarity; disabled/never-constructed workers are not members. `noopWorker.Stop()` is already a no-op (`d:3886`).
5. **Anomaly resolutions required before/during implementation:**
   - `SellerReputationRecomputeWorker`: include its stop in the single authority (it is registered by default when enabled; stop must be invoked at shutdown). This closes the proven gap.
   - `SystemMonitoringWorker`: needs an explicit architectural decision from ChatGPT (not a business truth question): either (a) wire `Start()` through the gate and single lifecycle (and keep stop), or (b) remove its construction/field/stop-listing/dead wiring if disabled is intended. Do **not** silently enable a temporarily disabled worker or silently remove it as part of mechanical refactor without a decision. During investigation, no behavior was changed.
   - `ProjectionWorker`: note `workerEnabled("PROJECTION_WORKER", false, ...)` is called twice (`d:756` and `d:1842`); this duplicates evaluation/logging. It can be resolved inside the same lifecycle scope if ChatGPT authorizes, but is not the core defect.
6. **Fields on `Dependencies`:** do not expand this scope to removing all unused fields (`ARC-BE-004`); keep fields needed by `corpus_driver` summary and `ProjectionWorkerFull`. `main.go` no longer reads them for lifecycle once `StopWorkers` exists; the unused `SellerReputation` field removal belongs to ARC-BE-004 review.
7. **No new global DI framework or generic scheduler:** existing `Worker` interface and `workerStartups` concept are enough; a single ordered lifecycle record in `serverboot` satisfies the requirement without abstraction expansion.

**Why `serverboot` rather than `main.go`:** `serverboot` already constructs all workers, owns their start closures, and owns `StartWorkers`; it has full knowledge of each worker type and gates. `main.go` should only own process concerns (config load, infra, HTTP serve, signal, rate limiter, server shutdown, calling lifecycle entry points). Keeping shutdown membership in `main.go` is the current duplicated authority.

---

## 11. Status and Severity Recommendation (no automatic registry edit)

- **Recommended registry status for ARC-BE-002:** `CONFIRMED`.
  - Definition fit: evidence proves a real architectural defect (duplicated lifecycle authority with concrete drift), root cause mechanism is identified (two manual independent membership lists; appCtx unused), and ownership/authority analysis is complete (serverboot vs main.go vs Dependencies vs third lists). Evidence is sufficient; no hypothesis is needed beyond historical provenance/SystemMonitoring rationale, which do not block the defect classification.
  - Note on transition: registry currently has `IDENTIFIED`; the normal transition path is `IDENTIFIED → INVESTIGATING → CONFIRMED`. This investigation was performed under this task while registry was not edited; proposed update can record `INVESTIGATING → CONFIRMED` or direct `CONFIRMED` with note "investigation performed 2026-12-16 per assessment 02". No registry change was applied automatically per task instruction.
- **Severity recommendation:** keep `P2` (engineering/operational debt) — no evidence in this investigation of data/money loss, unauthorized state, or core-flow failure. The missing Stop call is a real lifecycle gap but process termination still ends the goroutine; whether interrupted in-flight recompute has business impact was not proven and is out of scope. Do not downgrade to P3 (not cosmetic); do not upgrade to P0/P1 without impact proof.
- **Other findings unchanged:** ARC-BE-001 etc. not modified; this investigation does not expand them.

---

## 12. Suggested Implementation Scope (for future, not started)

Single bounded scope: **Converge backend worker lifecycle authority (ARC-BE-002)**.

In scope:
- `backend/internal/serverboot/dependencies.go`: record worker start/stop lifecycle membership in one serverboot-owned collection at existing gate points; add/expose one stop operation; keep `InitServices` construction-only and `StartWorkers` behavior/idempotency; no new generic framework.
- `backend/cmd/core_server/main.go`: replace `m:719-968` manual worker stop blocks with one `serverboot` lifecycle call; keep `rateLimiter.Stop()` / `srv.Shutdown` sequence.
- Resolve `SellerReputationRecomputeWorker` stop inclusion; resolve `SystemMonitoringWorker` by explicit ChatGPT decision (wire or remove/disable cleanly).
- Update/add tests directly affected; maintain corpus_driver compatibility.
- Bounded cleanup of lifecycle-related test/proof assertions in the same scope; do not touch handler/payment/business logic, all worker algorithms, or unrelated composition-root debt (ARC-BE-001/003/004/005 left separate).

Acceptance concept: one place determines worker start/stop membership; `main.go` has no per-worker field lifecycle list; no started worker lacks stop; disabled worker does not appear as active; shutdown order decision implemented and tested.

---

## 13. Required Positive and Negative Proof (after implementation later)

**Positive proof:**
- Unit/contract proof that every worker registered by `InitServices` for start is represented in the single lifecycle authority and receives `Stop()` through the single shutdown operation when running; if a fake/worker seam is not added, a focused test over the lifecycle record proves start/stop pairing for all entries.
- Explicit proof for `SellerReputationRecomputeWorker`: it is registered/started under default-ON gate and its `Stop()` is invoked by the single shutdown operation (test/fake or source-order assertion updated to the new authority).
- Explicit proof for every worker still in production wiring: `StartWorkers` starts only gated entries and does not auto-start on `InitServices`; `StopWorkers` stops all started entries in the intended order and is safe when fields/workers are nil/disabled.
- Compile/build proof for `cmd/core_server` and `cmd/corpus_driver`.

**Negative proof:**
- No `deps.*.Start()`/`deps.*.Stop()`/`IsRunning()` per-worker lifecycle calls remain in `cmd/core_server/main.go` (the shutdown block `m:719-968` replaced by the single call).
- No started worker exists that is absent from the single stop authority (membership parity assertion/test); `SellerReputationRecomputeWorker` no longer has a missing-stop gap; `SystemMonitoringWorker` cannot be listed for stop while never started (or is intentionally active per ChatGPT decision).
- `StartWorkers` remains idempotent/no-op after first call (preserve `seller_store_image_reconciliation_worker_gate_test.go:98-107` contract).
- `corpus_driver` still does not call `StartWorkers`/stop and `scenario_projection` still observes `ProjectionWorkerFull.IsRunning() == false` (`SP:57-62`).
- Existing worker lifecycle contract tests remain valid: Stop before Start and double Stop are no-ops; no double-close panic.
- No source-text test regressions: update/verify `serverboot/reconciliation_worker_gate_test.go:67-77` gate pattern, `serverboot/seller_store_image_reconciliation_worker_gate_test.go:98-107` StartWorkers idempotency, and `internal/worker/notification_policy_filters_contract_test.go:99-133` setup→gate→StartWorkers ordering as needed.

---

## 14. Remaining Unknowns

1. **SystemMonitoringWorker intent (UNCONFIRMED):** only evidence of disablement is `// TEMPORARILY DISABLED` comment at `d:2125`; whether to start or remove it is an architectural decision for ChatGPT, not provable from source.
2. **Historical root cause (UNCONFIRMED):** why/when SellerReputation stop was omitted and SystemMonitoring start commented out; Git history was not used as design authority and was not inspected.
3. **Shutdown ordering requirement (UNCONFIRMED):** `main.go` comments call it dependency order (`m:719-720`), but no explicit worker-to-worker dependency/order test was found; must preserve current order in first convergence unless ChatGPT proves otherwise.
4. **Runtime impact of missing stop (UNCONFIRMED):** no runtime test; whether in-flight `RecomputeAllSellers` can be cut off mid-write at process exit or whether DB transaction safety handles it was not audited (business/worker correctness out of scope).
5. **Unbounded Stop waits (UNCONFIRMED behavior at runtime):** 17 workers' `Stop()` wait without timeout (group B/D/E/F); actual worst-case shutdown duration and potential hang risk not measured/tested.
6. **Tests/build were not run** per read-only instruction; statements about tests are based on source inspection only.
7. **Other consumers:** field-read scan found no test/route consumer of worker fields except `CD`/`SP` and `main.go`; `internal/worker/*_test.go` tests workers standalone but an exhaustive per-worker test inventory was not required for lifecycle determination. Whether any future feature depends on `Dependencies` worker fields for other purposes is unknown.
8. **Minor additional observation (not a new finding/issue):** `workerEnabled("PROJECTION_WORKER", false, log.Logger)` is evaluated twice in `InitServices` (`d:756`, `d:1842`); whether this duplicate log/evaluation is intentional was not determined.

---

## 15. Exact Source References

### Composition-root / wiring
- `backend/internal/serverboot/dependencies.go`:
  - `Dependencies` struct incl. `workerStartups`: `:220-383`; 42 worker fields `:322-374`; `Worker` interface `:386-390`.
  - `workerEnabled`: `:417-455`; `sellerStoreImageReconciliationStartAllowed`: `:457-472`; `appCtx` parameter only `:596`.
  - `InitServices`: `:595-3863`; all 41 `workerStartups = append(...)` registrations `:1032,1147,1156,1306,1338,1366,1421,1531,1549,1571,1591,1613,1636,1788,1821,1843,1858,1876,1908,1926,1947,1970,1992,2032,2064,2085,2107,2293,2338,2640,2667,3019,3109,3209,3226,3245,3463,3505,3552,3611,3639`.
  - `Dependencies` literal: `:3648-3792`; worker assignments `:3746-3789`; `requiredWorkerSpecs`/liveness provider: `:3800-3848`.
  - `StartWorkers`: `:3864-3873`.
  - `workerEnabled` default values / gates: `:1031,1141,1146,1155,1304,1336,1365,1530,1548,1570,1590,1612,1635,1787,1820,1842,1857,1875,1906,1925,1946,1968,1991,2030,2062,2084,2106,2280,2333,2639,2665-2666,3018,3108,3202,3219,3238,3462,3504,3551,3610,3638`.
  - `SystemMonitoringWorker` construct/disable: `:2120-2125`; assigned `:3758`.
  - `SellerReputationRecomputeWorker` construct/start: `:2100-2115`; assigned `:3778`; no stop reader.
- `backend/cmd/core_server/main.go`:
  - signal context `:160`; `InitServices`/`StartWorkers`: `:203-204`; `SetupRoutes`: `:210`; `startServer`: `:684-985`; shutdown blocks `:719-968`; rate limiter `:972`; `srv.Shutdown` `:977-982`; exit `:984`.
  - Stop blocks exact lines: `:723-726,729-732,735-738,741-744,747-750,753-756,759-762,765-768,771-774,777-780,783-786,789-792,795-798,801-804,807-810,813-816,819-822,825-828,831-834,837-840,843-846,849-852,855-858,861-864,867-870,873-876,879-882,885-888,891-894,897-900,903-906,909-912,915-918,921-924,927-930,933-936,939-942,945-948,951-954,957-960,963-966`.
- `backend/cmd/corpus_driver/main.go`: `InitServices` reuse `:146`; comment skip StartWorkers `:143-145`; summary worker checks `:394-406`; print "NOT STARTED" `:421`; `scenario_d11.go:146,225,229`; `scenario_projection.go:39,57-62`.

### Worker implementation contract references (examples/representatives per group; all 42 methods scanned)
- Group A: `backend/internal/worker/payment_expiry_worker.go:101-154` (Start/Stop/IsRunning); `outbox_worker.go:218-284`; `auction_start_worker.go:85-138`; `system_monitoring_worker.go:83-135`; `finance/worker/payout_worker.go:295-349`.
- Group B: `seller_reputation_recompute_worker.go:169-206`; `cleanup_worker.go:74-111`; `search_users_reconcile_worker.go:60-89`; `seller_store_image_reconciliation_worker.go:165-202`; `promotion_planned_finish_worker.go:90-116`; `rating_invalidation_worker.go:76-114`.
- Group C: `finance/worker/payout_reconciliation.go:347-391,530`; `resolution_timeout_worker.go:39-68`; `rec6_refund_dispatch_worker.go:92-139`.
- Group D: `order_overdue_reminder_worker.go:129-181`; `sla_escalation_worker.go:122-175`.
- Group E: `backend/internal/presence/sweeper.go:62-97`.
- Group F: `backend/internal/realtime/presence_subscriber.go:42-84`.
- Group G: `media_orphan_reconciliation_worker.go:94-150` (Enabled `:96-98`; Start `:112`; Stop `:131`; IsRunning `:150`).

### Tests / config references inspected
- `backend/internal/serverboot/reconciliation_worker_gate_test.go:40-52` (source-string gate pin), `auction_worker_gate_test.go:30-118`, `seller_store_image_reconciliation_worker_gate_test.go:98-107` (StartWorkers idempotence), `internal/worker/notification_policy_filters_contract_test.go:99-133` (source ordering `ValidatePolicyFilters` before `StartWorkers`), worker lifecycle tests (`escrow_integrity_worker_test.go:25-57`, `rec6_lifecycle_test.go:36-78`, `total_money_invariant_worker_test.go:25-57`, `seller_store_image_reconciliation_worker_lifecycle_test.go:61-87`, `search_users_reconcile_worker_test.go:57-109`, `sla_restart_lifecycle_test.go:37-67`, `seller_reputation_recompute_worker_test.go:793-839`).
- `backend/internal/config/config.go:317-321,467-468` (payout flags default false).

### Read-only commands used
- File/line introspection scripts: counted 42 worker fields, 41 startup append sites, 41 main stop checks; parsed Start/Stop bodies, names, enable gates; grep/Select-String for references to `SellerReputationRecomputeWorker`, `SystemMonitoringWorker`, `appCtx`, worker stop/start calls, and `workerEnabled` gate lines. No tests/build/linter/formatter run; no source changes.

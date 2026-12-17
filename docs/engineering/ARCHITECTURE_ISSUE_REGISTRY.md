# HiShumi Central Architecture Issue Registry

**Status:** ACTIVE / Phase 2 - Backend Assessment 02: ARC-BE-001, ARC-BE-002, ARC-BE-003, ARC-BE-004, and ARC-BE-005 CLOSED and locked; Mobile Payment Contract Convergence completed and closed: ARC-MOB-001 and ARC-MOB-002 CLOSED and locked.
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`, and governed by `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.
**Rule:** An identified issue is not automatically a confirmed architectural defect. Never fabricate findings or counts.

ID namespaces:

- `ARC-BE-XXX` — Backend (`backend/`)
- `ARC-MOB-XXX` — Mobile (`apps/mobile/`)
- `ARC-ADM-XXX` — Admin (`apps/admin/`)
- `ARC-WEB-XXX` — Website (`apps/web/`)
- `ARC-CROSS-XXX` — Cross-application (contract/authority divergence spanning two or more applications)

Allowed classifications:

- `CANONICAL / REQUIRED` — current truth, keep (correct if implementation is wrong).
- `OBSOLETE` — replaced, rejected, or unneeded; purge end-to-end when proven.
- `OVERCOMPLICATED` — works but carries unjustified complexity; simplify to canonical model.
- `DUPLICATED` — two or more authorities/implementations for the same concept.
- `MISPLACED RESPONSIBILITY` — logic lives in the wrong layer/owner.
- `INCOMPLETE` — canonical capability missing or partial; implement minimum canonical gap.
- `AMBIGUOUS` — authority unclear; do not delete, do not implement; gather evidence or route to Owner.

Allowed severities (per `cara-kerja.md` §7): `P0` (stop release), `P1` (domain/internal-beta blocker), `P2` (operational/engineering debt), `P3` (cosmetic/nonblocking).

Allowed statuses:

- `IDENTIFIED` — recorded, not yet investigated.
- `INVESTIGATING` — evidence being gathered; audit stops when sufficient.
- `CONFIRMED` — evidence proves a real architectural defect with root cause + authority analysis.
- `READY` — confirmed, scoped, queued with one acceptance gate.
- `IN PROGRESS` — the single active implementation scope.
- `VERIFYING` — implementation done, proofs running.
- `CLOSED` — closure evidence on file, scope locked.
- `DEFERRED` — consciously postponed with reason + re-entry trigger.
- `UNRESOLVED` — blocked on missing authority or Owner decision; never silently closed.

Status transitions (normal path):

```text
IDENTIFIED → INVESTIGATING → CONFIRMED → READY → IN PROGRESS → VERIFYING → CLOSED
```

Side transitions: any non-closed state → `DEFERRED` (with reason) or → `UNRESOLVED` (with blocker). `CLOSED` reopens only on a legitimate trigger (see Program Control Document §E.6); reopening creates a NEW issue ID referencing the old one, never a silent status flip.

---

## Issue Index

| ID | Title | Application | Classification | Severity | Status |
|----|-------|-------------|----------------|----------|--------|
| ARC-BE-001 | HTTP handlers and payment/role business logic live inside serverboot composition root | Backend | MISPLACED RESPONSIBILITY | P2 | CLOSED |
| ARC-BE-002 | Worker start/stop lifecycle split between two manual lists and drifted | Backend | DUPLICATED | P2 | CLOSED |
| ARC-BE-003 | Dead shipping stub service and stub repositories in dependencies.go | Backend | OBSOLETE | P3 | CLOSED |
| ARC-BE-004 | Dependencies struct exposes fields with zero readers | Backend | OBSOLETE | P3 | CLOSED |
| ARC-BE-005 | Dangerous-dormant worker guard is unbound in production (empty registry, no caller) | Backend | OBSOLETE | P2 | CLOSED |
| ARC-MOB-001 | Mobile payment resource parser incompatible with backend no-verdict status | Mobile | INCOMPLETE | P2 | CLOSED |
| ARC-MOB-002 | Buyer payment result does not invoke canonical on-demand payment sync | Mobile | INCOMPLETE | P2 | CLOSED |

Counters (factual, 2026-12-17): identified = 0, confirmed = 0, closed = 7, deferred = 0, unresolved = 0.

---

## Issue Records

### ARC-BE-001 — HTTP handlers and payment/role business logic live inside serverboot composition root

- **Application:** Backend (`backend/internal/serverboot/`, consumed by `backend/cmd/core_server/routes_core.go` and `backend/cmd/corpus_driver/main.go`)
- **Category (anti-pattern):** Misplaced Responsibility
- **Classification:** MISPLACED RESPONSIBILITY
- **Severity:** P2 (engineering/structural debt per `cara-kerja.md` §7; no proven runtime blocker, money loss, or data corruption observed in this mapping; not cosmetic so not P3)
- **Status:** CLOSED (all three implementation stages reconciled COMPLETE on the actual repository 2026-12-17; closure accepted; scope locked)
- **Evidence:** Package header states the file is the relocated former `cmd/core_server/main` symbols ("relocated verbatim", `backend/internal/serverboot/dependencies.go:1-8`). Inside the same file as the dependency graph: `CorePaymentHandler` struct `dependencies.go:3895-3938`; helper `resolveOrderPaymentAmounts:3989`; HTTP handler methods `CreatePayment:4049`, `ListPaymentMethods:4586`, `ListPreOrderPaymentMethods:4700`, `InitiateBillingPayment:4816`, `CreateBillingPayment:4912`, `createMidtransTransaction:5018`, `isDefinitiveMidtransSnapRefusal:5070`, `compensateDefinitiveMidtransRefusal:5081`, `SyncPayment:5123`, `GetPayment:5218`; `CreatePayment` contains domain rules (order ownership/payability/window checks, `dependencies.go:4060-4130`). Billing payment-intent protocol lives in `backend/internal/serverboot/payment_billing_intent.go:1-393` (handler methods `claimBillingPaymentIntent:49`, `claimBillingPaymentWithActive:108`, `claimBillingPaymentWithoutActive:206`, `createBillingPaymentTx:354`; pgx `Tx` locking/two-shape restart protocol). Payment-intent reuse lifecycle verdict lives in `backend/internal/serverboot/payment_intent_lifecycle.go:1-123` (`decidePaymentIntentReuse`, handler method `waitForPersistedPayment:96`). `CoreUserHandler` in `dependencies.go:5314-5421` implements `SetRole:5333` with capability check, self-escalation guard, role validation, and DB role update; the field comment at `:227` still says "Legacy stub - will be replaced". Producers: `serverboot.InitServices` constructs both handlers (`dependencies.go:3654`, `:3666`). Consumers: production routes `backend/cmd/core_server/routes_core.go:254,255,259,260,261,262` (payments) and `:788-789` (admin role); `cmd/corpus_driver/main.go:384` checks `PaymentHandler`; tests read source text from `dependencies.go` (e.g. `serverboot/payment_method_default_killed_test.go:19-27`). Current ownership: `serverboot` owns assembly and HTTP/payment-intent/role behavior for these surfaces; sibling domains already own HTTP handlers in `delivery/http` packages (e.g. `internal/integration/payment/delivery/http/payment_webhook_handler.go`, `internal/commerce/order/delivery/http/order_handler.go`).
- **Root cause:** UNKNOWN — investigating (header records a mechanical relocation of former `cmd/core_server/main` symbols into `serverboot`; whether handler extraction was ever scoped/decided is not recorded in inspected files)
- **Impact:** Changes to payment creation, billing payment intent, Midtrans compensation, or role assignment require editing the composition-root package/file rather than a domain delivery/application owner; the package cannot be read/reviewed as assembly-only; handler behavior, DB transactions, and HTTP response rules are coupled to the wiring file; `serverboot` imports business/persistence/infrastructure packages directly for these handlers (enhancing dependency mass). No runtime failure is proven by this evidence alone.
- **Canonical authority:** UNDETERMINED (candidate owners would be payment/role `delivery/http` and their application/billing services; not declared here)
- **Proposed resolution:** In a future bounded scope (not this session), evaluate extraction of these HTTP handlers to their domain `delivery/http` packages and payment-intent/role rules to their canonical application/service owners, leaving `serverboot` with construction only. Must preserve existing proof/tests or move them with the code.
- **Dependencies:** None
- **Related issues:** ARC-BE-002 (same composition-root concentration; distinct responsibility finding)
- **Owner decision required:** NO
- **Closure evidence:** Implemented, reconciled against the actual repository, and accepted 2026-12-17; all three implementation stages verified COMPLETE. **Step 1 — Role Handler Extraction:** `RoleHandler` extracted to `backend/internal/platform/admin/delivery/http/role_handler.go`; role authority remains `auth.RoleCheckerDB.SetRole` (`backend/internal/identity/auth/role_checker_db.go:316`) with typed `ErrInvalidRole`/`ErrSelfEscalation` sentinels (`:304-307`); `Dependencies.RoleHandler` is wired via `adminHTTP.NewRoleHandler(roleChecker, log)` (`backend/internal/serverboot/dependencies.go:219,545,3627`); production route `PUT /api/v1/admin/users/:id/role` uses `deps.RoleHandler.SetRole` (`backend/cmd/core_server/routes_core.go:787-789`); handler tests preserved (`backend/internal/platform/admin/delivery/http/role_handler_test.go`) and no competing role handler authority remains. **Step 2 — Billing Payment Intent & Promotion Funding Guard Extraction:** `BillingPaymentInitiationService` is the canonical billing payment-intent application authority (`backend/internal/finance/billing/application/billing_payment_initiation_service.go`); `PromotionFundingPaymentGuard` is the consumer-side contract (`:43-53`) implemented by `PromotionContractService` (`backend/internal/pricing/promotion/contract/application/payment_funding_guard.go:18,33-98`); payment claim protocol, lock ordering (payment → billing → contract), bounded retry, database clock, eligibility, fee, and transaction semantics preserved; `serverboot/payment_billing_intent.go` is purged and ownership proof passes (`backend/internal/finance/billing/application/billing_intent_ownership_test.go`). **Step 3 — Payment Application & HTTP Delivery Extraction:** payment application services and lifecycle live under `backend/internal/integration/payment/application/` (`payment_initiation_service.go`, `payment_query_service.go`, `payment_intent_lifecycle.go`, `canonical_finalization_service.go`, `snap_service.go`); `PaymentHandler` is the HTTP delivery authority (`backend/internal/integration/payment/delivery/http/payment_handler.go`); `CorePaymentHandler`, payment lifecycle helpers, and legacy HTTP DTOs no longer live in `serverboot`; production routes use `deps.PaymentHandler` (`routes_core.go:254-262`) and webhook uses `deps.PaymentWebhookHandler` (`routes_core.go:86-88`); wiring connects `SnapService`, `BillingPaymentInitiationService`, `PromotionContractService`, `BillingService`, repositories, webhook/finalization, and discovery/sync authorities (`dependencies.go:696-724,1138,1938-1962,2976-2983,3584-3629`) with no active duplicate authority; residue proofs pass (`backend/internal/serverboot/payment_ownership_residue_test.go`, `payment_snap_authority_residue_test.go`). Final reconciliation against the actual repository confirmed targeted tests PASS across all three stages. Note: stale pre-extraction snapshot references in `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md` (e.g. `serverboot/payment_billing_intent.go`, `serverboot/payment_intent_lifecycle.go`) are recorded for synchronization in the next architecture mapping work; they are not a closure blocker. Final decision: CLOSED — composition root responsibility boundary extracted and verified.

### ARC-BE-002 — Worker start/stop lifecycle split between two manual lists and drifted

- **Application:** Backend (`backend/internal/serverboot/dependencies.go`, `backend/cmd/core_server/main.go`)
- **Category (anti-pattern):** Duplicate Authority (worker lifecycle membership)
- **Classification:** DUPLICATED
- **Severity:** P2 (operational/engineering debt: shutdown lifecycle gap and duplicated manual authority; no proof of data corruption or flow blocker)
- **Status:** CLOSED (confirmed by ChatGPT after `docs/engineering/assessments/2026-12-16-backend-assessment-02-worker-lifecycle.md`; implementation recorded in `docs/engineering/handoffs/2026-12-17-backend-assessment-02-arc-be-002-implementation.md`; closed and locked 2026-12-17 per closure handoff `docs/engineering/handoffs/2026-12-17-backend-assessment-02-arc-be-002-closure.md`)
- **Evidence:** `Dependencies` declares 42 `Worker` fields (`dependencies.go:322-374`; counted `Worker`-typed lines in struct). Startup membership is recorded as 41 closures `workerStartups = append(workerStartups, ...)` inside `InitServices` (verified count 41), executed by `StartWorkers(deps)` (`dependencies.go:3864-3873`). Shutdown membership is separately hand-written in `cmd/core_server/main.go`: 41 `if deps.X != nil && deps.X.IsRunning() { deps.X.Stop() }` blocks in a different order at `main.go:719-968` (verified count 41). Concrete drift: (1) `sellerReputationRecomputeWorker` created at `dependencies.go:2100-2106`, its `.Start()` closure registered at `:2107-2114` (guard `workerEnabled("SELLER_REPUTATION_RECOMPUTE_WORKER", true, …)`), assigned to `Dependencies.SellerReputationRecomputeWorker:3778`, but `cmd/core_server/main.go` contains zero references to `SellerReputationRecomputeWorker` (grep `SellerReputationRecomputeWorker` in main.go → no matches) and the field has zero readers anywhere (Deps field usage scan). (2) `systemMonitoringWorker := worker.NewSystemMonitoringWorker(...)` at `dependencies.go:2120-2124` is never started: `// TEMPORARILY DISABLED: systemMonitoringWorker.Start()` at `:2125`; the field is still assigned `:3758` and main.go still stops it at `main.go:873-874`. (3) 42 fields total vs 41 start closures vs 41 stop checks — membership parity is not enforced anywhere. Producers: `InitServices` (constructs/registers starts), `main.go` (stops). Consumers: `StartWorkers` (`main.go:203-204`), graceful shutdown path (`main.go:715-968`). Ownership: split between `serverboot` (start list) and `cmd/core_server` (stop list).
- **Root cause:** Two independently hand-maintained worker-membership authorities: `InitServices` gated/registered 41 startup closures (`dependencies.go:1032..3639`) while `cmd/core_server/main.go` separately hardcoded 41 shutdown blocks (`main.go:719-968`, pre-implementation) with no single membership record or parity enforcement; `appCtx` passed to `InitServices` was never referenced (`dependencies.go:596` only) and all workers use `context.Background()`/private stop channels, so an omitted `Stop()` had no compensating cancellation. Confirmed in Assessment 02 (`docs/engineering/assessments/2026-12-16-backend-assessment-02-worker-lifecycle.md` §9). Historical provenance of the two anomalies remains unconfirmed.
- **Impact:** A started background worker (`SellerReputationRecomputeWorker`) received no graceful `Stop()` call/log on shutdown; `SystemMonitoringWorker` was wired/stopped but never started; future workers could drift between two lists. No proof of a specific production data/money incident; severity remains P2.
- **Canonical authority:** `serverboot` — locked decision; single `workerLifecycle` collection owns membership/start/stop (`StartWorkers`/`StopWorkers`), `main.go` calls one shutdown operation.
- **Proposed resolution:** Implemented under ARC-BE-002 scope: single serverboot `workerLifecycle` collection (worker ref + start closure + stopOrder) with `StartWorkers`/`StopWorkers`; `main.go` manual per-worker shutdown list removed; `SellerReputationRecomputeWorker` registered/stopped; `SystemMonitoringWorker` remains disabled and is not in lifecycle membership; `corpus_driver` stays construction-only. Implementation handoff: `docs/engineering/handoffs/2026-12-17-backend-assessment-02-arc-be-002-implementation.md`.
- **Dependencies:** None
- **Related issues:** ARC-BE-001 (composition-root scope), ARC-BE-004 (unused fields including SellerReputationRecomputeWorker field has no reader)
- **Owner decision required:** NO
- **Closure evidence:** Implementation verification recorded in `docs/engineering/handoffs/2026-12-17-backend-assessment-02-arc-be-002-implementation.md` — targeted serverboot tests (`TestStartWorkersAndStopWorkers_PreserveOrders_RetainRecords_Idempotent`, `TestStopWorkers_SafeBeforeStart_Nil_Unstarted_NilWorker`, `TestWorkerLifecycle_SingleAuthoritySourceContract`, gate/StartWorkers tests) and worker wiring-order test PASS, `go build ./cmd/core_server ./cmd/corpus_driver` PASS. Reviewed/accepted by ChatGPT; ARC-BE-002 CLOSED and implementation surface locked per closure handoff `docs/engineering/handoffs/2026-12-17-backend-assessment-02-arc-be-002-closure.md`. Source references: `backend/internal/serverboot/dependencies.go` single `workerLifecycle` authority (`workerLifecycleEntry`, `addWorkerLifecycle`, `StartWorkers`, `StopWorkers`); `backend/cmd/core_server/main.go` single `serverboot.StopWorkers(deps)` call; Assessment 02: `docs/engineering/assessments/2026-12-16-backend-assessment-02-worker-lifecycle.md`.

### ARC-BE-003 — Dead shipping stub service and stub repositories in dependencies.go

- **Application:** Backend (`backend/internal/serverboot/dependencies.go`)
- **Category (anti-pattern):** Dead Code / Zombie Code
- **Classification:** OBSOLETE
- **Severity:** P3 (nonblocking dead code; no live consumer; no runtime behavior changed)
- **Status:** CLOSED (dead shipping stubs removed; implementation and verification accepted; closure recorded 2026-12-17)
- **Evidence:** `// STUB SERVICES` section at `dependencies.go:5420`; defines `stubShippingService` (`:5423`, method `CheckDeliveryAvailability:5439`), `newStubShippingServiceWithRepos()` (`:5425-5438`), and four stub repository types with all methods through `:5550`: `stubShippingSetupRepository:5447`, `stubShippingCoverageRepository:5471`, `stubCityOverrideRepository:5495`, `stubProductShippingSetupRepository:5519`. Repository-wide search (`Get-ChildItem backend -Recurse -Include *.go | Select-String`) for `newStubShippingServiceWithRepos` returns only its definition at `:5425`; search restricted to `backend/internal/serverboot/*.go` for all five stub type names returns only their own definitions/receivers (the `stubShipping*` names in `internal/commerce/shipping/application/shipping_service_test.go` are separate test-package types, different package). Producer: `dependencies.go`; consumer: none found (unexported types/function; no test or production reference). Current ownership: `serverboot` retains unused test/fallback stub scaffolding.
- **Root cause:** UNKNOWN — investigating (stub block retained after real shipping repositories were wired)
- **Impact:** Dead code in the composition-root file increases surface/confusion; suggests a fallback/test seam that no consumer uses; cleanup debt only — no runtime impact proven.
- **Canonical authority:** N/A (no active authority; removal target)
- **Proposed resolution:** Remove the unused stub block in a future bounded cleanup after re-verifying no reference (including build-tag files) exists. Do not act in this session.
- **Dependencies:** None
- **Related issues:** None
- **Owner decision required:** NO
- **Closure evidence:** Implemented and accepted 2026-12-17: removed the dead shipping stub block from `backend/internal/serverboot/dependencies.go` — `stubShippingService` and its `CheckDeliveryAvailability` method, `newStubShippingServiceWithRepos()`, `stubShippingSetupRepository`, `stubShippingCoverageRepository`, `stubCityOverrideRepository`, `stubProductShippingSetupRepository`, the `STUB IMPLEMENTATIONS`/`STUB SERVICES` headings, and the then-unused `shippingEntity` import. Production shipping wiring, `ShippingService`/`ResolveEffectiveRate`/product/seller/quote shipping services and handlers, repository interfaces and real implementations, routes, order/pricing/auction/for-sale integration, database/migrations, and mobile API contract were preserved; test doubles in `internal/commerce/shipping/application/shipping_service_test.go` remain. Validation: `go test ./internal/serverboot -count=1` PASS; `go test ./internal/commerce/shipping/... -count=1` PASS; `go test ./internal/pricing/token/application -run "Test.*Shipping|Test.*Rate|Test.*Token" -count=1` PASS; `go build ./cmd/core_server ./cmd/corpus_driver` PASS; `go list ./...` PASS; residue search for removed stub symbols/headings returned zero matches in production source; `git diff --check` PASS (only existing CRLF warnings). Final decision: CLOSED — dead shipping stubs removed.

### ARC-BE-004 — Dependencies struct exposes fields with zero readers

- **Application:** Backend (`backend/internal/serverboot/dependencies.go`)
- **Category (anti-pattern):** Dead Code / Zombie Code (unused dependency surface)
- **Classification:** OBSOLETE
- **Severity:** P3 (nonblocking structure residue; no runtime consumer)
- **Status:** CLOSED (unused Dependencies fields removed; implementation and verification accepted; closure recorded 2026-12-17)
- **Evidence:** Full scan of `backend/**/*.go` for field-access patterns (`.<FieldName>\b`, including tests) and for `deps.<Field>` outside `dependencies.go`: `PromotionDeliveryHandoff` is declared `dependencies.go:272` and assigned at `:3709` (comment claims feed/search injectors) with zero field readers anywhere; `CapabilityChecker` declared `:302`, assigned `:3739` with zero field readers anywhere (local `capabilityChecker` is used inside `InitServices`, field copy is never read); `SellerReputationRecomputeWorker` declared `:362`, assigned `:3778` with zero field readers anywhere (worker runs via `workerStartups` closure; see ARC-BE-002). Total: 3 fields declared + assigned but never consumed. Consumers of other exposed fields exist (`OrderService` and `ProjectionWorkerFull` are read by `cmd/corpus_driver`; `ProjectionAdminHandler` by `routes_core.go:1259-1265`; handlers by routes) — those are not claimed dead here. Producer: `InitServices` struct literal (`dependencies.go:3680-3792`), field declarations `:220-383`.
- **Root cause:** UNKNOWN — investigating (fields appear left from earlier wiring iterations; no consumer found)
- **Impact:** Struct advertises capabilities/lifecycle members that no consumer uses; maintainers may wire or depend on an unused field; creates false impression that `CapabilityChecker`/`PromotionDeliveryHandoff`/reputation worker are external dependencies of consumers. No runtime behavior impact proven.
- **Canonical authority:** N/A (no active authority; removal target; verify before deletion)
- **Proposed resolution:** In future cleanup, remove unconsumed fields once confirmed not needed by pending work (and after ARC-BE-002 decides worker lifecycle ownership). Do not act in this session.
- **Dependencies:** None
- **Related issues:** ARC-BE-002
- **Owner decision required:** NO
- **Closure evidence:** Implemented and accepted 2026-12-17: removed the three dead `Dependencies` field declarations from `backend/internal/serverboot/dependencies.go` — `PromotionDeliveryHandoff`, `CapabilityChecker`, and `SellerReputationRecomputeWorker` — and their three corresponding struct-literal assignments. Local variables, constructors, production consumers, worker lifecycle wiring (`addWorkerLifecycle`/`workerLifecycle`), and unrelated fields (`ActorResolver`, `RoleChecker`, `OrderService`, `ProjectionWorkerFull`) were preserved; worker type/constructor/methods and log messages using the worker name remain intact. Validation: `go test ./internal/serverboot -count=1` PASS; `go build ./cmd/core_server ./cmd/corpus_driver` PASS; `go list ./...` PASS; residue search confirmed no remaining field declaration, assignment, or field access; `git diff --check` PASS (only existing CRLF warnings). No behavior or application contract changes. Final decision: CLOSED — three dead dependency fields removed.

### ARC-BE-005 — Dangerous-dormant worker guard is unbound in production (empty registry, no caller)

- **Application:** Backend (`backend/internal/serverboot/dependencies.go`)
- **Category (anti-pattern):** Dead Code / Zombie Code (unwired safety scaffold)
- **Classification:** OBSOLETE
- **Severity:** P2 (operational/engineering debt: a guard described as preventing dangerous worker enablement has no production invocation; no dangerous workers currently registered so no active failure proven)
- **Status:** CLOSED (obsolete guard removed; implementation and verification accepted by ChatGPT; closure recorded 2026-12-17)
- **Evidence:** `dangerousDormantWorkers = map[string]string{}` is empty (`dependencies.go:508`); `CheckDangerousDormantGuard` (`:514-528`) and `dangerousDormantGuard` (`:532-547`) are defined with comment "production callers should use dangerousDormantGuard" (`:512-513`). Repository-wide search: `dangerousDormantGuard(` appears only as its definition (`:532`); `CheckDangerousDormantGuard(` appears only in its definition (`:514`), its own body call (`:533`), and `*_test.go` files (`dangerous_dormant_guard_test.go:18,26,39,53,74,84`, `auction_worker_gate_test.go:111`, `reconciliation_worker_gate_test.go:47`, `seller_store_image_reconciliation_worker_gate_test.go:52`). No production startup/wiring call site invokes either function. Producer: `dependencies.go`; consumer: tests only. Ownership: `serverboot` carries a guard mechanism that is not connected to worker registration/enablement.
- **Root cause:** UNKNOWN — investigating (guard may have been intentionally kept for a future dangerous worker per comment `:502-507`, but no hook exists in `InitServices`/`workerEnabled` that would invoke it even if an entry were added)
- **Impact:** The documented safeguard cannot fire for any worker at runtime; reading the code/comments implies protection that is not wired. No active dangerous-dormant worker entry exists today, so no current runtime failure proven. Dead safety scaffolding adds maintenance/authority confusion.
- **Canonical authority:** UNDETERMINED (future decision: either wire guard into the single worker enablement authority or remove mechanism)
- **Proposed resolution:** Future scoped change tied to worker lifecycle work: either bind `dangerousDormantGuard` to actual worker enablement/registration and keep the registry authority singular, or remove the unused mechanism. Do not act in this session.
- **Dependencies:** None
- **Related issues:** ARC-BE-002 (worker enablement/lifecycle authority)
- **Owner decision required:** NO
- **Closure evidence:** Implemented and accepted 2026-12-17: removed obsolete `dangerousDormantWorkers`, `CheckDangerousDormantGuard`, `dangerousDormantGuard`, and their dedicated comments from `backend/internal/serverboot/dependencies.go`; deleted `backend/internal/serverboot/dangerous_dormant_guard_test.go`; removed the dead "not in dangerous registry" assertions from `backend/internal/serverboot/auction_worker_gate_test.go`, `reconciliation_worker_gate_test.go`, and `seller_store_image_reconciliation_worker_gate_test.go`; corrected `backend/.env.example` to remove obsolete explicit-ACK/two-key documentation while retaining the valid `DISABLE_*` worker gates. Validation: targeted serverboot worker-gate tests PASS (18 tests); `go test ./internal/serverboot -count=1` PASS; `go build ./cmd/core_server ./cmd/corpus_driver` PASS; `go list ./...` PASS; residue search for guard symbols and obsolete ACK/two-key claims returned zero matches in backend code/config; `git diff --check` PASS (only existing CRLF warnings). Worker activation, lifecycle, and business behavior unchanged. Final decision: CLOSED — obsolete guard removed.

### ARC-MOB-001 — Mobile payment resource parser incompatible with backend no-verdict status

- **Application:** Mobile (`apps/mobile/lib/core/common/types/payment_types.dart`, `apps/mobile/lib/domains/finance/transaction/payment/`, `apps/mobile/lib/domains/commerce/transaction/checkout/presentation/providers/payment_result_notifier.dart`)
- **Category (anti-pattern):** Incomplete Canonical Capability
- **Classification:** INCOMPLETE
- **Severity:** P2 (payment resource recovery/parsing gap for no-verdict statuses; no proven money loss, data corruption, or false paid state; normal pending/paid/failed/expired statuses work)
- **Status:** CLOSED (implementation and verification accepted by ChatGPT 2026-12-17; scope locked)
- **Evidence:** Assessment of Mobile Payment & Billing Contract (2026-12-17) and actual source: backend `canonicalWireStatus` maps `PaymentStatusCancel`/`PaymentStatusChallenge`/unknown to `WireStatusNoVerdict = ""` (`backend/internal/integration/payment/infrastructure/repository/entity.go:142-157,171-193`), and `GET /payments/:id` emits that plain-string `status` (`backend/internal/integration/payment/delivery/http/payment_handler.go:493-532`; `PaymentQueryService.GetPayment` `backend/internal/integration/payment/application/payment_query_service.go:361-378`). Order payment rows can reach `cancel` via webhook failure `FailPayment(..., notification.TransactionStatus)` (`payment_webhook.go:859-883`; `payment_settlement_service.go:300-335`); `challenge` is DB-enum-allowed legacy/manual state (`entity.go:56-62`). Mobile `PaymentDto.toEntity` calls strict `PaymentStatus.fromString(status)` (`apps/mobile/lib/domains/finance/transaction/payment/data/dto/payment_dto.dart:73-120`), which throws `FormatException` for empty/unknown values (`apps/mobile/lib/core/common/types/payment_types.dart:139-152`); `BaseApiRepository.executeRequest` catches that as `Result.error(ApiFailure.invalidResponse)` (`apps/mobile/lib/core/api/base_api_repository.dart:105-135`). Buyer `PaymentResultNotifier` calls `GET /payments/:id` for `order.paymentId` (`payment_result_notifier.dart:233-245`); parse failure drops payment resource recovery (`paymentUrl`/continue state) and falls back to order status. `PaymentIntent.status` is raw string with explicit non-paid/unavailable destination (`payment_intent_destination.dart:21-30`), and order `payment_status` omits no-verdict (`order_query_service.go:119,335`; `order_mapper.dart:235-249`), proving the mobile gap is specific to the payment resource DTO/parser.
- **Root cause:** Strict Mobile enum parser `PaymentStatus.fromString` does not accept the intentional empty no-verdict wire value from the canonical backend payment status normalization; `Payment.status`/`PaymentDto` has no explicit no-verdict representation.
- **Impact:** Payment resource recovery path fails to parse for cancelled/challenge/unknown payment rows; consumer cannot read reusable payment URL or payment-status context and may only fall back to order status (potential result timeout while polling). No coercion to pending/paid/failed is currently performed, but the incompatible parser is a payment-flow contract defect.
- **Canonical authority:** Backend payment status producer (`canonicalWireStatus` / `WireStatusNoVerdict = ""`); Mobile consumes and preserves no-verdict explicitly.
- **Proposed resolution:** In the authorized Mobile Payment Contract Convergence scope, accept `status: ""` in all affected Mobile payment parsing paths and represent it as an explicit no-verdict value (no coercion to pending/paid/failed), preserve valid reusable URL recovery, keep unknown non-empty statuses fail-closed, and add/expand shared cross-language fixture and Go/Dart parser/consumer tests.
- **Dependencies:** None
- **Related issues:** ARC-MOB-002 (same accepted Mobile Payment Contract Convergence implementation scope; separate root cause/tracking record)
- **Owner decision required:** NO
- **Closure evidence:** Implemented and accepted 2026-12-17: Mobile `PaymentDto.toEntity` maps backend no-verdict wire status `""` to explicit nullable status `null` without coercion, preserves valid payment URL recovery, and leaves canonical non-empty statuses exact while unknown non-empty values remain fail-closed via `PaymentStatus.fromString`; `PaymentResultNotifier` handles no-verdict without false paid/failed and retains canonical order/payment backend authority. Verification: targeted `flutter test` for payment types, payment wire contract, and payment result notifier PASS; shared cross-language fixture expanded with no-verdict/pre-order/sync/billing blocks and Go/Dart contract tests PASS; targeted `dart analyze` affected directories clean; full `flutter analyze` reported no errors (only existing baseline info/warnings); final read-only verification confirmed no unsafe nullable consumer, no status coercion, and no backend production/schema/migration changes. Final decision: CLOSED — canonical no-verdict payment status consumption converged; scope locked.

### ARC-MOB-002 — Buyer payment result does not invoke canonical on-demand payment sync

- **Application:** Mobile (`apps/mobile/lib/domains/commerce/transaction/checkout/presentation/providers/payment_result_notifier.dart`, `apps/mobile/lib/domains/commerce/transaction/checkout/presentation/screens/payment_result_screen_impl.dart`, `apps/mobile/lib/domains/finance/transaction/payment/`); backend authority `backend/internal/integration/payment/application/payment_query_service.go`
- **Category (anti-pattern):** Incomplete Canonical Capability
- **Classification:** INCOMPLETE
- **Severity:** P2 (buyer recovery flow gap; no money loss or duplicate settlement proven; seller confirmation already uses sync correctly. Escalate to P1 if internal-beta deployment relies on non-public webhook and requires immediate buyer on-demand confirmation)
- **Status:** CLOSED (buyer explicit sync and narrow explicit retry concurrency guard implemented and verified; closure accepted by ChatGPT 2026-12-17; scope locked)
- **Evidence:** Assessment of Mobile Payment & Billing Contract (2026-12-17) and actual source: backend `POST /api/v1/payments/:id/sync` is canonical on-demand gateway inquiry → settle → finalization pipeline (`backend/internal/integration/payment/delivery/http/payment_handler.go:400-453`; `PaymentQueryService.SyncPayment` `payment_query_service.go:381-466`; `PaymentDiscoveryWorker.SyncPaymentByID` `backend/internal/worker/payment_discovery_worker.go:414-521`) and is explicitly documented for mobile “Cek status pembayaran” (`payment_query_service.go:386-389`; `apps/mobile/lib/domains/finance/transaction/payment/data/remote/payment_remote_datasource.dart:74-86`). Seller confirmation uses it (`seller_payment_confirmation.dart:114-139`) via `syncPayment`; buyer explicit `PaymentResultScreen._handleStatusCheck` calls `notifier.retry` (`payment_result_screen_impl.dart:117-124`), but `PaymentResultNotifier.retry` only resets/starts read-only `_checkPaymentStatus` (GET order/payment) (`payment_result_notifier.dart:124-167,177-284`) and never calls sync. Automatic polling and resume also only read GET; discovery worker default eligibility is 10 minutes/poll 1 minute (`payment_discovery_worker.go:59-68`), while buyer max poll attempts is 20 with 3s then 10-14s intervals (`payment_result_notifier.dart:38-44,376-385`). No requirement exists to add sync to promotion funding flow.
- **Root cause:** Buyer retry/recheck surface was never wired to the existing canonical on-demand sync endpoint; only seller confirmation wires `syncPayment`, while buyer flow remains read-only GET even for explicit manual recheck.
- **Impact:** Buyer cannot request gateway inquiry on demand from the payment result recovery surface; when a webhook is missing/unreachable or delayed, buyer may see polling timeout despite a settlement that discovery could confirm immediately. No payment duplication or false paid outcome proven; WebView remains UX-only.
- **Canonical authority:** Backend payment sync/finalization (`PaymentQueryService.SyncPayment` → `PaymentDiscoveryWorker` → canonical finalization/read); Mobile only requests sync then must re-read canonical order/payment state for UI decisions.
- **Proposed resolution:** In the authorized Mobile Payment Contract Convergence scope, wire the existing explicit buyer recheck action (`_handleStatusCheck` → `retry`) to `POST /payments/:id/sync` when a tracked payment ID is available, ignore sync projection as final verdict, always re-read canonical backend order/payment state afterward, never sync on timer/resume, skip sync when payment ID is absent, treat sync errors safely (no automatic failure), and prove seller/promotion behavior unchanged. No new UI/UX trigger needed because existing explicit action is available.
- **Dependencies:** None
- **Related issues:** ARC-MOB-001 (separate no-verdict contract defect in same accepted implementation scope)
- **Owner decision required:** NO (existing explicit `_handleStatusCheck`/retry trigger is sufficient; no business/UX change assumed)
- **Closure evidence:** Implemented and accepted 2026-12-17: existing explicit buyer action `PaymentResultScreen._handleStatusCheck` → `PaymentResultNotifier.retry` now calls `PaymentRepository.syncPayment` → `POST /payments/:id/sync` when a tracked payment ID is available, never treats sync `settled`/`mutated` projection as a verdict, and re-reads canonical backend order/payment state for the UI decision; initial check, scheduled polling, ordinary resume, and promotion funding never start sync; missing payment ID skips sync; sync errors remain safe. The narrow explicit retry guard `_explicitRetryInFlight` is acquired synchronously before the first async gap, is not released by `stopChecking()` (external stop is tracked through `_stopRequestCount`), is released in `finally` on success/error/cancellation and on provider disposal (`_isDisposed`), and prevents duplicate sync/canonical reads plus `recheckOnResume` reads while explicit sync is in flight. Verification: deterministic Completer-based tests PASS for overlapping retry (exactly one sync), second retry during sync (no duplicate sync or canonical read), resume during sync (no canonical read), guard release after sync success and error, stopChecking guard retention, and disposal safety; `payment_result_notifier_test.dart` 34 tests PASS; targeted 7-file Flutter suite 92 tests PASS including unchanged seller confirmation/activation/renewal and promotion funding behavior; Go `TestPaymentWireContract` PASS; targeted `dart analyze` affected directories clean; full `flutter analyze` reported no errors (only existing baseline info/warnings). Boundaries preserved: no backend production/schema/migration/config/environment changes, no payment status/no-verdict parsing changes, no WebView/seller/promotion changes, and no sync added to initial/polling/resume/promotion paths. Final decision: CLOSED — buyer explicit on-demand sync and concurrency boundary converged; scope locked.

### Template

```markdown
## ARC-XXX-000 — <Title>

- **Application:** Backend | Mobile | Admin | Website | Cross-application (`<paths>`)
- **Category (anti-pattern):** <one of ANTI_PATTERN_TAXONOMY.md categories, or `PENDING>
- **Classification:** CANONICAL / REQUIRED | OBSOLETE | OVERCOMPLICATED | DUPLICATED | MISPLACED RESPONSIBILITY | INCOMPLETE | AMBIGUOUS
- **Severity:** P0 | P1 | P2 | P3 (justify against cara-kerja.md §7)
- **Status:** IDENTIFIED | INVESTIGATING | CONFIRMED | READY | IN PROGRESS | VERIFYING | CLOSED | DEFERRED | UNRESOLVED
- **Evidence:** <file:line refs, commands + outputs, runtime observations; factual existence only>
- **Root cause:** <proven mechanism, or `UNKNOWN — investigating`>
- **Impact:** <what breaks / risks: money, data, auth, flow-blocker, confusion, maintenance>
- **Canonical authority:** <the one authority that should own this, or `UNDETERMINED`>
- **Proposed resolution:** <converge/purge/simplify/implement-minimum; bounded scope>
- **Dependencies:** <blocking/blocked-by issue IDs, or `None`>
- **Related issues:** <IDs, or `None`>
- **Owner decision required:** YES (<question>) | NO
- **Closure evidence:** <proof commands + results, negative proof / residue search, handoff ref; empty until CLOSED>
```

Field rules:

- **Evidence** must cite verifiable artifacts (`path:line`, command, output). File/class length, interface count, or layer count alone is never sufficient.
- **Root cause** stays `UNKNOWN — investigating` until proven; `CONFIRMED` requires root cause + producer + consumer + impacted paths.
- **Canonical authority** stays `UNDETERMINED` while ambiguous; `AMBIGUOUS` issues must not be deleted or implemented.
- **Owner decision required = YES** blocks `READY` until the decision is recorded verbatim with date.
- **Closure evidence** is mandatory for `CLOSED` (positive proof; negative proof/residue search where resurrection risk existed; handoff reference).

---

## Deferred / Unresolved Log

| ID | State | Reason / Blocker | Re-entry trigger | Date |
|----|-------|------------------|------------------|------|
| — | — | — | — | — |

---

## Maintenance

- Only one issue may be `IN PROGRESS` program-wide at a time; one may be `VERIFYING` for the just-finished scope.
- Severity/classification changes require a dated note inside the issue record (what changed, why, evidence).
- This registry is append-mostly: never delete records. Corrections are new dated entries inside the record.

# HiShumi Architecture Health Program — Control Document

**Status:** ACTIVE / Phase 2 — Architectural Health Assessment (all 4 applications mapped; Backend ASSESSED; all backend findings ARC-BE-001, ARC-BE-002, ARC-BE-003, ARC-BE-004, and ARC-BE-005 CLOSED and locked; Mobile ASSESSING — Mobile Payment Contract Convergence completed and closed: ARC-MOB-001 and ARC-MOB-002 CLOSED and locked; Mobile Session / Credential Lifecycle findings registered 2026-12-17: ARC-MOB-003 VERIFYING, ARC-MOB-004 UNRESOLVED, ARC-MOB-005 CLOSED and locked, ARC-MOB-006 CONFIRMED, ARC-MOB-007 CONFIRMED)
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`. In case of conflict, those three documents prevail.
**Scope:** Program control, registry, and phase governance. Mapping facts live in mapping files; findings live in the issue registry; this document declares no assessment verdicts itself.

Related documents:

- Central issue registry: `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`
- Session handoff template: `docs/engineering/SESSION_HANDOFF_TEMPLATE.md`
- Anti-pattern taxonomy: `docs/engineering/ANTI_PATTERN_TAXONOMY.md`

---

## A. Program Objective

HiShumi is a zero-to-one application. The desired architectural end-state is:

1. One business concept = one canonical authority, in every application and across applications.
2. No duplicate authority, no competing implementation, no zombie compatibility layer without an explicit current Owner requirement.
3. Every proven-obsolete implementation is removed end-to-end (producer, consumer, contract, schema, test, docs, residue), not hidden.
4. Complexity exists only when justified by a current business or technical requirement: business truth → simple model → one authority → implementation.
5. Every scope closes with positive proof (canonical works) and, where resurrection risk exists, negative proof / residue search (obsolete stays dead).
6. Closed scopes stay locked; reopening requires a legitimate trigger per `cara-kerja.md` §6 / `HISHUMI_CLEANUP_FIRST.md` §14.
7. Any session can continue from documents + codebase without re-discovering settled facts.

This program is the permanent control system for reaching and holding that state. It does not replace existing governance; it operationalizes it across sessions and applications.

Non-objectives:

- This program never overrides Owner business truth, ChatGPT architectural direction, or Codex executor roles defined in `cara-kerja.md`.
- This program never authorizes rollback, restore, or resurrection of rejected designs via Git history.
- This program never grants backward-compatibility obligations; those require an explicit current requirement.

---

## B. Application Inventory

Repository paths below were verified against the current filesystem on 2026-12-16. Technology labels describe the primary stack per application directory.

| Application | Technology | Repository path | Assessment status | Current active scope | Overall status |
|-------------|------------|-----------------|-------------------|----------------------|----------------|
| Backend | Go | `backend/` | ASSESSED | None (all backend findings closed: ARC-BE-001, ARC-BE-002, ARC-BE-003, ARC-BE-004, and ARC-BE-005 CLOSED and locked) | ASSESSED (Phase 2) |
| Mobile | Flutter | `apps/mobile/` | ASSESSING | ARC-MOB-003 — Transition Credential and Late-Result Isolation (VERIFYING — awaiting ChatGPT final technical review; implementation complete) | ASSESSMENT IN PROGRESS (Phase 2) |
| Admin | React (Vite) | `apps/admin/` | MAPPED | None | AWAITING ASSESSMENT (Phase 2) |
| Website | Next.js | `apps/web/` | MAPPED | None | AWAITING ASSESSMENT (Phase 2) |

Rules:

- This table is the only authoritative tracker of per-application program state.
- `Assessment status` allowed values: `NOT MAPPED` → `MAPPING` → `MAPPED` → `ASSESSING` → `ASSESSED`.
- `Current active scope` holds at most one entry per application (one active implementation scope globally; see §E).
- `Overall status` reflects program phase position, not code quality judgments. No quality verdict is declared in this control document.
- Paths are factual and verified. Do not invent new paths here; verify first.

---

## C. Program Phases

### Phase 0. Program Foundation

Establish this control document, the central issue registry, the handoff standard, and the anti-pattern taxonomy. Declare no findings. Exit criteria: all four documents exist, cross-referenced, Markdown-validated, Git status clean and understood.

### Phase 1. Repository Architecture Mapping

Per application, record factual structure: entry points, layers, authorities, producers/consumers, contracts, persistence, routing, state, workers, tests/fixtures. Mapping asserts what EXISTS, never what SHOULD exist. No severity, no refactoring.

Status: complete for all four applications — Backend, Mobile, Admin, Website mapping handoffs filed 2026-12-16; Phase 1 gate met.

### Phase 2. Architectural Health Assessment (current)

Focused, evidence-backed assessment per mapped scope. Stop when sufficient evidence exists to classify (per `cara-kerja.md` §2.3 / `GUIDE_CLEANUP.md` §6). Out-of-scope findings go to the registry, not into the active scope.

Current progress: Backend Assessment 01 — Composition Root & Dependency Wiring scope handoff filed 2026-12-16; findings recorded in registry as IDENTIFIED. Backend Assessment 02 — Worker Lifecycle: `ARC-BE-002` implementation and closure handoffs filed 2026-12-17; ChatGPT approved the implementation and ARC-BE-002 is `CLOSED` with its implementation surface locked. `ARC-BE-003` (dead shipping stubs in `serverboot`) was implemented by removing the obsolete stub service/repositories and `shippingEntity` import while preserving active production shipping wiring, contracts, and test-local doubles; it is `CLOSED` as of 2026-12-17. `ARC-BE-004` (dead `Dependencies` fields) was implemented by removing the three unused field declarations and assignments (`PromotionDeliveryHandoff`, `CapabilityChecker`, `SellerReputationRecomputeWorker`) while preserving local variables, production consumers, and worker lifecycle; it is `CLOSED` as of 2026-12-17. `ARC-BE-005` (dangerous-dormant worker guard) was investigated, confirmed obsolete, removed (dead guard, test-only contract, and misleading `.env.example` documentation), and is `CLOSED` as of 2026-12-17. `ARC-BE-001` (composition root responsibility boundary) was administratively closed on 2026-12-17 after final reconciliation against the actual repository confirmed all three implementation stages COMPLETE: Role Handler Extraction, Billing Payment Intent & Promotion Funding Guard Extraction, and Payment Application & HTTP Delivery Extraction; closure evidence is recorded in `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`. Backend is `ASSESSED`; Phase 2 remains not complete because Mobile, Admin, and Website await assessment. Stale pre-extraction snapshot references in `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md` (`serverboot/payment_billing_intent.go`, `serverboot/payment_intent_lifecycle.go`) are noted for synchronization in the next architecture mapping work and do not block this closure. Mobile Payment & Billing Contract assessment (2026-12-17) confirmed `ARC-MOB-001` (Mobile payment resource parser incompatible with backend no-verdict status, `INCOMPLETE`, P2) and `ARC-MOB-002` (Buyer payment result does not invoke canonical on-demand payment sync, `INCOMPLETE`, P2); Mobile Payment Contract Convergence implementation/verification is complete; `ARC-MOB-001` and `ARC-MOB-002` are `CLOSED` and locked after ChatGPT accepted closure on 2026-12-17 (targeted tests and analyze passed; no errors in changed scope). Mobile remains `ASSESSING` — not `ASSESSED` — because its other assessment candidates have not yet been completed; active implementation scope is now none and Phase 2 remains incomplete. Mobile Session / Credential Lifecycle assessment (2026-12-17) registered `ARC-MOB-003` (`INCOMPLETE`, P1, `CONFIRMED`), `ARC-MOB-004` (`INCOMPLETE`, P1, `UNRESOLVED` — unresolved recovery-vs-fail-closed design decision with owner's 24-hour access / 30-day sliding refresh policy preserved), `ARC-MOB-005` (`INCOMPLETE`, P1, `READY` for the first implementation scope), `ARC-MOB-006` (`DUPLICATED`, P1, `CONFIRMED`), and `ARC-MOB-007` (`OBSOLETE`, P2, `CONFIRMED`); findings were source-inspection based with existing-test proof distinguished in the registry, and Phase 2 remains incomplete. First implementation scope started 2026-12-17: `ARC-MOB-005` — AuthInterceptor Dispatch-Time Owner Revalidation (`IN PROGRESS`); all other finding statuses preserved (`ARC-MOB-003` CONFIRMED, `ARC-MOB-004` UNRESOLVED, `ARC-MOB-006` CONFIRMED, `ARC-MOB-007` CONFIRMED). `ARC-MOB-005` implementation and required verification completed 2026-12-17: post-await owner revalidation added to `AuthInterceptor.onRequest`; deterministic deferred-token-read race tests added in `auth_interceptor_hishumi_authority_test.dart`; targeted suite 141 tests PASS; targeted `dart analyze` clean; `git diff --check` clean (only pre-existing LF/CRLF warnings); `ARC-MOB-005` moved to `VERIFYING` awaiting ChatGPT review (not closed); active implementation scope no longer active (verification only). ChatGPT completed final technical review and approved `ARC-MOB-005` for `CLOSED` on 2026-12-17; `ARC-MOB-005` is `CLOSED` and locked, active implementation scope is none, Mobile remains `ASSESSING`, and overall Phase 2 remains `ASSESSMENT IN PROGRESS`. Second Mobile implementation scope started 2026-12-17: `ARC-MOB-003` — Complete-profile transition self-read (`IN PROGRESS`); statuses preserved: `ARC-MOB-004` UNRESOLVED, `ARC-MOB-005` CLOSED and locked, `ARC-MOB-006` CONFIRMED, `ARC-MOB-007` CONFIRMED. `ARC-MOB-003` implementation and acceptance verification completed 2026-12-17: post-exchange complete-profile self-read now uses the existing bootstrap self-read (`getCurrentUserForBoot`) without fabricating a SessionBinding; `UserSyncService.syncUser` confirmed already bootstrap; new real ApiClient/AuthInterceptor/adapter integration test file proves classification and Authorization behavior for complete-profile, ownerless fail-closed, and UserSyncService transition paths (3 tests PASS), combined targeted suite including 8 regression files 93 tests PASS, targeted dart analyze clean; `ARC-MOB-003` moved to `VERIFYING` awaiting ChatGPT final technical review (not closed); active implementation scope is no longer in progress (verification only). ARC-MOB-003 transition isolation hardening authorized and started 2026-12-17: Mobile active scope is `ARC-MOB-003` — Transition Credential and Late-Result Isolation (`IN PROGRESS`); statuses preserved: `ARC-MOB-004` UNRESOLVED, `ARC-MOB-005` CLOSED and locked, `ARC-MOB-006` CONFIRMED, `ARC-MOB-007` CONFIRMED. ARC-MOB-003 hardening implementation and verification completed 2026-12-17: `CredentialGate.readAccessToken(ticketGeneration)` read-only ticket snapshot added; complete-profile self-read now uses explicit snapshot token via `skipAuth`/`getCurrentUserWithAccessToken` and validates ticket before response/cleanup; `AuthController.completeProfile` late-result isolation guards all stale ticket continuation branches; deterministic tests added and combined targeted suite 125 tests PASS; targeted dart analyze clean; `ARC-MOB-003` moved to `VERIFYING` awaiting ChatGPT final technical review (not closed); active implementation scope no longer in progress (verification only).

### Phase 3. Issue Classification and Prioritization

Every finding enters the registry as `IDENTIFIED`, then moves only on evidence: `INVESTIGATING` → `CONFIRMED` (or `DEFERRED` / `UNRESOLVED`). Severity follows `cara-kerja.md` §7 (P0/P1/P2/P3). Classification follows the registry taxonomy (CANONICAL / REQUIRED, OBSOLETE, OVERCOMPLICATED, DUPLICATED, MISPLACED RESPONSIBILITY, INCOMPLETE, AMBIGUOUS). An identified issue is not automatically a confirmed defect.

### Phase 4. Controlled Refactoring

One active implementation scope at a time, following the mandatory cycle: Problem → Business Truth → Focused Audit → Design Decision → Implementation → Verification → Scoped Cleanup → Close. Cleanup is part of closure, bounded to the proven scope. No global cleanup passes.

### Phase 5. Cross-Application Convergence

Resolve cross-application authority conflicts (ARC-CROSS-XXX): backend contract vs. mobile/admin/web consumers, duplicated business logic, divergent lifecycles. Converge callers to one canonical authority, then purge competitors end-to-end.

### Phase 6. Final Architectural Health Review

Verify measurable completion criteria (§F) across all four applications. Confirm registry state (every issue CLOSED, DEFERRED with reason, or UNRESOLVED with owner decision routed). Lock the program state with a handoff.

Phase gating: a phase is entered only when the previous phase's exit criteria and required proofs are met. Skipping phases is forbidden.

---

## D. Global Progress

All counters are factual as of 2026-12-17, updated per filed mapping/assessment/implementation handoffs and the issue registry. Do not edit without evidence.

| Metric | Count |
|--------|-------|
| Applications mapped | 4 |
| Applications assessed | 1 |
| Confirmed issues | 3 |
| Issues closed | 8 |
| Issues deferred | 0 |
| Unresolved decisions | 1 |

Update rules:

- `Applications mapped/assessed` increment only when the corresponding per-application mapping/assessment handoff is filed.
- `Confirmed issues` counts registry issues in `CONFIRMED`, `READY`, `IN PROGRESS`, or `VERIFYING`.
- `Issues closed/deferred` count registry issues in `CLOSED` / `DEFERRED`.
- `Unresolved decisions` counts registry issues in `UNRESOLVED` plus any open `Owner decision required = YES` without a recorded decision.
- Never fabricate counts. Zero is a valid factual count when no qualifying issues/decisions exist.

---

## E. Execution Governance

Binding rules, derived from `cara-kerja.md` §§8–10 and `HISHUMI_CLEANUP_FIRST.md` §§12–16:

1. **One active implementation scope.** Maximum one scope under implementation across the whole program at any time.
2. **One active verification scope.** Verification of a just-implemented scope may overlap handoff preparation but does not authorize starting a new implementation scope.
3. **One next priority.** Exactly one queued next priority may be named in a handoff. Everything else is backlog in the registry.
4. **Findings outside scope go to the registry.** Record with status `IDENTIFIED`, classify severity, do not expand the active scope — except a genuine P0/P1 blocker, escalated per rule 5.
5. **P0/P1 blocker escalation.** A P0 stops the release path; a P1 blocking the active scope or internal beta is escalated to ChatGPT/Owner with Facts → Risks → Options → Recommendation before any scope expansion. The expansion, if approved, becomes the new single active scope.
6. **Closed scopes cannot be reopened without a legitimate trigger.** Triggers only: real runtime bug, regression, failing build/test/migration/integration proof, proven active authority conflict, backend contract change, security/data/financial/authorization risk, negative-contract regression, or changed Owner business truth. Cosmetic preference, hypothetical reuse, or old-test greenness never qualifies.
7. **Agent report = claim.** `PASS`, `clean`, `no competing authority`, `safe to delete` require cited evidence. Insufficient evidence = `UNPROVEN`, not `PASS`.
8. **No resurrection machinery.** No rollback/restore of rejected designs via Git; no alias/fallback/compatibility shim without an explicit current requirement. If a past need genuinely recurs, rebuild from current business requirement → current canonical authority → current architecture → current proof.
9. **Bounded cleanup.** Scoped cleanup is mandatory before closure but stays inside the proven scope. Global cleanup passes are forbidden.

---

## F. Definition of Program Completion

The program is complete only when ALL of the following hold simultaneously, with evidence on file:

1. All four applications have status `ASSESSED`, with mapping + assessment handoffs filed.
2. Every registry issue is in a terminal state: `CLOSED` (with closure evidence) or `DEFERRED` (with reason + re-entry trigger). Zero issues in `IDENTIFIED`, `INVESTIGATING`, `CONFIRMED`, `READY`, `IN PROGRESS`, or `VERIFYING`.
3. Zero `UNRESOLVED` issues and zero open `Owner decision required` items without a recorded Owner decision.
4. Per closed scope: canonical authority is singular and documented; competing authorities are purged end-to-end; residue search is clean; positive proof passes; negative proof passes wherever resurrection risk existed.
5. No active duplicate authority, fallback to a rejected design, or compatibility layer lacking an explicit current requirement — verified by final residue sweep per application.
6. Protected-path and diff discipline held on the final scopes (no out-of-scope changes in closing diffs).
7. Final handoff filed per `SESSION_HANDOFF_TEMPLATE.md` declaring program-level closure, with Git status recorded and understood.

Until then, report only phase-level completion (e.g., "Phase 0 complete"), never whole-program completion.

---

## Document Maintenance

- Owner of this document's technical direction: ChatGPT. Executor of updates: Codex/agent.
- Amendments require: reason, evidence or governance reference, and a handoff entry. No silent edits to phases, gates, or completion criteria.
- Existing governance (`cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`) is never edited from this program without explicit justification recorded here.

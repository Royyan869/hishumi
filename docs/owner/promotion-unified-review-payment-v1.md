# HISHUMI — PROMOTION UNIFIED REVIEW-BEFORE-PAYMENT V1

**Status:** CANONICAL SPECIFICATION — independently revalidated. No implementation, migration, schema, configuration, localization, test, or fixture change has been made by this task.
**Scope:** Internal Promotion + External Promotion.
**Supersedes:** `external-promotion-v1-final.md` (rev.4) wherever it conflicts, specifically decision **D7**.
**Reference note:** `external-promotion-v1-final.md` is not present in the current filesystem. Current code and migrations are the factual implementation state. This document does not rely on the missing reference for any current-state claim.

**Final verdict:** `READY FOR OWNER APPROVAL`. All Owner business decisions remain as stated in §1. This independent pass resolved the remaining payment-concurrency uncertainty: a bounded payment-first/restart protocol prevents the `billing → existing payment` lock inversion, the active-payment lookup matches `idx_active_payment_per_billing` (`pending/capture/challenge`), and late capture is refund-only and never mutates billing/contract status. Prior corrections for historical ticket/QVI, legacy shared media, and submission idempotency remain integrated. Remaining items in §21 are technical acceptance gates and external-infrastructure proofs, not unresolved business decisions. Implementation is still prohibited until explicit Owner approval.

---

## 0. Executive Summary

The current implementation has no campaign review step. A seller creates a promotion contract and the same transaction:

1. snapshots CPM,
2. moves Kredit Promosi into the contract allocation,
3. creates a payment obligation for any shortfall, and
4. either activates the campaign immediately (credit covers the budget) or leaves it `prepared` and payable.

Admin can review an **External Product**, but not the **campaign**. External Promotion creation requires an already-approved External Product. That is the experience the Owner rejected.

The canonical model is:

```text
CREATE + SUBMIT CAMPAIGN (one user action, one idempotency key)
        ↓
PENDING ADMIN REVIEW          (no money, no billing, no funded allocation)
        ↓
  ┌─────┴─────┐
REJECTED    APPROVED
  ↓            ↓
END       FUNDING SNAPSHOT + PAYMENT OBLIGATION (or full credit)
               ↓
          PAYMENT SUCCESS / CREDIT-FUNDED ACTIVATION
               ↓
          DELIVERY ELIGIBILITY
               ↓
          DELIVERY / QVI / CHARGE
```

External Product is no longer a separate review authority or prerequisite. The campaign owns its promoted object and creative. The External Product review domain is removed end-to-end from runtime authority; its historical tables may remain as a read-only archive (§16.2). Its media storage/validation capability is retained under campaign-owned creative data.

---

## 1. Owner Decisions — Final

These decisions are not reopened.

| Decision | Final Owner decision | Canonical consequence |
|---|---|---|
| Unified review model | Internal and External both use review-before-payment | One lifecycle, one funding authority, one review authority. |
| CTA | Fixed enum, approved: `LEARN_MORE`, `VISIT_WEBSITE`, `SHOP_NOW`, `REGISTER` | No free-text CTA. `LEGACY_UNSPECIFIED` is internal-only for legacy backfill, never selectable for new campaigns and never shown as a public CTA. One backend validation authority. |
| Fully credit-funded campaign | Auto-activate after Admin approval | If `amount_due = 0`, approval atomically applies credit and activates. No extra seller confirmation. |
| Pending-review aging | No automatic expiry | `pending_review` remains until Admin action or seller cancellation; it occupies the seller slot. |
| Notifications | Use the existing notification/outbox infrastructure | Real campaign-review producers are required; old External Product consumers are not proof. |
| Web | Excluded from Promotion V1 | No web promotion surface in this scope. |
| External Product | No separate registration/approval prerequisite | Campaign submission is the review unit. |
| Internal queue | Maximum 10 products | Preserved. |
| Internal refill/replace | Only after campaign is active | Pre-activation queue mutation is forbidden because it changes the reviewed configuration. |
| External creative | One creative per campaign | No queue, no refill/replace, no 10-item limit. |
| Delivery | Only after approval, complete funding, and operational eligibility | No delivery, QVI, or charge earlier. |
| Authority | Approval, funding, billing, ledger, payment, delivery remain one canonical Promotion/Finance authority | No parallel campaign domain, billing system, or ledger. |

---

## 2. Canonical Business Invariants

### 2.1 Five concepts that must not be conflated

| Concept | Authority | Question answered | Must not do |
|---|---|---|---|
| Internal object eligibility | For Sale / Auction operability authority | Is the listing active, public, in stock, owned, promotable? | Approve the campaign or bypass funding. |
| External creative validity | Campaign creative record + media validator + post-approval governance flag | Is the object information complete, destination valid, media present and final, creative not revoked? | Create a separate approval cycle or a second review domain. |
| Campaign review approval | Admin decision on the contract | Is the campaign content/compliance acceptable? | Fund, activate, or override object eligibility. |
| Payment completion | Billing + Finance ledger | Has the required direct payment settled? | Authorize delivery by itself. |
| Delivery eligibility | Contract lifecycle + planned window + allocation + operability + platform gate | May this campaign issue a Delivery Ticket and bill a QVI now? | Replace review, payment, or object eligibility. |

### 2.2 Canonical delivery invariant

> Delivery may begin only after campaign approval, complete funding, and all operational delivery conditions are satisfied.

“Complete funding” means either:

- Kredit Promosi fully covers the approved budget and is atomically allocated during approval; or
- the required direct payment has settled and the canonical funding finalizer has funded the remaining allocation.

### 2.3 Money invariants

- No billing obligation before `approved_at`.
- No Kredit Promosi movement before `approved_at`.
- No funded allocation before `approved_at`.
- Rupiah funding snapshot columns are `NOT NULL` with value `0` before approval.
- `funding_expires_at` is the only funding field that is NULL before approval.
- 24-hour payment deadline derives from the DB-clock `approved_at`, never `created_at`.
- Exactly one funding billing per contract when `amount_due > 0`.
- At most one credit-allocation ledger transaction per contract, and exactly one when `credit_applied > 0`; none when credit is zero.
- At most one direct-funding ledger transaction per contract, and exactly one when `amount_due > 0` is actually paid and funded; none for a fully credit-funded campaign.
- At most one allocation-release ledger transaction per contract, and exactly one when a positive allocation remainder exists at finalization; none when the allocation is exactly consumed.
- Rejected campaigns produce no billing, ledger, credit movement, or funded allocation. A zero-balance `PROMOTION_ALLOCATION` container may exist for FK compatibility (§5.1); it is not a funding fact.
- Payment success alone never activates an ineligible campaign.

### 2.4 Content invariants

- Submission freezes campaign configuration and External creative.
- Approval binds the exact submitted content.
- No material edit after submission.
- Internal queue refill/replace is allowed only after activation and is revalidated per product.
- A different External creative requires a new campaign.
- Rejection is terminal for that campaign; resubmission is a new campaign.

---

## 3. Current Implementation Facts — Evidence

This section is deliberately focused on facts needed to lock the design. It distinguishes **verified fact**, **design decision**, and **assumption/unresolved**.

### 3.1 Lifecycle and creation

| Claim | Evidence | Status |
|---|---|---|
| Contract creation endpoint | `POST /api/v1/promotions/contracts` → `contract_handler.go:257` | Verified. |
| Creation service | `PromotionContractService.Create` → `contract_service.go:351` | Verified. |
| Current statuses | `prepared, active, paused, finalizing, finalized` in `contract.go:38-61`; migrations `000065`, `000183`, `000200` | Verified. |
| No campaign review state | No `pending_review`/`rejected` in enum or code; Admin has no campaign approve/reject route (`routes_core.go:901-947`) | Verified. |
| Credit applied at creation | `contract_service.go:471-529`; `RecordPromotionCreditAllocation` | Verified. |
| Billing created at creation | `contract_service.go:552-568`; unique funding billing index `000183:49-52` | Verified. |
| Full-credit creation activates immediately | `contract_service.go:490-497` | Verified. |
| 24-hour window starts at creation | `promotionFundingWindow` `contract_service.go:187`; `funding_expires_at = now + 24h` at creation | Verified. |
| External creation requires approved External Product | `validateQueueConfig`/`appendTargetTx`; `operability_checker.go:342-407` requires `review_status = approved` + media | Verified. |
| Internal and External share one lifecycle service | Same `PromotionContractService`; kind only changes target rules | Verified. |
| Internal queue mutation allowed on `prepared` | `AddTarget`/`RemoveTarget` guard only `IsFinalized`, `contract_service.go:1718-1797` | Verified. |

### 3.2 Finance, billing, and ledger

| Claim | Evidence | Status |
|---|---|---|
| Billing authority | `finance/billing/application/billing_service.go`; entity `billing_transaction.go` | Verified. |
| Payment initiation | `CorePaymentHandler.InitiateBillingPayment` `dependencies.go:4783`; `CreateBillingPayment` `dependencies.go:4959`; route `routes_core.go:252` | Verified. |
| Payment initiation currently locks billing first | `billingRepo.GetForUpdate` `dependencies.go:4807`; `FindPendingBillingPayment` `:4819`; `MarkAsFailed` on existing pending payment `:4837`; contract is read without a lock `:4856`; new payment insert `:4871`. | **Verified inversion/race**: `billing → existing payment` conflicts with settlement `payment → billing`. |
| Billing payment active set | `idx_active_payment_per_billing` covers `pending,capture,challenge` (`000001:2124`); `FindPendingBillingPayment` only returns `pending` (`payment_repository.go:268-297`). | **Verified gap**: a `capture`/`challenge` row can cause a new insert to violate the unique index. |
| Late capture currently mutates billing | `HandlePromotionLateCapture` marks a pending billing failed before recording the refund (`billing_service.go:255-293`). | **Verified defect**: a superseded payment can kill the replacement intent. |
| Payment expiry worker uses application clock | `payment_expiry_worker.go:268` compares `ExpiredAt` with `time.Now()` after locking the payment. | **Verified defect** to fix; use DB clock. |
| Provider call boundary | The payment intent transaction commits at `dependencies.go:4888`; Snap creation/reuse starts at `:4905` outside the transaction. | Verified: DB retry/restart does not repeat a provider call. |
| Funding finalizer | `FinalizePromotionContractFunding` `contract_service.go:715`; wired `dependencies.go:3089` | Verified. |
| Credit/funding/release ledger keys | `promotion_finance.go:116, 343-345, 454-515` | Verified. |
| One billing per contract | Partial unique index `000183:49-52` | Verified. |
| Transaction support | `db.WithTx` single transaction with rollback and retry; finance, billing, and outbox methods all accept `db.Tx` | Verified. |
| Payment initiation deadline uses application clock | `dependencies.go:4853-4864` uses `time.Now()` | **Verified defect** to fix. |
| Creation idempotency | No request-key idempotency; old `promotion_creation_idempotency` purged in `000081` | Verified. |
| Platform idempotency infrastructure exists | `idempotency_records` table (`000001:871-882`), `platform/idempotency/repository` `GetOrCreate`, 30-day cleanup worker | Verified. |
| DB clock is transaction-start time | `ContractRepositoryImpl.GetDBTime` runs `SELECT NOW()` (`contract_repository_impl.go:26-31`). PostgreSQL `NOW()` is the transaction timestamp, not the statement instant after a lock wait. Approval must use `clock_timestamp()`/statement time for `approved_at`. | **Verified precision defect**. |
| Contract persistence cannot currently write the approval snapshot | `Create` writes a non-null `funding_expires_at` (`contract_service.go:509`, `contract_repository_impl.go:64`); `Update` deliberately omits `funding_expires_at`, `credit_applied_rupiah`, `amount_due_rupiah`, and every review column (`contract_repository_impl.go:227-249`). | **Verified gap**: approval needs a dedicated persistence method; `Update` cannot be reused. |
| Idempotency repository claim is read-then-insert | `GetOrCreate` does a non-locking `Get`, then `INSERT ... ON CONFLICT DO NOTHING`, then reloads on conflict (`idempotency_repository.go:110-171`). | Verified. The claim must be the first write (§14). |
| Credit application currently takes a caller-computed amount | `RecordPromotionCreditAllocation` locks allocation then credit and rejects an amount above the balance (`promotion_finance.go:117-179`). | Verified. Approval needs an atomic `min(balance,budget)` Finance operation using the same ledger key; a caller-side balance read would invert the lock order. |

### 3.3 Admin review

| Claim | Evidence | Status |
|---|---|---|
| External Product review endpoints | `routes_core.go:901-923`; `ExternalProductsPage.tsx`; `externalProducts.ts` | Verified. |
| Campaign monitoring is read-only | `promotion/monitoring/...`; routes `routes_core.go:935-940` | Verified. |
| Admin stop exists | `POST /admin/promotions/contracts/:id/stop`, capability `promotion.contract.stop` | Verified. |
| No campaign approve/reject | No route, service, capability, or UI | Verified. |
| Admin detail lacks creative | Monitoring detail projects target IDs, not creative/product display facts | Verified. |
| Rejection reason only on External Product | `external_products.rejection_reason`; no contract rejection field | Verified. |

### 3.4 External Product, media, and delivery

| Claim | Evidence | Status |
|---|---|---|
| External Product tables | `external_products`, `external_product_media`, `external_product_review_history` (`000001:773-815`) | Verified. |
| Single external target | `000202` partial unique index on `target_type='external_product'` | Verified. |
| Media validator reads final bytes | `external_product_media_validation.go:348-450` (image + MP4 range reads) | Verified. |
| Video completion marker | `hishumi-processed=faststart` required (`external_product_media_validation.go:452-468`) | Verified in validator; see §10 for Lambda assumption. |
| Poster is not used by validator | No poster check in promotion validator; poster is a separate media readiness concept in other domains | Verified. |
| Media count | No count cap in entity, API, or DB; multiple media allowed; ordered by `sort_order ASC, created_at ASC` | Verified. |
| Primary preview | Feed/search/commerce hydration selects first media by `sort_order ASC, created_at ASC` with `LIMIT 1` | Verified. |
| Storage-key index | `idx_external_product_media_storage_key` is **non-unique** (`000205`) | **Verified gap**: attach-once is not structurally unique across products. |
| External Product reuse | `promotion_contract_targets` has `UNIQUE(contract_id, target_id)` but no uniqueness on `(target_type, target_id)` (`000078:35-36`); `000202` only enforces one external target per contract. | **Verified**: one old External Product can be reused by multiple campaigns over time, so all such campaigns share the same `external_product_media` rows. |
| Attach-once is product-scoped | `ActiveMediaExistsByStorageKey` filters by `external_product_id` (`external_product_repository_impl.go:591-613`); the cross-product upload block is a query (`dependencies.go:2635-2645`) backed by a non-unique index. | Verified. A global unique key across campaign creatives is **not** the existing data model. |
| Media orphan reference authority | `MediaOrphanReconciliationWorker.isReferenced` treats `external_product_media.url` as a live reference (`media_orphan_reconciliation_worker.go:309-345`). | Verified. The new creative-media asset URL must be added before the old reference is removed, or campaign media can be reclaimed. |
| Feed/search/commerce hydration | `feed_promotion_injector.go:591-640`; `search_promotion_injector.go:366+`; `commerce_promotion_injector.go:751-793` | Verified. |
| Conditional PUT | `mediaupload/handler.go:241-260`; create-once `If-None-Match: *` | Verified. |
| Attached-key immutability | `mediaupload/handler.go:207-220`; wired to `external_product_media` at `dependencies.go:2634-2644` | Verified. |

### 3.5 Notification and outbox

| Claim | Evidence | Status |
|---|---|---|
| Transactional outbox | `outbox` table (`000001:1137-1149`); `OutboxRepository.InsertEvent/InsertTx` accept `db.Tx` and use `ON CONFLICT DO NOTHING` | Verified. |
| Canonical consumer | `OutboxWorker` + `OutboxDispatcher`; notification handlers registered in `SetupNotificationHandlers` | Verified. |
| External Product review consumers exist | `notification_worker.go:925-930`; switch cases `556-570`; policy prefix `external_product.review.` | Verified. |
| External Product review producers | No `external_product.review.*` producer found in backend | **Verified absence**. Consumers are orphaned today. |
| Notification dedup | Unique `(recipient_id, actor_key, type, entity_id)` (`000114`); repository `ON CONFLICT DO NOTHING` | Verified. |
| Notification policy | Commerce-critical category covers money/account; prefix matching in `category.go` | Verified. |

### 3.6 Target identity

| Claim | Evidence | Status |
|---|---|---|
| Target type enum | `promotion_target_type_enum` = `for_sale, auction, external_product` (`000066:41-45`) | Verified. |
| Target table uses enum | `promotion_contract_targets.target_type` (`000078:27-37`) | Verified. |
| Tickets/QVI use same enum | `promotion_delivery_tickets`, `promotion_qualified_impressions` (`000066:57-107`) | Verified. |
| Code assumes `external_product` | `target_type.go`; `contract_service.go:1591-1600`; `delivery_service.go:89-95, 409-413`; injectors; mobile DTOs | Verified. |

### 3.7 Media and URL validation facts

| Claim | Evidence | Status |
|---|---|---|
| Headline limit | 60 runes (`external_product.go:14-17, 319-334`) | Verified. |
| Description limit | 120 runes (`external_product.go:340-351`) | Verified. |
| Object identity | No separate object-name field exists today; `title` is the only headline/title field | Verified. |
| Destination URL | `NormalizeExternalURL` requires absolute http/https + host, lowercases scheme/host, strips fragment (`external_product.go:354-385`) | Verified. |
| URL allowlist / redirect resolution | None in backend; no server-side fetch | Verified. |
| Client external link behavior | `external_link_interstitial.dart` validates http/https, shows host, uses `LaunchMode.externalApplication` | Verified. |

### 3.8 Assumptions / unresolved technical facts

- The S3 Lambda that writes `hishumi-processed=faststart` is **not in this repository**. The backend validator is verified; the producer of the marker must be verified in the infrastructure/staging environment before implementation sign-off.
- Legacy data volume and content are unknown. Backfill correctness must be proven on a staging snapshot, not inferred from empty-dev assumptions.
- Old mobile app versions may not understand a new `external_creative` wire target type. Deployment must coordinate a minimum app version or a client-only alias; this is not a domain authority.
- The current media storage-key index is non-unique and media ownership is product-scoped. The migration cannot add a global unique index on per-creative media rows; it must dedupe storage keys into immutable assets and associate them per creative (§12.3).

---

## 4. Canonical Lifecycle

### 4.1 Status list

| Status | Meaning | Money |
|---|---|---|
| `pending_review` **(new)** | Submitted and waiting for Admin. No funding snapshot, no billing, no credit movement. Occupies the seller slot. | No money. |
| `rejected` **(new, terminal)** | Admin rejected the campaign. Reason persisted and seller-visible. Slot freed. | No money. |
| `prepared` **(reused)** | Approved; funding snapshot exists; direct payment pending. Reachable only through approval. | Credit applied; billing exists if `amount_due > 0`. |
| `active` | Approved and fully funded, inside the planned delivery window. | Allocation > 0; delivery/QVI permitted. |
| `paused` | Delivery suspended after activation. | Allocation retained; no delivery/QVI. |
| `finalizing` | Transient canonical finalization state. Retained; no new producer. | Finalization in flight. |
| `finalized` | Terminal. | Remaining allocation released exactly once. |

`prepared` is retained because its seller-facing label is already “Awaiting Payment” and its existing constraints describe a non-delivering, unpaid campaign. Its semantic change is that it can only be reached after approval.

### 4.2 State transition matrix

| From | Event | Authority | Guard | To | Money effect |
|---|---|---|---|---|---|
| — | Submit campaign | Seller | Valid Internal queue (1–10, owned/operable) or valid External creative/media; budget/duration/geography valid; seller eligible; platform gate enabled; idempotency key | `pending_review` | None; empty zero-balance allocation container only. |
| `pending_review` | Approve, due > 0 | Admin (`promotion.contract.review`) | Content + current operational preconditions pass | `prepared` | Funding snapshot; credit applied; one billing. |
| `pending_review` | Approve, due = 0 | Admin | Content + current operational preconditions pass | `active` | Credit applied; planned window starts; no billing. |
| `pending_review` | Reject | Admin | Non-empty reason | `rejected` | None; slot freed. |
| `pending_review` | Cancel | Seller | Status is pending | `finalized` (`SELLER_STOPPED`) | None; slot freed. |
| `pending_review` | Admin stop | Admin (`promotion.contract.stop`) | Status is pending | `finalized` (`ADMIN_STOPPED`) | None; slot freed. |
| `prepared` | Payment success | System finalizer | Approved, not invalidated, within deadline, seller/target/creative eligible, amount matches | `active` | Direct funding ledger; planned window starts. |
| `prepared` | Payment deadline | System worker | `funding_expires_at <= DB now`; not paid | `finalized` (`PAYMENT_EXPIRED`) | Close billing; release credit-origin allocation. |
| `prepared` | Seller cancel / Admin stop | Seller / Admin | Status is prepared | `finalized` (`SELLER_STOPPED` / `ADMIN_STOPPED`) | Close billing; release credit-origin allocation. |
| `prepared` | Captured payment cannot start | System | Ineligible/invalidated/deadline passed | `finalized` (`FUNDING_FAILED` / `PAYMENT_EXPIRED`) | Refund liability; release allocation. |
| `prepared` | Creative invalidated | Admin | Exact prepared contract; creative active | `prepared` (unchanged) | No money; payment blocked. |
| `prepared` | Creative restored | Admin | Same immutable creative/content hash | `prepared` (unchanged) | No money; payment allowed again if within deadline. |
| `active` | Pause | Seller (`SELLER_REQUESTED`) | Status active | `paused` | Invalidate tickets; no money. |
| `active` | Creative invalidated | Admin/System | Status active; creative active | `paused` (`TARGET_INELIGIBLE`) | Invalidate tickets; no money. |
| `paused` | Resume | Seller | Status paused; creative/product eligible; seller eligible; allocation > 0; window remains | `active` | No money; `planned_finish` shifts by paused duration. |
| `active` | Schedule completed | System | `planned_finish <= DB now` | `finalizing` → `finalized` (`SCHEDULE_COMPLETED`) | Release split exactly once. |
| `active` | Seller stop / Admin stop | Seller / Admin | Status active | `finalizing` → `finalized` (`SELLER_STOPPED` / `ADMIN_STOPPED`) | Release split exactly once. |
| `active` | Internal all targets permanently inoperable | System | Internal; no operable target; all reasons permanent | `finalizing` → `finalized` (`TARGET_INELIGIBLE`) | Release split exactly once. |
| `paused` | Seller stop / Admin stop | Seller / Admin | Status paused | `finalizing` → `finalized` (`SELLER_STOPPED` / `ADMIN_STOPPED`) | Release split exactly once. |
| `rejected` | — | — | Terminal | — | None. |
| `finalized` | — | — | Terminal | — | — |

### 4.3 Authorities

- **Seller:** submit, cancel pending/prepared, pause/resume, stop, Internal queue refill/replace after activation.
- **Admin:** approve/reject pending; stop non-terminal; invalidate/restore an approved External creative.
- **System:** payment finalizer, payment expiry, schedule completion, internal target sweep, External creative auto-pause. No automatic reactivation.
- **Payment provider/webhook:** never writes contract status directly; drives the canonical billing/finalization boundary.

### 4.4 Seller-visible actions

| Status | Actions |
|---|---|
| `pending_review` | Cancel. No payment action. |
| `rejected` | View reason; create a new campaign. No payment action. |
| `prepared` | Pay (if due > 0), Cancel. If creative invalidated, Pay is disabled with a reason. |
| `active` | Pause, Stop, Analytics, Manage Products (Internal only). |
| `paused` | Resume, Stop, Analytics, Manage Products (Internal only). |
| `finalizing` | None. |
| `finalized` | None; view outcome/analytics. |

### 4.5 Admin-visible actions

| Status | Actions |
|---|---|
| `pending_review` | Approve, Reject (reason required), Stop. |
| `prepared` | Stop; view funding; invalidate/restore External creative. |
| `active` | Stop; invalidate External creative. |
| `paused` | Stop; restore External creative if invalid. |
| `finalizing` / `finalized` / `rejected` | Read-only. |

### 4.6 Rejection and resubmission

- Rejection is terminal for that campaign, matching `REJECTED → END`.
- Reason is persisted on the contract and in review history, and is seller-visible.
- Slot is freed immediately.
- Resubmission is a new campaign with a new review decision. No in-place resubmit endpoint in V1.
- A rejected campaign never has a billing or ledger entry, so there is no refund path.

### 4.7 Payment failure / expiry

- Gateway decline does not revoke approval and does not activate. Billing remains pending; seller may retry before deadline.
- No ticket/QVI/charge while `prepared`.
- At deadline, finalize `PAYMENT_EXPIRED`; close billing; release credit-origin allocation.
- Late capture after terminal creates a refund liability only; never allocation/credit/reactivation.

### 4.8 Pause / resume after activation

- Pause invalidates issued tickets; no delivery/QVI while paused.
- Resume revalidates seller, product/creative, allocation, remaining window; shifts `planned_finish` by paused duration.
- External creative invalid → resume refused. Restore alone never auto-resumes.
- Admin stop remains terminal.

---

## 5. Unified Funding and Payment Model

### 5.1 Submission

There is no server-side draft in V1. The create form’s only persistence action is **Submit for review**, atomically creating and submitting the campaign.

On submit:

- contract row created with `pending_review`;
- CPM snapshotted at creation (preserved Owner rule);
- budget, duration, geography, kind, targets/creative frozen;
- a zero-balance holder-scoped `PROMOTION_ALLOCATION` account is created with no ledger entry (FK compatibility). It is a container, not a funding fact; pending/rejected campaigns may retain it;
- `credit_applied_rupiah = 0`, `amount_due_rupiah = 0` (NOT NULL snapshot columns);
- `funding_expires_at = NULL`;
- no billing, no ledger entry, no credit movement, no delivery eligibility.

The existing `PromotionContractService.Create` cannot implement this path unchanged: it locks allocation and credit, applies credit, writes a non-null `funding_expires_at`, and may create a billing. Submission must use a dedicated submit/create path that performs none of those steps. Approval must use a dedicated approval write because `ContractRepository.Update` omits the funding and review columns (§3.2).

### 5.2 Awaiting review

- No billing, no funded allocation, no payment methods, no delivery, no QVI.
- `GET /contracts/:id/funding` returns `status=pending_review`, `billing=null`, `methods=[]`.
- `POST /payments/billing` rejects any billing not belonging to an approved `prepared` campaign.
- Campaign occupies the seller slot.

### 5.3 Approval — canonical transaction

Admin approval is the only producer of the funding snapshot. It runs in one `db.WithTx` transaction.

**Lock order inside approval**

1. Contract row `FOR UPDATE`.
2. Require `pending_review`.
3. Revalidate current operational preconditions (seller, targets, creative validity, media presence). For Internal, at least one currently operable target is required; other inoperable queue entries do not block approval. If fail: return a typed precondition error; no money; status remains `pending_review`.
4. Read the DB clock with `clock_timestamp()` (or `statement_timestamp()`) **after** the contract lock. `NOW()`/`GetDBTime` is the transaction-start timestamp and can predate a long lock wait; it must not start the 24-hour window.
5. Get/create the empty `PROMOTION_ALLOCATION` account for the contract (normally already created at submission).
6. Apply credit using a single FinanceService operation (for example `ApplyPromotionCreditToBudget`) that locks **allocation first, then credit**, reads the balance under the lock, applies `min(credit_balance, budget)`, inserts one ledger transaction (balanced credit/allocation entries) only when the applied amount is positive, and returns the applied amount. The operation is idempotent by `promotion_credit_allocation_<contract_id>`. The approval must not pre-lock/read credit before the allocation; use this finance method, not a caller-side balance read. The existing `RecordPromotionCreditAllocation` takes a caller-computed amount and rejects an amount above the balance, so it is not sufficient by itself.
7. Compute `amount_due = budget - credit_applied`.
8. Persist approval metadata + funding snapshot through a **dedicated approval write**, not `ContractRepository.Update` (which omits `funding_expires_at`, `credit_applied_rupiah`, `amount_due_rupiah`, and every review column):
   - `approved_at = DB clock read in step 4`;
   - `approved_by = admin`;
   - `approval_source = 'admin'`;
   - `reviewed_at = approved_at`;
   - `credit_applied_rupiah = applied`;
   - `amount_due_rupiah = due`;
   - `funding_expires_at = approved_at + 24h` computed from the same DB timestamp (prefer SQL `clock_timestamp() + interval '24 hours'`), never from application time;
   - if `due > 0`: `status = prepared`, planned window NULL;
   - if `due = 0`: `status = active`, `planned_start = approved_at`, `planned_finish = approved_at + duration`.
9. If `due > 0`, create exactly one pending funding billing (`promotion_contract_funding`, target = contract id, gross = due). This is a new row; it is not an existing-row lock.
10. Append review history (`approve`, actor admin).
11. Insert `promotion.campaign.approved` outbox event in the same transaction.
12. Commit.

If any write fails, `WithTx` rolls back the whole transaction. `WithTx` retries serialization/deadlock failures; the contract lock + status guard and the ledger idempotency key make a retry safe. No approved-but-unfunded state can commit.

**Concurrency and lock-order proof**

- Two approvals: contract row lock serializes; second sees non-pending and returns a canonical conflict/current state; no second credit/billing.
- Approval vs seller cancel/admin stop: contract lock; one wins; loser sees terminal/non-pending; no money.
- Approval vs another approval spending the same credit: allocation locks differ, credit lock serializes; no over-spend; lock order contract → allocation → credit is consistent.
- Approval vs payment initiation: no billing exists before approval commits. After commit, initiation locks an active payment first when known, then billing, then contract; otherwise it locks billing, re-reads active, and rolls back/restarts if one appears. Approval holds contract → allocation → credit and inserts a **new** billing row; that row is unobservable before commit and therefore does not create a lock cycle. Approval must never lock or update an existing payment row.
- Approval vs expiry: expiry only selects prepared rows; pending rows are never selected.
- Approval vs creative invalidation: both lock contract first; invalidation then locks creative. Approval may read the creative under the contract lock. If invalidation committed first, approval sees invalid and fails; if approval wins, invalidation runs after approval and blocks payment or pauses the active campaign. No inversion.
- Approval must not acquire any earlier lock after allocation/credit. If an implementation ever needs to lock an existing billing during approval, that is a design error: approval only runs when no funding billing exists.

**DB clock:** `approved_at` and `funding_expires_at` use the database clock read after the lock; the 24-hour window is derived from the persisted approval timestamp. Payment initiation and expiry comparisons must use the DB clock, never `time.Now()`.

**Approval-time ineligibility:** Approve returns a specific conflict/precondition error naming the failed product/creative/seller check. The campaign remains `pending_review`. It is not silently rejected. Admin may reject with a seller-visible reason or leave it pending.

### 5.4 Payment becomes possible only when

- status `prepared`;
- `approved_at` non-null;
- `approval_source` is `admin` (or `legacy_implicit` for legacy rows);
- funding billing pending;
- `funding_expires_at > DB now`;
- External creative status is `active`.

Payment initiation must lock/read the contract and verify approval and creative validity. It must not rely only on billing status. It must compare `funding_expires_at` against the DB clock, not `time.Now()`.

#### 5.4.1 Billing payment intent states

| State | Active slot | Meaning | Continuable |
|---|---|---|---|
| `pending` | yes | one live billing payment intent | yes, while unexpired and a usable session exists |
| `capture` | yes | gateway captured; billing/contract finalization is in progress | no |
| `challenge` | yes | fraud-review hold | no |
| `settlement` | no | money settled; funding/refund decided by the billing settlement authority | no |
| `deny` / `cancel` / `expire` | no | terminal local intent; a later gateway settlement is refund-only | no |

Canonical transitions:

- `pending → settlement` or `pending → capture`: verified funding payment; billing settlement authority decides fund vs refund.
- `pending → cancel`: superseded by a different method (existing behavior).
- `pending → expire`: payment expiry worker / deadline.
- `pending → deny`: gateway failure.
- `capture`/`settlement`/`challenge` → terminal resolution per the existing payment authority; no new active intent while `capture`/`challenge` is active.
- `cancel`/`expire`/`deny` are terminal as intents. A later gateway settlement **does not** transition them back to a funding state; it is recorded as a captured-after-terminal webhook event and a refund liability.

`idx_active_payment_per_billing` is the DB authority for the active set: `(reference_type='billing', reference_id, status IN ('pending','capture','challenge'))`. Payment initiation must use a repository lookup that matches this exact set (`FindActiveBillingPayment`), not only `FindPendingBillingPayment`. `FindPendingBillingPayment` remains a continuation-only query. A `capture` or `challenge` row blocks a new intent; it is never replaced by a new payment. `FindActiveBillingPayment` must **not** filter by `expired_at`: an expired `pending` row still owns the active slot and must be terminalized to `expire` before a replacement is inserted.

#### 5.4.2 Payment-initiation protocol — bounded restart, payment-first when known

1. **Non-locking hint read.** Read the billing and the active billing payment without locks. This is a hint only; it never authorizes a mutation.
2. **Active payment known.** Open one transaction and acquire:
   1. active payment row `FOR UPDATE`;
   2. billing row `FOR UPDATE`;
   3. contract row `FOR UPDATE`;
   4. creative read (External).
   Then revalidate ownership, billing type/status, deadline, contract approval/eligibility, and payment relation. If the payment is `pending`:
   - same method and unexpired → reuse it;
   - different method → mark the existing payment `cancel`, then create exactly one new `pending` payment;
   - expired → mark `expire`, then create a new pending payment only if the billing/contract guard still passes.
   If the payment is `capture` or `challenge` → return `PAYMENT_INTENT_PROCESSING` / `PAYMENT_INTENT_UNDER_REVIEW`; do not create a replacement. If it is terminal/settled → treat it as history and create a new pending payment only if the billing/contract guard passes.
3. **No active payment known.** Open one transaction and acquire:
   1. billing row `FOR UPDATE`;
   2. **re-read** the active billing payment under the billing lock;
   3. contract row `FOR UPDATE`;
   4. creative read.
   - If the re-read still finds no active payment, create exactly one pending payment.
   - If it finds an active payment, **do not lock or update that payment in this transaction**. Roll back and restart at step 2, so the next attempt locks the payment first. This is the only case where a payment is discovered after billing was acquired.
4. **Bounded restart.** The outer initiation loop may restart at most 3 times. Exhaustion returns a retryable `409 PAYMENT_INTENT_CONTENTION`; no provider call, no payment/ledger/contract mutation. `db.WithTx` deadlock/serialization retries remain separate; a retry inside the closure may itself discover an active payment and must use the same rollback/restart rule.
5. **Guard before creating or reusing.** The contract must be `prepared`, approved, within the DB-clock deadline, structurally valid, and (External) creative-active. The billing target must equal the contract id, the billing must be pending, and the requested amount must match. Failure rolls back with no payment row.
6. **Commit, then provider.** The payment intent row is committed before any provider call. Snap session creation/reuse happens outside the DB transaction. If the provider call fails, the pending row remains and a retry reuses it; `isSnapExistingTransactionPossible` / `waitForPersistedPayment` recover an ambiguous provider session. A restart before commit therefore cannot repeat a provider side effect.

**Forbidden:** acquiring an existing payment row lock after the billing lock. An ordinary `UPDATE payments` also takes an implicit row lock; `MarkAsFailed` is therefore not allowed after billing unless the payment row was already locked first. The current handler (`dependencies.go:4806-4885`) locks billing first and calls `MarkAsFailed` on an existing pending payment during a method switch; that is `billing → payment` and must be replaced by the protocol above.

**Rejected alternatives**

- **Global order `billing → payment`:** would require rewriting the shared webhook/discovery settlement path and risks order/subscription/refund lock interactions. Rejected.
- **Advisory lock on billing:** serializes initiation but not the webhook, so it does not prevent `payment → billing` inversion and adds a new lock mechanism. Rejected.
- **`SELECT/UPDATE ... NOWAIT` on the payment after billing:** still acquires the payment lock after billing and turns a potential wait into an implementation-specific abort; it does not establish a canonical order. Rejected.
- **Two active payments or weakening `idx_active_payment_per_billing`:** permits double payment/double funding. Rejected.
- **Failing the billing on late capture:** lets a superseded payment kill the replacement intent. Rejected in favor of refund-only late capture.
- **Blocking method switch while a payment is pending:** changes existing seller behavior; not required by the technical race. Rejected.

**Current unique-index consequence:** `FindPendingBillingPayment` only returns `pending` (`payment_repository.go:268-297`), but the unique index also treats `capture` and `challenge` as active. A capture/challenge row would make a new `CreatePayment` fail with a unique violation. The active-payment lookup fixes this; a capture/challenge is a processing state, not a replacement opportunity.

#### 5.4.3 Concurrency scenario matrix

| Scenario | Timeline / locks | Wait cycle | Duplicate or lost money | Correct outcome |
|---|---|---|---|---|
| A. Concurrent first initiation | Both hints see none. T1 locks billing, re-reads none, creates P1. T2 waits billing; after T1 commits, T2 re-reads P1, rolls back, restarts locking P1 first, then billing. | None (T2 never waits for P1 while holding billing). | No duplicate active payment. | One pending intent; same method reuses, different method supersedes under payment-first. |
| B. Initiation vs method switch | T1 active P1: locks P1, billing; cancels P1, creates P2. T2 sees P2 and handles per status. | Same order; no cycle. | No two active payments. | One canonical pending intent; terminalize old before insert. |
| C. Initiation vs webhook | If webhook locks P1 first, it settles/funds; initiation waits P1, sees billing paid, returns conflict. If initiation locks P1 first, it cancels and creates P2; webhook later sees P1 terminal → refund-only. | Payment-first consistent; no cycle. | No double funding; superseded settlement refunded, replacement remains. | Webhook wins → no cancel; switch wins → old refund-only, new payable. |
| D. Initiation vs cancellation/Admin stop | Cancellation locks billing → contract. Initiation locks active payment → billing (waits). Cancellation finalizes; initiation guard fails. Or initiation holds billing first; cancellation waits; cancellation later fails billing. | No path holds contract then waits billing; no cycle. | No activation after cancellation; any settled payment after billing failed is refund-only. | Cancellation wins → no payment; initiation wins → payment later refunded if cancellation finalizes. |
| E. Webhook vs expiry/finalization | Expiry worker locks payment and marks expire, or finalizer locks billing → contract. Webhook locks payment → billing. Finalizer holds billing and waits contract; webhook waits billing. | Finalizer never needs payment, so no cycle. | No activation after expiry; expired settlement refund-only. | Expiry wins → refund; webhook wins → expiry conditional update fails. |
| F. Late capture | Terminal P1 settles: webhook locks P1 → billing; records refund; no contract lock. Billing remains in its canonical state. | No contract lock; no cycle. | No double funding; no resurrection. | Refund liability only; replacement remains the funding path. |
| G. Retry after deadlock | `WithTx` rolls back and re-runs. `payment_intent` restart re-reads before any provider call. | Retries occur before provider; bounded. | No duplicate payment row, no duplicate funding, no repeated provider session. | Reuse existing pending intent or create exactly one; ambiguous provider response recovered by existing URL wait. |

### 5.5 Allocation lifecycle

- Allocation account container: created at submission, zero balance, no ledger entry.
- Credit portion: funded at approval.
- Direct portion: funded only by verified payment settlement.
- No funded allocation during `pending_review` or `rejected`.
- No direct funding while creative is invalidated.

### 5.6 Delivery becomes possible only when

1. status `active`;
2. inside `planned_start`/`planned_finish`;
3. allocation balance > 0;
4. target/creative operable;
5. platform delivery gate enabled;
6. viewer/geography/placement/pacing checks pass.

Delivery Ticket + QVI remain the final authority. Issuance must verify the contract's allocation balance is positive (read-only) in addition to status/window/operability; qualification rechecks the locked allocation and is the final financial authority. The current `IssueTicket` does not read the allocation (`delivery_service.go:386-469`); this is a required implementation change. If allocation is exhausted between issuance and qualification, qualification fails closed and no charge/QVI is created.

### 5.7 Never pays

At `approved_at + 24h`:

- finalization worker selects `prepared` rows with elapsed `funding_expires_at`;
- finalizes `PAYMENT_EXPIRED`;
- closes billing;
- releases credit-origin allocation;
- frees the slot.

### 5.8 Payment failure, method switch, and late capture

- No funding ledger entry; no activation for a gateway decline/cancel/expire.
- Campaign remains `prepared` until retry or expiry.
- A failed attempt does not create a refund liability.
- **Method switch.** A different requested method supersedes the existing `pending` payment (existing product behavior): the old intent is marked `cancel`, and exactly one new `pending` intent is created. The old provider session may still be payable until it expires.
- **Late capture is refund-only.** If a terminal/canceled/superseded payment later receives a gateway settlement/capture, the payment intent remains terminal; the system records a refund liability (`promotion_late_capture_refund_<payment_id>`) and a captured-after-terminal webhook event. It must **not** change the billing status and must **not** finalize/activate the contract. The replacement/new payment remains the only funding path. This preserves the intent state machine and prevents an old method from killing a newer payment. The superseded settlement is returned through the refund-liability path, not applied to funding; it is therefore not lost financially, but it does not resurrect a terminal intent.
- **Pending payment that settles but cannot fund.** Mark the payment row `settlement`/`capture` as payment truth (it is no longer active), then run the canonical funding finalizer. The finalizer records the cause-truthful terminal (`FUNDING_FAILED` for ineligibility, `PAYMENT_EXPIRED` for deadline), closes billing, releases any credit-origin allocation, and records the direct-payment refund liability. It never activates. This is the same finalizer used by §5.12, not the late-capture path.
- **No double funding.** Two settlements for the same billing serialize on the billing row: the first fundable settlement funds the contract; every later settlement for that billing is refund-only.
- **Provider availability:** No new payment provider is introduced. The design does not assume Midtrans (or any gateway) is configured in an environment. If the gateway is unavailable, payment initiation fails closed, no funding occurs, and delivery remains blocked. Payment-success/expiry proofs use the existing staging provider or a test double.

### 5.9 Rejection

- `rejected`; reason persisted.
- No billing, funded allocation, or ledger entry.
- No payment action.
- Slot freed.

### 5.10 Approved campaign edits

- Not allowed. Submission freezes configuration and creative.
- Approval binds exactly the submitted content.
- Internal queue refill/replace is allowed only after `active`/`paused`; it does not invalidate campaign approval because the campaign is already delivering and each product is independently revalidated.
- This is the only change to Internal queue behavior: pre-activation mutation is forbidden because it would change the reviewed queue.
- Any material change before delivery requires stopping and creating a new campaign.
- A different External creative requires a new campaign.

### 5.11 Paid campaign stop/finalize

Unchanged:

- outstanding tickets invalidated;
- remaining allocation released exactly once;
- credit-origin remainder → `PROMOTION_CREDIT`;
- direct-origin remainder → `PROMOTION_REFUND_PENDING`;
- terminal reason recorded;
- no duplicate release.

### 5.12 Creative invalidation while prepared

- Invalidation records `creative_status='invalid'`, reason, actor, time; it does not change `prepared` to `paused` and does not write `TARGET_INELIGIBLE` pause metadata.
- Payment initiation is blocked while invalid.
- Invalidation itself does not release credit; the normal deadline/stop finalization still governs the allocation.
- Payment finalization is blocked while invalid: if a previously initiated payment settles, the finalizer must not allocate; it records a refund liability and finalizes `FUNDING_FAILED` (money cannot be held for an invalid creative). The terminal reason must be cause-truthful: deadline elapsed → `PAYMENT_EXPIRED`; creative/seller/target became ineligible after a capture → `FUNDING_FAILED`. The current finalizer (`contract_service.go:800-808`) collapses both into `PAYMENT_EXPIRED` and must be split before this rule is implemented.
- Restore is allowed only for the same immutable creative/content hash; it sets the **creative** status back to `active` but never auto-activates or auto-resumes the contract.
- If content must change, the campaign is stopped and a new campaign is submitted.

### 5.13 Financial idempotency

- Approval state guard + contract lock.
- Billing unique per contract.
- Credit allocation key `promotion_credit_allocation_<contract_id>`; one ledger transaction only when `credit_applied > 0`; no zero-amount ledger entry.
- Direct funding key `promotion_contract_funding_<contract_id>`; one ledger transaction only when `amount_due > 0` is actually funded by a verified payment.
- Release key `promotion_allocation_release_<contract_id>`; one ledger transaction only when the final release amount is positive.
- No billing before `approved_at`.
- No credit allocation before `approved_at`.
- `credit_applied + amount_due = budget` for every approved campaign.
- Pending/rejected: both snapshot columns 0, deadline NULL, no billing/ledger/funded allocation. A zero-balance allocation container may exist.

---

## 6. Internal Campaign Flow

1. Seller opens “Buat Promosi”.
2. Selects **Internal**.
3. Selects 1–10 existing For Sale/Auction products (existing ownership/eligibility rules).
4. Enters duration, total budget, explicit geography.
5. Optionally sees a read-only funding estimate (no reservation).
6. Taps **Submit for Review** with `Idempotency-Key`.
7. Campaign is `pending_review`; no payment requested.
8. Admin reviews campaign + product queue; backend refreshes current operability at approval time.
9. On approval: credit applied; shortfall → `prepared`; full credit → `active`.
10. Seller pays if required via existing funding sheet.
11. Payment success activates.
12. Delivery starts only after activation and operational eligibility.
13. After activation, refill/replace queue products (max 10) under existing rules.
14. Pause/resume/stop as today.
15. Product ineligibility is handled by existing operability/delivery/finalization rules; approval never overrides it.

---

## 7. External Campaign Flow (One Flow)

### 7.1 Creative fields

| Field | Required | Rule | Evidence |
|---|---|---|---|
| `object_name` | Yes | Non-empty. Max 60 runes, reusing the existing `ValidateTitle` bound; this is a technical reuse of the current title limit, not a new Owner marketing policy. | `external_product.go:14-17, 319-334` |
| `headline` | Yes | Max 60 runes. | Same validator. |
| `description` | No | Max 120 runes. | `external_product.go:340-351` |
| Media | Yes, at least one | Existing validator limits: image ≤ 10 MB and ≥ 600×600; video ≤ 100 MB and ≤ 30 s; final MP4 bytes; owned commerce key. | `external_product_media_limits.go`; validator |
| `cta_type` | Yes | Approved fixed enum: `LEARN_MORE`, `VISIT_WEBSITE`, `SHOP_NOW`, `REGISTER`. `LEGACY_UNSPECIFIED` is migration-only and rejected from client input. | Design; no existing CTA field. |
| `destination_url` | Yes | Absolute http/https, host required, normalized; no domain allowlist or server-side redirect resolution in V1. | `NormalizeExternalURL`; `external_link_interstitial.dart` |
| Duration | Yes | Positive whole days; no maximum beyond technical representation guard. | `contract_service.go:99-104` |
| Budget | Yes | Positive Rupiah; minimum daily budget × duration. | `contract_service.go:416-434` |
| Geography | Yes | Explicit cities/regencies or explicit Seluruh Indonesia. | `contract_service.go:79-91` |

### 7.2 Media cardinality and ordering

- Current External Product supports multiple media; there is no per-creative count cap in the entity, API, or DB. V1 preserves that: 1..N, mixed image/video allowed.
- Order is `sort_order ASC, created_at ASC`; the media array order in the submit request is canonical and the server assigns `sort_order` from it.
- The first media in that order is the primary preview. Delivery hydration must use only campaign creative/media rows, never client URLs or old External Product rows.
- Each campaign has exactly one creative. A creative owns an ordered set of media associations; each association belongs to exactly one creative.
- Media bytes are represented by an immutable asset row keyed by `storage_key` (unique). An asset may be referenced by more than one creative **only** through legacy backfill where one old External Product was reused by multiple campaigns; a new campaign submission may not attach a `storage_key` that already exists in the asset table.
- This preserves one creative per campaign, immutable attached media, storage-key attach-once for new uploads, delivery continuity, and historical evidence without copying S3 objects. A global unique index directly on campaign-media rows is invalid because the current data model permits one External Product (and therefore its media rows) to be reused by multiple campaigns (§3.4). See §12.3 for the canonical tables.

### 7.3 CTA contract — Owner-approved final enum

The CTA enum is final and approved by the Owner:

| Machine value | EN label | ID label | Intended object | Public behavior |
|---|---|---|---|---|
| `LEARN_MORE` | Learn more | Selengkapnya | Generic business/service/event | Open destination |
| `VISIT_WEBSITE` | Visit website | Kunjungi Situs | Business/brand/service | Open destination |
| `SHOP_NOW` | Shop now | Beli Sekarang | External product | Open destination |
| `REGISTER` | Register | Daftar | Event/webinar | Open destination |
| `LEGACY_UNSPECIFIED` | — (internal marker) | — (internal marker) | Legacy backfill only | **Never a public CTA**; no CTA label is rendered |

Rules:

- **Backend validation authority:** one promotion entity/application enum owns the four selectable values. API creation/update rejects `LEGACY_UNSPECIFIED`, unknown values, and free text.
- **Database authority:** `cta_type` has a CHECK limited to the four selectable values plus `LEGACY_UNSPECIFIED`. The legacy value is written only by migration.
- **Seller UI:** renders exactly the four selectable localized labels; `LEGACY_UNSPECIFIED` is never offered, displayed, or accepted.
- **Admin preview:** shows the localized label for the four selectable values. For legacy rows with `LEGACY_UNSPECIFIED`, Admin sees an internal “Legacy — no public CTA” marker, never a fake public CTA.
- **Public UI:** renders only the four approved CTA labels. Legacy rows with `LEGACY_UNSPECIFIED` render no CTA label; delivery may still use the existing generic external-link behavior. Raw codes are never shown.
- **Analytics:** all four selectable values map to the same action (open the one destination URL). The canonical click event remains keyed by contract/target; `cta_type` is creative metadata. V1 has no per-CTA breakdown; a future breakdown is a reporting extension, not a new click authority.
- **Unknown historical/DB values:** write paths fail closed; read paths render no public CTA label and raise an operational warning; they are never silently mapped to `LEARN_MORE`.

### 7.4 Flow

1. Seller selects **External**.
2. Fills object name, headline, description.
3. Uploads image/video through existing upload path.
4. Chooses CTA, enters destination URL.
5. Enters duration, budget, geography.
6. Taps **Submit for Review** with `Idempotency-Key`.
7. Server validates media server-side (final bytes/marker) before DB persistence, then atomically claims idempotency, creates the contract (`pending_review`), creative, deduped media assets and ordered associations, one `external_creative` target, geography rows, review history, and submitted outbox event.
8. No External Product registration, picker, or approval wait.
9. Admin reviews campaign + creative.
10. Approve → funding/payment or credit-funded active.
11. Pay if required → active.
12. Delivery only after active + operational checks.

### 7.5 Preserved External rules

- Exactly one promoted object/creative per campaign.
- No queue, no 10-item limit, no refill/replace.
- Different creative after approval requires a new campaign.
- Existing media limits, Conditional PUT, and final-video validation unchanged.
- Feed + Commerce placements unchanged; Web excluded.
- QVI unchanged.

### 7.6 Creative invalidation after approval

- The creative has `status` (`active`/`invalid`) and reason/actor/time.
- Admin invalidation is the canonical post-approval “object no longer eligible” authority now that the External Product lifecycle is gone.
- `active` campaign + invalidation → `paused` with `TARGET_INELIGIBLE`; outstanding tickets invalidated; no auto-finalization.
- `prepared` campaign + invalidation → remains `prepared`, payment blocked; no credit release.
- Restore only for the same immutable creative/content hash; never auto-activates or auto-resumes.
- Content change requires a new campaign.
- No new background S3 scanner is introduced; existing orphan/media integrity mechanisms remain.

---

## 8. Admin Review Authority and UI

### 8.1 Queue

- New queue for `pending_review` campaigns, both kinds.
- Filters: kind, seller, submitted date.
- Capability `promotion.contract.review`.
- Read projection reuses the canonical contract repository; no second contract domain.

### 8.2 Detail

Admin sees on one screen:

- seller identity/account state;
- kind, submitted time;
- budget, CPM snapshot, duration;
- geography;
- Internal: every queued product with title, media thumbnail, current operability;
- External: object name, headline, description, CTA label, destination URL, all media previews, creative status;
- funding estimate (credit available, estimated due) as advisory;
- review history with actor type/identity;
- current status.

### 8.3 Actions

- **Approve:** no amount input; backend computes credit/due; returns `prepared` or `active`; writes history/outbox.
- **Reject:** reason required; `rejected`; reason persisted and seller-visible; slot freed; outbox.
- **Stop:** existing `promotion.contract.stop`; from pending/prepared/active/paused.
- **Invalidate/restore External creative:** `promotion.contract.review`; reason required for invalidate; restore only same content hash; no auto-activation.

### 8.4 Approval is content review, not operational override

- Approval does not bypass seller/product/creative eligibility, funding, or delivery gates.
- Backend refreshes operability immediately before approval; list-page snapshot is not authoritative.
- If a precondition fails, approval returns a typed error and leaves `pending_review`, no money.
- If eligibility changes after approval but before payment, payment finalizer fails closed and does not deliver.

### 8.5 Rejection reason

- Persist on contract (`review_reason`) and review history.
- Seller DTO exposes it; seller UI shows it.
- Admin sees exact reason and reviewer.
- No admin-only notes in the seller-visible reason.

---

## 9. Notification Event Contracts

### 9.1 Events

Use the existing outbox/notification architecture; no second subsystem.

| Event type | Producer transaction | Recipient | Idempotency key | Payload |
|---|---|---|---|---|
| `promotion.campaign.submitted` | Submit transaction | Seller | `promotion.campaign.submitted.<contract_id>` | contract_id, seller_id, kind, status `pending_review` |
| `promotion.campaign.approved` | Approval transaction | Seller | `promotion.campaign.approved.<contract_id>` | contract_id, seller_id, kind, status `prepared` or `active`, requires_payment, amount_due_rupiah, funding_expires_at, activated |
| `promotion.campaign.rejected` | Reject transaction | Seller | `promotion.campaign.rejected.<contract_id>` | contract_id, seller_id, kind, status `rejected`, rejection_reason |

- Producer uses `OutboxRepository.InsertEvent/InsertTx` in the same `db.Tx` as the state transition.
- Outbox insert failure rolls back the transition.
- No admin-only notes in payload.
- Legacy backfill emits no notification.
- Fully credit-funded approval sends an “approved and active” notification; it must not send “payment required”.

Seller-facing copy contract:

| Event | Title | Body |
|---|---|---|
| submitted | Promosi Dikirim | Promosi Anda sedang ditinjau Admin. |
| approved + requires_payment | Promosi Disetujui | Promosi disetujui. Selesaikan pembayaran sebelum `<deadline>`. |
| approved + activated | Promosi Disetujui | Promosi Anda disetujui dan sudah aktif. |
| rejected | Promosi Ditolak | Promosi ditolak. Alasan: `<seller-visible reason>`. |

Localization is resolved on the client from stable event/notification types; localized strings are not stored in the outbox payload.

### 9.2 Consumer

- Register the three event types in `SetupNotificationHandlers`.
- Add notification types `promotion.campaign.submitted`, `.approved`, `.rejected`.
- Category: `CommerceCritical` via `promotion.campaign.` prefix (affects campaign/money).
- Payload data includes `promotionContractId`, `kind`, `status`, and reason only for rejection.
- Mobile notification trigger enum and navigation mapping use `promotionContractId`; remove `external_product_id` navigation.
- Dedup: outbox idempotency + unique `(recipient_id, actor_key, type, entity_id)`. Duplicate outbox delivery is harmless.

### 9.3 Removal gate

Remove old `external_product.review.*` consumers only after the new producers/consumers are live and proven. Old consumers currently exist but have no producer.

---

## 10. Media Upload, Lambda Readiness, and Final Validation

### 10.1 Upload

- Reuse `POST /api/v1/media/upload-url` and the create-once Conditional PUT contract (`If-None-Match: *`).
- Storage namespace: `images/commerce/` and `videos/commerce/`.
- Ownership/key validation stays server-side.
- Attached creative keys become immutable; the upload URL endpoint must check the new `promotion_creative_media_assets` table. While the old `external_product_media` archive is retained, it must continue checking that table too, so a historical/soft-deleted key cannot be re-presigned.
- If promotion media is uploaded with `creation_intent_id`, submit must, after the idempotency claim and before entity creation, lock/require/consume the staged intent in the same transaction (the existing `mediastaging` pattern) so an expired `media_staging` row cannot let the orphan worker reclaim a submitted creative. On a replay, do not require the staging rows to still be live.

### 10.2 Video readiness and final-byte validation

Required submit order:

1. Seller uploads via existing Conditional PUT.
2. Existing Lambda processes/remuxes; no new media pipeline.
3. Backend verifies the exact storage key has `hishumi-processed=faststart`.
4. Backend reads and validates the final post-remux MP4 bytes; facts are derived from those bytes.
5. Only then may creative/media rows be committed as submitted.
6. Processing not ready → retryable `MEDIA_PROCESSING_NOT_READY`/`MEDIA_PROCESSING_STATUS_UNAVAILABLE`; no partial campaign.
7. Final validation failure → stable media-validation error; no campaign/creative/target rows.

Poster existence is **not** a completion signal. The marker alone is not sufficient; final bytes are validated. The marker producer (Lambda) is outside this repository and must be verified in staging (§21).

### 10.3 Attach-once integrity

- `promotion_creative_media_assets.storage_key` is globally unique. One S3 object has one immutable asset identity.
- `promotion_contract_creative_media` associates one creative with one asset and is unique on `(creative_id, asset_id)` and `(creative_id, sort_order)`.
- A new campaign submission rejects a `storage_key` already present in the asset table. Legacy backfill is the only path allowed to associate one asset with multiple creatives, and only when the old External Product was reused.
- The existing `idx_external_product_media_storage_key` is non-unique and remains an archive/read index only; it is not the new attach-once authority.
- The media upload attached-key checker and the orphan-worker `isReferenced` query must both add the new asset table in the same release that stops writing `external_product_media`. While the old archive is retained, keep the old `external_product_media` check as well; do not remove it first. `media_orphan_reconciliation_worker.go:309-345` currently treats `external_product_media.url` as the live reference, and removing it early can reclaim campaign media.

---

## 11. API and Wire Contract

### 11.1 Create/submit

`POST /api/v1/promotions/contracts`

Required header: `Idempotency-Key: <client-generated UUID>`.

Internal request:

```json
{
  "kind": "internal",
  "budget_rupiah": 30000,
  "duration_days": 3,
  "city_ids": ["3374"],
  "nationwide": false,
  "targets": [
    {"target_type": "for_sale", "target_id": "uuid"}
  ]
}
```

External request:

```json
{
  "kind": "external",
  "budget_rupiah": 30000,
  "duration_days": 3,
  "city_ids": ["3374"],
  "nationwide": false,
  "creative": {
    "object_name": "Toko Kopi Contoh",
    "headline": "Kopi segar setiap hari",
    "description": "Buka setiap hari 08.00–22.00",
    "cta_type": "LEARN_MORE",
    "destination_url": "https://example.com/promo",
    "media": [
      {"storage_key": "images/commerce/..."}
    ]
  }
}
```

Rules:

- `targets` required only for Internal, 1–10; array order is the queue position.
- `creative` required only for External.
- External `targets` is not accepted from the client; the server creates exactly one `external_creative` target.
- External media is supplied as ordered `storage_key`s. The server derives `media_type`, URL, metadata, and sort order (array index) from server-side validation; a client-supplied URL is never trusted.
- `cta_type` is an exact machine value from the four selectable values; `LEGACY_UNSPECIFIED` and unknown/free text are rejected.
- Response `201` with `status=pending_review`, `submitted_at`, null review fields, no funding obligation.
- Replay with the same key + normalized payload returns `200` with the same campaign ID and its current canonical projection; no new rows. Different payload returns `409 IDEMPOTENCY_CONFLICT`.

### 11.2 Seller reads

`GET /api/v1/promotions/contracts` and `/:id` add:

- `submitted_at`, `approved_at`, `rejected_at`, `review_reason`, `approval_source`;
- `creative` (External only);
- derived `can_pay`, `can_cancel`, `is_pending_review`, `is_rejected`, `is_creative_invalid`.

### 11.3 Funding disclosure

`GET /api/v1/promotions/contracts/:id/funding`

- `pending_review` / `rejected`: `billing=null`, `methods=[]`, `amount_due=0`.
- `prepared`: billing + methods; if creative invalid, methods empty and a blocking reason.
- `active`/`paused`/`finalized`: recorded funding facts read-only.

### 11.4 Admin

```text
GET  /api/v1/admin/promotions/reviews?status=pending_review&kind=&seller_id=&page=
GET  /api/v1/admin/promotions/reviews/:id
POST /api/v1/admin/promotions/contracts/:id/approve
POST /api/v1/admin/promotions/contracts/:id/reject       { "reason": "..." }
POST /api/v1/admin/promotions/contracts/:id/creative/invalidate { "reason": "..." }
POST /api/v1/admin/promotions/contracts/:id/creative/restore
```

- Approve/reject/invalidate/restore: `promotion.contract.review`.
- Stop: `promotion.contract.stop`.
- Monitoring endpoints remain read-only.

### 11.5 Payment

`POST /api/v1/payments/billing` adds an approval/creative guard and the canonical intent protocol:

- use `FindActiveBillingPayment` (statuses `pending`, `capture`, `challenge` — exactly `idx_active_payment_per_billing`), not `FindPendingBillingPayment` alone;
- if an active payment is known, lock it first, then billing, then contract, then read creative; if no active payment is known, lock billing first, re-read active, then contract; if an active payment appears after billing, roll back and restart with payment first (bounded, §5.4.2);
- require billing type `promotion_contract_funding`, billing pending, contract `prepared`, `approved_at` non-null, approval source admin/legacy, `funding_expires_at > DB clock`, and creative active (External);
- `capture`/`challenge` returns `409 PAYMENT_INTENT_PROCESSING` / `409 PAYMENT_INTENT_UNDER_REVIEW`; do not create a replacement;
- restart exhaustion returns `409 PAYMENT_INTENT_CONTENTION`; no provider call and no rows;
- otherwise `409 PROMOTION_NOT_APPROVED` / `PROMOTION_NOT_PAYABLE` / `PROMOTION_CREATIVE_INVALIDATED`.
- The current handler checks only billing ownership/status/deadline, reads the contract without a lock, only finds `pending`, and updates an existing payment after billing (`dependencies.go:4806-4885`); it must not be treated as compliant.

### 11.6 Target type

Canonical external target value becomes `external_creative`.

- `promotion_target_type_enum` adds `external_creative`.
- New producers emit `external_creative`; the old `external_product` value remains physically in PostgreSQL but is not produced by new code and is not accepted by active delivery/qualification paths for new tickets.
- Existing **contract target rows** are repointed from `external_product` to `external_creative` with `target_id = new creative id`.
- Historical `promotion_delivery_tickets` and `promotion_qualified_impressions` rows are **not rewritten**. They remain immutable billing/evidence facts with their original `external_product` value (§12.4).
- Outstanding issued External tickets are invalidated at cutover so no old-semantics ticket can qualify after the switch.
- Feed/search/commerce injectors, delivery placement/billability, Admin labels, and mobile DTO parsing update together. Historical reporting may alias `external_product` to `external_creative` at read time; it must not rewrite evidence rows.
- A different creative still requires a new campaign.

### 11.7 Removed endpoints

`/promotions/external-products*`, `/promotions/my/external-products`, `/admin/external-products*` are removed at the cutover release, after the minimum-app-version or client-alias gate in §17 is satisfied.

### 11.8 Errors

| Code | HTTP | Meaning |
|---|---|---|
| `IDEMPOTENCY_KEY_REQUIRED` | 400 | Submit without header. |
| `IDEMPOTENCY_CONFLICT` | 409 | Same key, different payload. |
| `PROMOTION_NOT_PENDING_REVIEW` | 409 | Approve/reject on non-pending. |
| `PROMOTION_APPROVAL_PRECONDITION_FAILED` | 409 | Current seller/product/creative precondition failed; no money. |
| `PROMOTION_REVIEW_REASON_REQUIRED` | 400 | Reject/invalidate without reason. |
| `PROMOTION_NOT_APPROVED` | 409 | Payment before approval. |
| `PROMOTION_NOT_PAYABLE` | 409 | Billing/status/deadline invalid. |
| `PROMOTION_CREATIVE_INVALIDATED` | 409 | External creative invalid. |
| `PROMOTION_CREATIVE_REQUIRED` | 400 | External create without creative/media. |
| `PROMOTION_CREATIVE_INVALID` | 400 | Creative validation failed. |
| `PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE` | 409 | Pre-activation queue mutation. |
| `PROMOTION_ALREADY_FINALIZED` | 409 | Terminal action. |
| `PROMOTION_REJECTED` | 409 | Payment/action on rejected. |
| `MEDIA_PROCESSING_NOT_READY` | 409 | Video remux/marker not ready; retryable; no rows. |
| `MEDIA_PROCESSING_STATUS_UNAVAILABLE` | 503 | Media processing authority unreachable; no rows. |
| `PROMOTION_STORAGE_KEY_IMMUTABLE` | 409 | Storage key already attached to an asset; cannot be reattached. |
| `PAYMENT_INTENT_PROCESSING` | 409 | An active `capture` billing payment is being finalized; no replacement intent. |
| `PAYMENT_INTENT_UNDER_REVIEW` | 409 | An active `challenge` billing payment is under fraud review; no replacement intent. |
| `PAYMENT_INTENT_CONTENTION` | 409 | Bounded payment-intent restart exhausted; retry; no provider call or rows changed. |

---

## 12. Canonical Data Model and Constraints

### 12.1 `promotion_contracts`

Add:

- `submitted_at timestamptz NOT NULL DEFAULT now()`
- `approved_at timestamptz NULL`
- `rejected_at timestamptz NULL`
- `reviewed_at timestamptz NULL`
- `approved_by uuid NULL` FK users
- `rejected_by uuid NULL` FK users
- `review_reason text NULL`
- `approval_source text NULL` (`admin` | `legacy_implicit`)
- `funding_expires_at timestamptz NULL` (was NOT NULL)
- keep `credit_applied_rupiah bigint NOT NULL DEFAULT 0`
- keep `amount_due_rupiah bigint NOT NULL DEFAULT 0`

Status enum adds `pending_review`, `rejected`; default becomes `pending_review` only in the enforcing phase.

Required constraint changes (the current schema must be altered, not merely extended):

- Drop/replace `promotion_contracts_funding_equals_budget` (`000183:138-140`). It currently requires `credit+due=budget` for every status and makes `pending_review`/`rejected` rows impossible when budget > 0.
- `ALTER COLUMN funding_expires_at DROP NOT NULL` (`000183:76`).
- Replace the planned-window CHECK from `000201:91-101` so `pending_review`/`rejected` are legal with NULL planned windows.
- Rebuild the seller-slot partial unique indexes to include `pending_review` and exclude `rejected`/`finalized` (`000201:114-122`).
- Add partial unique indexes to enforce one `submit` and at most one `approve`/`reject` review-history row per contract (§12.2).
- `submitted_at` is `NOT NULL DEFAULT now()` for new rows; backfill existing rows from `created_at`.

Status-aware constraints:

- `pending_review`: credit=0, due=0, `funding_expires_at IS NULL`, `approved_at IS NULL`, `approved_by IS NULL`, `approval_source IS NULL`, `rejected_at IS NULL`, `rejected_by IS NULL`, `review_reason IS NULL`; planned windows NULL.
- `rejected`: credit=0, due=0, `funding_expires_at IS NULL`, `approved_at IS NULL`, `approved_by IS NULL`, `approval_source IS NULL`, `rejected_at IS NOT NULL`, `rejected_by IS NOT NULL`, `review_reason IS NOT NULL`; planned windows NULL; `terminal_reason IS NULL`.
- `prepared`/`active`/`paused`/`finalizing`: `approved_at IS NOT NULL`, `approval_source IS NOT NULL`, `funding_expires_at IS NOT NULL`, `credit+due=budget`; `approval_source='admin'` requires `approved_by IS NOT NULL`; `legacy_implicit` requires `approved_by IS NULL`.
- `prepared` should have `amount_due > 0` (a fully credit-funded approval activates). Verify legacy prepared rows on staging before enforcing this as a hard CHECK.
- `finalized`: either pre-approval cancellation (`approved_at IS NULL`, `approval_source IS NULL`, credit=0, due=0, `funding_expires_at IS NULL`, planned windows NULL) or approved (`approved_at IS NOT NULL`, `approval_source IS NOT NULL`, `credit+due=budget`).
- `funding_expires_at IS NULL OR funding_expires_at > approved_at`. The existing `funding_expires_at > created_at` check is NULL-safe and remains true for approval.
- Planned window: `pending_review`/`rejected` and pre-approval `finalized` NULL; `prepared` NULL; `active`/`paused`/`finalizing` non-NULL; approved `finalized` may retain.
- Slot indexes include `pending_review, prepared, active, paused, finalizing`; exclude `rejected, finalized`.
- `allocation_account_id` remains NOT NULL; pending/rejected may hold the zero-balance container. No constraint may require a funded balance for pending/rejected.

### 12.2 Review history

`promotion_contract_review_history` (review/authority-decision history, not the full lifecycle audit):

- `id`, `contract_id`
- `from_status text NULL`, `to_status text NOT NULL`, `action`
- `actor_type` (`seller` | `admin` | `system`)
- `actor_user_id uuid NULL` FK users
- `reason text NULL`
- `metadata jsonb NULL`
- `created_at` (default DB now; index `(contract_id, created_at)`)
- actions: `submit`, `approve`, `reject`, `withdraw`, `admin_stop`, `creative_invalidate`, `creative_restore`, `legacy_implicit_approval`, `system_auto_pause`
- system actions have NULL `actor_user_id`; no fabricated admin. Financial and terminal facts remain on the contract and ledger; this table records review/authority decisions.
- Partial unique indexes: one `submit` per contract, and at most one `approve`/`reject` decision per contract. This makes "exactly one review history entry" a DB guarantee, not only an application convention.
- `withdraw` is the seller-cancel action for `pending_review` and `prepared`; `admin_stop` is the admin terminal action.

### 12.3 Campaign creative (External)

`promotion_contract_creatives`:

- `id` (new canonical id; one per campaign)
- `contract_id UNIQUE NOT NULL` FK contracts ON DELETE CASCADE
- `object_name text NOT NULL`
- `headline text NOT NULL`
- `description text NULL`
- `cta_type text NOT NULL` with CHECK: `LEARN_MORE`, `VISIT_WEBSITE`, `SHOP_NOW`, `REGISTER`, or `LEGACY_UNSPECIFIED` (migration-only; never accepted from a client)
- `destination_url text NOT NULL`
- `normalized_destination_url text NOT NULL`
- `content_hash text NOT NULL` (immutable content + ordered asset IDs/storage keys)
- `status text NOT NULL DEFAULT 'active'` (`active` | `invalid`)
- `invalid_reason text NULL`, `invalidated_at`, `invalidated_by`
- `created_at`, `updated_at`

`promotion_creative_media_assets` (immutable object identity):

- `id`, `owner_user_id` FK users
- `media_type` (`image`|`video`)
- `storage_key text NOT NULL UNIQUE`
- `url`, `thumbnail_url`, `metadata`
- `origin text NOT NULL` CHECK (`upload` | `legacy_backfill`)
- `created_at`
- no `deleted_at` in V1; assets are immutable. A future deletion requires an explicit retention decision and reference-safe cleanup.
- `storage_key` is the global attach-once authority; `url` is indexed for orphan reconciliation.

`promotion_contract_creative_media` (per-creative ordered association):

- `id`, `creative_id` FK creatives ON DELETE CASCADE, `asset_id` FK assets
- `sort_order int NOT NULL`
- `created_at`
- UNIQUE (`creative_id`, `asset_id`)
- UNIQUE (`creative_id`, `sort_order`)
- index (`creative_id`, `sort_order`, `created_at`)
- Legacy backfill may associate one asset with multiple creatives when an old External Product was reused; a new campaign submission may not attach an existing asset.

### 12.4 Target identity

- Add `external_creative` to `promotion_target_type_enum`.
- Backfill **only** `promotion_contract_targets` from `external_product` to `external_creative`, with `target_id = new creative id`.
- Do **not** update `target_type` on historical `promotion_delivery_tickets` or `promotion_qualified_impressions` rows. They are immutable billing/evidence audit facts and must keep the old value. Their `target_id` remains the old External Product id; if that table is retained as an archive (§16.2), the evidence remains resolvable; otherwise resolve evidence through `contract_id`.
- During cutover, invalidate outstanding issued tickets for External contracts so no old-semantics ticket can qualify after the switch. All new tickets/QVI use `external_creative`. This requires a delivery drain/write freeze (§17); a config gate alone cannot stop a transaction that already passed the gate.
- Recreate the single-external-target partial unique index on `target_type='external_creative'`; drop the old index on `external_product`. Verify zero `external_product` rows remain in `promotion_contract_targets` before enforcing.
- Old enum value remains physically in PostgreSQL for historical tickets/QVI but is never produced by new code. Active delivery/qualification paths must not accept `external_product` for a new ticket; historical evidence is read-only.
- Reporting may alias the historical value to `external_creative` at read time; it must never rewrite the evidence rows.

### 12.5 Idempotency

No new table. Reuse `idempotency_records` with composite key `promotion.submit:<seller_id>:<raw_key>`, operation `promotion.campaign.submit`, payload hash = canonical request fingerprint, entity id = claimed contract UUID.

Rules:

- The claim is the **first write** in the submit transaction. Do not create a contract, creative, asset, target, geography, review history, or outbox row before the claim.
- The key is seller-scoped; the operation column is checked; a different payload/operation is a typed conflict (`IDEMPOTENCY_CONFLICT`), not a new campaign.
- `created=true`: the returned `entity_id` is the contract UUID; create the contract with that exact ID and all child rows in the same transaction.
- `created=false`: perform no writes; return the existing contract (current canonical projection) or 409 if the payload differs. The fast-path read is an optimization only; the in-transaction claim is the authority.
- Media validation is read-only and may run before the transaction. If `creation_intent_id` staging is used, lock/require/consume it after the claim and only on the created path.
- 30-day retention is the replay window. The cleanup worker deletes by `created_at` and does not honor `expires_at`; after cleanup a retry is a new request. The seller-slot index prevents a duplicate non-terminal campaign; if the old campaign is terminal, a post-cleanup retry may create a new campaign. This is a documented boundary, not perpetual idempotency.

### 12.6 Outbox

No schema change. Reuse `outbox` and notification tables.

### 12.7 Billing payment intent constraints

- The existing `payments` table remains the payment-intent authority; no new payment table or subsystem.
- `idx_active_payment_per_billing` is the DB serialization backstop: one active row per billing where `reference_type='billing'` and `status IN ('pending','capture','challenge')` (`000001:2124`).
- `FindActiveBillingPayment` must use exactly that status set. `FindPendingBillingPayment` remains a continuation query only; a `capture`/`challenge` row blocks a new intent.
- A method switch marks the old pending row `cancel` and creates exactly one new pending row; the old provider session may settle later and becomes refund-only.
- A pending payment that settles but cannot fund becomes `settlement`/`capture` (payment truth) and is no longer active; the canonical funding finalizer owns the `FUNDING_FAILED`/`PAYMENT_EXPIRED` terminal, billing close, release, and direct-payment refund liability.
- A terminal payment that later settles remains terminal as an intent; the webhook event records the captured-after-terminal fact and the ledger records the refund. No new payment status is required for V1.
- Late capture of a **terminal/superseded** payment never changes `billing_transactions.status` or `promotion_contracts.status`; those remain owned by funding finalization, expiry, cancellation, and Admin stop. A pending payment that settles and cannot fund follows the canonical finalizer, not the late-capture path.

---

## 13. Transaction Boundaries and Global Lock Order

### 13.1 Global lock order

Canonical order for **existing-row locks**, first to last:

1. existing payment row (settlement, discovery, late capture, and payment initiation only when it reuses/supersedes an active payment: `pending`, `capture`, or `challenge`)
2. billing row
3. contract row
4. creative row (External governance; only paths that mutate it or need governance serialization)
5. `promotion_contract_targets` rows (queue mutation)
6. delivery ticket rows
7. allocation account
8. credit account
9. refund-pending account
10. platform revenue / bank settlement / other ledger system accounts

Rules:

- A transaction may start later in the order, but must never acquire an earlier **existing-row** lock after a later one.
- **Payment initiation has two shapes.** If an active payment (`pending`/`capture`/`challenge`) is known from the non-locking hint, lock it first, then billing, then contract. If no active payment is known, lock billing first, re-read the active set under the billing lock, then contract; if an active payment appears, **roll back and restart with payment first**. It must never lock or update an existing payment after billing. A `capture`/`challenge` row blocks a new intent. The bounded restart is the only allowed race resolution; the billing lock prevents two no-active-path creators.
- New-row inserts (contract, creative, asset, association, target, ticket, billing, outbox, history, payment) do not participate in existing-row ordering. A new row cannot be observed or locked by another transaction before commit. A unique-index wait is safe only when the inserting transaction does not hold a later lock that the conflicting transaction needs; the per-operation proofs below show this. In particular, the no-active initiation path inserts a **new** payment row after billing/contract; it never locks an existing payment.
- Finance promotion methods must pre-lock the accounts they use in canonical order (allocation before credit before refund-pending before bank) before calling `LedgerRepository.CreateTransaction`. `CreateTransaction` performs a multi-account `FOR UPDATE` in `ANY($1)` order (`ledger_repository.go:128-134`); it must never be the first lock acquisition for multiple promotion accounts.
- `db.WithTx` retries 40001/40P01 up to 3 attempts; every promotion operation must be idempotent under retry. The application-level payment-intent restart is separate and must occur before any provider call.

**Current-code reconciliation**

- Webhook/discovery settlement is `payment → billing → contract → allocation → bank` (`payment_webhook.go:491`, `billing_service.go:157`, `contract_service.go:739,750`).
- Finalization/expiry is `billing → contract → tickets → allocation → credit/refund` (`contract_service.go:997-1011,1348-1427`).
- Ticket issuance is `contract → ticket` (`delivery_service.go:397,457`); qualification is `contract → ticket → allocation → revenue` (`qualification_service.go:115,125,265`).
- Pause is `contract → tickets` (`pause_service.go:143,161`).
- Approval (design) is `contract → creative read/lock → allocation → credit → new billing`.
- Payment initiation currently locks billing first and can update an existing pending payment on a method switch (`dependencies.go:4806-4885`). That is `billing → existing payment`, an inversion with the settlement path `payment → billing`, and a real deadlock. It is **not** safe as written and must be corrected before implementation.

**Lock-order matrix (actual current code vs canonical design)**

| Operation | Actual current order | Canonical design | Verdict |
|---|---|---|---|
| Webhook/discovery settlement | payment → billing → contract → allocation → bank | same | Safe |
| Expiry/finalization | billing → contract → tickets → allocation → credit/refund | same | Safe |
| Seller/admin stop prepared | billing → contract → tickets → allocation → credit/refund | same | Safe |
| Approval | not implemented | contract → creative read → allocation → credit → new billing | New; safe |
| Payment initiation, no active payment | billing → contract read → new payment | billing → active re-read → contract `FOR UPDATE` → new payment; if active appears, rollback/restart | Safe with bounded restart |
| Payment initiation, active payment/method switch | billing → existing payment update | existing payment → billing → contract → payment | **Deadlock today; fix** |
| Payment initiation, capture/challenge | billing → CreatePayment (unique violation) | existing payment → billing → return processing/under-review | No replacement |
| Normal billing settlement/funding | payment → billing → contract → allocation → bank | same | Safe |
| Pending payment settles but not fundable | (not implemented) | payment → billing → refund-only; payment settlement truth; no contract change | New; safe |
| Late capture of terminal/superseded payment | payment → billing → **billing marked failed** | payment → billing → refund-only; **no billing status change** | Behavior change required |
| Ticket issue | contract → new ticket | contract → new ticket | Safe |
| QVI qualify | contract → ticket → allocation → revenue | same | Safe |
| Pause | contract → tickets | same | Safe |
| Creative invalidate | not implemented | contract → creative → tickets (active only) | New; safe |
| Creative restore | not implemented | contract → creative | New; safe |
| Internal target add/remove | contract → target rows | same, but guard only active/paused | Guard change |
| Submit | not implemented | claim → new allocation → new contract → creative/assets → targets → history → outbox | New; new-row inserts only |

**Deadlock proof required by the design**

- Corrected payment initiation closes the only inversion: an active payment is locked before billing; a payment discovered after billing causes rollback/restart, so no transaction ever waits for a payment while holding billing.
- No path holds contract then waits for billing: approval only inserts a new billing; finalization, prepared cancel/stop, and initiation lock billing before contract; invalidation, QVI, and ticket paths do not touch billing.
- No path holds ticket then waits for contract: qualification and pause/issue lock contract first.
- No path holds credit/refund then waits for allocation: approval and release lock allocation first.
- Late capture holds payment → billing and never locks contract on the refund-only path; it cannot block a funding finalizer that holds billing → contract.
- Two approvals serialize on the shared seller credit row but never on each other's contract-scoped allocation rows.

### 13.2 Operation boundaries

| Operation | One transaction contains | Must not contain |
|---|---|---|
| Submit | idempotency claim first, allocation container, contract, creative/assets/associations (External), targets, geography, review history, submitted outbox | billing, credit/funding ledger, active status; any entity write before the claim |
| Approve | contract lock, creative/precondition read, allocation/credit locks, funding snapshot, credit ledger, new billing insert (if due>0), status, review history, approved outbox | existing payment row, existing billing lock, ticket, QVI |
| Reject | contract lock, status/reason, review history, rejected outbox | billing, ledger |
| Seller cancel pending / Admin stop pending | contract lock, no tickets, zero-balance allocation container, status final, terminal reason, history | billing, credit/funding movement, funded balance |
| Seller cancel prepared / Admin stop prepared | billing lock, contract lock, billing close, tickets, credit release, status final | direct funding |
| Payment initiation | active payment first (if known) → billing → contract → creative read → new/reused payment; or billing → active re-read → contract → new payment with rollback/restart if active appears; capture/challenge returns processing | ledger, activation, provider call |
| Payment success/funding | payment → billing → contract → creative read → allocation → bank; one funding per billing | second billing/credit, QVI |
| Pending payment settles but not fundable | payment settlement truth → billing → contract finalizer (`FUNDING_FAILED`/`PAYMENT_EXPIRED`) → refund liability | activation |
| Late capture of terminal/superseded payment | payment → billing → refund liability; webhook event captured-after-terminal | billing status change, contract finalization, activation |
| Expiry finalize | billing → contract → tickets → allocation → credit/refund locks, release | duplicate release, reactivation |
| Creative invalidate | contract lock, creative lock, tickets if active, status/pause only for active, history | contract finalization, payment movement |
| Creative restore | contract lock, creative lock, content-hash check, creative status active, history | contract auto-activation/resume |
| Issue ticket | contract lock, ticket insert | allocation movement |
| Qualify QVI | contract lock, ticket lock, allocation lock, QVI insert, revenue ledger | second charge, contract finalization |
| Internal target add/remove | contract lock, target rows | billing, credit, delivery tickets |

`db.WithTx` guarantees rollback on error and retries serialization/deadlock failures; all money/outbox writes participate in the same transaction.

---

## 14. Submission Idempotency

- `POST /promotions/contracts` requires `Idempotency-Key`; missing → `400 IDEMPOTENCY_KEY_REQUIRED`.
- Composite key: `promotion.submit:<seller_id>:<raw_key>`.
- Operation: `promotion.campaign.submit`.
- Payload fingerprint: stable canonical serialization over the **normalized** inputs — kind, budget, duration, normalized/deduped geography (city set order-normalized), Internal targets in array order, or External creative fields + normalized CTA + normalized destination URL + media `storage_key`s in array order. Do not hash raw JSON. Target order and media order are business truth.
- **Claim is the first write.** Begin the transaction, call `GetOrCreate` with a newly generated candidate contract UUID, and do not create any entity before that call.
  - `created=true`: use `rec.EntityID` as the contract ID; create contract, creative/assets/associations, targets, geography, initial history, and submitted outbox in the same transaction.
  - `created=false`: perform no writes; load the existing contract by `rec.EntityID` and return its current canonical projection, or return `409 IDEMPOTENCY_CONFLICT` if the payload/operation differs.
- Media validation is read-only and may run before the transaction. The fast-path record read is an optimization only; the in-transaction claim is the authority. Do not create a contract, creative, target, history, or outbox row before the claim.
- Do not use the seller-slot index as idempotency.
- Any error rolls back the claim, all entities, and the outbox insert; no partial state can commit.

**Concurrency cases and required outcome**

1. **Same seller + same key + same payload, racing before either commits.** One transaction inserts the idempotency record. The other waits on the unique key (`ON CONFLICT`), then sees the committed record with the same hash (`created=false`) and returns the existing contract. Exactly one contract, one creative/target set, one submit history row, and one submitted outbox event.
2. **Same seller + same key + different payload, racing.** One wins. The loser waits on the unique key, reloads the record, compares the hash, and returns `409 IDEMPOTENCY_CONFLICT`; it writes nothing.
3. **Response lost after commit and retry.** The retry sees the record (`created=false`) and returns the same contract ID; no duplicate rows.
4. **Two requests race before either has committed.** Case 1/2 applies. If the winner rolls back, the loser's insert succeeds and it becomes the sole creator. There is no interleaving with two creators.
5. **Idempotency-record cleanup boundary.** The cleanup worker deletes by `created_at` after 30 days and does not honor `expires_at`. After deletion, a retry is a new request: the seller-slot index prevents a second non-terminal campaign; if the old campaign is terminal, a new campaign may be created. The API must not claim perpetual idempotency.
- **Deterministic replay:** the same key returns the same contract ID and creation facts; mutable lifecycle fields reflect the current canonical state. If a frozen response body is ever required, store it in `response_data` and document that; V1 does not require frozen mutable state.
- **Ambiguous commit:** if the database commit outcome is unknown to the caller, a retry is safe. It either sees the committed idempotency claim and replays, or the original transaction rolled back and the retry becomes the sole creator. The outbox idempotency key prevents a duplicate submitted event in either case.

---

## 15. Legacy Data Migration and Backfill

### 15.1 Legacy contract treatment

Existing statuses have no review history. Backfill:

- `submitted_at = created_at`;
- `approved_at = created_at`, `reviewed_at = created_at`, `approved_by = NULL`;
- `approval_source = 'legacy_implicit'`;
- review history row `legacy_implicit_approval`, `actor_type='system'`, `actor_user_id=NULL`, reason “Legacy campaign created before review-before-payment V1”;
- preserve exact `credit_applied_rupiah`, `amount_due_rupiah`, `funding_expires_at`, `allocation_account_id`, billing row/status, payment rows, allocation balance, planned windows, finalized_at, terminal/pause reasons.

Do not recompute credit, reset the 24-hour deadline, create a new billing, or fabricate an Admin identity.

### 15.2 Legacy External creative

For every external contract target:

- create one creative per contract, even if the same old External Product was reused by multiple campaigns;
- create/dedupe one `promotion_creative_media_assets` row per distinct active `storage_key` from the source product's active media across all products/contracts, with `origin='legacy_backfill'`. A reused product therefore yields one asset referenced by multiple creatives. If the same `storage_key` appears under different owner user IDs, stop and resolve manually; never silently share cross-owner media;
- copy `title` into both `object_name` and `headline` (legacy had one title); copy description, `destination_url`, and `normalized_destination_url`; set `cta_type='LEGACY_UNSPECIFIED'`;
- associate each creative's ordered media to the deduped assets (`promotion_contract_creative_media`), preserving `sort_order ASC, created_at ASC`; unique per `(creative_id, asset_id)` and `(creative_id, sort_order)`;
- set creative `status='active'` only when the old product review status was approved **and** at least one active media row exists; otherwise `invalid` with the old review reason or “legacy creative incomplete”;
- compute `content_hash` over the immutable content and ordered asset IDs/storage keys;
- repoint target `target_type='external_creative'`, `target_id = new creative id`;
- preserve historical ticket/QVI rows unchanged (immutable billing/evidence facts);
- invalidate outstanding issued External tickets during cutover; new tickets/QVI use `external_creative`;
- do not copy or rewrite S3 bytes and do not mutate old `external_product_media` rows.

Old `external_products`, `external_product_media`, and `external_product_review_history` are retained as a read-only archive until the evidence-retention decision (§16.2). They are not read or written by runtime Promotion paths. Do not drop them while historical QVI/ticket `target_id` evidence is within retention.

### 15.3 Legacy payment continuity

- Every old `prepared` row remains payable only while its original deadline is open and its current seller/target/creative eligibility passes. Approval metadata is legacy-implicit; billing and deadline are retained.
- If the old object is no longer approved/eligible, payment is blocked and the normal expiry/refund path applies; backfill does not make an ineligible campaign payable.
- Payment guard accepts `approval_source='legacy_implicit'` with non-null `approved_at`.
- Expiry worker continues to select prepared rows with elapsed deadlines.
- Old `active`/`paused`/`finalized` rows retain funding/release history. An old active External row whose backfilled creative is invalid remains status-preserved; the normal creative-ineligibility sweep pauses it and never auto-resumes it.
- Backfill and enforcement are deploy-ordered behind a promotion write freeze so an old writer cannot insert rows violating new constraints.

### 15.4 Verification

- Counts: every external target maps to exactly one creative; no duplicate creative per contract; one asset per distinct `storage_key`; every association points to a valid asset; no orphan association. Verify every external contract has exactly one `external_product` target before backfill; a contract with multiple targets is a pre-existing data exception requiring manual resolution.
- Reused-product proof: one old product used by N campaigns yields N creatives and N associations per media, but one asset per `storage_key`; the asset uniqueness constraint is not violated.
- Cross-owner collision proof: no `storage_key` is associated with different `owner_user_id`s. Any such legacy row is a manual data-integrity exception, not a shared asset.
- Every legacy prepared row with `amount_due > 0` has exactly one billing; no new ledger rows. Verify any prepared row with `amount_due = 0` before enforcing a `prepared → due>0` check.
- Legacy prepared can still initiate/pay/activate on a staging snapshot **only within its retained deadline and eligibility**; expired or ineligible rows still follow the expiry/failure path.
- Legacy active/paused/finalized rows keep status, deadlines, allocation, and release history.
- Historical ticket/QVI counts and values are unchanged; outstanding issued External tickets = 0 after cutover; no new ticket/QVI carries `external_product`.
- Orphan-worker dry-run proves every campaign creative asset URL is recognized as referenced.
- No `promotion_contract_targets` row retains `target_type='external_product'` after backfill.
- No S3 object was copied, rewritten, or deleted by backfill.

---

## 16. Removal Manifest

### 16.1 Backend

- `pricing/promotion/entity/external_product.go`
- `external_product_review_status.go`
- `external_product_review_history.go`
- `external_product_media.go` (replace with creative media entity)
- `external_product_media_limits.go` (retain limits; rename to creative media limits)
- External product tests
- `application/external_product_service.go`
- `application/external_product_media_validation.go` (retain logic; rename to campaign creative validation)
- External product media tests
- `delivery/http/external_product_handler.go` and error-contract tests
- `repository/external_product_repository.go` and infrastructure implementation/tests
- External product methods in `PromotionService`, including `IsTargetPromotedInTx`
- External product operability branches requiring `review_status='approved'`
- External product creation prerequisite in `validateQueueConfig`/`appendTargetTx`
- Capability `promotion.external_product.review`; replace with `promotion.contract.review` in `platform/capability/capability.go`, route registration, Admin navigation, and capability tests.
- Admin/seller external product routes (`routes_core.go:901-923, 1656-1672`)
- External product notification cases/payload (`notification_worker*.go`, `interaction/notification/policy/category.go`); add `promotion.campaign.` to `CommerceCritical` and remove the `external_product.review.` prefix.
- `outbox_event_registry.go` / `outbox_event_registry_test.go`: remove `external_product.review.*`; register `promotion.campaign.submitted/approved/rejected` before enabling producers.
- `dev-reset-data/main.go` table names (archive tables must not be recreated as live tables).
- `mediaupload/handler.go` attached-key checker (`SetAttachedExternalProductMediaKeyChecker`): switch to `promotion_creative_media_assets`; keep the old check until the new table is populated.
- `worker/media_orphan_reconciliation_worker.go`: add the creative asset URL to `isReferenced` before removing the `external_product_media.url` branch.
- `dependencies.go` wiring for the external product service/handler/media validator, and the new creative/asset repositories.
- All `external_product` target-type branches; replace with `external_creative` in `target_type.go`, `contract_service.go:1591-1600`, `delivery_service.go:91-96,409-413`, `placementTargetTypes`, feed/search/commerce injectors, monitoring, and mobile DTOs.

### 16.2 Database

- Add `promotion_contract_creatives`, `promotion_creative_media_assets`, `promotion_contract_creative_media`, and `promotion_contract_review_history`.
- Add review columns/constraints to `promotion_contracts`; replace the funding-equals-budget check; make `funding_expires_at` nullable; rebuild slot and single-external indexes (§12.1).
- Old `external_products`, `external_product_media`, and `external_product_review_history` are retained as a **read-only historical archive**; remove runtime reads/writes first. Do not drop them while historical ticket/QVI `target_id` evidence is within retention. A later drop requires an explicit evidence-retention decision.
- Old external product review columns/checks/indexes remain in the archive; they are not authorities for new campaigns.
- Old `external_product` target value remains only in historical `promotion_delivery_tickets` / `promotion_qualified_impressions`; no new target row carries it.
- The old storage-key index remains an archive index; the new asset-table unique key is the attach-once authority.
- Do not drop or rewrite historical QVI/ticket rows, and do not attempt to remove the old enum value from PostgreSQL.

### 16.3 Admin UI

- `ExternalProductsPage.tsx`, `externalProducts.ts`, `external-product.ts`, route `/promotions/external-products`, navigation, labels/variants.
- Add a campaign review queue/detail for `pending_review` (both kinds) with approve/reject actions and creative preview, gated by `promotion.contract.review`.
- Monitoring: add `pending_review`/`rejected`, review/creative fields, adapt stop eligibility.
- Remove `promotion.external_product.review` from `App.tsx`, `Sidebar.tsx`, and API capability comments.

### 16.4 Flutter

- External product management/detail, picker, providers, repository, error mapper, entities, DTO, media attach policy, routes, screen names, localization.
- Replace the External Product picker with the in-campaign creative form (object name, headline, description, CTA, destination, ordered media).
- Add `pending_review`/`rejected` status labels, rejection reason display, and review actions.
- Add the four CTA localized labels and the internal legacy marker; never offer `LEGACY_UNSPECIFIED`.
- Notification trigger enum `externalProductReview*`; replace with campaign review navigation keyed by `promotionContractId`.
- Search/feed promoted-card DTOs must parse `external_creative`; seller management DTOs are removed.
- Internal queue/target labels update.

### 16.5 Comments/docs/tests

- D7 comments in `contract.go`, `pause_service.go`, `target_type.go`, `000201` history note.
- API docs for external product endpoints removed; add campaign review/creative endpoints and new error codes.
- External product CRUD/review/media tests; migrate fixtures that only satisfied the old prerequisite.
- Admin/mobile external product tests; add campaign review/idempotency/lock-order/payment-intent/late-capture/media-asset tests.
- Add localization keys for campaign statuses, CTA labels, notification copy, and new errors.

---

## 17. Deployment Sequence

1. **Enum migration** — add `pending_review`, `rejected`, `external_creative` in separate transactions (PostgreSQL cannot use new enum values in the same transaction).
2. **Additive schema** — review columns, creative/asset/association/review-history tables, nullable `funding_expires_at`, target enum support. No default/status enforcement change yet.
3. **Dual-read code** — code can read legacy and new target/status shapes and the new media asset tables; no new producer yet.
4. **Promotion write freeze + delivery drain** — disable the promotion delivery gate, stop promotion create/payment/ticket/QVI writers (or take an equivalent maintenance lock), and let in-flight transactions drain. A config gate alone is not sufficient: a transaction that already passed the gate can still commit old-semantics work. No contract, ticket, QVI, or payment write may occur during backfill/cutover.
5. **Legacy backfill** — contracts, creatives, deduped media assets, associations, target type/id, review history. Do **not** backfill tickets/QVI. Invalidate outstanding issued External tickets after the drain. Verify counts and funding continuity on a staging snapshot.
6. **Atomic business switch** — deploy together:
   - create/submit (`pending_review`, no money, idempotency claim-first);
   - approve/reject/funding-at-approval with dedicated approval persistence and DB-clock deadline;
   - payment approval/creative guard with the corrected payment-initiation lock order;
   - notification outbox producers/consumers and policy category;
   - seller/Admin/Flutter flow;
   - injector/delivery `external_creative` cutover;
   - media upload checker + orphan-worker asset reference in the same release.
   Then re-enable the delivery gate.
7. **Enforce constraints** — default `pending_review`, status-aware checks, slot indexes including `pending_review`, asset uniqueness. Drop/replace `promotion_contracts_funding_equals_budget`; drop the old `external_product` single-target index and create the `external_creative` one.
8. **External Product consumer cutover** — remove old routes/UI/notifications; verify no active delivery reads `external_products`.
9. **Archive, not destructive drop** — keep `external_products`, `external_product_media`, and `external_product_review_history` read-only. Drop only after an explicit evidence-retention decision and only when no historical QVI/ticket `target_id` resolution is required.
10. **Final proof** — finance/ledger, concurrency/lock order, idempotency, media, notifications, legacy continuity, and cutover evidence.

The create/approve/payment switch is one atomic deployment gate. It must not ship with old creation still producing `prepared` or old payment still allowing pre-approval payment.

Deployment safety checks:

- Enum values are added in a separate transaction before any writer uses them.
- A promotion write freeze/drain precedes backfill; otherwise old writers can create post-backfill rows that violate the new constraints.
- Old writers must be cut over before enforcing status-aware checks/defaults.
- Legacy `prepared` rows keep their existing billing and deadline; the new unique billing and ledger idempotency must not create a second obligation.
- `pending_review` occupies the slot; `rejected` frees it. The slot indexes must be rebuilt before the new writer is exposed.
- Backfill does not rewrite historical tickets/QVI. Outstanding issued External tickets are invalidated only after writers are drained.
- The media asset model is deduped by `storage_key`; do not add a global unique index on the per-creative media rows.
- The upload checker and orphan worker must both see the new asset table before the old `external_product_media` reference is removed; run the orphan worker in dry-run on staging first.
- Approval must use `clock_timestamp()` after the contract lock, a dedicated approval write, and the atomic `min(credit,budget)` Finance operation.
- Payment initiation must use the active `pending/capture/challenge` lookup, never update an existing payment after acquiring billing, and must roll back/restart with payment-first when an active payment appears after billing. Provider calls remain outside the transaction.
- Late capture must be refund-only; it must not fail the billing or kill a replacement payment intent.
- Submission must claim idempotency before any entity write; the 30-day cleanup boundary must be documented to clients/ops.
- Notification handlers and the `promotion.campaign.` category mapping must be live before producers emit.
- Old mobile app compatibility: either enforce a minimum app version or ship a client-side alias before the backend target-type change. Old external-product endpoints must not be removed while old clients can still call them.
- If the atomic switch fails, keep the delivery gate off and roll back the application; do not partially enable the new create path with the old payment/approval path.

---

## 18. Finance and Ledger Proof Obligations

### 18.1 Invariants

- **I1:** No billing row before `approved_at`.
- **I2:** No credit-allocation ledger transaction before `approved_at`.
- **I3:** Pending/rejected rows: `credit_applied=0`, `amount_due=0`, `funding_expires_at IS NULL`.
- **I4:** Approved rows: `credit_applied + amount_due = budget`.
- **I5:** At most one funding billing per contract; exactly one when `amount_due > 0`.
- **I6:** At most one credit-allocation ledger transaction per contract; none when `credit_applied = 0`.
- **I7:** At most one direct-funding ledger transaction per contract; none when `amount_due = 0` or no verified payment funded it.
- **I8:** At most one release ledger transaction per contract; none when the release remainder is zero.
- **I9:** Allocation balance = credit applied + direct funded − QVI charges.
- **I10:** No QVI charge for a contract that never reached `active`.
- **I11:** No Delivery Ticket before `active`.
- **I12:** Rejected/pending produce zero billing, ledger, credit movement, and funded allocation; a zero-balance allocation container may exist.
- **I13:** Late capture after terminal → refund pending only.
- **I14:** Duplicate approve/payment/finalize cannot duplicate money rows.
- **I15:** Deadline derived from `approved_at`, not `created_at`; `approved_at` is a post-lock DB clock read.
- **I16:** Full-credit approval posts credit allocation and activation exactly once, with no billing.
- **I17:** Prepared creative invalidation blocks all funding; restore does not auto-activate.
- **I18:** Legacy prepared rows remain payable only within their retained billing/deadline and current eligibility; ineligible rows follow the expiry/failure path.
- **I19:** No existing payment row is updated after the billing lock; an existing payment row is locked first when reused, superseded, capture/challenge, or late-captured.
- **I20:** Idempotency claim is the first write; no entity/outbox row exists unless the claim was created.
- **I21:** Historical tickets/QVI are never rewritten; outstanding issued External tickets are invalidated at cutover.
- **I22:** One asset per `storage_key`; a new campaign may not attach an existing asset; only legacy backfill may share an asset across creatives.
- **I23:** Media upload checker and orphan worker recognize creative assets before the old media reference is removed.
- **I24:** Payment initiation and expiry use the DB clock, never `time.Now()`.
- **I25:** Approval cannot pass if the creative/target/seller precondition fails; no money or status change commits.
- **I26:** The active billing-payment set is exactly `pending,capture,challenge` (matching `idx_active_payment_per_billing`); `capture`/`challenge` blocks a replacement intent.
- **I27:** A payment discovered after billing is never locked/updated in that transaction; the transaction rolls back and restarts with payment first. Bounded restart exhaustion returns a retryable conflict with no rows and no provider call.
- **I28:** Late capture of a terminal/superseded payment is refund-only; it never changes billing status or contract status and never activates.
- **I29:** At most one settlement funds a billing; every later settlement for that billing is refund-only. The contract funding ledger key remains per contract.
- **I30:** Provider session creation is outside the DB transaction; a DB retry/restart cannot repeat a provider side effect, and a provider failure cannot commit funding.

### 18.2 Required proofs

| Test | Type | Proof |
|---|---|---|
| Submit Internal/External | DB | `pending_review`; no billing/ledger/funded allocation; idempotency record; submitted outbox; zero-balance container allowed. |
| Submit retry after response loss | HTTP/DB | Same contract ID; one creative/target/history/outbox; no duplicate. |
| Concurrent same key + same payload | HTTP/DB | One creator; loser replays; exactly one contract/creative/target set/history/outbox. |
| Concurrent same key + different payload | HTTP/DB | One creator; loser returns `409 IDEMPOTENCY_CONFLICT`; loser writes nothing. |
| Idempotency cleanup boundary | DB | After 30-day deletion a retry is a new request; slot prevents duplicate non-terminal; terminal original may allow a new campaign. |
| Approve with shortfall | DB | One billing; credit moved once; `prepared`; deadline = post-lock `approved_at + 24h`. |
| Approve full credit | DB | No billing; `active`; credit moved once; planned window starts at approval. |
| Approval preconditions fail | HTTP/DB | `409`; status remains `pending_review`; no billing/ledger/history decision. |
| Approval rollback at each write | DB | No partial contract/billing/ledger/history/outbox. |
| Concurrent approvals | DB | One side effect set; second sees non-pending. |
| Approval vs cancel/stop/credit spend/expiry | DB | One valid terminal outcome; no deadlock; no duplicate money. |
| Approval persistence | DB | Dedicated approval write sets funding/review columns; `ContractRepository.Update` is not used for approval. |
| Payment before approval | HTTP | `409`; no payment row. |
| Concurrent first initiation (no active payment) | DB | One creator; billing lock serializes; no duplicate active payment; unique index holds. |
| Initiation discovers active payment after billing | DB | Transaction rolls back without locking/updating it; bounded restart takes payment-first; no deadlock; final state reuses/supersedes correctly. |
| Payment initiation method switch vs webhook | DB | Existing payment locked before billing; no deadlock; webhook wins → no cancel; switch wins → old settled late → refund-only; new intent remains. |
| Capture/challenge active payment | HTTP/DB | `PAYMENT_INTENT_PROCESSING`/`UNDER_REVIEW`; no new payment; unique index not violated. |
| Payment-intent restart exhaustion | HTTP/DB | `PAYMENT_INTENT_CONTENTION`; no provider call; no payment/ledger/contract mutation. |
| Payment initiation clock | HTTP/DB | Deadline compared with DB clock; app-clock `time.Now()` path is gone. |
| Payment success | DB | Funding exactly once; active; ticket possible; seller/target/creative revalidated. |
| Payment failure | DB | No funding; remains prepared; no ticket. |
| Payment expiry | DB | Billing failed; credit returned; final `PAYMENT_EXPIRED`; one release. |
| Captured payment after creative invalidation | DB | No allocation; refund liability; final `FUNDING_FAILED` (not `PAYMENT_EXPIRED`); credit released. |
| Pending payment settles but not fundable | DB | Payment settlement/capture truth; canonical `FUNDING_FAILED`/`PAYMENT_EXPIRED` finalizer; refund liability; no activation. |
| Late capture of terminal/superseded payment | DB | Refund only; billing remains pending/paid/failed as before; no activation/finalization. |
| Two settlements for one billing | DB | Billing lock serializes; first fundable settles; second refund-only; one direct-funding ledger transaction. |
| DB retry after deadlock | DB | No duplicate payment row; no duplicate funding; provider call not repeated; restart safe. |
| No delivery/QVI before active | DB | Ticket/qualification reject pending/rejected/prepared/paused/finalized. |
| Creative invalid prepared | HTTP/DB | Payment denied; remains prepared; no release. |
| Restore prepared | HTTP/DB | Payment allowed before deadline; no auto-activate. |
| Creative invalid active | DB | `paused` + `TARGET_INELIGIBLE`; tickets invalidated; no finalization. |
| Restore paused | DB | Remains paused; seller must resume. |
| Restore wrong content hash | HTTP | Rejected; no status change. |
| Notification submit/approve/reject | Outbox/notification | Exactly one user-visible notification; duplicate delivery harmless; credit-funded approval not “payment required”. |
| Video processing not ready | HTTP | Retryable error; no campaign/creative/target rows. |
| Poster before remux | HTTP | Does not pass; no rows. |
| Final remux bytes | HTTP/DB | Validator inspects final bytes; retry succeeds after marker. |
| Legacy prepared continuity | DB | Same billing/deadline; can pay/activate only within deadline and eligibility; no new ledger rows. |
| Legacy implicit approval | DB | `approval_source=legacy_implicit`, approved_by NULL, system history; no fabricated admin. |
| Review history actor model | DB | Submit/withdraw attribute seller; approve/reject/invalidate/restore attribute admin; legacy/auto-pause attribute system with NULL user; no fabricated actor. |
| Review history uniqueness | DB | One `submit`; at most one `approve`/`reject` per contract. |
| No `external_products` delivery read | Static/DB | No active delivery/feed/search/commerce query reads old table after cutover. |
| Target identity consistency | Static/API/DB | All new producers/tickets/QVI/injectors/API/mobile use `external_creative`; historical QVI remains audit-only with the old value; outstanding External tickets invalidated at cutover. |
| Historical evidence immutability | DB | Ticket/QVI row counts and `target_type`/`target_id` values unchanged by backfill. |
| Media cardinality/primary | HTTP/DB | Multiple media allowed; order preserved; first ordered is primary; one asset per `storage_key`; new submit rejects an existing asset. |
| Legacy shared media | DB | Reused product with N campaigns yields N creatives and N associations per media, one asset per key, no unique violation. |
| Orphan worker asset reference | Worker/DB | Creative asset URLs are recognized as referenced; no campaign media deleted. |
| Cutover drain | DB/ops | No old-semantics ticket can qualify after switch; outstanding issued External tickets = 0; no mixed-type ticket. |
| Object name/URL | HTTP | 60-rune technical bound; http/https + host; malformed rejected; no raw URL policy invention. |
| CTA enum/model/API/UI | HTTP/DB/UI | Four approved values accepted and localized; `LEGACY_UNSPECIFIED`/unknown/free text rejected on write; Seller offers only four; Admin shows legacy marker internally; public legacy renders no CTA label; DB CHECK matches the enum. |
| Pending review no expiry | DB | No worker selects pending rows; seller cancel frees slot with no money. |
| Pending cancel/stop | DB | `finalized` with `SELLER_STOPPED`/`ADMIN_STOPPED`; slot free; no billing/credit/funding. |
| Internal queue mutation before active | HTTP/DB | `409 PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE`; no queue change. |
| Old target type on new ticket | DB | New ticket/QVI creation rejects `external_product`; only historical evidence carries it. |

---

## 19. Acceptance Gates

### 19.1 Positive proof

- Internal and External both submit as `pending_review` with no billing, ledger, credit movement, or funded allocation.
- External submits in one flow with creative/assets/media, no External Product record.
- Admin sees the complete campaign (creative, media, targets, funding estimate) and approves.
- Approval creates exactly one funding snapshot and one billing only when due > 0; the deadline is derived from a post-lock DB clock read.
- Full-credit approval activates atomically without billing.
- Payment success activates; delivery/QVI works only after activation and operational eligibility.
- Payment initiation checks approval/creative and uses the corrected payment → billing → contract order when a payment row is reused/superseded.
- Internal refill/replace works after activation; it is rejected before activation.
- External promoted cards render from campaign creative/assets in Feed and Commerce.
- Creative invalidation auto-pauses active campaigns; prepared invalidation blocks payment; a captured payment after invalidation becomes a refund with `FUNDING_FAILED`.
- Notifications for submit/approve/reject arrive exactly once; full-credit approval does not say “payment required”.
- Legacy prepared campaigns remain payable only within their retained deadline and eligibility.
- All four approved CTA values submit and render their localized labels.
- Concurrent submissions with the same key produce one contract, one creative/target set, one submit history row, and one submitted outbox event.
- Legacy shared media backfills successfully: N campaigns reusing one product produce N creatives and one asset per storage key.
- Historical tickets/QVI are unchanged; outstanding issued External tickets are invalidated at cutover.
- The media orphan worker recognizes creative assets and does not reclaim them.
- Pending cancel/stop finalizes with no billing/credit/funding and frees the slot.
- Review history enforces one submit and at most one approve/reject per contract.
- Two concurrent first initiations produce exactly one active payment; the billing lock serializes and the unique index holds.
- An initiation that discovers an active payment after acquiring billing rolls back and restarts with payment-first; no deadlock and no duplicate.
- A method switch racing with a webhook either lets the webhook fund without cancellation or lets the switch create the replacement; a late settlement of the superseded payment is refund-only and the replacement remains payable.
- A `capture`/`challenge` active payment blocks a replacement intent with a clear processing/under-review response.
- Payment-intent restart exhaustion returns a retryable conflict with no provider call and no state change.
- A late capture of a terminal/superseded payment records a refund liability only; it does not fail the billing or contract.
- DB retry/restart does not repeat a provider session or create a duplicate funding entry.

### 19.2 Negative proof

- No billing/ledger/credit movement/funded allocation for pending/rejected; a zero-balance allocation container is not a funding fact.
- No payment before approval; no payment while creative invalid.
- No existing payment row is updated or locked after the billing lock.
- No payment row is created while a `capture`/`challenge` payment is active.
- No late capture changes billing status or contract status, and no late capture activates/funds.
- No two settlements fund the same billing; later settlements are refund-only.
- Rejection never charges.
- Payment failure never activates/funds.
- No Delivery Ticket/QVI/charge before active.
- No ticket issuance with zero funded allocation; qualification fails closed if allocation is consumed between issuance and qualification.
- No duplicate money on approve/payment/finalize.
- No deadline before approval and no deadline derived from `created_at`.
- No pre-activation queue mutation.
- No External Product prerequisite in API, picker, operability, or DB.
- No Internal/External divergence.
- No late capture becomes allocation/credit.
- No auto-reactivation after creative invalidity.
- No active delivery consumer reads `external_products` after cutover.
- No `external_product` target produced by new code; no new ticket/QVI carries it.
- No historical ticket/QVI row is rewritten by backfill.
- `LEGACY_UNSPECIFIED` is rejected from new campaigns and never displayed as a public CTA; unknown/free-text CTA values are rejected.
- No approval commits when a seller/target/creative precondition fails.
- No global unique index on per-creative media rows; uniqueness lives on the shared asset.
- No old promotion writer runs during backfill/cutover.
- No creative media is reclaimed by the orphan worker after the switch.
- No provider call occurs inside the DB transaction or is repeated by a DB retry/restart.

---

## 20. Owner Decisions — Final Register

No unresolved business decisions remain. §1 is the authoritative register of all Owner decisions. CTA is recorded here in final form.

### D-A. CTA enum — RESOLVED

Owner-approved selectable values:

| Machine value | EN label | ID label |
|---|---|---|
| `LEARN_MORE` | Learn more | Selengkapnya |
| `VISIT_WEBSITE` | Visit website | Kunjungi Situs |
| `SHOP_NOW` | Shop now | Beli Sekarang |
| `REGISTER` | Register | Daftar |

Internal backfill marker:

| Machine value | Status | Rule |
|---|---|---|
| `LEGACY_UNSPECIFIED` | Internal-only, migration-only | Never selectable by Seller, never accepted from a client, never displayed as a public CTA, never used for a new campaign. |

Consistency mapping:

- **Backend model/API validation:** one enum authority; the four selectable values are accepted; `LEGACY_UNSPECIFIED` and unknown/free-text values are rejected on write.
- **Database:** CHECK constraint allows the four values plus `LEGACY_UNSPECIFIED`; the marker is written only by migration.
- **Flutter Seller:** renders the four localized labels only; no `LEGACY_UNSPECIFIED` option.
- **Admin:** shows localized labels for the four values; legacy rows show an internal “Legacy — no public CTA” marker, never a fake public CTA.
- **Public delivery:** renders only the four approved labels; legacy rows render no CTA label.
- **Analytics:** all four map to the same action (open destination); `cta_type` is creative metadata; V1 has no per-CTA breakdown.
- **Unknown historical values:** fail closed on write; no public CTA label on read; operational warning; never silently mapped to `LEARN_MORE`.

### D-B. Payment method switch and late capture — NO NEW OWNER DECISION

The existing product behavior is preserved: a Seller may initiate a different payment method while an earlier pending billing payment exists; the earlier intent is superseded (`cancel`) and exactly one replacement `pending` intent is created. This is established behavior, not a new policy.

The existing late-capture rule determines the reconciliation: a payment that settles after its local intent is terminal is a refund liability only. It never funds, never changes billing/contract status, and never resurrects a canceled intent. The replacement/new payment remains the only funding path. The superseded settlement is therefore returned to the Seller, not applied; the Seller may complete the replacement before the approval deadline. No additional Owner decision is required for V1.

If the Owner later wants a different policy — for example, “first settlement wins” and funds the campaign even after a method switch — that is a **new business policy** and must be requested separately. It is not required for the lock-order or race resolution in this specification.

---

## 21. Unresolved Technical Findings

These do not reopen the business design; they require proof or a technical decision before implementation.

1. **Lambda marker producer is outside this repository.** The backend validator requires `hishumi-processed=faststart` and then reads final bytes (`external_product_media_validation.go:452-468`), but the Lambda code/config that writes the marker is not in this repo. Needed: staging/Lambda evidence that the marker is written by the same PutObject as the remux, plus poster-before-remux and final-byte tests.
2. **Media uniqueness is not a single-column problem.** `000205` creates a non-unique index; attach-once is app-level and product-scoped. One old External Product can be reused by multiple campaigns (§3.4), so a global unique index on per-creative `storage_key` would reject a correct backfill. The design uses one immutable asset per `storage_key` plus per-creative associations (§12.3). Needed: staging proof of reused products, asset dedupe counts, and no global unique index on the association table.
3. **Legacy data volume/content unknown.** Backfill and payment continuity must be dry-run on a staging snapshot, including reused External Products, duplicate/soft-deleted storage keys, expired prepared rows, and rows with `amount_due = 0`.
4. **Old mobile app compatibility for `external_creative`.** Backend/mobile must deploy the wire target change together. Older app builds may not render external promoted cards. Needed: minimum app version or a client-only legacy alias; no backend dual emission.
5. **Old `external_product` enum value remains in PostgreSQL.** PostgreSQL enum value removal is non-trivial. New code must never emit it; active delivery/qualification must not accept it for a new ticket; it remains only in historical ticket/QVI evidence. A static query/consumer proof is required.
6. **Clock precision and payment initiation.** `dependencies.go:4861` compares with `time.Now()` (verified defect). `GetDBTime` uses `SELECT NOW()` (`contract_repository_impl.go:26-31`), which is transaction-start time and can predate a lock wait. Approval must use a post-lock `clock_timestamp()`/statement time; payment initiation and expiry must use the DB clock.
7. **New notification events need registry wiring.** The outbox registry guard fails events without handlers; `promotion.campaign.*` must be registered and the policy category updated before producers emit.
8. **No per-CTA analytics dimension today.** V1 treats CTA as display metadata; click analytics remain contract/target based. If per-CTA reporting is required, add a reporting dimension, not a second click authority.
9. **Object-name limit is a technical reuse.** No separate object-name field/limit exists. The 60-rune bound is reused from the existing title validator; if Owner wants a distinct limit, it must be stated.
10. **Media count is currently unbounded.** No per-creative cap exists in entity/API/DB. V1 preserves that; if an operational cap is required, it must be explicitly approved.
11. **Approval persistence gap.** `Create` writes a non-null `funding_expires_at` and `Update` omits `funding_expires_at`, `credit_applied_rupiah`, `amount_due_rupiah`, and every review column (§3.2). Approval requires a dedicated write; reusing `Update` would silently fail to persist the approval snapshot.
12. **Payment-initiation method-switch deadlock and discovered-payment race.** The current handler locks billing, reads the contract without a lock, can update an existing pending payment on a method switch (`dependencies.go:4806-4885`), and only looks for `pending` (`payment_repository.go:268-297`) while the unique index also treats `capture`/`challenge` as active. The settlement path locks payment then billing. The spec requires the two-shape protocol: lock an active payment first when known; otherwise lock billing, re-read active, and roll back/restart with payment first if one appears; never update an existing payment after billing. This must be proven with concurrent-first-initiation, discovered-after-billing, method-switch-vs-webhook, and capture/challenge tests.
13. **Idempotency claim ordering and cleanup.** `GetOrCreate` is read-then-insert (`idempotency_repository.go:110-171`). The claim must be the first write; a conflict must be typed; the 30-day cleanup boundary must be documented and tested. Do not create any entity before the claim.
14. **Historical ticket/QVI and cutover drain.** Historical rows must not be rewritten. A config gate alone cannot stop a transaction that already passed the gate; the cutover needs a write freeze/drain before invalidating outstanding issued External tickets. Staging proof must show no mixed-type ticket can qualify after the switch.
15. **Media checker/orphan-worker cutover.** The upload attached-key checker (`dependencies.go:2635-2645`) and orphan worker (`media_orphan_reconciliation_worker.go:309-345`) currently read `external_product_media`. Both must see the new asset table before the old reference is removed; run the orphan worker in dry-run on staging to prove no campaign media is reclaimed.
16. **Old external product archive vs drop.** Historical QVI/ticket `target_id` values reference old product IDs. The safe design retains `external_products`/`external_product_media`/`external_product_review_history` as a read-only archive until an evidence-retention decision. Dropping them in the first release would leave dangling historical target IDs; if the Owner wants them gone, choose a documented retention/snapshot policy first.
17. **Pre-approval cancellation/stop.** `TerminalReason.IsValidForStatus` currently covers only prepared/active/paused (`contract.go:231-244`); `Status.IsNonFinalized`/`IsFinalized` do not know `pending_review`/`rejected`. The implementation must extend these helpers and prove that pending cancel/stop uses the zero-allocation finalization path with no billing/credit movement.
18. **Schema migration of existing checks/indexes.** `promotion_contracts_funding_equals_budget` and `funding_expires_at NOT NULL` (`000183`) block pending/rejected rows; the planned-window and slot indexes (`000201`) must be rebuilt. Staging must verify legacy prepared rows with `amount_due = 0` before a `prepared → due>0` check is enforced.
19. **No payment-provider assumption.** Midtrans is not configured and must not be assumed available. The design uses only the existing billing/payment boundary; if no gateway is configured in an environment, payment initiation must fail closed and delivery must remain blocked. Payment-success/expiry proofs require the staging provider or a test double, not a new provider.
20. **Ticket issuance does not currently check allocation balance.** `IssueTicket` checks status/window/gate/operability but not the allocation account (`delivery_service.go:386-469`). The spec requires a positive allocation at issuance; add the read-only check and prove that qualification still fails closed if the allocation is consumed between issuance and qualification.
21. **Internal queue guard and External operability branch.** `AddTarget`/`RemoveTarget` currently reject only finalized contracts (`contract_service.go:1734,1773`); they must require `active`/`paused`. `OperabilityChecker`'s external branch currently requires `external_products.review_status='approved'` plus media (`operability_checker.go:342-407`); it must be replaced with creative `status='active'` plus at least one active association. These are implementation changes, not design changes.
22. **Late capture currently mutates billing status.** `BillingService.HandlePromotionLateCapture` marks a pending billing failed before recording the refund (`billing_service.go:255-293`). That lets a superseded/old payment kill the replacement intent. The spec requires refund-only late capture: no billing/contract status mutation. Both webhook and discovery billing paths must route through the same refund-only authority.
23. **Active-billing-payment lookup mismatch.** `FindPendingBillingPayment` excludes `capture`/`challenge`, but `idx_active_payment_per_billing` includes them. A capture/challenge row would make `CreatePayment` fail with a unique violation. Add `FindActiveBillingPayment` matching the index exactly; `capture`/`challenge` must return a processing/under-review conflict, not create a replacement.
24. **Provider boundary and restart safety.** `InitiateBillingPayment` commits the payment intent before creating the Snap session (`dependencies.go:4806-4953`), which is correct. The new bounded restart must remain entirely before that provider call. DB retries must not repeat a provider session; provider failure must leave the pending intent reusable, and `isSnapExistingTransactionPossible` / `waitForPersistedPayment` must recover an ambiguous session without creating a second payment row.

---

## 22. Protected Work and File Changes

### 22.1 Protected Order/refund/KYC work recorded before inspection

The following pre-existing changes were present at audit start and were **not modified, formatted, staged, deleted, restored, reset, stashed, or reverted by this task**:

Modified:

- `apps/admin/src/lib/api/resolutionCases.test.ts`
- `apps/admin/src/lib/api/resolutionCases.ts`
- `apps/admin/src/pages/ResolutionCaseWorkspacePage.test.tsx`
- `apps/mobile/lib/core/api/kyc_required_presenter.dart`
- `apps/mobile/lib/domains/commerce/catalog/auction/data/remote/auction_remote_datasource.dart`
- `apps/mobile/lib/domains/commerce/catalog/auction/data/repositories/auction_repository_impl.dart`
- `apps/mobile/lib/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart`
- `apps/mobile/lib/domains/commerce/catalog/auction/presentation/checkout_intent.dart`
- `apps/mobile/lib/domains/commerce/catalog/auction/presentation/screens/auction_detail_screen.dart`
- `apps/mobile/lib/domains/commerce/catalog/for_sale/presentation/checkout_intent.dart`
- `apps/mobile/lib/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart`
- `apps/mobile/lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart`
- `apps/mobile/lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_logic.dart`
- `apps/mobile/lib/domains/commerce/transaction/order/data/order_repository_impl.dart`
- `apps/mobile/lib/domains/commerce/transaction/order/data/remote/order_api_datasource_impl.dart`
- `apps/mobile/lib/domains/commerce/transaction/order/data/remote/order_remote_datasource.dart`
- `apps/mobile/lib/domains/commerce/transaction/order/domain/entities/order_params.dart`
- `apps/mobile/lib/domains/commerce/transaction/order/domain/repositories/order_repository.dart`
- `apps/mobile/lib/generated/app_localizations.dart`
- `apps/mobile/lib/generated/app_localizations_en.dart`
- `apps/mobile/lib/generated/app_localizations_id.dart`
- `apps/mobile/lib/l10n/app_en.arb`
- `apps/mobile/lib/l10n/app_id.arb`
- `apps/mobile/test/core/api/kyc_required_presenter_authority_test.dart`
- `apps/mobile/test/domains/commerce/catalog/auction/presentation/screens/auction_detail_restriction_dispatch_test.dart`
- `apps/mobile/test/domains/commerce/catalog/auction/presentation/screens/seller_auctions_screen_test.dart`
- `apps/mobile/test/domains/commerce/catalog/for_sale/for_sale_detail_screen_runtime_test.dart`
- `apps/mobile/test/domains/commerce/transaction/order/order_contract_p1_test.dart`
- `apps/mobile/test/domains/commerce/transaction/order/presentation/screens/order_detail/order_detail_confirm_flow_test.dart`
- `apps/mobile/test/domains/commerce/transaction/order/presentation/screens/order_list_screen_test.dart`
- `backend/cmd/core_server/routes_core.go`
- `backend/internal/commerce/auction/application/auction_kyc_gate_test.go`
- `backend/internal/commerce/auction/application/auction_service.go`
- `backend/internal/commerce/auction/delivery/http/auction_handler.go`
- `backend/internal/commerce/order/application/order_creation_service.go`
- `backend/internal/commerce/order/application/order_creation_service_test.go`
- `backend/internal/commerce/order/application/order_kyc_gate.go`
- `backend/internal/commerce/order/application/order_service.go`
- `backend/internal/commerce/order/delivery/http/order_handler.go`
- `backend/internal/commerce/order/resolution/infrastructure/repository/resolution_case_repository_impl.go`
- `backend/internal/serverboot/dependencies.go`

Untracked:

- `apps/admin/src/pages/ResolutionCasesPage.null-cases.test.tsx`
- `apps/mobile/test/domains/commerce/transaction/kyc_preflight_contract_test.dart`
- `backend/internal/commerce/order/application/order_preflight_integration_test.go`
- `backend/internal/commerce/order/application/order_preflight_service.go`
- `backend/internal/commerce/order/application/order_preflight_service_test.go`
- `backend/internal/commerce/order/resolution/infrastructure/repository/resolution_case_repository_empty_list_integration_test.go`

### 22.1.1 Concurrent protected work observed during this task

The parallel Order/KYC agent added/changed these files after the start snapshot. They were not read for audit, modified, formatted, staged, or reverted by this task:

- `backend/cmd/core_server/kyc_preflight_route_contract_test.go`
- `apps/mobile/lib/core/api/api_error_codes.dart`
- `docs/audit/KYC-PRE-TRANSACTION-GATING-REPORT.md`
- `docs/audit/KYC-BUY-CTA-SOURCE-VERIFICATION.md`

### 22.2 Exact files changed by this task

- Updated: `docs/owner/promotion-unified-review-payment-v1.md` (this file is untracked in the current working tree).
- Source addendum unchanged: `docs/owner/promotion-unified-review-payment-v1-revised.md`.
- Created: none.
- Deleted: none.

Initial git status for this independent validation pass showed the protected Order/KYC modifications and untracked files listed in §22.1/§22.1.1, plus the two untracked Promotion documents. This pass read shared Promotion/payment/finance files for evidence and did not modify, format, stage, commit, push, stash, reset, revert, or clean any source, migration, test, fixture, configuration, localization, or generated file. No database or runtime state was mutated. The only write was this specification.

---

## 23. Final Verdict

**`READY FOR OWNER APPROVAL`**

All Owner business decisions remain as stated in §1, including the final CTA enum. This pass resolved the remaining payment-concurrency design:

1. **Payment-intent lock order:** an active payment is locked before billing when known; when none is known, billing is locked first, the active set is re-read, and a discovered payment causes rollback/restart with payment first. No transaction locks or updates an existing payment after billing.
2. **Active-payment authority:** the lookup matches `idx_active_payment_per_billing` exactly (`pending/capture/challenge`); `capture`/`challenge` blocks replacement, and `pending` is the only continuable state.
3. **Late capture:** a settlement of a terminal/superseded payment is refund-only. It never changes billing or contract status, never activates, and never kills a replacement intent.
4. **Retry safety:** bounded restart/`db.WithTx` retries occur before any provider call; the payment intent is committed before Snap creation; provider failure/ambiguity cannot create a second payment row or duplicate funding.

The prior corrections for historical ticket/QVI, legacy shared media, and submission idempotency remain integrated. No additional Owner business decision is required: method switching preserves the existing supersede behavior, and the established “late capture is refund-only” rule determines the reconciliation. The items in §21 are technical acceptance gates, external-infrastructure proofs, or migration/rollout obligations; they do not reopen the business design. Implementation remains prohibited until explicit Owner approval.

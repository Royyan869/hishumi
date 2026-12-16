# HISHUMI --- PROMOTION UNIFIED REVIEW-BEFORE-PAYMENT V1

**Status:** PROPOSED --- waiting for Owner approval. No implementation
has been performed. **Scope:** Internal Promotion + External Promotion.
**Supersedes:** `external-promotion-v1-final.md` (rev.4) wherever it
conflicts, specifically decision **D7**. **Reference note:**
`external-promotion-v1-final.md` is not present in the current
filesystem. The current code and migrations are treated as the factual
implementation state. This document does not rely on the missing
reference for any current-state claim.

------------------------------------------------------------------------

## 0. Executive Summary

The current implementation has **no campaign review step at all**. A
seller creates a promotion contract and the same transaction
immediately:

1.  snapshots CPM,
2.  moves available Kredit Promosi into the contract allocation,
3.  creates a payment obligation (billing) for any shortfall, and
4.  either activates the campaign immediately (when credit covers the
    whole budget) or leaves it `prepared` and payable.

Admin can review an **External Product**, but Admin cannot review the
**campaign**. External Promotion creation requires an already-approved
External Product. That is exactly the user experience the Owner has
rejected.

The new canonical model is:

``` text
CREATE + SUBMIT CAMPAIGN (one user action)
        ↓
PENDING ADMIN REVIEW          (no money, no billing, no funded allocation)
        ↓
  ┌─────┴─────┐
REJECTED    APPROVED
  ↓            ↓
END       FUNDING SNAPSHOT + PAYMENT OBLIGATION
               ↓
          PAYMENT SUCCESS
               ↓
          DELIVERY ELIGIBILITY
               ↓
          DELIVERY / QVI / CHARGE
```

External Product is no longer a separate review authority or a
prerequisite. For External Promotion, the campaign itself owns its
promoted object and creative. The External Product **review domain is
removed end-to-end**; its media storage/validation capability is
retained under campaign-owned creative data.

------------------------------------------------------------------------

## 1. Owner-Approved Business Truth

### 1.1 Unified payment policy

Internal and External Promotion use exactly one payment sequence:

1.  User fills in and submits the campaign without paying.
2.  Admin reviews the submitted campaign.
3.  Rejected campaigns do not require payment.
4.  Approved campaigns become eligible for payment.
5.  Users must complete the required payment before delivery.
6.  Payment success alone is not delivery permission; all operational
    eligibility conditions must also hold.
7.  No delivery, qualified view, impression charge, or campaign spending
    occurs before approval, payment, and operational eligibility.
8.  Internal and External share the same review-before-payment principle
    and the same lifecycle authority.
9.  Shared CPM, budget, targeting, placement, measurement, billing,
    ledger, refund, pause/resume, and delivery rules remain shared
    unless this document identifies a concrete required change.
10. The user experience must not require a separate External Product
    registration/approval workflow.

### 1.2 Internal Promotion constraints preserved

-   Promotes existing For Sale / Auction products.
-   Product eligibility remains governed by For Sale / Auction
    authority.
-   Queue maximum remains 10.
-   Refill/replace remains available **after activation**, with the same
    queue authority.
-   Campaign review happens before payment.
-   Campaign approval and product eligibility remain distinct. Approval
    never bypasses product eligibility.

### 1.3 External Promotion constraints preserved

-   Promotes one external business, brand, service, event, or product.
-   One promoted object/creative per campaign.
-   One CTA and one destination.
-   One budget.
-   One schedule.
-   One performance report.
-   No product queue.
-   No 10-product limit.
-   No refill/replace.
-   A different creative after approval requires a new campaign.
-   The user supplies the promoted object and creative directly inside
    campaign creation.
-   No separate External Product menu, registration, picker, or approval
    wait.

### 1.4 Technical decisions preserved

-   Shared `promotion_contracts` domain.
-   Shared funding, CPM, billing, ledger, QVI, and refund mechanisms.
-   One `platform_configs.promotion_cpm` for both kinds.
-   CPM snapshot at contract creation.
-   No maximum campaign duration.
-   Feed + Commerce placements for V1.
-   Web remains excluded.
-   Pause/Resume applies to both kinds.
-   Paused time does not consume purchased duration.
-   External promoted object becoming ineligible during delivery causes
    auto-pause, not auto-finalization or auto-reactivation.
-   QVI remains the canonical measurement standard.
-   Existing media validation limits, server-side validation,
    Conditional PUT, and final-video validation remain unchanged.
-   Existing accepted Promotion features are not redesigned merely
    because of this revision.

------------------------------------------------------------------------

## 2. Canonical Concepts That Must Not Be Conflated

  --------------------------------------------------------------------------
  Concept           Authority         What it answers      What it does NOT
                                                           do
  ----------------- ----------------- -------------------- -----------------
  Internal object   For Sale /        Is this listing      Does not approve
  eligibility       Auction           still active,        the campaign.
                    operability       public, in stock,    
                    authority         owned by the seller, 
                                      promotable?          

  External creative Campaign creative Is the object        Does not create a
  validity          record + media    information          separate approval
                    validator +       complete, is the     cycle.
                    post-approval     destination valid,   
                    creative          is media present and 
                    invalidation      valid, is the        
                                      creative not         
                                      revoked?             

  Campaign review   Admin review      Is this campaign     Does not fund,
  approval          decision on the   content/compliance   activate, or
                    contract          acceptable?          override object
                                                           eligibility.

  Payment           Billing + finance Has the required     Does not itself
  completion        ledger            direct payment       authorize
                                      settled?             delivery.

  Delivery          Contract          May this campaign    Does not replace
  eligibility       lifecycle +       issue a Delivery     review, payment,
                    planned window +  Ticket and bill a    or object
                    allocation +      QVI now?             eligibility.
                    operability +                          
                    platform gate                          
  --------------------------------------------------------------------------

A campaign can be **approved but not payable** (if approval fails
funding preconditions) or **approved and payable but not deliverable**
(unpaid, ineligible object, exhausted allocation, paused, outside
window).

------------------------------------------------------------------------

## 3. Current Implementation Facts (Filesystem Audit)

### 3.1 Campaign creation and lifecycle

**Current contract creation endpoint and service**

-   `POST /api/v1/promotions/contracts` →
    `backend/internal/pricing/promotion/contract/delivery/http/contract_handler.go`
    (`CreateContract`, line 257).
-   `PromotionContractService.Create` →
    `backend/internal/pricing/promotion/contract/application/contract_service.go`
    (line 351).

**Current statuses**

`promotion_contract_status_enum`:
`prepared | active | paused | finalizing | finalized`\
(`backend/internal/pricing/promotion/contract/entity/contract.go`, lines
38--61; migrations `000065`, `000183`, `000200`).

Current meaning:

  -----------------------------------------------------------------------
  Status                  Current meaning         Financial consequence
                                                  today
  ----------------------- ----------------------- -----------------------
  `prepared`              Created, not yet        Credit already moved to
                          delivering; 24-hour     allocation; billing
                          funding window open.    already exists if
                                                  shortfall \> 0.

  `active`                Delivering / ready to   Fully allocated; can
                          deliver.                issue Delivery Tickets
                                                  and bill QVIs.

  `paused`                Seller/system suspended Allocation retained; no
                          delivery.               tickets/billing while
                                                  paused.

  `finalizing`            Transient finalization  None beyond the
                          state; currently never  finalization
                          assigned by a producer. transaction.

  `finalized`             Terminal. Slot freed;   Release split
                          remaining allocation    credit/refund.
                          released once.          
  -----------------------------------------------------------------------

There is **no `pending_review`, `approved`, `rejected`, or
`changes_requested` contract state**.

**Where creation becomes a funding obligation**

Inside the same `Create` transaction:

-   CPM snapshot is read and persisted (lines 436--444).
-   Holder allocation account is created (lines 460--466).
-   Kredit Promosi is read and applied:
    `credit_applied = min(balance, budget)` (lines 471--484).
-   Contract row is inserted with immutable funding snapshot (lines
    499--521).
-   Credit is moved by `RecordPromotionCreditAllocation` (lines
    523--529).
-   A single billing obligation is created when `amount_due > 0` (lines
    552--568).
-   When `amount_due == 0`, the contract is created directly as `active`
    and the delivery window starts immediately (lines 490--497).

**Does creation reserve or allocate funds today?**\
Yes. Kredit Promosi is debited into `PROMOTION_ALLOCATION` at creation,
before any admin review. A billing obligation also starts at creation.

**Does any payment/funding obligation start before admin review?**\
Yes. Both the credit allocation and the billing obligation start at
creation. The 24-hour funding window (`promotionFundingWindow`, line
187) also starts at creation.

**How Admin currently approves/rejects/stops campaigns**

-   Admin can review **External Products**, not campaigns:
    `GET/POST /api/v1/admin/external-products/*`
    (`backend/cmd/core_server/routes_core.go`, lines 901--923).
-   Admin can only **read** promotion contracts and **stop** them:
    `GET /admin/promotions/contracts`,
    `GET /admin/promotions/contracts/:id`,
    `POST /admin/promotions/contracts/:id/stop` (lines 930--947).
-   There is no Admin approve/reject endpoint for a contract.

**How sellers see campaign status today**

-   Seller list/detail: `GET /api/v1/promotions/contracts`,
    `GET /api/v1/promotions/contracts/:id`.
-   Flutter list:
    `apps/mobile/lib/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_list_screen.dart`.
-   Lifecycle labels: `.../utils/promotion_lifecycle_labels.dart`.
-   `prepared` is already labeled "Awaiting Payment" (`app_en.arb`:
    `promotionStatusPrepared`).

**Do Internal and External share lifecycle authority today?**\
Yes. One `PromotionContractService`, one status enum, one funding model,
one finalization model. The only differences are target kind/count and
target operability. The new design must keep this single authority.

### 3.2 Funding, payment, finance, and ledger

**Canonical payment authority**

-   Billing obligation:
    `backend/internal/finance/billing/application/billing_service.go`.
-   Billing entity:
    `backend/internal/finance/billing/entity/billing_transaction.go`.
-   Payment initiation: `CorePaymentHandler.InitiateBillingPayment` and
    `CreateBillingPayment`
    (`backend/internal/serverboot/dependencies.go`, lines 4783 and
    4959).
-   Payment route: `POST /api/v1/payments/billing` (`routes_core.go`,
    line 252).
-   Promotion funding finalizer:
    `PromotionContractService.FinalizePromotionContractFunding`
    (`contract_service.go`, line 715), wired in `dependencies.go` around
    line 3089.
-   Current payment initiation compares `funding_expires_at` with the
    application clock (`time.Now()`, `dependencies.go` line 4861), not
    the DB clock. The new approval/payment guard must use the canonical
    DB clock.

**Credit vs direct payment**

Both are used:

-   Kredit Promosi (`PROMOTION_CREDIT`) is applied first at creation.
-   Direct Midtrans payment covers the remaining `amount_due_rupiah`
    through one billing obligation.

**What funding actually is**

It is a combination:

-   a ledger allocation from prepaid Kredit Promosi, and
-   a direct payment obligation for the shortfall,
-   with a 24-hour deadline and a ledger funding entry on payment
    success.

**Current flow**

``` text
Create
  → contract row (prepared or active)
  → allocation account created
  → PROMOTION_CREDIT moved into PROMOTION_ALLOCATION (credit_applied)
  → billing row created (amount_due), status pending
  → 24h funding_expires_at starts
  → (if amount_due == 0) active immediately, planned window starts

Payment initiation
  → billing must be pending
  → contract funding_expires_at must still be in the future
  → Midtrans Snap session created

Payment success
  → payment settled
  → BillingService.MarkPaidWithPayment
  → FinalizePromotionContractFunding
  → revalidate seller + target operability + deadline
  → RecordPromotionContractFunding (BANK_SETTLEMENT → PROMOTION_ALLOCATION)
  → activatePrepared: status active, planned_start/finish set

Payment failure / no payment
  → billing remains pending
  → promotion finalization worker at funding_expires_at
  → finalize prepared with PAYMENT_EXPIRED
  → release credit-origin allocation back to PROMOTION_CREDIT
  → billing marked failed
  → late gateway capture becomes PROMOTION_REFUND_PENDING
```

**Ledger writers/accounts touched by campaign creation and funding**

  ----------------------------------------------------------------------------------------------------------
  Operation               Ledger key                                            Accounts
  ----------------------- ----------------------------------------------------- ----------------------------
  Credit application      `promotion_credit_allocation_<contract_id>`           `PROMOTION_CREDIT` →
                                                                                `PROMOTION_ALLOCATION`

  Direct funding          `promotion_contract_funding_<contract_id>`            `BANK_SETTLEMENT` →
                                                                                `PROMOTION_ALLOCATION`

  Allocation release      `promotion_allocation_release_<contract_id>`          `PROMOTION_ALLOCATION` →
                                                                                `PROMOTION_CREDIT` +
                                                                                `PROMOTION_REFUND_PENDING`

  QVI charge              `promotion_qi_<qualified_impression_id>`              `PROMOTION_ALLOCATION` →
                                                                                `PLATFORM_REVENUE`

  Late capture refund     `promotion_late_capture_refund_<payment_id>`          `BANK_SETTLEMENT` →
                                                                                `PROMOTION_REFUND_PENDING`

  Refund settlement       `promotion_refund_settlement_<refund_reference_id>`   `PROMOTION_REFUND_PENDING` →
                                                                                settlement
  ----------------------------------------------------------------------------------------------------------

**Current idempotency / transaction boundaries**

-   One billing per contract: unique partial index on
    `billing_transactions(target_id)` for `promotion_contract_funding`
    (`000183`, lines 49--52).
-   One credit allocation per contract: ledger idempotency key.
-   One direct funding entry per contract: ledger idempotency key.
-   One release per contract: ledger idempotency key.
-   Payment initiation locks the billing row; duplicate pending payment
    is reused for the same method.
-   Contract creation is **not** idempotent by request key. The
    seller-slot partial unique index is the only duplicate guard. The
    old `promotion_creation_idempotency` table was purged in `000081`.

**Refund behavior today**

-   Stop/rejection path (current): prepared/active finalization releases
    unused allocation; credit-origin remainder returns to
    `PROMOTION_CREDIT`; direct-origin remainder goes to
    `PROMOTION_REFUND_PENDING`.
-   Payment expiry: same release, terminal reason `PAYMENT_EXPIRED`.
-   Payment failure: no refund because no funding was recorded; billing
    remains until expiry.
-   Late capture after terminal: refund liability only, never
    allocation/credit.

**Can the current finance model safely wait for approval before
payment?**\
Yes, structurally. The ledger and billing mechanisms already separate
obligation, payment, allocation, and release. The change is **when the
snapshot/obligation is created**, not a new payment rail.

**Does the 24-hour obligation conflict with review-before-payment?**\
Yes. It currently starts at creation. It must start at **approval**. A
timer that starts before approval silently creates a payable, expiring
obligation during review, which violates the new policy.

### 3.3 Admin review authority today

-   External Product review routes: `routes_core.go`, lines 901--923.
-   External Product review service:
    `backend/internal/pricing/promotion/application/external_product_service.go`.
-   Admin contract monitoring: read-only projections
    (`promotion/monitoring/...`).
-   Admin contract stop: `POST /admin/promotions/contracts/:id/stop`,
    capability `promotion.contract.stop`.
-   There is no campaign review capability. Existing review capability
    is `promotion.external_product.review`.
-   Admin contract detail shows contract/funding/QVI/target
    IDs/geography, but **not** the external creative or internal product
    display facts.
-   The External Product review screen shows the creative, but **not**
    campaign budget, duration, targeting, schedule, or payment state.

**Conclusion:** Admin cannot currently review a complete campaign on one
authority. A minimal canonical extension is required.

**Rejection reasons today**\
External Product rejection reasons are persisted
(`external_products.rejection_reason`, review history). Campaigns have
no rejection reason field and no campaign rejection action.

**Can an approved campaign be edited today?**\
Budget, CPM, duration, credit, amount due, funding deadline, kind, and
allocation account are immutable (`contract_repository_impl.go`, Update
comment lines 208--222). There is no campaign update endpoint. Internal
target add/remove is allowed for any non-finalized contract, including
`prepared` (`AddTarget` / `RemoveTarget`, `contract_service.go`, lines
1718--1797). This means a prepared campaign's reviewed queue can
currently change before payment, which is incompatible with campaign
review integrity.

### 3.4 External Product and media authority

**Table family**

-   `external_products` (`000001`, lines 797--815).
-   `external_product_media` (lines 773--784).
-   `external_product_review_history` (lines 786--795).
-   `000202` enforces one external target per contract.
-   `000205` adds the media storage-key index.

**Actual consumers found**

  ---------------------------------------------------------------------------------------------------------------------------
  Consumer                File                                                      Dependency
  ----------------------- --------------------------------------------------------- -----------------------------------------
  External contract       `contract_service.go` `validateQueueConfig` /             Requires approved External Product +
  target validation       `appendTargetTx`                                          media via operability.

  External product        `pricing/promotion/application/operability_checker.go`,   Requires `review_status = approved` and
  operability             lines 342--407                                            media.

  Seller CRUD/review      `external_product_service.go`,                            Full separate lifecycle.
                          `external_product_handler.go`                             

  Admin review            `routes_core.go`, `ExternalProductsPage.tsx`,             Full separate review UI.
                          `externalProducts.ts`                                     

  Seller Flutter          `external_product_management_screen.dart`,                Separate
  management              `external_product_detail_screen.dart`,                    registration/edit/submit/resubmit/media
                          `external_product_repository.dart`,                       UI.
                          `canonical_external_product_providers.dart`               

  External picker         `promotion_external_product_picker.dart`                  Filters `.where((p) => p.isApproved)`.

  Feed hydration          `feed_promotion_injector.go`, lines 591--640              Joins `external_products` + media with
                                                                                    `review_status='approved'`.

  Search hydration        `search_promotion_injector.go`, lines 366+                Same.

  Commerce hydration      `commerce_promotion_injector.go`, lines 751--793          Same.

  Media upload            `mediaupload/handler.go` + `dependencies.go`, lines       Blocks re-presign of keys referenced by
  immutability            2634--2644                                                `external_product_media`.

  Media orphan            `worker/media_orphan_reconciliation_worker.go`, lines     Treats `external_product_media.url` as
  reconciliation          312--332                                                  referenced.

  Notification consumers  `worker/notification_worker*.go`,                         `external_product.review.*` events. **No
                          `notification/policy/category.go`, mobile                 producer was found in the backend.**
                          `i_notification_trigger.dart`                             

  Dev reset               `cmd/dev-reset-data/main.go`, lines 106--108              Table list.

  Public promoted card    Feed/search/commerce injectors + mobile promoted card     These consume the **promoted target**
  types                   DTOs                                                      `external_product`, not the External
                                                                                    Product management domain.
  ---------------------------------------------------------------------------------------------------------------------------

**Independent consumers outside Promotion:** none proven. Every consumer
is either the old Promotion creation/review flow, delivery hydration of
a promoted target, media integrity, cleanup, or an orphan notification
path.

**Minimum canonical data model for an External Promotion campaign**

The campaign must own:

-   promoted object identity,
-   headline,
-   description,
-   image/video media,
-   one CTA,
-   one destination URL,
-   budget,
-   duration,
-   geography,
-   review decision and reason.

The existing separate External Product approval lifecycle is not needed.
The media validator, storage namespace, Conditional PUT, and final-video
validation are still needed and must be reused, not duplicated.

### 3.5 Internal Promotion parity

-   Internal create uses the same `Create` path and the same immediate
    credit/billing behavior.
-   Internal also has no campaign review.
-   Internal can become `active` immediately when credit covers the full
    budget, before any review.
-   Internal can be payable immediately when `amount_due > 0`, before
    any review.
-   Internal queue refill/replace is allowed on `prepared` today.
-   Internal product eligibility is checked at create, payment
    finalization, and QVI qualification.

**Places where Internal can become payable or deliverable before Admin
approval today**

1.  `Create` applies credit and creates billing before review.
2.  `Create` activates immediately if credit covers the budget.
3.  `POST /payments/billing` can pay the creation-time billing before
    review.
4.  Delivery requires only `active` + allocation + operability; it has
    no review check.

### 3.6 Flutter Seller and Admin UI today

**Seller create**

-   `canonical_promotion_create_screen.dart`.
-   Internal: multi-select product picker, max 10.
-   External: single-select **approved External Product** picker (lines
    132--164, 508--555).
-   The same screen creates the contract, then if `prepared` opens the
    funding/payment sheet immediately.
-   There is no review state, no "submit for review" action, and no
    rejected campaign state.

**Seller list**

-   Actions: `prepared` → Pay/Stop; `active` → Pause/Stop; `paused` →
    Resume/Stop.
-   No pending-review or rejected actions/states.
-   External object is displayed read-only from the selected product.

**Seller External Product screens**

-   List, detail, create/edit, attach/delete media, submit/resubmit
    review.
-   Routes: `/seller/promotions/external-products`,
    `/seller/promotions/external-products/:productId`.

**Admin**

-   `/promotions/external-products` --- External Product review.
-   `/promotions/monitoring` --- read-only contract monitoring + stop.
-   No campaign review queue, no approve/reject action, no creative
    preview inside campaign monitoring.

### 3.7 Database and contracts today

**Contract fields**

`id, seller_id, kind, status, budget_rupiah, cpm_rupiah, duration_days, credit_applied_rupiah, amount_due_rupiah, funding_expires_at, planned_start, planned_finish, allocation_account_id, finalized_at, paused_at, total_paused_seconds, pause_reason, terminal_reason, created_at, updated_at`.

**Constraints relevant to this change**

-   `credit_applied_rupiah + amount_due_rupiah = budget_rupiah`
    (000183).
-   `funding_expires_at > created_at` (000183).
-   `prepared` requires `planned_start/finish` NULL;
    `active/paused/finalizing` require both non-NULL (000201).
-   Seller slot unique indexes include
    `prepared, active, paused, finalizing` (000201).
-   `terminal_reason` vocabulary and status/reason coherence are
    enforced in code and DB.
-   `allocation_account_id` is NOT NULL and FK to `financial_accounts`.
-   `billing_transactions` unique funding obligation per contract
    (000183).

**Current API/wire contracts**

-   `CreateContractRequest`: kind, budget, duration, city_ids,
    nationwide, targets (required, min 1).
-   `ContractResponse`: no review fields, no creative fields.
-   `FundingResponse`: contract status, amount due, billing, methods.
-   Admin monitoring: contract/funding/QVI/target ID/geography
    projections.
-   External Product DTOs and review DTOs.
-   Mobile `PromotionContractDto`: no review fields; `canStop` =
    prepared/active/paused.

------------------------------------------------------------------------

## 4. Unified Lifecycle

### 4.1 Canonical status list

Add two lifecycle states; keep the rest:

  -----------------------------------------------------------------------
  Status                  Canonical meaning after Money
                          this revision           
  ----------------------- ----------------------- -----------------------
  `pending_review`        Campaign submitted and  No money.
  **(new)**               waiting for Admin       
                          review. No funding      
                          snapshot, no billing,   
                          no credit allocation.   
                          Occupies the seller     
                          slot.                   

  `rejected` **(new,      Admin rejected the      No money.
  terminal)**             campaign. Reason is     
                          recorded and visible to 
                          the seller. Slot is     
                          freed.                  

  `prepared` **(reused,   Admin approved; funding Credit applied; billing
  redefined)**            snapshot exists; direct exists if amount due \>
                          payment is pending.     0.
                          `prepared` is reachable 
                          **only** through        
                          approval.               

  `active`                Approved and fully      Allocation \> 0;
                          funded, inside the      delivery/QVI permitted.
                          planned delivery        
                          window.                 

  `paused`                Delivery suspended      Allocation retained; no
                          after activation.       delivery/QVI.

  `finalizing`            Transient canonical     Finalization in flight.
                          finalization state.     
                          Retained; no new        
                          producer.               

  `finalized`             Terminal.               Remaining allocation
                                                  released exactly once.
  -----------------------------------------------------------------------

**Why these names**

-   `pending_review` and `rejected` are necessary because review is now
    a lifecycle stage with slot and action consequences. Encoding review
    only in a side column would leave `status` unable to answer whether
    a campaign is deliverable/payable and would create a second
    authority.
-   `prepared` is reused rather than renamed because its seller-facing
    meaning is already "Awaiting Payment" and its database/check
    constraints already describe a non-delivering, unpaid campaign. The
    only semantic change is that it can now be reached **only after
    approval**.
-   `finalizing` is retained even though it is currently transient;
    removing it would be an unrelated schema change.

### 4.2 State transition table

  -------------------------------------------------------------------------------------------------------------------------------------------
  From               Event         Authority                       Guard                          To                       Money effect
  ------------------ ------------- ------------------------------- ------------------------------ ------------------------ ------------------
  ---                Submit        Seller                          Valid Internal queue (1--10,   `pending_review`         None. Empty
                     campaign                                      owned/operable) OR valid                                allocation account
                                                                   External creative + media;                              only.
                                                                   budget/duration/geography                               
                                                                   valid; seller eligible;                                 
                                                                   platform gate enabled                                   

  `pending_review`   Approve,      Admin                           Status is `pending_review`;    `prepared`               Funding snapshot
                     amount due \> (`promotion.contract.review`)   content complete                                        written; credit
                     0                                                                                                     applied; one
                                                                                                                           billing created.

  `pending_review`   Approve,      Admin                           Status is `pending_review`;    `active`                 Credit applied;
                     amount due ==                                 content complete                                        planned window
                     0                                                                                                     starts; no
                                                                                                                           billing.

  `pending_review`   Reject        Admin                           Status is `pending_review`;    `rejected`               None. Slot freed.
                                                                   non-empty reason                                        

  `pending_review`   Cancel        Seller                          Status is `pending_review`     `finalized`              None. Slot freed.
                                                                                                  (`SELLER_STOPPED`)       

  `pending_review`   Admin stop    Admin                           Status is `pending_review`     `finalized`              None. Slot freed.
                                   (`promotion.contract.stop`)                                    (`ADMIN_STOPPED`)        

  `prepared`         Payment       System (billing finalizer)      Approved; within funding       `active`                 Direct funding
                     success                                       window; seller/target/creative                          ledger entry;
                                                                   eligible; billing amount                                planned window
                                                                   matches snapshot                                        starts.

  `prepared`         Payment       System (finalization worker)    `funding_expires_at <= now`;   `finalized`              Close billing;
                     window                                        not paid                       (`PAYMENT_EXPIRED`)      release
                     expires                                                                                               credit-origin
                                                                                                                           allocation.

  `prepared`         Seller cancel Seller                          Status is `prepared`           `finalized`              Close billing;
                                                                                                  (`SELLER_STOPPED`)       release
                                                                                                                           credit-origin
                                                                                                                           allocation.

  `prepared`         Admin stop    Admin                           Status is `prepared`           `finalized`              Close billing;
                                                                                                  (`ADMIN_STOPPED`)        release
                                                                                                                           credit-origin
                                                                                                                           allocation.

  `prepared`         Payment       System                          Seller/target/creative no      `finalized`              Refund liability
                     settled but                                   longer eligible, or deadline   (`FUNDING_FAILED` /      for late capture;
                     cannot start                                  passed                         `PAYMENT_EXPIRED`)       release
                                                                                                                           allocation.

  `active`           Pause         Seller (`SELLER_REQUESTED`)     Status is `active`             `paused`                 Invalidate
                                                                                                                           outstanding
                                                                                                                           tickets; no money
                                                                                                                           movement.

  `active`           System        System (`TARGET_INELIGIBLE`)    Status is `active`; creative   `paused`                 Invalidate
                     auto-pause                                    invalid                                                 outstanding
                     (External                                                                                             tickets; no money
                     creative                                                                                              movement.
                     invalid)                                                                                              

  `paused`           Resume        Seller                          Status is `paused`;            `active`                 No money movement;
                                                                   creative/product eligible;                              `planned_finish`
                                                                   seller eligible; allocation \>                          shifts by paused
                                                                   0; window remains                                       duration.

  `active`           Schedule      System                          `planned_finish <= now`        `finalizing` →           Release split
                     completed                                                                    `finalized`              exactly once.
                                                                                                  (`SCHEDULE_COMPLETED`)   

  `active`           Seller stop   Seller                          Status is `active`             `finalizing` →           Release split
                                                                                                  `finalized`              exactly once.
                                                                                                  (`SELLER_STOPPED`)       

  `active`           Admin stop    Admin                           Status is `active`             `finalizing` →           Release split
                                                                                                  `finalized`              exactly once.
                                                                                                  (`ADMIN_STOPPED`)        

  `active`           Internal      System                          Kind Internal; no operable     `finalizing` →           Release split
                     every target                                  target; all reasons permanent  `finalized`              exactly once.
                     permanently                                                                  (`TARGET_INELIGIBLE`)    
                     inoperable                                                                                            

  `paused`           Seller stop / Seller / Admin                  Status is `paused`             `finalizing` →           Release split
                     Admin stop                                                                   `finalized`              exactly once.
                                                                                                  (`SELLER_STOPPED` /      
                                                                                                  `ADMIN_STOPPED`)         

  `rejected`         ---           ---                             Terminal                       ---                      None.

  `finalized`        ---           ---                             Terminal                       ---                      ---
  -------------------------------------------------------------------------------------------------------------------------------------------

### 4.3 State transition authority

-   **Seller:** submit/create, cancel from `pending_review`/`prepared`,
    pause/resume, stop, Internal queue refill/replace after activation.
-   **Admin:** approve/reject `pending_review`; stop any non-terminal
    campaign; invalidate/restore a live External creative.
-   **System:** funding finalizer on payment success; payment expiry;
    schedule completion; external creative auto-pause; internal
    target-ineligible finalization; no automatic reactivation.
-   **Payment provider/webhook:** never writes contract status directly;
    it only drives the canonical billing/finalization boundary.

### 4.4 Seller-visible actions

  -----------------------------------------------------------------------
  Status                              Seller actions
  ----------------------------------- -----------------------------------
  `pending_review`                    Cancel submission. No payment
                                      action.

  `rejected`                          View rejection reason. Create a new
                                      campaign. No payment action.

  `prepared`                          Pay (if amount due \> 0), Cancel.

  `active`                            Pause, Stop, Analytics, Manage
                                      Products (Internal only).

  `paused`                            Resume, Stop, Analytics, Manage
                                      Products (Internal only).

  `finalizing`                        None.

  `finalized`                         None; view outcome/analytics.
  -----------------------------------------------------------------------

### 4.5 Admin-visible actions

  Status                                    Admin actions
  ----------------------------------------- -----------------------------------------------
  `pending_review`                          Approve, Reject (reason required), Stop.
  `prepared`                                Stop. View funding obligation.
  `active`                                  Stop, Invalidate External creative.
  `paused`                                  Stop, Restore External creative (if invalid).
  `finalizing` / `finalized` / `rejected`   Read-only.

### 4.6 Rejection and resubmission

-   Rejection is terminal for that campaign. This matches the Owner flow
    `REJECTED → END` and prevents an approved/funding state from being
    retroactively invalidated.
-   The seller sees the exact rejection reason and may create a new
    campaign with corrected content.
-   The seller slot is freed immediately on `rejected`, so the seller is
    not blocked.
-   Resubmission is therefore a **new campaign** with a new review
    decision. A rejected campaign's payment obligation never exists, so
    there is no refund path.
-   No in-place "resubmit" endpoint is added in V1.

### 4.7 Payment failure and expiration

-   Gateway failure/decline does not revoke approval and does not
    activate the campaign. The billing remains pending; the seller may
    retry before the deadline.
-   No delivery, ticket, QVI, or charge is possible while `prepared`.
-   At `funding_expires_at`, the system finalizes with
    `PAYMENT_EXPIRED`, closes the billing, and releases any
    credit-origin allocation back to Kredit Promosi.
-   A late gateway capture after terminal produces a refund liability
    only; it never reactivates or allocates.

### 4.8 Pause/Resume after activation

-   Unchanged. Pause invalidates issued tickets. Resume revalidates
    seller, object/creative, allocation, and remaining window, then
    shifts `planned_finish` by the paused duration.
-   For External, if the creative is invalid, resume is refused; the
    system does not auto-resume.
-   Admin stop remains terminal.

------------------------------------------------------------------------

## 5. Unified Payment/Funding Model

### 5.1 First save / submission

There is **no server-side draft** in V1. The create form's only
persistence action is "Submit for review", which atomically creates and
submits the campaign.

On submit:

-   contract row is created with status `pending_review`;
-   CPM is snapshotted at creation (preserved owner rule);
-   budget, duration, geography, kind, target/creative are frozen;
-   an empty holder-scoped `PROMOTION_ALLOCATION` account may be created
    (zero balance) to satisfy the existing FK;
-   **no** Kredit Promosi movement;
-   **no** billing obligation;
-   **no** `funding_expires_at`;
-   **no** `approved_at`;
-   **no** delivery eligibility.

### 5.2 While awaiting review

-   No money, no billing, no funded allocation, no payment methods, no
    delivery, no QVI. (An empty zero-balance allocation account
    container may exist.)
-   `GET /contracts/:id/funding` returns `status = pending_review`,
    `billing = null`, `methods = []`.
-   `POST /payments/billing` rejects any billing that does not belong to
    an approved `prepared` campaign (`PROMOTION_NOT_APPROVED` /
    `PROMOTION_NOT_PAYABLE`).
-   The campaign occupies the seller's slot for its kind.

### 5.3 Approval

Admin approval is the **only** producer of the funding snapshot. In one
transaction:

1.  Lock contract; require `pending_review`.
2.  Validate content completeness (Internal queue non-empty; External
    creative + at least one media present).
3.  Lock the seller's `PROMOTION_CREDIT`.
4.  Compute:
    -   `credit_applied = min(current credit balance, budget)`;
    -   `amount_due = budget - credit_applied`;
    -   `funding_expires_at = approved_at + 24h`.
5.  Persist the funding snapshot (`credit_applied`, `amount_due`,
    `funding_expires_at`, `approved_at`, `reviewed_by`, `reviewed_at`).
6.  Move `credit_applied` from `PROMOTION_CREDIT` to
    `PROMOTION_ALLOCATION` using the existing idempotency key.
7.  If `amount_due > 0`: create exactly one pending billing obligation,
    status `prepared`.
8.  If `amount_due == 0`: no billing; status `active`;
    `planned_start = approved_at`;
    `planned_finish = approved_at + duration`.
9.  Append review history.

The 24-hour window starts **at approval**, never at creation.

### 5.4 When payment becomes possible

Only when:

-   status is `prepared`,
-   `approved_at` is non-null,
-   a pending billing exists,
-   `funding_expires_at > now`.

Payment initiation must explicitly load the contract and verify
approval. It must not rely only on billing status.

### 5.5 When allocation is created/funded

-   The allocation account container is created at submission with zero
    balance (no ledger entry).
-   The allocation is **funded** at approval (credit portion) and at
    payment success (direct portion).
-   No allocation is funded during `pending_review` or `rejected`. After
    approval, only the credit portion is funded until the direct payment
    succeeds; the direct portion is funded only by the verified payment.

### 5.6 When delivery becomes possible

Only when all are true:

1.  status `active`;
2.  inside `planned_start`/`planned_finish`;
3.  allocation balance \> 0;
4.  target/creative operable;
5.  platform delivery gate enabled;
6.  viewer/geography/placement/pacing checks pass.

Existing Delivery Ticket + QVI gates remain the final authority.

### 5.7 If the user never pays

After 24 hours from approval:

-   finalization worker selects `prepared` contracts whose
    `funding_expires_at` elapsed;
-   finalizes with `PAYMENT_EXPIRED`;
-   closes billing;
-   releases any credit-origin allocation back to Kredit Promosi;
-   frees the slot.

### 5.8 If payment fails

-   No funding ledger entry.
-   No activation.
-   Campaign stays `prepared` until retry or expiry.
-   A failed payment attempt does not create a refund liability.
-   Late capture after terminal follows the existing refund-liability
    path.

### 5.9 If the campaign is rejected

-   Status `rejected`; reason persisted.
-   No billing, no allocation, no ledger entry.
-   No payment action is possible.
-   Slot freed.

### 5.10 If an approved campaign is edited

-   Not allowed. Submission freezes the configuration and creative.
-   The approval is bound to exactly the submitted content, so there is
    no approval-invalidation problem.
-   Internal queue refill/replace is allowed only after
    `active`/`paused`; this does not invalidate campaign approval
    because the campaign is already delivering and each product is
    independently revalidated.
-   This is the only change to Internal queue behavior: pre-activation
    mutation is forbidden because it would alter the exact queue Admin
    reviewed. Post-activation refill/replace remains unchanged.
-   Any material change before approval/delivery requires stopping the
    campaign and creating a new one.
-   A different External creative after approval requires a new campaign
    (preserved rule).

### 5.11 If a paid campaign is stopped or finalized

Unchanged:

-   outstanding tickets invalidated;
-   remaining allocation released exactly once;
-   credit-origin remainder returns to Kredit Promosi;
-   direct-origin remainder moves to `PROMOTION_REFUND_PENDING`;
-   terminal reason recorded (`SELLER_STOPPED`, `ADMIN_STOPPED`,
    `SCHEDULE_COMPLETED`, `TARGET_INELIGIBLE`);
-   no duplicate release.

### 5.12 Financial invariants and idempotency

-   Approval is guarded by the row lock and `status = pending_review`; a
    second approval cannot create a second billing or a second credit
    allocation.
-   Billing unique per contract remains.
-   Credit allocation idempotency key per contract remains.
-   Funding idempotency key per contract remains.
-   Release idempotency key per contract remains.
-   No billing exists before `approved_at`.
-   No credit allocation exists before `approved_at`.
-   `credit_applied + amount_due = budget` for every approved campaign.
-   Pre-approval rows must have `credit_applied = 0`, `amount_due = 0`,
    `funding_expires_at = NULL`.

------------------------------------------------------------------------

## 6. Internal Campaign Flow (Seller Experience)

1.  Seller opens "Buat Promosi".
2.  Selects **Internal**.
3.  Selects 1--10 existing For Sale/Auction products (existing
    multi-select; same ownership/eligibility rules).
4.  Enters duration (days), total budget, and explicit geography
    (cities/regencies or Seluruh Indonesia).
5.  Optionally sees a read-only funding estimate (no reservation).
6.  Taps **Submit for Review**.
7.  Campaign is `pending_review`; no payment is requested.
8.  Admin reviews the campaign and its product queue.
9.  On approval:
    -   credit is applied and the funding snapshot is created;
    -   if a shortfall exists, campaign becomes `prepared` and the
        seller sees **Awaiting Payment**;
    -   if credit covers the budget, campaign becomes `active`.
10. Seller pays (if required) through the existing billing payment
    sheet.
11. Payment success activates the campaign.
12. Delivery begins only after activation and operational eligibility.
13. After activation, the seller can refill/replace queue products with
    the existing rules (max 10).
14. Campaign can be paused/resumed/stopped as today.
15. Product ineligibility at any point is handled by the existing
    operability/delivery/finalization rules; campaign approval never
    overrides it.

------------------------------------------------------------------------

## 7. External Campaign Flow (One-Flow Experience)

### 7.1 Form fields

  -----------------------------------------------------------------------
  Field                   Required                Rule
  ----------------------- ----------------------- -----------------------
  Promoted object         Yes                     Non-empty. Separate
  identity                                        from headline. No new
  (`object_name`)                                 business length policy;
                                                  reuse the existing
                                                  60-rune UI/technical
                                                  bound until Owner sets
                                                  a distinct limit.

  Headline                Yes                     Existing approved
                                                  limit: 60 runes.

  Description             No                      Existing approved
                                                  limit: 120 runes.

  Image/video             Yes, at least one       Existing validator:
                                                  image ≤ 10 MB, ≥
                                                  600×600; video ≤ 100
                                                  MB, ≤ 30 s; MP4
                                                  final-video marker;
                                                  owned commerce storage
                                                  key.

  CTA                     Yes                     One CTA. Exact
                                                  vocabulary is an Owner
                                                  decision (see §14).

  Destination URL         Yes                     One http/https URL,
                                                  normalized. Existing
                                                  URL validation reused.

  Duration                Yes                     Positive whole days; no
                                                  maximum beyond the
                                                  technical
                                                  representation guard.

  Budget                  Yes                     Positive Rupiah; must
                                                  satisfy minimum daily
                                                  budget × duration.

  Target geography        Yes                     Explicit city/regency
                                                  selection or explicit
                                                  Seluruh Indonesia.
  -----------------------------------------------------------------------

### 7.2 Flow

1.  Seller selects **External**.
2.  Fills the promoted object, headline, description.
3.  Uploads image/video through the existing media upload path.
4.  Chooses CTA and enters destination URL.
5.  Enters duration, budget, and geography.
6.  Taps **Submit for Review**.
7.  Server validates the creative media server-side before persistence,
    then atomically creates:
    -   contract (`pending_review`),
    -   campaign creative,
    -   creative media rows,
    -   one External target reference,
    -   geography rows.
8.  No External Product registration, no picker, no separate approval
    wait.
9.  Admin reviews the campaign + creative.
10. Approve → funding snapshot/payment or immediate active if fully
    credit-funded.
11. Pay if required → active.
12. Delivery starts only after active + operational checks.

### 7.3 Preserved External rules

-   Exactly one promoted object/creative per campaign.
-   No queue, no 10-item limit, no refill/replace.
-   A different creative after approval requires a new campaign.
-   Existing media limits and validation unchanged.
-   Existing Feed + Commerce placements unchanged.
-   QVI unchanged.

### 7.4 External creative invalidity after activation

To preserve the accepted auto-pause behavior without reintroducing
External Product approval:

-   The campaign creative has a post-approval validity flag (`active` /
    `invalid`).
-   Admin may invalidate a live creative with a reason. This is the
    canonical post-approval "object no longer eligible" authority now
    that the separate External Product lifecycle is gone.
-   If an `active` External campaign's creative becomes invalid, the
    existing operability sweep auto-pauses it with `TARGET_INELIGIBLE`.
-   No auto-finalization and no auto-reactivation.
-   Seller may resume only after the creative is restored/valid again;
    otherwise the seller may stop the campaign.
-   This is not a second campaign-review cycle. It is post-approval
    governance of already-approved content.
-   Existing media row presence is still validated at submission and
    checked by delivery operability. No new background S3 scanner is
    introduced by this revision; the existing orphan/media integrity
    mechanisms remain the only media-integrity authorities.

------------------------------------------------------------------------

## 8. Admin Review Experience

### 8.1 Review queue

-   New Admin Promotion Review queue for `pending_review` campaigns,
    both kinds.
-   Filters: kind, seller, submitted date.
-   Capability: `promotion.contract.review`.
-   Read projection reuses the canonical contract repository; it is not
    a second contract domain.

### 8.2 Review detail

Admin must see, on one screen:

-   seller identity and account state;
-   kind;
-   submitted time;
-   budget, CPM snapshot, duration;
-   geography (nationwide or city list);
-   for Internal: every queued product with title, media thumbnail, and
    current operability status;
-   for External: object name, headline, description, CTA, destination
    URL, all media previews;
-   funding preview (credit available, estimated amount due) as advisory
    only;
-   review history;
-   current status.

### 8.3 Actions

-   **Approve**:
    -   no amount input;
    -   server computes credit/amount due;
    -   response returns `prepared` or `active`;
    -   writes review history.
-   **Reject**:
    -   reason required;
    -   status `rejected`;
    -   reason persisted and returned to seller;
    -   slot freed.
-   **Stop**:
    -   existing capability `promotion.contract.stop`;
    -   works from `pending_review`, `prepared`, `active`, `paused`.
-   **Invalidate/restore External creative**:
    -   capability `promotion.contract.review`;
    -   reason required for invalidation;
    -   triggers existing auto-pause behavior; restore enables resume
        eligibility but never auto-resumes.

### 8.4 Approval is content review, not operational override

-   Admin approval does not bypass product eligibility, seller
    eligibility, funding, or delivery gates.
-   The funding/activation boundary revalidates operational eligibility.
-   If an approval-time funding precondition fails, the approval fails
    closed; no billing is created.
-   If eligibility changes after approval but before payment, the
    payment finalizer fails closed and does not deliver.

### 8.5 Rejection reason visibility

-   Persist on the contract (`review_reason`) and in review history.
-   Seller DTO exposes it.
-   Seller UI shows the reason on the rejected campaign.
-   Admin sees the exact reason and the reviewing admin.

------------------------------------------------------------------------

## 9. API and Data Model Impact

### 9.1 Current endpoint/authority inventory

  -----------------------------------------------------------------------------------------------
  Endpoint                                                    Current authority
  ----------------------------------------------------------- -----------------------------------
  `POST /api/v1/promotions/contracts`                         Create + credit allocation +
                                                              billing + optional immediate
                                                              activation.

  `POST /api/v1/promotions/contracts/preview-funding`         Read-only funding projection;
                                                              requires targets for both kinds.

  `GET /api/v1/promotions/contracts` / `:id`                  Seller-owned contract reads.

  `GET /api/v1/promotions/contracts/:id/funding`              Funding disclosure; exposes billing
                                                              whenever it exists.

  `POST /api/v1/promotions/contracts/:id/finalize`            Seller stop.

  `POST /api/v1/promotions/contracts/:id/pause` / `resume`    Seller pause/resume.

  `POST /api/v1/promotions/contracts/:id/targets` / `DELETE`  Internal queue; External immutable.
  / `GET`                                                     

  `POST /api/v1/payments/billing`                             Billing payment initiation.

  `POST /api/v1/admin/external-products/*`                    External Product review.

  `GET /api/v1/admin/promotions/contracts` / `:id`            Read-only monitoring.

  `POST /api/v1/admin/promotions/contracts/:id/stop`          Admin stop.

  `POST/DELETE/GET /api/v1/promotions/external-products/*`,   Seller External Product lifecycle.
  `GET /my/external-products`                                 
  -----------------------------------------------------------------------------------------------

### 9.2 Proposed canonical API contracts

#### Create/submit campaign

`POST /api/v1/promotions/contracts`

``` json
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

``` json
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
    "cta_type": "<owner-approved CTA>",
    "destination_url": "https://example.com/promo",
    "media": [
      {"media_type": "image", "storage_key": "images/commerce/...", "sort_order": 0}
    ]
  }
}
```

Rules:

-   `targets` is required only for Internal, 1--10.
-   `creative` is required only for External.
-   External `targets` is not accepted from the client.
-   Response status is `pending_review`.
-   Response includes `submitted_at`, review fields (null), and no
    funding obligation.

#### Seller reads

`GET /api/v1/promotions/contracts` and `/:id` gain:

-   `submitted_at`
-   `approved_at`
-   `rejected_at`
-   `review_reason`
-   `creative` (External only)
-   `can_pay`, `can_cancel`, `is_pending_review`, `is_rejected` (derived
    projections)

#### Funding disclosure

`GET /api/v1/promotions/contracts/:id/funding`

-   `pending_review` / `rejected`: `billing = null`, `methods = []`,
    `amount_due = 0`.
-   `prepared`: billing + methods.
-   `active`/`paused`/`finalized`: no payable billing; return the
    recorded funding facts read-only.

#### Admin review

``` text
GET  /api/v1/admin/promotions/reviews?status=pending_review&kind=&seller_id=&page=
GET  /api/v1/admin/promotions/reviews/:id
POST /api/v1/admin/promotions/contracts/:id/approve
POST /api/v1/admin/promotions/contracts/:id/reject       { "reason": "..." }
POST /api/v1/admin/promotions/contracts/:id/creative/invalidate { "reason": "..." }
POST /api/v1/admin/promotions/contracts/:id/creative/restore
```

-   Review read endpoints are projections over the same contract
    repository.
-   Approve/reject require `promotion.contract.review`.
-   Stop still requires `promotion.contract.stop`.
-   The existing monitoring endpoints remain read-only.

#### Preview funding

`POST /api/v1/promotions/contracts/preview-funding`

-   Internal: still requires a valid queue.
-   External: requires budget/duration/geography/creative basics; no
    target ID yet.
-   It remains a read-only estimate. It is not a reservation and does
    not create money.
-   The authoritative snapshot is created only at approval.

#### Removed endpoints

All `/promotions/external-products*`,
`/promotions/my/external-products`, and `/admin/external-products*`
endpoints are removed.

### 9.3 State and error contracts

  -------------------------------------------------------------------------------------------
  Code                                        HTTP                    Meaning
  ------------------------------------------- ----------------------- -----------------------
  `PROMOTION_NOT_PENDING_REVIEW`              409                     Approve/reject
                                                                      attempted on a
                                                                      non-`pending_review`
                                                                      campaign.

  `PROMOTION_REVIEW_REASON_REQUIRED`          400                     Reject/invalidate
                                                                      without a reason.

  `PROMOTION_NOT_APPROVED`                    409                     Payment/funding
                                                                      attempted before
                                                                      approval.

  `PROMOTION_NOT_PAYABLE`                     409                     Billing is not payable
                                                                      (wrong
                                                                      status/deadline).

  `PROMOTION_CREATIVE_REQUIRED`               400                     External create without
                                                                      creative/media.

  `PROMOTION_CREATIVE_INVALID`                400                     Creative validation
                                                                      failed.

  `PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE`   409                     Queue mutation
                                                                      attempted before
                                                                      activation.

  `PROMOTION_ALREADY_FINALIZED`               409                     Action on terminal
                                                                      campaign.

  `PROMOTION_REJECTED`                        409                     Payment/action
                                                                      attempted on rejected
                                                                      campaign.
  -------------------------------------------------------------------------------------------

### 9.4 Required schema changes (proposal only)

**Contract review columns**

-   `submitted_at timestamptz NOT NULL DEFAULT now()`
-   `approved_at timestamptz NULL`
-   `rejected_at timestamptz NULL`
-   `reviewed_at timestamptz NULL`
-   `reviewed_by uuid NULL REFERENCES users(id) ON DELETE SET NULL`
-   `review_reason text NULL`
-   `review_action text NULL` (optional; `approve`/`reject`/`withdraw`)

**Status enum**

-   Add `pending_review`.
-   Add `rejected`.
-   Default status becomes `pending_review`.
-   Terminal checks/indexes updated so `rejected` frees the slot.
-   `TerminalReason.IsValidForStatus` must allow `SELLER_STOPPED` and
    `ADMIN_STOPPED` from `pending_review` (a submitted campaign can be
    cancelled/stopped before review completes).
-   The payment-expiry selection must continue to select only `prepared`
    rows with a non-NULL `funding_expires_at`; `pending_review` rows are
    never payment-expired.

**Funding nullability and constraints**

-   Make `credit_applied_rupiah`, `amount_due_rupiah`,
    `funding_expires_at` nullable until approval.
-   Replace `credit_applied_rupiah + amount_due_rupiah = budget_rupiah`
    with a status-aware constraint:
    -   `pending_review` / `rejected`: both zero and
        `funding_expires_at IS NULL` and `approved_at IS NULL`.
    -   `prepared` / `active` / `paused` / `finalizing`:
        `approved_at IS NOT NULL`, `funding_expires_at IS NOT NULL`, sum
        equals budget.
    -   `finalized`: either withdrew before approval (zero money,
        `approved_at NULL`) or was approved (sum equals budget).
-   Replace `funding_expires_at > created_at` with
    `funding_expires_at > approved_at`.
-   Keep planned-window constraint; add `pending_review`/`rejected` to
    the NULL-window branch.

**Slot indexes**

Rebuild both seller-slot partial unique indexes to include
`pending_review` and exclude `rejected`:

``` text
status IN ('pending_review', 'prepared', 'active', 'paused', 'finalizing')
```

**Review history**

New table `promotion_contract_review_history`:

-   `id`
-   `contract_id`
-   `from_status`
-   `to_status`
-   `action` (`submit`, `approve`, `reject`, `withdraw`, `admin_stop`,
    `creative_invalidate`, `creative_restore`)
-   `reason`
-   `actor_admin_id`
-   `created_at`

**Campaign creative (External only)**

New table `promotion_contract_creatives`:

-   `id` (new canonical id; one row per campaign)
-   `contract_id` UNIQUE NOT NULL FK → `promotion_contracts(id)` ON
    DELETE CASCADE
-   `object_name text NOT NULL`
-   `headline text NOT NULL`
-   `description text NULL`
-   `cta_type text NOT NULL` (vocabulary per Owner decision)
-   `destination_url text NOT NULL`
-   `normalized_destination_url text NOT NULL`
-   `status text NOT NULL DEFAULT 'active'` (`active` \| `invalid`)
-   `invalid_reason text NULL`
-   `invalidated_at timestamptz NULL`
-   `invalidated_by uuid NULL`
-   `created_at`, `updated_at`

New table `promotion_contract_creative_media`:

-   `id`
-   `contract_id` FK → `promotion_contracts(id)` ON DELETE CASCADE
-   `media_type text NOT NULL` (`image` \| `video`)
-   `storage_key text NOT NULL`
-   `url text NOT NULL`
-   `thumbnail_url text NULL`
-   `sort_order integer NOT NULL DEFAULT 0`
-   `metadata jsonb NULL`
-   `created_at`
-   `deleted_at`
-   Unique active storage-key index (replaces `000205`).

External target row:

-   `promotion_contract_targets.target_type` remains `external_product`
    on the wire/DB to avoid an unrelated breaking change.
-   `target_id` points to `promotion_contract_creatives.id`.
-   The existing single-external-target unique index remains valid.

### 9.4.1 Canonical transaction boundaries

  -------------------------------------------------------------------------------------
  Operation               One transaction contains              Must not contain
  ----------------------- ------------------------------------- -----------------------
  Submit/create           contract row, creative + media rows   billing, credit
                          (External), initial target rows,      allocation, direct
                          geography rows, initial               funding, active status
                          review-history row                    

  Admin approve           locked contract, funding snapshot,    payment row, delivery
                          credit allocation ledger entry,       ticket, QVI
                          billing creation (if amount due \>    
                          0), review-history row, status        
                          `prepared` or `active`                

  Admin reject            locked contract, rejection fields,    billing, ledger,
                          review-history row, status `rejected` allocation funding

  Seller cancel (pending) locked contract, status `finalized`,  billing, ledger
                          terminal reason, review-history row   

  Seller cancel           locked contract, billing close,       direct funding, refund
  (prepared)              credit-origin allocation release,     unless a late capture
                          status `finalized`                    exists

  Payment success         existing                              second billing, second
                          payment/billing/contract/allocation   credit allocation, QVI
                          locks and the existing funding        
                          finalizer                             

  Payment expiry/finalize existing billing → contract → tickets duplicate release,
                          → allocation lock order, release      reactivation
                          split                                 

  External creative       locked creative, invalid              contract finalization,
  invalidation            reason/timestamp, review-history row  payment movement
  -------------------------------------------------------------------------------------

### 9.5 Existing fields/tables that become obsolete

-   `external_products.review_status`
-   `external_products.rejection_reason`
-   `external_products.unsafe_url_flag`
-   `external_products.submitted_at`
-   `external_products.approved_at`
-   `external_products.rejected_at`
-   `external_products.hidden_at`
-   `external_products.last_reviewed_by`
-   `external_products.deleted_at` (replaced by campaign/creative
    lifecycle)
-   `external_product_review_history` (entire table)
-   `external_products` (replaced by `promotion_contract_creatives`
    after backfill)
-   `external_product_media` (replaced by
    `promotion_contract_creative_media`)
-   External Product review capability and notification event
    vocabulary.

### 9.6 Exact migration sequence proposal

> Migrations are proposed only. No migration file is created or applied
> in this task.

1.  **`promotion_review_status_enum`**
    -   `ALTER TYPE promotion_contract_status_enum ADD VALUE 'pending_review';`
    -   `ALTER TYPE promotion_contract_status_enum ADD VALUE 'rejected';`
    -   Separate transaction from any use of the new values.
2.  **`promotion_contract_review`**
    -   Add review columns and `submitted_at`.
    -   Make funding snapshot columns nullable.
    -   Add status-aware checks.
    -   Change default status to `pending_review`.
    -   Rebuild slot indexes.
    -   Create `promotion_contract_review_history`.
    -   Backfill legacy rows:
        -   `submitted_at = created_at`;
        -   `approved_at = created_at`, `reviewed_at = created_at` for
            existing `prepared/active/paused/finalizing/finalized` rows
            (legacy implicit approval; no human reviewer invented);
        -   keep existing funding snapshot/billing rows for existing
            `prepared` rows so they remain payable exactly once.
    -   **Deploy-order note:** until the create path is switched in
        Stage 3, old code inserts `prepared` rows with no `approved_at`.
        Therefore split this step:
        -   **2a (additive):** add nullable columns/enum values only; no
            default change, no strict checks.
        -   **2b (enforcing):** change default to `pending_review`, add
            status-aware checks, rebuild indexes, and backfill in the
            same release as Stage 3. This avoids a window where old code
            violates the new constraints.
3.  **`promotion_contract_creative`**
    -   Create `promotion_contract_creatives` and
        `promotion_contract_creative_media`.
    -   Backfill from existing `external_products` + media for every
        external contract target:
        -   create **one creative row per external contract**, even when
            the same old External Product was reused by more than one
            historical campaign (a campaign owns exactly one creative;
            reuse must be copied, not shared);
        -   legacy External Products carried one `title`; copy it into
            both `object_name` and `headline` for existing rows (new
            campaigns require distinct fields), plus description,
            destination URL, and media rows;
        -   set `cta_type` per the approved default/vocabulary;
        -   repoint each `promotion_contract_targets.target_id`
            (`target_type = 'external_product'`) to the new creative id
            for that campaign.
    -   Discard old External Product rows not referenced by any contract
        (no independent consumer was proven).
4.  **`purge_external_product_domain`**
    -   Drop `external_product_review_history`.
    -   Drop `external_product_media`.
    -   Drop `external_products`.
    -   Remove old `storage_key` index after the new index exists.
5.  **`promotion_review_capability`**
    -   Grant `promotion.contract.review` to every admin who currently
        holds `promotion.external_product.review`.
    -   Remove `promotion.external_product.review` grants and catalog
        entry.
    -   Keep `promotion.contract.stop` unchanged.
6.  **Data repair / proof migrations**
    -   Verify no `pending_review`/`rejected` row has a billing, credit
        allocation, positive allocation balance, or planned window.
    -   Verify every approved row has exactly one billing when
        `amount_due > 0`.
    -   Verify every external target points to an existing creative with
        media.

------------------------------------------------------------------------

## 10. Finance and Ledger Proof Obligations

### 10.1 Invariants

-   **I1:** No `billing_transactions` row exists for a contract before
    `approved_at`.
-   **I2:** No `promotion_credit_allocation_<contract_id>` ledger
    transaction exists before `approved_at`.
-   **I3:** `pending_review` and `rejected` rows have
    `credit_applied = 0`, `amount_due = 0`,
    `funding_expires_at IS NULL`.
-   **I4:** Every approved row has
    `credit_applied + amount_due = budget`.
-   **I5:** A contract has at most one funding billing.
-   **I6:** A contract has at most one credit-allocation ledger entry.
-   **I7:** A contract has at most one direct-funding ledger entry.
-   **I8:** A contract has at most one allocation-release ledger entry.
-   **I9:** PROMOTION_ALLOCATION balance equals credit applied + direct
    funded minus QVI charges.
-   **I10:** No QVI charge exists for a contract that never reached
    `active`.
-   **I11:** No Delivery Ticket exists before `active`.
-   **I12:** Rejected/pending campaigns produce zero money rows.
-   **I13:** Late capture after terminal produces
    `PROMOTION_REFUND_PENDING` only; never allocation or credit.
-   **I14:** Re-approval, duplicate payment callback, concurrent
    approve, and concurrent finalize cannot duplicate money rows.
-   **I15:** The 24-hour funding deadline is computed from
    `approved_at`, never `created_at`.

### 10.2 Required proofs/tests

  --------------------------------------------------------------------------------------------
  Test                    Type                    Proof
  ----------------------- ----------------------- --------------------------------------------
  Create Internal →       DB                      No billing, no ledger, allocation balance 0,
  `pending_review`                                planned window NULL.

  Create External         DB + HTTP               Creative/media persisted; no
  one-flow →                                      `external_products` row; no picker required.
  `pending_review`                                

  Payment before approval HTTP                    `POST /payments/billing` returns 409; no
                                                  payment row.

  Reject without payment  HTTP + DB               Status `rejected`; reason persisted; zero
                                                  billing/ledger; slot freed.

  Approve with shortfall  DB                      Exactly one billing; credit moved once;
                                                  status `prepared`.

  Approve with full       DB                      No billing; status `active`; credit moved
  credit                                          once; planned window starts.

  Payment success         DB                      Funding ledger exactly once; status
                                                  `active`; delivery ticket possible.

  Payment failure         DB                      No funding ledger; status remains
                                                  `prepared`; no ticket.

  Payment expiry          DB                      Billing failed; credit returned; status
                                                  `finalized`/`PAYMENT_EXPIRED`; release
                                                  exactly once.

  No delivery before      DB                      Ticket issuance returns
  payment                                         `ErrContractNotActive` for pending/prepared.

  No QVI/charge before    DB                      Qualification rejects
  active                                          pending/prepared/rejected.

  Duplicate approve       HTTP/DB                 Second approve returns 409; one
                                                  billing/credit entry.

  Duplicate payment       DB                      Idempotent billing/funding; one activation.
  callback                                        

  Duplicate finalize      DB                      One release entry.

  24h starts at approval  DB                      `funding_expires_at - approved_at = 24h`;
                                                  pending rows have NULL.

  Queue mutation before   HTTP                    Rejected with
  active                                          `PROMOTION_TARGET_MUTATION_BEFORE_ACTIVE`.

  Post-activation refill  HTTP/DB                 Existing AddTarget/RemoveTarget behavior
                                                  unchanged.

  External creative       DB                      `active` → `paused` with
  invalid → auto-pause                            `TARGET_INELIGIBLE`; no
                                                  finalization/reactivation.

  No old External Product DB + HTTP               External create succeeds with zero
  prerequisite                                    `external_products`; no approval check.

  Internal/External       Matrix                  Same payment/review assertions for both
  parity                                          kinds; only target/creative differs.
  --------------------------------------------------------------------------------------------

------------------------------------------------------------------------

## 11. Removal Manifest

Only items proven obsolete by this design are listed.

### 11.1 Backend code

-   `backend/internal/pricing/promotion/entity/external_product.go`
-   `backend/internal/pricing/promotion/entity/external_product_review_status.go`
-   `backend/internal/pricing/promotion/entity/external_product_review_history.go`
-   `backend/internal/pricing/promotion/entity/external_product_media.go`
    (replace with creative media entity)
-   `backend/internal/pricing/promotion/entity/external_product_media_limits.go`
    (keep limits; rename to creative media limits)
-   `backend/internal/pricing/promotion/entity/external_product_test.go`
-   `backend/internal/pricing/promotion/application/external_product_service.go`
-   `backend/internal/pricing/promotion/application/external_product_media_validation.go`
    (retain validation logic; move/rename to campaign creative
    validation)
-   `backend/internal/pricing/promotion/application/external_product_media_validation_test.go`
-   `backend/internal/pricing/promotion/application/external_product_media_attach_integration_test.go`
-   `backend/internal/pricing/promotion/application/external_product_media_s3_integration_test.go`
-   `backend/internal/pricing/promotion/delivery/http/external_product_handler.go`
-   `backend/internal/pricing/promotion/delivery/http/external_product_error_contract_test.go`
-   `backend/internal/pricing/promotion/repository/external_product_repository.go`
-   `backend/internal/pricing/promotion/infrastructure/repository/external_product_repository_impl.go`
-   `backend/internal/pricing/promotion/infrastructure/repository/external_product_repository_impl_test.go`
-   External product methods in `PromotionService`
    (`CreateExternalProductDraft`, `UpdateExternalProduct`,
    `SubmitExternalProduct`, `ResubmitExternalProduct`,
    `ApproveExternalProduct`, `RejectExternalProduct`,
    `RequestChangesExternalProduct`, `HideExternalProduct`, media
    attach/delete, review history, `IsTargetPromotedInTx`).
-   External Product branches in `operability_checker.go` that require
    `review_status = approved`; replace with campaign creative validity.
-   External Product approval prerequisite in `contract_service.go`
    `validateQueueConfig`/`appendTargetTx`; replace with campaign-owned
    creative validation.
-   External Product review capability
    `promotion.external_product.review` in
    `platform/capability/capability.go`; replace with
    `promotion.contract.review`.
-   External Product admin routes in `cmd/core_server/routes_core.go`
    (lines 901--923).
-   External Product seller routes in `cmd/core_server/routes_core.go`
    (lines 1656--1672).
-   External Product notification cases/payload in
    `worker/notification_worker.go`, `notification_worker_shared.go`,
    `notification_worker_commerce.go`,
    `notification/policy/category.go`.
-   `worker/outbox_event_registry_test.go` entries for
    `external_product.review.*`.
-   `cmd/dev-reset-data/main.go` table names.
-   `serverboot/dependencies.go` attached-media checker query over
    `external_product_media`.
-   `worker/media_orphan_reconciliation_worker.go` reference query over
    `external_product_media`.

### 11.2 Database

-   `external_product_review_history` table.
-   `external_product_media` table (after creative media backfill).
-   `external_products` table (after creative backfill).
-   External Product review status/reason/timestamp columns.
-   `ux_external_product_media_storage_key` after replacement.
-   `promotion.external_product.review` capability grants.

### 11.3 Admin UI

-   `apps/admin/src/pages/ExternalProductsPage.tsx`
-   `apps/admin/src/lib/api/externalProducts.ts`
-   `apps/admin/src/types/external-product.ts`
-   `apps/admin/src/App.tsx` route `/promotions/external-products`
-   External Product review navigation/menu entry.
-   External Product status labels/variants used only by that page.
-   Admin monitoring must add `pending_review` and `rejected` to
    `promotionContractStatuses`, labels, variants, and
    `canStopPromotionContract`.
-   Admin monitoring detail must add creative/review fields; it does not
    become a second review authority.

### 11.4 Flutter Seller

-   `external_product_management_screen.dart`
-   `external_product_detail_screen.dart`
-   `promotion_external_product_picker.dart`
-   `canonical_external_product_providers.dart`
-   `external_product_repository.dart`
-   `external_product_error_mapper.dart`
-   `external_product.dart`, `external_product_media.dart`,
    `external_product_review_status.dart`
-   `external_product_dto.dart`
-   `external_product_media_attach_policy.dart`
-   Routes `sellerExternalProducts`, `sellerExternalProductDetail`
-   Route imports and screen names in `seller_module.dart`,
    `route_paths.dart`, `screen_names.dart`.
-   External Product localization keys in `app_en.arb`, `app_id.arb`,
    generated localizations.
-   Mobile notification trigger enum entries `externalProductReview*`.
-   External Product search/marketplace card types are **not** removed:
    they consume the promoted `external_product` target and continue to
    display delivered promoted cards. Only the seller management/review
    DTOs are removed.

### 11.5 Comments and documentation

-   `contract/entity/contract.go` comments stating "creative review
    happens on external_products BEFORE a contract can exist" (D7).
-   `migrations/000201_promotion_pause_columns.up.sql` comments
    referencing D7 (historical migrations are not edited; new migration
    comments must state the revocation).
-   `target_type.go` comments describing external products as separately
    hydrated reviewable products.
-   `pause_service.go` comments requiring `external_product approved`.
-   Any API docs describing `/promotions/external-products*`.

### 11.6 Tests and fixtures

-   External Product CRUD/review service tests.
-   External Product handler/error-contract tests.
-   External Product repository tests.
-   Media attach integration tests that create External Product drafts.
-   Tests that insert `external_products` solely to satisfy the old
    External Promotion prerequisite; migrate them to campaign creatives.
-   Notification registry tests for `external_product.review.*`.
-   Admin External Products page tests.
-   Mobile External Product screens/providers tests.

------------------------------------------------------------------------

## 12. Implementation Sequence

Each stage is independently testable. No stage may leave the product in
a state where old and new payment rules are both live for sellers.

1.  **Stage 1 --- Schema and domain vocabulary**
    -   Add `pending_review`/`rejected`.
    -   Add review columns/history and nullability/constraints.
    -   Update `Contract` entity predicates (`IsNonFinalized`,
        `IsTerminal`, terminal-reason validity).
    -   Backfill legacy rows.
    -   Tests: migration/constraint tests, entity transition tests.
2.  **Stage 2 --- Campaign-owned External creative**
    -   Create creative/media tables.
    -   Backfill existing external targets.
    -   Move media validation/attach logic to creative.
    -   Update hydration (feed/search/commerce) and operability checker.
    -   Remove the approved-External-Product prerequisite.
    -   Tests: one-flow external create at the domain level, media
        validation parity, hydration parity.
3.  **Stage 3 --- Unified create/submit and funding-at-approval
    (deployment gate)**
    -   Change `Create` to `pending_review` with zero money.
    -   Add admin approve/reject service and routes.
    -   Create funding snapshot/billing/credit only at approval.
    -   Guard payment initiation with approval/status.
    -   Start the 24-hour window at approval.
    -   Tests: finance proof suite, no-payment-before-approval,
        rejection, approval, expiry.
    -   This stage must deploy atomically because create and review
        become one canonical flow.
4.  **Stage 4 --- Seller Flutter flow**
    -   External one-form create (no picker).
    -   Pending-review/rejected/approved-unpaid states and actions.
    -   Remove pre-approval payment sheet from create.
    -   Add rejection reason display.
    -   Tests: widget/router/provider tests.
5.  **Stage 5 --- Admin UI and capabilities**
    -   Campaign review queue/detail/approve/reject.
    -   Creative preview and internal target hydration.
    -   Monitoring status/label updates.
    -   Capability grant migration.
    -   Remove External Products page.
    -   Tests: admin review page, capability gates.
6.  **Stage 6 --- External Product domain removal**
    -   Remove endpoints, services, repositories, entities,
        notifications, mobile screens/providers, localization, dev-reset
        entries.
    -   Drop old tables/columns.
    -   Tests: no dead references, no orphan routes, no old notification
        vocabulary.
7.  **Stage 7 --- Final proof and cleanup**
    -   Run the full finance/ledger proof suite.
    -   Verify no delivery/QVI before payment.
    -   Verify Internal/External parity.
    -   Update code comments/docs.
    -   Remove obsolete tests/fixtures.

------------------------------------------------------------------------

## 13. Acceptance Gates

### 13.1 Positive proof

-   Internal campaign submits as `pending_review` with no
    billing/ledger/allocation.
-   External campaign submits as `pending_review` with creative/media
    and no External Product record.
-   Admin sees the complete campaign and approves it.
-   Approval creates exactly one funding snapshot and, when needed, one
    billing.
-   Payment succeeds and campaign becomes `active`.
-   Delivery Ticket/QVI works only after activation.
-   Internal and External pass the same review/payment assertions.
-   External creative appears correctly in Feed and Commerce after
    activation.
-   Internal queue refill/replace works after activation.
-   Fully credit-funded approval activates without a cash payment.
-   External creative invalidation auto-pauses an active campaign.

### 13.2 Negative proof

-   No billing, ledger entry, or funded allocation exists for
    `pending_review` or `rejected`.
-   Payment initiation before approval fails with a canonical 409.
-   Rejection never charges and never requires payment.
-   Payment failure never activates and never funds.
-   No Delivery Ticket for `pending_review`, `rejected`, `prepared`,
    `paused`, or `finalized`.
-   No QVI/charge before `active`.
-   Duplicate approve/payment/finalize does not duplicate money.
-   24-hour expiry never runs before approval.
-   Queue mutation before activation is rejected.
-   No External Product approval prerequisite exists in API, picker,
    operability, or DB.
-   No Internal/External divergence in review/payment rules.
-   No late capture becomes allocation or credit.
-   No auto-reactivation after external creative invalidity.

------------------------------------------------------------------------

## 14. OWNER DECISIONS REQUIRED

These are the only unresolved business decisions found. Everything else
above is derived from the Owner-approved rules.

### D-A. CTA vocabulary

**Question:** What exact CTA values may an External campaign use?

**Competing behaviors:**

-   Fixed enum (for example `LEARN_MORE`, `VISIT_WEBSITE`, `SHOP_NOW`,
    `REGISTER`): consistent UI and validation, but the Owner must
    approve the list.
-   Free-text CTA label: flexible, but adds a new text field, length
    limit, localization, and abuse surface.

**Impact:** UI copy, validation, API contract, localization, and
creative review scope. No financial impact.

**Recommendation:** Approve a small fixed enum and store `cta_type`; do
not allow free text in V1.

### D-B. Fully credit-funded approval

**Question:** When Kredit Promosi covers the whole budget, should
approval activate the campaign immediately, or should the seller
explicitly confirm/activate after approval?

**Competing behaviors:**

-   Immediate activation: preserves the existing credit model; "required
    payment" is zero; no unnecessary step. Approval itself becomes the
    delivery trigger.
-   Explicit post-approval confirmation: stricter reading of "USER
    PAYMENT → DELIVERY", but there is no actual payment; adds a step and
    a new state/action.

**Impact:** Delivery start timing, UX, and whether approval can start
spending prepaid credit without a second seller action. No new money
rail.

**Recommendation:** Immediate activation. Kredit Promosi is prepaid
funding; a zero amount due is a completed funding requirement. If the
Owner wants a confirmation step, add a single "Aktifkan" action after
approval and keep the campaign `prepared` with `amount_due = 0`.

### D-C. Pending-review aging

**Question:** Should a `pending_review` campaign expire automatically if
Admin does not review it within a fixed period?

**Competing behaviors:**

-   No auto-expiry: no arbitrary policy; seller can cancel; Admin queue
    is the operational control.
-   Auto-cancel after N days: prevents indefinite slot occupancy, but
    introduces an unapproved SLA and may cancel campaigns during Admin
    backlog.

**Impact:** Seller slot availability and review operations. No financial
impact because no money exists yet.

**Recommendation:** No automatic expiry in V1. Show submitted age in the
Admin queue and let the seller cancel.

------------------------------------------------------------------------

## 15. Protected Work and File Changes

### 15.1 Protected Order/refund work recorded before inspection

The following pre-existing changes were present at audit start and were
**not modified, formatted, staged, deleted, restored, reset, stashed, or
reverted by this task**:

> Note: this repository has a parallel Order/refund agent actively
> working in the same checkout. Additional Order/KYC test and preflight
> files appeared in `git status` while this read-only audit was running.
> Those concurrent changes were not made by this task and were not
> touched. The audit-start snapshot below is preserved exactly; the
> concurrent additions observed at audit end are listed separately in
> §15.1.1.

Modified:

-   `apps/admin/src/lib/api/resolutionCases.test.ts`
-   `apps/admin/src/lib/api/resolutionCases.ts`
-   `apps/admin/src/pages/ResolutionCaseWorkspacePage.test.tsx`
-   `apps/mobile/lib/core/api/kyc_required_presenter.dart`
-   `apps/mobile/lib/domains/commerce/catalog/auction/data/remote/auction_remote_datasource.dart`
-   `apps/mobile/lib/domains/commerce/catalog/auction/data/repositories/auction_repository_impl.dart`
-   `apps/mobile/lib/domains/commerce/catalog/auction/domain/repositories/auction_repository.dart`
-   `apps/mobile/lib/domains/commerce/catalog/auction/presentation/checkout_intent.dart`
-   `apps/mobile/lib/domains/commerce/catalog/auction/presentation/screens/auction_detail_screen.dart`
-   `apps/mobile/lib/domains/commerce/catalog/for_sale/presentation/checkout_intent.dart`
-   `apps/mobile/lib/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart`
-   `apps/mobile/lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_impl.dart`
-   `apps/mobile/lib/domains/commerce/transaction/checkout/presentation/screens/checkout_screen_logic.dart`
-   `apps/mobile/lib/domains/commerce/transaction/order/data/order_repository_impl.dart`
-   `apps/mobile/lib/domains/commerce/transaction/order/data/remote/order_api_datasource_impl.dart`
-   `apps/mobile/lib/domains/commerce/transaction/order/data/remote/order_remote_datasource.dart`
-   `apps/mobile/lib/domains/commerce/transaction/order/domain/entities/order_params.dart`
-   `apps/mobile/lib/domains/commerce/transaction/order/domain/repositories/order_repository.dart`
-   `apps/mobile/lib/generated/app_localizations_en.dart`
-   `apps/mobile/lib/generated/app_localizations_id.dart`
-   `apps/mobile/lib/l10n/app_en.arb`
-   `apps/mobile/lib/l10n/app_id.arb`
-   `backend/cmd/core_server/routes_core.go`
-   `backend/internal/commerce/auction/application/auction_kyc_gate_test.go`
-   `backend/internal/commerce/auction/application/auction_service.go`
-   `backend/internal/commerce/auction/delivery/http/auction_handler.go`
-   `backend/internal/commerce/order/application/order_creation_service.go`
-   `backend/internal/commerce/order/application/order_creation_service_test.go`
-   `backend/internal/commerce/order/application/order_kyc_gate.go`
-   `backend/internal/commerce/order/application/order_service.go`
-   `backend/internal/commerce/order/delivery/http/order_handler.go`
-   `backend/internal/commerce/order/resolution/infrastructure/repository/resolution_case_repository_impl.go`
-   `backend/internal/serverboot/dependencies.go`

Untracked:

-   `apps/admin/src/pages/ResolutionCasesPage.null-cases.test.tsx`
-   `backend/internal/commerce/order/application/order_preflight_service.go`
-   `backend/internal/commerce/order/application/order_preflight_service_test.go`
-   `backend/internal/commerce/order/resolution/infrastructure/repository/resolution_case_repository_empty_list_integration_test.go`

### 15.1.1 Concurrent Order/KYC changes observed at audit end (not made by this task)

Modified after the audit-start snapshot while the parallel agent was
working:

-   `apps/mobile/lib/generated/app_localizations.dart`
-   `apps/mobile/test/core/api/kyc_required_presenter_authority_test.dart`
-   `apps/mobile/test/domains/commerce/catalog/auction/presentation/screens/auction_detail_restriction_dispatch_test.dart`
-   `apps/mobile/test/domains/commerce/catalog/auction/presentation/screens/seller_auctions_screen_test.dart`
-   `apps/mobile/test/domains/commerce/catalog/for_sale/for_sale_detail_screen_runtime_test.dart`
-   `apps/mobile/test/domains/commerce/transaction/order/order_contract_p1_test.dart`
-   `apps/mobile/test/domains/commerce/transaction/order/presentation/screens/order_detail/order_detail_confirm_flow_test.dart`
-   `apps/mobile/test/domains/commerce/transaction/order/presentation/screens/order_list_screen_test.dart`

New untracked files observed at audit end:

-   `apps/mobile/test/domains/commerce/transaction/kyc_preflight_contract_test.dart`
-   `backend/internal/commerce/order/application/order_preflight_integration_test.go`

These are protected parallel work. This task did not read from, write
to, format, stage, or revert them.

### 15.2 Exact files created/modified by this task

-   Created: `docs/owner/promotion-unified-review-payment-v1.md`

No source, migration, schema, configuration, localization, test,
fixture, or generated file was modified. No database mutation was
performed. No commit or push was performed. No worktree was changed.

------------------------------------------------------------------------

## 16. Verdict

**COMPLETE** --- the audit and revised specification are complete.
Implementation is intentionally not started and must wait for Owner
approval.

------------------------------------------------------------------------

# REVISION ADDENDUM --- OWNER DECISIONS & SKEPTICAL DESIGN REVIEW

**Revision status:** Owner decisions recorded. Design review findings
below are mandatory specification corrections before implementation.
This addendum supersedes conflicting statements in earlier sections. No
source code, migration, database, or configuration changes are
authorized by this document.

## A. Owner decisions --- final

  -----------------------------------------------------------------------
  Decision                Owner decision          Canonical consequence
  ----------------------- ----------------------- -----------------------
  External CTA vocabulary **Fixed enum**          No seller-authored CTA
                                                  label in V1. API,
                                                  Flutter, Admin,
                                                  validation, and
                                                  analytics use one
                                                  shared enum.

  Fully Kredit            **Auto-activate**       When Admin approves and
  Promosi-funded campaign                         `amount_due = 0`,
                                                  approval atomically
                                                  funds the allocation
                                                  and activates the
                                                  campaign. No extra
                                                  seller confirmation.

  Pending-review aging    **No automatic expiry** `pending_review`
                                                  remains pending until
                                                  Admin action or seller
                                                  cancellation. It
                                                  continues occupying the
                                                  seller slot.

  Review notifications    **Use existing          Reuse existing
                          notification system**   notification
                                                  infrastructure and
                                                  delivery channels.
                                                  Implement real
                                                  campaign-review event
                                                  producers; do not
                                                  assume existing
                                                  External Product review
                                                  consumers are
                                                  sufficient.
  -----------------------------------------------------------------------

### A.1 Funding and delivery invariant

The canonical rule is:

> Delivery may begin only after campaign approval, complete funding, and
> all operational delivery conditions are satisfied.

"Complete funding" means either: - Kredit Promosi fully covers the
approved budget and is atomically allocated during approval; or - the
required direct payment has settled and the canonical funding finalizer
has funded the remaining allocation.

For a fully credit-funded campaign, Admin approval is the activation
trigger because the Owner explicitly approved auto-activation. The
credit is prepaid funding; this is not an unpaid campaign bypass.

### A.2 CTA enum remains a fixed vocabulary

The fixed-enum decision is final, but the exact enum members must be
written once in the API/domain contract before implementation. Do not
let Flutter or Admin invent local labels or values. Do not silently
substitute free text. The enum list must be deliberately small and must
map to localized display labels. The exact values are a specification
detail to finalize from the product's intended CTA actions, not a reason
to reopen fixed-vs-free-text.

## B. Skeptical review --- required design corrections

The following are design defects or unresolved invariants found by
cross-reading the proposed state machine, schema, transaction
boundaries, and the previously recorded implementation facts. They must
be resolved in the specification before implementation begins.

### B.1 Notification producer is mandatory; old External Product consumers are not proof

The audit reports that External Product review notification consumers
exist but no backend producer was found. The Owner has selected the
existing notification system, not the old External Product event
vocabulary as-is.

Required design: - Define campaign events for `submitted`, `approved`,
and `rejected`. - Use the existing outbox/notification delivery
architecture and its canonical event registry/policy. - Persist the
event in the same transaction as the state transition where the existing
architecture supports transactional outbox writes. - Include contract
ID, seller ID, kind, and rejection reason where applicable; avoid
leaking internal Admin-only notes. - Ensure duplicate event delivery is
idempotent and does not create duplicate user-visible notifications. -
Do not send a "payment required" notification for a fully credit-funded
campaign that is already active. - Do not add a second notification
subsystem. - Remove External Product review consumers only after
campaign-review producers and consumers are proven live.

Acceptance proof: submit, approve-with-payment, approve-credit-funded,
and reject each produce the intended notification exactly once at the
user-visible level; duplicate outbox delivery is harmless.

### B.2 Video readiness and final-byte validation is a hard submit gate

The External creative submit contract must explicitly reuse the existing
S3 upload and Lambda processing pipeline. The presence of an uploaded
object, a poster, or client-provided metadata is not proof that final
video processing is complete.

Required order: 1. Seller uploads using the existing create-once
Conditional PUT contract. 2. Existing Lambda processing runs; no new
media pipeline is introduced. 3. Backend verifies the existing
`hishumi-processed=faststart` completion marker for the exact storage
key. 4. Backend reads and validates the final post-remux MP4 bytes and
derives authoritative media facts from those bytes. 5. Only after
successful final validation may the campaign creative/media rows be
committed as submitted. 6. If processing is not complete, return a
retryable "processing not ready" result. Do not classify it as permanent
invalid media and do not create a partially submitted campaign. 7. If
final validation fails, return a stable media-validation error; do not
create a reviewable campaign.

The marker is a processing-completion signal, not a substitute for
final-byte validation. Poster existence is never a completion signal.
The media object must not be mutable by a stale client upload after
attach; preserve the create-once PUT contract.

Acceptance proof: source upload before Lambda completion cannot be
submitted; poster-before-remux cannot pass; final remuxed bytes are what
the validator inspects; retries after completion succeed; a failed
validation leaves no campaign, target, or creative rows.

### B.3 Do not make funding snapshot columns nullable if the pre-approval invariant is zero

The proposal says `credit_applied_rupiah` and `amount_due_rupiah` become
nullable until approval, but later requires `pending_review` and
`rejected` rows to contain zero values. These are conflicting
representations of the same state.

Canonical correction: - Keep `credit_applied_rupiah` and
`amount_due_rupiah` `NOT NULL`, default/initial value `0`. - Keep
`funding_expires_at` nullable until approval. - Keep the existing
allocation account FK if required by current architecture, but its
balance must be zero before approval. - Use status-aware checks: -
`pending_review` / `rejected`: credit applied = 0, amount due = 0,
funding expiry NULL, approved_at NULL, no billing, no allocation ledger
movement. - approved funding states: credit applied + amount due =
budget, approved_at and funding expiry non-NULL. - `finalized` must
distinguish pre-approval withdrawal (zero snapshot, no approval) from
post-approval finalization (complete funding snapshot retained). - Do
not use NULL and zero interchangeably for the two Rupiah snapshot
columns.

This avoids unnecessary nullable money fields and makes finance queries
and constraints simpler.

### B.4 Approval transaction needs explicit concurrency and failure semantics

"Approval is one transaction" is not enough detail for money-moving
code. The specification must define the lock/authority sequence and
rollback behavior against concurrent approval, cancellation, credit
spending, payment, and finalization.

Required: - Lock the contract row and require `pending_review`. -
Lock/read the seller's canonical `PROMOTION_CREDIT` balance under the
ledger's supported concurrency mechanism. - Compute the funding snapshot
only after the credit lock is held. - Create credit allocation, billing
obligation (if any), status transition, approval metadata, and
review-history/outbox records atomically within the supported
transaction boundary. - A second concurrent approval must observe a
non-pending state and produce no ledger/billing side effect. - If any
ledger, billing, or history/outbox write fails, the entire approval must
roll back; it must not leave an approved campaign partially funded. -
Document one global lock order shared with payment initiation, payment
callback/finalizer, seller cancellation, admin stop, and expiry
finalization. Do not introduce a lock-order inversion. - Use the
canonical database clock for `approved_at` and `funding_expires_at`; the
24-hour deadline is derived from the persisted approval timestamp. - If
the current ledger API cannot participate in the same SQL transaction,
stop and redesign the transaction boundary before implementation; do not
claim atomicity across independent commits.

Acceptance proof: concurrent approvals, approval-vs-cancel,
approval-vs-credit-spend, approval-vs-expiry, and injected failures at
each write boundary leave exactly one valid terminal outcome and no
partial ledger/billing state.

### B.5 Campaign creation needs retry/idempotency semantics

The current audit states contract creation is not idempotent by request
key. The new submit action can be retried after a timeout where the
server committed but the client never received the response.

Required: - Define a client-generated submission idempotency key scoped
to seller and operation, with a unique database constraint or equivalent
canonical mechanism. - Repeating the same submission key and same
payload returns the original campaign result. - Reusing the same key
with a different payload returns a conflict. - Idempotency must cover
contract, target/creative, media association, geography, and initial
review event as one submission. - Do not use the seller-slot unique
index as the idempotency mechanism; that only prevents a second slot
occupant and cannot return the original result reliably.

Acceptance proof: retry after simulated response loss returns the same
contract ID and creates no duplicate campaign, creative, target,
history, or notification event.

### B.6 Approval-time operational ineligibility must not silently become rejection

The document says approval revalidates content/operability and fails
closed if prerequisites fail, but it does not define the resulting state
or Admin UX.

Canonical behavior: - If a selected Internal product is no longer
eligible, or an External creative/media fails a hard operational check,
Approve returns a specific conflict/precondition result and does not
move money. - The campaign remains `pending_review`; it is not silently
marked `rejected`. - Admin receives the precise failed precondition and
can reject with a seller-visible reason or leave it pending while the
seller cancels. - Do not introduce a `changes_requested` state in V1
unless the Owner separately approves it. - The review detail must
refresh current operability immediately before approval; the list-page
snapshot is not authoritative.

Acceptance proof: eligibility changes between review-page load and
approval cannot fund or activate the campaign.

### B.7 External creative invalidation while `prepared` needs a defined outcome

The proposed invalidation flow describes active → paused, but the Admin
action is also shown for `prepared`. A `prepared` campaign cannot
transition to `paused` under the proposed state constraints.

Canonical behavior: - For `active`: invalidation atomically records
creative invalidity, invalidates outstanding tickets, and
triggers/causes `active → paused` with `TARGET_INELIGIBLE`. - For
`prepared`: invalidation blocks payment initiation and payment
finalization. The campaign remains `prepared` but is not
payable/deliverable until restored, or is stopped/finalized by
seller/Admin. No credit is released merely because of temporary
invalidation. - Restore makes the same immutable creative eligible for
payment/resume; it never auto-activates or auto-resumes. - If content
itself must change, the campaign is not edited in place; seller stops it
and submits a new campaign. - Admin UI must distinguish "creative
invalidated" from lifecycle `pause_reason`; do not write
`TARGET_INELIGIBLE` pause metadata on a non-paused contract.

Acceptance proof: invalidate prepared → payment denied without funding;
restore prepared → payment can proceed before deadline; invalidate
active → paused; restore paused → remains paused until seller resumes.

### B.8 Review history actor model is underspecified

The proposed `promotion_contract_review_history` has `actor_admin_id`,
but its actions include seller submission and seller withdrawal/cancel.
Those events do not have an Admin actor.

Correction: - Use a neutral actor model, e.g. `actor_user_id` plus
`actor_type` (`seller`, `admin`, `system`), or an equivalent explicit
representation. - Admin-only reviewer identity may remain separately
available for approval/rejection projections. - `submit`, `withdraw`,
`approve`, `reject`, `admin_stop`, `creative_invalidate`, and
`creative_restore` must have actor attribution appropriate to the actual
initiator. - System-generated events must not fabricate a user/admin
identity.

### B.9 `external_product` target identity must not survive as misleading internal semantics

The proposed design repoints `target_type = external_product` to a
campaign creative ID. This preserves a name that no longer describes the
target and increases the chance of old joins or assumptions surviving.

Canonical recommendation: - Introduce `target_type = external_creative`
(or another explicitly campaign-owned name). - Update backend delivery
hydration, ticket/evidence validation, Feed/Commerce/Search DTO
mappings, and mobile promoted-card parsing as one coordinated contract
change. - Keep the public seller-facing promoted-card presentation
stable where possible, but do not preserve an inaccurate internal target
identity solely to avoid changing internal consumers. - Remove old
External Product joins and approved-review predicates completely. - Add
negative proof that no active delivery path queries `external_products`
after the cutover.

This is an internal semantic cleanup, not permission to broaden V1
placements. Web remains excluded.

### B.10 Restore semantics must respect immutable approved content

"Invalidate/restore" is valid only as a governance flag on the exact
approved creative. It must not become a hidden edit or a second approval
workflow.

-   Restore is permitted only when the same stored creative and media
    still match the approved snapshot and the invalidation reason has
    been resolved.
-   Replacing headline, description, CTA, destination, media, or object
    identity is a material edit and requires a new campaign.
-   If restore cannot be justified without changing content, the
    campaign remains invalid and must be stopped; seller submits a new
    campaign.

### B.11 Migration backfill must preserve legacy funding and explicitly label implicit approval

The proposed backfill sets `approved_at = created_at` for all legacy
non-pending states so existing prepared campaigns remain payable. That
is a compatibility migration for existing rows, not evidence that an
Admin actually reviewed them.

Required: - Record a distinct synthetic history action such as
`legacy_implicit_approval`, with `actor_type = system` and no fabricated
Admin ID. - Preserve the exact existing credit snapshot, billing
relation, payment state, allocation balance, and funding deadline for
every legacy row. - Do not recompute legacy credit or reset a legacy
24-hour deadline. - Prove every old `prepared` row remains
payable/finalizable exactly as before deployment; every old
active/paused/finalized row retains its funding/release history. -
Backfill and enforcement must be deploy-ordered so no old writer can
insert rows violating the new constraints. - Destructive External
Product table drops occur only after creative backfill and consumer
cutover are independently verified.

### B.12 Creative/media cardinality and ownership must be explicit

The document says at least one media item, but does not define whether
multiple images/videos can be attached or the exact per-campaign limits.
Do not invent a new limit.

Before implementation: - Inspect the existing External Product media
cardinality and reuse it unless the Owner approves a change. - Define
whether mixed image/video is allowed, ordering semantics, and whether
the first item is the primary preview. - Every media row must be owned
by exactly one campaign creative; storage-key uniqueness and attach-once
behavior must remain enforced. - Delivery hydration must use only the
campaign creative/media rows, not client-supplied URLs or stale External
Product rows. - Preserve the already-approved file size, dimensions,
duration, and server-side validation limits.

### B.13 Object-name length and destination URL policy cannot be silently inferred

The proposed 60-rune object-name limit is described as a reused
UI/technical bound, but the Owner explicitly approved 60 characters for
headline, not necessarily object identity.

Required: - Do not claim object name has an Owner-approved 60-character
limit unless that was separately approved. - Identify the actual
existing server-side bound and either reuse it with its provenance or
define a conservative technical validation explicitly. - Destination URL
rules must be authoritative server-side: scheme, normalization,
malformed URL rejection, unsafe destinations, redirect behavior, and
what is displayed to Admin/seller. - Do not add an unapproved domain
allowlist or new creative policy by inference.

## C. CTA fixed-enum implementation contract

The exact values must be decided before implementation. The
specification must define: - stable machine values; - localized
seller/Admin labels; - a single backend validation authority; -
analytics mapping; - behavior for unknown historical values (fail closed
for creation; safe display for legacy rows).

Do not store localized display strings in the database.

## D. Additional acceptance gates before design lock

Add these to the existing proof suite: 1. Notification event producer
and delivery proof for submit/approve/reject, including duplicate outbox
delivery. 2. Video processing-not-ready, poster-before-remux, and
final-byte validation tests. 3. Approval transaction rollback at each
money/history/outbox write boundary. 4. Concurrent approval,
approval-vs-cancel, and approval-vs-credit-spend tests. 5. Submission
idempotency retry after response loss. 6. Approval-time product/creative
ineligibility leaves pending review and creates no money. 7. Prepared
creative invalidation blocks payment; restore does not auto-activate. 8.
Review history correctly attributes seller/admin/system actors. 9.
Legacy implicit-approval backfill preserves all existing funding and
billing facts. 10. No active backend/mobile delivery consumer reads
`external_products` after cutover. 11. External creative target identity
is consistently `external_creative` across producer, injector,
ticket/evidence, API, and mobile DTO. 12. Multi-media cardinality,
primary preview, and object-name/URL validation rules are explicit. 13.
Fully credit-funded approval atomically posts the credit allocation and
activates exactly once. 14. No pending-review auto-expiry; seller
cancellation frees the slot and creates no financial entry.

## E. Design-lock status

**Not yet ready for implementation.** Owner decisions are now resolved
for CTA mode, full-credit activation, pending-review aging, and
notification infrastructure. The exact CTA enum members still need to be
written into the API/domain contract. The design corrections in §B are
mandatory, especially the notification producer, final-video readiness,
funding-column consistency, approval transaction/lock order, submission
idempotency, prepared creative invalidation, and legacy backfill.

Implementation remains prohibited until the revised specification
incorporates these corrections and receives explicit Owner approval.

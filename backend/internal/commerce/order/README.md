# 📋 ORDER LIFECYCLE AUDIT - QUICK REFERENCE

**Last Updated:** 2026-04-22  
**Audit Status:** ✅ COMPLETE

---

## 🎯 KEY FINDINGS

### ✅ GOOD NEWS
- **NO MONEY LEAKS DETECTED** - Financial safety confirmed
- Strong defense-in-depth architecture (4 layers of protection)
- Clear state machine with proper validation
- Financial authority properly delegated to Finance Ledger

### 🔴 CRITICAL ISSUE (Fix Required)
**Payment Expiry Logic Inconsistency**
- Worker uses `created_at + 30 min` (hardcoded)
- Order uses `PaymentExpiresAt` (dynamic)
- **Risk:** Premature or delayed expiry
- **Fix:** Change worker to use `payment_expires_at <= NOW()`

### 🟡 WARNINGS (Monitor & Improve)
1. Auto-complete race condition (mitigated but not eliminated)
2. Idempotency table growth (no cleanup mechanism)
3. Shipping proof immutability (mostly protected)

---

## 🔄 ORDER STATE MACHINE

### Status Flow
```
pending_payment ──→ paid ──→ shipped ──→ completed
       │              │          │
       ├─→ cancelled  ├─→ refunded
       └─→ expired    └─→ cancelled_timeout
```

There is no `delivered` state. It was an unreachable internal checkpoint and is
purged end-to-end (migration 000194): the buyer's acceptance goes
`shipped → completed` directly.

### Terminal States
- `completed`, `cancelled`, `cancelled_timeout`, `refunded`, `partially_refunded`, `expired`

### Critical Business Rules
- **Auto-complete timer starts at:** `shipped`
- **Duration:** 5 days from shipped
- **Extension:** +3 days (buyer can extend once, in last 24 hours)
- **Resolution:** An active resolution case blocks completion and auto-release

### SELLER EARNINGS FINALITY — CANONICAL BUSINESS RULE (Owner decision, final)

- **Escrow release is final.** Once escrow flips `holding → released` and funds
  land in the seller's `SELLER_PAYABLE`, the earnings are FINAL.
- **No post-release refund.** No refund after release may pull funds back from
  `SELLER_PAYABLE`. No automatic reversal of seller earnings or platform
  commission is allowed on buyer complaints after release.
- **No silent recovery.** No recovery design may quietly take released seller
  earnings back. `RecordRefundReversal` with `AfterRelease=true`,
  `ErrSellerPayableInsufficient`, and the `after_release` ledger phase are
  PARKED mechanics: production entry points
  (`RefundService.HandleGatewayRefundAck`,
  `reconcileSucceededResolutionRefund`) reject post-release
  acknowledgements fail-closed, so the branch is unreachable by policy.
  Do not wire new callers to it.
- **Refund eligibility ends at release.** The buyer's refund/escalation window
  is open only while the order is `SHIPPED` and before `auto_release_at`
  (`Order.IsRefundWindowOpen`). The 5-day protection (extendable once by 3
  days, see below) is the full window. Pressing "Terima Barang" is final
  acceptance. After release the transaction is final.
- **Buyer protection before release (5 + 3 days).**
  1. The timer starts when the seller ships with valid proof
     (`MarkShipped`: `auto_release_at = now + 5 days`). It does NOT wait for
     delivery confirmation.
  2. The buyer has 5 days to confirm receipt.
  3. If the buyer has not confirmed, they may extend once by 3 days — only
     within the last 24 hours before the deadline (anti-abuse), via
     `ExtendConfirmationPeriod`.
  4. During the whole protection period the buyer may file a complaint/refund,
     and an active resolution case blocks completion and auto-release.
  5. "Terima Barang" = consent to settle; escrow releases to the seller.
  6. After release, no refund path reopens the transaction.

---

## 📊 AUDIT SCORECARD

| Category | Score | Notes |
|----------|-------|-------|
| State Consistency | A- | Minor race condition risks |
| Money Safety | A+ | No leaks detected, proper blocking |
| Architecture | A | Clear separation of concerns |
| Testing | B+ | Good coverage, missing race condition tests |
| Observability | B | Basic logging, needs metrics/alerts |
| **Overall** | **A-** | Strong architecture with room for improvement |

---

## 🚀 IMMEDIATE ACTIONS REQUIRED

### Week 1: Critical Fix
```go
// File: backend/internal/worker/order_payment_timeout_worker.go:233
// BEFORE:
WHERE status = 'pending'
  AND created_at <= NOW() - INTERVAL '30 minutes'

// AFTER:
WHERE status = 'pending'
  AND payment_expires_at <= NOW()
```

**Estimated Time:** 1-2 hours  
**Risk:** LOW (backward compatible)  
**Impact:** HIGH (prevents state inconsistency)

---

## 🔍 QUICK REFERENCE DIAGRAMS

### Order Status Flow
```
┌──────────────────────────────────────────────────────┐
│ Order Lifecycle                                      │
├──────────────────────────────────────────────────────┤
│                                                      │
│  pending                                            │
│    ├─→ paid (payment confirmed)                     │
│    ├─→ cancelled (buyer cancel)                     │
│    └─→ expired (payment timeout)                    │
│                                                      │
│  paid                                               │
│    ├─→ shipped (seller ships) [TIMER STARTS]        │
│    ├─→ refunded (buyer refund)                      │
│    └─→ cancelled_timeout (shipment deadline)        │
│                                                      │
│  shipped [TIMER: 5 days]                            │
│    ├─→ completed (buyer "Terima Barang" / timer)    │
│    ├─→ refunded (refund)                            │
│    └─→ partially_refunded (partial refund)          │
│                                                      │
└──────────────────────────────────────────────────────┘
```

### Escrow Status Flow
```
┌──────────────────────────────────────────────────────┐
│ Escrow Status (Financial Authority: Finance Ledger)   │
├──────────────────────────────────────────────────────┤
│                                                      │
│  none (no escrow held)                              │
│    └─→ holding (payment confirmed)                  │
│           ├─→ released (order completed)            │
│           └─→ refunded (order refunded)             │
│                                                      │
│  Resolution cases do NOT freeze escrow. An active resolution case  │
│  (resolution_cases.closed_at IS NULL) blocks completion and          │
│  auto-release; the escrow flips only when the outcome settles        │
│  (release or gateway refund).                                        │
│                                                      │
└──────────────────────────────────────────────────────┘
```

---

## 🛡️ SAFETY MECHANISMS

### Defense in Depth (4 Layers)

```
LAYER 1: Database Query
  ├── no active resolution case (auto-complete)
  ├── escrow_status = 'holding' (auto-complete)
  └── FOR UPDATE SKIP LOCKED (workers)

LAYER 2: Entity Guards
  ├── canTransition() validation
  ├── order.Complete() checks resolution guard
  └── order.MarkShipped() validates proof

LAYER 3: Service Layer
  ├── Idempotency checks
  ├── Authorization checks
  └── Account status checks

LAYER 4: Finance Ledger
  ├── Idempotency keys
  ├── Ledger validation
  └── Atomic money movements
```

---

## 💰 MONEY FLOW

### Normal Completion
```
Order Created
  └─ buyer.available_balance: 100,000

Payment Confirmed
  └─ buyer.available_balance: 70,000
  └─ buyer.held_balance: 30,000 ← ESCROW HELD

Order Completed
  └─ buyer.held_balance: 30,000 → 0
  └─ seller.available_balance: 0 → 28,500 (95%)
  └─ platform.revenue: 0 → 1,500 (5%)
```

### Refund
```
Order Refunded
  └─ buyer.held_balance: 30,000 → 0
  └─ buyer.available_balance: 70,000 → 100,000 (FULL REFUND)
  └─ seller.available_balance: 0 (unchanged)
  └─ platform.revenue: 0 (no revenue recognized)
```

---

## 🚨 CRITICAL CODE LOCATIONS

### State Transitions
- **Entity:** `backend/internal/commerce/order/entity/order.go`
- **Service:** `backend/internal/commerce/order/application/order_completion_service.go`

### Workers
- **Auto-Complete:** `backend/internal/worker/order_auto_complete_worker.go`
- **Payment Timeout:** `backend/internal/worker/order_payment_timeout_worker.go`

### Financial Authority
- **Finance Ledger:** `backend/internal/finance/` (financial authority for money)
- **Escrow:** `backend/internal/core/escrow/` (operational authority for hold/release/refund lifecycle)

---

## 📞 SUPPORT

### Questions?
- Review the detailed audit documents
- Check the visual diagrams for complex flows
- Refer to the recommendations document for implementation details

### Need Help?
- Contact the backend team
- Review the code comments in the source files
- Check the integration tests for examples

---

**Remember:** The order domain is a **pricing snapshot only**. The **finance ledger** is the **financial authority for money**, and **escrow** is the **operational authority for the payment hold/release/refund lifecycle**. This architectural decision is critical for maintaining financial consistency.



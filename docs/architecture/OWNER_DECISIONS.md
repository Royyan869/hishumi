# Owner Decisions B-01 to B-20

> **Status:** **OWNER-APPROVED**
>
> **Purpose:** Record the business decisions already discussed and agreed with the Owner. These decisions are authoritative business inputs, not proposals. This document does not implement any decision and does not modify source code, database, migrations, configuration, or deployment.
>
> **Reading rule:** Each section records an Owner-approved business decision and preserves its original wording and rules. Where decisions overlap, cross-references are provided; the repeated rules in each decision remain preserved. Technical implementation mechanisms are not Owner business decisions unless explicitly stated below. Open matters are listed separately in §21.

---

## B-01 — KYC Scope and Seller Authority

- KYC is required when a user's accumulated completed Buy plus current Bid/Buy activity reaches Rp1,000,000 or more, before proceeding with the next Buy or Bid.
- Only completed Buy counts toward permanent accumulation. Losing bids and previous bids do not accumulate permanently.
- The current Bid is checked together with accumulated completed Buy.
- A single Bid of Rp1,000,000 or more triggers KYC immediately.
- This applies to both For Sale and Auction.
- KYC is required for withdrawal.
- Seller registration and marketplace operation do not require KYC.
- KYC does not determine seller authority.
- Seller authority requires an active account, a valid seller profile, and an active subscription within its valid period.
- Seller authority depends on account status, seller profile, and subscription requirements.
- Commerce/Seller owns seller authority business rules.
- Identity owns account and identity information.
- Platform/Capability enforces capabilities but does not own seller authority rules.
- For Sale and Auction use the same seller authority rules at market entry (create, publish, relist, and new market activation).
- An expired subscription prevents creating new For Sale listings, creating new Auctions, relisting, and activating new market exposure.
- An already-active Auction continues to completion after the seller's subscription expires; bids on an active Auction remain allowed when the seller subscription has expired and/or the seller has an active Commerce Restriction, while account suspension/ban and security protections still apply.
- Existing orders and transaction obligations remain completable after subscription expiry.
- Expired sellers retain access to their seller workspace and management of existing obligations.
- Seller profile is created during seller registration; authority becomes active when applicable requirements, including subscription, are satisfied.

**Cross-references:** B-04, B-08, B-11, B-15.

---

## B-02 — KYC Status Semantics

- KYC statuses and their consequences must have explicit business semantics.
- Do not blindly preserve existing status behavior.
- KYC status changes must have reasons and audit records.
- KYC status does not automatically revoke seller authority.
- KYC affects only the defined Buy/Bid threshold, bank account addition eligibility, and withdrawal actions.

**Cross-references:** B-01, B-04, B-08, B-11, B-13, B-15.

---

## B-03 — KYC and NIK Privacy

- KTP and selfie evidence are retained during verification and for 90 days after the final decision, then deleted.
- One NIK is bound to one HiShumi account identity.
- Account deletion does not release the NIK binding; a fingerprint remains to prevent abuse.
- The encrypted original NIK must not be retained forever.
- Key rotation is mandatory.
- Existing NIK data must remain processable during rotation.
- Old encrypted values must be migrated safely to the new key.
- The NIK fingerprint must remain stable across key rotation.

**Cross-references:** B-14.

---

## B-04 — KYC Consequences

- KYC affects Buy/Bid actions when accumulated completed Buy plus the current Bid/Buy reaches Rp1,000,000 or more.
- Only completed Buy accumulates permanently; losing/previous bids do not.
- A single Bid of Rp1,000,000 or more triggers KYC immediately.
- KYC is required for withdrawal.
- KYC status does not automatically remove seller authority.
- Status changes require reasons and audit records.

**Cross-references:** B-01, B-02, B-08, B-13.

---

## B-05 — Bank Account Holder Verification

- Bank account holder name must match the user's KYC legal identity.
- Finance performs manual verification initially.
- A mismatch must be rejected with a clear reason.
- Automated verification may be introduced later.
- Production withdrawal remains locked until provider integration has been verified and approved by the Owner.
- Pilot withdrawal is limited to whitelisted sellers.
- Backend owns the canonical supported bank/e-wallet list and validates bank codes during registration.
- Unsupported methods must not be offered for withdrawal.

**Cross-references:** B-06, B-07, B-08, B-11, B-12, B-13.

---

## B-06 — Bank Account Lifecycle

- Bank accounts are add-only; existing account data cannot be edited.
- Incorrect information requires adding a new account and submitting it for Finance review.
- A seller may delete an account only if it is not used by an active withdrawal.
- Deletion must be rejected while an active withdrawal depends on that account.
- Deleting the default account does not automatically transfer default status.
- The seller must manually select a replacement.
- Pending or rejected accounts cannot be default.
- Deleted or rejected accounts cannot be restored; the seller must apply again and undergo review.

**Cross-references:** B-05, B-07, B-08, B-11, B-14.

---

## B-07 — Review Ownership

- KYC review belongs to Verification.
- Bank account ownership review belongs to Finance.
- These are separate capabilities.
- Cross-domain interactions must use explicit contracts.

**Cross-references:** B-05, B-06, B-13.

---

## B-08 — KYC Changes During Withdrawal

- An approved or in-progress withdrawal continues even if KYC later becomes suspended or revoked.
- KYC restrictions on withdrawals apply only to future withdrawal requests.
- A seller with suspended or revoked KYC cannot add a new bank account or request a new withdrawal.
- Existing approved/in-progress withdrawals continue.
- If the legal name changes, an already approved bank account must undergo Finance review again before future withdrawal.

**Cross-references:** B-01, B-02, B-05, B-06, B-11.

---

## B-09 — Withdrawal Status and Failure Behavior

- Seller-facing withdrawal statuses are:
  - Menunggu diproses
  - Sedang diproses
  - Berhasil
  - Gagal
- Admin and system may use more detailed operational states.
- Failed withdrawal returns the money to the seller's available balance.
- Retry must never cause duplicate debit or refund.
- Ledger balances must remain accurate.

**Cross-references:** B-06, B-10, B-11, B-12, B-13.

---

## B-10 — Withdrawal Amounts and Fees

- Minimum gross withdrawal: Rp10,000.
- Maximum gross withdrawal: Rp50,000,000.
- Minimum net payout: Rp10,000.
- Default fee: Rp5,000, configurable through platform configuration.
- Zero fee is allowed.
- Fee greater than or equal to gross amount is rejected.
- Seller bears the fee.
- Fee is deducted from gross amount.
- Fee is snapshotted and locked when the withdrawal is requested.
- Full gross amount is reserved.
- Settlement satisfies: gross = net + fee.
- Fee is platform revenue.
- Failure restores the full gross amount.
- Retry must not cause duplicate debit or refund.

**Note:** Do not invent additional Owner-approved idempotency rules. Technical idempotency design remains an architecture responsibility.

**Cross-references:** B-08, B-09, B-11, B-12, B-14.

---

## B-11 — KYC Requirement for Bank and Withdrawal

- Approved KYC is required to add a bank account.
- Approved KYC is required to request withdrawal.
- Suspended or revoked KYC prevents new bank account additions and new withdrawal requests.
- Seller registration and marketplace operation do not require KYC.
- Approved/in-progress withdrawals continue despite subsequent KYC changes.

**Cross-references:** B-01, B-05, B-06, B-08, B-12, B-15.

---

## B-12 — Withdrawal Provider Readiness

- Production withdrawal is disabled until provider integration is verified and approved by the Owner.
- Pilot withdrawal is restricted to whitelisted sellers.
- Backend owns and validates the canonical supported bank/e-wallet list.
- Unsupported withdrawal methods are not offered.

**Cross-references:** B-05, B-08, B-09, B-10, B-11.

---

## B-13 — Audit Requirements

Important administrative actions must be auditable, including:

- Actor.
- Action.
- Affected object.
- Timestamp.
- Reason, where relevant.

Audit records must never contain passwords, tokens, original NIK, or full bank account numbers.

**Cross-references:** B-02, B-04, B-05, B-06, B-07, B-09, B-11, B-14, B-16, B-19, B-20.

---

## B-14 — Identity and Sensitive Data Ownership

- One NIK is bound to one HiShumi account identity.
- Account deletion does not release the NIK binding.
- NIK fingerprint remains to prevent abuse.
- Encrypted original NIK is not retained indefinitely.
- Bank account numbers are encrypted in the database.
- Access to original bank numbers is restricted by role and business need.
- General seller UI and API responses expose only masked bank numbers.
- Withdrawal bank snapshots are encrypted.
- Active bank account information is retained while operationally needed.
- Historical snapshots and financial records are retained for audit and financial record requirements.
- Original bank number must eventually be deleted or anonymized after its retention period.
- Exact numeric retention period for bank data and snapshots has not yet been decided.
- Terms acceptance records are owned by Identity.
- Terms content and version management are owned by Platform.
- Acceptance records include version and timestamp.
- Address belongs to Identity; Commerce consumes it through explicit contracts for transactions, shipping, and marketplace needs.
- `user_verifications.status` is the KYC source of truth.
- `user_profiles.is_verified` is not KYC authority and may only be removed after all consumers are checked.
- `user_capabilities.resource_id` and `expires_at` are not part of the active capability contract.
- Capability grants are general action-level grants without object scope or expiry semantics.
- Remove these legacy fields only after dependency and migration checks.

**Cross-references:** B-03, B-05, B-06, B-08, B-10, B-13, B-16, B-17, B-18.

---

## B-15 — KYC and Marketplace Authority

- KYC is not a prerequisite for seller registration or marketplace operation.
- Seller authority requires an active account, a valid seller profile, and an active subscription within its valid period.
- Seller authority is determined by account status, seller profile, and subscription.
- KYC controls only the Buy/Bid threshold, bank account addition eligibility, and withdrawal actions.
- Only completed Buy counts toward permanent KYC accumulation; the current Bid is evaluated against that accumulation and does not add to it. Losing/previous bids do not accumulate.
- Commerce/Seller owns seller authority rules; Platform/Capability enforces them.
- Expired subscription prevents creating new For Sale listings, creating new Auctions, relisting, and activating new market exposure.
- An already-active Auction continues to completion after the seller's subscription expires; bids on an active Auction remain allowed when the seller subscription has expired and/or the seller has an active Commerce Restriction, while account suspension/ban and security protections still apply.
- Existing orders and transaction obligations remain completable after subscription expiry.
- Expired sellers retain access to their seller workspace and management of existing obligations.

**Cross-references:** B-01, B-04, B-11.

---

## B-16 — Account Status Ownership

- Identity owns the complete lifecycle of `users.account_status`.
- Admin and Moderation must request account status changes through an Identity contract.
- Governance/Moderation owns policy and reason definitions.
- Identity owns the actual state transitions.
- Workers must not write account status outside the Identity contract.

**Cross-references:** B-13, B-17, B-19, B-20.

---

## B-17 — Role and Capability Ownership

- Identity owns user roles.
- Canonical roles are only `user` and `admin`.
- Backend is the source of truth.
- Platform/Governance owns capability catalog and capability grants.
- Admin role does not automatically grant every capability.
- Mobile must not treat legacy role aliases as active roles.
- Remove legacy alias parsing only after consumer and data compatibility checks.
- Do not invent roles merely to preserve legacy behavior.

**Cross-references:** B-13, B-14, B-16, B-18, B-19, B-20.

---

## B-18 — Terms, Address, and Identity Data Contracts

- Identity records terms acceptance.
- Platform manages terms content and version.
- Acceptance records contain version and timestamp.
- Identity owns user address data.
- Commerce consumes address through explicit contracts.
- KYC source of truth is `user_verifications.status`.
- `user_profiles.is_verified` is not KYC authority.
- Legacy capability fields `resource_id` and `expires_at` are outside the active contract and may be removed after dependency checks.

**Cross-references:** B-01, B-14, B-16, B-17.

---

## B-19 — Events, Notifications, and Internal Contracts

- Important state transitions must emit reliable events.
- User notifications are required for important KYC, bank, withdrawal, account restriction/restoration, and transaction activity.
- Admin notifications are required for actionable tasks.
- Internal retries, workers, and reconciliation must not create user notifications.
- Bank rejection requires a reason and audit record.
- FCM, realtime, session eviction, and outbox behavior must have formal documented cross-domain contracts.
- Identity owns account status and session-change contracts.
- Other domains must use those contracts rather than bypassing Identity.

**Cross-references:** B-13, B-16, B-17, B-20.

---

## B-20 — Security and Session Boundaries

- `SystemCallerID` is permitted only for legitimate internal operations.
- Its use must be restricted and auditable.
- It must not be used to bypass security checks.
- Mobile self-deactivation uses `DELETE /users/me`.
- The old `/users/:id/deactivate` route should not be retained if unnecessary.
- Admin sessions must support refresh, logout, and backend revocation.
- Admin authentication must not rely solely on a locally stored access token.

**Cross-references:** B-13, B-16, B-17, B-19.

---

## 21. Unresolved Matters and Technical Boundaries

### 21.1 Unresolved business matter

- **Bank data and snapshot retention period:** The exact numeric retention period for bank data and snapshots has not yet been decided (B-14). This remains unresolved and is not supplied by this document.

### 21.2 Technical implementation matters explicitly left to architecture

- **Withdrawal idempotency design:** Do not invent additional Owner-approved idempotency rules. Technical idempotency design remains an architecture responsibility (B-10). The Owner-approved retry invariants remain those stated in B-09 and B-10: retry must never cause duplicate debit or refund, and failure restores the full gross amount.
- **Legacy field removal:** Removal of legacy fields is conditioned on the checks stated in the Owner decisions and remains an implementation concern, not a new business decision (B-14, B-17, B-18).

This section does not add, remove, or reinterpret any Owner decision.

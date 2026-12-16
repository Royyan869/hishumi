# Promotion Cutover — Freeze/Unfreeze Operator Runbook

Companion to `freeze-bootstrap v1` (`freeze-bootstrap-v1.sql` in this directory).
Design: Promotion write-freeze & transaction drain (advisory shared/exclusive).
Audience: cutover operator. All commands run with a superuser-or-owner psql
session against the target database unless stated otherwise.

Conventions: `APP_DSN` = application database. Every phase ends with recorded
evidence (who / when / exact output). Any STOP gate fails the cutover; do not
proceed past a red gate.

---

## 0. Bootstrap (once per environment, before guard-release rollout)

Apply the standalone artifact (NOT via `go run ./cmd/migrate`):

```sh
psql "$APP_DSN" -v ON_ERROR_STOP=1 -f ops/promotion-cutover/freeze-bootstrap-v1.sql
```

Verify (all three must hold; record output):

```sql
SELECT to_regclass('public.promotion_cutover_freeze') AS tbl;
SELECT column_name, data_type, is_nullable
  FROM information_schema.columns
 WHERE table_schema = 'public' AND table_name = 'promotion_cutover_freeze'
 ORDER BY ordinal_position;
SELECT id, frozen, generation, frozen_at, frozen_by, reason, updated_at
  FROM public.promotion_cutover_freeze;
-- Expected: one row id=1, frozen=false, generation=0.
```

STOP if: table missing, column set differs, zero rows, or more than one row.

## 1. Old-writer exclusion (L1–L3, two checkpoints)

Deny-list for the window (verify none running; forbid starts):
`seed`, `seed-demo`, `dev-reset-data`, `corpus_driver`, `bootstrap-admin`,
all test harnesses, ad-hoc writers, CI deploy pipeline (locked), cron/scheduler
jobs touching the database.

- **L1 orchestrator attestation:** all `core_server` replicas at release N
  (image digest N, old ReplicaSets scaled to 0). Snapshot pod-IP inventory S.
  Any non-N replica = STOP.
- **L2 session reconciliation:** every backend with
  `datname = current AND usename IN (app roles)` satisfies
  `client_addr ∈ (S ∪ {migrate-job, operator})`. Unmapped backend = STOP.
  (`application_name` is not set by any binary and the `/health` version
  string is static — neither identifies a build; identity comes from L1
  digest→pod mapping cross-joined to `client_addr`.)
- **L3 resurrection prevention:** deploy pipeline locked; crons suspended or
  audited absent; no seed/migrate job in flight (no active DDL, ledger
  quiescent).

`pg_stat_activity` criteria before freeze (re-run at both checkpoints):

```sql
-- C1: allowlist (replace placeholders; empty result required)
SELECT pid, usename, client_addr, state, xact_start, left(query, 120)
  FROM pg_stat_activity
 WHERE datname = current_database()
   AND usename IN ('hishumi')
   AND NOT (client_addr = ANY ($ALLOWED_IPS));
-- C2: quiescence (empty result required; run after traffic park + grace)
SELECT pid, state, xact_start, left(query, 120)
  FROM pg_stat_activity
 WHERE datname = current_database()
   AND xact_start IS NOT NULL
   AND pid <> pg_backend_pid();
-- C3: locks (empty result required)
SELECT l.pid, l.mode, c.relname
  FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
 WHERE c.relnamespace = 'public'::regnamespace
   AND c.relname LIKE 'promotion\_%' ESCAPE '\'
   AND l.granted
   AND l.pid <> pg_backend_pid();
```

`C1`–`C3` pass at checkpoint A (pre-freeze) and checkpoint B (pre-migrate).
Any delta = STOP. "No active transactions" alone is never sufficient proof.

## 2. Freeze

Park ingress write traffic first (promotion routes minimum). Then, one tx:

```sql
BEGIN;
SET LOCAL lock_timeout = '5min';
SELECT pg_advisory_xact_lock(hashtextextended('promotion_cutover_freeze', 0));
UPDATE public.promotion_cutover_freeze
   SET frozen = true,
       generation = generation + 1,
       frozen_at = clock_timestamp(),
       frozen_by = NULL,              -- operator uuid when available
       reason = 'promotion cutover window',
       updated_at = clock_timestamp()
 WHERE id = 1;
COMMIT;
```

Semantics: the exclusive lock request waits until every writer holding a
shared lock finishes (drain by lock wait). `lock_timeout` expiry = a stuck
writer exists: inspect `pg_stat_activity`, never kill blindly, retry.
Lock release: transaction-scoped — the exclusive lock is held only for this
tx and is released at COMMIT. Writers arriving afterwards acquire shared
locks freely but then read `frozen=true` and roll back with
`409 PROMOTION_WRITE_FROZEN` (zero writes).

Drain proof (record generation G and watermark T = frozen_at):

```sql
SELECT id, frozen, generation, frozen_at FROM public.promotion_cutover_freeze;
-- plus zero-rows-newer-than-T over every promotion table
-- (contracts/targets/creatives/assets/associations/geographies/review-history/
--  tickets/QVI/promotion billing/ledger promotion keys), e.g.:
SELECT COUNT(*) FROM promotion_contracts WHERE created_at > :T OR updated_at > :T;
-- (repeat per table; all must be 0)
```

Payment-status flips by PaymentExpiryWorker during/after T are expected and
excluded (clock truth, not Promotion mutation); attribute them via the
pre-freeze snapshot of pending billing payments.

## 3. Migrate

```sh
go run ./cmd/migrate   # from backend/
```

`000211` asserts the freeze authority exists and `frozen=true`, holds the
exclusive advisory lock for its file transaction, then backfills. Any error
(including the freeze asserts) rolls the whole file back; `schema_migrations`
is untouched for 211. Failure = STOP, resolve, re-run (safe: 211 unrecorded).

## 4. Verify, switch, reopen

1. Verify counts, funding/billing/deadline continuity, enums, ticket
   invalidation per the cutover evidence list. Mismatch = STOP.
2. Deploy the switch release; health + schema-version check. Failure = STOP
   (keep the delivery gate off; unfreeze only to restore service).
3. Unfreeze (exclusive lock again, then verify readback):

```sql
BEGIN;
SET LOCAL lock_timeout = '5min';
SELECT pg_advisory_xact_lock(hashtextextended('promotion_cutover_freeze', 0));
UPDATE public.promotion_cutover_freeze
   SET frozen = false,
       generation = generation + 1,
       frozen_at = NULL,
       frozen_by = NULL,
       reason = 'cutover complete',
       updated_at = clock_timestamp()
 WHERE id = 1;
COMMIT;
SELECT id, frozen, generation FROM public.promotion_cutover_freeze;
-- Expected: frozen=false, generation advanced by exactly one.
```

4. Re-enable the delivery gate (separate authority, after unfreeze),
   reopen traffic, restart PromotionFinalizationWorker.
5. Post-window: discovery + durable-failed webhook events settle frozen-window
   settlements; expiry finalization resumes normally.

## STOP gates (summary)

S1 non-N replica or unmapped DB session · S2 open writer tx after park ·
S3 freeze `lock_timeout` · S4 drain rows newer than T · S5 migration/211
assert failure · S6 verification mismatch · S7 unfreeze before verification
recorded. Accidental freeze: single unfreeze tx restores service; cutover
aborted; evidence logged.

## Appendix — local data reset

`dev-reset-data --execute` classifies `promotion_cutover_freeze` as domain
data and wipes it (like the other promotion tables). After any reset the
freeze authority is absent by design (fail-closed: writers refuse with
`PROMOTION_FREEZE_UNAVAILABLE`), so re-apply `freeze-bootstrap v1`
(§0) before running the backend or tests against that database.

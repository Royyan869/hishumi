-- freeze-bootstrap v1 — Promotion cutover freeze authority (STANDALONE OPERATOR ARTIFACT)
--
-- This file is the SINGLE source of the freeze authority DDL. It is NOT a
-- numbered migration and MUST NOT be executed by the migration runner
-- (pkg/migration). The operator applies it manually (psql) BEFORE the guard
-- release rollout and BEFORE any cutover freeze.
--
-- Canonical key (must match cutover.AdvisoryLockKey in backend code):
--   pg_advisory_xact_lock_shared(hashtextextended('promotion_cutover_freeze', 0))  -- writers
--   pg_advisory_xact_lock(hashtextextended('promotion_cutover_freeze', 0))         -- freeze / migration (exclusive)
--
-- Safety contract:
--   - Idempotent: safe to re-run. Never overwrites an existing row and never
--     flips frozen back to false (ON CONFLICT DO NOTHING only).
--   - Never run inside a migration file: if a migration precondition fails,
--     the whole migration transaction rolls back, which would undo this DDL.
--   - Migration 000211 contains NO freeze DDL; it only asserts this table and
--     row exist and that frozen = true.

CREATE TABLE IF NOT EXISTS public.promotion_cutover_freeze (
    id         smallint PRIMARY KEY CHECK (id = 1),
    frozen     boolean  NOT NULL DEFAULT false,
    generation bigint   NOT NULL DEFAULT 0,
    frozen_at  timestamptz,
    frozen_by  uuid,
    reason     text,
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

INSERT INTO public.promotion_cutover_freeze (id, frozen, generation, updated_at)
VALUES (1, false, 0, clock_timestamp())
ON CONFLICT (id) DO NOTHING;

-- 000003: Canonical Terms acceptance ledger (Batch 3A).
--
-- The Flutter checkbox is NOT the acceptance authority. The backend is the
-- single authority: acceptance is recorded here, in the same transaction
-- that creates the user, with a server-generated timestamp.
--
-- Design (one authority, history-preserving):
--   - One row per (user, doc_type, doc_version). Re-accepting the same
--     version is an idempotent no-op (UNIQUE + ON CONFLICT DO NOTHING);
--     a newer version adds a new row, so prior versions are never
--     overwritten without a trace.
--   - accepted_at defaults to NOW(): the server clock is the timestamp
--     authority. The exchange DTO carries no timestamp field, so clients
--     cannot manipulate it.
--   - The active Terms version is fail-safe: platform_configs key
--     `terms_active_version`. A NULL/empty value means NO active version
--     is approved yet — enforcement stays dormant (registration proceeds,
--     acceptance is recorded only as best-effort history). Enforcement
--     activates only after the Owner approves the Terms and sets this key
--     to the approved version string.
--   - No device/IP columns: no technical or privacy basis for them.

CREATE TABLE IF NOT EXISTS public.terms_acceptances (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    doc_type text DEFAULT 'terms' NOT NULL,
    doc_version text NOT NULL,
    accepted_at timestamptz DEFAULT NOW() NOT NULL,
    created_at timestamptz DEFAULT NOW() NOT NULL,
    CONSTRAINT terms_acceptances_doc_type_check CHECK ((doc_type = 'terms')),
    CONSTRAINT terms_acceptances_version_check CHECK (((doc_version <> '') AND (length(doc_version) <= 64))),
    CONSTRAINT terms_acceptances_pkey PRIMARY KEY (id),
    CONSTRAINT terms_acceptances_user_version_key UNIQUE (user_id, doc_type, doc_version)
);

ALTER TABLE ONLY public.terms_acceptances
    ADD CONSTRAINT terms_acceptances_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);

CREATE INDEX IF NOT EXISTS idx_terms_acceptances_user_id ON public.terms_acceptances USING btree (user_id);

-- Dormant seed: no active Terms version approved yet. Enforcement activates
-- only when this key is set to the Owner-approved version string.
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at)
VALUES ('terms_active_version', NULL, NULL, NULL, EXTRACT(EPOCH FROM NOW())::BIGINT)
ON CONFLICT (key) DO NOTHING;

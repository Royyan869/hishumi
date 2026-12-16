-- Batch 2 (KYC convergence): drop legacy KYC boolean authority columns.
-- Canonical KYC authority is user_verifications.status plus
-- verified_nik_bindings.fingerprint. These four users.* columns were
-- write-plumbed but never read by any gate; all readers and the API
-- contract were migrated off them first. Forward-only, no down file.
ALTER TABLE public.users DROP COLUMN IF EXISTS is_id_verified;
ALTER TABLE public.users DROP COLUMN IF EXISTS is_farm_verified;
ALTER TABLE public.users DROP COLUMN IF EXISTS id_verified_at;
ALTER TABLE public.users DROP COLUMN IF EXISTS farm_verified_at;

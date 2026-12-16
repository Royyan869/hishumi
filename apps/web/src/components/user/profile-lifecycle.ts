import type { PublicUserProfile } from '@/types/user';

/**
 * Canonical 3-state public lifecycle — the SINGLE derivation for the public
 * profile surface. Mirrors the mobile authority
 * (apps/mobile/lib/shared/governance/content_lifecycle.dart).
 *
 * PUBLIC LIFECYCLE IS 3-STATE: active | unavailable | removed. The mapping is
 * DEFENSIVE — even though the backend already coarsens, the surface re-coarsens
 * so an unexpected wire value cannot render as a fully active identity.
 *
 * Pure module (no React/Next) so it can be unit-tested directly.
 */
export type PublicLifecycle = 'active' | 'unavailable' | 'removed';

function clean(value: string | null | undefined): string | null {
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : null;
}

/**
 * Parse the wire lifecycle string into the canonical 3-state vocabulary.
 * FAILS CLOSED: null / empty / unknown → "unavailable", so an unrecognised
 * value degrades the surface instead of silently rendering it as active.
 */
export function parsePublicLifecycle(raw: string | null | undefined): PublicLifecycle {
  switch ((raw ?? '').trim().toLowerCase()) {
    case 'active':
      return 'active';
    case 'removed':
    case 'deleted':
    case 'banned':
      return 'removed';
    default:
      return 'unavailable';
  }
}

/**
 * User-facing redaction label for a degraded identity; null when the identity
 * is active (the caller renders the real identity instead).
 *   removed     → "Pengguna dihapus"
 *   unavailable → "Pengguna tidak tersedia"
 */
export function lifecycleRedactionLabel(lifecycle: PublicLifecycle): string | null {
  if (lifecycle === 'removed') return 'Pengguna dihapus';
  if (lifecycle === 'unavailable') return 'Pengguna tidak tersedia';
  return null;
}

export interface ProfileIdentity {
  lifecycle: PublicLifecycle;
  /** True when the surface must render the redacted tombstone, not real identity. */
  degraded: boolean;
  /** Store name when present, else @handle, else the redaction label. */
  primary: string;
  /** @handle, present only when a store name owns the primary line. */
  secondary: string | null;
}

/**
 * The ONE identity pairing rule (mirrors mobile `SellerIdentityData`): the
 * store name is primary and the @handle is secondary; a user without a store
 * shows only the @handle. A degraded identity renders the redaction label
 * instead of the username — the account id is never shown as identity.
 */
export function resolveProfileIdentity(profile: PublicUserProfile): ProfileIdentity {
  const lifecycle = parsePublicLifecycle(profile.identity?.lifecycle);
  const label = lifecycleRedactionLabel(lifecycle);
  if (label) {
    return { lifecycle, degraded: true, primary: label, secondary: null };
  }
  const username = clean(profile.username);
  const handle = username ? `@${username}` : null;
  const storeName = clean(profile.store_name);
  return {
    lifecycle,
    degraded: false,
    primary: storeName ?? handle ?? 'Profil HiShumi',
    secondary: storeName ? handle : null,
  };
}

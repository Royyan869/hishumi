/**
 * Canonical origin authority for HiShumi Web.
 *
 * S-1 Owner decision (FINAL): the sole production canonical origin is the
 * HTTPS apex domain below — no `www`, no Railway/localhost/preview host may
 * ever become the production canonical, and the origin value itself carries
 * no trailing slash.
 */
export const PRODUCTION_ORIGIN = 'https://hishumi.com';

/** Minimal env shape the resolver reads (defaults to `process.env`). */
export interface SiteUrlEnv {
  NEXT_PUBLIC_SITE_URL?: string | undefined;
  NODE_ENV?: string | undefined;
}

/**
 * Resolve the site origin used for `metadataBase` in the root layout.
 * Every canonical URL and `og:url` is emitted as a relative path, so this
 * single value determines the absolute origin of all of them.
 *
 * - Production (`NODE_ENV=production`, which also covers preview/staging
 *   builds): always the canonical apex. The env value is intentionally
 *   ignored so a preview host can never leak into canonical output.
 * - Non-production (`next dev`, tests): honor an explicit
 *   `NEXT_PUBLIC_SITE_URL` (e.g. `http://localhost:3000`) for local work;
 *   fall back to the canonical apex when unset.
 *
 * Trailing slashes are stripped so the origin never carries one.
 */
export function resolveSiteUrl(env: SiteUrlEnv = process.env): string {
  if (env.NODE_ENV === 'production') {
    return PRODUCTION_ORIGIN;
  }
  const raw = env.NEXT_PUBLIC_SITE_URL?.trim().replace(/\/+$/, '');
  return raw && raw.length > 0 ? raw : PRODUCTION_ORIGIN;
}

/**
 * Brand fallback social image (S-3). The square emblem is the only brand
 * asset suitable as a universal share image: the wordmark is a wide lockup
 * and the profile cover is a section backdrop, neither reads as a share card.
 * No product photo or avatar is ever used as a universal fallback.
 */
export const FALLBACK_SOCIAL_IMAGE_PATH = '/app_logo.png';

/** Absolute URL of the brand fallback social image. */
export function fallbackSocialImage(): string {
  return `${resolveSiteUrl()}${FALLBACK_SOCIAL_IMAGE_PATH}`;
}

/**
 * Normalize a backend-provided media URL into an absolute HTTPS social image
 * URL, or return null when there is nothing publishable (so callers use the
 * brand fallback).
 *
 * - Absolute `https` URLs are kept as-is (backend CDN contract untouched).
 * - Absolute `http` URLs are REJECTED (downgrade risk): null, never published.
 * - Protocol-relative URLs are upgraded to `https:`.
 * - Root-relative paths are resolved against the same canonical authority
 *   (`resolveSiteUrl()` — never a second domain source).
 * - Anything else (bare relative paths, empty values, unsupported schemes)
 *   returns null rather than fabricating a URL that may not exist.
 */
export function toAbsoluteSocialImage(value: string | null | undefined): string | null {
  const trimmed = value?.trim();
  if (!trimmed) return null;
  if (/^https:\/\//i.test(trimmed)) return trimmed;
  if (trimmed.startsWith('//')) return `https:${trimmed}`;
  if (trimmed.startsWith('/')) return `${resolveSiteUrl()}${trimmed}`;
  return null;
}

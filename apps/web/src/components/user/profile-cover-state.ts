/**
 * Canonical public-profile cover state.
 *
 * - `present`  — an uploaded cover URL is available.
 * - `missing`  — the backend confirmed there is no uploaded cover.
 * - `redacted` — the viewed identity is degraded; the backend suppresses all
 *                media. This is NOT a confirmed absence of a cover.
 *
 * `loading` does not exist on the web profile surface: the profile read is
 * server-rendered before this state is resolved. Image-download loading is a
 * rendering detail handled inside the cover component.
 */
export type ProfileCoverState = 'present' | 'missing' | 'redacted';

/**
 * Resolve the canonical cover state from the public profile projection.
 *
 * Redaction wins over the URL: a degraded identity never exposes cover media,
 * even if the wire unexpectedly carried a URL.
 */
export function resolveProfileCoverState({
  degraded,
  coverUrl,
}: {
  degraded: boolean;
  coverUrl: string | null;
}): ProfileCoverState {
  if (degraded) return 'redacted';
  return coverUrl ? 'present' : 'missing';
}

/**
 * Whether the exact current cover URL has failed to load.
 *
 * Keying on the exact URL means a stale failure can never mark a newer URL as
 * failed, and a new URL automatically retries without an effect or remount.
 */
export function isCoverImageFailed(
  failedUrl: string | null,
  coverUrl: string | null,
): boolean {
  return coverUrl != null && failedUrl === coverUrl;
}

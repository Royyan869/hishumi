'use client';

import { useState } from 'react';
import {
  isCoverImageFailed,
  type ProfileCoverState,
} from '@/components/user/profile-cover-state';

const DEFAULT_COVER_SRC = '/cover_profile.png';

function DefaultCover() {
  return (
    <img
      src={DEFAULT_COVER_SRC}
      alt=""
      loading="eager"
      decoding="async"
      className="absolute inset-0 h-full w-full object-cover object-center"
    />
  );
}

function CoverError() {
  return (
    <div className="absolute inset-0 flex items-center justify-center bg-surface-variant px-4 text-center text-xs text-ink-variant">
      Foto sampul tidak dapat dimuat
    </div>
  );
}

/**
 * Canonical public-profile cover renderer.
 *
 * State contract:
 * - `missing` / `redacted` -> the official default cover. A redacted identity
 *   has backend-suppressed media, not a confirmed absence; the default is the
 *   established public placeholder for that unavailable cover.
 * - `present` -> a neutral surface is painted while the browser loads the
 *   image; the uploaded cover paints over it on success.
 * - image error -> an explicit neutral error surface (never the default).
 *
 * The default cover is never painted behind an uploaded cover, so a rerender
 * cannot flash it over an existing cover.
 */
export function ProfileCover({
  state,
  coverUrl,
}: {
  state: ProfileCoverState;
  coverUrl: string | null;
}) {
  // Track the exact URL that failed so a new cover URL automatically retries.
  const [failedUrl, setFailedUrl] = useState<string | null>(null);

  if (state === 'missing' || state === 'redacted') {
    return <DefaultCover />;
  }

  // A `present` state without a URL is a programming error. Render an
  // explicit error surface rather than silently falling back to the default.
  if (!coverUrl || isCoverImageFailed(failedUrl, coverUrl)) {
    return <CoverError />;
  }

  return (
    <>
      <div className="absolute inset-0 bg-surface-variant" aria-hidden="true" />
      <img
        src={coverUrl}
        alt=""
        loading="eager"
        decoding="async"
        onError={() => setFailedUrl(coverUrl)}
        className="absolute inset-0 h-full w-full object-cover object-center"
      />
    </>
  );
}

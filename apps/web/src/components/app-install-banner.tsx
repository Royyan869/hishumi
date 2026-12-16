'use client';

import { useSyncExternalStore } from 'react';

const DISMISS_STORAGE_KEY = 'hishumi-app-banner-dismissed';
const DISMISS_EVENT = 'hishumi-banner-dismiss';
let memoryDismissed = false;

// Custom event (NOT the native `storage` event, which never fires on the same
// window) so a local dismiss re-reads the snapshot without setState-in-effect.
function subscribe(onStoreChange: () => void): () => void {
  window.addEventListener(DISMISS_EVENT, onStoreChange);
  return () => window.removeEventListener(DISMISS_EVENT, onStoreChange);
}

function getSnapshot(): boolean {
  try {
    const storedDismissal = window.localStorage.getItem(DISMISS_STORAGE_KEY) === '1';
    memoryDismissed = storedDismissal;
    return storedDismissal;
  } catch {
    // Storage unavailable — retain dismissal for this page lifecycle.
    return memoryDismissed;
  }
}

function getServerSnapshot(): boolean {
  // The SSR render is always the visible banner; the client may hide it after
  // hydration reads localStorage — no hydration mismatch.
  return false;
}

/**
 * Shared app-install banner, mounted ONCE in the root layout so every public
 * page (Home, Post, For Sale, Auction, Profile) carries the same single
 * promotion surface instead of per-page promo cards.
 *
 * Deliberately inert during development (Owner decision, Slice 4C.2B):
 * - the promo button is VISIBLE but DISABLED (real HTML `disabled`);
 * - no store URLs, no placeholder links, no custom scheme, no
 *   `window.location` — the web never claims the app opens;
 * - no install detection (no timers, no user-agent tricks).
 *
 * Dismiss is persisted in `localStorage` and read via `useSyncExternalStore`
 * (server snapshot always false) so SSR stays stable and hydration never
 * mismatches. A storage failure (private mode, blocked storage) degrades to
 * per-load dismissal without breaking the page.
 */
export function AppInstallBanner() {
  const dismissed = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);

  function dismiss() {
    memoryDismissed = true;
    try {
      window.localStorage.setItem(DISMISS_STORAGE_KEY, '1');
    } catch {
      // Storage unavailable — dismissal still applies for this load below.
    }
    window.dispatchEvent(new Event(DISMISS_EVENT));
  }

  if (dismissed) {
    return null;
  }

  return (
    <aside
      aria-label="Promosi aplikasi HiShumi"
      className="border-b border-outline-variant bg-surface-variant"
    >
      <div className="mx-auto flex w-full max-w-content flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-6">
        <div className="flex flex-col gap-0.5">
          <p className="text-sm font-semibold">Gunakan aplikasi HiShumi</p>
          <p className="text-xs text-ink-variant">
            Menawar, membeli, mengobrol, dan interaksi lain tersedia di aplikasi HiShumi. Halaman
            ini hanya untuk membaca.
          </p>
        </div>
        <div className="flex items-center gap-2 sm:shrink-0">
          <button
            type="button"
            disabled
            className="inline-flex h-10 cursor-not-allowed items-center justify-center rounded-button bg-brand-primary px-4 text-sm font-semibold text-white transition disabled:opacity-60"
          >
            Buka aplikasi HiShumi
          </button>
          <button
            type="button"
            onClick={dismiss}
            aria-label="Tutup promosi aplikasi"
            className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-button text-ink-variant transition hover:bg-surface hover:text-ink"
          >
            <svg viewBox="0 0 24 24" width={18} height={18} fill="currentColor" aria-hidden="true">
              <path d="M6.4 5 5 6.4 10.6 12 5 17.6 6.4 19 12 13.4 17.6 19 19 17.6 13.4 12 19 6.4 17.6 5 12 10.6 6.4 5Z" />
            </svg>
          </button>
        </div>
      </div>
    </aside>
  );
}

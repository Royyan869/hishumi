'use client';

import Link from 'next/link';
import { useEffect, useRef, useState } from 'react';
import { quickSearchViewState } from '@/components/search/quick-search-state';
import { QuickSearchResults } from '@/components/search/search-results';
import type { SearchResults } from '@/lib/api';

function SearchIcon() {
  return (
    <svg viewBox="0 0 24 24" width={18} height={18} fill="none" stroke="currentColor" strokeWidth={2} aria-hidden="true">
      <circle cx="10.8" cy="10.8" r="6.8" />
      <path d="m16 16 5 5" />
    </svg>
  );
}

function SearchField({
  value,
  onChange,
  onFocus,
  autoFocus = false,
}: {
  value: string;
  onChange: (value: string) => void;
  onFocus: () => void;
  autoFocus?: boolean;
}) {
  return (
    <form action="/search" method="get" role="search" className="flex h-11 items-center gap-2 rounded-pill border border-outline-variant bg-surface px-3 focus-within:border-brand-primary focus-within:ring-2 focus-within:ring-brand-primary/20">
      <SearchIcon />
      <input
        type="search"
        name="q"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        onFocus={onFocus}
        placeholder="Cari koi, produk, komunitas…"
        aria-label="Cari di HiShumi"
        autoComplete="off"
        autoFocus={autoFocus}
        className="min-w-0 flex-1 bg-transparent text-sm text-ink outline-none placeholder:text-ink-variant"
      />
      <kbd className="hidden rounded border border-outline-variant px-1.5 py-0.5 text-[10px] text-ink-variant lg:inline">Enter</kbd>
    </form>
  );
}

export function SearchLauncher() {
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [results, setResults] = useState<SearchResults | null>(null);
  // Query that produced [results]. A result set is only rendered for the
  // query that produced it, so the previous query's rows can never appear
  // under newer input during the debounce window.
  const [settledQuery, setSettledQuery] = useState('');
  const [loading, setLoading] = useState(false);
  const [requestError, setRequestError] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const trimmed = query.trim();
    if (!open || trimmed.length < 2) {
      setResults(null);
      setSettledQuery('');
      setLoading(false);
      setRequestError(false);
      return undefined;
    }

    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      setLoading(true);
      setRequestError(false);
      try {
        const response = await fetch(`/api/search?q=${encodeURIComponent(trimmed)}`, {
          signal: controller.signal,
          cache: 'no-store',
        });
        if (!response.ok) throw new Error('Search request failed');
        const payload = (await response.json()) as SearchResults;
        if (controller.signal.aborted) return;
        setResults(payload);
        setSettledQuery(trimmed);
      } catch (error) {
        if (!controller.signal.aborted) {
          setResults(null);
          setSettledQuery('');
          setRequestError(true);
        }
      } finally {
        if (!controller.signal.aborted) setLoading(false);
      }
    }, 280);

    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [open, query]);

  useEffect(() => {
    if (!open && !mobileOpen) return undefined;
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setOpen(false);
        setMobileOpen(false);
      }
    }
    function onPointerDown(event: PointerEvent) {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    }
    document.addEventListener('keydown', onKeyDown);
    document.addEventListener('pointerdown', onPointerDown);
    return () => {
      document.removeEventListener('keydown', onKeyDown);
      document.removeEventListener('pointerdown', onPointerDown);
    };
  }, [open, mobileOpen]);

  function close() {
    setOpen(false);
    setMobileOpen(false);
  }

  function renderPanel() {
    const view = quickSearchViewState({ query, results, settledQuery, loading, requestError });
    if (view.kind === 'too-short') {
      return <p className="px-2 py-3 text-sm text-ink-variant">Ketik minimal 2 karakter untuk melihat hasil.</p>;
    }
    if (view.kind === 'error') {
      return <p className="px-2 py-3 text-sm text-ink-variant">Pencarian sedang tidak tersedia. Coba lagi sebentar.</p>;
    }
    if (view.kind === 'loading') {
      return <div className="flex flex-col gap-2 p-2" aria-label="Memuat hasil pencarian">
        {[0, 1, 2].map((item) => <div key={item} className="h-14 animate-pulse rounded-button bg-surface-variant" />)}
      </div>;
    }
    return <QuickSearchResults query={view.query} results={view.results} />;
  }

  return (
    <div ref={rootRef} className="relative">
      <div className="hidden w-[min(32vw,360px)] lg:block">
        <SearchField value={query} onChange={setQuery} onFocus={() => setOpen(true)} />
      </div>
      <button
        type="button"
        onClick={() => { setMobileOpen(true); setOpen(true); }}
        aria-label="Buka pencarian"
        className="inline-flex h-10 w-10 items-center justify-center rounded-pill text-ink-variant transition hover:bg-surface-variant hover:text-ink lg:hidden"
      >
        <SearchIcon />
      </button>

      {open ? (
        <div className="absolute right-0 top-full z-50 mt-2 hidden max-h-[min(70dvh,640px)] w-[min(92vw,440px)] overflow-y-auto rounded-container border border-outline-variant bg-surface p-3 shadow-xl lg:block">
          <div onClick={(event) => { if ((event.target as HTMLElement).closest('a')) close(); }}>
            {renderPanel()}
          </div>
        </div>
      ) : null}

      {mobileOpen ? (
        <div className="fixed inset-0 z-[60] flex flex-col bg-surface p-4 sm:p-6 lg:hidden" role="dialog" aria-modal="true" aria-label="Pencarian HiShumi">
          <div className="flex items-center gap-3">
            <button type="button" onClick={close} aria-label="Tutup pencarian" className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-pill hover:bg-surface-variant">←</button>
            <div className="min-w-0 flex-1">
              <SearchField value={query} onChange={setQuery} onFocus={() => setOpen(true)} autoFocus />
            </div>
          </div>
          <div className="mt-5 min-h-0 flex-1 overflow-y-auto" onClick={(event) => { if ((event.target as HTMLElement).closest('a')) close(); }}>
            {renderPanel()}
          </div>
        </div>
      ) : null}
    </div>
  );
}

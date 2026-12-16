'use client';

import { useEffect, useRef, useState } from 'react';
import { useThemePreference } from '@/lib/use-theme';
import type { ThemeMode } from '@/lib/theme-config';

const OPTIONS: { mode: ThemeMode; label: string; icon: 'system' | 'light' | 'dark' }[] = [
  { mode: 'system', label: 'Ikuti sistem', icon: 'system' },
  { mode: 'light', label: 'Terang', icon: 'light' },
  { mode: 'dark', label: 'Gelap', icon: 'dark' },
];

function ThemeIcon({ kind, size = 18 }: { kind: 'system' | 'light' | 'dark'; size?: number }) {
  if (kind === 'light') {
    return <svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" strokeWidth={1.8} aria-hidden="true"><circle cx="12" cy="12" r="4" /><path d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42" /></svg>;
  }
  if (kind === 'dark') {
    return <svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" strokeWidth={1.8} aria-hidden="true"><path d="M20.5 15.4A8.5 8.5 0 0 1 8.6 3.5 8.5 8.5 0 1 0 20.5 15.4Z" /></svg>;
  }
  return <svg viewBox="0 0 24 24" width={size} height={size} fill="none" stroke="currentColor" strokeWidth={1.8} aria-hidden="true"><rect x="3" y="4" width="18" height="13" rx="2" /><path d="M8 21h8m-4-4v4" /></svg>;
}

export function ThemeSelector() {
  const [mode, setMode] = useThemePreference();
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const current = OPTIONS.find((option) => option.mode === mode) ?? OPTIONS[0];

  useEffect(() => {
    if (!open) return undefined;
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') setOpen(false);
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
  }, [open]);

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        aria-label={`Tema tampilan: ${current.label}`}
        aria-expanded={open}
        aria-controls="theme-selector-options"
        onClick={() => setOpen((value) => !value)}
        className="inline-flex h-10 w-10 items-center justify-center rounded-pill text-ink-variant transition hover:bg-surface-variant hover:text-ink"
      >
        <ThemeIcon kind={current.icon} />
      </button>
      {open ? (
        <div id="theme-selector-options" className="absolute right-0 top-full z-50 mt-2 w-52 rounded-container border border-outline-variant bg-surface p-2 shadow-xl" role="radiogroup" aria-label="Tema tampilan">
          {OPTIONS.map((option) => (
            <button
              key={option.mode}
              type="button"
              role="radio"
              aria-checked={mode === option.mode}
              onClick={() => { setMode(option.mode); setOpen(false); }}
              className={`flex w-full items-center gap-3 rounded-button px-3 py-2.5 text-left text-sm transition ${mode === option.mode ? 'bg-surface-variant font-semibold text-ink' : 'text-ink-variant hover:bg-surface-variant hover:text-ink'}`}
            >
              <ThemeIcon kind={option.icon} size={17} />
              <span>{option.label}</span>
              {mode === option.mode ? <span className="ml-auto text-brand-primary" aria-hidden="true">✓</span> : null}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

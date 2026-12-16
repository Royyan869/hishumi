'use client';

import { useSyncExternalStore } from 'react';
import { THEME_STORAGE_KEY, type ThemeMode } from '@/lib/theme-config';

const CHANGE_EVENT = 'hishumi-theme-change';
let memoryPreference: ThemeMode | null = null;

function isThemeMode(value: string | null): value is ThemeMode {
  return value === 'light' || value === 'dark' || value === 'system';
}

function readThemePreference(): ThemeMode {
  try {
    const stored = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (isThemeMode(stored)) {
      memoryPreference = stored;
      return stored;
    }
    return memoryPreference ?? 'system';
  } catch {
    return memoryPreference ?? 'system';
  }
}

function applyTheme(mode: ThemeMode): void {
  const dark = mode === 'dark' || (mode === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  const root = document.documentElement;
  root.dataset.themeMode = mode;
  root.classList.toggle('dark', dark);
  root.classList.toggle('light', !dark);
  root.style.colorScheme = dark ? 'dark' : 'light';
  document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => {
    meta.setAttribute('content', dark ? '#161B22' : '#FFFFFF');
  });
}

function subscribe(onChange: () => void): () => void {
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  applyTheme(readThemePreference());
  const handleMediaChange = () => {
    if (readThemePreference() === 'system') {
      applyTheme('system');
      onChange();
    }
  };
  const handleStorage = (event: StorageEvent) => {
    if (event.key !== THEME_STORAGE_KEY && event.key !== null) return;
    memoryPreference = isThemeMode(event.newValue) ? event.newValue : null;
    const mode = readThemePreference();
    applyTheme(mode);
    onChange();
  };

  window.addEventListener(CHANGE_EVENT, onChange);
  window.addEventListener('storage', handleStorage);
  media.addEventListener('change', handleMediaChange);
  return () => {
    window.removeEventListener(CHANGE_EVENT, onChange);
    window.removeEventListener('storage', handleStorage);
    media.removeEventListener('change', handleMediaChange);
  };
}

function getServerSnapshot(): ThemeMode {
  return 'system';
}

export function useThemePreference(): [ThemeMode, (mode: ThemeMode) => void] {
  const mode = useSyncExternalStore(subscribe, readThemePreference, getServerSnapshot);

  function setMode(nextMode: ThemeMode) {
    memoryPreference = nextMode;
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, nextMode);
    } catch {
      // Keep the preference in memory for this tab when storage is unavailable.
    }
    applyTheme(nextMode);
    window.dispatchEvent(new Event(CHANGE_EVENT));
  }

  return [mode, setMode];
}

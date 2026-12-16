export type ThemeMode = 'light' | 'dark' | 'system';

export const THEME_STORAGE_KEY = 'hishumi_web_theme';

/** Runs before hydration so the saved mode is active for the first paint. */
export const THEME_BOOTSTRAP_SCRIPT = `(() => {
  let mode = 'system';
  try {
    const stored = window.localStorage.getItem('${THEME_STORAGE_KEY}');
    if (stored === 'light' || stored === 'dark' || stored === 'system') mode = stored;
  } catch {}
  const dark = mode === 'dark' || (mode === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches);
  const root = document.documentElement;
  root.dataset.themeMode = mode;
  root.classList.toggle('dark', dark);
  root.classList.toggle('light', !dark);
  root.style.colorScheme = dark ? 'dark' : 'light';
  document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => meta.setAttribute('content', dark ? '#161B22' : '#FFFFFF'));
})();`;

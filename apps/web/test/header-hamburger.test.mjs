// Header hamburger navigation contract (static source locks, matching the
// project's existing no-build test pattern):
//   - exactly eight approved global navigation destinations, in order
//   - no direct For Sale / Lelang / Post links in the Topbar
//   - hamburger available at every breakpoint
//   - right-aligned floating dropdown with bounded width and viewport height
//   - active section mapping + aria-current
//   - close on Escape, outside pointerdown, link selection, route change
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');

const HEADER = 'src/components/site-header.tsx';
const MENU = 'src/components/site-header-menu.tsx';

test('hamburger contains exactly the eight approved links in order', () => {
  const match = src(MENU).match(/const NAV_LINKS = \[([\s\S]*?)\] as const;/);
  assert.ok(match, 'single NAV_LINKS definition exists');
  const links = [...match[1].matchAll(/\{ href: '([^']+)', label: '([^']+)' \}/g)].map(
    ([, href, label]) => ({ href, label }),
  );
  assert.deepEqual(links, [
    { href: '/', label: 'Beranda' },
    { href: '/for-sale', label: 'For Sale' },
    { href: '/auction', label: 'Lelang' },
    { href: '/post', label: 'Komunitas' },
    { href: '/support', label: 'Pusat Bantuan' },
    { href: '/about', label: 'Tentang Kami' },
    { href: '/terms', label: 'Syarat & Ketentuan' },
    { href: '/privacy', label: 'Kebijakan Privasi' },
  ]);
  assert.equal(new Set(links.map((link) => link.href)).size, 8, 'all link targets are unique');
  assert.equal(
    links.filter((link) => link.label === 'Pusat Bantuan').length,
    1,
    'Pusat Bantuan appears exactly once',
  );
  assert.ok(src(MENU).includes('NAV_LINKS.map'), 'menu renders the approved links');
});

test('topbar no longer renders direct desktop navigation links', () => {
  const header = src(HEADER);
  assert.doesNotMatch(header, /<nav\b/, 'no direct nav in SiteHeader');
  for (const route of ["'/for-sale'", "'/auction'", "'/post'"]) {
    assert.ok(!header.includes(route), `no direct ${route} link in SiteHeader`);
  }
  assert.ok(header.includes('<SiteHeaderMenu />'), 'hamburger is mounted in SiteHeader');
  assert.ok(header.includes('<SearchLauncher />'), 'search remains a separate control');
  assert.ok(header.includes('<ThemeSelector />'), 'theme remains a separate control');
});

test('hamburger is available at every breakpoint', () => {
  const menu = src(MENU);
  assert.doesNotMatch(menu, /sm:hidden|hidden\s+sm:|md:hidden|lg:hidden/, 'no breakpoint hides the hamburger');
  assert.ok(menu.includes('aria-expanded={open}'), 'expanded state is exposed');
  assert.ok(menu.includes('aria-controls="site-nav-panel"'), 'button controls the panel id');
  assert.ok(menu.includes('id="site-nav-panel"'), 'panel carries the matching id');
  assert.ok(menu.includes('<nav'), 'panel is semantic nav');
  assert.ok(menu.includes('aria-label="Navigasi utama"'), 'panel has an accessible label');
});

test('panel is a right-aligned floating dropdown with bounded responsive sizing', () => {
  const menu = src(MENU);
  assert.ok(menu.includes('<div ref={rootRef} className="relative">'), 'panel anchor is positioned');
  assert.doesNotMatch(menu, /inset-x-0/, 'panel is not full-width');
  assert.doesNotMatch(menu, /inset-0|\bfixed\b/, 'panel is not a full-screen drawer');
  assert.ok(menu.includes('absolute right-0 top-full'), 'panel is anchored right under the trigger');
  assert.ok(menu.includes('w-[calc(100vw-2rem)]'), 'panel uses responsive viewport-safe width');
  assert.ok(menu.includes('max-w-xs'), 'panel width is capped around 320px');
  assert.ok(menu.includes('max-h-[calc(100dvh-4.5rem)]'), 'panel height respects header and safe margin');
  assert.ok(menu.includes('overflow-y-auto'), 'panel scrolls vertically when needed');
  assert.ok(
    menu.includes('rounded-container border border-outline-variant bg-surface shadow-xl'),
    'panel uses existing design tokens for radius, border, surface, and shadow',
  );
});

test('active route contract covers exact and detail routes', () => {
  const menu = src(MENU);
  assert.match(menu, /const current = pathname\.replace\(\/\\\/\+\$\/, ''\) \|\| '\/';/);
  assert.ok(menu.includes("if (href === '/') return current === '/';"), 'home is exact-only');
  assert.ok(
    menu.includes("if (href === '/for-sale' || href === '/auction' || href === '/post')"),
    'feature sections own their detail routes',
  );
  assert.ok(menu.includes('return current === href || current.startsWith(`${href}/`);'), 'sections own detail routes');
  assert.ok(menu.includes('return current === href;'), 'support and informational routes are exact-only');
  assert.ok(menu.includes('isActiveRoute(link.href, pathname)'), 'active state uses route matcher');
  assert.ok(menu.includes("aria-current={active ? 'page' : undefined}"), 'aria-current page on active link');
  assert.ok(menu.includes('bg-surface-variant font-semibold text-ink'), 'active visual indication exists');
});

test('menu closes on Escape, outside pointerdown, link selection, and route change', () => {
  const menu = src(MENU);
  assert.ok(menu.includes("event.key === 'Escape'"), 'Escape handler exists');
  assert.ok(menu.includes('rootRef.current?.contains(event.target as Node)'), 'outside pointerdown check exists');
  assert.ok(menu.includes("document.addEventListener('pointerdown', onPointerDown)"), 'outside pointerdown listener exists');
  assert.ok(menu.includes('onClick={close}'), 'link selection closes the menu');
  assert.ok(menu.includes('usePathname()'), 'route changes are observed');
  assert.match(
    menu,
    /if \(menu\.pathname !== pathname\) \{\s*setMenu\(\{ pathname, open: false \}\);\s*\}/,
    'pathname change resets and closes the menu',
  );
  assert.ok(menu.includes("document.removeEventListener('keydown', onKeyDown)"), 'keydown listener cleaned up');
  assert.ok(
    menu.includes("document.removeEventListener('pointerdown', onPointerDown)"),
    'pointerdown listener cleaned up',
  );
});

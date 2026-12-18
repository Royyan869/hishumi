'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';

const NAV_LINKS = [
  { href: '/', label: 'Beranda' },
  { href: '/for-sale', label: 'For Sale' },
  { href: '/auction', label: 'Lelang' },
  { href: '/post', label: 'Komunitas' },
  { href: '/support', label: 'Pusat Bantuan' },
  { href: '/about', label: 'Tentang Kami' },
  { href: '/terms', label: 'Syarat & Ketentuan' },
  { href: '/privacy', label: 'Kebijakan Privasi' },
] as const;

type NavHref = (typeof NAV_LINKS)[number]['href'];

function isActiveRoute(href: NavHref, pathname: string): boolean {
  const current = pathname.replace(/\/+$/, '') || '/';
  if (href === '/') return current === '/';
  if (href === '/for-sale' || href === '/auction' || href === '/post') {
    return current === href || current.startsWith(`${href}/`);
  }
  return current === href;
}

function HamburgerIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width={22}
      height={22}
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      aria-hidden="true"
    >
      <path d="M5 7h14M5 12h14M5 17h14" />
    </svg>
  );
}

function CloseIcon() {
  return (
    <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
      <path d="M6.4 5 5 6.4 10.6 12 5 17.6 6.4 19 12 13.4 17.6 19 19 17.6 13.4 12 19 6.4 17.6 5 12 10.6 6.4 5Z" />
    </svg>
  );
}

/**
 * Sole primary navigation menu in the Topbar, available at every breakpoint.
 * The panel is a dropdown anchored under the sticky header (never a modal or
 * full-screen drawer).
 *
 * Closes on: link selection, Escape, pointer down outside the component, or
 * any route change (including browser back/forward via `usePathname`).
 */
export function SiteHeaderMenu() {
  const pathname = usePathname() ?? '/';
  const [menu, setMenu] = useState({ pathname, open: false });
  const rootRef = useRef<HTMLDivElement>(null);

  // Close and reset on any route change, including browser back/forward.
  // Adjusting state during render is React's documented pattern for resetting
  // state when a value (here: pathname) changes.
  if (menu.pathname !== pathname) {
    setMenu({ pathname, open: false });
  }
  const open = menu.open;

  function close() {
    setMenu((current) => ({ ...current, open: false }));
  }

  useEffect(() => {
    if (!open) {
      return undefined;
    }
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        close();
      }
    }
    function onPointerDown(event: PointerEvent) {
      if (!rootRef.current?.contains(event.target as Node)) {
        close();
      }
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
        onClick={() => setMenu((current) => ({ pathname, open: !current.open }))}
        aria-label={open ? 'Tutup menu navigasi' : 'Buka menu navigasi'}
        aria-expanded={open}
        aria-controls="site-nav-panel"
        className="inline-flex h-10 w-10 items-center justify-center rounded-button text-ink transition hover:bg-surface-variant"
      >
        {open ? <CloseIcon /> : <HamburgerIcon />}
      </button>
      {open ? (
        <nav
          id="site-nav-panel"
          aria-label="Navigasi utama"
          className="absolute right-0 top-full z-50 mt-2.5 max-h-[calc(100dvh-4.5rem)] w-[calc(100vw-2rem)] max-w-xs animate-fade-in overflow-y-auto rounded-container border border-outline-variant bg-surface shadow-xl"
        >
          <div className="flex w-full flex-col gap-1 p-2">
            {NAV_LINKS.map((link) => {
              const active = isActiveRoute(link.href, pathname);
              return (
                <Link
                  key={link.href}
                  href={link.href}
                  onClick={close}
                  aria-current={active ? 'page' : undefined}
                  className={`rounded-button px-3 py-3 text-base font-medium transition ${
                    active
                      ? 'bg-surface-variant font-semibold text-ink'
                      : 'text-ink-variant hover:bg-surface-variant hover:text-ink'
                  }`}
                >
                  {link.label}
                </Link>
              );
            })}
          </div>
        </nav>
      ) : null}
    </div>
  );
}

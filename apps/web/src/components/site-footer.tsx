import Link from 'next/link';
import type { ReactNode } from 'react';

// Store URLs stay nullable until official listings exist. Setting a URL turns
// only that badge into an external link; until then it is a visual element.
const GOOGLE_PLAY_URL: string | null = null;
const APP_STORE_URL: string | null = null;

const FEATURE_LINKS = [
  { href: '/post', label: 'Komunitas' },
  { href: '/for-sale', label: 'For Sale' },
  { href: '/auction', label: 'Lelang' },
] as const;

const INFO_LINKS = [
  { href: '/about', label: 'Tentang Kami' },
  { href: '/terms', label: 'Syarat & Ketentuan' },
  { href: '/privacy', label: 'Kebijakan Privasi' },
  { href: '/buyer-policy', label: 'Kebijakan Pembeli' },
  { href: '/seller-policy', label: 'Kebijakan Penjual' },
  { href: '/auction-rules', label: 'Aturan Lelang' },
] as const;

const HEADING_CLASS = 'text-xs font-semibold uppercase tracking-wide text-ink';
const LINK_CLASS =
  'inline-flex w-fit max-w-full items-center py-1 text-sm leading-5 text-ink-variant transition-colors hover:text-ink';

function StoreBadge({
  name,
  kicker,
  url,
  icon,
}: {
  name: string;
  kicker: string;
  url: string | null;
  icon: ReactNode;
}) {
  const content = (
    <>
      <span aria-hidden="true" className="shrink-0 text-ink">
        {icon}
      </span>
      <span className="flex min-w-0 flex-col items-start leading-tight">
        <span className="text-[11px] font-medium uppercase tracking-wide text-ink-variant">
          {kicker}
        </span>
        <span className="truncate text-base font-semibold text-ink">{name}</span>
      </span>
    </>
  );
  const className =
    'flex w-full max-w-[220px] items-center gap-3 rounded-button border border-outline-variant bg-surface-variant px-4 py-2.5 sm:w-52';
  // Visual-only until its URL exists: a plain element, never a disabled
  // button, never an anchor without a destination.
  if (!url) {
    return (
      <div role="img" aria-label={name} className={className}>
        {content}
      </div>
    );
  }
  return (
    <a href={url} target="_blank" rel="noopener noreferrer" aria-label={name} className={className}>
      {content}
    </a>
  );
}

export function SiteFooter() {
  const year = new Date().getFullYear();
  return (
    <footer className="border-t border-outline-variant bg-surface">
      <div className="mx-auto w-full max-w-content px-4 py-10 sm:px-6 sm:py-12">
        <div className="grid grid-cols-1 gap-x-8 gap-y-10 sm:grid-cols-2 lg:grid-cols-[1.15fr_0.75fr_1.15fr_1.25fr] lg:gap-x-10">
          <div className="flex flex-col items-start gap-4">
            <img
              src="/app_logo_text.png"
              alt="HiShumi"
              loading="lazy"
              decoding="async"
              className="h-8 w-auto object-contain"
            />
            <Link href="/" className={LINK_CLASS}>
              Beranda
            </Link>
          </div>

          <nav aria-labelledby="footer-fitur-heading" className="flex flex-col gap-4">
            <h2 id="footer-fitur-heading" className={HEADING_CLASS}>
              Fitur
            </h2>
            <ul className="flex flex-col gap-1">
              {FEATURE_LINKS.map((link) => (
                <li key={link.href}>
                  <Link href={link.href} className={LINK_CLASS}>
                    {link.label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>

          <nav aria-labelledby="footer-bantuan-heading" className="flex flex-col gap-4">
            <h2 id="footer-bantuan-heading" className={HEADING_CLASS}>
              Bantuan &amp; Kontak
            </h2>
            <ul className="flex flex-col gap-1">
              <li>
                <Link href="/support" className={LINK_CLASS}>
                  Pusat Bantuan
                </Link>
              </li>
              <li>
                <a href="mailto:support@hishumi.com" className={`${LINK_CLASS} break-words`}>
                  support@hishumi.com
                </a>
              </li>
              <li>
                <a href="mailto:privacy@hishumi.com" className={`${LINK_CLASS} break-words`}>
                  privacy@hishumi.com
                </a>
              </li>
            </ul>
          </nav>

          <nav aria-labelledby="footer-informasi-heading" className="flex flex-col gap-4">
            <h2 id="footer-informasi-heading" className={HEADING_CLASS}>
              Informasi
            </h2>
            <ul className="flex flex-col gap-1">
              {INFO_LINKS.map((link) => (
                <li key={link.href}>
                  <Link href={link.href} className={LINK_CLASS}>
                    {link.label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
        </div>

        <div className="mt-12 flex flex-col gap-6 border-t border-outline-variant pt-8 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-sm text-ink-variant">© {year} Tim HiShumi</p>
          <div
            role="group"
            aria-label="Aplikasi HiShumi"
            className="flex flex-col gap-3 sm:flex-row sm:items-center"
          >
            <StoreBadge
              name="Google Play"
              kicker="Dapatkan di"
              url={GOOGLE_PLAY_URL}
              icon={
                <svg viewBox="0 0 24 24" width={24} height={24} fill="currentColor" aria-hidden="true">
                  <path d="M8 5v14l11-7L8 5Z" />
                </svg>
              }
            />
            <StoreBadge
              name="App Store"
              kicker="Unduh di"
              url={APP_STORE_URL}
              icon={
                <svg
                  viewBox="0 0 24 24"
                  width={24}
                  height={24}
                  fill="none"
                  stroke="currentColor"
                  strokeWidth={1.8}
                  aria-hidden="true"
                >
                  <rect x="7" y="2.5" width="10" height="19" rx="2.5" />
                  <path d="M11 18.5h2" strokeLinecap="round" />
                </svg>
              }
            />
          </div>
        </div>
      </div>
    </footer>
  );
}

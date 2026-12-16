import Link from 'next/link';
import type { ReactNode } from 'react';

// Brand copy sources (verified, not guessed):
// - name/tagline: mobile `l10n/app_id.arb` "koiSocialCommercePlatform"
//   ("HiShumi - Platform Koi Social Commerce").
// - intro: the same file's "hishumiDescription" with ONLY the word "pertama"
//   removed per Owner decision (no "first" claim on web). No other wording,
//   stat, promise, or feature added.
// - copyright: the same file's "copyrightHiShumiTeam" ("© {year} Tim HiShumi").
//
// Batch 1 identity/contact (Owner decision, PENGEMBANGAN_WEB.MD §3.1):
// - operator display: "PT LABUDA" (short form for general UI; the full
//   legal entity "PT LABUDA CIPTA ABADI" appears only in legal documents)
// - address (only permitted granularity):
//   "Bojonegoro, Kedu, Temanggung, Jawa Tengah"
// - support: support@hishumi.com (bantuan, pertanyaan, pengaduan)
// - privacy: privacy@hishumi.com (privasi dan data pribadi)
// Mailboxes may not exist yet; addresses may still be shown. No phone number
// (Owner: do not display). Positioning: platform jual beli ikan hias,
// khususnya ikan koi — covered by the tagline + intro above, no extra claim.
//
// Deliberately absent: legal/help pages (/about, /support, /terms, /privacy —
// later batches), user/seller/product statistics, login/register/transaction
// CTAs, phone numbers, store URLs.
//
// Store badges: no official Google Play / App Store artwork exists in this
// repository, so the badges below are neutral tiles built from the HiShumi
// design system — they do NOT reproduce the platforms' official lockups.
// When the apps ship, set the matching URL constant and only that badge
// becomes a link. Never invent a URL here: no placeholder, no store-home link.
const GOOGLE_PLAY_URL: string | null = null;
const APP_STORE_URL: string | null = null;

const NAV_LINKS = [
  { href: '/', label: 'Beranda' },
  { href: '/post', label: 'Post' },
  { href: '/for-sale', label: 'For Sale' },
  { href: '/auction', label: 'Lelang' },
] as const;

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
    'flex w-full max-w-[240px] items-center gap-3 rounded-button border border-outline-variant bg-surface-variant px-4 py-2.5 transition hover:border-outline';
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
      <div className="mx-auto w-full max-w-content px-4 py-10 sm:px-6">
        <div className="grid gap-8 md:grid-cols-2 lg:grid-cols-[1.4fr_0.8fr_1.1fr_1fr]">
          <div className="flex max-w-md flex-col gap-2">
            <img
              src="/app_logo_text.png"
              alt="HiShumi"
              loading="lazy"
              decoding="async"
              className="h-8 w-auto self-start object-contain"
            />
            <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">
              Platform Koi Social Commerce
            </p>
            <p className="text-sm leading-relaxed text-ink-variant">
              HiShumi adalah platform social commerce yang dirancang khusus untuk komunitas koi
              Indonesia.
            </p>
            <p className="mt-2 text-sm font-semibold text-ink">Dikelola oleh PT LABUDA</p>
            <address className="text-sm not-italic leading-relaxed text-ink-variant">
              Bojonegoro, Kedu, Temanggung, Jawa Tengah
            </address>
          </div>

          <nav aria-label="Navigasi footer" className="flex flex-col gap-1">
            <p className="mb-2 text-sm font-semibold text-ink">Marketplace</p>
            {NAV_LINKS.map((link) => (
              <Link
                key={link.href}
                href={link.href}
                className="w-fit py-1 text-sm text-ink-variant transition hover:text-ink"
              >
                {link.label}
              </Link>
            ))}
          </nav>

          <div className="flex flex-col gap-1">
            <p className="mb-2 text-sm font-semibold text-ink">Kontak</p>
            <p className="text-sm text-ink-variant">Bantuan, pertanyaan, dan pengaduan</p>
            <a
              href="mailto:support@hishumi.com"
              className="w-fit py-1 text-sm font-medium text-ink transition hover:underline"
            >
              support@hishumi.com
            </a>
            <p className="mt-2 text-sm text-ink-variant">Permintaan privasi dan data pribadi</p>
            <a
              href="mailto:privacy@hishumi.com"
              className="w-fit py-1 text-sm font-medium text-ink transition hover:underline"
            >
              privacy@hishumi.com
            </a>
          </div>

          <div className="flex flex-col gap-3">
            <p className="text-sm font-semibold text-ink">Unduh Aplikasi</p>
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

        <div className="mt-8 flex flex-col gap-2 border-t border-outline-variant/60 pt-4 text-sm text-ink-variant sm:flex-row sm:items-center sm:justify-between">
          <p>© {year} Tim HiShumi</p>
          <nav aria-label="Navigasi legal" className="flex flex-wrap gap-x-4 gap-y-1">
            <Link href="/terms" className="w-fit transition hover:text-ink hover:underline">
              Syarat &amp; Ketentuan
            </Link>
            <Link href="/privacy" className="w-fit transition hover:text-ink hover:underline">
              Kebijakan Privasi
            </Link>
            <Link href="/buyer-policy" className="w-fit transition hover:text-ink hover:underline">
              Kebijakan Pembeli
            </Link>
            <Link href="/seller-policy" className="w-fit transition hover:text-ink hover:underline">
              Kebijakan Penjual
            </Link>
            <Link href="/auction-rules" className="w-fit transition hover:text-ink hover:underline">
              Aturan Lelang
            </Link>
            <Link href="/support" className="w-fit transition hover:text-ink hover:underline">
              Pusat Bantuan
            </Link>
          </nav>
        </div>
      </div>
    </footer>
  );
}

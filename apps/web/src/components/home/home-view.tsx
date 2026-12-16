import Link from 'next/link';
import type { ReactNode } from 'react';
import { formatIDR, formatWibDateTime, nonEmpty } from '@/lib/format';
import type { ForSaleDetail } from '@/types/for-sale';
import type { AuctionDetail } from '@/types/auction';
import { ForSaleCard } from '@/components/for-sale/for-sale-card';
import { AuctionStatusBadge } from '@/components/auction/auction-status-badge';
import { deriveAuctionOutcome } from '@/components/auction/auction-outcome';
import { CardImage, cardImage } from '@/components/card-image';
import { AuctionCountdown } from '@/components/auction/auction-countdown';

/**
 * Independent fetch result for one discovery section. A section failure is
 * carried as `{ ok: false }` so it renders an honest error note and can never
 * be mistaken for an empty (but successful) list.
 */
export type SectionResult<T> = { ok: true; items: T[] } | { ok: false };

export function AuctionCard({ auction }: { auction: AuctionDetail }) {
  const title = nonEmpty(auction.title) ?? 'Lelang';
  const outcome = deriveAuctionOutcome(auction);
  const currentBid = typeof auction.current_bid === 'number' ? auction.current_bid : null;
  const bidCount = typeof auction.bid_count === 'number' ? auction.bid_count : null;
  const startAt = formatWibDateTime(auction.start_at);
  const endAt = formatWibDateTime(auction.end_at);
  const variety = nonEmpty(auction.variety);
  const identity =
    variety || typeof auction.size_cm === 'number'
      ? [variety, typeof auction.size_cm === 'number' && auction.size_cm > 0 ? `${auction.size_cm} cm` : null]
          .filter(Boolean)
          .join(' · ')
      : null;

  const countdownTarget =
    outcome.kind === 'scheduled'
      ? auction.start_at
      : outcome.kind === 'active'
        ? auction.end_at
        : null;
  const countdownContext = outcome.kind === 'scheduled' ? 'scheduled' : 'active';
  const countdownAbsolute = outcome.kind === 'scheduled' ? startAt ?? undefined : endAt ?? undefined;

  return (
    <article className="group flex flex-col overflow-hidden rounded-container border border-outline-variant bg-surface transition hover:border-outline">
      <Link href={`/auction/${auction.id}`} className="flex flex-col">
        <CardImage
          src={cardImage(auction.media)}
          alt={title}
          overlay={outcome.kind !== 'active' ? <AuctionStatusBadge outcome={outcome} /> : undefined}
          endOverlay={
            countdownTarget ? (
              <AuctionCountdown
                target={countdownTarget}
                context={countdownContext}
                absolute={countdownAbsolute}
                variant="badge"
              />
            ) : undefined
          }
        />
        <div className="flex flex-1 flex-col gap-1 p-2">
          <h3 className="line-clamp-2 text-sm font-semibold leading-snug group-hover:underline">
            {title}
          </h3>
          {identity ? <p className="truncate text-xs text-ink-variant">{identity}</p> : null}
          <div className="flex items-baseline justify-between gap-2">
            <p className="min-w-0 truncate text-[15px] font-bold leading-snug text-brand-primary">
              {formatIDR(currentBid ?? auction.start_price)}
            </p>
            {bidCount !== null ? (
              <span className="inline-flex shrink-0 items-center gap-1 rounded-pill border border-outline-variant bg-surface-variant px-1.5 py-px text-xs font-medium text-ink-variant">
                <svg viewBox="0 0 24 24" width={12} height={12} fill="currentColor" aria-hidden="true">
                  <path d="m14.5 3.5 6 6-2.5 2.5-6-6 2.5-2.5ZM9 11l6 6-2 2-6-6 2-2Zm-5 9H2v-2l8.5-8.5 2 2L4 20Z" />
                </svg>
                {bidCount}
              </span>
            ) : null}
          </div>
        </div>
      </Link>
    </article>
  );
}

function Section({
  title,
  subtitle,
  seeAllHref,
  children,
  id,
}: {
  title: string;
  subtitle?: string;
  seeAllHref?: string;
  children: ReactNode;
  id?: string;
}) {
  return (
    <section id={id} className="flex scroll-mt-20 flex-col gap-4">
      <div className="flex flex-col gap-1">
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
          <h2 className="text-xl font-bold sm:text-2xl">{title}</h2>
          {seeAllHref ? (
            <Link
              href={seeAllHref}
              className="text-sm font-medium text-brand-primary hover:underline"
            >
              Lihat semua {title} →
            </Link>
          ) : null}
        </div>
        {subtitle ? <p className="text-sm text-ink-variant">{subtitle}</p> : null}
      </div>
      {children}
    </section>
  );
}

function Grid({ children }: { children: ReactNode }) {
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
      {children}
    </div>
  );
}

/**
 * Responsive two-row cap for homepage discovery grids (base/sm/md/lg carry
 * 2/3/4/6 columns, so at most 4/6/8/12 items may be visible). Pure CSS
 * visibility by item index — no viewport JS. `hidden` removes the item from
 * the grid entirely (no slot reserved); each breakpoint class restores it.
 * Fewer received items simply render fewer cells.
 */
export function homeItemVisibility(index: number): string {
  if (index < 4) return '';
  if (index < 6) return 'hidden sm:block';
  if (index < 8) return 'hidden md:block';
  return 'hidden lg:block';
}

function Note({ children }: { children: ReactNode }) {
  return (
    <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
      {children}
    </p>
  );
}

function ForSaleSection({ result }: { result: SectionResult<ForSaleDetail> }) {
  return (
    <Section
      id="for-sale"
      title="For Sale"
      subtitle="Produk koi yang tersedia untuk dibeli"
      seeAllHref="/for-sale"
    >
      {!result.ok ? (
        <Note>Daftar For Sale tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.</Note>
      ) : result.items.length === 0 ? (
        <Note>Belum ada produk For Sale yang tersedia untuk publik saat ini.</Note>
      ) : (
        <Grid>
          {result.items.map((sale, index) => (
            <div key={sale.id} className={homeItemVisibility(index)}>
              <ForSaleCard sale={sale} />
            </div>
          ))}
        </Grid>
      )}
    </Section>
  );
}

function AuctionSection({ result }: { result: SectionResult<AuctionDetail> }) {
  return (
    <Section id="lelang" title="Lelang" subtitle="Lelang koi yang sedang atau akan berlangsung" seeAllHref="/auction">
      {!result.ok ? (
        <Note>Daftar lelang tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.</Note>
      ) : result.items.length === 0 ? (
        <Note>Belum ada lelang yang tersedia untuk publik saat ini.</Note>
      ) : (
        <Grid>
          {result.items.map((auction, index) => (
            <div key={auction.id} className={homeItemVisibility(index)}>
              <AuctionCard auction={auction} />
            </div>
          ))}
        </Grid>
      )}
    </Section>
  );
}

/**
 * Static introduction to the three HiShumi pillars. "Komunitas" is a
 * presentation label for the Post domain, not a rename of the technical
 * domain. Links target the public domain indexes that exist
 * (`/for-sale`, `/auction`, `/post`).
 */
function PillarsSection() {
  const pillars = [
    {
      title: 'For Sale',
      href: '/for-sale',
      icon: (
        <path d="M3 3h7l11 11-7 7L3 10V3Zm4 4a1.5 1.5 0 1 0 3 0 1.5 1.5 0 0 0-3 0Z" />
      ),
    },
    {
      title: 'Auction',
      href: '/auction',
      icon: (
        <path d="m14.5 3.5 6 6-2.5 2.5-6-6 2.5-2.5ZM9 11l6 6-2 2-6-6 2-2Zm-5 9H2v-2l8.5-8.5 2 2L4 20Z" />
      ),
    },
    {
      title: 'Komunitas',
      href: '/post',
      icon: (
        <path d="M4 4h16a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H9l-5 4V5a1 1 0 0 1 1-1Zm3 4v2h10V8H7Zm0 3.5V13h7v-1.5H7Z" />
      ),
    },
  ];
  return (
    <Section
      id="pilar"
      title="Jelajahi HiShumi"
    >
      <div className="grid grid-cols-3 gap-2 sm:gap-3">
        {pillars.map((pillar) => (
          <Link
            key={pillar.title}
            href={pillar.href}
            aria-label={`Jelajahi ${pillar.title}`}
            className="group flex min-h-20 flex-col items-center justify-center gap-2 rounded-container border border-outline-variant bg-surface px-2 py-3 text-center transition hover:border-outline hover:bg-surface-variant focus-visible:border-brand-primary sm:min-h-24 sm:gap-2.5 sm:px-4 sm:py-4"
          >
            <svg
              viewBox="0 0 24 24"
              width={20}
              height={20}
              fill="currentColor"
              aria-hidden="true"
              className="text-brand-primary"
            >
              {pillar.icon}
            </svg>
            <span className="text-xs font-semibold leading-tight group-hover:text-brand-primary sm:text-sm">
              {pillar.title}
            </span>
          </Link>
        ))}
      </div>
    </Section>
  );
}

export function HomeView({
  forSale,
  auctions,
}: {
  forSale: SectionResult<ForSaleDetail>;
  auctions: SectionResult<AuctionDetail>;
}) {
  return (
    <main className="mx-auto flex w-full max-w-content flex-col gap-10 px-4 py-10 sm:px-6">
      <header className="flex max-w-3xl flex-col items-start gap-4">
        <span className="inline-flex items-center rounded-pill border border-brand-primary/30 bg-brand-primary/10 px-3 py-1 text-xs font-medium text-brand-primary">
          HiShumi Web
        </span>
        <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">
          Jual Beli dan Terhubung dalam Komunitas Koi
        </h1>
        <p className="max-w-2xl text-base leading-relaxed text-ink-variant">
          HiShumi menghadirkan ruang untuk menjelajahi produk, mengikuti lelang, dan terhubung
          dengan komunitas melalui berbagi informasi serta pengalaman.
        </p>
      </header>

      <PillarsSection />
      <ForSaleSection result={forSale} />
      <AuctionSection result={auctions} />
    </main>
  );
}

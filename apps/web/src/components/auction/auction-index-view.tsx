import Link from 'next/link';
import type { AuctionDetail } from '@/types/auction';
// Single canonical auction card: the SAME component the homepage discovery
// section renders. The index must never grow a second card authority.
import { AuctionCard } from '@/components/home/home-view';

function Note({ children }: { children: React.ReactNode }) {
  return (
    <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
      {children}
    </p>
  );
}

/**
 * Public Auction index (GET /api/v1/auctions?cursor=&limit=, default public
 * discovery: scheduled/active from market-authority sellers). A catalog grid
 * — not the vertical Post feed: each card links to `/auction/[id]` and
 * the seller name to `/profile/[seller_id]` via the shared card. Bidding,
 * Buy Now, and chat never happen here; the app-install banner in the root
 * layout remains the single promotion surface. A fetch failure is never
 * rendered here — the page throws to the error boundary (or renders the
 * invalid-cursor note for HTTP 400) so a failure can never read as an
 * empty catalog.
 */
export function AuctionIndexView({
  items,
  cursor,
  nextCursor,
  invalidCursor,
}: {
  items: AuctionDetail[];
  /** The current opaque cursor window (null = first page). */
  cursor: string | null;
  /** The next opaque cursor from the wire (null = terminal, no control). */
  nextCursor: string | null;
  invalidCursor?: boolean;
}) {
  return (
    <main className="mx-auto flex w-full max-w-content flex-col gap-6 px-4 py-10 sm:px-6">
      <nav aria-label="Navigasi" className="text-sm text-ink-variant">
        <Link href="/" className="transition hover:text-ink">
          &larr; Beranda
        </Link>
      </nav>

      <header className="flex flex-col gap-1">
        <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">Lelang</h1>
        <p className="max-w-2xl text-base text-ink-variant">
          Lelang koi yang sedang atau akan berlangsung.
        </p>
      </header>

      {invalidCursor ? (
        <Note>
          Tautan halaman tidak valid. Kembali ke{' '}
          <Link href="/auction" className="font-medium text-brand-primary hover:underline">
            awal lelang
          </Link>{' '}
          untuk melihat lelang terbaru.
        </Note>
      ) : items.length === 0 ? (
        <Note>
          {cursor !== null ? (
            <>
              Tidak ada lagi lelang pada halaman ini. Kembali ke{' '}
              <Link href="/auction" className="font-medium text-brand-primary hover:underline">
                awal lelang
              </Link>
              .
            </>
          ) : (
            'Belum ada lelang yang tersedia untuk publik saat ini.'
          )}
        </Note>
      ) : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-3 lg:grid-cols-5">
          {items.map((auction) => (
            <AuctionCard key={auction.id} auction={auction} />
          ))}
        </div>
      )}

      {!invalidCursor && (cursor !== null || nextCursor !== null) ? (
        <nav aria-label="Paginasi" className="flex items-center justify-between gap-4 pt-2">
          {cursor !== null ? (
            <Link
              href="/auction"
              className="inline-flex h-11 items-center justify-center rounded-button border border-outline-variant bg-surface px-5 text-sm font-semibold transition hover:bg-surface-variant"
            >
              Awal lelang
            </Link>
          ) : (
            <span />
          )}
          {nextCursor !== null ? (
            <Link
              href={`/auction?cursor=${encodeURIComponent(nextCursor)}`}
              className="inline-flex h-11 items-center justify-center rounded-button border border-outline-variant bg-surface px-5 text-sm font-semibold transition hover:bg-surface-variant"
            >
              Halaman berikutnya
            </Link>
          ) : (
            <span />
          )}
        </nav>
      ) : null}
    </main>
  );
}

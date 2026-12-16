import type { AuctionListResponse } from '@/types/auction';
import { AuctionCard } from '@/components/home/home-view';

/**
 * Independent Auction list fetch result — a list failure never hides the
 * profile identity (mirrors the content / For Sale list seam).
 */
export type AuctionsState = { ok: true; data: AuctionListResponse } | { ok: false };

export function AuctionsSkeleton() {
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-40 animate-pulse rounded-container bg-surface-variant" />
      ))}
    </div>
  );
}

/**
 * Public read-only list of a seller's public Auctions on their profile
 * (GET /api/v1/auctions?seller_id=... — the backend's public discovery:
 * scheduled/active only; ended/cancelled are owner surfaces and never reach
 * this anonymous call). Renders exactly what the first page returns — never a
 * composer, never fabricated items, and never cursor/pagination metadata. A
 * fetch failure renders an honest inline note without changing the profile's
 * HTTP status; an empty list is an honest empty state.
 */
export async function ProfileAuctionsSection({
  auctions,
}: {
  auctions: Promise<AuctionsState>;
}) {
  const state = await auctions;

  if (!state.ok) {
    return (
      <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
        Lelang tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.
      </p>
    );
  }

  const items = state.data.data ?? [];
  if (items.length === 0) {
    return <p className="text-sm text-ink-variant">Belum ada lelang.</p>;
  }

  return (
    <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3">
      {items.map((auction) => (
        <AuctionCard key={auction.id} auction={auction} />
      ))}
    </div>
  );
}

import Link from 'next/link';
import { formatIDR, formatWibDateTime, nonEmpty } from '@/lib/format';
import type { AuctionBid, AuctionBidsResponse } from '@/types/auction';

/** Independent bid-history fetch result — a bid failure never hides the auction. */
export type BidHistoryState = { ok: true; data: AuctionBidsResponse } | { ok: false };

export function BidHistorySkeleton() {
  return (
    <div className="flex flex-col gap-2" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-12 animate-pulse rounded-button bg-surface-variant" />
      ))}
    </div>
  );
}

/**
 * Public bidder identity. The rendered identity is the public username, linked
 * to the canonical public profile (`/profile/{id}` — the account id is a
 * navigation key carried in the href, never rendered). A degraded/missing
 * identity renders an honest neutral label, never a raw UUID.
 */
function bidderIdentity(bid: AuctionBid): { text: string; href: string | null } {
  const card = bid.bidder;
  const username = nonEmpty(card?.username);
  const degraded = card?.lifecycle != null && card.lifecycle !== 'active';
  if (!username || degraded) {
    return { text: 'Pengguna tidak tersedia', href: null };
  }
  const id = nonEmpty(card?.id) ?? nonEmpty(bid.bidder_id);
  return { text: `@${username}`, href: id ? `/profile/${id}` : null };
}

export async function AuctionBidHistorySection({
  bidHistory,
}: {
  bidHistory: Promise<BidHistoryState>;
}) {
  const state = await bidHistory;

  if (!state.ok) {
    return (
      <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
        Riwayat bid tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.
      </p>
    );
  }

  const bids = state.data.bids ?? [];
  if (bids.length === 0) {
    return <p className="text-sm text-ink-variant">Belum ada bid pada lelang ini.</p>;
  }

  return (
    <ul className="flex flex-col">
      {bids.map((bid) => {
        const identity = bidderIdentity(bid);
        const created = formatWibDateTime(bid.created_at);
        return (
          <li
            key={bid.id}
            className="flex items-center justify-between gap-3 border-b border-outline-variant/60 py-2"
          >
            <div className="min-w-0">
              {identity.href ? (
                <Link
                  href={identity.href}
                  className="block truncate text-sm font-medium hover:underline"
                >
                  {identity.text}
                </Link>
              ) : (
                <span className="block truncate text-sm font-medium text-ink-variant">
                  {identity.text}
                </span>
              )}
              {created ? <p className="text-xs text-ink-variant">{created}</p> : null}
            </div>
            <span className="shrink-0 text-sm font-semibold">{formatIDR(bid.amount)}</span>
          </li>
        );
      })}
    </ul>
  );
}

import type { AuctionDetail } from '@/types/auction';

/**
 * Canonical auction outcome — the SINGLE derivation from backend facts
 * (status + settlement_method). Mirrors the mobile authority
 * (apps/mobile .../auction.dart `outcome`).
 *
 * `ended` alone is NOT "sold": a settled Buy Now carries no winner id, so the
 * sold/unsold distinction is read from `settlement_method`, never from
 * `current_winner_id`.
 *
 * Pure module (no React/Next) so it can be unit-tested directly.
 */
export type AuctionOutcomeKind =
  | 'scheduled'
  | 'active'
  | 'awaiting_payment'
  | 'sold_bid'
  | 'sold_buy_now'
  | 'ended_without_sale'
  | 'cancelled'
  | 'lapsed'
  | 'unknown';

export type AuctionOutcomeTone = 'positive' | 'warning' | 'info' | 'neutral';

export interface AuctionOutcome {
  kind: AuctionOutcomeKind;
  /** Buyer-facing label for the current status. */
  label: string;
  /** Coarse tone for the status badge. */
  tone: AuctionOutcomeTone;
  /** True while the auction is live and bidding is conceptually possible. */
  openForBidding: boolean;
  /** True with a committed sale (bid-win OR Buy Now). */
  sold: boolean;
}

type OutcomeInput = Pick<AuctionDetail, 'status' | 'settlement_method'>;

export function deriveAuctionOutcome(auction: OutcomeInput): AuctionOutcome {
  const status = (auction.status ?? '').trim().toLowerCase();
  const method = auction.settlement_method ?? null;

  switch (status) {
    case 'scheduled':
      return outcome('scheduled', 'Terjadwal', 'info');
    case 'active':
      return outcome('active', 'Berlangsung', 'positive', { openForBidding: true });
    case 'waiting_settlement':
      // Reserved: bid-win winner checkout OR a Buy Now reservation. The item is
      // claimed — it is NOT available for bidding or Buy Now.
      return outcome('awaiting_payment', 'Menunggu penyelesaian pembayaran', 'warning');
    case 'ended': {
      // Outcome comes from settlement_method — a settled Buy Now has no winner.
      if (method === 'bid_win') {
        return outcome('sold_bid', 'Terjual melalui lelang', 'neutral', { sold: true });
      }
      if (method === 'buy_now') {
        return outcome('sold_buy_now', 'Terjual melalui Beli Sekarang', 'neutral', { sold: true });
      }
      return outcome('ended_without_sale', 'Berakhir tanpa penjualan', 'neutral');
    }
    case 'cancelled':
      return outcome('cancelled', 'Dibatalkan', 'neutral');
    case 'lapsed':
      // Never went live; must not read as published or running.
      return outcome('lapsed', 'Tidak tayang (kedaluwarsa)', 'neutral');
    default:
      return outcome('unknown', 'Status tidak diketahui', 'neutral');
  }
}

function outcome(
  kind: AuctionOutcomeKind,
  label: string,
  tone: AuctionOutcomeTone,
  extra?: { openForBidding?: boolean; sold?: boolean },
): AuctionOutcome {
  return {
    kind,
    label,
    tone,
    openForBidding: extra?.openForBidding ?? false,
    sold: extra?.sold ?? false,
  };
}

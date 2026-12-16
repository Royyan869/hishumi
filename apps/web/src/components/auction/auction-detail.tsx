import { Suspense } from 'react';
import Link from 'next/link';
import type { AuctionDetail } from '@/types/auction';
import { formatIDR, formatWibDateTime, nonEmpty } from '@/lib/format';
import { AttributeList, type Attribute } from '@/components/attribute-list';
import { MediaGallery } from '@/components/media-gallery';
import {
  AuctionBidHistorySection,
  BidHistorySkeleton,
  type BidHistoryState,
} from '@/components/auction/auction-bid-history';
import { AppHandoffNotice } from '@/components/app-handoff-notice';
import { AuctionCountdown } from '@/components/auction/auction-countdown';
import { AuctionSellerCard } from '@/components/auction/auction-seller-card';
import { AuctionStatusBadge } from '@/components/auction/auction-status-badge';
import { deriveAuctionOutcome, type AuctionOutcome } from '@/components/auction/auction-outcome';

function normalizeCertificates(value: unknown): string | null {
  if (typeof value === 'string') return nonEmpty(value);
  if (Array.isArray(value)) {
    const parts = value
      .filter((entry): entry is string => typeof entry === 'string')
      .map((entry) => entry.trim())
      .filter((entry) => entry.length > 0);
    return parts.length > 0 ? parts.join(', ') : null;
  }
  return null;
}

function buildAttributes(auction: AuctionDetail): Attribute[] {
  const attributes: Attribute[] = [];
  const variety = nonEmpty(auction.variety);
  if (variety) attributes.push({ label: 'Variasi', value: variety });
  if (typeof auction.size_cm === 'number' && auction.size_cm > 0) {
    attributes.push({ label: 'Ukuran', value: `${auction.size_cm} cm` });
  }
  if (typeof auction.age_months === 'number' && auction.age_months > 0) {
    attributes.push({ label: 'Umur', value: `${auction.age_months} bulan` });
  }
  const gender = nonEmpty(auction.gender);
  if (gender) attributes.push({ label: 'Jenis kelamin', value: gender });
  const breeder = nonEmpty(auction.breeder);
  if (breeder) attributes.push({ label: 'Breeder', value: breeder });
  const bloodline = nonEmpty(auction.bloodline);
  if (bloodline) attributes.push({ label: 'Bloodline', value: bloodline });
  const certificates = normalizeCertificates(auction.certificates);
  if (certificates) attributes.push({ label: 'Sertifikat', value: certificates });
  return attributes;
}

/**
 * Honest status note. The public contract carries NO cancellation reason, so a
 * cancelled auction states only that it was cancelled — never an invented
 * cause.
 */
function statusNote(outcome: AuctionOutcome): string | null {
  switch (outcome.kind) {
    case 'awaiting_payment':
      return 'Item sedang menunggu penyelesaian pembayaran oleh pemenang. Lelang ini tidak tersedia untuk bid atau Beli Sekarang.';
    case 'sold_bid':
      return 'Lelang ini sudah terjual melalui kemenangan bid.';
    case 'sold_buy_now':
      return 'Lelang ini sudah terjual melalui Beli Sekarang.';
    case 'ended_without_sale':
      return 'Lelang ini berakhir tanpa penjualan.';
    case 'cancelled':
      return 'Lelang ini dibatalkan.';
    case 'lapsed':
      return 'Lelang ini tidak pernah tayang.';
    default:
      return null;
  }
}

function settlementDeadlineIso(endAt: string): string | null {
  const ms = Date.parse(endAt);
  if (!Number.isFinite(ms)) return null;
  return new Date(ms + 24 * 60 * 60 * 1000).toISOString();
}

function PriceRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3 border-b border-outline-variant/60 py-2">
      <dt className="text-sm text-ink-variant">{label}</dt>
      <dd className="text-right text-sm font-semibold">{value}</dd>
    </div>
  );
}

export function AuctionDetailView({
  auction,
  bidHistory,
}: {
  auction: AuctionDetail;
  bidHistory: Promise<BidHistoryState>;
}) {
  const title = nonEmpty(auction.title) ?? 'Lelang';
  const description = nonEmpty(auction.description);
  const outcome = deriveAuctionOutcome(auction);
  const attributes = buildAttributes(auction);

  const currentBid = typeof auction.current_bid === 'number' ? auction.current_bid : null;
  const buyNowPrice = typeof auction.buy_now_price === 'number' ? auction.buy_now_price : null;
  const bidCount = typeof auction.bid_count === 'number' ? auction.bid_count : null;
  const startAt = formatWibDateTime(auction.start_at);
  const endAt = formatWibDateTime(auction.end_at);
  const note = statusNote(outcome);

  return (
    <main className="mx-auto w-full max-w-content px-4 pb-28 pt-4 sm:px-6 lg:pb-12">
      <nav aria-label="Navigasi" className="mb-4">
        <Link href="/" className="text-sm text-ink-variant transition hover:text-ink">
          &larr; Beranda
        </Link>
      </nav>

      <div className="grid gap-8 lg:grid-cols-2 lg:gap-12">
        <div className="min-w-0">
          <MediaGallery media={auction.media ?? []} title={title} />
        </div>

        <div className="flex min-w-0 flex-col gap-6">
          <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
              <AuctionStatusBadge outcome={outcome} />
              {outcome.openForBidding ? (
                <span className="inline-flex items-center rounded-pill border border-brand-secondary/30 bg-brand-secondary/10 px-2.5 py-0.5 text-xs font-medium text-brand-secondary">
                  Bidding dibuka
                </span>
              ) : null}
            </div>

            <h1 className="break-words text-2xl font-bold leading-snug sm:text-3xl">{title}</h1>

            {(outcome.kind === 'scheduled' || outcome.kind === 'active') && (
              <AuctionCountdown
                context={outcome.kind === 'scheduled' ? 'scheduled' : 'active'}
                target={outcome.kind === 'scheduled' ? auction.start_at : auction.end_at}
                absolute={
                  outcome.kind === 'scheduled'
                    ? startAt
                      ? `Dimulai: ${startAt}`
                      : undefined
                    : endAt
                      ? `Berakhir: ${endAt}`
                      : undefined
                }
                variant="banner"
              />
            )}

            {outcome.kind === 'awaiting_payment' ? (
              <div className="flex flex-col gap-2 rounded-container border border-status-warning/30 bg-status-warning/10 p-4">
                <div className="flex items-center gap-2">
                  <svg viewBox="0 0 24 24" width={18} height={18} fill="currentColor" aria-hidden="true" className="text-status-warning dark:text-status-warning-dark">
                    <path d="M12 2a10 10 0 1 0 10 10A10.011 10.011 0 0 0 12 2Zm1 11h-4V7h2v4h2Z" />
                  </svg>
                  <span className="text-sm font-semibold">Menunggu penyelesaian pembayaran</span>
                </div>
                <p className="text-sm text-ink-variant">{note}</p>
                {(() => {
                  const deadline = settlementDeadlineIso(auction.end_at);
                  const deadlineLabel = deadline ? formatWibDateTime(deadline) : null;
                  return deadline ? (
                    <AuctionCountdown
                      context="active"
                      target={deadline}
                      absolute={deadlineLabel ? `Batas penyelesaian: ${deadlineLabel}` : undefined}
                      variant="banner"
                      runningLabel="Batas penyelesaian dalam"
                      endedLabel="Batas penyelesaian berakhir"
                    />
                  ) : null;
                })()}
              </div>
            ) : null}

            {outcome.kind !== 'scheduled' && outcome.kind !== 'active' && outcome.kind !== 'awaiting_payment' && note ? (
              <div className={`rounded-container border px-4 py-3 text-sm ${
                outcome.sold
                  ? 'border-status-success/30 bg-status-success/10 text-ink'
                  : 'border-outline-variant bg-surface-variant text-ink-variant'
              }`}>
                <p className="font-medium">{outcome.label}</p>
                <p className="mt-1 text-ink-variant">{note}</p>
              </div>
            ) : null}

            <dl className="flex flex-col">
              <PriceRow
                label="Bid saat ini"
                value={currentBid !== null ? formatIDR(currentBid) : 'Belum ada bid'}
              />
              <PriceRow label="Harga awal" value={formatIDR(auction.start_price)} />
              {buyNowPrice !== null ? (
                <PriceRow label="Beli Sekarang" value={formatIDR(buyNowPrice)} />
              ) : null}
              <PriceRow label="Kelipatan bid" value={formatIDR(auction.bid_increment)} />
            </dl>
          </div>

          {description ? (
            <section className="flex flex-col gap-2">
              <h2 className="text-base font-semibold">Deskripsi</h2>
              <p className="whitespace-pre-line break-words text-sm leading-relaxed text-ink-variant">
                {description}
              </p>
            </section>
          ) : null}

          {attributes.length > 0 ? (
            <section className="flex flex-col gap-3">
              <h2 className="text-base font-semibold">Detail</h2>
              <AttributeList attributes={attributes} />
            </section>
          ) : null}

          <section className="flex flex-col gap-2">
            <h2 className="text-base font-semibold">
              Riwayat Bid{bidCount !== null ? ` (${bidCount})` : ''}
            </h2>
            <Suspense fallback={<BidHistorySkeleton />}>
              <AuctionBidHistorySection bidHistory={bidHistory} />
            </Suspense>
          </section>

          <AuctionSellerCard auction={auction} />

          {/* App handoff notice. Sticky on mobile, inline in the column on
              desktop — the web never performs a bid, Buy Now, or chat.
              Shown only while bidding is open; otherwise the honest outcome
              status above applies. */}
          <div className="sticky bottom-0 z-30 -mx-4 border-t border-outline-variant bg-surface px-4 py-3 sm:-mx-6 sm:px-6 lg:static lg:mx-0 lg:border-0 lg:px-0 lg:py-0">
            {outcome.openForBidding ? (
              <AppHandoffNotice />
            ) : (
              <p className="text-center text-sm text-ink-variant">
                {outcome.sold
                  ? 'Lelang ini sudah terjual.'
                  : 'Lelang ini tidak menerima bid atau Beli Sekarang saat ini.'}
              </p>
            )}
          </div>
        </div>
      </div>
    </main>
  );
}

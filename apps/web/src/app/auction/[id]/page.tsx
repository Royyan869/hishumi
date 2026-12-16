import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { AuctionDetailView } from '@/components/auction/auction-detail';
import type { BidHistoryState } from '@/components/auction/auction-bid-history';
import { getAuctionBidsCached, getAuctionCached, NotFoundError } from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { fallbackSocialImage, toAbsoluteSocialImage } from '@/lib/site-url';
import type { AuctionDetail } from '@/types/auction';

// Public Auction detail carries live bidding/status. Render on demand; do not
// pre-render or serve from an uncontrolled cache.
export const dynamic = 'force-dynamic';

type PageProps = { params: Promise<{ id: string }> };

function previewImage(auction: AuctionDetail): string | null {
  const image =
    auction.media?.find((item) => item.type !== 'video' && item.url) ?? auction.media?.[0];
  return toAbsoluteSocialImage(nonEmpty(image?.url) ?? nonEmpty(auction.auction?.thumbnail_url));
}

function summary(auction: AuctionDetail): string {
  const description = nonEmpty(auction.description);
  if (description) {
    return description.length > 160 ? `${description.slice(0, 157)}...` : description;
  }
  const origin = nonEmpty(auction.public_origin_line);
  return origin ? `Lelang di HiShumi — ${origin}.` : 'Lihat detail lelang ini di HiShumi.';
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { id } = await params;
  try {
    const auction = await getAuctionCached(id);
    const title = nonEmpty(auction.title) ?? 'Lelang';
    const description = summary(auction);
    // Always absolute; the brand fallback applies when the auction carries
    // no usable media, so shares never render imageless.
    const image = previewImage(auction) ?? fallbackSocialImage();
    // S-4 Owner policy: only `scheduled` and `active` auctions are indexable.
    // `waiting_settlement`, `ended`, `cancelled` (and publicly-coarsened
    // `lapsed`) stay HTTP 200 with full history but must not be indexed.
    // Gate on the public phase (`status`), never on `lifecycle`: `scheduled`
    // carries `lifecycle=unavailable` yet is explicitly indexable.
    // Fail-closed: anything outside the allowlist is not indexable.
    const indexable = auction.status === 'scheduled' || auction.status === 'active';
    return {
      title,
      description,
      robots: indexable ? undefined : { index: false, follow: true },
      alternates: { canonical: `/auction/${id}` },
      openGraph: {
        type: 'website',
        title,
        description,
        url: `/auction/${id}`,
        images: [{ url: image }],
      },
      twitter: {
        card: 'summary_large_image',
        title,
        description,
        images: [image],
      },
    };
  } catch (error) {
    return {
      title: error instanceof NotFoundError ? 'Lelang tidak ditemukan' : 'Gagal memuat lelang',
      robots: { index: false, follow: false },
    };
  }
}

export default async function AuctionDetailPage({ params }: PageProps) {
  const { id } = await params;

  // Bid history loads INDEPENDENTLY of the entity. It is started here but
  // awaited inside a Suspense boundary BELOW entity resolution, so a bid
  // failure renders an honest inline error and can never change the auction's
  // HTTP status (a missing auction must still be 404, not a streamed 200).
  const bidHistory: Promise<BidHistoryState> = getAuctionBidsCached(id).then(
    (data) => ({ ok: true as const, data }),
    () => ({ ok: false as const }),
  );

  let auction: AuctionDetail;
  try {
    auction = await getAuctionCached(id);
  } catch (error) {
    if (error instanceof NotFoundError) {
      notFound();
    }
    throw error;
  }

  return <AuctionDetailView auction={auction} bidHistory={bidHistory} />;
}

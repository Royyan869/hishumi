import type { Metadata } from 'next';
import { cache } from 'react';
import { AuctionIndexView } from '@/components/auction/auction-index-view';
import { ApiError, getAuctionList } from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { fallbackSocialImage } from '@/lib/site-url';

// Public auction discovery carries live price/status: render on demand, never
// from an uncontrolled cache (matches Home discovery, the Post index, and
// the entity detail routes).
export const dynamic = 'force-dynamic';

// Owner decision: 20 items per index page (within the canonical backend
// contract of limit 1..50, default 20).
const INDEX_LIMIT = 20;

type PageProps = { searchParams: Promise<{ cursor?: string | string[] }> };

/**
 * First `cursor` value. The cursor is an OPAQUE backend token (an RFC3339
 * timestamp of the last item): it is trimmed for emptiness only — never
 * parsed, reconstructed, or given semantics. Whitespace-only/missing honestly
 * falls back to no cursor (first page).
 */
function parseCursor(raw: string | string[] | undefined): string | null {
  const first = Array.isArray(raw) ? raw[0] : raw;
  if (typeof first !== 'string') return null;
  const trimmed = first.trim();
  return trimmed.length > 0 ? trimmed : null;
}

// Request-scoped dedupe so generateMetadata and the page share one fetch
// (same seam as the Post and For Sale indexes). The public default browse
// sends NO status/seller_id: anonymous callers must never query
// non-discoverable surfaces (the backend answers those with a silent empty).
const getAuctionPage = cache(async (cursor: string | null) =>
  cursor === null ? getAuctionList({ limit: INDEX_LIMIT }) : getAuctionList({ cursor, limit: INDEX_LIMIT }),
);

export async function generateMetadata({ searchParams }: PageProps): Promise<Metadata> {
  const cursor = parseCursor((await searchParams).cursor);
  try {
    await getAuctionPage(cursor);
    return {
      title: 'Lelang',
      // Every cursor window shares one canonical identity: cursor values are
      // opaque navigation state, never separate SEO entities.
      alternates: { canonical: '/auction' },
      openGraph: {
        type: 'website',
        url: '/auction',
        title: 'Lelang — HiShumi',
        description:
          'Lelang koi yang sedang atau akan berlangsung di HiShumi.',
        images: [{ url: fallbackSocialImage() }],
      },
      twitter: {
        card: 'summary_large_image',
        title: 'Lelang — HiShumi',
        description:
          'Lelang koi yang sedang atau akan berlangsung di HiShumi.',
        images: [fallbackSocialImage()],
      },
    };
  } catch {
    // An upstream failure must read as a failure, never as an empty catalog.
    return {
      title: 'Gagal memuat lelang',
      alternates: { canonical: '/auction' },
      robots: { index: false, follow: false },
    };
  }
}

export default async function AuctionIndexPage({ searchParams }: PageProps) {
  const cursor = parseCursor((await searchParams).cursor);

  let response;
  try {
    response = await getAuctionPage(cursor);
  } catch (error) {
    if (error instanceof ApiError && error.status === 400) {
      // The cursor link is invalid (unknown/malformed token): an honest
      // invalid-link note with a way back, not a crash and not an empty
      // catalog. Genuine upstream failures (5xx/network) still throw to the
      // error boundary so they read as failures, never as empty lists.
      return <AuctionIndexView items={[]} cursor={cursor} nextCursor={null} invalidCursor />;
    }
    throw error;
  }

  const items = response.data ?? [];
  // A next control renders ONLY on joint proof: the backend claims more AND
  // supplies the opaque token to get there (a terminal window carries
  // next_cursor:""). Never claim a next page otherwise.
  const nextCursor = response.has_more === true ? nonEmpty(response.next_cursor) : null;

  return <AuctionIndexView items={items} cursor={cursor} nextCursor={nextCursor} />;
}

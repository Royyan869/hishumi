import type { Metadata } from 'next';
import { HomeView, type SectionResult } from '@/components/home/home-view';
import { getAuctionList, getForSaleList } from '@/lib/api';
import { fallbackSocialImage } from '@/lib/site-url';
import type { ForSaleDetail } from '@/types/for-sale';
import type { AuctionDetail } from '@/types/auction';

// Discovery carries live price/status: render on demand, never from an
// uncontrolled cache (matches the entity detail routes).
export const dynamic = 'force-dynamic';

// Small first page — Home is a discovery entry point, not a full listing.
// Homepage grids render at most two rows per section (2/3/4/6 columns across
// base/sm/md/lg), so request the lg maximum of 12 items per category.
const HOME_LIMIT = 12;

export const metadata: Metadata = {
  alternates: { canonical: '/' },
  openGraph: {
    type: 'website',
    url: '/',
    title: 'Jual Beli dan Terhubung dalam Komunitas Koi — HiShumi',
    description:
      'HiShumi menghadirkan ruang untuk menjelajahi produk, mengikuti lelang, dan terhubung dengan komunitas melalui berbagi informasi serta pengalaman.',
    images: [{ url: fallbackSocialImage() }],
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Jual Beli dan Terhubung dalam Komunitas Koi — HiShumi',
    description:
      'HiShumi menghadirkan ruang untuk menjelajahi produk, mengikuti lelang, dan terhubung dengan komunitas melalui berbagi informasi serta pengalaman.',
    images: [fallbackSocialImage()],
  },
};

export default async function HomePage() {
  // Each section is settled independently: a failed section renders an honest
  // error note and must never be coerced into an empty list or a non-200 status.
  const [forSale, auctions] = await Promise.all([
    getForSaleList({ limit: HOME_LIMIT }).then(
      (response): SectionResult<ForSaleDetail> => ({
        ok: true,
        items: response.for_sales ?? [],
      }),
      (): SectionResult<ForSaleDetail> => ({ ok: false }),
    ),
    getAuctionList({ limit: HOME_LIMIT }).then(
      (response): SectionResult<AuctionDetail> => ({ ok: true, items: response.data ?? [] }),
      (): SectionResult<AuctionDetail> => ({ ok: false }),
    ),
  ]);

  return (
    <>
      <HomeView forSale={forSale} auctions={auctions} />
    </>
  );
}

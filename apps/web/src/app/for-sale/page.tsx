import type { Metadata } from 'next';
import { cache } from 'react';
import { ForSaleIndexView } from '@/components/for-sale/for-sale-index-view';
import { getForSaleList } from '@/lib/api';
import { fallbackSocialImage } from '@/lib/site-url';
import type { ForSaleDetail } from '@/types/for-sale';

// Public catalog carries live price/status: render on demand, never from an
// uncontrolled cache (matches the entity detail routes and Home).
export const dynamic = 'force-dynamic';

// One page of the catalog — same discovery page size class as Home (small
// first page; pagination carries visitors deeper).
const INDEX_LIMIT = 12;

type PageProps = { searchParams: Promise<{ page?: string | string[] }> };

/** First `page` value; a non-positive/invalid value honestly falls back to 1. */
function parsePage(raw: string | string[] | undefined): number {
  const first = Array.isArray(raw) ? raw[0] : raw;
  if (typeof first !== 'string' || !/^[1-9]\d*$/.test(first)) {
    return 1;
  }
  const page = Number(first);
  return Number.isSafeInteger(page) ? page : 1;
}

// Request-scoped dedupe so generateMetadata and the page share one fetch
// (same seam as the entity detail routes).
const getCatalogPage = cache(async (page: number) =>
  getForSaleList({ page, limit: INDEX_LIMIT }),
);

export async function generateMetadata({ searchParams }: PageProps): Promise<Metadata> {
  const page = parsePage((await searchParams).page);
  try {
    await getCatalogPage(page);
    return {
      title: 'For Sale',
      alternates: { canonical: '/for-sale' },
      openGraph: {
        type: 'website',
        url: '/for-sale',
        title: 'For Sale — HiShumi',
        description:
          'Katalog publik produk koi yang tersedia di HiShumi.',
        images: [{ url: fallbackSocialImage() }],
      },
      twitter: {
        card: 'summary_large_image',
        title: 'For Sale — HiShumi',
        description:
          'Katalog publik produk koi yang tersedia di HiShumi.',
        images: [fallbackSocialImage()],
      },
    };
  } catch {
    // An upstream failure must read as a failure, never as an empty catalog.
    return {
      title: 'Gagal memuat katalog',
      alternates: { canonical: '/for-sale' },
      robots: { index: false, follow: false },
    };
  }
}

export default async function ForSaleIndexPage({ searchParams }: PageProps) {
  const page = parsePage((await searchParams).page);

  const response = await getCatalogPage(page);
  const items: ForSaleDetail[] = response.for_sales ?? [];
  // Backend owns the continuation decision; never re-derive from page length.
  const hasMore = response.has_more ?? false;

  return <ForSaleIndexView items={items} page={page} hasMore={hasMore} />;
}

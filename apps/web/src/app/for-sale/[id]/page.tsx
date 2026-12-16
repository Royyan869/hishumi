import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { ForSaleDetailView } from '@/components/for-sale/for-sale-detail';
import { getForSaleCached, NotFoundError } from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { fallbackSocialImage, toAbsoluteSocialImage } from '@/lib/site-url';
import type { ForSaleDetail } from '@/types/for-sale';

// Public For Sale detail carries live price/status. Render on demand; do not
// pre-render or serve from an uncontrolled cache.
export const dynamic = 'force-dynamic';

type PageProps = { params: Promise<{ id: string }> };

function previewImage(sale: ForSaleDetail): string | null {
  const image = sale.media?.find((item) => item.type !== 'video' && item.url) ?? sale.media?.[0];
  return toAbsoluteSocialImage(nonEmpty(image?.url) ?? nonEmpty(sale.for_sale?.thumbnail));
}

function summary(sale: ForSaleDetail): string {
  const description = nonEmpty(sale.description);
  if (description) {
    return description.length > 160 ? `${description.slice(0, 157)}...` : description;
  }
  const origin = nonEmpty(sale.public_origin_line);
  return origin
    ? `For Sale di HiShumi — ${origin}.`
    : 'Lihat detail produk For Sale ini di HiShumi.';
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { id } = await params;
  try {
    const sale = await getForSaleCached(id);
    const title = nonEmpty(sale.title) ?? 'For Sale';
    const description = summary(sale);
    // Always absolute; the brand fallback applies when the listing carries
    // no usable media, so shares never render imageless.
    const image = previewImage(sale) ?? fallbackSocialImage();
    // S-4 Owner policy: only `active` listings are indexable. `sold` and
    // `withdrawn` (wire `sold`/`unavailable`) stay HTTP 200 with full content
    // but must not be indexed. `deferred`/unknown ids keep the existing 404
    // via NotFoundError below. Fail-closed: anything that is not `active`
    // is treated as not indexable.
    const indexable = sale.status === 'active';
    return {
      title,
      description,
      robots: indexable ? undefined : { index: false, follow: true },
      alternates: { canonical: `/for-sale/${id}` },
      openGraph: {
        type: 'website',
        title,
        description,
        url: `/for-sale/${id}`,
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
      title: error instanceof NotFoundError ? 'Produk tidak ditemukan' : 'Gagal memuat produk',
      robots: { index: false, follow: false },
    };
  }
}

export default async function ForSaleDetailPage({ params }: PageProps) {
  const { id } = await params;

  let sale: ForSaleDetail;
  try {
    sale = await getForSaleCached(id);
  } catch (error) {
    if (error instanceof NotFoundError) {
      notFound();
    }
    throw error;
  }

  return <ForSaleDetailView sale={sale} />;
}

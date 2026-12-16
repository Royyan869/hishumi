import Link from 'next/link';
import { formatIDR, nonEmpty } from '@/lib/format';
import type { ForSaleDetail, ForSaleListResponse } from '@/types/for-sale';
import { CardImage, cardImage } from '@/components/card-image';

/**
 * Independent For Sale list fetch result — a list failure never hides the
 * profile identity (mirrors the content-list / bid-history seam).
 */
export type ForSaleState = { ok: true; data: ForSaleListResponse } | { ok: false };

export function ForSaleSkeleton() {
  return (
    <div className="grid grid-cols-2 gap-3 sm:grid-cols-3" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-40 animate-pulse rounded-container bg-surface-variant" />
      ))}
    </div>
  );
}

/**
 * Canonical card preview via `cardImage()`, with the legacy
 * `for_sale.thumbnail` kept only as a last-resort fallback for wires that
 * carry no usable media block. `cardImage()` never returns a raw video file
 * into `<img>` (video contributes its poster only), which the previous local
 * `saleImage()` did not guarantee when the first item was a video without a
 * thumbnail.
 */
function saleImage(sale: ForSaleDetail): string | null {
  return cardImage(sale.media) ?? nonEmpty(sale.for_sale?.thumbnail);
}

/**
 * Public For Sale card for the profile surface. Links to the canonical For
 * Sale detail route. Renders only what the wire carries — title, price,
 * first media thumbnail — never `total` (the backend defines it as a
 * minimum, not an exact count) and never fabricated stock/status.
 */
function ForSaleCard({ sale }: { sale: ForSaleDetail }) {
  const title = nonEmpty(sale.title) ?? 'For Sale';
  const image = saleImage(sale);
  const price = typeof sale.price === 'number' ? formatIDR(sale.price) : null;

  return (
    <Link
      href={`/for-sale/${sale.id}`}
      className="group flex flex-col overflow-hidden rounded-container border border-outline-variant bg-surface transition hover:border-outline"
    >
      <CardImage src={image} alt={title} />
      <div className="flex flex-1 flex-col gap-2 p-3">
        <p className="line-clamp-2 text-sm font-semibold leading-snug group-hover:underline">
          {title}
        </p>
        {price ? <p className="text-base font-bold text-brand-primary">{price}</p> : null}
      </div>
    </Link>
  );
}

/**
 * Public read-only list of a seller's For Sale listings on their profile
 * (GET /api/v1/for-sale?seller_id=... — the backend's public seller page:
 * active + in-stock only). Renders exactly what the first page returns —
 * never a composer, never fabricated items, and never `total` as a count. A
 * fetch failure renders an honest inline note without changing the profile's
 * HTTP status; an empty list is an honest empty state.
 */
export async function ProfileForSaleSection({
  forSale,
}: {
  forSale: Promise<ForSaleState>;
}) {
  const state = await forSale;

  if (!state.ok) {
    return (
      <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
        Produk For Sale tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.
      </p>
    );
  }

  const items = state.data.for_sales ?? [];
  if (items.length === 0) {
    return <p className="text-sm text-ink-variant">Belum ada produk For Sale.</p>;
  }

  return (
    <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3">
      {items.map((sale) => (
        <ForSaleCard key={sale.id} sale={sale} />
      ))}
    </div>
  );
}

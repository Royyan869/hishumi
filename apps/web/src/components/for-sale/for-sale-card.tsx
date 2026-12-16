import Link from 'next/link';
import { formatIDR, nonEmpty } from '@/lib/format';
import type { ForSaleDetail } from '@/types/for-sale';
import { CardImage, cardImage } from '@/components/card-image';

/**
 * Canonical public For Sale list card (Home discovery + /for-sale index).
 * Mirrors Flutter marketplace card style: media with optional Nego overlay,
 * title, variety·size identity, price — no status badge or seller on card.
 */
export function ForSaleCard({ sale }: { sale: ForSaleDetail }) {
  const title = nonEmpty(sale.title) ?? 'For Sale';
  const variety = nonEmpty(sale.variety);
  const identity =
    variety || typeof sale.size_cm === 'number'
      ? [variety, typeof sale.size_cm === 'number' && sale.size_cm > 0 ? `${sale.size_cm} cm` : null]
          .filter(Boolean)
          .join(' · ')
      : null;
  return (
    <article className="group flex flex-col overflow-hidden rounded-container border border-outline-variant bg-surface transition hover:border-outline">
      <Link href={`/for-sale/${sale.id}`} className="flex flex-col">
        <CardImage
          src={cardImage(sale.media)}
          alt={title}
          endOverlay={
            sale.negotiation_enabled ? (
              <span className="inline-flex items-center rounded-pill bg-surface/95 px-1.5 py-px text-xs font-semibold text-ink shadow-sm">
                Nego
              </span>
            ) : undefined
          }
        />
        <div className="flex flex-1 flex-col gap-1 p-2">
          <h3 className="line-clamp-2 text-sm font-semibold leading-snug group-hover:underline">
            {title}
          </h3>
          {identity ? <p className="truncate text-xs text-ink-variant">{identity}</p> : null}
          <p className="text-[15px] font-bold leading-snug text-brand-primary">{formatIDR(sale.price)}</p>
        </div>
      </Link>
    </article>
  );
}

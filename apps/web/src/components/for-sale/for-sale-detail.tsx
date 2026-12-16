import Link from 'next/link';
import type { ForSaleDetail } from '@/types/for-sale';
import { formatIDR, nonEmpty } from '@/lib/format';
import { stockAttributeValue, stockAvailability } from '@/lib/for-sale-stock';
import { AttributeList, type Attribute } from '@/components/attribute-list';
import { AppHandoffNotice } from '@/components/app-handoff-notice';
import { MediaGallery } from '@/components/media-gallery';
import { SellerCard } from '@/components/for-sale/seller-card';
import { StatusBadge } from '@/components/for-sale/status-badge';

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

function buildAttributes(sale: ForSaleDetail): Attribute[] {
  const attributes: Attribute[] = [];
  const variety = nonEmpty(sale.variety);
  if (variety) attributes.push({ label: 'Variasi', value: variety });
  if (typeof sale.size_cm === 'number' && sale.size_cm > 0) {
    attributes.push({ label: 'Ukuran', value: `${sale.size_cm} cm` });
  }
  if (typeof sale.age_months === 'number' && sale.age_months > 0) {
    attributes.push({ label: 'Umur', value: `${sale.age_months} bulan` });
  }
  const gender = nonEmpty(sale.gender);
  if (gender) attributes.push({ label: 'Jenis kelamin', value: gender });
  const breeder = nonEmpty(sale.breeder);
  if (breeder) attributes.push({ label: 'Breeder', value: breeder });
  const bloodline = nonEmpty(sale.bloodline);
  if (bloodline) attributes.push({ label: 'Bloodline', value: bloodline });
  const certificates = normalizeCertificates(sale.certificates);
  if (certificates) attributes.push({ label: 'Sertifikat', value: certificates });
  // Inventory-aware: only an `inventory` listing shows a stock row.
  // A `unique` item never shows stock information. The mode comes from
  // `inventory_model` — never infer it from `quantity`.
  const stockValue = stockAttributeValue(sale);
  if (stockValue !== null) {
    attributes.push({ label: 'Stok', value: stockValue });
  }
  return attributes;
}

export function ForSaleDetailView({ sale }: { sale: ForSaleDetail }) {
  const title = nonEmpty(sale.title) ?? 'For Sale';
  const description = nonEmpty(sale.description);
  const attributes = buildAttributes(sale);
  const availability = stockAvailability(sale);
  const status = sale.status || 'unavailable';
  const isAvailable = status === 'active';

  return (
    <main className="mx-auto w-full max-w-content px-4 pb-28 pt-4 sm:px-6 lg:pb-12">
      <nav aria-label="Navigasi" className="mb-4">
        <Link href="/" className="text-sm text-ink-variant transition hover:text-ink">
          &larr; Beranda
        </Link>
      </nav>

      <div className="grid gap-8 lg:grid-cols-2 lg:gap-12">
        <div className="min-w-0">
          <MediaGallery media={sale.media ?? []} title={title} />
        </div>

        <div className="flex min-w-0 flex-col gap-6">
          <div className="flex flex-col gap-3">
            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge status={status} />
            </div>
            <h1 className="break-words text-2xl font-bold leading-snug sm:text-3xl">{title}</h1>

            <section className="rounded-container border border-outline-variant bg-surface p-4">
              <div className="flex items-center justify-between gap-3">
                <p className="text-2xl font-bold text-brand-primary sm:text-3xl">
                  {formatIDR(sale.price)}
                </p>
                {sale.negotiation_enabled ? (
                  <span className="inline-flex items-center rounded-pill border border-brand-secondary/30 bg-brand-secondary/10 px-2.5 py-1 text-xs font-medium text-brand-secondary">
                    Bisa nego
                  </span>
                ) : null}
              </div>
              {availability === null ? null : availability.kind === 'out' ? (
                <p className="mt-3 text-sm text-ink-variant">Stok habis</p>
              ) : availability.kind === 'last' ? (
                <p className="mt-3 text-sm text-ink-variant">Tersisa 1</p>
              ) : (
                <p className="mt-3 text-sm text-ink-variant">Stok tersedia: {availability.count}</p>
              )}
              {!isAvailable ? (
                <p className="mt-3 rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
                  Produk ini tidak lagi tersedia untuk dibeli.
                </p>
              ) : null}
            </section>
          </div>

          {(description || attributes.length > 0) ? (
            <section className="rounded-container border border-outline-variant bg-surface p-4">
              <h2 className="mb-3 text-base font-semibold">Detail Produk</h2>
              <div className="flex flex-col gap-4">
                {attributes.length > 0 ? <AttributeList attributes={attributes} /> : null}
                {description ? (
                  <div className="flex flex-col gap-1">
                    <h3 className="text-sm font-medium">Deskripsi</h3>
                    <p className="whitespace-pre-line break-words text-sm leading-relaxed text-ink-variant">
                      {description}
                    </p>
                  </div>
                ) : null}
              </div>
            </section>
          ) : null}

          <SellerCard sale={sale} />

          {/* App handoff notice. Sticky on mobile, inline in the column on desktop.
              Shown only while the listing is available; otherwise the honest
              closed-product status above applies. */}
          <div className="sticky bottom-0 z-30 -mx-4 border-t border-outline-variant bg-surface px-4 py-3 sm:-mx-6 sm:px-6 lg:static lg:mx-0 lg:border-0 lg:px-0 lg:py-0">
            {isAvailable ? (
              <AppHandoffNotice />
            ) : (
              <p className="text-center text-sm text-ink-variant">
                Pembelian ditutup untuk produk ini.
              </p>
            )}
          </div>
        </div>
      </div>
    </main>
  );
}

import Link from 'next/link';
import type { ForSaleDetail } from '@/types/for-sale';
import { ForSaleCard } from '@/components/for-sale/for-sale-card';

function Note({ children }: { children: React.ReactNode }) {
  return (
    <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
      {children}
    </p>
  );
}

/**
 * Public For Sale catalog (GET /api/v1/for-sale?page=&limit=). The backend's
 * `total` is an exact eligible count and `has_more` is its own continuation
 * flag, so pagination uses the backend's answer instead of guessing from a
 * full page. An over-shot page renders an honest empty note with a way back.
 * Never fabricates counts, never mutates.
 */
export function ForSaleIndexView({
  items,
  page,
  hasMore,
}: {
  items: ForSaleDetail[];
  page: number;
  hasMore: boolean;
}) {
  const hasNext = hasMore;
  const hasPrev = page > 1;

  return (
    <main className="mx-auto flex w-full max-w-content flex-col gap-6 px-4 py-10 sm:px-6">
      <nav aria-label="Navigasi" className="text-sm text-ink-variant">
        <Link href="/" className="transition hover:text-ink">
          &larr; Beranda
        </Link>
      </nav>

      <header className="flex flex-col gap-1">
        <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">For Sale</h1>
        <p className="text-base text-ink-variant">
          Katalog publik produk koi yang tersedia untuk dibeli di HiShumi.
        </p>
      </header>

      {items.length === 0 ? (
        <Note>
          {hasPrev
            ? 'Tidak ada produk pada halaman ini. Kembali ke halaman pertama untuk melihat katalog.'
            : 'Belum ada produk For Sale yang tersedia untuk publik saat ini.'}
        </Note>
      ) : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-3 lg:grid-cols-5">
          {items.map((sale) => (
            <ForSaleCard key={sale.id} sale={sale} />
          ))}
        </div>
      )}

      {hasPrev || hasNext ? (
        <nav aria-label="Paginasi" className="flex items-center justify-between gap-4 pt-2">
          {hasPrev ? (
            <Link
              href={page <= 2 ? '/for-sale' : `/for-sale?page=${page - 1}`}
              className="inline-flex h-11 items-center justify-center rounded-button border border-outline-variant bg-surface px-5 text-sm font-semibold transition hover:bg-surface-variant"
            >
              Halaman sebelumnya
            </Link>
          ) : (
            <span />
          )}
          <span className="text-sm text-ink-variant">Halaman {page}</span>
          {hasNext ? (
            <Link
              href={`/for-sale?page=${page + 1}`}
              className="inline-flex h-11 items-center justify-center rounded-button border border-outline-variant bg-surface px-5 text-sm font-semibold transition hover:bg-surface-variant"
            >
              Halaman berikutnya
            </Link>
          ) : (
            <span />
          )}
        </nav>
      ) : null}
    </main>
  );
}

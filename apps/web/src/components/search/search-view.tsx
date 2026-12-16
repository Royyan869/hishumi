import Link from 'next/link';
import { SearchResultsList, SEARCH_LABELS, SEARCH_TYPES, type SearchType } from '@/components/search/search-results';
import type { SearchResults } from '@/lib/api';

export const SEARCH_QUERY_PARAM = 'q';
export const SEARCH_PAGE_SIZE = 12;

function buildSearchHref(query: string, type: SearchType, offset = 0, cursor?: string | null) {
  const params = new URLSearchParams({ q: query });
  if (type !== 'all') params.set('type', type);
  if (offset > 0) params.set('offset', String(offset));
  if (cursor) params.set('cursor', cursor);
  return `/search?${params.toString()}`;
}

export function SearchView({
  query,
  type,
  offset,
  cursor = null,
  results,
}: {
  query: string | null;
  type: SearchType;
  offset: number;
  cursor?: string | null;
  results: SearchResults | null;
}) {
  if (!query || !results) {
    return (
      <main className="mx-auto flex w-full max-w-content flex-col gap-4 px-4 py-10 sm:px-6">
        <h1 className="text-3xl font-bold tracking-tight">Cari di HiShumi</h1>
        <p className="max-w-2xl text-ink-variant">
          Cari koi, produk, lelang, postingan, atau anggota komunitas. Gunakan kapsul Cari di bagian atas untuk mulai.
        </p>
        <Link href="/" className="text-sm font-medium text-brand-primary hover:underline">Kembali ke beranda →</Link>
      </main>
    );
  }

  const tabCount = (tab: SearchType) => {
    if (!results) return null;
    if (tab === 'posts') return results.posts.ok ? results.posts.total : null;
    if (tab === 'users') return results.users.ok ? results.users.total : null;
    if (tab === 'auctions') return results.auctions.ok ? results.auctions.total : null;
    return null;
  };

  const more = type === 'posts'
    ? results.posts.ok && results.posts.hasMore
    : type === 'users'
      ? results.users.ok && results.users.hasMore
      : type === 'auctions'
        ? results.auctions.ok && results.auctions.hasMore
        : type === 'for-sale' && results.forSale.ok && results.forSale.hasMore;
  const nextOffset = offset + SEARCH_PAGE_SIZE;
  const nextCursor = type === 'for-sale' && results.forSale.ok ? results.forSale.nextCursor : null;

  const retryHref = buildSearchHref(query, type, offset, type === 'for-sale' ? cursor : null);

  return (
    <main className="mx-auto flex w-full max-w-content flex-col gap-6 px-4 py-8 sm:px-6 sm:py-10">
      <header className="flex flex-col gap-2">
        <p className="text-sm font-medium text-ink-variant">Hasil pencarian</p>
        <h1 className="break-words text-2xl font-bold tracking-tight sm:text-3xl">“{query}”</h1>
      </header>

      <nav aria-label="Kategori hasil pencarian" className="flex gap-2 overflow-x-auto border-b border-outline-variant pb-2">
        {SEARCH_TYPES.map((tab) => {
          const href = buildSearchHref(query, tab);
          const count = tabCount(tab);
          return (
            <Link
              key={tab}
              href={href}
              aria-current={type === tab ? 'page' : undefined}
              className={`shrink-0 rounded-pill px-4 py-2 text-sm font-medium transition ${type === tab ? 'bg-brand-primary text-white' : 'text-ink-variant hover:bg-surface-variant hover:text-ink'}`}
            >
              {SEARCH_LABELS[tab]}{count !== null ? ` · ${count}` : ''}
            </Link>
          );
        })}
      </nav>

      <SearchResultsList type={type} results={results} retryHref={retryHref} />

      {more ? (
        <nav aria-label="Halaman hasil pencarian" className="flex justify-end">
          {type === 'for-sale' && nextCursor ? (
            <Link href={buildSearchHref(query, type, 0, nextCursor)} className="rounded-button border border-outline-variant px-4 py-2 text-sm font-semibold hover:bg-surface-variant">Hasil berikutnya →</Link>
          ) : type !== 'all' && type !== 'for-sale' ? (
            <Link href={buildSearchHref(query, type, nextOffset)} className="rounded-button border border-outline-variant px-4 py-2 text-sm font-semibold hover:bg-surface-variant">Hasil berikutnya →</Link>
          ) : null}
        </nav>
      ) : null}
    </main>
  );
}

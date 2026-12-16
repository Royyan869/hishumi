import type { Metadata } from 'next';
import { SEARCH_PAGE_SIZE, SEARCH_QUERY_PARAM, SearchView } from '@/components/search/search-view';
import { isSearchType, type SearchType } from '@/components/search/search-results';
import { fallbackSocialImage } from '@/lib/site-url';
import { searchPublic, type SearchResults } from '@/lib/api';

export const metadata: Metadata = {
  title: 'Cari',
  alternates: { canonical: '/search' },
  robots: { index: false, follow: true },
  openGraph: {
    type: 'website',
    url: '/search',
    title: 'Cari — HiShumi',
    description: 'Cari koi, produk, lelang, postingan, dan anggota komunitas HiShumi.',
    images: [{ url: fallbackSocialImage() }],
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Cari — HiShumi',
    description: 'Cari koi, produk, lelang, postingan, dan anggota komunitas HiShumi.',
    images: [fallbackSocialImage()],
  },
};

type PageProps = {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
};

/** First `q` value; whitespace-only/missing honestly falls back to no query. */
function first(raw: string | string[] | undefined): string | undefined {
  const first = Array.isArray(raw) ? raw[0] : raw;
  return typeof first === 'string' ? first : undefined;
}

function parseQuery(raw: string | string[] | undefined): string | null {
  const trimmed = first(raw)?.trim() ?? '';
  return trimmed.length >= 2 && trimmed.length <= 120 ? trimmed : null;
}

function parseOffset(raw: string | string[] | undefined): number {
  const value = first(raw);
  if (!value || !/^(0|[1-9]\d*)$/.test(value)) return 0;
  const offset = Number(value);
  return Number.isSafeInteger(offset) ? Math.floor(offset / SEARCH_PAGE_SIZE) * SEARCH_PAGE_SIZE : 0;
}

export default async function SearchPage({ searchParams }: PageProps) {
  const params = await searchParams;
  const query = parseQuery(params[SEARCH_QUERY_PARAM]);
  const rawType = first(params.type);
  const type: SearchType = isSearchType(rawType) ? rawType : 'all';
  const offset = parseOffset(params.offset);
  const rawCursor = first(params.cursor)?.trim() || null;
  let results: SearchResults | null = null;

  if (query) {
    results = await searchPublic(query, SEARCH_PAGE_SIZE, { type, offset, cursor: rawCursor });
  }

  return <SearchView query={query} type={type} offset={offset} cursor={rawCursor} results={results} />;
}

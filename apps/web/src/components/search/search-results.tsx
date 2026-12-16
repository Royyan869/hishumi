import Link from 'next/link';
import type { ReactNode } from 'react';
import { formatIDR, formatWibDateTime, nonEmpty } from '@/lib/format';
import type {
  SearchAuctionResult,
  SearchForSaleResult,
  SearchPostResult,
  SearchResults,
  SearchUserResult,
} from '@/lib/api';

export const SEARCH_TYPES = ['all', 'posts', 'users', 'for-sale', 'auctions'] as const;
export type SearchType = (typeof SEARCH_TYPES)[number];

export const SEARCH_LABELS: Record<SearchType, string> = {
  all: 'Semua',
  posts: 'Postingan',
  users: 'Pengguna',
  'for-sale': 'For Sale',
  auctions: 'Lelang',
};

export function isSearchType(value: string | undefined): value is SearchType {
  return SEARCH_TYPES.includes(value as SearchType);
}
function Thumbnail({ src, alt }: { src?: string | null; alt: string }) {
  return (
    <div className="h-14 w-14 shrink-0 overflow-hidden rounded-button bg-surface-variant sm:h-16 sm:w-16">
      {src ? <img src={src} alt={alt} className="h-full w-full object-cover" loading="lazy" /> : null}
    </div>
  );
}

function UserRow({ user }: { user: SearchUserResult }) {
  const username = nonEmpty(user.username) ?? 'Pengguna HiShumi';
  return (
    <Link
      href={`/profile/${user.id}`}
      className="flex items-center gap-3 rounded-container border border-outline-variant p-3 transition hover:bg-surface-variant"
    >
      <Thumbnail src={user.avatar_url} alt={username} />
      <div className="min-w-0">
        <p className="truncate font-semibold">{username}</p>
        <p className="text-sm text-ink-variant">Profil publik</p>
      </div>
      <span className="ml-auto text-ink-variant" aria-hidden="true">→</span>
    </Link>
  );
}

function PostRow({ post }: { post: SearchPostResult }) {
  const username = nonEmpty(post.author?.username) ?? 'Komunitas HiShumi';
  const caption = nonEmpty(post.caption) ?? 'Lihat postingan ini';
  return (
    <Link
      href={`/post/${post.id}`}
      className="flex items-center gap-3 rounded-container border border-outline-variant p-3 transition hover:bg-surface-variant"
    >
      <Thumbnail src={post.thumbnail_url} alt="" />
      <div className="min-w-0 flex-1">
        <p className="line-clamp-2 font-medium">{caption}</p>
        <p className="mt-1 truncate text-sm text-ink-variant">
          {username}{post.created_at ? ` · ${formatWibDateTime(post.created_at) ?? ''}` : ''}
        </p>
      </div>
    </Link>
  );
}

function ForSaleRow({ item }: { item: SearchForSaleResult }) {
  return (
    <Link
      href={`/for-sale/${item.id}`}
      className="flex items-center gap-3 rounded-container border border-outline-variant p-3 transition hover:bg-surface-variant"
    >
      <Thumbnail src={item.for_sale?.thumbnail_url} alt={item.title} />
      <div className="min-w-0 flex-1">
        <p className="line-clamp-2 font-semibold">{item.title}</p>
        {nonEmpty(item.variety) ? <p className="mt-1 truncate text-sm text-ink-variant">{item.variety}</p> : null}
        <p className="mt-1 text-sm font-bold text-brand-primary">{formatIDR(item.price)}</p>
      </div>
    </Link>
  );
}

function AuctionRow({ auction }: { auction: SearchAuctionResult }) {
  const phase = auction.status === 'active' ? 'Sedang berlangsung' : 'Terjadwal';
  return (
    <Link
      href={`/auction/${auction.id}`}
      className="flex items-center gap-3 rounded-container border border-outline-variant p-3 transition hover:bg-surface-variant"
    >
      <Thumbnail src={auction.thumbnail_url} alt={auction.title} />
      <div className="min-w-0 flex-1">
        <p className="line-clamp-2 font-semibold">{auction.title}</p>
        <p className="mt-1 truncate text-sm text-ink-variant">
          {phase}{auction.end_at ? ` · berakhir ${formatWibDateTime(auction.end_at) ?? ''}` : ''}
        </p>
        <p className="mt-1 text-sm font-bold text-brand-primary">
          {formatIDR(auction.current_bid ?? auction.start_price)}
        </p>
      </div>
    </Link>
  );
}

function Group<T>({
  label,
  items,
  render,
  href,
}: {
  label: string;
  items: T[];
  render: (item: T) => ReactNode;
  href: string;
}) {
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">{label}</h2>
        <Link href={href} className="text-xs font-medium text-brand-primary hover:underline">Lihat semua</Link>
      </div>
      <div className="flex flex-col gap-2">{items.map((item, index) => <div key={index}>{render(item)}</div>)}</div>
    </section>
  );
}

export function QuickSearchResults({
  query,
  results,
}: {
  query: string;
  results: SearchResults;
}) {
  const params = new URLSearchParams({ q: query });
  const availableCount = [results.posts, results.users, results.forSale, results.auctions]
    .filter((section) => section.ok).length;
  const found = (results.users.ok && results.users.items.length > 0)
    || (results.forSale.ok && results.forSale.items.length > 0)
    || (results.auctions.ok && results.auctions.items.length > 0)
    || (results.posts.ok && results.posts.items.length > 0);
  if (!found) {
    return (
      <p className="px-2 py-3 text-sm text-ink-variant">
        {availableCount === 0
          ? 'Pencarian sedang tidak tersedia. Coba lagi sebentar.'
          : availableCount < 4
            ? 'Sebagian kategori pencarian sedang tidak tersedia.'
            : 'Belum ada hasil yang cocok.'}
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-5">
      <Group label="Pengguna" items={results.users.ok ? results.users.items : []} render={(item) => <UserRow user={item} />} href={`/search?${params}&type=users`} />
      <Group label="For Sale" items={results.forSale.ok ? results.forSale.items : []} render={(item) => <ForSaleRow item={item} />} href={`/search?${params}&type=for-sale`} />
      <Group label="Lelang" items={results.auctions.ok ? results.auctions.items : []} render={(item) => <AuctionRow auction={item} />} href={`/search?${params}&type=auctions`} />
      <Group label="Postingan" items={results.posts.ok ? results.posts.items : []} render={(item) => <PostRow post={item} />} href={`/search?${params}&type=posts`} />
      <Link href={`/search?${params}`} className="rounded-button bg-brand-primary px-4 py-3 text-center text-sm font-semibold text-white hover:opacity-90">
        Lihat semua hasil untuk “{query}”
      </Link>
    </div>
  );
}

export function SearchResultsList({
  type,
  results,
  retryHref,
}: {
  type: SearchType;
  results: SearchResults;
  retryHref?: string;
}) {
  const sections = type === 'all'
    ? SEARCH_TYPES.filter((item) => item !== 'all')
    : [type];
  const groups = sections.map((section) => {
    if (section === 'users') return { section, ok: results.users.ok, rows: results.users.ok ? results.users.items.map((item) => <UserRow key={item.id} user={item} />) : [] };
    if (section === 'posts') return { section, ok: results.posts.ok, rows: results.posts.ok ? results.posts.items.map((item) => <PostRow key={item.id} post={item} />) : [] };
    if (section === 'for-sale') return { section, ok: results.forSale.ok, rows: results.forSale.ok ? results.forSale.items.map((item) => <ForSaleRow key={item.id} item={item} />) : [] };
    return { section, ok: results.auctions.ok, rows: results.auctions.ok ? results.auctions.items.map((item) => <AuctionRow key={item.id} auction={item} />) : [] };
  });
  const unavailable = sections.every((section) => {
    if (section === 'posts') return !results.posts.ok;
    if (section === 'users') return !results.users.ok;
    if (section === 'for-sale') return !results.forSale.ok;
    return !results.auctions.ok;
  });

  if (unavailable) {
    return (
      <div className="flex flex-col gap-2 rounded-button border border-outline-variant bg-surface-variant px-4 py-3 text-sm text-ink-variant">
        <p>Pencarian sedang tidak tersedia. Coba lagi beberapa saat.</p>
        {retryHref ? <a href={retryHref} className="font-medium text-brand-primary hover:underline">Coba lagi</a> : null}
      </div>
    );
  }
  const rowCount = groups.reduce((total, group) => total + group.rows.length, 0);
  if (rowCount === 0) {
    const hasUnavailableSection = groups.some((group) => !group.ok);
    return (
      <div className="flex flex-col gap-2 rounded-button border border-outline-variant bg-surface-variant px-4 py-3 text-sm text-ink-variant">
        <p>{hasUnavailableSection
          ? 'Sebagian kategori pencarian sedang tidak tersedia, jadi hasilnya belum lengkap.'
          : 'Belum ada hasil yang cocok dengan kata kunci ini.'}</p>
        {hasUnavailableSection && retryHref ? <a href={retryHref} className="font-medium text-brand-primary hover:underline">Coba lagi</a> : null}
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-7">
      {groups.map((group) => group.rows.length > 0 ? (
        <section key={group.section} className="flex flex-col gap-3">
          {type === 'all' ? <h2 className="text-lg font-semibold">{SEARCH_LABELS[group.section]}</h2> : null}
          <div className="flex flex-col gap-3">{group.rows}</div>
        </section>
      ) : null)}
      {groups.some((group) => !group.ok) ? (
        <p className="text-sm text-ink-variant">
          Sebagian kategori pencarian sedang tidak tersedia.
          {retryHref ? <a href={retryHref} className="ml-1 font-medium text-brand-primary hover:underline">Coba lagi</a> : null}
        </p>
      ) : null}
    </div>
  );
}

import type { MetadataRoute } from 'next';
import { getAuctionList, getFeed, getForSaleList } from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { isIndexingEnabled } from '@/lib/indexing';
import { resolveSiteUrl } from '@/lib/site-url';

// Evaluated per request (same reason as robots.ts): staging may share the
// production build artifact, so the indexing gate must follow the runtime
// flag — never a build-time bake.
export const dynamic = 'force-dynamic';

// S-2 foundation: the ten approved static public identities (Batch 6
// adds the static /auction-rules page; same static-identity rules as the
// rest).
const STATIC_PATHS = ['/', '/post', '/for-sale', '/auction', '/support', '/terms', '/privacy', '/buyer-policy', '/seller-policy', '/auction-rules'] as const;

// Backend pagination contracts (verified maxima, S-4A §5).
const FEED_LIMIT = 50;
const FOR_SALE_LIMIT = 100;
const AUCTION_LIMIT = 50;
// Loop guards: a backend that never ends pagination must not hang the route.
const MAX_PAGES_PER_SOURCE = 1000;
// Under the 50k-entry sitemap protocol limit.
const MAX_URLS = 45000;

// Only these auction phases are indexable (S-4 Owner policy). The default
// public browse only returns scheduled/active, but the allowlist stays
// explicit so a wider backend default can never leak terminal URLs in.
const INDEXABLE_AUCTION_STATUSES = new Set(['scheduled', 'active']);

/** Walk the public feed cursor; every returned row is anonymous-public by backend predicate. */
async function collectPostIds(): Promise<string[]> {
  const ids: string[] = [];
  const seenCursors = new Set<string>();
  let cursor: string | null = null;
  for (let page = 0; page < MAX_PAGES_PER_SOURCE; page++) {
    const res = await getFeed({ limit: FEED_LIMIT, ...(cursor ? { cursor } : {}) });
    for (const item of res.data ?? []) {
      if (item?.id) ids.push(item.id);
    }
    if (res.has_more !== true) break;
    const next = nonEmpty(res.next_cursor);
    if (!next || seenCursors.has(next)) break;
    seenCursors.add(next);
    cursor = next;
  }
  return ids;
}

/** Walk the public For Sale catalog pages; the backend predicate admits active listings only. */
async function collectForSaleIds(): Promise<string[]> {
  const ids: string[] = [];
  for (let page = 1; page <= MAX_PAGES_PER_SOURCE; page++) {
    const res = await getForSaleList({ page, limit: FOR_SALE_LIMIT });
    const items = res.for_sales ?? [];
    for (const item of items) {
      if (item?.id) ids.push(item.id);
    }
    if (res.has_more !== true) break;
    if (items.length === 0) break;
  }
  return ids;
}

/** Walk the public auction browse; only scheduled/active phases are admitted. */
async function collectAuctionIds(): Promise<string[]> {
  const ids: string[] = [];
  const seenCursors = new Set<string>();
  let cursor: string | null = null;
  for (let page = 0; page < MAX_PAGES_PER_SOURCE; page++) {
    const res = await getAuctionList({ limit: AUCTION_LIMIT, ...(cursor ? { cursor } : {}) });
    for (const item of res.data ?? []) {
      if (item?.id && INDEXABLE_AUCTION_STATUSES.has(item.status)) ids.push(item.id);
    }
    if (res.has_more !== true) break;
    const next = nonEmpty(res.next_cursor);
    if (!next || seenCursors.has(next)) break;
    seenCursors.add(next);
    cursor = next;
  }
  return ids;
}

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  // Fail-closed (S-2): without the explicit flag, advertise nothing.
  if (!isIndexingEnabled()) {
    return [];
  }
  try {
    const [postIds, forSaleIds, auctionIds] = await Promise.all([
      collectPostIds(),
      collectForSaleIds(),
      collectAuctionIds(),
    ]);
    // Deduplicate: the same id must never appear twice, however the
    // backend windows overlap.
    const seen = new Set<string>();
    const paths: string[] = [];
    const push = (path: string) => {
      if (!seen.has(path)) {
        seen.add(path);
        paths.push(path);
      }
    };
    for (const path of STATIC_PATHS) push(path);
    for (const id of postIds) push(`/post/${id}`);
    for (const id of forSaleIds) push(`/for-sale/${id}`);
    for (const id of auctionIds) push(`/auction/${id}`);
    // Fail-closed, never partial, never over the protocol limit; no lastmod
    // (S-4: updated_at triggers are still UNPROVEN, so no time signal).
    const origin = resolveSiteUrl();
    return paths.slice(0, MAX_URLS).map((path) => ({ url: `${origin}${path}` }));
  } catch {
    // Any source failure (or pagination failure) invalidates the whole
    // collection: a partial sitemap presented as complete is worse than none.
    return [];
  }
}

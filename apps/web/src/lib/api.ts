import { cache } from 'react';
import type { ForSaleDetail, ForSaleListResponse } from '@/types/for-sale';
import type { AuctionBidsResponse, AuctionDetail, AuctionListResponse } from '@/types/auction';
import type { PublicUserProfile } from '@/types/user';
import type { PostCommentsResponse, PostDetail, UserPostsResponse } from '@/types/post';
import type { FeedListResponse } from '@/types/feed';
import type { PublicRating, RatingSummary } from '@/types/rating';

export interface SearchPostResult {
  id: string;
  caption?: string | null;
  thumbnail_url?: string | null;
  created_at?: string;
  author?: { id: string; username?: string; avatar_url?: string | null; lifecycle?: string } | null;
}

export interface SearchUserResult {
  id: string;
  username: string;
  avatar_url?: string | null;
}

export interface SearchForSaleResult {
  id: string;
  title: string;
  variety?: string | null;
  price: number;
  for_sale?: { thumbnail_url?: string | null } | null;
}

export interface SearchAuctionResult {
  id: string;
  title: string;
  status: string;
  start_price: number;
  current_bid?: number | null;
  end_at: string;
  bid_count?: number;
  variety?: string | null;
  thumbnail_url?: string | null;
}

export interface SearchResults {
  posts: { ok: true; items: SearchPostResult[]; total: number; hasMore: boolean } | { ok: false };
  users: { ok: true; items: SearchUserResult[]; total: number; hasMore: boolean } | { ok: false };
  forSale: {
    ok: true;
    items: SearchForSaleResult[];
    hasMore: boolean;
    nextCursor: string | null;
  } | { ok: false };
  auctions: { ok: true; items: SearchAuctionResult[]; total: number; hasMore: boolean } | { ok: false };
}

// Server-only API access. API_BASE_URL has no NEXT_PUBLIC_ prefix, so it is
// never inlined into the browser bundle.
const DEFAULT_BASE_URL = 'http://localhost:8080';

function apiBaseUrl(): string {
  const raw = process.env.API_BASE_URL?.trim();
  const base = raw && raw.length > 0 ? raw : DEFAULT_BASE_URL;
  return base.replace(/\/+$/, '');
}

interface ApiEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  timestamp?: string;
}

/** A reachable API returned a non-success response (5xx, network, malformed). */
export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

/** The entity does not exist, is private/unavailable, or the id is invalid. */
export class NotFoundError extends Error {
  constructor(message = 'Not found') {
    super(message);
    this.name = 'NotFoundError';
  }
}

async function fetchPublic<T>(path: string): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${apiBaseUrl()}${path}`, {
      // Public For Sale detail carries live price/status: never serve it from an
      // uncontrolled cache. Explicit no-store keeps the server render honest.
      cache: 'no-store',
      headers: { Accept: 'application/json' },
    });
  } catch {
    throw new ApiError('Unable to reach the HiShumi API', 0);
  }

  let body: ApiEnvelope<T> | undefined;
  try {
    body = (await res.json()) as ApiEnvelope<T>;
  } catch {
    body = undefined;
  }

  if (!res.ok) {
    throw new ApiError(
      body?.error?.message ?? `Request failed with status ${res.status}`,
      res.status,
      body?.error?.code,
    );
  }
  if (!body || body.success !== true || body.data === undefined) {
    throw new ApiError('Unexpected API response', res.status);
  }
  return body.data;
}

/**
 * Public federated search. Each domain can fail independently (for example,
 * when its search index is temporarily unavailable), so one outage never
 * erases successful results from the other domains.
 */
export async function searchPublic(
  query: string,
  limit = 12,
  page: { type?: string; offset?: number; cursor?: string | null } = {},
): Promise<SearchResults> {
  const offsetFor = (type: string) => (type === page.type ? page.offset ?? 0 : 0);
  const makeQuery = (type: string) => {
    const params = new URLSearchParams({ q: query, limit: String(limit) });
    const offset = offsetFor(type);
    if (type !== 'for-sale' && offset > 0) {
      params.set('offset', String(offset));
    }
    if (type === 'for-sale' && type === page.type && page.cursor) {
      params.set('cursor', page.cursor);
    }
    return params.toString();
  };

  const [posts, users, forSale, auctions] = await Promise.allSettled([
    fetchPublic<{ posts?: SearchPostResult[]; total?: number; has_more?: boolean }>(
      `/api/v1/search/posts?${makeQuery('posts')}`,
    ),
    fetchPublic<{ users?: SearchUserResult[]; total?: number }>(
      `/api/v1/search/users?${makeQuery('users')}`,
    ),
    fetchPublic<{
      for_sales?: SearchForSaleResult[];
      has_more?: boolean;
      next_cursor?: string | null;
    }>(`/api/v1/search/for-sale?${makeQuery('for-sale')}`),
    fetchPublic<{ auctions?: SearchAuctionResult[]; total?: number }>(
      `/api/v1/search/auctions?${makeQuery('auctions')}`,
    ),
  ]);

  return {
    posts:
      posts.status === 'fulfilled'
        ? {
            ok: true,
            items: posts.value.posts ?? [],
            total: posts.value.total ?? 0,
            hasMore: posts.value.has_more ?? false,
          }
        : { ok: false },
    users:
      users.status === 'fulfilled'
        ? {
            ok: true,
            items: users.value.users ?? [],
            total: users.value.total ?? 0,
            hasMore: offsetFor('users') + limit < (users.value.total ?? 0),
          }
        : { ok: false },
    forSale:
      forSale.status === 'fulfilled'
        ? {
            ok: true,
            items: forSale.value.for_sales ?? [],
            hasMore: forSale.value.has_more ?? false,
            nextCursor: forSale.value.next_cursor ?? null,
          }
        : { ok: false },
    auctions:
      auctions.status === 'fulfilled'
        ? {
            ok: true,
            items: auctions.value.auctions ?? [],
            total: auctions.value.total ?? 0,
            hasMore: offsetFor('auctions') + limit < (auctions.value.total ?? 0),
          }
        : { ok: false },
  };
}

/**
 * Fetch a public For Sale detail. 404 (not found / private / blocked) and 400
 * (invalid id) both collapse to NotFoundError, matching the backend's
 * non-leaking public contract.
 */
export async function getForSale(id: string): Promise<ForSaleDetail> {
  try {
    return await fetchPublic<ForSaleDetail>(`/api/v1/for-sale/${encodeURIComponent(id)}`);
  } catch (err) {
    if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
      throw new NotFoundError();
    }
    throw err;
  }
}

/** Request-scoped dedupe so generateMetadata and the page share one fetch. */
export const getForSaleCached = cache(getForSale);

/**
 * Fetch a public Auction detail. 404 (not found / hidden / blocked) and 400
 * (invalid id) both collapse to NotFoundError, matching the backend's
 * non-leaking public contract. Terminal auctions (ended/cancelled) still
 * return 200 — their real status is rendered, never masked as not-found.
 */
export async function getAuction(id: string): Promise<AuctionDetail> {
  try {
    return await fetchPublic<AuctionDetail>(`/api/v1/auctions/${encodeURIComponent(id)}`);
  } catch (err) {
    if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
      throw new NotFoundError();
    }
    throw err;
  }
}

export const getAuctionCached = cache(getAuction);

/**
 * Fetch the public bid history for an auction. Separate from the detail read so
 * a bid failure can never hide the auction itself.
 */
export async function getAuctionBids(id: string): Promise<AuctionBidsResponse> {
  return fetchPublic<AuctionBidsResponse>(
    `/api/v1/auctions/${encodeURIComponent(id)}/bids`,
  );
}

export const getAuctionBidsCached = cache(getAuctionBids);

/**
 * Fetch the public For Sale discovery list (active + in-stock listings from
 * market-authority sellers, newest first). Query params mirror the canonical
 * backend contract exactly: `page` (>=1), `limit` (1..100), and `seller_id`
 * (UUID — the public seller page: active + in-stock only via
 * GetPublicBySellerID; owner inventory is never reachable through this call).
 * Home browse passes only `limit`; omitting `seller_id` keeps the existing
 * discovery semantics untouched.
 */
export async function getForSaleList(
  params: { page?: number; limit?: number; seller_id?: string } = {},
): Promise<ForSaleListResponse> {
  const query = new URLSearchParams();
  if (params.page !== undefined) query.set('page', String(params.page));
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  if (params.seller_id !== undefined) query.set('seller_id', params.seller_id);
  const suffix = query.toString();
  return fetchPublic<ForSaleListResponse>(`/api/v1/for-sale${suffix ? `?${suffix}` : ''}`);
}

/**
 * Fetch the public Auction discovery list. Query params mirror the canonical
 * backend contract exactly: `status`, `seller_id`, `limit` (1..50), and
 * `cursor`. Default browse (no status/seller) is public discovery:
 * scheduled/active from market-authority sellers, cursor-paginated.
 */
export async function getAuctionList(
  params: { status?: string; seller_id?: string; limit?: number; cursor?: string } = {},
): Promise<AuctionListResponse> {
  const query = new URLSearchParams();
  if (params.status !== undefined) query.set('status', params.status);
  if (params.seller_id !== undefined) query.set('seller_id', params.seller_id);
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  if (params.cursor !== undefined) query.set('cursor', params.cursor);
  const suffix = query.toString();
  return fetchPublic<AuctionListResponse>(`/api/v1/auctions${suffix ? `?${suffix}` : ''}`);
}

/**
 * Fetch the public content feed (Guest Home canonical). Anonymous viewers get
 * global public content discovery through the same ViewerContext authority
 * the backend applies for every /feed request. Query params mirror the
 * canonical backend contract exactly: `cursor` (opaque) and `limit` (1..50,
 * default 20). Cursor format is internal — treat it as opaque, never parse it.
 */
export async function getFeed(
  params: { cursor?: string; limit?: number } = {},
): Promise<FeedListResponse> {
  const query = new URLSearchParams();
  if (params.cursor !== undefined) query.set('cursor', params.cursor);
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  const suffix = query.toString();
  return fetchPublic<FeedListResponse>(`/api/v1/feed${suffix ? `?${suffix}` : ''}`);
}

/**
 * Fetch a public profile. 404 (unknown id / soft-deleted account / blocked
 * viewer) and 400 (invalid id) both collapse to NotFoundError, matching the
 * backend's non-leaking public contract. A suspended/banned account still
 * returns 200 — its coarsened lifecycle is rendered as a degraded identity,
 * never masked as not-found.
 */
export async function getPublicProfile(id: string): Promise<PublicUserProfile> {
  try {
    return await fetchPublic<PublicUserProfile>(`/api/v1/users/${encodeURIComponent(id)}`);
  } catch (err) {
    if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
      throw new NotFoundError();
    }
    throw err;
  }
}

export const getPublicProfileCached = cache(getPublicProfile);

/**
 * Fetch the first page of a user's public Post (GET /api/v1/users/:id/
 * posts). Anonymous viewers receive the same view as authenticated
 * non-blocked viewers; the backend enforces viewer-aware visibility (public
 * only for strangers/anonymous), excludes hidden/deleted/non-active content
 * and non-active authors — no web-side filtering. Unknown users return an
 * honest empty list from the backend: the PROFILE read is the identity gate,
 * not this list. Items use the same PostResponse serializer as content
 * detail. `limit` mirrors the canonical contract (1..50, default 20); cursor
 * is opaque and unused in this slice (first page only).
 */
export async function getUserPosts(
  id: string,
  params: { limit?: number } = {},
): Promise<UserPostsResponse> {
  const query = new URLSearchParams();
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  const suffix = query.toString();
  return fetchPublic<UserPostsResponse>(
    `/api/v1/users/${encodeURIComponent(id)}/posts${suffix ? `?${suffix}` : ''}`,
  );
}

export const getUserPostsCached = cache(getUserPosts);

/** Fetch the first public page of ratings received by a seller. */
export async function getUserRatings(
  id: string,
  params: { limit?: number } = {},
): Promise<PublicRating[]> {
  const query = new URLSearchParams();
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  const suffix = query.toString();
  return fetchPublic<PublicRating[]>(
    `/api/v1/users/${encodeURIComponent(id)}/ratings${suffix ? `?${suffix}` : ''}`,
  );
}

/** Fetch the complete public received-rating summary for a seller. */
export async function getUserRatingSummary(id: string): Promise<RatingSummary> {
  return fetchPublic<RatingSummary>(
    `/api/v1/users/${encodeURIComponent(id)}/ratings/summary`,
  );
}

/** Fetch ratings publicly given by the profile owner. */
export async function getUserRatingsGiven(
  id: string,
  params: { limit?: number } = {},
): Promise<PublicRating[]> {
  const query = new URLSearchParams();
  if (params.limit !== undefined) query.set('limit', String(params.limit));
  const suffix = query.toString();
  return fetchPublic<PublicRating[]>(
    `/api/v1/users/${encodeURIComponent(id)}/ratings/given${suffix ? `?${suffix}` : ''}`,
  );
}

/** Fetch the public summary of ratings given by the profile owner. */
export async function getUserRatingGivenSummary(id: string): Promise<RatingSummary> {
  return fetchPublic<RatingSummary>(
    `/api/v1/users/${encodeURIComponent(id)}/ratings/given/summary`,
  );
}

/**
 * Fetch a public Post detail. The endpoint is anonymous-permissive but
 * non-leaking: not-found, private, followers-only (anonymous), deleted, hidden,
 * blocked, and invalid id all collapse to NotFoundError (404/400). Genuine
 * upstream failures remain 5xx.
 */
export async function getPost(id: string): Promise<PostDetail> {
  try {
    return await fetchPublic<PostDetail>(`/api/v1/posts/${encodeURIComponent(id)}`);
  } catch (err) {
    if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
      throw new NotFoundError();
    }
    throw err;
  }
}

export const getPostCached = cache(getPost);

/**
 * Fetch the public comment list for a content post. Separate from the detail
 * read so a comment failure can never hide the content itself. The backend
 * gates this list by the SAME parent-visibility authority as the detail
 * (not-found/private/followers-only/deleted/hidden parent -> 404; invalid id
 * -> 400), so both collapse to NotFoundError. Ordered created_at ASC with
 * cursor pagination (`limit` default 20, max 50); this slice reads the first
 * page only.
 */
export async function getPostComments(id: string): Promise<PostCommentsResponse> {
  try {
    return await fetchPublic<PostCommentsResponse>(
      `/api/v1/posts/${encodeURIComponent(id)}/comments`,
    );
  } catch (err) {
    if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
      throw new NotFoundError();
    }
    throw err;
  }
}

export const getPostCommentsCached = cache(getPostComments);

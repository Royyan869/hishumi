import type { UserPostsResponse } from '@/types/post';
import { PostFeedCard } from '@/components/post/post-feed-card';

/**
 * Independent user-posts fetch result — a list failure never hides the
 * profile identity (mirrors the auction bid-history / content comments seam).
 */
export type PostsState = { ok: true; data: UserPostsResponse } | { ok: false };

export function PostsSkeleton() {
  return (
    <div className="mt-3 flex w-full max-w-2xl flex-col gap-4" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-40 animate-pulse rounded-container bg-surface-variant" />
      ))}
    </div>
  );
}

/**
 * Public read-only list of a user's Post on their profile (vertical column,
 * same card as the public feed). Renders exactly what
 * GET /api/v1/users/:id/posts returns (first page only) — never a composer,
 * never fabricated items, and never `has_more`/cursor UI. A fetch failure
 * renders an honest inline note without changing the profile's HTTP status;
 * an empty list is an honest empty state.
 */
export async function ProfilePostsSection({
  posts,
}: {
  posts: Promise<PostsState>;
}) {
  const state = await posts;

  if (!state.ok) {
    return (
      <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
        Postingan tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.
      </p>
    );
  }

  const items = state.data.data ?? [];
  if (items.length === 0) {
    return <p className="text-sm text-ink-variant">Belum ada postingan.</p>;
  }

  return (
    <div className="mt-3 flex w-full max-w-2xl flex-col gap-4">
      {items.map((item) => (
        <PostFeedCard key={item.id} item={item} />
      ))}
    </div>
  );
}

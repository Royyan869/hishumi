import Link from 'next/link';
import { formatDate, nonEmpty } from '@/lib/format';
import { cardImage } from '@/components/card-image';
import { lifecycleRedactionLabel, parsePublicLifecycle } from '@/components/user/profile-lifecycle';
import { PostEngagement } from '@/components/post/post-engagement';
import { ResourceProjectionCard } from '@/components/post/resource-projection-card';
import type { ResourceProjection } from '@/types/resource-projection';

/**
 * Structural input shared by the /post feed (FeedPostItem), Home discovery
 * (FeedPostItem) and the profile post list (PostDetail). Both wire shapes
 * satisfy this without importing each other.
 */
export interface PostFeedCardItem {
  id: string;
  /** Raw author UUID — a navigation key, never rendered. */
  author_id?: string | null;
  /** "post" | "repost" (profile items carry no type). */
  type?: string | null;
  caption?: string | null;
  body?: string | null;
  created_at?: string | null;
  media?: { type?: string; url?: string; thumbnail_url?: string | null }[] | null;
  author?: {
    id?: string | null;
    username?: string | null;
    avatar_url?: string | null;
    lifecycle?: string | null;
  } | null;
  author_username?: string | null;
  author_avatar?: string | null;
  /** Canonical nested card (detail/profile-post wire) may carry author identity. */
  card?: {
    author?: {
      id?: string | null;
      username?: string | null;
      avatar_url?: string | null;
      lifecycle?: string | null;
    } | null;
  } | null;
  engagement?: { likeCount?: number; commentCount?: number } | null;
  resource_projection?: ResourceProjection | null;
}

function Avatar({ src, name }: { src: string | null; name: string }) {
  if (src) {
    return (
      <img
        src={src}
        alt={name}
        width={36}
        height={36}
        loading="lazy"
        decoding="async"
        className="h-9 w-9 shrink-0 rounded-full border border-outline-variant object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-outline-variant bg-surface-variant text-ink-variant"
    >
      <svg viewBox="0 0 24 24" width={18} height={18} fill="currentColor">
        <path d="M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9Zm0 2.25c-3.9 0-7.5 1.96-7.5 4.5V21h15v-2.25c0-2.54-3.6-4.5-7.5-4.5Z" />
      </svg>
    </span>
  );
}

/**
 * The one public post card (FB-faithful, mirrors the Flutter FeedCard):
 * vertical column, author identity first, then text, then the 4:5 media —
 * and a post without media renders NO media slot at all (never a placeholder).
 * The whole card navigates to the canonical detail route via a stretched
 * link; the author link and resource projection keep their own destinations
 * above it (never nested <a>). Engagement renders as plain counts; the web
 * never mutates.
 */
export function PostFeedCard({ item }: { item: PostFeedCardItem }) {
  const caption = nonEmpty(item.caption) ?? nonEmpty(item.body);
  const image = cardImage(item.media ?? []);
  const author = item.author ?? item.card?.author ?? null;
  const degraded = lifecycleRedactionLabel(parsePublicLifecycle(author?.lifecycle));
  const username = nonEmpty(author?.username) ?? nonEmpty(item.author_username);
  const authorName = degraded ?? (username ? `@${username}` : null);
  const avatar = degraded ? null : nonEmpty(author?.avatar_url) ?? nonEmpty(item.author_avatar);
  const created = formatDate(item.created_at);
  const likeCount = item.engagement?.likeCount ?? null;
  const commentCount = item.engagement?.commentCount ?? null;
  const isRepost = (item.type ?? '').trim().toLowerCase() === 'repost';
  const profileId = degraded ? null : nonEmpty(author?.id) ?? nonEmpty(item.author_id);
  // Show author identity when available (feed wire or detail/profile wire via card.author);
  // only hide the name/avatar when the wire carries no identity at all.
  const showName = authorName !== null;
  const showRow = showName || Boolean(created) || isRepost;

  return (
    <article className="relative flex flex-col gap-3 rounded-container border border-outline-variant bg-surface p-4 sm:p-5">
      {showRow ? (
        <div className="flex items-center gap-3">
          {showName ? <Avatar src={avatar} name={authorName} /> : null}
          <div className="min-w-0 flex-1">
            {showName ? (
              profileId ? (
                <Link
                  href={`/profile/${profileId}`}
                  className="relative z-10 block truncate text-sm font-semibold hover:underline"
                >
                  {authorName}
                </Link>
              ) : (
                <p className="truncate text-sm font-semibold">{authorName}</p>
              )
            ) : null}
            {created ? <p className="truncate text-xs text-ink-variant">{created}</p> : null}
          </div>
          {isRepost ? (
            <span className="inline-flex shrink-0 items-center rounded-badge border border-outline-variant bg-surface-variant px-2 py-0.5 text-xs text-ink-variant">
              Posting ulang
            </span>
          ) : null}
        </div>
      ) : null}

      <div className="flex min-w-0 flex-col gap-3">
        {caption ? (
          <p className="line-clamp-3 whitespace-pre-line break-words text-base leading-relaxed">
            {caption}
          </p>
        ) : (
          <p className="text-sm text-ink-variant">Postingan tanpa teks</p>
        )}
        {image ? (
          // NOTE: intentionally NOT <CardImage>. The commerce CardImage is a
          // flush-top card header (rounded-t-container, border-b only, fish
          // fallback when src is null). The post card is a padded article
          // (p-4/sm:p-5) with an inset media slot (rounded-button, full
          // border) that renders nothing when there is no image, and the
          // whole card stays clickable via the stretched-link below. Shared
          // selection authority (`cardImage()`) is reused; the container is
          // deliberately separate. 4:5 + cover per Owner decision.
          <span className="block aspect-[4/5] w-full overflow-hidden rounded-button border border-outline-variant bg-surface-variant">
            <img
              src={image}
              alt={caption ?? 'Postingan HiShumi'}
              loading="lazy"
              decoding="async"
              className="h-full w-full object-cover"
            />
          </span>
        ) : null}
      </div>

      {item.resource_projection ? (
        <div className="relative z-10">
          <ResourceProjectionCard projection={item.resource_projection} />
        </div>
      ) : null}

      <PostEngagement likeCount={likeCount} commentCount={commentCount} />

      <Link
        href={`/post/${item.id}`}
        aria-label={`Lihat postingan${authorName ? ` oleh ${authorName}` : ''}`}
        className="absolute inset-0 z-0 rounded-container focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-brand-primary"
      />
    </article>
  );
}

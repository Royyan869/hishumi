import Link from 'next/link';
import { formatDate, nonEmpty } from '@/lib/format';
import type { PostAuthorCard, PostComment, PostCommentsResponse } from '@/types/post';
import type { ResourceProjection } from '@/types/resource-projection';
import { ResourceProjectionCard } from '@/components/post/resource-projection-card';
import { lifecycleRedactionLabel, parsePublicLifecycle } from '@/components/user/profile-lifecycle';

/** Independent comment-list fetch result — a comment failure never hides the content. */
export type CommentsState = { ok: true; data: PostCommentsResponse } | { ok: false };

export function CommentsSkeleton() {
  return (
    <div className="flex flex-col gap-3" aria-hidden="true">
      {[0, 1, 2].map((index) => (
        <div key={index} className="h-14 animate-pulse rounded-button bg-surface-variant" />
      ))}
    </div>
  );
}

function CommentAvatar({ src, name }: { src: string | null; name: string }) {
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
 * Public comment author identity, read from the canonical `author` UserCard
 * (the raw `author_id` is never rendered). A degraded author lifecycle renders
 * the shared governance redaction label and suppresses the avatar — the same
 * rule the content author block uses. An ACTIVE author name links to the
 * canonical public profile (`/profile/{id}`) using the UserCard id, falling
 * back to the raw `author_id` (a navigation key). Degraded identities render
 * the redaction label as plain text — never a link.
 */
function commentIdentity(comment: PostComment): {
  name: string;
  avatar: string | null;
  profileId: string | null;
} {
  const author: PostAuthorCard | null = comment.author ?? null;
  const degraded = lifecycleRedactionLabel(parsePublicLifecycle(author?.lifecycle));
  const username = nonEmpty(author?.username);
  const profileId = degraded
    ? null
    : nonEmpty(author?.id) ?? nonEmpty(comment.author_id);
  return {
    name: degraded ?? (username ? `@${username}` : 'Pengguna HiShumi'),
    avatar: degraded ? null : nonEmpty(author?.avatar_url),
    profileId,
  };
}

/**
 * Canonical comment commerce gate. The backend persists comment references
 * for `for_sale` / `auction` targets ONLY (comment_service.go,
 * comment_handler.go `CanDirectCommerceInsert`); `post` / `profile` / `order`
 * are never valid comment references.
 *
 * Identity authority: `reference.targetType + reference.targetId` is the
 * persisted identity; `resource_projection` is derived presentation data the
 * backend resolves for that identity. The discriminator is the projection
 * envelope's `resource_type + state` — never the presence of individual
 * payload fields, and never `reference` alone (identity-only, no display
 * truth). A reference/projection identity mismatch renders nothing: the web
 * never picks one identity over the other. Anything else returns null: no
 * crash, no fabricated resource.
 */
function commentCommerceProjection(comment: PostComment): ResourceProjection | null {
  if (comment.type !== 'commerce_reference') return null;
  const projection = comment.resource_projection;
  if (!projection || typeof projection !== 'object') return null;
  if (projection.state !== 'LIVE' && projection.state !== 'TOMBSTONE') return null;
  if (projection.resource_type !== 'for_sale' && projection.resource_type !== 'auction') {
    return null;
  }
  if (!nonEmpty(projection.resource_id)) return null;
  const reference = comment.reference;
  if (!reference || typeof reference !== 'object') return null;
  if (nonEmpty(reference.targetType) !== projection.resource_type) return null;
  if (nonEmpty(reference.targetId) !== projection.resource_id) return null;
  return projection;
}

/**
 * Engagement number guard: finite non-negative numbers only. null,
 * undefined, non-numbers, and negatives hide the number. Zero is a valid
 * value and renders as 0 — callers must never use `|| 0`.
 */
function validEngagementCount(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
    ? value
    : null;
}

function CommentRow({ comment }: { comment: PostComment }) {
  const identity = commentIdentity(comment);
  const body = nonEmpty(comment.body);
  const created = formatDate(comment.created_at);
  const isReply = comment.parent_id != null;
  const commerceProjection = commentCommerceProjection(comment);

  // Read-only engagement indicators from the embedded response envelope
  // (informational labels only — never a button, link, handler, mutation,
  // or stats request). Top-level comments show like + reply counts; replies
  // show like only. null/missing hides the number, 0 renders as 0 — never
  // coerce null to zero. isLiked is intentionally not rendered (no Web
  // like control exists).
  const likeCount = validEngagementCount(comment.engagement?.likeCount);
  const replyCount = isReply
    ? null
    : validEngagementCount(comment.engagement?.replyCount);
  const indicators = (
    <div className="mt-1.5 flex items-center gap-3 text-xs text-ink-variant">
      {!isReply ? (
        <span className="inline-flex items-center gap-1">
          <svg viewBox="0 0 24 24" width={14} height={14} fill="currentColor" aria-hidden="true">
            <path d="M10 9V5l-7 7 7 7v-4.1c5 0 8.5 1.6 11 5.1-1-5-4-10-11-11z" />
          </svg>
          {replyCount !== null ? `${replyCount} Balas` : 'Balas'}
        </span>
      ) : null}
      <span className="inline-flex items-center gap-1">
        <svg viewBox="0 0 24 24" width={14} height={14} fill="currentColor" aria-hidden="true">
          <path d="M12 21s-7.5-4.9-10-9.5C.5 8 2.5 4.5 6 4.5c2 0 3.5 1.2 4.5 2.6 1-1.4 2.5-2.6 4.5-2.6 3.5 0 5.5 3.5 4 7-2.5 4.6-10 9.5-10 9.5Z" />
        </svg>
        {likeCount !== null ? `${likeCount} Suka` : 'Suka'}
      </span>
    </div>
  );

  return (
    <li
      className={`flex gap-3 border-b border-outline-variant/60 py-3 last:border-b-0 ${
        isReply ? 'pl-6' : ''
      }`}
    >
      <CommentAvatar src={identity.avatar} name={identity.name} />
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
          {identity.profileId ? (
            <Link
              href={`/profile/${identity.profileId}`}
              className="truncate text-sm font-semibold hover:underline"
            >
              {identity.name}
            </Link>
          ) : (
            <span className="truncate text-sm font-semibold">{identity.name}</span>
          )}
          {created ? <span className="text-xs text-ink-variant">{created}</span> : null}
        </div>
        {body ? (
          <p className="mt-1 whitespace-pre-line break-words text-sm leading-relaxed">{body}</p>
        ) : null}
        {indicators}
        {commerceProjection ? (
          <div className="mt-2">
            <ResourceProjectionCard projection={commerceProjection} />
          </div>
        ) : null}
      </div>
    </li>
  );
}

/**
 * Public read-only comment list for a content post. Renders exactly what the
 * canonical list endpoint returns — never a composer, never a fabricated
 * count. A fetch failure renders an honest inline note without changing the
 * content page's HTTP status.
 */
export async function PostCommentsSection({
  comments,
}: {
  comments: Promise<CommentsState>;
}) {
  const state = await comments;

  if (!state.ok) {
    return (
      <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
        Komentar tidak dapat dimuat saat ini. Muat ulang halaman untuk mencoba lagi.
      </p>
    );
  }

  const list = state.data.comments ?? [];
  if (list.length === 0) {
    return <p className="text-sm text-ink-variant">Belum ada komentar.</p>;
  }

  return (
    <ul className="flex flex-col">
      {list.map((comment) => (
        <CommentRow key={comment.id} comment={comment} />
      ))}
    </ul>
  );
}

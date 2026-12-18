import { Suspense } from 'react';
import Link from 'next/link';
import { formatDate, nonEmpty } from '@/lib/format';
import type { PostDetail } from '@/types/post';
import { MediaGallery } from '@/components/media-gallery';
import { ResourceProjectionCard } from '@/components/post/resource-projection-card';
import { lifecycleRedactionLabel, parsePublicLifecycle } from '@/components/user/profile-lifecycle';
import { PostEngagement } from '@/components/post/post-engagement';
import { IndexSidebar } from '@/components/post/post-index-view';
import {
  PostCommentsSection,
  CommentsSkeleton,
  type CommentsState,
} from '@/components/post/post-comments';

function Avatar({ src, name }: { src: string | null; name: string }) {
  if (src) {
    return (
      <img
        src={src}
        alt={name}
        width={44}
        height={44}
        loading="eager"
        decoding="async"
        className="h-11 w-11 shrink-0 rounded-full border border-outline-variant object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full border border-outline-variant bg-surface-variant text-ink-variant"
    >
      <svg viewBox="0 0 24 24" width={22} height={22} fill="currentColor">
        <path d="M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9Zm0 2.25c-3.9 0-7.5 1.96-7.5 4.5V21h15v-2.25c0-2.54-3.6-4.5-7.5-4.5Z" />
      </svg>
    </span>
  );
}

/**
 * Public author identity, read from the canonical `card.author` UserCard. The
 * raw `author_id` is never rendered. A degraded author lifecycle renders the
 * shared governance redaction label and suppresses the avatar — the same
 * vocabulary the profile surface uses. An ACTIVE author name links to the
 * canonical public profile (`/profile/{id}`); the id comes from the UserCard,
 * falling back to the raw `author_id` (a navigation key, never displayed).
 * A degraded identity renders the redaction label as plain text — never a link.
 */
function AuthorBlock({ content }: { content: PostDetail }) {
  const author = content.card?.author ?? null;
  const degraded = lifecycleRedactionLabel(parsePublicLifecycle(author?.lifecycle));
  const username = nonEmpty(author?.username);
  const name = degraded ?? (username ? `@${username}` : 'Pengguna HiShumi');
  const avatar = degraded ? null : nonEmpty(author?.avatar_url);
  const created = formatDate(content.created_at);
  const profileId = degraded
    ? null
    : nonEmpty(author?.id) ?? nonEmpty(content.author_id);

  return (
    <div className="flex items-center gap-3">
      <Avatar src={avatar} name={name} />
      <div className="min-w-0">
        {profileId ? (
          <Link
            href={`/profile/${profileId}`}
            className="block truncate text-base font-semibold hover:underline"
          >
            {name}
          </Link>
        ) : (
          <p className="truncate text-base font-semibold">{name}</p>
        )}
        {created ? <p className="truncate text-xs text-ink-variant">{created}</p> : null}
      </div>
    </div>
  );
}

export function PostDetailView({
  content,
  comments,
}: {
  content: PostDetail;
  comments: Promise<CommentsState>;
}) {
  const caption = nonEmpty(content.caption);
  // Media is optional on posts (the wire may carry [] or only items without a
  // url). An empty gallery must never paint a placeholder — mirror the Flutter
  // post detail (`if (media.isNotEmpty)`) and render nothing instead.
  const hasMedia = (content.media ?? []).some((item) => Boolean(item?.url));
  const location = content.location
    ? [nonEmpty(content.location.city), nonEmpty(content.location.province)]
        .filter((part): part is string => part !== null)
        .join(', ')
    : '';
  const tags = (content.tags ?? []).map((tag) => nonEmpty(tag)).filter((tag): tag is string => tag !== null);
  const engagement = content.engagement ?? null;

  return (
    <main className="mx-auto flex w-full max-w-content flex-col gap-6 px-4 pb-28 pt-4 sm:px-6 lg:pb-12">
      <nav aria-label="Navigasi">
        <Link href="/" className="text-sm text-ink-variant transition hover:text-ink">
          &larr; Beranda
        </Link>
      </nav>

      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_300px]">
        <article className="mx-auto flex w-full max-w-2xl flex-col gap-5 rounded-container border border-outline-variant bg-surface p-4 sm:p-6">
        <AuthorBlock content={content} />

        {caption ? (
          <p className="whitespace-pre-line break-words text-base leading-relaxed">{caption}</p>
        ) : null}

        {hasMedia ? (
          <div className="min-w-0">
            <MediaGallery media={content.media ?? []} title={caption ?? 'Postingan HiShumi'} />
          </div>
        ) : null}

        {content.resource_projection ? (
          <ResourceProjectionCard projection={content.resource_projection} />
        ) : null}

        {tags.length > 0 || location ? (
          <div className="flex flex-wrap items-center gap-2">
            {tags.map((tag) => (
              <span
                key={tag}
                className="inline-flex items-center rounded-pill border border-outline-variant bg-surface-variant px-2.5 py-0.5 text-xs text-ink-variant"
              >
                #{tag.replace(/^#/, '')}
              </span>
            ))}
            {location ? <span className="text-xs text-ink-variant">{location}</span> : null}
          </div>
        ) : null}

        <PostEngagement likeCount={engagement?.likeCount ?? null} commentCount={engagement?.commentCount ?? null} />

        {/* Public read-only comment list. Loaded independently of the content
            entity — a comment failure renders an inline note and can never
            change the page's HTTP status. No composer: the web never posts a
            comment. */}
        <section className="flex flex-col gap-2 border-t border-outline-variant/60 pt-4">
          <h2 className="text-base font-semibold">Komentar</h2>
          <Suspense fallback={<CommentsSkeleton />}>
            <PostCommentsSection comments={comments} />
          </Suspense>
        </section>
        </article>
        <IndexSidebar activeHref="/post" />
      </div>
    </main>
  );
}

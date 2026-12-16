/**
 * Read-only engagement line for public posts (heart + "suka", comment + "komentar").
 * Informational only: no buttons, no links, no mutations. Null counts stay
 * hidden (never coerced to zero); partial availability renders the side that
 * exists; both missing renders nothing.
 */
function validCount(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null;
}

export function PostEngagement({
  likeCount,
  commentCount,
}: {
  likeCount?: number | null;
  commentCount?: number | null;
}) {
  const likes = validCount(likeCount);
  const comments = validCount(commentCount);
  if (likes === null && comments === null) return null;
  return (
    <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-ink-variant">
      {likes !== null ? (
        <span className="inline-flex items-center gap-1.5">
          <svg viewBox="0 0 24 24" width={16} height={16} fill="currentColor" aria-hidden="true">
            <path d="M12 21s-7.5-4.9-10-9.5C.5 8 2.5 4.5 6 4.5c2 0 3.5 1.2 4.5 2.6 1-1.4 2.5-2.6 4.5-2.6 3.5 0 5.5 3.5 4 7-2.5 4.6-10 9.5-10 9.5Z" />
          </svg>
          {likes} suka
        </span>
      ) : null}
      {comments !== null ? (
        <span className="inline-flex items-center gap-1.5">
          <svg viewBox="0 0 24 24" width={16} height={16} fill="currentColor" aria-hidden="true">
            <path d="M12 3C6.5 3 2 6.9 2 11.7c0 2.7 1.4 5.1 3.7 6.7L4 21l3.6-1.8c1.4.4 2.9.6 4.4.6 5.5 0 10-3.9 10-8.7S17.5 3 12 3Z" />
          </svg>
          {comments} komentar
        </span>
      ) : null}
    </p>
  );
}

import Link from 'next/link';
import type { FeedPostItem } from '@/types/feed';
import { PostFeedCard } from '@/components/post/post-feed-card';

function Note({ children }: { children: React.ReactNode }) {
  return (
    <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
      {children}
    </p>
  );
}

/**
 * Minimal supporting sidebar (Slice C1, Owner-approved): only public-domain
 * navigation that already exists. No recommendations, rankings, stats, or
 * editorial material — none has a canonical source.
 */
export function IndexSidebar({ activeHref }: { activeHref?: string } = {}) {
  return (
    <aside aria-label="Informasi pendukung" className="flex flex-col gap-4 lg:sticky lg:top-20 lg:self-start">
      <nav
        aria-label="Jelajahi HiShumi"
        className="flex flex-col gap-1 rounded-container border border-outline-variant bg-surface p-4"
      >
        <h2 className="pb-1 text-sm font-semibold">Jelajahi HiShumi</h2>
        {[
          { href: '/', label: 'Beranda' },
          { href: '/for-sale', label: 'For Sale' },
          { href: '/auction', label: 'Lelang' },
          { href: '/post', label: 'Komunitas' },
        ].map((link) => {
          const active = link.href === activeHref;
          return (
            <Link
              key={link.href}
              href={link.href}
              aria-current={active ? 'page' : undefined}
              className={
                active
                  ? 'rounded-button bg-surface-variant px-2 py-1.5 text-sm font-medium'
                  : 'rounded-button px-2 py-1.5 text-sm text-ink-variant transition hover:bg-surface-variant hover:text-ink'
              }
            >
              {link.label}
            </Link>
          );
        })}
      </nav>
    </aside>
  );
}

/**
 * Public Post index (GET /api/v1/feed?cursor=&limit=). The feed column is
 * capped at the established reading width; the sidebar carries approved
 * navigation only. A fetch failure is never rendered here — the page throws
 * to the error boundary (or renders the invalid-cursor note for HTTP 400) so
 * a failure can never read as an empty feed.
 */
export function PostIndexView({
  items,
  cursor,
  nextCursor,
  invalidCursor,
}: {
  items: FeedPostItem[];
  /** The current opaque cursor window (null = first page). */
  cursor: string | null;
  /** The next opaque cursor from the wire (null = terminal, no control). */
  nextCursor: string | null;
  invalidCursor?: boolean;
}) {
  return (
    <main className="mx-auto flex w-full max-w-content flex-col gap-6 px-4 py-10 sm:px-6">
      <nav aria-label="Navigasi" className="text-sm text-ink-variant">
        <Link href="/" className="transition hover:text-ink">
          &larr; Beranda
        </Link>
      </nav>

      <header className="flex flex-col gap-1">
        <h1 className="text-3xl font-bold tracking-tight sm:text-4xl">Komunitas</h1>
        <p className="max-w-2xl text-base text-ink-variant">
          Postingan komunitas publik di HiShumi.
        </p>
      </header>

      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_300px]">
        <div className="mx-auto flex w-full max-w-2xl flex-col gap-4">
          {invalidCursor ? (
            <Note>
              Tautan halaman tidak valid.{' '}
              <Link href="/post" className="font-medium text-brand-primary hover:underline">
                Kembali ke Komunitas
              </Link>{' '}
              untuk melihat postingan terbaru.
            </Note>
          ) : items.length === 0 ? (
            <Note>
              {cursor !== null ? (
                <>
                  Tidak ada lagi postingan pada halaman ini.{' '}
                  <Link href="/post" className="font-medium text-brand-primary hover:underline">
                    Kembali ke Komunitas
                  </Link>
                  .
                </>
              ) : (
                'Belum ada postingan komunitas publik yang tersedia saat ini.'
              )}
            </Note>
          ) : (
            items.map((item) => <PostFeedCard key={item.id} item={item} />)
          )}

          {!invalidCursor && (cursor !== null || nextCursor !== null) ? (
            <nav aria-label="Paginasi" className="flex items-center justify-between gap-4 pt-2">
              {cursor !== null ? (
                <Link
                  href="/post"
                  className="inline-flex h-11 items-center justify-center rounded-button border border-outline-variant bg-surface px-5 text-sm font-semibold transition hover:bg-surface-variant"
                >
                  Kembali ke Komunitas
                </Link>
              ) : (
                <span />
              )}
              {nextCursor !== null ? (
                <Link
                  href={`/post?cursor=${encodeURIComponent(nextCursor)}`}
                  className="inline-flex h-11 items-center justify-center rounded-button border border-outline-variant bg-surface px-5 text-sm font-semibold transition hover:bg-surface-variant"
                >
                  Halaman berikutnya
                </Link>
              ) : (
                <span />
              )}
            </nav>
          ) : null}
        </div>

        <IndexSidebar activeHref="/post" />
      </div>
    </main>
  );
}

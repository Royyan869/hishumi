import type { Metadata } from 'next';
import { cache } from 'react';
import { PostIndexView } from '@/components/post/post-index-view';
import { ApiError, getFeed } from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { fallbackSocialImage } from '@/lib/site-url';

// Public feed carries live engagement/status: render on demand, never from an
// uncontrolled cache (matches Home discovery and the entity detail routes).
export const dynamic = 'force-dynamic';

// Owner decision (Slice C1): 20 items per index page (within the canonical
// backend contract of limit 1..50).
const INDEX_LIMIT = 20;

type PageProps = { searchParams: Promise<{ cursor?: string | string[] }> };

/**
 * First `cursor` value. The cursor is an OPAQUE backend token: it is trimmed
 * for emptiness only — never parsed, reconstructed, or given semantics.
 * Whitespace-only/missing honestly falls back to no cursor (first page).
 */
function parseCursor(raw: string | string[] | undefined): string | null {
  const first = Array.isArray(raw) ? raw[0] : raw;
  if (typeof first !== 'string') return null;
  const trimmed = first.trim();
  return trimmed.length > 0 ? trimmed : null;
}

// Request-scoped dedupe so generateMetadata and the page share one fetch
// (same seam as the For Sale index and the entity detail routes).
const getFeedPage = cache(async (cursor: string | null) =>
  cursor === null ? getFeed({ limit: INDEX_LIMIT }) : getFeed({ cursor, limit: INDEX_LIMIT }),
);

export async function generateMetadata({ searchParams }: PageProps): Promise<Metadata> {
  const cursor = parseCursor((await searchParams).cursor);
  try {
    await getFeedPage(cursor);
    return {
      title: 'Komunitas',
      // Every cursor window shares one canonical identity: cursor values are
      // opaque navigation state, never separate SEO entities.
      alternates: { canonical: '/post' },
      openGraph: {
        type: 'website',
        url: '/post',
        title: 'Komunitas — HiShumi',
        description:
          'Postingan komunitas publik di HiShumi.',
        images: [{ url: fallbackSocialImage() }],
      },
      twitter: {
        card: 'summary_large_image',
        title: 'Komunitas — HiShumi',
        description:
          'Postingan komunitas publik di HiShumi.',
        images: [fallbackSocialImage()],
      },
    };
  } catch {
    // An upstream failure must read as a failure, never as an empty feed.
    return {
      title: 'Gagal memuat postingan komunitas',
      alternates: { canonical: '/post' },
      robots: { index: false, follow: false },
    };
  }
}

export default async function PostIndexPage({ searchParams }: PageProps) {
  const cursor = parseCursor((await searchParams).cursor);

  let response;
  try {
    response = await getFeedPage(cursor);
  } catch (error) {
    if (error instanceof ApiError && error.status === 400) {
      // The cursor link is invalid (unknown/malformed token): an honest
      // invalid-link note with a way back, not a crash and not an empty feed.
      // Genuine upstream failures (5xx/network) still throw to the error
      // boundary so they read as failures, never as empty lists.
      return <PostIndexView items={[]} cursor={cursor} nextCursor={null} invalidCursor />;
    }
    throw error;
  }

  const items = response.data ?? [];
  // A next control renders ONLY on joint proof: the backend claims more AND
  // supplies the opaque token to get there. Never claim a next page otherwise.
  const nextCursor = response.has_more === true ? nonEmpty(response.next_cursor) : null;

  return <PostIndexView items={items} cursor={cursor} nextCursor={nextCursor} />;
}

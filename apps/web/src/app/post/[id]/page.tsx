import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { PostDetailView } from '@/components/post/post-detail';
import type { CommentsState } from '@/components/post/post-comments';
import { getPostCached, getPostCommentsCached, NotFoundError } from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { fallbackSocialImage, toAbsoluteSocialImage } from '@/lib/site-url';
import { parsePublicLifecycle } from '@/components/user/profile-lifecycle';
import type { PostDetail } from '@/types/post';

// Canonical public Post route. `/post/:id` is the Owner-declared public
// HTTPS contract (mobile `share_target.dart` produces the same URL). Post
// visibility/moderation can change at any time: render on demand, never from an
// uncontrolled cache.
export const dynamic = 'force-dynamic';

type PageProps = { params: Promise<{ id: string }> };

function previewImage(content: PostDetail): string | null {
  const media = content.media?.find((item) => item.type !== 'video' && item.url) ?? content.media?.[0];
  return toAbsoluteSocialImage(nonEmpty(media?.thumbnail_url) ?? nonEmpty(media?.url));
}

function excerpt(value: string | null, max: number): string | null {
  if (!value) return null;
  return value.length > max ? `${value.slice(0, max - 3)}...` : value;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { id } = await params;
  try {
    const content = await getPostCached(id);
    const caption = nonEmpty(content.caption);
    const title = excerpt(caption, 60) ?? 'Postingan';
    const description = excerpt(caption, 160) ?? 'Lihat postingan ini di HiShumi.';
    // Always absolute; the brand fallback applies when the post carries no
    // usable media, so shares never render imageless.
    const image = previewImage(content) ?? fallbackSocialImage();
    const degraded = parsePublicLifecycle(content.lifecycle) !== 'active';
    return {
      title,
      description,
      robots: degraded ? { index: false, follow: false } : undefined,
      alternates: { canonical: `/post/${id}` },
      openGraph: {
        type: 'article',
        title,
        description,
        url: `/post/${id}`,
        images: [{ url: image }],
      },
      twitter: {
        card: 'summary_large_image',
        title,
        description,
        images: [image],
      },
    };
  } catch (error) {
    return {
      title: error instanceof NotFoundError ? 'Postingan tidak ditemukan' : 'Gagal memuat postingan',
      robots: { index: false, follow: false },
    };
  }
}

export default async function PostPage({ params }: PageProps) {
  const { id } = await params;

  // Comment list loads INDEPENDENTLY of the entity. It is started here but
  // awaited inside a Suspense boundary BELOW entity resolution, so a comment
  // failure renders an honest inline note and can never change the content's
  // HTTP status (a missing content must still be 404, not a streamed 200).
  const comments: Promise<CommentsState> = getPostCommentsCached(id).then(
    (data) => ({ ok: true as const, data }),
    () => ({ ok: false as const }),
  );

  let content: PostDetail;
  try {
    content = await getPostCached(id);
  } catch (error) {
    if (error instanceof NotFoundError) {
      notFound();
    }
    throw error;
  }

  return <PostDetailView content={content} comments={comments} />;
}

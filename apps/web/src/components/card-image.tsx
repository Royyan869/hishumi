import type { ReactNode } from 'react';
import { nonEmpty } from '@/lib/format';

/**
 * Shared list-card media resolution — THE canonical preview rule (mirror of
 * the mobile `previewImageUrl` and the backend `ResolveReadableCardThumbnailURL`):
 *
 *   first IMAGE → its proven derivative when one exists, else its original
 *   read URL;
 *   else the first VIDEO → its display derivative (poster), else null;
 *   else null → placeholder.
 *
 * A Lambda/card derivative is an optimisation, never a prerequisite for
 * rendering an image; a video reference never enters the image decoder.
 * There is one list-card authority — never a surface-specific pick.
 */
export function cardImage(
  media: { type?: string; url?: string; thumbnail_url?: string | null }[] | undefined,
): string | null {
  // First IMAGE: the proven derivative when one exists, else the original.
  const firstImage = media?.find((item) => item.type !== 'video' && (item.url || item.thumbnail_url));
  const imagePick = firstImage
    ? nonEmpty(firstImage.thumbnail_url) ?? nonEmpty(firstImage.url)
    : null;
  if (imagePick) return imagePick;
  // Else the first VIDEO's proven poster derivative — never a raw video file.
  const firstVideo = media?.find((item) => item.type === 'video');
  return firstVideo ? (nonEmpty(firstVideo.thumbnail_url) ?? null) : null;
}

export function CardImage({
  src,
  alt,
  overlay,
  endOverlay,
}: {
  src: string | null;
  alt: string;
  overlay?: ReactNode;
  endOverlay?: ReactNode;
}) {
  return (
    <div className="relative flex aspect-[4/5] w-full items-center justify-center overflow-hidden rounded-t-container border-b border-outline-variant bg-surface-variant">
      {src ? (
        <img
          src={src}
          alt={alt}
          loading="lazy"
          decoding="async"
          className="h-full w-full object-cover"
        />
      ) : (
        <svg viewBox="0 0 24 24" width={32} height={32} fill="currentColor" aria-hidden="true" className="text-ink-variant">
          <path d="M2.5 12c4-5 9-7.5 13.5-7.5 3 0 5 1.2 5 1.2l-.8 3 1.8 3.3-1.8 3.3.8 3s-2 1.2-5 1.2C11.5 19.5 6.5 17 2.5 12Zm4 0a1.4 1.4 0 1 0 2.8 0 1.4 1.4 0 0 0-2.8 0Z" />
        </svg>
      )}
      {overlay ? <div className="absolute bottom-2 left-2">{overlay}</div> : null}
      {endOverlay ? <div className="absolute bottom-2 right-2">{endOverlay}</div> : null}
    </div>
  );
}

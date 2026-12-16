/**
 * Pure navigation helpers for the MediaGallery fullscreen viewer.
 *
 * Kept in a JSX-free module so the wrap-around / video-exclusion rules can be
 * unit-tested directly with node:test (no DOM harness in this repo). The
 * gallery component is the only consumer — a single state authority.
 *
 * Viewer model (universal for Post, For Sale, Auction):
 * - The viewer displays the gallery's shared `activeIndex` directly, whether
 *   it points at a photo or a video.
 * - Prev/next navigate PHOTOS only, skipping video items with wrap-around.
 *   Videos are opened from their own frame and are never treated as photos.
 */

/**
 * Indices of photos inside the gallery item list. Videos are never part of
 * prev/next viewer navigation.
 */
export function imageIndexesOf(types: (string | undefined)[]): number[] {
  const indexes: number[] = [];
  for (let index = 0; index < types.length; index += 1) {
    if (types[index] !== 'video') indexes.push(index);
  }
  return indexes;
}

/**
 * One navigation step over the image index list with wrap-around. Falls back
 * to `current` when there is nothing to navigate (no images, or a single
 * image — the viewer hides prev/next in that case anyway).
 */
export function stepImageIndex(
  current: number,
  imageIndexes: number[],
  direction: 1 | -1,
): number {
  if (imageIndexes.length === 0) return current;
  const position = imageIndexes.indexOf(current);
  if (position === -1) return imageIndexes[0];
  return imageIndexes[(position + direction + imageIndexes.length) % imageIndexes.length];
}

/**
 * Which gallery index the viewer displays: the clamped shared `activeIndex`
 * itself. Photos and videos are both viewable — the viewer renders a `<video>`
 * element for video items and an `<img>` for photos, never mixing the two.
 */
export function viewerIndexFor(activeIndex: number, itemCount: number): number {
  if (itemCount <= 0) return 0;
  return Math.min(Math.max(activeIndex, 0), itemCount - 1);
}

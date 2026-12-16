// Universal media fullscreen viewer (Codex task: one viewer for Post,
// For Sale, and Auction; photos AND videos).
//
// Mixed strategy — the repo has no DOM interaction harness and scope forbids
// new dependencies:
//   - REAL unit tests importing `src/components/media-viewer-nav.ts`
//     directly (Node strips erasable types; no transpile step).
//   - Static source locks for open/close/nav/lifecycle/regression behavior.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { imageIndexesOf, stepImageIndex, viewerIndexFor } from '../src/components/media-viewer-nav.ts';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');

const GALLERY = 'src/components/media-gallery.tsx';
const POST_DETAIL = 'src/components/post/post-detail.tsx';
const FOR_SALE_DETAIL = 'src/components/for-sale/for-sale-detail.tsx';
const AUCTION_DETAIL = 'src/components/auction/auction-detail.tsx';
const POST_CARD = 'src/components/post/post-feed-card.tsx';
const FOR_SALE_CARD = 'src/components/for-sale/for-sale-card.tsx';
const HOME_VIEW = 'src/components/home/home-view.tsx';

// ── Real navigation-logic tests ────────────────────────────────────────────

test('imageIndexesOf excludes videos', () => {
  assert.deepEqual(imageIndexesOf(['image', 'video', 'image', undefined]), [0, 2, 3]);
  assert.deepEqual(imageIndexesOf(['video', 'video']), []);
  assert.deepEqual(imageIndexesOf([]), []);
});

test('stepImageIndex moves next/prev with wrap-around', () => {
  const images = [0, 2, 4];
  assert.equal(stepImageIndex(0, images, 1), 2);
  assert.equal(stepImageIndex(4, images, 1), 0);
  assert.equal(stepImageIndex(0, images, -1), 4);
  assert.equal(stepImageIndex(2, images, -1), 0);
});

test('stepImageIndex never lands on a video index', () => {
  // Items [image, video, image]: stepping from 0 must skip index 1.
  assert.equal(stepImageIndex(0, [0, 2], 1), 2);
  assert.equal(stepImageIndex(2, [0, 2], 1), 0);
  assert.equal(stepImageIndex(0, [0, 2], -1), 2);
});

test('stepImageIndex is safe for single-image and empty galleries', () => {
  assert.equal(stepImageIndex(0, [0], 1), 0);
  assert.equal(stepImageIndex(0, [0], -1), 0);
  assert.equal(stepImageIndex(3, [], 1), 3);
});

test('stepImageIndex recovers when active points at a video', () => {
  assert.equal(stepImageIndex(1, [0, 2], 1), 0);
});

test('viewerIndexFor shows the shared active index (photo or video)', () => {
  assert.equal(viewerIndexFor(2, 3), 2);
  assert.equal(viewerIndexFor(1, 3), 1);
  assert.equal(viewerIndexFor(0, 1), 0);
  assert.equal(viewerIndexFor(9, 3), 2);
  assert.equal(viewerIndexFor(-1, 3), 0);
});

// ── Positive: all three details open photos AND videos ─────────────────────

test('universal viewer: no per-domain opt-in remains', () => {
  const gallery = src(GALLERY);
  assert.doesNotMatch(gallery, /enableImageFullscreen/, 'obsolete Post-only flag removed');
  for (const [file, domain] of [
    [POST_DETAIL, 'Post'],
    [FOR_SALE_DETAIL, 'For Sale'],
    [AUCTION_DETAIL, 'Auction'],
  ]) {
    const detail = src(file);
    assert.ok(detail.includes('<MediaGallery'), `${domain} Detail renders the canonical gallery`);
    assert.doesNotMatch(detail, /enableImageFullscreen/, `${domain} needs no viewer flag`);
  }
});

test('photos open fullscreen from the main image', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('Buka foto'), 'main photo is a labeled open button');
  assert.ok(gallery.includes('setViewerOpen(true)'), 'interaction opens the viewer');
});

test('videos open fullscreen via the expand control (controls untouched)', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('Buka video'), 'video frame carries an expand control');
  // The gallery video keeps native behavior; the button is a sibling overlay.
  assert.ok(gallery.includes('galleryVideoRef'), 'gallery video element is tracked');
  assert.ok(gallery.includes('galleryVideo?.pause()'), 'opening pauses the gallery video');
});

test('viewer renders video with full native playback controls', () => {
  const gallery = src(GALLERY);
  const viewer = gallery.slice(gallery.indexOf('createPortal'));
  assert.ok(viewer.includes('<video'), 'viewer renders a video element for video items');
  assert.ok(viewer.includes('controls'), 'play/pause/seek/volume/duration via native controls');
  assert.ok(viewer.includes('playsInline'), 'inline playback on mobile');
  assert.ok(viewer.includes('preload="metadata"'), 'metadata preload, no autoplay');
  assert.doesNotMatch(viewer, /autoPlay/, 'viewer never autoplays');
  assert.ok(viewer.includes('poster={viewerItem.thumbnail_url'), 'poster preserved in viewer');
});

test('viewer supports photo zoom for detail inspection', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('aria-label="Perbesar foto"'), 'zoom-in control labeled');
  assert.ok(gallery.includes('aria-label="Perkecil foto"'), 'zoom-out control labeled');
  assert.ok(gallery.includes('scale(${zoom})'), 'zoom applied as undistorted scale');
  assert.ok(gallery.includes('overflow-auto'), 'zoomed photo can be panned');
});

test('viewer is closed by default; closes via button, Escape, backdrop', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('const [viewerOpen, setViewerOpen] = useState(false)'), 'closed initially');
  assert.ok(gallery.includes('{viewerOpen && viewerItem'), 'overlay renders only when open');
  assert.ok(gallery.includes('aria-label="Tutup tampilan media"'), 'visible close button');
  assert.ok(gallery.includes("event.key === 'Escape'"), 'Escape closes');
  assert.ok(gallery.includes('onClick={closeViewer}'), 'backdrop click closes');
  assert.ok(gallery.includes('onClick={(event) => event.stopPropagation()}'), 'dialog content stops bubbling');
});

test('viewer navigates photos with wrap-around and keyboard', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('aria-label="Foto sebelumnya"'), 'prev control labeled');
  assert.ok(gallery.includes('aria-label="Foto berikutnya"'), 'next control labeled');
  assert.ok(gallery.includes("event.key === 'ArrowRight'"), 'ArrowRight navigates');
  assert.ok(gallery.includes("event.key === 'ArrowLeft'"), 'ArrowLeft navigates');
  assert.ok(gallery.includes('stepImageIndex'), 'navigation reuses the wrap-around helper');
  assert.ok(
    gallery.includes('const showViewerNav = photoIndexes.length > 1'),
    'single photo hides navigation',
  );
});

test('viewer is touch-usable: large targets and pannable zoom', () => {
  const gallery = src(GALLERY);
  const targets = gallery.match(/h-11 w-11/g) ?? [];
  assert.ok(targets.length >= 4, `touch-sized controls (found ${targets.length})`);
  assert.ok(gallery.includes("touchAction: zoom > 1 ? 'pan-x pan-y'"), 'touch pan when zoomed');
  assert.ok(gallery.includes('onDoubleClick'), 'double-tap toggles zoom');
});

// ── Video lifecycle: one active element per media ──────────────────────────

test('no two active video elements for one media', () => {
  const gallery = src(GALLERY);
  // Gallery video is paused the moment the viewer opens…
  assert.ok(gallery.includes('galleryVideo?.pause()'), 'gallery video paused on open');
  // …the viewer video is paused and unmounted on close (audio stops with it).
  assert.ok(gallery.includes('viewerVideo.pause()'), 'viewer video paused on close');
  assert.ok(gallery.includes('{viewerOpen && viewerItem'), 'viewer video unmounts on close');
  // Position handoff is explicit and minimal: one number, no sync system.
  assert.ok(gallery.includes('resumeTimeRef'), 'position carried across open/close');
  assert.ok(gallery.includes('video.currentTime = position'), 'viewer resumes gallery position');
  assert.ok(gallery.includes('galleryVideo.currentTime = resumeTimeRef.current'), 'gallery resumes viewer position');
});

test('video is never treated as a photo', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('viewerIsVideo'), 'viewer branches on media type');
  assert.ok(gallery.includes('photoIndexes = imageIndexesOf'), 'nav list is photos only');
  const viewer = gallery.slice(gallery.indexOf('createPortal'));
  assert.ok(viewer.includes('viewerIsVideo ? ('), 'viewer renders video element for videos');
});

// ── Accessibility / lifecycle ──────────────────────────────────────────────

test('dialog semantics are present', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('role="dialog"'), 'dialog role');
  assert.ok(gallery.includes('aria-modal="true"'), 'modal semantics');
});

test('focus moves in on open and returns to the trigger on close', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('closeRef.current?.focus()'), 'focus enters the viewer');
  assert.ok(gallery.includes('triggerRef.current?.focus()'), 'focus returns to the trigger');
});

test('body scroll locks while open and releases on close/unmount', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes("document.body.style.overflow = 'hidden'"), 'scroll locked on open');
  assert.ok(gallery.includes('document.body.style.overflow = originalOverflow'), 'scroll restored in cleanup');
});

test('keyboard listener is attached only while open and always cleaned up', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes("document.addEventListener('keydown', onKeyDown)"), 'listener attached');
  assert.ok(gallery.includes("document.removeEventListener('keydown', onKeyDown)"), 'listener removed');
  const effects = gallery.match(/useEffect\(\(\) => \{/g) ?? [];
  assert.equal(effects.length, 1, 'exactly one lifecycle effect');
});

test('broken images never trap the viewer', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('viewerBroken'), 'viewer tracks the active-image fallback');
  assert.ok(gallery.includes('onError={() => setBrokenIndex(viewerIndex)}'), 'viewer error follows the active image');
  // The broken branch renders an inline fallback div with no viewer trigger;
  // only the healthy-photo branch carries the open button.
  const brokenBranch = gallery.slice(gallery.indexOf('Gambar tidak dapat dimuat'));
  assert.doesNotMatch(brokenBranch.slice(0, 400), /setViewerOpen\(true\)/, 'broken frame does not open the viewer');
});

// ── Negative: cards and commerce behavior untouched ────────────────────────

test('no card opens fullscreen', () => {
  assert.doesNotMatch(src(POST_CARD), /setViewerOpen|createPortal/, 'Post card: navigation only');
  assert.doesNotMatch(src(FOR_SALE_CARD), /setViewerOpen|createPortal/, 'For Sale card: navigation only');
  assert.doesNotMatch(src(HOME_VIEW), /setViewerOpen|createPortal/, 'Auction card: navigation only');
});

test('single gallery authority, no duplicate viewer state', () => {
  const gallery = src(GALLERY);
  assert.equal((gallery.match(/export function MediaGallery/g) ?? []).length, 1, 'one gallery component');
  const states = gallery.match(/useState[<(]/g) ?? [];
  assert.deepEqual(states.length, 4, 'one state group: active, broken, viewer, zoom');
  assert.doesNotMatch(gallery, /PostMediaViewer|ForSaleMediaViewer|AuctionMediaViewer/, 'no per-domain viewers');
  assert.doesNotMatch(gallery, /Beli|Bid|Chat|transaksi/i, 'no transaction or CTA logic in the viewer');
});

test('gallery normal state stays 4:5 + cover with working video', () => {
  const gallery = src(GALLERY);
  const normalFrame = gallery.slice(0, gallery.indexOf('createPortal('));
  assert.ok(normalFrame.includes('aspect-[4/5]'), 'gallery frame still 4:5');
  assert.ok(normalFrame.includes('h-full w-full object-cover'), 'gallery still cover');
  assert.doesNotMatch(normalFrame, /object-contain/, 'no letterbox in the gallery frame');
  assert.ok(gallery.includes('<video'), 'video path intact');
  assert.ok(gallery.includes('controls'), 'video controls intact');
  assert.doesNotMatch(gallery, /autoPlay/, 'no autoplay change');
});

// Media fit standardization: 4:5 + cover (implementation scope 1).
//
// Static source-level locks — no build, no server, no fetch:
//   - MediaGallery main image/video + thumbnails are 4:5 + object-cover.
//   - Broken-image fallback, single/multi-image behavior preserved.
//   - PostFeedCard keeps 4:5 + cover + stretched-link navigation (local
//     container by design, selection via canonical cardImage).
//   - For Sale / Auction / Profile For Sale cards use canonical CardImage.
//   - No nested interactive regression; video keeps controls.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');

const GALLERY = 'src/components/media-gallery.tsx';
const POST_CARD = 'src/components/post/post-feed-card.tsx';
const FOR_SALE_CARD = 'src/components/for-sale/for-sale-card.tsx';
const HOME_VIEW = 'src/components/home/home-view.tsx';
const PROFILE_FOR_SALE = 'src/components/user/profile-for-sale.tsx';
const CARD_IMAGE = 'src/components/card-image.tsx';
const SEARCH = 'src/components/search/search-results.tsx';

// ── MediaGallery ─────────────────────────────────────────────────────────

test('MediaGallery main frame is 4:5 with clipping', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('aspect-[4/5]'), 'main frame keeps 4:5');
  assert.ok(gallery.includes('overflow-hidden'), 'container clips cropped media');
});

test('MediaGallery main image uses cover (no contain, no letterbox)', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('h-full w-full object-cover'), 'cover fill present');
  // The normal 4:5 gallery frame is always cover; the fullscreen viewer
  // (after the portal) intentionally uses contain to show the whole photo.
  const normalFrame = gallery.slice(0, gallery.indexOf('createPortal('));
  assert.doesNotMatch(normalFrame, /object-contain/, 'no contain/letterbox in the gallery frame');
});

test('MediaGallery video frame uses cover with normal controls', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('<video'), 'video path exists');
  assert.ok(gallery.includes('controls'), 'video keeps controls');
  assert.ok(gallery.includes('playsInline'), 'video keeps playsInline');
  assert.ok(gallery.includes('preload="metadata"'), 'video does not autoplay');
  assert.doesNotMatch(gallery, /autoPlay/, 'no autoplay behavior change');
});

test('MediaGallery thumbnail strip uses cover', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('aria-label="Galeri foto"'), 'thumbnail strip preserved');
  assert.ok(gallery.includes('setActiveIndex'), 'thumbnail selection preserved');
  const coverCount = (gallery.match(/object-cover/g) ?? []).length;
  assert.ok(coverCount >= 3, `main image + video + thumbnails all cover (found ${coverCount})`);
});

test('MediaGallery broken-image fallback still works', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('brokenIndex'), 'broken state preserved');
  assert.ok(gallery.includes('Gambar tidak dapat dimuat'), 'broken fallback copy preserved');
  assert.ok(gallery.includes('onError={() => setBrokenIndex(safeIndex)}'), 'error handler preserved');
});

test('MediaGallery single and multi-image behavior preserved', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('if (items.length === 0)'), 'empty guard preserved');
  assert.ok(gallery.includes('FishPlaceholder'), 'empty placeholder preserved');
  assert.ok(gallery.includes('items.length > 1'), 'thumbnail strip only for multi-image');
  assert.ok(gallery.includes('Tampilkan media'), 'thumbnail aria labels preserved');
});

test('MediaGallery keeps 4:5 placeholder and no obsolete anti-crop comment', () => {
  const gallery = src(GALLERY);
  assert.ok(gallery.includes('Foto belum tersedia'), 'placeholder preserved');
  assert.doesNotMatch(gallery, /must never be cropped/, 'obsolete koi anti-crop comment removed');
});

// ── Card authority ───────────────────────────────────────────────────────

test('PostFeedCard keeps 4:5 + cover with stretched-link navigation', () => {
  const card = src(POST_CARD);
  assert.ok(card.includes('cardImage(item.media'), 'canonical cardImage selection reused');
  assert.ok(card.includes('aspect-[4/5]'), 'post media frame is 4:5');
  assert.ok(card.includes('object-cover'), 'post media uses cover');
  assert.ok(card.includes('absolute inset-0 z-0'), 'stretched-link preserved');
  assert.ok(card.includes('href={`/post/${item.id}`}'), 'post detail navigation preserved');
  assert.doesNotMatch(card, /<button|<video/, 'no nested interactive element or video in card');
});

test('For Sale card uses canonical CardImage', () => {
  const card = src(FOR_SALE_CARD);
  assert.ok(card.includes('<CardImage'), 'renders via CardImage');
  assert.ok(card.includes('cardImage(sale.media)'), 'selection via cardImage');
  assert.ok(card.includes('href={`/for-sale/${sale.id}`}'), 'detail navigation preserved');
});

test('Auction card uses canonical CardImage', () => {
  const view = src(HOME_VIEW);
  assert.ok(view.includes('<CardImage'), 'auction card renders via CardImage');
  assert.ok(view.includes('cardImage(auction.media)'), 'auction selection via cardImage');
  assert.ok(view.includes('href={`/auction/${auction.id}`}'), 'auction detail navigation preserved');
});

test('Profile For Sale uses canonical media selection and rendering', () => {
  const profile = src(PROFILE_FOR_SALE);
  assert.ok(profile.includes('cardImage(sale.media)'), 'selection via canonical cardImage');
  assert.ok(profile.includes('<CardImage'), 'rendering via canonical CardImage');
  assert.ok(profile.includes('sale.for_sale?.thumbnail'), 'legacy thumbnail fallback preserved');
  assert.ok(profile.includes('href={`/for-sale/${sale.id}`}'), 'profile navigation preserved');
});

test('CardImage authority stays 4:5 + cover', () => {
  const media = src(CARD_IMAGE);
  assert.ok(media.includes('aspect-[4/5]'), 'card frame 4:5');
  assert.ok(media.includes('object-cover'), 'card fit cover');
  assert.ok(media.includes('h-full w-full'), 'image follows card width');
});

// ── Non-main media classification ────────────────────────────────────────

test('Supporting thumbnails and non-product elements keep special behavior', () => {
  const search = src(SEARCH);
  assert.ok(search.includes('h-14 w-14'), 'search rows stay small supporting thumbnails');
  assert.ok(search.includes('object-cover'), 'search thumbs fill without distortion');
  assert.doesNotMatch(search, /aspect-\[4\/5\]/, 'search thumbs are not forced into 4:5 main-media frame');
});

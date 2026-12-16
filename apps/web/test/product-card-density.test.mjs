// Product-card grid & density regression (implementation task scope).
//
// Static source-level locks — no build, no server, no fetch:
//   - Homepage requests at most 12 items per category (lg: 6 cols x 2 rows).
//   - Homepage grid is 2/3/4/6 columns across base/sm/md/lg.
//   - Homepage caps each section at two rows via CSS index visibility
//     (display:none wrappers take no grid slot; no viewport JS).
//   - Listing grids are 2/3/3/5; listing page sizes stay 12 (For Sale) and
//     20 (Auction); pagination mechanics untouched.
//   - Canonical cards stay compact (p-2 / gap-1) with title <= 2 lines,
//     single-line truncated identity, and a readable price.
//   - Product image ratio stays 4:5 with object-cover and no fixed height.
//   - Profile For Sale card reuses the canonical CardImage authority
//     (selection via cardImage + for_sale.thumbnail fallback).
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');

const HOME_VIEW = 'src/components/home/home-view.tsx';
const FOR_SALE_CARD = 'src/components/for-sale/for-sale-card.tsx';
const CARD_IMAGE = 'src/components/card-image.tsx';
const HOME_PAGE = 'src/app/page.tsx';
const FOR_SALE_INDEX_VIEW = 'src/components/for-sale/for-sale-index-view.tsx';
const AUCTION_INDEX_VIEW = 'src/components/auction/auction-index-view.tsx';
const FOR_SALE_PAGE = 'src/app/for-sale/page.tsx';
const AUCTION_PAGE = 'src/app/auction/page.tsx';
const PROFILE_FOR_SALE = 'src/components/user/profile-for-sale.tsx';

// ── Homepage data limit ──────────────────────────────────────────────────────

test('Homepage requests at most 12 items per category', () => {
  const page = src(HOME_PAGE);
  assert.match(page, /const HOME_LIMIT = 12/, 'HOME_LIMIT must be 12 for the lg 6x2 grid');
  assert.doesNotMatch(page, /slice\(/, 'homepage must render what the API returns, no slicing');
});

// ── Homepage grid + two-row CSS cap ──────────────────────────────────────────

test('Homepage grid is 2/3/4/6 columns across base/sm/md/lg', () => {
  const view = src(HOME_VIEW);
  assert.ok(
    view.includes('grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6'),
    'homepage Grid must carry the canonical responsive column classes',
  );
  assert.doesNotMatch(view, /useState|useEffect|window\.innerWidth/, 'no viewport JS for item count');
});

test('Homepage hides overflow items per breakpoint without reserving grid slots', () => {
  const view = src(HOME_VIEW);
  // Visibility helper contract: 0-3 always, 4-5 from sm, 6-7 from md, 8-11 from lg.
  assert.ok(view.includes('hidden sm:block'), 'items 4-5 appear from sm');
  assert.ok(view.includes('hidden md:block'), 'items 6-7 appear from md');
  assert.ok(view.includes('hidden lg:block'), 'items 8-11 appear from lg');
  // Both sections apply the index-based wrapper.
  const usages = view.match(/homeItemVisibility\(index\)/g) ?? [];
  assert.equal(usages.length, 2, 'For Sale and Auction sections each cap rows via homeItemVisibility');
});

// ── Listing grids + page sizes ───────────────────────────────────────────────

test('Listing grids are 2/3/3/5 columns', () => {
  for (const file of [FOR_SALE_INDEX_VIEW, AUCTION_INDEX_VIEW]) {
    const view = src(file);
    assert.ok(
      view.includes('grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-3 lg:grid-cols-5'),
      `${file} must use the 2/3/3/5 listing grid`,
    );
    assert.doesNotMatch(view, /lg:grid-cols-4/, `${file} must not keep the old lg 4-column grid`);
  }
});

test('Listing page sizes and pagination mechanics are unchanged', () => {
  assert.match(src(FOR_SALE_PAGE), /const INDEX_LIMIT = 12/, 'For Sale listing limit stays 12');
  assert.match(src(AUCTION_PAGE), /const INDEX_LIMIT = 20/, 'Auction listing limit stays 20');
  assert.match(src(FOR_SALE_PAGE), /getForSaleList\(\{ page, limit: INDEX_LIMIT \}\)/, 'For Sale pagination call unchanged');
  assert.match(
    src(AUCTION_PAGE),
    /getAuctionList\(\{ limit: INDEX_LIMIT \}\)|getAuctionList\(\{ cursor, limit: INDEX_LIMIT \}\)/,
    'Auction cursor pagination call unchanged',
  );
});

// ── Compact canonical cards ──────────────────────────────────────────────────

test('Canonical For Sale card is compact but complete', () => {
  const card = src(FOR_SALE_CARD);
  assert.ok(card.includes('flex flex-1 flex-col gap-1 p-2'), 'card body must be compact (gap-1 p-2)');
  assert.ok(card.includes('line-clamp-2'), 'title stays at most two lines');
  assert.ok(card.includes('truncate text-xs'), 'identity stays single-line truncated');
  assert.ok(card.includes('text-[15px]'), 'price stays prominent at a compact size');
  assert.ok(card.includes('formatIDR(sale.price)'), 'price information is preserved');
});

test('Canonical Auction card is compact but complete', () => {
  const view = src(HOME_VIEW);
  assert.ok(view.includes('flex flex-1 flex-col gap-1 p-2'), 'auction card body must be compact');
  assert.ok(view.includes('line-clamp-2'), 'auction title stays at most two lines');
  assert.ok(view.includes('formatIDR(currentBid ?? auction.start_price)'), 'bid/price information is preserved');
  assert.ok(view.includes('AuctionStatusBadge'), 'status badge is preserved');
  assert.ok(view.includes('AuctionCountdown'), 'countdown badge is preserved');
  assert.ok(view.includes('{bidCount}'), 'bid-count badge is preserved');
});

// ── Image ratio ──────────────────────────────────────────────────────────────

test('Product image ratio stays 4:5 with object-cover and no fixed height', () => {
  const media = src(CARD_IMAGE);
  assert.ok(media.includes('aspect-[4/5]'), 'image container keeps the 4:5 ratio');
  assert.ok(media.includes('object-cover'), 'object-fit cover semantics preserved');
  assert.ok(media.includes('h-full w-full'), 'image follows card width, height derives from ratio');
  assert.doesNotMatch(media, /h-\[|height:\s*\d/, 'no fixed image height outside the ratio');
});

// ── Profile For Sale canonical authority ───────────────────────────────────

test('Profile For Sale card uses the canonical CardImage authority', () => {
  const profile = src(PROFILE_FOR_SALE);
  assert.ok(profile.includes('cardImage(sale.media)'), 'profile card reuses canonical cardImage selection');
  assert.ok(profile.includes('<CardImage'), 'profile card reuses canonical CardImage rendering');
  assert.doesNotMatch(profile, /function saleImage\(sale: ForSaleDetail\): string \| null \{\s*\n\s*const media/, 'no local saleImage duplication');
  assert.ok(profile.includes('flex flex-1 flex-col gap-2 p-3'), 'profile card keeps its own spacing');
  assert.doesNotMatch(profile, /homeItemVisibility/, 'profile card takes no homepage visibility rule');
});

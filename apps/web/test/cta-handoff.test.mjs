// For Sale & Auction CTA consolidation (Owner decision: one informative app
// handoff area, exact copy, non-interactive).
//
// Static source locks — no build, no server:
//   - One shared `AppHandoffNotice` with the verbatim Owner copy.
//   - Both detail views render it in place of the removed disabled buttons.
//   - No transaction buttons, links, store URLs, or schemes remain.
//   - Business status texts are preserved untouched.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');
const exists = (rel) => existsSync(path.join(WEB_DIR, rel));

const NOTICE = 'src/components/app-handoff-notice.tsx';
const FOR_SALE_DETAIL = 'src/components/for-sale/for-sale-detail.tsx';
const AUCTION_DETAIL = 'src/components/auction/auction-detail.tsx';
const BANNER = 'src/components/app-install-banner.tsx';

const LABEL = 'Lanjutkan di Aplikasi HiShumi';
const CAPTION =
  'Pembelian, penawaran, dan komunikasi dengan penjual hanya tersedia melalui aplikasi HiShumi.';

// ── Positive ───────────────────────────────────────────────────────────────

test('shared notice carries the exact Owner copy', () => {
  const notice = src(NOTICE);
  assert.ok(notice.includes(LABEL), 'label verbatim');
  assert.ok(notice.includes(CAPTION), 'caption verbatim');
});

test('both detail views render the single shared notice', () => {
  for (const file of [FOR_SALE_DETAIL, AUCTION_DETAIL]) {
    const detail = src(file);
    assert.ok(detail.includes('AppHandoffNotice'), `${file} renders the canonical notice`);
    assert.ok(detail.includes('<AppHandoffNotice />'), `${file} renders exactly one notice element`);
  }
});

test('business status information is preserved', () => {
  const forSale = src(FOR_SALE_DETAIL);
  assert.ok(forSale.includes('Pembelian ditutup untuk produk ini.'), 'for-sale closed status kept');
  assert.ok(forSale.includes('StatusBadge'), 'for-sale status badge kept');
  const auction = src(AUCTION_DETAIL);
  assert.ok(auction.includes('Lelang ini sudah terjual.'), 'auction sold status kept');
  assert.ok(
    auction.includes('Lelang ini tidak menerima bid atau Beli Sekarang saat ini.'),
    'auction closed status kept',
  );
  assert.ok(auction.includes('AuctionStatusBadge'), 'auction status badge kept');
  assert.ok(auction.includes('Bidding dibuka'), 'auction open-for-bidding marker kept');
});

test('notice is non-interactive: no buttons, links, or fabricated handoff', () => {
  const notice = src(NOTICE);
  assert.doesNotMatch(notice, /<button|<a |<Link/, 'no interactive element in the notice');
  assert.doesNotMatch(notice, /hishumi:\/\//, 'no custom scheme invented');
  assert.doesNotMatch(notice, /apps\.apple\.com|play\.google\.com/, 'no store URLs invented');
  assert.doesNotMatch(notice, /window\.location|window\.open/, 'no programmatic handoff claim');
});

// ── Negative ───────────────────────────────────────────────────────────────

test('obsolete disabled-button components are gone', () => {
  assert.equal(exists('src/components/for-sale/app-only-actions.tsx'), false, 'AppOnlyActions deleted');
  assert.equal(exists('src/components/auction/auction-actions.tsx'), false, 'AuctionActions deleted');
  for (const file of [FOR_SALE_DETAIL, AUCTION_DETAIL, NOTICE]) {
    assert.doesNotMatch(src(file), /AppOnlyActions|AuctionActions/, 'no reference to the old components');
  }
});

test('no disabled transaction buttons remain on either detail', () => {
  for (const file of [FOR_SALE_DETAIL, AUCTION_DETAIL]) {
    const detail = src(file);
    assert.doesNotMatch(detail, />\s*Beli\s*<\/button>/, `${file}: no Beli button`);
    assert.doesNotMatch(detail, /Pasang Bid<\/button>/, `${file}: no Pasang Bid button`);
    assert.doesNotMatch(detail, /Beli Sekarang<\/button>/, `${file}: no Beli Sekarang button`);
    assert.doesNotMatch(detail, /Chat dengan penjual<\/button>/, `${file}: no Chat button`);
  }
});

test('global app-install banner is untouched by this scope', () => {
  const banner = src(BANNER);
  assert.ok(banner.includes('Gunakan aplikasi HiShumi'), 'banner copy unchanged');
  assert.ok(banner.includes('Buka aplikasi HiShumi'), 'banner promo button unchanged');
});

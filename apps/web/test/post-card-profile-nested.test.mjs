// STAGE 6A — Web Profile & Nested Post rendering parity.
//
// Proves against the REAL production server (`next start`) that:
//   A. Nested Post (SourcePost) renders the author avatar + username and an
//      informational nested-resource badge (depth-1, no extra navigation).
//   B. Profile shares apply the canonical lifecycle redaction
//      (parsePublicLifecycle + lifecycleRedactionLabel): degraded identities
//      render the label as plain text — no avatar, no username, no link.
//   C. Commerce rendering (4A/4B/4C) is unchanged.
//
// Scope: ResourceProjectionCard profile/post branches only. No seller tier,
// rating, KYC, dual-avatar, repost attribution, or depth changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-card-profile-nested.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const AUTHOR_ID = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa';

const author = {
  id: AUTHOR_ID,
  username: 'feedauthor',
  avatar_url: null,
  lifecycle: 'active',
};

const PROF_VALID_RID = 'aaaaaaaa-0000-0000-0000-000000000001';
const PROF_DEGRADED_RID = 'aaaaaaaa-0000-0000-0000-000000000002';
const PROF_REMOVED_RID = 'aaaaaaaa-0000-0000-0000-000000000003';
const PROF_TOMB_RID = 'aaaaaaaa-0000-0000-0000-000000000004';
const SELLER_RID = 'aaaaaaaa-0000-0000-0000-000000000015';
const SELLER_NOSTORE_RID = 'aaaaaaaa-0000-0000-0000-000000000016';
const NONSELLER_RID = 'aaaaaaaa-0000-0000-0000-000000000017';
const SELLER_NULL_RID = 'aaaaaaaa-0000-0000-0000-000000000018';
const SELLER_DEGRADED_RID = 'aaaaaaaa-0000-0000-0000-000000000019';
const NEST_RID = 'bbbbbbbb-0000-0000-0000-000000000005';
const NEST_NULL_RID = 'bbbbbbbb-0000-0000-0000-000000000006';
const NEST_UNKNOWN_RID = 'bbbbbbbb-0000-0000-0000-000000000007';
const NEST_MALFORMED_RID = 'bbbbbbbb-0000-0000-0000-000000000008';
const NEST_VIDEO_RID = 'bbbbbbbb-0000-0000-0000-000000000009';

const PROF_AVATAR = 'https://cdn.example.com/prof-avatar.jpg';
const SELLER_AVATAR = 'https://cdn.example.com/seller-avatar.jpg';
const NEST_AVATAR = 'https://cdn.example.com/nest-author.jpg';
const NEST_MEDIA = 'https://cdn.example.com/nest-media.jpg';
const NEST_VIDEO = 'https://cdn.example.com/nest-clip.mp4';
const DEGRADED_USERNAME = 'pengguna_rahasia_unik';
const DEGRADED_AVATAR = 'https://cdn.example.com/degraded-avatar.jpg';

let seq = 0;
function feedItem(body, projection) {
  seq += 1;
  return {
    id: `11111111-0000-0000-0000-${String(seq).padStart(12, '0')}`,
    author_id: AUTHOR_ID,
    type: 'post',
    status: 'active',
    lifecycle: 'active',
    visibility: 'public',
    body,
    caption: body,
    created_at: '2026-09-01T10:00:00Z',
    updated_at: '2026-09-01T10:00:00Z',
    media: [],
    author,
    author_username: 'feedauthor',
    author_avatar: null,
    engagement: { commentCount: 0, likeCount: 0 },
    ...(projection === undefined ? {} : { resource_projection: projection }),
  };
}

function profileProj(rid, state, profile) {
  return {
    state,
    resource_type: 'profile',
    resource_id: rid,
    ...(profile === undefined ? {} : { profile }),
  };
}

function postProj(rid, authorBlock, caption, media, nested) {
  return {
    state: 'LIVE',
    resource_type: 'post',
    resource_id: rid,
    post: {
      caption,
      media,
      lifecycle: 'active',
      created_at: '2026-09-01T10:00:00Z',
      author: authorBlock,
      ...(nested === undefined ? {} : { nested_resource: nested }),
    },
  };
}

const FEED = {
  data: [
    feedItem(
      'Profil valid Unik',
      profileProj(PROF_VALID_RID, 'LIVE', {
        username: 'tokokoi_unik',
        avatar_url: PROF_AVATAR,
        store_name: 'Toko Koi Unik',
        lifecycle: 'active',
        is_kyc_verified: false,
      }),
    ),
    feedItem(
      'Profil degraded Unik',
      profileProj(PROF_DEGRADED_RID, 'LIVE', {
        username: DEGRADED_USERNAME,
        avatar_url: DEGRADED_AVATAR,
        store_name: 'Toko Rahasia',
        lifecycle: 'unavailable',
        is_kyc_verified: false,
      }),
    ),
    feedItem(
      'Profil removed Unik',
      profileProj(PROF_REMOVED_RID, 'LIVE', {
        username: 'akun_hilang_unik',
        avatar_url: null,
        store_name: null,
        lifecycle: 'removed',
        is_kyc_verified: false,
      }),
    ),
    feedItem('Profil tombstone Unik', profileProj(PROF_TOMB_RID, 'TOMBSTONE')),
    feedItem(
      'Seller valid Unik',
      profileProj(SELLER_RID, 'LIVE', {
        username: 'penjual_asli_unik',
        avatar_url: SELLER_AVATAR,
        store_name: 'Toko Seller Unik',
        is_seller: true,
        lifecycle: 'active',
      }),
    ),
    feedItem(
      'Seller tanpa toko Unik',
      profileProj(SELLER_NOSTORE_RID, 'LIVE', {
        username: 'penjual_tanpa_toko_unik',
        avatar_url: null,
        store_name: null,
        is_seller: true,
        lifecycle: 'active',
      }),
    ),
    feedItem(
      'Non seller Unik',
      profileProj(NONSELLER_RID, 'LIVE', {
        username: 'pengguna_biasa_unik',
        avatar_url: PROF_AVATAR,
        store_name: null,
        is_seller: false,
        lifecycle: 'active',
      }),
    ),
    feedItem(
      'Seller null Unik',
      profileProj(SELLER_NULL_RID, 'LIVE', {
        username: 'pengguna_null_unik',
        avatar_url: PROF_AVATAR,
        store_name: null,
        is_seller: null,
        lifecycle: 'active',
      }),
    ),
    feedItem(
      'Seller degraded Unik',
      profileProj(SELLER_DEGRADED_RID, 'LIVE', {
        username: 'penjual_hilang_unik',
        avatar_url: SELLER_AVATAR,
        store_name: 'Toko Hilang Unik',
        is_seller: true,
        lifecycle: 'unavailable',
      }),
    ),
    feedItem(
      'Nested badge Unik',
      postProj(
        NEST_RID,
        { id: 'cccccccc-cccc-cccc-cccc-cccccccccccc', username: 'penulis_asli_unik', avatar_url: NEST_AVATAR, lifecycle: 'active' },
        'Caption nested Unik',
        [{ url: NEST_MEDIA, kind: 'image' }],
        { resource_type: 'for_sale', resource_id: 'ffffffff-0000-0000-0000-000000000010' },
      ),
    ),
    feedItem(
      'Nested null Unik',
      postProj(
        NEST_NULL_RID,
        { id: 'cccccccc-cccc-cccc-cccc-cccccccccccc', username: 'penulis_null_unik', avatar_url: null, lifecycle: 'active' },
        'Caption null Unik',
        [],
        null,
      ),
    ),
    feedItem(
      'Nested unknown Unik',
      postProj(
        NEST_UNKNOWN_RID,
        { id: 'cccccccc-cccc-cccc-cccc-cccccccccccc', username: 'penulis_unknown_unik', avatar_url: null, lifecycle: 'active' },
        'Caption unknown Unik',
        [],
        { resource_type: 'order', resource_id: 'eeeeeeee-0000-0000-0000-000000000011' },
      ),
    ),
    feedItem(
      'Nested malformed Unik',
      postProj(
        NEST_MALFORMED_RID,
        { id: 'cccccccc-cccc-cccc-cccc-cccccccccccc', username: 'penulis_malformed_unik', avatar_url: null, lifecycle: 'active' },
        'Caption malformed Unik',
        [],
        'bogus',
      ),
    ),
    feedItem(
      'Nested video Unik',
      postProj(
        NEST_VIDEO_RID,
        { id: 'cccccccc-cccc-cccc-cccc-cccccccccccc', username: 'penulis_video_unik', avatar_url: null, lifecycle: 'active' },
        'Caption video Unik',
        [{ url: NEST_VIDEO, kind: 'video' }],
        { resource_type: 'auction', resource_id: 'ffffffff-0000-0000-0000-000000000012' },
      ),
    ),
    feedItem('Sale regresi Unik', {
      state: 'LIVE',
      resource_type: 'for_sale',
      resource_id: 'aaaaaaaa-0000-0000-0000-000000000013',
      for_sale: {
        title: 'Sale Regresi Unik',
        media: [],
        price: { amount: 750000, currency: 'IDR' },
        status: 'active',
        negotiation_enabled: true,
      },
    }),
    feedItem('Auction regresi Unik', {
      state: 'LIVE',
      resource_type: 'auction',
      resource_id: 'bbbbbbbb-0000-0000-0000-000000000014',
      auction: {
        title: 'Auction Regresi Unik',
        media: [],
        current_bid: 400000,
        buy_now_price: 900000,
        end_at: '2026-10-01T10:00:00Z',
        lifecycle: 'active',
      },
    }),
    feedItem('Post polos nested Unik'),
  ],
  next_cursor: null,
  has_more: false,
};

const state = { api: null, web: null, webBase: '' };

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
  });
}

before(async () => {
  const buildId = path.join(APP_DIR, '.next', 'BUILD_ID');
  try {
    await import('node:fs').then((fs) => fs.promises.access(buildId));
  } catch {
    throw new Error('Missing .next/BUILD_ID — run `npm run build` before `npm test`.');
  }

  state.api = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x');
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    if (url.pathname === '/api/v1/feed') {
      return json(200, { success: true, data: FEED });
    }

    return json(404, { success: false, error: { code: 'NOT_FOUND' } });
  });
  await new Promise((r) => state.api.listen(0, '127.0.0.1', r));

  const webPort = await freePort();
  state.webBase = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  state.web = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env: {
      ...process.env,
      PORT: String(webPort),
      API_BASE_URL: `http://127.0.0.1:${state.api.address().port}`,
      NEXT_PUBLIC_SITE_URL: 'https://hishumi.com',
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  const deadline = Date.now() + 30000;
  for (;;) {
    try {
      const res = await fetch(state.webBase, { redirect: 'manual' });
      if (res.status) break;
    } catch {
      /* not up yet */
    }
    if (Date.now() > deadline) throw new Error('web server did not become ready in time');
    await delay(300);
  }
});

after(async () => {
  if (state.web) state.web.kill();
  if (state.api) await new Promise((r) => state.api.close(r));
});

async function getIndex() {
  const res = await fetch(`${state.webBase}/post`, { redirect: 'manual' });
  const html = await res.text();
  return { status: res.status, html };
}

/** Visible text only: scripts/styles dropped, all tags stripped. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ');
}

/** Main page content only, so the shared footer (e.g. its legal links such
 * as "Kebijakan Penjual") never counts toward card-scoped assertions. */
function mainHtml(html) {
  const start = html.indexOf('<main');
  const end = html.indexOf('</main>', start);
  assert.ok(start >= 0 && end > start, 'a main element is rendered');
  return html.slice(start, end);
}

// ── A. Profile: valid identity ──────────────────────────────────────────────

test('LIVE profile valid renders avatar, username, and canonical link', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  assert.ok(html.includes(`/profile/${PROF_VALID_RID}`), 'profile links to /profile/:id');
  assert.match(visibleText(html), /@tokokoi_unik/);
  assert.ok(html.includes(PROF_AVATAR), 'profile avatar is rendered');
  assert.match(visibleText(html), /Toko Koi Unik/);
});

// ── B. Profile: lifecycle redaction ─────────────────────────────────────────

test('LIVE profile degraded follows the canonical redaction', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Pengguna tidak tersedia/);
  assert.ok(!text.includes(DEGRADED_USERNAME), 'degraded username must never display');
  assert.ok(!html.includes(DEGRADED_AVATAR), 'degraded avatar must never render');
  assert.ok(
    !html.includes(`href="/profile/${PROF_DEGRADED_RID}"`),
    'degraded identity must not link anywhere',
  );
});

test('redacted removed profile shows the removed label without identity', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Pengguna dihapus/);
  assert.ok(!visibleText(html).includes('akun_hilang_unik'), 'removed username must never display');
  assert.ok(
    !html.includes(`href="/profile/${PROF_REMOVED_RID}"`),
    'removed identity must not link anywhere',
  );
});

test('profile TOMBSTONE keeps the legacy fallback', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Objek yang dibagikan tidak tersedia\./);
  assert.ok(!html.includes(PROF_TOMB_RID), 'tombstone identity must not link anywhere');
});

// ── F. Seller dual-avatar parity (STAGE 6B) ─────────────────────────────────

test('seller profile renders dual avatar with store name primary', async () => {
  const { html } = await getIndex();
  assert.ok(html.includes(`/profile/${SELLER_RID}`), 'seller links to /profile/:id');
  const text = visibleText(html);
  assert.match(text, /Toko Seller Unik/);
  assert.match(text, /@penjual_asli_unik/);
  // Dual-avatar store layer (icon fallback — the wire carries no store photo).
  assert.ok(html.includes('M3 10.5'), 'seller store layer is rendered');
  // Card-scoped: the shared footer legitimately links "Kebijakan Penjual",
  // so only the page content counts here.
  assert.ok(!visibleText(mainHtml(html)).includes('Penjual'), 'no Penjual badge is rendered');
});

test('seller without store name still dual-avatar, handle as primary', async () => {
  const { html } = await getIndex();
  assert.ok(html.includes(`/profile/${SELLER_NOSTORE_RID}`));
  assert.match(visibleText(html), /@penjual_tanpa_toko_unik/);
});

test('non-seller and null seller stay single-avatar, no dual layers added', async () => {
  const { html } = await getIndex();
  assert.ok(html.includes(`/profile/${NONSELLER_RID}`));
  assert.ok(html.includes(`/profile/${SELLER_NULL_RID}`));
  assert.match(visibleText(html), /@pengguna_biasa_unik/);
  assert.match(visibleText(html), /@pengguna_null_unik/);
  // Exactly the two seller cards above contribute a store layer each.
  assert.equal((html.match(/M3 10\.5/g) ?? []).length, 2);
});

test('degraded seller renders redaction without seller identity', async () => {
  const { html } = await getIndex();
  assert.ok(!visibleText(html).includes('penjual_hilang_unik'), 'degraded username must never display');
  assert.ok(!visibleText(html).includes('Toko Hilang Unik'), 'degraded store name must never display');
  assert.ok(
    !html.includes(`href="/profile/${SELLER_DEGRADED_RID}"`),
    'degraded seller must not link anywhere',
  );
});

// ── C. Nested post: avatar + badge ──────────────────────────────────────────

test('nested post renders author avatar, username, and nested badge', async () => {
  const { html } = await getIndex();
  assert.ok(html.includes(`/post/${NEST_RID}`), 'nested post links to /post/:id');
  assert.match(visibleText(html), /@penulis_asli_unik/);
  assert.ok(html.includes(NEST_AVATAR), 'nested author avatar is rendered');
});

test('nested badge renders for known types only, without extra navigation', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Caption nested Unik[\s\S]*?For Sale/);
  assert.match(text, /Caption video Unik[\s\S]*?Auction/);
  // Exactly the two badge elements page-wide: the substring also appears
  // in the embedded flight payload, so count rendered elements, not raw
  // occurrences (repost badge shares classes but no repost items exist;
  // Nego uses a different density).
  const badgeElements =
    html.match(/<span[^>]*px-2 py-0\.5 text-xs text-ink-variant[^>]*>[^<]*<\/span>/g) ?? [];
  assert.equal(badgeElements.length, 2);
  // No link targets the nested resource itself — badge is informational.
  assert.ok(!html.includes('ffffffff-0000-0000-0000-000000000010'));
  assert.ok(!html.includes('ffffffff-0000-0000-0000-000000000012'));
});

test('null/unknown/malformed nested resources render no badge', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Caption null Unik/);
  assert.match(visibleText(html), /Caption unknown Unik/);
  assert.match(visibleText(html), /Caption malformed Unik/);
  assert.ok(!html.includes('eeeeeeee-0000-0000-0000-000000000011'), 'unknown nested id never leaks');
});

// ── D. Caption / media / video unchanged ────────────────────────────────────

test('nested caption, media, and video behavior are unchanged', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Caption nested Unik/);
  assert.ok(html.includes(NEST_MEDIA), 'nested image still renders');
  assert.ok(html.includes('<video'), 'nested video still uses the video player');
  assert.ok(html.includes(NEST_VIDEO), 'nested video source unchanged');
});

// ── E. Commerce regression (4A/4B/4C) ───────────────────────────────────────

test('for_sale and auction cards keep status, price, and Nego', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Sale Regresi Unik[\s\S]*?Rp 750\.000/);
  assert.match(text, /Sale Regresi Unik[\s\S]*?Tersedia/);
  assert.ok(html.includes('>Nego<'), 'Nego badge intact');
  assert.match(text, /Auction Regresi Unik[\s\S]*?Bid Saat Ini/);
  assert.match(text, /Auction Regresi Unik[\s\S]*?Rp 400\.000/);
  assert.match(text, /Auction Regresi Unik[\s\S]*?Buy Now: Rp 900\.000/);
  assert.match(text, /Auction Regresi Unik[\s\S]*?Aktif/);
  assert.match(visibleText(html), /Post polos nested Unik/);
});

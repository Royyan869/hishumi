// STAGE 1 — Web Comment & Reply commerce reference (for_sale / auction).
//
// Proves against the REAL production server (`next start`) that a comment or
// reply carrying `type=commerce_reference` + `resource_projection` renders the
// canonical commerce card, matching Flutter behavior:
//
//   - a normal text comment                    -> body only, no commerce card
//   - a for_sale LIVE comment (body == null)   -> /for-sale/:id card, not empty
//   - an auction LIVE comment                  -> /auction/:id card
//   - for_sale / auction TOMBSTONE             -> unavailable fallback, no crash
//   - a reply with a for_sale projection       -> same renderer as top-level
//   - null / invalid projection                -> 200, no crash, no fabrication
//   - an unsupported resource_type (post)      -> never rendered as commerce
//   - STAGE 1.1 identity consistency: reference.targetType/targetId must match
//     the projection; mismatch or null reference renders no card.
//
// Scope: Comment/Reply commerce reference ONLY. No media, mentions,
// pagination, Post Card, Post Detail, Flutter, or backend changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-comments-commerce-reference.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const POST_ID = '77777777-7777-7777-7777-777777777777';
const AUTHOR_ID = 'aaaaaaaa-0000-0000-0000-000000000001';
const COMMENTER_ID = 'bbbbbbbb-0000-0000-0000-000000000001';

const SALE_ID = 'aaaaaaaa-1111-1111-1111-aaaaaaaaaaa1';
const SALE_TITLE = 'Koi Kohaku Juara Unik';
const SALE2_ID = 'aaaaaaaa-2222-2222-2222-aaaaaaaaaaa2';
const SALE2_TITLE = 'Koi Sanke Balasan Unik';
const AUCTION_ID = 'bbbbbbbb-1111-1111-1111-bbbbbbbbbbb1';
const AUCTION_TITLE = 'Lelang Kohaku Spesial Unik';
const UNSUPPORTED_POST_REF_ID = 'cccccccc-3333-3333-3333-ccccccccccc3';
const INVALID_PROJECTION_ID = 'dddddddd-4444-4444-4444-ddddddddddd4';
const MISMATCH_TYPE_ID = 'eeeeeeee-5555-5555-5555-eeeeeeeeeee5';
const MISMATCH_TYPE_TITLE = 'Koi Mismatch Tipe Unik';
const MISMATCH_ID_PROJECTION_ID = 'ffffffff-6666-6666-6666-fffffffffff6';
const MISMATCH_ID_TITLE = 'Koi Mismatch ID Unik';
const NULL_REF_PROJECTION_ID = 'aaaaaaaa-7777-7777-7777-aaaaaaaaaaa7';
const NULL_REF_TITLE = 'Koi Tanpa Referensi Unik';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

const CONTENT = {
  id: POST_ID,
  author_id: AUTHOR_ID,
  caption: 'Post induk untuk uji commerce reference',
  media: [],
  tags: [],
  location: null,
  visibility: 'public',
  status: 'active',
  lifecycle: 'active',
  created_at: iso(-86400000),
  updated_at: iso(-86400000),
  engagement: { likeCount: 0, commentCount: 11 },
  card: {
    id: POST_ID,
    type: 'post',
    caption: 'Post induk untuk uji commerce reference',
    lifecycle: 'active',
    created_at: iso(-86400000),
    author: { id: AUTHOR_ID, username: 'alice', avatar_url: null, lifecycle: 'active' },
  },
};

const NORMAL_COMMENT_ID = 'e0000000-0000-0000-0000-000000000001';
const SALE_COMMENT_ID = 'e0000000-0000-0000-0000-000000000002';
const AUCTION_COMMENT_ID = 'e0000000-0000-0000-0000-000000000003';
const SALE_TOMB_COMMENT_ID = 'e0000000-0000-0000-0000-000000000004';
const AUCTION_TOMB_COMMENT_ID = 'e0000000-0000-0000-0000-000000000005';
const REPLY_SALE_COMMENT_ID = 'e0000000-0000-0000-0000-000000000006';
const INVALID_COMMENT_ID = 'e0000000-0000-0000-0000-000000000007';
const UNSUPPORTED_COMMENT_ID = 'e0000000-0000-0000-0000-000000000008';
const MISMATCH_TYPE_COMMENT_ID = 'e0000000-0000-0000-0000-000000000009';
const MISMATCH_ID_COMMENT_ID = 'e0000000-0000-0000-0000-000000000010';
const NULL_REF_COMMENT_ID = 'e0000000-0000-0000-0000-000000000011';

const authorCard = (id, username) => ({
  id,
  username,
  avatar_url: null,
  lifecycle: 'active',
});

const COMMENTS = {
  comments: [
    {
      id: NORMAL_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar teks biasa tanpa referensi',
      type: 'normal',
      parent_id: null,
      created_at: iso(-3600000),
    },
    {
      // Core regression: body == null + for_sale LIVE must NOT render empty.
      id: SALE_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: null,
      type: 'commerce_reference',
      reference: { targetType: 'for_sale', targetId: SALE_ID },
      resource_projection: {
        state: 'LIVE',
        resource_type: 'for_sale',
        resource_id: SALE_ID,
        viewer_capabilities: { can_view: true },
        for_sale: {
          title: SALE_TITLE,
          media: [{ url: 'https://cdn.example.com/koi-sale.jpg', kind: 'image' }],
          thumbnail_url: 'https://cdn.example.com/koi-sale-thumb.jpg',
          price: { amount: 1500000, currency: 'IDR' },
        },
      },
      parent_id: null,
      created_at: iso(-3000000),
    },
    {
      id: AUCTION_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Lelang ini bagus',
      type: 'commerce_reference',
      reference: { targetType: 'auction', targetId: AUCTION_ID },
      resource_projection: {
        state: 'LIVE',
        resource_type: 'auction',
        resource_id: AUCTION_ID,
        viewer_capabilities: { can_view: true },
        auction: {
          title: AUCTION_TITLE,
          media: [{ url: 'https://cdn.example.com/koi-auction.jpg', kind: 'image' }],
          current_bid: 2000000,
          buy_now_price: null,
        },
      },
      parent_id: null,
      created_at: iso(-2400000),
    },
    {
      id: SALE_TOMB_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: null,
      type: 'commerce_reference',
      reference: { targetType: 'for_sale', targetId: SALE_ID },
      resource_projection: {
        state: 'TOMBSTONE',
        resource_type: 'for_sale',
        resource_id: SALE_ID,
        viewer_capabilities: { blocked_by_tombstone: true },
      },
      parent_id: null,
      created_at: iso(-1800000),
    },
    {
      id: AUCTION_TOMB_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Apakah lelangnya masih ada?',
      type: 'commerce_reference',
      reference: { targetType: 'auction', targetId: AUCTION_ID },
      resource_projection: {
        state: 'TOMBSTONE',
        resource_type: 'auction',
        resource_id: AUCTION_ID,
        viewer_capabilities: { blocked_by_tombstone: true },
      },
      parent_id: null,
      created_at: iso(-1200000),
    },
    {
      // Reply uses the same DTO/renderer: parent_id set + for_sale LIVE.
      id: REPLY_SALE_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: null,
      type: 'commerce_reference',
      reference: { targetType: 'for_sale', targetId: SALE2_ID },
      resource_projection: {
        state: 'LIVE',
        resource_type: 'for_sale',
        resource_id: SALE2_ID,
        viewer_capabilities: { can_view: true },
        for_sale: {
          title: SALE2_TITLE,
          media: [{ url: 'https://cdn.example.com/koi-reply.jpg', kind: 'image' }],
          price: { amount: 750000, currency: 'IDR' },
        },
      },
      parent_id: SALE_COMMENT_ID,
      created_at: iso(-600000),
    },
    {
      // Invalid envelope: unknown state. Must not crash, must not fabricate.
      id: INVALID_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar proyeksi tidak valid',
      type: 'commerce_reference',
      reference: { targetType: 'for_sale', targetId: INVALID_PROJECTION_ID },
      resource_projection: {
        state: 'UNKNOWN',
        resource_type: 'for_sale',
        resource_id: INVALID_PROJECTION_ID,
      },
      parent_id: null,
      created_at: iso(-300000),
    },
    {
      // Unsupported in comments: backend never persists post/profile/order
      // references here. Must never render as a commerce card.
      id: UNSUPPORTED_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Lihat postingan ini',
      type: 'commerce_reference',
      reference: { targetType: 'post', targetId: UNSUPPORTED_POST_REF_ID },
      resource_projection: {
        state: 'LIVE',
        resource_type: 'post',
        resource_id: UNSUPPORTED_POST_REF_ID,
        post: { caption: 'Jangan render saya sebagai commerce' },
      },
      parent_id: null,
      created_at: iso(-100000),
    },
    {
      // Identity mismatch (type): reference says auction, projection says
      // for_sale. Neither identity wins — no card, body still renders.
      id: MISMATCH_TYPE_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar tipe tak cocok',
      type: 'commerce_reference',
      reference: { targetType: 'auction', targetId: MISMATCH_TYPE_ID },
      resource_projection: {
        state: 'LIVE',
        resource_type: 'for_sale',
        resource_id: MISMATCH_TYPE_ID,
        viewer_capabilities: { can_view: true },
        for_sale: {
          title: MISMATCH_TYPE_TITLE,
          media: [{ url: 'https://cdn.example.com/koi-mismatch-type.jpg', kind: 'image' }],
          price: { amount: 100000, currency: 'IDR' },
        },
      },
      parent_id: null,
      created_at: iso(-90000),
    },
    {
      // Identity mismatch (id): same type, different resource ids.
      id: MISMATCH_ID_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar id tak cocok',
      type: 'commerce_reference',
      reference: { targetType: 'for_sale', targetId: SALE_ID },
      resource_projection: {
        state: 'LIVE',
        resource_type: 'for_sale',
        resource_id: MISMATCH_ID_PROJECTION_ID,
        viewer_capabilities: { can_view: true },
        for_sale: {
          title: MISMATCH_ID_TITLE,
          media: [{ url: 'https://cdn.example.com/koi-mismatch-id.jpg', kind: 'image' }],
          price: { amount: 200000, currency: 'IDR' },
        },
      },
      parent_id: null,
      created_at: iso(-80000),
    },
    {
      // Null reference: LIVE projection without identity authority.
      id: NULL_REF_COMMENT_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar tanpa referensi',
      type: 'commerce_reference',
      reference: null,
      resource_projection: {
        state: 'LIVE',
        resource_type: 'for_sale',
        resource_id: NULL_REF_PROJECTION_ID,
        viewer_capabilities: { can_view: true },
        for_sale: {
          title: NULL_REF_TITLE,
          media: [{ url: 'https://cdn.example.com/koi-null-ref.jpg', kind: 'image' }],
          price: { amount: 300000, currency: 'IDR' },
        },
      },
      parent_id: null,
      created_at: iso(-70000),
    },
  ],
  limit: 20,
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
    const segments = new URL(req.url, 'http://x').pathname.split('/').filter(Boolean);
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    if (segments[segments.length - 1] === 'comments') {
      const parentId = segments[segments.length - 2];
      if (parentId === POST_ID) return json(200, { success: true, data: COMMENTS });
      return json(404, { success: false, error: { code: 'NOT_FOUND', message: 'Post not found' } });
    }

    if (segments.includes('posts')) {
      const id = segments[segments.length - 1];
      if (id === POST_ID) return json(200, { success: true, data: CONTENT });
      return json(404, { success: false, error: { code: 'NOT_FOUND', message: 'Post not found' } });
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

async function fetchPage(url) {
  const res = await fetch(url, { redirect: 'manual' });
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

const contentPage = () => fetchPage(`${state.webBase}/post/${POST_ID}`);

// ── Normal comment (no regression) ──────────────────────────────────────────

test('normal text comment still renders body with no commerce card', async () => {
  const { status, html } = await contentPage();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Komentar teks biasa tanpa referensi/);
});

// ── For Sale / Auction LIVE ─────────────────────────────────────────────────

test('for_sale LIVE comment with null body renders the commerce card', async () => {
  const { html } = await contentPage();
  assert.ok(html.includes(`/for-sale/${SALE_ID}`), 'for_sale comment links to /for-sale/:id');
  assert.match(visibleText(html), new RegExp(SALE_TITLE));
  assert.match(visibleText(html), /1\.500\.000/, 'for_sale price is rendered');
});

test('auction LIVE comment renders the auction card', async () => {
  const { html } = await contentPage();
  assert.ok(html.includes(`/auction/${AUCTION_ID}`), 'auction comment links to /auction/:id');
  assert.match(visibleText(html), new RegExp(AUCTION_TITLE));
  assert.match(visibleText(html), /2\.000\.000/, 'auction current bid is rendered');
});

// ── TOMBSTONE ───────────────────────────────────────────────────────────────

test('for_sale and auction TOMBSTONE comments render the unavailable fallback', async () => {
  const { html } = await contentPage();
  const hits = visibleText(html).match(/Objek yang dibagikan tidak tersedia\./g) ?? [];
  assert.ok(hits.length >= 2, `expected >=2 tombstone fallbacks, got ${hits.length}`);
  assert.match(visibleText(html), /Apakah lelangnya masih ada\?/, 'tombstone keeps its body text');
});

// ── Reply parity ────────────────────────────────────────────────────────────

test('reply with for_sale LIVE uses the same renderer', async () => {
  const { html } = await contentPage();
  assert.ok(html.includes(`/for-sale/${SALE2_ID}`), 'reply links to /for-sale/:id');
  assert.match(visibleText(html), new RegExp(SALE2_TITLE));
});

// ── Invalid / unsupported projections ───────────────────────────────────────

test('invalid projection: no crash, body kept, no fabricated resource', async () => {
  const { status, html } = await contentPage();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Komentar proyeksi tidak valid/);
  assert.ok(!html.includes(INVALID_PROJECTION_ID), 'invalid projection id must never render');
});

test('unsupported resource_type (post) is never rendered as commerce', async () => {
  const { html } = await contentPage();
  assert.match(visibleText(html), /Lihat postingan ini/);
  assert.ok(
    !html.includes(UNSUPPORTED_POST_REF_ID),
    'unsupported comment projection must not produce any resource link',
  );
  assert.ok(
    !html.includes('Jangan render saya sebagai commerce'),
    'unsupported comment payload must not render',
  );
});

// ── Reference / projection identity consistency (STAGE 1.1) ─────────────────

test('mismatched targetType: no card from either identity, body kept', async () => {
  const { status, html } = await contentPage();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Komentar tipe tak cocok/);
  assert.ok(!html.includes(MISMATCH_TYPE_ID), 'mismatched identity must not link anywhere');
  assert.ok(
    !visibleText(html).includes(MISMATCH_TYPE_TITLE),
    'mismatched projection payload must not render',
  );
});

test('mismatched targetId: no card from either identity, body kept', async () => {
  const { html } = await contentPage();
  assert.match(visibleText(html), /Komentar id tak cocok/);
  assert.ok(!html.includes(MISMATCH_ID_PROJECTION_ID), 'mismatched identity must not link anywhere');
  assert.ok(
    !visibleText(html).includes(MISMATCH_ID_TITLE),
    'mismatched projection payload must not render',
  );
});

test('null reference: LIVE projection without identity authority renders nothing', async () => {
  const { html } = await contentPage();
  assert.match(visibleText(html), /Komentar tanpa referensi/);
  assert.ok(!html.includes(NULL_REF_PROJECTION_ID), 'projection without reference must not render');
  assert.ok(
    !visibleText(html).includes(NULL_REF_TITLE),
    'projection payload without reference must not render',
  );
});

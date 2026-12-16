// STAGE 2 — Web Post Card projection rendering.
//
// Proves against the REAL production server (`next start`) that the /post
// feed card renders a valid `resource_projection` WITHOUT depending on
// `isRepost`, matching Post Detail behavior and the backend contract:
//
//   - a regular post (type "post") with a LIVE projection -> resource card
//   - a repost with a LIVE projection                     -> resource card
//   - a TOMBSTONE projection                              -> existing fallback
//   - a post without projection                           -> no resource card
//
// Scope: PostFeedCard only. No Post Detail, Comment/Reply, Flutter, backend,
// lifecycle, seller, stock, or media changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-feed-card-projection.test.mjs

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
const PLAIN_PROJ_ID = '11111111-1111-1111-1111-111111111111';
const REPOST_PROJ_ID = '22222222-2222-2222-2222-222222222222';
const TOMB_ID = '33333333-3333-3333-3333-333333333333';
const NOPROJ_ID = '44444444-4444-4444-4444-444444444444';

const PLAIN_SALE_ID = 'aaaaaaaa-1111-1111-1111-aaaaaaaaaaa1';
const PLAIN_SALE_TITLE = 'Koi Kartu Biasa Unik';
const REPOST_AUCTION_ID = 'bbbbbbbb-2222-2222-2222-bbbbbbbbbbb2';
const REPOST_AUCTION_TITLE = 'Lelang Kartu Repost Unik';
const TOMB_RESOURCE_ID = 'cccccccc-3333-3333-3333-ccccccccccc3';

const author = {
  id: AUTHOR_ID,
  username: 'feedauthor',
  avatar_url: null,
  lifecycle: 'active',
};

function baseItem(id, type, body) {
  return {
    id,
    author_id: AUTHOR_ID,
    type,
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
  };
}

const FEED = {
  data: [
    {
      // Core Stage 2 regression: type "post" (not repost) + LIVE projection.
      ...baseItem(PLAIN_PROJ_ID, 'post', 'Post biasa membawa kartu for sale'),
      resource_projection: {
        state: 'LIVE',
        resource_type: 'for_sale',
        resource_id: PLAIN_SALE_ID,
        for_sale: {
          title: PLAIN_SALE_TITLE,
          media: [],
          price: { amount: 500000, currency: 'IDR' },
        },
      },
    },
    {
      ...baseItem(REPOST_PROJ_ID, 'repost', 'Repost membawa kartu lelang'),
      resource_projection: {
        state: 'LIVE',
        resource_type: 'auction',
        resource_id: REPOST_AUCTION_ID,
        auction: {
          title: REPOST_AUCTION_TITLE,
          media: [],
          current_bid: 900000,
          buy_now_price: null,
        },
      },
    },
    {
      ...baseItem(TOMB_ID, 'post', 'Post dengan proyeksi tidak tersedia'),
      resource_projection: {
        state: 'TOMBSTONE',
        resource_type: 'for_sale',
        resource_id: TOMB_RESOURCE_ID,
      },
    },
    {
      // No projection at all — must not render any resource card.
      ...baseItem(NOPROJ_ID, 'post', 'Post polos tanpa proyeksi'),
    },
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

function commerceLinks(html) {
  return html.match(/href="\/(for-sale|auction)\//g) ?? [];
}

// ── Stage 2 acceptance ──────────────────────────────────────────────────────

test('regular post with LIVE projection renders the resource card', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  assert.ok(html.includes(`/for-sale/${PLAIN_SALE_ID}`), 'plain post links to /for-sale/:id');
  assert.match(visibleText(html), new RegExp(PLAIN_SALE_TITLE));
});

test('repost with LIVE projection still renders the resource card', async () => {
  const { html } = await getIndex();
  assert.ok(html.includes(`/auction/${REPOST_AUCTION_ID}`), 'repost links to /auction/:id');
  assert.match(visibleText(html), new RegExp(REPOST_AUCTION_TITLE));
  assert.match(visibleText(html), /Posting ulang/, 'repost badge is preserved');
});

test('TOMBSTONE projection keeps the existing fallback', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Objek yang dibagikan tidak tersedia\./);
});

test('post without projection renders no resource card', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Post polos tanpa proyeksi/);
  // Exactly the two LIVE commerce cards above — nothing fabricated.
  assert.equal(commerceLinks(html).length, 2);
});

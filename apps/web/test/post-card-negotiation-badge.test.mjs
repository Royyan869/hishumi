// STAGE 4C — Web Post Card negotiation badge.
//
// Proves against the REAL production server (`next start`) that the feed
// Post Card renders the `Nego` badge ONLY when the backend projection says
// `for_sale.negotiation_enabled === true` (strict; viewer-independent,
// backend-computed — the web never re-derives it):
//
//   - for_sale true      -> badge Nego
//   - for_sale false     -> no badge
//   - for_sale null      -> no badge
//   - for_sale undefined -> no badge
//   - auction (even with a stray negotiation_enabled: true) -> no badge
//
// Regression: 4A status caption and 4B price lines intact, TOMBSTONE shows
// no badge, a plain post shows no card.
//
// Scope: Nego badge only. No price/status/lifecycle changes, no Post Detail
// / Comment changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-card-negotiation-badge.test.mjs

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

function saleProj(rid, title, negotiation) {
  const forSale = {
    title,
    media: [],
    price: { amount: 750000, currency: 'IDR' },
    status: 'active',
  };
  // `undefined` must be omitted from the wire (absent key), not sent as null.
  if (negotiation !== undefined) forSale.negotiation_enabled = negotiation;
  return {
    state: 'LIVE',
    resource_type: 'for_sale',
    resource_id: rid,
    for_sale: forSale,
  };
}

const TOMB_RID = 'eeeeeeee-5555-5555-5555-eeeeeeeeeee5';

const FEED = {
  data: [
    feedItem('Nego true Unik', saleProj('aaaaaaaa-0000-0000-0000-000000000001', 'Sale Nego True Unik', true)),
    feedItem('Nego false Unik', saleProj('aaaaaaaa-0000-0000-0000-000000000002', 'Sale Nego False Unik', false)),
    feedItem('Nego null Unik', saleProj('aaaaaaaa-0000-0000-0000-000000000003', 'Sale Nego Null Unik', null)),
    feedItem('Nego absen Unik', saleProj('aaaaaaaa-0000-0000-0000-000000000004', 'Sale Nego Absen Unik', undefined)),
    // Malformed per contract: auction payload carrying negotiation_enabled.
    {
      ...feedItem('Lelang nego liar Unik', undefined),
      resource_projection: {
        state: 'LIVE',
        resource_type: 'auction',
        resource_id: 'bbbbbbbb-0000-0000-0000-000000000005',
        auction: {
          title: 'Lelang Nego Liar Unik',
          media: [],
          current_bid: 400000,
          buy_now_price: null,
          end_at: '2026-10-01T10:00:00Z',
          lifecycle: 'active',
          negotiation_enabled: true,
        },
      },
    },
    feedItem('Post tombstone nego Unik', {
      state: 'TOMBSTONE',
      resource_type: 'for_sale',
      resource_id: TOMB_RID,
    }),
    feedItem('Post polos nego Unik'),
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

// ── Nego badge gating ───────────────────────────────────────────────────────

test('for_sale negotiation_enabled true renders the Nego badge', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Sale Nego True Unik[\s\S]*?Nego/);
  assert.ok(html.includes('>Nego<'), 'badge element is rendered');
});

test('for_sale false/null/undefined render no badge', async () => {
  const { html } = await getIndex();
  // Exactly one badge page-wide (the `true` card above).
  assert.equal(html.match(/>Nego</g)?.length ?? 0, 1);
});

test('auction never renders the Nego badge, even with a stray flag', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Lelang Nego Liar Unik[\s\S]*?Bid Saat Ini/);
  assert.equal(html.match(/>Nego</g)?.length ?? 0, 1);
});

// ── Regression ──────────────────────────────────────────────────────────────

test('4A status and 4B price lines are intact', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Sale Nego True Unik[\s\S]*?Rp 750\.000/);
  assert.match(text, /Sale Nego True Unik[\s\S]*?Tersedia/);
  assert.match(text, /Lelang Nego Liar Unik[\s\S]*?Rp 400\.000/);
  assert.match(text, /Lelang Nego Liar Unik[\s\S]*?Aktif/);
});

test('TOMBSTONE shows no badge, plain post shows no card', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Objek yang dibagikan tidak tersedia\./);
  assert.ok(!html.includes(TOMB_RID), 'tombstone identity must not link anywhere');
  assert.match(visibleText(html), /Post polos nego Unik/);
  assert.equal((html.match(/href="\/(for-sale|auction)\//g) ?? []).length, 5);
});

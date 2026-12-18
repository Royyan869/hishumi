// C1 — HTTP behavior of the public Post index (/post).
//
// Proves against the REAL production server (`next start`) that:
//   - /post is 200 and renders feed items from GET /api/v1/feed (limit 20),
//     each linking to /post/[id]
//   - the author identity links to /profile/[id] only when linkable; degraded
//     authors render the redaction label as plain text, never a link
//   - reposts render the wire-supported "Repost" marker only — no invented
//     original-author name or identity
//   - the wire cursor is passed through the ?cursor= link opaquely
//     (standard URL encoding, no re-interpretation)
//   - a terminal window (has_more false / no next_cursor) renders no next
//     control
//   - an upstream 5xx reads as a failure (never an empty state)
//   - an invalid cursor reads as an honest invalid-link note with a way back
//   - an empty feed renders the honest empty state
//   - no mutation form or active affordance is rendered
//   - the sidebar carries only approved navigation + read-only copy
//   - the header links to /post; the shared banner appears exactly once
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build`.
//
// Run: npm run build && node --test --test-concurrency=1 test/post-index.integration.test.mjs

import { test, before, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const POST_ID = '11111111-1111-1111-1111-111111111111';
const REPOST_ID = '22222222-2222-2222-2222-222222222222';
const DEGRADE_ID = '33333333-3333-3333-3333-333333333333';
const AUTHOR_ID = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa';
const REPOSTER_ID = 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb';
const ORIG_AUTHOR_ID = 'cccccccc-cccc-cccc-cccc-cccccccccccc';
const DEGRADED_AUTHOR_ID = 'dddddddd-dddd-dddd-dddd-dddddddddddd';
const SECRET_REPOST_ORIG = 'gone_original_user';
// Opaque cursor with URL-significant characters: proves standard encoding
// passthrough without re-interpretation.
const CURSOR_2 = 'opaque/cursor+2==check';

const POST_ITEM = {
  id: POST_ID,
  author_id: AUTHOR_ID,
  type: 'post',
  status: 'active',
  lifecycle: 'active',
  visibility: 'public',
  body: 'Koi kohaku kesayangan sedang tumbuh sehat',
  caption: 'Koi kohaku kesayangan sedang tumbuh sehat',
  created_at: '2026-09-01T10:00:00Z',
  updated_at: '2026-09-01T10:00:00Z',
  media: [
    {
      url: 'https://cdn.example.com/index-koi.jpg',
      type: 'image',
      position: 0,
      kind: 'image',
      width: 800,
      height: 600,
      duration_ms: null,
      status: 'ready',
      thumbnail_url: 'https://cdn.example.com/index-koi-thumb.jpg',
    },
  ],
  author: {
    id: AUTHOR_ID,
    username: 'indexauthor',
    avatar_url: 'https://cdn.example.com/avatar.jpg',
    lifecycle: 'active',
  },
  author_username: 'indexauthor',
  author_avatar: 'https://cdn.example.com/avatar.jpg',
  engagement: { commentCount: 2, likeCount: 5 },
};

const REPOST_ITEM = {
  id: REPOST_ID,
  author_id: REPOSTER_ID,
  type: 'repost',
  status: 'active',
  lifecycle: 'active',
  visibility: 'public',
  body: 'Lihat lagi koleksi ini',
  caption: 'Lihat lagi koleksi ini',
  created_at: '2026-09-02T10:00:00Z',
  updated_at: '2026-09-02T10:00:00Z',
  media: [],
  author: {
    id: REPOSTER_ID,
    username: 'reposter',
    avatar_url: null,
    lifecycle: 'active',
  },
  author_username: 'reposter',
  author_avatar: null,
  engagement: { commentCount: 0, likeCount: 1 },
  original_author_id: ORIG_AUTHOR_ID,
  original_author_lifecycle: 'active',
};

const DEGRADED_ITEM = {
  id: DEGRADE_ID,
  author_id: DEGRADED_AUTHOR_ID,
  type: 'post',
  status: 'active',
  lifecycle: 'active',
  visibility: 'public',
  body: 'Post dengan penulis non-aktif',
  caption: 'Post dengan penulis non-aktif',
  created_at: '2026-09-03T10:00:00Z',
  updated_at: '2026-09-03T10:00:00Z',
  media: [],
  author: {
    id: DEGRADED_AUTHOR_ID,
    username: SECRET_REPOST_ORIG,
    avatar_url: null,
    lifecycle: 'unavailable',
  },
  author_username: SECRET_REPOST_ORIG,
  author_avatar: null,
  engagement: { commentCount: 0, likeCount: 0 },
};

const state = {
  api: null,
  web: null,
  webBase: '',
  requests: [],
  fail: false,
  empty: false,
};

function resetState() {
  state.requests = [];
  state.fail = false;
  state.empty = false;
}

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
    state.requests.push(req.url);
    const url = new URL(req.url, 'http://x');
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    if (url.pathname === '/api/v1/feed') {
      if (state.fail) return json(500, { success: false, error: { code: 'INTERNAL' } });
      if (state.empty) {
        return json(200, { success: true, data: { data: [], next_cursor: null, has_more: false } });
      }
      const cursor = url.searchParams.get('cursor');
      if (cursor === null) {
        return json(200, {
          success: true,
          data: { data: [POST_ITEM, REPOST_ITEM], next_cursor: CURSOR_2, has_more: true },
        });
      }
      if (cursor === CURSOR_2) {
        return json(200, {
          success: true,
          data: { data: [DEGRADED_ITEM], next_cursor: null, has_more: false },
        });
      }
      return json(400, { success: false, error: { code: 'INVALID_CURSOR' } });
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

beforeEach(() => resetState());

async function get(pathname) {
  const res = await fetch(`${state.webBase}${pathname}`, { redirect: 'manual' });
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

// ── Feed rendering ──────────────────────────────────────────────────────────

test('Post index -> 200 with feed items linked to /post/[id]', async () => {
  const { status, html } = await get('/post');
  assert.equal(status, 200);
  assert.match(html, /Koi kohaku kesayangan sedang tumbuh sehat/);
  assert.ok(html.includes(`href="/post/${POST_ID}"`), 'item links to its detail');
  assert.ok(html.includes(`href="/post/${REPOST_ID}"`), 'repost links to its detail');
  assert.match(visibleText(html), /5 suka/, 'engagement renders only from the wire');
  assert.match(visibleText(html), /2 komentar/);
});

test('only the canonical feed endpoint is requested (limit 20, cursor only when paged)', async () => {
  await get('/post');
  const apiCalls = state.requests.filter((u) => u.startsWith('/api/v1/'));
  assert.equal(apiCalls.length, 1);
  const url = new URL(apiCalls[0], 'http://x');
  assert.equal(url.pathname, '/api/v1/feed');
  assert.deepEqual([...url.searchParams.keys()], ['limit']);
  assert.equal(url.searchParams.get('limit'), '20');
});

test('author identity links to /profile/[id] only when linkable', async () => {
  await get('/post');
  resetState();
  const { html } = await get('/post?cursor=' + encodeURIComponent(CURSOR_2));
  const text = visibleText(html);
  // Terminal window carries the degraded author.
  assert.match(text, /Pengguna tidak tersedia/, 'degraded author is redacted');
  assert.ok(!text.includes(SECRET_REPOST_ORIG), 'degraded username must never display');
  assert.ok(
    !html.includes(`href="/profile/${DEGRADED_AUTHOR_ID}"`),
    'a degraded author must not produce a profile link',
  );
  assert.ok(!text.includes(DEGRADED_AUTHOR_ID), 'raw author UUID is a key, never text');
});

test('active feed author links to the canonical public profile', async () => {
  const { html } = await get('/post');
  assert.ok(
    html.includes(`href="/profile/${AUTHOR_ID}"`),
    'active author identity links to /profile/{author_id}',
  );
  assert.match(html, />@indexauthor</, 'the link text is the public username');
});

// ── Repost honesty ──────────────────────────────────────────────────────────

test('repost renders the wire marker only, never an invented attribution', async () => {
  const { html } = await get('/post');
  const text = visibleText(html);
  assert.match(text, /Posting ulang/, 'the wire repost marker is shown');
  assert.ok(!text.includes(ORIG_AUTHOR_ID), 'original author id is never displayed');
  assert.ok(
    !html.includes(`href="/profile/${ORIG_AUTHOR_ID}"`),
    'no invented original-author profile link',
  );
});

// ── Cursor pagination ───────────────────────────────────────────────────────

test('wire cursor passes through the next link opaquely (standard encoding)', async () => {
  const { html } = await get('/post');
  const expected = `/post?cursor=${encodeURIComponent(CURSOR_2)}`;
  assert.ok(html.includes(`href="${expected}"`), 'next link carries the opaque cursor encoded');
  // The stub echoes only what the web sent: the first window must not send a
  // cursor at all (limit-only query is the honest first-window read).
  const withCursor = state.requests.filter((u) => {
    if (!u.startsWith('/api/v1/feed')) return false;
    return new URL(u, 'http://x').searchParams.has('cursor');
  });
  assert.equal(withCursor.length, 0, 'first window sends no cursor');
});

test('following the cursor renders the next window with no further next control', async () => {
  const { status, html } = await get('/post?cursor=' + encodeURIComponent(CURSOR_2));
  assert.equal(status, 200);
  assert.match(visibleText(html), /Post dengan penulis non-aktif/);
  assert.ok(html.includes('href="/post"'), 'a way back to the first window exists');
  assert.doesNotMatch(
    html,
    /href="\/post\?cursor=/,
    'terminal window claims no next page',
  );
  const apiCalls = state.requests.filter((u) => u.startsWith('/api/v1/feed'));
  assert.equal(apiCalls.length, 1);
  const sent = new URL(apiCalls[0], 'http://x').searchParams.get('cursor');
  assert.equal(sent, CURSOR_2, 'the opaque cursor arrives at the API unmodified');
});

// ── Failure vs empty ────────────────────────────────────────────────────────

test('API failure -> failure state, never an empty feed', async () => {
  state.fail = true;
  const { status, html } = await get('/post');
  assert.equal(status, 500, 'an upstream failure reads as a failure');
  // Same contract as the entity detail routes: a DISTINCT failure title from
  // generateMetadata (the error boundary owns the body, so only the title is
  // asserted here).
  const title = (html.match(/<title>([^<]*)<\/title>/) ?? [])[1] ?? '';
  assert.match(title, /Gagal memuat postingan komunitas/);
  assert.doesNotMatch(
    visibleText(html),
    /Belum ada postingan komunitas publik/,
    'a failure is not an empty list',
  );
});

test('invalid cursor -> honest invalid-link note with a way back', async () => {
  const { status, html } = await get('/post?cursor=nope');
  assert.equal(status, 200);
  assert.match(visibleText(html), /Tautan halaman tidak valid/);
  assert.ok(html.includes('href="/post"'), 'a way back to the feed exists');
  assert.doesNotMatch(
    visibleText(html),
    /Belum ada postingan komunitas publik/,
    'an invalid cursor is not an empty feed',
  );
});

test('empty feed -> 200 with the honest empty state and no item links', async () => {
  state.empty = true;
  const { status, html } = await get('/post');
  assert.equal(status, 200);
  assert.match(visibleText(html), /Belum ada postingan komunitas publik/);
  assert.ok(!html.includes('href="/post/'), 'no item is invented');
  assert.doesNotMatch(html, /href="\/post\?cursor=/, 'no pagination control on an empty feed');
});

// ── Read-only boundary, sidebar, header, banner ────────────────────────────

test('Post index renders no mutation form or active affordance', async () => {
  const { html } = await get('/post');
  assert.doesNotMatch(html, /<form/i, 'the web never posts a mutation');
  assert.doesNotMatch(html, /type="submit"/i, 'no submit control');
  assert.ok(!html.includes('>Suka<'), 'no Like button on the index');
  assert.ok(!html.includes('>Komentar<'), 'no Comment button on the index');
});

test('sidebar carries only the approved four navigation links in order', async () => {
  const { html } = await get('/post');
  const match = html.match(/<nav[^>]*aria-label="Jelajahi HiShumi"[^>]*>[\s\S]*?<\/nav>/);
  assert.ok(match, 'Jelajahi HiShumi sidebar renders');
  const sidebar = match[0];
  const links = [...sidebar.matchAll(/<a\b([^>]*)>([\s\S]*?)<\/a>/g)].map(([, attrs, body]) => ({
    href: (attrs.match(/href="([^"]*)"/) ?? [])[1],
    label: visibleText(body).trim(),
    current: (attrs.match(/aria-current="([^"]*)"/) ?? [])[1] ?? null,
  }));
  assert.deepEqual(links, [
    { href: '/', label: 'Beranda', current: null },
    { href: '/for-sale', label: 'For Sale', current: null },
    { href: '/auction', label: 'Lelang', current: null },
    { href: '/post', label: 'Komunitas', current: 'page' },
  ]);
  const text = visibleText(sidebar);
  assert.doesNotMatch(text, /\bCari\b/, 'Cari is removed from the sidebar');
  assert.ok(!sidebar.includes('href="/search"'), 'no /search href in the sidebar');
  assert.doesNotMatch(text, /Terpopuler|Peringkat|peringkat|Rekomendasi/, 'no fabricated sidebar content');
  assert.doesNotMatch(sidebar, /<p\b/, 'no static unclickable sidebar item');
});

test('header links to /post and the shared banner appears exactly once', async () => {
  const { html } = await get('/post');
  assert.ok(html.includes('href="/post"'), 'header links to the Komunitas index');
  assert.match(html, />Komunitas</, 'the header link text is Komunitas');
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
  assert.match(
    html,
    /<button[^>]*disabled[^>]*>\s*Buka aplikasi HiShumi\s*<\/button>/,
    'banner promo button stays disabled',
  );
});

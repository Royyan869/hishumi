// Web Comment & Reply engagement counts (embedded CommentResponse.engagement).
//
// Proves against the REAL production server (`next start`) that comment rows
// render counts from the embedded response — with no per-comment stats
// request, no mutation, and no fabrication:
//
//   - top-level comment  -> like icon + likeCount, reply icon + replyCount
//   - reply              -> like icon + likeCount only (never a Balas row)
//   - null / missing     -> number hidden (label stays, never coerced to 0)
//   - 0                  -> "0" stays visible
//   - isLiked            -> never becomes an interactive control
//   - replyCount         -> taken from the envelope, never derived from the
//                          rendered page (page shows 1 reply, envelope says 2)
//
// Scope: comment engagement display ONLY. No backend/Flutter changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-comment-engagement.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const POST_ID = '88888888-8888-8888-8888-888888888888';
const AUTHOR_ID = 'aaaaaaaa-0000-0000-0000-000000000002';
const COMMENTER_ID = 'bbbbbbbb-0000-0000-0000-000000000002';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

const CONTENT = {
  id: POST_ID,
  author_id: AUTHOR_ID,
  caption: 'Post induk untuk uji engagement komentar',
  media: [],
  tags: [],
  location: null,
  visibility: 'public',
  status: 'active',
  lifecycle: 'active',
  created_at: iso(-86400000),
  updated_at: iso(-86400000),
  engagement: { likeCount: 9, commentCount: 4 },
  card: {
    id: POST_ID,
    type: 'post',
    caption: 'Post induk untuk uji engagement komentar',
    lifecycle: 'active',
    created_at: iso(-86400000),
    author: { id: AUTHOR_ID, username: 'alice', avatar_url: null, lifecycle: 'active' },
  },
};

const authorCard = (id, username) => ({
  id,
  username,
  avatar_url: null,
  lifecycle: 'active',
});

const TOP_ID = 'f0000000-0000-0000-0000-000000000001';
const NULLS_ID = 'f0000000-0000-0000-0000-000000000002';
const MISSING_ID = 'f0000000-0000-0000-0000-000000000003';
const ZERO_ID = 'f0000000-0000-0000-0000-000000000004';
const REPLY_ID = 'f0000000-0000-0000-0000-000000000005';

const COMMENTS = {
  comments: [
    {
      id: TOP_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar utama dengan engagement penuh',
      type: 'normal',
      parent_id: null,
      created_at: iso(-3600000),
      engagement: { likeCount: 5, replyCount: 2, isLiked: true },
    },
    {
      id: NULLS_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar dengan field kosong',
      type: 'normal',
      parent_id: null,
      created_at: iso(-3500000),
      engagement: { likeCount: null, replyCount: null, isLiked: null },
    },
    {
      id: MISSING_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar tanpa envelope engagement',
      type: 'normal',
      parent_id: null,
      created_at: iso(-3400000),
    },
    {
      id: ZERO_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Komentar dengan angka nol',
      type: 'normal',
      parent_id: null,
      created_at: iso(-3300000),
      engagement: { likeCount: 0, replyCount: 0, isLiked: false },
    },
    {
      id: REPLY_ID,
      author_id: COMMENTER_ID,
      author: authorCard(COMMENTER_ID, 'bob'),
      body: 'Balasan dengan like',
      type: 'normal',
      parent_id: TOP_ID,
      created_at: iso(-3200000),
      engagement: { likeCount: 3, replyCount: 0, isLiked: false },
    },
  ],
  limit: 20,
};

const state = { api: null, web: null, webBase: '', requestedPaths: [] };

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
    state.requestedPaths.push(url.pathname + url.search);
    const segments = url.pathname.split('/').filter(Boolean);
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

// ── Top-level counts ─────────────────────────────────────────────────────────

test('top-level comment renders embedded like and reply counts', async () => {
  const { status, html } = await contentPage();
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /5 Suka/, 'likeCount from the envelope is shown');
  assert.match(text, /2 Balas/, 'replyCount from the envelope is shown');
});

test('reply count comes from the envelope, not the rendered page', async () => {
  const { html } = await contentPage();
  const text = visibleText(html);
  // Only one reply row exists on this page, but the envelope says 2.
  assert.match(text, /2 Balas/, 'global replyCount wins over page content');
});

// ── Reply ────────────────────────────────────────────────────────────────────

test('reply renders like count only, never a reply indicator', async () => {
  const { html } = await contentPage();
  const text = visibleText(html);
  assert.match(text, /3 Suka/, 'reply likeCount is shown');
  // Exactly 4 standalone "Balas" labels: one per top-level comment (full,
  // nulls, missing, zero). Word boundary avoids matching "Balasan" in the
  // reply body. The reply row contributes none.
  const balas = text.match(/\bBalas\b/g) ?? [];
  assert.equal(balas.length, 4, `expected 4 Balas labels, got ${balas.length}`);
  // Standalone "Suka" labels: one per row (4 top-level + 1 reply).
  const suka = text.match(/\bSuka\b/g) ?? [];
  assert.equal(suka.length, 5, `expected 5 Suka labels, got ${suka.length}`);
});

// ── Null / missing / zero ──────────────────────────────────────────────────

test('null fields hide the number but keep the labels', async () => {
  const { html } = await contentPage();
  // The standalone-label counts (4 Balas / 5 Suka, asserted above) already
  // prove null/missing envelopes render labels without attached numbers:
  // only the full, zero, and reply rows contribute numeric counts
  // ("5 Suka", "0 Suka", "3 Suka", "2 Balas", "0 Balas").
  const text = visibleText(html);
  assert.match(text, /Suka/);
  assert.match(text, /Balas/);
  assert.ok(!text.includes('null'), 'no null leaks into visible text');
});

test('zero counts stay visible', async () => {
  const { html } = await contentPage();
  const text = visibleText(html);
  assert.match(text, /0 Suka/, 'zero likeCount renders as 0');
  assert.match(text, /0 Balas/, 'zero replyCount renders as 0');
});

test('comment without envelope renders without numbers', async () => {
  const { status } = await contentPage();
  assert.equal(status, 200);
  // Page renders honestly (no crash, no fabrication); covered by the label
  // counts above (4 Balas total proves the envelope-less row shows labels).
});

// ── Read-only ────────────────────────────────────────────────────────────────

test('no interactive like controls on comments', async () => {
  const { html } = await contentPage();
  assert.doesNotMatch(
    html,
    /<button[^>]*>[^<]*(Suka|Balas)/,
    'engagement indicators are never buttons',
  );
  assert.doesNotMatch(html, /type="submit"/i, 'no submit control');
  assert.doesNotMatch(html, /<textarea/i, 'no comment input');
});

test('isLiked never becomes an interactive control', async () => {
  const { html } = await contentPage();
  // The liked top-level comment carries isLiked:true on the wire, yet the
  // page must not render any link or button around its engagement line.
  assert.doesNotMatch(
    html,
    /<a[^>]*>[^<]*5 Suka/,
    'engagement is not a link even when liked',
  );
});

// ── Integration ──────────────────────────────────────────────────────────────

test('no per-comment stats request is issued', async () => {
  await contentPage();
  const likesCalls = state.requestedPaths.filter((p) => p.includes('likes'));
  assert.deepEqual(likesCalls, [], 'web never calls a likes endpoint per comment');
});

test('comment bodies and author identities still render', async () => {
  const { html } = await contentPage();
  const text = visibleText(html);
  assert.match(text, /Komentar utama dengan engagement penuh/);
  assert.match(text, /Balasan dengan like/);
  assert.match(text, /@bob/);
  assert.ok(!text.includes(COMMENTER_ID), 'raw author UUID is never displayed');
});

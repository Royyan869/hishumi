// S8-3A — HTTP status, canonical URL, visibility, and public comment-list
// behavior of /post/[id].
//
// Proves against the REAL production server (`next start`) that:
//   - a valid public content id          -> 200 with caption + media + author
//   - the public comment list renders    -> author identity + body, degraded
//     comment authors redacted, no fabricated counts
//   - an empty comment list              -> honest empty state
//   - a comment-endpoint failure          -> content still 200 with an inline
//     note (never a full-page error, never fake comments)
//   - a degraded author lifecycle        -> 200, author identity redacted
//   - an invalid id                      -> 404
//   - a not-found / invisible id         -> 404 (no content or comment leak)
//   - an upstream 5xx                    -> 5xx with a DISTINCT error title
//   - an unreachable upstream            -> 5xx
//   - canonical + og:url are https /post/:id
//   - the raw author UUID is never displayed as identity
//   - no web mutation form or comment composer; app-only affordances are honest
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && npm test

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const PUBLIC_ID = '11111111-1111-1111-1111-111111111111';
const DEGRADED_AUTHOR_ID = '22222222-2222-2222-2222-222222222222';
const INVISIBLE_ID = '33333333-3333-3333-3333-333333333333';
const FAIL_ID = '44444444-4444-4444-4444-444444444444';
const COMMENTS_FAIL_ID = '55555555-4444-4333-2222-111111111111';
const TOMBSTONE_ID = '66666666-4444-4333-2222-111111111111';
const UNKNOWN_ID = '99999999-9999-9999-9999-999999999999';

const AUTHOR_ID = 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee';
const COMMENTER_ID = 'bbbbbbbb-bbbb-cccc-dddd-eeeeeeeeeeee';
const DEGRADED_COMMENTER_ID = 'cccccccc-bbbb-cccc-dddd-eeeeeeeeeeee';
const SECRET_CAPTION = 'RAHASIA-JANGAN-BOCOR';
const SECRET_COMMENT = 'KOMENTAR-RAHASIA-JANGAN-BOCOR';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

const SHARED_POST_ID = '66666666-6666-6666-6666-666666666666';
const SHARED_CAPTION = 'Konten asli yang dibagikan';
const SHARED_MEDIA_URL = 'https://cdn.example.com/shared-original.jpg';

const SHARED_POST_PROJECTION = {
  state: 'LIVE',
  resource_type: 'post',
  resource_id: SHARED_POST_ID,
  post: {
    caption: SHARED_CAPTION,
    media: [{ url: SHARED_MEDIA_URL, kind: 'image' }],
    author: { id: 'ffffffff-ffff-ffff-ffff-ffffffffffff', username: 'originalauthor' },
  },
};

const PUBLIC_CONTENT = {
  id: PUBLIC_ID,
  author_id: AUTHOR_ID,
  caption: 'Lihat koi cantik ini di kolam saya',
  media: [
    {
      id: 'media-1',
      url: 'https://cdn.example.com/koi.jpg',
      type: 'image',
      position: 0,
      thumbnail_url: 'https://cdn.example.com/koi-thumb.jpg',
      status: 'ready',
    },
  ],
  tags: ['koi', 'kohaku'],
  location: { city: 'Bandung', province: 'Jawa Barat' },
  visibility: 'public',
  status: 'active',
  lifecycle: 'active',
  created_at: iso(-86400000),
  updated_at: iso(-86400000),
  engagement: { likeCount: 5, commentCount: 2 },
  resource_projection: SHARED_POST_PROJECTION,
  card: {
    id: PUBLIC_ID,
    type: 'post',
    caption: 'Lihat koi cantik ini di kolam saya',
    lifecycle: 'active',
    created_at: iso(-86400000),
    author: { id: AUTHOR_ID, username: 'alice', avatar_url: null, lifecycle: 'active' },
  },
};

const DEGRADED_AUTHOR_CONTENT = {
  ...PUBLIC_CONTENT,
  id: DEGRADED_AUTHOR_ID,
  caption: 'Post dengan penulis non-aktif',
  media: [],
  tags: [],
  location: null,
  engagement: { likeCount: 0, commentCount: 0 },
  card: {
    id: DEGRADED_AUTHOR_ID,
    type: 'post',
    caption: 'Post dengan penulis non-aktif',
    lifecycle: 'active',
    created_at: iso(-86400000),
    // The backend keeps the username on the card; the web must redact it.
    author: { id: AUTHOR_ID, username: 'secret_author', avatar_url: null, lifecycle: 'unavailable' },
  },
};

const TOMBSTONE_CONTENT = {
  ...PUBLIC_CONTENT,
  id: TOMBSTONE_ID,
  caption: 'Repost dengan konten tidak tersedia',
  media: [],
  resource_projection: {
    state: 'TOMBSTONE',
    resource_type: 'post',
    resource_id: SHARED_POST_ID,
  },
  card: {
    ...PUBLIC_CONTENT.card,
    id: TOMBSTONE_ID,
    type: 'repost',
    caption: 'Repost dengan konten tidak tersedia',
  },
};

const COMMENTS_FAIL_CONTENT = {
  ...PUBLIC_CONTENT,
  id: COMMENTS_FAIL_ID,
  caption: 'Post dengan kegagalan komentar',
  engagement: { likeCount: 0, commentCount: 0 },
  card: {
    ...PUBLIC_CONTENT.card,
    id: COMMENTS_FAIL_ID,
    caption: 'Post dengan kegagalan komentar',
  },
};

// Comment list for PUBLIC_ID: one active author + one degraded author. The
// backend keeps the degraded username on the card; the web must redact it.
const PUBLIC_COMMENTS = {
  comments: [
    {
      id: 'e1111111-0000-0000-0000-000000000001',
      author_id: COMMENTER_ID,
      author: { id: COMMENTER_ID, username: 'bob', avatar_url: null, lifecycle: 'active' },
      body: 'Koinya bagus sekali',
      parent_id: null,
      created_at: iso(-3600000),
    },
    {
      id: 'e1111111-0000-0000-0000-000000000002',
      author_id: DEGRADED_COMMENTER_ID,
      author: {
        id: DEGRADED_COMMENTER_ID,
        username: 'gone_user',
        avatar_url: null,
        lifecycle: 'unavailable',
      },
      body: 'Semoga segera terjual',
      parent_id: null,
      created_at: iso(-1800000),
    },
  ],
  limit: 20,
};

const EMPTY_COMMENTS = { comments: [], limit: 20 };

// Adversarial: the stub returns comments for an INVISIBLE parent even though
// the real backend would 404. The web resolves the content entity FIRST, so a
// not-found content must never render — and must never leak — this list.
const SECRET_COMMENTS = {
  comments: [
    {
      id: 'e2222222-0000-0000-0000-000000000001',
      author_id: COMMENTER_ID,
      author: { id: COMMENTER_ID, username: 'bob', avatar_url: null, lifecycle: 'active' },
      body: SECRET_COMMENT,
      parent_id: null,
      created_at: iso(-3600000),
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

    // /api/v1/posts/:id/comments — must be matched BEFORE the detail route
    // (the comments path also contains a `posts` segment).
    if (segments[segments.length - 1] === 'comments') {
      const parentId = segments[segments.length - 2];
      if (parentId === COMMENTS_FAIL_ID) {
        return json(500, { success: false, error: { code: 'INTERNAL' } });
      }
      if (parentId === PUBLIC_ID) return json(200, { success: true, data: PUBLIC_COMMENTS });
      if (parentId === DEGRADED_AUTHOR_ID) {
        return json(200, { success: true, data: EMPTY_COMMENTS });
      }
      if (parentId === INVISIBLE_ID) return json(200, { success: true, data: SECRET_COMMENTS });
      // Unknown/invalid parents -> the backend's non-leaking 404.
      return json(404, { success: false, error: { code: 'NOT_FOUND', message: 'Post not found' } });
    }

    // /api/v1/posts/:id
    if (segments.includes('posts')) {
      const id = segments[segments.length - 1];
      if (id === FAIL_ID) return json(500, { success: false, error: { code: 'INTERNAL' } });
      if (id === PUBLIC_ID) return json(200, { success: true, data: PUBLIC_CONTENT });
      if (id === DEGRADED_AUTHOR_ID) {
        return json(200, { success: true, data: DEGRADED_AUTHOR_CONTENT });
      }
      if (id === COMMENTS_FAIL_ID) {
        return json(200, { success: true, data: COMMENTS_FAIL_CONTENT });
      }
      if (id === TOMBSTONE_ID) {
        return json(200, { success: true, data: TOMBSTONE_CONTENT });
      }
      // INVISIBLE_ID (private/followers-only), UNKNOWN_ID, invalid -> 404 non-leaking.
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
  const titleMatch = html.match(/<title>([^<]*)<\/title>/);
  return { status: res.status, html, title: titleMatch ? titleMatch[1] : null };
}

const contentPage = (id) => fetchPage(`${state.webBase}/post/${id}`);

/** Visible text only: scripts/styles dropped, all tags stripped. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ');
}

// ── Positive ─────────────────────────────────────────────────────────────────

test('valid public content -> 200 with caption, media and author identity', async () => {
  const { status, html } = await contentPage(PUBLIC_ID);
  assert.equal(status, 200);
  assert.match(html, /Lihat koi cantik ini di kolam saya/);
  assert.match(html, /@alice/);
  assert.ok(html.includes('https://cdn.example.com/koi.jpg'), 'media is rendered');
  assert.match(visibleText(html), /5 suka/);
  assert.match(visibleText(html), new RegExp(SHARED_CAPTION));
  assert.ok(html.includes(SHARED_MEDIA_URL), 'shared projection media is rendered');
  assert.ok(html.includes(`/post/${SHARED_POST_ID}`), 'shared projection links to original post');
});

test('post detail sidebar carries the shared four-item navigation', async () => {
  const { status, html } = await contentPage(PUBLIC_ID);
  assert.equal(status, 200);
  const match = html.match(/<nav[^>]*aria-label="Jelajahi HiShumi"[^>]*>[\s\S]*?<\/nav>/);
  assert.ok(match, 'Jelajahi HiShumi sidebar renders on post detail');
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
});

test('shared tombstone projection renders the existing unavailable fallback', async () => {
  const { status, html } = await contentPage(TOMBSTONE_ID);
  assert.equal(status, 200);
  assert.match(visibleText(html), /Repost dengan konten tidak tersedia/);
  assert.match(visibleText(html), /Objek yang dibagikan tidak tersedia/);
});

test('canonical + og:url use the https /post/:id URL', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.match(
    html,
    new RegExp(`<link rel="canonical" href="https://hishumi.com/post/${PUBLIC_ID}"`),
    'link rel=canonical must be the https /post/:id URL',
  );
  assert.match(
    html,
    new RegExp(`<meta property="og:url" content="https://hishumi.com/post/${PUBLIC_ID}"`),
    'og:url must be the https /post/:id URL',
  );
});

test('raw author UUID is never displayed as identity', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.ok(
    !visibleText(html).includes(AUTHOR_ID),
    'the author id is a key, never displayed text',
  );
});

test('active author name links to the canonical public profile', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.ok(
    html.includes(`href="/profile/${AUTHOR_ID}"`),
    'active author identity links to /profile/{author_id}',
  );
  assert.match(html, />@alice</, 'the link text is the public username');
});

// ── Negative ────────────────────────────────────────────────────────────────

test('invalid id -> 404', async () => {
  const { status } = await contentPage('not-a-uuid');
  assert.equal(status, 404);
});

test('unknown id -> 404 with not-found title', async () => {
  const { status, title } = await contentPage(UNKNOWN_ID);
  assert.equal(status, 404);
  assert.match(title ?? '', /Postingan tidak ditemukan/);
});

test('invisible content (private/followers-only) -> 404, no content leak', async () => {
  const { status, html } = await contentPage(INVISIBLE_ID);
  assert.equal(status, 404);
  assert.ok(!html.includes(SECRET_CAPTION), 'invisible content body must never leak');
  assert.doesNotMatch(html, /Lihat koi cantik ini/, 'no public content leaked for an invisible id');
});

test('upstream 5xx -> 5xx with a DISTINCT error title (never a fake 404)', async () => {
  const { status, title } = await contentPage(FAIL_ID);
  assert.ok(status >= 500 && status < 600, `expected 5xx, got ${status}`);
  assert.match(title ?? '', /Gagal memuat postingan/);
  assert.doesNotMatch(title ?? '', /tidak ditemukan/);
});

// ── Degraded author ─────────────────────────────────────────────────────────

test('degraded author lifecycle -> redacted identity, username never shown', async () => {
  const { status, html } = await contentPage(DEGRADED_AUTHOR_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Pengguna tidak tersedia/);
  assert.ok(!text.includes('secret_author'), 'degraded author username must never be displayed');
});

test('degraded author -> redaction label is never a profile link', async () => {
  const { html } = await contentPage(DEGRADED_AUTHOR_ID);
  assert.ok(
    !html.includes(`href="/profile/${AUTHOR_ID}"`),
    'a degraded author must not produce a profile link',
  );
});

// ── Read-only boundary ──────────────────────────────────────────────────────

test('content page exposes read-only engagement info and no web mutation form', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.match(html, /suka/);
  assert.match(html, /komentar/);
  assert.doesNotMatch(
    html,
    /<form[^>]*(?:method=["']post["']|action=["'][^"']*(?:comment|like|repost|mutation)[^"']*["'])/i,
    'the web never renders a mutation form',
  );
});

test('detail has no like/comment buttons or dead controls (read-only engagement only)', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.doesNotMatch(html, /<button[^>]*>\s*Suka\s*<\/button>/, 'no Suka button on the detail');
  assert.doesNotMatch(
    html,
    /<button[^>]*>\s*Komentar\s*<\/button>/,
    'no Komentar button on the detail',
  );
  assert.doesNotMatch(html, /hishumi:\/\//, 'no custom-scheme deep link on the page');
  assert.doesNotMatch(html, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
});

test('shared app-install banner renders once with a disabled promo button and a working close control', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
  assert.match(html, /Buka aplikasi HiShumi/, 'banner promo label renders');
  assert.match(
    html,
    /<button[^>]*disabled[^>]*>\s*Buka aplikasi HiShumi\s*<\/button>/,
    'banner promo button must be disabled',
  );
  assert.match(html, /aria-label="Tutup promosi aplikasi"/, 'banner close control renders');
});

// ── Public comment list ─────────────────────────────────────────────────────

test('comment list -> 200 renders comment bodies + author identities from the API', async () => {
  const { status, html } = await contentPage(PUBLIC_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Koinya bagus sekali/);
  assert.match(text, /Semoga segera terjual/);
  assert.match(text, /@bob/, 'active comment author identity is rendered');
  assert.ok(!text.includes(COMMENTER_ID), 'raw comment author UUID is never displayed');
});

test('active comment author links to the canonical public profile', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.ok(
    html.includes(`href="/profile/${COMMENTER_ID}"`),
    'active comment author identity links to /profile/{author_id}',
  );
  assert.match(html, />@bob</, 'the comment link text is the public username');
});

test('degraded comment author -> redacted identity, username never shown', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  const text = visibleText(html);
  assert.match(text, /Pengguna tidak tersedia/, 'degraded comment author is redacted');
  assert.ok(!text.includes('gone_user'), 'degraded comment author username must never display');
});

test('degraded comment author -> redaction label is never a profile link', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.ok(
    !html.includes(`href="/profile/${DEGRADED_COMMENTER_ID}"`),
    'a degraded comment author must not produce a profile link',
  );
});

test('empty comment list -> honest empty state, no fabricated comments', async () => {
  const { status, html } = await contentPage(DEGRADED_AUTHOR_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Belum ada komentar/);
  assert.ok(!text.includes('Koinya bagus sekali'), 'no comments leaked from another content');
});

test('comment endpoint failure -> content still 200 with inline note, no fake comments', async () => {
  const { status, html } = await contentPage(COMMENTS_FAIL_ID);
  assert.equal(status, 200, 'a comment failure must not change the content page status');
  const text = visibleText(html);
  assert.match(text, /Post dengan kegagalan komentar/, 'the content itself still renders');
  assert.match(text, /Komentar tidak dapat dimuat saat ini/, 'inline failure note is shown');
  assert.ok(!text.includes('Belum ada komentar'), 'a failure is not an empty list');
  assert.ok(!text.includes('Koinya bagus sekali'), 'no comments are invented on failure');
});

test('not-found content -> 404 and the adversarial comment stub never leaks', async () => {
  const { status, html } = await contentPage(INVISIBLE_ID);
  assert.equal(status, 404);
  const text = visibleText(html);
  assert.ok(!text.includes(SECRET_COMMENT), 'comment data of a not-found content must never leak');
  assert.ok(!text.includes(SECRET_CAPTION), 'content body of a not-found content must never leak');
});

test('comments add no composer: no form, textarea, or comment submit control', async () => {
  const { html } = await contentPage(PUBLIC_ID);
  assert.doesNotMatch(
    html,
    /<form[^>]*(?:method=["']post["']|action=["'][^"']*comment[^"']*["'])/i,
    'the web never renders a comment mutation form',
  );
  assert.doesNotMatch(html, /<textarea/i, 'the web never offers a comment input');
  assert.doesNotMatch(
    html,
    /<button[^>]*(?:type=["']submit["']|name=["'][^"']*comment[^"']*["'])[^>]*>[^<]*(?:Kirim|Submit|Komentar)/i,
    'the web never renders a comment submit control',
  );
});

// ── Upstream unreachable ────────────────────────────────────────────────────

test('unreachable upstream -> 5xx with error title', async () => {
  await new Promise((r) => state.api.close(r));
  state.api = null;

  let result;
  const deadline = Date.now() + 15000;
  for (;;) {
    result = await contentPage(PUBLIC_ID);
    if (result.status >= 500) break;
    if (Date.now() > deadline) break;
    await delay(300);
  }
  assert.ok(result.status >= 500 && result.status < 600, `expected 5xx, got ${result.status}`);
  assert.match(result.title ?? '', /Gagal memuat postingan/);
});

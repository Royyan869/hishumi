// Global Search — Web integration contract (SSR page + quick-search proxy).
//
// Stub API + real `next start`. Proves:
//   - empty / short query renders the prompt and never calls search APIs
//   - federated fan-out sends q to all four domain endpoints
//   - All tab has no pagination; per-type tabs paginate with offset (posts/
//     users/auctions) or cursor (for-sale) and preserve the query
//   - empty, partial-failure, and all-unavailable states are distinct and
//     error states offer a retry link
//   - the quick-search proxy forwards limit=3, rejects short queries, and
//     never caches results
//
// Requires a prior `npm run build`.

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const state = { api: null, web: null, webBase: '', calls: [] };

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

function json(res, status, body) {
  res.writeHead(status, { 'content-type': 'application/json' });
  res.end(JSON.stringify(body));
}

function itemsFor(domain, limit) {
  const n = Math.min(limit, 12);
  if (domain === 'posts') {
    return Array.from({ length: n }, (_, i) => ({
      id: `post-${i + 1}`,
      caption: `Post Kohaku ${i + 1}`,
      author: { id: `author-${i}`, username: `author_${i}` },
      created_at: '2026-12-10T10:00:00Z',
      thumbnail_url: null,
    }));
  }
  if (domain === 'users') {
    return Array.from({ length: n }, (_, i) => ({
      id: `user-${i + 1}`,
      username: i === 0 ? 'johan' : `johan_${i + 1}`,
      avatar_url: null,
    }));
  }
  if (domain === 'for-sale') {
    return Array.from({ length: n }, (_, i) => ({
      id: `sale-${i + 1}`,
      title: `Kohaku Sale ${i + 1}`,
      variety: 'Kohaku',
      price: 100000,
      for_sale: { thumbnail_url: null },
    }));
  }
  return Array.from({ length: n }, (_, i) => ({
    id: `auction-${i + 1}`,
    title: `Kohaku Auction ${i + 1}`,
    status: 'scheduled',
    start_price: 10000,
    current_bid: null,
    end_at: '2026-12-20T10:00:00Z',
    variety: 'Kohaku',
    thumbnail_url: null,
  }));
}

function domainResponse(domain, url) {
  const limit = Number(url.searchParams.get('limit') ?? 20);
  const offset = Number(url.searchParams.get('offset') ?? 0);
  const items = itemsFor(domain, limit);
  if (domain === 'posts') {
    return { posts: items, total: 30, has_more: offset + limit < 30 };
  }
  if (domain === 'users') {
    return { users: items, total: 30, limit, offset };
  }
  if (domain === 'for-sale') {
    return {
      for_sales: items,
      has_more: true,
      next_cursor: url.searchParams.get('cursor') ? 'cursor-2' : 'cursor-1',
    };
  }
  return { auctions: items, total: 30, limit, offset };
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
    const seg = url.pathname.split('/').filter(Boolean);
    const domain = seg[seg.length - 1];
    const known = ['posts', 'users', 'for-sale', 'auctions'];
    if (seg[0] !== 'api' || seg[1] !== 'v1' || seg[2] !== 'search' || !known.includes(domain)) {
      return json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    state.calls.push({ domain, query: url.search });

    const q = url.searchParams.get('q') ?? '';
    if (q === 'down') {
      return json(res, 503, { success: false, error: { code: 'SEARCH_UNAVAILABLE' } });
    }
    if (q === 'partial' && domain === 'users') {
      return json(res, 503, { success: false, error: { code: 'SEARCH_UNAVAILABLE' } });
    }
    if (q === 'empty') {
      const empty = {
        posts: { posts: [], total: 0, has_more: false },
        users: { users: [], total: 0, limit: 20, offset: 0 },
        'for-sale': { for_sales: [], has_more: false, next_cursor: null },
        auctions: { auctions: [], total: 0, limit: 20, offset: 0 },
      };
      return json(res, 200, { success: true, data: empty[domain] });
    }
    return json(res, 200, { success: true, data: domainResponse(domain, url) });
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
      ROBOTS_INDEXING_ENABLED: 'false',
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

async function get(pathname) {
  state.calls = [];
  const res = await fetch(`${state.webBase}${pathname}`, { redirect: 'manual' });
  return { status: res.status, headers: res.headers, html: await res.text() };
}

test('empty and short queries render the prompt with no search API calls', async () => {
  for (const pathname of ['/search', '/search?q=a']) {
    const { status, html } = await get(pathname);
    assert.equal(status, 200, pathname);
    assert.ok(html.includes('Cari di HiShumi'), `${pathname} shows the prompt`);
    assert.equal(state.calls.length, 0, `${pathname} must not call search APIs`);
  }
});

function paramsOf(call) {
  return new URLSearchParams(call.query);
}

test('valid query fans out to all four domains and renders results', async () => {
  const { status, html } = await get('/search?q=koi');
  assert.equal(status, 200);
  assert.equal(state.calls.length, 4);
  for (const call of state.calls) {
    assert.equal(paramsOf(call).get('q'), 'koi');
  }
  assert.ok(html.includes('johan'));
  assert.ok(html.includes('Kohaku Sale 1'));
  assert.ok(html.includes('Kohaku Auction 1'));
  assert.ok(html.includes('Post Kohaku 1'));
  assert.ok(!html.includes('Hasil berikutnya'), 'All tab never paginates');
});

test('per-type tabs paginate and preserve the query', async () => {
  const users = await get('/search?q=koi&type=users');
  assert.equal(users.status, 200);
  assert.ok(users.html.includes('Hasil berikutnya'));
  assert.ok(users.html.includes('offset=12'));
  const usersCall = state.calls.find((c) => c.domain === 'users');
  assert.equal(paramsOf(usersCall).get('offset'), null, 'page 1 omits offset');

  const usersPage2 = await get('/search?q=koi&type=users&offset=12');
  assert.equal(usersPage2.status, 200);
  assert.ok(usersPage2.html.includes('offset=24'), 'next page continues from offset 12');
  const usersCall2 = state.calls.find((c) => c.domain === 'users');
  assert.equal(paramsOf(usersCall2).get('offset'), '12');
  for (const call of state.calls.filter((c) => c.domain !== 'users')) {
    assert.equal(paramsOf(call).get('offset'), null);
  }

  const sale = await get('/search?q=koi&type=for-sale');
  assert.equal(sale.status, 200);
  assert.ok(sale.html.includes('cursor=cursor-1'));
  const saleCall = state.calls.find((c) => c.domain === 'for-sale');
  assert.equal(paramsOf(saleCall).get('cursor'), null);

  const salePage2 = await get('/search?q=koi&type=for-sale&cursor=cursor-1');
  assert.equal(salePage2.status, 200);
  const saleCall2 = state.calls.find((c) => c.domain === 'for-sale');
  assert.equal(paramsOf(saleCall2).get('cursor'), 'cursor-1');
  assert.ok(salePage2.html.includes('cursor=cursor-2'));
});

test('empty result, partial failure, and total outage are distinct', async () => {
  const empty = await get('/search?q=empty');
  assert.equal(empty.status, 200);
  assert.ok(empty.html.includes('Belum ada hasil yang cocok'));

  const partial = await get('/search?q=partial');
  assert.equal(partial.status, 200);
  assert.ok(partial.html.includes('Sebagian kategori pencarian sedang tidak tersedia'));
  assert.ok(partial.html.includes('Coba lagi'));
  assert.ok(partial.html.includes('href="/search?q=partial"'));
  assert.ok(partial.html.includes('Kohaku Sale 1'), 'healthy domains still render');

  const down = await get('/search?q=down');
  assert.equal(down.status, 200);
  assert.ok(down.html.includes('Pencarian sedang tidak tersedia. Coba lagi beberapa saat.'));
  assert.ok(down.html.includes('href="/search?q=down"'));
});

test('quick-search proxy forwards limit=3, rejects short queries, and is no-store', async () => {
  state.calls = [];
  const ok = await fetch(`${state.webBase}/api/search?q=koi`);
  assert.equal(ok.status, 200);
  assert.equal(ok.headers.get('cache-control'), 'no-store');
  assert.equal(state.calls.length, 4);
  for (const call of state.calls) {
    const params = paramsOf(call);
    assert.equal(params.get('q'), 'koi');
    assert.equal(params.get('limit'), '3');
  }
  const body = await ok.json();
  assert.equal(body.users.ok, true);
  assert.equal(body.users.items.length, 3);
  assert.equal(body.forSale.ok, true);
  assert.equal(body.auctions.ok, true);
  assert.equal(body.posts.ok, true);

  const short = await fetch(`${state.webBase}/api/search?q=a`);
  assert.equal(short.status, 400);
});

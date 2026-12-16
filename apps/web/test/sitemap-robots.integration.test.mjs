// S-2 — HTTP behavior of the crawler foundation (/sitemap.xml, /robots.txt).
//
// Proves against the REAL production server (`next start`) that:
//   - /sitemap.xml is 200 and lists exactly the ten approved static public
//     identities as absolute https://hishumi.com URLs (no /search, no dynamic
//     detail URLs, no localhost/preview/Railway/www hosts)
//   - /robots.txt with ROBOTS_INDEXING_ENABLED=true allows crawling, does not
//     disallow /search (the page carries its own noindex), and advertises the
//     canonical production sitemap
//   - /robots.txt without the flag is fail-closed: Disallow: / with no
//     sitemap pointer and no production-host advertisement
//   - the indexing decision is evaluated at request time: one build artifact
//     serves both modes depending only on the runtime flag
//
// Dependency-free: node:test + `next start`. Requires a prior `npm run build`.
//
// Run: npm run build && node --test --test-concurrency=1 test/sitemap-robots.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const EXPECTED_LOCS = [
  'https://hishumi.com/',
  'https://hishumi.com/post',
  'https://hishumi.com/for-sale',
  'https://hishumi.com/auction',
  'https://hishumi.com/support',
  'https://hishumi.com/terms',
  'https://hishumi.com/privacy',
  'https://hishumi.com/buyer-policy',
  'https://hishumi.com/seller-policy',
  'https://hishumi.com/auction-rules',
];

const state = { allow: null, blocked: null };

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

async function bootWeb(extraEnv) {
  const webPort = await freePort();
  const base = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  const env = {
    ...process.env,
    PORT: String(webPort),
    API_BASE_URL: `http://127.0.0.1:${state.apiPort}`,
    ...extraEnv,
  };
  for (const key of Object.keys(extraEnv)) {
    if (extraEnv[key] === undefined) delete env[key];
  }
  const proc = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env,
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  const deadline = Date.now() + 30000;
  for (;;) {
    try {
      const res = await fetch(base, { redirect: 'manual' });
      if (res.status) break;
    } catch {
      /* not up yet */
    }
    if (Date.now() > deadline) {
      proc.kill();
      throw new Error('web server did not become ready in time');
    }
    await delay(300);
  }
  return { proc, base };
}

async function get(base, pathname) {
  const res = await fetch(`${base}${pathname}`, { redirect: 'manual' });
  return { status: res.status, contentType: res.headers.get('content-type') ?? '', text: await res.text() };
}

function locs(xml) {
  return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1]);
}

before(async () => {
  const buildId = path.join(APP_DIR, '.next', 'BUILD_ID');
  try {
    await import('node:fs').then((fs) => fs.promises.access(buildId));
  } catch {
    throw new Error('Missing .next/BUILD_ID — run `npm run build` before `npm test`.');
  }

  // Stub upstream: empty public lists (200). The static-foundation tests
  // below assert the ten approved identities; dynamic collection is covered
  // by dynamic-sitemap.integration.test.mjs against a populated stub.
  state.api = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x');
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };
    if (url.pathname === '/api/v1/feed') {
      return json(200, { success: true, data: { data: [], next_cursor: null, has_more: false } });
    }
    if (url.pathname === '/api/v1/for-sale') {
      return json(200, { success: true, data: { for_sales: [], page: 1, limit: 100, total: 0, has_more: false } });
    }
    if (url.pathname === '/api/v1/auctions') {
      return json(200, { success: true, data: { data: [], next_cursor: '', has_more: false } });
    }
    return json(404, { success: false, error: { code: 'NOT_FOUND' } });
  });
  await new Promise((r) => state.api.listen(0, '127.0.0.1', r));
  state.apiPort = state.api.address().port;

  // Boot A: indexing explicitly enabled (public-production posture).
  state.allow = await bootWeb({ ROBOTS_INDEXING_ENABLED: 'true' });
  // Boot B: flag absent (staging posture) — same build artifact, runtime flag
  // alone must flip the posture. Proves request-time evaluation.
  state.blocked = await bootWeb({ ROBOTS_INDEXING_ENABLED: undefined });
});

after(async () => {
  if (state.allow) state.allow.proc.kill();
  if (state.blocked) state.blocked.proc.kill();
  if (state.api) await new Promise((r) => state.api.close(r));
});

test('sitemap lists exactly the ten approved static identities as absolute canonical URLs', async () => {
  const { status, contentType, text } = await get(state.allow.base, '/sitemap.xml');

  assert.equal(status, 200);
  assert.match(contentType, /xml/);
  assert.deepEqual(locs(text), EXPECTED_LOCS);
});

test('sitemap contains no search, detail, or non-canonical hosts', async () => {
  const { text } = await get(state.allow.base, '/sitemap.xml');
  const lower = text.toLowerCase();

  assert.ok(!lower.includes('/search'), 'sitemap must exclude /search');
  assert.ok(!lower.includes('/profile/'), 'sitemap must exclude dynamic profiles');
  assert.ok(!lower.includes('localhost'), 'no localhost host');
  assert.ok(!lower.includes('vercel'), 'no preview host');
  assert.ok(!lower.includes('railway'), 'no Railway host');
  assert.ok(!lower.includes('www.hishumi.com'), 'no www host');
  for (const loc of locs(text)) {
    assert.ok(loc.startsWith('https://hishumi.com/'), `non-canonical loc: ${loc}`);
  }
});

test('robots with the flag enabled allows crawling and advertises the canonical sitemap', async () => {
  const { status, contentType, text } = await get(state.allow.base, '/robots.txt');

  assert.equal(status, 200);
  assert.match(contentType, /plain/);
  assert.match(text, /^User-Agent: \*$/m);
  assert.match(text, /^Allow: \/$/m);
  assert.ok(!/^Disallow: \/$/m.test(text), 'enabled robots must not block /');
  assert.ok(!text.includes('Disallow: /search'), '/search must stay readable so crawlers see its noindex');
  assert.match(text, /^Sitemap: https:\/\/hishumi\.com\/sitemap\.xml$/m);
});

test('robots without the flag is fail-closed: block-all, no sitemap advertisement', async () => {
  const { status, text } = await get(state.blocked.base, '/robots.txt');

  assert.equal(status, 200);
  assert.match(text, /^User-Agent: \*$/m);
  assert.match(text, /^Disallow: \/$/m);
  assert.ok(!text.includes('Sitemap:'), 'fail-closed robots must not advertise any sitemap');
  assert.ok(!text.toLowerCase().includes('hishumi.com'), 'fail-closed robots must not advertise the production host');
});

test('robots mode flips on the runtime flag alone, from one build artifact', async () => {
  const enabled = await get(state.allow.base, '/robots.txt');
  const blocked = await get(state.blocked.base, '/robots.txt');

  assert.ok(/^Allow: \/$/m.test(enabled.text));
  assert.ok(/^Disallow: \/$/m.test(blocked.text));
});

test('sitemap without the flag advertises no production URL', async () => {
  const { status, contentType, text } = await get(state.blocked.base, '/sitemap.xml');

  assert.equal(status, 200);
  assert.match(contentType, /xml/);
  assert.deepEqual(locs(text), []);
  assert.ok(!text.toLowerCase().includes('hishumi.com'), 'fail-closed sitemap must not advertise the production host');
});

test('sitemap mode flips on the runtime flag alone, from one build artifact', async () => {
  const enabled = await get(state.allow.base, '/sitemap.xml');
  const blocked = await get(state.blocked.base, '/sitemap.xml');

  assert.deepEqual(locs(enabled.text), EXPECTED_LOCS);
  assert.deepEqual(locs(blocked.text), []);
});

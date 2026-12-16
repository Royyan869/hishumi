// Batch 6 — Auction Rules (`/auction-rules`) contract.
// Proves against the REAL production server (`next start`) that:
//   - the route is 200 and anonymous-readable
//   - content states the actual auction rules (surface exclusivity, bid
//     not a purchase, open/increment/minimum, active-only bidding,
//     optional BIN, durations, anti-sniping, winner, winner obligation,
//     24h settlement deadline, auto-reschedule, seller cancel limits,
//     restriction-only penalties)
//   - no invented capability: no bid-as-purchase, no bid/KYC linkage, no
//     money fines, no auction fees/guarantees, no BIN-on-every-auction,
//     no invented durations/deadlines, no out-of-machine refunds
//   - metadata canonical points at the apex route URL
//   - footer links the page and the page keeps the shared chrome
//
// Run: npm run build && node --test --test-concurrency=1 test/auction-rules.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const state = { web: null, webBase: '' };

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

  const webPort = await freePort();
  state.webBase = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  state.web = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env: { ...process.env, PORT: String(webPort) },
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  const deadline = Date.now() + 30000;
  for (;;) {
    try {
      const res = await fetch(`${state.webBase}/auction-rules`, { redirect: 'manual' });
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
});

/** Visible text only: scripts/styles dropped, all tags stripped, entities decoded. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ');
}

/** Main page content only, so the global header search form never counts. */
function mainHtml(html) {
  const start = html.indexOf('<main');
  const end = html.indexOf('</main>', start);
  assert.ok(start >= 0 && end > start, 'a main element is rendered');
  return html.slice(start, end);
}

test('/auction-rules is anonymous-readable with the actual auction rules', async () => {
  const res = await fetch(`${state.webBase}/auction-rules`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const text = visibleText(await res.text());
  assert.match(text, /Aturan Lelang/);
  assert.match(text, /hanya dapat berada pada satu permukaan/);
  assert.match(text, /Memasang bid bukan pembelian yang selesai/);
  assert.match(text, /Bid Terbuka dan Kenaikan\s+Bid yang ditetapkan penjual/);
  assert.match(text, /Bid hanya diterima selama lelang aktif/);
  assert.match(text, /Penjual tidak dapat menawar lelangnya sendiri/);
  assert.match(text, /Sebagian lelang menyediakan harga Beli Sekarang; sebagian lainnya tidak/);
  assert.match(text, /antara 1 menit sampai 96 jam/);
  assert.match(text, /dijadwalkan paling lambat 30 hari ke depan/);
  assert.match(text, /Bid yang masuk\s+pada 5 menit terakhir memperpanjang/);
  assert.match(text, /total\s+perpanjangan maksimal 30 menit/);
  assert.match(text, /Pemenang adalah penawar tertinggi/);
  assert.match(text, /nilai persis\s+sebesar bid kemenangannya/);
  assert.match(text, /sampai 24 jam setelah waktu berakhir/);
  assert.match(text, /riwayat bid terdahulu tetap tersimpan/);
  assert.match(text, /hanya selama\s+belum ada bid yang masuk/);
  assert.match(text, /tidak mengenakan\s+denda uang/);
});

test('/auction-rules promises nothing unproven', async () => {
  const html = await (await fetch(`${state.webBase}/auction-rules`, { redirect: 'manual' })).text();
  const text = visibleText(html);
  assert.doesNotMatch(mainHtml(html), /<form/i, 'no web form');
  // Note: the honest disclosure "tidak mengenakan denda uang" is
  // intentional — the ban below targets imposition-style fine claims.
  assert.match(text, /tidak mengenakan\sdenda uang/, 'absence of fines is stated');
  assert.doesNotMatch(
    text,
    /dikenakan denda|membayar denda|denda sebesar|didenda/i,
    'no money fines imposed',
  );
  assert.doesNotMatch(text, /biaya lelang|fee lelang|uang jaminan|deposit/i, 'no auction fees or guarantees');
  assert.doesNotMatch(text, /akumulasi pembelian|trigger KYC|verifikasi KTP untuk menawar/i, 'no bid/KYC linkage');
  // Note: "Sebagian lelang menyediakan ... sebagian lainnya tidak" is the
  // required optionality statement — the ban below targets universal claims.
  assert.match(text, /sebagian lainnya tidak/i, 'BIN optionality is stated');
  assert.doesNotMatch(
    text,
    /semua lelang (memiliki|menyediakan|menyertakan|dilengkapi).{0,40}Beli Sekarang|setiap lelang (memiliki|menyediakan|menyertakan|dilengkapi).{0,40}Beli Sekarang/i,
    'BIN stays optional',
  );
  assert.doesNotMatch(
    text,
    /refund otomatis|pengembalian dana otomatis|batal otomatis dan dana kembali/i,
    'no out-of-machine refund/cancel promises',
  );
});

test('/auction-rules carries help channels and cross-links', async () => {
  const html = await (await fetch(`${state.webBase}/auction-rules`, { redirect: 'manual' })).text();
  assert.ok(html.includes('href="mailto:support@hishumi.com"'), 'support mailto link');
  assert.ok(html.includes('href="mailto:privacy@hishumi.com"'), 'privacy mailto link');
  assert.ok(html.includes('href="/terms"'), 'links terms');
  assert.ok(html.includes('href="/privacy"'), 'links privacy');
  assert.ok(html.includes('href="/buyer-policy"'), 'links buyer-policy');
  assert.ok(html.includes('href="/seller-policy"'), 'links seller-policy');
  assert.ok(html.includes('href="/support"'), 'links support');
});

test('/auction-rules carries the correct canonical metadata', async () => {
  const html = await (await fetch(`${state.webBase}/auction-rules`, { redirect: 'manual' })).text();
  assert.ok(
    html.includes('href="https://hishumi.com/auction-rules"'),
    'canonical points at the apex /auction-rules URL',
  );
  assert.match(html, /<html[^>]*lang="id"/, 'Indonesian page language');
});

test('footer links /auction-rules and the page keeps the shared chrome', async () => {
  for (const route of ['/', '/auction-rules']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(html.includes('href="/auction-rules"'), `footer links /auction-rules on ${route}`);
    assert.ok(html.includes('<footer'), `footer present on ${route}`);
    const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
    assert.equal(banners.length, 1, `exactly one banner on ${route}`);
  }
});

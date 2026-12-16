// Batch 3C — Terms/Privacy content convergence lock (static, no build).
//
// Single-version guarantee without a shared runtime dependency: the mobile
// ARB (`apps/mobile/lib/l10n/app_id.arb`) is the copy authority for the
// in-app documents, and the web pages (`src/app/terms/page.tsx`,
// `src/app/privacy/page.tsx`) must render the same section copy and the
// same document version. This test fails the build if either side drifts.
//
// Checks:
//   - identical document version on all four surfaces (web terms, web
//     privacy, ARB labels, `kTermsDocumentVersion` sent at registration)
//   - every anchor sentence of the final copy appears (normalized) in BOTH
//     the web page source and the ARB values
//   - no superseded template wording survives in either surface
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const MOBILE_DIR = path.resolve(WEB_DIR, '..', 'mobile');
const VERSION = '2026-12-16';

const readWeb = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');
const arb = JSON.parse(
  readFileSync(path.join(MOBILE_DIR, 'lib', 'l10n', 'app_id.arb'), 'utf8'),
);
const datasource = readFileSync(
  path.join(
    MOBILE_DIR,
    'lib',
    'domains',
    'user',
    'profile',
    'data',
    'datasources',
    'user_api_datasource.dart',
  ),
  'utf8',
);

/** Lowercase, entity-decoded, whitespace-collapsed — same normalization both sides. */
function norm(s) {
  return s
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ')
    .trim()
    .toLowerCase();
}

const TERMS_ANCHORS = [
  'HiShumi adalah platform jual beli ikan hias, khususnya ikan koi',
  'PT LABUDA CIPTA ABADI',
  'Bojonegoro, Kedu, Temanggung, Jawa Tengah',
  'persetujuan tersebut dicatat beserta versi dokumennya',
  'lisensi non-eksklusif untuk menampilkan, menyimpan, dan memoderasi',
  'dapat ditindak melalui laporan pengguna, moderasi, pembatasan layanan',
  'Pembayaran diproses oleh penyedia pihak ketiga (Midtrans)',
  'Keputusan penindakan moderasi dapat diajukan banding',
  'Sejauh diizinkan oleh hukum yang berlaku',
  'Perubahan material diumumkan secara wajar',
  'support@hishumi.com',
  'privacy@hishumi.com',
];

const PRIVACY_ANCHORS = [
  'Hanya praktik yang benar-benar kami lakukan yang dicantumkan di sini',
  'NIK disimpan terenkripsi',
  'penyimpanan privat dengan akses terbatas',
  'Website publik HiShumi tidak memakai cookie pelacakan',
  'Layanan ekspor portabel, penarikan persetujuan, dan keberatan pemrosesan otomatis belum tersedia',
  'Kami tidak menetapkan batas waktu umum',
  'ap-southeast-1 (Singapura)',
  'Mekanisme pengamanan transfer tambahan belum ditetapkan',
  'tidak menyediakan verifikasi usia',
  'privacy@hishumi.com',
];

const TEMPLATE_RESIDUE = [
  'mengunduh satu salinan materi',
  'tanpa pemberitahuan sebelumnya',
  'punitif yang timbul',
  'browser type, OS',
  'memastikan perlindungan yang memadai',
  'tidak dengan sengaja mengumpulkan',
  'kontrol preferensi cookie melalui pengaturan browser',
];

test('one document version on all four surfaces', () => {
  assert.match(norm(readWeb('src/app/terms/page.tsx')), new RegExp(`versi ${VERSION}`));
  assert.match(norm(readWeb('src/app/privacy/page.tsx')), new RegExp(`versi ${VERSION}`));
  assert.ok(norm(arb.termsLastUpdated).includes(VERSION), 'ARB terms label carries the version');
  assert.ok(norm(arb.privacyLastUpdated).includes(VERSION), 'ARB privacy label carries the version');
  const m = datasource.match(/kTermsDocumentVersion = '([^']+)'/);
  assert.ok(m, 'registration version constant exists');
  assert.equal(m[1], VERSION, 'registration sends the displayed Terms version');
});

test('terms section copy is identical on web and in-app', () => {
  const web = norm(readWeb('src/app/terms/page.tsx'));
  const keys = Object.keys(arb).filter((k) => k.startsWith('terms'));
  assert.ok(keys.length > 0, 'ARB carries the terms document');
  const app = norm(keys.map((k) => String(arb[k])).join('\n'));
  for (const anchor of TERMS_ANCHORS) {
    assert.ok(web.includes(norm(anchor)), `web terms missing: ${anchor}`);
    assert.ok(app.includes(norm(anchor)), `in-app terms missing: ${anchor}`);
  }
});

test('privacy section copy is identical on web and in-app', () => {
  const web = norm(readWeb('src/app/privacy/page.tsx'));
  const keys = Object.keys(arb).filter((k) => k.startsWith('privacy'));
  assert.ok(keys.length > 0, 'ARB carries the privacy document');
  const app = norm(keys.map((k) => String(arb[k])).join('\n'));
  for (const anchor of PRIVACY_ANCHORS) {
    assert.ok(web.includes(norm(anchor)), `web privacy missing: ${anchor}`);
    assert.ok(app.includes(norm(anchor)), `in-app privacy missing: ${anchor}`);
  }
});

test('superseded template wording survives on neither surface', () => {
  const surfaces = {
    'web terms': norm(readWeb('src/app/terms/page.tsx')),
    'web privacy': norm(readWeb('src/app/privacy/page.tsx')),
    'in-app terms+privacy': norm(
      Object.keys(arb)
        .filter((k) => k.startsWith('terms') || k.startsWith('privacy'))
        .map((k) => String(arb[k]))
        .join('\n'),
    ),
  };
  for (const [name, text] of Object.entries(surfaces)) {
    for (const residue of TEMPLATE_RESIDUE) {
      assert.ok(!text.includes(norm(residue)), `${name} still carries: ${residue}`);
    }
  }
});

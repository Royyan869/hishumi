// Regression test for inventory-aware For Sale detail (unique vs stock).
//
// Owner rules (canonical authority: backend `inventory_model`):
//   - unique / qty 1      -> NO stock information anywhere.
//   - inventory / qty 5   -> "Stok tersedia: 5".
//   - inventory / qty 1   -> "Tersisa 1" (must NOT be hidden).
//   - inventory / qty 0   -> "Stok habis".
//   - mode is NEVER inferred from quantity.
//
// Pure unit test over `src/lib/for-sale-stock.ts` (no build, no server),
// plus a source-level lock that the detail view renders stock only through
// the inventory-aware helpers.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { stockAttributeValue, stockAvailability } from '../src/lib/for-sale-stock.ts';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const DETAIL = 'src/components/for-sale/for-sale-detail.tsx';
const TYPES = 'src/types/for-sale.ts';

// ── Required matrix ──────────────────────────────────────────────────────

test('unique qty 1 shows no stock information', () => {
  const sale = { inventory_model: 'unique', quantity: 1 };
  assert.equal(stockAttributeValue(sale), null);
  assert.equal(stockAvailability(sale), null);
});

test('inventory qty 5 shows Stok tersedia: 5', () => {
  const sale = { inventory_model: 'inventory', quantity: 5 };
  assert.equal(stockAttributeValue(sale), '5');
  assert.deepEqual(stockAvailability(sale), { kind: 'available', count: 5 });
});

test('inventory qty 1 shows Tersisa 1 (never hidden)', () => {
  const sale = { inventory_model: 'inventory', quantity: 1 };
  assert.equal(stockAttributeValue(sale), '1');
  assert.deepEqual(stockAvailability(sale), { kind: 'last' });
});

test('inventory qty 0 shows Stok habis', () => {
  const sale = { inventory_model: 'inventory', quantity: 0 };
  assert.equal(stockAttributeValue(sale), '0');
  assert.deepEqual(stockAvailability(sale), { kind: 'out' });
});

// ── Mode is never inferred from quantity ─────────────────────────────────

test('same quantity renders differently by mode (model authority, not qty)', () => {
  const unique = { inventory_model: 'unique', quantity: 1 };
  const inventory = { inventory_model: 'inventory', quantity: 1 };
  assert.equal(stockAttributeValue(unique), null);
  assert.notEqual(stockAttributeValue(inventory), null);
  assert.equal(stockAvailability(unique), null);
  assert.notEqual(stockAvailability(inventory), null);
});

test('unknown or missing mode shows no stock (fail closed, never guess)', () => {
  assert.equal(
    stockAttributeValue({ inventory_model: undefined, quantity: 5 }),
    null,
  );
  assert.equal(
    stockAvailability({ inventory_model: 'mass', quantity: 5 }),
    null,
  );
});

// ── Source-level locks ───────────────────────────────────────────────────

test('detail type projects the canonical inventory_model', () => {
  const types = readFileSync(path.join(WEB_DIR, TYPES), 'utf8');
  assert.match(types, /inventory_model:\s*'unique'\s*\|\s*'inventory'/);
});

test('detail view gates every stock render on inventory_model', () => {
  const view = readFileSync(path.join(WEB_DIR, DETAIL), 'utf8');
  assert.ok(view.includes('stockAttributeValue'), 'attribute row goes through the helper');
  assert.ok(view.includes('stockAvailability'), 'price block goes through the helper');
  assert.ok(view.includes('Tersisa 1'), 'last-item copy exists');
  assert.doesNotMatch(
    view,
    /typeof sale\.quantity === 'number' && sale\.quantity/,
    'no raw quantity-gated stock render may remain',
  );
});

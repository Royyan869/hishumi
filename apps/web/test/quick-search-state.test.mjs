// Unit — header quick-search render state: previous-query results must
// never be shown under newer input (stale-result guard) and short/error
// states stay distinct.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { quickSearchViewState } from '../src/components/search/quick-search-state.ts';

const emptyResults = {
  posts: { ok: true, items: [], total: 0, hasMore: false },
  users: { ok: true, items: [], total: 0, hasMore: false },
  forSale: { ok: true, items: [], hasMore: false, nextCursor: null },
  auctions: { ok: true, items: [], total: 0, hasMore: false },
};

test('short and empty queries never request or render results', () => {
  for (const query of ['', ' ', 'a']) {
    assert.deepEqual(
      quickSearchViewState({ query, results: emptyResults, settledQuery: query.trim(), loading: false, requestError: false }),
      { kind: 'too-short' },
    );
  }
});

test('results are only rendered for the query that produced them', () => {
  assert.deepEqual(
    quickSearchViewState({ query: 'koi', results: emptyResults, settledQuery: 'kohak', loading: false, requestError: false }),
    { kind: 'loading' },
    'previous query results must not render under newer input',
  );
  const fresh = quickSearchViewState({ query: ' koi ', results: emptyResults, settledQuery: 'koi', loading: false, requestError: false });
  assert.equal(fresh.kind, 'results');
  assert.equal(fresh.query, 'koi');
  assert.equal(fresh.results, emptyResults);
});

test('loading and error states take precedence over cached results', () => {
  assert.deepEqual(
    quickSearchViewState({ query: 'koi', results: emptyResults, settledQuery: 'koi', loading: true, requestError: false }),
    { kind: 'loading' },
  );
  assert.deepEqual(
    quickSearchViewState({ query: 'koi', results: emptyResults, settledQuery: 'koi', loading: false, requestError: true }),
    { kind: 'error' },
  );
});

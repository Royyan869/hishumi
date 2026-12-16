import type { SearchResults } from '@/lib/api';

/**
 * Render state for the header quick-search launcher. Pure so the
 * stale-result contract is testable without a DOM:
 * results are only shown for the trimmed query that produced them.
 */
export type QuickSearchViewState =
  | { kind: 'too-short' }
  | { kind: 'error' }
  | { kind: 'loading' }
  | { kind: 'results'; query: string; results: SearchResults };

export function quickSearchViewState({
  query,
  results,
  settledQuery,
  loading,
  requestError,
}: {
  query: string;
  results: SearchResults | null;
  settledQuery: string;
  loading: boolean;
  requestError: boolean;
}): QuickSearchViewState {
  const trimmed = query.trim();
  if (trimmed.length < 2) return { kind: 'too-short' };
  if (requestError) return { kind: 'error' };
  if (loading || results === null || settledQuery !== trimmed) return { kind: 'loading' };
  return { kind: 'results', query: trimmed, results };
}

/**
 * Explicit indexing switch for crawlers (S-2). Server-side only: read exclusively
 * from a non-public env var so the value never reaches the browser bundle.
 *
 * - `'true'`: public production — crawlers allowed, sitemap advertised.
 * - anything else (false / empty / unset): fail-closed — nothing advertised.
 *
 * Production hosting must set `ROBOTS_INDEXING_ENABLED=true` explicitly.
 * Never infer this from NODE_ENV or a preview hostname: staging builds also
 * run with NODE_ENV=production, and staging may share the production build
 * artifact — so consumers must evaluate this per request (force-dynamic),
 * never bake it at build time.
 */
export function isIndexingEnabled(env: NodeJS.ProcessEnv = process.env): boolean {
  return (env.ROBOTS_INDEXING_ENABLED ?? '').trim().toLowerCase() === 'true';
}

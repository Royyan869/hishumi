import type { MetadataRoute } from 'next';
import { isIndexingEnabled } from '@/lib/indexing';
import { resolveSiteUrl } from '@/lib/site-url';

// robots.txt must be evaluated per request, not baked at build time: staging
// and production may share one build artifact (`next build` always runs with
// NODE_ENV=production), so only a runtime flag can tell public production
// apart from staging.
export const dynamic = 'force-dynamic';

export default function robots(): MetadataRoute.Robots {
  if (!isIndexingEnabled()) {
    // Fail-closed: block everything, advertise nothing (in particular, never
    // point staging at the production sitemap).
    return { rules: { userAgent: '*', disallow: '/' } };
  }
  return {
    // `/search` is intentionally NOT disallowed: the page carries its own
    // `noindex` metadata and crawlers must be able to read that instruction.
    rules: { userAgent: '*', allow: '/' },
    sitemap: `${resolveSiteUrl()}/sitemap.xml`,
  };
}

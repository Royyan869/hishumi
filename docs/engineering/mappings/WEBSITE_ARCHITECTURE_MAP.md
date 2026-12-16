# Website Architecture Map — Next.js (`apps/web/`)

**Status:** MAPPED (Phase 1, Website). Factual inventory only — no assessment, no severity, no recommendations.
**Date / baseline:** 2026-12-16. Method: read-only inspection (no code, dependency, config, build, or test execution).
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`; governed by `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.
**Backend reference:** `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md` used only for contract orientation (public route prefixes), never as proof of website behavior.

Evidence vocabulary: **VERIFIED FACT** (source/config cited), **OBSERVED BEHAVIOR** (flow visible in code/tests, not executed), **UNKNOWN / NOT VERIFIED** (insufficient evidence). **AUTHORITY CANDIDATE** = component claiming/appearing to own a responsibility; none declared canonical.

---

## 1. Executive overview

- Public, anonymous, read-only Next.js App Router SPA/SSR website: `hishumi-web` v0.1.0 (`package.json:2-3`), Next.js `^16.4.6` (installed 16.4.6), React `^19.2.0`, React DOM `^19.2.0`, TypeScript `^5.9.3`, Tailwind CSS `^3.4.17`, npm (`package-lock.json` present). Only 3 runtime dependencies (`next`, `react`, `react-dom` — `package.json:16-20`) — no Firebase, no auth SDK, no HTTP client library, no state library, no UI kit, no icon library.
- Size: `apps/web/src/` = 99 files (98 `.ts`/`.tsx` + `globals.css`), organized as `src/app/` (App Router routes + 1 route handler + metadata files), `src/components/` (53 `.ts`/`.tsx`), `src/lib/` (7 files), `src/types/` (8 files); `test/` = 47 `*.test.mjs` (Node `node:test`). No `middleware.ts`/`proxy.ts` in `src/` or app root.
- **VERIFIED FACT:** All data access is server-side through one module `src/lib/api.ts:93-124` `fetchPublic<T>` (`cache: 'no-store'`, base `process.env.API_BASE_URL` or default `http://localhost:8080`, `:55-63`). It calls only anonymous public backend GET endpoints (`/api/v1/for-sale...`, `/api/v1/auctions...`, `/api/v1/search/...`, `/api/v1/feed`, `/api/v1/users/...`, `/api/v1/posts/...`). The only client-side `fetch` is to the same-origin route handler `/api/search?q=...` (`components/search/search-launcher.tsx:77-82`) which proxies `searchPublic` server-side (`app/api/search/route.ts:6-16`).
- **VERIFIED FACT:** Rendering model is server-first: every `page.tsx` is a server component (async, direct `lib/api.ts` calls); `export const dynamic = 'force-dynamic'` is set on all live-data pages and metadata routes (home `:10`, for-sale/auction/post indexes + details, profile detail, search route, robots, sitemap). 17 files carry `'use client'` (detail error boundaries, interactive widgets such as theme selector, search launcher, countdown, media gallery, profile tabs/showcase, app install banner). One server action file (`components/user/profile-reviews-actions.ts:1 'use server'`) exposes retry wrappers for ratings.
- **NO AUTHENTICATION OR AUTHORIZATION** in website source: no Firebase imports, no token/cookie/session storage, no `Authorization` header construction, no login/register routes. Only browser persistence keys found: theme preference `hishumi_web_theme` (`lib/theme-config.ts:5`, `lib/use-theme.ts`) and app-install-banner dismissal key (`components/app-install-banner.tsx:18,55`). Privacy page text states the website uses no tracking cookies and stores no login session (`app/privacy/page.tsx:151`, content assertion, not runtime verification).
- **OBSERVED BEHAVIOR (facts, not assessment):** `next.config.mjs` sets `reactStrictMode: true` and `experimental.agentUpgrade: 'security'`; no `images` config and `<img>` is used (eslint rule `@next/next/no-img-element` disabled with rationale in `eslint.config.mjs`). SEO/indexing is gated by a runtime env switch `ROBOTS_INDEXING_ENABLED` (`lib/indexing.ts:15-17`), evaluated per request in `robots.ts`, `sitemap.ts` (both `force-dynamic`). Root `.github/workflows/guardrail.yml` contains no web build/test job (only admin build + backend/mobile steps) — CI execution for website is not verified present.

---

## 2. Verified repository structure

```text
apps/web/
  package.json            scripts + deps (3 runtime deps)
  package-lock.json       npm lockfile
  next.config.mjs         reactStrictMode + experimental.agentUpgrade 'security'
  tsconfig.json           strict, paths @/* -> ./src/*, next plugin
  eslint.config.mjs       eslint-config-next core-web-vitals + typescript; ignores .next/node_modules/next-env.d.ts;
                          disables @next/next/no-img-element
  postcss.config.mjs, tailwind.config.ts
  next-env.d.ts (generated, gitignored)
  eslint.config.mjs, README.md, AGENTS.md (auto next-dev block)
  .env.example            API_BASE_URL, NEXT_PUBLIC_SITE_URL, ROBOTS_INDEXING_ENABLED (names only)
  .gitignore              /node_modules, /.next/, /out/, /build, .env*, *.tsbuildinfo
  public/                 app_logo.png, app_logo_text.png, cover_profile.png
  .next/, node_modules/, tsconfig.tsbuildinfo (local build artifacts, not source)
  src/
    app/                  App Router (15 page.tsx, 5 error.tsx, 5 not-found.tsx, 1 loading.tsx)
      layout.tsx          root layout + metadata + theme bootstrap Script + header/banner/footer
      page.tsx            / home (For Sale + Auction discovery)
      globals.css
      error.tsx           global route error boundary ('use client')
      not-found.tsx       global 404
      robots.ts           metadata route (force-dynamic, indexing gate)
      sitemap.ts          metadata route (force-dynamic, indexing gate, cursor pagination)
      api/search/route.ts Route Handler GET same-origin quick search proxy (force-dynamic)
      for-sale/page.tsx, for-sale/[id]/{page,error,not-found}.tsx
      auction/page.tsx, auction/[id]/{page,error,not-found}.tsx
      post/page.tsx, post/[id]/{page,error,not-found}.tsx
      profile/[id]/{page,error,not-found}.tsx
      search/{page.tsx,loading.tsx}
      privacy/page.tsx, terms/page.tsx, support/page.tsx, buyer-policy/page.tsx,
      seller-policy/page.tsx, auction-rules/page.tsx
    components/           53 .ts/.tsx (shared + domain)
      root components: app-handoff-notice, app-install-banner, attribute-list, brand-logo,
        card-image, media-gallery, media-viewer-nav.ts, site-footer, site-header-menu,
        site-header, theme-selector
      auction/ (9), for-sale/ (5), home/ (1), post/ (6), search/ (4), shared/ (2), user/ (15)
    lib/                  7 files: api.ts (server-only fetch + endpoint functions),
                          for-sale-stock.ts, format.ts, indexing.ts, site-url.ts,
                          theme-config.ts, use-theme.ts ('use client')
    types/                8 files: auction, feed, for-sale, post, public-card, rating,
                          resource-projection, user
  test/                   47 *.test.mjs (node:test), includes 19 *.integration.test.mjs
```

Directory responsibilities: `src/app` owns routes, metadata/SEO routes, error/not-found boundaries, and the single route handler; `src/components` owns presentation with domain subfolders; `src/lib` owns server fetch/DTO functions, canonical origin/indexing/format helpers, theme; `src/types` owns wire-shape interfaces.

---

## 3. Entry points and runtime lifecycle

### 3.1 Application entry — VERIFIED FACT

No custom `index`/`main` file: Next.js App Router entry is `src/app/layout.tsx` + per-route `page.tsx`. Root layout `layout.tsx:53-67` renders `<html lang="id" suppressHydrationWarning>` → `<body>` containing:
1. `<Script id="hishumi-theme-bootstrap" strategy="beforeInteractive">{THEME_BOOTSTRAP_SCRIPT}</Script>` (`:57-59`) — pre-hydration script read `localStorage['hishumi_web_theme']` / system preference and sets `data-theme-mode`, `dark`/`light` classes, colorScheme, theme-color metas (`lib/theme-config.ts:10-24`).
2. `<SiteHeader />` (`:60`; server component: nav links to `/for-sale`, `/auction`, `/post`, embeds client `<SearchLauncher />`, `<ThemeSelector />`, `<SiteHeaderMenu />` — `components/site-header.tsx:1-40`).
3. `<AppInstallBanner />` (`:61`, client component, dismissal persisted in localStorage and read via `useSyncExternalStore` — `components/app-install-banner.tsx:18-55`).
4. Route content `{children}` (`:62`).
5. `<SiteFooter />` (`:63`).

Root metadata (`layout.tsx:16-45`): `metadataBase: new URL(resolveSiteUrl())`, title template `%s — HiShumi`, description, icons `/app_logo.png`, default OpenGraph/Twitter; `viewport` (`:47-51`).

### 3.2 Initialization sequence / no root providers — VERIFIED FACT

- No React Context provider, no state library provider, no auth provider, no theme provider component: theme is a hook (`lib/use-theme.ts` `useThemePreference` using `useSyncExternalStore` over `localStorage` + `matchMedia` + custom event `hishumi-theme-change`, `:1-90`); banner state is local `useSyncExternalStore`.
- Runtime configuration read at request time from `process.env` inside server code: `API_BASE_URL` (`lib/api.ts:59-63`), `ROBOTS_INDEXING_ENABLED` (`lib/indexing.ts:15-17`), `NODE_ENV`/`NEXT_PUBLIC_SITE_URL` via `resolveSiteUrl()` (`lib/site-url.ts:27-34`). No runtime config route or client env fetch.
- Error initialization: Next.js error/not-found boundaries co-located (§8). No global window error listener/custom error reporting.
- No middleware or proxy file exists in the project source (search over `apps/web` excluding `node_modules` found only Next internals).

### 3.3 Rendering model (server vs client) — VERIFIED FACT

| Aspect | Observed implementation | Evidence |
|---|---|---|
| Route components | Server Components (all 15 `page.tsx` have no `'use client'`; async functions await `lib/api.ts` / `params` / `searchParams`) | `app/page.tsx:36-58`; `app/for-sale/[id]/page.tsx:73-87`; `app/profile/[id]/page.tsx:87-183` |
| Dynamic rendering | `export const dynamic = 'force-dynamic'` on home, for-sale index/detail, auction index/detail, post index/detail, profile detail, `api/search` route, `robots.ts`, `sitemap.ts` | grep list in §14; e.g. `app/page.tsx:10`, `app/search` has no force-dynamic flag but reads `searchParams` |
| Data cache policy | `fetch(..., { cache: 'no-store' })` for every public API call; React `cache()` per-request dedupe wrappers (`getForSaleCached`, `getAuctionCached`, `getAuctionBidsCached`, `getPublicProfileCached`, `getUserPostsCached`, `getPostCached`, `getPostCommentsCached`) | `lib/api.ts:93-124,222-223,242,254,329,354,413,437` |
| Client Components | 17 files with `'use client'`: `app/error.tsx`, four `[id]/error.tsx`, `components/auction/auction-countdown.tsx`, `components/search/search-launcher.tsx`, `components/shared/seller-dual-avatar.tsx`, `components/user/{profile-cover,profile-reviews-client,profile-showcase,profile-tabs}.tsx`, `components/app-install-banner.tsx`, `components/media-gallery.tsx`, `components/site-header-menu.tsx`, `components/theme-selector.tsx`, `lib/use-theme.ts` | grep `'use client'` |
| Server Actions | `components/user/profile-reviews-actions.ts:1` `'use server'` — four retry functions (`retryUserRatings`, `retryUserRatingSummary`, `retryUserRatingsGiven`, `retryUserRatingGivenSummary`) wrapping `getUserRatings*` reads | file full |
| Route Handlers | One: `app/api/search/route.ts:6-16` `GET` → validates `q` length 2–120 → `searchPublic(query, 3)` → `Response.json(results, {'Cache-Control': 'no-store'})` | file full |
| Client-side fetch | Only `SearchLauncher` → `/api/search?q=` with AbortController, 280ms debounce, `cache: 'no-store'` | `search-launcher.tsx:60-100` |
| `generateMetadata` | Per-detail async metadata with request-scoped cached fetch; returns noindex on not-found/degraded/non-active | `for-sale/[id]/page.tsx:31-71`; `profile/[id]/page.tsx:45-85`; `auction/[id]`, `post/[id]` |
| `generateStaticParams` | None found in source | grep |

---

## 4. Domain and feature inventory

All website routes are anonymous public reads. `page.tsx` count: 15.

| Route | Page file | Execution | Data source (lib/api.ts) | Backend endpoints | Metadata / indexing | Notes (evidence) |
|---|---|---|---|---|---|---|
| `/` | `app/page.tsx` (server, force-dynamic) | SSR on demand | `getForSaleList({limit:12})`, `getAuctionList({limit:12})` via `Promise.all` with independent settle | `/api/v1/for-sale`, `/api/v1/auctions` | canonical `/`, default OG/Twitter (`:17-34`) | Sections fail independently via `SectionResult` (`:39-51`); **HomeView** `components/home/home-view.tsx` |
| `/post` | `app/post/page.tsx` (server, force-dynamic) | SSR on demand | `getFeed({limit:20, cursor})` | `/api/v1/feed` | `generateMetadata` + canonical `/post` (`:30-...`); cursor opaque `?cursor=` | `PostIndexView`; pagination only when `has_more` + `next_cursor` (README; code comments `:19-...`) |
| `/post/[id]` | `app/post/[id]/page.tsx` (server, force-dynamic) | SSR on demand | `getPostCached`, `getPostCommentsCached` (independent seams) | `/api/v1/posts/:id`, `/api/v1/posts/:id/comments` | `generateMetadata` (`:29-...`) | `PostDetailView`; comments failure inline; `notFound()` on 404/400 — `PostDetailView`/`post-comments` |
| `/auction` | `app/auction/page.tsx` (server, force-dynamic) | SSR on demand | `getAuctionList({limit:20, cursor})` | `/api/v1/auctions` | `generateMetadata` + canonical `/auction` (`:40-...`) | `AuctionIndexView`; cursor pagination |
| `/auction/[id]` | `app/auction/[id]/page.tsx` (server, force-dynamic) | SSR on demand | `getAuctionCached`, `getAuctionBidsCached` | `/api/v1/auctions/:id`, `/auction/:id/bids` | `generateMetadata` (`:31-...`) | `AuctionDetailView`, `AuctionBidHistory`, `AuctionCountdown`, `AuctionSellerCard`, `AuctionStatusBadge`, outcome module; bid failure inline (README commentary) |
| `/for-sale` | `app/for-sale/page.tsx` (server, force-dynamic) | SSR on demand | `getForSaleList({page, limit:12})` | `/api/v1/for-sale` | `generateMetadata` + canonical (`:34-...`) | `ForSaleIndexView`; `?page=` numeric param |
| `/for-sale/[id]` | `app/for-sale/[id]/page.tsx` (server, force-dynamic) | SSR on demand | `getForSaleCached` | `/api/v1/for-sale/:id` | `generateMetadata` with `status==='active'` indexable gate (`:40-50`); noindex/NotFound handling | `ForSaleDetailView`, `ForSaleCard`, `SellerCard`, status badge |
| `/profile/[id]` | `app/profile/[id]/page.tsx` (server, force-dynamic) | SSR on demand | `getPublicProfileCached` then parallel `getUserPostsCached`, `getForSaleList({seller_id})`, `getAuctionList({seller_id})`, `getUserRatings`, `getUserRatingSummary`, `getUserRatingsGiven`, `getUserRatingGivenSummary` — each independent/failed-safe; lists skipped when degraded/non-seller (`:110-169`) | `/api/v1/users/:id`, `/users/:id/posts`, `/for-sale?seller_id=`, `/auctions?seller_id=`, `/users/:id/ratings[/summary|/given|/given/summary]` | `generateMetadata` (`:45-85`); degraded identity noindex | `PublicProfileView`, `ProfileAbout`, `ProfileActions`, `ProfileCover`, `ProfileTabs`, `ProfileShowcase`, `ProfilePosts`, `ProfileForSale`, `ProfileAuction`, `ProfileReviews`, `profile-reviews-client.tsx`, `ProfileLabels`, `profile-lifecycle`, `profile-cover-state`, `profile-reviews-actions` (server actions); visible client components: tabs/cover/showcase/reviews-client |
| `/search` | `app/search/page.tsx` (server; reads `searchParams`; no `dynamic` export) + `loading.tsx` | SSR on demand per `searchParams` | `searchPublic(query, SEARCH_PAGE_SIZE, {type, offset, cursor})` server-side; client quick search via `/api/search` handler | `/api/v1/search/posts`, `/search/users`, `/search/for-sale`, `/search/auctions` (4 parallel `allSettled`) | `metadata` robots `{index:false, follow:true}`, canonical `/search` (`:7-24`) | `SearchView`, `SearchResults`, `SearchLauncher`, `quick-search-state.ts`; `q` valid 2–120; `type` ∈ cards; `offset`/`cursor` params |
| `/terms` | `app/terms/page.tsx` (server) | static page | none | none | `metadata` title/description | legal copy; parity with mobile ARB enforced by `test/legal-parity.test.mjs` (comment `:1-15`) |
| `/privacy` | `app/privacy/page.tsx` (server) | static page | none | none | `metadata` | states no tracking cookies/login session (`:151`) |
| `/support` | `app/support/page.tsx` (server) | static page | none (content only) | none (login-gated ticket APIs documented in comments only) | `metadata` | help/contact page; backend ticket routes in comments are not called |
| `/buyer-policy` | `app/buyer-policy/page.tsx` (server) | static page | none | none | `metadata` | policy copy citing backend behavior |
| `/seller-policy` | `app/seller-policy/page.tsx` (server) | static page | none | none | `metadata` | policy copy citing backend behavior |
| `/auction-rules` | `app/auction-rules/page.tsx` (server) | static page | none | none | `metadata` | policy copy citing backend behavior |

Other routes/routes handlers: `GET /api/search` (`app/api/search/route.ts`); `app/robots.ts`, `app/sitemap.ts`, root `not-found`/`error`. No login, registration, cart, checkout, chat, notification, seller dashboard, or admin pages exist in `src/app`.

---

## 5. Business authority candidates and their evidence

Candidates only — none declared canonical.

| Candidate | Evidence (existence only) | Status |
|---|---|---|
| Backend public API as content/visibility/data-decision authority | Website performs only GET calls to anonymous public endpoints; client performs no filtering (comment `lib/api.ts:332-337`: "backend enforces viewer-aware visibility … no web-side filtering"); 404/400 collapse to `NotFoundError` (`lib/api.ts:211-220,231-240,318-327,402-411,424-435`); degraded-profile lists are skipped rather than computed locally (`profile/[id]/page.tsx:110-169`) | Authority candidate; server-mirror evidence |
| `lib/api.ts` as sole API-access authority | Only `fetch` in server code (`lib/api.ts:96`); all pages import getters from it; `API_BASE_URL` non-public env consumed only there (`:55-63`) | Candidate; structural evidence |
| `lib/site-url.ts` `resolveSiteUrl`/`PRODUCTION_ORIGIN` as canonical-origin authority | `layout.tsx:19` metadataBase; `robots.ts`, `sitemap.ts`, `site-url.ts:10-43`; comment cites Owner final decision apex `https://hishumi.com` | Candidate; comment + code evidence |
| `lib/indexing.ts` `isIndexingEnabled` as crawler-indexing gate | Exclusively reads `ROBOTS_INDEXING_ENABLED`; used by `robots.ts`, `sitemap.ts`; pages additionally set per-entity `robots` metadata (`for-sale/:id`, `profile/:id`, `search`, `not-found`) | Candidate; structural evidence |
| Root `layout.tsx` metadata + per-page `generateMetadata` as SEO/rendering metadata authority | Root defaults/template/OG (`layout.tsx:16-45`); each detail route builds per-entity title/description/canonical/OG/robots; `sitemap.ts` enumerates public URLs | Candidate; structural evidence |
| `SiteHeader` / `SiteFooter` / root layout as global chrome authority | `layout.tsx:60-63`; `components/site-header.tsx`, `site-footer.tsx` | Candidate; structural evidence |
| React Server Components + route `page.tsx` as rendering/data-delivery authority | All pages server components calling `lib/api.ts`; `cache: 'no-store'`; `force-dynamic`; `profile-reviews-actions.ts` server actions for retry reads | Candidate; structural evidence |
| Theme bootstrap script + `useThemePreference` as client theme authority | `layout.tsx:57-59` inline `beforeInteractive` script; `lib/use-theme.ts` localStorage + matchMedia + event subscription; `components/theme-selector.tsx` | Candidate; structural evidence |
| Home/search snapshot states as section-failure containment | `app/page.tsx:39-51` `SectionResult`; `searchPublic` per-domain `allSettled` (`lib/api.ts:149-203`); profile independent list states (`profile/[id]/page.tsx:110-169`) | Candidate; structural evidence |

---

## 6. Routing and rendering architecture

### 6.1 App Router structure — VERIFIED FACT

- Router: Next.js App Router (`src/app/`, Next.js 16.4.6, no `pages/` router directory).
- 15 `page.tsx` files; route groups `(…)` absent; parallel/intercepting routes absent; only dynamic segments are `for-sale/[id]`, `auction/[id]`, `post/[id]`, `profile/[id]`. No nested layouts beyond root `app/layout.tsx`. `layout.tsx` is the only layout file (no route-group layouts).
- Root metadata & viewport in `layout.tsx:16-51`; static `robots.ts` & dynamic `sitemap.ts` metadata routes.
- Loading boundary: only `app/search/loading.tsx` (server component showing "Memuat…").
- Error boundaries (`'use client'`): root `app/error.tsx` (Indonesian generic message + `reset` button) and detail route error files: `for-sale/[id]/error.tsx` ("Gagal memuat produk"), `auction/[id]/error.tsx` ("Gagal memuat lelang"), `post/[id]/error.tsx` ("Gagal memuat post"), `profile/[id]/error.tsx` ("Gagal memuat profil") — each renders reset button calling `reset`. All 5 error files are client components.
- Not-found: root `app/not-found.tsx` (noindex metadata + link `/`) and per-detail `for-sale/[id]`, `auction/[id]`, `post/[id]`, `profile/[id]` `not-found.tsx` (metadata noindex, entity-specific copy, link `/`). Pages call `notFound()` after `NotFoundError` from `lib/api.ts` (`for-sale/[id]/page.tsx:80-82`, `profile/[id]/page.tsx:99-101`, etc.); `generateMetadata` catches errors and returns `robots {index:false,follow:false}` fallback titles.
- Redirects: no `redirect()`/`next.config` redirects/rewrites found in source (`redirect`, `rewrites` absent from `next.config.mjs` — only `reactStrictMode` + experimental). `SiteHeader` links and `SiteHeaderMenu` handle navigation; not-found links back to `/`.
- Protected routes: none — no auth, no middleware, no route guards.
- Middleware/proxy: none in project source (`apps/web` excluding `node_modules` had no `middleware.ts`/`proxy.ts`).

### 6.2 Authentication and authorization — VERIFIED FACT

- No identity provider integration in website code: no `firebase` import, no `GoogleSignIn`, no auth SDK dependency (`package.json:15-21` only Next/React). No login, registration, logout, refresh, or session storage implementation. Comments and README describe the site as anonymous public read-only (`README.md:1-13`); privacy page text states no login session stored (`privacy/page.tsx:151`).
- No token/cookie/Authorization code in `src/`: grep for `Authorization|Bearer|token` only matched opaque pagination-cursor comments and copy; grep for `cookie` only privacy page markup/text; `localStorage` only theme key + install-banner dismissal key.
- Authorization/capability checks: none in website code; no role/capability logic.
- Alphabet of layers for clarity: identity proof (none), authentication/session (none), authorization (none). Any write/engagement actions are absent ("app-only affordances"; README; `app-handoff-notice.tsx` non-interactive).

### 6.3 Backend/API integration — VERIFIED FACT

- Server HTTP client: global `fetch` inside `lib/api.ts:96-101`; no axios/ky/got; no retry loop, no timeout/AbortSignal in server fetch, no custom headers except `Accept: application/json`; `API_BASE_URL` default `http://localhost:8080` (`:57`), trailing slashes stripped (`:62`).
- Envelope handling (`ApiEnvelope<T>` `:65-70`): parses JSON; on non-OK throws `ApiError(message from body.error.message ?? status text, status, code)` (`:113-119`); missing body, `success !== true`, or `data === undefined` → `ApiError('Unexpected API response')` (`:120-122`); network throw → `ApiError('Unable to reach the HiShumi API', 0)` (`:102-104`).
- Not-found collapsing: `getForSale`/`getAuction`/`getPublicProfile`/`getPost`/`getPostComments` treat HTTP 404/400 as `NotFoundError` (`:211-220,231-240,318-327,402-411,424-435`); list/search functions pass through `ApiError`.
- Caching/revalidation: fetch always `cache: 'no-store'` (`:99`); per-request dedupe with React `cache()` on detail/getter pairs (`:222-223,242,254,329,354,413,437`); no `revalidate`, no ISR config in source; search route handler returns `Cache-Control: no-store` (`api/search/route.ts:15`).
- Server actions: only four retry/read functions in `components/user/profile-reviews-actions.ts:1-24`; no mutation actions.
- Route handlers: only `GET /api/search` (`app/api/search/route.ts:6-16`) — validates query length 2–120, returns 400 JSON error message otherwise, else `searchPublic(query, 3)` JSON results.
- External third-party API calls from website: none in `src/` besides backend `API_BASE_URL` fetch and `/api/search` internal.
- Endpoint surface consumed by `lib/api.ts` (all anonymous GET, path-level evidence; backend route registration not re-verified in this mapping):
  - `/api/v1/for-sale` (+ `?page&limit&seller_id`), `/api/v1/for-sale/:id`
  - `/api/v1/auctions` (+ `?status&seller_id&limit&cursor`), `/api/v1/auctions/:id`, `/api/v1/auctions/:id/bids`
  - `/api/v1/feed` (+ `?cursor&limit`)
  - `/api/v1/posts/:id`, `/api/v1/posts/:id/comments`
  - `/api/v1/users/:id`, `/users/:id/posts`, `/users/:id/ratings`, `/users/:id/ratings/summary`, `/users/:id/ratings/given`, `/users/:id/ratings/given/summary`
  - `/api/v1/search/posts`, `/search/users`, `/search/for-sale`, `/search/auctions` (`?q&limit&offset|cursor`)
  - Error/status semantics per `lib/api.ts` comments: 404/400 collapse to not-found; 5xx genuine.

---

## 7. State and persistence architecture

- **Global state — VERIFIED FACT (absence):** no state library (no Redux/Zustand/Jotai/TanStack Query/SWR in `package.json`), no React Context providers in `src/`, no global store module.
- **Server state — VERIFIED FACT:** derived per request in Server Components from `lib/api.ts` direct fetches; request dedupe via React `cache()`. No client cache or hydration-level cache layer; `fetch` `cache: 'no-store'`.
- **Local/UI state — VERIFIED FACT:** component-local `useState`/`useEffect` in client components (e.g. `SearchLauncher` query/open/mobileOpen/results/settledQuery/loading/requestError — `search-launcher.tsx:54-100`; countdown ticker module `auction-countdown-ticker.ts`; profile tabs/cover/showcase, media gallery). `useSyncExternalStore` used for theme (`use-theme.ts:68-86`) and install-banner dismissal (`app-install-banner.tsx`).
- **Data fetching — VERIFIED FACT:** server: `Promise.all` + per-section failure isolation (`app/page.tsx:39-51`), `searchPublic` `Promise.allSettled` (`lib/api.ts:149-164`), profile independent promises (`profile/[id]/page.tsx:110-169`); client: only `SearchLauncher` fetch to `/api/search` with `AbortController`, 280ms debounce (`search-launcher.tsx:60-100`).
- **Mutations — VERIFIED FACT:** none; no POST/PUT/PATCH/DELETE fetch calls in `src/`; server actions only read/retry ratings; README declares read-only web and app-only actions.
- **Forms & validation — VERIFIED FACT:** no form library/schema library (only React/Next deps). Search field is a native `<form action="/search" method="get" role="search">` with GET input `name="q"` (`search-launcher.tsx:33-47`); query/type/offset/cursor/pagination params are parsed and normalized server-side in page components (`search/page.tsx:30-46`; `auction/page.tsx`/`post/page.tsx` cursor handling; `for-sale/page.tsx` page parsing); search route handler validates 2–120 chars (`api/search/route.ts:10-12`). No client-side schema validation library.
- **Persistence — VERIFIED FACT:** browser `localStorage` only: `hishumi_web_theme` (theme mode; pre-paint script + hooks — `lib/theme-config.ts:5,10-24`, `lib/use-theme.ts:13,75`) and app-install-banner dismissal key (`components/app-install-banner.tsx:18,55`, read via `useSyncExternalStore`). No cookies, no sessionStorage, no IndexedDB, no server session.
- **URL state — VERIFIED FACT:** search `q/type/offset/cursor` (`search/page.tsx:26-61`), for-sale `?page=` (`for-sale/page.tsx`), auction/post `?cursor=` (opaque backend token; code comments), canonical links via `Link href`. No client-side routing shell beyond Next `<Link>`; no history API manipulation found.

---

## 8. Error handling and observability architecture

- **Next.js error boundaries — VERIFIED FACT:** root `app/error.tsx` (`'use client'`, generic message + `reset` button); four per-detail `error.tsx` files with entity-specific copy (`for-sale/[id]/error.tsx`, `auction/[id]/error.tsx`, `post/[id]/error.tsx`, `profile/[id]/error.tsx`). Each is a client component receiving `{ error, reset }`.
- **Not-found handling — VERIFIED FACT:** root `app/not-found.tsx` + four detail `not-found.tsx`; all carry `robots` noindex metadata and home link; `notFound()` invoked from pages on `NotFoundError`.
- **API error handling — VERIFIED FACT:** `lib/api.ts` normalizes to `ApiError(status, code)` / `NotFoundError`; page-level failure isolation (home sections via `SectionResult`, auction bids independent seam `Promise<any>` style `.then(ok/err)`, post comments independent seam, profile lists independent seams); search `searchPublic` returns per-domain `{ok:false}` on reject. `generateMetadata` catches errors, returns fallback titles + noindex.
- **Server vs user-facing errors — VERIFIED FACT:** no custom logging framework, no Sentry/OpenTelemetry/analytics dependency (search of `package.json` + `src/` found no `console.` usage in `src/`; no error reporting endpoint). User-facing copy is Indonesian static text in boundary components and section notes from component modules. No telemetry/monitoring client or web-vitals hook found.
- **Observability/analytics — VERIFIED FACT:** none found in `src/` beyond Next metadata and sitemap/robots; no `gtag`, `firebase/analytics`, or third-party pixels.
- **SEO/robots/indexing — VERIFIED FACT:** runtime flag `isIndexingEnabled` from `ROBOTS_INDEXING_ENABLED` exactly `'true'` else fail-closed (`lib/indexing.ts:15-17`); `robots.ts:9-19` returns disallow `/` + no sitemap when disabled, else allow `/` + `sitemap: ${resolveSiteUrl()}/sitemap.xml`; `sitemap.ts:84-118` returns `[]` when disabled, enumerates 10 static paths + cursor-walked posts/for-sale/active auctions up to limits (`MAX_PAGES_PER_SOURCE=1000`, `MAX_URLS=45000`, indexable auction statuses scheduled/active), catches any source failure → `[]`; per-route metadata sets `robots: {index:false,follow:true}` on search, not-found, inactive for-sale, degraded profile; `generateMetadata` noindex on error.

---

## 9. Dependency map

Declared dependencies are intentionally minimal (`package.json:14-31`) — VERIFIED FACT.

| Package | Version | Declared and usage observed |
|---|---|---|
| next | ^16.4.6 (installed 16.4.6) | `package.json` dependency; App Router, `next`, `next/link`, `next/script`, `next/navigation` (`notFound`), `next` types in `layout.tsx`, pages |
| react / react-dom | ^19.2.0 | dependencies; hooks/JSX everywhere |
| typescript | ^5.9.3 | dev; `typecheck` script; `tsconfig.json` strict |
| tailwindcss, postcss, autoprefixer | ^3.4.17 / ^8.4.49 / ^10.4.20 | dev; configs present; utility classes in components |
| eslint, eslint-config-next | ^9.39.1 / ^16.4.6 | dev; flat `eslint.config.mjs` (core-web-vitals + typescript) |
| @types/node, @types/react, @types/react-dom | ^22.10.5 / ^19.2.0 | dev; TS types |

No `firebase`, no `axios`, no state library, no UI/icon library, no form/validation library, no analytics package, no test framework package (tests use Node built-in `node:test` + `node:assert/strict` with Node type stripping to import `.ts` source directly — test comments `test/api-contract.test.mjs:1-10`).

Internal import direction — OBSERVED CONNECTION: `app/**/page.tsx` → `components/<domain>/*`, `lib/api.ts`, `types/*`, `lib/format.ts`, `lib/site-url.ts`; `app/layout.tsx` → `components/{site-header,site-footer,app-install-banner}`, `lib/site-url`, `lib/theme-config`; `components/**` → `lib/*`, `types/*`, `components/*`; `lib/api.ts` → `types/*`; route handler `app/api/search/route.ts` → `lib/api.ts`; `sitemap.ts`/`robots.ts` → `lib/{api,format,indexing,site-url}`. Path alias `@/*` → `./src/*` (`tsconfig.json` paths). Composition is direct static imports; no DI/service locator; no context providers. Circular dependency inventory was not performed (no analyzer execution); no conclusion is made about presence or absence.

---

## 10. Test architecture

- **Framework — VERIFIED FACT:** Node.js built-in test runner (`node:test` + `node:assert/strict`), script `test: node --test --test-concurrency=1 "test/**/*.test.mjs"` (`package.json:13`); no Vitest/Jest/Playwright/Cypress declared. Tests import real TypeScript source via Node type stripping (e.g. `import {...} from '../src/lib/api.ts'` — `test/api-contract.test.mjs:14-22`) with stubbed `globalThis.fetch`; 16 test files directly import `../src/` modules; some tests read `src/**/*.tsx` as text (`test/canonical-origin.test.mjs:58`, `test/cta-handoff.test.mjs:22-25`).
- **Layout & count — VERIFIED FACT:** `apps/web/test/` has 47 `*.test.mjs` files. 19 named `*.integration.test.mjs` (e.g. `home.integration.test.mjs`, `auction-index.integration.test.mjs`, `post-index.integration.test.mjs`, `search.integration.test.mjs`, `seo-metadata.integration.test.mjs`, `sitemap-robots.integration.test.mjs`, `legal-pages.integration.test.mjs`, `support.integration.test.mjs`, `profile-status.integration.test.mjs`, `indexing-gates.integration.test.mjs`). Integration tests spawn the real production server via `next start` and stub backend over `node:http` (comment/code `test/home.integration.test.mjs:1-16`), requiring a prior `npm run build` (`:14`). Non-integration `.test.mjs` files cover API contract, formatting, auction countdown, policy copy, footer/identity, media, search state, stock helpers, etc.
- **Mocking strategy — VERIFIED FACT:** manual injected/stubbed `globalThis.fetch` (unit) and local `node:http` stub server + `next start` child process (integration); no mocking library, no `test/fixtures` directory (fixtures are inline objects in test files, e.g. `home.integration.test.mjs:33-50`).
- **Setup/utilities:** no `test/setup` file; helpers are inlined per file; tests rely on environment variable save/restore (e.g. `api-contract.test.mjs:24-38`).
- **Coverage configuration:** none found (no c8/nyc/coverage script/package). Assertion quality not evaluated; cross-checking with mobile/admin/legal policy comments (`legal-parity.test.mjs`, `indexing-gates.integration.test.mjs`) indicates tests exist for specific contracts, but depth is not claimed here.
- **CI execution:** root `.github/workflows/guardrail.yml` has no step referencing `apps/web`/website (grep across workflow found admin build + backend + mobile steps); website test/build CI execution is UNKNOWN/not present.
- **No tests executed** in this mapping session (read-only restriction).

---

## 11. Configuration, build, and deployment

- **Scripts (`package.json:7-13`):** `dev: next dev`, `build: next build`, `start: next start`, `lint: eslint .`, `typecheck: tsc --noEmit`, `test: node --test --test-concurrency=1 "test/**/*.test.mjs"`. Node engine `>=20.9.0` (`package.json:6`); npm lockfile `package-lock.json`; README says self-contained app, no root workspace.
- **Output mode — VERIFIED FACT (config level):** default Next.js server output (no `output: 'export'` / `'standalone'` in `next.config.mjs`); dynamic pages `force-dynamic`; `next start` serves production build; No Dockerfile/deployment config in `apps/web/` or root besides `docker-compose.yml` (root compose has no web service match — checked). Hosting assumptions not encoded in repo; README notes `cd apps/web`, default port `http://localhost:3000` for dev only. `site-url.ts:10-14` comment references canonical production origin `https://hishumi.com` and "no www, no Railway/localhost/preview host" as Owner decision; actual hosting provider is UNKNOWN/NOT VERIFIED.
- **Environment variables (names only; `.env.example` + code; no secret values printed):**
  - `API_BASE_URL` — server-only backend root (no `/api/v1` suffix; default `http://localhost:8080`, `lib/api.ts:57-63`); non-public so never inlined in client bundle (comment `lib/api.ts:55-56`).
  - `NEXT_PUBLIC_SITE_URL` — public canonical origin for non-production (`lib/site-url.ts:27-34`); ignored when `NODE_ENV === 'production'`, which always resolves `PRODUCTION_ORIGIN` (`https://hishumi.com`).
  - `ROBOTS_INDEXING_ENABLED` — server-only runtime indexing gate (`lib/indexing.ts:15-17`); must be exactly `'true'` to allow crawlers; evaluated per request (`force-dynamic` robots/sitemap).
- **Build-time vs runtime:** API URL and indexing flag read from `process.env` at request/build execution inside server modules; no `next.config` env injection or runtime config endpoint; indexing intentionally runtime-evaluated (comment `lib/indexing.ts:1-13`, `robots.ts:5-8`) so staging can share build artifact.
- **TypeScript:** `tsconfig.json` `strict: true`, `target ES2022`, `module esnext`, `moduleResolution: bundler`, `jsx: react-jsx`, `noEmit`, plugin `next`, path alias `@/*` → `./src/*`; `next-env.d.ts` generated/ignored.
- **Lint:** `eslint.config.mjs` flat config with `eslint-config-next/core-web-vitals` + `eslint-config-next/typescript`; ignores `.next`, `node_modules`, `next-env.d.ts`; disables `@next/next/no-img-element` (reason comment: media URLs rendered verbatim from backend; next/image optimization not used).
- **Styling/assets:** Tailwind 3 + PostCSS + Autoprefixer; `globals.css`; `public/` has only `app_logo.png`, `app_logo_text.png`, `cover_profile.png`; icons use `/app_logo.png` (`layout.tsx:22`); Inter font? — font link absent from layout (check §13 unknown? layout has no font link; class `font-sans` via Tailwind config; actual `next/font` usage not observed in `layout.tsx`). Media images rendered via `<img>` in `card-image.tsx`, `media-gallery.tsx` etc. (no `next/image` import found).
- **`next.config.mjs`:** `reactStrictMode: true`, `experimental.agentUpgrade: 'security'` (file lines 1-9). No images/remotePatterns config, no redirects/rewrites/headers.
- **`.gitignore` (`apps/web/.gitignore`):** ignores `/node_modules`, `/.next/`, `/out/`, `/build`, `.env`, `.env.*` except `.env.example`, `*.tsbuildinfo`, `next-env.d.ts`.
- **`AGENTS.md`:** auto-generated `next dev` agent-rules block (Next.js version-specific note), not application code.

---

## 12. Important cross-feature connections

All OBSERVED CONNECTION with source refs:

1. **Root chrome → every route:** `app/layout.tsx:53-67` composes `SiteHeader` (with `SearchLauncher`, `ThemeSelector`, `SiteHeaderMenu`), `AppInstallBanner`, `SiteFooter` around route `children`; all `page.tsx` inherit root metadata defaults and theme bootstrap script.
2. **Backend public data → server render → React Server Components:** `page.tsx` server components call `lib/api.ts` getters (`fetchPublic`, `cache: 'no-store'`) → pass typed data to domain components (`HomeView`, `ForSaleIndexView`, `AuctionDetailView`, `PostIndexView`, `PublicProfileView`, `SearchView`); metadata routes `sitemap.ts`/`robots.ts` share the same getters and `resolveSiteUrl`.
3. **Quick search → same-origin proxy → federated search:** `SearchLauncher` (client) fetches `/api/search?q=` (`search-launcher.tsx:77-82`) → `app/api/search/route.ts:6-16` validates query → `searchPublic` (`lib/api.ts:131-204`) calls four search endpoints in parallel `allSettled` → JSON rendered in quick results and links to full `/search?q=...` page which repeats `searchPublic` server-side with pagination/type params (`app/search/page.tsx:48-61`).
4. **Detail entity → independent seams:** For Sale/Auction/Post/Profile detail pages fetch primary entity via cached getter, call `notFound()` on `NotFoundError`, then render secondary sections with independent promises (`auction/[id]/page.tsx` bids; `post/[id]/page.tsx` comments; `profile/[id]/page.tsx` posts/for-sale/auctions/reviews + rating summary/given).
5. **Canonical origin → metadata + robots + sitemap + social images:** `resolveSiteUrl()` / `fallbackSocialImage()` (`lib/site-url.ts`) feed `layout.tsx` `metadataBase`, every page `generateMetadata` OG/Twitter/canonical, `robots.ts` sitemap URL, `sitemap.ts` absolute URLs.
6. **Indexing gate → robots + sitemap + per-entity metadata:** `isIndexingEnabled()` (`lib/indexing.ts`) gates robots/sitemap; detail routes add `robots: { index:false }` for non-active/degraded/not-found/search.
7. **Theme bootstrap + hook + selector:** inline `beforeInteractive` `THEME_BOOTSTRAP_SCRIPT` (`lib/theme-config.ts`) sets DOM before hydration; `useThemePreference` (client) syncs `localStorage['hishumi_web_theme']`, matchMedia, storage events, custom event; `ThemeSelector` renders controls.
8. **App-only affordances → handoff notice/banner:** `AppHandoffNotice` shared non-interactive notice for For Sale/Auction detail; `AppInstallBanner` in root layout; actions absent (no mutation forms; test `cta-handoff.test.mjs` checks deleted action components per code comments).
9. **Legal/policy copy ↔ mobile ARB parity:** `terms/page.tsx` and `privacy/page.tsx` comments cite canonical in-app copy version 2026-12-16 and `test/legal-parity.test.mjs` parity assertion; policy pages cite backend behavior paths in comments.

---

## 13. Areas not yet understood

Explicit gaps — not filled by assumptions:

1. Actual production build output classification per route (static vs dynamic) for non-`force-dynamic` pages (`terms`, `privacy`, `support`, `buyer-policy`, `seller-policy`, `auction-rules`, `search`); no `next build` executed, `.next` artifact not trusted as current → UNKNOWN/NOT VERIFIED.
2. Whether every endpoint string in `lib/api.ts` currently exists in the backend router (frontend path literals documented; backend route inventory not cross-checked per endpoint in this session) → UNKNOWN/NOT VERIFIED.
3. Behavior of Next.js 16 specifics (`experimental.agentUpgrade: 'security'`, route param Promise types) beyond static source reading; no runtime execution/build performed.
4. Complete per-component prop/state inventory (53 component files listed; deep inspection limited to layout, header, search launcher, boundary samples, profile page, detail page patterns).
5. Whether `search` page without explicit `dynamic` export is cached or dynamically rendered per request (depends on reading `searchParams`; not build-verified).
6. Runtime behavior with live backend, browser hydration, and theme/media playback (not executed).
7. Test assertion depth and pass status (47 files counted; 19 integration tests require prior `next build` + `next start`; no tests run, no coverage config).
8. Deployment/hosting platform, environment values, runtime reverse-proxy/caching in front of Next app (no deployment config in repo; only `.env.example`). No secret values inspected.
9. Font pipeline: Tailwind config / `globals.css` font setup not fully inspected (no `next/font` import in `layout.tsx` observed; Inter/other font source not verified).
10. `src/lib/format.ts`, `for-sale-stock.ts`, media-viewer-nav, and full component internals not read line-by-line (names/responsibilities inferred only from imports/tests; specifics not claimed).
11. Root `docker-compose.yml` contains no web/website service match (grep) — hosting/run instructions for website beyond README not present/verified.

---

## 14. Evidence references

- Entry/bootstrap/layout: `src/app/layout.tsx:1-67`; `src/app/page.tsx:1-58`; `next.config.mjs:1-9`; `tsconfig.json:1-34`; `eslint.config.mjs:1-21`; `package.json:1-32`; `.env.example` (names only); `.gitignore`; `README.md:1-110`; `AGENTS.md:1-12`.
- Routing/pages/boundaries/metadata: `src/app/` tree (15 `page.tsx`, 5 `error.tsx`, 5 `not-found.tsx`, 1 `loading.tsx`); `app/for-sale/page.tsx`, `app/for-sale/[id]/page.tsx:1-87`; `app/auction/page.tsx`, `app/auction/[id]/page.tsx`; `app/post/page.tsx`, `app/post/[id]/page.tsx`; `app/profile/[id]/page.tsx:1-183`; `app/search/page.tsx:1-62`; `app/search/loading.tsx`; `app/robots.ts:1-19`; `app/sitemap.ts:1-118`; `app/not-found.tsx`; `app/error.tsx`; detail `error.tsx`/`not-found.tsx` files; legal/policy pages (`terms`, `privacy:151`, `support`, `buyer-policy`, `seller-policy`, `auction-rules`).
- API/server actions/route handlers: `src/lib/api.ts:1-437`; `src/app/api/search/route.ts:1-16`; `src/components/user/profile-reviews-actions.ts:1-24`; server `use client`/`use server`/`generateMetadata`/`dynamic` grep results; `src/lib/indexing.ts:1-17`; `src/lib/site-url.ts:1-60+`; `src/lib/theme-config.ts:1-24`; `src/lib/use-theme.ts:1-90`.
- Client interactions/state/persistence: `src/components/search/search-launcher.tsx:1-110`; `src/components/site-header.tsx:1-40`; `src/components/app-install-banner.tsx:18-55`; `src/components/app-handoff-notice.tsx`; client files list ✓.
- Types/tests/build/CI: `src/types/` 8 files (`auction.ts feed.ts for-sale.ts post.ts public-card.ts rating.ts resource-projection.ts user.ts`); `test/` 47 `.test.mjs` (19 `*.integration.test.mjs`), `test/api-contract.test.mjs:1-40`, `test/home.integration.test.mjs:1-50`, `test/canonical-origin.test.mjs:58`; `.github/workflows/guardrail.yml` (no `apps/web` match); root `docker-compose.yml` (no `web` match).
- Counts/commands run (read-only): `src/` 99 files (98 `.ts`/`.tsx` + CSS); components 53 files (auction 9, for-sale 5, home 1, post 6, search 4, shared 2, user 15 + 11 root files); `page.tsx` 15, `error.tsx` 5, `not-found.tsx` 5, `loading.tsx` 1; test files 47; workflow grep; installed Next version read from `node_modules/next/package.json` → 16.4.6. No `npm` scripts/build/test/lint/formatter executed.

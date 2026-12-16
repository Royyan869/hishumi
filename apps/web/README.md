# HiShumi Web

Public, read-only, responsive web companion to the HiShumi mobile app
(Next.js App Router + TypeScript + Tailwind CSS). Supports light, dark, and
system themes; the web preference is stored locally in the browser.

- Reads only the anonymous public API surface (`GET /api/v1/...`).
- No login/registration; no business or engagement mutations.
- App-only actions (e.g. Buy, Chat, Like, Follow) remain visible but are
  DISABLED on the web — no dialog, no deep link, no mutation.
- A single shared app-install banner (root layout) promotes the app on every
  page. Its promo button is intentionally disabled and it carries no App
  Store / Google Play links: official store URLs are not yet available, and
  the web never fabricates them. This inert state is deliberate during
  development.

## Requirements

- Node.js 20+ (repo convention; the app declares `engines.node >= 20.9.0`).
- npm (self-contained app; no root workspace).

## Setup

```bash
cd apps/web
cp .env.example .env.local   # then set API_BASE_URL to your backend
npm install
npm run dev                  # http://localhost:3000
```

## Environment

| Variable | Scope | Purpose |
| --- | --- | --- |
| `API_BASE_URL` | server-only | Backend host root (no `/api/v1` suffix). Used by Server Components. |
| `NEXT_PUBLIC_SITE_URL` | public | Canonical site origin for absolute canonical/Open Graph URLs. |

No secrets belong here.

## Scripts

```bash
npm run dev        # dev server
npm run build      # production build
npm start          # serve the production build
npm run lint       # eslint
npm run typecheck  # tsc --noEmit
```

## Scope

Implemented public, read-only routes:

- `/` — Home / discovery. Renders the canonical public For Sale and Auction
  lists (each section fails independently; a failure never becomes an empty
  list or changes the page status) with links to the detail routes.
- `/post` — public Post index. Renders the canonical feed
  (`GET /api/v1/feed`, 20 items per page) as a vertical list with a minimal
  sidebar (existing public navigation + read-only note). Pagination follows
  the wire cursor opaquely (`?cursor=`); the next control renders only when
  `has_more` and `next_cursor` jointly prove a next window, and every window
  shares the canonical `/post` URL.
- `/auction` — public Auction index. Renders canonical discovery
  (`GET /api/v1/auctions`, 20 items per page, no status/seller filter) with
  the same auction card the homepage uses. Pagination follows the wire cursor
  opaquely (`?cursor=`); the next control renders only when `has_more` and
  `next_cursor` jointly prove a next window, and every window shares the
  canonical `/auction` URL.
- `/search` — public, read-only federated Search for Posts, public profiles,
  For Sale, and scheduled/active auctions. A compact search capsule is always
  available in the site header; it shows quick results in a desktop popover
  or a mobile full-screen panel, then opens shareable full results at
  `/search?q=...`. Search history is not used because its API requires login.
- `/for-sale/[id]` — public For Sale detail.
- `/auction/[id]` — auction detail. Bidding, Buy Now, and chat are app-only
  affordances; the public bid history links each bidder username to their
  public profile.
- `/post/[id]` — public content detail (canonical share URL). Renders the
  caption, media, and public author identity; Like and Comment are app-only
  affordances. Anonymous visibility follows the backend contract (not-found,
  private, followers-only, deleted, or hidden all render 404).
- `/profile/[id]` — public profile (canonical URL). Follow and message are
  app-only affordances. The identity follows the canonical lifecycle (a
  suspended/removed account renders a redacted tombstone, never the username or
  media), and store name is the primary label with the `@handle` secondary.

All are server-rendered on demand (`cache: 'no-store'` — price/status are never
served from an uncontrolled cache), with responsive layout, loading/not-found/
error states, per-entity metadata, and disabled app-only affordances backed by
the shared app-install banner. The auction outcome is derived from the backend
`status` + `settlement_method` (a settled Buy Now has no winner id), and a
bid-history failure renders inline without ever hiding the auction. No
mutations are issued from the web.

# Admin Architecture Map — React + Vite (`apps/admin/`)

**Status:** MAPPED (Phase 1, Admin). Factual inventory only — no assessment, no severity, no recommendations.
**Date / baseline:** 2026-12-16. Method: read-only inspection (no code, dependency, config, or test changes).
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`; governed by `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.
**Backend reference:** `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md` used only for contract orientation (endpoint prefixes, auth model), never as proof of admin behavior.

Evidence vocabulary: **VERIFIED FACT** (source/config cited), **OBSERVED BEHAVIOR** (runtime flow visible in code/tests, not executed), **UNKNOWN / NOT VERIFIED** (insufficient evidence). **AUTHORITY CANDIDATE** = component claiming/appearing to own a responsibility; none declared canonical.

---

## 1. Executive overview

- Internal admin SPA: `hishumi-admin-web` (`package.json:2`), React 19.2 (`react: ^19.2.0`, `react-dom: ^19.2.0`), TypeScript ~5.9.3, Vite ^7.2.4, npm (`package-lock.json` present), Tailwind CSS ^3.4.17, React Router DOM ^7.1.3, Zustand ^5.0.3, Firebase JS SDK ^11.1.0 (`package.json:8-37`). README describes it as "React 19 + Vite SPA for internal platform operations" (`README.md:3`).
- Size: `src/` contains 214 files (115 `.tsx`, 98 `.ts`, plus CSS); 34 non-test pages in `src/pages/`; 21 non-test hooks in `src/hooks/`; 75 colocated `*.test.ts(x)` files; 19 non-test files under `src/lib/api/` (17 domain modules + `client.ts` + `index.ts`).
- **VERIFIED FACT:** Entry `index.html:30-31` mounts `/src/main.tsx`; `main.tsx:10-16` renders `<StrictMode><BrowserRouter><App/></BrowserRouter></StrictMode>` and applies stored theme before render (`main.tsx:8`, inline pre-paint script `index.html:15-26`). App is one flat `<Routes>` table in `src/App.tsx:39-303`: public `/login` (`:43`) plus a single layout route (`<MainLayout/>`, `:46`) wrapping every other page; each page is wrapped in `<RequireCapability cap="…">` except `/profile` and `/inbox` (`:47-51`).
- **VERIFIED FACT:** Global state is one Zustand store: `src/store/authStore.ts:37-50` (`user`, `isLoading`, `error`, `sessionToken`). No other store slice exists in `src/store/`; all other state is component-local `useState` in pages/hooks.
- **VERIFIED FACT:** HTTP layer is a single fetch wrapper `src/lib/api/client.ts` (`request` `:125-205`; `api` object `:210-232`): base `VITE_API_BASE_URL || 'http://localhost:8080'` (`:5`), `Authorization: Bearer <admin_token>` from `localStorage` (`:42-44,135-144`), Go error envelope unwrapping (`:63-106`), 401 → `handleAuthError()` (`:115-120,168-170`) clearing token + store and hard-redirecting to `/login`.
- **VERIFIED FACT:** Auth flow = Firebase sign-in (email/password or Google popup) → `getIdToken()` → `POST /api/v1/auth/firebase/exchange {firebase_id_token}` (`LoginPage.tsx:48-52,91-93,120-122`) → backend `access_token` stored in `localStorage['admin_token']` (`LoginPage.tsx:62`, `client.ts:49-51`) → `ensureSessionValidated()` fetches `GET /api/v1/users/me` then `GET /api/v1/admin/me` (`useAuth.ts:63-105`) → `isAdmin` check at login (`LoginPage.tsx:77-80`) and in `MainLayout` (`MainLayout.tsx:112-144`) + per-route capability gate via `RequireCapability` (`RequireCapability.tsx:11-41`) and sidebar item filtering (`Sidebar.tsx:143`).
- **OBSERVED BEHAVIOR (facts about code, not assessment):** No token-refresh call exists in `src/`; `LoginPage` reads the exchange's `refresh_token` only to assert presence (`LoginPage.tsx:58`) and never persists it. No wildcard/not-found route exists in `App.tsx`. No react-query/swr/axios/form library/zod library is declared; fetch, manual hook effects and controlled `useState` forms are used. No external observability SDK is declared — logging is `console.*` in 4 non-test files; `RouteErrorBoundary` wraps routed content (`MainLayout.tsx:170-172`).
- README contains factual divergences from code (see §13 unknowns/observations): it references `src/lib/api/disputes.ts` which does not exist in `src/lib/api/`, describes the Authorization Bearer as the Firebase ID token while the code attaches the stored backend access token, and lists `components/disputes/` although that directory contains zero files.

---

## 2. Verified repository structure

```text
apps/admin/
  index.html               Vite entry; theme pre-paint script; title "HiShumi Admin"
  package.json             scripts + deps (§11)
  package-lock.json        npm lockfile
  vite.config.ts           react plugin, '@' -> ./src alias, vitest jsdom + setupFiles
  tsconfig.json / tsconfig.app.json / tsconfig.node.json
  eslint.config.js         flat config: js recommended + tseslint + react-hooks + react-refresh
  tailwind.config.js, postcss.config.js
  .env.local.example       env var names (§11)   .env.local (present locally, untracked)
  .gitignore               node_modules, dist, *.local
  README.md                setup/auth/commands/folder docs
  public/                  static assets (logo files referenced by index/login)
  dist/                    build output (gitignored; present locally)
  src/
    main.tsx               StrictMode + BrowserRouter + App; applyTheme(getStoredTheme())
    App.tsx                single <Routes> authority (39-303)
    App.test.tsx           route-table render test (mocked firebase/api/MainLayout/guard)
    pageComposition.test.ts, typography.test.ts
    index.css
    store/
      authStore.ts         sole Zustand store (AdminUser, sessionToken, signOut)
    lib/
      api.ts               barrel forwarding ./api/index
      api/
        client.ts          fetch wrapper, ApiError/AuthError/NetworkError, token helpers,
                           logoutAdmin, adminInboxDeepLink export surface
        index.ts           barrel over 17 domain modules + client
        alerts.ts auctions.ts finance.ts financeSummary.ts governance.ts
        notifications.ts orders.ts outbox.ts paymentMethods.ts platform.ts
        promotionMonitoring.ts promotionReviews.ts reconciliation.ts
        resolutionCases.ts sellers.ts support.ts users.ts
      firebase.ts          initializeApp + getAuth + googleProvider (VITE_FIREBASE_*)
      permissions.ts       hasCapability / hasAnyCapability / formatCapability
      theme.ts             admin_theme localStorage, system detection, useTheme
      utils.ts             cn (clsx+twMerge), formatRupiah, formatIdr (BigInt exact), formatDate...
      adminInboxEvents.ts  in-app mutation event emitter for inbox refresh
    hooks/                 21 non-test hooks (§7)
    components/
      auth/                RequireCapability.tsx
      common/              AdminEmptyState, AdminErrorState, AdminLoadingState,
                           AdminInboxWorkStatus, AdminPagination, PageHeader, index.ts
      disputes/            (directory exists, 0 files)
      finance/             FinanceSummaryPanel, WithdrawalDetailModal
      layout/              MainLayout, Sidebar, Topbar, RouteErrorBoundary, popoverPlacement.ts
      moderation/          AppealDetailModal
      orders/              OrderDetailModal, TimelinePanel, index.ts
      promotion/           PromotionBadges, PromotionContractDetailModal, PromotionStopDialog
      ui/                  Avatar, Badge, Button, Card, Checkbox, Field, Input, Modal,
                           Select, Table, Textarea, formStyles.ts
      users/               PromoteAdminPanel, UserDetailModal
    pages/                 34 non-test route pages + 27 page test files (§4, §10)
    types/                 20 files (18 type modules + 2 tests)
    test/setup.ts          vitest setup (jest-dom, cleanup, matchMedia/scrollTo stubs)
```

No `src/features/`, `src/services/`, `src/contexts/` directories exist; composition is `pages` + `hooks` + `lib/api` + `components` + single `store` + `types`.

---

## 3. Entry points and runtime lifecycle

### 3.1 Startup sequence — VERIFIED FACT

1. `index.html:15-26` inline script reads `localStorage['admin_theme']` (or system preference) and toggles `document.documentElement` `dark` class / `colorScheme` before paint, with try/catch fallback to light; `<div id="root">` + module script `/src/main.tsx` (`:30-31`).
2. `src/main.tsx:8` `applyTheme(getStoredTheme())` (`lib/theme.ts:22-27`).
3. `main.tsx:10-16` `createRoot(#root).render(<StrictMode><BrowserRouter><App/></BrowserRouter></StrictMode>)`.
4. `App.tsx:39-303` renders the route table; `MainLayout` is the shell for all protected routes; `useAuth()` mounts `ensureSessionValidated()` on mount (`useAuth.ts:158-164`).
5. Firebase module is initialized at import time when `lib/firebase.ts` is loaded (imported by `LoginPage.tsx:4`, `client.ts:1`): `initializeApp(firebaseConfig)` with `import.meta.env.VITE_FIREBASE_*` (`firebase.ts:4-16`), `getAuth(app)`, `GoogleAuthProvider` with `prompt: 'select_account'` (`:16-17`).

### 3.2 Provider/context initialization — VERIFIED FACT

No React Context providers are declared in `src/` (no `createContext` usage found in the mapped structure). Global shared state is the Zustand `useAuthStore` hook; routing context is `BrowserRouter`; theme is a hook (`lib/theme.ts:36+` `useTheme`) over localStorage/DOM.

### 3.3 Router initialization — VERIFIED FACT

`BrowserRouter` wraps `<App/>` (`main.tsx:12-14`); route definitions are literal `<Routes>/<Route>` entries in `App.tsx` (no data router / lazy route loading / route config objects; no `createBrowserRouter` calls found). `MainLayout` renders `<Outlet/>` inside `RouteErrorBoundary key={location.pathname}` (`MainLayout.tsx:170-172`).

### 3.4 HTTP client & error handling initialization — VERIFIED FACT

No singleton init step: `api` function set (`client.ts:210-232`) is imported directly by hooks and pages; base URL read once at module load (`client.ts:5`). Errors: `fetch` TypeError → `NetworkError`; non-OK → `handleAuthError()` on 401, `ApiError` with `FORBIDDEN` on 403 (message from `extractErrorMessage`), `NOT_FOUND` on 404, otherwise `ApiError(status, data, extractErrorMessage, data.code)` (`client.ts:158-202`); Go envelope `{success:false,error:{code,message,details,field_errors}}` is unwrapped at `client.ts:63-106`. Render-time errors: `RouteErrorBoundary` class boundary (`RouteErrorBoundary.tsx:22-56`, `console.error` in `componentDidCatch`).

### 3.5 Environment configuration — VERIFIED FACT

Vite compile-time env via `import.meta.env`: `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID`, `VITE_FIREBASE_STORAGE_BUCKET`, `VITE_FIREBASE_MESSAGING_SENDER_ID`, `VITE_FIREBASE_APP_ID` (`firebase.ts:4-11`), `VITE_API_BASE_URL` default `http://localhost:8080` (`client.ts:5`). `.env.local.example` lists the same 7 keys; `.env.local` present locally (names verified; values not printed). No runtime config fetch/endpoint exists in `src/`; all config is baked at build time.

---

## 4. Domain and feature inventory

### 4.1 Route/page → feature inventory — VERIFIED FACT

All 34 pages are in `src/pages/` and each is mounted exactly once in `App.tsx`. Capability cap is the `RequireCapability` prop at the route entry in `App.tsx`.

| Feature | Route | Page file | Gate cap (`App.tsx`) | Primary API module(s) / hooks |
|---|---|---|---|---|
| Login | `/login` (`:43`) | `LoginPage.tsx` | none (public) | `client.ts` exchange call inline; `lib/firebase.ts` |
| Dashboard | `/` (`:52-59`) | `DashboardPage.tsx` | `governance.dashboard.view` | `platform.ts` (`/admin/me` etc.), `financeSummary`, hooks |
| Work Inbox | `/inbox` (`:51`) | `AdminInboxPage.tsx` | none (admin-scoped by backend; detail routes keep own caps) | `notifications.ts` via `useAdminInbox`, `useAdminInboxBadge` |
| Profile | `/profile` (`:47`) | `ProfilePage.tsx` | none (auth shell) | auth store |
| Orders | `/orders` (`:60-67`) | `OrdersPage.tsx` | `order.read` | `orders.ts` via `useOrders`; `OrderDetailModal`, `TimelinePanel` |
| Resolution Cases | `/resolution-cases`, `/resolution-cases/:id` (`:68-83`) | `ResolutionCasesPage.tsx`, `ResolutionCaseWorkspacePage.tsx` | `finance.resolution.manage` | `resolutionCases.ts` |
| Finance — Withdrawals | `/finance/withdrawals` (`:84-91`) | `WithdrawalsPage.tsx` | `finance.withdraw.read` | `finance.ts` via `useWithdrawals`; `WithdrawalDetailModal`, `FinanceSummaryPanel` |
| Finance — Verifier | `/finance/verifier` (`:228-235`) | `FinanceVerifierPage.tsx` | `finance.withdraw.read` | `useFinanceVerifier` |
| Finance — Ledger | `/finance/ledger` (`:236-243`) | `FinanceLedgerPage.tsx` | `finance.withdraw.read` | `finance.ts` |
| Finance — Reconciliation | `/finance/reconciliation` (`:244-251`) | `FinanceReconciliationPage.tsx` | `finance.withdraw.read` | `reconciliation.ts` |
| Payout Whitelist Audit | `/payouts/whitelist-audit` (`:260-267`) | `PayoutWhitelistAuditPage.tsx` | `finance.withdraw.read` | `finance.ts` |
| Moderation Cases | `/moderation/cases`, `/moderation/cases/:id` (`:92-107`) | `GovernanceCasesPage.tsx`, `GovernanceCaseDetailPage.tsx` | `moderation.case.read` | `governance.ts` via `useGovernance` |
| Appeals | `/moderation/appeals` (`:108-115`) | `AppealsPage.tsx` | `moderation.appeal.read` | `useAppeals`, `AppealDetailModal` |
| Warnings | `/moderation/warnings` (`:116-123`) | `WarningsPage.tsx` | `moderation.case.read` | `useWarnings` |
| Users | `/users` (`:124-131`) | `UsersPage.tsx` | `governance.user.read` | `users.ts` via `useUsers`; `UserDetailModal`, `PromoteAdminPanel` |
| Admins | `/users/admins`, `/users/admins/:id` (`:132-147`) | `AdminsPage.tsx`, `AdminDetailPage.tsx` | `governance.user.read` | `platform.ts` capabilities |
| Audit Logs | `/audit-logs` (`:148-155`) | `AuditLogsPage.tsx` | `governance.audit.read` | `platform.ts` via `useAuditLogs` |
| Support Overview | `/support/overview` (`:156-163`) | `SupportOverviewPage.tsx` | `support.admin.read` | `support.ts` via `useSupportOverview` |
| Support Tickets | `/support/tickets`, `/support/tickets/:id` (`:164-179`) | `SupportTicketsPage.tsx`, `SupportTicketDetailPage.tsx` | `support.ticket.read` | `support.ts` via `useSupport` |
| Support Templates | `/support/templates` (`:180-187`) | `SupportTemplatesPage.tsx` | `support.ticket.read` | `support.ts` |
| SLA Analytics | `/analytics/sla` (`:188-195`) | `SLADashboardPage.tsx` | `governance.dashboard.view` | `platform.ts` (`/admin/sla/metrics`) via `useSLA` |
| User Verifications | `/users/verifications` (`:196-203`) | `UserVerificationsPage.tsx` | `seller.verification.review` | `sellers.ts` via `useUserVerifications` |
| Alerts | `/alerts` (`:204-211`) | `AlertsPage.tsx` | `governance.alert.read` | `alerts.ts` via `useAlerts` |
| Failed Deliveries | `/notifications/failed-deliveries` (`:212-219`) | `FailedDeliveriesPage.tsx` | `governance.dashboard.view` | `platform.ts` via `useFailedDeliveries` |
| Outbox Dead Letters | `/operations/outbox-dead-letters` (`:220-227`) | `OutboxDeadLettersPage.tsx` | `governance.outbox.replay` | `outbox.ts` via `useOutboxDeadLetters` |
| Auction Emergency Cancel | `/governance/auction-cancel` (`:252-259`) | `AuctionEmergencyCancelPage.tsx` | `governance.auction.cancel` | `auctions.ts` (`POST /admin/auctions/:id/cancel`) |
| Platform Config | `/platform/config` (`:268-275`) | `PlatformConfigPage.tsx` | `config.view` | `platform.ts` (`/admin/config`), `platform.ts` seller-subscription-config |
| Payment Methods | `/platform/payment-methods` (`:276-283`) | `PaymentMethodsPage.tsx` | `finance.payment_method.view` | `paymentMethods.ts` |
| Promotion Reviews | `/promotions/reviews` (`:284-291`) | `PromotionReviewsPage.tsx` | `promotion.contract.review` | `promotionReviews.ts` |
| Promotion Monitoring | `/promotions/monitoring` (`:292-299`) | `PromotionMonitoringPage.tsx` | `finance.withdraw.read` | `promotionMonitoring.ts` (`getPromotionContracts`, `stopPromotionContract`) called directly in page with local `useState`/`useEffect` |

Additional exported API surface present in modules without a dedicated page file: `users.ts` (role/ban/suspend/activate/blocks), `platform.ts` (capabilities management), `support.ts` (greeting templates/quick replies), `notifications.ts` (read/read-all/delete), `governance.ts` (enforcement), `finance.ts` (mark-processed), `sellers.ts` (subscription recover), promotion monitoring stop. These are invoked from pages/modals/hooks (e.g. `UsersPage`, `AdminsPage`, `SupportTemplatesPage`, `Topbar`, `PromotionMonitoringPage`); per-endpoint call-site enumeration was not performed exhaustively (see §13).

Sidebar navigation mirrors these routes with an optional `requiredCapability` (`Sidebar.tsx:52-82`); items the admin lacks are disabled with a tooltip rather than hidden (`Sidebar.tsx:143-161`). The sidebar has 27 entries; all correspond to routes in `App.tsx` (plus `/inbox`, `/profile` reachable from Topbar/menu).

### 4.2 Feature → backend domain correspondence — VERIFIED FACT (path-level)

All admin API calls target `/api/v1/admin/...` plus `/api/v1/notifications/...` (inbox read/delete) and `/api/v1/users/me` + `/api/v1/auth/firebase/exchange` (session). Endpoint groups observed: alerts-v1, auctions, finance (ledger, summary), governance (cases, decisions, enforcement), notifications, orders, outbox, payment-methods, platform (config, capabilities, audit-logs, sla, failed-deliveries, seller-subscription-config), promotions (contracts/reviews/monitoring), reconciliation, resolution-cases, sellers/user-verifications/subscription-recover, support, users, payouts/withdrawals, admin/me. Backend-side route presence was not re-verified per endpoint in this mapping; only frontend call sites are asserted. **UNKNOWN / NOT VERIFIED:** whether every frontend endpoint path is still registered in the current backend router.

---

## 5. Business authority candidates and their evidence

Candidates only — none declared canonical.

| Candidate | Evidence (existence only) | Status |
|---|---|---|
| Go backend as admin authorization decision owner | README states access control is backend-enforced (`README.md` Auth Model); `403` messages surfaced verbatim (`client.ts:172-185`); capabilities read from `GET /api/v1/admin/me` (`useAuth.ts:71-86`); all mutating API calls hit backend routes | Authoritative candidate; frontend only mirrors via capability gate |
| `authStore` + `useAuth.ts` as frontend session-state/validation authority | `authStore.ts:17-29` doc identifies `sessionToken` as "the ONE lifecycle marker"; `ensureSessionValidated()` (`useAuth.ts:117-149`) single-flight per credential; `validateSession()` (`:63-105`) performs `/users/me` then `/admin/me`, atomic publish, superseded guard, terminal failure `signOut()` | Candidate; comments claim canonical in-app ownership |
| `client.ts` `handleAuthError` as session-expiry invalidation trigger | `client.ts:115-120` clears `admin_token` + store, redirects `/login`; invoked only on HTTP 401 (`:168-170`) | Candidate; single code path for 401 |
| `App.tsx` + `RequireCapability` + `Sidebar` as route/UI visibility guard authority | Route entries wrap pages in `RequireCapability` (`App.tsx:52-299`); guard redirects unauthenticated to `/login` and renders Access Denied when capability missing (`RequireCapability.tsx:11-41`); `hasCapability` exact-string includes check (`permissions.ts:1-7`); Sidebar disables items without cap (`Sidebar.tsx:143`) | Candidate; presentation-layer gate |
| `client.ts` `api` object as sole API access authority | All 18 domain modules import `api` from `./client`; single `fetch` wrapper with `Authorization` attach, error normalization, 401 handling (`client.ts:125-232`); no other HTTP client library declared | Candidate; structural evidence |
| `api` modules + `hooks` as domain server-state authority | Each domain module holds fetch/mutate functions returning typed payloads; hooks wrap them with `useState`/`useEffect` loading/error/refetch (`useOrders.ts:15-79`, `useAdminInbox.ts:40+`) | Candidate; per-domain but no global cache layer |
| Firebase as identity-proof authority (bounded) | `signInWithEmailAndPassword`/`signInWithPopup` (`LoginPage.tsx:91,120`); ID token exchanged at backend `/auth/firebase/exchange` then discarded (not stored) | Candidate; exchange only |
| `RouteErrorBoundary` as render-crash containment boundary | `MainLayout.tsx:170-172` wraps `<Outlet/>` keyed by pathname; `RouteErrorBoundary.tsx:22-56` | Candidate; single boundary |

---

## 6. Navigation and API architecture

### 6.1 Routing — VERIFIED FACT

- Router: `react-router-dom ^7.1.3`, `BrowserRouter` in `main.tsx:12`, flat `<Routes>` table in `App.tsx:41-301`. No nested child route groups beyond the single `<Route element={<MainLayout/>}>` layout wrapper (`App.tsx:46`); no `lazy`, no loaders/actions, no route-level error elements.
- Public route: `/login` (`App.tsx:43`); `LoginPage` redirects already-admin users to `/` (`LoginPage.tsx:41-43`); after successful login `navigate('/', { replace: true })` (`:82`).
- Protected shell: `<MainLayout/>` (`MainLayout.tsx:20-177`) — calls `useAuth()`, shows loading spinner while `isLoading` (`:95-104`), `<Navigate to="/login" replace />` when not authenticated (`:107-109`), Access Denied screen + button to `/login` when authenticated but `!isAdmin` (`:112-144`). Renders `Sidebar`, `Topbar`, and `<Outlet/>` inside `RouteErrorBoundary` (`:146-175`).
- Per-route authorization: every page except `/profile` and `/inbox` is wrapped in `<RequireCapability cap="…">` (`App.tsx:52-299`). `RequireCapability` redirects unauthenticated → `/login` (`RequireCapability.tsx:14`), otherwise renders an Access Denied card listing required capability when `!hasCapability(capabilities, cap)` (`:16-38`), else children (`:40`).
- Redirects: post-login → `/`; unauthenticated protected route → `/login`; non-admin authenticated → Access Denied view (not a route redirect, `MainLayout.tsx:112-144`); profile menu → `/profile` (`Topbar.tsx:383`); inbox deep link → `navigate(deepLink ?? '/inbox')` (`Topbar.tsx:138-143`).
- Not-found behavior: no catch-all `*` route exists in `App.tsx` (verified by search). **UNKNOWN / NOT VERIFIED** what renders for unmatched paths at runtime (React Router default = no matched route); no verified 404 component in `src/`.
- Deep-link params: `hooks/useDeepLinkParam.ts` (used by `AdminInboxDeepLinks.test.tsx`); `adminInboxDeepLink` helper exported through `client.ts` barrel (used in `Topbar.tsx:6,138`).

### 6.2 Authentication and authorization — VERIFIED FACT

Flow (all client code; backend behavior cited from README/other map is not re-proven here):

1. **Login (identity):** `LoginPage.handleSubmit` → `signInWithEmailAndPassword(auth, email, password)` (`LoginPage.tsx:85-93`); `handleGoogleSignIn` → `signInWithPopup(auth, googleProvider)` (`:115-122`). Both call `credential.user.getIdToken()` (`:92,121`).
2. **Session exchange:** `exchangeFirebaseToken(idToken)` → `api.post('/api/v1/auth/firebase/exchange', { firebase_id_token: idToken })` (`:48-52`). Response typed `{ user_id, access_token, refresh_token, expires_at, refresh_expires_at, requires_profile_completion, created }` (`:12-25`). If `requires_profile_completion` → error `PROFILE_COMPLETION_REQUIRED` surfaced as denial message (`:55-57,99-100`); missing access/refresh → `INVALID_SESSION` (`:58-60`). On error path token is cleared via `setAuthToken("")` (`:95,124`).
3. **Token storage:** `setAuthToken(exchange.access_token)` writes `localStorage['admin_token']` (`LoginPage.tsx:62`; `client.ts:49-51`). `refresh_token` is only checked for presence and not stored (`LoginPage.tsx:58`). Logout clears via `clearAuthToken()` (`client.ts:56-58`).
4. **Session validation:** `ensureSessionValidated()` (`useAuth.ts:117-149`) — keyed by current token; skips if `store.sessionToken === token && store.user` (`:131-134`); dedupes in-flight validation for same token (`:138-140`); `validateSession(token)` fetches `GET /api/v1/users/me` (`:67`) then `GET /api/v1/admin/me` (`:71`), maps `AdminUser {id,email,username,avatarUrl,isAdmin:me.is_admin,capabilities:me.capabilities}` (`:79-86`), atomically writes `{user, sessionToken}` (`:91`); if token changed mid-flight returns `superseded` (`:74-77,94-96`); on failure calls `signOut()` and rethrows (`:97-101`).
5. **Login authorization gate:** after validation, non-admin (`!session.user.isAdmin`) is signed out and shown `NOT_ADMIN` (`LoginPage.tsx:77-80,101-102`); 403 from exchange also maps to admin-denied message (`:97-98`).
6. **Request auth attachment:** `request()` reads `admin_token` each call and sets `Authorization: Bearer <token>` on all requests including the public exchange (`client.ts:135-144`) — header is attached whenever a token exists; no `skipAuth` option exists on `api`. (Note: during login no token is present unless stale; not verified whether stale token subtraction matters to backend.)
7. **Token refresh:** no code path in `src/` calls `/api/v1/auth/refresh`, reads `refresh_token` after login, or retries a request after 401. On 401 the only behavior is `handleAuthError()` → clear token/store → `window.location.href = '/login'` → throw `AuthError` (`client.ts:115-120,168-170`).
8. **Session expiration / logout:** `logoutAdmin()` (`client.ts:234-241`) calls Firebase `signOut(auth)` (errors swallowed), clears `admin_token`, calls store `signOut()` (clears `user`, `sessionToken`, `error` — `authStore.ts:50`). Invoked from Topbar (`Topbar.tsx:65-67,395`). No `/api/v1/auth/logout` or `/logout-all` call exists in `src/`; no active-sessions UI.
9. **Admin authorization (capability checks):** capabilities come solely from `GET /api/v1/admin/me` (`useAuth.ts:71-86`) and are checked locally by exact string membership (`permissions.ts:1-20`), used in `RequireCapability` (route gate), `Sidebar` (menu item enable/disable, `Sidebar.tsx:143`), and page-level action gates where present (not exhaustively inventoried). `isAdmin` is separate from capabilities: `MainLayout` requires `isAdmin` (`:112`), routes require individual caps.
10. **Auth vs authz distinction in code:** authentication = Firebase identity + backend exchange issuing a HiShumi access token stored locally + validated session in `authStore`; authorization = backend capabilities from `/admin/me` mirrored to route/UI gates, with backend 403 errors surfaced (`client.ts:172-185`).

### 6.3 API architecture — VERIFIED FACT

- Client: single `fetch`-based `api` object (`client.ts:210-232`) with `get/post/put/patch/delete`, JSON `Content-Type` header (`:137-140`), JSON body stringified (`:213-231`), JSON-only response parsing, `null` for non-JSON/204 (`:151-157`).
- Base URL: `import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080'` (`client.ts:5`); endpoint strings passed by modules all begin `/api/v1/...`. No path rewriting/rewrite proxy in `vite.config.ts`.
- Interceptors: none (no request/response pipeline abstraction); common behavior performed inside `request()`: auth attach, error classification, 401 invalidation, envelope message extraction.
- Error normalization: `ApiError(status, data, message, code?)`, `AuthError` (401 specialized), `NetworkError` (TypeError / fetch failure) (`client.ts:10-37,158-202`). `extractErrorMessage` handles string data, `message`, `error` string, nested Go envelope `error.message`, `detail`, and a small code→message map (`CASE_NOT_APPEALABLE`, `DUPLICATE_APPEAL`, `INVALID_STATE`, `CASE_NOT_FOUND`, `APPEAL_NOT_FOUND`, `WARNING_NOT_FOUND`, `WARNING_ALREADY_ACTIVE`, `UNAUTHORIZED`, `FORBIDDEN`) (`:63-106`). HTTP 404 always normalized to "The requested resource was not found." (`:188-194`); 403 surfaces backend message with code `FORBIDDEN` (`:173-185`).
- Retry/timeout: no request timeout (`AbortController`/signal not used in client), no retry policy, no request cancellation; `fetch` options pass through caller's `RequestInit` only. No upload/download multipart helper found; file flows absent from client (mapped endpoints are JSON).
- API modules (17 domain modules) grouped by domain: alerts, auctions, finance (+financeSummary), governance, notifications, orders, outbox, paymentMethods, platform, promotionMonitoring, promotionReviews, reconciliation, resolutionCases, sellers, support, users, plus `client` itself. Each module defines typed functions calling `api.*` and building `URLSearchParams`; `index.ts` re-exports all; `lib/api.ts` is a compatibility barrel forwarding `export * from './api/index'` (`lib/api.ts:1-5`).
- Observable behavior: several hooks implement periodic refetch via `setInterval` (e.g. `useOrders.ts:67-73` 30s auto-refresh); no central cache/deduplication layer exists across hooks (in-flight `useAuth` validation is the exception).
- Backend linkage: all admin pages depend on Go backend endpoints under `/api/v1/admin/*` (groups listed in §4.2) and session endpoints `/api/v1/auth/firebase/exchange`, `/api/v1/users/me`.

---

## 7. State and persistence architecture

- **Global state — VERIFIED FACT:** ONE Zustand store `useAuthStore` (`store/authStore.ts:37-51`) with `user: AdminUser|null`, `isLoading`, `error`, `sessionToken: string|null`, `setUser/setLoading/setError/signOut`. `AdminUser` = `{id,email,username,avatarUrl?,isAdmin,capabilities?}` (`:3-10`). The doc comment (`:17-29`) states `sessionToken` is the single lifecycle marker matching the validated credential; `signOut` clears `user`, `sessionToken`, `error` together (`:50`). No other Zustand slice exists despite README "slices" wording.
- **Server state — OBSERVED BEHAVIOR:** Each domain hook owns its own `useState` snapshot + `loading` + `error` + `refetch` via `useEffect`/`useCallback` (verified pattern `useOrders.ts:15-79`, `useAdminInbox.ts:40+`). No react-query/swr/rtk-query dependency is declared. Hooks observed (21): `useAdminInbox`, `useAdminInboxBadge`, `useAlerts`, `useAppeals`, `useAuditLogs`, `useAuth`, `useCapabilities`, `useDeepLinkParam`, `useFailedDeliveries`, `useFinanceVerifier`, `useGovernance`, `useMediaQuery`, `useOrders`, `useOutboxDeadLetters`, `useSLA`, `useSupport`, `useSupportOverview`, `useUsers`, `useUserVerifications`, `useWarnings`, `useWithdrawals`.
- **Data fetching / invalidation — VERIFIED FACT:** manual refetch functions (`refetch`) + explicit events (`lib/adminInboxEvents.ts` emitter used by `useAdminInbox` and `useAdminInboxBadge`) + polling intervals in some hooks (e.g. 30s in `useOrders`); page-to-page navigation remounts pages (no global cache to invalidate); `RouteErrorBoundary` resets on pathname key (`MainLayout.tsx:170`). No service-worker/offline persistence.
- **Mutation flow — OBSERVED BEHAVIOR:** page/modal calls `api.post/put/patch/delete` via module function → updates local state or calls `refetch()`; errors shown through `AdminErrorState`/inline error/modal action error state (e.g. `WithdrawalDetailModal.tsx` error/actionError states, `useAdminInbox` `actionError`). Success toasts/messages in some pages (e.g. `SupportTicketDetailPage.tsx:52` clears `successMessage` after 3s). No global toast/notification store observed in mapped state layer; `InAppBanner`/toast not part of admin.
- **Loading/error/empty presentation — VERIFIED FACT:** shared components `AdminLoadingState`, `AdminErrorState`, `AdminEmptyState` (`components/common/`), `PageHeader`, `AdminPagination`; used across pages (e.g. `OrdersPage.tsx:8` imports group). `AdminErrorState` tests exist (`AdminErrorState.test.tsx`).
- **Form state & validation — VERIFIED FACT:** controlled inputs (`useState`), native HTML validation attributes (`required`, `type="email"` on Input in `LoginPage.tsx:173-191`), inline error strings; credentials submitted via firebase SDK. No form-schema or runtime validation library declared (`zod|yup|react-hook-form|formik` search in `package.json` → none). Input/Select/Checkbox/Field/Textarea primitives in `components/ui/` with `formStyles.ts`.
- **Persistence — VERIFIED FACT:** browser `localStorage` only with two keys: `admin_token` (access token, `client.ts:42-58`) and `admin_theme` (`lib/theme.ts:5,13,33`, pre-paint read `index.html:18`). No sessionStorage/IndexedDB/cookie usage found (exhaustive search limited to `localStorage` references; not re-searched all storage APIs — see §13).
- **Theme — VERIFIED FACT:** `ThemeMode = 'light'|'dark'|'system'` (`theme.ts:3`); default `'system'` (`:11-16`); applied to `documentElement` class/colorScheme (`:22-27`); `useTheme()` hook (`:36+`).

---

## 8. Notifications and observability architecture

- **In-app admin inbox (notifying admins of work items):** API module `notifications.ts` — `GET /api/v1/admin/notifications`, `unread-count`, `read-all`, per-item read/delete (`/api/v1/notifications/:id...`); consumed by `useAdminInbox`, `useAdminInboxBadge`, `AdminInboxPage`, `Topbar` inbox badge/deep-link (`Topbar.tsx:6,138`), `lib/adminInboxEvents.ts` for cross-component mutation invalidation. No push/Firebase Messaging/WebSocket/realtime client exists in `apps/admin/src` (no `firebase/messaging`, `EventSource`, `WebSocket` references found).
- **Global error handling — VERIFIED FACT:** API errors normalized at `client.ts`; 401 invalidation path `handleAuthError`; render crashes caught by `RouteErrorBoundary` wrapping the routed outlet only (shell stays usable), reset per pathname (`MainLayout.tsx:170-172`; `RouteErrorBoundary.tsx:22-56`); `LoginPage` catches Firebase SD→Api errors and maps messages (`LoginPage.tsx:94-109,123-145`), suppresses popup-closed errors (`:125-130`).
- **API error presentation — VERIFIED FACT:** hooks capture `Error` into `error` state and pages render `AdminErrorState`/inline text + retry/refetch buttons (e.g. `OrdersPage` pattern via hook return `error/refetch`; `useAdminInbox` exposes `error` and `actionError`). Backend message propagation for 403/other via `extractErrorMessage` (`client.ts:63-106`).
- **Logging — VERIFIED FACT:** no external logging/monitoring SDK declared in `package.json` (search for sentry/datadog/posthog/amplitude → none). Non-test `console.*` usages: `RouteErrorBoundary.tsx` (`console.error` in `componentDidCatch`), `Topbar.tsx`, `LoginPage.tsx` (2 calls), `WarningsPage.tsx` (search summary; exact lines not enumerated). No analytics/monitoring instrumentation observed in `src/`.
- **Notifications UI/UX beyond inbox:** none found (no toast framework, no banner provider in mapped layer).

---

## 9. Dependency map

### 9.1 Runtime dependencies declared (`package.json:8-19`) — VERIFIED FACT

`react` ^19.2.0, `react-dom` ^19.2.0, `react-router-dom` ^7.1.3, `zustand` ^5.0.3, `firebase` ^11.1.0, `lucide-react` ^0.468.0, `clsx` ^2.1.1, `tailwind-merge` ^2.6.0, `serve` ^14.2.4 (used by `start` script). Dev: `vite` ^7.2.4, `@vitejs/plugin-react` ^5.1.1, `typescript` ~5.9.3, `tailwindcss` ^3.4.17, `postcss` ^8.4.49, `autoprefixer` ^10.4.20, `vitest` ^4.1.8, `jsdom` ^29.1.1, `@testing-library/react` ^16.3.2, `@testing-library/jest-dom` ^6.9.1, `@testing-library/user-event` ^14.6.1, `eslint` ^9.39.1 + `@eslint/js`, `typescript-eslint` ^8.46.4, `eslint-plugin-react-hooks` ^7.0.1, `eslint-plugin-react-refresh` ^0.4.24, `globals`, `@types/*`.

### 9.2 Internal import direction — VERIFIED FACT / OBSERVED CONNECTION

Direction observed: `pages/*` → `hooks/*` → `lib/api/*` → `lib/api/client.ts` → (firebase/auth + fetch) and `store/authStore`; `components/*` → `components/ui` + `lib/utils` + `lib/permissions`; `hooks/useAuth` → `lib/api` + `store`; `lib/api/client.ts` → `firebase` + `store/authStore`. Path alias `@/*` → `src/*` configured in `vite.config.ts:8-12` and `tsconfig.app.json` paths. Composition is direct imports; no DI container, context provider registry, or service locator file observed. No cross-feature domain folders exist (pages are flat).
Cross-cutting shared imports: `lib/api` is imported by every hook/page; `components/ui` and `components/common` imported across pages; `types/` imported by pages/hooks/api modules. Circular dependency inventory was not performed (no analyzer execution); no conclusion is made about presence or absence of circular imports.

### 9.3 Third-party usage reality — VERIFIED FACT (declared vs. observed)

| Package | Declared | Observed usage in `src/` (evidence) |
|---|---|---|
| react / react-dom | yes | `main.tsx:2,3`, all tsx |
| react-router-dom | yes | `main.tsx:3`, `App.tsx:1`, `MainLayout.tsx`, `Topbar`, `LoginPage` |
| zustand | yes | `store/authStore.ts:1,37` |
| firebase | yes | `lib/firebase.ts:1-16` (app/auth only), `LoginPage.tsx:7-8`, `client.ts:2` (`signOut`) |
| lucide-react | yes | icons in `Sidebar.tsx:...`, `App`-linked pages (`OrdersPage.tsx:2`, etc.) |
| clsx + tailwind-merge | yes | `lib/utils.ts:1-8` (`cn`) |
| serve | yes (dependency) | only `package.json` script `start`: `serve -s dist` |
| tailwindcss/postcss/autoprefixer | dev | `tailwind.config.js`, `postcss.config.js`, `index.css`; config files present |

No `@tanstack/react-query`, `axios`, `react-hook-form`, `zod`, `dayjs`/`date-fns` declared. Date/currency formatting is local utilities (`lib/utils.ts`). Tailwind font family configured to Inter (`tailwind.config.js`, font link in index.html).

---

## 10. Test architecture

- **Framework — VERIFIED FACT:** Vitest ^4.1.8 configured inside `vite.config.ts:13-17` (`environment: 'jsdom'`, `setupFiles: ['./src/test/setup.ts']`, `globals: false`); scripts `test: vitest run`, `test:watch: vitest` (`package.json:11-12`). Setup `src/test/setup.ts`: imports `@testing-library/jest-dom/vitest`, calls `cleanup()` after each test, stubs `window.matchMedia` and `window.scrollTo`.
- **Layout & count — VERIFIED FACT:** 75 colocated test files under `src/` (`*.test.ts` / `*.test.tsx`): 27 page tests in `src/pages/`, hook tests in `src/hooks/` (e.g. `useAdminInbox.test.ts`, `useAdminInbox.mutation-event.test.ts`, `useAuth.test.tsx`), component tests beside components (`components/ui/Modal.test.tsx`, `common/*.test.tsx`, `layout/*.test.ts(x)`, `finance/*.test.tsx`, `orders/*.test.tsx`, `moderation/*.test.tsx`, `users/*.test.tsx`, `auth/RequireCapability.test.tsx`), API module tests in `src/lib/api/` (`client.test.ts`, `auctions.test.ts`, `financeSummary.test.ts`, `paymentMethods.test.ts`, `platform.test.ts`, `promotionMonitoring.test.ts`, `reconciliation.test.ts`, `resolutionCases.test.ts`, `support.test.ts`, `notifications.test.ts`), type tests (`types/alert.test.ts`, `types/finance.test.ts`), lib tests (`lib/formatIdr.test.ts`, `lib/theme.test.ts`), top-level `App.test.tsx`, `pageComposition.test.ts`, `typography.test.ts`.
- **Test types observed (by location/imports):** unit tests (Vitest `describe/it/expect`), component/route tests (`@testing-library/react` render + `screen`, `MemoryRouter` in `App.test.tsx:1-4`), no browser E2E (no Playwright/Cypress dependency or e2e directory), no visual regression directory.
- **Mocking strategy — VERIFIED FACT:** `vi.mock` module mocks in tests (e.g. `App.test.tsx:9-26` mocks `./lib/firebase`, `firebase/auth`, `./lib/api`, `MainLayout`, `RequireCapability`); no MSW or fetch interceptor library declared; mocking details per test file were not exhaustively inventoried.
- **Coverage config:** none found in `vite.config.ts` or `package.json` (no `coverage` block, no `@vitest/coverage-*` dependency). Assertion quality not assessed (no tests executed).
- **CI:** `.github/workflows/guardrail.yml:230-232` runs `cd apps/admin && npm ci && npm run build` (install + build only); no CI invocation of `npm run test` / `vitest` found in workflow search.

---

## 11. Configuration and build infrastructure

- **Scripts (`package.json:6-15`):** `dev: vite`, `build: tsc -b && vite build`, `lint: eslint .`, `test: vitest run`, `test:watch: vitest`, `preview: vite preview`, `start: serve -s dist`. Build output: Vite default `dist/` (gitignored `.gitignore`); README states output `apps/admin/dist/`.
- **Environment variables (names only, values not printed; `.env.local.example` + code):** `VITE_FIREBASE_API_KEY`, `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID`, `VITE_FIREBASE_STORAGE_BUCKET`, `VITE_FIREBASE_MESSAGING_SENDER_ID`, `VITE_FIREBASE_APP_ID`, `VITE_API_BASE_URL`. All are build-time injected via Vite `import.meta.env`; no runtime env loader. `.env.local` is present locally and gitignored (`*.local`).
- **TypeScript:** `tsconfig.json` project references (`tsconfig.app.json`, `tsconfig.node.json`); app config `strict: true`, `noUnusedLocals`, `noUnusedParameters`, `noFallthroughCasesInSwitch`, `moduleResolution: bundler`, `jsx: react-jsx`, path alias `@/*` → `./src/*`, `include: ["src"]`; `vite.config.ts` uses `vitest/config` `defineConfig` and `@vitejs/plugin-react`.
- **ESLint:** flat config `eslint.config.js` — ignores `dist`, applies `@eslint/js` recommended + `typescript-eslint` recommended + `react-hooks` flat recommended + `react-refresh` vite configuration to `**/*.{ts,tsx}`.
- **Styling:** Tailwind 3 + PostCSS + Autoprefixer configs; typography test `src/typography.test.ts` and `formFoundation.test.tsx` exist; Inter font loaded from Google Fonts (`index.html:9-14`).
- **Deployment-related files — VERIFIED FACT:** no `firebase.json`, `vercel.json`, `netlify.toml`, Dockerfile, or nginx config in `apps/admin/`; README states "Deploy to any static host or Firebase Hosting" and `dist/` is gitignored. CI build step `.github/workflows/guardrail.yml:230-232` runs `npm ci && npm run build` only (no deploy step for admin found in workflow). Hosting/SPA rewrite configuration: not present in repo → **UNKNOWN / NOT VERIFIED** (not assumed).
- **Static assets:** `index.html` references `/app_logo.png`, `/app_logo_text.png` (LoginPage); `public/` directory present. No service worker/manifest found in mapped file list.

---

## 12. Important cross-feature connections

All OBSERVED CONNECTION with source refs:

1. **Login → Firebase → backend exchange → session validation → guarded shell:** `LoginPage` (`LoginPage.tsx:48-83`) → `POST /api/v1/auth/firebase/exchange` → `setAuthToken` writes `admin_token` (`:62`) → `ensureSessionValidated()` (`useAuth.ts:117-149`) → `GET /users/me` + `GET /admin/me` → `authStore.state {user, sessionToken, capabilities}` → `MainLayout` (`isAdmin` gate) → `RequireCapability` per route → API modules attach the same token.
2. **401 → global invalidation → login:** any API 401 → `handleAuthError()` (`client.ts:115-120,168-170`) clears `admin_token` + `authStore.signOut()` + hard redirect `/login`; `useAuth` skips in-flight validation results if token changed (`useAuth.ts:74-77`).
3. **Admin capability → UI visibility:** capabilities fetched from `/admin/me` (`useAuth.ts:71-86`) feed `RequireCapability` route gate (`RequireCapability.tsx:12-38`) and `Sidebar` enablement (`Sidebar.tsx:143-161`) from the same `useAuth()` hook reading `authStore`.
4. **Admin inbox ↔ sidebar/topbar/page:** `useAdminInboxBadge` polls unread count; `Topbar` inbox badge & deep-link (`Topbar.tsx:6,138,143`); `AdminInboxPage` uses `useAdminInbox`; mutation events broadcast via `lib/adminInboxEvents.ts` so badge/list refresh together (`useAdminInbox.mutation-event.test.ts` covers this).
5. **Order drilldown:** `OrdersPage` uses `useOrders` list + `useOrderDetail`; opens `OrderDetailModal` + `TimelinePanel` fetching `/admin/orders/:id/timeline` (`orders.ts`).
6. **Finance panels:** `WithdrawalsPage` uses `useWithdrawals`, `FinanceSummaryPanel` (from `financeSummary.ts` `/admin/finance/summary`), `WithdrawalDetailModal` (approve/reject/mark-processed via `finance.ts`); ledger/reconciliation/verifier share the `finance.withdraw.read` cap.
7. **Support workspace:** `SupportTicketsPage`/`SupportTicketDetailPage`/`SupportTemplatesPage`/`SupportOverviewPage` share `support.ts` (tickets, claim/close/resolve/reopen/waiting, messages, templates, quick replies, greeting templates, statistics) via `useSupport`/`useSupportOverview`.
8. **Promotion review & monitoring:** `promotionReviews.ts` (reviews queue, approve/reject, creative invalidate/restore) vs `promotionMonitoring.ts` (contracts list/detail/stop); distinct API modules and route caps (`promotion.contract.review` vs `finance.withdraw.read`).
9. **Theme:** pre-paint `index.html` script + `lib/theme.ts` + `Topbar` theme control (hook `useTheme`) share `localStorage['admin_theme']`.

---

## 13. Areas not yet understood

Explicit gaps — not filled by assumptions:

1. Runtime behavior of unmatched URLs (no wildcard route in `App.tsx`; actual render outcome not executed).
2. Per-endpoint call-site exhaustiveness: API modules export more functions than pages explicitly referenced in feature table (`users.ts` role/ban/suspend/blocks, `platform.ts` capabilities assignment, `support.ts` greeting/quick-replies, `governance.ts` enforcement, `sellers.ts` subscription recover, etc.); each function's exact UI caller was not enumerated line-by-line.
3. Whether all frontend endpoint strings correspond to currently registered backend routes (backend map route inventory not cross-checked per path; some paths may be query-parameterized/concatenated such that regex extraction missed full literal, e.g. template literals with `${qs ? ... }`).
4. Exact behavior of `Topbar` popover/inbox components and `pageComposition.test.ts` / `typography.test.ts` assertions (file presence and purposes inferred from names only; test assertion depth not reviewed; no tests executed).
5. Exact line-level inventory of all `console.*` calls (4 non-test files summarized, not line-enumerated) and any hidden debug/feature-flag code not in the mapped dirs.
6. Coverage and test runtime status: not run; no coverage configuration found.
7. Deployment hosting/SPA fallback/asset caching configuration: no deployment config files in repo; unknown.
8. Full validation rules in forms/modals (controlled-input + HTML attribute pattern observed; per-field validation logic across all 34 pages not inventoried).
9. `components/disputes/` directory exists with 0 files; whether it is an intended feature area or residue is not judged in this mapping — recorded as factual observation.
10. README divergences recorded as facts: (a) README API Integration section lists `src/lib/api/disputes.ts` — file does not exist (`Test-Path` false); (b) README Auth Model says Firebase ID token is sent as `Authorization: Bearer` on every API request, while code stores and attaches the backend exchange `access_token` (`LoginPage.tsx:62`, `client.ts:42-44,135-144`) and uses the Firebase ID token only for the exchange call; (c) README Folder Structure lists `components/disputes/`, which has no files; (d) README `store/ Zustand global state slices` whereas `src/store/` contains only `authStore.ts`.

---

## 14. Evidence references

- Entry/bootstrap/router: `index.html:1-33`; `src/main.tsx:1-16`; `src/App.tsx:1-305`; `src/App.test.tsx:1-30+`; `src/lib/theme.ts:1-40+`; `src/lib/firebase.ts:1-17`; `src/test/setup.ts:1-28`; `vite.config.ts:1-18`; `tsconfig.app.json:1-40`; `eslint.config.js:1-30`; `package.json:1-60`; `.env.local.example`; `.env.local` (keys only).
- Auth/authz: `src/store/authStore.ts:1-51`; `src/hooks/useAuth.ts:1-174`; `src/pages/LoginPage.tsx:1-249`; `src/components/auth/RequireCapability.tsx:1-41`; `src/lib/permissions.ts:1-28`; `src/components/layout/MainLayout.tsx:1-177`; `src/components/layout/Topbar.tsx:6,36,65-67,138-143,383,395`; `src/components/layout/Sidebar.tsx:52-82,122-161`.
- API: `src/lib/api/client.ts:1-241`; `src/lib/api.ts:1-5`; `src/lib/api/index.ts:1-18`; 16 domain modules under `src/lib/api/` (`alerts.ts auctions.ts finance.ts financeSummary.ts governance.ts notifications.ts orders.ts outbox.ts paymentMethods.ts platform.ts promotionMonitoring.ts promotionReviews.ts reconciliation.ts resolutionCases.ts sellers.ts support.ts users.ts`) with endpoint literals listed in §4.2/§6.3.
- State/hooks/components: `src/hooks/useOrders.ts:1-90`; `src/hooks/useAdminInbox.ts:1-45+`; `src/lib/adminInboxEvents.ts`; `src/lib/utils.ts:1-40+`; `src/components/layout/RouteErrorBoundary.tsx:1-80`; component directories and file counts (§2); `src/types/` 20 files (18 type modules + 2 tests).
- Tests/CI: 75 `*.test.ts(x)` under `src/`; `test/setup.ts`; `package.json` scripts; `.github/workflows/guardrail.yml:230-232,439`.
- Commands run (read-only): directory/file enumerations (`src/` 214 files), endpoint literal extraction from `src/lib/api/*.ts`, `LocalStorage`/console/getIdToken grep sweeps, `Test-Path` README module check, `git status`/`git ls-files` check. No tests, build, linter, formatter, or install executed; no secret values printed.

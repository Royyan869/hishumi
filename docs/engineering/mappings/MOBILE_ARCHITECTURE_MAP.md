# Mobile Architecture Map — Flutter (`apps/mobile/`)

**Status:** MAPPED (Phase 1, Mobile). Factual inventory only — no assessment, no severity, no recommendations.
**Date / baseline:** 2026-12-16. Method: read-only inspection (no code, dependency, config, or test changes).
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`; governed by `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.
**Backend reference:** `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md` used only for contract orientation (endpoint paths, auth model), never as proof of mobile behavior.

Evidence vocabulary used below: **VERIFIED FACT** (source/config cited), **OBSERVED CONNECTION** (edge found in code), **NOT YET UNDERSTOOD** (insufficient evidence), **AUTHORITY CANDIDATE** (component claiming/appearing to own a responsibility — not declared canonical).

---

## 1. Executive overview

- Flutter app `hishumi` v1.0.0+1, Dart SDK `^3.9.2` (`pubspec.yaml:1-10`). Two-layer feature organization: thin `lib/features/` shells (home, marketplace, search) over canonical `lib/domains/` homes (chat, commerce, finance, social, system, user). 1072 Dart files in `lib/`, 873 in `test/`.
- **VERIFIED FACT:** Single process bootstrap in `lib/main.dart:60-246` — `runZonedGuarded` → `EnvConfig.init()` → date formatting → Firebase init (non-fatal) → crash/performance monitoring → `LocalStorageService` → `NavigationRegistryImpl` → `ApiClient` → notification stack → analytics → `WebSocketService` → `initializeRouterModules()` → `runApp(ProviderScope(overrides: [...]))`. No flavors, no `main_*.dart` variants; environment derives from build mode (`kReleaseMode → production`, `kProfileMode → staging`, else development).
- **VERIFIED FACT:** State via `flutter_riverpod ^3.0.0` (+ `riverpod_generator`) throughout; `get_it` is a declared dependency but zero `GetIt` reads exist in `lib/` — bootstrap constructs services directly and injects them via `ProviderScope` overrides (`main.dart:35,69-91,118`).
- **VERIFIED FACT:** One router authority: `goRouterProvider` (`core/src/router/app_router.dart:74-154`), routes contributed by 15 `BaseModule`s via `RouterModulesManager.buildRoutes()`; flat `GoRoute` list (no shell routes); auth + seller guards implemented in the router `redirect` callback.
- **VERIFIED FACT:** One backend HTTP client: `ApiClient` (`core/api/api_client.dart:48`) wrapping a single `Dio` with `AuthInterceptor` (HiShumi JWT attach + single-retry refresh), `ErrorInterceptor` (Go envelope → `ApiException`), and dev logging. The only second `Dio` is a documented purpose-built raw transport for S3 presigned PUTs (`core/services/s3_service.dart:53-55`), which must not carry the JWT.
- Auth is Firebase (Google/email/phone) for identity proof → backend `POST /auth/firebase/exchange` for the HiShumi session (access + refresh JWT in `FlutterSecureStorage`); realtime via `WebSocketService` (`ws(s)://…/api/v1/ws`) owned by `RealtimeCoordinator`; push via FCM + `flutter_local_notifications` + in-app banner.
- Local persistence is key-value only (`shared_preferences` + `flutter_secure_storage`); no Hive/Isar/Drift/SQLite usage in `lib/`. No offline-first queue; geography explicitly documents no offline fallback.

---

## 2. Verified repository structure

```text
apps/mobile/
  lib/                    1072 .dart files; 9 top-level entries
    main.dart             bootstrap + ProviderScope overrides (VERIFIED FACT)
    app.dart              HiShumiApp (ConsumerWidget, MaterialApp.router)
    firebase_options.dart DefaultFirebaseOptions (web/android/androidDev/ios)
    core/                 api/ common/ config/ constants/ interfaces/ media/
                          messaging/ navigation/ observability/ providers/
                          realtime/ services/ session/ src/ utils/ websocket/
    domains/              6 groups (canonical feature homes)
      chat/               chat/ + attachment/
      commerce/           catalog/{for_sale,auction,shared}  negotiation/
                          pricing/{discount,promotion,pricing_preview}
                          transaction/{checkout,order,shipping}
      finance/            transaction/payment/
      social/             post|comment|like|follow|share|rating/
      system/             notification/ report/ support/ analytics/
      user/               identity/{authentication,verification}
                          profile/  preference/{seller,onboarding,saved_item}
    features/             3 thin shells: home/ marketplace/ search/
    shared/               attachment/ creation/ domain/entities/ entities/
                          governance/ helpers/ models/ object/ payment/
                          presentation/ promotion/ providers/ services/
                          src/widgets  ui/ utils/ widgets/ (+docs/)
    generated/            app_localizations*.dart (from l10n.yaml codegen)
    l10n/                 app_id.arb (template), app_en.arb
  test/                   873 .dart files; mirrors lib/ + contracts/ fixtures/ support/
  assets/                 images/ (3 wired pngs) + fonts/inter/ (4 weights, OFL)
  android/                manifest, build.gradle.kts, MainActivity singleTop
  ios/                    Runner/Info.plist (scheme hishumi, no applinks entitlement found)
  macos/                  entitlements (desktop only)
  l10n.yaml               arb-dir lib/l10n → output lib/generated
  pubspec.yaml            version 1.0.0+1, sdk ^3.9.2
  tool/                   l10n census/report scripts + id_translations/*.tsv
  analysis_options.yaml, devtools_options.yaml, README.md
```

Domain layering convention **OBSERVED CONNECTION**: `domain/entities/` (pure) ← `data/dto/` (`fromJson`) ← `data/mappers/` ← `data/remote|datasources/` ← `data/repositories/*_impl.dart` implements `domain/repositories/*.dart` via `ApiClient`. Example chains in §4.

Generated code: `*.g.dart` (riverpod + json_serializable), `*.freezed.dart`, `app_localizations*.dart`. Codegen tools in dev-deps: `build_runner`, `json_serializable`, `freezed`, `riverpod_generator`, `flutter_launcher_icons`.

---

## 3. Entry points and runtime lifecycle (Flutter-adapted)

### 3.1 Bootstrap sequence (`lib/main.dart:60-246`) — VERIFIED FACT

1. `runZonedGuarded` (`:61`); `WidgetsFlutterBinding.ensureInitialized()` (`:63`).
2. `_initServices()` (`:65`, def `:120-246`): `EnvConfig.init()` (`:121`) → `initializeAppDateFormatting()` (`:130`, def `:112-116`) → debug logging of effective `ApiConfig.baseUrl/wsUrl` (`:136-152`) → `Firebase.initializeApp` in try/catch, `duplicate-app` tolerated, other errors logged, no rethrow (`:155-167`) → `CrashReporting.initialize()` + `PerformanceMonitoring.initialize()` (`:172-173`) → `LocalStorageService().initialize()` (`:178-179`) → `NavigationRegistryImpl()` (`:181`) → `ApiClient(logger, localStorage)` (`:182`) → notification stack (`:185-214`: `FlutterLocalNotificationsPlugin`, `NotificationApiDatasource`, `NotificationRemoteDatasource`, `InAppBannerService`, l10n channel load, `LocalNotificationService.initialize()`, `NotificationTriggerImpl`, `FcmService(...)`) → analytics (`:219-221`: `FirebaseAnalyticsService`, `setAnalyticsCollectionEnabled(true)`, `FirebaseAnalyticsRepositoryImpl`) → `WebSocketService(baseUrl: ApiConfig.wsUrl)` (`:224`) → `initializeRouterModules()` (`:228`) → `_registerNavigationTabs` (`:230`, def `:248-251`: home + marketplace tabs) → `FeatureFlags.printConfigSummary()` (`:232`).
3. `runApp(ProviderScope(overrides: [...], child: HiShumiApp()))` (`:67-94`): overrides for `apiClientProvider`, `loggerServiceProvider`, `localStorageServiceProvider`, `navigationRegistryProvider`, `webSocketServiceProvider`, `fcmServiceProvider`, `localNotificationServiceProvider`, `coreAnalyticsRepositoryProvider`, `coreNotificationTriggerProvider`.
4. Guarded-zone errors → `_redactSensitiveError` (redacts `token=…`) + `CrashReporting.recordFatal` (`:96-100,256-261`).

### 3.2 App widget (`lib/app.dart:1-64`) — VERIFIED FACT

`HiShumiApp extends ConsumerWidget` (`:10-11`); `build` watches `realtimeCoordinatorProvider` (`:17`), theme (`:20-21`) and localization (`:24`) controllers, and `goRouterProvider` (`:25`); `MaterialApp.router(routerConfig: ...)` (`:27`); `builder` chain `SessionLifecycleObserver → NotificationInitializer → KeyboardDismissWrapper → NavigationScope` (`:43-51`); l10n delegates + `supportedLocales` + current locale (`:54-61`).

### 3.3 Environment / flavor selection — VERIFIED FACT

- `core/config/env_config.dart:57` `init([AppEnvironment?])` → `detectEnvironment()` (`:42-51`: `kReleaseMode → production`, `kProfileMode → staging`, else `development`) → `setEnvironment()` (`:22-28`); `forceEnvironment()` (`:31-35`).
- No `String.fromEnvironment` for FLAVOR/APP_ENV; no flavor-specific `main_*.dart`; Android `build.gradle.kts` has no product flavors (only `debug` `applicationIdSuffix=".dev"`).
- `core/api/config/api_config.dart:44-58`: compile-time overrides `--dart-define=API_BASE_URL / API_WS_URL`; defaults: dev `http://localhost:8080/api/v1` (`:72`) + `ws://localhost:8080/api/v1/ws` (`:91`); staging `https://api-staging.hishumi.com/api/v1` (`:77`); prod `https://api.hishumi.com/api/v1` (`:79`). `enableLogging = environment != prod` (`:129-131`). `FeatureFlags.useGoBackend=true` always.

### 3.4 Error handling at startup — VERIFIED FACT

- Guarded zone + `CrashReporting.recordFatal` (`main.dart:61,96-100`); `CrashReporting.initialize()` wires `FlutterError.onError → recordFlutterFatalError` (`core/observability/crash_reporting.dart:25-44,47-60`).
- Firebase init failure does not block boot (`main.dart:155-167`); `PerformanceMonitoring.initialize()` is try/catch nullable (`core/observability/performance_monitor.dart:23-32`).
- Foreground return: `SessionLifecycleObserver` (`core/session/session_lifecycle_observer.dart:21-101`) — `WidgetsBindingObserver`, `paused/hidden → _leftForeground=true`, `resumed` (only if left) → `realtimeCoordinatorProvider.handleAppResumed()` + `forceRefreshAuthState()` in try/catch; `inactive/detached` ignored.

### 3.5 App lifecycle / background behavior — VERIFIED FACT (mechanism), NOT YET UNDERSTOOD (OS-level outcomes)

- FCM background handler is a top-level no-op (`domains/system/notification/services/fcm_message_handler.dart:252-255`); terminated-launch taps route via `getInitialMessage()` (`:54-57`) → notification navigation service. No background fetch / background isolate work observed.
- Auth/session refresh on resume is wired (see §3.4); per-OS background kill/restart outcomes were not executed and remain NOT YET UNDERSTOOD.

### 3.6 Platform-specific initialization — VERIFIED FACT

- `firebase_options.dart:12-29` `currentPlatform`: web → `web`, Android → `kDebugMode ? androidDev : android`, iOS → `ios`; `MainActivity` `singleTop` (AndroidManifest `:33-42`); iOS `AppDelegate.swift:1-27` handles GoogleMaps init only, no deep-link override; `GMSApiKey=$(GMS_API_KEY)` (Info.plist), `MAPS_API_KEY` via `local.properties` → manifest placeholder on Android.

---

## 4. Domain and feature inventory

### 4.1 Feature homes — VERIFIED FACT (directories exist)

| Feature | Home | Notes |
|---|---|---|
| Seller (onboarding/upgrade wizard, dashboard, earnings/withdrawal) | `domains/user/preference/seller/` + `shared/governance/seller_*`, `shared/models/seller_identity_data.dart` | Router seller guard gates market actions (§6.3) |
| For Sale | `domains/commerce/catalog/for_sale/` | entity+DTO+mapper+remote+repo_impl+providers+screens |
| Auction + bidding | `domains/commerce/catalog/auction/` | `auction_dto`, `bidding_item_dto`, `my_bids_response_dto`, `my_bids_repository` |
| Order / checkout | `domains/commerce/transaction/{checkout,order,shipping}/` | checkout repo + screens; `order_repository_impl`, `order_api_response_dtos`; `shipping_quote_repository`, `shipping_repository_impl` |
| Payment | `domains/finance/transaction/payment/` + `shared/payment/` + `test/fixtures/payment_wire_contract.json` | `payment_webview_screen.dart` (Midtrans in-app WebView) |
| Subscription | Exists as seller-subscription state only (no IAP/subscription product domain found) | `seller_subscription_payment_*`, `subscription_expired` axis in `shared/governance/`, wizard copy "365 days" |
| Chat | `domains/chat/chat/` + `attachment/` | notifiers, repositories, realtime event application |
| Notification | `domains/system/notification/` | FCM + local + in-app banner + navigation service |
| Social / feed | `domains/social/{post,comment,like,follow,share,rating}/` + `features/home/` | feed shell in `features/home` |
| Search / discovery | `features/search/` + domain consumers | `search_notifier`, `search_history_notifier`, `mention_providers` |
| Profile / account | `domains/user/profile/` + `identity/{authentication,verification}` | profile/edit, addresses, bank, sessions, KYC |
| Reports / support | `domains/system/{report,support}/` | report intake, help center, tickets |
| Admin panel | NOT FOUND as a module | Only `orderRoleAdmin` string, dispute-escalation copy, and `FeatureFlags.admin` (= backend-routing flag, not a module) |
| Marketplace tab | `features/marketplace/` (presentation shell) | screens/widgets/providers/navigation |

### 4.2 Example producer chains — OBSERVED CONNECTION

1. For-sale: entity `domains/commerce/catalog/for_sale/domain/entities/for_sale.dart` ← DTO `data/dto/for_sale_dto.dart` (+`shipping_quote_dto.dart`) via `data/mappers/for_sale_dto_mapper.dart` ← `data/remote/for_sale_remote_datasource.dart` ← `data/repositories/for_sale_repository_impl.dart` implements `domain/repositories/for_sale_repository.dart`.
2. Auction: entities `auction/domain/entities/{auction,auction_bid,auction_status}.dart` ← DTOs `auction_dto`, `bidding_item_dto`, `my_bids_response_dto` ← `auction_repository_impl.dart` (+`my_bids_repository.dart`) implements `domain/repositories/auction_repository.dart`.
3. Payment: entities `payment/domain/entities/{payment,payment_intent,payment_request,seller_subscription_payment_*}.dart` ← `data/dto/payment_dto.dart` via `data/mappers/payment_mapper.dart` ← `data/remote/payment_remote_datasource.dart` ← `data/repositories/payment_repository_impl.dart` implements `domain/repositories/payment_repository.dart`; UI `presentation/screens/payment_webview_screen.dart`.
4. Post: `social/post/domain/repositories/post_repository.dart` ← `social/post/data/post_repository_impl.dart` ← `social/post/data/dto/post_dto.dart`.

### 4.3 Shared business logic — OBSERVED CONNECTION

- `shared/creation/creation_lifecycle.dart` + `creation_intent_store.dart` (`creation_intents_v1` JSON, corrupt store dropped clean `:28-31`) — idempotent create pipeline with crash recovery.
- `shared/domain/entities/resource_projection.dart:102-174` `ResourceViewerCapabilities{canView,canInteract,canManage,canOfferShippingQuote,blockedByTombstone}`; doc `:108-123` forbids deriving ownership from sender. Consumers gate edit/delete/report UI (e.g. `popup_more_options_button.dart:152-157`, `post_detail_screen.dart:278,363-368`, `feed_renderers.dart:414,496-500`).
- `shared/promotion/promotion_viewability_tracker.dart`, `shared/utils/currency_utils.dart`, `money_input_formatter`, `wilayah_models` + `geography_api_service` (explicitly no offline fallback).

---

## 5. Business authority candidates and their evidence

Candidates only — none declared canonical (mapping asserts existence, not authority).

| Candidate | Evidence (existence only) | Status |
|---|---|---|
| Backend as decision authority; mobile as display/validation mirror | `AuthInterceptor` fails closed on stale owner (`auth_interceptor.dart:216-233`); `ResourceViewerCapabilities` doc forbids sender-derived ownership; KYC upload returns only `storage_key` (`s3_service.dart` docs); geography has no offline fallback | Candidate; code-posture evidence |
| `AuthController` + `CredentialGate` + `RefreshCoordinator` as session-lifecycle owners | `auth_controller.dart:388-417,1183-1245` installs stamper/validator/refresh handler; `InterceptorRefreshHandler`; logout `signOut/_doSignOut :2866-3023` clears backend session, credentials, FCM, Firebase | Candidate; wiring evidence |
| `RouterModulesManager` + `goRouterProvider` as navigation authority | Sole `GoRouter` built from 15 modules (`router_modules_manager.dart:19-61`); single `redirect` implementing auth + seller guards (`app_router.dart:110-154`) | Candidate; structural evidence |
| `RealtimeCoordinator` as realtime fan-in owner | Sole subscriber of `socket.messages/connectionState` (`realtime_coordinator.dart:188-205`); event validate → dedupe → dispatch (`:300-374`); owned by app root (`app.dart:17`) | Candidate; structural evidence |
| `NotificationNavigationService.canonical()` as notification→route dispatcher | `_dispatch` switch over `NotificationType` (`notification_navigation_service.dart:79-301`); used by both FCM tap and local-notification tap paths | Candidate; call-graph evidence |
| `S3Service` as upload-transport owner | Shared `ApiClient` + raw presigned-PUT `Dio` (`s3_service.dart:50-55`); KYC presign endpoint `POST /verification/documents/upload-url` | Candidate; code evidence |
| Firebase as identity-proof authority (bounded) | Google/email/phone sign-in repos → `exchangeFirebaseSession` (`user_api_datasource.dart:60-81` via `user_sync_service.dart:106-281`); restricted token for incomplete profile | Candidate; flow evidence |

---

## 6. Navigation and API architecture

### 6.1 Router authority — VERIFIED FACT

- `goRouterProvider = Provider<GoRouter>` (`core/src/router/app_router.dart:74-154`): `initialLocation: RoutePaths.splash` (`:103`), routes from `modulesManager.buildRoutes()` (`:104`), analytics observer (`:107`), `refreshListenable: GoRouterRefresh` (`:161-164`), `errorBuilder: RouterErrorPage` (`:109`, def `router_error_page.dart:1-126`), `redirect:` (`:110-152`).
- `RouterModulesManager` (`core/src/router/router_modules_manager.dart:19-68`): 15 modules — Onboarding, Auth, Home, Profile, Post, Chat, Auction, Order, Search, Report, Support, SavedItem, Seller, ForSale, Checkout.
- `AppRouter implements NavigationHandler` (`app_router.dart:585-695`); `navigationHandlerProvider → AppRouter()` (`core/navigation/navigation_provider.dart:13-15`); interface `core/navigation/navigation_handler.dart:11-70`. Home/marketplace tabs registered via `NavigationRegistryImpl.registerHomeTab/registerMarketplaceTab` (`main.dart:248-251`).

### 6.2 Routes — VERIFIED FACT (flat `GoRoute` list, no shell routes)

Onboarding `/splash /welcome /account-restricted`; auth `/auth/{sign-in,sign-up,forgot-password,complete-profile,verify-email}`; `/home`; profile `/profile /user/:userId /profile/{edit,personal-info,addresses} /settings… /settings/{verification,notifications,security[/sessions,/account],blocked-users,reports,post-trash,terms,privacy} /notifications`; chat `/chat /chat/new /chat/:conversationId /chat/direct/:userId`; post `/post/:postId /comment/post/:postId /create/post`; auction `/create/auction /my-bids /auction/:auctionId /seller/auctions…`; for-sale `/for-sale/:forSaleId /create/for-sale /seller/for-sale…`; seller `/seller/{dashboard,orders,earnings,analytics,performance,upgrade,renewal,shipping[/setup],bank-accounts,canonical-promotions[/create,/:contractId/queue],promotions/:contractId/analytics,discounts[/create,/:discountId/edit]}`; order `/orders /orders/:orderId`; search `/search[?q=&type=]`; report `/report[?type=&id=&title=]`; saved `/saved-items`; support `/support/tickets[/:ticketId] /help…`; checkout `/checkout/:forSaleId[?…] /payment-result/:orderId /payment-webview[?url=&orderId=&paymentMethodCode=]` (module `domains/commerce/transaction/checkout/presentation/checkout_router_module.dart:21-85`).

### 6.3 Navigation guards — VERIFIED FACT

- Sync block: syncing-with-backend and not on `/splash` → `/splash` (`:125-127`).
- Cold start: `ColdStartDeepLink.consume(...)` (`:133-139`; class `deep_link.dart:110-135`).
- Seller guard (`:142-148 → :378-488`): create market-action routes require `hasSellerProfile` (else `sellerUpgrade`) and `hasMarketAuthority` (else `sellerRenewal`); `/seller/upgrade*` always allowed; `/seller/renewal*` requires profile; workspace routes require profile; other `/seller/*` require market authority.
- Auth redirect (`:151 → :511-564 → :231-359`): unauthenticated allowlist = `/auth* /welcome /settings/{terms,privacy}` exact `/profile` + public prefixes `/home /for-sale/* /auction/* /search /post/* /user/*`, else → `/welcome`; authenticated on `/auth* /welcome /splash` → `/home`; `pendingEmailVerification` → `/auth/verify-email`; `requiresProfileCompletion` → `/auth/complete-profile`; `accountRestricted` → `/account-restricted`; `degraded` → null (stay). Test seams `:201-223,569-577`.
- Canonical URL ingress: `deep_link.dart:60-83` `resolveCanonicalPublicLocation` (strict `https://hishumi.com` + 2 segments → `/post|/for-sale|/auction|/user`); `/profile/:id` → `/user/:id` normalization with reserved segments (`app_router.dart:240-243,361-376`; `deep_link.dart:26-30`).

### 6.4 Deep links / notification navigation — VERIFIED FACT

- Android (`android/app/src/main/AndroidManifest.xml`): `hishumi://payment` (`:61`, payment callback), App Links `autoVerify` `https://hishumi.com` with `pathPrefix /auction /profile /post /for-sale` (`:73-78`), custom-scheme fallback `hishumi://` (`:86`), `MainActivity singleTop` (`:33-42`).
- iOS (`ios/Runner/Info.plist:62-74`): scheme `hishumi`; no `associated-domains`/`applinks` key found under `ios/`; no `*.entitlements` under `ios/` (only macOS); `AppDelegate.swift:1-27` GoogleMaps only, no deep-link override. No local `assetlinks` file in repo.
- Notification taps (FCM foreground/opened/initial + local-notification tap) all converge on `NotificationNavigationService.canonical().handleNotificationPayload` (`fcm_message_handler.dart:213-239`; `local_notification_service.dart:197-225`; dispatch `:79-301` over `NotificationType`); initializer `notification_initializer.dart:25-116` mounted in `app.dart:45`, driven by `authControllerProvider`.

### 6.5 HTTP client — VERIFIED FACT

- `ApiClient` (`core/api/api_client.dart:48`; `_createDio :52-96`): `BaseOptions` from `ApiConfig.baseUrl` + 10s timeouts + default headers (`:53-64`); `validateStatus: s<500 && s!=401` (`:62-63`) so 401 enters the refresh flow; interceptors in order `PerformanceInterceptor`, `AuthInterceptor` (`:78-80`), `DetailedLoggingInterceptor`, `ErrorInterceptor`, dev `LogInterceptor` (`:82-92`); verbs get/post/put/patch/delete + `uploadFile` (`:120-224`), all ownership-stamped (`_stampedOptions :98-115`, static `ownershipStamper :40`).
- `AuthInterceptor` (`core/api/interceptors/auth_interceptor.dart`): `onRequest :178-261` — `skipAuth` bypass, owner-less anonymous, stale-owner fail-closed, else `Bearer` HiShumi attach (no Firebase fallback); `onError :264-384` — 401-only, single-shot `hishumi_retry`, owned path via `ownedRefreshHandler` (installed by `AuthController :1203-1245`), legacy single-flight `_sharedRefresh` → `_doRefresh POST /auth/refresh` (`:409-579`), retry once, 401/403/404 → session-expiry signal else keep credentials.
- `ErrorInterceptor` (`core/api/interceptors/error_interceptor.dart:20-105`) parses the Go envelope `{success:false, error:{code,message,details,field_errors}}` → `ApiExceptionFactory.fromStatusCode/fromTransport` (`core/api/exceptions/api_exception.dart:175-314`); code vocabulary `core/api/api_error_codes.dart:1-355`.
- Endpoint calls live in per-domain datasources (e.g. `user_api_datasource.dart:60-81` exchange, `auth_api_datasource.dart:28-45,101-188` profile/refresh/sessions, `notification_api_datasource.dart:121-138` FCM token). No duplicate backend API client class found (`class .*ApiClient` search → only `ApiClient`).

---

## 7. State and persistence architecture

### 7.1 State management — VERIFIED FACT

- Riverpod throughout: `@riverpod` functions/classes + `*.g.dart` (e.g. `feed_notifier.dart:11-30`, `search_notifier.dart:18`, `marketplace_notifier.dart:6`, `chat_notifier.dart:47,793`); manual `NotifierProvider` (e.g. `commerceSearchProvider :476`, `presence_provider.dart:86-89`, `chat_providers.dart:39-43`); `Provider` for derived/auth status (`mentionResolverProvider`, `authenticatedUserProvider :15-21`, `goRouterProvider`, `realtimeCoordinatorProvider :445-449`).
- Auth root: `AuthController extends Notifier<AuthState>` (`auth_controller.dart:366`); `authControllerProvider = NotifierProvider<AuthController,AuthState>` (`:4241-4243`); `sessionBindingProvider` (`:4233-4238`); `authRepositoryProvider` (`:4250-4252`). Sealed `AuthState` (`auth_state.dart:30-174`): initial/loading/firebaseAuthenticated/syncingWithBackend/authenticated/unauthenticated/error/backendFailure/backendUnavailable/requiresProfileCompletion/accountRestricted/pendingEmailVerification.
- **OBSERVED CONNECTION** edges: `main._initServices` → `ProviderScope` overrides → feature `ref.watch(apiClientProvider)` (e.g. `notification_providers.dart:26,42`); `authControllerProvider` → `authenticatedUserProvider` → permission helpers/router-refresh (`auth_status_providers.dart:32-94`); `authControllerProvider` → `RealtimeCoordinator._onAuthState` (`:94-99,164-186`) → `webSocketServiceProvider`.
- `freezed` for state unions (e.g. `marketplace_state.dart:1-14`); DTOs via `json_serializable` (`feed_dto.dart:26`, `post_dto.dart:21`, `notification_api_models.dart:44`) with hand-written exceptions (`search_dto.dart:879`, `user_api_models.dart:26-165`).

### 7.2 Persistence — VERIFIED FACT

- Only `shared_preferences ^2.3.2` + `flutter_secure_storage ^10.0.0` (`pubspec.yaml:42-44`); no hive/isar/drift/objectbox imports in `lib/`; `sqflite_*` appears only transitively in `.flutter-plugins-dependencies`.
- Facade `shared/services/local_storage_service.dart` implements `core/src/interfaces/services/i_local_storage_service.dart`; `StorageKeys` (`:58-73`): secure `auth_token/refresh_token/restricted_token` (+`push_token`), prefs `user_preferences/theme_mode/language/last_sync_time/device_id/...`.
- Stored: tokens (secure, `:348-408`), settings (`theme_provider.dart:27`, `localization_provider.dart:9`, `locale_pending_store.dart`), last-known location (`location_service.dart:14-41`), creation intents (`creation_intent_store.dart:13`), blurhash cache (30-day expiry, 500-entry cap, oldest-100 eviction — `blurhash_cache_service.dart:12-15,154-175`). Corrupt intent store is dropped, never repaired (`:28-31`); profile edit invalidates canonical caches (`edit_profile_save_handler.dart:28`); previews marked stale-never-truth (`attachment.dart:165,178`).
- Offline: no offline-first queue; geography documents no offline fallback (`geography_api_service.dart:5`, `wilayah_provider_simple.dart:4`); only stale-guards + no-connection copy (`app_en.arb:1811`).

---

## 8. Notifications and realtime architecture

### 8.1 Push (FCM) — VERIFIED FACT

- `FcmService(messaging: FirebaseMessaging.instance, …)` built in `main.dart:208-214`; `initialize(userId)` (`fcm_service.dart:73-111`: permission → token → listeners); `cleanup(userId)` (`:140-163`: delete token + dispose); topic subscribe/unsubscribe (`:114-129`).
- Token binding: `notification_api_datasource.dart:121-138` (`POST /notifications/fcm-token`, `DELETE …?device_id`); manager `fcm_token_manager.dart` — `getToken :93-99`, retry max 2 (`:43,120-176`), refresh listener re-registers new then deletes old (`:208-262`), delete with 5s timeout (`:47,271-310`), permission request (`:313-341`).
- Handlers (`fcm_message_handler.dart`): foreground `onMessage → _handleForegroundMessage` (banner, suppress check `:61-108`); `onMessageOpenedApp → _handleMessageTap` (`:46-51,213-219`); terminated `getInitialMessage` (`:54-57`); background handler is a top-level no-op (`:252-255`).
- Lifecycle owner `notification_initializer.dart:25-116` (mounted `app.dart:45`): listens `authControllerProvider` (`:94-101`), init on authenticated, cleanup on logout; FCM providers throw unless overridden (`notification_providers.dart:56-71`).

### 8.2 Local + in-app — VERIFIED FACT

- `LocalNotificationService` (`local_notification_service.dart:13-194`): Android `@mipmap/ic_launcher` + iOS alert/badge/sound, tap → `NotificationNavigationService.handleNotificationPayload` (`:197-225`); `showWithImage`, cancel APIs. Foreground FCM path uses `InAppBannerService.show` (`fcm_message_handler.dart:91`), not the local plugin (no production callers of `LocalNotificationService.show` found besides the service).

### 8.3 WebSocket realtime — VERIFIED FACT

- `WebSocketService({baseUrl})` (`core/websocket/websocket_service.dart:47`, base `ApiConfig.wsUrl`): `connect(authToken)` — `IOWebSocketChannel.connect` with `Authorization: Bearer` (`:98-101`), `await ready` (`:115`), generation race abort (`:119-130`), 30s ping (`:45,138-140`); `disconnect` keeps streams for the coordinator (`:346-364`); `dispose` closes them (`:370-389`); `setHiShumiTokenProvider` (`:58-60`); reconnect = error → disconnect → `_scheduleReconnect` with 5/10/20/30s cap (`:198-277`), fresh token via provider; `reconnectNow` (`:283-306`) is the foreground-resume entry.
- Sole owner `RealtimeCoordinator` (`core/realtime/realtime_coordinator.dart:92-251`): listens `authControllerProvider`, installs token provider + `reconnectNow`, subscribes `socket.messages/connectionState`; event set `RealtimeEventType` (`:52-86`: notification/chat/order/auction/presence/post-engagement/graph); validate → dedupe → dispatch (`:300-374`) into REST re-reads (`reconcileNotificationState`, `applyChatRealtimeEvent`, `reconcileOrderState`, `reconcileAuction*`, `presenceProvider.applyRealtimeEvent`, `reconcilePostEngagement`, `reconcileFollowState`). App root watches once (`app.dart:17`); resume via `SessionLifecycleObserver` (`:132-143`).

---

## 9. Dependency map

### 9.1 External packages (direct, `pubspec.yaml`) — VERIFIED FACT

Firebase (core/auth/messaging/analytics/crashlytics/performance) + `google_sign_in`; `flutter_riverpod` + `riverpod` + `riverpod_annotation`; `dio` + `web_socket_channel` + `http`; `webview_flutter` (payment); `shared_preferences` + `flutter_secure_storage`; `go_router`; UI (`cached_network_image`, camera/image/file pickers, video_player/chewie, emoji_picker, blurhash, visibility_detector, local_notifications, fl_chart); utils (`intl`, `timezone`, `get_it` (unused at runtime), `logger`/`logging`, `meta`, `uuid`, `equatable`, `json_annotation`, `freezed_annotation`, asset pickers, geolocator/geocoding, maps/places, contacts, share/url_launcher, csv/pdf/path_provider, qr/mobile_scanner/printing). Dev: `flutter_test`, `integration_test`, `fake_async`, `flutter_lints`, `mockito` (no generated mocks found), `build_runner`, `json_serializable`, `freezed`, `riverpod_generator`, `flutter_launcher_icons`.

### 9.2 Internal direction — OBSERVED CONNECTION

`presentation` → `domain` (entities/repositories) ← `data` (dto/mappers/remote-impl via `ApiClient`); `core/` owns cross-cutting (api, router, realtime, session, observability); `shared/` owns design system + creation pipeline + projections; `features/` composes domains for tabs. `serverboot`-style central wiring does not exist; composition happens in `main._initServices` + `RouterModulesManager` + provider graph. Cross-feature imports flow through `shared/` providers and `core/` services (e.g. permission helpers read `authenticatedUserProvider`; search mentions resolve across domains).

### 9.3 Circular dependencies — NOT YET UNDERSTOOD

Circular dependencies were not specifically inventoried during this mapping. No conclusion is made about their presence or absence.

---

## 10. Test architecture

- **VERIFIED FACT:** 873 `test/*.dart` files mirroring `lib/` (`contracts/`, `core/*`, `domains/*`, `features/*`, `shared/*`) + `fixtures/` (single file `payment_wire_contract.json`) + `support/` (8 census/gate helpers: `catalog_census`, `theme_authority_gate`, `geometry_authority_gate`, `queued_image_http_client`, `ui/non_ui/wrong_layer_copy_census`, `id_catalog_language_census`) + `flutter_test_config.dart`.
- No top-level `integration_test/` dir despite the dev-dep; HTTP-level coverage lives as `*_integration_test.dart` under `test/` (e.g. `test/core/api/commerce_restriction_http_integration_test.dart`, `commerce_promotion_wire_integration_test.dart`).
- `test/contracts/`: 15 boundary/authority contracts (`domain_boundary`, `file_authority`, `firebase_identity`, `payment_status_authority`, `s3_upload_result`, `app_links_manifest`, …). L10n ratchet tests per area (`*_l10n_contract_test.dart` + `*_baseline.txt`).
- Doubles are hand-written fakes/contract harnesses; `mockito` declared but no generated mocks found; golden-adjacent `shared/(failures|goldens)` dirs exist but image-assert enumeration was not performed (NOT YET UNDERSTOOD at assertion-depth level).
- No test execution performed (read-only discipline). Coverage quality claims are explicitly not made.

---

## 11. Configuration and build infrastructure

- **VERIFIED FACT:** Android (`android/app/build.gradle.kts`): `namespace/applicationId="com.hishumi.app"`, no product flavors, `debug` suffix `.dev`, signing via local `debug.keystore`, `MAPS_API_KEY` from `local.properties` → manifest placeholder (CI fallback), plugins google-services/crashlytics/firebase-perf + desugaring.
- Android manifest permissions: `CAMERA`, `READ/WRITE_EXTERNAL_STORAGE(maxSdk32)`, `READ_MEDIA_IMAGES/VIDEO`, `INTERNET`, `ACCESS_FINE/COARSE_LOCATION`, `READ_CONTACTS`.
- iOS (`ios/Runner/Info.plist`): `CFBundleName/Display=HiShumi`, bundle id from Xcode project, `GMSApiKey=$(GMS_API_KEY)`, URL scheme `hishumi`, usage strings `NSContacts/NSLocationWhenInUse/NSCamera`.
- Flavors/env injection: build-mode-derived `EnvConfig` + `--dart-define=API_BASE_URL/API_WS_URL`; no Gradle/Xcode flavors; secrets never committed (local.properties / env placeholders).
- CI: `.github/workflows/guardrail.yml` (structure guard + backend gate; mobile not built there); no mobile-specific workflow under `apps/mobile`; local scripts in `tool/` (l10n).
- Assets: `assets/images/` (3 wired pngs) + `assets/fonts/inter/` (4 weights); launcher icons via `flutter_launcher_icons` config in pubspec.

---

## 12. Important cross-feature connections

All OBSERVED CONNECTION with source refs:

1. **Auth → API client → protected feature:** `AuthController` installs stamper/validator/refresh handler on `ApiClient`/`AuthInterceptor` (`auth_controller.dart:1203-1245`); every domain datasource calls through `ApiClient` with ownership stamps; 401 → single retry → session-expiry signal.
2. **Seller activation → capability → marketplace action:** `seller_upgrade_config`/seller profile state → router seller guard (`app_router.dart:378-488`) redirects create/market routes to `sellerUpgrade`/`sellerRenewal`; `PermissionHelper.canAccessSellerFeatures` (= `hasMarketAuthority`) gates UI (`permission_helper.dart:65-69`).
3. **For Sale → negotiation/chat → order:** for-sale detail → chat room (`chat/direct/:userId`, `link-order`) → `ShippingQuoteHandler`/negotiation → checkout (`/checkout/:forSaleId?...`) → order (`/orders/:orderId`) → payment WebView (`/payment-webview`) → result (`/payment-result/:orderId`).
4. **Auction → bidding → order/payment:** auction detail → bid preflight/place → `my-bids` → settlement flows mirror the checkout path (full per-screen trace NOT YET UNDERSTOOD).
5. **Notification → deep link/navigation:** any push/local tap → `NotificationNavigationService._dispatch` → canonical route (chat/order/auction/post/profile/earnings/ticket/promotions).
6. **Feature state → repository/API → UI:** notifiers (feed/search/marketplace/chat) → repository impls → `ApiClient` → DTOs → entities → widgets; realtime events reconcile by re-reading REST (never raw WS state).

---

## 13. Areas not yet understood

1. Per-screen guard interplay for auction settlement and payment retry edge paths (route list verified; full tap-through traces not walked).
2. `NavigationRegistryImpl` tab contracts beyond home/marketplace registration (other tabs registered elsewhere or NOT YET UNDERSTOOD).
3. `FeatureFlags` full surface beyond `useGoBackend/admin/printConfigSummary` (file not read in full).
4. Assertion depth of widget/golden-adjacent tests (file presence verified; assertion quality not reviewed).
5. `tool/` scripts' exact role in CI vs local use (l10n census/report + TSVs observed; invocation points not traced).
6. iOS Universal Links / Android `assetlinks.json` hosting status (no in-repo artifacts; external hosting not verified — NOT YET UNDERSTOOD, not assumed absent).
7. Web/desktop platform support surface (`firebase_options.web`, `video_player_web`, windows icons exist; no route/platform-guard audit performed).
8. Exact FCM payload contract (field names/types) between backend and `NotificationType` dispatch (consumer side verified; producer contract not cross-checked line-by-line).

---

## 14. Evidence references

- Bootstrap/runtime: `lib/main.dart:35-36,60-102,112-116,118-261`; `lib/app.dart:1-64`; `lib/firebase_options.dart:1-65`; `lib/core/config/env_config.dart:22-60,125-135`; `lib/core/api/config/api_config.dart:44-131`; `lib/core/observability/crash_reporting.dart:25-60`; `lib/core/observability/performance_monitor.dart:23-32`; `lib/core/session/session_lifecycle_observer.dart:21-143`; `lib/core/providers/core_providers.dart:88-183`; `lib/core/src/config/google_config.dart:21`.
- Navigation: `lib/core/src/router/{app_router.dart:17-695,router_modules_manager.dart:19-68,route_paths.dart:1-295,deep_link.dart:1-135,router_error_page.dart:1-126,modules/*.dart}`; `lib/core/navigation/{navigation_handler.dart:11-70,navigation_provider.dart:13-15}`; `domains/commerce/transaction/checkout/presentation/checkout_router_module.dart:21-85`; `android/app/src/main/AndroidManifest.xml:33-115`; `ios/Runner/Info.plist:62-74`; `ios/Runner/AppDelegate.swift:1-27`.
- State/API/auth: `lib/core/api/{api_client.dart:40-268,api_error_codes.dart:1-355,api_failure.dart,config/api_config.dart,exceptions/api_exception.dart:134-314,interceptors/auth_interceptor.dart:32-579,interceptors/error_interceptor.dart:11-105}`; `domains/user/identity/authentication/presentation/providers/{auth_controller.dart:388-4243,auth_state.dart:11-174,interceptor_refresh_handler.dart}`; `domains/user/identity/authentication/data/repositories/auth_google_repository.dart:24-125`; `domains/user/profile/data/{datasources/user_api_datasource.dart:60-81,services/user_sync_service.dart:106-281,services/phone_verification_service.dart:135-237}`; `domains/user/identity/authentication/data/datasources/auth_api_datasource.dart:28-188`; `core/src/interfaces/services/i_local_storage_service.dart:58-73`; `shared/services/local_storage_service.dart:348-423`; `core/src/auth/{app_role.dart,permission_helper.dart:47-224}`; `shared/domain/entities/resource_projection.dart:102-174`; `shared/providers/{authenticated_account_provider.dart:15-21,auth_status_providers.dart:32-94}`.
- Notifications/realtime: `domains/system/notification/{services/fcm_service.dart:27-170,services/fcm_message_handler.dart:33-255,services/fcm_token_manager.dart:43-341,services/local_notification_service.dart:13-225,services/notification_navigation_service.dart:37-301,services/in_app_banner_service.dart,services/notification_trigger_impl.dart,data/datasources/notification_api_datasource.dart:121-138,data/datasources/notification_remote_datasource.dart:39-118,data/notification_providers.dart:26-71,presentation/widgets/notification_initializer.dart:25-116}`; `core/messaging/fcm_service_impl.dart:80`; `core/websocket/websocket_service.dart:20-389`; `core/realtime/realtime_coordinator.dart:52-449`; `core/src/providers/presence_provider.dart:9-89`.
- Features/persistence: `lib/{domains,features,shared,core}/` trees (see §2/§4); `shared/creation/{creation_lifecycle.dart:1028,creation_intent_store.dart:13-31}`; `shared/services/{local_storage_service.dart,location_service.dart:14-41,geography_api_service.dart:5}`; `shared/providers/wilayah_provider_simple.dart`; `core/services/{s3_service.dart:40-70,blurhash_cache_service.dart:12-175}`; `core/src/{theme/theme_provider.dart:27,localization/localization_provider.dart:9,localization/locale_pending_store.dart}`.
- Tests/build: `test/` tree (873 files), `test/contracts/` (15), `test/support/` (8), `test/fixtures/payment_wire_contract.json`, `test/flutter_test_config.dart`; `pubspec.yaml:1-150`; `android/app/{build.gradle.kts,src/main/AndroidManifest.xml}`; `ios/Runner/Info.plist`; `l10n.yaml:15-19`; `tool/`; `.github/workflows/guardrail.yml`; `.flutter-plugins-dependencies`.
- Counts/commands (read-only): `lib/` 1072 `.dart`, `test/` 873 `.dart`; `GetIt` search in `lib/` → zero matches; `class .*ApiClient` → only `ApiClient`; `Dio(`/`BaseOptions(` construction → `api_client.dart` (+ documented raw `Dio()` in `s3_service.dart:55`).

# Phase 0.2 — Domain Boundary Mapping: Identity & Access (Task 01)

> **Status:** Read-only factual mapping. Dokumen ini mencatat implementasi Identity & Access yang ada pada repository saat ini, memisahkan fakta, interpretasi, dan pertanyaan terbuka. Dokumen ini tidak menilai kualitas desain, tidak menetapkan business rule baru, dan tidak mengusulkan target architecture.

---

## 1. Scope dan Metode Pemeriksaan

### 1.1 Repository state

**FAKTA (CONFIRMED):**
- Branch: `main`
- HEAD: `3c12aeefb4cee408a65d28eff5f64aa173267f01` (`Consolidate KYC and bank account convergence`, 2026-12-18 09:15:40 +0700)
- Tracked working tree bersih. Satu-satunya item untracked sebelum tugas ini adalah `docs/architecture/` yang berisi laporan Phase 0.1 (`docs/architecture/archive/discovery/PHASE_0_1_FACTUAL_BASELINE.md`).
- Tidak ada perubahan source code, migration, konfigurasi, database, atau Git state yang dilakukan pada tugas ini. Satu-satunya file yang dibuat: `docs/architecture/archive/discovery/PHASE_0_2_IDENTITY_ACCESS_BOUNDARY.md`.

### 1.2 Metode

**FAKTA (CONFIRMED):**
- Pemeriksaan statis terhadap file Go backend, route registration, migration SQL, kode Flutter mobile, kode React admin, kode Next.js website, serta wiring dependency di `backend/internal/serverboot/dependencies.go`.
- Pencarian referensi lintas file dilakukan dengan pembacaan source dan grep/select-string statis.
- Tidak ada build, test, migration, seed, query database, atau akses runtime lain yang dijalankan. Database aktif tidak diperiksa; seluruh temuan database di dokumen ini berasal dari source migration yang committed.

### 1.3 Label yang digunakan

- **FAKTA (CONFIRMED)** — langsung terlihat di committed source/manifest.
- **PARTIALLY CONFIRMED** — ada bukti source, tetapi pemakaian end-to-end/runtime tidak diverifikasi.
- **UNVERIFIED** — tidak dapat dipastikan dari source/audit ini.
- **INTERPRETASI** — pembacaan struktur/keterkaitan berdasarkan fakta, tanpa klaim normatif.
- **PERTANYAAN TERBUKA** — pertanyaan yang membutuhkan keputusan/klarifikasi owner; bukan rekomendasi.

---

## 2. Komponen Backend

### 2.1 `internal/identity/auth`

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| Refresh session entity | `backend/internal/identity/auth/entity/refresh_session.go:1-130` | Model `RefreshSession`: `ID`, `UserID`, `FamilyID`, `JTI`, `TokenHash` (SHA-256 hex, raw token tidak disimpan), `Status` (`active`, `consumed`, `revoked`, `reused`), `IssuedAt`, `ExpiresAt`, `ConsumedAt`, `RevokedAt`, `ReuseDetectedAt`, `ReplacedByJTI`, `FCMTokenID`, device metadata, `IPHash`, `UserAgent`, timestamps. Constructor memvalidasi non-nil UUID, token hash 64 hex, expiry future (`:91-130`). |
| Token service | `backend/internal/identity/auth/application/token_service.go:1-302` | Generate/validasi JWT HS256: access token (`token_type=access`, `token_use=access`, expiry `JWT_EXPIRATION` konfigurasi), refresh token (`token_type=refresh`, `token_use=refresh`, expiry 30 hari, `jti` + `family_id`), restricted completion token (`token_use=identity_completion`, `scope=identity.complete`, expiry 15 menit) (`:14-30, 97-224`). Komentar menyatakan claim `roles` di JWT hanya informasional; authority diambil dari PostgreSQL per request (`:32-48, 64-74`). `ValidateToken` memeriksa signing method HS256 (`:226-246`); `ValidateAccessToken`, `ValidateRefreshToken`, `ValidateRestrictedCompletionToken` (`:248-302`). |
| Logout/session service | `backend/internal/identity/auth/application/logout_current_session_service.go:1-797` | `LogoutCurrentSession` (validasi refresh token, cocokkan user, cari session by token hash, revoke family, evict realtime socket, best-effort deactivate FCM token) (`:251-416`); `LogoutAllSessions` (revoke semua session user, evict user, deactivate semua FCM token) (`:418-498`); `ListActiveSessions` (dedupe per `family_id`, enrich data FCM token) (`:565-666`); `RevokeSessionFamily` (`:668-761`). Service bergantung pada interface `SessionEvictor` (`:203-211`) dan `logoutFCMTokenRepository` (`:138-144`). |
| Session repository | `backend/internal/identity/auth/infrastructure/repository/refresh_session_repository.go:1-432` | Akses tabel `auth_refresh_sessions`: `HashRefreshToken` SHA-256 (`:26-38`), `Create` (`:56-92`), `FindActiveByTokenHash` (`:100-125`), `FindByTokenHash` (`:127-153`), `ConsumeAndReplace` atomik consume+insert (`:155-192`), `MarkReusedAndRevokeFamily` (`:194-227`), `RevokeByJTI` (`:229-250`), `RevokeFamily`/`RevokeFamilyCount` (`:252-287`), `RevokeAllForUser`/`RevokeAllForUserCount` (`:289-326`), `ListActiveByUser` (`:328-364`), `DeleteExpired` (`:366-379`). |
| Auth HTTP handler | `backend/internal/identity/auth/delivery/http/auth_handler.go:1-1400+` | `FirebaseExchange` (`:150-517`): verifikasi Firebase ID token (`:183-206`), transaction dengan advisory lock email (`:214-231, 693-705`), lookup/create/link user (`:233-375`), terms acceptance (`:376-424`), restricted token bila username belum ada (`:433-456`), token pair + create refresh session row (`:458-516`). `RefreshToken` (`:840-1000`): validasi JWT, transaction lookup session, deteksi reuse → revoke family + evict (`:886-910`), lock `users` row `FOR UPDATE` (`:924-931`), cek status akun/role (`:941-952`), rotate token/session atomik (`:954-986`). `CompleteProfile` (`:1004-1161`): validasi restricted token, update `user_profiles.username`, buat full session (`:1082-1158`). `AcceptTerms` (`:1170-1230`), `Logout` (`:1237-1275`), `LogoutAll` (`:1282-1315`), `ListSessions` (`:1321-1344`), `RevokeSession` (`:1350-1386`). Handler juga berisi SQL langsung untuk `platform_configs`, `terms_acceptances`, `users`, `user_profiles` (`:99-146, 561-577, 677-707, 724-791, 1082-1086`). |
| Auth DTO | `backend/internal/identity/auth/delivery/http/dto/auth_dto.go:1-103` | Request/response exchange (`firebase_id_token`, optional `username`, optional `terms_accepted_version`), complete-profile, refresh, logout (`refresh_token` + optional `fcm_token`, `device_id`), logout-all (`deactivate_fcm_tokens`), responses session/incomplete/full. |
| Role checker | `backend/internal/identity/auth/role_checker.go:1-86`; `role_checker_db.go:1-394` | Interface `RoleChecker`: `IsAdmin`, `HasActiveSellerCapability`, `IsSeller` (`role_checker.go:43-50`). Implementasi DB: `IsAdmin` membaca `users.role == admin` (`role_checker_db.go:42-50`); seller capability menggabungkan account status, `seller_profiles`, dan `seller_subscriptions` window (`:56-106, 169-232`); seller identity hanya keberadaan `seller_subscriptions` (`:247-268`); `SetRole` validasi `{user,admin}`, larang self-escalation, update `users.role` + audit + invariant full-access admin dalam tx (`:310-383`); `GetRole` (`:385-393`). |
| Account status checker | `backend/internal/identity/auth/account_status_checker.go:1-219` | `AccountStatusChecker` interface (`:14-27`); implementasi DB membaca `users.account_status, deleted_at` (`:43-117`), klasifikasi `ErrAccountSuspended/Banned/Inactive/Removed`, `GetStatus` (`:130-145`), `IsBanned` (`:147-168`), `EnsureActiveForOrderAction` (`:170-203`). SystemCallerID bypass di `EnsureActive*` (`:44-47, 83-86`). |

**FAKTA penting tentang account creation dan persistence di auth:**
- `auth_handler.createUser` menjalankan `INSERT INTO users` dan `INSERT INTO user_profiles` langsung dari handler (`auth_handler.go:534-579, 561, 573`).
- `auth_handler.bindFirebaseIdentity` dan `syncEmailVerifiedSnapshot` menjalankan `UPDATE users` (`auth_handler.go:724-743`).
- `auth_handler.applyRegistrationUsername` menjalankan `UPDATE user_profiles` (`auth_handler.go:765-796`).
- `CompleteProfile` juga menjalankan `UPDATE user_profiles` langsung (`auth_handler.go:1082-1086`).
- `FirebaseExchange` membaca `platform_configs` dan menulis `terms_acceptances` langsung (`auth_handler.go:99-146, 388-424`).

### 2.2 `internal/identity/user`

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| Entity User/Profile | `backend/internal/identity/user/domain/entity/user.go:1-92`; `user_profile.go:1-105`; `locale.go`, `phone.go` | `User` memetakan `users` (ID, FirebaseUID nullable, Email, Phone, verified flags/timestamps, AccountStatus, created/updated/deleted); `IsActive` mengecek `account_status == active && deleted_at == nil` (`user.go:29-32`). `UserPublicInfo` membawa lifecycle mentah + fields publik (`user.go:44-79`). `UserProfile` memetakan `user_profiles` termasuk `IsVerified` (`user_profile.go:9-43`); `UpdateProfileInput` sengaja tidak memuat `preferred_lang` (`:90-105`). |
| Profile service | `backend/internal/identity/user/application/user_profile_service.go:1-760+` | `RefreshVerificationSnapshot` menyinkronkan status phone/email dari Firebase ke `users` (`:174-276`); `SelfDeleteAccount` soft-delete user, revoke semua refresh session, insert outbox `user.deleted`, evict realtime user, dalam tx yang sama (`:278-327`); `GetPublicProfile` komposisi user + seller state + lifecycle coarsening + KYC public projection (`:329-497`); `GetMyProfile` komposisi user/profile/roles/seller state + commerce restriction (`:498-543`); `getSellerState` membaca `sellerRepo` dan `subscriptionRepo` serta menghitung `HasMarketAuthority` via `capability.CanonicalMarketAuthorityVerdict` (`:544-627`); `readCommerceRestriction` membaca `commercegov` di tx terpisah (`:629-673`); DTO conversion (`:675+`). Service menerima `sellerRepo`, `subscriptionRepo`, `commerceGovRepo`, `outboxRepo`, `firebaseClient`, `refreshSessionRepo` (`:98-130`). |
| User repository interface | `backend/internal/identity/user/repository/user_repository.go:1-190+` | Komentar interface menyatakan "SINGLE SOURCE OF TRUTH for all user-related data access. NO direct SQL access to users/user_profiles should exist outside this repository" (`:5-7`). Methods: get user by ID/for update/FirebaseUID/email/multiple; get profile/public info/multiple/my profile; Create/Update/SoftDelete; UpdateProfile, SyncPreferredLangIfNull, UpdatePreferredLangCAS; GetRoles/HasRole; GetUsername/IsUsernameTaken. |
| User repository impl | `backend/internal/identity/user/infrastructure/repository/user_repository_impl.go` | SQL pada `users` dan `user_profiles` (contoh `FROM users` `:61,97,133,168,204`; `FROM user_profiles` `:271`; `INSERT INTO users` `:520`; `UPDATE users` `:551,574`; `UPDATE user_profiles` `:646`; insert/update profile `:736,780,823,843,889`; role query `SELECT role FROM users` `:907-923`; counts from `user_follows` `:932-949`; username queries `:962-976`). `GetPublicInfo` join `users`+`user_profiles` dan hitung `GetFollowersCount/GetFollowingCount` dari `user_follows` (`:332-430`); komentar eksplisit role bukan authority seller (`:410-419`). |
| User HTTP handler | `backend/internal/identity/user/delivery/http/user_handler.go:1-700+` | Methods: `GetPublicUser` (`:94`), `GetMyProfile` (`:146`), `UpdateMyProfile` (`:168`), `SyncMyProfileLocale` (`:482`), `RefreshMyVerification` (`:575`), `DeleteMyAccount` (`:621`). Update profile memvalidasi username immutable (`:218-247`), phone change clears verification (`:269-281`), avatar/cover reference validation via mediaresolve (`:283-319`), transaction + repo update (`:368`). Public profile mengecek block via `internal/pkg/blockcheck` (`:111-123`). |
| DTO/projection | `backend/internal/identity/user/delivery/http/dto/user_response.go`; `application/public_profile_identity_projection.go:1-60`; `application/user_public_origin.go` | Public card identity projection + lifecycle redaction (`public_profile_identity_projection.go:8-60`); DTO memakai `publiccard` types (`user_response.go:7`). |
| Username domain | `backend/internal/identity/username/validation.go:1-80` | `Normalize` lower/trim; `ValidateFormat` min 3 max 30 regex `^[a-z0-9_]+$`; reserved list (`admin, api, root, system, www, mail, ftp, localhost, test, demo, support, help, info, billing, sales, marketing, labuda, hishumi, shona`). |

### 2.3 `internal/identity/address`

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| Address entity | `backend/internal/identity/address/entity/address.go:1-160+`; `public_origin.go:1-90` | Address milik akun (bukan role/address purpose); fields lokasi Indonesia, koordinat, `IsMapLocationShared`, notes, flags `IsPrimary`/`IsAvailableForCheckout`; komentar menyatakan tidak ada recipient/phone di address (`address.go:11-38`), max limit & primary deletion errors (`:100-150`). Public origin summary/redaction + `BuildPublicMapLocation` (`public_origin.go:11-77`). |
| Address service | `backend/internal/identity/address/application/address_service.go:1-710+` | `CreateAddress` (`:145`), `GetAddress` (`:243`), `ListUserAddresses` (`:270`), `UpdateAddress` (`:292`), `DeleteAddress` (`:387`), `SetPrimary` (`:444`), `resolveGeography` (`:495`), `reconcile` primary invariant (`:519`), `enforceSingleAddressRule` (`:572`), checkout helpers (`:621+`). Imports `commerce/forsale/application` + repository (`:10-11`) dan memanggil `forSaleApp.HealDeferredListings` setelah mutasi address (`:223-232, 362-369, 425-432, 482-489`). Memvalidasi geography via `platform/geography` (`:15, 42-55, 495-509`). |
| Address repository | `backend/internal/identity/address/infrastructure/repository/address_repository_impl.go:1-430+` | SQL seluruhnya pada `addresses` (`:41,93,154,198,254,276,299,321,366,381,400,421`); repository interface `address/repository/address_repository.go`; `public_origin.go`. |
| Address handler | `backend/internal/identity/address/delivery/http/address_handler.go:1-530+` | Methods `CreateAddress` (`:181`), `ListAddresses` (`:231`), `GetPrimary` (`:267`), `GetCount` (`:300`), `GetAddress` (`:330`), `UpdateAddress` (`:364`), `DeleteAddress` (`:462`), `SetPrimary` (`:498`). |

### 2.4 `internal/platform/capability` (authorization/capability core)

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| Capability constants/catalog | `backend/internal/platform/capability/capability.go`; `catalog.go:1-160+`; `full_access.go:1-75`; `market_authority.go:1-80` | String capability dengan format `{cluster}.{resource}.{action}` (contoh `finance.withdraw.read`, `governance.user.*`, `governance.role.assign`, `governance.capability.assign`, `seller.verification.review`, dll); catalog diturunkan dari canonical universe (`catalog.go`); full-access admin = `users.role == "admin"` AND active capabilities cover entire canonical universe (`full_access.go:44-72`); canonical seller market verdict = account active AND seller_profiles exists AND active in-window subscription (`market_authority.go:26-38`). |
| Capability entity | `backend/internal/platform/capability/entity/user_capability.go:1-130`; `actor.go:1-220+` | `UserCapability` fields `ID/UserID/Capability/GrantedBy/GrantedAt/RevokedAt` + active/revoke helpers. `Actor`: `ID`, `Role`, `Capabilities`, `EmailVerified`, `IsIdentityComplete`, `AccountStatus`, `SellerStatus`; `IsAdmin()` cek role; `CanCheckout()` cek active + email verified + identity complete; `IsSellerReady()` cek active + SellerStatus active; `AdminRole = "admin"` (`:20-88, 140-220`). |
| Capability repository | `backend/internal/platform/capability/repository/capability_repository.go:1-120`; `infrastructure/repository/capability_repository_impl.go:1-460+` | Interface `CapabilityRepository`: Create/GetByID/GetActiveCapability/ListActiveCapabilities/Revoke/HasCapability/HasAnyCapability/CountActiveCapabilities/ListUsersByCapability/CreateGrant/RevokeGuarded/GetUserRole. Impl query `user_capabilities` selecting `id,user_id,capability,granted_by,granted_at,revoked_at` (`:101-170, 180-210, 250+`); active check **hanya** `revoked_at IS NULL` (`:314-364`); `RevokeGuarded` serializes invariant (`:250+`). Entity/repo source tidak mereferensikan kolom `resource_id`/`expires_at` (lihat §3). |
| Capability service/handler | `backend/internal/platform/capability/application/capability_service.go:1-400+`; `delivery/http/capability_handler.go:1-220+` | Service list catalog (`:94-115`), `GetUserAuthoritySummary` (role + active caps + derived `FullAccess`/missing) (`:138-175`), `GetUserCapabilities`, `HasCapability`, `AssignCapability` (validate capability, authority check caller has `governance.capability.assign`, self-grant forbidden, duplicate check, create grant, audit) (`:180-280+`), `RevokeCapability` guarded. Handler endpoints: `ListCapabilities`, `GetUserCapabilities`, `AssignCapability`, `RevokeCapability` (`capability_handler.go:53-218`). |
| Actor resolution | `backend/internal/platform/capability/infrastructure/actor_resolver.go:1-130`; `role_querier_adapter.go:1-155` | `ActorResolverImpl.ResolveActor` memuat state user (role, account status, email verified, identity complete, seller status) + active capabilities (`actor_resolver.go:63-130`). `UserStateQuerierAdapter.GetUserState` single SQL query joining `users`, `user_profiles`, `seller_subscriptions` (lateral active window + any subscription), `seller_profiles` (lateral existence) (`role_querier_adapter.go:47-120`); menghitung `sellerStatus` active/expired via canonical predicate (`:122-145`). |
| Shared authorization middleware | `backend/internal/middleware/capability_middleware.go:1-260+`; `actor_context.go:1-250+` | `RequireCapability`/`RequireAnyCapability`/`RequireActor`/`WithCapabilityCheck` membaca `Actor` dari context, tanpa fallback role (`capability_middleware.go:47-190`). `ActorContextInject` mengekstrak `user_id`, resolve Actor, inject ke request context; jika resolve gagal, request tetap diteruskan tanpa actor (komentar eksplisit) (`actor_context.go:59-139`). |
| Bootstrap | `backend/internal/platform/capability/bootstrap_service.go:1-200`; `backend/internal/platform/bootstrap/service.go:1-280`; `backend/cmd/bootstrap-admin/main.go:1-140` | `BootstrapService.AssignInitialCapabilities` idempotent grant (`bootstrap_service.go:80-150`). `platform/bootstrap.Service` mencari user existing active non-deleted verified email, mengunci row, set `users.role='admin'`, assign seluruh canonical capabilities, audit, invariant (`bootstrap/service.go:38-283`). CLI `bootstrap-admin` flags `--user-id`/`--email`/`--dry-run` (`main.go:20-130`). |
| Capability invariant | `backend/internal/platform/capability/invariant/invariant.go:1-130` | Advisory lock (`pg_advisory_xact_lock`) + `Count` active full-access admins (query `users` join `unnest(AllCapabilityStrings())` against `user_capabilities` active) + `Verify` minimal 1 (`:40-116`). |

### 2.5 `internal/platform/admin` (identity-related portion)

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| Admin service | `backend/internal/platform/admin/application/admin_service.go:1-450+` | `ListUsers`, `GetUserDetails` (`:63-105`); `SuspendUser` capability `governance.user.suspend`, `UpdateUserStatusGuarded(..., "suspended")`, audit (`:111-158`); `ActivateUser` capability `governance.user.activate`, reject banned, `UpdateUserStatus(..., "active")`, audit (`:161-207`); `BanUser` prevent self-ban, capability `governance.user.ban`, guarded status `banned`, audit, insert outbox `user.banned` (`:214-300`); `UnbanUser` capability `governance.user.unban`, only banned, set active, audit (`:332-398`). |
| Admin repository | `backend/internal/platform/admin/infrastructure/repository/admin_repository_impl.go:1-760+` | `ListUsers`/`CountUsers` join `users`+`user_profiles` (`:27-190`); `GetUserDetails` join `users`, `user_profiles`, `user_verifications`, `financial_accounts`, `seller_reputation_state` (`:198-330`); `GetUserStatus`/`UpdateUserStatus` update `users.account_status` (`:335-389`); `UpdateUserStatusGuarded` lock+update+invariant verify (`:394-410`); dashboard/audit queries (`:417+`). |
| Admin handler | `backend/internal/platform/admin/delivery/http/admin_handler.go:1-620+` | `GetAdminMe` (`:203-242`), `ListUsers` (`:285+`), `GetUserDetails` (`:373+`), `SuspendUser` (`:429+`), `ActivateUser` (`:476+`), `BanUser` (`:508+`), `UnbanUser` (`:559+`); capability endpoints in separate `capability_handler.go`. |
| Role handler | `backend/internal/platform/admin/delivery/http/role_handler.go:1-150` | `SetRole` handler memeriksa `governance.role.assign` (defense-in-depth), memanggil `RoleSetter.SetRole` (implementasi `*auth.RoleCheckerDB`), mapping error (`:58-130`). |

### 2.6 `internal/platform/bootstrap`, `cmd/bootstrap-admin`, `cmd/dev-firebase-admin`

**FAKTA (CONFIRMED):**
- `backend/cmd/bootstrap-admin/main.go:20-130` memuat config, konek DB, membuat `capabilityRepo`, `auditLogger`, `bootstrap.NewService`, lalu `BootstrapByID`/`BootstrapByEmail` atau dry-run.
- `backend/cmd/README.md` mengklasifikasikan `bootstrap-admin` sebagai Tier 1 production bootstrap admin out-of-band dan `dev-firebase-admin` sebagai Tier 2 dev provisioning Firebase Auth user (source `backend/cmd/dev-firebase-admin/main.go`, `provision.go`). Kode `dev-firebase-admin` tidak dijalankan pada audit ini; hanya keberadaan file/source yang terverifikasi.

### 2.7 `internal/middleware` (auth/authorization chain)

**FAKTA (CONFIRMED):**

| Middleware | Lokasi | Perilaku aktual |
|---|---|---|
| `HiShumiAuthMiddleware` | `backend/internal/middleware/hishumi_auth.go:1-78` | Wajib header `Authorization: Bearer <token>`; `TokenService.ValidateAccessToken`; set `user_id`, `sessionID`, `familyID`, `accessExpiresAt` di context; abort 401 saat gagal. |
| `StrictBrowseHiShumiAuthMiddleware` | `backend/internal/middleware/hishumi_strict_browse.go:1-78` | Tanpa header → anonymous pass-through; header ada tetapi malformed/invalid/expired → 401; valid → set `user_id`; tidak menerima Firebase token (komentar eksplisit). |
| `UserLookupMiddleware` | `backend/internal/middleware/user_lookup.go:1-115` | Jika `user_id` ada, cek `SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL`; gagal → 401 `USER_NOT_PROVISIONED`; tidak membuat user. `RequireUserMiddleware` mengecek presence `user_id`. |
| `ActorContextInject` | `backend/internal/middleware/actor_context.go:59-210` | Resolve Actor dari `user_id` via `ActorResolver`, inject `capability.WithActor`; tidak memblokir request bila actor resolution gagal (lanjut tanpa actor). |
| `RequireCapability` / `RequireAnyCapability` | `backend/internal/middleware/capability_middleware.go:47-190` | Membaca Actor dari request context; tanpa actor → 401; capability tidak ada → 403; tanpa fallback role. |
| `RequireAdminMiddleware` | `backend/internal/middleware/role_middleware.go:56-90` | `roleChecker.IsAdmin` (query `users.role`); non-admin → 403; set `is_admin`. |
| `RequireSellerMiddleware` | `backend/internal/middleware/role_middleware.go:92-145` | `roleChecker.HasActiveSellerCapability` (account active + seller_profiles + active subscription window); denial → 403 market authority; set `has_market_authority`. |
| `RequireSellerIdentityMiddleware` | `backend/internal/middleware/role_middleware.go:148-190` | `roleChecker.IsSeller` (exists `seller_subscriptions` row); grant workspace access tanpa active subscription. |
| `RequireActiveAccount` | `backend/internal/middleware/active_account_middleware.go:1-95` | `AccountStatusCheckerDB.EnsureActive` (query `users.account_status, deleted_at`) + `Actor.EmailVerified`; 403/401 mapping; dipakai antara lain pada chat/address/bank-account/admin group. |
| Context helpers | `backend/internal/middleware/auth.go:1-65` | `GetUserIDFromContext` hanya `user_id` (UUID/string non-nil), tanpa fallback; `MustGetUserIDFromContext`, `GetUUIDParam`. |

### 2.8 Wiring server dan entry point terkait

**FAKTA (CONFIRMED):**
- `backend/internal/serverboot/dependencies.go`:
  - membuat `adminAuditLogger`, `roleChecker := auth.NewRoleCheckerDB(...)`, `accountStatusChecker := auth.NewAccountStatusCheckerDB(...)` (`:547-549`);
  - membuat `capabilityRepository`, `capabilityChecker` (`:553-555`);
  - membuat `userStateQuerier`, `actorResolver := capabilityInfra.NewActorResolver(...)` (`:558-559`);
  - membuat `authHandler := authHTTP.NewAuthHandler(...)` (`:563`);
  - menghubungkan `authHandler.SetSessionEvictor(realtimeHub)` (`:1059`);
  - membuat `userProfileService` dengan user/seller/subscription/outbox/firebase/db (`:1187-1196`), `userProfileService.SetSessionEvictor(realtimeHub)` (`:1197`), `userHandler` (`:1200`);
  - membuat `addressRepository`, `addressService`, `addressHandler` (`:840, 2355-2362`);
  - membuat `adminSvc`, `capabilitySvc`, `capabilityHandler` (`:3269-3273`), `RoleHandler` (`:3630`), dan menyediakan `ActorResolver` di dependencies (`:3703`).
- Route registration utama di `backend/cmd/core_server/routes_core.go`.
- `internal/identity` memiliki 65 file `*_test.go` (hitungan file statis; test tidak dijalankan pada audit ini) — **FAKTA (CONFIRMED file existence/count)**.

---

## 3. Database Ownership dan Relasi

> Seluruh fakta DDL berasal dari `backend/migrations/000001_canonical_schema.up.sql` dan `backend/migrations/000003_terms_acceptance.up.sql`. Database live tidak diverifikasi.

### 3.1 Tabel utama yang dipakai Identity & Access

| Tabel | Definisi (line) | Kolom/constraint/index utama | FK/relasi | Label |
|---|---|---|---|---|
| `users` | `000001_canonical_schema.up.sql:2344-2360` | `id uuid PK DEFAULT gen_random_uuid()`, `firebase_uid text` (unique constraint `users_firebase_uid_key:2719-2720`), `email text NOT NULL`, `phone_number`, `phone_verified bool`, `account_status user_account_status_enum DEFAULT 'active'`, `email_verified_at`, `phone_verified_at`, `deleted_at`, `role text DEFAULT 'user'` CHECK `role IN ('user','admin')`, `search_rev bigint`; CHECK `users_reserved_system_caller_id` (id != sentinel `00000000-...-0001`). Index: `idx_users_account_status`, `idx_users_deleted_at` partial, `idx_users_email`, `idx_users_firebase_uid`, unique functional `users_email_normalized_key (lower(btrim(email))) WHERE email non-empty` (`:3025-3028, 3056`). | Direferensikan oleh banyak tabel lintas domain (auth sessions, profiles, seller, verification, orders, social, dll). Tidak ada FK keluar dari `users`. | CONFIRMED |
| `user_profiles` | `000001_canonical_schema.up.sql:2278-2300` | `id uuid PK`, `user_id uuid NOT NULL`, `username text`, `bio`, `avatar_url`, `date_of_birth`, `gender`, `city`, `province`, `preferred_lang`, `last_active_at`, `followers_count`, `following_count`, `is_verified boolean DEFAULT false`, `social_media jsonb`, `privacy jsonb`, `cover_photo_url`, `cover_photo_updated_at`, `locale_version bigint DEFAULT 0`; unique `user_id` (`:2705-2708`), unique `username` (`:2709-2710`); index `(city,province)`, `username` (`:3019-3020`). | FK `user_id` → `users(id) ON DELETE CASCADE` (`:3451-3452`). | CONFIRMED |
| `auth_refresh_sessions` | `000001_canonical_schema.up.sql:720-742` | `id uuid PK`, `user_id`, `family_id`, `jti` (unique `:2433-2434`), `token_hash text` (unique `:2437-2438`), `status text` CHECK active/consumed/revoked/reused, `issued_at`, `expires_at`, `consumed_at`, `revoked_at`, `reuse_detected_at`, `replaced_by_jti`, `fcm_token_id`, `device_id`, `device_name`, `platform`, `app_version`, `ip_hash`, `user_agent`, timestamps; indexes expires_at, active user partial, user/family, user/status (`:2765-2768`). | FK `user_id` → `users(id)` (`:3111-3112`); FK `fcm_token_id` → `fcm_tokens(id)` (`:3109-3110`). | CONFIRMED |
| `user_capabilities` | `000001_canonical_schema.up.sql:2251-2259` | `id uuid PK` (`:2695-2696`), `user_id`, `capability text NOT NULL`, `resource_id uuid`, `granted_at`, `expires_at`, `granted_by`, `revoked_at`; unique `(user_id, capability, resource_id)` (`:2697-2698`); partial unique active `(user_id, capability) WHERE revoked_at IS NULL AND resource_id IS NULL` (`:3055`); indexes active/by capability/expires_at/user_id (`:3011-3014`). | FK `granted_by` → `users(id) ON DELETE SET NULL` (`:3437-3438`); FK `user_id` → `users(id) ON DELETE CASCADE` (`:3439-3440`). | CONFIRMED |
| `addresses` | `000001_canonical_schema.up.sql:619-639` | `id uuid PK`, `user_id`, `nickname`, `province_id/name`, `city_id/name`, `district_id/name`, `village_id/name`, `street_address`, `postal_code`, `latitude numeric(10,8)`, `longitude numeric(11,8)`, `is_primary`, `is_available_for_checkout`, `notes`, `is_map_location_shared`; CHECK map shared requires coordinates (`:637`); indexes primary partial, unique active primary per user partial, user_id (`:2747-2749`). | FK `user_id` → `users(id) ON DELETE CASCADE` (`:3091-3092`); FK `province_id`, `city_id`, `district_id`, `village_id` → `canonical_geographies(code)` (`:3085-3094`). | CONFIRMED |
| `terms_acceptances` | `000003_terms_acceptance.up.sql:23-39` | `id uuid PK`, `user_id`, `doc_type text DEFAULT 'terms'` CHECK doc_type='terms', `doc_version text` CHECK non-empty/length ≤64, `accepted_at timestamptz DEFAULT NOW()`, `created_at`; unique `(user_id,doc_type,doc_version)`; index `user_id`. | FK `user_id` → `users(id)` (`:36-37`). | CONFIRMED |

### 3.2 Relasi tabel terkait yang disentuh/dibaca Identity & Access

| Tabel | Lokasi DDL / akses | Keterkaitan faktual dengan Identity & Access | Label |
|---|---|---|---|
| `platform_configs` | `000001_canonical_schema.up.sql:1534-1540`; dibaca `auth_handler.go:99-119`; seed `terms_active_version` di `000003_terms_acceptance.up.sql:41-45` | Auth handler membaca `terms_active_version`; platform/config domain juga memiliki repository/service sendiri (`internal/platform/config/`). | CONFIRMED |
| `seller_profiles` | `000001_canonical_schema.up.sql:2052-2066`; FK `user_id` unique (`:2661-2664, 3403-3404`) | Dibaca `RoleCheckerDB`/`UserStateQuerierAdapter`/`UserProfileService` untuk seller capability/market authority/display; ditulis commerce/seller (`internal/commerce/seller/`). | CONFIRMED |
| `seller_subscriptions` | `000001_canonical_schema.up.sql:2092-...` | Menentukan `IsSeller`/`HasActiveSellerCapability`/Actor seller status di `role_checker_db.go:83-106, 208-231, 254-268`, `role_querier_adapter.go:57-79`; service/repo commerce/subscription. | CONFIRMED |
| `fcm_tokens` | `000001_canonical_schema.up.sql:1104-1119`; index `:2826-2829` | `auth_refresh_sessions.fcm_token_id` FK ke `fcm_tokens.id`; logout service memanggil `DeactivateByToken/ByUserAndDevice/AllByUser` (`logout_current_session_service.go:500-563, 763-793`); repo notification (`internal/interaction/notification/`). | CONFIRMED |
| `user_verifications`, `verification_documents`, `verified_nik_bindings` | `000001_canonical_schema.up.sql:2301-2387`; service/repo governance/verification | `UserProfileService` membaca KYC public projection via `governance/verification/publickyc.LoadVerified` (`user_profile_service.go:17, 396`); user_profiles punya kolom terpisah `is_verified` (`:2292`). | CONFIRMED |
| `user_follows`, `user_blocks`, `user_mutes`, `user_presence` | `000001_canonical_schema.up.sql:2245-2277` | `user_repository_impl.go:932-949` menghitung follower/following dari `user_follows`; `user_handler.go:111-123` memeriksa block via `pkg/blockcheck`; presence domain memiliki `internal/presence` dan Redis lease; social/graph memiliki service/repo block/follow/mute. | CONFIRMED |
| `commerce_restrictions` | `000001_canonical_schema.up.sql` (domain commerce/governance); dibaca `user_profile_service.go:630-673` via `commercegov` | Self-profile menampilkan status restriction di tx terpisah; `commercegov` juga menentukan `ensureActive`/gate pada withdrawal dll. | CONFIRMED |
| `admin_audit_logs` | `000001_canonical_schema.up.sql` (audit); ditulis `audit.AdminAuditLogger` | Digunakan `RoleCheckerDB.SetRole`, `AdminService` suspend/activate/ban/unban, `CapabilityService` assign/revoke, bootstrap admin. | CONFIRMED |

### 3.3 Fakta ownership/persistence yang teramati

**FAKTA (CONFIRMED):**
1. **Klaim single-writer `UserRepository` tidak sepenuhnya sesuai implementasi aktual:**
   - `backend/internal/identity/user/repository/user_repository.go:5-7` menyatakan "NO direct SQL access to users/user_profiles should exist outside this repository".
   - Namun `auth_handler.go` melakukan SQL langsung ke `users` dan `user_profiles` (`:561, 573, 680, 688, 726, 740, 777, 1082-1086`).
   - `platform/admin/infrastructure/repository/admin_repository_impl.go` melakukan `UPDATE users SET account_status` (`:369`) dan membaca `users`/`user_profiles` (`:44-45, 166, 265-266`).
   - `worker/moderation_event_handler.go` menggunakan `userRepo` untuk suspend/restore user (`:694-753, 933-...`).
2. **`users.account_status` dimutasi dari beberapa komponen:** auth handler saat create/verify snapshot (`auth_handler.go:561, 733-743`), `UserRepository.Update` (dipanggil moderation handler), `AdminRepository.UpdateUserStatus`/Guarded (`admin_repository_impl.go:369, 394-410`).
3. **`user_profiles.is_verified`** ada di schema (`:2292`) dan dibaca `user_repository_impl.go:258` serta admin repository (`admin_repository_impl.go:43,214`); tidak ada penulisan nilai `is_verified = true` yang ditemukan pada source non-test (hanya default false). Otoritas verifikasi KYC yang terdokumentasi ada pada `user_verifications.status` (`000001_canonical_schema.up.sql:2321`). → fakta struktur; implikasi ditandai di §8.
4. **`user_capabilities` memiliki kolom `resource_id` dan `expires_at`** (`:2251-2259`), tetapi entity `UserCapability` tidak memiliki field tersebut (`platform/capability/entity/user_capability.go:20-38`), dan repository hanya memilih `id, user_id, capability, granted_by, granted_at, revoked_at` serta memeriksa active hanya dengan `revoked_at IS NULL` (`capability_repository_impl.go:101-170, 314-364`); tidak ada referensi `resource_id`/`expires_at` di source package capability non-test (pencarian statis hanya menemukan `expires_at` milik `seller_subscriptions` di `role_querier_adapter.go`). → fakta; implikasi ditandai di §8.
5. **`terms_acceptances` berada di migration `000003`, bukan baseline `000001`;** handler auth (`auth_handler.go:127-139`) adalah satu-satunya penulis/reader SQL langsung yang ditemukan.
6. **`auth_refresh_sessions.status` CHECK** di DB (`:742`) selaras dengan status constants entity (`refresh_session.go:22-37`); **token hash** disimpan SHA-256, raw token tidak disimpan (`refresh_session_repository.go:26-38`; entity comment `:58-63`).

---

## 4. API Surface

> Semua route di bawah ini berasal dari `backend/cmd/core_server/routes_core.go` dan handler yang dirujuk.

### 4.1 Public / auth entry points

| Method & Path | Handler | Middleware / catatan | Lokasi |
|---|---|---|---|
| `POST /api/v1/auth/firebase/exchange` | `AuthHandler.FirebaseExchange` | Public; verifikasi Firebase token; exchange/create/link user, terms, issue tokens atau restricted token | `routes_core.go:127`; `auth_handler.go:150-517` |
| `POST /api/v1/auth/refresh` | `AuthHandler.RefreshToken` | Public; refresh token rotation/reuse detection | `routes_core.go:128`; `auth_handler.go:840-1000` |
| `POST /api/v1/auth/complete-profile` | `AuthHandler.CompleteProfile` | Public route; handler sendiri mewajibkan Bearer restricted completion token + scope `identity.complete` | `routes_core.go:129`; `auth_handler.go:1004-1161` |
| `POST /api/v1/auth/logout` | `AuthHandler.Logout` | `HiShumiAuthMiddleware` + `UserLookupMiddleware` + actor context? authRoutes middleware `HiShumiAuthMiddleware`+`UserLookupMiddleware` (`:145-146`); body refresh token | `routes_core.go:145-149`; `auth_handler.go:1237-1275` |
| `POST /api/v1/auth/logout-all` | `AuthHandler.LogoutAll` | AuthRoutes; body optional `deactivate_fcm_tokens` | `routes_core.go:149`; `auth_handler.go:1282-1315` |
| `POST /api/v1/auth/terms/accept` | `AuthHandler.AcceptTerms` | AuthRoutes; records active terms version | `routes_core.go:152`; `auth_handler.go:1170-1230` |
| `GET /api/v1/auth/sessions` | `AuthHandler.ListSessions` | AuthRoutes; safe session summaries | `routes_core.go:153`; `auth_handler.go:1321-1344` |
| `DELETE /api/v1/auth/sessions/:family_id` | `AuthHandler.RevokeSession` | AuthRoutes; revoke own family | `routes_core.go:154`; `auth_handler.go:1350-1386` |

### 4.2 User profile / address endpoints

| Method & Path | Handler | Middleware / catatan | Lokasi |
|---|---|---|---|
| `GET /api/v1/users/me` | `UserHandler.GetMyProfile` | `v1` authenticated group (`HiShumiAuthMiddleware` + `UserLookupMiddleware` + `ActorContextInject`) | `routes_core.go:240-250, 269`; `user_handler.go:146` |
| `PATCH /api/v1/users/me/profile` | `UserHandler.UpdateMyProfile` | authenticated `v1`; profile/locale CAS/phone/avatar/social validation | `routes_core.go:270`; `user_handler.go:168` |
| `POST /api/v1/users/me/profile/locale/sync` | `UserHandler.SyncMyProfileLocale` | authenticated `v1`; NULL-only locale initial sync | `routes_core.go:274`; `user_handler.go:482` |
| `POST /api/v1/users/me/verification/refresh` | `UserHandler.RefreshMyVerification` | authenticated `v1`; Firebase phone/email snapshot sync | `routes_core.go:275`; `user_handler.go:575` |
| `DELETE /api/v1/users/me` | `UserHandler.DeleteMyAccount` | authenticated `v1`; self soft-delete, revoke sessions, outbox `user.deleted` | `routes_core.go:276`; `user_handler.go:621`; `user_profile_service.go:283-327` |
| `GET /api/v1/users/:id` | `UserHandler.GetPublicUser` | `v1Browse` strict browse: anonymous allowed, invalid Authorization rejected; block check + public projection | `routes_core.go:167-201, 192`; `user_handler.go:94` |
| `POST /api/v1/addresses` | `AddressHandler.CreateAddress` | `v1` + `RequireActiveAccount` group (`routes_core.go:707-709`) | `routes_core.go:710`; `address_handler.go:181` |
| `GET /api/v1/addresses` | `AddressHandler.ListAddresses` | `RequireActiveAccount` | `routes_core.go:711`; `address_handler.go:231` |
| `GET /api/v1/addresses/primary` | `AddressHandler.GetPrimary` | `RequireActiveAccount` | `routes_core.go:712`; `address_handler.go:267` |
| `GET /api/v1/addresses/count` | `AddressHandler.GetCount` | `RequireActiveAccount` | `routes_core.go:713`; `address_handler.go:300` |
| `GET /api/v1/addresses/:id` | `AddressHandler.GetAddress` | `RequireActiveAccount` | `routes_core.go:714`; `address_handler.go:330` |
| `PUT /api/v1/addresses/:id` | `AddressHandler.UpdateAddress` | `RequireActiveAccount` | `routes_core.go:715`; `address_handler.go:364` |
| `DELETE /api/v1/addresses/:id` | `AddressHandler.DeleteAddress` | `RequireActiveAccount` | `routes_core.go:716`; `address_handler.go:462` |
| `POST /api/v1/addresses/:id/primary` | `AddressHandler.SetPrimary` | `RequireActiveAccount` | `routes_core.go:717`; `address_handler.go:498` |

### 4.3 Admin identity/access endpoints

Admin group `/api/v1/admin` memakai `RequireActiveAccount` + `RequireAdminMiddleware` (`routes_core.go:781-784`).

| Method & Path | Handler | Capability gate | Lokasi |
|---|---|---|---|
| `GET /api/v1/admin/me` | `AdminHandler.GetAdminMe` | Admin group (no additional capability in route); returns actor role/isAdmin/capabilities/full_access/missing | `routes_core.go:792`; `admin_handler.go:203-242` |
| `PUT /api/v1/admin/users/:id/role` | `RoleHandler.SetRole` | `governance.role.assign` + handler defense check | `routes_core.go:787-789`; `role_handler.go:58-130` |
| `GET /api/v1/admin/users` | `AdminHandler.ListUsers` | `governance.user.read` | `routes_core.go:976-978`; `admin_handler.go:285+` |
| `GET /api/v1/admin/users/:id` | `AdminHandler.GetUserDetails` | `governance.user.read` | `routes_core.go:979-981`; `admin_handler.go:373+` |
| `POST /api/v1/admin/users/:id/suspend` | `AdminHandler.SuspendUser` | `governance.user.suspend` | `routes_core.go:982-984`; `admin_handler.go:429+` |
| `POST /api/v1/admin/users/:id/activate` | `AdminHandler.ActivateUser` | `governance.user.activate` | `routes_core.go:985-987`; `admin_handler.go:476+` |
| `POST /api/v1/admin/users/:id/ban` | `AdminHandler.BanUser` | `governance.user.ban` | `routes_core.go:988-990`; `admin_handler.go:508+` |
| `POST /api/v1/admin/users/:id/unban` | `AdminHandler.UnbanUser` | `governance.user.unban` | `routes_core.go:991-993`; `admin_handler.go:559+` |
| `GET /api/v1/admin/capabilities` | `CapabilityHandler.ListCapabilities` | `governance.capability.assign` | `routes_core.go:1001-1003`; `capability_handler.go:53-66` |
| `GET /api/v1/admin/users/:id/capabilities` | `CapabilityHandler.GetUserCapabilities` | `governance.capability.assign` | `routes_core.go:1004-1006`; `capability_handler.go:74-102` |
| `POST /api/v1/admin/users/:id/capabilities` | `CapabilityHandler.AssignCapability` | `governance.capability.assign` | `routes_core.go:1007-1009`; `capability_handler.go:109-156` |
| `DELETE /api/v1/admin/users/:id/capabilities/:cap` | `CapabilityHandler.RevokeCapability` | `governance.capability.assign` | `routes_core.go:1010-1012`; `capability_handler.go:163-218` |

**FAKTA terkait route yang direferensikan client tetapi tidak ditemukan di backend:**
- Mobile `AuthApiDatasource.deactivateAccount` memanggil `POST /users/$userId/deactivate` (`apps/mobile/lib/domains/user/identity/authentication/data/datasources/auth_api_datasource.dart:84-92`) dan `UserApiDatasource.deactivateAccount` juga memanggil endpoint yang sama (`apps/mobile/lib/domains/user/profile/data/datasources/user_api_datasource.dart:262-270`).
- Pencarian route di `backend/cmd/core_server/routes_core.go` tidak menemukan route `/users/:id/deactivate`; yang ada hanya `DELETE /api/v1/users/me` (`:276`) dan komentar bahwa legacy activation/resume/reassign/deactivate routes telah dihapus (`:1637`). Status pemakaian UI mobile: layar `account_management_screen.dart:66-67,239` memanggil `authController.deactivateAccount` (`auth_controller.dart:3845`). → fakta kontrak tidak cocok secara statis; apakah endpoint memang dihapus dan UI belum diperbarui **UNVERIFIED** (tidak ada runtime test).

### 4.4 Route lain yang menyentuh identity secara tidak langsung

**FAKTA (CONFIRMED):**
- `v1Browse` public routes memakai `StrictBrowseHiShumiAuthMiddleware` untuk `/api/v1/for-sale`, `/auctions`, `/search/*`, `/users/:id`, `/posts*`, `/feed`, `/varieties` (`routes_core.go:167-235`).
- Banyak route terautentikasi lain memakai `RequireActiveAccount`/`RequireSellerMiddleware`/`RequireSellerIdentityMiddleware` (contoh chat, bank-account, seller, discount routes; `routes_core.go:600,651,694,774`), sehingga Identity & Access middleware memengaruhi akses domain lain.
- Route `GET /api/v1/users/presence` dipasang di authenticated `v1` (`routes_core.go:280`), handler `internal/presence/delivery/http/presence_handler.go`.

---

## 5. Cross-App Integration

### 5.1 Mobile (Flutter)

**FAKTA (CONFIRMED):**

| Area | Perilaku aktual | Lokasi |
|---|---|---|
| Firebase authentication | Mobile tetap memakai Firebase Auth sebagai identity provider untuk email/password, Google, email verification, sign-out; `AuthController` memegang state machine login/signup/signout/Google/provider linking. | `apps/mobile/lib/domains/user/identity/authentication/presentation/providers/auth_controller.dart:1-340, 2845-3130`; screens `sign_in_screen.dart`, `sign_up_screen.dart`, `verify_email_screen.dart`, `complete_profile_screen.dart`, `login_sessions_screen.dart`; README mobile `:246-273` |
| Backend exchange | `UserApiDatasource.exchangeFirebaseSession` memanggil `POST /auth/firebase/exchange` (path relatif terhadap base URL `/api/v1`), mengirim `firebase_id_token`, optional `username`, optional `terms_accepted_version`; `kTermsDocumentVersion = '2026-12-16'`; terms hanya dikirim pada signup/flow yang memperoleh persetujuan. | `apps/mobile/lib/domains/user/profile/data/datasources/user_api_datasource.dart:31-75`; `auth_controller.dart:1588, 2503, 2604, 2774, 2841, 3160`; `sign_up_screen.dart:304` |
| Session credential | Backend access+refresh JWT disimpan via `FlutterSecureStorage` (`local_storage_service.dart:14`), disimpan/dihapus lewat `CredentialGate` serial queue dengan generation ticket; `HiShumiSessionCredential` hanya access+refresh (Firebase token terpisah); `AuthInterceptor` memasang `Authorization: Bearer $token` dan menangani 401/`/auth/refresh` single-flight retry. | `credential_gate.dart`; `hishumi_session_credential.dart:1-50`; `auth_interceptor.dart:273, 303-362, 510+`; `local_storage_service.dart:14` |
| Session management API | `completeProfile` → `POST /auth/complete-profile` dengan restricted token; `refreshPlatformToken` → `/auth/refresh`; `logoutCurrentSession` → `/auth/logout`; `logoutAllSessions` → `/auth/logout-all`; `getActiveSessions` → `/auth/sessions`; `revokeSession` → `/auth/sessions/:family_id`; `selfDeleteAccount` → `DELETE /users/me`. | `auth_api_datasource.dart:28-190` |
| Profile API | `POST /auth/firebase/exchange`; `GET /users/me`; `POST /users/me/profile/locale/sync`; `PATCH /users/me/profile`; `GET /users/:id`; `POST /users/:id/deactivate` (route backend tidak ditemukan, lihat §4.3). | `user_api_datasource.dart:45-270` |
| Address API | CRUD `/addresses`, `/addresses/primary`, `/addresses/:id`, `/addresses/:id/primary`. | `address_api_datasource.dart:14-64` |
| Authorization consumption | Mobile tidak memiliki UI/penanganan admin capability list; `PermissionHelper` memakai role (`admin`/`user`/guest) dan backend-derived `hasMarketAuthority`, `accountStatus`, `isAdmin`; `AuthUser` menyimpan `roles`, `accountStatus`, seller fields, KYC public indicator, commerce restriction. | `apps/mobile/lib/core/src/auth/permission_helper.dart:45-170`; `app_role.dart:1-145`; `auth_user.dart:1-140`; `user_api_models.dart:286-560` |
| Error handling | Structured error classification memakai backend error code/status (`INVALID_TOKEN`, `ACCOUNT_DELETED`, `ACCOUNT_INACTIVE`, `EMAIL_NOT_VERIFIED`, `IDENTITY_CONFLICT`, terms errors, transport codes); `ApiErrorCodes`/`StructuredApiException`/error interceptor. | `auth_controller.dart:50-150`; `core/api/api_error_codes.dart`; `core/api/structured_api_exception.dart` |
| State gating | `CredentialGate` dan `AuthController` mengatur transisi sesi; `AuthUser.isKycVerified` berasal dari public projection `is_kyc_verified`, sedangkan badge owner memakai `userVerificationNotifierProvider`/`GET /verification/status`. | `auth_user.dart:84-92`; `auth_controller.dart`; `verification/data/repositories/user_verification_repository.dart` |
| Terms | `termsAcceptedVersion` dikirim pada exchange untuk email signup dan gated Google signup; tidak dikirim pada login/session restore; backend memvalidasi terhadap `platform_configs.terms_active_version`. | `auth_controller.dart:1588,2503,2604,2774,2841,3160`; `auth_handler.go:376-424` |

**Kontrak mobile yang perlu dicatat:**
- `AuthApiDatasource` comment mencantumkan `PATCH /api/v1/users/:id/role` dan `POST /api/v1/users/:id/deactivate` sebagai operasi backend (`auth_api_datasource.dart:9-16`), tetapi tidak ada route `PATCH /users/:id/role` atau `POST /users/:id/deactivate` di `routes_core.go`; role admin route adalah `PUT /api/v1/admin/users/:id/role` (`routes_core.go:787`). Fakta mismatch statis ini perlu klarifikasi apakah kode mobile legacy atau backend route belum ada.
- Implementasi `AuthApiDatasource` tidak lagi menduplikasi exchange/me; komentar menyatakan `UserApiDatasource.exchangeFirebaseSession` dan `getCurrentUser` adalah satu-satunya authority (`auth_api_datasource.dart:21-27`).

### 5.2 Admin (React/Vite)

**FAKTA (CONFIRMED):**

| Area | Perilaku aktual | Lokasi |
|---|---|---|
| Firebase login | `LoginPage` mendukung email/password (`signInWithEmailAndPassword`) dan Google popup (`signInWithPopup`), mengambil Firebase ID token, lalu `POST /api/v1/auth/firebase/exchange` dengan `{firebase_id_token}`; menolak bila `requires_profile_completion`, menyimpan `exchange.access_token` ke localStorage key `admin_token`, lalu memvalidasi sesi. | `apps/admin/src/pages/LoginPage.tsx:45-136`; `src/lib/firebase.ts:1-18`; `src/lib/api/client.ts:42-56` |
| Session validation | `useAuth.ensureSessionValidated` mengambil `GET /api/v1/users/me` dan `GET /api/v1/admin/me`, menyusun `AdminUser` (role/isAdmin/capabilities), menyimpan `{user, sessionToken}` atomik di Zustand; 401/error terminal signOut. | `apps/admin/src/hooks/useAuth.ts:65-145`; `src/store/authStore.ts:1-55` |
| Authorization UI | `RequireCapability` memeriksa `hasCapability(capabilities, cap)` dan menolak route dengan tampilan Access Denied; `App.tsx` membungkus route admin dengan capability seperti `governance.dashboard.view`, `order.read`, `finance.resolution.manage`, `moderation.*`, `governance.user.read`, `support.admin.read`, dll. | `apps/admin/src/components/auth/RequireCapability.tsx:1-55`; `src/lib/permissions.ts:1-20`; `src/App.tsx` |
| Admin identity endpoint | `GET /api/v1/admin/me` dipanggil via `src/lib/api/platform.ts:72-75`; response berisi id/email/username/role/is_admin/capabilities/full_access/missing_capabilities. | `src/lib/api/platform.ts:72-75`; `backend/internal/platform/admin/delivery/http/admin_handler.go:186-242` |
| Account management UI | `UsersPage.tsx`/`useUsers.ts` memanggil `/api/v1/admin/users`, detail, suspend/activate/ban/unban (`src/lib/api/users.ts:9-67`); `AdminsPage.tsx`/`AdminDetailPage.tsx` menampilkan admin users, role, capability assignment/revoke via `governance.role.assign` dan `governance.capability.assign`. | `apps/admin/src/lib/api/users.ts`; `src/pages/AdminsPage.tsx:14-200`; `src/pages/AdminDetailPage.tsx:1-420`; `src/pages/UsersPage.tsx`; `src/hooks/useCapabilities.ts:1-180` |
| Capability UI/API | `platform.ts:84-145` memanggil `/api/v1/admin/capabilities`, `/admin/users/:id/capabilities` GET/POST/DELETE; `useCapabilities`/`useUserCapabilities`/`useCapabilityActions` mengelola state; backend response `full_access`/`missing_capabilities` dipakai UI. | `src/lib/api/platform.ts:84-145`; `src/hooks/useCapabilities.ts:1-180`; `src/pages/AdminDetailPage.tsx:23-420` |
| Token refresh / logout | Login hanya menyimpan `access_token`; tidak ditemukan pemakaian `refresh_token` atau endpoint `/auth/refresh` di source admin (search hanya menemukan field response/test); `logoutAdmin` memanggil Firebase `signOut(auth)`, `clearAuthToken()`, dan `useAuthStore.signOut()`; tidak ditemukan pemanggilan backend `POST /auth/logout` di source admin. | `LoginPage.tsx:15-58`; `src/lib/api/client.ts:234-240`; search admin untuk `/auth/refresh`, `refresh_token`, `/auth/logout` |
| API client/error | `client.ts` base `VITE_API_BASE_URL` default `http://localhost:8080`; menambahkan `Authorization: Bearer admin_token`; menangani 401 clear token/signOut/redirect, 403 specific message, 404, network errors, envelope `{success:false,error:{code,message}}`. | `src/lib/api/client.ts:5, 15-200` |

### 5.3 Website (Next.js)

**FAKTA (CONFIRMED):**
- Website public read-only; tidak ada login/registrasi/sesi; `apps/web/README.md:1-12` menyatakan no login/registration/mutations; `apps/web/src/app/privacy/page.tsx:151` menyatakan website publik tidak memakai cookie pelacakan dan tidak menyimpan sesi login.
- Website hanya membaca public profile endpoints:
  - `GET /api/v1/users/:id` (`apps/web/src/lib/api.ts:318-320`)
  - `GET /api/v1/users/:id/posts` (`:332-350`)
  - `GET /api/v1/users/:id/ratings`, `/ratings/summary`, `/ratings/given`, `/ratings/given/summary` (`:365-392`)
- Tidak ada import/auth/session/capability/Firebase di website source/manifest; `fetchPublic` tidak mengirim header Authorization (`apps/web/src/lib/api.ts:78-95`).
- Tipe publik profile ada di `apps/web/src/types/user.ts`; lifecycle/redaction ditangani backend dan dirender oleh `components/user/profile-lifecycle.ts`.

### 5.4 Cross-app contract observations

**FAKTA (CONFIRMED):**
- Admin dan mobile sama-sama memakai `POST /api/v1/auth/firebase/exchange` sebagai canonical exchange; admin tidak mengirim `username`/`terms_accepted_version`, mobile mengirim optional keduanya.
- Mobile menyimpan access+refresh token di secure storage; admin hanya menyimpan access token di `localStorage` (`admin_token`) dan tidak ditemukan refresh-token handling di source admin.
- Website tidak berinteraksi dengan endpoint auth/session; hanya public read endpoints.
- Tidak ada shared package/generated client lintas mobile/admin/web untuk tipe identity/access; masing-masing memiliki model/DTO sendiri (mobile Dart models, admin TS interfaces, web TS `PublicUserProfile`).

---

## 6. Dependency ke Domain Lain

### 6.1 Dependency source statis (imports)

**FAKTA (CONFIRMED dari import scan):**

| Komponen Identity/Access | Dependency internal yang teramati | Lokasi bukti |
|---|---|---|
| `identity/auth` | `platform/capability` + `entity` + `invariant`; `interaction/notification` (entity/repository FCM token; logout service); `audit` (`SystemCallerID`); `platform/logger`, `platform/response`; `pkg/firebase`; `pkg/db`; `config` | `role_checker_db.go:8-14`; `logout_current_session_service.go:12-19`; `auth_handler.go:15-29`; `role_checker.go:8`; `token_service.go:9-10` |
| `identity/user` | `commerce/seller/repository`; `commerce/subscription/entity` + `repository`; `commerce/governance/commercegov`; `governance/verification/publickyc`; `governance/viewercontext`; `platform/capability`, `platform/events`, `platform/mediaresolve`, `platform/outbox/infrastructure/repository`; `pkg/publiccard`, `pkg/blockcheck`; `identity/auth/infrastructure/repository`; `platform/response`; `pkg/db` | `user_profile_service.go:13-28`; `user_handler.go:18-23`; `public_profile_identity_projection.go:5-11` |
| `identity/address` | `commerce/forsale/application` + `repository`; `platform/geography`; `platform/response`; `pkg/db` | `address_service.go:10-18`; `address_handler.go:14-22` |
| `platform/capability` | DB reads `users`, `user_profiles`, `seller_subscriptions`, `seller_profiles`, `user_capabilities`; `platform/logger`/config? (`UserStateQuerierAdapter` uses `pkg/db` & `pkg`); `internal/audit` not directly? Service audit interface | `role_querier_adapter.go:1-120`; `capability_repository_impl.go:1-170`; `actor_resolver.go:1-90` |
| `platform/admin` | `identity/auth` (`RoleCheckerDB`/RoleSetter); `platform/capability` + `entity` + `invariant`; `internal/audit`; `platform/outbox` (ban event); `platform/response`; DB joins `user_verifications`, `financial_accounts`, `seller_reputation_state` | `admin_service.go:1-40,111-300`; `role_handler.go:9-25`; `admin_repository_impl.go:27-280` |
| `middleware` | `identity/auth/application.TokenService`, `identity/auth.RoleChecker`, `identity/auth/AccountStatusChecker`, `platform/capability` context/entity, `platform/response`, `pkg/db` | `hishumi_auth.go:5-9`; `role_middleware.go:9-14`; `active_account_middleware.go:8-14`; `capability_middleware.go:25-31`; `actor_context.go:15-20` |
| Runtime effects di luar package identity | `serverboot/dependencies.go` wiring ke `realtimeHub` untuk session eviction; `worker/moderation_event_handler.go` memakai `UserRepository` untuk suspend/restore user; `worker/ws_eviction_handler.go` konsumsi outbox `user.banned`; outbox `user.deleted` dari `UserProfileService` | `dependencies.go:1059,1197`; `worker/moderation_event_handler.go:17,67-75,694-753,933+`; `worker/ws_eviction_handler.go:1-96`; `user_profile_service.go:309-315` |

### 6.2 Dependency lewat database/koleksi state

**FAKTA (CONFIRMED):**
- `identity/auth` dan `platform/capability` sama-sama membaca/menulis `users.role`, `user_capabilities`, dan `auth_refresh_sessions`/`users` untuk authorization.
- `identity/auth.RoleCheckerDB` membaca `seller_profiles` dan `seller_subscriptions` untuk seller capability/identity; `platform/capability.UserStateQuerierAdapter` dan `identity/user.UserProfileService` juga membaca tabel commerce tersebut.
- `identity/user.UserProfileService` membaca KYC (`publickyc`), commerce restriction (`commercegov`), seller/subscription, dan menulis `user.deleted` outbox; `identity/auth` membaca `platform_configs`, menulis `terms_acceptances`; `identity/address` membaca `canonical_geographies` dan memicu `HealDeferredListings` di `commerce/forsale`.
- `platform/admin` membaca `user_verifications`, `financial_accounts`, `seller_reputation_state` untuk `GetUserDetails`, sehingga layar admin user management menggabungkan data lintas domain.

**INTERPRETASI (bukan klaim normatif):** secara struktural, Identity & Access bukan boundary tertutup di `internal/identity`; tanggung jawabnya tersebar di `identity/*`, `platform/capability`, `platform/admin`, `platform/bootstrap`, `middleware`, `worker/moderation_event_handler`, serta beberapa tabel milik domain commerce/governance/interaction/social/presence.

---

## 7. Boundary yang Terlihat Saat Ini

**FAKTA (CONFIRMED) yang membentuk boundary aktual saat ini:**

1. **Identity provider & credential boundary**
   - Firebase adalah external identity proof; backend `AuthHandler.FirebaseExchange` memverifikasi token lalu memetakan/membuat/mengikat `users` row berdasarkan `firebase_uid` dan normalized email (`auth_handler.go:183-349`, `:534-579`).
   - Backend menerbitkan HiShumi JWT access + refresh sendiri (`token_service.go:97-224`), dengan refresh session server-side di `auth_refresh_sessions` (`refresh_session_repository.go`).

2. **Session & realtime boundary**
   - `identity/auth` memiliki aturan kapan session/family/user harus dicabut (`logout_current_session_service.go:203-211, 251-416, 418-498`), tetapi eksekusi eviction socket diserahkan ke `SessionEvictor` yang diimplementasikan realtime Hub (`dependencies.go:1059`).
   - Logout juga memanggil repository FCM token notification untuk menonaktifkan device token (`logout_current_session_service.go:500-563`), dan `user_deleted` mengeluarkan outbox event (`user_profile_service.go:309-315`).

3. **Authorization boundary**
   - Role membership ada di `users.role` (`user`/`admin`), dibaca `RoleCheckerDB.IsAdmin` (`role_checker_db.go:42-50`) dan `Actor.Role`.
   - Capability adalah grant eksplisit di `user_capabilities`, dikelola `platform/capability`; admin routes memakai `RequireAdminMiddleware` + `RequireCapability` (`routes_core.go:781-1012`).
   - Actor resolution dilakukan per request oleh middleware `ActorContextInject` menggunakan `ActorResolverImpl` + `UserStateQuerierAdapter` yang membaca users/profiles/seller/subscription (`actor_resolver.go:63-130`; `role_querier_adapter.go:47-145`).
   - Seller capability/identity bukan capability string admin; ia dihitung dari account status + seller profile + subscription (`role_checker_db.go:56-268`; `market_authority.go:26-38`) dan dipakai middleware seller (`role_middleware.go:92-190`).

4. **Account lifecycle boundary**
   - Pembuatan/penautan akun + username completion dilakukan `identity/auth` (dengan SQL langsung ke users/user_profiles) dan `identity/username` validasi.
   - Self-service profile update, locale CAS, verification refresh, self-delete ada di `identity/user` + `UserRepository`.
   - Admin status lifecycle (suspend/activate/ban/unban) dan role assignment ada di `platform/admin` (`AdminService`, `RoleHandler`) dengan guard invariant full-access admin (`platform/capability/invariant`).
   - Moderation worker juga mengubah `users.account_status` saat enforcement suspend/restore melalui `UserRepository` (`worker/moderation_event_handler.go:694-753, 933+`).

5. **Address boundary**
   - Address book berada di `internal/identity/address`, tetapi menggunakan geography master (`platform/geography`), dan mutasi address memanggil `commerce/forsale` (`HealDeferredListings`); route address memakai `RequireActiveAccount` bukan seller gate (`routes_core.go:705-717`).

6. **Profile projection boundary**
   - `identity/user` memproyeksikan identitas publik + seller state + KYC verified + commerce restriction, bergantung pada domain commerce, subscription, governance verification/audit, platform events/media/outbox (`user_profile_service.go:13-28, 329-673`).

7. **Terms acceptance boundary**
   - `identity/auth` membaca `platform_configs` key `terms_active_version` dan menulis `terms_acceptances`, dengan seed migration `000003`; tidak ditemukan package identity terpisah untuk terms.

---

## 8. Ambiguous Boundary dan Pertanyaan yang Membutuhkan Keputusan Owner

> Bagian ini hanya mencatat ketidakjelasan/pertanyaan berdasarkan fakta. Tidak ada rekomendasi atau keputusan arsitektur yang ditetapkan di sini.

### 8.1 Pertanyaan terbuka

1. **Ownership penulisan `users`/`user_profiles`:**
   - Fakta: `UserRepository` mengklaim "NO direct SQL access to users/user_profiles should exist outside this repository" (`user_repository.go:5-7`), tetapi `auth_handler.go` melakukan SQL langsung ke kedua tabel (`:561,573,680,688,726,740,777,1082-1086`); `platform/admin` juga meng-update `users.account_status` (`admin_repository_impl.go:369`).
   - Pertanyaan owner: apakah boundary persistence user yang dimaksud adalah `UserRepository`, atau apakah auth/admin memang memiliki jalur tulis sendiri yang sah?

2. **Ownership role vs capability:**
   - Fakta: `users.role` dibaca `identity/auth.RoleCheckerDB` (`role_checker_db.go:34-50`), `platform/capability` Actor/full-access (`actor.go:20-88`, `full_access.go:44-72`), `platform/admin` RoleHandler memakai `identity/auth.RoleCheckerDB` (`role_handler.go:9-25`), dan invariant capability membaca `users.role` (`invariant.go:60-80`). Capability CRUD berada di `platform/capability` + `platform/admin` handler.
   - Pertanyaan owner: apakah role membership dan capability governance berada dalam satu domain Identity & Access, atau role di Identity dan capability di Platform/Governance?

3. **Ownership seller identity/market authority:**
   - Fakta: `RoleCheckerDB` di identity/auth menghitung `IsSeller` dari `seller_subscriptions` dan `HasActiveSellerCapability` dari `account_status` + `seller_profiles` + `seller_subscriptions` (`role_checker_db.go:56-106, 169-268`); `platform/capability` mendefinisikan predicate kanonik (`market_authority.go:1-40`); `identity/user` `UserProfileService` juga mengkomposisi seller state (`user_profile_service.go:544-627`); data/store dimiliki commerce.
   - Pertanyaan owner: apakah seller identity/market authority termasuk Identity & Access atau Commerce/Seller domain, dan bagaimana batas kepemilikan definisi predicate-nya?

4. **Ownership account status lifecycle:**
   - Fakta: `users.account_status` diubah oleh auth creation/verification (`auth_handler.go:561,733-743`), admin `Suspend/Activate/Ban/Unban` (`admin_service.go:111-398`), dan moderation worker (`moderation_event_handler.go:694-753,933+`).
   - Pertanyaan owner: siapa pemilik transisi `account_status` (identity, governance/moderation, atau platform admin), dan apakah perubahan dari worker moderation harus melalui boundary identity?

5. **Ownership terms acceptance & platform config:**
   - Fakta: `auth_handler.go` membaca `platform_configs` dan menulis `terms_acceptances` (`:99-146, 388-424`), sementara `platform/config` memiliki repository/service sendiri dan migration `000003` membuat tabel/seed terms.
   - Pertanyaan owner: apakah terms acceptance adalah bagian Identity & Access atau domain governance/platform config?

6. **Status `user_profiles.is_verified`:**
   - Fakta: kolom `user_profiles.is_verified` ada (`000001:2292`) dan dibaca profile/admin code, tetapi penulisan `true` tidak ditemukan di source non-test; canonical KYC authority yang terdokumentasi adalah `user_verifications.status` (`000001:2321`); `UserProfile` entity memuat `IsVerified` (`user_profile.go:32`).
   - Pertanyaan owner: apakah `user_profiles.is_verified` masih memiliki makna bisnis, atau merupakan field lama yang perlu dinyatakan statusnya?

7. **Kolom `user_capabilities.resource_id` dan `expires_at`:**
   - Fakta: ada di DDL (`000001:2251-2259`) dan index (`:3013` unique/partial), tetapi entity/repository/service saat ini hanya memodelkan `id,user_id,capability,granted_by,granted_at,revoked_at` dan active check hanya `revoked_at IS NULL` (`user_capability.go:20-38`; `capability_repository_impl.go:101-170,314-364`).
   - Pertanyaan owner: apakah resource-scoped/expiring capability dimaksudkan sebagai bagian kontrak aktif atau field yang belum/tidak dipakai?

8. **Address domain placement:**
   - Fakta: package berada di `internal/identity/address` (`address/*`), tetapi entity menyatakan address milik account, route di-gate `RequireActiveAccount`, dan service berketergantungan pada `platform/geography` serta `commerce/forsale` (`address_service.go:10-18, 223-232, 362-369`).
   - Pertanyaan owner: apakah address book adalah bagian Identity/Profile atau Commerce/Shipping/Geography, mengingat pemakaian checkout dan seller shipping?

9. **Admin account management placement:**
   - Fakta: endpoint user listing/detail/suspend/activate/ban/unban ada di `platform/admin` (`admin_service.go`, `admin_handler.go`, `admin_repository_impl.go`), sedangkan `role_handler.go` memakai authority `identity/auth.RoleCheckerDB`, dan `AdminHandler.GetAdminMe` mengembalikan actor + capability + full-access dari `platform/capability`.
   - Pertanyaan owner: apakah manajemen akun admin merupakan bagian Identity & Access, Governance, atau Platform admin?

10. **Mobile deactivate contract:**
   - Fakta: mobile memiliki flow/UI `deactivateAccount` yang memanggil `POST /users/:id/deactivate` (`auth_api_datasource.dart:84-92`, `user_api_datasource.dart:262-270`, `account_management_screen.dart:66-67,239`), tetapi route tersebut tidak ditemukan di `routes_core.go`; yang ada `DELETE /api/v1/users/me` (`:276`) dan komentar legacy deactivate routes purged (`:1637`).
   - Pertanyaan owner: apakah kontrak deaktivasi akun memang dihapus/diganti `DELETE /users/me`, atau endpoint mobile tersebut masih diharapkan ada?

11. **Admin refresh/session lifecycle:**
   - Fakta: `LoginPage` menerima `refresh_token` dari exchange tetapi tidak menyimpan/memakainya (hanya `setAuthToken(exchange.access_token)` di `LoginPage.tsx:58-62`); search admin tidak menemukan `/auth/refresh` atau `refresh_token` usage; `logoutAdmin` hanya Firebase signOut + clear localStorage/store (`client.ts:234-240`) tanpa panggilan backend `/auth/logout`.
   - Pertanyaan owner: apakah admin memang dirancang memakai access token saja tanpa refresh/backend session revoke, atau ada kontrak yang belum terpasang?

12. **Auth session revocation vs notification/realtime boundary:**
   - Fakta: `LogoutCurrentSessionService` memanggil interface FCM token repository (`logout_current_session_service.go:138-144, 500-563`) dan `SessionEvictor` realtime (`:203-211, 403-406, 476-478, 742-744`); `UserProfileService.SelfDeleteAccount` memanggil refresh session repo + outbox + evictor (`user_profile_service.go:283-327`); `worker/ws_eviction_handler.go` mengonsumsi `user.banned` outbox.
   - Pertanyaan owner: apakah efek lintas domain (FCM deactivation, socket eviction, outbox user.banned/user.deleted) merupakan bagian resmi kontrak Identity & Access atau event/effect yang boundary-nya perlu ditetapkan secara eksplisit?

13. **`identity/auth` vs `identity/user` persistence dan DTO/profile composition:**
   - Fakta: `identity/user.UserProfileService` mengkomposisi seller/subscription/KYC/commerce restriction dan membaca `user_verifications` via `publickyc` (`user_profile_service.go:13-28, 329-673`); `identity/user.UserHandler.GetPublicUser` juga memeriksa `blockcheck` (`user_handler.go:111-123`). Beberapa tanggung jawab profile/public-card/KYC/social block tersebar di identity/user, governance/verification, governance/viewercontext, social/graph, commerce.
   - Pertanyaan owner: apakah `identity/user` adalah boundary profil identitas saja, atau termasuk komposisi public profile lintas domain?

14. **`SystemCallerID` bypass di identity checks:**
   - Fakta: `auth.IsSystemCaller`/`SystemCallerID` (`role_checker.go:28-40`) dan `AccountStatusCheckerDB.EnsureActive*`/`IsBanned` melewati pengecekan untuk system caller (`account_status_checker.go:44-47,83-86,151-152`); `RoleCheckerDB` seller capability juga bypass untuk system caller (`role_checker_db.go:56-58,169-171`); sentinel UUID dilarang sebagai row user oleh DB constraint (`000001:2359`).
   - Pertanyaan owner: apakah bypass system caller adalah bagian kontrak authorization Identity & Access dan bagaimana batasnya dinyatakan?

15. **Terminology/status role di mobile:**
   - Fakta: mobile `UserRoleParser.fromApiValue` memetakan alias legacy (`buyer`, `super_admin`, `support_admin`, `staff`, `verifier`, `moderator`) ke `user`/`admin` (`app_role.dart:111-143`), sedangkan DB `users.role` CHECK hanya `user`/`admin` (`000001:2358`) dan actor/capability schema memakai `AdminRole = "admin"` (`actor.go:20-28`).
   - Pertanyaan owner: apakah alias legacy tersebut masih merupakan kontrak input yang didukung atau hanya fallback client lama?

### 8.2 Ringkasan fakta vs ketidakpastian

**Facts yang kuat (CONFIRMED):**
- Auth/JWT/session/refresh rotation/logout/session management berada di `identity/auth`.
- Capability storage/management/catalog/actor resolution berada di `platform/capability`, tetapi middleware-nya di `middleware` dan endpoint admin-nya di `platform/admin`.
- Account creation/linking saat ini juga melakukan SQL langsung di `auth_handler.go`, di luar `UserRepository`.
- Account status dimutasi oleh auth, platform/admin, dan moderation worker.
- Seller identity/market authority melibatkan `identity/auth`, `platform/capability`, `identity/user`, dan commerce seller/subscription.
- Address berada di `identity/address` dengan dependency geography + commerce/forsale.
- Profile publik mengkomposisi data lintas identity, commerce, governance (KYC/restriction/viewercontext), dan social block.
- Mobile, admin, website memiliki kontrak pemakaian yang berbeda terhadap endpoint Identity & Access.

**Unverified / membutuhkan runtime atau keputusan owner:**
- Semua perilaku runtime end-to-end (login/logout/refresh/eviction/ban/restore/terms) tidak dijalankan dalam audit ini.
- Apakah route `/users/:id/deactivate` sengaja dihapus atau tertinggal di client.
- Apakah admin sengaja tidak memakai refresh token/backend logout.
- Status bisnis `user_profiles.is_verified`, `user_capabilities.resource_id`, `user_capabilities.expires_at`.
- Penempatan domain yang tepat untuk role/capability/admin account lifecycle/seller identity/terms/address.
- Apakah semua akses lintas domain (FCM deactivation, realtime eviction, moderation worker update user status) adalah kontrak resmi atau sekadar implementasi saat ini.

---

## 9. Source References

### 9.1 Backend identity/auth
- `backend/internal/identity/auth/entity/refresh_session.go:1-130`
- `backend/internal/identity/auth/application/token_service.go:1-302`
- `backend/internal/identity/auth/application/logout_current_session_service.go:1-797`
- `backend/internal/identity/auth/infrastructure/repository/refresh_session_repository.go:1-432`
- `backend/internal/identity/auth/delivery/http/auth_handler.go:1-1400+`
- `backend/internal/identity/auth/delivery/http/dto/auth_dto.go:1-103`
- `backend/internal/identity/auth/role_checker.go:1-86`
- `backend/internal/identity/auth/role_checker_db.go:1-394`
- `backend/internal/identity/auth/account_status_checker.go:1-219`

### 9.2 Backend identity/user, username, address
- `backend/internal/identity/user/domain/entity/user.go:1-92`
- `backend/internal/identity/user/domain/entity/user_profile.go:1-105`
- `backend/internal/identity/user/domain/entity/{locale.go,phone.go}`
- `backend/internal/identity/user/application/user_profile_service.go:1-760+`
- `backend/internal/identity/user/application/{public_profile_identity_projection.go,user_public_origin.go}`
- `backend/internal/identity/user/repository/user_repository.go:1-190+`
- `backend/internal/identity/user/infrastructure/repository/user_repository_impl.go` (SQL `users`/`user_profiles`/`user_follows`, role query `:907-923`, counts `:932-949`, username `:962-976`)
- `backend/internal/identity/user/delivery/http/user_handler.go:1-700+`
- `backend/internal/identity/user/delivery/http/dto/user_response.go:1-...`
- `backend/internal/identity/username/validation.go:1-80`
- `backend/internal/identity/address/entity/address.go:1-160+`
- `backend/internal/identity/address/entity/public_origin.go:1-90`
- `backend/internal/identity/address/application/address_service.go:1-710+`
- `backend/internal/identity/address/repository/address_repository.go:1-...`
- `backend/internal/identity/address/repository/public_origin.go:1-...`
- `backend/internal/identity/address/infrastructure/repository/address_repository_impl.go:1-430+`
- `backend/internal/identity/address/delivery/http/address_handler.go:1-530+`

### 9.3 Backend capability/admin/bootstrap/middleware/wiring
- `backend/internal/platform/capability/capability.go:1-...`
- `backend/internal/platform/capability/catalog.go:1-160+`
- `backend/internal/platform/capability/full_access.go:1-75`
- `backend/internal/platform/capability/market_authority.go:1-40`
- `backend/internal/platform/capability/entity/user_capability.go:1-130`
- `backend/internal/platform/capability/entity/actor.go:1-220+`
- `backend/internal/platform/capability/capability_checker.go:1-240+`
- `backend/internal/platform/capability/bootstrap_service.go:1-200`
- `backend/internal/platform/capability/context.go:1-160`
- `backend/internal/platform/capability/infrastructure/actor_resolver.go:1-130`
- `backend/internal/platform/capability/role_querier_adapter.go:1-155`
- `backend/internal/platform/capability/repository/capability_repository.go:1-120`
- `backend/internal/platform/capability/infrastructure/repository/capability_repository_impl.go:1-460+`
- `backend/internal/platform/capability/application/capability_service.go:1-400+`
- `backend/internal/platform/capability/delivery/http/capability_handler.go:1-220+`
- `backend/internal/platform/capability/invariant/invariant.go:1-130`
- `backend/internal/platform/bootstrap/service.go:1-280`
- `backend/internal/platform/admin/application/admin_service.go:1-450+`
- `backend/internal/platform/admin/delivery/http/{admin_handler.go:1-620+,role_handler.go:1-150}`
- `backend/internal/platform/admin/infrastructure/repository/admin_repository_impl.go:1-760+`
- `backend/internal/middleware/{auth.go,hishumi_auth.go,hishumi_strict_browse.go,user_lookup.go,actor_context.go,capability_middleware.go,role_middleware.go,active_account_middleware.go}`
- `backend/internal/serverboot/dependencies.go:540-580, 840, 1050-1210, 2355-2362, 3269-3273, 3630, 3703`
- `backend/internal/worker/moderation_event_handler.go:17,67-75,694-753,933+`
- `backend/internal/worker/ws_eviction_handler.go:1-96`
- `backend/cmd/core_server/routes_core.go:124-154, 160-290, 690-717, 778-1012, 1637`
- `backend/cmd/bootstrap-admin/main.go:1-140`
- `backend/cmd/dev-firebase-admin/{main.go,provision.go}`
- `backend/cmd/README.md`

### 9.4 Database/migration source
- `backend/migrations/000001_canonical_schema.up.sql`:
  - `addresses` `:619-639`; constraints/indexes/FKs `:2417-2418, 2747-2749, 3085-3094`
  - `auth_refresh_sessions` `:720-742`; constraints/indexes/FKs `:2433-2438, 2765-2768, 3109-3112`
  - `fcm_tokens` `:1104-1119`; indexes `:2826-2829`
  - `user_capabilities` `:2251-2259`; constraints/indexes/FKs `:2695-2698, 3011-3014, 3055, 3437-3440`
  - `user_profiles` `:2278-2300`; constraints/indexes/FKs `:2705-2710, 3019-3020, 3451-3452`
  - `users` `:2344-2360`; constraints/indexes `:2719-2722, 3025-3028, 3056`
  - `seller_profiles` `:2052-2066`; constraints/indexes/FKs `:2661-2664, 2977-2978, 3403-3404`
  - `seller_subscriptions` `:2092-...`
  - `user_verifications` `:2301-2328`; `verified_nik_bindings` `:2382-2389`
  - `user_blocks` `:2245-...`; `user_follows` `:2261-...`; `user_mutes` `:2267-...`; `user_presence` `:2273-...`
  - `platform_configs` `:1534-1540`
- `backend/migrations/000003_terms_acceptance.up.sql:23-45`
- `backend/migrations/README.md:1-55`

### 9.5 Cross-app clients
- Mobile:
  - `apps/mobile/lib/domains/user/identity/authentication/data/datasources/auth_api_datasource.dart:21-190`
  - `apps/mobile/lib/domains/user/profile/data/datasources/user_api_datasource.dart:31-270`
  - `apps/mobile/lib/domains/user/profile/data/datasources/address_api_datasource.dart:14-64`
  - `apps/mobile/lib/domains/user/identity/authentication/presentation/providers/auth_controller.dart:1-340, 1588, 2503, 2604, 2774, 2841, 2845-3130, 3160, 3845`
  - `apps/mobile/lib/domains/user/identity/authentication/presentation/providers/credential_gate.dart`
  - `apps/mobile/lib/core/api/interceptors/auth_interceptor.dart:273,303-362,510+`
  - `apps/mobile/lib/core/api/config/api_config.dart:39-93`
  - `apps/mobile/lib/shared/services/local_storage_service.dart:14`
  - `apps/mobile/lib/domains/user/identity/authentication/domain/entities/{auth_user.dart,auth_session.dart,hishumi_session_credential.dart}`
  - `apps/mobile/lib/core/src/auth/{app_role.dart,permission_helper.dart}`
  - `apps/mobile/lib/domains/user/profile/data/models/api/user_api_models.dart:1-560`
  - `apps/mobile/lib/domains/user/identity/authentication/presentation/screens/{sign_in_screen,sign_up_screen,verify_email_screen,complete_profile_screen,login_sessions_screen}.dart`
  - `apps/mobile/lib/domains/user/profile/presentation/screens/account_management_screen.dart:66-67,239`
- Admin:
  - `apps/admin/src/pages/LoginPage.tsx:1-160`
  - `apps/admin/src/hooks/useAuth.ts:1-210`
  - `apps/admin/src/hooks/useCapabilities.ts:1-180`
  - `apps/admin/src/store/authStore.ts:1-55`
  - `apps/admin/src/lib/firebase.ts:1-18`
  - `apps/admin/src/lib/api.ts`, `apps/admin/src/lib/api/client.ts:1-245`
  - `apps/admin/src/lib/api/{platform.ts:72-145,users.ts:1-94}`
  - `apps/admin/src/lib/permissions.ts:1-20`
  - `apps/admin/src/components/auth/RequireCapability.tsx:1-55`
  - `apps/admin/src/App.tsx` route capability gates
  - `apps/admin/src/pages/{AdminsPage.tsx:14-200,AdminDetailPage.tsx:1-420,UsersPage.tsx}`
- Website:
  - `apps/web/src/lib/api.ts:55-110, 318-392`
  - `apps/web/src/types/user.ts:1-...`
  - `apps/web/src/components/user/{public-profile.tsx,profile-lifecycle.ts,profile-posts.tsx}`
  - `apps/web/src/app/privacy/page.tsx:151`
  - `apps/web/README.md:1-12`

### 9.6 Verification commands used (read-only)
- `git status --porcelain=v2 --branch`, `git rev-parse HEAD`
- File reads/listing via PowerShell `Get-Content`, `Get-ChildItem`, `Select-String`
- Grep/search source untuk tabel, endpoint, import, dan symbol (tanpa eksekusi aplikasi/test/migration)

---

**END OF PHASE 0.2 — Identity & Access Boundary Mapping. Tidak ada perubahan source code atau database. Berhenti dan menunggu review Owner; tidak melanjutkan ke domain berikutnya.**

# P0-B — Spesifikasi Target Architecture: Identity & Access Foundation

> **Status dokumen:** **OWNER-APPROVED** — spesifikasi kontrak target Identity & Access untuk kontrak **DC-01, DC-02, DC-03, DC-04, DC-05, DC-06, DC-08, DC-09, dan DC-10** sesuai penamaan tugas P0-B. Dokumen ini bukan persetujuan implementasi, bukan migration plan, dan bukan perubahan kontrak API.
>
> **Acuan wajib:** `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`), `docs/architecture/TARGET_ARCHITECTURE.md`, `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`, dan `docs/architecture/archive/discovery/PHASE_0_2_IDENTITY_ACCESS_BOUNDARY.md`. Seluruh keputusan Owner yang tercatat di `OWNER_DECISIONS.md` bersifat mengikat dan tidak dibuka ulang di dokumen ini.
>
> **Batas tugas:** Dokumentasi saja. Tidak ada perubahan source code, database, migration, konfigurasi, deployment, build, test, atau Git yang dilakukan. Audit dilakukan secara statis pada repository; tidak ada build/test/migration/query database/worker/server yang dijalankan. Perilaku runtime/live tetap **UNVERIFIED**.

---

## 1. Tujuan, Ruang Lingkup, dan Konvensi

### 1.1 Tujuan

1. Menetapkan **ownership** dan **single-writer authority** setiap data Identity & Access berdasarkan keputusan Owner dan kondisi source aktual.
2. Menetapkan **target boundary dan tanggung jawab** untuk kontrak:
   - **DC-01 — User Identity & Account Status**
   - **DC-02 — User Profile**
   - **DC-03 — Authentication & Session**
   - **DC-04 — Actor Context & SystemCallerID**
   - **DC-05 — Role & Capability**
   - **DC-06 — Public Profile Projection**
   - **DC-08 — Terms Acceptance**
   - **DC-09 — Address**
   - **DC-10 — Legacy Capability Fields**
3. Menetapkan kontrak/alur **authentication, refresh, logout, revocation, dan session eviction**, lifecycle account status, role/capability, actor fail-closed, terms, address, public projection, serta penanganan field legacy.
4. Mencatat **FAKTA** implementasi saat ini dengan path file dan simbol kode, **KEPUTUSAN OWNER** yang mengikat, **REKOMENDASI** teknis, **OPEN QUESTION**, dan **UNVERIFIED**.
5. Menetapkan acceptance criteria review sebelum pekerjaan desain/implementasi lanjutan.

### 1.2 Ruang lingkup

- Audit statis backend Identity/Auth/User/Address/Capability/Admin/Middleware/Worker terkait, schema migration yang committed, serta client Mobile/Admin/Website untuk kontrak Identity & Access.
- Kontrak target lintas-domain yang menyentuh identity, account status, session, role/capability, terms acceptance, address, public projection, legacy fields, dan SystemCallerID.
- **Call-site inventory `SystemCallerID`** pada source non-test dan constraint database terkait.

### 1.3 Di luar lingkup

- Spesifikasi endpoint/DTO/payload JSON baru, nama interface/package final, DDL/migration final, atau desain implementasi.
- Katalog lengkap event bisnis (mengikuti batas `P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md` untuk DC-11/DC-12).
- Menetapkan ulang aturan bisnis Owner, menetapkan ownership domain baru, atau mengubah keputusan `B-01`–`B-20`.
- Review KYC/bank/withdrawal (`B-07`/`B-08`/`B-11`), aturan seller authority (`B-01`/`B-15`), atau larangan self-review (bukan bagian keputusan P0-B; tidak dijadikan prasyarat P0-B).
- Perubahan source code, database, migration, konfigurasi, deployment, atau operasi build/test/database/Git.

### 1.4 Konvensi label

- **FAKTA** — terverifikasi langsung dari source/migration repository pada audit ini, atau tercatat di dokumen Phase 0/1 yang dirujuk.
- **KEPUTUSAN OWNER** — aturan mengikat dari `OWNER_DECISIONS.md` (`B-01`–`B-20`); tidak dibuka ulang.
- **REKOMENDASI** — usulan teknis/arsitektur yang memerlukan review/persetujuan; bukan keputusan bisnis Owner.
- **OPEN QUESTION** — hal yang belum diputuskan atau membutuhkan klarifikasi/review teknis; bukan asumsi.
- **UNVERIFIED** — perilaku runtime/live, database live, provider, worker aktif, atau test yang tidak dijalankan/diperiksa.

### 1.5 Repository state

**FAKTA:** Branch `main`, HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01`; `docs/architecture/` berstatus untracked; tidak ada perubahan tracked working tree. Pemeriksaan dilakukan dengan membaca source/migration dan pencarian statis; tidak ada runtime/database live yang diperiksa.

---

## 2. Acuan Keputusan Owner dan Pemetaan Kontrak

### 2.1 Keputusan Owner yang mengikat untuk P0-B

| Keputusan Owner | Substansi yang mengikat P0-B | Konsekuensi arsitektur |
|---|---|---|
| **`B-14`** | Terms acceptance dimiliki Identity; konten/versi terms dimiliki Platform; acceptance menyimpan versi + timestamp; address milik Identity dan dikonsumsi Commerce lewat kontrak eksplisit; `user_verifications.status` source of truth KYC; `user_profiles.is_verified` bukan otoritas KYC; `user_capabilities.resource_id`/`expires_at` bukan kontrak aktif; capability grant bersifat general action-level tanpa scope objek/expiry; field legacy dihapus hanya setelah dependency dan migration checks. | Ownership terms acceptance/address; larangan memakai `is_verified` sebagai KYC; `resource_id`/`expires_at` tidak masuk kontrak target; removal gate wajib. |
| **`B-16`** | Identity memiliki seluruh lifecycle `users.account_status`; Admin dan Moderation meminta perubahan melalui kontrak Identity; Governance/Moderation memiliki policy dan reason definitions; Identity memiliki transisi aktual; worker tidak boleh menulis account status di luar kontrak Identity. | Satu command/transisi Identity untuk account status; worker/admin delivery tidak menulis tabel langsung. |
| **`B-17`** | Identity memiliki user role; role canonical hanya `user` dan `admin`; backend source of truth; Platform/Governance memiliki capability catalog dan capability grants; role admin tidak otomatis memberi semua capability; mobile tidak memperlakukan legacy role alias sebagai role aktif; alias dihapus setelah consumer/data compatibility checks; jangan mengarang role. | Pemisahan role (Identity) vs capability catalog/grants (Platform/Governance); kontrak role canonical; legacy alias tidak menjadi kontrak aktif. |
| **`B-18`** | Identity mencatat terms acceptance; Platform mengelola konten/versi terms; acceptance memuat versi + timestamp; address milik Identity dikonsumsi Commerce via kontrak eksplisit; `user_verifications.status` KYC source of truth; `user_profiles.is_verified` bukan otoritas KYC; `user_capabilities.resource_id`/`expires_at` di luar kontrak aktif. | Sama dengan `B-14`; penegasan boundary terms/address/KYC/legacy capability fields. |
| **`B-19`** | Transisi penting wajib reliable events; notifikasi user untuk perubahan penting KYC, bank, withdrawal, pembatasan/pemulihan akun, dan aktivitas transaksi penting; notifikasi admin untuk actionable tasks; internal retry/worker/reconciliation tidak boleh membuat notifikasi user; bank rejection wajib reason + audit; FCM, realtime, session eviction, dan outbox wajib memiliki kontrak lintas-domain formal; Identity memiliki account status dan session-change contracts; domain lain memakai kontrak tersebut, bukan bypass. | Account status/session changes menghasilkan event andal; Identity memiliki kontrak effects; efek FCM/realtime melalui kontrak formal; internal retry tidak memicu notifikasi user. |
| **`B-20`** | `SystemCallerID` hanya untuk operasi internal legitimate, dibatasi, diaudit, dan tidak boleh dipakai untuk melewati security checks; mobile self-deactivation memakai `DELETE /users/me`; route lama `/users/:id/deactivate` tidak perlu dipertahankan bila tidak diperlukan; admin session wajib mendukung refresh, logout, dan backend revocation; auth admin tidak boleh hanya bergantung pada access token yang disimpan lokal. | Batas ketat SystemCallerID; kontrak deactivation mobile; kontrak sesi admin yang lengkap. |
| **`B-13`** | Audit tindakan admin penting memuat actor, action, affected object, timestamp, reason bila relevan; audit tidak pernah memuat password, token, NIK asli, atau nomor rekening lengkap. | Audit transaksional untuk perubahan status/role/capability/session penting; batas data sensitif. |
| **`B-01`/`B-15`** | Identity memiliki identitas dan account status; Commerce/Seller memiliki aturan seller authority (account status + seller profile + subscription); Platform/Capability hanya menegakkan capability, bukan pemilik aturan seller authority; KYC bukan penentu seller authority. | Identity tidak memiliki aturan seller authority; public projection seller display memakai fakta Commerce via kontrak. |
| **`B-03`/`B-05`/`B-07`/`B-08`/`B-11`/`B-12`** | Retensi/privacy NIK/evidence; KYC bank/withdrawal; ownership review KYC vs rekening; provider gate. | Bukan ownership Identity; P0-B hanya memastikan Identity tidak menulis/mengklaim data tersebut dan public projection tidak membocorkannya. |

### 2.2 Pemetaan ID kontrak P0-B ke inventaris Phase 1

**Catatan:** Penamaan/penomoran kontrak pada tugas P0-B berbeda dari penomoran baris di `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`; dokumen ini memakai nama kontrak sesuai tugas P0-B dan tidak mengubah inventaris Phase 1. Pemetaan berikut hanya rujukan silang agar tidak terjadi salah baca.

| Kontrak P0-B | Rujukan Phase 1 (`PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`) | Catatan |
|---|---|---|
| **DC-01 — User Identity & Account Status** | DC-01 (gerbang otentikasi/eligibility akun), DC-02 (satu jalur perubahan `users.account_status`), sebagian DC-03 (efek status akun/sesi) | P0-B menggabungkan identitas inti + lifecycle status + kontrak perubahan status. |
| **DC-02 — User Profile** | Tidak ada baris tunggal; terkait DC-06 (identitas/profil) dan kepemilikan Identity di `TARGET_ARCHITECTURE.md` §5–§6 | Profile sendiri, self-profile, verifikasi email/phone, dan batas terhadap KYC/seller. |
| **DC-03 — Authentication & Session** | DC-03 (lifecycle sesi, refresh/logout/revoke, deaktivasi, efek lintas-domain) | Mencakup alur auth/refresh/logout/revocation/eviction dan klarifikasi sesi admin/route mobile. |
| **DC-04 — Actor Context & SystemCallerID** | DC-04 (identitas layanan internal pengganti sentinel) | Mencakup ActorResolver, fail-closed, batas SystemCallerID, dan call-site inventory. |
| **DC-05 — Role & Capability** | DC-05 (ownership/perubahan role) + DC-10 (capability catalog/grants) | Role milik Identity; capability catalog/grants milik Platform/Governance. |
| **DC-06 — Public Profile Projection** | DC-06 (query profil publik) + DC-21 (proyeksi KYC boolean) + sebagian DC-07 (public origin line/map location) | Batas data publik yang boleh diekspos dan komposisi lintas-domain. |
| **DC-08 — Terms Acceptance** | DC-08 (Platform menyediakan konten/versi) + DC-09 (Identity mencatat acceptance) | Platform pemilik konten/versi; Identity pemilik record acceptance. |
| **DC-09 — Address** | DC-07 (address query ke Commerce) + sebagian DC-14 (geography reference) | Identity pemilik address; Commerce konsumen via kontrak eksplisit. |
| **DC-10 — Legacy Capability Fields** | DC-10 (bagian `B-14`/`B-18` tentang `resource_id`/`expires_at` di luar kontrak aktif) + legacy `is_verified`/role alias yang dirujuk DC-06/DC-05 | Dependency check dan removal gate; bukan penambahan semantik baru. |

### 2.3 Prinsip target architecture yang dirujuk

Mengikuti `TARGET_ARCHITECTURE.md` §4 dan §7–§12 (tanpa diulang seluruhnya):

- **AP-01/AP-02** — domain memiliki data dan aturan; satu jalur tulis aplikasi resmi; komunikasi lintas-domain eksplisit dan terarah (query/command contract untuk keputusan langsung; event/outbox untuk efek samping/proyeksi).
- **AP-04** — transaksi lokal + transactional outbox; error outbox tidak boleh diabaikan.
- **AP-05** — fail-closed authorization; resource ownership diperiksa domain pemilik.
- **AP-07** — worker adalah delivery mechanism, bukan domain authority.
- **AP-09/AP-11/AP-12** — kontrak API/client eksplisit; keputusan Owner mengikat; migrasi bertahap, tidak big-bang.
- **DC-11/DC-12 (P0-A)** — AuditPort dan Outbox/Event Envelope adalah fondasi lintas-domain yang disetujui terpisah; P0-B memakai kontrak tersebut untuk audit/event Identity tanpa mendefinisikan ulang detailnya.

---

## 3. Audit Kondisi Implementasi Saat Ini (FAKTA)

> Seluruh butir di bagian ini adalah **FAKTA statis** dari source/migration repository; perilaku runtime/live tetap **UNVERIFIED**.

### 3.1 Authentication, token, dan session

| Area | Bukti path/simbol dan fakta |
|---|---|
| Firebase exchange | `backend/internal/identity/auth/delivery/http/auth_handler.go` — `FirebaseExchange` (`:150-517`): verifikasi Firebase ID token (`:183-206`), advisory lock email (`:214-231, 693-705`), lookup/create/link user (`:233-349`), "single binding rule" untuk `firebase_uid` (`:304-349`), sinkronisasi `email_verified_at` (`:351-355, 733-748`), username registrasi (`:357-374, 765-802`), terms acceptance (`:376-424`), restricted completion token bila username kosong (`:433-456`), atau token pair + baris `auth_refresh_sessions` (`:458-516`). |
| SQL langsung auth handler | `auth_handler.go` menjalankan SQL langsung ke `users`/`user_profiles`: `createUser` `INSERT INTO users` (`:534-579`, `:560-564`) dan `INSERT INTO user_profiles` (`:572-576`); `bindFirebaseIdentity` `UPDATE users` (`:724-731`); `syncEmailVerifiedSnapshot` `UPDATE users` (`:733-748`); `applyRegistrationUsername` `UPDATE user_profiles` (`:765-802`); `CompleteProfile` `UPDATE user_profiles` (`:1082-1096`). |
| Token service | `backend/internal/identity/auth/application/token_service.go` — HS256; access token claims `token_type=access`, `token_use=access`, expiry dari `JWTConfig.Expiration` (`:143-170`); refresh token expiry 30 hari, `jti`, `family_id` (`:174-198`); restricted completion token `token_use=identity_completion`, `scope=identity.complete`, expiry 15 menit (`:202-224`); validator access/refresh/restricted (`:248-302`); komentar eksplisit `roles` claim hanya informasional dan authority diambil dari PostgreSQL (`:32-48`, `:64-84`). |
| Refresh rotation & reuse | `auth_handler.go:840-1000` — `RefreshToken`: validasi JWT refresh (`:855-861`), cari session berdasarkan SHA-256 `token_hash` (`:863-886`), reuse/session tidak aktif → `MarkReusedAndRevokeFamily` + commit + evict family + `401 TOKEN_REUSE` (`:886-914`), lock `users FOR UPDATE` dan tolak deleted/`account_status != active` (`:918-948`), generate pair dalam family yang sama (`:954-960`), `ConsumeAndReplace` atomik (`:962-986`). |
| Refresh session store | `backend/internal/identity/auth/entity/refresh_session.go` — status `active|consumed|revoked|reused` (`:20-37`); field `TokenHash`, `FamilyID`, `JTI`, `Status`, `FCMTokenID`, device metadata, `IPHash`; komentar raw token tidak disimpan (`:56-85`). `backend/internal/identity/auth/infrastructure/repository/refresh_session_repository.go` — `HashRefreshToken` SHA-256 hex (`:26-38`), `Create` (`:56-92`), `FindActiveByTokenHash` (`:100-125`), `ConsumeAndReplace` (`:155-192`), `MarkReusedAndRevokeFamily` (`:194-227`), `RevokeFamily`/`Count` (`:252-287`), `RevokeAllForUser`/`Count` (`:289-326`), `ListActiveByUser` (`:328-364`), `DeleteExpired` (`:366-379`). DDL `auth_refresh_sessions`: `backend/migrations/000001_canonical_schema.up.sql:720-742`; CHECK status `:742`; FK user `:3111-3112`; FK `fcm_token_id` `:3109-3110`; index `:2765-2768`. |
| Logout / session management | `backend/internal/identity/auth/application/logout_current_session_service.go` — `LogoutCurrentSession` (`:251-416`) memvalidasi token milik user, revoke family (status active), idempotent untuk status revoked, `TOKEN_REUSE` untuk consumed/reused; `LogoutAllSessions` (`:423-498`) revoke semua session + evict user + opsional deactivate semua FCM token; `ListActiveSessions` (`:569-666`) dedupe per `family_id` + enrich FCM; `RevokeSessionFamily` (`:672-761`) revoke family milik user + evict family + best-effort FCM per device. `SessionEvictor` interface (`:203-211`): `EvictSession/EvictFamily/EvictUser`; di-wire ke `realtimeHub` di `backend/internal/serverboot/dependencies.go:1055-1059`. |
| FCM dependency di auth | `logout_current_session_service.go:138-144` mendefinisikan `logoutFCMTokenRepository` dan memanggil `DeactivateByToken`/`DeactivateByUserAndDevice`/`DeactivateAllByUser` (`:500-563`, `:763-793`); auth handler mengimpor repository notification (`auth_handler.go:15,53`). |
| Auth routes | `backend/cmd/core_server/routes_core.go:123-154`: publik `POST /api/v1/auth/firebase/exchange`, `/auth/refresh`, `/auth/complete-profile` (`:127-129`); grup `authRoutes` dengan `HiShumiAuthMiddleware` + `UserLookupMiddleware` (`:145-147`) untuk `POST /auth/logout`, `/auth/logout-all`, `/auth/terms/accept`, `GET /auth/sessions`, `DELETE /auth/sessions/:family_id` (`:148-154`). |
| Access auth middleware | `backend/internal/middleware/hishumi_auth.go:11-52` — wajib `Authorization: Bearer`, `ValidateAccessToken`, set `user_id`, `sessionID`, `familyID`, `accessExpiresAt`; gagal → 401. `backend/internal/middleware/hishumi_strict_browse.go:22-54` — browse publik: tanpa header anonim; header ada tetapi invalid → 401; valid → set `user_id`. `backend/internal/middleware/user_lookup.go:25-42` — jika `user_id` ada, cek `SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL` (`:75-82`); gagal → 401 `USER_NOT_PROVISIONED`; tidak membuat user. |
| Complete profile | `auth_handler.go:1004-1161` — wajib restricted token + scope `identity.complete`; update `user_profiles.username`; tolak akun non-active; buat full session dalam transaksi yang sama (`:1082-1148`). |
| Self-delete | `backend/internal/identity/user/application/user_profile_service.go:283-327` — `SelfDeleteAccount`: soft-delete `users.deleted_at`, `RevokeAllForUser` dalam transaksi yang sama, insert outbox `user.deleted` (`events.EventUserDeleted`, `:309-315`), commit, lalu `EvictUser`; idempotent jika sudah deleted. Route `DELETE /api/v1/users/me`: `routes_core.go:276`; handler `backend/internal/identity/user/delivery/http/user_handler.go:621-639` (204). |

### 3.2 User, profile, account status, dan multiple writer

| Area | Bukti path/simbol dan fakta |
|---|---|
| Entity user/profile | `backend/internal/identity/user/domain/entity/user.go:11-32` — field `User` termasuk `FirebaseUID`, `Email`, `PhoneNumber`, `EmailVerified`, `PhoneVerified`, `AccountStatus`, `DeletedAt`; `IsActive()` = `account_status == active && deleted_at == nil`. `user_profile.go:11-43` — `UserProfile` termasuk `IsVerified`; `UpdateProfileInput` (`:96-105`) tidak memuat `preferred_lang`, `date_of_birth` (input ada `Gender`). |
| Single-writer claim vs kenyataan | `backend/internal/identity/user/repository/user_repository.go:11-14` menyatakan repository adalah "SINGLE SOURCE OF TRUTH ... NO direct SQL access to users/user_profiles should exist outside this repository". **FAKTA pelanggaran:** `auth_handler.go` menulis langsung `users`/`user_profiles` (lihat §3.1); `backend/internal/platform/admin/infrastructure/repository/admin_repository_impl.go:357-381` `UpdateUserStatus` `UPDATE users SET account_status` (`:369`) dan `UpdateUserStatusGuarded` (`:394-414`); `backend/internal/worker/moderation_event_handler.go:682-759` dan `:937-991` memakai `h.userRepo` untuk `AccountStatus = "suspended"/"active"` + `Update`; `UserProfileService.RefreshVerificationSnapshot` (`user_profile_service.go:187-276`) memakai `userRepo.Update`. |
| Status enum & schema | `backend/migrations/000001_canonical_schema.up.sql:338-342` enum `user_account_status_enum = active|suspended|banned`; tabel `users` `:2344-2360` dengan default `active`, `deleted_at`, `role` default `user`, CHECK `role IN ('user','admin')` (`:2358`), CHECK `id <> SystemCallerID` (`:2359`); index `idx_users_account_status` `:3025`, `idx_users_deleted_at` `:3026`. |
| Account status checker | `backend/internal/identity/auth/account_status_checker.go:16-27` interface `EnsureActive/GetStatus/IsBanned`; `EnsureActiveTx` (`:43-78`), `EnsureActive` (`:82-117`) mapping `deleted_at != nil → ErrAccountRemoved`, `active→nil`, `suspended→ErrAccountSuspended`, `banned→ErrAccountBanned`, default inactive; `GetStatus` (`:132-145`) mengembalikan `"removed"` jika deleted; `IsBanned` (`:150-168`); `EnsureActiveForOrderAction` (`:179-203`). Semua metode memiliki bypass `IsSystemCaller` (`:45,84,151,181`). |
| Middleware active account | `backend/internal/middleware/active_account_middleware.go:23-51` — `RequireActiveAccount` memanggil `EnsureActive`; lalu membaca `Actor.EmailVerified` (jika actor nil → `emailVerified=false` → 403 `EMAIL_VERIFICATION_REQUIRED`); response mapping 403/401 (`:56-70`). Dipasang antara lain di route order, auction, chat, address, bank account, withdraw, admin group (`routes_core.go:299-348, 600, 651, 694, 708, 749, 757, 782`). |
| Refresh menolak status non-active | `auth_handler.go:918-948` — lock user lalu tolak `deleted_at != nil` (404 `USER_NOT_FOUND`) dan `account_status != active` (403 `ACCOUNT_INACTIVE`). |
| Admin status mutations | `backend/internal/platform/admin/application/admin_service.go:118-207` `SuspendUser` (cap `governance.user.suspend`, `UpdateUserStatusGuarded` → `suspended`, `LogTx` audit metadata `reason`/`duration_days`); `ActivateUser` (cap `governance.user.activate`, tolak banned, `UpdateUserStatus active`, `LogTx`); `BanUser` (`:221-299`, tolak self-ban, cap `governance.user.ban`, idempotent jika banned, guarded → `banned`, `LogTx`, insert outbox `user.banned` dengan idempotency key transisi); `UnbanUser` (`:346-390`, cap `governance.user.unban`, hanya banned → active, `LogTx`). |
| Admin status repository | `admin_repository_impl.go:335-414` — `GetUserStatus`, `UpdateUserStatus` (`UPDATE users SET account_status`), `UpdateUserStatusGuarded` (`invariant.Lock` → mutate → `invariant.Verify`). |
| Moderation worker | `moderation_event_handler.go:682-759` — `handleUserAction` dalam tx: `enforceLifecycle`, `invariant.Lock`, `userRepo.GetByIDForUpdate`, idempotent jika suspended, set `AccountStatus="suspended"` + `userRepo.Update`, `invariant.Verify`. `:937-991` `handleUserRestored` set `AccountStatus="active"` + `userRepo.Update` (tolak banned; tidak memakai invariant lock/verify). |
| Profile service | `user_profile_service.go:98-130` dependency: `userRepo`, `sellerRepo`, `subscriptionRepo`, `outboxRepo`, `firebaseClient`, `db`, `refreshSessionRepo`, `commerceGovRepo`, `sessionEvictor`; imports `commerce/seller`, `commerce/subscription`, `commerce/governance/commercegov`, `governance/verification/publickyc`, `governance/viewercontext`, `platform/capability`, `platform/events`, `platform/mediaresolve`, `platform/outbox` (`:13-28`). `GetPublicProfile` (`:338-494`) mengomposisi `GetPublicInfo` + seller state + lifecycle coarsening + `publickyc.LoadVerified` + address public origin/map + social media; `GetMyProfile` (`:498-540`) mengomposisi user/profile/roles + seller state + commerce restriction (tx terpisah `:630-672`). |
| Profile handler | `user_handler.go:94-143` `GetPublicUser` (block check bidirectional via `pkg/blockcheck` `:111-123`, lalu `GetPublicProfile`); `GetMyProfile` (`:146-165`); `UpdateMyProfile` (`:168-407`): username immutable setelah establishment (`:218-247`), phone change clears verification (`:269-281`), avatar/cover reference validation via `mediaresolve` (`:283-320`), social handles (`:322-329`), locale CAS `UpdatePreferredLangCAS` (`:330-362`); `SyncMyProfileLocale` (`:482-519`) NULL-only; `RefreshMyVerification` (`:575-615`); `DeleteMyAccount` (`:621-639`). |
| User repository impl | `user_repository_impl.go`: reads users `GetByID/ForUpdate/ByFirebaseUID/ByEmail/Multiple` (`:50-239`); `GetProfileByID` selects `is_verified` (`:245-317`); `GetPublicInfo` join users+user_profiles + role + follower counts, filter `u.deleted_at IS NULL` (`:332-413`); `Create` `INSERT INTO users` (`:519-539`); `Update` menulis `email/phone/phone_verified/account_status/email_verified_at/phone_verified_at` (`:541-571`); `SoftDeleteUser` set `deleted_at` (`:573-583`); profile update (`:585-678`), locale CAS (`:820-900`); `GetRoles/HasRole` `SELECT role FROM users` (`:906-929`); follower counts from `user_follows` (`:935-953`); username query (`:959-988`). |
| Account creation/auth terms | `auth_handler.go` membuat user baru `active` + profile tanpa `is_verified` eksplisit (default schema `false`): `INSERT INTO users ... VALUES (..., "active", ...)` (`:560-564`), `INSERT INTO user_profiles (user_id, username, ...)` (`:572-576`). |

### 3.3 Role, capability, actor, dan middleware

| Area | Bukti path/simbol dan fakta |
|---|---|
| Role predicate | `backend/internal/identity/auth/role_checker.go:42-50` interface `RoleChecker` (`IsAdmin`, `HasActiveSellerCapability`, `IsSeller`); `role_checker_db.go:42-50` `IsAdmin` membaca `users.role == "admin"` — komentar eksplisit tanpa system/UUID bypass (`:34-41`). |
| Seller authority di auth | `role_checker_db.go:56-106` `HasActiveSellerCapabilityTx` = `accountActive && seller_profiles exists && active in-window seller_subscriptions` (memakai `capability.CanonicalMarketAuthorityVerdict`); `:108-156` `HasSellerAccountAuthorityTx` (account active + seller profile, tanpa subscription); `:158-232` `HasActiveSellerCapability`; `:247-268` `IsSeller` = exists `seller_subscriptions` (bukan `seller_profiles`). Bypass `IsSystemCaller` di `:57,124,170`. |
| Role setter | `role_checker_db.go:310-383` `SetRole`: validasi role `{user,admin}` (`:316-324`), tolak self-escalation admin (`:326-333`), tx: `invariant.Lock` (`:339-341`), update `users.role` (`:350`), `adminAuditLogger.LogTx` `ActionRoleChanged` (`:360-372`), `invariant.Verify` (`:374-379`). |
| Capability catalog | `backend/internal/platform/capability/capability.go:29-36` format `{cluster}.{resource}.{action}`; konstanta `:42-235`; `canonicalCapabilities` 39 capability (`:253-293`); `AllCapabilities/AllCapabilityStrings/IsValid` (`:295-333`). `catalog.go:40-55` `Catalog()` diturunkan dari universe; `criticalCapabilities` (`:110-130`); `curatedDescriptions` (`:140-182`). |
| Actor entity | `backend/internal/platform/capability/entity/actor.go:20-26` `AdminRole = "admin"`; `Actor` fields `ID/Role/Capabilities/EmailVerified/IsIdentityComplete/AccountStatus/SellerStatus` (`:41-67`); komentar role = coarse membership, bukan implicit capability (`:34-40`); `HasCapability/HasAny/HasAll` (`:85-131`); `IsAdmin` (`:133-136`); `IsProfileReady/IsSellerReady/CanCheckout` (`:142-183`). |
| Full access | `backend/internal/platform/capability/full_access.go:27-65` — `IsFullAccessAdmin(role, activeCapabilities)` = role `admin` AND active set covers entire canonical universe; `MissingCapabilities`/`MissingCapabilityStrings`. |
| Market authority canonical | `backend/internal/platform/capability/market_authority.go:31-33` — `CanonicalMarketAuthorityVerdict(accountActive, hasSellerProfile, hasActiveSubscription)`; komentar producer: `RoleCheckerDB.HasActiveSellerCapability`, `UserProfileService.getSellerState`, `UserStateQuerierAdapter.GetUserState` (`:16-27`). |
| Capability repository | `backend/internal/platform/capability/repository/capability_repository.go:18-74` interface; impl `capability_repository_impl.go`: `Create` menulis kolom `id,user_id,capability,granted_by,granted_at,revoked_at` saja (`:61-73`); `GetActiveCapability`/`ListActiveCapabilities`/`HasCapability`/`HasAny/Count` active = `revoked_at IS NULL` (`:135-231,313-399`); `CreateGrant` tx (`:265-273`); `RevokeGuarded` lock→revoke→verify (`:282-295`); `GetUserRole` `SELECT role FROM users` (`:297-311`); `ListUsersByCapability` exclude deleted (`:402-447`). Entity `user_capability.go:21-41` hanya field `ID/UserID/Capability/GrantedBy/GrantedAt/RevokedAt`; active = `RevokedAt == nil` (`:43-52`). |
| Capability service/handler | `backend/internal/platform/capability/application/capability_service.go:100-112` `ListAllCapabilities` dari `capability.Catalog()`; `GetUserAuthoritySummary` (`:141-172`) role + active caps + derived `FullAccess`/`MissingCapabilities`; `AssignCapability` (`:212-289`) cek `governance.capability.assign` (`:225-235`), tolak self-grant (`:236-241`), validasi capability (`:242-247`), duplicate check (`:249-260`), `CreateGrant` (`:267`), audit `LogSafe` (`:280-286`); `RevokeCapability` (`:296-391`) cek authority (`:309-319`), validasi, not found, larang revoke critical terakhir milik sendiri (`:340-364`), `RevokeGuarded` (`:370-378`), audit `LogSafe` (`:382-388`). Handler endpoints di `routes_core.go:998-1012` (cap `governance.capability.assign`). |
| Invariant full-access admin | `backend/internal/platform/capability/invariant/invariant.go:43` advisory lock key `9021051001`; `Count` (`:66-90`) menghitung user `role='admin'`, `deleted_at IS NULL`, `account_status='active'`, active capabilities cover `unnest(AllCapabilityStrings())`; `Verify` minimal 1 (`:92-104`); `GuardSerialized` (`:106-116`). |
| Bootstrap admin | `backend/internal/platform/bootstrap/service.go:48-113` menerima target existing human (tolak `SystemCallerID`, `:53-55,74-76,90-92,109-111`), `dryRunInTx` (`:115-160`), `bootstrapInTx` (`:162-258`) lock user, validasi active + email verified, set `users.role='admin'` + audit `LogTx` (`:208-218`), assign seluruh canonical capability dengan `grantedBy=nil` (`:222-240`). CLI `backend/cmd/bootstrap-admin/main.go` (lihat Phase 0.2 §2.6). |
| Actor resolver | `backend/internal/platform/capability/infrastructure/actor_resolver.go:30-35` interface `UserStateQuerier`; `ResolveActor` (`:52-93`) query user state atomik + `ListActiveCapabilities`, membentuk `Actor`. `role_querier_adapter.go:44-124` `GetUserState` satu query join `users`, `user_profiles`, lateral `seller_subscriptions`, lateral any subscription, lateral `seller_profiles`; `sellerStatus` active hanya jika `CanonicalMarketAuthorityVerdict(accountStatus=="active", hasProfile, activeInterval)` (`:106-117`), else `expired` bila ada subscription (`:119-122`). |
| Middleware actor fail-open | `backend/internal/middleware/actor_context.go:59-110` `ActorContextInject`: jika `user_id` tidak ada → lanjut; jika `ResolveActor` error → **lanjut tanpa actor** (komentar eksplisit `:51-58, 80-92`), hanya log warning. `capability_middleware.go:62-88` `RequireCapability` dan `:116-147` `RequireAnyCapability`: actor nil → 401, tanpa capability → 403, tanpa fallback role/kategori; `RequireActor` (`:161-174`); `WithCapabilityCheck` (`:191-210`). `role_middleware.go:52-78` `RequireAdminMiddleware` (IsAdmin dari DB), `:82-114` `RequireSellerMiddleware` (HasActiveSellerCapability), `:122-147` `RequireSellerIdentityMiddleware` (IsSeller). |
| Route middleware composition | `routes_core.go:238-243`: grup `v1` memasang `ErrorHandler`, `HiShumiAuthMiddleware`, `UserLookupMiddleware`, `ActorContextInject`. `v1Browse` (`:167-171`) memakai `StrictBrowse...`, `UserLookup`, `ActorContextInject`. Admin group (`:780-784`) memakai `RequireActiveAccount` + `RequireAdminMiddleware`; route admin individual memasang `RequireCapability` (mis. `:787-789`, `:976-1012`). |
| Direct SQL lintas domain di capability | `role_querier_adapter.go` membaca `users`, `user_profiles`, `seller_subscriptions`, `seller_profiles` langsung; `user_repository_impl.go:935-953` membaca `user_follows`; `admin_repository_impl.go` membaca `user_verifications`, `financial_accounts`, `seller_reputation_state`, `payments`, `user_warnings`, dll (`:198-332`); `user_profile_service.go`/`user_handler.go` membaca `sellerRepo/subscriptionRepo/commerceGovRepo/publickyc/addressRepo/blockcheck` langsung melalui import (`:13-28`, `user_handler.go:18-23`, `user_public_origin.go:7-11`). |

### 3.4 Terms acceptance

**FAKTA:**
- Migration `backend/migrations/000003_terms_acceptance.up.sql:23-45`: tabel `terms_acceptances` (`id`, `user_id`, `doc_type` default `'terms'` CHECK `doc_type='terms'`, `doc_version` non-empty max 64, `accepted_at` default `NOW()`, `created_at`; PK; UNIQUE `(user_id, doc_type, doc_version)`; FK `user_id → users(id)`; index `user_id`). Seed `platform_configs` key `terms_active_version` dengan value NULL (dormant) (`:41-45`).
- `auth_handler.go:73-147`: `termsAcceptanceDocType = "terms"`, `termsActiveVersionConfigKey = "terms_active_version"`, `normalizeTermsVersion` (`:83-94`), `getActiveTermsVersion` membaca `platform_configs` langsung via tx (`:96-119`), `recordTermsAcceptance` `INSERT ... ON CONFLICT DO NOTHING RETURNING accepted_at` + fallback select untuk idempotent re-acceptance (`:124-147`).
- Aturan exchange (`auth_handler.go:376-424`): user baru (`created`) wajib mengirim `terms_accepted_version` persis sama dengan active version bila active version terkonfigurasi; mismatch/absent → 422; jika no active version → tidak memblokir; acceptance ditulis dalam tx yang sama dengan create user. User existing tidak diblokir; bila versi yang dikirim sama dengan active (atau active kosong) lalu dicatat; selain itu diabaikan.
- `AcceptTerms` (`auth_handler.go:1170-1230`): endpoint authenticated `POST /api/v1/auth/terms/accept` (`routes_core.go:152`); validasi `version` harus sama dengan active version; bila active version kosong → 422 `TERMS_VERSION_NOT_CONFIGURED`; `accepted_at` server-generated; response `user_id/doc_type/doc_version/accepted_at`.
- Mobile mengirim `terms_accepted_version` pada exchange flow signup; konstanta `kTermsDocumentVersion = '2026-12-16'` (`apps/mobile/lib/domains/user/profile/data/datasources/user_api_datasource.dart:25-38,60-80`); login/session restore tidak mengirim.

### 3.5 Address

**FAKTA:**
- Schema `addresses` `000001_canonical_schema.up.sql:619-642`: `id`, `user_id`, `nickname`, wilayah (`province_id/name`, `city_id/name`, `district_id/name`, `village_id/name`), `street_address`, `postal_code`, `latitude/longitude`, `is_primary`, `is_available_for_checkout`, `notes`, `is_map_location_shared`; CHECK map shared requires coordinates (`:641`); index primary partial / unique active primary per user / user_id (`:2747-2749`); FK `user_id → users(id) ON DELETE CASCADE` (`:3091-3092`); FK wilayah → `canonical_geographies(code)` (`:3085-3094`).
- Entity `address/entity/address.go` (dibaca Phase 0.2 §2.3; komentar tidak ada recipient/phone; limit & error primary) dan `address/entity/public_origin.go:5-63`: `BuildPublicOriginSummary` hanya `"City, Province"` (tanpa street/district/village/postal/coordinates); `BuildPublicMapLocation` hanya jika `IsMapLocationShared` dan koordinat ada.
- Service `backend/internal/identity/address/application/address_service.go`: `MaxAddressesPerAccount = 10` (`:20-23`); `LockAddressBook` di setiap mutasi (`:153,298,394,451`); geography validation wajib via `GeographyScopeValidator` (`:42-54,495-503`); `CreateAddress` (`:145-235`) address pertama primary, count check, `UnsetAllPrimary`, persist, `reconcile`; `UpdateAddress` (`:292-374`); `DeleteAddress` (`:387-433`) menolak hapus primary (`:411-413`) dan soft-delete via repo `Delete`; `SetPrimary` (`:444-490`); `reconcile` memastikan 0 aktif → tidak ada primary, 1 → primary, ≥2 → tepat satu primary (promote oldest jika tidak ada) (`:519-552`); checkout helpers (`:621-671`).
- Cross-domain coupling saat ini: `address_service.go` mengimpor `commerce/forsale/application` dan repository (`:10-11,31-40`) serta memanggil `forSaleApp.HealDeferredListings` di dalam tx mutasi address (`:223-232, 362-371, 425-432, 482-489`); jika validator/repository tidak di-wire, mutasi fail-closed.
- Routes `routes_core.go:703-718`: grup `/addresses` memakai `RequireActiveAccount` (bukan seller gate); endpoint POST/GET/PUT/DELETE/primary.
- Address dipakai untuk public origin/map location di `identity/user/application/user_public_origin.go:13-59` (delegasi ke `identity/address/repository.ResolvePublicOrigin`/`ResolvePublicMapLocation`).

### 3.6 Public profile projection

**FAKTA:**
- DTO `backend/internal/identity/user/delivery/http/dto/user_response.go:151-220` `PublicUserResponse`: `id`, `username`, `bio`, `avatar_url`, `cover_photo_url`, `followers_count`, `following_count`, `is_seller`, `is_kyc_verified`, `roles`, `created_at`, `identity` (`publiccard.UserCard`), `social_media`, `seller_tier`, `store_name/store_image_url/store_image_updated_at`, `public_origin_line`, `public_map_location`.
- `user_profile_service.go:338-494` `GetPublicProfile`: `GetPublicInfo` (`GetPublicInfo` SQL `user_repository_impl.go:332-413`, filter `u.deleted_at IS NULL`; selects `account_status`, `deleted_at` untuk coarsening; roles dari `users.role`); seller state via `getSellerState` (`:544-619`, `IsSeller` = ada `seller_subscriptions`; `HasMarketAuthority` = `CanonicalMarketAuthorityVerdict`); lifecycle = `viewercontext.CoarsenLifecycle(account_status, deleted)` (`:372-382`); KYC `is_kyc_verified` = `publickyc.LoadVerified` (`:393-400`; source of truth `user_verifications.status == approved`); avatar/cover/store/social/origin/map disuppress jika lifecycle bukan `active` (`:383-448`); `publiccard.NewWithLifecycle` (`:402-408`); `GetPublicProfile` mengembalikan `ErrPublicProfileNotFound` untuk row hilang/soft-deleted (`:36-42,346-351`).
- `publiccard.UserCard` `backend/internal/pkg/publiccard/publiccard.go:44-57` fields `id`, `username`, `avatar_url`, `lifecycle`, `followers_count`, `following_count`, `is_kyc_verified`; komentar boundary publik: email/phone/firebase_uid/account_status/legacy KYC flags/full_name tidak dibaca (`:15-25`). `New/NewWithLifecycle/BuildMany/BuildOne` (`:82-188`).
- `viewercontext.CoarsenLifecycle` `backend/internal/governance/viewercontext/viewercontext.go:29-66`: active (`account_status=active` & deleted null), unavailable (`suspended|banned`), removed (`deleted`/`removed`/`deleted_at != nil`); komentar raw enum tidak boleh keluar dari package ini.
- `GetPublicUser` `user_handler.go:94-143`: parse target id; block check bidirectional untuk viewer login (`:111-123`, `_ = h.db.WithTx` error diabaikan); `GetPublicProfile`; `ErrPublicProfileNotFound` → 404 generik (`:128-133`).
- `GetMyProfile` `user_profile_service.go:498-540`: user/profile/roles + seller state + commerce restriction (tx terpisah `:533-537, 630-672`); `UserDTO` `user_response.go:18-63` memuat `email`, `phone_number`, `account_status`, `roles`, `email_verified`, `phone_verified`, `has_seller_profile`, `seller_subscription_status`, `has_market_authority`, `commerce_restriction`, dst; `ProfileDTO` `:92-117` memuat `is_verified *bool` legacy.
- Consumer lintas domain juga membaca `users`/`user_profiles` langsung melalui SQL, contoh: `social/post/delivery/http/post_handler.go:40,70-77`; `commerce/order/rating/infrastructure/repository/order_rating_repository.go:206,286`; `pricing/promotion/monitoring/infrastructure/repository/monitoring_repository_impl.go:64-70`; `commerce/promotion/commerce_promotion_injector.go:804`; `social/post` dan `social/graph` juga memakai lifecycle/viewercontext. Ini adalah **FAKTA** ketergantungan tulis-baca langsung yang belum melalui kontrak query Identity.

### 3.7 Legacy fields

**FAKTA:**
- **`user_profiles.is_verified`**: kolom `boolean DEFAULT false NOT NULL` (`000001_canonical_schema.up.sql:2292`); dibaca di `user_repository_impl.go:245-317` (`GetProfileByID` select & assign `IsVerified`), diekspos di `user_response.go:116` (`ProfileDTO.IsVerified *bool`, `omitempty`), dibaca/di-map di admin: `admin_repository_impl.go:43` (`ListUsers`), `:214` (`GetUserDetails`), `admin_repository.go:34,57` (`UserSummary`/`UserDetails`), `admin_handler.go:125,153` (response struct) dan `:861,888` (mapping). Tidak ditemukan penulisan `is_verified = true` pada source non-test (hanya default false/insert tanpa kolom). Admin UI mengirim filter `is_verified` (`apps/admin/src/lib/api/users.ts:11-23`; `hooks/useUsers.ts:30`; `pages/UsersPage.tsx:58`), sedangkan handler `ListUsers` (`admin_handler.go:285-303`) membaca `page/page_size/q/status/role/is_admin/is_suspended/sort_by/sort_order` dan `UserListFilters` (`admin_repository.go:11-21`) tidak memiliki field `IsVerified`; **FAKTA statis:** parameter `is_verified` dari UI tidak dipetakan di handler yang diperiksa.
- **`user_profiles.is_verified` bukan KYC authority**: KYC source of truth adalah `user_verifications.status` (`000001_canonical_schema.up.sql:2301-2328`, komentar `:2321`; `user_profile_service.go:393-400` memakai `publickyc.LoadVerified`, bukan `is_verified`). **KEPUTUSAN OWNER `B-14`/`B-18`:** `is_verified` bukan otoritas KYC dan hanya boleh dihapus setelah semua consumer diperiksa.
- **`user_capabilities.resource_id` dan `expires_at`**: ada di DDL `000001_canonical_schema.up.sql:2251-2259`; constraint unique `(user_id, capability, resource_id)` (`:2695-2698`); index `idx_user_capabilities_active` `(user_id, capability) WHERE revoked_at IS NULL` (`:3011`), `by_capability` (`:3012`), `expires_at WHERE expires_at IS NOT NULL` (`:3013`); partial unique active `(user_id, capability) WHERE revoked_at IS NULL AND resource_id IS NULL` (`:3055`); FK `granted_by/users` (`:3437-3440`). Entity `user_capability.go:21-41` tidak punya field `resource_id`/`expires_at`; repository impl memilih/menulis hanya `id,user_id,capability,granted_by,granted_at,revoked_at` dan active check hanya `revoked_at IS NULL` (`capability_repository_impl.go:61-73,110-156,189-193,328-333,362-366,390-393`); pencarian source package `platform/capability` non-test tidak menemukan referensi `resource_id`/`expires_at` (kecuali `expires_at` milik seller_subscriptions di `role_querier_adapter.go:56-68`). **FAKTA:** tidak ada kode aplikasi non-test yang mengisi/membaca kedua kolom; nilai live **UNVERIFIED**.
- **Legacy role aliases**: mobile `UserRoleParser.fromApiValue` (`apps/mobile/lib/core/src/auth/app_role.dart:103-145`) memetakan alias `buyer`, `authenticated` → `user`; `super_admin`, `superadmin`, `support_admin`, `supportadmin`, `staff` → `admin`; `verifier`, `moderator` → `user`; unknown → `user`. DB CHECK role hanya `user`,`admin` (`000001:2358`). **KEPUTUSAN OWNER `B-17`:** mobile tidak boleh memperlakukan alias legacy sebagai role aktif; penghapusan alias setelah consumer/data compatibility check; jangan mengarang role.

### 3.8 Verifikasi tambahan: status middleware & handler yang membaca `user_id`

**FAKTA:** Route terproteksi `/api/v1` mendapat `user_id` dari `HiShumiAuthMiddleware` lalu `UserLookupMiddleware` memvalidasi keberadaan user non-deleted; `ActorContextInject` dapat gagal dan membiarkan request lanjut tanpa actor (`actor_context.go:80-92`). Route yang hanya memakai `GetActorFromContext`/`RequireCapability` akan gagal 401 bila actor nil, tetapi handler yang hanya membaca `user_id` (mis. `user_handler.go:409-421`, `DeleteMyAccount`, `UpdateMyProfile`, `SyncMyProfileLocale`, `RefreshMyVerification`) tidak memerlukan actor dan tetap berjalan setelah user lookup; route `RequireActiveAccount` memeriksa status DB tetapi membutuhkan `Actor.EmailVerified` (bila actor nil → 403). `v1Browse` sengaja anonymous-permissive.

### 3.9 Fakta client (Mobile, Admin, Website)

| Client | Fakta statis | Lokasi |
|---|---|---|
| **Mobile** | Firebase Auth untuk credential; `exchangeFirebaseSession` → `POST /auth/firebase/exchange` (opsional `username`, `terms_accepted_version`); refresh via `/auth/refresh`; logout current/all via `/auth/logout`, `/auth/logout-all`; sessions `/auth/sessions`, `DELETE /auth/sessions/:family_id`; self delete `DELETE /users/me`; access/refresh disimpan via secure storage + `CredentialGate`; `AuthInterceptor` menangani 401 dengan single-flight refresh terkoordinasi (production memakai owned refresh handler; owner-less 401 fail-closed). | `apps/mobile/lib/domains/user/profile/data/datasources/user_api_datasource.dart:25-81`; `.../auth_api_datasource.dart:27-189`; `apps/mobile/lib/core/api/interceptors/auth_interceptor.dart:260-389`; `local_storage_service.dart`/`credential_gate.dart`/`hishumi_session_credential.dart` (rujukan Phase 0.2 §5.1). |
| **Mobile (deactivation mismatch)** | Masih ada flow `deactivateAccount` yang memanggil `POST /users/$userId/deactivate` di `auth_api_datasource.dart:83-93` dan `user_api_datasource.dart:261-270`; layar `account_management_screen.dart:66-67,239` memanggil `authController.deactivateAccount` (`auth_controller.dart:3844-3869`); `selfDeleteAccount`/`deleteAccount` memanggil `DELETE /users/me` (`auth_api_datasource.dart:95-99`; `auth_profile_repository.dart:295`; `auth_controller.dart:3871-3885`). Backend tidak memiliki route `/users/:id/deactivate`; hanya `DELETE /api/v1/users/me` (`routes_core.go:276`) dan komentar legacy deactivate purged (`:1637`). | Lihat lokasi di kolom. |
| **Mobile (authz/UI)** | `AuthUser` menyimpan roles, accountStatus, seller fields, KYC public indicator, commerce restriction; `PermissionHelper` memakai role/isAdmin/hasMarketAuthority/accountStatus; role parser punya alias legacy; tidak ada UI capability admin. | `apps/mobile/lib/core/src/auth/permission_helper.dart:45-185`; `app_role.dart:37-145`; `auth_user.dart`/`user_api_models.dart` (Phase 0.2 §5.1). |
| **Admin** | Firebase email/password/Google login → `POST /api/v1/auth/firebase/exchange`; response berisi `access_token` + `refresh_token`; `LoginPage` hanya menyimpan `exchange.access_token` via `setAuthToken` (localStorage key `admin_token`), tidak menyimpan/memakai `refresh_token`; `useAuth` validasi `/users/me` + `/admin/me`; `client.ts` memasang `Bearer admin_token`, 401 clear token + signOut + redirect; `logoutAdmin` hanya Firebase `signOut` + clear token + store signOut, tidak ada panggilan backend `/auth/logout`; tidak ditemukan pemakaian `/auth/refresh` di source admin. | `apps/admin/src/pages/LoginPage.tsx:12-83`; `hooks/useAuth.ts:63-149`; `lib/api/client.ts:39-58,108-240`; `store/authStore.ts:37-51`; `lib/api/platform.ts:72-75` (Phase 0.2 §5.2). |
| **Admin (authorization UI)** | Route admin dibungkus `RequireCapability` (capability dari `/admin/me`); `hasCapability` hanya include string; role `admin` tidak otomatis capability; UI punya halaman users/admins/capabilities/role; audit UI memakai `governance.audit.read`. | `apps/admin/src/App.tsx:52-200`; `components/auth/RequireCapability.tsx:11-41`; `lib/permissions.ts:1-28`; `pages/AdminsPage.tsx`, `AdminDetailPage.tsx`, `UsersPage.tsx` (Phase 0.2 §5.2). |
| **Website** | Read-only publik; tidak ada login/registrasi/sesi; `fetchPublic` tanpa Authorization; hanya membaca public profile/posts/ratings; tipe `PublicUserProfile` tidak mendeklarasikan `is_kyc_verified`; lifecycle dikoarsen defensif (`active|unavailable|removed`). | `apps/web/README.md:1-12`; `apps/web/src/lib/api.ts:78-95,311-394`; `apps/web/src/types/user.ts:1-60`; `apps/web/src/components/user/profile-lifecycle.ts:27-50`; `apps/web/src/app/privacy/page.tsx:151` (Phase 0.2 §5.3). |

### 3.10 Ringkasan gap implementasi terhadap target

- **Single writer belum ditegakkan:** `users`/`user_profiles` ditulis oleh `auth_handler.go`, `UserRepository`, `admin_repository_impl.go`, moderation worker; `account_status` dimutasi auth creation, admin service/repo, moderation worker (`B-16` target).
- **Fail-open actor:** `ActorContextInject` lanjut tanpa actor saat resolve gagal; route/handler tertentu tidak memakai capability middleware; `RequireActiveAccount` bergantung juga pada actor untuk email verified.
- **SystemCallerID tersebar:** bypass di account status, seller authority, finance/refund/billing/order/social, audit suppression, webhook system checkers; `IsAdmin` tidak punya bypass (fakta positif).
- **Admin session belum memenuhi `B-20`:** hanya access token localStorage, tanpa refresh/logout/backend revocation di client; endpoint backend sudah ada.
- **Mobile deactivation mismatch:** client masih memanggil route yang tidak ada; `DELETE /users/me` sudah tersedia.
- **Legacy fields:** `is_verified`, `resource_id`/`expires_at`, role alias masih ada di schema/UI/client meski bukan kontrak aktif; dependency check dan migration belum dilakukan.
- **Cross-domain coupling:** `identity/user` dan `identity/address` mengimpor repository/application domain lain dan melakukan SQL lintas domain; capability/actor adapter membaca tabel seller/verification/profile langsung.
- **Event coverage:** `user.banned` hanya emit di `BanUser` (`admin_service.go:278-295`); `user.deleted` di `SelfDeleteAccount` (`user_profile_service.go:309-315`); `user.created`/`user.role_changed` terdaftar sebagai handler no-op di `outbox_worker.go:919-920` tetapi tidak ditemukan producer non-test; suspend/activate/unban/role/capability grant/revoke tidak ditemukan emit outbox event.
- **Runtime/live:** semua perilaku end-to-end, isi database live, seed `terms_active_version`, nilai `resource_id`/`expires_at`, status test/CI **UNVERIFIED**.

---

## 4. Ownership dan Single-Writer Authority (Target)

> **Label:** Ownership yang merujuk `B-14`/`B-16`/`B-17`/`B-18` adalah **KEPUTUSAN OWNER** yang mengikat; detail jalur teknis/single-writer adalah **REKOMENDASI** arsitektur yang mengikuti `TARGET_ARCHITECTURE.md` §6/§8–§9.

| Data/agregat | Domain pemilik | Jalur tulis aplikasi resmi (single writer) | Pembaca/konsumen yang diizinkan | Dilarang / acuan |
|---|---|---|---|---|
| `users` (identitas inti: `id`, `firebase_uid`, `email`, `phone_number`, `*_verified_at`, `deleted_at`, `account_status`, `role`) | **Identity & Access** | Identity application use case + repository internal (exchange/account creation, identity binding, verification snapshot, self-delete, account status transition, role assignment). Hanya Identity yang menulis. | Identity query contract; middleware/actor resolution via Identity/Platform contract; Admin BFF read/composition via query contract; domain lain memakai projection/contract (bukan SQL langsung). | **KEPUTUSAN OWNER `B-16`:** lifecycle `account_status` milik Identity; Admin/Moderation meminta via kontrak Identity; worker tidak menulis status di luar kontrak. **FAKTA gap:** direct SQL di `auth_handler.go`, `admin_repository_impl.go`, moderation worker. |
| `user_profiles` (username, bio, avatar/cover, social media, preferred_lang/locale_version, city/province, dll.) | **Identity & Access** | Identity profile use case + repository internal (exchange username registration/complete-profile, profile update, locale sync/CAS, verification snapshot, profile creation). | Identity self/public projection contract; Admin BFF read via contract; Discovery/Social dll. via public projection/query contract (bukan join tabel langsung). | `B-18`/`B-14`: `is_verified` bukan otoritas KYC; profile bukan pemilik KYC/seller authority. **FAKTA gap:** SQL langsung di `auth_handler.go`; banyak consumer membaca `user_profiles` langsung. |
| `auth_refresh_sessions` | **Identity & Access** | Identity auth/session use case + `RefreshSessionRepository` (exchange/complete-profile create, refresh rotate/consume, reuse revoke family, logout/logout-all/revoke-family, self-delete revoke all). | Identity session API/use case; Identity internal cleanup (`DeleteExpired`) — belum ditemukan cleanup worker non-test yang memanggil `DeleteExpired` (FAKTA pencarian; runtime **UNVERIFIED**). | Domain lain tidak menulis/membaca token/hash langsung; efek eviction/FCM lewat kontrak Identity. |
| `terms_acceptances` | **Identity & Access** (mencatat acceptance); **Platform** (konten & versi terms) | Identity auth/terms use case (exchange tx / `AcceptTerms`) sebagai satu-satunya penulis acceptance. | Identity terms query contract; Admin/Governance/compliance via query terotorisasi; Platform tidak menulis record acceptance. | **KEPUTUSAN OWNER `B-14`/`B-18`:** Identity mencatat acceptance (versi + timestamp); Platform mengelola konten/versi. |
| `addresses` | **Identity & Access** | Identity address use case + `AddressRepository` (create/update/delete soft/primary/reconcile; lock per account). | Identity self address API; Commerce/Shipping/marketplace melalui query/command contract eksplisit (order menyimpan snapshot alamat, bukan `address_id` — komentar source `address_service.go:27-29`); public projection hanya public origin/map sesuai aturan redaksi. | **KEPUTUSAN OWNER `B-18`:** address milik Identity, Commerce konsumen via kontrak eksplisit. **FAKTA gap:** `address_service.go` memanggil `commerce/forsale.HealDeferredListings` langsung dalam tx. |
| `users.role` | **Identity & Access** | Identity role use case (`RoleCheckerDB.SetRole` target dipindah/dibungkus sebagai Identity role command) + audit + invariant. | Platform/Capability ActorResolver/middleware via Identity role query contract; Admin/Governance via query/command contract. | **KEPUTUSAN OWNER `B-17`:** Identity owns user role; canonical hanya `user`/`admin`; backend source of truth; admin role tidak otomatis capability. |
| `user_capabilities` (capability catalog & grants) | **Platform/Governance** (capability catalog/grants) | Platform/Governance capability use case + repository (`CapabilityService.AssignCapability`/`RevokeCapability` and `CapabilityRepository.Create`/`Revoke` within the service-owned transaction, with mandatory `AuditPort.RecordTx`) melalui use case terotorisasi + audit. | ActorResolver/middleware via capability contract; Admin/Governance capability query; domain enforcement membaca capability context/contract. | **KEPUTUSAN OWNER `B-17`:** Platform/Governance owns catalog/grants; `B-14`/`B-18`: grants action-level tanpa object scope/expiry; `resource_id`/`expires_at` di luar kontrak aktif. Identity tidak memiliki grants, hanya role. |
| Platform config/terms content/version (`platform_configs` `terms_active_version`, konten terms) | **Platform** (bukan Identity) | Platform config/content/version use case. | Identity auth/terms membaca active version/konten melalui Platform query contract (bukan SQL langsung). | **KEPUTUSAN OWNER `B-18`/`B-14`:** Platform mengelola konten dan versi terms; Identity tidak memiliki konten/versi. **FAKTA gap:** `auth_handler.go:96-119` membaca `platform_configs` langsung. |
| `user_verifications`, KYC evidence/status, NIK binding | **Verification/KYC** (bukan Identity) | Verification application/repository (review KYC, status, evidence, NIK). | Identity public projection membaca KYC badge boolean (`is_kyc_verified`) melalui query/projection contract Verification (sumber `user_verifications.status`). | **KEPUTUSAN OWNER `B-01`/`B-02`/`B-14`/`B-18`:** Identity tidak memiliki KYC; `user_profiles.is_verified` bukan authority; tidak menulis tabel KYC. |
| `seller_profiles`/`seller_subscriptions` (seller facts/authority) | **Commerce/Seller** (PRELIMINARY boundary detail) | Commerce/Seller application/repository. | Identity public/self projection membaca seller display/authority facts via Commerce query contract (bukan repository import/SQL join). | **KEPUTUSAN OWNER `B-01`/`B-15`:** Commerce/Seller memiliki aturan seller authority; Identity menyediakan identitas/account status; Platform/Capability menegakkan capability. |
| `fcm_tokens` (device token) | **OPEN QUESTION** (saat ini dipakai auth logout + repository notification) | Saat ini `interaction/notification` repository menulis/deactivate token; auth memanggilnya langsung (`logout_current_session_service.go:138-144`). Ownership final perlu ditetapkan pada desain Identity/Interaction. | Identity session/logout memanggil kontrak deactivation FCM (bukan repository langsung); Notification/Push mengelola token. | **KEPUTUSAN OWNER `B-19`:** FCM/realtime/session eviction/outbox wajib kontrak formal; ownership `fcm_tokens` belum ditetapkan eksplisit → **OPEN QUESTION**. |

**Aturan penegakan single writer (REKOMENDASI):**

1. Setiap command Identity = satu transaksi lokal PostgreSQL yang mencakup perubahan agregat + audit wajib (AuditPort, `B-13`) + event outbox yang diwajibkan (DC-12, `B-19`). Error outbox/audit wajib tidak boleh diabaikan.
2. Tidak ada SQL langsung ke tabel Identity dari handler/auth/admin/worker/domain lain; akses melalui application/query contract atau public projection/read model. `platform/admin` adalah delivery/query/command composition, bukan pemilik tabel.
3. Worker (termasuk moderation worker) memanggil application service Identity untuk perubahan account status; bukan `UserRepository.Update` langsung (`B-16`).
4. Repository tetap internal modul; architecture/import test dan ownership registry menolak akses lintas modul (mengikuti `TARGET_ARCHITECTURE.md` §8–§9, TD-01/TD-02/TD-10).
5. Migration tabel Identity hanya ditambah oleh domain Identity (kecuali metadata platform migration); perubahan schema legacy mengikuti dependency/migration checks (`B-14`/`B-17`/`B-18`).

---

## 5. Spesifikasi Kontrak Target

> **Status bagian:** kontrak target di bawah adalah **REKOMENDASI** arsitektur/teknis yang mengikatkan diri pada **KEPUTUSAN OWNER** terkait. Detail field/DTO/endpoint tidak diwajibkan baru; bila endpoint/route disebut, itu adalah route yang sudah ada di source atau kontrak yang ditetapkan Owner (mis. `DELETE /users/me`).

### 5.1 DC-01 — User Identity & Account Status

**Provider:** Identity & Access.
**Consumer:** seluruh domain terautentikasi (eligibility/account status gate), middleware/delivery, Admin BFF, Governance/Moderation (peminta perubahan status), Background Processing, dan domain yang membutuhkan identitas/status.

#### 5.1.1 Boundary dan tanggung jawab

- Identity memiliki identitas inti (`users.id`, `firebase_uid`, `email`, `phone_number`, verifikasi timestamp), `deleted_at`, `account_status`, dan `users.role` (role dibahas di DC-05).
- Identity **tidak** memiliki KYC status/evidence/NIK, seller authority/seller profile/subscription, bank/withdrawal/ledger, capability catalog/grants, atau konten/versi terms.
- Identity menyediakan:
  - **Account eligibility/status query** untuk gate otentikasi/otorisasi dan query lintas-domain (sinkron, fail-closed bila status tidak dapat diverifikasi) — mencakup `user_id`, `account_status`, `deleted`/removed, `role`, verifikasi email/phone bila relevan; data minimum, tanpa PII mentah.
  - **Account status change command** untuk Admin/Governance/Moderation (sinkron) — satu-satunya jalur perubahan `users.account_status` (detail §5.1.3).
  - **Account status/identity events** melalui DC-12 untuk efek lintas-domain (session eviction, FCM, notifikasi user/admin, proyeksi) sesuai `B-19`.

#### 5.1.2 Account status lifecycle

**FAKTA basis source:** enum DB `active|suspended|banned` (`000001:338-342`); soft-delete via `users.deleted_at`; `GetStatus` mengembalikan `"removed"` jika `deleted_at != nil` (`account_status_checker.go:132-145`); `CoarsenLifecycle` memetakan `suspended|banned → unavailable`, `deleted`/`removed`/`deleted_at → removed`, `active` → active (`viewercontext.go:58-66`).

**Target state efektif (REKOMENDASI, tidak menambah nilai enum baru):**

| State efektif | Representasi data | Arti operasional | Gate minimum |
|---|---|---|---|
| `active` | `account_status='active'`, `deleted_at IS NULL` | Akun operasional | boleh melakukan aksi sesuai policy/route/capability |
| `suspended` | `account_status='suspended'`, `deleted_at IS NULL` | Akun dibatasi sementara/administratif | refresh ditolak; akses route sesuai policy; tidak boleh aksi terlarang |
| `banned` | `account_status='banned'`, `deleted_at IS NULL` | Ban; hanya unban eksplisit yang membalikkan | refresh ditolak; akses route ditolak untuk aksi; tidak otomatis aktif kembali |
| `deleted`/`removed` | `deleted_at IS NOT NULL` (dengan `account_status` tetap `active` atau nilai yang ada) | Akun dihapus/soft-deleted oleh self-service | lookup non-deleted gagal; refresh ditolak; public profile 404; tidak dapat dipulihkan lewat jalur biasa |

**Transisi yang didukung berdasarkan source/keputusan Owner (bukan aturan bisnis baru):**

| Dari → Ke | Pemicu resmi | Bukti source / aturan Owner | Efek wajib target |
|---|---|---|---|
| `(baru)` → `active` | Registrasi/exchange akun baru oleh Identity | `auth_handler.go:534-579` (`INSERT` status active) | event/identity created via Identity (nama event mengikuti katalog DC-12); audit bila relevan |
| `active` → `suspended` | Admin suspend (`governance.user.suspend`) atau Governance/Moderation enforcement | `admin_service.go:118-158`; `moderation_event_handler.go:682-759`; `B-16` | audit (actor/action/object/timestamp/reason sesuai policy), event andal, efek sesi/eviction/notifikasi sesuai kontrak DC-03/DC-12; invariant full-access admin |
| `suspended` → `active` | Admin activate (`governance.user.activate`) atau Moderation restore (bukan untuk banned) | `admin_service.go:161-207`; `moderation_event_handler.go:937-991` (tolak banned) | audit, event andal, notifikasi restoration sesuai `B-19` |
| `active`/`suspended` → `banned` | Admin ban (`governance.user.ban`); idempotent jika sudah banned; tolak self-ban | `admin_service.go:221-299`; `B-16` | audit, event andal (`user.banned` saat ini), revoke/evict sesi via kontrak DC-03, notifikasi user sesuai `B-19`, invariant full-access admin |
| `banned` → `active` | Hanya Admin unban (`governance.user.unban`) | `admin_service.go:346-390`; `ActivateUser` menolak banned (`:182-185`); worker restore menolak banned (`moderation_event_handler.go:969-979`) | audit dengan reason (user-supplied di source), event/notifikasi restoration |
| `active`/`suspended`/`banned` → `deleted/removed` | Self-service `DELETE /users/me` (`B-20`) | `user_profile_service.go:283-327`; `user_handler.go:621-639`; route `routes_core.go:276` | soft-delete + revoke semua refresh session + outbox `user.deleted` dalam tx + evict user; idempotent |
| non-active → non-active (idempotent) | Command status berulang | `BanUser` idempotent banned (`admin_service.go:247-250`); worker checks | no-op aman/idempoten; tidak membuat efek ganda |

**Catatan:** transisi lain (mis. `banned → suspended`, `deleted → active`, `suspended → banned` policy/reason detail, atau admin delete) tidak ditetapkan Owner/source sebagai kontrak aktif; jangan mengarang transisi. Bila diperlukan, harus diputuskan melalui Governance policy/Owner review (**OPEN QUESTION**).

#### 5.1.3 Kontrak perubahan status (satu jalur Identity)

**KEPUTUSAN OWNER `B-16`:** Admin dan Moderation meminta perubahan melalui kontrak Identity; Governance/Moderation memiliki definisi policy dan reason; Identity memiliki transisi aktual; worker tidak boleh menulis account status di luar kontrak Identity.

**Kontrak target (semantik, bukan API detail):**

- **Command:** `RequestAccountStatusChange` (nama konseptual) dengan input minimum: target `user_id`, requested transition/action, expected current state/version (optimistic guard bila perlu), actor asal (admin/moderation/system identity), policy/reason code + reason (sesuai policy Governance/Moderation), correlation/request ID, idempotency key.
- **Validasi Identity:** target ada; transisi legal sesuai §5.1.2/policy; tidak melanggar permanensi ban; self-ban/self-escalation guard yang berlaku; invariant minimal satu full-access admin untuk mutasi yang dapat menguranginya (`invariant.Lock/Verify`, `invariant.go:66-103`); otorisasi caller/capability diperiksa pada delivery/command layer (fail-closed).
- **Transaksi:** update status + audit transaksional (AuditPort `B-13`, reason bila relevan) + event outbox DC-12 (status change/session-change contract) dalam satu transaksi lokal. Error audit wajib/outbox menggagalkan command (fail-closed).
- **Idempotensi:** command berulang dengan idempotency key yang sama tidak menghasilkan transisi/efek ganda; bila state sudah sesuai, hasil sukses idempoten (pola source `BanUser`/moderation idempotent dipertahankan).
- **Hasil/error:** hasil transisi + referensi audit/event; error terstruktur untuk forbidden, not found, invalid transition, invariant conflict (`ErrLastFullAccessAdmin` sudah dipetakan 409 di admin handler `admin_handler.go:459-465, 542-546`), stale state, internal failure.
- **Policy/reason:** Governance/Moderation mendefinisikan katalog reason; audit mencatat reason bila relevan (`B-13`); **REKOMENDASI:** jadikan reason wajib untuk suspend/ban/unban/restore/status change yang diinisiasi manusia; apakah reason wajib untuk semua transisi ditetapkan di kontrak Governance/review (tidak diklaim sebagai aturan Owner tambahan).
- **Larangan:** Admin/Moderation/worker tidak menulis `users.account_status` langsung; `AdminService` dan `moderation_event_handler` target memanggil command Identity, bukan repository. Worker tidak membuat notifikasi user untuk internal retry/reconciliation (`B-19`).

#### 5.1.4 Efek status dan event

- **KEPUTUSAN OWNER `B-19`:** transisi penting menghasilkan reliable events; notifikasi user wajib untuk pembatasan/pemulihan akun; notifikasi admin untuk actionable tasks; FCM/realtime/session eviction/outbox memiliki kontrak formal; Identity memiliki account status dan session-change contracts.
- **Efek sesi:** status non-active (`suspended`/`banned`) harus konsisten dengan kontrak DC-03: refresh token tidak dapat dipakai (source sudah memeriksa status saat refresh `auth_handler.go:918-948`), dan target merekomendasikan revocation/eviction sesi aktif melalui command/event Identity saat status berubah (bukan mengandalkan token expiry). **FAKTA gap:** `SuspendUser`/`ActivateUser`/`UnbanUser` saat ini tidak memanggil revoke refresh session/evict; `BanUser` hanya mengeluarkan `user.banned` yang dikonsumsi `WSEvictionHandler` untuk evict user (`ws_eviction_handler.go:52-79`) tanpa revoke refresh row; `RequireActiveAccount` hanya terpasang di subset route.
- **Efek lain:** KYC/seller/bank/withdrawal tidak otomatis berubah karena account status (`B-01`/`B-15` & batas domain); gate route/domain tetap memeriksa status melalui kontrak/DB sesuai policy domain.
- **Event:** gunakan DC-12 envelope; untuk saat ini `user.banned` dan `user.deleted` adalah event aktual yang ditemukan. Katalog final event (`user.created`, `user.role_changed`, status change lain) **OPEN QUESTION** untuk DC-12/registry; nama event tidak ditetapkan di P0-B.

### 5.2 DC-02 — User Profile

**Provider:** Identity & Access.
**Consumer:** pemilik akun (self profile), Admin BFF read, public projection (DC-06), domain lain via projection/query contract.

#### 5.2.1 Data dan tanggung jawab

- Identity memiliki `user_profiles` dan field identitas inti yang ditampilkan/diubah melalui self profile:
  - username (establishment-only/immutable setelah terisi — fakta `user_handler.go:218-247`, `auth_handler.go:757-802`);
  - bio, avatar reference, cover photo reference (persistensi canonical storage key / URL tervalidasi via `mediaresolve` — fakta `user_handler.go:283-320,521-553`);
  - social media handles (presence = visible, empty clears — fakta `user_handler.go:322-329`, `user_profile.go:45-88`);
  - preferred_lang + locale_version CAS (fakta `user_repository_impl.go:764-900`; `UpdateProfileInput` sengaja tidak memuat preferred_lang — `user_profile.go:90-105`);
  - phone/email verification snapshot dan timestamp (Firebase sebagai OTP proof, `users.phone_number`, `phone_verified`, `email_verified_at`, `phone_verified_at`; fakta `user_profile_service.go:174-276`; perubahan phone clears verified `user_handler.go:269-281`; email verification monotonic).
- **Bukan milik profile:** KYC status/evidence/NIK/legal name (Verification), seller profile/subscription/authority (Commerce), capability grants/catalog (Platform/Governance), account status lifecycle/role (Identity DC-01/DC-05), terms acceptance records (DC-08), address (DC-09), commerce restriction (Governance/Commerce).
- **KEPUTUSAN OWNER `B-14`/`B-18`:** `user_profiles.is_verified` bukan otoritas KYC; profile tidak boleh dipakai sebagai sumber verifikasi KYC. Bila consumer membutuhkan KYC badge, gunakan proyeksi DC-06 yang bersumber dari `user_verifications.status`.

#### 5.2.2 Kontrak operasi

- **Self profile query** mengembalikan identitas/profil milik caller yang terautentikasi; data lintas-domain (seller state, commerce restriction) target disusun melalui query contract/BFF composition, bukan import repository/query tabel domain lain di Identity.
- **Profile update** memvalidasi ownership caller, username immutable, media reference milik caller, locale CAS (`409 LOCALE_CONFLICT` bila stale), dan menolak field yang bukan milik Identity. Error pengguna terstruktur; tanpa membocorkan detail internal.
- **Verification snapshot refresh** memanggil adapter Firebase (port), sinkron ke Identity dalam transaksi; kegagalan upstream dikembalikan sebagai error terstruktur (source `502 UPSTREAM_VERIFICATION_UNAVAILABLE`, `user_handler.go:595-597`).
- **Single writer:** semua perubahan `users`/`user_profiles` melalui Identity profile/identity service; `auth_handler` SQL langsung dan `admin_repository` read/write target diganti delegasi ke Identity contract/use case (admin hanya query/composition + command Identity).
- **Batasan KYC/seller/role:** DTO self/public tidak boleh menjadikan `is_verified` atau `roles` sebagai authority; role canonical dari Identity; seller state dari Commerce contract; KYC boolean dari Verification projection.

### 5.3 DC-03 — Authentication & Session

**Provider:** Identity & Access (dengan adapter Firebase sebagai external identity proof dan Integration/ACL; efek realtime/FCM melalui kontrak lintas-domain).

#### 5.3.1 Alur authentication/exchange

1. Client (Firebase) memperoleh Firebase ID token; memanggil `POST /api/v1/auth/firebase/exchange` (route existing `routes_core.go:127`).
2. Identity memverifikasi Firebase ID token melalui adapter Firebase (bukan mempercayai token mentah tanpa verifikasi; source `auth_handler.go:183-206`).
3. Identity menjalankan lookup/create/link akun dengan serialisasi per email (`pg_advisory_xact_lock`/`lockEmailIdentity`, `auth_handler.go:214-231,693-698`), aturan single-binding `firebase_uid` (unbound+verified email → bind; bound UID beda → `409 IDENTITY_CONFLICT`; unverified → `403 EMAIL_NOT_VERIFIED`; source `:304-349`), sinkron verifikasi email, username registrasi, dan terms (`:351-424`).
4. Akun non-active ditolak (`403 ACCOUNT_INACTIVE`, `:295-302`); akun soft-deleted ditolak (`403 ACCOUNT_DELETED`, `:250-253,270-273`).
5. Bila username belum ada: issue **restricted completion token** (`token_use=identity_completion`, `scope=identity.complete`, expiry 15 menit; source `token_service.go:200-224`, response `requires_profile_completion=true`, `auth_handler.go:433-456`) — token ini bukan full session dan hanya untuk `complete-profile`.
6. `POST /api/v1/auth/complete-profile` memverifikasi restricted token + scope, memvalidasi username (format/reserved/unique), mengunci user, menolak non-active, update `user_profiles.username`, membuat full refresh session + token pair dalam transaksi (`auth_handler.go:1004-1161`).
7. Bila profil lengkap: issue access+refresh token pair, simpan refresh session hash di `auth_refresh_sessions` (transaksi tersendiri setelah user tx commit pada source `:458-516`). Target: user creation/binding/terms dan session creation sebaiknya konsisten/fail-closed; detail transaksi lintas langkah adalah rekomendasi teknis (lihat OQ).

**Token contract (FAKTA + target):**
- Access JWT HS256, claims: `user_id`, `roles` (informasional saja), `token_type=access`, `token_use=access`, `family_id`, `jti`/`ID`, `iat`/`exp`; validasi signing method HS256, type/use/identity completeness (`token_service.go:226-302`). **Authority selalu dari database per request (ActorResolver)**, bukan claim role.
- Refresh JWT: `token_type=refresh`, `token_use=refresh`, `jti`, `family_id`, expiry 30 hari (nilai saat ini; final config **OPEN**); single-use; server menyimpan SHA-256 hash (`refresh_session_repository.go:26-38`), raw token tidak disimpan.
- Restricted completion token: scope `identity.complete`, expiry 15 menit (nilai saat ini), tidak boleh dipakai sebagai access token normal.
- Password/token tidak boleh masuk audit/log (`B-13`); token hash saja; `IPHash` tidak raw IP (entity comment `refresh_session.go:82`).

#### 5.3.2 Alur refresh, rotation, reuse detection

1. Client `POST /api/v1/auth/refresh` dengan `refresh_token` (`routes_core.go:128`; handler `auth_handler.go:840-1000`).
2. Identity memvalidasi JWT refresh (signature/expiry/type/use/claims), hash token, cari session berdasarkan token hash dalam transaksi.
3. **Tidak ditemukan** → `401 SESSION_NOT_FOUND` (`:912-915`); **ada tetapi bukan active** (consumed/revoked/reused) → indikasi reuse/theft: tandai `reused`, revoke seluruh active session family, commit, evict family, `401 TOKEN_REUSE` (`:886-914`; repo `MarkReusedAndRevokeFamily` `:194-227`).
4. **Active** → lock `users` row `FOR UPDATE` (urutan lock `users → auth_refresh_sessions`), tolak deleted/non-active, ambil role canonical dari DB, generate token pair baru dalam family yang sama, `ConsumeAndReplace` atomik (old → consumed + replacement active), commit (`:918-986`).
5. Response pair baru (`access_token`, `refresh_token`, expiry); client wajib membuang refresh token lama. Aturan client target: single-flight refresh + retry sekali + fail-closed untuk request tanpa owner terkoordinasi (Mobile `auth_interceptor.dart:318-337`); Admin wajib mengikuti kontrak yang sama (`B-20`).

**Jaminan target (REKOMENDASI):**
- At-least-once tidak relevan di sini; rotation atomik + single active per (token hash/jti) dipertahankan; tidak ada exactly-once lintas provider; setiap token family baru = login baru.
- Reuse detection wajib memicu revoke family + session eviction + audit/observability (tanpa data token mentah).
- Refresh harus tetap memeriksa status akun terkini (DB source of truth), termasuk setelah perubahan status oleh Identity contract.

#### 5.3.3 Alur logout, logout-all, revoke family

| Operasi | Route existing | Perilaku target (mengikuti source + `B-19`/`B-20`) | Efek lintas-domain |
|---|---|---|---|
| Logout current session | `POST /api/v1/auth/logout` (`routes_core.go:148`) | Wajib authenticated; body `refresh_token` wajib; token harus milik user; cari session by hash; status active → revoke family; revoked → idempotent; consumed/reused → `TOKEN_REUSE`; commit (`logout_current_session_service.go:252-416`). | Evict family + session (source `:403-406`); best-effort FCM deactivation by `fcm_token`/`device_id` (`:408-413,500-563`) melalui kontrak FCM/Notification. |
| Logout all | `POST /api/v1/auth/logout-all` (`:149`) | Authenticated; tidak butuh refresh token; revoke semua active session user; response count; `deactivate_fcm_tokens` default true (`logout_current_session_service.go:423-498`). | Evict user (`:475-478`); best-effort deactivate semua FCM token (`:480-495,539-563`). |
| List sessions | `GET /api/v1/auth/sessions` (`:153`) | Authenticated; hanya session active + future expiry; dedupe per family; output field aman (family_id, issued_at, expires_at, device metadata, last_used_at, FCMTokenActive) tanpa token hash/jti/ip_hash (`logout_current_session_service.go:569-666`; `auth_handler.go:1317-1344,1396-1420`). | Read enrichment FCM via kontrak (target tidak import repo langsung). |
| Revoke family | `DELETE /api/v1/auth/sessions/:family_id` (`:154`) | Authenticated; hanya family milik caller; revoke active session family; response count; FCM best-effort by device (`logout_current_session_service.go:672-761`). | Evict family (`:741-744`); FCM deactivation best-effort (`:746-758`). |
| Self-deactivation/delete | `DELETE /api/v1/users/me` (`:276`; `B-20`) | Authenticated; soft-delete + revoke semua refresh session + outbox `user.deleted` dalam transaksi yang sama; 204; idempotent (`user_profile_service.go:283-327`; `user_handler.go:621-639`). | Evict user setelah commit (`:321-325`); event `user.deleted` via outbox; **KEPUTUSAN OWNER `B-20`:** route lama `/users/:id/deactivate` tidak perlu dipertahankan bila tidak diperlukan. |

#### 5.3.4 Revocation dan session eviction contract

**FAKTA:** Identity memanggil `SessionEvictor` (`EvictSession/EvictFamily/EvictUser`, `logout_current_session_service.go:203-211`) secara sinkron setelah commit revoke; di-wire ke `realtimeHub` di composition root (`serverboot/dependencies.go:1059,1197`); komentar menyatakan local-instance eviction saja; multi-instance fan-out deployment concern (`:1055-1058`). Revocation reuse juga memanggil evictor (`auth_handler.go:904-908`). `user.banned` outbox dikonsumsi `WSEvictionHandler` untuk `EvictUser` (`ws_eviction_handler.go:52-79`).

**KEPUTUSAN OWNER `B-19`:** Identity memiliki account status dan session-change contracts; domain lain memakai kontrak tersebut, bukan bypass; FCM, realtime, session eviction, dan outbox wajib kontrak lintas-domain formal. **`B-20`:** admin session wajib refresh, logout, backend revocation; tidak boleh hanya access token lokal.

**Target (REKOMENDASI):**
- Kontrak semantik **Session-change** dari Identity: event/nota perubahan (revoke session/family/user, reuse detected, account status non-active/deleted) dengan `user_id`, `family_id`/session ID bila ada, scope revoke, alasan, timestamp, correlation ID; tanpa token mentah/hash sensitif.
- **Realtime/Presence** mengonsumsi kontrak tersebut untuk evict socket sesuai scope; Identity tidak mengakses detail transport socket; realtime boleh tetap menyediakan port sinkron untuk single-instance, tetapi kontrak lintas-domain formal/event wajib untuk konsistensi multi-instance/restart (pilihan transport **OPEN** teknis).
- **Interaction/Notification** mengonsumsi kontrak/perintah untuk deactivation FCM token; Identity tidak mengimpor repository notification langsung. Ownership final `fcm_tokens` **OPEN QUESTION**.
- **Trigger revocation minimum (REKOMENDASI):** logout, logout-all, revoke family, reuse detection (sudah); self-delete (sudah); perubahan account status ke non-active (`suspended`/`banned`) dan ban/unban/activation sebaiknya memicu revoke/evict sesuai kontrak (saat ini refresh ditolak tetapi row session tidak di-revoke kecuali event `user.banned` evict socket — gap). Internal retry/worker/reconciliation tidak membuat notifikasi user, tetapi efek revoke tetap harus idempoten (`B-19`).

#### 5.3.5 Klarifikasi sesi admin (berdasarkan source dan `B-20`)

- **FAKTA:** Backend sudah menyediakan contract session lengkap (`/auth/refresh`, `/auth/logout`, `/auth/logout-all`, `/auth/sessions*`); admin `LoginPage.tsx:12-83` menerima `refresh_token` tetapi hanya menyimpan `access_token` (localStorage `admin_token`); `client.ts:234-240` logout hanya Firebase `signOut` + clear token/store; pencarian source admin tidak menemukan pemanggilan `/auth/refresh`, `/auth/logout`, atau penyimpanan refresh token. `useAuth.ts:63-149` hanya memvalidasi access token ke `/users/me` + `/admin/me`; 401 menghapus token dan redirect.
- **KEPUTUSAN OWNER `B-20`:** admin session wajib mendukung refresh, logout, dan backend revocation; autentikasi admin tidak boleh hanya mengandalkan access token yang disimpan lokal.
- **Target kontrak:** Admin menggunakan **kontrak session Identity yang sama** (access+refresh, rotation, logout, logout-all/revoke, backend revocation), menerima `refresh_token` dari exchange, melakukan refresh sebelum/saat 401 dengan fail-closed, dan logout memanggil backend logout/revocation (bukan hanya Firebase/local clear). Backend tetap source of truth untuk role/capability/account status; token role bukan authority (`token_service.go:32-48`). Detail teknis penyimpanan refresh token (httpOnly cookie/secure storage/browser memory) dan CSRF/CORS adalah **REKOMENDASI/OPEN QUESTION** teknis; tidak membuat endpoint admin auth terpisah dan tidak mengubah `B-20`.
- **Dampak authorization:** Admin UI tetap capability-gated via `/admin/me` capabilities; role `admin` saja tidak cukup (`B-17`); menu/halaman tanpa capability harus ditolak; `LogSafe` bukan pengganti AuditPort server-side.

#### 5.3.6 Klarifikasi route mobile deactivation (berdasarkan source dan `B-20`)

- **FAKTA:** Mobile masih memiliki `deactivateAccount` → `POST /users/:id/deactivate` (tidak ada di backend) di `auth_api_datasource.dart:83-93`, `user_api_datasource.dart:261-270`, dipanggil `account_management_screen.dart:66-67,239` → `auth_controller.dart:3844-3869`; mobile juga punya `deleteAccount`/`selfDeleteAccount` → `DELETE /users/me` (`auth_controller.dart:3871-3885`, `auth_profile_repository.dart:295`, `auth_api_datasource.dart:95-99`). Backend hanya memiliki `DELETE /api/v1/users/me` (`routes_core.go:276`) dan komentar legacy deactivate routes purged (`routes_core.go:1637`).
- **KEPUTUSAN OWNER `B-20`:** mobile self-deactivation memakai `DELETE /users/me`; route lama `/users/:id/deactivate` tidak perlu dipertahankan bila tidak diperlukan.
- **Target kontrak:** `DELETE /api/v1/users/me` adalah satu-satunya kontrak self-deactivation/self-delete mobile; route lama tidak ditambahkan kembali. Pada tahap implementasi (bukan tugas ini), mobile harus menghapus/mengganti panggilan route lama dan memakai kontrak yang ada; apakah dua UI action (`deactivate` dan `delete account`) tetap dipisah atau digabung adalah pertanyaan produk/UX **OPEN QUESTION** (tidak mengubah endpoint yang ditetapkan Owner). Response 204; setelah sukses client melakukan sign-out/Firebase cleanup sesuai perilaku existing.

#### 5.3.7 Failure handling & security

- Token invalid/expired/wrong type/scope → 401/403 terstruktur; reuse → 401 `TOKEN_REUSE` + revoke family + evict.
- Session store/DB error → 5xx, tidak ada session baru/rotasi parsial; transaksi atomik.
- Firebase verifikasi gagal → 401 `INVALID_TOKEN`; identity conflict → 409; deleted → 403 `ACCOUNT_DELETED`; non-active → 403.
- Tidak ada password/refresh token/access token di log/audit (`B-13`); rate limiting auth/refresh endpoint **REKOMENDASI** (belum dibuktikan ada di runtime; source punya `platform/rate_limit` tetapi penerapan route auth tidak diverifikasi pada tugas ini).
- Eviction/FCM best-effort setelah revoke tidak boleh membatalkan revoke; kegagalan dicatat/terukur; retry internal tidak membuat notifikasi user (`B-19`).

### 5.4 DC-04 — Actor Context & SystemCallerID

**Provider:** Identity & Access + Platform/Capability (ActorResolver), Audit/Platform (identitas layanan internal).
**Consumer:** seluruh middleware/delivery/domain, worker, Background Processing, Integration internal.

#### 5.4.1 Actor resolution

**FAKTA:** `ActorResolverImpl.ResolveActor` (`actor_resolver.go:52-93`) memuat user state dalam satu query (`role`, `account_status`, `email_verified`, `username` presence sebagai identity complete, seller status) + active capabilities; `Actor` disimpan di request context via `capability.WithActor`; `Actor` membawa `ID/Role/Capabilities/EmailVerified/IsIdentityComplete/AccountStatus/SellerStatus`. `RoleChecker`/`AccountStatusChecker` dipakai middleware terpisah (`RequireAdminMiddleware`, `RequireSeller...`, `RequireActiveAccount`).

**Target (REKOMENDASI):**
- Identity menyediakan query contract identitas/account status (DC-01) dan Platform/Governance menyediakan capability evaluation/grant query (DC-05/DC-10); resolver menggabungkan lewat public contracts/ports (composition root), bukan SQL join langsung ke `seller_profiles`/`seller_subscriptions`/`user_profiles` lintas domain.
- Seller authority facts tetap milik Commerce/Seller; capability enforcer tidak memiliki aturan seller authority (`B-01`/`B-15`); `Actor` hanya memuat hasil evaluasi/fakta yang diperlukan untuk keputusan route.
- Actor dibangun per request (fresh) atau cache dengan invalidasi eksplisit; keputusan authority kritis tidak boleh memakai cache basi; detail cache/freshness **REKOMENDASI/OPEN** (source belum ada cache: `actor_resolver.go:15-19`).
- `Actor.IsAdmin` = `users.role == admin`; `Actor` tidak boleh memberi capability implisit dari role (`actor.go:34-40`; `full_access.go:27-36`).

#### 5.4.2 Fail-closed behavior

**FAKTA gap:** `ActorContextInject` tidak memblokir request bila actor resolution gagal (`actor_context.go:80-92`), dan komentar menyatakan capability middleware yang akan menangani; tetapi route yang tidak memakai `RequireCapability`/`RequireActor` tetap lanjut tanpa actor; handler self-profile hanya membaca `user_id`.

**Target (REKOMENDASI yang mengikuti `B-20`/AP-05):**
- Untuk endpoint terproteksi yang membutuhkan actor/otorisasi, kegagalan resolve actor (DB error, actor tidak ditemukan, dependency timeout) **wajib fail-closed** (401/403/5xx terstruktur), tidak boleh melanjutkan tanpa actor. Route publik/browse yang memang anonymous-permissive harus eksplisit di klasifikasi route dan tidak boleh menjadi fallback untuk endpoint mutasi/private.
- Middleware auth/actor harus diurutkan dan diuji: `HiShumiAuthMiddleware` → `UserLookupMiddleware` → `ActorContextInject` → gate route (`RequireCapability`/`RequireActor`/`RequireAdmin`/etc.); handler yang membaca `user_id` tanpa actor harus diverifikasi memiliki gate yang setara.
- `RequireCapability`/`RequireAnyCapability` tetap tanpa fallback role; actor nil → 401; capability tidak ada → 403; dependency error → fail-closed (source capability middleware sudah menolak actor nil, tetapi error resolver saat ini berujung actor nil + request lanjut — harus ditutup).
- `RequireActiveAccount` dapat tetap menjadi supplementary gate, tetapi keputusan status akun kritis harus memakai kontrak Identity/status terkini; jangan mengandalkan `Actor` yang bisa nil untuk `EmailVerified` gate secara implisit tanpa fail-closed.

#### 5.4.3 Batas `SystemCallerID`

**KEPUTUSAN OWNER `B-20`:** `SystemCallerID` hanya untuk operasi internal yang sah; penggunaan dibatasi dan diaudit; tidak boleh dipakai untuk melewati security checks.

**FAKTA desain saat ini:**
- Sentinel UUID `00000000-0000-0000-0000-000000000001` (`audit/admin_audit_logger.go:16-25`; re-export `identity/auth/role_checker.go:28-40`); komentar `role_checker.go:28-34` menyatakan ini **bukan authorization identity** dan tidak boleh memberi admin membership; DB melarang users row dengan ID ini (`users_reserved_system_caller_id` `000001:2359`) dan constraint terkait notifications/refunds (`000001:1281,1963`).
- `RoleCheckerDB.IsAdmin` tidak memiliki bypass `SystemCallerID` (`role_checker_db.go:34-50`) — fakta positif.
- Namun terdapat bypass/pengecualian pada account status, seller authority, capability checks di service keuangan/order/refund/social, serta audit logger yang **men-skip** audit untuk `SystemCallerID` (`admin_audit_logger.go:55-59,95-99`).

**Target kontrak (REKOMENDASI):**
- `SystemCallerID` tidak boleh diterima dari input request eksternal, tidak boleh dipakai sebagai actor user di route HTTP, dan tidak boleh menyebabkan skip audit untuk tindakan yang wajib diaudit (`B-13`/`B-20`).
- Identitas layanan internal (service caller) harus **eksplisit, scoped, dapat diaudit, dan tidak dapat dipicu request eksternal** (DC-04 di Phase 1; kontrak detail/auth mechanism **OPEN QUESTION**). Setiap use-case internal memiliki allowlist operasi dan scope; tidak ada bypass global `account_status`/capability/ownership; bila operasi internal memang perlu pengecualian (mis. system job memproses order), pengecualian harus dinyatakan sebagai policy eksplisit, tercatat di audit, dan tidak memperluas akses admin.
- Audit tindakan internal wajib tercatat dengan `actor_type=system/service` + identitas/scope + correlation ID; `AdminAuditLogger` tidak boleh menelan audit untuk action yang wajib (`B-13`; AuditPort P0-A).
- Migrasi dari sentinel: inventarisir semua call site (di bawah), tetapkan pengganti per kategori, jangan menambah bypass baru; sampai migrasi selesai, jangan memperluas pemakaian `SystemCallerID`.

#### 5.4.4 Call-site inventory `SystemCallerID` (FAKTA, source non-test)

> Inventaris ini mencakup seluruh hasil pencarian `SystemCallerID|IsSystemCaller` pada file `.go` non-test di `backend/` (plus constraint SQL). File `*_test.go` juga memuat sentinel (mis. test account status/refund/order/worker/bootstrap) tetapi tidak dijalankan/dijadikan bukti runtime.

| # | Lokasi (path:line) | Simbol/konteks | Kategori | Catatan |
|---|---|---|---|---|
| 1 | `backend/internal/audit/admin_audit_logger.go:16-25` | `SystemCallerID`, `IsSystemCaller` | Definisi sentinel | Sumber kanonik UUID; dipakai package lain. |
| 2 | `backend/internal/identity/auth/role_checker.go:28-40` | `SystemCallerID = audit.SystemCallerID`, `IsSystemCaller` | Re-export | Komentar: bukan authorization identity; no users row. |
| 3 | `backend/internal/audit/admin_audit_logger.go:55-59` (`Log`), `:95-99` (`LogTx`) | skip audit jika `IsSystemCaller(actorID)` | Audit suppression | Tidak menulis `admin_audit_logs`; bertentangan dengan `B-20` bila tindakan wajib audit. |
| 4 | `backend/internal/identity/auth/account_status_checker.go:43-47` | `EnsureActiveTx` | Bypass account status | Return nil untuk system caller. |
| 5 | `account_status_checker.go:82-86` | `EnsureActive` | Bypass account status | Return nil. |
| 6 | `account_status_checker.go:150-153` | `IsBanned` | Bypass account status | Return false. |
| 7 | `account_status_checker.go:179-183` | `EnsureActiveForOrderAction` | Bypass account status | Return nil tanpa cek actor/counterparty. |
| 8 | `backend/internal/identity/auth/role_checker_db.go:56-59` | `HasActiveSellerCapabilityTx` | Bypass seller authority | Return true. |
| 9 | `role_checker_db.go:123-126` | `HasSellerAccountAuthorityTx` | Bypass seller authority | Return true. |
| 10 | `role_checker_db.go:169-172` | `HasActiveSellerCapability` | Bypass seller authority | Return true. |
| 11 | `backend/internal/integration/payment/application/payment_webhook.go:70-85` | `systemRoleChecker.IsAdmin/IsSeller/HasActiveSellerCapability` | Checker sistem webhook | `IsAdmin` mengembalikan `IsSystemCaller` (hanya untuk service webhook, bukan route admin); komentar sistem. |
| 12 | `payment_webhook.go:87-101` | `systemAccountStatusChecker` | Bypass account status | `EnsureActive` nil, `GetStatus "active"`, `IsBanned false`; komentar eksplisit webhook/worker bypass. |
| 13 | `backend/internal/finance/application/withdraw_service.go:511-517` | `ApproveWithdraw` | Bypass capability | System caller melewati cek `finance.withdraw.review`. |
| 14 | `withdraw_service.go:688-694` | `RejectWithdraw` | Bypass capability | Sama. |
| 15 | `withdraw_service.go:806-812` | `MarkProcessed` | Bypass capability | Sama (manual completion). |
| 16 | `backend/internal/finance/application/withdraw_recovery.go:119-123` | `RecoverWithdrawal` | Bypass capability | System caller melewati `finance.withdraw.review`. |
| 17 | `backend/internal/finance/billing/application/billing_service.go:98-109` | `CreateBillingTransaction` | Bypass account status + ownership | System caller tidak dicek `EnsureActive` dan boleh membuat billing untuk payer lain. |
| 18 | `backend/internal/finance/refund/application/refund_gateway.go:141-144` | `CreateAndDispatchSystemRefund` → `InitiateGatewayRefund` | Pemakaian internal | CallerID `SystemCallerID`, CallerType system. |
| 19 | `refund_gateway.go:205-216` | `InitiateGatewayRefund` provenance guard | Guard, bukan bypass | Admin caller tidak boleh SystemCallerID; system caller wajib SystemCallerID (provenance). |
| 20 | `refund_gateway.go:676` | komentar `reviewed_by` null | Catatan kontrak | `SystemCallerID` bukan nilai untuk `reviewed_by` (persist NULL). |
| 21 | `backend/internal/finance/refund/application/refund_service.go:508-515` | `CreateAndDispatchSystemRefundFromApproval` | Pemakaian internal | CallerID system untuk dispatch refund gateway. |
| 22 | `backend/internal/finance/refund/application/resolution_refund_recovery.go:134-142` | resolution refund dispatch | Pemakaian internal | CallerID system, `ForceRedispatch`. |
| 23 | `backend/internal/commerce/order/application/order_completion_service.go:369-382` | `MarkShipped` | Bypass ownership/account status | System caller boleh seller action dan melewati `EnsureActive`. |
| 24 | `order_completion_service.go:444` | `CompleteDueAutoRelease` | Pemakaian internal | Memanggil `complete` dengan `auth.SystemCallerID`. |
| 25 | `order_completion_service.go:465` | `CompleteFromResolution` | Pemakaian internal | Memanggil `complete` dengan `auth.SystemCallerID`. |
| 26 | `order_completion_service.go:527-535`, `:754`, `:771`, `:894`, `:1027` | guard buyer/seller/system pada completion/cancel/refund release | Bypass ownership/status | Pola `if !IsSystemCaller && !ownership...` dan `if !IsSystemCaller { EnsureActive }`; system caller mengesampingkan ownership/status. |
| 27 | `backend/internal/pricing/promotion/contract/application/contract_service.go:987-1000` | `Approve` → `CreateBillingTransaction(auth.SystemCallerID, ...)` | Pemakaian internal | Obligasi billing dibuat sistem atas approval admin; melewati cek ownership payer di billing (lihat #17). |
| 28 | `backend/internal/social/post/application/post_service.go:607,645,683,1034,1307` | owner-only guards (`DeletePost`, `HidePost`, `UnhidePost`, dll.) | Bypass ownership | `if !auth.IsSystemCaller(callerID) && post.AuthorID != callerID`; system caller diizinkan. |
| 29 | `backend/internal/worker/order_overdue_cancel_worker.go:341` | `CancelOverdue(..., auth.SystemCallerID, ...)` | Pemakaian worker | Worker memakai sentinel untuk overdue cancel. |
| 30 | `backend/internal/worker/notification_worker_resolution.go:154-161` | `handleResolutionAdminReview` | Normalisasi identitas aktor (bukan bypass) | Actor user = `SystemCallerID` diubah menjadi `SystemActor()` agar tidak disimpan sebagai user FK; komentar eksplisit. |
| 31 | `backend/internal/platform/bootstrap/service.go:53-55,74-76,90-92,109-111` | `BootstrapByID/Email`, `DryRunByID/Email` | Penolakan target | `SystemCallerID` bukan target human bootstrap; tidak diizinkan sebagai user. Komentar `:205,227` menyebut audit/grantedBy `nil` bukan sentinel. |
| 32 | `backend/cmd/corpus_driver/scenario_d11.go:230` | corpus driver | Tooling/harness | Memanggil order service dengan `auth.SystemCallerID`; bukan runtime produksi yang diverifikasi. |

**Constraint database terkait (FAKTA):** `users.id <> sentinel` (`000001:2359`), `notifications.actor_id` tidak boleh sentinel (`:1281`), `refunds.reviewed_by` tidak boleh sentinel (`:1963`). **Tidak ada `users` row dengan sentinel** yang valid secara schema; sentinel dipakai sebagai nilai caller internal, bukan user. **UNVERIFIED:** nilai/aktor aktual di log/audit/outbox live.

### 5.5 DC-05 — Role & Capability

**Provider:** Identity & Access untuk **role**; Platform/Governance untuk **capability catalog & grants**.
**Consumer:** ActorResolver/middleware/delivery, Admin/Governance, seluruh domain yang membutuhkan otorisasi.

#### 5.5.1 Role (Identity)

- **KEPUTUSAN OWNER `B-17`:** Identity memiliki user roles; role canonical hanya `user` dan `admin`; backend source of truth; mobile tidak menganggap legacy alias sebagai role aktif; hapus alias setelah compatibility/data check; jangan mengarang role.
- **FAKTA:** `users.role` default `user`, CHECK `IN ('user','admin')` (`000001:2356-2358`); `RoleCheckerDB.SetRole` hanya menerima `{user,admin}`, tolak self-escalation admin, update role + audit transaksi + invariant (`role_checker_db.go:316-383`); route `PUT /api/v1/admin/users/:id/role` dengan admin role + `governance.role.assign` (`routes_core.go:787-789`; `role_handler.go:55-115`).
- **Target:** role diubah hanya via Identity role command terotorisasi + audit + invariant; event perubahan role (bila diperlukan) lewat DC-12; token claim `roles` tetap informasional; role `admin` adalah membership coarse, bukan capability otomatis (`Actor` comment `actor.go:34-40`, `B-17`). Role assignment target tidak mengubah aturan self-escalation/full-access invariant; detail kebijakan role assignment (siapa boleh assign selain `governance.role.assign`, reason) mengikuti kontrak Governance/Admin existing + review.
- **Legacy alias:** parser mobile (`app_role.dart:106-138`) tidak boleh dijadikan kontrak aktif; target DTO/API hanya mengeluarkan role canonical; pembersihan alias mobile adalah pekerjaan implementasi setelah compatibility check (DC-10).

#### 5.5.2 Capability catalog

**KEPUTUSAN OWNER `B-17`/`B-14`/`B-18`:** Platform/Governance memiliki capability catalog dan grants; admin role tidak otomatis semua capability; grants general action-level tanpa object scope/expiry; `resource_id`/`expires_at` di luar kontrak aktif; Platform/Capability menegakkan capability tanpa memiliki aturan seller authority (`B-01`/`B-15`).

**FAKTA katalog saat ini** (`capability.go:42-293`; turunan `catalog.go:40-55`, critical `:110-130`):

| Cluster | Capability canonical |
|---|---|
| Finance | `finance.withdraw.read`, `finance.withdraw.review`, `finance.resolution.manage`, `finance.payment_method.view`, `finance.payment_method.manage` |
| Governance | `governance.dashboard.view`, `governance.notification.replay`, `governance.outbox.replay`, `governance.alert.read`, `governance.alert.resolve`, `governance.user.read`, `governance.user.suspend`, `governance.user.ban`, `governance.user.activate`, `governance.user.unban`, `governance.role.assign`, `governance.capability.assign`, `governance.audit.read`, `governance.auction.cancel` |
| Moderation | `moderation.case.read`, `moderation.post.view`, `moderation.post.remove`, `moderation.case.resolve`, `moderation.evidence.read`, `moderation.appeal.read`, `moderation.appeal.review` |
| Promotion | `promotion.contract.review`, `promotion.contract.stop` |
| Seller | `seller.verification.review`, `seller.subscription.recover` |
| Order | `order.read` |
| Config | `config.view`, `config.update.general`, `config.update.financial` |
| Support | `support.ticket.read`, `support.ticket.respond`, `support.ticket.claim`, `support.ticket.resolve`, `support.admin.read` |

**Catatan:** `seller.verification.review` masih memakai string legacy walau konstanta Go bernama `CapUserVerificationReview` (komentar `capability.go:178-182`); rename wire value ditunda. **Target:** catalog canonical adalah universe tunggal (`canonicalCapabilities`); perubahan catalog (tambah/rename/retire, criticality) adalah governance process Platform/Governance yang harus tervalidasi/teraudit — mekanisme/approver final **OPEN QUESTION**; jangan membuat list kedua.

#### 5.5.3 Grant/revoke authority dan invariant

- **FAKTA:** `CapabilityService.AssignCapability` (`capability_service.go:212-289`) dan `RevokeCapability` (`:296-391`) mewajibkan caller memiliki `governance.capability.assign`; assign menolak self-grant (`:236-241`) dan duplikat aktif (`:249-260`); revoke menolak revoke critical terakhir milik sendiri (`:340-364`) dan memakai `RevokeGuarded` (invariant full-access admin, `:366-379`); write grant melalui `CreateGrant` transaksi sendiri (`:265-273`); audit memakai `LogSafe` (`:280-286,382-388`) — **FAKTA gap:** best-effort, bukan transaksional.
- **KEPUTUSAN OWNER `B-17`/`B-13`:** grant/revoke melalui use case terotorisasi + audit; role admin tidak otomatis semua capability; audit tindakan admin penting (actor, action, affected object, timestamp, reason bila relevan) tanpa secret/PII.
- **Target (REKOMENDASI):** assign/revoke capability harus transaksional bersama audit wajib (AuditPort P0-A, fail-closed) dan event outbox bila grant mempengaruhi notifikasi/proyeksi; evaluasi capability per request dari ActorResolver (DB source of truth, bukan token); tidak ada fallback role di middleware (`capability_middleware.go:47-53`); full-access invariant (`invariant.go:66-103`) dipertahankan dan wajib dilindungi lock yang sama untuk mutasi role/capability/account status yang dapat mengurangi full-access admin; bootstrap admin (`platform/bootstrap/service.go:162-258`) tetap jalur out-of-band tervalidasi/teraudit dan terikat aturan yang sama.
- **Grant authority matrix (konseptual):**
  - Memberi/mencabut capability: caller dengan `governance.capability.assign` (existing), admin role boundary (`RequireAdminMiddleware`) + identity valid; self-grant/self-elevation tetap dilarang, self-revoke critical terbatas sesuai source/invariant.
  - Memberi/mencabut role: caller dengan `governance.role.assign` (existing) + admin role boundary; self-escalation dilarang; invariant full-access admin.
  - Definisi catalog/criticality: Platform/Governance (proses perubahan catalog **OPEN QUESTION** teknis/governance).
  - Enforcement: setiap domain/middleware memakai capability string canonical; tidak mengarang capability/role baru; seller authority tidak menjadi capability string admin (`B-01`/`B-15`).

### 5.6 DC-06 — Public Profile Projection

**Provider:** Identity & Access (komposisi via query contracts lintas-domain).
**Consumer:** Website publik, Mobile publik, Social, Interaction, Discovery/Search, Commerce public card, public web API.

#### 5.6.1 Batas data yang boleh terekspos

**Allowlist target berdasarkan source saat ini (FAKTA `user_response.go:151-220`; tetap harus di-review untuk exposure `roles`):**

| Field publik | Sumber/aturan | Status target |
|---|---|---|
| `id`, `username`, `bio`, `avatar_url`, `cover_photo_url`, `followers_count`, `following_count`, `created_at` | Identity profile (`user_profiles`/`users`), resolver media (`mediaresolve`) | Boleh; avatar/cover disuppress jika lifecycle tidak active (`user_profile_service.go:383-392`). |
| `identity` (`publiccard.UserCard`: `id`, `username`, `avatar_url`, `lifecycle`, counts, `is_kyc_verified`) | Identity + `viewercontext.CoarsenLifecycle` + Verification query `publickyc.LoadVerified` | Boleh; `lifecycle` hanya `active|unavailable|removed`; raw `account_status` tidak keluar. |
| `is_kyc_verified` (boolean) | `user_verifications.status == approved` via query contract Verification | Boleh hanya boolean; **KEPUTUSAN OWNER `B-14`/`B-18`:** bukan dari `user_profiles.is_verified`; tidak ada status detail/alasan/NIK/evidence/full_name. |
| `is_seller`, `seller_tier`, `store_name`, `store_image_url`, `store_image_updated_at` | Commerce/Seller (seller identity/activation; gating tier flag) via query contract | Boleh sebagai display; `B-01`/`B-15`: KYC bukan seller authority; seller display suppression saat lifecycle degraded (`user_profile_service.go:410-422`). |
| `public_origin_line` (`"City, Province"`) | Identity address resolver (`BuildPublicOriginSummary`), hanya city/province | Boleh hanya ringkasan redaksi; street/district/village/postal/coordinates tidak boleh. |
| `public_map_location` (`label`, `latitude`, `longitude`) | Identity address, hanya bila `is_map_location_shared` dan koordinat ada (`BuildPublicMapLocation`) | Boleh hanya opt-in eksplisit; bukan implicit leak. |
| `social_media` handles | Identity profile, presence = visible | Boleh; clears bila none; disuppress saat degraded. |
| `roles` | Identity `users.role` saat ini (`user_repository_impl.go:396-400`; `user_response.go:187`) | **REKOMENDASI/OPEN QUESTION:** apakah role admin/internal boleh terekspos di publik; target minimal canonical `user|admin`; jangan ekspos alias legacy. Perlu review sebelum mempertahankan/menghapus dari public projection (tidak mengubah `B-17`). |

**Dilarang terekspos di public projection (FAKTA boundary + KEPUTUSAN OWNER):**
- email, phone_number, firebase_uid, verification token/secret, `deleted_at` mentah, `account_status` mentah (`publiccard.go:15-25`; `viewercontext.go:29-66`).
- NIK/plaintext/ciphertext/fingerprint/last4, KYC evidence, `full_name` legal, KYC review/status detail/reason, dokumen; KYC hanya boolean approved (`B-03`/`B-14`/`B-18`; `user_response.go:154-161`).
- alamat lengkap/street/district/village/postal/koordinat delivery (kecuali map opt-in), data bank/withdrawal/ledger, capability list/admin audit, role alias legacy sebagai role aktif (`B-17`).

#### 5.6.2 Aturan proyeksi dan komposisi

- **Lifecycle coarsening:** gunakan `viewercontext.CoarsenLifecycle` (single mapping site); `active` = account active & tidak deleted; `unavailable` = suspended/banned; `removed` = deleted/`deleted_at` → public profile source saat ini `GetPublicInfo` filter `deleted_at IS NULL` sehingga deleted menjadi 404 (`user_profile_service.go:346-351`, `user_repository_impl.go:347-362`); suspended/banned tetap 200 dengan lifecycle `unavailable` dan field terdegradasi disuppress (komentar `apps/web/src/lib/api.ts:311-316`; `user_profile_service.go:383-448`).
- **Block enforcement:** viewer login yang terblokir (bidirectional) → 404 generik (`user_handler.go:111-123`). Target mempertahankan non-leaking 404; error blockcheck saat ini diabaikan (`_ = h.db.WithTx`) — **REKOMENDASI:** fail-closed untuk viewer yang dapat dipastikan blocked; error lookup tidak boleh membuka profil secara diam-diam (kebijakan detail/review).
- **Komposisi lintas-domain:** Identity public projection tidak boleh bergantung pada import repository seller/subscription/verification/address/social langsung. Gunakan query contract/read model terdefinisi (Identity application port) untuk seller display, KYC badge, public origin, block; atau BFF composition di delivery untuk consumer tertentu. Nama interface/port **REKOMENDASI**, bukan API baru.
- **Public vs self/admin:** `GET /users/:id` adalah public projection (tanpa email/phone/status mentah); `GET /users/me` adalah self projection (identitas + profil + seller/restriction) — tidak boleh dipakai sebagai public; admin detail adalah admin composition dengan capability + masking + audit (bukan public projection).
- **Konsistensi event:** perubahan profil/lifecycle/KYC badge/seller display yang mempengaruhi search/social/public card dapat dipropagasikan lewat event/projection DC-12; detail event/katalog **OPEN QUESTION**; consumer boleh memakai query sinkron untuk halaman publik agar tidak basi (freshness policy open).

### 5.7 DC-08 — Terms Acceptance

**Provider:** Identity & Access (mencatat/menyediakan acceptance) + Platform (konten/versi terms).
**Consumer:** alur auth/registrasi Identity, Admin/Governance/compliance query terotorisasi, client (Mobile/Admin) melalui kontrak API existing.

#### 5.7.1 Boundary dan ownership

- **KEPUTUSAN OWNER `B-14`/`B-18`:** Identity mencatat terms acceptance; Platform mengelola konten dan versi terms; acceptance record memuat versi + timestamp; terms acceptance record milik Identity.
- **FAKTA:** tabel `terms_acceptances` (migration `000003:23-39`) dengan `user_id`, `doc_type='terms'`, `doc_version`, `accepted_at` server default `NOW()`, unique per (user, doc_type, version), history preserved (re-accept same version no-op); `platform_configs.terms_active_version` seed dormant (`:41-45`); `auth_handler.go` membaca config langsung dan menulis acceptance.
- **Target:** Platform menyediakan query contract konten/versi aktif (dan referensi konten/URL/versi); Identity tidak membaca `platform_configs` langsung; Identity tetap satu-satunya penulis `terms_acceptances`; `accepted_at` wajib server clock (bukan input client); record tidak memuat token/device/IP (komentar migration `:21`).

#### 5.7.2 Kontrak semantik

- **Query active terms** (Platform → Identity): `doc_type` (`terms`), versi aktif, konten/URL/referensi, waktu berlaku; jika belum ada versi aktif → status dormant (implementasi source: tidak memblokir registrasi; acceptance hanya dicatat bila client mengirim versi pada saat dormant — fakta `:400-424`).
- **Record acceptance** (Identity internal/auth): validasi versi terhadap active version; tulis acceptance dalam transaksi yang sama dengan flow yang membutuhkannya (registrasi) atau transaksi acceptance; idempoten untuk versi yang sama; riwayat versi lama tidak ditimpa.
- **Acceptance query** (Identity → Admin/Governance/compliance terotorisasi): `user_id`, `doc_type`, `doc_version`, `accepted_at`; tidak memuat token/secret; akses dibatasi dan diaudit bila diperlukan (`B-13`/`B-14`).
- **Event/audit:** perubahan konten/versi terms milik Platform; bila ada audit/event publikasi content/version, itu domain Platform/DC-11/DC-12 (bukan dibuat baru di sini). Acceptance event lintas-domain belum ditemukan consumer jelas; **OPEN QUESTION** bila diperlukan.
- **Aturan yang tidak boleh dikarang:** apakah user existing wajib re-accept saat versi berubah, kapan enforcement aktif/dormant, bagaimana approval/publikasi konten terms, retensi record acceptance, dan koordinasi konstanta versi mobile (`kTermsDocumentVersion='2026-12-16'`) dengan active version. Owner hanya menetapkan ownership + versi/timestamp; detail perilaku re-acceptance/retensi **OPEN QUESTION** (source saat ini: existing user tidak diblokir saat login; hanya mencatat bila versi cocok — FAKTA, bukan aturan bisnis Owner).

### 5.8 DC-09 — Address

**Provider:** Identity & Access (pemilik `addresses`); **Platform** menyediakan geography reference (DC-14).
**Consumer:** self user (CRUD/primary), Commerce/Seller (transaksi, shipping, marketplace) via explicit contract, public profile projection (hanya public origin/map opt-in).

#### 5.8.1 Boundary dan ownership

- **KEPUTUSAN OWNER `B-18`:** address milik Identity; Commerce mengonsumsi address melalui kontrak eksplisit untuk transaksi/shipping/marketplace.
- **FAKTA:** schema & entity tidak memuat recipient/phone (contact purge; komentar `address.go:11-38`, `public_origin.go:5-13`); limit 10 per akun, lock per akun, primary invariant (first address primary; single primary; delete primary rejected; reconcile), geography validation wajib, soft delete `is_available_for_checkout=false` (`address_service.go`; `000001:2747-2749` partial unique primary).
- **Target:** Identity satu-satunya penulis `addresses`; address self API tetap route existing `/api/v1/addresses` dengan `RequireActiveAccount` (bukan seller gate); ownership check per alamat di service; Geography diakses via contract Platform (bukan query seed langsung di Identity); Commerce mengonsumsi via query contract (mis. alamat primary/terpilih saat order/checkout/shipping) dan **order menyimpan snapshot alamat**, bukan referensi hidup (`address_service.go:27-29`), sehingga perubahan address tidak mengubah historis transaksi.

#### 5.8.2 Efek mutasi dan coupling target

- **FAKTA gap:** `address_service.go` memanggil `forSaleApp.HealDeferredListings` langsung di dalam transaksi mutasi (`:223-232,362-371,425-432,482-489`), sehingga Identity mengimpor application/repository Commerce dan transaksi address bergantung pada Commerce.
- **Target (REKOMENDASI):** hilangkan import langsung; setelah mutasi address commit, emit domain event/address-changed via outbox (DC-12) atau panggil command contract Commerce secara idempoten di composition/process manager; Commerce/consumer memutuskan efeknya (mis. healing listing deferred) sendiri. Jangan ada transaksi DB yang menulis tabel dua domain (AP-02/AP-04; `TARGET_ARCHITECTURE.md` §9.2). Apakah healing harus atomik dengan mutasi address atau ditunda/eventual adalah **OPEN QUESTION** teknis (perilaku source saat ini transaction-coupled; runtime tidak diverifikasi).
- **Public origin/map:** hanya `BuildPublicOriginSummary` (city, province) dan `BuildPublicMapLocation` (opt-in + koordinat) yang boleh keluar ke public projection/consumer publik; street/district/village/postal/koordinat delivery tidak boleh bocor (`public_origin.go`; `user_public_origin.go`). `is_map_location_shared` default false; buka/ubah melibatkan validasi koordinat (`address_service.go:337-342`; CHECK `000001:641`).
- **Kontrak Commerce:** minimal data yang dibutuhkan transaksi/shipping (label/nickname, wilayah/geography ID+nama, alamat lengkap, primary/availability, versi/perubahan) melalui query contract dengan otorisasi; perubahan alamat tidak mengubah order berjalan karena order snapshot; consumer lain selain Commerce belum terbukti (**OPEN QUESTION**).
- **Retensi/penghapusan:** tidak ada aturan retensi numerik Owner untuk address; soft-delete tidak menghapus baris; jangan mengarang retensi. Order/shipping snapshot adalah data Commerce sesuai kontraknya.

### 5.9 DC-10 — Legacy Capability Fields

**Provider/owner kontrak:** Platform/Governance (capability contract) dengan Identity (identitas/profile) dan client (role/field mapping) sebagai consumer terdampak.

#### 5.9.1 Kontrak aktif vs legacy

**KEPUTUSAN OWNER `B-14`/`B-18` (`B-17` untuk role alias):**
- `user_capabilities.resource_id` dan `expires_at` **bukan bagian kontrak aktif**; capability grant bersifat general action-level tanpa object scope atau expiry semantics; field hanya boleh dihapus setelah dependency dan migration checks.
- `user_profiles.is_verified` bukan otoritas KYC; boleh dihapus hanya setelah semua consumer diperiksa.
- Role canonical hanya `user`/`admin`; mobile tidak menganggap alias legacy sebagai role aktif; hapus alias setelah consumer/data compatibility checks; jangan mengarang role.

**FAKTA kondisi saat ini:**
- `resource_id`/`expires_at` ada di DDL + index + constraint (`000001:2251-2259,2695-2698,3011-3014,3055`), tetapi tidak dimodelkan/dipakai entity/repository/service non-test; active check hanya `revoked_at IS NULL`; partial unique active hanya berlaku untuk `resource_id IS NULL`; kemungkinan ada baris live dengan `resource_id` non-null tidak dapat dipastikan (**UNVERIFIED**). Ini berarti secara kontrak kolom inert, tetapi secara data/schema masih ada dan dapat mempengaruhi constraint/migrasi.
- `is_verified` ada di schema (`000001:2292`), dibaca di self profile repository/DTO dan admin list/detail; tidak ditemukan penulisan `true` non-test; admin UI mengirim filter `is_verified` sementara handler `ListUsers` yang diperiksa tidak memetakan parameter tersebut (FACT detail §3.7). Nilai live **UNVERIFIED**.
- Mobile parser memetakan alias legacy (FACT §3.7) dan `AccountStatus`/role enum; backend DB hanya `user|admin`.

#### 5.9.2 Target dan dependency/removal checks

**Target kontrak:**
- Tidak ada field `resource_id`/`expires_at` dalam kontrak API/DTO/domain/event capability; tidak ada scope objek/expiry pada grant.
- Tidak ada consumer yang membaca `user_profiles.is_verified` sebagai KYC/verifikasi authority; source verifikasi adalah `user_verifications.status` (via proyeksi Verification untuk publik).
- Role/otorisasi hanya memakai canonical `user`/`admin`; tidak ada alias legacy di kontrak API/DTO aktif; client boleh memetakan data lama sementara hanya selama migrasi yang disetujui, tanpa memperlakukan alias sebagai role aktif.

**Removal/dependency gate (REKOMENDASI wajib sebelum perubahan schema/client apa pun; `KEPUTUSAN OWNER` mensyaratkan dependency/migration checks):**
1. **Code reference scan:** semua referensi `resource_id`/`expires_at` pada capability (termasuk SQL mentah, view, function, trigger, test), `is_verified` di backend/admin/mobile/web, dan alias role di client/test.
2. **Database dependency scan:** constraint/index/FK/view/trigger/function yang menyentuh kolom; partial unique active dan unique `(user_id, capability, resource_id)` harus ditangani dalam migration yang direncanakan; **data profiling read-only** untuk baris `resource_id IS NOT NULL`/`expires_at IS NOT NULL` dan nilai `is_verified=true` (live **UNVERIFIED**).
3. **Consumer compatibility check:** pastikan tidak ada client/domain yang masih mengirim/mengharapkan field (admin UI filter/response, mobile parser, website types, domain query SQL); contract test lintas app.
4. **Migrasi bertahap:** hentikan penulisan/pembacaan baru lebih dulu (feature/contract deprecation), observasi, baru drop kolom/field setelah approval; jangan big-bang (`TARGET_ARCHITECTURE.md` TD-10/AP-12).
5. **Audit/evidence:** simpan bukti dependency scan dan keputusan migrasi; tidak ada perubahan schema/database pada P0-B ini.
6. **Batas:** Owner decision melarang mengarang role/aturan baru; penghapusan field legacy adalah implementation concern setelah checks, bukan keputusan bisnis baru (`OWNER_DECISIONS.md` §21.2).

---

## 6. Failure Handling, Security, dan Data Protection

| Skenario | Perilaku target (**REKOMENDASI** kecuali disebut KEPUTUSAN OWNER) | FAKTA implementasi saat ini |
|---|---|---|
| Account status change diminta Admin/Moderation | Command ke Identity; validasi transisi/policy/capability; audit + event dalam tx; gagal → tidak ada perubahan | Admin menulis via `AdminRepository.UpdateUserStatus`; moderation worker menulis via `UserRepository.Update`; audit `LogTx` untuk admin, moderation tidak audit eksplisit; status multiple writer. |
| Perubahan status mengurangi full-access admin terakhir | Ditolak dengan conflict terstruktur; lock+verify invariant di tx yang sama | `invariant.Lock/Verify` ada di `UpdateUserStatusGuarded`, `SetRole`, `RevokeGuarded`, moderation suspend; moderation restore tidak memakai lock/verify. |
| Refresh reuse/consumed/revoked | Revoke family + evict + `401 TOKEN_REUSE`; audit/observability tanpa token | `auth_handler.go:886-914`; `MarkReusedAndRevokeFamily`; evictor dipanggil. |
| Refresh untuk akun non-active/deleted | Tolak; efek revocation sesuai kontrak status | `auth_handler.go:918-948`; row session belum di-revoke untuk suspend/activate/unban; access token tetap valid sampai expiry pada route tanpa `RequireActiveAccount`. |
| Actor resolution gagal | Fail-closed untuk endpoint terproteksi; publik eksplisit saja; error terstruktur | `ActorContextInject` lanjut tanpa actor (`actor_context.go:80-92`); capability middleware menolak actor nil; handler user_id-only tetap lanjut. |
| `SystemCallerID` dari request eksternal | Ditolak; tidak ada jalur request→sentinel; identitas layanan eksplisit/scoped/audited | Sentinel dipakai internal di service/worker/webhook checker; DB melarang users row sentinel; `IsAdmin` tanpa bypass. |
| Audit wajib gagal | Command rollback/gagal; tidak ada perubahan tanpa audit | `LogTx` fail-closed untuk beberapa admin action; capability assign/revoke memakai `LogSafe`; `AdminAuditLogger` skip SystemCallerID. |
| Capability grant/revoke gagal/invariant | Transaksi rollback; error terstruktur; audit wajib tercatat | `CreateGrant`/`RevokeGuarded` tx; audit `LogSafe` terpisah setelah write (bisa hilang bila audit gagal). |
| Terms write gagal saat registrasi | Registrasi rollback (user tidak dibuat tanpa acceptance saat diwajibkan); error | Source menulis acceptance dalam tx exchange sebelum commit (`auth_handler.go:376-431`); kegagalan → 500/rollback. |
| Platform active terms tidak tersedia/rusak | Fail-closed untuk validasi yang membutuhkan; error terstruktur; dormant policy sesuai kontrak Platform | `getActiveTermsVersion` mengembalikan "" jika no row/NULL; malformed → error 500; membaca `platform_configs` langsung. |
| Address mutasi gagal geography/healing | Transaksi address rollback; error jelas; efek lintas-domain tidak boleh menyebabkan partial write | `resolveGeography` fail-closed jika validator nil; `HealDeferredListings` dipanggil dalam tx yang sama, error membatalkan address (`address_service.go:223-232`). |
| Public profile gagal/sensitif | Non-leaking 404/5xx; tidak membocorkan status mentah/PII; degraded lifecycle menyembunyikan media/sosial/origin | `GetPublicProfile` error mapping; block check error diabaikan (`_ =`); KYC boolean dari Verification; raw status tidak keluar. |
| Token/secret/PII di log/audit | Dilarang (`B-13`/`B-14`); gunakan ID/reference | `AdminAuditLogger` menerima metadata bebas tanpa validator/redactor; token tidak tercatat di audit yang diperiksa; `auth_handler` log email/firebase UID pada beberapa titik (`:208-212`). |
| Session eviction/FCM gagal | Revoke tetap sukses; kegagalan dicatat/retry idempoten; tidak membuat notifikasi user dari retry internal (`B-19`) | Evictor dipanggil setelah commit; FCM deactivation best-effort; evictor hanya local instance (komentar `dependencies.go:1055-1058`). |
| Env/runtime provider/database | **UNVERIFIED**; tidak ada klaim live | Tidak ada build/test/migration/query live yang dijalankan. |

**Security considerations:**
- Access token authority selalu dari DB/contract, bukan claim role (`token_service.go:32-48`); fail-closed untuk actor/capability/account gate.
- Password/token/NIK asli/nomor rekening lengkap tidak pernah masuk audit/log (`B-13`); audit wajib transaksional via AuditPort (P0-A); event payload minimum via DC-12.
- SystemCallerID tidak boleh menjadi bypass security/audit (`B-20`); implementasi identitas layanan internal harus eksplisit/scoped (DC-04).
- Data publik hanya allowlist §5.6; KYC status hanya boolean approved; alamat publik hanya redaksi City/Province + opt-in map.
- Rate limiting/CSRF/CORS/secrets/key management/KYC encryption di luar P0-B kecuali rujukan (`B-03`/`B-14`); runtime **UNVERIFIED**.

---

## 7. Komunikasi Lintas-Domain dan Dampak Client

### 7.1 Peta kontrak (semantik, bukan API detail)

| Kontrak | Provider → Consumer | Interaksi | Data minimum / aturan |
|---|---|---|---|
| **DC-01a Account eligibility/status query** | Identity → semua domain terautentikasi, middleware, Admin BFF, worker | Sinkron (fail-closed untuk gate) + event via DC-12 | `user_id`, `account_status`, deleted/removed, role canonical, verifikasi relevan; error terstruktur; tanpa PII mentah. |
| **DC-01b Account status change command** | Admin/Governance/Moderation → Identity | Sinkron command (+ event DC-12) | target, transition/action, policy/reason, actor, correlation, expected state/idempotency; hasil/error/audit ref; `B-16`, `B-13`, `B-19`. |
| **DC-02 User Profile** | Identity self/profile → Identity auth/self delivery; consumer internal via query contract | Sinkron query/command + event bila perlu | identitas/profil, username immutable, media ref, locale CAS, verifikasi email/phone; tanpa KYC/seller authority. |
| **DC-03 Authentication & Session** | Identity → Mobile/Admin/Web? (Web read-only tidak auth), Realtime/Presence, Interaction/Notification/FCM adapter, domain read model | Sinkron (auth/exchange/refresh/logout/revoke/delete) + asinkron (session-change/status events via DC-12) | token/session contract, family/session scope, revocation reason/timestamp, no raw token; `B-19`/`B-20`; admin session refresh/logout/revocation; mobile `DELETE /users/me`. |
| **DC-04 Actor Context & SystemCallerID** | Identity/Platform/Audit → semua middleware/domain/worker | Sinkron konteks/otorisasi + audit/observability | actor ID/role/capabilities/state, service identity scope, correlation; tanpa secret/token; `B-20`/`B-13`; call-site inventory §5.4.4. |
| **DC-05 Role & Capability** | Identity (role) + Platform/Governance (catalog/grants) → ActorResolver/middleware/Admin/Governance | Sinkron query/command evaluation + event perubahan role/grant bila diperlukan | role canonical `user|admin`, capability catalog strings, grant/revoke status/actor/audit ref; action-level no scope/expiry; `B-17`/`B-14`/`B-18`. |
| **DC-06 Public Profile Projection** | Identity (+ query contracts Verification/Commerce/Address/Social block) → Website, Mobile, Social, Interaction, Discovery, public API | Sinkron query + event/proyeksi bila diperlukan | field allowlist §5.6; lifecycle coarsened; `is_kyc_verified` boolean dari `user_verifications.status`; tolak PII/KYC detail/alamat penuh; `B-14`/`B-17`/`B-18`. |
| **DC-08 Terms Acceptance** | Platform (content/version) → Identity; Identity (acceptance) → auth/Admin/Governance queries | Sinkron query/command | `doc_type`, versi aktif, konten/URL/referensi; acceptance `user_id/doc_type/doc_version/accepted_at`; versi+timestamp; ownership Platform vs Identity (`B-14`/`B-18`). |
| **DC-09 Address** | Identity → Commerce/Shipping/marketplace; Platform Geography → Identity | Sinkron query untuk order/shipping; event/command address-changed (target) | alamat lengkap/wilayah/primary/availability untuk transaksi; publik hanya City/Province + opt-in map; `B-18`; order snapshot. |
| **DC-10 Legacy Capability Fields** | Platform/Governance + Identity + client | Kontrak deprecation/migrasi (bukan runtime API) | `resource_id`/`expires_at` tidak aktif; `is_verified` bukan KYC authority; role alias non-aktif; dependency/migration checks (`B-14`/`B-17`/`B-18`). |
| **DC-07 (tidak didefinisikan di P0-B)** | — | — | Tidak dibuat/dikarang di dokumen ini; address tercakup DC-09. |
| **DC-11/DC-12 (P0-A)** | Governance/Audit & Platform → seluruh domain | Sinkron AuditPort + outbox/event at-least-once | Dipakai sebagai fondasi audit/event Identity; detail mengikuti `P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md`. |

### 7.2 Arah dependency dan batas yang perlu diperbaiki

- **Identity keluar:** query/command/peristiwa DC-01/02/03/04/05(role)/06/08/09; Identity tidak mengimpor repository Commerce/Verification/Interaction/Governance. **FAKTA pelanggaran saat ini:** `user_profile_service.go:13-28` impost seller/subscription/commercegov/publickyc/viewercontext/capability/outbox/media; `user_handler.go:18-23` blockcheck/mediaresolve; `address_service.go:10-11` commerce/forsale; `auth_handler.go:15-29` notification repo/Firebase/platform config SQL.
- **Identity masuk:** Platform (config terms/version, geography, outbox, AuditPort, capability enforcement contract), Integration adapter (Firebase verification), Verification (KYC public badge via query/projection), Commerce (seller display/authority facts via query/projection), Social block via contract; tidak ada shared table write.
- **Platform/Governance:** capability catalog/grants (DC-05/DC-10) dan AuditPort; tidak memiliki role/account status/terms acceptance/address.
- **Komunikasi gate langsung:** eligibility akun, KYC badge, seller display, address untuk order, capability evaluation adalah sinkron dengan kontrak error/timeout dan fail-closed untuk keputusan otorisasi/uang/akun; efek notifikasi/eviction/proyeksi/audit trailing melalui DC-12/DC-11 (`B-19`).
- **Larangan:** tidak ada transaksi DB lintas domain (kecuali satu domain yang memiliki data; address↔Commerce healing adalah pelanggaran yang direkomendasikan dihapus); tidak ada direct SQL lintas domain; worker memanggil application service owning domain (`AP-02`/`AP-07`).

### 7.3 Dampak Mobile

**Fakta yang sudah selaras:** Mobile memakai Firebase + exchange backend; access/refresh secure storage; refresh single-flight; logout/logout-all/sessions/revoke; `DELETE /users/me` untuk delete; public KYC hanya membaca `is_kyc_verified` (komentar `public_kyc_wire.dart:3-33`); tidak ada admin capability UI; role canonical enum `guest/user/admin` (meski parser masih menerima alias).

**Dampak/perubahan yang diperlukan pada tahap implementasi (REKOMENDASI, bukan perubahan sekarang):**
- Hapus/ganti `deactivateAccount` route `/users/:id/deactivate` yang tidak ada → gunakan `DELETE /api/v1/users/me` sesuai `B-20`; putuskan UI apakah aksi deactivate & delete dipisah/digabung (OPEN QUESTION produk/UX).
- Hapus parsing alias role legacy setelah compatibility check; jangan perlakukan alias sebagai role aktif (`B-17`).
- Pastikan kontrak `account_status`, role canonical, `is_kyc_verified` (dari Verification projection, bukan `user_profiles.is_verified`), dan seller authority tetap dari backend; client tidak menghitung authority final.
- Session: pertahankan refresh rotation/logout/revocation; jangan menyimpan/menampilkan token di log; error `TOKEN_REUSE`/`ACCOUNT_INACTIVE`/`USER_NOT_FOUND` ditangani dengan sign-out terkendali; session eviction realtime mengikuti kontrak.
- Terms: koordinasi `kTermsDocumentVersion` dengan active version; perilaku re-acceptance existing user menunggu kontrak/OPEN QUESTION; client tidak menjadi authority.

### 7.4 Dampak Admin

**Fakta:** Admin login Firebase exchange; route capability-gated; `GET /admin/me` mengembalikan role/is_admin/capabilities/full_access/missing; halaman user management punya suspend/activate/ban/unban/role/capabilities; audit UI; tetapi hanya menyimpan access token localStorage, tanpa refresh/logout backend.

**Dampak target:**
- **Wajib `B-20`:** implementasi admin session harus menyimpan/menggunakan refresh token sesuai kontrak Identity, melakukan refresh/rotation, logout memanggil backend revocation, dan menangani 401/revocation secara fail-closed; tidak boleh hanya bergantung access token localStorage. Pilihan storage/httpOnly cookie/secure storage/CSRF adalah desain teknis **OPEN QUESTION**.
- **Wajib `B-16`:** aksi suspend/activate/ban/unban/restore adalah command ke Identity (via route existing yang didelegasikan ke Identity contract), bukan direct SQL; audit via AuditPort transaksional (bukan `LogSafe` best-effort); reason sesuai policy Governance.
- **Wajib `B-17`:** admin role bukan capability otomatis; UI/route gating tetap capability-based; capability catalog/grant UI tetap; role assignment hanya `user|admin`; `full_access` derived (role + semua capability), bukan kolom/role.
- **Public/admin split:** admin user detail tidak boleh memakai public projection; `is_verified` legacy tidak boleh ditampilkan sebagai status KYC authority (gunakan `user_verifications.status` / Verification contract); `is_verified` filter/field saat ini tidak dipetakan penuh di backend dan menjadi kandidat pembersihan (DC-10) setelah consumer check.
- **Tidak ada kebutuhan endpoint admin auth baru** berdasarkan keputusan Owner; existing Identity session endpoints dipakai.

### 7.5 Dampak Website

**Fakta:** Website read-only, tanpa login/sesi, hanya public profile/posts/ratings; `fetchPublic` tanpa Authorization; tipe publik tidak mendeklarasikan `is_kyc_verified`; lifecycle dikoarsen defensif (unknown → unavailable).

**Dampak target:**
- Website tetap hanya mengonsumsi public projection DC-06; tidak mendapat endpoint/session/terms/address privat; tidak menampilkan KYC flag/detail/rekening/alamat lengkap; tidak menjadi kanal admin.
- Perubahan field public projection (mis. field allowlist/`roles`) harus melalui contract review dan backward compatibility; website defensive lifecycle tetap selaras dengan canonical coarsening.
- Tidak ada aksi implementasi website di P0-B; dampak kontrak dicatat untuk task migrasi client berikutnya.

### 7.6 Kompatibilitas API dan contract test

- **REKOMENDASI:** pertahankan `/api/v1` route existing; tidak membuat endpoint baru untuk kebutuhan yang sudah tercakup (`/auth/*`, `/users/me`, `/users/:id`, `/addresses`, `/admin/users/:id/*`); perubahan status/DTO/visibility harus melalui review kontrak + contract test lintas mobile/admin/web (AP-09).
- Perubahan behavior yang wajib (admin refresh/logout/revocation, mobile deactivation, removal legacy) dilakukan bertahap dengan adapter/facade/deprecation window; jangan menghapus/mengubah sebelum consumer checks (`B-14`/`B-17`/`B-18`/`B-20`, TD-10).

---

## 8. Risiko

| ID | Risiko | Evidence | Dampak | Kontrol/mitigasi target |
|---|---|---|---|---|
| **R-P0B-01** | Multiple writer `users`/`user_profiles`/`account_status` tetap ada | `auth_handler.go` SQL langsung; `admin_repository_impl.go:357-414`; `moderation_event_handler.go:682-991`; `UserRepository` claim `user_repository.go:5-13` | Invariant/audit/event tidak konsisten; pelanggaran `B-16`; race status | Identity single writer, semua tulis via application service; admin/worker memanggil Identity contract; architecture/import/SQL lint. |
| **R-P0B-02** | Fail-open actor/otorisasi | `actor_context.go:80-92`; handler user_id-only; route subset `RequireActiveAccount` | Endpoint terproteksi lolos tanpa actor/status | Fail-closed middleware/actor; klasifikasi route publik eksplisit; test negative; `AP-05`/`B-20`. |
| **R-P0B-03** | SystemCallerID menjadi bypass luas/audit hilang | Inventory §5.4.4; `admin_audit_logger.go:55-59,95-99`; bypass account/seller/finance/order/social | Akses tidak sah/audit tidak lengkap; pelanggaran `B-20`/`B-13` | Ganti dengan service identity eksplisit/scoped/audited; allowlist operasi; audit wajib tidak di-skip; jangan tambah bypass. |
| **R-P0B-04** | Sesi admin tidak memenuhi `B-20` | `LoginPage.tsx:58-62`; `client.ts:234-240`; tidak ada `/auth/refresh`,`/auth/logout` di admin | Session admin tidak dapat di-refresh/revoked; keamanan bergantung token lokal | Implementasi kontrak session Identity di admin; backend revocation; storage/transport review (OPEN). |
| **R-P0B-05** | Mobile deactivation memanggil route hilang | `auth_api_datasource.dart:83-93`; `user_api_datasource.dart:261-270` vs `routes_core.go:276,1637` | Fitur deactivation gagal; kontrak drift | Selaraskan ke `DELETE /users/me`; hapus panggilan lama; contract test; keputusan UI split (OPEN). |
| **R-P0B-06** | Status non-active tidak langsung mencabut sesi/evict | `admin_service.go:118-207` tidak revoke session; hanya `user.banned` event; `auth_handler.go` cek status saat refresh | Access token masih berlaku di route tanpa gate; socket/refresh tetap hidup | Kontrak session-change/repositori status; revoke+evict pada restrict/ban/delete; route policy; `B-19`/`B-20`. |
| **R-P0B-07** | Legacy fields/alias dihapus prematur atau tetap dipakai sebagai authority | `is_verified` reads; `resource_id`/`expires_at` schema; mobile role parser; admin UI filter | Regresi client/admin; KYC salah arti; migrasi rusak | Dependency/data/migration checks DC-10; phaseout bertahap; contract test; tidak menghapus sekarang. |
| **R-P0B-08** | Cross-domain import/SQL di Identity & consumer | `user_profile_service.go:13-28`; `address_service.go:10-11,223-232`; consumer SQL user_profiles grep | Siklus dependency; perubahan tabel memutus domain; transaksi lintas domain | Query/command contract/read model; hapus `HealDeferredListings` dari tx Identity via event/command; ownership registry/CI lint. |
| **R-P0B-09** | Event/audit coverage tidak lengkap | Hanya `user.banned`/`user.deleted` ditemukan; `user.created`/`user.role_changed` handler no-op `outbox_worker.go:919-920`; `LogSafe` di capability; `AdminAuditLogger` skip system | Notifikasi/audit/proyeksi hilang; pelanggaran `B-19`/`B-13` | Transactional outbox + AuditPort untuk transisi penting; katalog event/registry (P0-A/DC-12); error outbox tidak diabaikan. |
| **R-P0B-10** | Terms/version tidak sinkron dengan client/Platform; aturan re-acceptance belum jelas | `kTermsDocumentVersion='2026-12-16'`; config dormant seed; `auth_handler.go` rules; tidak ada consumer acceptance lain ditemukan | Registrasi terblokir/acceptance tidak tercatat; drift versi | Kontrak Platform→Identity; koordinasi versi saat implementasi; putuskan re-acceptance/retensi (OPEN); tidak mengarang aturan. |
| **R-P0B-11** | Address/public projection kebocoran data atau coupling transaksi | `HealDeferredListings` dalam tx; `public_origin` fields; blockcheck error diabaikan; consumer SQL langsung | Data alamat/koordinat bocor; kegagalan Commerce membatalkan address; performa | Redaction single authority; block fail-closed; kontrak query/event; test keamanan; `B-18`. |
| **R-P0B-12** | FCM/realtime ownership & multi-instance eviction tidak jelas | `logout_current_session_service.go` import repo FCM; `dependencies.go:1055-1059` local eviction only; `ws_eviction_handler.go` event | Token/socket revoked tidak konsisten; coupling repository | Kontrak formal Identity↔Notification/Realtime (B-19); ownership `fcm_tokens` (OPEN); event/eviction idempoten. |
| **R-P0B-13** | Capability catalog/grant governance & full-access invariant belum lengkap | Catalog hard-coded; grant audit `LogSafe`; catalog change process belum ada; role/cap invariant lock ada | Perubahan capability tidak terkontrol; audit grant hilang; admin lockout/eskalasi | Governance catalog process (OPEN); AuditPort; invariant dipertahankan; review perubahan catalog. |
| **R-P0B-14** | Bukti runtime/live tidak tersedia | Tidak ada build/test/query live; `UNVERIFIED` semua perilaku | Rencana implementasi bisa salah | Evidence plan read-only/test disetujui Owner; tidak mengklaim runtime sebelum evidence. |
| **R-P0B-15** | `roles` atau field publik lain terekspos tanpa review | `PublicUserResponse.Roles` (`user_response.go:187`); website types omit KYC flag; consumer SQL langsung | Kebocoran info internal/admin role atau kontrak drift | Review allowlist public projection (OPEN); contract test lintas app; versioning. |

---

## 9. Rekomendasi Teknis (REKOMENDASI, belum disetujui)

| ID | Rekomendasi teknis | Dasar/evidence | Status |
|---|---|---|---|
| **R-P0B-01** | Jadikan Identity application service satu-satunya writer `users`, `user_profiles`, `account_status`, `role`, `auth_refresh_sessions`, `terms_acceptances`, `addresses`; migrasikan SQL langsung auth/admin/worker ke contract/use case. | Gap §3.2/§4; `B-16`/`B-17`/`B-18`/`B-14` | **REKOMENDASI** |
| **R-P0B-02** | Tetapkan state machine + command contract account status (Admin/Moderation → Identity) dengan policy/reason, audit/event transaksional, idempotency, dan invariant full-access admin; worker memanggil Identity service. | `B-16`/`B-13`/`B-19`; `admin_service.go`, `moderation_event_handler.go` | **REKOMENDASI** (detail transisi/reason policy → OQ) |
| **R-P0B-03** | Buat kontrak session-change formal: revocation/eviction/FCM trigger matrix, event via outbox/DC-12, port/consumer Realtime/Notification, multi-instance aman; jangan import repository FCM langsung. | `B-19`/`B-20`; `logout_current_session_service.go`, `dependencies.go:1055-1059` | **REKOMENDASI** |
| **R-P0B-04** | Penuhi `B-20` pada Admin: gunakan access+refresh, refresh rotation, backend logout/revocation; hapus ketergantungan access-token-localStorage; pertahankan capability gating dari `/admin/me`. | `B-20`; fakta admin client §3.9 | **REKOMENDASI** (storage/transport → OQ) |
| **R-P0B-05** | Selaraskan Mobile `deactivateAccount` ke `DELETE /users/me`; jangan menambah route lama; putuskan UI split deactivate vs delete secara terpisah. | `B-20`; fakta mismatch §3.9/§5.3.6 | **REKOMENDASI** |
| **R-P0B-06** | Terapkan fail-closed actor resolution: resolver error → tolak endpoint terproteksi; audit klasifikasi route publik vs private; uji negative untuk actor nil/DB error/account non-active. | `B-20`/AP-05; `actor_context.go:80-92` | **REKOMENDASI** |
| **R-P0B-07** | Ganti `SystemCallerID` dengan identitas layanan internal eksplisit/scoped/audited; jadikan call-site inventory §5.4.4 sebagai backlog migrasi; tidak menambah bypass; audit mandatory tidak di-skip. | `B-20`/`B-13`; inventory §5.4.4 | **REKOMENDASI/OPEN** (model identitas layanan) |
| **R-P0B-08** | Jadikan capability assign/revoke/role/status change transaksional dengan AuditPort mandatory (bukan `LogSafe`), plus event outbox bila diperlukan; pertahankan `governance.capability.assign`/`governance.role.assign`/self-guard/invariant. | `B-13`/`B-17`/`B-16`; `capability_service.go:280-388` | **REKOMENDASI** |
| **R-P0B-09** | Tetapkan governance perubahan capability catalog (tambah/rename/retire/criticality) dan jangan membuat list kedua; `canonicalCapabilities` tetap universe tunggal; review `seller.verification.review` wire value legacy. | `B-17`; `capability.go:241-293`, `catalog.go:8-18` | **REKOMENDASI/OPEN** (approver/proses) |
| **R-P0B-10** | Pisahkan komposisi public/self profile dari repository domain lain: gunakan query contract untuk Verification KYC badge, Commerce seller facts, Address public origin/map, Social block; Identity tidak import repository domain lain. | `B-18`/`B-14`/`AP-02`; `user_profile_service.go:13-28`, `user_handler.go:18-23` | **REKOMENDASI** |
| **R-P0B-11** | Hapus coupling transaksi `address_service` → `commerce/forsale.HealDeferredListings`; ganti event/command idempoten; pertahankan lock/primary/geography validation dan order snapshot. | `B-18`/`AP-02`/`AP-04`; `address_service.go:223-232` | **REKOMENDASI** (atomicity vs eventual → OQ) |
| **R-P0B-12** | Tetapkan Platform→Identity contract untuk terms active version/konten; Identity tidak baca `platform_configs` langsung; pertahankan server timestamp/versi/history/idempotent; tetapkan re-acceptance/retensi melalui review kontrak/OPEN. | `B-14`/`B-18`; `auth_handler.go:96-147` | **REKOMENDASI** |
| **R-P0B-13** | Susun dependency/data/migration check checklist untuk `is_verified`, `resource_id`/`expires_at`, role alias; lakukan read-only profiling live sebelum removal; phaseout bertahap dan contract test lintas app. | `B-14`/`B-17`/`B-18`; fakta §3.7 | **REKOMENDASI** (execution butuh approval) |
| **R-P0B-14** | Tetapkan allowlist final public projection (termasuk keputusan `roles`), lifecycle/block fail-closed, dan non-leaking error; review field `is_kyc_verified`/seller/address origin/map; tambah contract test Website/Mobile/Social/Discovery. | `B-14`/`B-17`/`B-18`; `user_response.go:151-220` | **REKOMENDASI/OPEN** (`roles` exposure) |
| **R-P0B-15** | Tambahkan observability/audit minimum: auth failure/refresh reuse/session revoke/account status/role/capability change, correlation ID, tanpa token/PII; rate limiting auth endpoint; verifikasi runtime melalui evidence plan. | `B-13`/`B-19`/`B-20`; gap §3.10 | **REKOMENDASI** |
| **R-P0B-16** | Tetapkan ownership `fcm_tokens` dan kontrak deactivation/registration token device antara Identity/Interaction/Notification; jangan biarkan auth mengimpor repository notification. | `B-19`; `logout_current_session_service.go:138-144`; Phase 1 DC-03 open | **REKOMENDASI/OPEN** |

---

## 10. Open Questions

> Hanya hal yang belum diputuskan/butuh review teknis; keputusan Owner `B-01`–`B-20` tidak dibuka ulang. Self-review bukan prasyarat P0-B dan tidak dijadikan gate di sini.

| ID | Open question | Status/batas | Dampak |
|---|---|---|---|
| **OQ-P0B-01** | Bagaimana desain teknis session admin: penyimpanan refresh token (httpOnly cookie/secure storage/browser memory), CSRF/CORS, mekanisme refresh/logout UI? | **OPEN QUESTION/REKOMENDASI** — `B-20` hanya menetapkan kewajiban refresh/logout/backend revocation, bukan mekanisme | Implementasi client admin, keamanan XSS/CSRF, contract test. |
| **OQ-P0B-02** | Apakah UI Mobile mempertahankan dua aksi terpisah (`deactivate` dan `delete account`) atau menggabungkannya menjadi satu alur `DELETE /users/me`? | **OPEN QUESTION produk/UX** — endpoint sudah ditetapkan `B-20`; jangan menambah route lama | UX/copy mobile, migrasi panggilan `deactivateAccount`, analytics. |
| **OQ-P0B-03** | Apa matriks transisi legal final dan kewajiban reason per transisi account status (mis. `suspended→banned`, banned permanence, restore oleh moderation), serta katalog reason Governance? | **OPEN QUESTION policy/Governance** — `B-16` menetapkan ownership policy/reason; source memiliki guard sebagian | Kontrak command DC-01, audit reason, validasi transisi, test. |
| **OQ-P0B-04** | Apakah akun non-active boleh mengakses endpoint baca/self tertentu, atau semua akses selain pemulihan diblokir? Bagaimana access token yang masih valid ditangani setelah suspend/ban? | **OPEN QUESTION security/route policy** — source `RequireActiveAccount` hanya subset route; refresh menolak non-active | Klasifikasi route, fail-closed middleware, contract API/error, UX. |
| **OQ-P0B-05** | Apakah perubahan status non-active (`suspended`/`banned`) wajib me-revoke refresh session dan meng-evict socket/FCM secara langsung, dan bagaimana efek restore/unban? | **OPEN QUESTION/rekomendasi** — `B-19`/`B-20` menetapkan kontrak session-change; source belum konsisten | Trigger matrix DC-03, event/outbox, notifikasi, security. |
| **OQ-P0B-06** | Siapa pemilik `fcm_tokens` dan bagaimana kontrak device token antara Identity auth/logout dan Interaction/Notification/Push? | **OPEN QUESTION ownership** — `B-19` menetapkan kontrak formal; Phase 1 DC-03 mencatat ownership belum ditetapkan | Boundary paket, migrasi import langsung, eviction/FCM semantics. |
| **OQ-P0B-07** | Apakah ada data live `user_profiles.is_verified=true`, `user_capabilities.resource_id IS NOT NULL`, atau `expires_at IS NOT NULL`, dan consumer eksternal/domain mana yang masih membacanya? | **UNVERIFIED/OPEN** — schema dan consumer statis ditemukan; live profiling belum dilakukan | Removal `B-14`/`B-18`, migrasi unique index/constraint, risiko regresi. |
| **OQ-P0B-08** | Apakah `roles` (termasuk `admin`) boleh terekspos pada public profile projection? Field publik final apa saja yang disetujui? | **OPEN QUESTION/rekomendasi** — `B-17` canonical role, tidak mengatur eksposur publik | DC-06 allowlist, Website/Mobile/Social parsing, keamanan informasi. |
| **OQ-P0B-09** | Apa aturan re-acceptance terms saat versi berubah untuk user existing, kapan versi dormant/enforced, bagaimana approval/publikasi konten, retensi record acceptance, dan koordinasi versi client? | **OPEN QUESTION** — `B-14`/`B-18` hanya menetapkan ownership + versi/timestamp; source memiliki perilaku current | Kontrak DC-08, UX/legal, migrasi versi terms mobile. |
| **OQ-P0B-10** | Apa kontrak persis untuk address yang dikonsumsi Commerce (field minimum, versi/snapshot, kapan query), consumer selain Commerce, dan apakah `HealDeferredListings` harus atomik atau eventual? | **OPEN QUESTION/rekomendasi** — `B-18` menetapkan ownership + explicit contract | DC-09 contract, transaksi/event, performa, order/shipping. |
| **OQ-P0B-11** | Apa model identitas layanan internal pengganti `SystemCallerID` (autentikasi, scope, aktor audit, operasi yang diizinkan) dan bagaimana migrasi tiap call site? | **OPEN QUESTION** — `B-20` menetapkan batas, desain belum ditetapkan | DC-04, audit, keamanan internal, worker/webhook. |
| **OQ-P0B-12** | Bagaimana tata kelola perubahan capability catalog (siapa menyetujui tambah/rename/retire, bagaimana criticality/versioning, kapan wire value legacy `seller.verification.review` diubah)? | **OPEN QUESTION** — `B-17` menetapkan ownership; proses belum ada | DC-05/DC-10, rilis capability, audit UI/test. |
| **OQ-P0B-13** | Apakah `user.created`/`user.role_changed` dan event status/role/capability lain harus menjadi event resmi (nama/versi/payload) dan siapa consumer-nya? | **OPEN QUESTION** — katalog/versioning DC-12; source hanya handler no-op `outbox_worker.go:919-920` | DC-12 event registry, notifikasi/proyeksi, audit. |
| **OQ-P0B-14** | Bagaimana membuat blockcheck public profile fail-closed saat lookup error tanpa membocorkan status blokir, dan apakah `GetPublicUser`/consumer lain membutuhkan cache/versioning projection? | **OPEN QUESTION/rekomendasi** — source `_ = h.db.WithTx` mengabaikan error blockcheck | DC-06 security/error semantics, performa. |
| **OQ-P0B-15** | Nilai final parameter session/security (durasi access/refresh/restricted, rotasi secret JWT, rate limit, retensi session/expired cleanup) dan apakah `DeleteExpired` dipanggil worker? | **OPEN QUESTION/UNVERIFIED** — nilai source adalah implementasi saat ini, bukan keputusan Owner; tidak ditemukan cleanup worker non-test | Keamanan/session lifecycle, operasional DB. |
| **OQ-P0B-16** | Apakah ada kontrak lintas-domain/consumer lain untuk terms acceptance record dan bagaimana audit akses query acceptance? | **OPEN QUESTION** — Phase 1 DC-09 mencatat consumer belum jelas; source hanya auth handler | DC-08 query/access/audit. |
| **OQ-P0B-17** | Bagaimana bukti runtime/live untuk seluruh alur (exchange, refresh reuse, logout, eviction, status change, terms, address, public projection, admin session, mobile route)? | **UNVERIFIED** — tidak ada runtime/test/DB live yang dijalankan | Acceptance implementasi dan rollout. |

---

## 11. Acceptance Criteria

Spesifikasi P0-B dapat diterima untuk melanjutkan desain/implementasi tahap berikutnya hanya bila seluruh kriteria berikut terpenuhi melalui review terpisah (**bukan** persetujuan implementasi pada dokumen ini):

### 11.1 Kelengkapan dan kepatuhan keputusan Owner

- [ ] Tujuan/ruang lingkup, acuan Owner `B-01`–`B-20`, pemetaan kontrak, audit fakta dengan path/simbol, target per kontrak, ownership/single-writer, alur auth/session, lifecycle status, role/capability, actor/SystemCallerID, terms/address, public projection, legacy fields, dampak client, risiko, rekomendasi, open questions, dan acceptance criteria tersedia serta konsisten.
- [ ] Tidak ada keputusan Owner yang diubah/dibuka ulang: `B-16` (identity account status lifecycle + command), `B-17` (role canonical + capability catalog/grants), `B-14`/`B-18` (terms/address/KYC source/legacy fields), `B-19` (events/notifications/session contracts), `B-20` (SystemCallerID/admin session/mobile `DELETE /users/me`), `B-13` (audit/keamanan), `B-01`/`B-15` (batas seller authority).
- [ ] Semua klaim dibedakan eksplisit sebagai **FAKTA**, **KEPUTUSAN OWNER**, **REKOMENDASI**, **OPEN QUESTION**, atau **UNVERIFIED**; tidak ada klaim implementasi/run-time yang belum terverifikasi.
- [ ] Tidak ada perubahan source code/database/migration/konfigurasi/deployment/build/test/Git yang dilakukan/dianggap disetujui oleh dokumen ini.

### 11.2 Kriteria kontrak

- [ ] **Ownership & single writer:** setiap data Identity (`users`, `user_profiles`, `auth_refresh_sessions`, `terms_acceptances`, `addresses`, `users.role`, lifecycle `account_status`) memiliki owner jelas dan satu jalur tulis; role vs capability dipisah (Identity vs Platform/Governance); `fcm_tokens` ditandai OPEN; tidak ada kepemilikan baru tanpa dasar.
- [ ] **DC-01:** boundary identity/account status jelas; lifecycle status (`active/suspended/banned/deleted-removed`), transisi berdasarkan source/Owner, kontrak perubahan status dari Admin/Moderation ke Identity, reason/audit/event/idempotency/invariant, larangan worker menulis langsung, serta efek sesi/notifikasi tercakup; tidak mengarang transisi/aturan bisnis baru.
- [ ] **DC-02:** profile ownership, field self profile, username immutable, media validation, locale CAS, verification snapshot email/phone, batas KYC/seller/role/capability, dan single writer tercakup.
- [ ] **DC-03:** alur exchange/complete-profile/access token/refresh rotation/reuse detection/logout/logout-all/revoke-family/self-delete/revocation/session eviction/efek FCM tercakup; kontrak sesi admin (refresh/logout/backend revocation, tidak hanya token lokal) dan route mobile (`DELETE /users/me`, route lama tidak dipertahankan) diklarifikasi berdasarkan source + `B-20`; failure/security jelas; tidak membuat endpoint auth admin baru.
- [ ] **DC-04:** actor resolution, fail-closed behavior, larangan actorless continue pada endpoint terproteksi, batas `SystemCallerID` sesuai `B-20` (bukan bypass, dibatasi, diaudit), serta **call-site inventory lengkap** dengan path/baris/simbol dan constraint DB tersedia.
- [ ] **DC-05:** role canonical hanya `user`/`admin`; role milik Identity; capability catalog (39 canonical capability) milik Platform/Governance; admin role tidak otomatis capability; grant/revoke authority + audit + invariant full-access admin; action-level tanpa scope/expiry; legacy alias bukan kontrak aktif; tidak mengarang role/capability.
- [ ] **DC-06:** allowlist field publik dan larangan PII/KYC detail/alamat penuh/status mentah jelas; `is_kyc_verified` dari `user_verifications.status` (bukan `is_verified`); lifecycle coarsening `active/unavailable/removed`; seller display/address origin/map opt-in; komposisi via contract/projection (bukan import/SQL langsung); isu `roles` publik dicatat OPEN/rekomendasi.
- [ ] **DC-08:** Platform pemilik konten/versi terms; Identity pemilik acceptance (versi + timestamp server); transaksi/idempotent/history; minimum data/query; aturan re-acceptance/retensi tidak dikarang dan dicatat OPEN.
- [ ] **DC-09:** Identity pemilik address; limit/primary/lock/geography/soft-delete/redaksi publik; Commerce konsumen via explicit contract dan order snapshot; coupling `HealDeferredListings` diganti event/command (rekomendasi); tidak mengarang retensi.
- [ ] **DC-10:** `resource_id`/`expires_at` di luar kontrak aktif; `is_verified` bukan KYC authority; role alias bukan kontrak aktif; dependency/data/migration check dan removal gate bertahap; tidak ada perubahan schema sekarang.

### 11.3 Kriteria risiko, rekomendasi, open questions, dan kesiapan lanjut

- [ ] Risiko, rekomendasi teknis (R-P0B), dan open questions (OQ-P0B) lengkap, dapat ditelusuri ke evidence, dan tidak mencampur keputusan bisnis Owner dengan usulan teknis.
- [ ] Seluruh open questions teknis/bisnis yang belum tercatat dijadwalkan sesuai pemiliknya (Owner untuk hal bisnis yang belum diputuskan; arsitektur/Governance/Platform untuk detail teknis); tidak ada asumsi yang dipakai sebagai fakta.
- [ ] Evidence plan runtime/live/test (termasuk profiling data legacy, perilaku session/admin/mobile, seed terms, status outbox/worker) disetujui Owner sebelum implementasi; tidak ada klaim runtime pada dokumen ini.
- [ ] Dampak Mobile/Admin/Website dan kontrak test/kompatibilitas `/api/v1` tercatat; perubahan client/route/field legacy mengikuti phaseout bertahap dan dependency checks.
- [ ] Dokumen direview dan disetujui melalui proses review terpisah; pekerjaan P0-C tidak dimulai tanpa instruksi baru.

---

## 12. Penutup

**STOP.** Deliverable P0-B selesai setelah dokumen ini ditulis dan diperiksa. Tidak ada implementasi atau perubahan file lain selain dokumen ini. Dokumen telah **OWNER-APPROVED**; tidak melanjutkan ke P0-C tanpa instruksi baru.

# Phase 0.2 — Domain Boundary Mapping: Verification & KYC (Task 02)

> **Status:** Read-only factual mapping. Dokumen ini mendeskripsikan implementasi Verification & KYC yang ada pada repository saat ini. Fakta implementasi, interpretasi boundary, ketidakpastian teknis, dan pertanyaan untuk Owner dipisahkan secara eksplisit. Tidak ada penilaian kualitas desain, rekomendasi target architecture, atau penetapan business rule baru di dokumen ini.

---

## 1. Scope dan Metode Pemeriksaan

### 1.1 Repository state

**FAKTA (CONFIRMED):**
- Branch: `main`
- HEAD: `3c12aeefb4cee408a65d28eff5f64aa173267f01` (`Consolidate KYC and bank account convergence`, 2026-12-18 09:15:40 +0700)
- Tracked worktree bersih. Item untracked yang sudah ada sebelum tugas ini: `docs/architecture/archive/discovery/PHASE_0_1_FACTUAL_BASELINE.md` dan `docs/architecture/archive/discovery/PHASE_0_2_IDENTITY_ACCESS_BOUNDARY.md`.
- Tidak ada perubahan source code, migration, database, seed, konfigurasi, environment, atau Git state yang dilakukan. Satu-satunya file yang dibuat: `docs/architecture/archive/discovery/PHASE_0_2_VERIFICATION_KYC_BOUNDARY.md`.

### 1.2 Ruang lingkup dan metode

**FAKTA (CONFIRMED):**
- Pemeriksaan statis terhadap package `backend/internal/governance/verification`, wiring `backend/internal/serverboot/dependencies.go`, route `backend/cmd/core_server/routes_core.go`, DDL migration, mobile `apps/mobile/lib/domains/user/identity/verification` dan layar/profile terkait, admin `apps/admin/src/pages/UserVerificationsPage.tsx`/`hooks/useUserVerifications.ts`/`lib/api/sellers.ts`/`types/user-verification.ts`, serta integrasi tidak langsung di website (copy legal/privacy).
- Pencarian pemakai langsung `user_verifications`, `verification_documents`, `verified_nik_bindings`, `publickyc`, `IsUserVerifiedTx`, dan `HasPayoutAuthority` dilakukan untuk membatasi dependency langsung ke domain lain.
- Tidak ada build, test, runtime execution, migration, seed, atau query database yang dijalankan. Database live tidak diperiksa.

### 1.3 Label bukti

- **FAKTA (CONFIRMED)** — terlihat langsung pada committed source/manifest.
- **PARTIALLY CONFIRMED** — ada code/config path tetapi runtime end-to-end tidak diuji.
- **UNVERIFIED** — tidak dapat dipastikan dari source/audit ini.
- **INTERPRETASI** — pembacaan struktur/keterkaitan berdasarkan fakta, tanpa klaim normatif.
- **PERTANYAAN TERBUKA** — klarifikasi/keputusan Owner; bukan rekomendasi.

---

## 2. Backend Component Inventory

### 2.1 Entity dan status lifecycle

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| `UserVerification` + state machine | `backend/internal/governance/verification/entity/user_verification.go:1-249` | 8 state: `not_submitted`, `pending_review`, `needs_resubmission`, `approved`, `rejected`, `suspended`, `revoked`, `under_investigation` (`:15-24`). Transition map (`:26-35`): `not_submitted→pending_review`; `pending_review→{approved,rejected,needs_resubmission}`; `needs_resubmission→pending_review`; `rejected→pending_review`; `approved→{suspended,revoked,under_investigation}`; `suspended→approved`; `under_investigation→{approved,suspended,revoked,needs_resubmission}`; `revoked→{}`. Method `Submit` (`:112-124`), `Approve` (`:126-137`), `Reject` (`:139-153`), `RequestResubmission` (`:155-169`), `Suspend` (`:171-185`), `Revoke` (`:187-201`), `Investigate` (`:203-217`), `Restore` (`:219-230`). Reject/RequestResubmission/Suspend/Revoke/Investigate mewajibkan reason non-empty; Approve/Restore tidak. `HasPayoutAuthority`/`IsApproved` true hanya jika `status == approved` (`:232-241`). `NIKState` memuat `Fingerprint`, `Last4`, `VerifiedAt` (`:65-72`). |
| `VerificationDocument` entity | `backend/internal/governance/verification/entity/verification_document.go:1-82` | Hanya dua tipe dokumen: `identity_ktp` dan `identity_selfie` (`:19-34`); entity menyimpan `StorageKey` (raw S3 key), `DocumentName`, `SubmittedAt`, timestamp; tidak ada status per dokumen, tidak ada `document_url` (`:36-59`); constructor `NewVerificationDocument` (`:65-82`). Komentar menyatakan dokumen immutable evidence, review state berasal dari `user_verifications.status` (`:38-49`). |
| `ErrKYCRequired` | `backend/internal/governance/verification/entity/kyc_required.go:1-16` | Sentinel error global untuk aksi yang diblok karena KYC belum `approved`; dipakai gate pembelian/bid; HTTP mapper menandai `KYC_REQUIRED`. |
| `publickyc` | `backend/internal/governance/verification/publickyc/publickyc.go:1-111` | Satu-satunya proyeksi public global KYC: `IsApprovedStatus` hanya true untuk `approved` (`:37-46`); `LoadVerified(ctx, q, userIDs)` batch query `SELECT user_id, status::text FROM user_verifications WHERE user_id = ANY($1)` (`:57-110`); hanya boolean `is_kyc_verified` yang boleh keluar, bukan NIK/review metadata/8-state lifecycle (`:1-15`). |

### 2.2 Application services

**FAKTA (CONFIRMED):**

| Service | Lokasi | Tanggung jawab aktual |
|---|---|---|
| `VerificationService` | `backend/internal/governance/verification/application/verification_service.go:1-831` | `ApproveVerification` (`:237-322`): capability `seller.verification.review` (`requireReviewAuthority` `:201-228`), larang self-approval (`:245-247`), fail-closed jika guards belum diwire (`:248-250`), lock row via `GetForUpdate` (`:253`), cek status `pending_review` (`:262-268`), `full_name` non-empty (`:269-271`), evidence checker (`:273-281`), NIK state/fingerprint ada (`:282-288`), `BindNIKTx` ke `verified_nik_bindings` + gagal jika bound akun lain (`:290-297`), `MarkNIKVerifiedTx` (`:298-300`), `v.Approve` + repo update (`:302-307`), audit `user_verification_approved` (`:309-314`), outbox `seller.verification.approved` (`:316-320`). `RejectVerification` (`:325-364`), `RequestResubmission` (`:368-407`), `SuspendVerification` (`:411-450`), `RevokeVerification` (`:454-493`), `InvestigateVerification` (`:498-537`), `RestoreVerification` (`:541-577`) masing-masing capability check, lock row, entity transition, repo update, audit action, dan outbox event dalam satu transaksi. `GetVerificationTx`/`IsUserVerifiedTx`/`IsUserVerified` (`:581-628`): `IsUserVerifiedTx` true hanya jika `HasPayoutAuthority()` (`approved`). `GetStatus` (`:631-652`) mengembalikan `not_submitted` jika row tidak ada; `GetVerification` (`:656-670`); `GetVerificationWithUsername` (`:674-688`); `ResolveConflictingBinding` (`:702-727`) mencari binding fingerprint ke akun lain tanpa membuka fingerprint/NIK; `ListPendingVerifications*`, `ListVerificationsByStatusWithUsername`, `CountVerificationsByStatus` (`:730-794`); helper audit/outbox atomik (`:796-831`). |
| `VerificationDocumentService` | `backend/internal/governance/verification/application/verification_document_service.go:1-296` | `SubmitKYCDocuments` (`:118-213`): validasi prefix storage key harus `kyc/{userID}/identity_ktp/` dan `kyc/{userID}/identity_selfie/` (`:131-138`), fail closed jika `nikCipher` nil (`:140-142`), trim fullName dan validasi non-empty/≤100 rune (`:143-149`), `NormalizeNIK` 16 digit (`:150-153`), encrypt + fingerprint + last4 (`:154-159`), dalam `WithTx`: cek early duplicate binding via `NIKSubmitGuard` (`:161-173`), `driveUserLifecycleSubmitTx` (`:175-179`), `SetPendingNIKTx` (`:181-185`), create KTP document dan selfie document (`:187-209`). `ListDocuments` (`:216-232`). `driveUserLifecycleSubmitTx` (`:242-296`): get row `FOR UPDATE`; jika nil buat `NewUserVerification(userID)`, isi `FullName`, `Submit()`, `Create`; jika ada, cek `nameChanged` (trim comparison), `Submit()`, fail jika resetter bank account nil, update full_name, dan jika nama berubah panggil `ResetApprovedBankAccountsForUserTx` dalam tx yang sama (`:262-282`); emit outbox `seller.verification.submitted` (`:284-293`). |
| Interfaces | `verification_document_service.go:31-40, 82-93`; `verification_service.go:62-97` | `NIKSubmitGuard.IsNIKBoundToOtherUserTx`; `ApprovedBankAccountResetter.ResetApprovedBankAccountsForUserTx`; `CapabilityAuthorizer.HasCapability`; `NIKApprovalGuard` (`GetNIKStateTx`, `BindNIKTx`, `MarkNIKVerifiedTx`); `KYCEvidenceChecker.HasRequiredKYCEvidenceTx`; `Transactor.WithTx`. |

### 2.3 Repositories

**FAKTA (CONFIRMED):**

| Repository | Lokasi | Tanggung jawab aktual |
|---|---|---|
| `UserVerificationRepository` | `backend/internal/governance/verification/infrastructure/repository/user_verification_repository.go:1-598` | CRUD/locking pada `user_verifications`: `GetByUserID` (`:26-59`), `GetForUpdate` (`:63-97`), `Create` (`:101-119`), `Update` (`:123-149`), list pending/by-status/count (`:171-301`), admin detail join `users`/`user_verifications`/`user_profiles`/`seller_profiles` (`:303-368`), `GetNIKStateTx` (`:426-449`), `SetPendingNIKTx` update ciphertext/nonce/fingerprint/last4 dengan guard `status='pending_review' AND nik_verified_at IS NULL` (`:454-480`), `FindBindingByFingerprint` (`:499-517`), `IsNIKBoundToOtherUserTx` (`:521-538`), `BindNIKTx` insert `verified_nik_bindings ... ON CONFLICT (fingerprint) DO NOTHING` lalu cek existing user (`:547-573`), `MarkNIKVerifiedTx` update `nik_verified_at` dengan guard pending/null (`:577-598`). |
| `VerificationDocumentRepository` | `backend/internal/governance/verification/infrastructure/repository/verification_document_repository.go:1-140` | `GetByUserID` (`:35-66`), `Create` (`:69-89`; storage key empty→NULL), `HasRequiredKYCEvidenceTx` menghitung `COUNT(DISTINCT document_type) = 2` untuk `identity_ktp`/`identity_selfie` (`:112-132`). Tidak ada writer status per dokumen, update, atau delete di repository (`:13-26`). |
| `nikcrypto` | `backend/internal/governance/verification/infrastructure/nikcrypto/nikcrypto.go:1-179` | `Cipher` dengan AES-256-GCM (random 12-byte nonce, associated data `hishumi.kyc.nik.v1`) (`:31-45, 158-166`) dan HMAC-SHA256 fingerprint memakai key terpisah (`:151-156`). `New(encKeyB64, fpKeyB64)` menolak key kosong/malformed/bukan 32 byte/sama (`:67-125`); `NormalizeNIK` mewajibkan tepat 16 digit ASCII (`:127-141`); `Last4` (`:143-149`); `DecryptNIK` tersedia (`:168-179`). |

### 2.4 HTTP handlers dan DTO

**FAKTA (CONFIRMED):**

| Komponen | Lokasi | Tanggung jawab aktual |
|---|---|---|
| User `VerificationHandler` | `backend/internal/governance/verification/delivery/http/verification_handler.go:1-298` | `RequestUploadURL` (`:98-154`): validasi `document_type` ∈ {identity_ktp, identity_selfie}, content type ∈ {image/jpeg, image/png, image/webp}, membuat key `kyc/{userID}/{docType}/{timestamp}{ext}`, presigned PUT TTL 15 menit (`KYCUploadTTL :37-39, 136-148`), 503 jika presigner nil. `SubmitKYC` (`:175-206`): panggil `docService.SubmitKYCDocuments`, sukses HTTP 201 `{user_status: pending_review, message}`; mapping error 409 `INVALID_STATE`, 400 `INVALID_NIK`, 409 `NIK_ALREADY_VERIFIED`, 503 `KYC_NOT_CONFIGURED` (`:252-285`). `GetStatus` (`:218-245`): `verificationService.GetVerification` + `docService.ListDocuments` (document list failure non-fatal), response dari `buildVerificationStatusResponse`. |
| Admin `AdminVerificationHandler` | `backend/internal/governance/verification/delivery/http/admin_verification_handler.go:1-676` | `ListPending` (`:110-185`): filter optional `?status=` (7 status selain `not_submitted`), pagination 20 default/max 100, join username/store name. `GetDetail` (`:195-305`): lifecycle row + public username/store, documents dengan presigned GET 5 menit (`AdminDocViewTTL :37-39`), `national_id_last4`, daftar bank account aktif milik user dengan masked account number (`masking.MaskAccountNumber` `:240`), `ResolveConflictingBinding` → field `duplicate_identity_binding` (`:290-303`). `GetDocumentViewURL` (`:312-375`): cek ownership via `ListDocuments(userID)` + prefix `kyc/`, presigned GET 5 menit. `Approve` (`:381-405`), `Reject` (`:409-436`), `RequestResubmission` (`:440-467`), `Suspend` (`:471-498`), `Revoke` (`:502-529`), `Investigate` (`:533-560`), `Restore` (`:564-588`): decode admin ID + target user ID, bind body (reason rules), panggil service, mapping error (`handleTransitionError :612-676`: 403 missing capability/self-approval, 409 NIK/evidence/invalid state, 400 reason required, 404 no record, 503 approval not configured). |
| DTO/response builders | `backend/internal/governance/verification/delivery/http/verification_dtos.go:1-270` | User request `UploadURLRequest` (`document_type`, `content_type` `:21-26`), `SubmitKYCRequest` (`full_name` binding min2 max100, `national_id`, `ktp_storage_key`, `selfie_storage_key` `:47-52`); `SubmitKYCResponse`, `VerificationStatusResponse` (user_id/status/full_name/submitted/reviewed/reason/documents `:70-78`), `VerificationDocumentItem` tanpa storage_key/URL dan status diturunkan dari lifecycle (`:87-93, 116-125`); admin DTOs `AdminReviewDecisionRequest` reason min3 max500 (`:135-137`), `AdminApproveRequest` reason optional (`:141-143`), `AdminVerificationListItem`, `AdminVerificationDocumentItem` dengan `view_url`, `AdminBankAccountInfo`, `DuplicateIdentityBindingInfo`, `AdminVerificationDetailResponse`; builder admin detail menimpa status dokumen dengan status lifecycle (`:263-268`). |

### 2.5 Wiring server & worker/outbox yang berkaitan

**FAKTA (CONFIRMED):**
- `backend/internal/serverboot/dependencies.go`:
  - membuat `userVerificationRepo`, `verificationService` dengan `db.Pgx()`, `adminAuditLogger`, `outboxRepository`, `capabilityChecker` (`:2309-2316`);
  - menghubungkan `verificationService` ke `orderService.SetBuyerKYCGuard`, `auctionService.SetBidderKYCGuard`, `purchasePreflightService.SetBuyerKYCGuard` (`:2318-2331`);
  - menghubungkan `bankAccountService.SetReviewDependencies(verificationService, capabilityChecker, adminAuditLogger)` (`:2340-2341`);
  - membuat `withdrawService` dengan `verificationService` sebagai argumen (`:2375`);
  - membuat `verificationDocumentService` (`:2445-2452`), `SetApprovedBankAccountResetter(bankAccountService)` (`:2453`), membuat `kycNIKCipher` dari `cfg.KYC.NIKEncryptionKey`/`NIKFingerprintKey` (`:2454-2468`), `SetNIKProtection(kycNIKCipher, userVerificationRepo)` (`:2469`);
  - membuat `verificationHandler` dan `adminVerificationHandler` (`:2470-2479`), `adminVerificationHandler.SetBankAccountReader(db.Pgx(), bankAccountRepo)` (`:2480`), `verificationService.SetApprovalGuards(verificationDocumentRepo, userVerificationRepo)` (`:2482`);
  - membuat presigner KYC khusus jika AccessKey/SecretKey/S3_KYC_BUCKET_NAME tersedia; bucket KYC terpisah dan tidak fallback ke bucket media; jika unset presigner nil → route presign 503 (`:2484-2502`); `verificationHandler.SetPresigner(kycPresigner)` dan `adminVerificationHandler.SetPresigner(kycPresigner)` (`:2501-2502`);
  - `deps.VerificationHandler`/`AdminVerificationHandler` diekspos ke routes (`:3677-3679`).
- `backend/cmd/core_server/main.go:69` memanggil `cfg.KYC.Validate()` (fail-closed key validation) saat startup; `config.KYCConfig.Validate` di `backend/internal/config/config.go:148-175` mewajibkan dua key base64 32 byte high-entropy dan berbeda; env names `KYC_NIK_ENCRYPTION_KEY`, `KYC_NIK_FINGERPRINT_KEY` (`config.go:138-143, 408-410`).
- Event outbox yang diproduksi `VerificationService`/`VerificationDocumentService`: `seller.verification.submitted`, `.approved`, `.rejected`, `.needs_resubmission`, `.suspended`, `.revoked`, `.under_investigation`, `.restored` (`verification_service.go:162-175`; document submit at `:284-293`). Payload berisi `seller_id` (diisi `userID.String()`), status, dan field reviewer/reason sesuai event (`:316-320, 357-362, 400-405, 443-448, 486-491, 530-535, 571-575`; submit `:287-291`).
- Notification worker meng-handle 8 event `seller.verification.*` (`backend/internal/worker/notification_worker.go:590-620, 994-1005`) dan `notification_worker_finance.go:230-372`: lifecycle event mengirim notifikasi personal ke user (actor reviewer dari payload/fallback system); `seller.verification.submitted` mengirim notifikasi ke user dan fanout ke semua admin pemegang capability `seller.verification.review` (`:280-371`); notifikasi admin memakai audience `AdminWork` (`interaction/notification/entity/audience.go:54,68`; `admin_work_projection.go:105,131-132,329-333,413-418`).
- `interaction/notification/infrastructure/repository/work_status_projection.go:47-70` membaca `user_verifications.status` batch untuk admin work projection (`BatchVerificationStatus`).
- Test file di package verification: 22 file `*_test.go` (hitungan statis; tidak dijalankan), termasuk integrasi `global_kyc_*`, `identity_binding_resolution_integration_test.go`, `nik_uniqueness_batch6_integration_test.go`, `admin_verification_no_kyc_integration_test.go`, unit `nikcrypto_test.go`, `publickyc_test.go`, dll. **FAKTA (CONFIRMED existence/count)**; runtime pass/fail **UNVERIFIED**.

---

## 3. Database Ownership dan Relasi

> Sumber DDL: `backend/migrations/000001_canonical_schema.up.sql`. Database live tidak diperiksa; status aktual live **UNVERIFIED**.

### 3.1 Tabel utama

| Tabel | DDL | Kolom/constraint/index | FK/relasi | Label |
|---|---|---|---|---|
| `user_verifications` | `000001_canonical_schema.up.sql:2301-2328` | `id uuid PK default gen_random_uuid()`, `user_id uuid NOT NULL`, `status seller_verification_status_enum DEFAULT 'not_submitted'`, `full_name text NOT NULL`, `submitted_at`, `reviewed_at`, `reviewed_by`, `reason`, `created_at`, `updated_at`, `national_id_ciphertext bytea`, `national_id_nonce bytea`, `national_id_fingerprint text`, `national_id_last4 text`, `nik_verified_at`. CHECK: `user_verifications_full_name_check` (char_length 1–100, tidak leading/trailing whitespace) (`:2317`), `user_verifications_national_id_cipher_pair_check` (ciphertext & nonce both null atau both non-null) (`:2318`), `user_verifications_national_id_last4_check` (null atau 4 digit) (`:2319`). PK `:2712`; UNIQUE `user_id` `:2714`; indexes `idx_user_verifications_review_queue` partial status pending_review `:3021`, `idx_user_verifications_status` `:3022`. | FK `user_id` → `users(id) ON DELETE CASCADE` (`:3456`); FK `reviewed_by` → `users(id)` (`:3454`). | CONFIRMED |
| `verification_documents` | `000001_canonical_schema.up.sql:2372-2381` | `id uuid PK default gen_random_uuid()`, `user_id uuid NOT NULL`, `document_type document_type_enum NOT NULL`, `document_name text NOT NULL`, `submitted_at default now()`, `created_at`, `updated_at`, `storage_key text` (nullable). PK `:2732`; index `(user_id)` `:3030`. Tidak ada unique `(user_id, document_type)`, tidak ada status/URL kolom. | FK `user_id` → `users(id) ON DELETE CASCADE` (`:3466`). | CONFIRMED |
| `verified_nik_bindings` | `000001_canonical_schema.up.sql:2382-2389` | `fingerprint text NOT NULL`, `user_id uuid NOT NULL`, `verified_at default now()`; PK `fingerprint` (`:2734`); CHECK fingerprint regex 64 hex (`:2386`); index `(user_id)` (`:3031`). Komentar tabel menyatakan tidak ada FK ke users agar penghapusan akun tidak melepaskan NIK (`:2388-2389`). | Sengaja tidak ada FK `user_id`. | CONFIRMED |

### 3.2 Enum dan tipe terkait

**FAKTA (CONFIRMED):**
- `document_type_enum` (`000001:97-100`): hanya `identity_ktp`, `identity_selfie`.
- `seller_verification_status_enum` (`000001:280-291`): `not_submitted`, `pending_review`, `needs_resubmission`, `approved`, `rejected`, `suspended`, `revoked`, `under_investigation` — sesuai 8 state `entity.Status` (`user_verification.go:15-24`).

### 3.3 Tabel terkait yang dibaca/ditulis langsung oleh Verifikasi & KYC atau consumer langsung

| Tabel/objek | Akses | Fakta |
|---|---|---|
| `users` | Dibaca `user_verification_repository.go:319` untuk detail admin (LEFT JOIN lifecycle), dan `user_verifications.user_id` FK; dibaca `publickyc` via subquery/pemanggil; tidak ditulis oleh package verification. | **CONFIRMED** |
| `user_profiles` | Dibaca join untuk `username` (`user_verification_repository.go:180,235,321`); `user_profiles.is_verified` adalah kolom terpisah di `000001:2292`, tidak dibaca/ditulis package verification. | **CONFIRMED** |
| `seller_profiles` | Dibaca join `store_name` (`user_verification_repository.go:181,236,322`); domain commerce/seller menulis. | **CONFIRMED** |
| `bank_accounts` | Dibaca `AdminVerificationHandler.GetDetail` via `BankAccountsReader.ListActiveAccountsBySeller` (`admin_verification_handler.go:41-46,225-248`); `VerificationDocumentService` memanggil resetter bank account pada perubahan full_name (`verification_document_service.go:35-40,266-281`); bank account service approve membaca `user_verifications` via `VerificationChecker` (`bank_account_service.go:16-20,344`), dan repo pending queue JOIN `user_verifications` (`bank_account_repository.go:386`). | **CONFIRMED** |
| `platform_configs` | Tidak dibaca/ditulis package verification; `terms` domain lain. | **CONFIRMED** (tidak ada akses verification) |
| `outbox` | Ditulis via `outboxrepo.InsertEvent`/`InsertTx` dalam tx verification (`verification_service.go:813-831`; `verification_document_service.go:284-293`). | **CONFIRMED** |
| `admin_audit_logs` | Ditulis via `audit.AdminAuditLogger.LogTx` dalam tx admin transition (`verification_service.go:796-811`). | **CONFIRMED** |

### 3.4 Pemetaan pembaca/penulis data verification

**FAKTA (CONFIRMED):**
- **Writer `user_verifications`**: `UserVerificationRepository` melalui `VerificationDocumentService` (submit/create/update full_name/status pending + `SetPendingNIKTx`) dan `VerificationService` (approve/reject/resubmission/suspend/revoke/investigate/restore + `MarkNIKVerifiedTx`). Tidak ditemukan SQL tulis `user_verifications` di package non-verification pada pencarian statis source non-test.
- **Reader `user_verifications` di luar package verification**:
  - `finance/bankaccount/infrastructure/repository/bank_account_repository.go:386` JOIN untuk admin pending bank review (mengambil full_name + status).
  - `interaction/notification/infrastructure/repository/work_status_projection.go:55` batch status untuk admin work inbox.
  - `platform/admin/infrastructure/repository/admin_repository_impl.go:240,267` detail user admin (LEFT JOIN status).
  - `social/post/application/post_resource_projection_resolver.go:739,832,934,1040` dan `social/post/delivery/http/post_handler.go:73` subquery `SELECT 1 FROM user_verifications ... status = publickyc.ApprovedStatus`.
  - `publickyc.LoadVerified` yang dipakai `identity/user/application/user_profile_service.go:396`, `pkg/publiccard/publiccard.go:137,159`, `pkg/sellerdisplay/sellerdisplay.go:169`, `commerce/auction/delivery/http/{auction_identity_projection.go:49,75,auction_bids_viewercontext.go:212}`, `discovery/search/infrastructure/repository/search_repository_impl.go:391,658,844,1150`, `interaction/chat/application/chat_participant_card.go:93`, `social/feed/infrastructure/repository/feed_repository_impl.go:363`, `social/graph/delivery/http/follow_response.go:110`, `social/post/application/{mention_projection.go:134,tagged_user_projection.go:71}`, `social/post/delivery/http/comment_handler.go:928`.
- **Reader `verification_documents`** di luar package: tidak ditemukan SQL non-test di luar `governance/verification` berdasarkan pencarian statis (admin detail dan user status melalui `docService`).
- **Writer `verified_nik_bindings`**: hanya `UserVerificationRepository.BindNIKTx` (`:547-573`) melalui `VerificationService.ApproveVerification` (`:291`); reader `FindBindingByFingerprint`/`IsNIKBoundToOtherUserTx`/`IdentityBinding` dalam package verification (`:499-538`). Tidak ditemukan writer/reader langsung lain di source non-test.
- **Tidak ada dibaca/ditulis `user_profiles.is_verified` oleh package verification**: package verification tidak mereferensikan kolom/field `is_verified` (pencarian statis package verification; field itu ada di `user_profile.go:32`).

### 3.5 Data sensitif dan mekanisme penyimpanan

**FAKTA (CONFIRMED):**
- `national_id_ciphertext`/`national_id_nonce`: AES-256-GCM ciphertext + random 96-bit nonce; associated data tetap `hishumi.kyc.nik.v1`; plaintext NIK tidak disimpan; key enkripsi dan key fingerprint wajib base64 32-byte, berbeda, fail-closed (`nikcrypto.go:1-14,31-45,67-125,158-166`; `config.go:133-175`; `core_server/main.go:69`).
- `national_id_fingerprint`: HMAC-SHA256 hex (64 karakter) dengan key fingerprint terpisah (`nikcrypto.go:151-156`; CHECK DB `:2386`).
- `national_id_last4`: 4 digit terakhir NIK; CHECK DB (`:2319`); dikembalikan ke admin detail (`admin_verification_handler.go:290`; DTO `:213`).
- `full_name`: text NOT NULL + CHECK 1–100 char trim (`user_verifications:2305,2317`; comment `:2323`); ditampilkan ke user via `GET /verification/status` (`verification_dtos.go:70-78, 109-115`) dan admin detail (`admin_verification_handler.go:282-290`). Tidak tampil di public projection (`publickyc.go:9-11`; `identity/user/user_profile_service.go:392-457`).
- `verification_documents.storage_key`: raw S3 key `kyc/{userID}/{docType}/{timestamp}{ext}` (`verification_handler.go:132-136`); tidak dikembalikan ke user non-admin (`verification_dtos.go:80-87`), admin mendapat presigned GET 5 menit (`admin_verification_handler.go:37-39,253-273,312-375`); key ada di private bucket `S3_KYC_BUCKET_NAME` yang terpisah dari media/CDN, tanpa fallback (`dependencies.go:2484-2502`; `config.go:118-130`).
- Handoff upload: presigned PUT 15 menit (`verification_handler.go:37-39`), content type hanya image/jpeg, png, webp (`:41-46,124-130`); storage key prefix harus dimiliki user (`verification_document_service.go:131-138`); mobile tidak memegang kredensial AWS (`s3_service.dart:30-70,90-141`).
- `verified_nik_bindings`: fingerprint + user_id tetap permanen; tanpa FK users; repository comment menyatakan data binding personal harus diperlakukan hati-hati dan tidak diekspos sembarangan (`user_verification_repository.go:482-498`).
- Kesalahan/error tidak memuat NIK/fingerprint (`ErrInvalidNIK`, `ErrNIKAlreadyVerified` `verification_service.go:107-114`, `verification_document_service.go:60-65`).

---

## 4. Verification Lifecycle Berdasarkan Source

### 4.1 Pengisian/pengajuan data (user)

**FAKTA (CONFIRMED):**
1. Route user berada di `verificationRoutes := v1.Group("/verification")` dengan middleware `RequireActiveAccount` (bukan seller gate) (`routes_core.go:669-683`): `POST /api/v1/verification/documents/upload-url`, `POST /api/v1/verification/submit`, `GET /api/v1/verification/status`.
2. `RequestUploadURL`: user meminta presigned PUT dengan `document_type` (`identity_ktp`/`identity_selfie`) dan `content_type` (`image/jpeg|png|webp`); backend menyusun key `kyc/{userID}/{docType}/{timestamp}{ext}` dan menandatangani URL 15 menit (`verification_handler.go:98-154`). Presigner nil → 503 `PRESIGNER_NOT_CONFIGURED` (`:105-109`).
3. Client melakukan PUT langsung ke S3; mobile menggunakan `S3Service.uploadKYCDocument` (`s3_service.dart:90-141`); tidak ada URL/permanent public link yang disimpan.
4. `SubmitKYC`: body wajib `full_name`, `national_id`, `ktp_storage_key`, `selfie_storage_key` (`verification_dtos.go:47-52`). `VerificationDocumentService.SubmitKYCDocuments`:
   - validasi prefix key KTP/selfie per user (`verification_document_service.go:126-138`);
   - cipher NIK harus terkonfigurasi (`:140-142`);
   - trim/validasi full_name non-empty dan ≤100 rune (`:143-149`);
   - `NormalizeNIK` 16 digit; `EncryptNIK` + `Fingerprint` + `Last4` (`:150-159`);
   - early duplicate check fingerprint di `verified_nik_bindings` untuk user lain (`:161-173`);
   - lifecycle `driveUserLifecycleSubmitTx`: lock `user_verifications` (`GetForUpdate`); jika belum ada row, `NewUserVerification` → `Submit` → `Create`; jika ada, cek perubahan nama, `Submit`, update full_name, dan jika nama berubah reset bank account approved dalam tx yang sama (`:242-282`);
   - `SetPendingNIKTx` menyimpan ciphertext/nonce/fingerprint/last4 pada row status `pending_review` dan `nik_verified_at IS NULL` (`:181-185`; repo `:454-480`);
   - `Create` dokumen KTP dan selfie (`:187-209`; repo `:69-89`);
   - outbox `seller.verification.submitted` (`:284-293`).
5. Transisi source state yang diizinkan untuk submit mengikuti map: `not_submitted`, `rejected`, `needs_resubmission` dapat ke `pending_review`; `pending_review`/`approved`/`suspended`/`revoked`/`under_investigation` ditolak (`user_verification.go:26-35`; komentar/handler mapping 409 `INVALID_STATE` `verification_handler.go:247-258`).
6. `SubmitKYC` mengembalikan HTTP 201 dengan `user_status: pending_review` (`verification_handler.go:199-205`).

### 4.2 State transition admin (review/approval/downgrade)

**FAKTA (CONFIRMED):**
- Semua endpoint admin verification berada di `/api/v1/admin` dengan middleware admin group `RequireActiveAccount` + `RequireAdminMiddleware` (`routes_core.go:781-784`) dan per-route `RequireCapability("seller.verification.review")` (`routes_core.go:831-878`).
- `VerificationService.requireReviewAuthority` memeriksa capability `seller.verification.review` via `CapabilityAuthorizer.HasCapability` (di production `capabilityChecker`, `dependencies.go:2310-2316`; interface `verification_service.go:62-66,201-228`).
- Approve (`ApproveVerification`): hanya dari `pending_review`; larangan `adminID == userID`; evidence KTP+selfie wajib ada via `HasRequiredKYCEvidenceTx`; fingerprint NIK harus ada; `BindNIKTx` insert permanen ke `verified_nik_bindings` (gagal jika milik akun lain); `MarkNIKVerifiedTx` stamp `nik_verified_at`; `v.Approve` → status `approved` + `reviewed_at`/`reviewed_by`/alasan null; audit `user_verification_approved`; outbox `seller.verification.approved` — semuanya dalam satu `WithTx` (`verification_service.go:230-322`; evidence repo `verification_document_repository.go:112-132`).
- Reject (`RejectVerification`): reason wajib; hanya `pending_review` → `rejected`; audit `user_verification_rejected`; outbox `seller.verification.rejected` (`:324-364`; entity `:139-153`).
- Request Resubmission (`RequestResubmission`): reason wajib; `pending_review` → `needs_resubmission`; audit `user_verification_resubmission_required`; outbox `seller.verification.needs_resubmission` (`:366-407`; entity `:155-169`).
- Suspend (`SuspendVerification`): reason wajib; transition mengikuti map `approved→suspended` atau `under_investigation→suspended`; audit `user_verification_suspended`; outbox `seller.verification.suspended` (`:409-450`; entity `:171-185`).
- Revoke (`RevokeVerification`): reason wajib; transition dari `approved`/`under_investigation` → `revoked`; audit `user_verification_revoked`; outbox `seller.verification.revoked` (`:452-493`; entity `:187-201`).
- Investigate (`InvestigateVerification`): reason wajib; hanya `approved` → `under_investigation`; audit `user_verification_under_investigation`; outbox `seller.verification.under_investigation` (`:495-537`; entity `:203-217`).
- Restore (`RestoreVerification`): reason optional di handler; transisi `suspended`/`under_investigation` → `approved`; audit `user_verification_restored`; outbox `seller.verification.restored` (`:539-577`; entity `:219-230`; handler `admin_verification_handler.go:564-588`).
- Semua method service memanggil `GetForUpdate` (row lock) dan `repo.Update` dalam `WithTx`; audit/outbox failure menggagalkan transaksi (`verification_service.go:252-322` dst., helper `:796-831`).

### 4.3 Pembacaan status dan penggunaan hasil verifikasi

**FAKTA (CONFIRMED):**
- `GET /verification/status`: `VerificationHandler.GetStatus` → `VerificationService.GetVerification` (row atau nil) + `VerificationDocumentService.ListDocuments`; response status `not_submitted` bila row tidak ada; dokumen membawa status turunan dari status lifecycle (bukan status sendiri); dokumen tidak membawa storage_key/URL (`verification_handler.go:208-245`; `verification_dtos.go:66-127`).
- `VerificationService.IsUserVerifiedTx(ctx, tx, userID)` mengembalikan `v.HasPayoutAuthority()` = `status == approved` (`verification_service.go:589-604`; entity `:232-241`); `IsUserVerified` versi non-tx (`:606-628`).
- `publickyc.LoadVerified` adalah satu-satunya public projection boolean `is_kyc_verified` untuk user IDs (hanya status approved yang true; missing row = false) (`publickyc.go:37-110`).
- Mutation gates `/submit` dan admin action membutuhkan `RequireActiveAccount`/capability; submit tidak membutuhkan seller profile/subscription (komentar routes `:669-673`; middleware group `:678-679`).

### 4.4 Penggunaan status/fakta KYC oleh domain lain (direct dependency)

**FAKTA (CONFIRMED):**
- **Finance — bank account approval:** `BankAccountService.ApproveBankAccount` memanggil `VerificationChecker.IsUserVerifiedTx` dan menolak jika bukan approved KYC (`bank_account_service.go:16-20,338-350`); `AdminBankAccountHandler` memetakan `ErrBankKYCNotApproved` menjadi 409 (`admin_bank_account_handler.go:167-172`); admin bank queue JOIN `user_verifications` untuk `full_name/status` (`bank_account_repository.go:377-405`).
- **Finance — withdrawal:** `WithdrawService` memakai `WithdrawVerificationChecker.IsUserVerifiedTx` pada request withdrawal (`withdraw_service.go:27-32,89,128,370`) dan re-check pada approval (`:540`); menolak dengan `ErrSellerNotVerified`/`ErrWithdrawalBankAccountNotApproved` (komentar `:535-599`).
- **Order/Buy & Auction/Bid:**

  - `order_kyc_gate.go:1-190`: `KYCRequiredLifetimePurchaseThreshold = 1_000_000` (`:17`); `PurchaseKYCRequired` true bila prior completed + candidate buyer funded base ≥ threshold (`:50-58`); `EvaluatePurchaseKYC` memanggil `BuyerKYCGuard.IsUserVerifiedTx` bila required/readGuardAlways (`:93-128`); `enforcePurchaseKYC` inside order completion tx (`:140-190`); `ErrKYCRequired` (entity `kyc_required.go`).
  - `auction_service.go:173-249`: `BidderKYCGuard` alias `orderApp.BuyerKYCGuard`; `bidPurchaseKYCDecision` memakai `orderApp.EvaluatePurchaseKYC` (`:195-210`); `EvaluateBidderKYC`/`enforceBidderKYC` (`:213-250`); dipanggil di jalur bid (`:1257,1301-1308`). Wiring `orderService.SetBuyerKYCGuard(verificationService)`, `auctionService.SetBidderKYCGuard(verificationService)`, `purchasePreflightService.SetBuyerKYCGuard(verificationService)` (`dependencies.go:2324-2331`).
  - `platform/response/error_mapper.go:204-210` memetakan `verificationEntity.ErrKYCRequired` ke HTTP code `KYC_REQUIRED`.
- **Public projections (boolean is_kyc_verified only):** `identity/user` public profile (`user_profile_service.go:392-457`), `pkg/publiccard` (`:137,159`), `pkg/sellerdisplay` (`:169`), commerce auction identity/bid projections (`auction_identity_projection.go`, `auction_bids_viewercontext.go`), discovery search (`search_repository_impl.go`), chat participant card (`chat_participant_card.go`), social feed/follows/post/mentions/tagged/comments (`feed_repository_impl.go`, `follow_response.go`, `mention_projection.go`, `tagged_user_projection.go`, `post_resource_projection_resolver.go`, `post_handler.go`, `comment_handler.go`).
- **Notification/inbox:** `notification_worker.go`/`notification_worker_finance.go` consume 8 `seller.verification.*` outbox events; admin work projection reads `user_verifications.status` batch and category `verification` maps only `seller.verification.submitted` (`audience.go:54,68`; `admin_work_projection.go:105,131-132,329-333,413-418`).
- **Platform admin user detail:** `admin_repository_impl.go:240,267` LEFT JOIN `user_verifications` to expose `verification_status` on user details.
- **KYC name change → bank account reset:** `VerificationDocumentService.driveUserLifecycleSubmitTx` detects `strings.TrimSpace(v.FullName) != fullName` and calls `ApprovedBankAccountResetter.ResetApprovedBankAccountsForUserTx` inside same tx (`verification_document_service.go:262-282`); `ApprovedBankAccountResetter` diimplementasikan `BankAccountService.ResetApprovedBankAccountsForUserTx` (`bank_account_service.go:214-237`) yang meng-update bank_accounts approved → pending_review (`bank_account_repository.go:360-376`).

---

## 5. API Surface

### 5.1 User-facing endpoints

Semua endpoint di bawah ini berada di authenticated `v1` group (`HiShumiAuthMiddleware` + `UserLookupMiddleware` + `ActorContextInject`, `routes_core.go:240-250`) lalu subgroup `/verification` dengan `RequireActiveAccount` (`routes_core.go:678-679`).

| Method & Path | Handler | Request | Response / error contract | Lokasi |
|---|---|---|---|---|
| `POST /api/v1/verification/documents/upload-url` | `VerificationHandler.RequestUploadURL` | `document_type` required (`identity_ktp`/`identity_selfie`), `content_type` required (`image/jpeg`/`image/png`/`image/webp`) | 200 `{storage_key, upload_url, expires_at}`; 400 `INVALID_DOCUMENT_TYPE`/`INVALID_CONTENT_TYPE`; 503 `PRESIGNER_NOT_CONFIGURED`; 401 dari middleware; 403 account/email gate | `routes_core.go:681`; `verification_handler.go:98-154`; DTO `:21-38` |
| `POST /api/v1/verification/submit` | `VerificationHandler.SubmitKYC` | `full_name` required min2 max100 binding; `national_id` required; `ktp_storage_key` required; `selfie_storage_key` required | 201 `{user_status: pending_review, message}`; 400 invalid body/NIK; 409 `INVALID_STATE`/`NIK_ALREADY_VERIFIED`; 503 `KYC_NOT_CONFIGURED`; 403 account/email gate | `routes_core.go:682`; `verification_handler.go:175-285`; DTO `:47-64` |
| `GET /api/v1/verification/status` | `VerificationHandler.GetStatus` | none | 200 `{user_id, status, full_name?, submitted_at?, reviewed_at?, reason?, documents:[{id,document_type,document_name,status,submitted_at}]}`; default status `not_submitted`; 500 envelope error; no storage_key/URL | `routes_core.go:683`; `verification_handler.go:208-245`; DTO `:66-127` |

### 5.2 Admin endpoints

Admin group `/api/v1/admin` middleware: `RequireActiveAccount` + `RequireAdminMiddleware` (`routes_core.go:781-784`); semua route verification di bawah ini juga `RequireCapability("seller.verification.review")` (`routes_core.go:831-878`).

| Method & Path | Handler | Request | Response / catatan | Lokasi |
|---|---|---|---|---|
| `GET /api/v1/admin/user-verifications/pending` | `AdminVerificationHandler.ListPending` | query optional `status` (7 status selain `not_submitted`), `page` (default 1), `page_size` (default 20, max 100) | 200 `{items:[{id,user_id,username?,store_name?,status,submitted_at?,created_at,updated_at}], count, page, page_size, total_pages}`; 400 invalid status | `routes_core.go:835-837`; handler `:110-185`; DTO `:145-158` |
| `GET /api/v1/admin/user-verifications/:user_id` | `AdminVerificationHandler.GetDetail` | path user_id UUID | 200 detail lifecycle + `full_name`, `docs` with 5-min `view_url`, `national_id_last4`, `bank_accounts` (masked account number, status, holder name, default), `duplicate_identity_binding` (bila fingerprint bound ke akun lain); 404/500 | `routes_core.go:838-840`; handler `:195-305`; DTO `:199-221` |
| `POST /api/v1/admin/user-verifications/:user_id/approve` | `AdminVerificationHandler.Approve` → `ApproveVerification` | body optional `{reason?}` | 200 status approved; 403 self-approval/missing capability; 409 NIK/evidence/invalid state; 503 approval not configured | `routes_core.go:841-843`; handler `:381-405`; service `:237-322` |
| `POST /api/v1/admin/user-verifications/:user_id/reject` | `AdminVerificationHandler.Reject` → `RejectVerification` | body `{reason}` required min3 max500 | 200 status rejected + reason; 400 reason required; 403/404/409/500 | `routes_core.go:844-846`; handler `:409-436`; service `:325-364` |
| `POST /api/v1/admin/user-verifications/:user_id/request-resubmission` | `AdminVerificationHandler.RequestResubmission` → `RequestResubmission` | body `{reason}` required | 200 status needs_resubmission; 400 reason required; errors | `routes_core.go:847-849`; handler `:440-467`; service `:368-407` |
| `POST /api/v1/admin/user-verifications/:user_id/suspend` | `AdminVerificationHandler.Suspend` → `SuspendVerification` | body `{reason}` required | 200 status suspended; 400/404/409 | `routes_core.go:850-852`; handler `:471-498`; service `:411-450` |
| `POST /api/v1/admin/user-verifications/:user_id/revoke` | `AdminVerificationHandler.Revoke` → `RevokeVerification` | body `{reason}` required | 200 status revoked; 400/404/409 | `routes_core.go:853-855`; handler `:502-529`; service `:454-493` |
| `POST /api/v1/admin/user-verifications/:user_id/investigate` | `AdminVerificationHandler.Investigate` → `InvestigateVerification` | body `{reason}` required | 200 status under_investigation; 400/404/409 | `routes_core.go:856-858`; handler `:533-560`; service `:498-537` |
| `POST /api/v1/admin/user-verifications/:user_id/restore` | `AdminVerificationHandler.Restore` → `RestoreVerification` | body optional `{reason?}` | 200 status approved; 404/409 | `routes_core.go:859-861`; handler `:564-588`; service `:541-577` |
| `GET /api/v1/admin/user-verifications/:user_id/documents/:document_id/view-url` | `AdminVerificationHandler.GetDocumentViewURL` | path user_id, document_id UUID | 200 `{view_url, expires_at}` 5 min presigned GET; 404 doc tidak ditemukan/bukan milik user; 403 key di luar `kyc/`; 503 presigner nil | `routes_core.go:876-878`; handler `:312-375`; DTO `:223-228` |

### 5.3 Endpoint review bank account yang berbagi capability/routing path

**FAKTA (CONFIRMED) — handler berada di finance domain, bukan package verification:**
- `GET /api/v1/admin/bank-accounts/pending` → `deps.AdminBankAccountHandler.ListPending` (`routes_core.go:865-867`; handler `backend/internal/finance/bankaccount/delivery/http/admin_bank_account_handler.go:66-125`), capability `seller.verification.review`; response item berisi `username/full_name/kyc_status` dari JOIN `user_verifications` (`bank_account_repository.go:377-405`) dan account number di-mask (`admin_bank_account_handler.go:89-103`).
- `POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/approve` dan `.../reject` → `deps.AdminBankAccountHandler.Approve/Reject` (`routes_core.go:868-873`), capability `seller.verification.review`, tetapi state bank account dimiliki `bank_accounts`; approve membutuhkan KYC approved (`bank_account_service.go:338-350`), self-review dilarang (`:335-337`), dan jika KYC legal name berubah saat resubmission, approved bank account direset ke pending_review (`verification_document_service.go:262-282`).

---

## 6. Mobile dan Admin Integration

### 6.1 Mobile (Flutter)

**FAKTA (CONFIRMED):**

| Area | Perilaku aktual | Lokasi |
|---|---|---|
| Route/navigasi | Global user KYC surface di settings `RoutePaths.userVerification = '/settings/verification'`, `RouteNames.userVerification`, dibangun `UserVerificationScreen` di `profile_module.dart:83-89`; route global settings bukan seller workspace (`route_paths.dart:39-41`). | `apps/mobile/lib/core/src/router/route_paths.dart:39-41,234-235`; `apps/mobile/lib/core/src/router/modules/profile_module.dart:14-15,83-89` |
| Screen/form | `UserVerificationScreen` menampilkan banner status untuk 8 state; form upload KTP/selfie + full name + NIK hanya tampil untuk status `not_submitted`, `rejected`, `needs_resubmission` (`:152-166`); validasi NIK memakai `CanonicalNikValidator` 16 digit (`:16,94-101,603-613`); capture via `KtpCameraScreen`/`SelfieCameraScreen` (`:23-24,810-834`); sub-reentry guard dan snapshot fullName/NIK sebelum upload (`:858-861`). | `apps/mobile/lib/domains/user/identity/verification/presentation/screens/user_verification_screen.dart:1-980` |
| Upload/submission | Submit memanggil `S3Service.uploadKYCDocument` dua kali (KTP → `identity_ktp`, selfie → `identity_selfie`), lalu `userVerificationNotifierProvider.notifier.submitKYC(...)` (`:838-920`); `S3Service` memanggil `POST /verification/documents/upload-url` lalu PUT langsung ke presigned URL tanpa auth Bearer/AWS credential (`lib/core/services/s3_service.dart:30-70,90-141`); repository memanggil `/verification/status`, `/verification/documents/upload-url`, `/verification/submit` (`verification_datasource.dart:150-253`; `user_verification_repository.dart:1-167`). | file cited |
| Status/state | `UserVerificationNotifier` session-scoped (`sessionBindingProvider` reset saat identity berubah), single-flight GET, generation check, preserve resolved status on failed refresh; `loadStatus` memanggil `GET /verification/status`; `isVerified` derived `fetchState == success && status == approved`; submit refresh status force. | `verification_provider.dart:1-340` |
| Status contract | `UserVerificationStatus` enum 8 states matches backend; `VerificationStatusDto` parses `status`, `submitted_at`, `reviewed_at`, `reason`, `documents` (doc status derived from lifecycle); unknown status throws contract error; `VerificationDocumentType` hanya KTP/selfie. | `verification_datasource.dart:1-70`; `user_verification_status.dart:1-115` |
| Error handling | Error codes dari backend (`EMAIL_VERIFICATION_REQUIRED`, `ACCOUNT_SUSPENDED`, `ACCOUNT_BANNED`) ditangani di screen (`:943-995`); `kycRequired` error code dan `KycRequiredPresenter` untuk gate Buy/Bid (`core/api/api_error_codes.dart:19-33`; `core/api/kyc_required_presenter.dart:1-90`). | files cited |
| Public KYC consumption | Public boolean `is_kyc_verified` diparse `public_kyc_wire.dart` (`publicKycVerifiedFromUserCard`/`fromProfileEnvelope`, fail-closed false) dan dipakai profile/feed/posts/comments/chat/seller/auction/search cards; `AuthUser.isKycVerified` memakai field publik, sedangkan owner badge memakai notifier `/verification/status` (`auth_user.dart:84-92`). | `apps/mobile/lib/shared/utils/public_kyc_wire.dart:1-35`; `auth_user.dart:84-92`; consumer DTO references (chat/auction/search dll) |
| Profile/KYC link | `AuthUser.isKycVerified` komentar merujuk `GET /verification/status` untuk owner; `UserVerificationScreen` route tersedia untuk semua user aktif/email-verified (backend `RequireActiveAccount`), bukan seller-only. | `auth_user.dart:84-92`; `routes_core.go:669-683` |

### 6.2 Admin (React/Vite)

**FAKTA (CONFIRMED):**

| Area | Perilaku aktual | Lokasi |
|---|---|---|
| Route/akses | Admin page `UserVerificationsPage` dipasang pada route `/users/verifications` dan dibungkus `<RequireCapability cap="seller.verification.review">` (`src/App.tsx:22,197-204`). Capability didapat dari `/api/v1/admin/me` dan disimpan `useAuthStore`/`useAuth` (`src/hooks/useAuth.ts:68-100`; `src/store/authStore.ts`). | `apps/admin/src/App.tsx:22,197-204`; `hooks/useAuth.ts` |
| API module | `listPendingVerifications`, `getVerificationDetail`, `approveVerification`, `rejectVerification`, `requestVerificationResubmission`, `suspendVerification`, `revokeVerification`, `investigateVerification`, `restoreVerification`, `listPendingBankAccounts`, `approveBankAccount`, `rejectBankAccount` — endpoint persis sesuai §5. | `apps/admin/src/lib/api/sellers.ts:1-190` |
| List/hook | `useUserVerifications(status)` fetch `/admin/user-verifications/pending?status=...&page=...&page_size=20`, auto-refresh 30 detik; `useVerificationDetail`; `usePendingBankAccounts`; `useVerificationActions`. | `apps/admin/src/hooks/useUserVerifications.ts:1-270` |
| Page UI | `UserVerificationsPage`: filter status (default `pending_review`, opsi approved/suspended/needs_resubmission/rejected/revoked), tabel queue, modal detail menampilkan `full_name`, dokumen + badge status + link view_url, penanda “latest KTP”, daftar bank accounts + tombol Approve/Reject hanya aktif bila `detail.status === 'approved'`; tombol action sesuai status: pending_review (Approve/Request Resubmission/Reject), approved (Investigate/Suspend/Revoke), under_investigation (Restore/Suspend/Revoke), suspended (Restore); reason required min 3 chars untuk reject/resubmission/suspend/revoke/investigate; `useDeepLinkParam('user_id')` untuk deep link. | `apps/admin/src/pages/UserVerificationsPage.tsx:1-650+` |
| Types/UI contract gap | Backend `AdminVerificationDetailResponse` mengembalikan `national_id_last4` dan `duplicate_identity_binding` (`verification_dtos.go:204-221`; handler `:290-303`), tetapi tipe admin `UserVerificationDetail` hanya memuat field sampai `bank_accounts` (`apps/admin/src/types/user-verification.ts:67-80`) dan pencarian UI tidak menemukan rendering `duplicate_identity_binding`/`national_id_last4`; file admin `types` juga tidak memuat `DocumentViewURL`/dokumen terpisah? Dokumen view-url ada di tipe. | `apps/admin/src/types/user-verification.ts:1-140`; `UserVerificationsPage.tsx` (search duplicate/nik tidak ditemukan) |
| Admin profile/user detail | `AdminHandler.GetUserDetails`/admin repository menampilkan `verification_status` (`admin_repository_impl.go:240,267`; `admin_handler.go:165,899`) di samping user management (bukan halaman verifikasi khusus). | `backend/internal/platform/admin/...` |
| Bank review UX | Pending bank account queue tampil di halaman yang sama (`Pending Bank Account Reviews`), dengan KYC full_name/status + masked account number; tombol review membuka modal detail KYC user (`UserVerificationsPage.tsx:527-597`; `useUserVerifications.ts:96-140`). | files cited |

### 6.3 Website

**FAKTA (CONFIRMED):**
- Tidak ada endpoint/API call verification/KYC dan tidak ada field `is_kyc_verified` yang dipakai di source website (`apps/web/src` search untuk `/verification`, `user_verifications`, `is_kyc_verified` tidak menemukan hasil).
- Website hanya memuat copy legal/privacy yang menyebut KYC: `privacy/page.tsx:70` (“Verifikasi identitas bila diperlukan (foto KTP dan swafoto; NIK disimpan…”) dan `:116` (“NIK disimpan terenkripsi; dokumen verifikasi disimpan di penyimpanan privat…”); test legal-parity memeriksa substring “NIK disimpan terenkripsi” (`apps/web/test/legal-parity.test.mjs:72`).
- Tidak ada integrasi langsung website → API verification; status **PARTIALLY CONFIRMED** hanya untuk copy legal, bukan koneksi API.

---

## 7. Dependency ke Domain Lain

### 7.1 Direct code dependencies (interface/import)

**FAKTA (CONFIRMED):**

| Arah | Dependency | Bentuk | Lokasi |
|---|---|---|---|
| Verification → Audit | `audit.AdminAuditLogger` | Interface-injected, dipanggil `LogTx` di dalam tx admin transition | `verification_service.go:11,43,796-810`; wiring `dependencies.go:2310-2316` |
| Verification → Platform Outbox | `outboxrepo.OutboxRepository` (`InsertEvent`/`InsertTx`) | Concrete/struct-injected; event ditulis dalam tx | `verification_service.go:15,44,813-831`; `verification_document_service.go:15,46,284-293` |
| Verification → Platform Capability | `capability.Capability` + `CapabilityAuthorizer` | Interface-injected; production memakai `capabilityChecker`; capability string `seller.verification.review` | `verification_service.go:14,62-66,201-228`; `platform/capability/capability.go:178-182`; wiring `dependencies.go:2310-2316` |
| Verification → Finance Bank Account | `ApprovedBankAccountResetter` (reset approved accounts saat nama KYC berubah); `BankAccountsReader` (admin detail list active accounts) | Interface-injected; concrete `bankAccountService`/`bankAccountRepo` | `verification_document_service.go:35-40,89-93,266-281`; `admin_verification_handler.go:41-46,68-73,225-248`; wiring `dependencies.go:2340-2341,2453,2480` |
| Verification → Media/S3 | `S3Presigner` interface (`PresignPUT`/`PresignGET`) | Interface-injected; concrete `s3PresignerAdapter` dengan bucket KYC | `verification_handler.go:30-35,61-65,138`; `admin_verification_handler.go:62-66,256-258,363`; wiring `dependencies.go:2484-2502` |
| Verification → Config / DB / Response / Middleware | `config` KYC keys via serverboot; `db.Tx`/`Transactor`; `middleware` user ID/RBAC; `platform/response`; `masking` admin bank/account; `logger` | Direct imports/struct injection | `verification_service.go:16`, `verification_document_service.go:16`, `verification_handler.go:24-25`, `admin_verification_handler.go:31-34`, `dependencies.go:2454-2468` |
| Bank Account / Withdraw / Order / Auction → Verification | `IsUserVerifiedTx(ctx, tx, userID) (bool,error)` | Interface-shaped dependency (`VerificationChecker`, `WithdrawVerificationChecker`, `BuyerKYCGuard`/`BidderKYCGuard`), production wired to `*VerificationService` | `bank_account_service.go:16-20,344`; `withdraw_service.go:27-32,370,540`; `order_kyc_gate.go:42-47,125`; `auction_service.go:173-184,207`; `dependencies.go:2324-2331,2340-2341,2375` |
| Public projections → Verification | `publickyc.LoadVerified` / `publickyc.ApprovedStatus` | Direct Go import + direct SQL query `user_verifications`; read-only | `publickyc.go`; consumer list in §4.4 |
| Notification → Verification | Outbox events `seller.verification.*`; `user_verifications` batch query | Event/outbox + direct DB read | `notification_worker.go:590-620,994-1005`; `notification_worker_finance.go:230-372`; `work_status_projection.go:47-70`; `admin_work_projection.go:329-333` |
| Admin user detail → Verification | Direct SQL LEFT JOIN `user_verifications` | Direct DB read | `platform/admin/infrastructure/repository/admin_repository_impl.go:240,267` |

### 7.2 Dependency melalui event/outbox

**FAKTA (CONFIRMED):**
- Producer event ada di `VerificationService`/`VerificationDocumentService` (`seller.verification.*`); consumer di `NotificationEventHandler.Handle` switch (`notification_worker.go:597-620`) dan handler di `notification_worker_finance.go:236-372`.
- `seller.verification.submitted` memiliki admin fanout ke user dengan capability `seller.verification.review` (`notification_worker_finance.go:307-371`), sementara event lifecycle lain mengirim notifikasi personal ke user.
- Notification audience registry memetakan `AdminWorkCategoryVerification` hanya ke `seller.verification.submitted` (`interaction/notification/entity/audience.go:54,68`); admin work projection memvalidasi status lifecycle canonical (`admin_work_projection.go:207-230,413-418`).
- `VerificationService.emitEventTx` tidak melakukan emit bila `outboxRepo == nil` (no-op; komentar `:817-825`); production wiring memberikan `outboxRepository` (`dependencies.go:2310-2316`). Ini **PARTIALLY CONFIRMED** untuk production saja; test/corpus dapat nil.

### 7.3 Dependency melalui database (read-only from other domain)

**FAKTA (CONFIRMED):**
- Domain finance membaca `user_verifications` untuk pending bank review (`bank_account_repository.go:386`) dan `bank_accounts` membaca status KYC via service `IsUserVerifiedTx`.
- Domain identity/user membaca `user_verifications` via `publickyc.LoadVerified` untuk public profile `is_kyc_verified` (`user_profile_service.go:392-457`).
- Domain social/feed/search/chat/publiccard/sellerdisplay membaca `user_verifications` hanya untuk `is_kyc_verified` boolean melalui `publickyc` atau subquery dengan parameter `publickyc.ApprovedStatus`.
- Domain notification membaca `user_verifications` status untuk admin work projection (`work_status_projection.go:55`); platform admin membaca status untuk user detail JOIN (`admin_repository_impl.go:240,267`).
- Tidak ditemukan domain lain yang menulis `user_verifications`, `verification_documents`, atau `verified_nik_bindings` di source non-test (pencarian statis).

---

## 8. Boundary yang Terlihat Saat Ini

**FAKTA (CONFIRMED):**

1. **Authority lifecycle tunggal di `user_verifications.status`.** Entity, service, DTO, public projection, dan seluruh dokumen menyatakan `user_verifications.status` adalah single review authority; dokumen tidak memiliki status tersimpan; `VerificationDocumentRepository` tidak punya status writer (`verification_document.go:36-49`; `verification_document_repository.go:13-26`; `verification_dtos.go:121-123,263-268`).
2. **Global user-scoped KYC, bukan seller-scoped secara route.** Route user berada di `/api/v1/verification` dengan `RequireActiveAccount` tanpa seller gate (`routes_core.go:669-683`); handler header menyatakan KYC user identity, tidak butuh seller profile/subscription (`verification_handler.go:1-10,77`). Meski demikian nama enum DB `seller_verification_status_enum`, capability `seller.verification.review`, event `seller.verification.*`, dan payload `seller_id` masih dipakai (`000001:280`; `capability.go:178-182`; `verification_service.go:162-175`; mobile `user_verification_status.dart`).
3. **Lifecycle state machine 8-state dengan downgrade non-terminal.** `approved` dapat diturunkan ke `suspended`/`under_investigation`/`revoked`; `suspended` dapat `restore` ke `approved`; `under_investigation` dapat `approved`/`suspended`/`revoked`/`needs_resubmission`; `revoked` terminal (`user_verification.go:26-35`). `HasPayoutAuthority` hanya true untuk `approved` (`:232-241`). Handler/viewer action UI mengikuti status untuk tombol (`UserVerificationsPage.tsx:313-360`).
4. **Submission evidence KTP + selfie minimal dan atomik.** Submit membuat kedua dokumen dalam satu tx bersama transisi status ke `pending_review`; key namespace divalidasi; NIK encryption/fingerprint/last4 disimpan; early duplicate check dilakukan; legacy error mappings tersedia (`verification_document_service.go:118-213`; `verification_handler.go:247-285`).
5. **Approval berlapis.** Approval mensyaratkan capability review, bukan self-approval, status `pending_review`, evidence KTP+selfie, fingerprint NIK, bind unik ke `verified_nik_bindings`, stamp `nik_verified_at`, audit + outbox atomik (`verification_service.go:237-322`; `verification_document_repository.go:112-132`; `user_verification_repository.go:547-598`).
6. **Pemisahan evidence vs identity binding vs dokumen.** `user_verifications` menyimpan lifecycle + full_name + NIK encrypted/fingerprint/last4; `verification_documents` menyimpan evidence immutable per submission (storage_key, type, name); `verified_nik_bindings` menyimpan permanen fingerprint→user_id tanpa FK users (`000001:2301-2389`).
7. **Verification menjadi dependency lintas domain melalui interface, database, dan event.** Finance bank/withdraw, order/auction KYC gates, public profile/social/search/card projections, admin user detail, admin work inbox, dan notification worker semuanya membaca/mengonsumsi hasil verification.
8. **Admin review surface menyatu dengan bank-account review surface.** Route admin verifikasi (`/admin/user-verifications/...`) dan route bank account review (`/admin/bank-accounts/pending`, `/admin/user-verifications/:user_id/bank-accounts/...`) memakai capability yang sama `seller.verification.review`, tetapi handler bank account berasal dari `finance/bankaccount`, dan status bank account tetap di `bank_accounts` (`routes_core.go:862-873`; `admin_bank_account_handler.go`; `bank_account_service.go:338-350`).
9. **KYC mempengaruhi finance dan commerce secara langsung melalui service interface, bukan event.** `IsUserVerifiedTx` sinkron di dalam tx order/auction/withdraw/bank account; perubahan nama KYC mereset approved bank account di tx yang sama (`verification_document_service.go:262-282`).

**INTERPRETASI (bukan fakta normatif):**
- Secara struktur, Verification & KYC adalah domain `internal/governance/verification` yang memiliki authority lifecycle/evidence/NIK, tetapi batas pengaruhnya meluas ke finance/commerce/identity/social/notification melalui read model (`publickyc`, `IsUserVerifiedTx`), event outbox (`seller.verification.*`), dan shared capability (`seller.verification.review`).

---

## 9. Ambiguous Boundary dan Pertanyaan Terbuka untuk Owner

> Semua item di bawah adalah pertanyaan/ketidakpastian berdasarkan fakta. Tidak ada rekomendasi atau keputusan arsitektur yang ditetapkan.

### 9.1 Pertanyaan Owner

1. **Nama `seller_*` untuk KYC global user:**
   - Fakta: domain disebut global user KYC (`verification_handler.go:1-10`; `publickyc.go:4-7`), tetapi DB enum bernama `seller_verification_status_enum` (`000001:280`), capability `seller.verification.review` (`capability.go:178-182`), event `seller.verification.*` (`verification_service.go:162-175`), payload `seller_id` (`verification_service.go:316-320` dan seterusnya), dan komentar beberapa file menyebut “seller verification”. Admin/mobile memakai nama capability/status tersebut.
   - Pertanyaan: apakah nama `seller_*` merupakan kontrak kompatibilitas yang harus dipertahankan, atau apakah domain ini secara resmi mencakup seluruh user (buyer/seller) dan nama tersebut hanya legacy naming?

2. **Klaim “selling authority” pada suspend/revoke/investigate:**
   - Fakta: `SuspendVerification` komentar “closes both selling and payout authority” (`verification_service.go:409-410`), `RevokeVerification` “expires permanently” (`:452-453`), `Investigate` “selling authority preserved per Option C” (`:496-497`), tetapi pencarian consumer `user_verifications` di source non-test menunjukkan hanya: payout/withdraw/bank account, order/buy & auction/bid KYC threshold, public KYC badges, admin detail/work inbox, notification. `RoleCheckerDB.HasActiveSellerCapability`/`IsSeller` (`role_checker_db.go:169-268`) tidak membaca `user_verifications`; seller middleware tidak memeriksa status KYC (`role_middleware.go:92-190`). Promotion operability comment menyatakan KYC intentionally not read (`pricing/promotion/application/operability_checker.go:437`).
   - Pertanyaan: apakah status KYC dianggap bagian dari selling authority (mis. seller profile/subscription gate) atau hanya payout authority + purchase/bid threshold + public badge? Jika klaim komentar adalah business rule, di mana/oleh domain apa aturan itu seharusnya ditegakkan?

3. **`user_profiles.is_verified` vs `user_verifications.status`:**
   - Fakta: `user_profiles.is_verified boolean DEFAULT false` ada di `000001:2292`, dibaca `user_profile.go:32`, `user_repository_impl.go:258`, `admin_repository_impl.go:43,214`; tidak ada tulisan `is_verified=true` di source non-test; otoritas KYC terdokumentasi di `user_verifications.status` (`000001:2321`). Package verification tidak menyentuh `user_profiles.is_verified`.
   - Pertanyaan: apakah kolom `user_profiles.is_verified` masih memiliki makna bisnis (mis. badge legacy), atau duplikat authority yang perlu dinyatakan statusnya oleh Owner?

4. **Bank-account review ownership dan coupling:**
   - Fakta: capability review KYC `seller.verification.review` juga mem-gate route review bank account; handler/service bank account ada di `finance/bankaccount`, tetapi route bank review memakai path `/admin/user-verifications/:user_id/bank-accounts/...` (`routes_core.go:862-873`), admin detail verification menampilkan `bank_accounts` (`admin_verification_handler.go:225-248,282-289`), dan perubahan nama KYC mereset approved bank account lewat interface (`verification_document_service.go:262-282`).
   - Pertanyaan: apakah review bank account adalah bagian Verification & KYC, bagian Finance/Payout, atau proses gabungan dengan kontrak lintas domain? Apakah `bank_accounts` tetap authority status dan KYC hanya prerequisite?

5. **Dokumen KTP/selfie: retensi dan review per dokumen:**
   - Fakta: `verification_documents` tidak punya kolom status, update, atau delete; setiap submit membuat dua row baru; `HasRequiredKYCEvidenceTx` hanya cek distinct type=2; repository comment menyatakan retensi gambar setelah verifikasi adalah keputusan Owner/legal yang belum selesai (`verification_document_repository.go:13-26`). Admin UI menandai “latest KTP” hanya berdasarkan `submitted_at` (`UserVerificationsPage.tsx:32-48,191-213`). Data NIK ciphertext/fingerprint/last4 ada di `user_verifications`; full_name plaintext ada di row yang sama.
   - Pertanyaan: apakah ada aturan retensi/penghapusan atau minimum evidence per dokumen yang ingin ditetapkan Owner? Apakah dokumen lama harus dipertahankan selamanya dan apakah duplikat tipe dokumen disengaja untuk setiap resubmission?

6. **`verified_nik_bindings` permanensi vs penghapusan akun:**
   - Fakta: tabel sengaja tanpa FK users dan berkomentar “Permanent one-NIK-one-verified-account binding ledger … deleting an account must not release the NIK” (`000001:2388-2389`); `ResolveConflictingBinding` mencari akun asli termasuk yang sudah dihapus (`verification_service.go:690-727`); user deletion cascade menghapus `user_verifications`/`verification_documents` tetapi tidak binding (`000001:3456,3466`; tidak ada FK binding).
   - Pertanyaan: apakah permanensi binding NIK sudah final sebagai business rule? Bagaimana perlakuan data pribadi/full_name/dokumen jika akun dihapus—apakah ada kewajiban privasi yang perlu diputuskan Owner?

7. **Kebijakan rotasi kunci NIK:**
   - Fakta: `nikcrypto` memakai AES-256-GCM dengan associated data versi `hishumi.kyc.nik.v1` dan key env `KYC_NIK_ENCRYPTION_KEY`/`KYC_NIK_FINGERPRINT_KEY` (`nikcrypto.go:31-45,67-125`; `config.go:133-175`). Schema `user_verifications` tidak memiliki kolom key version/key id; `DecryptNIK` ada tetapi tidak ditemukan pemakaian runtime non-test di package verification (pencarian statis; hanya ciphertext/nonce disimpan, NIK plaintext tidak pernah ditampilkan).
   - Pertanyaan: apakah rotasi kunci (re-encrypt/re-fingerprint) termasuk kontrak yang harus didukung, atau key dianggap statis untuk lingkungan ini?

8. **Kontrak error/isi status user vs admin:**
   - Fakta: `VerificationHandler` submit memakai DTO binding `full_name min=2 max=100` (`verification_dtos.go:48`), sedangkan service trim menerima length ≥1 dan DB CHECK ≥1 (`verification_document_service.go:143-149`; `000001:2317`). Admin detail backend mengembalikan `national_id_last4` dan `duplicate_identity_binding` (`admin_verification_handler.go:290-303`; DTO `:204-221`), tetapi tipe/UI admin tidak memiliki/menampilkan kedua field tersebut (`apps/admin/src/types/user-verification.ts:67-80`; UI search tidak menemukan duplicate/NIK last4).
   - Pertanyaan: apakah `min=2` vs `≥1` dan field `duplicate_identity_binding`/`national_id_last4` di admin adalah kontrak yang diinginkan atau perlu diselaraskan?

9. **KYC gating untuk transaksi (business threshold):**
   - Fakta: `KYCRequiredLifetimePurchaseThreshold = 1_000_000` (`order_kyc_gate.go:17`) adalah konstanta source; `PurchaseKYCRequired` memakai prior completed buyer-funded base + candidate (`:50-58`); order preflight/creation/completion dan auction bid memakai predikat yang sama (`:93-190`; `auction_service.go:173-250`); promotion operability tidak membaca KYC (`operability_checker.go:437`).
   - Pertanyaan: apakah threshold Rp1.000.000 dan cakupan gate (Buy/Bid/Withdraw/Bank review; bukan promotion/seller activation) sudah merupakan business rule final yang dikonfirmasi Owner? Dokumen ini tidak menetapkan atau mengubah rule tersebut.

10. **Status `under_investigation` / restore / revoke semantics:**
    - Fakta: transition map mengizinkan `approved→under_investigation`, `under_investigation→{approved,suspended,revoked,needs_resubmission}`, `suspended→approved`, `revoked→{}` (`user_verification.go:26-35`); UI menampilkan aksi Investigate/Suspend/Revoke untuk approved, Restore/Suspend/Revoke untuk under_investigation, Restore untuk suspended (`UserVerificationsPage.tsx:327-360`); `RestoreVerification` reason optional (`verification_service.go:539-577`; handler `admin_verification_handler.go:562-588`).
    - Pertanyaan: apakah semantics “under investigation” vs `suspended`/`revoked` dan alasan wajib/opsional sudah final sebagai business rule? Audit/outbox-nya ada, tetapi konsekuensi lintas domain tidak seragam di source (lihat pertanyaan 2).

11. **Dokumentasi endpoint mobile vs backend:**
    - Fakta: `verification_handler.go` komentar header hanya menyebut `POST /verification/submit` dan `GET /verification/status`, padahal route `POST /verification/documents/upload-url` juga aktif (`routes_core.go:681`; handler `:83-154`). Mobile dan admin memakai upload-url.
    - Pertanyaan: apakah dokumentasi/komentar perlu dianggap bagian kontrak atau hanya catatan internal? (Tidak ada perubahan dibuat pada audit ini.)

12. **Apakah KYC status dipakai untuk pembatasan non-finance?**
    - Fakta: consumer `publickyc`/subquery ditemukan di social/feed/search/chat/publiccard/sellerdisplay hanya untuk boolean `is_kyc_verified`; consumer transaksi ditemukan di order/auction/withdraw/bank account; tidak ditemukan consumer KYC di promotion (komentar eksplisit tidak membaca KYC), seller activation/subscription service, atau moderation. `platform/response/error_mapper.go` memetakan `ErrKYCRequired` ke `KYC_REQUIRED`.
    - Pertanyaan: apakah daftar domain yang boleh/berhak membaca status KYC dan daftar transaksi yang di-gate adalah keputusan Owner yang perlu dinyatakan eksplisit? (Dokumen ini hanya mencatat pemakaian aktual yang ditemukan.)

### 9.2 Ketidakpastian teknis (UNVERIFIED / PARTIALLY CONFIRMED)

- **Runtime key validation dan KYC flow:** `main.go:69` memanggil `cfg.KYC.Validate()`, tetapi apakah command/entry lain (`cmd/corpus_driver`, test/proof command) memanggil validasi yang sama tidak diperiksa secara menyeluruh; wiring di serverboot `if cfg.KYC...` menyiapkan cipher bila key ada, tetapi detail perilaku runtime tidak dijalankan. → **UNVERIFIED** untuk runtime end-to-end.
- **`DecryptNIK` runtime usage:** hanya ditemukan definisi + package tests; tidak ditemukan pemanggil non-test di source backend. Could be hanya test/administration path sesuai komentar `nikcrypto.go:168-170`; pemakaian eksternal/di luar repo **UNVERIFIED**.
- **Event/outbox runtime delivery & registry guard:** event types ada di notification switch; `outbox_event_registry.go` yang dibaca tidak memuat daftar verifikasi secara eksplisit (file tersebut berisi `AcknowledgedNoHandlerEvents` untuk event tanpa handler; tidak ditemukan entri verification di file itu), tetapi test registry guard tidak dijalankan. Apakah semua event terdaftar di dispatcher runtime tidak diuji di audit ini. → **UNVERIFIED** untuk runtime dispatch.
- **Live database:** tidak diperiksa; apakah migration `000001`/`000003` terpasang sesuai source dan apakah data live mematuhi constraint/index tidak diverifikasi. → **UNVERIFIED**.
- **Praxis admin UI fields:** `duplicate_identity_binding`/`national_id_last4` ada di backend response tetapi tidak ditemukan di types/UI admin; apakah fitur UI belum diimplementasikan atau ada komponen lain tidak tercakup pencarian statis → **PARTIALLY CONFIRMED**.
- **Website:** hanya copy legal/privacy yang ditemukan; tidak ada integrasi langsung endpoint verification → **CONFIRMED untuk tidak ada source integration; runtime copy rendering tidak diuji**.
- **Public KYC projection compatibility:** `publickyc.LoadVerified` memakai query `FROM user_verifications` langsung dan semua consumer bergantung pada `ApprovedStatus`; apakah semua endpoint publik benar-benar memanggilnya pada runtime tidak diuji → **PARTIALLY CONFIRMED** (static consumer list).

---

## 10. Source References

### 10.1 Backend Verification & KYC package
- `backend/internal/governance/verification/entity/user_verification.go:1-249`
- `backend/internal/governance/verification/entity/verification_document.go:1-82`
- `backend/internal/governance/verification/entity/kyc_required.go:1-16`
- `backend/internal/governance/verification/application/verification_service.go:1-831`
- `backend/internal/governance/verification/application/verification_document_service.go:1-296`
- `backend/internal/governance/verification/infrastructure/nikcrypto/nikcrypto.go:1-179`
- `backend/internal/governance/verification/infrastructure/repository/user_verification_repository.go:1-598`
- `backend/internal/governance/verification/infrastructure/repository/verification_document_repository.go:1-140`
- `backend/internal/governance/verification/publickyc/publickyc.go:1-111`
- `backend/internal/governance/verification/delivery/http/verification_handler.go:1-298`
- `backend/internal/governance/verification/delivery/http/admin_verification_handler.go:1-676`
- `backend/internal/governance/verification/delivery/http/verification_dtos.go:1-270`

### 10.2 Backend wiring, routes, cross-domain consumers
- `backend/internal/serverboot/dependencies.go:84-87, 2303-2502, 3677-3679`
- `backend/cmd/core_server/routes_core.go:669-683, 781-784, 831-878`
- `backend/cmd/core_server/main.go:69` (KYC config validation)
- `backend/internal/config/config.go:118-175, 400-410` (KYC/encryption/S3 config names)
- `backend/internal/platform/capability/capability.go:178-182` (`CapUserVerificationReview`)
- `backend/internal/platform/response/error_mapper.go:204-210` (`ErrKYCRequired` → `KYC_REQUIRED`)
- `backend/internal/platform/admin/infrastructure/repository/admin_repository_impl.go:240,267`
- `backend/internal/platform/admin/delivery/http/admin_handler.go:165,899`
- `backend/internal/finance/bankaccount/application/bank_account_service.go:16-20,214-237,313-361`
- `backend/internal/finance/bankaccount/infrastructure/repository/bank_account_repository.go:360-405`
- `backend/internal/finance/bankaccount/delivery/http/admin_bank_account_handler.go:1-220`
- `backend/internal/finance/application/withdraw_service.go:27-32,89,128,370,528-599`
- `backend/internal/commerce/order/application/order_kyc_gate.go:1-190`
- `backend/internal/commerce/order/application/order_preflight_service.go:80`
- `backend/internal/commerce/auction/application/auction_service.go:173-250,1200-1310`
- `backend/internal/identity/user/application/user_profile_service.go:329-457`
- `backend/internal/identity/user/delivery/http/dto/user_response.go:158-186`
- `backend/internal/pkg/publiccard/publiccard.go:19-56,137,159`
- `backend/internal/pkg/sellerdisplay/sellerdisplay.go:61,169`
- `backend/internal/commerce/auction/delivery/http/{auction_identity_projection.go,auction_bids_viewercontext.go}`
- `backend/internal/discovery/search/infrastructure/repository/search_repository_impl.go:391,658,844,1150`
- `backend/internal/interaction/chat/application/chat_participant_card.go:93`
- `backend/internal/social/feed/infrastructure/repository/feed_repository_impl.go:363`
- `backend/internal/social/graph/delivery/http/follow_response.go:110`
- `backend/internal/social/post/application/{mention_projection.go:134,post_resource_projection_resolver.go:739,832,934,1040,tagged_user_projection.go:71}`
- `backend/internal/social/post/delivery/http/{post_handler.go:73,comment_handler.go:928}`
- `backend/internal/interaction/notification/infrastructure/repository/work_status_projection.go:47-70`
- `backend/internal/interaction/notification/delivery/http/admin_work_projection.go:105,131-132,207-230,329-333,413-418`
- `backend/internal/interaction/notification/entity/{audience.go:54,68,notification_types.go:157-166,notification_content.go:248-269}`
- `backend/internal/worker/notification_worker.go:590-620,994-1005`
- `backend/internal/worker/notification_worker_finance.go:230-372`
- `backend/internal/worker/notification_worker_shared.go:220-270` (`SellerVerificationPayload`)

### 10.3 Database/migration
- `backend/migrations/000001_canonical_schema.up.sql`:
  - `:97-100` `document_type_enum`; `:280-291` `seller_verification_status_enum`
  - `:2301-2328` `user_verifications` + comments/constraints
  - `:2372-2381` `verification_documents`
  - `:2382-2389` `verified_nik_bindings` + comments
  - `:2712-2714, 2732-2734, 3021-3031, 3454-3466` PK/unique/index/FK
  - `:2292` `user_profiles.is_verified`; `:2321` table comment verifikasi authority

### 10.4 Mobile
- `apps/mobile/lib/domains/user/identity/verification/data/remote/verification_datasource.dart:1-253`
- `apps/mobile/lib/domains/user/identity/verification/data/repositories/user_verification_repository.dart:1-167`
- `apps/mobile/lib/domains/user/identity/verification/domain/entities/user_verification_status.dart:1-130`
- `apps/mobile/lib/domains/user/identity/verification/presentation/providers/user_verification_provider.dart:1-340`
- `apps/mobile/lib/domains/user/identity/verification/presentation/screens/user_verification_screen.dart:1-1000+` (form/upload/submit/error handling `:838-995`)
- `apps/mobile/lib/domains/user/identity/verification/presentation/utils/verification_label.dart:1-70`
- `apps/mobile/lib/core/services/s3_service.dart:30-70,90-141`
- `apps/mobile/lib/core/api/kyc_required_presenter.dart:1-95`
- `apps/mobile/lib/core/api/api_error_codes.dart:19-33`
- `apps/mobile/lib/shared/utils/public_kyc_wire.dart:1-35`
- `apps/mobile/lib/core/src/router/route_paths.dart:39-41,234-235`
- `apps/mobile/lib/core/src/router/modules/profile_module.dart:14-15,83-89`
- `apps/mobile/lib/domains/user/identity/verification/presentation/screens/ktp_camera_screen.dart`, `selfie_camera_screen.dart` (referenced by capture flow)

### 10.5 Admin
- `apps/admin/src/App.tsx:22,197-204`
- `apps/admin/src/pages/UserVerificationsPage.tsx:1-650+`
- `apps/admin/src/hooks/useUserVerifications.ts:1-270`
- `apps/admin/src/lib/api/sellers.ts:1-220`
- `apps/admin/src/types/user-verification.ts:1-140`
- `apps/admin/src/lib/api/client.ts` (auth Bearer/API base/error envelope)
- `apps/admin/src/lib/permissions.ts`, `apps/admin/src/components/auth/RequireCapability.tsx`

### 10.6 Website
- `apps/web/src/app/privacy/page.tsx:70,116`
- `apps/web/test/legal-parity.test.mjs:72`
- `apps/web/src` search verification/KYC: no API endpoint/`is_kyc_verified` usage found.

---

## 11. Evidence Limitations dan Handoff

### 11.1 Batas bukti

**FAKTA (CONFIRMED):**
- Semua temuan berasal dari committed source dan migration pada HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01`; tidak ada runtime process, test, migration, seed, atau query database yang dijalankan.
- Database live dan container tidak diperiksa pada tugas ini; perbedaan antara migration source dan database live **UNVERIFIED**.
- Pencarian referensi lintas domain dilakukan secara statis (`Select-String`/grep) atas source non-test; query SQL dinamis yang tidak memuat nama tabel/kolom literal atau akses di luar repository ini tidak tercakup.
- Test verification (22 file `*_test.go` di package verification) tidak dijalankan; keberadaan test bukan bukti runtime pass.
- Website hanya diperiksa untuk integrasi langsung; copy legal/privacy ditemukan tetapi tidak ada pembuktian runtime rendering.

### 11.2 Handoff

1. **Lokasi dokumen:** `docs/architecture/archive/discovery/PHASE_0_2_VERIFICATION_KYC_BOUNDARY.md`
2. **Repository HEAD:** `3c12aeefb4cee408a65d28eff5f64aa173267f01` (`main`)
3. **Git status:** tracked worktree bersih; hanya item untracked `docs/architecture/` yang berisi laporan Phase 0.1, Phase 0.2 Task 01, dan laporan baru ini. Tidak ada perubahan lain.
4. **Temuan utama singkat:**
   - Verification & KYC memiliki authority lifecycle tunggal `user_verifications.status` (8-state), evidence immutable `verification_documents` (hanya KTP+selfie, tanpa status per dokumen), dan binding NIK permanen `verified_nik_bindings` tanpa FK users.
   - NIK diamankan dengan AES-256-GCM (ciphertext+nonce) dan HMAC-SHA256 fingerprint memakai dua key berbeda yang fail-closed; dokumen disimpan di bucket S3 KYC privat via presigned PUT/GET.
   - Submit/approve/reject/resubmission/suspend/revoke/investigate/restore memiliki transisi, capability `seller.verification.review`, audit, outbox event atomik dalam transaksi; approval mensyaratkan evidence + NIK uniqueness + bukan self-approval.
   - Status KYC dikonsumsi langsung oleh Finance (bank account approval/withdraw), Order/Auction (KYC threshold Buy/Bid), public projections (boolean `is_kyc_verified`), admin detail/work inbox, dan notification worker; package verification sendiri tidak menulis tabel domain lain selain outbox/audit dan membuka NIK terenkripsi di `user_verifications`.
   - Ketidakjelasan utama: penamaan legacy `seller_*` untuk KYC global user; klaim “selling authority” tidak ditemukan gate-nya di RoleCheckerDB/seller middleware; duplikasi `user_profiles.is_verified`; ownership review bank account lintas finance/verification; retensi evidence/NIK binding; field `national_id_last4`/`duplicate_identity_binding` dikirim backend tetapi tidak dikonsumsi admin UI; retensi kunci/versi NIK.
5. **Keterbatasan:** tidak ada verifikasi runtime/DB live/live test; semua perilaku di dokumen ini adalah pembacaan source statis sesuai batas bukti yang ditandai.

---

**STOP — Phase 0.2 Task 02 selesai. Tidak ada perubahan source code atau database. Menunggu review dan persetujuan Owner. Tidak melanjutkan ke Task 03.**

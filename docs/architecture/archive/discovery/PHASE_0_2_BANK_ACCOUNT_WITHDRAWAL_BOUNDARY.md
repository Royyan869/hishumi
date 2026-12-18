# Phase 0.2 — Domain Boundary Mapping: Bank Account & Withdrawal (Task 03)

> **Status:** Pemetaan faktual read-only terhadap committed repository. Dokumen ini mendeskripsikan implementasi **Bank Account** dan **Withdrawal** yang ada saat ini, beserta keterkaitannya dengan KYC, Finance Ledger, Admin, dan payout provider. Dokumen ini **bukan** acuan desain final, tidak menetapkan business rule baru, dan tidak memberikan rekomendasi arsitektur.

### Label bukti yang digunakan

- **CONFIRMED** — terlihat langsung pada source, schema migration, route, komponen mobile/admin, atau manifest yang ditunjuk.
- **PARTIALLY CONFIRMED** — ada code/config yang menunjukkan jalur tersebut, tetapi perilaku end-to-end/runtime tidak diuji dalam audit ini.
- **UNVERIFIED** — tidak dapat dibuktikan dari source statis atau berada di luar cakupan pemeriksaan.
- **INTERPRETATION** — pembacaan analitis atas hubungan/konsekuensi dari fakta yang dikutip, bukan pernyataan normatif atau keputusan bisnis.

---

## 1. Scope dan Metode Pemeriksaan

### 1.1 Ruang lingkup

Pemeriksaan difokuskan pada:

- **Bank Account:** entity, service, repository, handler/DTO, route, status lifecycle, default account, soft delete, admin review, relasi dengan KYC/legal name, dan snapshot rekening pada withdrawal.
- **Withdrawal:** request, validasi, saldo/withdrawable, reservation/commit/release dana, approval/rejection, manual completion, payout worker, webhook provider, retry/idempotency/concurrency, recovery, rekonsiliasi, audit, dan notifikasi/outbox.
- **Integrasi yang ditemukan:** KYC (`governance/verification`), Finance Ledger (`financial_accounts`, `ledger_transactions`, `ledger_entries`), payment/payout provider, admin capability, notification/outbox/worker, dan account lifecycle.
- **Konsumen aplikasi:** Flutter mobile, React admin, dan pengecekan apakah website Next.js memiliki integrasi langsung.

### 1.2 Metode dan batas

**Metode (bukan temuan implementasi):** pemeriksaan statis source pada HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01`; penelusuran alur route → handler → service → repository → SQL; penelusuran pemakai tabel/endpoint lintas domain dengan pencarian teks statis. Tidak dijalankan build, test, migration, seed, query database, atau runtime process. Database live dan perilaku runtime **tidak diperiksa**.

**Di luar cakupan:** audit menyeluruh seluruh Finance, Commerce, Identity, Governance, atau Moderation. Dependency yang ditemukan hanya dicatat sejauh berinteraksi dengan Bank Account/Withdrawal.

### 1.3 Konvensi referensi

Referensi `path:line` mengacu pada file di working tree pada HEAD tersebut. Untuk meringkas tabel lifecycle/integrasi, nama file pendek tanpa direktori tetap merujuk pada path lengkap yang terdaftar di §15; setiap temuan mencantumkan file dan line reference. Bila suatu temuan berasal dari observasi statis berupa tidak adanya referensi (misalnya tidak ada pemanggilan KYC di worker payout), hal itu ditandai sebagai **CONFIRMED secara statis untuk file yang diperiksa**, bukan bukti runtime.

---

## 2. Repository State

**KONDISI REPOSITORY — diverifikasi lewat perintah Git (bukan file source):**

- Branch: `main`
- HEAD sebelum audit: `3c12aeefb4cee408a65d28eff5f64aa173267f01`
- `git status --porcelain=v1` sebelum audit: `?? docs/architecture/` (hanya directory laporan Phase 0.1/0.2 yang sudah ada; tracked tree bersih)
- HEAD sesudah audit: `3c12aeefb4cee408a65d28eff5f64aa173267f01`
- `git status --porcelain=v1` sesudah audit: `?? docs/architecture/` (tetap sama)
- Satu-satunya file yang dibuat oleh audit ini: `docs/architecture/archive/discovery/PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md`
- Tidak ada perubahan source code, migration, schema, database, seed, configuration/environment, atau Git state yang dilakukan.

---

## 3. Backend Component Inventory

### 3.1 Entity dan tipe status

| Komponen | Lokasi | Isi aktual | Label & bukti |
|---|---|---|---|
| `BankAccount` dan `Status` | `backend/internal/finance/bankaccount/entity/bank_account.go:10-79` | Status enum aplikasi: `pending_review`, `approved`, `rejected`, `deleted` (`:14-23`). Field: `ID`, `UserID`, `BankName`, `BankCode`, `AccountNumber`, `AccountHolderName`, `IsDefault`, `Status`, `DeletedAt`, timestamp (`:25-38`). Constructor mewajibkan field non-empty, membuat state awal `pending_review`, `IsDefault: false` (`:40-79`). Tidak ada validasi format nomor rekening, kode bank, panjang nama, atau normalisasi trim. | **CONFIRMED** — `bank_account.go:10-79` |
| `WithdrawalStatus`, `Withdrawal`, dan state transition | `backend/internal/finance/infrastructure/repository/withdraw_repository.go:12-192` | Status: `REQUESTED`, `PROCESSING`, `SUBMITTED`, `SETTLING`, `SETTLED`, `COMPLETED`, `FAILED`, `FAILED_RETRYABLE`, `FAILED_FINAL`, `PILOT_BLOCKED`, `SUBMISSION_UNCERTAIN`, `AWAITING_APPROVAL` (`:16-64`). `IsFinal()` hanya `SETTLED`/`COMPLETED`/`FAILED`/`FAILED_FINAL` (`:66-72`). `CanTransitionTo` mendefinisikan peta transisi (`:79-147`) tetapi pencarian statis non-test tidak menemukan pemanggil `CanTransitionTo` untuk withdrawal; penegakan transisi di produksi dilakukan lewat SQL update/guard di repository/service, bukan method ini. Struct menyimpan snapshot rekening dan metadata gateway (`:149-192`). | **CONFIRMED** — `withdraw_repository.go:12-192`; tidak ada pemanggil `CanTransitionTo` non-test (pencarian statis) |
| Fee dan settlement journal | `backend/internal/finance/withdrawal_fee.go:7-137` | `MinNetWithdrawalPayout = 10_000` (`:7-16`); `ValidateWithdrawalFee` menegakkan `gross > 0`, `fee >= 0`, `fee < gross`, dan `net = gross - fee >= 10_000` (`:62-93`). `BuildWithdrawalSettlementLegs` membentuk jurnal tunggal: DR `WITHDRAWAL_COMMITTED` sebesar gross, CR `PLATFORM_BANK` sebesar net, CR `PLATFORM_REVENUE` sebesar fee (`:95-137`). | **CONFIRMED** — `withdrawal_fee.go:7-137` |
| Account types | `backend/internal/finance/account_types.go:3-79` | Konstanta akun sistem/user: `SELLER_PAYABLE`, `WITHDRAWAL_PENDING`, `WITHDRAWAL_COMMITTED`, `PLATFORM_BANK`, `PLATFORM_REVENUE`, `BANK_SETTLEMENT`, `GATEWAY_CLEARING`, `BUYER_REFUNDABLE`, dll. (`:23-79`). Klasifikasi kelas akun menentukan arah saldo debit/credit (`:13-51`). | **CONFIRMED** — `account_types.go:3-79` |

### 3.2 Application services / use case

| Service | Lokasi | Tanggung jawab aktual | Label & bukti |
|---|---|---|---|
| `BankAccountService` | `backend/internal/finance/bankaccount/application/bank_account_service.go:27-435` | CRUD self-service: create (selalu `pending_review`, optional langsung default), list, get dengan cek ownership, set default, soft delete (`:120-290`). Admin review: capability `seller.verification.review`, self-review dilarang, CAS status `pending_review → approved/rejected`, approve mensyaratkan KYC approved, audit `LogTx` (`:296-435`). Reset semua rekening `approved` menjadi `pending_review` saat nama legal KYC berubah (`:214-237`). Tidak ada method update nomor/nama pemilik rekening. | **CONFIRMED** — `bank_account_service.go:27-435` |
| `WithdrawService` | `backend/internal/finance/application/withdraw_service.go:27-963` | `RequestWithdrawal` (`:276-479`), `ApproveWithdraw` (`:481-653`), `RejectWithdraw` (`:655-770`), `MarkProcessed` (`:772-895`), `GetWithdrawal`/`ListWithdrawalsBySeller` (`:897-963`). `SetCanonicalAuthority` dan `SetWithdrawalFeeProvider` fail-closed bila belum di-wire (`:104-118, 174-180`). Error domain: `ErrSellerNotVerified`, `ErrSellerIdentityRequired`, `ErrWithdrawalPendingExists`, `ErrNoDefaultBankAccount`, `ErrBankAccountNotApproved`, `ErrWithdrawalAmountOutOfRange`, `ErrWithdrawalBankAccountNotApproved` (`:182-274`). | **CONFIRMED** — `withdraw_service.go:27-963` |
| `WithdrawService.RecoverWithdrawal` | `backend/internal/finance/application/withdraw_recovery.go:52-257` | Operator recovery eksplisit: `refund` hanya untuk `FAILED_RETRYABLE`, `retry` hanya untuk `FAILED_RETRYABLE`, `attach_reference` hanya untuk `SUBMISSION_UNCERTAIN`; `verify_provider` ditangani handler admin lewat resolver, bukan service ini. Semua aksi di-lock `FOR UPDATE`, memakai capability `finance.withdraw.review` atau system caller, alasan wajib, dan audit `withdraw_recovered` (`:110-257`). | **CONFIRMED** — `withdraw_recovery.go:52-257` |
| Withdrawal authority di `FinanceService` | `backend/internal/finance/application/finance_service.go:1043-1517` | `GetSellerWithdrawable` (`:1073-1101`), `AssertSellerWithdrawalAllowed` (lock `SELLER_PAYABLE FOR UPDATE`, cek ceiling, `:1103-1156`), `RecordWithdrawalRequest` (`:1158-1229`), `RecordWithdrawalCommit` (`:1231-1303`), `RecordWithdrawalReject` (`:1305-1375`), `RecordWithdrawalRestore` (`:1377-1438`), `RecordWithdrawalComplete` (`:1440-1517`). `postLedger` adalah choke point FinanceService untuk penulisan ledger (`:71-102`). | **CONFIRMED** — `finance_service.go:71-102, 1043-1517` |
| System account bootstrap | `backend/internal/finance/application/system_account_bootstrap.go:14-130` | Memastikan akun sistem `GATEWAY_CLEARING`, `PLATFORM_REVENUE`, `WITHDRAWAL_PENDING`, `WITHDRAWAL_COMMITTED`, `PLATFORM_BANK`, `BANK_SETTLEMENT` ada; `PLATFORM_BANK` dan `BANK_SETTLEMENT` diberi saldo awal float Rp 9.000.000.000.000.000 pada pembuatan pertama (`:47-116`). | **CONFIRMED** — `system_account_bootstrap.go:47-130` |

### 3.3 Repository dan query

| Repository | Lokasi | Operasi aktual | Label & bukti |
|---|---|---|---|
| `BankAccountRepository` | `backend/internal/finance/bankaccount/infrastructure/repository/bank_account_repository.go:14-478` | `Create` (`:23-45`); `GetByID`/`GetActiveByID` (`:47-71`); `GetDefaultBySeller` dengan `FOR UPDATE` (`:73-103`); `ListActiveAccountsBySeller` (`:105-138`); `SetDefaultBankAccount` mengunci semua akun aktif seller lalu unset/set default (`:140-222`); `SoftDeleteBankAccount` cek active withdrawal `REQUESTED`/`PROCESSING` untuk seller (`:224-293`); `GetByIDForUpdate` (`:305-331`); `UpdateStatusWithCheck` (`:333-350`); `ResetApprovedBankAccountsForUserTx` (`:352-371`); `ListPendingReview`/`CountPendingReview` join `user_verifications` + `user_profiles` (`:373-433`). | **CONFIRMED** — `bank_account_repository.go:14-478` |
| `WithdrawRepository` | `backend/internal/finance/infrastructure/repository/withdraw_repository.go:194-1550` | Insert dengan idempotency dan snapshot (`:204-261`); `GetByID` join users/user_profiles/seller_profiles (`:263-300`); `LockForUpdate` (`:302-334`); status update biasa dan compare-and-set (`:336-381`); list/get active by seller (`:383-481`); worker claim/submission/awaiting approval/uncertain/failed/settled/pilot blocked (`:527-1064`); retry count/backoff (`:1133-1236`); stuck & reconciliation candidates (`:1238-1350`); admin list/count filters (`:1390-1550`). | **CONFIRMED** — `withdraw_repository.go:194-1550` |
| `LedgerRepository` | `backend/internal/finance/infrastructure/repository/ledger_repository.go:18-710` | `CreateTransaction`: validasi balanced, idempotency key dibandingkan payload tersimpan, insert `ledger_transactions`, lock `financial_accounts` terurut, update balance, insert `ledger_entries` (`:52-241`). `GetAccountBalance`/`ForUpdate` (`:391-433`); `GetSystemAccountID`/`GetUserAccountID`/`GetOrCreateUserAccount` (`:435-517`); `GetSellerEarningsLedger` (`:625-678`). | **CONFIRMED** — `ledger_repository.go:52-241, 391-517, 625-678` |

### 3.4 HTTP handler, DTO, route, middleware

| Komponen | Lokasi | Ringkasan kontrak | Label & bukti |
|---|---|---|---|
| `BankAccountHandler` | `backend/internal/finance/bankaccount/delivery/http/bank_account_handler.go:19-334` | Route self-service: `POST /api/v1/bank-accounts`, `GET /api/v1/bank-accounts`, `GET /:id`, `PATCH /:id/default`, `DELETE /:id` (`routes_core.go:692-701`). Request create wajib `bank_name`, `bank_code`, `account_number`, `account_holder_name`; actor diambil dari auth context (`:119-163`). Response memasking `account_number` lewat `masking.MaskAccountNumber` dan menyertakan `can_set_primary` (`:85-113`). Tidak ada route update/put. | **CONFIRMED** — `bank_account_handler.go:19-334`; `routes_core.go:692-701` |
| `AdminBankAccountHandler` | `backend/internal/finance/bankaccount/delivery/http/admin_bank_account_handler.go:19-208` | `GET /api/v1/admin/bank-accounts/pending` (`:63-118`), `POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/approve` dan `/reject` (`:120-168`). List queue memasking nomor rekening (`:90-105`); error mapping termasuk 409 KYC belum approved (`:170-208`). | **CONFIRMED** — `admin_bank_account_handler.go:19-208`; `routes_core.go:862-873` |
| `WithdrawalHandlerUnified` | `backend/internal/finance/delivery/http/withdrawal_handler_unified.go:17-324` | `POST /api/v1/withdraw` menerima `{amount}` lalu memanggil `RequestWithdrawal`; `GET /api/v1/withdraw/history` memanggil `ListWithdrawalsBySeller`, memasking `account_number_snapshot`, mengembalikan `withdrawals`, `total`, `limit`, `offset` (`:227-324`). Error request dipetakan ke 403/409/422/400/500 (`:116-208`). | **CONFIRMED** — `withdrawal_handler_unified.go:17-324` |
| `AdminPayoutHandler` | `backend/internal/finance/delivery/http/admin_payout_handler.go:39-1199` | List/detail (`:225-426`); approve (`:440-518`); approve-iris (`:532-636`); recover (`:655-821`); reject (`:835-908`); mark-processed (`:924-991`); whitelist audit (`:1036-1116`); helper konversi `WithdrawalDetail` (`:1147-1199`). Semua endpoint admin berada di grup admin dengan middleware active + admin role (`routes_core.go:781-784`) dan capability per-route (`routes_core.go:1156-1210`). | **CONFIRMED** — `admin_payout_handler.go:39-1199`; `routes_core.go:781-784, 1156-1210` |
| `PayoutWebhookHandler` | `backend/internal/finance/delivery/http/payout_webhook_handler.go:20-489` | `POST /webhooks/payout` tanpa auth, verifikasi HMAC SHA256 (`X-Webhook-Signature`) untuk sandbox/internal atau `Iris-Signature` SHA512 untuk `midtrans_payout`; memproses callback dalam transaksi (`:138-296`). Health check (`:298-345`), stats handler (`:388-402`), mock test dan sign dev-only (`:447-489`, `:503-`) | **CONFIRMED** — `payout_webhook_handler.go:20-489`; `routes_core.go:36-38, 84-92, 1247-1257` |
| `AdminFinanceHandler` / `AdminReconciliationHandler` | `backend/internal/finance/delivery/http/admin_finance_handler.go:73-...`; `backend/internal/finance/delivery/http/admin_reconciliation_handler.go:163-...` | Surface read-only untuk ledger export, verifier, summary, dan riwayat hasil rekonsiliasi; di-gate capability `finance.withdraw.read` (`routes_core.go:1217-1245, 1385-1398`). Bukan bagian lifecycle mutasi bank/withdraw. | **CONFIRMED** — `routes_core.go:1212-1245, 1385-1398`; file handler yang dirujuk |

### 3.5 Worker, scheduler, outbox, event, dan provider adapter

| Komponen | Lokasi | Peran aktual | Label & bukti |
|---|---|---|---|
| `PayoutWorker` | `backend/internal/finance/worker/payout_worker.go:116-972` | Poll `PROCESSING` dan `FAILED_RETRYABLE`; pilot whitelist; claim `SUBMISSION_UNCERTAIN` sebelum HTTP; submit ke `PayoutGateway`; update status/retry/ledger gagal permanen (`:355-494, 497-711, 752-930`). Hanya dijalankan jika `PAYOUT_ENABLE_WORKER=true` (`dependencies.go:2206-2243`). | **CONFIRMED** — `payout_worker.go:116-972`; `dependencies.go:2206-2243` |
| `PayoutReconciliationService` / `PayoutReconciliationWorker` | `backend/internal/finance/worker/payout_reconciliation.go:25-490` | Query status provider untuk kandidat `AWAITING_APPROVAL`/`SUBMITTED`/`SETTLING`/`SUBMISSION_UNCERTAIN` yang telah berumur ≥10 menit dan punya `gateway_reference_no`; memetakan status ke `WebhookCallback` dan menjalankan `HandleCallback` (transisi + ledger) (`:25-50, 140-314, 320-490`). Config `PAYOUT_ENABLE_RECONCILIATION` default false (`config.go:467-468`; `dependencies.go:2265-2281`). | **CONFIRMED** — `payout_reconciliation.go:25-314`; `dependencies.go:2245-2281` |
| `ResolveUncertainSubmission` | `backend/internal/finance/worker/payout_submission_resolution.go:15-143` | Query provider untuk `SUBMISSION_UNCERTAIN`, lalu menerapkan transisi kanonik via `WebhookHandler.HandleCallback`; status tidak dikenal tidak mengubah status; tidak pernah membuat payout baru. | **CONFIRMED** — `payout_submission_resolution.go:73-143` |
| `WebhookHandler` | `backend/internal/finance/worker/webhook_handler.go:60-626` | Menangani `QUEUED`, `APPROVED`, `PENDING`, `SUCCESS`, `FAILED`/`REJECTED`; final state mengabaikan callback duplikat; success memposting jurnal settlement dan status `SETTLED`; failed memposting restore `WITHDRAWAL_COMMITTED → SELLER_PAYABLE` dan status `FAILED_FINAL` (`:105-602`). | **CONFIRMED** — `webhook_handler.go:60-602` |
| `WithdrawalMonitoringWorker` | `backend/internal/worker/withdrawal_monitoring_worker.go:15-466` | Read-only scan `PROCESSING` dan `REQUESTED` yang melewati threshold default 24 jam; hanya logging/alert; interval default 30 menit (`:15-27, 63-73, 180-296`). | **CONFIRMED** — `withdrawal_monitoring_worker.go:15-296`; wiring `dependencies.go:2010-2028` |
| `WithdrawalAnomalyRule` | `backend/internal/worker/alert_detection_rules.go:266-360` | Query jumlah withdrawal `withdrawal_request` pada `SELLER_PAYABLE` per user dalam window 1 jam dengan threshold Rp1.000.000; membuat finding alert, bukan mutasi (`:29-31, 266-306`). | **CONFIRMED** — `alert_detection_rules.go:29-31, 266-306` |
| `ReconciliationWorkerV2` withdrawal check | `backend/internal/worker/reconciliation_worker_v2.go:768-819` | `checkWithdrawalConsistency` membandingkan `SUM(amount)` withdrawals berstatus `REQUESTED`/`PROCESSING` dengan saldo akun `WITHDRAWAL_PENDING` (`:768-819`). | **CONFIRMED** — `reconciliation_worker_v2.go:768-819` |
| Notification worker / outbox | `backend/internal/worker/notification_worker.go:572-586, 983-989`; `backend/internal/worker/notification_worker_finance.go:13-225`; `backend/internal/worker/notification_worker_shared.go:212-219` | Handler event `withdrawal.requested`, `withdrawal.approved`, `withdrawal.rejected`, `withdrawal.completed`, `withdrawal.failed`; `withdrawal.requested` fanout ke admin pemegang `finance.withdraw.read` + `finance.withdraw.review` (`AudienceAdminWork`) (`notification_worker_finance.go:41-99`). | **CONFIRMED** — file dan baris yang dirujuk |
| Midtrans payout adapter | `backend/internal/finance/worker/midtrans_payout_gateway.go:32-550` | Implementasi `PayoutGateway` dan `PayoutApprover`; submit `POST /payouts`; approve `POST /payouts/approve`; status `GET /payouts/{reference_no}`; validasi request; klasifikasi error; production block (`:107-238, 245-268, 375-423, 508-550`). | **CONFIRMED** — `midtrans_payout_gateway.go:32-550` |
| Midtrans client | `backend/pkg/midtrans/payout_client.go:50-896`; `backend/pkg/midtrans/payout_signature.go:10-36`; `backend/pkg/midtrans/payout_status.go:14-75` | HTTP client Iris (`POST /payouts`, `POST /payouts/approve`, `GET /payouts/{reference_no}`, sandbox/production URL); Basic Auth; signature verifier `SHA512(payload + merchant_key)`; normalisasi status `queued/approved/rejected/processed/completed/failed/unknown`; bank code map. | **CONFIRMED** — file dan baris yang dirujuk |
| Sandbox / mock gateway | `backend/internal/finance/worker/sandbox_gateway.go:64-210, 216-294, 459-464`; `backend/internal/finance/worker/mock_gateway.go:13-...` | Sandbox gateway simulasi in-memory, idempotensi map per process; `SubmitPayout` memakai simulasi; `submitToRealSandbox` hanya membangun payload lalu fallback ke simulasi (`sandbox_gateway.go:179-209`). Verifier HMAC SHA256 untuk webhook sandbox. | **CONFIRMED** — `sandbox_gateway.go:92-210, 242-271`; `mock_gateway.go` yang dirujuk |

### 3.6 Wiring, route, dan middleware

| Wiring | Lokasi | Isi aktual | Label & bukti |
|---|---|---|---|
| Inisialisasi payout & worker | `backend/internal/serverboot/dependencies.go:2068-2293` | Memilih gateway `sandbox` atau `midtrans_payout` (`:2085-2141`), membuat `PayoutWebhookHandler` (`:2143-2154`), `PayoutWorker` (`:2177-2204`), memulai worker jika enabled (`:2206-2243`), membuat reconciliation service/worker (`:2245-2281`). | **CONFIRMED** — `dependencies.go:2068-2293` |
| Inisialisasi bank/withdraw | `backend/internal/serverboot/dependencies.go:2295-2420` | Membuat `bankAccountRepo`, `bankAccountService` dengan review deps (`verificationService`, `capabilityChecker`, `adminAuditLogger`) (`:2334-2343`), `withdrawService` dengan `withdrawRepo`, `bankAccountRepo`, `roleChecker`, `accountStatusChecker`, `adminAuditLogger`, `verificationService`, `outboxRepository` (`:2367-2377`), set canonical authority `FinanceService` dan fee provider `configService` (`:2379-2386`), handler unified & admin payout (`:2388-2413`). | **CONFIRMED** — `dependencies.go:2295-2420` |
| Wiring KYC ↔ bank | `backend/internal/serverboot/dependencies.go:2452-2480` | `verificationDocumentService.SetApprovedBankAccountResetter(bankAccountService)` (`:2452-2453`), `adminVerificationHandler.SetBankAccountReader(db.Pgx(), bankAccountRepo)` (`:2480`). | **CONFIRMED** — `dependencies.go:2452-2480` |
| Route auth & gate | `backend/cmd/core_server/routes_core.go:238-243, 638-701, 733-760, 781-784, 862-878, 1149-1257` | `v1` memakai `HiShumiAuthMiddleware`, `UserLookupMiddleware`, `ActorContextInject`; bank routes memakai `RequireActiveAccount` + `RequireSellerIdentityMiddleware` (`:692-701`); withdraw routes memakai `RequireActiveAccount` tanpa seller middleware (`:742-760`); admin group memakai `RequireActiveAccount` + `RequireAdminMiddleware` (`:781-784`). | **CONFIRMED** — `routes_core.go:238-243, 692-701, 742-760, 781-784` |
| Config payout & startup validation | `backend/internal/config/config.go:243-328, 452-470, 826-839, 896-945, 976-1146`; `backend/cmd/core_server/main.go:74-114` | `PayoutConfig` memuat environment/provider/secret/Iris fields/pilot fields (`config.go:243-328`); env defaults (`:452-470`); validasi provider (`:896-945`), production safety (`:826-839`), Iris config (`:1040-1099`), completion loop (`:1124-1146`); dipanggil di `main.go:74-114`. | **CONFIRMED** — file dan baris yang dirujuk |

---

## 4. Database Ownership dan Relasi

> **Batasan bukti:** seluruh fakta database di bagian ini berasal dari migration DDL `backend/migrations/000001_canonical_schema.up.sql` pada HEAD. Database live, migration yang sudah diterapkan, dan isi data aktual **UNVERIFIED**.

### 4.1 Tabel inti

| Tabel | DDL | Kolom, constraint, index, relasi | Label & bukti |
|---|---|---|---|
| `bank_accounts` | `backend/migrations/000001_canonical_schema.up.sql:744-756` | Kolom: `id uuid PK gen_random_uuid()`, `user_id uuid NOT NULL`, `bank_name text NOT NULL`, `bank_code text NOT NULL`, `account_number text NOT NULL`, `account_holder_name text NOT NULL`, `is_default boolean DEFAULT false NOT NULL`, `status bank_account_status_enum DEFAULT 'pending_review' NOT NULL`, `deleted_at timestamptz`, `created_at`, `updated_at`. PK `:2439-2440`; UNIQUE `(user_id, id)` `:2441-2442`; partial unique `(user_id) WHERE is_default=true AND deleted_at IS NULL` `:2769`; index `(user_id, deleted_at) WHERE deleted_at IS NULL` `:2770`; FK `user_id → users(id) ON DELETE CASCADE` `:3113-3114`. Tidak ada unique account number, tidak ada check format nomor rekening/kode bank, tidak ada check keselarasan `status` dengan `deleted_at`, tidak ada kolom versi/audit per-row. | **CONFIRMED** — DDL lines cited |
| `withdrawals` | `backend/migrations/000001_canonical_schema.up.sql:2390-2416` | Kolom: `id uuid PK`, `amount bigint`, `status withdrawal_status_enum DEFAULT 'REQUESTED'`, `created_at`, `updated_at`, `seller_id uuid NOT NULL`, `bank_account_id uuid NOT NULL`, `idempotency_key text DEFAULT ''`, `bank_name_snapshot text`, `bank_code_snapshot text`, `account_number_snapshot text`, `account_holder_snapshot text`, `external_reference_id text`, `gateway_response text`, `failure_reason text`, `submitted_at bigint`, `settled_at bigint`, `retry_count integer`, `fee_amount bigint`, `gateway_reference_no text`. CHECK: `fee_amount >= 0`, `amount - fee_amount >= 10000`, `amount > 0` (`:2411-2413`). PK `:2735-2736`; index `bank_account_id` `:2771`; unique partial `idempotency_key WHERE idempotency_key <> ''` `:3033`; index `gateway_reference_no` partial `:3032`; FK composite `(seller_id, bank_account_id) → bank_accounts(user_id, id) ON DELETE RESTRICT` `:3467-3468`. Komentar kolom: `seller_id` adalah pemilik withdrawal yang cocok dengan pemilik bank account via composite FK; `bank_account_id` adalah canonical bank account saat request, snapshot tetap immutable evidence (`:2415-2416`). Tidak ada FK langsung `seller_id → users`; tidak ada kolom alasan penolakan/actor/approver; tidak ada method/repository delete. | **CONFIRMED** — DDL lines cited |
| `financial_accounts` | `backend/migrations/000001_canonical_schema.up.sql:1118-1132` | `id uuid PK`, `user_id uuid` nullable, `account_type varchar NOT NULL`, `balance bigint DEFAULT 0 NOT NULL`, `currency varchar(8) DEFAULT 'IDR'`, `name varchar`, `is_active bool`, `holder_type text`, `holder_id uuid`, timestamps. CHECK `balance >= 0` (`:1130`) dan scope `PROMOTION_ALLOCATION` (`:1131`). Unique system/account-type dan user/account-type index `:3044-3046`; index account_type/user_id `:2830-2831`. DDL tidak memuat FK untuk `user_id` pada tabel ini (tidak ditemukan deklarasi FK `financial_accounts.user_id` pada bagian constraint). | **CONFIRMED** — DDL lines cited; ketiadaan FK `financial_accounts.user_id` **CONFIRMED** dari deklarasi migration yang diperiksa |
| `ledger_transactions` dan `ledger_entries` | `backend/migrations/000001_canonical_schema.up.sql:1177-1208` | `ledger_transactions`: PK `id`, UNIQUE `idempotency_key` (`:2523-2526`), `reference_type`, `reference_id`, `order_id`, `payment_id`, `total_debit`, `total_credit`, `created_at`; CHECK balanced `total_debit = total_credit` dan non-negatif (`:1205-1207`). `ledger_entries`: `id`, `transaction_id`, `account_id`, `entry_type` (`debit`/`credit` CHECK `:1192-1193`), `amount > 0`, `balance_after`, `created_at`, `entry_sequence`; FK `account_id → financial_accounts(id) ON DELETE RESTRICT` `:3235-3236`; FK `transaction_id → ledger_transactions(id) ON DELETE RESTRICT` `:3237-3238`; indexes `:2839-2844`. | **CONFIRMED** — DDL lines cited |
| `admin_audit_logs` | `backend/migrations/000001_canonical_schema.up.sql:643-651` | `id`, `actor_id`, `action_type`, `target_type`, `target_id`, `metadata jsonb`, `created_at`; index actor/action/target/time `:2750-2753`. Dipakai untuk audit transisi admin. | **CONFIRMED** — DDL dan index lines cited |
| `outbox` | `backend/migrations/000001_canonical_schema.up.sql:1409-1423` | Event outbox dengan `aggregate_type`, `aggregate_id`, `event_type`, `payload jsonb`, `status`, `retry_count`, `idempotency_key`, `dead_letter_at`; digunakan untuk event `withdrawal.*` dan `seller.verification.*`. | **CONFIRMED** — DDL lines cited |
| `payout_whitelist_audit_logs` | `backend/migrations/000001_canonical_schema.up.sql:1524-1535` | `id`, `seller_id`, `action`, `actor_id`, `reason`, `source`, `metadata`, `created_at`; repository append/list (`backend/internal/finance/infrastructure/repository/whitelist_audit_repository.go:60-124`); index `:2902-2903`. | **CONFIRMED** — DDL dan repository lines cited |
| `platform_configs` | `backend/migrations/000001_canonical_schema.up.sql:1536-1542`; seed `:3483` | Key `seller_withdrawal_fee_rupiah` di-seed `5000` (`:3483`); getter `ConfigService.GetSellerWithdrawalFee` membaca numeric dan panic jika negatif (`backend/internal/platform/config/application/config_service.go:34-37, 79-91`); key dikelola admin config (`platform_config_handler.go`). | **CONFIRMED** — migration/seed dan getter lines cited |

### 4.2 Enum terkait

| Enum | Nilai | Label & bukti |
|---|---|---|
| `bank_account_status_enum` | `pending_review`, `approved`, `rejected`, `deleted` | **CONFIRMED** — `000001_canonical_schema.up.sql:35-40` |
| `withdrawal_status_enum` | `REQUESTED`, `PROCESSING`, `SUBMITTED`, `SETTLING`, `SETTLED`, `FAILED_RETRYABLE`, `FAILED_FINAL`, `PILOT_BLOCKED`, `COMPLETED`, `FAILED`, `SUBMISSION_UNCERTAIN`, `AWAITING_APPROVAL` | **CONFIRMED** — `000001_canonical_schema.up.sql:343-356` |
| `document_type_enum` / `seller_verification_status_enum` (dependency KYC) | KTP/selfie; 8 status KYC | **CONFIRMED** — `000001_canonical_schema.up.sql:97-100, 280-291`; tidak diubah oleh domain bank/withdraw |

### 4.3 Writer dan reader aktual

| Data | Writer yang ditemukan | Reader yang ditemukan | Label & bukti |
|---|---|---|---|
| `bank_accounts` | Hanya `BankAccountRepository` (`bank_account_repository.go:23-45, 140-222, 224-293, 333-371`) melalui `BankAccountService`; reset dari KYC memanggil service (`verification_document_service.go:35-40, 270-281`; `dependencies.go:2452-2453`). Pencarian statis non-test tidak menemukan SQL INSERT/UPDATE/DELETE `bank_accounts` di luar package `finance/bankaccount`. | `BankAccountRepository` untuk list/get/default/delete; `AdminVerificationHandler.GetDetail` via `BankAccountsReader` (`admin_verification_handler.go:41-46, 225-248`); admin bank queue join `user_verifications`/`user_profiles` (`bank_account_repository.go:373-417`); route/API dan client mobile/admin. | **CONFIRMED** — files/lines cited; tidak ada writer non-finance pada pencarian statis |
| `withdrawals` | Hanya `WithdrawRepository` (`withdraw_repository.go:204-261, 336-381, 527-1064, 1194-1236`) yang dipanggil oleh `WithdrawService`, `WithdrawService.RecoverWithdrawal`, `PayoutWorker`, `WebhookHandler` (file worker memakai `*WithdrawRepository`). Pencarian statis non-test tidak menemukan SQL INSERT/UPDATE/DELETE `withdrawals` di luar file repository ini. | `WithdrawRepository`; `WorkStatusStore.BatchWithdrawalStatus` (`interaction/notification/infrastructure/repository/work_status_projection.go:186-211`); `MonitoringService.checkWithdrawalStuck` (`monitoring/monitoring_service.go:183-192`); `ReconciliationWorkerV2.checkWithdrawalConsistency` (`worker/reconciliation_worker_v2.go:768-819`); `verifier.LoadSnapshot` membaca withdrawals (`finance/verifier/verifier.go:1476` disebut dari grep; snapshot loader); admin finance/reconciliation handlers membaca melalui repository/service; worker `PayoutReconciliationService`/monitoring/alert. | **CONFIRMED** — file/lines cited; tidak ada writer non-finance pada pencarian statis |
| `financial_accounts`, `ledger_transactions`, `ledger_entries` | `LedgerRepository.CreateTransaction` (`ledger_repository.go:122-235`) + `GetOrCreateUserAccount` (`:481-517`) + `SystemAccountBootstrap` insert (`system_account_bootstrap.go:179-...`). Penulisan saldo/ledger: `FinanceService` lewat `postLedger` (`finance_service.go:71-102`), **namun** `PayoutWorker.markSubmissionFailed` dan `WebhookHandler` juga memanggil `LedgerRepository.CreateTransaction` langsung (`payout_worker.go:837-843`; `webhook_handler.go:364-373, 542-551`). | `LedgerRepository`; `FinanceService` read (`GetSellerWithdrawable`, `GetSellerEarningsSnapshot`); `admin_finance_handler.go` ListLedger/GetSummary; `MonitoringService`/`ReconciliationWorkerV2`/`TotalMoneyInvariantChecker`/`WithdrawalAnomalyRule`; `platform/admin` membaca `SELLER_PAYABLE` (`admin_repository_impl.go:240-268`); promotion services membaca `financial_accounts`/`ledger_transactions` (di luar scope audit ini, hanya terlihat di grep). | **CONFIRMED** — file/lines cited; **INTERPRETATION** bahwa ada lebih dari satu jalur writer ledger di dalam domain finance (FinanceService vs worker/webhook memanggil repository langsung) |
| `admin_audit_logs` | `audit.AdminAuditLogger.LogTx` dari `BankAccountService` (`bank_account_service.go:404-435`), `WithdrawService` (`withdraw_service.go:624-635, 739-750, 860-872`), `WithdrawService.RecoverWithdrawal` (`withdraw_recovery.go:232-248`), `AdminPayoutHandler`/`AdminBankAccountHandler` juga `LogSafe` mirror (`admin_payout_handler.go:308-316` dll.). | Admin audit UI/endpoint (di luar scope); tidak ada query direct di domain bank/withdraw selain writer audit. | **CONFIRMED** — file/lines cited |
| `outbox` | `OutboxRepository.InsertEvent` dari KYC, bank/withdraw service/worker/webhook (`withdraw_service.go:448-459, 639-649, 755-766, 874-891`; `webhook_handler.go:396-419, 575-594`; `verification_document_service.go:284-293`; `verification_service.go:813-831`). | Notification worker (`notification_worker.go:574-586, 986-989`), work inbox projection (`admin_work_projection.go:144`). | **CONFIRMED** — file/lines cited |

### 4.4 Data sensitif, snapshot, dan retensi

| Aspek | Fakta | Label & bukti |
|---|---|---|
| Nomor rekening di database | `bank_accounts.account_number` dan `withdrawals.account_number_snapshot` bertipe `text`; tidak ada enkripsi/hash/masking pada kolom. `withdrawal_fee` dan snapshot lain juga plaintext. | **CONFIRMED** — DDL `:749, 2401`; `withdraw_repository.go:228-261` menulis snapshot mentah; `account_number.go` mendokumentasikan bahwa storage/snapshot tetap unmasked (`internal/platform/masking/account_number.go:10-18, 24-47`) |
| Masking di API read | `BankAccountHandler.toBankAccountResponse` memakai `masking.MaskAccountNumber` (`bank_account_handler.go:100-113`); admin queue memakai masking (`admin_bank_account_handler.go:90-105`); admin verification detail memakai masking (`admin_verification_handler.go:235-244`); withdrawal detail/history memakai masking (`admin_payout_handler.go:1159`; `withdrawal_handler_unified.go:303-313`). | **CONFIRMED** — file/lines cited |
| Data pemilik rekening | `account_holder_name` dan `full_name` KYC ditampilkan side-by-side ke admin untuk perbandingan manual; backend tidak membandingkan string secara otomatis saat approve bank account (hanya cek KYC `approved`). | **CONFIRMED** — `admin_verification_handler.go:225-248`; `admin_verification_handler.go` UI instructions `apps/admin/src/pages/UserVerificationsPage.tsx:238-243, 292-301`; `bank_account_service.go:341-350` hanya memanggil `IsUserVerifiedTx` |
| Snapshot withdrawal | Saat request, `CreateWithIdempotency` menyalin `bank.BankName`, `BankCode`, `AccountNumber`, `AccountHolderName` ke kolom snapshot; tidak ada update snapshot setelahnya. `bank_account_id` tetap tersimpan sebagai referensi. | **CONFIRMED** — `withdraw_service.go:402-438`; `withdraw_repository.go:228-261`; komentar `000001:2415-2416` |
| Penghapusan bank account | Aplikasi hanya soft delete: `status='deleted'`, `is_default=false`, `deleted_at=now()` (`bank_account_repository.go:281-287`), setelah cek active withdrawal `REQUESTED`/`PROCESSING` untuk seller (`:264-279`). Tidak ada method hard delete bank account di source non-test. | **CONFIRMED** — `bank_account_repository.go:224-293` |
| Penghapusan user & retensi | User deletion di aplikasi adalah soft delete (`UPDATE users SET deleted_at=NOW() ...`, `identity/user/infrastructure/repository/user_repository_impl.go:573-575`) bukan hard delete; karena itu cascade FK `bank_accounts.user_id → users ON DELETE CASCADE` belum tentu terpicu oleh alur aplikasi. `withdrawals` tidak punya delete method dan FK composite ke `bank_accounts` `ON DELETE RESTRICT`. Tidak ditemukan worker retensi/cleanup untuk `bank_accounts` atau `withdrawals` dalam pencarian statis. | **CONFIRMED** untuk source delete method/query; **UNVERIFIED** untuk perilaku hard delete di live DB/di luar aplikasi; **INTERPRETATION** bahwa data bank/withdrawal tetap tersimpan setelah user soft delete |

---

## 5. Bank Account Lifecycle

### 5.1 Registrasi dan penyimpanan

1. **Route dan gate:** `POST /api/v1/bank-accounts` berada pada grup dengan `RequireActiveAccount` lalu `RequireSellerIdentityMiddleware` (`routes_core.go:692-701`). Middleware seller identity memakai `RoleChecker.IsSeller`, yang mengecek keberadaan row `seller_subscriptions` (aktif atau expired) (`backend/internal/identity/auth/role_checker_db.go:250-270`; `middleware/role_middleware.go:122-150`). **CONFIRMED** — path/lines cited.
2. **Request body:** `CreateBankAccountRequest` mewajibkan `bank_name`, `bank_code`, `account_number`, `account_holder_name`; `is_default` opsional boolean (`bank_account_handler.go:57-64`). Actor ID diambil dari auth context, `seller_id` body tidak ada/diabaikan (`:119-147`). **CONFIRMED** — `bank_account_handler.go:57-64, 119-147`.
3. **Entity dan validasi:** `NewBankAccount` hanya menolak nil UUID dan string kosong; tidak melakukan trim, validasi digit/panjang account number, validasi kode bank terhadap daftar provider, atau pengecekan duplikat nomor rekening (`bank_account.go:40-79`). **CONFIRMED** — `bank_account.go:40-79`.
4. **Persistensi dan default:** `CreateBankAccount` menyimpan entity dengan `status='pending_review'`; bila `input.IsDefault` true, ia memanggil `SetDefaultBankAccount` dalam transaksi yang sama, lalu membaca ulang akun (`bank_account_service.go:120-161`; `bank_account_repository.go:23-45`). Partial unique index DB memastikan maksimal satu default aktif per user (`000001_canonical_schema.up.sql:2769`). **CONFIRMED** — lines cited. Mobile selalu mengirim `is_default: false` (`add_bank_account_dialog.dart:217-224`), walau API menerima `is_default: true`.
5. **Tidak ada validasi eksternal:** tidak ditemukan pemanggilan API bank/provider untuk validasi nama pemilik atau nomor rekening pada create; validasi bank code baru dilakukan di `ValidatePayoutRequest` saat payout worker memanggil provider (lihat §11). **CONFIRMED** secara statis — `bank_account_service.go:120-161` tidak memanggil provider; `midtrans_payout_gateway.go:508-550` validasi hanya saat submit payout.
6. **Tidak ada endpoint edit:** route bank hanya create/list/get/set-default/delete (`routes_core.go:692-701`; `bank_account_handler.go:19-334`); mobile mencatat “No PUT/update route” (`i_bank_account_repository.dart:14-22`; `bank_account_repository_impl.dart:7-13`). **CONFIRMED** — lines cited.

### 5.2 Lifecycle status

| Transisi/aksi | Implementasi aktual | Label & bukti |
|---|---|---|
| Baru → `pending_review` | Constructor `NewBankAccount` selalu `pending_review`; insert DB default juga `pending_review` (`bank_account.go:66-78`; `000001:752`). | **CONFIRMED** |
| `pending_review → approved` | Admin `ApproveBankAccount`: lock row `GetByIDForUpdate`, cek account milik `userID`, cek bukan self-review, cek status masih `pending_review`, cek `verificationChecker.IsUserVerifiedTx` true, `UpdateStatusWithCheck(pending_review → approved)`, audit `bank_account_approved` (`bank_account_service.go:315-361`; `bank_account_repository.go:333-350`). | **CONFIRMED** |
| `pending_review → rejected` | Admin `RejectBankAccount`: guard sama kecuali tanpa cek KYC; reason opsional; CAS `pending_review → rejected`; audit `bank_account_rejected` (`bank_account_service.go:365-402`). | **CONFIRMED** |
| `approved → pending_review` | Hanya lewat `ResetApprovedBankAccountsForUserTx` saat KYC resubmission mengubah trimmed `full_name`; update semua row `status='approved'` milik user (`bank_account_repository.go:352-371`; `verification_document_service.go:262-281`). | **CONFIRMED** |
| status aktif mana pun → `deleted` | `SoftDeleteBankAccount` hanya menolak jika status sudah `deleted` atau ada withdrawal seller berstatus `REQUESTED`/`PROCESSING`; lalu set `deleted`, `deleted_at`, `is_default=false` (`bank_account_repository.go:224-293`). Tidak ada guard status approved/rejected/pending selain itu. | **CONFIRMED** |
| `deleted` → status lain | Tidak ditemukan route/service restore; `GetActiveByID`/list/filter mengabaikan `deleted_at IS NOT NULL`; reset KYC hanya menyentuh `status='approved'` sehingga tidak memulihkan deleted. | **CONFIRMED** — `bank_account_repository.go:61-71, 105-138, 352-371`; `bank_account_handler.go:267-308` |

### 5.3 Kepemilikan, perubahan, dan validasi pemilik

- **Ownership aplikasi:** `GetBankAccount`, `SetDefaultBankAccount`, `DeleteBankAccount` memeriksa `bank_account.user_id == sellerID` (actor auth) (`bank_account_service.go:167-181, 252-258`; `bank_account_repository.go:239-254`). Admin approve/reject juga memeriksa `account.UserID != userID` path lalu mengembalikan not found (`bank_account_service.go:325-337, 376-388`). **CONFIRMED** — lines cited.
- **Pemilik legal/KYC:** akun bank terikat pada `user_id` (`users.id`), bukan snapshot identitas; tidak ada kolom `kyc_full_name`/legal name di `bank_accounts` (`000001:744-756`). Kecocokan nama pemilik dilakukan manual oleh admin pada UI; backend approval tidak membandingkan `account_holder_name` dengan `user_verifications.full_name` (`bank_account_service.go:315-361`; `admin_verification_handler.go:235-248`; admin UI `UserVerificationsPage.tsx:238-243, 292-301`). **CONFIRMED** — lines cited; **INTERPRETATION** bahwa validasi pemilik bersifat manual/operasional, bukan penegakan backend.
- **Perubahan rekening:** tidak ada update in-place. Perubahan dilakukan via membuat akun baru (`pending_review`) lalu soft delete akun lama (`add_bank_account_dialog.dart:12-16`; `bank_account_handler.go:57-64, 267-308`). Akun `rejected` tidak bisa diubah/diedit; harus membuat akun baru. **CONFIRMED** — lines cited; **INTERPRETATION** dari tidak adanya update endpoint.
- **Default selection:** `SetDefaultBankAccount` dan `canSetPrimaryBankAccount` tidak memeriksa `status`, hanya ownership/non-deleted/not-already-default (`bank_account_service.go:243-269`; `bank_account_handler.go:85-98`; `bank_account_repository.go:140-222`). `SetDefaultBankAccount` mereset default lama dan menyetel target secara atomik di dalam transaksi; unique partial index menjaga satu default. **CONFIRMED** — lines cited.
- **Delete menghapus default:** soft delete menyetel `is_default=false` dan tidak memilih akun lain sebagai default otomatis (`bank_account_repository.go:281-287`). Setelah itu withdrawal tanpa default gagal `ErrNoDefaultBankAccount` (`withdraw_service.go:402-408`). **CONFIRMED** — lines cited.
- **Delete guard:** query menghitung semua withdrawals seller berstatus `REQUESTED`/`PROCESSING`, bukan hanya withdrawal yang menunjuk akun tersebut (`bank_account_repository.go:264-279`); status in-flight lain (`AWAITING_APPROVAL`, `SUBMITTED`, `SETTLING`, `SUBMISSION_UNCERTAIN`, `FAILED_RETRYABLE`, `PILOT_BLOCKED`) tidak memblokir delete. **CONFIRMED** — SQL `WHERE seller_id=$1 AND status IN ('REQUESTED','PROCESSING')` lines cited.

### 5.4 Admin review

- **Queue:** `GET /api/v1/admin/bank-accounts/pending` menampilkan `bank_accounts` `deleted_at IS NULL AND status='pending_review'`, di-join dengan `user_verifications.full_name`, `user_verifications.status`, `user_profiles.username` (`bank_account_repository.go:373-417`); response DTO memasking `account_number` (`admin_bank_account_handler.go:44-57, 90-105`). **CONFIRMED** — lines cited.
- **Detail:** admin verification detail memuat `bank_accounts` milik user melalui `ListActiveAccountsBySeller` (fail-open, hanya akun non-deleted) dan menampilkan `bank_name`, `bank_code`, `account_number` masked, `account_holder_name`, `is_default`, `status` (`admin_verification_handler.go:225-248, 282-289`; `verification_dtos.go:199-215`). **CONFIRMED** — lines cited.
- **Approve/reject:** route memakai capability `seller.verification.review` (`routes_core.go:862-873`). Service menolak self-review dan menolak approve bila KYC bukan approved (`bank_account_service.go:296-361`); reject tidak memeriksa KYC (`:365-402`). Alasan reject opsional (`admin_bank_account_handler.go:59-61, 144-151`) dan UI bank reject tidak mengirim alasan (`UserVerificationsPage.tsx:121-129`). Tidak ada outbox/notification event untuk hasil review bank account; hanya audit log (`bank_account_service.go:404-435`; pencarian event tidak menemukan event bank account di notification worker). **CONFIRMED** — lines cited.
- **Tidak ada auto-approval atau verifikasi provider:** pencarian statis tidak menemukan pemanggilan provider/validasi rekening eksternal di `BankAccountService` atau handler; keputusan approve sepenuhnya manual setelah capability+KYC check. **CONFIRMED** secara statis — files cited.

### 5.5 Dampak KYC/legal name dan rekening pada withdrawal

- **KYC name change reset:** `VerificationDocumentService.driveUserLifecycleSubmitTx` membandingkan `strings.TrimSpace(v.FullName) != fullName`; bila berubah, wajib `bankAccountResetter` tersedia (jika nil → fail closed) dan memanggil `ResetApprovedBankAccountsForUserTx` dalam transaksi yang sama (`verification_document_service.go:248-282`). Reset hanya menyentuh `status='approved'` milik user (`bank_account_repository.go:352-371`). **CONFIRMED** — lines cited.
- **Kapan reset terjadi:** hanya pada resubmission KYC dari state yang diizinkan (`not_submitted`, `rejected`, `needs_resubmission`), karena `v.Submit()` memakai state map (`verification_document_service.go:238-269`; `user_verification.go:26-35, 112-124`). Tidak ada reset pada downgrade KYC (`suspended`/`revoked`/`under_investigation`) dan tidak ada reset pada submit pertama (`v == nil` branch `:253-261`). **CONFIRMED** — lines cited.
- **Dampak ke withdrawal yang sudah ada:** snapshot rekening di `withdrawals` tidak diubah oleh reset KYC; `ResetApprovedBankAccountsForUserTx` hanya meng-update `bank_accounts` (`bank_account_repository.go:352-371`). Approval withdrawal memvalidasi ulang `bank_account_id` yang ditunjuk: harus milik seller, tidak deleted, dan status `approved` (`withdraw_service.go:548-599`). Jika akun sudah di-reset ke `pending_review`, approval gagal `ErrWithdrawalBankAccountNotApproved`; withdrawal yang sudah `PROCESSING`/di tahap payout tidak memeriksa ulang status bank/KYC di worker (`payout_worker.go` tidak memanggil checker; §11). **CONFIRMED** — lines cited.

---

## 6. Withdrawal Lifecycle

### 6.1 Status dan transition guard yang terlihat

Status dan `IsFinal()`: `withdraw_repository.go:12-72`. Status final hanya `SETTLED`, `COMPLETED`, `FAILED`, `FAILED_FINAL`; `PILOT_BLOCKED`, `FAILED_RETRYABLE`, `SUBMISSION_UNCERTAIN`, `AWAITING_APPROVAL` bukan final. Peta `CanTransitionTo` mencantumkan transisi (`:79-147`) tetapi tidak dipanggil oleh service/repository di source non-test; transisi aktual dijaga oleh pemeriksaan status di service + `WHERE status = ...` pada SQL update/claim, serta guard khusus (misalnya `MarkSettled`/`MarkFailed`/`UpdateForSubmission`). **CONFIRMED** — lines cited; **CONFIRMED** statis bahwa tidak ada pemanggil `CanTransitionTo` non-test.

### 6.2 Request withdrawal

**Urutan aktual (CONFIRMED — `withdraw_service.go:305-479`, `withdrawal_handler_unified.go:70-225`):**

1. Route `POST /api/v1/withdraw` memakai `RequireActiveAccount` (termasuk cek email verified) (`routes_core.go:742-751`; `middleware/active_account_middleware.go:23-49`). Handler mengambil `user_id` dari context; body `amount` wajib integer minimal 1 (`withdrawal_handler_unified.go:50-53, 70-114`).
2. Service menolak amount di luar `[10_000, 50_000_000]` (`withdraw_service.go:39-45, 318-324`).
3. Di luar transaksi: `accountStatusChecker.EnsureActive` memastikan user aktif/tidak deleted (`:326-333`); `roleChecker.IsSeller` memastikan ada `seller_subscriptions` row (`:335-347`; `role_checker_db.go:250-270`). Error seller identity → `ErrSellerIdentityRequired`; bukan verified → `ErrSellerNotVerified`.
4. Di dalam `db.WithTx` (`:350-473`):
   - Fee diambil dari `GetSellerWithdrawalFee` (config `seller_withdrawal_fee_rupiah`) (`:351-355`; `config_service.go:79-91`).
   - `ValidateWithdrawalFee(input.Amount, feeAmount)` dijalankan sebelum pengecekan saldo/bank/insert; fee invalid membatalkan request sebelum row/reservasi (`:356-366`; `withdrawal_fee.go:62-93`).
   - Cek KYC `verificationService.IsUserVerifiedTx` (hanya `user_verifications.status == approved`) (`:368-376`; `verification_service.go:589-604`; `user_verification.go:232-241`).
   - `AssertSellerWithdrawalAllowed` mengambil/membuat akun `SELLER_PAYABLE` dan mengunci `financial_accounts.balance` `FOR UPDATE`, membandingkan amount dengan balance; melebihi ceiling → `ErrWithdrawalBlockedByWithdrawableBalance` (`:378-385`; `finance_service.go:1115-1156`).
   - Cek single in-flight: `GetActiveBySellerID` mencari withdrawal status non-final untuk seller; jika ada → `ErrWithdrawalPendingExists` dengan ID/status existing (`:387-400`; `withdraw_repository.go:431-481`).
   - `bankAccountRepo.GetDefaultBySeller` mengunci akun default `FOR UPDATE`; jika tidak ada → `ErrNoDefaultBankAccount`; jika status bukan `approved` → `ErrBankAccountNotApproved` (`:402-418`; `bank_account_repository.go:73-103`).
   - Insert `withdrawals` via `CreateWithIdempotency`: status `REQUESTED`, `idempotency_key = withdrawal_request_<withdrawalID>`, snapshot `bank_name_snapshot`, `bank_code_snapshot`, `account_number_snapshot`, `account_holder_snapshot` (`:420-438`; `withdraw_repository.go:228-261`).
   - Ledger reserve: `RecordWithdrawalRequest` memposting DR `SELLER_PAYABLE` / CR `WITHDRAWAL_PENDING` dengan idempotency `withdrawal_request_<id>` (`:440-445`; `finance_service.go:1158-1229`).
   - Outbox `withdrawal.requested` di-insert dalam tx; **error insert diabaikan** dengan `_ =` (`:447-459`).
5. Response 201: `withdrawal_id`, `status=REQUESTED`, `amount`, `fee_amount`, `net_payout_amount = amount - fee`, `total_debit_amount = amount` (`withdrawal_handler_unified.go:217-224`).

**Idempotency/concurrency request:** tidak ada idempotency key dari client; server membuat satu ID/acak dan single-in-flight guard mencegah dua row non-final untuk seller yang sama (`withdraw_service.go:300-304, 387-400`; `withdraw_repository.go:443-481`). Unique index `withdrawals.idempotency_key` tetap ada untuk key unik per row (`000001:3033`). Lock `SELLER_PAYABLE` + lock default bank ada dalam tx yang sama, tetapi cek KYC adalah SELECT biasa tanpa `FOR UPDATE` (`verification_service.go:591-604`; `user_verification_repository.go:26-59`) — race dengan perubahan KYC dibahas §8. **CONFIRMED** untuk alur/idempotency; **INTERPRETATION** untuk implikasi race.

**Mapping error handler:** `ErrSellerNotVerified`/`ErrSellerIdentityRequired` → 403; `ErrWithdrawalPendingExists` → 409; `ErrNoDefaultBankAccount` → 400; `ErrBankAccountNotApproved` → 422 `BANK_ACCOUNT_NOT_APPROVED`; `ErrWithdrawalAmountOutOfRange`/`ErrWithdrawalBlockedByWithdrawableBalance`/`WithdrawalFeeError` → 400; error lain → 500 (`withdrawal_handler_unified.go:116-207`). **CONFIRMED**.

### 6.3 Approval dan rejection

| Tahap | Perilaku aktual | Label & bukti |
|---|---|---|
| Capability | `POST /admin/payouts/withdrawals/:id/approve` dan `/reject` di-gate middleware `finance.withdraw.review` (`routes_core.go:1167-1173, 1183-1189`), handler juga mengecek `actor.HasCapability("finance.withdraw.review")` (`admin_payout_handler.go:440-453, 835-848`), service cek capability kecuali `auth.IsSystemCaller` (`withdraw_service.go:506-517, 683-694`). | **CONFIRMED** |
| Approve `REQUESTED → PROCESSING` | Lock withdrawal `FOR UPDATE`; wajib status `REQUESTED`; re-check KYC `IsUserVerifiedTx`; lock linked `bank_account_id` dan wajib ownership seller, `DeletedAt == nil`, status `approved`; ledger `RecordWithdrawalCommit` `WITHDRAWAL_PENDING → WITHDRAWAL_COMMITTED`; update status `REQUESTED → PROCESSING` dengan compare-and-set; audit `withdraw_approved`; outbox `withdrawal.approved` (error insert diabaikan) (`withdraw_service.go:523-652`; `withdraw_repository.go:646-672` tidak dipakai untuk approve; status update `:361-381`). | **CONFIRMED** |
| Reject `REQUESTED → FAILED` | Lock withdrawal; bila `REQUESTED` pakai `RecordWithdrawalReject` (`WITHDRAWAL_PENDING → SELLER_PAYABLE`); bila `PROCESSING` pakai `RecordWithdrawalRestore` (`WITHDRAWAL_COMMITTED → SELLER_PAYABLE`); update status ke `FAILED` (tanpa compare-and-set eksplisit di SQL, tetapi row sudah di-lock); audit `withdraw_rejected`; outbox `withdrawal.rejected` (error diabaikan) (`withdraw_service.go:700-769`). Service tidak memeriksa `ExternalReferenceID` sebelum reject `PROCESSING`. | **CONFIRMED** |
| Self-approval/review | Tidak ditemukan pengecekan `actorID == sellerID` di `ApproveWithdraw`/`RejectWithdraw` maupun handler admin payout; berbeda dari review KYC/bank account yang melarang self-review (`withdraw_service.go:501-653, 678-770`; bandingkan `bank_account_service.go:335-337, 386-388`). | **CONFIRMED** — ketiadaan guard pada file/baris yang diperiksa |

### 6.4 Manual completion (`MarkProcessed`)

- Endpoint `POST /admin/payouts/withdrawals/:id/mark-processed`, capability `finance.withdraw.review` (`routes_core.go:1191-1198`).
- Handler meminta body opsional `reference_code` tetapi service `MarkProcessed` tidak menerima/menyimpan `reference_code` (`admin_payout_handler.go:155-158, 957-962`; `withdraw_service.go:796-895`).
- Service: lock withdrawal; status wajib `PROCESSING`; `ExternalReferenceID` wajib kosong (kalau sudah diset → tolak karena payout sudah terkirim ke gateway); `RecordWithdrawalComplete` memposting jurnal settlement `WITHDRAWAL_COMMITTED (DR gross) / PLATFORM_BANK (CR net) / PLATFORM_REVENUE (CR fee)` dengan key `withdrawal_complete_<id>`; update status `PROCESSING → COMPLETED` dengan CAS; audit `withdraw_processed`; outbox `withdrawal.completed` wajib sukses (error insert me-rollback transaksi) (`withdraw_service.go:796-895`; `finance_service.go:1440-1517`). **CONFIRMED** — lines cited.
- Route comment menyebut `PROCESSING -> SETTLED` (`routes_core.go:1191`), tetapi implementasi aktual menetapkan `COMPLETED` (`withdraw_service.go:841-848`; response handler `admin_payout_handler.go:986-990`). **CONFIRMED** — ketidaksesuaian komentar vs perilaku source.

### 6.5 Payout worker, retry, dan concurrency

| Langkah | Perilaku aktual | Label & bukti |
|---|---|---|
| Polling | `PayoutWorker` berjalan hanya bila `PAYOUT_ENABLE_WORKER=true` (`dependencies.go:2206-2243`); loop langsung menjalankan `processPendingWithdrawals` dan `processRetryableWithdrawals`, lalu tiap `pollInterval` default 30 detik (`payout_worker.go:20-28, 355-437`). | **CONFIRMED** |
| Eligible submission | `GetEligibleForSubmission` memilih `status='PROCESSING'` dengan `FOR UPDATE OF w` dalam transaksi `findEligibleWithdrawals`; mengisi `external_reference_id` bila kosong (`EnsureExternalReference`, format `WD_<id>_<unix>`), lalu commit (`withdraw_repository.go:537-584`; `payout_worker.go:440-475`; `withdraw_repository.go:849-884`). | **CONFIRMED** |
| Pilot mode | Jika `enablePilotMode` true dan seller tidak ada di whitelist, `markPilotBlocked` mengubah `PROCESSING → PILOT_BLOCKED` (`MarkPilotBlocked`, SQL hanya dari `PROCESSING`) dan worker berhenti untuk row itu tanpa ledger move; `UnblockPilotBlocked` ada di repository tetapi tidak ditemukan pemanggil non-test (`payout_worker.go:497-522, 932-945`; `withdraw_repository.go:1020-1064`). | **CONFIRMED** — repository method ada; pencarian statis tidak menemukan pemanggil `UnblockPilotBlocked` |
| Validasi fee sebelum claim | `ValidateWithdrawalFee(amount, feeAmount)` dijalankan; jika invalid, worker log error dan return tanpa claim/HTTP; row tetap non-final (`payout_worker.go:533-555`). | **CONFIRMED** |
| Request provider | Request dibangun dari snapshot withdrawal: `Amount = netPayoutAmount` (amount - fee), `Currency=IDR`, `BankCode=BankCodeSnapshot`, `BankName=BankNameSnapshot`, `AccountNumber=AccountNumberSnapshot`, `AccountHolder=AccountHolderSnapshot`, `Note=payoutNote(withdrawalID)` (≤17 char deterministik), metadata `withdrawal_id`/`seller_id` (`payout_worker.go:557-571, 742-750`). Worker tidak mengirim email/phone metadata. | **CONFIRMED** |
| At-most-once claim | `ClaimSubmission` atomik `UPDATE ... SET status='SUBMISSION_UNCERTAIN', external_reference_id=... WHERE id=$5 AND status IN ('PROCESSING','FAILED_RETRYABLE')`; hanya pemenang yang memanggil `gateway.SubmitPayout` (`payout_worker.go:573-603, 868-889`; `withdraw_repository.go:674-707`). | **CONFIRMED** |
| Error ambiguous | `AmbiguousSubmissionError` → `markSubmissionUncertain` (status `SUBMISSION_UNCERTAIN`, tanpa ledger; dana tetap di `WITHDRAWAL_COMMITTED`) (`payout_worker.go:603-617, 900-930`). | **CONFIRMED** |
| Error sebelum kirim | Error non-ambiguous → `markSubmissionFailed(retryable)`; jika resp nil → uncertain; jika resp `FAILED`+`ErrorTypeRetryable` → `FAILED_RETRYABLE`; `FAILED`/`REJECTED` permanen → return dana `WITHDRAWAL_COMMITTED → SELLER_PAYABLE` dengan key `withdrawal_gateway_restore_<id>` lalu `FAILED_FINAL`; status `UNKNOWN`/tak dikenal → `SUBMISSION_UNCERTAIN` (`payout_worker.go:604-711, 782-866`). | **CONFIRMED** |
| Success response | `resp.IsSuccess()` true untuk `SUCCESS` atau `PENDING`; worker `UpdateForSubmission` `PROCESSING/SUBMISSION_UNCERTAIN/AWAITING_APPROVAL → SUBMITTED`, menyimpan `gateway_reference_no`/response/submitted_at dan mereset retry count; belum ada ledger settlement di tahap ini (`payout_worker.go:75-114, 665-673, 752-779`; `withdraw_repository.go:646-672`). | **CONFIRMED** |
| Queued Iris | `QUEUED` dengan `reference_no` → `AWAITING_APPROVAL` tanpa ledger; tanpa reference → `SUBMISSION_UNCERTAIN` (`payout_worker.go:645-662, 713-740`; `withdraw_repository.go:709-738`). | **CONFIRMED** |
| Retry | Hanya `FAILED_RETRYABLE`, `retry_count < 5`, backoff SQL 0/2/4/8/16/32 detik; retry sukses mereset retry count; operator recovery `retry` mereset count dan mengubah status ke `PROCESSING` (`withdraw_repository.go:1137-1236`; `withdraw_recovery.go:191-211`). | **CONFIRMED** |
| `markSubmissionSuccess` / update races | `UpdateForSubmission` tidak memeriksa `RowsAffected`; `markSubmissionFailed` meng-increment retry count sebelum lock/cek terminal (`payout_worker.go:754-779, 782-814`; `withdraw_repository.go:646-672`). | **CONFIRMED** — perilaku kode; dampak runtime **UNVERIFIED** |

### 6.6 Webhook, reconcile, dan operator recovery

- **Webhook (CONFIRMED — `payout_webhook_handler.go:138-296`; `webhook_handler.go:105-602`):**
  - `POST /webhooks/payout` tanpa auth; `midtrans_payout` memverifikasi `Iris-Signature` = hex SHA512(payload + merchant key), sandbox/internal memverifikasi `X-Webhook-Signature: sha256=<HMAC-SHA256>`; payload dibatasi 1 MB (`payout_webhook_handler.go:20-25, 138-215`; `payout_signature.go:10-36`; `sandbox_gateway.go:233-271`).
  - `HandleCallback` mencari withdrawal berdasarkan `external_reference_id` atau `gateway_reference_no`; jika status sudah final → `ErrDuplicateCallback`; status callback: `QUEUED→AWAITING_APPROVAL` dari `PROCESSING`/`SUBMISSION_UNCERTAIN` (atau duplicate), `APPROVED→SUBMITTED` dari `AWAITING_APPROVAL`/`SUBMISSION_UNCERTAIN`, `PENDING→SETTLING`, `SUCCESS→SETTLED` dengan jurnal `withdraw_settle_<id>`, `FAILED/REJECTED→FAILED_FINAL` dengan restore `WITHDRAWAL_COMMITTED → SELLER_PAYABLE` dengan key `withdrawal_gateway_restore_<id>` (`webhook_handler.go:105-166, 173-248, 268-422, 427-469, 488-602`).
  - Success callback memvalidasi fee snapshot; jika invalid, menulis marker `SETTLEMENT_BLOCKED_INVALID_FEE` ke `failure_reason` tanpa mengubah status/posting ledger, dan handler mengembalikan HTTP 200 warning (`webhook_handler.go:299-333`; `withdraw_repository.go:934-969`; `payout_webhook_handler.go:258-272`).
  - Success/failed callback meng-insert outbox `withdrawal.completed`/`withdrawal.failed` dalam tx dan rollback jika gagal (`webhook_handler.go:396-419, 575-594`). Handler mengembalikan 200 untuk duplicate/invalid transition (`payout_webhook_handler.go:222-251`).
- **Reconciliation (CONFIRMED — `payout_reconciliation.go:140-314, 320-490`):** kandidat `AWAITING_APPROVAL`/`SUBMITTED`/`SETTLING`/`SUBMISSION_UNCERTAIN` yang `submitted_at > 0`, `gateway_reference_no != ''`, umur ≥10 menit (`GetReconciliationCandidates` `withdraw_repository.go:1300-1350`); query provider di luar tx, mapping status, `WebhookHandler.HandleCallback` di dalam tx; status unknown tidak transisi; fee-error → `settlement_blocked` tanpa refleksi di status.
- **Operator recovery (CONFIRMED — `withdraw_recovery.go:52-257`; `admin_payout_handler.go:655-821`):** `refund` hanya `FAILED_RETRYABLE` → restore `WITHDRAWAL_COMMITTED → SELLER_PAYABLE` dan status `FAILED`; `retry` hanya `FAILED_RETRYABLE` → reset retry count, status `PROCESSING`; `attach_reference` hanya `SUBMISSION_UNCERTAIN` → isi `gateway_reference_no` tanpa ubah status; `verify_provider` di-intercept handler, memanggil `PayoutReconciliationService.ResolveUncertainSubmission` (`payout_submission_resolution.go:73-143`). Semua diaudit `withdraw_recovered`; tidak ada outbox event untuk recovery (`withdraw_recovery.go:232-248`; pencarian event `withdrawal.*` hanya 5 tipe).
- **Approve Iris (CONFIRMED — `admin_payout_handler.go:532-636`):** hanya untuk status `AWAITING_APPROVAL` dengan `gateway_reference_no`; memanggil `PayoutApprover.ApprovePayout`; gagal/ambigu → HTTP 502 tanpa refund dan status tetap; sukses → CAS `AWAITING_APPROVAL → SUBMITTED` + audit. `SetPayoutApprover` hanya dipanggil bila gateway implement `PayoutApprover` (`dependencies.go:2406-2408`); `MidtransPayoutGateway` mengimplementasikannya, sandbox/mock tidak (static interface assertion). **CONFIRMED** — code/interface lines cited.

### 6.7 Status lifecycle yang terlihat aktual (ringkasan)

| Status | Makna/alur sumber | Terminal? | Label & bukti |
|---|---|---|---|
| `REQUESTED` | Dibuat request; dana di `WITHDRAWAL_PENDING`; menunggu admin | Tidak | **CONFIRMED** — `withdraw_service.go:420-459`; `withdraw_repository.go:66-72` |
| `PROCESSING` | Admin approve; dana pindah ke `WITHDRAWAL_COMMITTED`; siap manual/worker | Tidak | **CONFIRMED** — `withdraw_service.go:481-653`; `withdraw_repository.go:66-72` |
| `PILOT_BLOCKED` | Worker menolak karena seller di luar pilot whitelist; dana tetap `COMMITTED`; tidak ada tombol/route unblock yang ditemukan | Tidak (`IsFinal` false) | **CONFIRMED** — `payout_worker.go:497-522, 935-945`; `withdraw_repository.go:67-72, 1020-1064`; admin UI `FINAL_STATUSES` di `WithdrawalDetailModal.tsx:74-77` |
| `SUBMISSION_UNCERTAIN` | Claim sebelum HTTP; hasil tidak definitif; dana tetap `COMMITTED`; tidak di-retry otomatis | Tidak | **CONFIRMED** — `payout_worker.go:573-617, 900-930`; `withdraw_repository.go:43-56, 67-72` |
| `AWAITING_APPROVAL` | Iris membuat payout queued dengan `reference_no`, menunggu approver; dana tetap `COMMITTED` | Tidak | **CONFIRMED** — `payout_worker.go:645-662, 713-740`; `withdraw_repository.go:57-63` |
| `SUBMITTED` | Respons gateway sukses/pending diterima atau provider approval; menunggu settlement webhook | Tidak | **CONFIRMED** — `payout_worker.go:752-779`; `webhook_handler.go:214-248` |
| `SETTLING` | Provider pending/processed notification | Tidak | **CONFIRMED** — `webhook_handler.go:427-469`; `withdraw_repository.go:971-993` |
| `SETTLED` | Gateway success; jurnal settlement diposting | Ya | **CONFIRMED** — `webhook_handler.go:268-422`; `withdraw_repository.go:66-72` |
| `COMPLETED` | Admin manual completion; jurnal settlement diposting | Ya | **CONFIRMED** — `withdraw_service.go:796-895`; `withdraw_repository.go:66-72` |
| `FAILED` | Admin reject (REQUESTED/PROCESSING) atau recovery refund; dana kembali ke `SELLER_PAYABLE` | Ya | **CONFIRMED** — `withdraw_service.go:655-770`; `withdraw_recovery.go:158-189`; `withdraw_repository.go:67-72` |
| `FAILED_RETRYABLE` | Gateway rejection retryable; dana masih `COMMITTED`; retry worker/recovery | Tidak | **CONFIRMED** — `payout_worker.go:675-683, 782-799`; `withdraw_repository.go:75-77` |
| `FAILED_FINAL` | Gateway reject/permanent failure; dana dikembalikan ke seller; terminal | Ya | **CONFIRMED** — `payout_worker.go:685-694, 816-855`; `webhook_handler.go:488-602`; `withdraw_repository.go:67-72` |

---

## 7. Ledger dan Money Movement Interaction

### 7.1 Akun dan invariant yang terlihat

- **Akun sistem/user:** `SELLER_PAYABLE` (user), `WITHDRAWAL_PENDING` (system), `WITHDRAWAL_COMMITTED` (system), `PLATFORM_BANK` (system asset), `PLATFORM_REVENUE` (system revenue), `GATEWAY_CLEARING`/`BANK_SETTLEMENT`/`BUYER_REFUNDABLE` juga ada (`account_types.go:53-79`; `system_account_bootstrap.go:88-116`). **CONFIRMED** — lines cited.
- **Bootstrap float:** akun `PLATFORM_BANK` dan `BANK_SETTLEMENT` diberi saldo awal Rp 9.000.000.000.000.000 saat pertama dibuat (`system_account_bootstrap.go:47-116, 121-191`). **CONFIRMED** — lines cited.
- **Double-entry dan idempotency:** `LedgerRepository.CreateTransaction` memaksa Σ entry = 0 (panic jika tidak), mengunci akun terurut, update `financial_accounts.balance`, insert `ledger_entries`, dan memakai `ledger_transactions.idempotency_key` unik; key yang sama dengan payload berbeda mengembalikan `IdempotencyConflictError` (`ledger_repository.go:52-241, 279-389`; DDL check `:1205-1207`, unique `:2523-2526`). **CONFIRMED** — lines cited.
- **Account balance constraint:** `financial_accounts.balance >= 0` (`000001:1130`), sehingga posting yang membuat saldo negatif ditolak database. **CONFIRMED** — DDL; runtime enforcement **UNVERIFIED**.

### 7.2 Alur dana withdrawal per tahap

| Tahap | Jurnal aktual (ekonomi) | Idempotency key | Kode/ref | Label & bukti |
|---|---|---|---|---|
| Request | DR `SELLER_PAYABLE` (kurangi kewajiban) / CR `WITHDRAWAL_PENDING` (tambah reservasi) sebesar `amount` penuh | `withdrawal_request_<withdrawalID>` | `finance_service.go:1158-1229`; `withdraw_service.go:440-445` | **CONFIRMED** |
| Commit/approval | DR `WITHDRAWAL_PENDING` / CR `WITHDRAWAL_COMMITTED` sebesar `amount` | `withdrawal_commit_<withdrawalID>` | `finance_service.go:1231-1303`; `withdraw_service.go:601-605` | **CONFIRMED** |
| Reject `REQUESTED` | DR `WITHDRAWAL_PENDING` / CR `SELLER_PAYABLE` sebesar `amount` | `withdrawal_reject_<withdrawalID>` | `finance_service.go:1305-1375`; `withdraw_service.go:710-713` | **CONFIRMED** |
| Reject/restore `PROCESSING` | DR `WITHDRAWAL_COMMITTED` / CR `SELLER_PAYABLE` sebesar `amount` | `withdrawal_restore_<withdrawalID>` | `finance_service.go:1377-1438`; `withdraw_service.go:714-717` | **CONFIRMED** |
| Manual completion | DR `WITHDRAWAL_COMMITTED` gross / CR `PLATFORM_BANK` net / CR `PLATFORM_REVENUE` fee | `withdrawal_complete_<withdrawalID>` | `finance_service.go:1440-1517`; `withdrawal_fee.go:95-137` | **CONFIRMED** |
| Gateway success | DR `WITHDRAWAL_COMMITTED` gross / CR `PLATFORM_BANK` net / CR `PLATFORM_REVENUE` fee | `withdraw_settle_<withdrawalID>` | `webhook_handler.go:268-422` | **CONFIRMED** |
| Gateway/worker permanent failure/restore | DR `WITHDRAWAL_COMMITTED` / CR `SELLER_PAYABLE` sebesar `amount` penuh | `withdrawal_gateway_restore_<withdrawalID>` | `payout_worker.go:823-851`; `webhook_handler.go:512-571`; `withdraw_recovery.go:170-189` memakai `withdrawal_restore_<id>` lewat `RecordWithdrawalRestore` | **CONFIRMED** |
| Retry `FAILED_RETRYABLE` | Tidak ada posting ledger; dana tetap di `WITHDRAWAL_COMMITTED` | — | `payout_worker.go:675-683`; `withdraw_recovery.go:191-211` | **CONFIRMED** |
| Attach provider reference | Tidak ada posting ledger; status tetap `SUBMISSION_UNCERTAIN` | — | `withdraw_recovery.go:213-230` | **CONFIRMED** |
| Pilot blocked | Tidak ada posting ledger; dana tetap di `WITHDRAWAL_COMMITTED` (karena sebelumnya sudah commit) | — | `payout_worker.go:497-522`; `withdraw_service.go:601-605` | **CONFIRMED** |

**MONEY MODEL yang tertulis di source:** request mereservasi full `amount`; fee dipotong dari amount saat settlement (`net = amount - fee`), fee menjadi revenue; min/max request Rp10.000/Rp50.000.000; net minimum Rp10.000 (`withdraw_service.go:35-45, 276-299`; `withdrawal_fee.go:7-16, 62-93`; mobile menyalin limits `withdrawal.dart:119-137`). Status ini adalah perilaku source yang ditemukan, bukan pernyataan bahwa aturan bisnis tersebut sudah disetujui Owner.

### 7.3 Locking, isolasi, dan jalur ledger di luar service

- **Request lock:** dalam tx yang sama mengunci `SELLER_PAYABLE` `FOR UPDATE` (`AssertSellerWithdrawalAllowed`, `finance_service.go:1128-1140`) lalu mengunci default bank `FOR UPDATE` (`bank_account_repository.go:73-103`), dan insert withdrawal/ledger; urutan lock ini tercatat di komentar `withdraw_service.go:153-155` dan `:551-552`. **CONFIRMED** — lines cited.
- **Approval lock:** lock `withdrawals` row `FOR UPDATE` (`withdraw_repository.go:302-334`), lalu lock linked bank `FOR UPDATE` (`bank_account_repository.go:305-331`), lalu ledger `CreateTransaction` mengunci `financial_accounts` terurut (`ledger_repository.go:145-151`). **CONFIRMED** — lines cited.
- **Worker lock:** `GetEligibleForSubmission` `FOR UPDATE OF w`, tetapi lock dilepas saat transaksi `findEligibleWithdrawals` selesai (`payout_worker.go:444-475`); proteksi utama adalah `ClaimSubmission` compare-and-set atomik di tx terpisah (`withdraw_repository.go:674-707`; `payout_worker.go:573-603`). **CONFIRMED** — lines cited.
- **Direct ledger writes di luar `FinanceService`:** `PayoutWorker.markSubmissionFailed` memanggil `w.ledgerRepo.CreateTransaction(... "WITHDRAWAL_FAIL_RETURN" ...)` langsung (`payout_worker.go:823-843`), dan `WebhookHandler.handleSuccessCallback`/`handleFailedCallback` memanggil `h.ledgerRepo.CreateTransaction(...)` langsung (`webhook_handler.go:364-373, 542-551`). Ini bertentangan dengan komentar kontrak di `finance_service.go:23-35` yang menyatakan FinanceService adalah satu-satunya pintu operasi ledger dan domain lain tidak boleh memanggil `ledgerRepo.CreateTransaction` langsung. **CONFIRMED** — source lines; **INTERPRETATION** bahwa ada dua lapis authority/implementasi ledger di dalam domain finance.
- **Tidak ada ledger entry pada state uncertain/awaiting/pilot/retry:** sudah dicek di `payout_worker.go` dan `webhook_handler.go`; hanya status/row update. **CONFIRMED** secara statis untuk file tersebut.

### 7.4 Consistency dan rekonsiliasi yang terlihat

- **Outbox atomicity tidak seragam:** request/approve/reject memakai `_ = s.outboxRepo.InsertEvent(...)` sehingga error insert event diabaikan (`withdraw_service.go:447-459, 639-649, 755-766`); manual completion dan webhook success/failed memeriksa error dan me-rollback (`withdraw_service.go:874-891`; `webhook_handler.go:396-419, 575-594`). **CONFIRMED** — lines cited.
- **Tidak ada event outbox untuk transisi worker** (`PILOT_BLOCKED`, `FAILED_RETRYABLE`, `FAILED_FINAL` dari worker, `AWAITING_APPROVAL`, `SUBMISSION_UNCERTAIN`, `SUBMITTED`, `SETTLING`, `SETTLED` langsung dari webhook? webhook success emits `withdrawal.completed`; failed emits `withdrawal.failed`, tetapi worker markSubmissionFailed tidak emit) dan **tidak ada event untuk recovery operator**; event yang dikonsumsi notification worker hanya lima tipe (`notification_worker.go:574-586, 986-989`; `notification_worker_finance.go:13-225`). **CONFIRMED** secara statis — `payout_worker.go` tidak memiliki `InsertEvent`; `withdraw_recovery.go` hanya audit.
- **ReconciliationWorkerV2 mismatch:** `checkWithdrawalConsistency` menjumlahkan `amount` untuk `REQUESTED` **dan** `PROCESSING` lalu membandingkannya dengan saldo `WITHDRAWAL_PENDING` (`reconciliation_worker_v2.go:768-819`), sementara alur approve memindahkan dana `PROCESSING` ke `WITHDRAWAL_COMMITTED` (`finance_service.go:1231-1303`; `withdraw_service.go:601-605`). Ini adalah ketidaksesuaian definisi expected balance pada source; apakah worker ini aktif di runtime **UNVERIFIED**; efek alert runtime **UNVERIFIED**. **CONFIRMED** untuk mismatch source; **INTERPRETATION** bahwa PROCESSING yang sudah commit akan dihitung sebagai selisih terhadap `WITHDRAWAL_PENDING`.
- **Read-only verifier/monitor:** `AdminFinanceHandler.RunVerifier` memanggil `verifier.LoadSnapshot` + `Verify` (read-only, `admin_finance_handler.go:347-405`; `routes_core.go:1223-1227`); `WithdrawalMonitoringWorker` hanya scan/log (`withdrawal_monitoring_worker.go:63-73, 237-244`); `MonitoringService.checkWithdrawalStuck` query read-only (`monitoring_service.go:183-234`); `TotalMoneyInvariantChecker` mendeteksi drift tanpa auto-fix (`total_money_invariant_checker.go:43-60`). **CONFIRMED** — lines cited; hasil eksekusi runtime **UNVERIFIED**.
- **Reversal setelah settlement:** tidak ditemukan method finance untuk membalik withdrawal yang sudah `SETTLED`/`COMPLETED`; yang tersedia hanya restore untuk `FAILED_RETRYABLE`/failure/pre-settlement dan reject `REQUESTED`/`PROCESSING` (`finance_service.go:1305-1517`; `withdraw_recovery.go:129-230`; `withdraw_repository.go:67-72`). **CONFIRMED** secara statis untuk file yang diperiksa; mungkin ada jalur lain di luar scope audit ini **UNVERIFIED**.

---

## 8. KYC Interaction

### 8.1 Apakah withdrawal membutuhkan KYC approved dan kapan diperiksa?

| Titik pemeriksaan | Fakta | Label & bukti |
|---|---|---|
| Request withdrawal | Ya. `RequestWithdrawal` memanggil `verificationService.IsUserVerifiedTx` di dalam tx; false → `ErrSellerNotVerified`; true hanya jika `user_verifications.status == approved`. | **CONFIRMED** — `withdraw_service.go:368-376`; `verification_service.go:589-604`; `user_verification.go:232-241` |
| Approval withdrawal | Ya. `ApproveWithdraw` memanggil ulang `IsUserVerifiedTx`; perubahan KYC setelah request (mis. suspend/revoke) membuat approval gagal. | **CONFIRMED** — `withdraw_service.go:535-546` |
| Payout worker submission | Tidak ditemukan pemeriksaan KYC di `PayoutWorker.submitWithdrawal` maupun fungsi pendukung worker (`payout_worker.go:497-711` tidak memanggil `IsUserVerifiedTx`/verification checker). | **CONFIRMED** secara statis untuk file worker yang diperiksa |
| Webhook / reconciliation / manual completion | Tidak ditemukan pemeriksaan KYC di `WebhookHandler.HandleCallback` (`webhook_handler.go:105-602`), `PayoutReconciliationService.ReconcilePayout` (`payout_reconciliation.go:230-314`), `MarkProcessed` (`withdraw_service.go:796-895`), atau `RecoverWithdrawal` (`withdraw_recovery.go:110-257`). | **CONFIRMED** secara statis untuk file yang diperiksa |
| Bank account approval | Ya; `ApproveBankAccount` memanggil `IsUserVerifiedTx`; bila tidak approved → `ErrBankKYCNotApproved` 409. Bank account creation tidak memeriksa KYC. | **CONFIRMED** — `bank_account_service.go:338-350`; `admin_bank_account_handler.go:191-195`; `bank_account_service.go:120-161` |
| Mobile preflight | Dialog withdrawal memeriksa `userVerificationNotifierProvider.isVerified` (status approved) sebelum menampilkan form; ini UI preflight, server tetap memeriksa ulang. | **CONFIRMED** — `withdraw_dialog.dart:21-28, 156-159`; `account_status` tidak relevan |

### 8.2 Apa yang terjadi bila KYC berubah setelah withdrawal dibuat?

- **Saat masih `REQUESTED`:** approval gagal bila status KYC bukan `approved` (`withdraw_service.go:535-546`); admin harus reject (dana kembali) atau menunggu restore KYC. **CONFIRMED** — lines cited; **INTERPRETATION** bahwa dana tetap berada di `WITHDRAWAL_PENDING` selama tidak di-reject/approve.
- **Saat sudah `PROCESSING` atau setelah lolos approval:** worker submit tidak memeriksa KYC; dana sudah di `WITHDRAWAL_COMMITTED`; payout tetap dapat dikirim ke provider. Webhook/reconciliation juga tidak memeriksa KYC. **CONFIRMED** secara statis untuk worker/webhook/reconcile; **INTERPRETATION** bahwa downgrade KYC setelah approval tidak membatalkan payout yang sudah committed/in-flight.
- **Jika KYC di-suspend/revoke/under_investigation:** transisi KYC hanya mengubah `user_verifications` (`verification_service.go:409-537`); tidak ada pemanggilan reset bank account di service tersebut. Rekening `approved` tetap `approved`; request/approval withdrawal baru tetap terblokir oleh cek KYC. **CONFIRMED** — `verification_service.go:409-537` tidak memanggil resetter; resetter hanya di `verification_document_service.go:262-281`; `bank_account_repository.go:352-371` hanya memanggil reset dari jalur itu.
- **Jika nama legal berubah:** hanya terjadi lewat submit/resubmit KYC dari state yang diizinkan (`not_submitted`, `rejected`, `needs_resubmission`; `verification_document_service.go:238-269`; `user_verification.go:26-35`). Jika trimmed full name berbeda, dalam tx yang sama semua bank account `approved` user di-reset ke `pending_review`; jika resetter belum di-wire, submit gagal fail-closed (`verification_document_service.go:262-281`; `dependencies.go:2452-2453`). **CONFIRMED**.
- **Dampak ke withdrawal yang sudah ada:** snapshot rekening tidak di-reset; withdrawal `REQUESTED` yang menunjuk akun yang di-reset akan gagal saat approval karena revalidasi status akun (`withdraw_service.go:548-599`); withdrawal yang sudah `PROCESSING`/lebih lanjut tetap memiliki snapshot dan tidak diubah oleh reset (`withdraw_repository.go:149-192`; `withdraw_service.go:420-438`). **CONFIRMED** untuk alur kode; **INTERPRETATION** untuk konsekuensi terhadap payout berjalan.
- **Tidak ada perbandingan nama otomatis:** `ApproveBankAccount` hanya cek KYC approved, bukan kesamaan `account_holder_name` dengan `full_name`; admin UI meminta perbandingan manual. **CONFIRMED** — `bank_account_service.go:341-350`; `UserVerificationsPage.tsx:238-243, 292-301`.

### 8.3 Race condition KYC, rekening, dan withdrawal

**Fakta lock/read yang relevan (CONFIRMED):**

- `VerificationService.IsUserVerifiedTx` memanggil `repo.GetByUserID` yang SQL-nya `SELECT ... FROM user_verifications WHERE user_id=$1` **tanpa `FOR UPDATE`** (`verification_service.go:591-603`; `user_verification_repository.go:24-59`).
- Perubahan KYC (submit/resubmit, approve, reject, resubmission, suspend, revoke, investigate, restore) memakai `GetForUpdate` → `SELECT ... FOR UPDATE` (`user_verification_repository.go:61-97`; `verification_document_service.go:248-282`; `verification_service.go:252-576`).
- Reset bank account oleh KYC terjadi dalam tx submit setelah lock `user_verifications`, dengan `UPDATE bank_accounts SET status='pending_review' WHERE user_id=$1 AND status='approved'` (`verification_document_service.go:262-281`; `bank_account_repository.go:352-371`).
- Request withdrawal mengunci `SELLER_PAYABLE` lalu default bank account; tidak mengunci row `user_verifications` (`withdraw_service.go:350-418`; `finance_service.go:1128-1140`; `bank_account_repository.go:73-103`).
- Approval withdrawal mengunci row `withdrawals`, lalu linked bank account; tidak mengunci row `user_verifications` (`withdraw_service.go:523-599`).
- Approve/reject KYC memakai `GetForUpdate` dan update status KYC, tetapi tidak menyentuh `bank_accounts` (`verification_service.go:237-537`).

**INTERPRETATION (bukan bukti runtime):**

- Karena pengecekan KYC tidak mengunci row `user_verifications`, secara teori KYC dapat berubah setelah `IsUserVerifiedTx` membaca `approved` tetapi sebelum tx withdrawal commit. Untuk request, perubahan KYC sebelum approval masih dapat ditangkap oleh re-check di `ApproveWithdraw`; tetapi perubahan KYC yang terjadi bersamaan dengan approval (approval membaca `approved`, lalu KYC downgrade commit sebelum approval commit) tidak diserialisasi oleh lock bersama.
- Reset rekening pada perubahan nama legal mengunci row `user_verifications` lalu meng-update `bank_accounts`; request/approval withdrawal mengunci `bank_accounts` pada urutan yang berbeda dan tidak menunggu lock `user_verifications`. Jika request mengambil lock bank/default lebih dulu, reset dapat menunggu; withdrawal dapat tercipta dengan snapshot lama, tetapi approval akan memvalidasi ulang status bank. Jika reset mengambil lock lebih dulu, request membaca bank `pending_review` dan ditolak. Perlu bukti runtime/test konkurensi untuk memastikan perilaku aktual; **UNVERIFIED** pada runtime.
- Tidak ditemukan bukti pemeliharaan urutan lock global yang mencegah semua race KYC↔bank↔withdrawal di source; komentar lock order hanya terdapat pada approval (`withdraw_service.go:548-552`).

---

## 9. API Surface

### 9.1 Endpoint user (authenticated `/api/v1`, active + email verified account)

Semua endpoint user berada di grup `v1` yang memakai `HiShumiAuthMiddleware`, `UserLookupMiddleware`, `ActorContextInject` (`routes_core.go:238-243`); bank routes menambah `RequireSellerIdentityMiddleware` (`routes_core.go:692-701`), withdraw routes hanya `RequireActiveAccount` (`routes_core.go:742-760`).

| Method & Path | Handler | Request | Response / error utama | Label & bukti |
|---|---|---|---|---|
| `POST /api/v1/bank-accounts` | `BankAccountHandler.CreateBankAccount` | JSON: `bank_name` (required), `bank_code` (required), `account_number` (required), `account_holder_name` (required), `is_default` (bool optional). `seller_id` body diabaikan; actor dari context. | 201 `BankAccountResponse`: `id`, `bank_name`, `bank_code`, `account_number` (masked), `account_holder_name`, `is_default`, `status`, `can_set_primary`, `created_at`, `updated_at`; 400 invalid body/DB/service error; 401/403 middleware. | **CONFIRMED** — `bank_account_handler.go:57-64, 72-113, 119-163` |
| `GET /api/v1/bank-accounts` | `ListBankAccounts` | none | 200 array `BankAccountResponse` milik actor, urut default lalu created desc; nomor rekening masked. | **CONFIRMED** — `bank_account_handler.go:165-194`; `bank_account_repository.go:105-138` |
| `GET /api/v1/bank-accounts/:id` | `GetBankAccount` | path UUID | 200 `BankAccountResponse`; 404 jika tidak ada/tidak dimiliki; 400 invalid UUID; 500 error. | **CONFIRMED** — `bank_account_handler.go:196-226` |
| `PATCH /api/v1/bank-accounts/:id/default` | `SetDefaultBankAccount` | path UUID | 204 No Content; 404 not found/not active; 400 lain; 500. Tidak ada body alasan/status. | **CONFIRMED** — `bank_account_handler.go:228-265` |
| `DELETE /api/v1/bank-accounts/:id` | `DeleteBankAccount` | path UUID | 204; 400 bila `already deleted` atau `active withdrawal`; 404 not found; 500. Soft delete; bukan hard delete. | **CONFIRMED** — `bank_account_handler.go:267-308`; `bank_account_repository.go:224-293` |
| `POST /api/v1/withdraw` | `WithdrawalHandlerUnified.RequestWithdraw` | JSON `{amount}` required min 1; service membatasi 10.000..50.000.000 integer Rupiah. | 201 `{withdrawal_id, status:"REQUESTED", amount, fee_amount, net_payout_amount, total_debit_amount}`; 403 `Seller must be verified`/`Withdrawal is only available to sellers`; 409 in-flight existing (message menyertakan ID/status); 400 no default bank/amount range/balance ceiling/invalid fee; 422 `BANK_ACCOUNT_NOT_APPROVED`; 500 error lain. | **CONFIRMED** — `withdrawal_handler_unified.go:50-53, 70-225`; `withdraw_service.go:35-45, 182-274, 305-479` |
| `GET /api/v1/withdraw/history` | `ListWithdrawals` | query `limit` (parse int; service clamp 1..100, default 20) dan `offset` (0-based; dikonversi ke page/pageSize). | 200 `{withdrawals:[{withdrawal_id, amount, fee_amount, net_payout_amount, total_debit_amount, status, reference_code?, requested_at, processed_at?, bank_name_snapshot?, bank_code_snapshot?, account_number_snapshot? masked, account_holder_snapshot?}], total, limit, offset}`. `reference_code` = `external_reference_id` atau null. | **CONFIRMED** — `withdrawal_handler_unified.go:227-324`; `withdraw_service.go:916-963`; `withdraw_repository.go:1390-1550` |
| `GET /api/v1/seller/earnings` (terkait UI withdrawal) | Seller handler memakai `FinanceService.GetSellerEarningsSnapshot` | seller identity, active account | `available_balance` = saldo `SELLER_PAYABLE`; `total_withdrawn` = sum amount withdrawal `SETTLED`/`COMPLETED`; `withdrawal_fee_amount` = config fee. | **CONFIRMED** — `routes_core.go:649-657`; `commerce/seller/delivery/http/seller_handler.go:1005-1067`; `finance_service.go:124-158`; `withdraw_repository.go:483-501` |

### 9.2 Endpoint admin (grup `/api/v1/admin`, active + admin role; capability per route)

| Method & Path | Handler | Capability | Catatan kontrak | Label & bukti |
|---|---|---|---|---|
| `GET /api/v1/admin/bank-accounts/pending` | `AdminBankAccountHandler.ListPending` | `seller.verification.review` | Query `page`/`page_size` (max 100); response `items` berisi `id,user_id,username,full_name,kyc_status,bank_name,bank_code,account_number` (masked),`account_holder_name,is_default,status,created_at`, plus `count/page/page_size/total_pages`. Hanya `deleted_at IS NULL AND status='pending_review'`. | **CONFIRMED** — `routes_core.go:862-867`; `admin_bank_account_handler.go:44-118`; `bank_account_repository.go:373-433` |
| `POST /api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/approve` | `AdminBankAccountHandler.Approve` | `seller.verification.review` | Body diabaikan/opsional; 200 `{bank_account_id,status:"approved"}`; 404,403 (capability/self-review),409 KYC/status,500. | **CONFIRMED** — `routes_core.go:868-870`; `admin_bank_account_handler.go:120-168, 170-208` |
| `POST .../bank-accounts/:bank_account_id/reject` | `AdminBankAccountHandler.Reject` | `seller.verification.review` | Body `reason` optional (diabaikan error bind); 200 status rejected; audit reason kosong bila tidak dikirim. | **CONFIRMED** — `admin_bank_account_handler.go:124-168`; `bank_account_service.go:365-402` |
| `GET /api/v1/admin/payouts/withdrawals` | `AdminPayoutHandler.ListWithdrawals` | `finance.withdraw.read` | Query `page`, `page_size` (default 20 max 100), `status`, `seller_id`, `sort_by`, `sort_order`, `stuck=true` (read-only stuck >30m); response envelope `{data:{withdrawals:[WithdrawalDetail]},meta:{page,per_page,total,total_pages}}`. `date_from`/`date_to` tidak dibaca handler. | **CONFIRMED** — `routes_core.go:1154-1158`; `admin_payout_handler.go:213-368` |
| `GET /api/v1/admin/payouts/withdrawals/:id` | `GetWithdrawalDetails` | `finance.withdraw.read` | Response `{withdrawal: WithdrawalDetail}`; 200/500 (tidak ada 404 eksplisit untuk not found; repository error menjadi 500). | **CONFIRMED** — `admin_payout_handler.go:374-426` |
| `POST .../:id/approve` | `ApproveWithdrawal` | `finance.withdraw.review` | Body `notes` optional; 200 status `PROCESSING`; 409 bank linked not approved; 400 status invalid; 403/500. | **CONFIRMED** — `routes_core.go:1167-1173`; `admin_payout_handler.go:440-518` |
| `POST .../:id/approve-iris` | `ApproveIrisPayout` | `finance.withdraw.review` | Body `otp` optional; 503 `IRIS_APPROVAL_NOT_CONFIGURED` bila approver nil; 409 bukan `AWAITING_APPROVAL`/tanpa ref; 502 approval failed; 200 status `SUBMITTED`/`already_advanced`. | **CONFIRMED** — `routes_core.go:1175-1181`; `admin_payout_handler.go:532-636` |
| `POST .../:id/reject` | `RejectWithdrawal` | `finance.withdraw.review` | Body `reason` required min 1 max 500; 200 status `FAILED`; 400 status invalid; 403/500. Service menerima status `REQUESTED`/`PROCESSING`. | **CONFIRMED** — `routes_core.go:1183-1189`; `admin_payout_handler.go:827-908`; `withdraw_service.go:678-770` |
| `POST .../:id/mark-processed` | `MarkWithdrawalProcessed` | `finance.withdraw.review` | Body `reference_code` optional tetapi tidak dipakai service; 200 status `COMPLETED`; 400 status invalid/external ref sudah ada; 403/500. | **CONFIRMED** — `routes_core.go:1191-1198`; `admin_payout_handler.go:914-991`; `withdraw_service.go:796-895` |
| `POST .../:id/recover` | `RecoverWithdrawal` | `finance.withdraw.review` | Body `{action: refund|retry|attach_reference|verify_provider, reason required 5..500, provider_reference_no?}`; response berbeda untuk action biasa vs verify_provider; 409 recovery not allowed; 400 invalid action/reason/ref; 503 provider verification not configured. | **CONFIRMED** — `routes_core.go:1200-1210`; `admin_payout_handler.go:124-147, 655-821`; `withdraw_recovery.go:52-257` |
| `GET /api/v1/admin/payouts/whitelist/audit` | `ListWhitelistAudit` | `finance.withdraw.read` | Query `seller_id`, `limit` default 50 max 200, `cursor` opaque; response `{audit_log,limit,has_more,next_cursor}`; 503 bila repo nil. | **CONFIRMED** — `routes_core.go:1241-1245`; `admin_payout_handler.go:1027-1116` |
| `GET /api/v1/admin/finance/ledger`, `POST /finance/verify`, `GET /finance/summary`, `GET /reconciliation*` | handler finance/reconciliation | `finance.withdraw.read` | Read-only visibility; bukan mutasi bank/withdrawal. | **CONFIRMED** — `routes_core.go:1217-1245, 1385-1398`; `admin_finance_handler.go:73-...`; `admin_reconciliation_handler.go:163-...` |
| `POST /webhooks/payout`, `GET /webhooks/payout/health` | `PayoutWebhookHandler` | no auth (signature verification) | Webhook provider; HMAC/Iris signature; health menampilkan mode/gateway/warnings. | **CONFIRMED** — `routes_core.go:84-92`; `payout_webhook_handler.go:138-345` |
| `POST /api/v1/admin/payouts/webhooks/test`, `/sign` | `PayoutWebhookHandler.MockWebhookTestHandler`, `GenerateTestSignature` | `finance.withdraw.review`, development only | Tidak dipasang bila bukan development. `GetWebhookStats` ada di handler tetapi tidak ditemukan route-nya di `routes_core.go`. | **CONFIRMED** — `routes_core.go:1247-1257`; `payout_webhook_handler.go:388-402, 444-...`

### 9.3 Perbedaan kontrak backend vs client yang terlihat

| Perbedaan | Fakta | Label & bukti |
|---|---|---|
| `net_payout_amount` tidak dikonsumsi admin | Backend mengirim `net_payout_amount` di `WithdrawalDetail` (`Amount - FeeAmount`), tetapi tipe admin `WithdrawalDetail` tidak memuat field ini; modal admin menampilkan `displayData.amount` sebagai “Jumlah diterima seller” dan “Gateway payout”, sementara `fee_amount` dan `total_debit_amount` terpisah. | **CONFIRMED** — `admin_payout_handler.go:161-185, 1148-1168`; `apps/admin/src/types/finance.ts:78-106`; `WithdrawalDetailModal.tsx:677-703` |
| `gateway_reference_id` vs `gateway_reference_no` | Backend mengisi `gateway_reference_id = w.ExternalReferenceID` dan `gateway_reference_no = w.GatewayReferenceNo`; modal admin menampilkan `gateway_reference_id` di bagian “Gateway Reference”, bukan `gateway_reference_no`. | **CONFIRMED** — `admin_payout_handler.go:1161-1164`; `WithdrawalDetailModal.tsx:820-825` |
| `seller_email` | DTO admin punya `SellerEmail` tetapi `withdrawalToDetail` tidak pernah mengisinya; repository `GetByID` tidak memilih email; modal memeriksa field tersebut. | **CONFIRMED** — `admin_payout_handler.go:187-197, 1148-1198`; `withdraw_repository.go:263-300`; `WithdrawalDetailModal.tsx:734-736` |
| `date_from`/`date_to` admin | Hook admin mengirim `date_from`/`date_to` ke endpoint list withdrawal, tetapi handler `ListWithdrawals` tidak membaca query tersebut. | **CONFIRMED** — `apps/admin/src/hooks/useWithdrawals.ts:29-40`; `admin_payout_handler.go:225-294` |
| `stuck=true` | Backend mendukung `stuck=true`; UI/hook admin tidak mengirim parameter tersebut. | **CONFIRMED** — `admin_payout_handler.go:234-238`; pencarian `stuck=true` di admin src tidak menemukan penggunaan non-test |
| status mobile | Enum `WithdrawalStatus` mobile memuat 11 status + `UNKNOWN`, tetapi tidak memuat `AWAITING_APPROVAL` dan `SUBMISSION_UNCERTAIN`; parser fallback ke `unknown`; UI menampilkan label Unknown. | **CONFIRMED** — `apps/mobile/lib/domains/user/preference/seller/domain/entities/withdrawal.dart:9-36`; `seller_earnings_screen.dart:1098-1141` |
| status admin work projection | `withdrawalCanonicalStatuses` di admin work projection tidak memuat `AWAITING_APPROVAL`; status tersebut akan diproyeksikan unavailable. | **CONFIRMED** — `interaction/notification/delivery/http/admin_work_projection.go:240-244` |
| bank reject reason | Service/endpoint menerima `reason` optional, tetapi UI admin bank reject memanggil `rejectBank(userId, bankAccountId)` tanpa argumen reason; tidak ada input alasan pada modal bank. | **CONFIRMED** — `UserVerificationsPage.tsx:121-129, 269-289`; `hooks/useUserVerifications.ts:247-255`; `admin_bank_account_handler.go:59-61, 144-151` |
| `GetWebhookStats` | Handler ada tetapi route tidak ditemukan di `routes_core.go`; tidak dipakai client admin. | **CONFIRMED** — `payout_webhook_handler.go:386-402`; `routes_core.go` search hanya `/payout/health`, test/sign |
| list response shape legacy | Tipe admin `WithdrawalsListResponse` mendeskripsikan shape flat `{withdrawals,total,limit,offset}`, sementara endpoint admin memakai envelope `{data,meta}` dan hook membaca envelope tersebut; tipe tersebut tampak tidak dipakai oleh hook list. | **CONFIRMED** — `apps/admin/src/types/finance.ts:65-73`; `useWithdrawals.ts:36-45`; `admin_payout_handler.go:318-325` |
| mobile withdraw history mapping | Ada dua jalur history di `seller_repository_impl.dart`: `getWithdrawalHistory` mengembalikan `WithdrawalRecord` dan memanggil datasource tanpa limit/offset, `getWithdrawHistory` mengembalikan `Withdrawal` dan meneruskan limit/offset. UI `withdrawalHistoryProvider` memakai `getWithdrawHistory`; `getWithdrawalHistory` tidak ditemukan pemanggil UI. | **CONFIRMED** — `seller_repository_impl.dart:112-165, 316-335`; `withdraw_notifier.dart:139-146`; `seller_repository.dart:49-54, 92-99` |

---

## 10. Mobile dan Admin Integration

### 10.1 Mobile (Flutter)

| Area | Perilaku aktual | Label & bukti |
|---|---|---|
| Route bank account | `RoutePaths.sellerBankAccounts = '/seller/bank-accounts'`; route workspace seller; halaman `BankAccountScreen`; kartu di `seller_earnings_screen` mengarah ke route tersebut. | **CONFIRMED** — `apps/mobile/lib/core/src/router/route_paths.dart:120-125`; `app_router.dart:450-457`; `seller_earnings_screen.dart:342-371` |
| Daftar/CRUD bank account | Repository memanggil `GET/POST/DELETE/PATCH /bank-accounts`; tidak ada update; `getPrimaryBankAccount` list lalu filter `isDefault`; error dipetakan generik ke `BankAccountFailure` (`loadFailed/saveFailed/deleteFailed/setPrimaryFailed`) tanpa membaca code backend. | **CONFIRMED** — `bank_account_repository_impl.dart:7-13, 21-129`; `i_bank_account_repository.dart:5-40` |
| Form tambah rekening | Dialog memilih dari daftar lokal 16 bank/e-wallet (`BCA`…`GOPAY`,`OVO`,`DANA`); input nomor rekening hanya digit, max 20, min validasi 8; nama pemilik min 3; selalu mengirim `isDefault:false`; data dikirim via `BankAccountEntity.toMap`. | **CONFIRMED** — `add_bank_account_dialog.dart:42-59, 94-132, 209-248`; `bank_account_entity.dart:105-114` |
| Tampilan status/kartu | `BankAccountStatus` memetakan empat status; kartu menampilkan badge status, nama bank, kode/nama akun, nomor rekening yang sudah dimasking backend, nama pemilik; tombol Set Primary hanya jika `canSetPrimary` dari backend; tombol delete selalu ada. | **CONFIRMED** — `bank_account_entity.dart:3-54, 90-103`; `bank_account_card_widget.dart:94-216` |
| Set primary/delete | `bank_account_screen.dart` memanggil repository; tidak ada input alasan atau pilihan default otomatis; sukses invalidasi provider stream. | **CONFIRMED** — `bank_account_screen.dart:148-209` |
| Withdrawal UI | `WithdrawDialog` menerima `availableBalance` dan `withdrawalFeeAmount` dari `SellerEarnings`; memeriksa KYC notifier approved; validasi min 10.000/max 50.000.000 dan amount ≤ available balance; fee ditampilkan, `net = enteredAmount - fee`, `totalDebit = enteredAmount`; memanggil `withdrawNotifier.requestWithdraw(amount)`. | **CONFIRMED** — `withdraw_dialog.dart:34-56, 86-159, 253-298`; `seller_earnings_screen.dart:187-266, 391-505` |
| Request withdrawal | `WithdrawNotifier` validasi `WithdrawRequest` (min/max sama) lalu repository `POST /withdraw` body `{amount}`; sukses menyimpan `withdrawalId/status/fee/totalDebit` dan reset setelah 3 detik; error classifier memakai substring string exception (`insufficient|balance`, `verified`, `bank_account_not_approved|not approved|belum disetujui`, `bank`, `minimum`, `maximum`); tidak mengirim idempotency key. | **CONFIRMED** — `withdraw_notifier.dart:22-71`; `seller_repository_impl.dart:259-314`; `seller_remote_datasource.dart:101-121` |
| History/status | Provider history memanggil `GET /withdraw/history` default limit 100 offset 0; mapping ke `Withdrawal`; status `unknown` untuk `AWAITING_APPROVAL`/`SUBMISSION_UNCERTAIN`; tile menampilkan status, gross amount, snapshot bank name/masked account number (kode UI memotong 4 karakter terakhir dari string snapshot). | **CONFIRMED** — `withdraw_notifier.dart:135-146`; `withdraw_mapper.dart:12-31`; `seller_earnings_screen.dart:975-1141`; `withdrawal.dart:8-36` |
| KYC integration | Halaman withdrawal memanggil `userVerificationNotifierProvider.ensureLoaded()` dan menolak dialog bila `verificationState.isVerified` false (status KYC approved); loading/error/unknown ditangani khusus di dialog verifikasi. | **CONFIRMED** — `withdraw_dialog.dart:71-76, 156-159, 559-590` |

**Catatan integrasi mobile (CONFIRMED):** daftar bank lokal mobile memuat kode `MEGA`, `PANIN`, `GOPAY`, `OVO`, `DANA` (`add_bank_account_dialog.dart:42-59`), sedangkan `MidtransBankCodes` di backend hanya memuat antara lain `bca`, `mandiri`, `bri`, `bni`, `cimb`, `permata`, `danamon`, `muamalat`, `syariah`, `bsi`, `jago`, `ocbc`, `btn` (`payout_client.go:858-874`). Backend `NewBankAccount` tidak memvalidasi bank code (`bank_account.go:40-79`), sehingga kombinasi ini lolos create tetapi dapat ditolak permanen oleh `ValidatePayoutRequest` saat worker payout memakai provider Midtrans (`midtrans_payout_gateway.go:508-550`). Dampak runtime/provider aktual **PARTIALLY CONFIRMED** (source path jelas; belum diuji).

### 10.2 Admin (React/Vite)

| Area | Perilaku aktual | Label & bukti |
|---|---|---|
| Route withdrawal | `/finance/withdrawals` dibungkus `RequireCapability cap="finance.withdraw.read"`; sidebar menampilkan menu Withdrawals dengan capability sama. | **CONFIRMED** — `apps/admin/src/App.tsx:84-90`; `components/layout/Sidebar.tsx:58-60` |
| List withdrawal | Hook memanggil `GET /api/v1/admin/payouts/withdrawals` dengan status/page/page_size/date_from/date_to; auto-refresh 30s; halaman default filter `REQUESTED`; tabel menampilkan ID, seller username/farm, bank name + masked account number, amount gross, status badge, requested at, tombol Review. | **CONFIRMED** — `useWithdrawals.ts:16-77`; `WithdrawalsPage.tsx:23-37, 39-294` |
| Detail & actions | Modal memanggil detail endpoint; cek capability `finance.withdraw.review`; action approve/reject/mark-processed/approve-iris/recover; `FINAL_STATUSES` mencakup `SETTLED, COMPLETED, FAILED, FAILED_FINAL, PILOT_BLOCKED`; mark-processed dicek `external_reference_id`; approve-iris hanya `AWAITING_APPROVAL`; recovery hanya `FAILED_RETRYABLE` (refund/retry) atau `SUBMISSION_UNCERTAIN` (attach/verify). | **CONFIRMED** — `WithdrawalDetailModal.tsx:52-207, 219-443, 476-486, 883-985` |
| Bank review UI | Halaman `UserVerificationsPage` route `/users/verifications` capability `seller.verification.review`; menampilkan queue pending bank accounts (username, KYC full name, bank name/code, masked account number, holder name, KYC status) dan modal detail user menampilkan KYC dokumen + `Registered Bank Accounts` (status, default, masked account number, KYC legal name vs account holder name). Tombol approve/reject hanya untuk `pending_review`; approve disabled bila `detail.status !== 'approved'`; sukses menutup modal dan refetch queue/detail. | **CONFIRMED** — `App.tsx:193-202`; `UserVerificationsPage.tsx:110-129, 238-307, 438-599, 686-694`; `hooks/useUserVerifications.ts:90-127`; `pages`/`api/sellers.ts:141-188` |
| Bank review contract | Admin UI meminta perbandingan manual nama KYC vs account holder; tidak ada input alasan reject bank; `rejectBank` tidak mengirim reason. `PendingBankAccountItem` menampilkan `account_number` dari backend yang sudah masked. | **CONFIRMED** — `UserVerificationsPage.tsx:241-243, 269-289, 557-575`; `useUserVerifications.ts:247-255`; `types/user-verification.ts:54-66` |
| Detail data mismatch | Modal modal withdrawal memakai `amount` sebagai “Jumlah diterima seller”/“Gateway payout”; tidak menampilkan `net_payout_amount`; tipe admin tidak mendefinisikan `net_payout_amount`; `seller_email` tidak pernah terisi; `gateway_reference_no` tidak ditampilkan di bagian Gateway Reference (memakai `gateway_reference_id`). | **CONFIRMED** — `WithdrawalDetailModal.tsx:677-703, 734-736, 820-825`; `types/finance.ts:78-106`; `admin_payout_handler.go:1148-1198` |
| Capability bank review vs withdrawal | Bank account review berada di halaman verifikasi memakai `seller.verification.review`; withdrawal memakai `finance.withdraw.read`/`finance.withdraw.review`. | **CONFIRMED** — `App.tsx:84-90, 193-202`; `routes_core.go:862-878, 1154-1210` |

### 10.3 Website (Next.js)

- Tidak ditemukan pemanggilan endpoint `/bank-accounts`, `/withdraw`, `/admin/payouts`, `/admin/bank-accounts`, atau field `is_kyc_verified` di `apps/web/src` pada pencarian statis (`apps/web/src` search). **CONFIRMED** — pencarian statis file `apps/web/src/**/*.ts,tsx`.
- Website hanya memuat copy kebijakan yang menyebut payout/verifikasi rekening: `apps/web/src/app/seller-policy/page.tsx:182-190` (bagian “9. Penyelesaian Transaksi dan Payout” menyatakan dana masuk saldo penjual, penarikan ke rekening terverifikasi/utama, ditinjau admin sebelum penyedia payout, penolakan mengembalikan dana) dan komentar implementasi di `:25-34`; privacy menyebut data rekening pembayaran di `apps/web/src/app/privacy/page.tsx:73` dan catatan retensi/penarikan di `:139`. Tidak ada API client atau integrasi XHR/fetch. **CONFIRMED** untuk tidak ada integrasi langsung di source website; rendering runtime copy **UNVERIFIED**.

---

## 11. External Provider dan Asynchronous Processing

### 11.1 Pemilihan dan validasi provider

- **Provider yang valid:** `config.PayoutConfig.GatewayProvider` bernilai `sandbox` atau `midtrans_payout`; validasi fail-fast di `ValidatePayoutGatewayProvider` (`config.go:896-945`), dipanggil sebelum safety check di `main.go:74-76`. **CONFIRMED** — lines cited.
- **Environment/production:** `PAYOUT_ENABLE_PRODUCTION` default false; production config mensyaratkan `PAYOUT_ENABLE_PRODUCTION=true` dan `MIDTRANS_IRIS_MERCHANT_KEY` untuk provider `midtrans_payout` atau `PAYOUT_SECRET_KEY` untuk sandbox (`config.go:826-839`). `MidtransPayoutGateway.SubmitPayout` secara eksplisit menolak semua submit non-simulasi saat `IsProduction` true dengan error “production payout not enabled” (`midtrans_payout_gateway.go:158-164`), sehingga pada source saat ini jalur production adapter terblokir kecuali `SimulateMode=true`; **CONFIRMED** dari source, kesesuaian dengan operasi production **UNVERIFIED**.
- **Iris readiness:** `MIDTRANS_IRIS_BANK_ACCOUNT_ID` tidak wajib startup tetapi bila kosong `SubmitPayout` fail-closed sebelum HTTP dan mengembalikan error retryable (`midtrans_payout_gateway.go:136-156`; `config.go:290-301, 1044-1049`); `ValidateIrisConfiguration` memeriksa operator key, merchant key, notification URL public HTTPS, account scheme aggregator/facilitator (`config.go:1040-1099`). `GetStatus` adapter menandai verifikasi status `unverified`, `experimental`, `safe_for_production=false`, dan warning bahwa status/signature production belum runtime-verified (`midtrans_payout_gateway.go:455-496`; `payout_webhook_handler.go:347-374`). **CONFIRMED** — lines cited; live provider behavior **UNVERIFIED**.
- **Pilot mode:** `PAYOUT_ENABLE_PILOT_MODE` default true; saat worker enabled dengan pilot mode dan whitelist kosong, startup `ValidatePayoutWorkerConfig` fatal (`config.go:467-470, 675-691`; `payout_worker.go:190-206`; `dependencies.go:2215-2218`). Seller di luar whitelist ditandai `PILOT_BLOCKED` oleh worker (`payout_worker.go:497-522`). **CONFIRMED** — lines cited.

### 11.2 Provider contract dan status mapping

- **Midtrans Iris endpoint:** sandbox base `https://app.sandbox.midtrans.com/iris/api/v1`; production base `https://app.midtrans.com/iris/api/v1` (komentar menyebut production base belum runtime-verified); `POST /payouts`, `POST /payouts/approve`, `GET /payouts/{reference_no}`; Basic Auth operator/approver key; request item `beneficiary_name`, `beneficiary_account`, `beneficiary_bank`, `amount` string IDR, `notes` ≤17 karakter, optional email/phone, **wajib** `bank_account_id` sumber dana platform (`payout_client.go:29-62, 150-214, 367-485`; `midtrans_payout_gateway.go:136-191`). **CONFIRMED** — lines cited; kontrak produksi/provider live **UNVERIFIED**.
- **Status canonical:** `queued`, `approved`, `rejected`, `processed`, `completed`, `failed`, `unknown`; normalisasi `pending→processed`, `success→completed` (`payout_status.go:14-75`). Mapping ke internal callback: `completed→SUCCESS`, `processed→PENDING`, `queued→QUEUED`, `approved→APPROVED`, `failed→FAILED`, `rejected→REJECTED`, lainnya `UNKNOWN` (`payout_status_mapping.go:5-27`). **CONFIRMED**.
- **Response mapping:** `PayoutResponse.MapToGatewayStatus`/`GetErrorType` di `payout_client.go:742-790`; `MidtransPayoutGateway.mapResponse` menetapkan `reference_no` sebagai `GatewayReferenceID`, status, error type; rejection selalu permanent (`midtrans_payout_gateway.go:270-318`). **CONFIRMED**.
- **Signature webhook:** `Iris-Signature` = hex SHA512(raw payload + `MIDTRANS_IRIS_MERCHANT_KEY`) dibanding constant time; sandbox/internal `X-Webhook-Signature` = `sha256=` HMAC SHA256 dengan `PAYOUT_SECRET_KEY` (`payout_signature.go:10-36`; `sandbox_gateway.go:216-271, 459-464`; `payout_webhook_handler.go:151-215`). **CONFIRMED** — lines cited.
- **Validasi request provider:** `ValidatePayoutRequest` mewajibkan `external_reference_id`, amount > 0, amount ≥ 10.000, note 1..17, bank code didukung `IsValidBankCode`, account number non-empty, account holder non-empty (`midtrans_payout_gateway.go:508-550`; `payout_client.go:886-896`). Tidak memeriksa nama pemilik terhadap KYC atau format nomor rekening. **CONFIRMED** — lines cited.
- **Klasifikasi error provider:** HTTP 401/403/404/405/413/415/422 dianggap definitive rejection; HTTP 429 retryable; 400/408/409/5xx/unknown dianggap ambiguous (request mungkin sudah membuat payout); transport error hanya DNS/dial yang pasti tidak terkirim, TLS/read/write dianggap ambiguous (`payout_client.go:402-449, 654-694`). **CONFIRMED** — lines cited.

### 11.3 Asynchronous flows dan scheduling

- **Payout worker async:** `PAYOUT_ENABLE_WORKER` default false; saat enabled, worker poll 30 detik, batch default 10 eligible dan 5 retry (`config.go:452-470`; `payout_worker.go:20-28, 355-437`; `dependencies.go:2206-2243`). **CONFIRMED**.
- **Reconciliation async:** `PAYOUT_ENABLE_RECONCILIATION` default false; interval default 10 menit; kandidat minimal 10 menit setelah submit dan hanya yang punya `gateway_reference_no` (`config.go:465-468`; `payout_reconciliation.go:18-23, 140-160`; `dependencies.go:2265-2281`). **CONFIRMED**.
- **Withdrawal monitoring:** worker dijalankan default true (`workerEnabled(..., true)`) interval 30 menit, threshold stuck 24 jam; scan `REQUESTED`/`PROCESSING` read-only (`dependencies.go:2010-2028`; `withdrawal_monitoring_worker.go:15-27, 63-73, 208-296`). **CONFIRMED**.
- **Outbox/notification async:** event `withdrawal.requested`/`approved`/`rejected`/`completed`/`failed` dikonsumsi notification worker; `withdrawal.requested` mengirim notifikasi seller + fanout admin pemegang `finance.withdraw.read` & `finance.withdraw.review` (audience `AdminWork`); event worker failure/recovery/uncertain/pilot tidak diproduksi (`notification_worker_finance.go:13-225`; `notification_worker.go:574-586, 986-989`; `audience.go:78`; `admin_work_projection.go:144, 240-244`). **CONFIRMED** — lines cited.
- **Admin work inbox projection:** membaca `withdrawals.status` batch (`work_status_projection.go:186-211`); status `AWAITING_APPROVAL` tidak ada di `withdrawalCanonicalStatuses` (`admin_work_projection.go:240-244`); `PILOT_BLOCKED`/`SUBMISSION_UNCERTAIN` ada di canonical statuses tetapi `withdrawalTerminalStatuses` hanya terminal empat status (`:236-243`). **CONFIRMED** — lines cited.
- **Read-only observability:** `AdminFinanceHandler.ListLedger/GetSummary/RunVerifier`, `AdminReconciliationHandler` GET, `WithdrawalMonitoringWorker`, `TotalMoneyInvariantWorker` (shadow mode) dan `ReconciliationWorkerV2` memakai query read-only; tidak ada auto-fix ledger from monitoring. **CONFIRMED** untuk source handler/worker; runtime mode/aktivasi **UNVERIFIED**.

---

## 12. Dependency dan Domain Boundary Saat Ini

### 12.1 Peta tanggung jawab aktual

| Area | Pemilik data/otoritas aktual | Fakta dan bukti | Label |
|---|---|---|---|
| Data dan lifecycle rekening bank | `finance/bankaccount` (`bank_accounts`; `BankAccountService`; `BankAccountRepository`) | Route user CRUD; status 4-state; admin review status + KYC prerequisite; reset dari KYC; tidak ada update/delete hard. `bank_account_service.go:120-435`; `bank_account_repository.go:14-478`; DDL `000001:744-756`. | **CONFIRMED** |
| Withdrawal lifecycle & snapshot | `finance` (`WithdrawService`, `WithdrawRepository`, `PayoutWorker`, `WebhookHandler`, `PayoutReconciliation*`) | `withdrawals` table + service state; snapshots immutable; worker/webhook/reconciliation transitions; ledger calls via canonical authority/ledger repo. `withdraw_service.go:276-963`; `withdraw_repository.go:12-192`; worker/webhook files cited. | **CONFIRMED** |
| Saldo dan ledger | `finance/application/FinanceService` + `finance/infrastructure/repository/LedgerRepository` (dan bootstrap) | `financial_accounts`, `ledger_transactions`, `ledger_entries`; `postLedger` choke point; tetapi worker/webhook juga memanggil `LedgerRepository.CreateTransaction` direct. `finance_service.go:23-102, 1115-1517`; `ledger_repository.go:52-241`; `payout_worker.go:823-843`; `webhook_handler.go:364-373, 542-551`. | **CONFIRMED** |
| Identitas legal/KYC | `governance/verification` (`user_verifications`, `verification_documents`, `verified_nik_bindings`) | `user_verifications.status == approved` adalah sumber `IsUserVerifiedTx`; `full_name` KYC; perubahan nama legal memicu reset bank account via interface; KYC admin detail membaca daftar rekening bank via `BankAccountsReader`. `verification_service.go:589-604`; `verification_document_service.go:35-40, 242-281`; `admin_verification_handler.go:41-46, 225-248`. | **CONFIRMED** |
| Admin capabilities | `platform/capability` + admin handler middleware | `seller.verification.review` meng-gate verifikasi KYC dan review bank account; `finance.withdraw.read` untuk lihat withdrawal/ledger/reconciliation/whitelist; `finance.withdraw.review` untuk approve/reject/mark/recover/approve-iris. `capability.go:43-47, 178-182`; `routes_core.go:862-878, 1154-1210`; `admin_payout_handler.go:440-453` dll. | **CONFIRMED** |
| Provider payout | `finance/worker` adapter + `pkg/midtrans` client | `PayoutGateway`/`PayoutApprover`; Midtrans Iris HTTP client; sandbox/mock simulation; webhook signature verification; production block. `midtrans_payout_gateway.go`; `payout_client.go`; `sandbox_gateway.go`; `payout_webhook_handler.go`. | **CONFIRMED** |
| Account lifecycle | `identity/user` + middleware | Route gate active/email/seller; `RequireActiveAccount` checks `users.account_status`/`deleted_at`; `IsSeller` checks `seller_subscriptions`; user delete is soft delete; tidak ada cascade aplikasi ke bank/withdraw. `active_account_middleware.go:23-49`; `role_checker_db.go:250-270`; `user_repository_impl.go:573-575`; DDL FK `000001:3113-3114, 3467-3468`. | **CONFIRMED** |
| KYC + Notification | `governance/verification` → `outbox` → `worker/notification_worker`; verification/bank admin audit | `seller.verification.*` events; `withdrawal.*` notifications; bank account review tidak punya event outbox; `admin_audit_logs` untuk KYC/bank/withdraw admin actions. `verification_service.go:813-831`; `withdraw_service.go:447-459, 639-649, 755-766, 874-891`; `webhook_handler.go:396-419, 575-594`; `bank_account_service.go:404-435`. | **CONFIRMED** |

### 12.2 Coupling point yang terlihat

1. **Bank Account ↔ KYC dua arah:** `BankAccountService` memanggil `VerificationChecker.IsUserVerifiedTx` saat approve (`bank_account_service.go:341-350`); sebaliknya `VerificationDocumentService` memanggil `ApprovedBankAccountResetter.ResetApprovedBankAccountsForUserTx` saat nama legal berubah (`verification_document_service.go:35-40, 262-281`); `AdminVerificationHandler` membaca daftar bank account untuk ditampilkan di detail KYC (`admin_verification_handler.go:225-248, 282-289`). **CONFIRMED** — paths/lines cited.
2. **Withdrawal → Bank Account langsung repository:** `WithdrawService` menyimpan `*bankaccountrepo.BankAccountRepository`, mengunci default bank dan linked bank, serta memakai snapshot fields (`withdraw_service.go:84, 402-418, 548-599`; `bank_account_repository.go:73-103, 305-331`). **CONFIRMED**.
3. **Withdrawal → KYC service:** `WithdrawService` menyimpan `WithdrawVerificationChecker`, memanggil `IsUserVerifiedTx` di request dan approve (`withdraw_service.go:27-33, 89, 368-376, 535-546`). **CONFIRMED**.
4. **Withdrawal → Finance ledger:** request/approve/reject/mark-processed memakai interface `withdrawalCanonicalAuthority` ke `FinanceService` (`withdraw_service.go:47-57, 92-100, 104-118`; `dependencies.go:2379-2382`); worker/webhook mengakses `LedgerRepository` langsung untuk failure restore/settlement (`payout_worker.go:823-843`; `webhook_handler.go:364-373, 542-551`). **CONFIRMED**.
5. **Withdrawal → Outbox → Notification:** event `withdrawal.*` meninggalkan transaksi via outbox; consumer notifikasi memakai payload dan status (`withdraw_service.go:447-459, 639-649, 755-766, 874-891`; `webhook_handler.go:396-419, 575-594`; `notification_worker.go:574-586`; `notification_worker_finance.go:13-225`). **CONFIRMED**.
6. **Withdrawal → Admin UI capability:** `finance.withdraw.read`/`finance.withdraw.review`; admin route `recover`, `approve-iris`, `mark-processed`; `stuck` read branch; whitelist audit read (`routes_core.go:1149-1257`). **CONFIRMED**.
7. **KYC/Verification → Bank Account UI/route namespace:** bank review routes berada di `/admin/user-verifications/:user_id/bank-accounts/...` dan memakai capability `seller.verification.review`, walau service/repo di `finance/bankaccount` (`routes_core.go:862-873`; `admin_bank_account_handler.go:19-208`; `bank_account_service.go:27-435`). **CONFIRMED**.
8. **Withdrawal → Provider webhook:** provider callback route `/webhooks/payout` mengubah withdrawals dan ledger langsung melalui `WebhookHandler`; reconciliation worker memakai jalur yang sama; tidak ada event consumer ledger terpisah (`routes_core.go:84-92`; `payout_webhook_handler.go:217-220`; `webhook_handler.go:105-602`; `payout_reconciliation.go:283-286`). **CONFIRMED**.

### 12.3 Ringkasan boundary yang tampak saat ini

- **Bank Account** memiliki authority atas lifecycle rekening (status `bank_accounts`), default selection, soft delete, dan review admin; tetapi syarat KYC dan invalidasi nama legal dimiliki/dipicu oleh domain Verification, dan withdrawal mengambil snapshot dari rekening tanpa mengubahnya kembali.
- **Withdrawal** memiliki authority atas row `withdrawals`, snapshot rekening, dan lifecycle request/approval/payout; tetapi saldo dan pergerakan uang sepenuhnya bergantung pada Finance Ledger (`financial_accounts`/`ledger_*`), dan status payout juga dipengaruhi callback/reconciliation provider.
- **Ledger** memiliki authority saldo dan posting double-entry; belum semua penulisan melewati `FinanceService` sebagai choke point (ada direct `LedgerRepository` di worker/webhook).
- **KYC/Verification** memiliki authority status approved/full_name/NIK; mempengaruhi bank account approval, reset rekening, dan withdrawal request/approval; tetapi bukan pemilik data rekening atau withdrawal.
- **Payout provider** menentukan status eksternal yang dipetakan ke status internal; aplikasi memiliki status internal tambahan (`PROCESSING`, `COMPLETED`, `FAILED`, `PILOT_BLOCKED`, `AWAITING_APPROVAL`, `SUBMISSION_UNCERTAIN`) yang tidak berasal dari provider.
- **Admin** memiliki dua capability berbeda untuk dua permukaan yang beririsan: `seller.verification.review` (KYC + bank review) dan `finance.withdraw.*` (withdrawal/ledger/whitelist/reconciliation).

---

## 13. Temuan Coupling, Duplikasi, dan Ambiguitas

| # | Temuan | Bukti dan label |
|---|---|---|
| 1 | **Dua otoritas yang saling memicu antara KYC dan Bank Account.** Bank approval mensyaratkan KYC approved; KYC name change mereset approved bank accounts dalam tx KYC. Tidak ada reset saat KYC suspend/revoke/investigate. | **CONFIRMED** — `bank_account_service.go:315-361`; `verification_document_service.go:262-281`; `bank_account_repository.go:352-371`; `verification_service.go:409-537` (tidak ada reset). **INTERPRETATION** bahwa kepemilikan rekening bank menjadi terbagi antara Verification dan Finance. |
| 2 | **Status bank account dan withdrawal tidak otomatis mencerminkan perubahan KYC setelah approval.** Worker payout, webhook, reconciliation, dan manual completion tidak memeriksa KYC ulang; hanya request/approval dan bank approval yang memeriksa. | **CONFIRMED** secara statis — `withdraw_service.go:368-376, 535-546`; `payout_worker.go:497-711`; `webhook_handler.go:105-602`; `payout_reconciliation.go:230-314`; `withdraw_service.go:796-895`; tidak ada checker di file worker/webhook. |
| 3 | **Self-review dilarang untuk KYC/bank account tetapi tidak ditemukan untuk withdrawal.** `ApproveWithdraw`/`RejectWithdraw`/`MarkProcessed`/`RecoverWithdrawal` hanya cek capability/caller; tidak ada perbandingan actor dengan seller. | **CONFIRMED** — `bank_account_service.go:335-337, 386-388`; `verification_service.go:245-247`; `withdraw_service.go:501-653, 678-770, 796-895, 110-257` tidak memuat guard tersebut. |
| 4 | **Kode bank mobile dan validasi backend/provider tidak sinkron.** Backend create bank account menerima bank_code apa pun non-empty; mobile menawarkan `MEGA`, `PANIN`, `GOPAY`, `OVO`, `DANA`; Midtrans adapter hanya mengenali daftar kode tertentu dan menolak kode lain sebagai permanent failure saat submit payout. | **CONFIRMED** — `bank_account.go:40-79`; `add_bank_account_dialog.dart:42-59`; `payout_client.go:858-896`; `midtrans_payout_gateway.go:508-550`. **UNVERIFIED** — perilaku runtime dengan data/provider aktual. |
| 5 | **Validasi pemilik rekening bersifat manual.** Backend approval hanya cek KYC approved, tidak membandingkan account_holder_name vs full_name; nama pemilik bebas diisi user dan hanya dibandingkan visual oleh admin. | **CONFIRMED** — `bank_account.go:40-79`; `bank_account_service.go:123-161, 315-361`; `admin_verification_handler.go:225-248`; admin UI `UserVerificationsPage.tsx:238-243, 292-301`. |
| 6 | **Tidak ada update rekening in-place dan tidak ada restore.** Semua perubahan rekening hanya via create akun baru + soft delete; rejected/deleted tidak punya jalur re-open; delete default tidak memilih default pengganti otomatis. | **CONFIRMED** — `bank_account_handler.go:119-308`; `routes_core.go:692-701`; `bank_account_repository.go:224-293`; `add_bank_account_dialog.dart:12-16`. |
| 7 | **Guard delete bank account tidak spesifik akun dan tidak mencakup semua status in-flight.** Delete diblokir jika seller punya withdrawal `REQUESTED`/`PROCESSING`; tidak memeriksa apakah withdrawal menunjuk akun yang dihapus, dan tidak memblokir status `AWAITING_APPROVAL`, `SUBMITTED`, `SETTLING`, `SUBMISSION_UNCERTAIN`, `FAILED_RETRYABLE`, `PILOT_BLOCKED`. | **CONFIRMED** — `bank_account_repository.go:264-279`; status list `withdraw_repository.go:16-64`. |
| 8 | **KYC name-change reset memakai lock order berbeda dari request/approval withdrawal.** KYC lock `user_verifications` lalu update `bank_accounts`; withdrawal request lock `SELLER_PAYABLE` lalu `bank_accounts`; approval lock `withdrawals` lalu `bank_accounts`; pengecekan KYC withdrawal adalah SELECT biasa tanpa lock `user_verifications`. | **CONFIRMED** untuk lock/SQL — `verification_document_service.go:248-282`; `user_verification_repository.go:61-97`; `verification_service.go:591-603`; `withdraw_service.go:350-418, 523-599`; `finance_service.go:1128-1140`. **INTERPRETATION** untuk potensi race; **UNVERIFIED** runtime. |
| 9 | **Ada beberapa jalur penulisan ledger di dalam finance.** `FinanceService.postLedger` dideskripsikan sebagai choke point, tetapi `PayoutWorker.markSubmissionFailed` dan `WebhookHandler` memanggil `LedgerRepository.CreateTransaction` langsung; idempotency key restore juga berbeda (`withdrawal_gateway_restore_` vs `withdrawal_restore_` untuk recovery/RecordWithdrawalRestore). | **CONFIRMED** — `finance_service.go:23-35, 78-102`; `payout_worker.go:823-843`; `webhook_handler.go:364-373, 542-551`; `withdraw_recovery.go:170-175`; `finance_service.go:1377-1438`. |
| 10 | **Outbox event atomicity dan coverage tidak seragam.** Request/approve/reject mengabaikan error `InsertEvent`; manual completion/webhook memeriksa error; worker transitions (PILOT_BLOCKED/FAILED_RETRYABLE/worker FAILED_FINAL/AWAITING_APPROVAL/SUBMISSION_UNCERTAIN) dan recovery operator tidak mengeluarkan outbox event. | **CONFIRMED** — `withdraw_service.go:447-459, 639-649, 755-766, 874-891`; `payout_worker.go` tidak memanggil outbox; `withdraw_recovery.go:232-248` hanya audit; `webhook_handler.go:396-419, 575-594`; event consumer list `notification_worker.go:574-586`. |
| 11 | **ReconciliationWorkerV2 memakai definisi saldo yang tidak cocok dengan ledger commit.** Query expected sum mencakup `REQUESTED` dan `PROCESSING` terhadap `WITHDRAWAL_PENDING`, sedangkan approval memindahkan `WITHDRAWAL_PENDING → WITHDRAWAL_COMMITTED`. | **CONFIRMED** untuk mismatch source — `reconciliation_worker_v2.go:768-819`; `finance_service.go:1231-1303`; `withdraw_service.go:601-605`. **UNVERIFIED** untuk runtime activation/alert. |
| 12 | **Status `PILOT_BLOCKED` tanpa jalur admin yang ditemukan.** Repository punya `UnblockPilotBlocked` tetapi tidak ada pemanggil non-test; handler recover hanya menerima refund/retry/attach/verify dan reject hanya REQUESTED/PROCESSING; admin modal memasukkan `PILOT_BLOCKED` ke `FINAL_STATUSES` sehingga tidak menampilkan action, sementara backend `IsFinal()` menganggapnya non-final. | **CONFIRMED** — `withdraw_repository.go:67-72, 1020-1064`; `withdraw_recovery.go:157-230`; `admin_payout_handler.go:124-147`; `WithdrawalDetailModal.tsx:74-77, 476-486`; tidak ada pemanggil `UnblockPilotBlocked` non-test (pencarian statis). |
| 13 | **Status vocabulary tidak sinkron antara backend, mobile, admin work inbox, dan admin payout UI.** Mobile tidak mengenal `AWAITING_APPROVAL`/`SUBMISSION_UNCERTAIN`; admin work projection tidak memasukkan `AWAITING_APPROVAL`; admin modal memasukkan `PILOT_BLOCKED` ke final; route comment `mark-processed` menyebut `PROCESSING -> SETTLED` sementara implementasi `COMPLETED`. | **CONFIRMED** — `withdrawal.dart:9-36`; `admin_work_projection.go:240-244`; `WithdrawalDetailModal.tsx:74-77`; `routes_core.go:1191`; `withdraw_service.go:841-848`. |
| 14 | **Field/endpoint backend tidak dikonsumsi atau tidak sinkron di admin.** `net_payout_amount` tidak ada di tipe admin/modal; modal melabeli `amount` sebagai jumlah diterima seller; `seller_email` didefinisikan tetapi tidak pernah diisi; `date_from`/`date_to` dikirim hook tetapi tidak dibaca backend; `GetWebhookStats` tanpa route; `stuck=true` tanpa UI; `rejectBank` tanpa reason UI. | **CONFIRMED** — `admin_payout_handler.go:161-198, 225-294, 388-402, 1148-1198`; `types/finance.ts:78-106`; `WithdrawalDetailModal.tsx:677-703, 734-736, 820-825`; `useWithdrawals.ts:29-40`; `useUserVerifications.ts:247-255`. |
| 15 | **Dua lapis status/penyelesaian final:** `COMPLETED` (manual) dan `SETTLED` (gateway) dibedakan di DB/service/UI/ledger (`withdrawal_complete_<id>` vs `withdraw_settle_<id>`), tetapi keduanya success terminal; worker `PayoutWorker` hanya mulai dari PROCESSING/FAILED_RETRYABLE; manual completion diblokir bila `external_reference_id` sudah terisi. | **CONFIRMED** — `withdraw_repository.go:21-30, 66-72`; `withdraw_service.go:796-895`; `webhook_handler.go:268-422`; `finance_service.go:1499-1503`; `payout_worker.go:752-779`; `admin_payout_handler.go:290-296`. |
| 16 | **Tidak ada penanganan reversal setelah `SETTLED`/`COMPLETED` di file yang diperiksa.** Yang ada hanya restore gagal sebelum settlement/untuk `FAILED_RETRYABLE`; tidak ditemukan service untuk membalik payout yang sudah settled. | **CONFIRMED** secara statis untuk `finance_service.go`, `withdraw_service.go`, `withdraw_recovery.go`, `webhook_handler.go`; jalur di luar scope **UNVERIFIED**. |
| 17 | **Payout provider production/sandbox memiliki batasan eksplisit.** Adapter Midtrans menolak production payout non-simulasi; `GetStatus` menyebut experimental/unverified; sandbox gateway `submitToRealSandbox` fallback ke simulasi; whitelist pilot default true dan startup menolak worker tanpa whitelist. | **CONFIRMED** — `midtrans_payout_gateway.go:158-164, 455-496`; `sandbox_gateway.go:179-209`; `payout_worker.go:190-206`; `config.go:675-691`. **UNVERIFIED** kesiapan provider produksi. |
| 18 | **Bank account/withdrawal data sensitif tersimpan plaintext di DB.** Nomor rekening dan snapshot nomor rekening plaintext; masking hanya di response API; audit bank review menyimpan nama pemilik tetapi tidak nomor rekening. | **CONFIRMED** — DDL `000001:749, 2401`; `withdraw_repository.go:228-261`; `bank_account_handler.go:100-113`; `admin_bank_account_handler.go:90-105`; `bank_account_service.go:404-435`; `account_number.go:10-47`. Aturan retensi/penghapusan final **UNVERIFIED**. |

---

## 14. Pertanyaan Terbuka untuk Owner

> Semua pertanyaan di bawah adalah klarifikasi/keputusan bisnis atau ownership. Tidak ada jawaban yang diasumsikan dan tidak ada rekomendasi target architecture yang ditetapkan di dokumen ini.

1. **Validasi pemilik rekening:** apakah kecocokan nama pemilik rekening dengan nama legal KYC harus merupakan penegakan sistem (otomatis) atau tetap keputusan manual admin? Saat ini tidak ada perbandingan otomatis (`bank_account_service.go:315-361`; `UserVerificationsPage.tsx:238-243, 292-301`). **Pertanyaan owner:** apa aturan final untuk validasi kepemilikan rekening, dan data/referensi apa yang menjadi bukti kecocokan?

2. **Lifecycle perubahan rekening:** apakah model add-only (buat rekening baru `pending_review`, soft delete yang lama; tidak ada edit/restore) merupakan keputusan bisnis final? Bagaimana seharusnya akun `rejected` atau akun yang salah input diperbaiki? Saat ini tidak ada route update/restore (`routes_core.go:692-701`; `bank_account_repository.go:224-293`; `add_bank_account_dialog.dart:12-16`).

3. **Default account dan penghapusan:** apakah menghapus rekening default harus memilih default pengganti secara otomatis, atau tetap mengharuskan user memilih? Apakah larangan delete seharusnya berdasarkan withdrawal yang menunjuk akun tersebut dan seluruh status in-flight (bukan semua withdrawal `REQUESTED`/`PROCESSING` milik seller)? Fakta saat ini: `bank_account_repository.go:264-279`; `bank_account_repository.go:281-287`.

4. **Self-review admin:** apakah admin yang juga seller boleh menyetujui/menolak/menyelesaikan/merecover withdrawal miliknya sendiri? Saat ini KYC approval dan bank account review melarang self-review (`verification_service.go:245-247`; `bank_account_service.go:335-337, 386-388`), sedangkan `WithdrawService` tidak memiliki guard tersebut (`withdraw_service.go:501-653, 678-770, 796-895`).

5. **Cakupan gate KYC pada payout:** apakah KYC approved harus diperiksa ulang saat payout submission, webhook settlement, reconciliation, dan manual completion—atau hanya pada request dan approval? Apa yang harus terjadi jika KYC berubah menjadi suspended/revoked/under_investigation setelah withdrawal di-approve tetapi sebelum payout dikirim/selesai? Fakta saat ini: hanya request dan approve yang memanggil `IsUserVerifiedTx` (`withdraw_service.go:368-376, 535-546`); worker/webhook/reconciliation/manual completion tidak memeriksa KYC.

6. **Dampak perubahan nama legal KYC:** apakah reset semua rekening `approved` menjadi `pending_review` hanya saat submit ulang dengan nama berbeda sudah sesuai keinginan Owner? Bagaimana perlakuan rekening approved saat KYC di-suspend/revoke/under_investigation (saat ini tidak di-reset), dan bagaimana nasib withdrawal yang sudah `REQUESTED`/`PROCESSING`/in-flight ketika nama legal berubah? Fakta: `verification_document_service.go:262-281`; `bank_account_repository.go:352-371`; `withdraw_service.go:548-599`.

7. **Ownership review rekening bank:** apakah review rekening bank adalah bagian Verification/KYC (karena capability `seller.verification.review` dan route `/admin/user-verifications/:user_id/bank-accounts/...`) atau bagian Finance/Payout (karena service/repository di `finance/bankaccount`)? Apakah capability review bank harus tetap sama dengan capability review KYC? Fakta: `routes_core.go:862-873`; `admin_bank_account_handler.go:19-208`; `bank_account_service.go:296-311`.

8. **Business rule uang & fee:** dokumen ini mencatat perilaku source, bukan mengesahkan aturannya. Apakah aturan berikut final: reservasi full `amount`, fee dipotong dari amount saat settlement (`net = amount - fee`), min request Rp10.000, max Rp50.000.000, net minimum Rp10.000, fee admin-configurable (seed Rp5.000)? Fakta: `withdraw_service.go:35-45, 276-299`; `withdrawal_fee.go:7-16, 62-93`; `config_service.go:34-37, 79-91`; `000001:3483`.

9. **Idempotency API withdrawal:** saat ini tidak ada idempotency key dari client; perlindungan dup hanya single in-flight per seller dengan server-generated key per row (`withdraw_service.go:300-304, 387-400, 420-438`). Apakah kontrak API final mengandalkan single in-flight, atau Owner menginginkan kontrak idempotency key dari client untuk request withdrawal? **(Pertanyaan kontrak produk/API; tidak ada perubahan yang dibuat.)**

10. **Status payout dan kontrak aplikasi:** apakah `AWAITING_APPROVAL` dan `SUBMISSION_UNCERTAIN` harus dikenal oleh mobile dan work inbox? Apakah `PILOT_BLOCKED` memiliki jalur operasional yang harus tersedia di admin (unblock/reject), mengingat `IsFinal()` false tetapi UI menganggapnya final/no-action? Fakta: `withdrawal.dart:9-36`; `admin_work_projection.go:240-244`; `WithdrawalDetailModal.tsx:74-77`; `withdraw_repository.go:67-72, 1043-1064`.

11. **Pilot mode dan provider production:** apakah mode pilot whitelist dan pemblokiran production pada adapter Midtrans merupakan kebijakan final atau bagian yang masih menunggu keputusan/verifikasi Owner? Fakta: `payout_worker.go:190-206`; `config.go:675-691`; `midtrans_payout_gateway.go:158-164, 455-496`; `sandbox_gateway.go:179-209`.

12. **Provider payout dan dukungan bank:** daftar bank/e-wallet mobile mencakup kode yang tidak ada di `MidtransBankCodes`, sedangkan backend tidak memvalidasi kode saat create rekening (`add_bank_account_dialog.dart:42-59`; `bank_account.go:40-79`; `payout_client.go:858-896`). Apa daftar kanonik bank/e-wallet yang didukung produk, dan bagaimana kegagalan bank code yang tidak didukung seharusnya ditangani pada saat registrasi vs payout?

13. **Ledger authority dan rekonsiliasi:** apakah penulisan ledger untuk withdrawal failure/settlement oleh worker/webhook langsung ke `LedgerRepository` dapat diterima sebagai boundary final, atau harus melewati satu authority aplikasi? Bagaimana definisi expected reconciliation antara `REQUESTED`/`PROCESSING` dan akun `WITHDRAWAL_PENDING` vs `WITHDRAWAL_COMMITTED` yang benar? Fakta: `payout_worker.go:823-843`; `webhook_handler.go:364-373, 542-551`; `finance_service.go:23-35`; `reconciliation_worker_v2.go:768-819`.

14. **Notifikasi dan audit:** apakah transisi worker (`PILOT_BLOCKED`, `FAILED_RETRYABLE`, `FAILED_FINAL`), `AWAITING_APPROVAL`, `SUBMISSION_UNCERTAIN`, dan recovery operator harus menghasilkan notifikasi user/admin? Apakah hasil review bank account (approve/reject) harus memiliki event/notifikasi di luar audit log? Fakta: `payout_worker.go` tidak emit outbox; `withdraw_recovery.go:232-248` hanya audit; `bank_account_service.go:404-435` hanya audit; event consumer `notification_worker.go:574-586`.

15. **Retensi dan paparan data rekening:** apakah penyimpanan plaintext nomor rekening dan snapshot di database, serta retensi setelah user soft delete/account deletion, sesuai dengan kebijakan privasi/retensi yang diinginkan Owner? Fakta: DDL `000001:744-756, 2390-2416`; `account_number.go:10-47`; user soft delete `user_repository_impl.go:573-575`; tidak ada worker retensi untuk tabel ini.

16. **Kontrak UI admin:** apakah label “Jumlah diterima seller”/“Gateway payout” pada modal admin harus menampilkan `net_payout_amount` (saat ini menampilkan `amount` gross), dan apakah `seller_email`/`date_from`/`date_to`/`stuck`/`GetWebhookStats` merupakan kontrak yang harus dipertahankan atau dibersihkan? Fakta: `WithdrawalDetailModal.tsx:677-703, 734-736`; `types/finance.ts:78-106`; `admin_payout_handler.go:161-198, 225-294, 388-402`; `useWithdrawals.ts:29-40`.

---

## 15. Source References

### 15.1 Backend — Bank Account

- `backend/internal/finance/bankaccount/entity/bank_account.go:10-79`
- `backend/internal/finance/bankaccount/application/bank_account_service.go:27-435`
- `backend/internal/finance/bankaccount/infrastructure/repository/bank_account_repository.go:14-478`
- `backend/internal/finance/bankaccount/delivery/http/bank_account_handler.go:19-334`
- `backend/internal/finance/bankaccount/delivery/http/admin_bank_account_handler.go:19-208`
- `backend/internal/platform/masking/account_number.go:10-47`

### 15.2 Backend — Withdrawal, FinanceService, Ledger, Worker

- `backend/internal/finance/application/withdraw_service.go:27-963`
- `backend/internal/finance/application/withdraw_recovery.go:52-257`
- `backend/internal/finance/application/finance_service.go:23-102, 124-158, 186-233, 1043-1517`
- `backend/internal/finance/application/system_account_bootstrap.go:14-191`
- `backend/internal/finance/withdrawal_fee.go:7-137`
- `backend/internal/finance/account_types.go:3-79`
- `backend/internal/finance/entity/reconciliation_result.go:1-168`
- `backend/internal/finance/infrastructure/repository/withdraw_repository.go:12-192, 194-1550`
- `backend/internal/finance/infrastructure/repository/ledger_repository.go:18-710`
- `backend/internal/finance/infrastructure/repository/whitelist_audit_repository.go:17-124`
- `backend/internal/finance/delivery/http/withdrawal_handler_unified.go:17-324`
- `backend/internal/finance/delivery/http/admin_payout_handler.go:39-1199`
- `backend/internal/finance/delivery/http/payout_webhook_handler.go:20-489`
- `backend/internal/finance/delivery/http/admin_finance_handler.go:73-...`
- `backend/internal/finance/delivery/http/admin_reconciliation_handler.go:163-...`
- `backend/internal/finance/worker/payout_worker.go:38-114, 116-972`
- `backend/internal/finance/worker/payout_reconciliation.go:25-490`
- `backend/internal/finance/worker/payout_submission_resolution.go:15-143`
- `backend/internal/finance/worker/payout_status_mapping.go:5-27`
- `backend/internal/finance/worker/webhook_handler.go:60-626`
- `backend/internal/finance/worker/midtrans_payout_gateway.go:32-550`
- `backend/internal/finance/worker/iris_payout_notification.go:12-69`
- `backend/internal/finance/worker/sandbox_gateway.go:64-294, 459-464`
- `backend/internal/finance/worker/mock_gateway.go:13-...`
- `backend/internal/finance/worker/payout_whitelist_audit.go:23-232`
- `backend/internal/worker/withdrawal_monitoring_worker.go:15-466`
- `backend/internal/worker/alert_detection_rules.go:29-31, 266-360`
- `backend/internal/worker/reconciliation_worker_v2.go:768-819`
- `backend/pkg/midtrans/payout_client.go:29-62, 150-238, 367-485, 498-648, 654-694, 742-790, 858-896`
- `backend/pkg/midtrans/payout_signature.go:10-36`
- `backend/pkg/midtrans/payout_status.go:14-75`
- `backend/internal/config/config.go:243-328, 452-470, 826-839, 896-945, 976-1146`
- `backend/cmd/core_server/main.go:74-114`
- `backend/internal/platform/config/application/config_service.go:34-37, 79-91`
- `backend/internal/serverboot/dependencies.go:2010-2028, 2068-2293, 2295-2420, 2452-2503`
- `backend/cmd/core_server/routes_core.go:36-38, 84-92, 238-243, 638-701, 733-760, 781-784, 862-878, 1149-1257, 1385-1398`
- `backend/internal/middleware/active_account_middleware.go:23-49`
- `backend/internal/middleware/role_middleware.go:50-105, 122-150`
- `backend/internal/identity/auth/role_checker_db.go:250-270`
- `backend/internal/identity/auth/account_status_checker.go:16-...`
- `backend/internal/identity/user/infrastructure/repository/user_repository_impl.go:573-575`
- `backend/internal/platform/capability/capability.go:43-47, 178-182`

### 15.3 Backend — KYC interaction dan notification

- `backend/internal/governance/verification/entity/user_verification.go:10-35, 112-241`
- `backend/internal/governance/verification/application/verification_service.go:237-577, 589-604, 813-831`
- `backend/internal/governance/verification/application/verification_document_service.go:35-40, 118-296`
- `backend/internal/governance/verification/infrastructure/repository/user_verification_repository.go:24-97`
- `backend/internal/governance/verification/delivery/http/admin_verification_handler.go:41-46, 195-305`
- `backend/internal/governance/verification/delivery/http/verification_dtos.go:199-215`
- `backend/internal/worker/notification_worker.go:572-586, 983-989`
- `backend/internal/worker/notification_worker_finance.go:13-225`
- `backend/internal/worker/notification_worker_shared.go:212-219`
- `backend/internal/interaction/notification/infrastructure/repository/work_status_projection.go:186-211`
- `backend/internal/interaction/notification/delivery/http/admin_work_projection.go:144, 236-244`
- `backend/internal/interaction/notification/entity/audience.go:78`
- `backend/internal/audit/admin_audit_logger.go:128-164`

### 15.4 Database migration

- `backend/migrations/000001_canonical_schema.up.sql`:
  - `:35-40` `bank_account_status_enum`; `:343-356` `withdrawal_status_enum`
  - `:643-651` `admin_audit_logs`
  - `:744-756` `bank_accounts`; `:1118-1132` `financial_accounts`; `:1177-1208` `ledger_sequences/ledger_entries/ledger_transactions`
  - `:1409-1423` `outbox`; `:1524-1535` `payout_whitelist_audit_logs`; `:1536-1542` `platform_configs`
  - `:2390-2416` `withdrawals` + checks/comments
  - `:2439-2442`, `:2735-2736`, `:2523-2526`, `:2750-2753`, `:2769-2771`, `:2830-2831`, `:2839-2844`, `:2902-2903`, `:3032-3033`, `:3044-3046`, `:3113-3114`, `:3235-3238`, `:3467-3468`
  - `:3483` seed `seller_withdrawal_fee_rupiah = 5000`
- `backend/migrations/000003_terms_acceptance.up.sql` (tidak relevan langsung dengan bank/withdraw; tidak ditemukan perubahan tabel bank/withdrawal di file tersebut pada pencarian statis)

### 15.5 Mobile

- `apps/mobile/lib/domains/user/profile/domain/entities/bank_account_entity.dart:3-138`
- `apps/mobile/lib/domains/user/profile/domain/repositories/i_bank_account_repository.dart:14-40`
- `apps/mobile/lib/domains/user/profile/data/repositories/bank_account_repository_impl.dart:7-129`
- `apps/mobile/lib/domains/user/profile/presentation/providers/bank_account_provider.dart:1-38`
- `apps/mobile/lib/domains/user/profile/presentation/screens/bank_account_screen.dart:1-211`
- `apps/mobile/lib/domains/user/profile/presentation/widgets/add_bank_account_dialog.dart:12-249`
- `apps/mobile/lib/domains/user/profile/presentation/widgets/bank_account_card_widget.dart:1-216`
- `apps/mobile/lib/domains/user/preference/seller/domain/entities/withdrawal.dart:8-191`
- `apps/mobile/lib/domains/user/preference/seller/data/dto/withdraw_dto.dart:8-183`
- `apps/mobile/lib/domains/user/preference/seller/data/mappers/withdraw_mapper.dart:10-47`
- `apps/mobile/lib/domains/user/preference/seller/data/remote/seller_remote_datasource.dart:101-149`
- `apps/mobile/lib/domains/user/preference/seller/data/repositories/seller_repository_impl.dart:112-165, 259-335`
- `apps/mobile/lib/domains/user/preference/seller/presentation/providers/withdraw_notifier.dart:22-146`
- `apps/mobile/lib/domains/user/preference/seller/presentation/providers/withdraw_state.dart:1-77`
- `apps/mobile/lib/domains/user/preference/seller/presentation/widgets/withdraw_dialog.dart:21-159, 559-590`
- `apps/mobile/lib/domains/user/preference/seller/presentation/screens/seller_earnings_screen.dart:187-266, 342-505, 873-1141`
- `apps/mobile/lib/core/src/router/route_paths.dart:120-125`
- `apps/mobile/lib/core/src/router/app_router.dart:450-457`

### 15.6 Admin

- `apps/admin/src/App.tsx:84-90, 193-202`
- `apps/admin/src/components/layout/Sidebar.tsx:58-60`
- `apps/admin/src/hooks/useWithdrawals.ts:16-260`
- `apps/admin/src/pages/WithdrawalsPage.tsx:23-294`
- `apps/admin/src/components/finance/WithdrawalDetailModal.tsx:52-207, 219-443, 476-486, 677-703, 734-736, 820-825, 883-985`
- `apps/admin/src/types/finance.ts:10-232`
- `apps/admin/src/pages/UserVerificationsPage.tsx:110-129, 238-307, 438-599, 686-694`
- `apps/admin/src/hooks/useUserVerifications.ts:90-127, 233-260`
- `apps/admin/src/lib/api/sellers.ts:141-188`
- `apps/admin/src/types/user-verification.ts:42-66, 72-80`

### 15.7 Website

- `apps/web/src/app/seller-policy/page.tsx:25-34, 182-190`
- `apps/web/src/app/privacy/page.tsx:73, 139`
- Pencarian statis `apps/web/src` tidak menemukan endpoint verification/bank/withdraw/payout (`/withdraw`, `/bank-accounts`, `/admin/payouts`, `user_verifications`, `is_kyc_verified`).

---

## 16. Keterbatasan Bukti dan Handoff

### 16.1 Keterbatasan bukti

- **Statis, bukan runtime:** semua temuan berasal dari committed source dan migration pada HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01`; tidak ada build, test, migration, seed, runtime server, worker, provider call, atau query database yang dijalankan. Perilaku end-to-end **UNVERIFIED**.
- **Database live tidak diperiksa:** status schema/data aktual (termasuk apakah migration sudah diterapkan, apakah seed fee 5000 berlaku, apakah ada drift saldo/status) **UNVERIFIED**. Semua fakta DB adalah DDL migration.
- **Test tidak dijalankan:** ada 84 file `*_test.go` di bawah `backend/internal/finance` berdasarkan hitungan statis (termasuk `withdraw*`, `bank_account*`, `payout_*`, `verification*`), tetapi keberadaan test bukan bukti pass; karena tugas ini read-only, tidak ada test yang dijalankan.
- **Pencarian statis lintas domain:** query SQL dinamis, akses di luar repository, atau perilaku runtime yang tidak memuat nama tabel/kolom literal tidak tercakup. Ketidakadaan pemanggil (`CanTransitionTo`, `UnblockPilotBlocked`, KYC checker di worker) adalah hasil pencarian statis non-test, bukan bukti runtime/compiled binary.
- **Provider eksternal:** kontrak Midtrans Iris, status/signature, dan perilaku akun production hanya dibaca dari source/komentar; tidak ada verifikasi network/provider live. `GetStatus` adapter sendiri menandai integrasi sebagai `unverified`/`experimental` (`midtrans_payout_gateway.go:455-496`).
- **Aplikasi mobile/admin/website:** tidak dijalankan; temuan berasal dari source Dart/TypeScript, bukan pemeriksaan UI runtime atau kontrak jaringan aktual.

### 16.2 Handoff

1. **Lokasi dokumen:** `docs/architecture/archive/discovery/PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md`
2. **Repository branch/HEAD:** `main` / `3c12aeefb4cee408a65d28eff5f64aa173267f01`
3. **Git status sebelum & sesudah:** `?? docs/architecture/` (tidak ada perubahan tracked; hanya laporan baru ditambahkan ke directory untracked yang sudah ada)
4. **Ringkasan temuan utama:**
   - Bank Account memiliki lifecycle 4 status (`pending_review`, `approved`, `rejected`, `deleted`) dengan review admin manual; pembuatan tidak memvalidasi format/kepemilikan/duplikasi, dan approval backend hanya mensyaratkan KYC approved + bukan self-review, bukan kecocokan nama pemilik otomatis. Tidak ada endpoint update/restore; perubahan rekening dilakukan via create baru + soft delete.
   - Withdrawal memiliki 12 status dan alur request (reservasi `SELLER_PAYABLE → WITHDRAWAL_PENDING`), approval (`WITHDRAWAL_PENDING → WITHDRAWAL_COMMITTED`), reject/restore, manual completion (`COMPLETED`), worker submission at-most-once (`SUBMISSION_UNCERTAIN`/`AWAITING_APPROVAL`/`SUBMITTED`), webhook settlement (`SETTLED`), failure restore, dan recovery operator. Snapshots rekening disimpan immutable di row withdrawal.
   - KYC approved diperiksa pada request withdrawal, approval withdrawal, dan approval bank account; **tidak** diperiksa ulang di payout worker, webhook, reconciliation, manual completion, atau recovery. Perubahan nama legal KYC mereset semua approved bank accounts ke `pending_review` dalam transaksi KYC, tetapi downgrade status KYC tidak mereset rekening; reset tidak mengubah snapshot withdrawal yang sudah ada.
   - Coupling utama: KYC ↔ Bank Account dua arah (reset + KYC prerequisite), Withdrawal → BankAccount/KYC/FinanceService, serta jalur langsung worker/webhook ke LedgerRepository. Ada beberapa ketidaksinkronan kontrak: status enum mobile/work inbox, field admin `net_payout_amount`/`seller_email`/`gateway_reference_no`, parameter `date_from/date_to`/`stuck`, bank code mobile vs Midtrans, dan definisi reconciliation `WITHDRAWAL_PENDING` vs `WITHDRAWAL_COMMITTED`.
   - Tidak ditemukan integrasi langsung website ke API bank/withdrawal; website hanya memiliki copy kebijakan.
5. **Pertanyaan Owner yang membutuhkan keputusan:** lihat §14 (validasi kepemilikan rekening; model edit/delete/default; self-review withdrawal; recheck KYC setelah approval; reset rekening saat nama legal/KYC berubah; ownership review bank; aturan uang/fee/idempotency; status mobile/admin/pilot; provider production/bank code; ledger authority/reconciliation; notifikasi/audit; retensi data sensitif; kontrak UI admin).
6. **Batas audit:** seluruhnya static source/migration read-only pada HEAD tersebut; live database, provider, worker, test, dan runtime **UNVERIFIED**.

**STOP — Phase 0.2 Task 03 selesai. Tidak ada perubahan source code, migration, database, seed, konfigurasi, atau Git state. Tidak melanjutkan ke Task 04 atau domain lain sebelum laporan ini diperiksa dan disetujui Owner.**

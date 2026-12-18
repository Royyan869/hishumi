# P0-D.2 — Spesifikasi Target Architecture: Bank Account & Finance Review Foundation

> **Status dokumen:** **OWNER-APPROVED** — spesifikasi kontrak target **Bank Account** untuk **DC-30, DC-32, DC-33, DC-34, dan DC-35** sesuai `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`. Dokumen ini bukan persetujuan implementasi, bukan migration plan, dan bukan penetapan endpoint/DTO/migration final.
>
> **Acuan wajib:** `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`), `docs/architecture/TARGET_ARCHITECTURE.md`, `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`, `docs/architecture/archive/discovery/PHASE_0_1_FACTUAL_BASELINE.md`, `docs/architecture/archive/discovery/PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md`, `docs/architecture/specifications/P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md` (**OWNER-APPROVED**), `docs/architecture/specifications/P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md` (**OWNER-APPROVED**), dan `docs/architecture/specifications/P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md` (**OWNER-APPROVED**). `docs/architecture/specifications/P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md` telah berstatus **OWNER-APPROVED** dan dirujuk sebagai **referensi desain yang telah disetujui Owner**; persetujuan arsitektur ini bukan persetujuan implementasi.
>
> **Batas tugas:** Dokumentasi dan audit statis saja. Tidak ada build, test, migration, query database, server, worker, atau provider yang dijalankan. Perilaku runtime/live tetap **UNVERIFIED**. Tidak ada perubahan source code, database, migration, konfigurasi, deployment, atau dokumen lain (P0-A, P0-B, P0-C, P0-D.1 tidak diubah). Perubahan `apps/web/*` yang berasal dari pekerjaan paralel tidak disentuh. P0-D.3 tidak dimulai.
>
> **Catatan status historis:** Penyebutan status `DRAFT`/belum disetujui atau kebutuhan persetujuan P0-A pada snapshot audit dan acceptance criteria dipertahankan sebagai konteks penyusunan dokumen. Status kanonik saat ini: P0-A **OWNER-APPROVED**; persetujuan arsitektur bukan persetujuan implementasi.

---

## 1. Tujuan, Ruang Lingkup, dan Batas Audit

### 1.1 Tujuan

1. Menetapkan **ownership** dan **single-writer authority** data/lifecycle Bank Account berdasarkan source aktual, keputusan Owner, dan arsitektur target yang sudah disetujui (`TARGET_ARCHITECTURE.md`; P0-B; P0-C; P0-D.1).
2. Menetapkan kontrak target:
   - **DC-30** — Finance bank ownership review authority.
   - **DC-32** — Bank account lifecycle.
   - **DC-33** — Bank account security/data protection.
   - **DC-34** — Canonical bank/e-wallet list dan validasi bank code.
   - **DC-35** — Bank Account query/access contract dengan Withdrawal (active withdrawal usage).
3. Memisahkan secara tegas **FAKTA** implementasi saat ini, **KEPUTUSAN OWNER** yang mengikat, **REKOMENDASI** teknis, **OPEN QUESTION** yang belum diputuskan, dan **UNVERIFIED**.
4. Memetakan dampak terhadap backend Go, Flutter mobile, React/Vite admin, dan Next.js website; risiko, rekomendasi, open questions, acceptance criteria, dan bukti yang masih diperlukan.

**Catatan cakupan DC-31:** `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md` menempatkan **DC-31** pada Finance/Ledger (reconciliation & integrity monitoring) dan sudah dispesifikasikan di `P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md` yang berstatus **OWNER-APPROVED**. DC-31 tidak didesain ulang di P0-D.2; dokumen ini hanya merujuk batas DC-31 (repair/reconciliation Finance tidak menjadi jalur tulis Bank Account) pada bagian integrasi.

### 1.2 Ruang lingkup

- Backend packages: `backend/internal/finance/bankaccount/*` (entity, application, infrastructure/repository, delivery/http), `backend/internal/finance/application/withdraw_service.go` pada keterkaitan Bank Account, `backend/internal/governance/verification/*` pada interaksi KYC/legal name, `backend/internal/platform/masking/account_number.go`, `backend/internal/platform/capability/capability.go`, `backend/internal/middleware/*`, `backend/pkg/midtrans/payout_client.go` pada canonical bank map, route/wiring `backend/cmd/core_server/routes_core.go` dan `backend/internal/serverboot/dependencies.go`.
- Migration committed: `backend/migrations/000001_canonical_schema.up.sql` (tabel `bank_accounts`, `withdrawals`, enum `bank_account_status_enum`, constraint/index/FK, `admin_audit_logs`, `outbox`).
- Client: `apps/mobile/lib/domains/user/profile/*` (bank account screen/entity/repository/dialog/widgets), `apps/admin/src` (UserVerificationsPage, hooks, API, types), `apps/web/src` (read-only; tidak ada integrasi API bank).

### 1.3 Di luar lingkup

- Desain ulang P0-A (DC-11/DC-12), P0-B (Identity & Access), P0-C (Verification & KYC), dan P0-D.1 (Finance/Ledger, termasuk DC-27/DC-28/DC-29/DC-31).
- Detail provider payout dan lifecycle Withdrawal **DC-36–DC-38** (hanya dirujuk pada batas DC-35 dan snapshot/eligibility).
- Menetapkan aturan bisnis baru di luar `B-01`–`B-20`, termasuk kebijakan retensi/purge/anonimisasi data sensitif (rekening `deleted`/`rejected` tetap tidak dapat direstore sesuai `B-06`), periode retensi numerik, atau prosedur self-review yang belum diputuskan Owner.
- Menetapkan endpoint, DTO, nama capability final, DDL/migration final, atau implementasi.
- Perubahan source code, database, migration, konfigurasi, deployment, atau operasi build/test/server/worker/database/provider.

### 1.4 Konvensi label

- **FAKTA** — terverifikasi dari source/migration committed pada audit ini atau tercatat di dokumen Phase 0/1/P0 yang dirujuk.
- **KEPUTUSAN OWNER** — aturan mengikat dari `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`); tidak dibuka ulang.
- **REKOMENDASI** — usulan teknis/arsitektur yang memerlukan review/persetujuan; bukan keputusan bisnis Owner.
- **OPEN QUESTION** — hal yang belum diputuskan atau membutuhkan klarifikasi/review; tidak diisi dengan asumsi.
- **UNVERIFIED** — perilaku runtime/live, database live, provider, worker aktif, atau test yang tidak dijalankan/diperiksa.

### 1.5 Repository state dan batas bukti

**FAKTA:** Branch `main`, HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01`; `docs/architecture/` berstatus untracked. Audit dilakukan statis pada source dan migration; tidak ada build/test/runtime/database live yang dijalankan. Status dokumen acuan pada saat audit: P0-B, P0-C, P0-D.1 **OWNER-APPROVED**; P0-A saat audit **DRAFT UNTUK OWNER REVIEW** (referensi desain). Status kanonik saat ini: P0-A **OWNER-APPROVED**.

### 1.6 Keputusan Owner yang mengikat P0-D.2

| Keputusan Owner | Substansi mengikat | Konsekuensi arsitektur P0-D.2 |
|---|---|---|
| **`B-05`** | Nama pemilik rekening harus sesuai identitas legal KYC; Finance melakukan review manual tahap awal; mismatch ditolak dengan alasan jelas; otomatis dapat dipertimbangkan kemudian; production withdrawal terkunci sampai integrasi provider terverifikasi dan disetujui Owner; pilot withdrawal terbatas seller whitelist; backend memiliki daftar canonical bank/e-wallet dan memvalidasi bank code saat registrasi; metode tak didukung tidak ditawarkan. | DC-30 review manual Finance dengan alasan penolakan jelas; DC-34 canonical list milik backend + validasi saat registrasi; gate provider tetap di luar P0-D.2. |
| **`B-06`** | Rekening add-only, data tidak dapat diedit; data salah → tambah rekening baru + review Finance; hapus hanya jika tidak dipakai withdrawal aktif; tolak hapus saat withdrawal aktif bergantung pada rekening; hapus default tidak otomatis memindahkan default (seller memilih pengganti manual); pending/rejected tidak boleh default; deleted/rejected tidak dapat direstore, harus mengajukan ulang + review. | DC-32 lifecycle add-only, no edit, no restore, delete guard via DC-35, default manual, validasi status default. |
| **`B-07`** | Review KYC milik Verification; review kepemilikan rekening milik **Finance**; capability dan kontrak lintas-domain terpisah. | DC-30 authority review kepemilikan rekening milik Finance dengan capability terpisah dari `seller.verification.review`; perubahan status rekening dieksekusi oleh Bank Account melalui kontrak. |
| **`B-08`/`B-11`** | Approved KYC wajib untuk menambah rekening bank dan request withdrawal; KYC suspended/revoked mencegah keduanya; perubahan status KYC membatasi penambahan rekening baru dan request withdrawal baru; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked; perubahan nama legal mewajibkan review ulang rekening approved sebelum withdrawal berikutnya; KYC tidak diperlukan untuk registrasi seller/operasional marketplace. | Gate KYC approved pada create/add bank account (bukan hanya approve); KYC suspended/revoked mencegah add rekening baru/request withdrawal baru; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked; aturan ini tidak diperluas menjadi semua perubahan bank account; mekanisme review ulang nama legal OPEN; gate KYC bukan seller authority global. |
| **`B-12`** | Production withdrawal terkunci sampai provider terverifikasi dan Owner menyetujui; pilot whitelist; backend canonical bank/e-wallet list; metode tak didukung tidak ditawarkan. | DC-34 katalog/validasi; gate aktivasi provider tetap di Withdrawal/Integration/Payment (di luar P0-D.2). |
| **`B-14`** | Nomor rekening dan snapshot withdrawal dienkripsi di DB; akses nomor asli dibatasi role/kebutuhan bisnis; API/UI seller umum hanya masked; rekening aktif dipertahankan selama operasional; snapshot/historical financial records dipertahankan untuk audit/financial; nomor asli dihapus/dianonimkan setelah periode retensi; **angka periode retensi numerik belum diputuskan Owner**. | DC-33 enkripsi at-rest, masking API/UI, akses terbatas/teraudit, retensi menunggu Owner. Snapshot withdrawal terenkripsi berada di batas Bank/Withdrawal/P0-D.1. |
| **`B-13`** | Audit tindakan admin penting memuat actor, action, affected object, timestamp, reason bila relevan; audit tidak pernah memuat password, token, NIK asli, atau nomor rekening lengkap. | Review/reject/repair admin Bank Account melalui audit transaksional tanpa nomor rekening lengkap; AuditPort mengikuti P0-A sebagai referensi desain dan kewajiban `B-13` tetap mengikat. |
| **`B-19`** | Transisi penting wajib reliable events; notifikasi user untuk perubahan penting KYC/bank/withdrawal/pembatasan-pemulihan akun/aktivitas transaksi penting; notifikasi admin untuk tugas actionable; internal retry/worker/reconciliation tidak membuat notifikasi user; alasan penolakan rekening wajib dan diaudit; FCM/realtime/session eviction/outbox memiliki kontrak lintas-domain formal. | DC-33 event/notifikasi transisi bank penting; reason rejection wajib + audit; event/outbox mengikuti kewajiban `B-19` dan P0-A (OWNER-APPROVED); worker internal tidak memicu notifikasi user. |
| **`B-16`/`B-17`/`B-20`** | Identity owns lifecycle `users.account_status` dan user role; Platform/Governance owns capability catalog/grants; role canonical `user`/`admin`, capability action-level; `SystemCallerID` hanya operasi internal sah, terbatas, teraudit, bukan bypass security. | Gate akun aktif melalui Identity; capability review Finance terdaftar di katalog Platform/Governance; Admin tidak memakai `SystemCallerID` sebagai bypass; admin session mengikuti P0-B. |
| **`B-01`/`B-15`** | KYC bukan syarat registrasi seller/operasional marketplace dan bukan seller authority; seller authority = account status + seller profile + subscription, For Sale/Auction sama; Commerce/Seller owns aturan, Platform/Capability menegakkan. | Gate KYC bank account adalah gate khusus penambahan rekening (bukan syarat umum seller); seller identity/eligibility gate bank account mengikuti kontrak Commerce/Seller/Identity yang berlaku; jangan mengarang aturan baru. |

### 1.7 Pemetaan kontrak Phase 1

| Kontrak | Provider → Consumer | Ringkasan target |
|---|---|---|
| **DC-30** | Finance (kewenangan & capability review kepemilikan rekening) → Bank Account (eksekusi transisi status), Admin/Finance delivery | Review manual Finance; capability/kontrak terpisah dari KYC; approve/reject beralasan+audit; input minimal tanpa nomor rekening lengkap; event hasil via Bank/DC-33. |
| **DC-32** | Bank Account → Withdrawal, Admin BFF (masked read); mengonsumsi KYC DC-18/DC-19 dan review DC-30 | Query default/eligible, validasi status, penyediaan data rekening untuk withdrawal (Withdrawal menyimpan snapshot-nya); add-only/default/delete/no-restore; KYC gate pada penambahan; validasi nama pemilik via review Finance; enkripsi/masking. |
| **DC-33** | Bank Account → Interaction/Notification, Admin work projection, Withdrawal, Governance/Audit (via AuditPort) | Event lifecycle rekening; rejection reason wajib/aman; payload tanpa nomor rekening lengkap; notifikasi user/admin sesuai `B-19`; audit `B-13`. |
| **DC-34** | Bank Account (backend canonical list) → Withdrawal, Integration/Payment (mapping provider), Admin/Mobile via API | Satu sumber canonical list bank/e-wallet, validasi bank code saat registrasi, mapping dukungan provider, metode tak didukung tidak ditawarkan; tanpa credential provider. |
| **DC-35** | Withdrawal → Bank Account | Query rekening dipakai withdrawal aktif/berjalan sebagai guard sinkron delete; fail-closed; hasil allow/deny + alasan. |
| **DC-31** (P0-D.1, OWNER-APPROVED) | Finance/Ledger → Background Processing, Admin/Governance | Dirujuk pada batas integrasi; tidak didesain ulang di P0-D.2. |
| **DC-17/DC-13/DC-16/DC-11/DC-12/DC-18/DC-19/DC-22** | Platform, P0-A (OWNER-APPROVED), P0-C (OWNER-APPROVED) | Masking/proyeksi sensitif, config/fee/gate, idempotency teknis, AuditPort/Outbox (rancangan), status/legal identity KYC, event KYC; dirujuk sesuai pemilik masing-masing. |

---

## 2. Ringkasan Eksekutif

**FAKTA —** Bank Account saat ini memiliki empat status (`pending_review`, `approved`, `rejected`, `deleted`) pada tabel `bank_accounts` (`backend/internal/finance/bankaccount/entity/bank_account.go:10-23`; `000001_canonical_schema.up.sql:35-40,744-756`). Route seller `/api/v1/bank-accounts` menyediakan create, list, get, set default, dan soft delete (tanpa edit) dengan middleware `RequireActiveAccount` dan `RequireSellerIdentityMiddleware`, `BankAccountHandler` (`routes_core.go:686-701`; `bank_account_handler.go:119-308`). `BankAccountService`/`BankAccountRepository` adalah satu-satunya writer `bank_accounts` di source non-test; tidak ditemukan writer langsung lain.

**FAKTA —** Review admin berada di route `/api/v1/admin/bank-accounts/pending` dan `/api/v1/admin/user-verifications/:user_id/bank-accounts/:bank_account_id/{approve,reject}` dengan capability `seller.verification.review` — capability yang sama dengan review KYC (`routes_core.go:862-873`; `capability.go:178-182`). `ApproveBankAccount` menolak self-review, mensyaratkan status `pending_review` dan KYC approved (`IsUserVerifiedTx`), lalu CAS ke `approved`; `RejectBankAccount` menolak self-review dan CAS ke `rejected` tanpa kewajiban reason. Audit review memakai `AdminAuditLogger.LogTx` (`bank_account_service.go:315-435`), tetapi **tidak ada outbox/event/notifikasi** untuk hasil review bank.

**FAKTA —** Terdapat beberapa gap langsung terhadap keputusan Owner/target:

1. **KYC gate penambahan rekening tidak ada**: `CreateBankAccount` hanya membuat entity + insert/opsional set default; tidak memeriksa `IsUserVerifiedTx` (`bank_account_service.go:120-161`; `bank_account.go:40-79`). `B-11` mewajibkan approved KYC sebelum menambah rekening.
2. **Kewenangan review bercampur**: review kepemilikan rekening memakai capability dan namespace route verifikasi yang sama dengan KYC (`B-07` mewajibkan pemisahan Finance vs Verification).
3. **Default tidak memeriksa status**: `SetDefaultBankAccount`/`canSetPrimaryBankAccount` hanya memeriksa kepemilikan, non-deleted, dan bukan default; pending/rejected dapat dijadikan default (dan `CreateBankAccount` dengan `is_default=true` dapat menetapkan pending sebagai default). Ini bertentangan dengan `B-06` (`bank_account_service.go:243-269`; `bank_account_handler.go:85-98`; `bank_account_repository.go:140-222`).
4. **Guard delete tidak spesifik rekening dan tidak lengkap**: query menghitung withdrawal seller berstatus `REQUESTED`/`PROCESSING` tanpa `bank_account_id` dan tanpa status in-flight lain (`bank_account_repository.go:264-279`). `B-06` melarang hapus selama withdrawal aktif bergantung pada rekening.
5. **Alasan rejection tidak wajib/disimpan**: `RejectBankAccount` menerima `reason` opsional, hanya menaruhnya di metadata audit jika tidak kosong, tidak menyimpannya di `bank_accounts`, dan UI admin `rejectBank` tidak mengirim reason (`admin_bank_account_handler.go:59-61,144-151`; `bank_account_service.go:401-430`; `useUserVerifications.ts:247-255`; `UserVerificationsPage.tsx:121-129`). `B-19` mewajibkan alasan penolakan + audit. Audit logger `nil` di service berperilaku no-op (tidak fail-closed) (`bank_account_service.go:412-414`).
6. **Tidak ada outbox/event/notifikasi bank**: transisi review/delete/default tidak menghasilkan event DOMAIN atau notifikasi user/admin (`B-19`). Event/audit P0-A telah **OWNER-APPROVED**; persetujuan arsitektur ini bukan persetujuan implementasi.
7. **Enkripsi at-rest belum ada**: `account_number` dan `withdrawals.account_number_snapshot` bertipe `text`/plaintext di source; masking hanya pada response API dengan `MaskAccountNumber` (Phase 0.2 Bank §4.4, §13(18); `000001:749,2401`; `masking/account_number.go:10-47`). `B-14` mewajibkan enkripsi DB, akses terbatas, masking API/UI, dan retensi yang angkanya belum diputuskan Owner.
8. **Daftar bank tidak tunggal/validasi registrasi tidak ada**: backend hanya memiliki `MidtransBankCodes` untuk adapter payout (`payout_client.go:858-900`); tidak ada endpoint/daftar canonical untuk client; mobile memakai daftar lokal 16 bank/e-wallet termasuk `MEGA`, `PANIN`, `GOPAY`, `OVO`, `DANA` sedangkan map provider hanya 13 kode lowercase; `CreateBankAccount` menerima `bank_code` apa pun non-empty (`add_bank_account_dialog.dart:42-59`; `bank_account.go:40-79`). `B-05`/`B-12` mewajibkan backend memiliki dan memvalidasi canonical list saat registrasi.
9. **Reset nama legal lintas domain**: `VerificationDocumentService` memanggil `ResetApprovedBankAccountsForUserTx` di dalam transaksi KYC saat trimmed `full_name` berubah; semua akun `approved` user diubah ke `pending_review` tanpa audit/event untuk bank (`verification_document_service.go:262-281`; `bank_account_repository.go:352-371`). Tidak ada reset pada KYC suspended/revoked/under_investigation (fakta source); `B-08` menetapkan gate tambah rekening/request withdrawal baru dan kontinuitas withdrawal approved/in-progress, tidak menetapkan aturan umum untuk semua perubahan rekening bank; mekanisme target review ulang nama legal tetap perlu kontrak eksplisit dan Open Question.
10. **Self-review**: source melarang admin mereview rekening miliknya (`account.UserID == actorID`), tetapi `OWNER_DECISIONS.md` belum memuat larangan self-review eksplisit; tetap OPEN QUESTION, bukan diklaim keputusan Owner.
11. **Snapshot withdrawal & interaksi approval**: request menyalin snapshot rekening (termasuk nomor) ke `withdrawals`; approval memvalidasi ulang `bank_account_id` harus milik seller, belum deleted, `approved`. Jika reset nama legal mengubah akun ke `pending_review`, approval withdrawal `REQUESTED` gagal `ErrWithdrawalBankAccountNotApproved`; worker/webhook tidak memeriksa ulang bank (`withdraw_service.go:402-445,535-605`; Phase 0.2 Bank §5.5).
12. **Klien**: mobile hanya mask dari backend, selalu mengirim `is_default:false`, memakai daftar bank lokal; admin menampilkan queue/detail dengan nomor masked dan perbandingan nama manual, tetapi reject tanpa reason dan capability sama dengan KYC; website tidak memiliki integrasi API bank/withdraw, hanya copy kebijakan payout/privasi.

**REKOMENDASI -** (1) Bank Account application service menjadi satu-satunya writer `bank_accounts`; data/lifecycle dimiliki Bank Account, kewenangan review kepemilikan dimiliki Finance melalui kontrak DC-30 dengan capability terpisah dari KYC; transisi status dieksekusi Bank Account; snapshot withdrawal dimiliki dan disimpan Withdrawal. (2) Tegakkan gate KYC approved pada create/add sesuai `B-11`; KYC suspended/revoked menolak penambahan rekening baru/request withdrawal baru; withdrawal approved/in-progress tetap berjalan sesuai `B-08` tanpa memperluas aturan tersebut menjadi semua perubahan bank account; mekanisme review ulang nama legal dan dampaknya terhadap withdrawal berjalan tetap OPEN. (3) Terapkan aturan default `B-06` (hanya approved yang boleh default; pending/rejected ditolak; hapus default tidak memindahkan default; seller memilih manual). (4) DC-35 menjadi guard delete berbasis rekening dan seluruh status in-flight yang disepakati, fail-closed dan atomik terhadap withdrawal request/approval. (5) Rejection reason wajib, tersimpan/teraudit, dikembalikan aman ke UI/notifikasi; audit fail-closed. (6) DC-34 menjadikan backend pemilik canonical list + validasi registrasi; client mengonsumsi kontrak backend; mapping provider di Integration/Payment. (7) DC-33 menetapkan enkripsi at-rest, masking, akses terbatas/teraudit, event/notifikasi via P0-A (rancangan) dengan kewajiban `B-13`/`B-19` tetap mengikat; retensi numerik menunggu Owner.

**OPEN QUESTION / UNVERIFIED -** Periode retensi numerik (`B-14`); kebijakan self-review Finance; prosedur/state review ulang setelah perubahan nama legal (termasuk dampaknya terhadap withdrawal yang sedang berjalan); race/atomisitas delete vs withdrawal aktif; race/uniqueness/locking pemilihan default; detail state machine/lifecycle yang belum ditetapkan Owner; kebijakan retensi/purge/anonimisasi data sensitif (tanpa restore rekening deleted/rejected); daftar canonical bank/e-wallet final & dukungan e-wallet; bukti runtime/DB live/worker/provider. Tidak ada build/test/DB live yang dijalankan.

---

## 3. Fakta Implementasi dan Bukti Source/Migration

> Seluruh bagian ini **FAKTA statis**; runtime/live **UNVERIFIED**.

### 3.1 Database, constraint, dan index

| Objek | Fakta path/baris |
|---|---|
| Enum `bank_account_status_enum` | Empat nilai: `pending_review`, `approved`, `rejected`, `deleted` (`backend/migrations/000001_canonical_schema.up.sql:35-40`). |
| Tabel `bank_accounts` | Kolom `id uuid PK default gen_random_uuid()`, `user_id uuid NOT NULL`, `bank_name text NOT NULL`, `bank_code text NOT NULL`, `account_number text NOT NULL`, `account_holder_name text NOT NULL`, `is_default boolean default false NOT NULL`, `status bank_account_status_enum default 'pending_review' NOT NULL`, `deleted_at timestamptz`, `created_at`, `updated_at` (`:744-756`). Tidak ada kolom alasan penolakan, reviewer/actor, enkripsi/versi key, atau metadata audit per-row. |
| Constraint `bank_accounts` | PK `(id)` (`:2439-2440`); UNIQUE `(user_id, id)` (`:2441-2442`); partial UNIQUE `(user_id) WHERE is_default = true AND deleted_at IS NULL` (`:2769`); index `(user_id, deleted_at) WHERE deleted_at IS NULL` (`:2770`); FK `user_id → users(id) ON DELETE CASCADE` (`:3113-3114`). Tidak ada UNIQUE nomor rekening, CHECK format/panjang nomor rekening, CHECK kode bank, atau CHECK keselarasan `status`/`deleted_at`/`is_default`. |
| `withdrawals` (keterkaitan Bank Account) | Kolom `bank_account_id`, snapshot `bank_name_snapshot`, `bank_code_snapshot`, `account_number_snapshot`, `account_holder_snapshot`, `status withdrawal_status_enum`; CHECK `fee_amount >= 0`, `amount - fee_amount >= 10000`, `amount > 0`; FK composite `(seller_id, bank_account_id) REFERENCES bank_accounts(user_id, id) ON DELETE RESTRICT` (`:2390-2416,3467-3468`); index `bank_account_id` (`:2771`); unique partial `idempotency_key` (`:3033`). Komentar DDL menyatakan snapshot immutable evidence (`:2415-2416`). |
| `withdrawal_status_enum` | 12 nilai: `REQUESTED`, `PROCESSING`, `SUBMITTED`, `SETTLING`, `SETTLED`, `FAILED_RETRYABLE`, `FAILED_FINAL`, `PILOT_BLOCKED`, `COMPLETED`, `FAILED`, `SUBMISSION_UNCERTAIN`, `AWAITING_APPROVAL` (`:343-356`). |
| `admin_audit_logs` | `id`, `actor_id`, `action_type`, `target_type`, `target_id`, `metadata jsonb`, `created_at`; index actor/action/target/time (Phase 0.2 Bank §4.1; DDL `:643-651,2750-2753`). |
| `outbox` | Merupakan jalur notifikasi event lainnya; tidak ditemukan event bank account di source (Phase 0.2 Bank §3.5, §13(14)). |

### 3.2 Entity, status, dan validasi input

**FAKTA** (`backend/internal/finance/bankaccount/entity/bank_account.go:10-79`):

- Status entity identik dengan enum DB: `pending_review`, `approved`, `rejected`, `deleted` (`:14-23`).
- `NewBankAccount` hanya menolak `user_id == uuid.Nil` dan string kosong untuk `bank_name`, `bank_code`, `account_number`, `account_holder_name`; tidak trim, tidak memvalidasi format/digit/panjang nomor rekening, tidak memvalidasi kode bank terhadap daftar/provider, tidak mengecek duplikat nomor rekening; selalu `IsDefault: false`, `Status: pending_review` (`:40-79`).

### 3.3 Service, repository, dan route aktual

| Area | Fakta path/baris |
|---|---|
| Route user | Grup `/api/v1/bank-accounts` memakai `RequireActiveAccount(db.Pgx())` (aktif + email verified) lalu `RequireSellerIdentityMiddleware(deps.RoleChecker)`; route `POST ""`, `GET ""`, `GET /:id`, `PATCH /:id/default`, `DELETE /:id`; tidak ada route edit/PUT (`routes_core.go:686-701`). `RequireSellerIdentityMiddleware` memakai `roleChecker.IsSeller` yang mengecek keberadaan `seller_subscriptions` active/expired (`middleware/role_middleware.go:116-150`; Phase 0.2 Bank §5.1). |
| Create | `BankAccountHandler.CreateBankAccount`: `sellerID` dari auth context (body `seller_id` tidak ada), validasi binding body, panggil `CreateBankAccount` dalam tx (`bank_account_handler.go:119-163`). `BankAccountService.CreateBankAccount`: buat entity `pending_review`, `repo.Create`, jika `input.IsDefault` panggil `repo.SetDefaultBankAccount`, log (`bank_account_service.go:120-161`). Tidak ada cek KYC, tidak ada validasi bank code/format, tidak ada cek duplikat, tidak ada audit/outbox. |
| List/Get | `ListSellerBankAccounts` membaca semua akun `deleted_at IS NULL` urut default lalu newest (`bank_account_repository.go:105-138`); `GetBankAccount` cek ownership `UserID == sellerID` (`bank_account_service.go:167-182`). Response `BankAccountResponse` memasking `account_number` dengan `masking.MaskAccountNumber`, menampilkan `account_holder_name`, `status`, `is_default`, `can_set_primary` (`bank_account_handler.go:66-113`). |
| Masking | `MaskAccountNumber`: hanya 4 digit terakhir terlihat untuk nomor >4 digit (`1234567890 → ******7890`), ≤4 digit semua dimasking, non-digit dibuang, input kosong → kosong (`backend/internal/platform/masking/account_number.go:10-47`). Tidak ada endpoint/admin untuk melihat nomor asli di source bank account. |
| Set default | `BankAccountService.SetDefaultBankAccount` cek akun ada & milik seller, tanpa memeriksa `status` (`bank_account_service.go:243-269`). `canSetPrimaryBankAccount` hanya menolak actor tidak memiliki, deleted, atau sudah default (`bank_account_handler.go:85-98`). `BankAccountRepository.SetDefaultBankAccount` mengunci semua akun aktif seller `FOR UPDATE`, validasi target ada/aktif, unset default lama bila ada, set target default; partial unique index DB menjaga satu default aktif (`bank_account_repository.go:140-222`; `000001:2769`). Tidak ada audit/outbox. |
| Delete | `BankAccountService.DeleteBankAccount` memanggil `SoftDeleteBankAccount` (`bank_account_service.go:275-290`). Repository mengunci akun berdasarkan `id` dan `user_id`, tolak jika sudah `deleted`, lalu menghitung `withdrawals` `WHERE seller_id = $1 AND status IN ('REQUESTED','PROCESSING')` (tidak memfilter `bank_account_id`), dan bila >0 tolak; lalu `UPDATE bank_accounts SET status='deleted', is_default=false, deleted_at=now(), updated_at=now()` (`bank_account_repository.go:224-293`). Tidak ada hard delete/restore di source non-test; delete default tidak memilih pengganti; tidak ada audit/outbox. |
| Admin queue | Route `GET /api/v1/admin/bank-accounts/pending` capability `seller.verification.review` (`routes_core.go:865-867`). `ListPendingReview` query `bank_accounts` `deleted_at IS NULL AND status='pending_review'` JOIN `user_verifications` (`full_name`,`status`) dan `user_profiles` (`username`) — SQL lintas tabel/domain langsung (`bank_account_repository.go:373-417`). Response memasking `account_number`; menampilkan `full_name`, `kyc_status`, `username`, bank info, holder name, status (`admin_bank_account_handler.go:44-118`). |
| Admin detail pembaca | `AdminVerificationHandler.GetDetail` membaca daftar akun aktif lewat `BankAccountsReader.ListActiveAccountsBySeller` secara fail-open (error → daftar kosong) dan menampilkan `bank_name`, `bank_code`, `account_number` masked, `account_holder_name`, `is_default`, `status` (`admin_verification_handler.go:225-248,282-289`; `verification_dtos.go:176-215`). |
| Admin approve | `ApproveBankAccount`: cek capability `seller.verification.review` (`requireReviewAuthority`), lock `GetByIDForUpdate`, cek `account.UserID == userID`, tolak self-review `account.UserID == actorID`, wajib `pending_review`, wajib `verifChecker` tidak nil dan `IsUserVerifiedTx` true, CAS `pending_review → approved`, audit `bank_account_approved` (`bank_account_service.go:296-361`). |
| Admin reject | `RejectBankAccount`: cek capability, lock, ownership, self-review, wajib `pending_review`, **tidak** memeriksa KYC, CAS `pending_review → rejected`, audit `bank_account_rejected` dengan reason opsional (`bank_account_service.go:365-402`). Handler body `{reason}` opsional (`admin_bank_account_handler.go:59-61,128-167`). |
| Audit review | `auditReviewTx` metadata: `user_id`, `bank_account_id`, `bank_name`, `bank_code`, `account_holder_name`, `status_before`, `status_after`, dan `reason` hanya bila tidak kosong untuk reject; tidak memuat nomor rekening; memakai `LogTx`; **jika `auditLogger == nil` return nil (no-op)** (`bank_account_service.go:404-435`). Tidak ada outbox/event/notifikasi. |
| Wiring | `bankAccountService.SetReviewDependencies(verificationService, capabilityChecker, adminAuditLogger)`; `AdminVerificationHandler.SetBankAccountReader(db.Pgx(), bankAccountRepo)`; `verificationDocumentService.SetApprovedBankAccountResetter(bankAccountService)` (`backend/internal/serverboot/dependencies.go` area 2335-2453). |

### 3.4 KYC, legal name, dan review ulang

**FAKTA:**

- `VerificationDocumentService.driveUserLifecycleSubmitTx` locks `user_verifications` row (`GetForUpdate`), lalu bila `strings.TrimSpace(v.FullName) != fullName` (nama legal berubah) dan state submit mengizinkan, ia memanggil `bankAccountResetter.ResetApprovedBankAccountsForUserTx(ctx, tx, userID)` di transaksi yang sama; jika resetter nil → fail-closed (`verification_document_service.go:242-282`).
- Reset hanya mengubah baris `bank_accounts` milik user dengan `status = 'approved'` menjadi `pending_review`; `rejected`, `pending_review`, `deleted`, dan user lain tidak berubah (`bank_account_repository.go:352-371`). Tidak ada audit/outbox untuk reset bank ini (hanya log info di service).
- Reset tidak terjadi pada downgrade KYC (`suspended`/`revoked`/`under_investigation`) karena hanya dipicu oleh submit ulang dengan perubahan `full_name` (Phase 0.2 Bank §5.5). `B-08` menetapkan bahwa perubahan status KYC membatasi penambahan rekening baru dan request withdrawal baru, serta withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked; aturan tersebut tidak diperluas menjadi semua perubahan bank account, dan perilaku rekening existing selain ketentuan `B-08` tetap tidak ditetapkan (OPEN).
- Approve bank memeriksa `IsUserVerifiedTx` (`user_verifications.status == approved`; `verification_service.go:589-604`); create bank **tidak** memeriksa KYC.
- Perubahan nama legal menyebabkan akun approved kembali `pending_review`; withdrawal `REQUESTED` yang menunjuk akun tersebut akan gagal saat approval karena validasi akun harus `approved` (`withdraw_service.go:548-599`; Phase 0.2 Bank §5.5). Worker/webhook tidak memeriksa ulang KYC/status bank (`Phase 0.2 Bank §7.4`).
- Admin UI membandingkan `detail.full_name` vs `ba.account_holder_name` secara manual; approve button disabled bila `detail.status !== 'approved'` (KYC status); reject tanpa input reason (`UserVerificationsPage.tsx:238-301,557-575`; `useUserVerifications.ts:121-129,233-255`).

### 3.5 Daftar bank/e-wallet dan validasi

**FAKTA:**

- Backend tidak memiliki endpoint/API daftar bank canonical yang ditemukan pada `routes_core.go` (pencarian route hanya menemukan route bank-account user/admin); tidak ada validasi `bank_code` pada create bank account (`bank_account.go:40-79`; `bank_account_service.go:120-161`).
- `backend/pkg/midtrans/payout_client.go:858-900` memiliki `MidtransBankCodes` 13 kode lowercase: `bca`, `mandiri`, `bri`, `bni`, `cimb`, `permata`, `danamon`, `muamalat`, `syariah` (mapped ke `bsi`), `bsi`, `jago`, `ocbc`, `btn`; `IsValidBankCode`/`NormalizeBankCode` dipakai adapter payout (`midtrans_payout_gateway.go:332,429-443,508-550`).
- Mobile `add_bank_account_dialog.dart:42-59` memiliki daftar lokal 16 bank/e-wallet uppercase: `BCA`, `MANDIRI`, `BRI`, `BNI`, `CIMB`, `PERMATA`, `DANAMON`, `BTN`, `MEGA`, `PANIN`, `OCBC`, `BSI`, `MUAMALAT`, `GOPAY`, `OVO`, `DANA`. Mobile selalu mengirim `isDefault: false` (`add_bank_account_dialog.dart:217-225`; Phase 0.2 Bank §10.1).
- Kode `MEGA`, `PANIN`, `GOPAY`, `OVO`, `DANA` tidak ada di `MidtransBankCodes`; `ValidatePayoutRequest` di adapter menolak bank code yang tidak didukung sebagai kegagalan permanen saat payout (`midtrans_payout_gateway.go:508-550`; `payout_client.go:858-896`). Backend create menerima kode tersebut; runtime provider **UNVERIFIED**. Dukungan e-wallet belum ditetapkan Owner/dokumen.

### 3.6 Snapshot withdrawal, delete guard, dan interaksi aktif

**FAKTA:**

- Request withdrawal mengambil akun default seller `GetDefaultBySeller` dengan lock `FOR UPDATE` dan mensyaratkan `status == approved` (`withdraw_service.go:402-418`; `bank_account_repository.go:73-103`), lalu `CreateWithIdempotency` menyalin `BankName`, `BankCode`, `AccountNumber`, `AccountHolderName` ke kolom snapshot `withdrawals` dalam transaksi yang sama (`withdraw_service.go:402-445`; `withdraw_repository.go:228-261`).
- Approval withdrawal mengunci `withdrawals`, memeriksa `bank_account_id` milik seller, `DeletedAt == nil`, dan `status == approved`; jika tidak, mengembalikan `ErrWithdrawalBankAccountNotApproved` (`withdraw_service.go:548-599`). Snapshot tidak diubah oleh reset/delete.
- Delete account guard: lock `bank_accounts` row, lalu count withdrawals seller `status IN ('REQUESTED','PROCESSING')` tanpa `bank_account_id`; status `SUBMITTED`, `SETTLING`, `AWAITING_APPROVAL`, `SUBMISSION_UNCERTAIN`, `FAILED_RETRYABLE`, `PILOT_BLOCKED`, `COMPLETED`, `SETTLED`, `FAILED`, `FAILED_FINAL` tidak dihitung; pembatasan tidak membedakan akun yang ditunjuk withdrawal (`bank_account_repository.go:264-279`).
- FK composite `(seller_id, bank_account_id) → bank_accounts(user_id, id) ON DELETE RESTRICT` mencegah hard delete bila ada withdrawal yang menunjuk akun; soft delete tidak menghapus row sehingga FK tidak menghalangi (`000001:3467-3468`; `bank_account_repository.go:281-287`).
- Partial unique index `idx_bank_accounts_user_active_default_unique` menjaga satu default aktif per user (`000001:2769`). Delete default men-set `is_default=false`; tidak ada pemilihan pengganti otomatis (`bank_account_repository.go:281-287`); setelah itu withdrawal baru tanpa default gagal `ErrNoDefaultBankAccount` (`withdraw_service.go:402-408`). Ini sejalan dengan `B-06` (seller memilih pengganti manual).

### 3.7 Audit, outbox, event, dan notifikasi

**FAKTA:**

- Audit admin bank review: `LogTx` `bank_account_approved`/`bank_account_rejected` dengan metadata tanpa nomor rekening; tidak ada audit untuk create/set-default/delete oleh seller (hanya structured log) (`bank_account_service.go:153-158,264-268,285-289,404-435`).
- Tidak ada outbox/event untuk bank account di `BankAccountService`/`BankAccountRepository`; pencarian event di notification worker hanya menemukan event KYC dan withdrawal, tidak ada event bank account (Phase 0.2 Bank §5.4, §13(14); `notification_worker.go` dan `notification_worker_finance.go` tidak memuat event bank).
- `B-19` mewajibkan notifikasi user untuk perubahan penting bank dan notifikasi admin untuk tugas actionable; `B-13` mewajibkan audit tindakan admin penting; P0-A (AuditPort/Outbox) telah **OWNER-APPROVED** sebagai referensi desain — persetujuan arsitektur bukan persetujuan implementasi/event catalog final.

### 3.8 Client aktual (Mobile/Admin/Website)

| Client | Fakta path/baris |
|---|---|
| Mobile | Route `/seller/bank-accounts` (`route_paths.dart:125`; `seller_module.dart:141-143`; `seller_earnings_screen.dart:342-371`). Repository `GET/POST/DELETE/PATCH /bank-accounts`; tidak ada update (`bank_account_repository_impl.dart:7-129`). Entity 4 status dan field `status`, `isDefault`, `accountNumber`, `canSetPrimary` (`bank_account_entity.dart:3-114`). Dialog menambah dari daftar 16 lokal, validasi nomor digit min 8/max 20, holder min 3, selalu `isDefault:false` (`add_bank_account_dialog.dart:42-59,94-132,209-248`). Kartu menampilkan badge status, nomor rekening yang sudah dimasking backend, nama bank/akun, nama pemilik; tombol Set Primary hanya jika `canSetPrimary` backend; tombol delete selalu ada (`bank_account_card_widget.dart:94-216`; `bank_account_screen.dart:103-209`). Error dipetakan generik ke `BankAccountFailure` (`bank_account_repository_impl.dart:46-110`); tidak ada penanganan `KYC_APPROVED_REQUIRED`/reason rejection karena backend belum punya. |
| Admin (React/Vite) | Halaman `/users/verifications` capability `seller.verification.review`; menampilkan section “Pending Bank Account Reviews” dari `GET /api/v1/admin/bank-accounts/pending` (nomor masked) dan modal detail user dengan daftar bank account (nomor masked, status, default, holder, KYC legal name, tombol approve/reject) (`App.tsx:193-202`; `UserVerificationsPage.tsx:238-307,444-599`; `lib/api/sellers.ts:143-188`; `types/user-verification.ts:42-115`). Reject UI tidak mengirim reason (`useUserVerifications.ts:247-255`; `UserVerificationsPage.tsx:121-129`). Approve disabled bila KYC status `detail.status !== 'approved'` (`UserVerificationsPage.tsx:275-279`). Tidak ada halaman/form untuk default/delete bank seller di admin; admin detail hanya baca/approve/reject. |
| Website (Next.js) | Tidak ditemukan XHR/API `/bank-accounts`, `/withdraw`, `/admin/bank-accounts`; hanya copy kebijakan seller-policy (payout ke rekening terverifikasi/utama, ditinjau admin, penolakan mengembalikan dana) dan privacy (data rekening pembayaran, retensi) menurut Phase 0.2 Bank §10.3 (`apps/web/src/app/seller-policy/page.tsx:182-190`; `privacy/page.tsx:73,139`). Render runtime **UNVERIFIED**. |

---

## 4. Ownership dan Single-Writer Authority

### 4.1 Kepemilikan target

**REKOMENDASI** (mengikuti `TARGET_ARCHITECTURE.md` §5–§6 dan `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`):

| Data/agregat | Pemilik target | Jalur tulis yang diizinkan | Bukan wewenang |
|---|---|---|---|
| `bank_accounts` (data, status, default flag, soft delete) | **Bank Account** | Bank Account application service/repository internal untuk create/transisi/default/soft delete; transisi review melalui kontrak DC-30 (Finance authority meminta, Bank Account mengeksekusi); menyediakan data rekening untuk kebutuhan withdrawal melalui DC-32; reset/review-ulang nama legal melalui kontrak/event eksplisit (bukan tulis langsung Verification) | Bukan milik Verification/Finance/Withdrawal/Admin delivery; tidak ditulis via SQL lintas domain; tidak memiliki/menyimpan snapshot withdrawal. |
| Kewenangan review kepemilikan rekening | **Finance** (DC-30, capability terpisah dari KYC) | Command review Finance (approve/reject) dengan capability Finance review; eksekusi status oleh Bank Account via kontrak | Bukan review KYC Verification; bukan capability `seller.verification.review`; bukan admin role bypass. |
| Canonical bank/e-wallet list & validasi bank code | **Bank Account** (backend canonical; mapping dukungan provider di Integration/Payment) | Bank Account application/service katalog; validasi saat registrasi; mapping provider via ACL Integration/Payment | Bukan daftar hardcoded client; bukan milik provider; tidak menawarkan metode tak didukung (`B-05`/`B-12`). |
| Legal identity/KYC status & evidence | **Verification/KYC** (P0-C) | Hanya Verification application service; diekspos via DC-18/DC-19/DC-22 | Bank Account hanya mengonsumsi contract (status approved untuk gate add/approve; `full_name` via DC-19 untuk review; tanpa NIK/fingerprint/evidence). |
| `withdrawals`, snapshot withdrawal | **Withdrawal** (DC-29/DC-36–DC-38; P0-D.1 sudah mengatur ledger/siklus dana) | Withdrawal application service/repository memiliki dan menyimpan snapshot withdrawal; data rekening diperoleh dari Bank Account via DC-32; event DC-36 | Bank Account tidak menulis withdrawal dan tidak memiliki/menyimpan snapshot withdrawal; Withdrawal tidak menulis `bank_accounts` langsung. |
| `users`, `account_status`, role, seller authority facts | **Identity & Access** (`B-16`/`B-17`) dan **Commerce/Seller** (`B-01`/`B-15`, PRELIMINARY) | Contract Identity/Commerce; Platform/Capability menegakkan | Bank Account tidak memiliki seller authority/account status. |
| Capability catalog/grants, config, masking, outbox/audit | **Platform/Governance** (`B-17`; P0-B/P0-A) dan **Governance & Audit** | Platform/Governance use case; AuditPort transaksi (rancangan P0-A; kewajiban `B-13`/`B-19` mengikat) | Bank Account tidak memiliki capability catalog atau audit store. |
| Provider mapping & payout rail | **Integration/Payment** (ACL, DC-38/DC-50; PRELIMINARY) | Adapter provider; mapping canonical code → provider code; tidak memiliki daftar produk canonical | Bukan pemilik `bank_accounts`/canonical product list; production gate `B-05`/`B-12`. |

### 4.2 Aturan single-writer

**REKOMENDASI:**

1. **Bank Account application service** adalah satu-satunya jalur tulis `bank_accounts` (create, status transition, default flag, soft delete) dan menyediakan data rekening untuk kebutuhan withdrawal melalui kontrak DC-32. Withdrawal memiliki dan menyimpan snapshot-nya sendiri pada `withdrawals`; snapshot bukan data/jalur tulis milik Bank Account. Repository Bank Account adalah detail internal; tidak boleh diimpor/dipanggil handler domain lain/worker/webhook.
2. **Review authority terpisah:** Finance memiliki kewenangan & capability review kepemilikan rekening; Bank Account menjalankan transisi status melalui kontrak DC-30. Admin delivery hanya memanggil command/query contract; tidak SQL langsung; `SystemCallerID` bukan bypass (`B-20`).
3. **Tidak ada tulis lintas domain:** Verification tidak boleh menulis `bank_accounts` dalam transaksi KYC; perubahan nama legal dipublikasikan via event/command (DC-22/DC-30/DC-32) yang diproses Bank Account/Finance sesuai kontrak, dengan konsistensi/atomicity yang disepakati (detail transaksi lintas-domain masih OPEN; target tidak mengasumsikan auto-reset tanpa keputusan). Withdrawal membaca via DC-32/DC-35, bukan repository direct.
4. **Admin/worker/webhook** bukan authority: worker/reconciliation internal tidak menulis `bank_accounts`; admin tidak melakukan SQL/delete/approve di luar command service.
5. **Penegakan:** architecture/import test, ownership registry, code review; target modular monolith dengan batas modul ditegakkan (`TARGET_ARCHITECTURE.md` §4/§7). Implementasi bertahap; tidak ada perubahan source di P0-D.2.

### 4.3 Authority keputusan dan tanggung jawab kontrak

- **Bank Account** memiliki state machine aktual (`pending_review`→`approved`/`rejected`, `deleted`, reset/review-ulang), aturan default/delete/add-only, validasi katalog bank, dan invariant kepemilikan data.
- **Finance** memiliki keputusan review kepemilikan rekening (approve/reject) dan capability review terpisah; tidak memiliki row `bank_accounts` maupun nomor rekening asli.
- **Verification** memiliki status/legal identity KYC (`user_verifications.status`, `full_name`); Bank Account mengonsumsi lewat DC-18/DC-19/DC-22.
- **Withdrawal** memiliki `withdrawals` dan menyimpan snapshot withdrawal; DC-35 menyediakan query active-use ke Bank Account; DC-32 menyediakan query default/eligible dan data rekening yang diperlukan withdrawal.
- **Platform/Governance** memiliki catalog capability/grants, masking/proyeksi sensitif (DC-17), config; menegakkan capability tanpa memiliki aturan Bank Account.
- **Audit/Event:** kewajiban `B-13` dan `B-19` mengikat; implementasi mekanisme AuditPort/Outbox mengacu pada P0-A yang telah **OWNER-APPROVED**; persetujuan arsitektur bukan persetujuan implementasi.

---

## 5. Target Lifecycle dan State Transition

### 5.1 State machine target (REKOMENDASI; batas OPEN ditandai)

**FAKTA status source:** `pending_review`, `approved`, `rejected`, `deleted` (`bank_account.go:10-23`; enum DB). **KEPUTUSAN OWNER:** add-only; data salah → tambah baru + review; hapus hanya jika tidak dipakai withdrawal aktif; hapus default tidak memindahkan default (seller pilih pengganti); pending/rejected tidak boleh default; deleted/rejected tidak dapat direstore, ajukan ulang + review (`B-06`); approved KYC wajib sebelum menambah rekening; suspended/revoked mencegah penambahan baru; perubahan status KYC membatasi penambahan rekening baru dan request withdrawal baru, serta withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked; aturan itu tidak diperluas menjadi semua perubahan bank account; perubahan nama legal membutuhkan review ulang sebelum withdrawal berikutnya (`B-08`/`B-11`).

| Dari | Ke | Pemicu yang diusulkan | Aturan/guard | Status |
|---|---|---|---|---|
| (baru) | `pending_review` | Seller create bank account | Wajib seller identity/aktif sesuai gate Identity/Commerce; **wajib KYC approved** (`B-11`); validasi canonical bank code (`B-05`/`B-12`); input tervalidasi; bank code/nomor belum tentu unik; tidak ada edit in-place; optional default hanya jika aturan default terpenuhi (pending tidak boleh default → create dengan `is_default` harus ditolak atau diabaikan sebagai error; jangan menetapkan pending sebagai default). | **REKOMENDASI** (`B-06`/`B-11` mengikat; detail error/validasi OPEN) |
| `pending_review` | `approved` | Review Finance approve (DC-30) | Capability review Finance (terpisah KYC); actor terotorisasi; self-review policy OPEN; status harus `pending_review` (CAS/idempoten); KYC approved (`B-11`); hasil validasi kecocokan nama pemilik sesuai `B-05`; audit `B-13`; event/notifikasi `B-19`. | **REKOMENDASI/KEPUTUSAN OWNER** (capability split & audit/reason mengikat; prosedur/self-review OPEN) |
| `pending_review` | `rejected` | Review Finance reject (DC-30) | Capability review Finance; **alasan penolakan wajib** dicatat+audit (`B-19`/`B-13`); status `pending_review`; idempoten; alasan aman dikembalikan/ditampilkan sesuai kontrak; event/notifikasi; tidak ada nomor rekening lengkap. | **REKOMENDASI/KEPUTUSAN OWNER** (reason wajib mengikat; format/katalog alasan OPEN) |
| `approved` | `pending_review`/state perlu review ulang | Perubahan nama legal KYC (DC-22) | `B-08`: nama legal berubah → review ulang rekening approved sebelum withdrawal berikutnya. Mekanisme/state/trigger persis (reset otomatis via command/event vs state terpisah) **OPEN QUESTION**; dampak perubahan nama legal terhadap withdrawal yang sedang berjalan **OPEN QUESTION** (jangan mengasumsikan pembatalan/reset/nonaktif); source saat ini reset semua approved → pending_review dalam tx KYC (fakta gap/kontrak). | **KEPUTUSAN OWNER prinsip; desain & dampak in-flight OPEN** |
| status aktif apa pun (kecuali sudah deleted) | `deleted` | Seller soft delete | Hanya jika tidak ada withdrawal aktif yang bergantung pada rekening (DC-35; definisi status aktif OPEN); tidak ada restore; `is_default=false`; default tidak dipindahkan otomatis (seller pilih pengganti); guard atomik terhadap withdrawal request/approval (OPEN race detail); audit/observability. | **REKOMENDASI/KEPUTUSAN OWNER** (`B-06` mengikat; lock/race OPEN) |
| `deleted`/`rejected` | status lain | — | **Dilarang restore** (`B-06`); seller harus membuat rekening baru (`pending_review`) dan review Finance. | **KEPUTUSAN OWNER** |
| `approved` (atau status valid) | default flag berubah | Seller set default manual | Hanya akun milik seller, non-deleted, **approved**; pending/rejected ditolak (`B-06`); satu default aktif per seller (partial unique index); perubahan default tidak otomatis memilih pengganti saat delete; tidak ada edit data rekening. | **REKOMENDASI/KEPUTUSAN OWNER** (default rule mengikat; race/audit detail OPEN) |
| KYC downgrade (suspended/revoked/under_investigation) | status rekening tidak berubah otomatis (fakta source; aturan target untuk rekening existing OPEN) | Perubahan status KYC | `B-08`/`B-11`: mencegah penambahan rekening baru dan request withdrawal baru; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked. Aturan ini **tidak diperluas** menjadi semua perubahan bank account; perilaku rekening existing selain ketentuan `B-08` tidak ditetapkan Owner (OPEN). | **KEPUTUSAN OWNER (gate baru & continuity withdrawal); detail rekening OPEN** |

**Catatan lifecycle OPEN:** detail state machine yang belum ditetapkan Owner (mis. apakah akun `pending_review`/`rejected` boleh dihapus seller, representasi state review-ulang, transisi dari status yang belum ada) serta kebijakan retensi/purge/anonimisasi data sensitif tidak diisi dengan asumsi; dicatat di `OQ-P0D2-03`, `OQ-P0D2-06`, `OQ-P0D2-07` (dengan rekening `deleted`/`rejected` tetap tidak dapat direstore sesuai `B-06`).

### 5.2 Invariant lifecycle (target)

**REKOMENDASI** — berlaku dan dapat ditelusuri ke `B-05`/`B-06`/`B-07`/`B-08`/`B-11`/`B-14`/`B-19`:

1. **INV-BA-01:** setiap penambahan rekening baru selalu mulai `pending_review`; hanya review Finance yang dapat mengubah ke `approved`/`rejected`; tidak ada auto-approval.
2. **INV-BA-02:** create/add memerlukan KYC approved (`B-11`); KYC suspended/revoked mencegah add baru; gate tidak boleh gagal terbuka.
3. **INV-BA-03:** rekening add-only; tidak ada update field rekening (bank_name, bank_code, account_number, account_holder_name) in-place; koreksi = akun baru + review; tidak ada restore dari deleted/rejected.
4. **INV-BA-04:** `pending_review`/`rejected` tidak boleh `is_default=true`; hanya akun approved milik seller yang dapat menjadi default; maksimal satu default aktif per seller; delete default tidak memindahkan default otomatis.
5. **INV-BA-05:** delete hanya diizinkan bila tidak ada withdrawal aktif yang bergantung pada rekening tersebut (DC-35); guard fail-closed dan konsisten terhadap race pembuatan/approval withdrawal; status `deleted` tidak dapat dikembalikan.
6. **INV-BA-06:** rejection reason wajib, dicatat/teraudit, aman (tanpa nomor rekening/NIK/secret); keputusan review idempoten/CAS; self-review policy sesuai klarifikasi Owner.
7. **INV-BA-07:** nomor rekening dan snapshot terenkripsi at-rest (`B-14`), API/UI/log/event/audit masked/tanpa nomor lengkap; akses nomor asli restricted role/business need/audited; retensi menunggu angka Owner.
8. **INV-BA-08:** validasi bank code saat registrasi terhadap canonical list backend; metode tidak didukung tidak ditawarkan; mapping provider di Integration/Payment; tidak ada kredensial provider di API.
9. **INV-BA-09:** semua transisi penting menghasilkan event/notifikasi sesuai `B-19` dan audit `B-13`; internal retry/worker/reconciliation tidak membuat notifikasi user; event envelope/AuditPort mengikuti P0-A (OWNER-APPROVED); persetujuan arsitektur bukan persetujuan implementasi.
10. **INV-BA-10:** tidak ada tulis `bank_accounts` lintas domain; seluruh perubahan melalui Bank Account application service/contract; tidak ada SQL langsung dari Verification/Admin/Withdrawal/worker.

---

## 6. Spesifikasi Kontrak DC-30, DC-32, DC-33, DC-34, dan DC-35

> Kontrak berikut adalah kontrak semantik/teknis target (provider, consumer, operasi, input/output, invariant, forbidden, error, acceptance criteria), bukan endpoint/DTO/DDL final. **DC-31** tidak dijelaskan ulang di sini karena sudah berstatus OWNER-APPROVED pada P0-D.1.

### 6.1 DC-30 — Finance Bank Ownership Review Authority

- **Tujuan:** menetapkan kewenangan review kepemilikan rekening oleh Finance dengan capability dan kontrak yang terpisah dari review KYC Verification (`B-07`), serta keputusan approve/reject yang beralasan dan teraudit (`B-05`, `B-13`, `B-19`).
- **Provider → Consumer:** Finance (review authority/capability) → Bank Account (eksekusi transisi status), Admin/Finance delivery (command/query composition).
- **Konsep operasi:**
  - query kandidat review kepemilikan rekening (status `pending_review`/perlu review ulang) dengan data masked + konteks legal identity KYC yang diperlukan (nama legal/status via DC-19, bukan NIK/fingerprint/evidence);
  - command `approve` dan `reject` untuk rekening;
  - query hasil review/idempotensi.
- **Input minimum:** `bank_account_id`, `owner/seller_id`, `reviewer actor_id`, capability Finance review, keputusan (`approve`/`reject`), `reason` wajib untuk reject (dan reason bila relevan untuk approve/audit), referensi bukti/perbandingan nama legal (status/legal identity reference, bukan NIK/evidence mentah), idempotency/request reference, correlation ID.
- **Output minimum:** `bank_account_id`, transisi status (`pending_review → approved/rejected`), referensi audit, hasil idempoten/conflict, error terstruktur; **tanpa** nomor rekening lengkap, NIK, token, secret.
- **Invariant/aturan:**
  1. capability review Finance terpisah dari capability review KYC (`B-07`); aktor harus terotorisasi dan teraudit; `SystemCallerID` tidak boleh melewati security checks (`B-20`).
  2. approve mensyaratkan KYC approved untuk user pemilik (`B-11`; source memakai `IsUserVerifiedTx`); reject tidak mengubah KYC; keputusan hanya dari status yang diizinkan (CAS/idempoten; sudah direview → conflict, bukan overwrite).
  3. reject wajib alasan yang dapat diaudit dan aman ditampilkan (`B-19`/`B-13`); format/katalog final OPEN.
  4. self-review policy mengikuti klarifikasi Owner (source melarang `actor == owner`; `OWNER_DECISIONS.md` belum memuat eksplisit — OPEN QUESTION, jangan dianggap keputusan Owner).
  5. bukti kecocokan nama pemilik vs legal identity KYC: manual Finance tahap awal (`B-05`); backend tidak boleh mengklaim perbandingan otomatis yang belum ada; field/evidence minimum OPEN.
  6. transisi dieksekusi Bank Account (bukan Finance menulis tabel); audit transaksional; event hasil via DC-33; tidak ada perubahan ledger/withdrawal.
- **Forbidden:** memakai capability `seller.verification.review` untuk review kepemilikan rekening; review otomatis tanpa keputusan Owner; approve/reject di luar state yang sah; menyimpan/mengirim nomor rekening lengkap/NIK di audit/event/response; menulis `bank_accounts` dari handler/Finance langsung; self-review bila dilarang setelah klarifikasi; `SystemCallerID` bypass.
- **Error minimum:** `not_found`, `forbidden/missing_capability`, `self_review_forbidden` (jika/berlaku), `kyc_not_approved`, `already_reviewed/conflict`, `reason_required`, `invalid_state`, `idempotency_conflict`.
- **Acceptance criteria:** capability terpisah teruji; KYC prerequisite terbukti; reject reason wajib tersimpan/teraudit/aman; approve/reject idempoten/CAS; self-review policy terdokumentasi sesuai keputusan Owner; audit transaksional fail-closed; event/notifikasi sesuai DC-33; tidak ada full account number/NIK di response/event/audit; tidak ada state transition di luar Bank Account.

### 6.2 DC-32 — Bank Account Lifecycle

- **Tujuan:** Bank Account memiliki data/lifecycle/ownership rekening; menyediakan query default/eligible/status dan data rekening untuk kebutuhan Withdrawal (Withdrawal sendiri yang memiliki dan menyimpan snapshot withdrawal); menegakkan add-only/default/delete/no-restore/KYC gate/validasi canonical list; data sensitif mengikuti DC-33.
- **Provider → Consumer:** Bank Account → Withdrawal, Admin BFF/Finance delivery (masked read); mengonsumsi Verification DC-18/DC-19 dan Finance review DC-30.
- **Konsep operasi:**
  - create/add rekening (seller); list/get rekening milik seller; query akun default/eligible/data rekening untuk Withdrawal; set default; delete rekening; penyediaan data rekening untuk pembuatan withdrawal (data sensitif ditangani sesuai kontrak internal; Withdrawal menyimpan snapshot-nya sendiri; tidak diekspos mentah ke API umum);
  - menerima command/event result review Finance (DC-30) dan perubahan nama legal/review-ulang dari Verification (DC-22) melalui kontrak eksplisit.
- **Input minimum:** actor/seller ID dari auth context (bukan body); bank_name, bank_code canonical, account_number (sensitif), account_holder_name; `is_default` (hanya boleh jika memenuhi aturan default); idempotency/reference teknis; untuk penyediaan data rekening bagi withdrawal: bank_account_id/seller_id, lock/validasi status; snapshot ditulis oleh Withdrawal, bukan oleh Bank Account.
- **Output minimum:** identitas rekening, bank_name, bank_code, **account_number masked**, account_holder_name, `is_default`, `status`, `can_set_primary`/authority default, timestamp; data rekening aman yang diperlukan Withdrawal untuk membuat snapshot terenkripsi (snapshot disimpan Withdrawal; bukan response publik); tanpa NIK/secret.
- **Invariant/aturan:**
  1. Add-only: tidak ada update-in-place; data salah → tambah rekening baru `pending_review` + review Finance (`B-06`); tidak ada endpoint edit.
  2. Setiap create/add wajib KYC approved (`B-11`); KYC suspended/revoked menolak add baru; gate fail-closed; create tidak menjadi default bila status belum approved (`B-06`).
  3. Validasi `bank_code` terhadap canonical list backend saat registrasi (`B-05`/`B-12`/DC-34); validasi format/panjang/normalisasi nomor dan holder sesuai kontrak yang disepakati (detail aturan validasi OPEN bila belum ditetapkan; source hanya non-empty).
  4. Keputusan approve/reject berasal dari DC-30; status hanya berubah via transisi yang sah; reject reason tersimpan/aman; tidak ada restore dari deleted/rejected.
  5. Default hanya approved; pending/rejected ditolak; set default hanya milik sendiri/non-deleted; hapus default tidak memindahkan default (seller manual); unique default aktif per seller sebagai backstop DB.
  6. Delete hanya bila tidak ada withdrawal aktif yang menggunakan rekening (DC-35), fail-closed; soft delete men-set `deleted_at`, `status=deleted`, `is_default=false`; tidak ada hard delete aplikasi; tidak ada restore.
  7. Withdrawal membuat dan menyimpan snapshot withdrawal dalam transaksi request dari data akun default approved + lock; snapshot immutable; enkripsi/masking `B-14`; nomor asli tidak keluar ke event/audit/API.
  8. Perubahan nama legal KYC memicu review ulang rekening approved sesuai `B-08` sebelum withdrawal berikutnya melalui kontrak eksplisit (bukan tulis langsung Verification); state/trigger persis OPEN; dampak perubahan nama legal terhadap withdrawal yang sedang berjalan OPEN QUESTION (jangan mengasumsikan pembatalan/reset/nonaktif).
  9. Perubahan status KYC (suspend/revoke/investigate) memblokir add rekening baru/request withdrawal baru dan withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked (`B-08`/`B-11`); aturan ini tidak diperluas menjadi semua perubahan bank account; perilaku rekening existing selain ketentuan `B-08` OPEN.
- **Forbidden:** edit/update field rekening in-place; restore deleted/rejected; menjadikan pending/rejected default; create tanpa KYC approved; menghapus rekening yang dipakai withdrawal aktif; memindahkan default otomatis saat delete; auto-approve; menulis `bank_accounts` dari domain/worker/admin langsung; mengirim nomor lengkap ke response/event/audit/log; memakai NIK/evidence sebagai autoritas identitas tanpa kontrak P0-C; menganggap `user_profiles.is_verified` authority KYC.
- **Error minimum:** `kyc_not_approved`, `invalid_bank_code`, `invalid_account_data`, `not_found`, `not_owner`, `already_exists` (jika duplikat diberlakukan), `invalid_default_status` (pending/rejected), `cannot_delete_active_withdrawal`, `already_deleted`, `invalid_state`, `forbidden`.
- **Acceptance criteria:** seluruh invariant lifecycle teruji (add-only, no restore, KYC gate, canonical validation, default rule, delete guard); tidak ada SQL/tulis lintas domain; data rekening untuk withdrawal aman; snapshot dimiliki/disimpan/dienkripsi Withdrawal; withdrawal memakai kontrak DC-32/DC-35; perubahan status KYC/nama legal sesuai `B-08`/`B-11` (tanpa memperluas aturan ke semua perubahan rekening; dampak nama legal ke withdrawal berjalan OPEN); tidak ada full account number di response/event/audit; bukti runtime/live tersedia sebelum rollout.

### 6.3 DC-33 — Bank Account Security/Data Protection

- **Tujuan:** melindungi data rekening sensitif dan menghasilkan event/audit/notifikasi lifecycle yang aman dan andal (`B-13`/`B-14`/`B-19`).
- **Provider → Consumer:** Bank Account → Interaction/Notification, Admin work projection, Withdrawal, Governance/Audit (via AuditPort); consumer event/notifikasi adalah delivery/proyeksi, bukan authority.
- **Konsep operasi:**
  - event lifecycle rekening penting (dibuat/pending review, hasil review approve/reject, perubahan default, dihapus, perlu review ulang bila diputuskan) melalui transactional outbox/rancangan P0-A;
  - audit tindakan admin penting (review/reject/repair) via AuditPort/rancangan P0-A;
  - masking/proyeksi data sensitif untuk API/UI/notification/admin (`DC-17`), tanpa membuka nomor lengkap;
  - enkripsi at-rest nomor rekening dan snapshot, akses nomor asli restricted role/business need/audited, retensi sesuai kebijakan Owner.
- **Data minimum event/audit:** event/record type+versi (rancangan P0-A), bank_account_id, user/seller ID, status/transisi, alasan rejection (wajib/aman), actor/referensi audit, timestamp, correlation/causation; **tanpa** nomor rekening lengkap, NIK, evidence, password, token, secret; metadata proyeksi hanya masked.
- **Invariant/aturan:**
  1. nomor rekening dan snapshot dienkripsi di DB (`B-14`); masking di API/UI seller umum dan admin; akses nomor asli dibatasi role/business need dan diaudit; tidak ada kolom/ekspos plaintext baru.
  2. rejection reason wajib dicatat + diaudit (`B-19`/`B-13`); audit memuat actor, action, affected object, timestamp, reason bila relevan; tidak pernah memuat nomor rekening lengkap/NIK asli/password/token/secret.
  3. event penting reliable via outbox/rancangan P0-A; `B-19` mengikat: notifikasi user untuk perubahan penting bank, notifikasi admin untuk tugas actionable, internal retry/worker/reconciliation tidak membuat notifikasi user; katalog/nama event/versi masih OPEN.
  4. retensi mengikuti kebutuhan operasional/audit/financial record; angka periode retensi numerik belum diputuskan Owner (`B-14`) — jangan mengarang angka; tidak ada purge otomatis tanpa keputusan.
  5. audit/event tidak boleh memblokir/menggantungkan transisi penting secara diam-diam; untuk transisi yang diwajibkan, kegagalan audit/outbox harus fail-closed (tidak ada `nil` no-op di production).
- **Forbidden:** menyimpan nomor rekening plaintext di DB/backup/event/log/audit (target `B-14`); mengirim nomor lengkap ke UI seller/admin umum; menaruh NIK/evidence di domain/ledger Bank Account; membuat notifikasi user dari internal retry/worker/reconciliation; mengabaikan kegagalan audit/outbox untuk transisi penting; retensi tanpa angka Owner.
- **Error/observability:** kegagalan validasi/otorisasi/audit/outbox terstruktur tanpa PII; alert/metric tanpa data sensitif; revocation/cleanup sesuai retensi setelah kebijakan ditetapkan.
- **Acceptance criteria:** enkripsi at-rest terbukti untuk `account_number` dan snapshot (implementation plan terpisah); masking konsisten di semua API/UI/notification/event; akses asli teraudit/terbatas; rejection reason wajib + audit; event/notifikasi penting terkirim idempoten; tidak ada secret/PII penuh di log/audit/event; angka retensi diputuskan Owner sebelum purge/anonimisasi.

### 6.4 DC-34 — Canonical Bank/E-Wallet List dan Validasi Bank Code

- **Tujuan:** backend memiliki satu sumber kebenaran daftar bank/e-wallet yang didukung dan validasi bank code saat registrasi; Integration/Payment memetakan kode canonical ke dukungan provider; metode tidak didukung tidak ditawarkan (`B-05`/`B-12`).
- **Provider → Consumer:** Bank Account (backend canonical list) → Withdrawal, Integration/Payment (mapping provider), Admin/Mobile via API.
- **Konsep operasi:**
  - query katalog canonical bank/e-wallet + status aktif/dukungan;
  - validasi bank code saat registrasi rekening (create/add);
  - pemetaan kode canonical ke kode/dukungan provider di Integration/Payment (referensi/status; tanpa credential).
- **Input minimum:** `bank_code` (canonical), tipe/metode (bank/e-wallet), status aktif/dukungan, versi/perubahan katalog (bila ada); kueri validasi dari create/review/withdrawal.
- **Output minimum:** daftar canonical (kode, nama, tipe, status didukung), hasil validasi valid/tidak + alasan aman, mapping provider reference/status; **tanpa** credential provider/secret.
- **Invariant/aturan:**
  1. hanya backend yang memiliki dan memvalidasi canonical list; client mengonsumsi katalog backend (tidak memiliki daftar lokal divergen); metode tidak didukung tidak ditawarkan (`B-05`/`B-12`).
  2. validasi bank code saat registrasi/create; akun dengan kode tidak didukung ditolak sebelum `pending_review` dibuat; kode yang diterima harus konsisten dengan mapping provider untuk withdrawal (`B-12`).
  3. isi final daftar bank/e-wallet, dukungan e-wallet, dan mekanisme perubahan/approval katalog belum ditetapkan Owner (OPEN QUESTION); jangan mengarang daftar final di P0-D.2.
  4. production withdrawal tetap terkunci sampai provider terverifikasi dan Owner menyetujui; pilot whitelist; detail payout DC-37/DC-38 di luar P0-D.2.
  5. perubahan katalog/versi harus auditable dan tidak memutus rekening approved secara otomatis tanpa mekanisme yang disetujui; detail OPEN.
- **Forbidden:** hardcode daftar bisnis final di client sebagai authority; menerima `bank_code` arbitrer saat registrasi; menawarkan metode tak didukung; membocorkan credential/secret provider; menetapkan daftar/dukungan e-wallet tanpa keputusan Owner; menyalin mapping provider ke domain bisnis tanpa ACL Integration/Payment.
- **Error minimum:** `unsupported_bank_code`, `unsupported_method`, `invalid_bank_code`, `catalog_unavailable` (fail-closed), `inactive_bank_code`.
- **Acceptance criteria:** backend canonical list + validasi create teruji; client memakai katalog backend; mapping provider terverifikasi; tidak ada metode tak didukung ditawarkan; production gate tetap terkunci; sumber/versi katalog terdokumentasi; daftar final diputuskan Owner.

### 6.5 DC-35 — Bank Account Active-Use Query (Withdrawal → Bank Account)

- **Tujuan:** menyediakan query apakah suatu rekening sedang digunakan withdrawal aktif/berjalan untuk menegakkan larangan hapus rekening (`B-06`), sebagai guard sinkron pada operasi delete.
- **Provider → Consumer:** Withdrawal (authority data `withdrawals`/status) → Bank Account (consumer guard delete).
- **Konsep operasi:**
  - query active-use untuk `bank_account_id` + `seller_id` → hasil ada/tidak ada withdrawal aktif yang menunjuk rekening, daftar referensi aman, allow/deny + alasan;
  - dipanggil dalam transaksi delete Bank Account (fail-closed; jika query gagal → tolak delete).
- **Input minimum:** `bank_account_id`, `seller_id`, actor/context; status withdrawal yang termasuk "aktif/berjalan" sesuai definisi yang disepakati; reference/idempotency request delete.
- **Output minimum:** `in_use` boolean, daftar withdrawal ID/status (reference aman, tanpa data rekening/PII lengkap), allow/deny, alasan, as-of/versi transaksi.
- **Invariant/aturan:**
  1. `B-06`: rekening hanya boleh dihapus jika tidak dipakai withdrawal aktif; delete wajib ditolak selama withdrawal aktif bergantung pada rekening; fail-closed pada error/unknown status.
  2. cakupan "active withdrawal" harus dipetakan dari status operasional source (12-status) dan keputusan Owner; **definisi final OPEN QUESTION** (source saat ini hanya `REQUESTED`/`PROCESSING`, tidak spesifik akun, tidak mencakup status in-flight lain — gap).
  3. query harus spesifik `bank_account_id` (bukan semua withdrawal seller) dan konsisten dengan transaksi/status withdrawal terbaru; race antara delete dan pembuatan/approval withdrawal harus dicegah (lock order/atomicity; detail OPEN).
  4. snapshot withdrawal (milik Withdrawal) immutable tidak diubah oleh delete; withdrawal yang sudah approved/in-progress tetap berjalan; delete tidak mengubah status withdrawal.
  5. tidak ada full account number/payload sensitif dalam respons query/event/log.
- **Forbidden:** memakai guard source (semua withdrawal seller `REQUESTED`/`PROCESSING`) sebagai definisi final; query lintas tabel langsung dari Bank Account tanpa kontrak; menghapus rekening yang direferensikan withdrawal aktif; memblokir delete karena withdrawal akun lain; mengabaikan error query (fail-open).
- **Error minimum:** `active_withdrawal_exists` (dengan referensi aman/status), `lookup_failed` (fail-closed), `not_owner/not_found`, `invalid_state`.
- **Acceptance criteria:** delete hanya sukses bila query menyatakan tidak ada withdrawal aktif yang menunjuk rekening; semua status aktif sesuai definisi Owner dicek; race delete vs request/approval teruji/terdokumentasi; tidak ada full account number; perilaku pemblokiran akun lain tidak terjadi.

### 6.6 Batas dengan DC-31 (P0-D.1, OWNER-APPROVED)

**KEPUTUSAN/REFERENSI —** DC-31 sudah dispesifikasikan di P0-D.1 dan berstatus **OWNER-APPROVED**; P0-D.2 tidak mengubahnya. Untuk Bank Account:
- laporan/reconciliation/repair ledger Finance bukan jalur tulis `bank_accounts`;
- jika kelak diperlukan rekonsiliasi konsistensi Bank Account–Withdrawal (mis. status/guard), itu memakai DC-31 sebagai pola deteksi read-only + repair command teraudit, bukan worker/SQL langsung;
- tidak ada perubahan kontrak/implementasi DC-31 di P0-D.2.

---

## 7. Security, Encryption, Masking, Retention, dan Audit

### 7.1 Enkripsi dan data at-rest

- **KEPUTUSAN OWNER `B-14`:** nomor rekening dienkripsi di database; snapshot withdrawal dienkripsi; akses nomor asli dibatasi role/kebutuhan bisnis; API/UI seller umum hanya masked; data rekening aktif dipertahankan selama operasional; snapshot/historical financial records dipertahankan untuk audit/financial; nomor asli dihapus/dianonimkan setelah periode retensi; **periode retensi numerik belum diputuskan Owner**.
- **FAKTA:** kolom `bank_accounts.account_number` dan `withdrawals.account_number_snapshot` adalah `text` tanpa mekanisme enkripsi di entity/service/repository/migration; masking hanya dilakukan pada response handler (`000001:749,2401`; `bank_account_handler.go:105`; `admin_bank_account_handler.go:100`; `admin_verification_handler.go:240`; `withdraw_repository.go:228-261`).
- **REKOMENDASI:** desain enkripsi at-rest (key management/rotation, tidak ada plaintext di DB/backup/log) dan migration data menjadi pekerjaan desain/migrasi terpisah setelah review; P0-D.2 tidak mengubah schema. Akses nomor asli untuk payout/withdrawal harus melalui role/kebutuhan bisnis terbatas dan teraudit; tidak ada endpoint reveal admin default di source dan tidak ditambahkan tanpa kebutuhan yang disepakati.

### 7.2 Masking dan paparan API/UI

- **FAKTA:** `MaskAccountNumber` menyisakan 4 digit terakhir untuk nomor >4 digit, menutup semua digit untuk ≤4 digit, membuang non-digit (`masking/account_number.go:10-47`). Dipakai di response seller, queue admin, detail verifikasi admin, dan response withdrawal; response tidak mengembalikan nomor lengkap (`Phase 0.2 Bank §4.4`).
- **REKOMENDASI:** pertahankan masking server-side sebagai satu-satunya proyeksi untuk seller/admin umum; `account_holder_name` dan `bank_name`/`bank_code` boleh ditampilkan sesuai kebutuhan (bukan sama dengan data rahasia); tidak ada nomor lengkap di DTO/event/notifikasi/log/audit; test kontrak memastikan masking konsisten. Format masking exact mengikuti utilitas yang disepakati; tidak membocorkan jumlah digit asli yang tidak perlu.

### 7.3 Audit dan akses

- **KEPUTUSAN OWNER `B-13`:** audit tindakan admin penting: actor, action, affected object, timestamp, reason bila relevan; tidak pernah memuat password, token, NIK asli, atau nomor rekening lengkap.
- **KEPUTUSAN OWNER `B-19`:** alasan penolakan rekening wajib dan diaudit; notifikasi user untuk perubahan penting bank; admin actionable; internal retry/worker/reconciliation tidak membuat notifikasi user.
- **FAKTA:** review bank memakai `LogTx`; metadata memuat user_id, bank_account_id, bank_name, bank_code, account_holder_name, status_before/after, reason hanya jika tidak kosong; tidak memuat nomor rekening; `auditLogger == nil` → return nil (tidak fail-closed); tidak ada audit untuk aksi seller create/default/delete (hanya log); tidak ada audit akses nomor asli karena nomor asli hanya dibaca internal untuk snapshot/payout; tidak ada `AdminFinance` ledger di bank.
- **REKOMENDASI:** semua transisi review/reject/perlu-review-ulang admin dan aksi penting Bank Account diaudit fail-closed via AuditPort (rancangan P0-A; kewajiban `B-13` mengikat); reason reject wajib tersimpan/teraudit dan aman untuk ditampilkan; audit seller/review history/akses sensitif sesuai kebijakan; audit tidak pernah memuat nomor rekening lengkap/NIK/secret; `nil` logger tidak boleh no-op di production untuk operasi diwajibkan. Akses nomor asli (internal payout/snapshot) dibatasi dan diaudit sesuai `B-14`; audit akses admin detail masked.

### 7.4 Retensi dan penghapusan data

- **FAKTA:** tidak ditemukan worker cleanup/retensi untuk `bank_accounts` atau snapshot withdrawal; user deletion aplikasi soft delete; FK `user_id → users(id) ON DELETE CASCADE` akan cascade pada hard delete (Phase 0.2 Bank §4.4). Tidak ada kebijakan retensi numerik di `OWNER_DECISIONS.md`.
- **KEPUTUSAN OWNER `B-14`:** data rekening/snapshot dipertahankan untuk operasional/audit/financial record; nomor asli dihapus/dianonimkan setelah periode retensi; angka belum diputuskan.
- **REKOMENDASI/OPEN:** jangan mengarang masa retensi atau membuat purge worker sebelum Owner menetapkan angka; siapkan hook kebijakan retensi/purge/anonimisasi teraudit (termasuk relasi snapshot/financial records) saat diputuskan; penghapusan rekening oleh seller adalah soft delete dengan `deleted`/`deleted_at`, bukan hard delete; rekening `deleted`/`rejected` tidak dapat direstore (`B-06`); kebijakan retensi/purge/anonimisasi data sensitif mengikuti `OQ-P0D2-07`.

### 7.5 Outbox, event, notifikasi

- **FAKTA:** tidak ada outbox/event bank account; `B-19` mewajibkan reliable events/notifikasi penting; P0-A telah **OWNER-APPROVED** sebagai referensi desain.
- **REKOMENDASI:** transisi penting Bank Account (submit/pending, approve/reject, delete, default change, perlu review ulang) menghasilkan event via transactional outbox sesuai P0-A (OWNER-APPROVED) dan kewajiban `B-19`; event payload minimal tanpa nomor lengkap/NIK/evidence; notification user untuk perubahan penting, notification admin untuk tugas actionable, internal retry/worker/reconciliation tidak membuat notifikasi user; katalog/versi/audience detail OPEN; error outbox pada transisi penting fail-closed.

---

## 8. Integrasi Lintas-Domain

### 8.1 Matriks integrasi

| Domain/Consumer | Kontrak/arah | Aturan integrasi |
|---|---|---|
| **Identity & Access** (P0-B OWNER-APPROVED) | Bank Account route/service mengonsumsi account status aktif (`RequireActiveAccount`; Identity owns `users.account_status` — `B-16`); seller identity gate memakai kontrak Commerce/Seller/Identity yang berlaku; admin auth/session P0-B (`B-20`). | Bank Account tidak menulis status akun/role; `SystemCallerID` bukan bypass; gate aktif/email verified tetap; seller authority KYC-independent (`B-01`/`B-15`). |
| **Verification/KYC** (P0-C OWNER-APPROVED) | DC-18 (status KYC authoritative untuk gate add/approve), DC-19 (legal identity untuk review Finance: `full_name`/status; tanpa NIK/fingerprint; `national_id_last4` bukan default), DC-22 (event perubahan status/nama legal). | Wajib KYC approved untuk add/approve (`B-11`); KYC suspended/revoked mencegah add rekening baru dan request withdrawal baru; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked (`B-08`); aturan tersebut tidak diperluas menjadi semua perubahan bank account; perubahan nama legal → review ulang rekening approved sebelum withdrawal berikutnya, dengan mekanisme/dampak terhadap withdrawal berjalan OPEN (`OQ-P0D2-03`); Bank Account tidak membaca evidence/NIK; `user_verifications.status` source of truth (`B-14`/`B-18`). |
| **Finance/Ledger** (P0-D.1 OWNER-APPROVED; DC-30) | Finance memiliki kewenangan/capability review kepemilikan rekening (DC-30) terpisah dari Verification (`B-07`); Bank Account mengeksekusi transisi status; P0-D.1 ledger tidak menyimpan data rekening dan tidak menjadi writer Bank Account. | Tidak mencampur capability KYC/bank review; review Finance manual tahap awal (`B-05`); audit/event; tidak ada ledger/balance mutation dari Bank Account. |
| **Withdrawal** (DC-35; P0-D.1 untuk ledger) | DC-32: query default/eligible + penyediaan data rekening untuk withdrawal (Withdrawal menyimpan snapshot-nya sendiri); DC-35: query active-use untuk delete; Withdrawal memakai kontrak Bank Account (bukan repository direct). | Request withdrawal lock default approved + snapshot immutable dimiliki/disimpan Withdrawal; approval revalidasi akun approved/owner/not deleted; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked (`B-08`); aturan ini tidak diperluas ke semua perubahan bank account; dampak perubahan nama legal terhadap withdrawal berjalan OPEN (`OQ-P0D2-03`); snapshot encrypted/masked (`B-14`); delete tidak boleh saat active withdrawal; lock order/race OPEN. |
| **Platform/Governance** | Platform: masking/DC-17, config/DC-13, capability catalog/grants (`B-17`), idempotency teknis DC-16, outbox/audit infrastruktur (P0-A OWNER-APPROVED). Governance: policy/reason/katalog capability/audit. | Bank Account memakai masking/platform, tidak memiliki katalog capability; capability review Finance wajib terdaftar; alasan reject/review mengikuti `B-13`/`B-19`; audit/outbox mengikuti P0-A yang telah OWNER-APPROVED; kewajiban Owner tetap mengikat. |
| **Commerce/Seller** (PRELIMINARY) | Seller identity/eligibility untuk bank route/operation (source memakai `IsSeller` seller_subscriptions). | `B-01`/`B-15`: seller authority = account status + seller profile + subscription; KYC bukan seller authority; boundary rinci Commerce/Seller belum diaudit mendalam — validasi kontrak di task lanjutan; jangan mengarang aturan baru. |
| **Integration/Payment** (PRELIMINARY) | Mapping canonical bank code → dukungan provider; payout provider gate `B-05`/`B-12`; production lock/pilot whitelist. | Integration/Payment tidak memiliki canonical list produk/`bank_accounts`; tidak ada credential provider di API; detail payout DC-37/DC-38 di luar P0-D.2; runtime provider UNVERIFIED. |
| **Admin delivery/BFF** | Query/command composition untuk queue/detail/review; memanggil contract DC-30/DC-32/DC-33/DC-34. | Tidak SQL/tulis `bank_accounts`; capability Finance terpisah; audit `B-13`; self-review policy OPEN; no full account number; admin session P0-B. |
| **Interaction/Notification & Background** | Consumer event DC-33 untuk notifikasi/proyeksi; worker/reconciliation internal tidak membuat notifikasi user (`B-19`). | Consumer idempoten; event payload aman; tidak menulis `bank_accounts`; katalog event/audience OPEN; runtime worker UNVERIFIED. |

### 8.2 KYC/KYC-name-change integration detail

**FAKTA:** source couples Bank Account↔Verification dua arah: `ApproveBankAccount` memanggil `IsUserVerifiedTx`; `VerificationDocumentService` memanggil `ResetApprovedBankAccountsForUserTx` di tx yang sama saat nama legal berubah; `AdminVerificationHandler` membaca bank accounts via `BankAccountsReader`; admin queue join `user_verifications`/`user_profiles` (`bank_account_service.go:341-350`; `verification_document_service.go:262-281`; `admin_verification_handler.go:225-248`; `bank_account_repository.go:373-417`).

**REKOMENDASI:** putuskan keterikatan ini melalui kontrak/event eksplisit sesuai P0-C (DC-18/DC-19/DC-22) dan ownership Bank Account; jangan mempertahankan tulis langsung lintas domain di transaksi KYC tanpa desain atomicity/audit yang disepakati. Perubahan nama legal harus memicu review ulang rekening approved sebelum withdrawal berikutnya (`B-08`); state/trigger/prosedur review dan dampaknya terhadap withdrawal yang sedang berjalan tetap OPEN QUESTION (`OQ-P0D2-03`), tanpa mengasumsikan pembatalan/reset/nonaktif. Perubahan status KYC suspended/revoked memblokir penambahan rekening baru dan request withdrawal baru, serta withdrawal approved/in-progress tetap berjalan (`B-08`); aturan ini tidak diperluas menjadi semua perubahan rekening bank, dan fakta source tidak me-reset rekening pada downgrade KYC. Gate add baru harus fail-closed.

---

## 9. Dampak terhadap Backend, Mobile, Admin, dan Website

### 9.1 Backend (Go, API, worker, database)

| Area | Fakta source | Dampak target (REKOMENDASI; bukan implementasi) |
|---|---|---|
| Route/API user | `/api/v1/bank-accounts` create/list/get/default/delete; middleware active + seller identity; no update; error 400/404/500 generik (`routes_core.go:686-701`; `bank_account_handler.go:119-308`). | Pertahankan route existing untuk kompatibilitas; tambahkan enforcement service (KYC gate, canonical validation, default rule, delete guard DC-35) dan error terstruktur; tidak membuat DTO/endpoint final baru di dokumen ini; tidak menambah update/restore. |
| Route/API admin | `/admin/bank-accounts/pending`, `/admin/user-verifications/:user_id/bank-accounts/:id/{approve,reject}` capability `seller.verification.review`; body reject `{reason}` opsional (`routes_core.go:862-873`; `admin_bank_account_handler.go:19-208`). | Pisahkan capability/authority Finance (`B-07`) dengan migrasi kompatibilitas yang disepakati; wajib reason reject; audit fail-closed; idempoten/CAS; capability catalog Platform/Governance (P0-B); tidak ada full account number. |
| Service/repository | `CreateBankAccount` tanpa KYC/validasi kode; `SetDefault` tanpa cek status; delete guard tidak spesifik akun; review capability tunggal; audit nil no-op; error string matching (`bank_account_service.go:120-435`; `bank_account_repository.go:140-371`). | Jadikan Bank Account service authority; tambahkan guard yang sesuai Owner; pisahkan query/contract; jangan mengandalkan error string; repository internal. |
| DTO/response | `BankAccountResponse` masked number + `can_set_primary`; admin pending item masked; admin detail masked (`bank_account_handler.go:66-113`; `admin_bank_account_handler.go:44-118`; `verification_dtos.go:176-215`). | Pertahankan masked-only; tambah alasan rejection/status yang diperlukan secara aman; jangan ekspos nomor lengkap/NIK/evidence; kontrak status/error konsisten lintas client. |
| Outbox/audit | Bank review hanya `LogTx`; tidak ada event/notifikasi bank; audit metadata aman (tanpa nomor) tetapi nil no-op (`bank_account_service.go:404-435`; Phase 0.2 Bank §5.4). | Event lifecycle Bank Account via P0-A (OWNER-APPROVED) + kewajiban `B-19`; rejection reason wajib + audit `B-13`; fail-closed untuk audit/outbox diwajibkan; katalog event OPEN. |
| KYC/Withdrawal coupling | Reset bank dalam tx KYC; WithdrawService lock/read `bank_account_id` langsung melalui repo; approval revalidasi akun approved; worker/webhook tidak cek ulang (`verification_document_service.go:262-281`; `withdraw_service.go:402-445,548-599`). | Kontrak DC-22/DC-30/DC-32/DC-35; putuskan atomicity/event; jangan tulis lintas domain; snapshot dimiliki Withdrawal; perilaku withdrawal sesuai `B-08`/`B-14` tanpa memperluas aturan KYC ke semua perubahan rekening. |
| Database/migration | `bank_accounts` tanpa enkripsi/format check/reason/audit columns; unique default partial; FK cascade users; withdrawals snapshot plaintext/FK RESTRICT (`000001:744-756,2390-2416,2769-2770,3113-3114,3467-3468`). | Tidak ubah schema di P0-D.2; desain migration terpisah setelah review: enkripsi/kolom audit/reason/kebijakan retensi (angka Owner), constraint format/default/consistency, index/guard; jangan mengubah perilaku data live tanpa rencana aman. |
| Worker/provider | Tidak ada worker cleanup bank; payout worker/provider memakai snapshot; provider map hanya 13 kode; production block/pilot gate (`B-05`/`B-12`; Phase 0.2 Bank §11). | Worker tidak menulis `bank_accounts`; event consumer idempoten; canonical list/mapping terverifikasi sebelum payout; production tetap terkunci sampai Owner approval; runtime UNVERIFIED. |

### 9.2 Mobile (Flutter)

**FAKTA:** route `/seller/bank-accounts`; entity 4 status; repository GET/POST/DELETE/PATCH; add dialog daftar 16 lokal, selalu `isDefault:false`, nomor digit min 8/max 20, holder min 3; card menampilkan masked number dari backend, status badge, tombol Set Primary berdasarkan `canSetPrimary`, tombol delete selalu ada; error generik tanpa memetakan kode backend; tidak ada UI alasan rejection/KYC gate add di layar bank (Phase 0.2 Bank §10.1; `add_bank_account_dialog.dart`; `bank_account_card_widget.dart`; `bank_account_screen.dart`; `bank_account_repository_impl.dart`).

**Dampak target (REKOMENDASI):**
- Konsumsi canonical bank/e-wallet list dari backend (DC-34), jangan memakai daftar lokal divergen; validasi input mengikuti kontrak backend (format/panjang final OPEN, jangan bertentangan).
- Tampilkan/tegakkan gate KYC approved pada add (backend authority; mobile menampilkan error `kyc_not_approved`/kode selaras kontrak); jangan menawarkan add bila gate bisnis belum dipenuhi sesuai kontrak backend (client bukan authority).
- Tampilkan status/reason rejection yang aman; status default/`canSetPrimary` dari backend; pending/rejected tidak dapat dijadikan primary (backend harus menolak; client tidak melakukan derivasi sendiri); delete default tidak otomatis memilih pengganti—arahkan seller memilih pengganti manual; deleted/rejected tidak bisa direstore; tidak ada edit.
- Masking nomor rekening hanya dari backend; jangan menyimpan/menampilkan nomor lengkap; tidak ada NIK/evidence; pesan error terstruktur untuk KYC/bank/delete active withdrawal/duplikat.
- Tidak ada perubahan kontrak endpoint final di P0-D.2; perubahan mobile mengikuti implementasi setelah persetujuan review.

### 9.3 Admin (React/Vite)

**FAKTA:** halaman `/users/verifications` capability `seller.verification.review`; queue pending bank + modal detail menampilkan nama legal KYC vs holder, masked account number, KYC status, tombol approve/reject; approve disabled bila KYC tidak approved; reject tidak mengirim reason; tidak ada UI default/delete seller; tidak ada reveal nomor asli (Phase 0.2 Bank §10.2; `UserVerificationsPage.tsx`; `useUserVerifications.ts`; `lib/api/sellers.ts`; `types/user-verification.ts`).

**Dampak target (REKOMENDASI):**
- Pisahkan permukaan/capability review kepemilikan rekening Finance dari review KYC Verification (`B-07`); route/komponen dapat kompatibel bertahap tetapi authority capability harus terpisah; admin role tidak otomatis semua capability (`B-17`); admin session/refresh/logout/revocation P0-B (`B-20`).
- Sediakan input alasan penolakan wajib dan tampilkan alasan aman; perbandingan manual nama pemilik vs legal identity KYC dengan bukti yang disepakati (`B-05`; detail field/evidence OPEN); hanya data masked; approve/reject idempoten, error conflict/forbidden jelas.
- Tampilkan status/eligibility default sesuai kontrak (pending/rejected tidak bisa default; delete default manual), riwayat/audit yang sesuai hak akses; jangan menganggap `PILOT_BLOCKED`/status lain di luar kontrak Bank Account; tidak ada SQL langsung.
- Self-review guard UI/backend mengikuti klarifikasi Owner (`OQ-P0D2-02`); jangan mengklaim sebagai keputusan Owner tanpa pencatatan.

### 9.4 Website (Next.js)

**FAKTA:** tidak ada integrasi API bank/withdraw/admin bank di `apps/web/src`; hanya copy seller-policy/privacy yang menyebut payout ke rekening terverifikasi/utama, ditinjau admin, penolakan mengembalikan dana, data rekening pembayaran, retensi (Phase 0.2 Bank §10.3; `seller-policy/page.tsx:182-190`; `privacy/page.tsx:73,139`). Rendering runtime **UNVERIFIED**.

**Dampak target (REKOMENDASI):**
- Website tetap read-only publik; tidak menambah endpoint/private balance/bank/withdrawal/ledger untuk website pada P0-D.2.
- Copy legal/privacy perlu diselaraskan pada implementasi berikutnya dengan keputusan Owner yang berlaku: KYC approved sebelum menambah rekening, review Finance manual, add-only/no restore, alasan penolakan, enkripsi/masking, retensi menunggu angka Owner (`B-14`); jangan mengubah copy sekarang; tidak ada integrasi API sensitif.
- Jika website menampilkan ringkasan kebijakan payout, cukup copy statis; bukan authority status/eligibility.

---

## 10. Gap Implementasi, Risiko, Rekomendasi, dan Open Questions

### 10.1 Ringkasan gap implementasi

| ID | Gap (FAKTA) | Bukti | Terhadap |
|---|---|---|---|
| **GAP-P0D2-01** | Tidak ada KYC approved gate pada create/add bank account. | `bank_account_service.go:120-161`; `bank_account.go:40-79`. | `B-11`/`B-08` (add wajib KYC approved). |
| **GAP-P0D2-02** | Capability/route review bank bercampur dengan KYC (`seller.verification.review`; namespace `/admin/user-verifications/...`). | `routes_core.go:862-873`; `capability.go:178-182`; `admin_bank_account_handler.go`. | `B-07` pemisahan kewenangan/capability. |
| **GAP-P0D2-03** | Default boleh ditetapkan untuk pending/rejected; create dengan `is_default=true` menetapkan pending. | `bank_account_service.go:143-151,243-269`; `bank_account_handler.go:85-98`. | `B-06`. |
| **GAP-P0D2-04** | Delete guard tidak spesifik akun & tidak mencakup status in-flight selain `REQUESTED`/`PROCESSING`; tidak atomik terhadap withdrawal request/approval. | `bank_account_repository.go:264-279`. | `B-06` + DC-35. |
| **GAP-P0D2-05** | Reject reason opsional, tidak disimpan di row, UI tidak mengirim; audit nil no-op; tidak ada outbox/event/notifikasi bank. | `admin_bank_account_handler.go:59-61,144-151`; `bank_account_service.go:401-435`; `useUserVerifications.ts:247-255`; tidak ada event bank. | `B-19`, `B-13`. |
| **GAP-P0D2-06** | Nomor rekening dan snapshot withdrawal plaintext di DB; masking hanya di response; belum ada enkripsi at-rest/akses asli teraudit. | `000001:749,2401`; `bank_account_handler.go:105`; `admin_bank_account_handler.go:100`; Phase 0.2 Bank §4.4, §13(18). | `B-14` target enkripsi/masking/akses/retensi. |
| **GAP-P0D2-07** | Tidak ada backend canonical bank/e-wallet list/API; create tidak validasi bank_code; mobile daftar lokal 16 vs provider map 13; e-wallet tak sinkron. | `bank_account.go:40-79`; `add_bank_account_dialog.dart:42-59`; `payout_client.go:858-900`; `routes_core.go`. | `B-05`/`B-12`; DC-34. |
| **GAP-P0D2-08** | Reset nama legal lintas domain di tx KYC menulis semua approved→pending tanpa audit/event bank; tidak ada kontrak/event eksplisit; withdrawal `REQUESTED` dapat gagal approval setelah reset. | `verification_document_service.go:262-281`; `bank_account_repository.go:352-371`; `withdraw_service.go:548-599`. | AP-01/AP-02, `B-08`/`B-13`/`B-19`; P0-C. |
| **GAP-P0D2-09** | Admin bank queue join langsung `user_verifications`/`user_profiles`; admin detail membaca Bank Account langsung via `BankAccountsReader` fail-open; `WithdrawService` memakai `BankAccountRepository` direct. | `bank_account_repository.go:373-417`; `admin_verification_handler.go:225-248`; `withdraw_service.go:402-445,548-599`. | Kontrak lintas-domain/AP-01/AP-02; DC-18/DC-19/DC-32/DC-35. |
| **GAP-P0D2-10** | Tidak ada audit seller actions (create/default/delete) dan tidak ada notifikasi/reason yang ditampilkan; akses nomor asli/role belum teraudit. | `bank_account_service.go:153-158,264-268,285-289`; Phase 0.2 Bank §5.4, §13(14). | `B-13`/`B-14`/`B-19` (sesuai cakupan). |
| **GAP-P0D2-11** | Race/lock order belum konsisten: KYC reset (verification→bank), withdrawal request (SELLER_PAYABLE→bank), approval (withdrawals→bank), delete (bank→count withdrawals tanpa FOR UPDATE withdrawal); unique default hanya DB backstop; tidak ada bukti runtime. | Phase 0.2 Bank §8.3, §13(7–8); `bank_account_repository.go:140-293`; `withdraw_service.go:350-620`; `verification_document_service.go:262-281`. | `B-06`/DC-35; reliabilitas; runtime **UNVERIFIED**. |
| **GAP-P0D2-12** | Client contract drift: mobile daftar bank lokal, error generik, selalu `isDefault:false`, UI delete selalu ada; admin reject tanpa reason dan capability sama dengan KYC; website copy belum diselaraskan `B-14`/`B-11`; runtime/provider **UNVERIFIED**. | `add_bank_account_dialog.dart`; `useUserVerifications.ts`; `UserVerificationsPage.tsx`; Phase 0.2 Bank §10; `apps/web/src/app/seller-policy/page.tsx`. | Kontrak lintas client & kepatuhan Owner. |

### 10.2 Risiko

| ID | Risiko | Evidence | Dampak | Kontrol/mitigasi target |
|---|---|---|---|---|
| **RSK-P0D2-01** | Penambahan rekening tanpa KYC approved melanggar `B-11`. | `bank_account_service.go:120-161`; `bank_account.go`. | Seller dapat menambah rekening sebelum KYC; kepatuhan Owner gagal. | Gate KYC di service create/DC-32 fail-closed; test/evidence. |
| **RSK-P0D2-02** | Capability review bank sama dengan review KYC melanggar `B-07`. | `routes_core.go:862-873`; `capability.go:178-182`. | Pemisahan kewenangan tidak terpenuhi; akses berlebih/konflik. | Capability Finance terpisah di katalog Platform/Governance; migrasi wire terkoordinasi; audit. |
| **RSK-P0D2-03** | Pending/rejected dapat default; create pending default; aturan hapus default tanpa pengganti sudah ditetapkan `B-06` (seller memilih pengganti manual), tetapi validasi status default belum ada. | `bank_account_service.go:143-151,243-269`; `bank_account_handler.go:85-98`. | Payout dapat memakai akun belum review/rejected; melanggar `B-06`. | Hanya approved dapat default; tolak create-default pending; `canSetPrimary` server-authoritative; test. |
| **RSK-P0D2-04** | Delete guard tidak spesifik akun & tidak mencakup semua in-flight; race delete vs withdrawal request/approval. | `bank_account_repository.go:264-279`; `withdraw_service.go:350-620`. | Rekening terhapus saat withdrawal bergantung atau sebaliknya; pelanggaran `B-06`; race. | DC-35 query account-specific + definisi active status + lock/atomisitas; test race. |
| **RSK-P0D2-05** | Reset nama legal cross-domain tanpa audit/event; menimbulkan coupling/lock order dan dampak withdrawal `REQUESTED`. | `verification_document_service.go:262-281`; `bank_account_repository.go:352-371`. | Pelanggaran ownership; withdrawal approval gagal/inkonsisten; audit/event hilang. | Kontrak/event DC-22/DC-30/DC-32; definisi state review-ulang (OPEN); lock order; audit/event. |
| **RSK-P0D2-06** | Rejection reason opsional/tidak disimpan/UI tidak kirim; audit logger nil no-op; audit tanpa event/notifikasi. | `bank_account_service.go:404-435`; `admin_bank_account_handler.go:59-61,144-151`; `useUserVerifications.ts:247-255`. | Melanggar `B-19`/`B-13`; admin tidak dapat menjelaskan penolakan; audit tidak andal. | Reason wajib end-to-end; simpan/audit/aman; audit fail-closed; event `B-19`; test. |
| **RSK-P0D2-07** | Nomor rekening & snapshot plaintext di DB; masking hanya response; retensi belum ada. | `000001:749,2401`; Phase 0.2 Bank §4.4, §13(18). | Pelanggaran `B-14`; risiko data sensitif; retensi tanpa keputusan. | Enkripsi at-rest (desain/migrasi terpisah), masking server-side, akses asli terbatas/teraudit, retensi tunggu Owner; audit/test. |
| **RSK-P0D2-08** | Canonical bank list tidak tunggal; create tanpa validasi kode; mobile vs provider mismatch; e-wallet belum jelas. | `bank_account.go`; `add_bank_account_dialog.dart:42-59`; `payout_client.go:858-900`. | Akun diterima lalu payout gagal permanen; metode tak didukung ditawarkan; melanggar `B-05`/`B-12`. | DC-34 backend canonical list/validasi; client consumes backend; provider mapping ACL; daftar final OPEN Owner. |
| **RSK-P0D2-09** | Race/default race/concurrency tanpa bukti runtime; lock order berbeda antar KYC/withdraw/delete. | Phase 0.2 Bank §8.3, §13(7–8); repository/service locks. | Duplicate default/deadlock/data race; runtime **UNVERIFIED**. | Definisikan lock order/atomisitas (OPEN detail), test konkurensi, evidence runtime sebelum rollout. |
| **RSK-P0D2-10** | Admin/queue/detail coupling SQL langsung & fail-open; Withdrawal direct repo; admin delivery mencampur KYC/bank. | `bank_account_repository.go:373-417`; `admin_verification_handler.go:225-248`; `withdraw_service.go`. | Boundary bocor; perubahan schema memutus consumer; data sensitif lintas domain. | Kontrak lintas-domain (DC-18/19/22/30/32/35), read model/BFF; hilangkan SQL langsung; fail-closed query. |
| **RSK-P0D2-11** | Client drift: mobile list/error/default/delete, admin reject no reason/capability, website copy; provider/runtime UNVERIFIED; production gate `B-05`/`B-12`. | Mobile/admin files; Phase 0.2 Bank §10; `apps/web/src/app/seller-policy`; config/provider. | UI/aksi salah, kepatuhan privasi/payout; rollout tidak aman. | Contract test lintas client; canonical list/status/error; self-review/state OPEN; evidence runtime; production tetap terkunci sampai Owner approval. |
| **RSK-P0D2-12** | Outbox/audit/notifikasi Bank Account tidak ada; ketergantungan implementasi pada mekanisme P0-A. | Bank service audit only; tidak ada event bank; P0-A STATUS OWNER-APPROVED. | Transisi penting tidak menghasilkan event/notifikasi/reason; melanggar `B-19`; mekanisme belum diimplementasikan. | Implementasi mengikuti kewajiban `B-13`/`B-19` (mengikat) dan P0-A (OWNER-APPROVED) untuk mekanisme; fail-closed; katalog event OPEN. |

### 10.3 Rekomendasi teknis

| ID | Rekomendasi (REKOMENDASI, belum disetujui) | Dasar/evidence | Status |
|---|---|---|---|
| **REC-P0D2-01** | Jadikan Bank Account application service satu-satunya writer `bank_accounts`; repository internal; hilangkan SQL/tulis lintas domain (termasuk reset langsung dari tx Verification) melalui kontrak DC-22/DC-30/DC-32. | `bank_account_service.go`/`bank_account_repository.go`; `verification_document_service.go:262-281`; AP-01/AP-02. | **REKOMENDASI** |
| **REC-P0D2-02** | Tegakkan KYC approved pada create/add bank account (`B-11`) secara fail-closed; KYC suspended/revoked menolak add rekening baru dan request withdrawal baru; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked (`B-08`); jangan memperluas aturan kontinuitas tersebut menjadi semua perubahan bank account; mekanisme reset/review-ulang nama legal mengikuti kontrak yang disepakati dan tetap OPEN. | `bank_account_service.go:120-161`; `B-11`/`B-08`; P0-C DC-18. | **REKOMENDASI/OPEN** (aturan rekening existing/review ulang) |
| **REC-P0D2-03** | Pisahkan kewenangan/capability review kepemilikan rekening milik Finance dari review KYC Verification (`B-07`); daftarkan capability di katalog Platform/Governance (P0-B), migrasi wire terkoordinasi; admin tidak memakai `SystemCallerID` bypass. | `routes_core.go:862-873`; `capability.go:178-182`; `B-07`/`B-17`/`B-20`. | **REKOMENDASI/OPEN** (nama/migrasi capability) |
| **REC-P0D2-04** | Wajibkan rejection reason end-to-end (command, penyimpanan aman/audit, UI admin, response/notifikasi), fail-closed; jadikan audit review fail-closed (hapus nil no-op); audit memuat actor/action/object/time/reason tanpa nomor rekening/NIK/secret. | `bank_account_service.go:365-435`; `admin_bank_account_handler.go:59-61,144-151`; `B-13`/`B-19`. | **REKOMENDASI** |
| **REC-P0D2-05** | Tegakkan aturan default `B-06`: hanya rekening approved yang boleh default; pending/rejected ditolak; `is_default` create pending ditolak; satu default aktif; delete default tidak memindahkan default (seller pilih manual); `canSetPrimary` server-authoritative. | `bank_account_service.go:143-151,243-269`; `bank_account_handler.go:85-98`; `000001:2769`. | **REKOMENDASI** |
| **REC-P0D2-06** | Implementasikan DC-35 guard delete berbasis `bank_account_id` dan definisi active withdrawal yang disepakati, fail-closed, atomik terhadap request/approval withdrawal; jangan memakai query source (semua seller `REQUESTED`/`PROCESSING`) sebagai definisi final. | `bank_account_repository.go:264-279`; `B-06`; Phase 0.2 Bank §13(7). | **REKOMENDASI/OPEN** (definisi active status/race) |
| **REC-P0D2-07** | Pertahankan model add-only/no-edit/no-restore: data salah → rekening baru + review; rejected/deleted tidak dapat direstore; new selalu pending_review; dokumentasikan state machine target dan transisi yang belum diputuskan sebagai OPEN, bukan asumsi. | `B-06`; `bank_account.go`; `bank_account_handler.go`; routes tanpa update. | **REKOMENDASI/OPEN** (detail lifecycle) |
| **REC-P0D2-08** | Jadikan canonical bank/e-wallet list milik backend Bank Account; sediakan query/validasi (DC-34) dan validasi bank code saat registrasi; client mengonsumsi backend; mapping dukungan provider di Integration/Payment; jangan menawarkan metode tak didukung; daftar final/e-wallet tunggu Owner. | `bank_account.go:40-79`; `add_bank_account_dialog.dart:42-59`; `payout_client.go:858-900`; `B-05`/`B-12`. | **REKOMENDASI/OPEN** (daftar final/provider mapping) |
| **REC-P0D2-09** | Rancang perlindungan data at-rest `B-14`: enkripsi nomor rekening + snapshot, key management/rotation, akses nomor asli restricted role/business need/teraudit, masking server-side konsisten di API/UI/notification/event/log; migration terpisah setelah persetujuan. | `000001:749,2401`; Phase 0.2 Bank §4.4; `masking/account_number.go`; `B-14`. | **REKOMENDASI/OPEN** (desain/migrasi) |
| **REC-P0D2-10** | Jangan mengarang periode retensi atau purge otomatis; siapkan kebijakan hook/anonimisasi teraudit setelah Owner menetapkan angka retensi; data rekening/snapshot dipertahankan untuk operasional/audit/financial record (`B-14`). | `B-14`/`OWNER_DECISIONS.md` §21.1; tidak ada cleanup worker (Phase 0.2 Bank §4.4). | **REKOMENDASI/OPEN** (angka Owner) |
| **REC-P0D2-11** | Terbitkan event lifecycle Bank Account penting (pending/submit, approve/reject, delete, default change, perlu review ulang) lewat transactional outbox sesuai P0-A (OWNER-APPROVED) dan kewajiban `B-19`; payload minimal tanpa nomor lengkap/NIK/evidence; notifikasi user/admin sesuai kebutuhan; internal retry/worker/reconciliation tanpa notifikasi user; katalog/versi OPEN. | Tidak ada event bank; `B-19`; P0-A OWNER-APPROVED; Phase 0.2 Bank §5.4, §13(14). | **REKOMENDASI/OPEN** (katalog/versi) |
| **REC-P0D2-12** | Jadikan `full_name` KYC + status legal identity via DC-19 dan review manual Finance (`B-05`) sebagai dasar perbandingan nama pemilik; catat bukti/field minimum dan alasan rejection; jangan klaim validasi otomatis yang belum disetujui/diimplementasikan; `national_id_last4` bukan default kontrak. | `bank_account_service.go:315-361`; `admin_verification_handler.go:225-248`; `B-05`/`B-19`; P0-C DC-19. | **REKOMENDASI/OPEN** (prosedur/evidence) |
| **REC-P0D2-13** | Tangani perubahan nama legal melalui kontrak/event eksplisit dengan Bank Account/Finance (bukan tulis langsung tx KYC), tetapkan state/trigger review ulang bersama Owner/P0-C; dampak perubahan nama legal terhadap withdrawal yang sedang berjalan tetap OPEN QUESTION, sementara withdrawal approved/in-progress tetap berjalan untuk KYC suspended/revoked sesuai `B-08`; jangan memperluas aturan ke semua perubahan bank account. | `verification_document_service.go:262-281`; `bank_account_repository.go:352-371`; `withdraw_service.go:548-599`; P0-C. | **REKOMENDASI/OPEN** (state review-ulang/in-flight) |
| **REC-P0D2-14** | Pertahankan guard self-review yang ada sambil menunggu klarifikasi Owner/Governance; jangan mengklaim larangan self-review sebagai keputusan Owner yang tercatat; tetapkan policy final dan audit percobaan setelah klarifikasi. | `bank_account_service.go:335-337,386-388`; `OWNER_DECISIONS.md`; `TARGET_ARCHITECTURE.md` §15.4; Phase 1 OQ-02. | **REKOMENDASI/OPEN** (kebijakan Owner) |
| **REC-P0D2-15** | Hilangkan SQL lintas domain/fail-open: admin queue tidak join tabel KYC langsung (gunakan kontrak/read model DC-18/DC-19/DC-22), admin detail membaca Bank Account via kontrak (bukan fail-open reader langsung), Withdrawal memakai DC-32/DC-35; audit akses/role untuk data sensitif. | `bank_account_repository.go:373-417`; `admin_verification_handler.go:225-248`; `withdraw_service.go`; AP-01/AP-02. | **REKOMENDASI/OPEN** (read model/contract) |
| **REC-P0D2-16** | Selaraskan client/API dengan kontrak target: mobile consumes canonical bank list/error/status/reason/KYC gate, tidak derivasi authority; admin split capability Finance + reason reject + masked-only; website tetap read-only dan copy diselaraskan setelah keputusan; contract test lintas client; jangan menetapkan endpoint/DTO final di P0-D.2. | Mobile/admin files; `apps/web/src/app/seller-policy`; Phase 0.2 Bank §10; `B-05`/`B-07`/`B-14`. | **REKOMENDASI** |

### 10.4 Open Questions

> Hanya hal yang belum diputuskan/membutuhkan klarifikasi/review. Keputusan Owner `B-01`–`B-20` tidak dibuka ulang. Hal teknis yang belum dirancang dicatat sebagai OPEN QUESTION teknis, bukan aturan bisnis baru.

| ID | Open Question | Status/batas | Dampak |
|---|---|---|---|
| **OQ-P0D2-01** | Berapa periode retensi numerik data rekening bank dan snapshot withdrawal (termasuk setelah kebutuhan operasional/audit/financial)? Bagaimana kebijakan purge/anonymize dan relasinya dengan financial record? | **BELUM DIPUTUSKAN OWNER** — `B-14`/`OWNER_DECISIONS.md` §21.1 eksplisit belum menetapkan angka; jangan mengarang. | Enkripsi/purge/anonimisasi/cleanup worker, kepatuhan privasi, desain migration. |
| **OQ-P0D2-02** | Apakah ada larangan self-review untuk review kepemilikan rekening Finance (admin tidak boleh review rekening miliknya sendiri) dan bagaimana cakupan/auditnya? | **OPEN QUESTION** — source melarang `account.UserID == actorID` (`bank_account_service.go:335-337,386-388`), tetapi `OWNER_DECISIONS.md` belum memuat larangan self-review; `TARGET_ARCHITECTURE.md` §15.4/Phase 1 OQ-02 mencatat belum diputuskan. | Policy guard backend/UI, otorisasi, audit, kepatuhan. |
| **OQ-P0D2-03** | Bagaimana prosedur/state tepat review ulang setelah perubahan nama legal: kapan rekening approved dianggap perlu review ulang, state apa yang digunakan (`pending_review` vs state khusus), siapa pengusul/reviewer, bukti apa, apakah event/audit otomatis, dan bagaimana nasib withdrawal `REQUESTED`/in-progress saat nama berubah? | **OPEN QUESTION/BELUM DIPUTUSKAN** — `B-08` menetapkan prinsip review ulang sebelum withdrawal berikutnya; detail mekanisme dan state tidak ditetapkan Owner; source mereset semua approved→pending_review dalam tx KYC. | DC-30/DC-32/DC-22, transisi/route, withdrawal approval, audit/event, migrasi data. |
| **OQ-P0D2-04** | Bagaimana desain race/atomisitas antara delete rekening dan pembuatan/approval withdrawal aktif (lock order, transaksi, query status terkini, definisi fail-closed)? | **OPEN QUESTION TEKNIS** — `B-06` melarang hapus bila withdrawal aktif bergantung; source tidak atomik/terdefinisi; runtime **UNVERIFIED**. | DC-35, locking/deadlock, konsistensi delete vs request/approval, test konkurensi. |
| **OQ-P0D2-05** | Bagaimana desain teknis uniqueness, locking, dan race condition pemilihan default: apakah partial unique index + lock saat ini final, bagaimana perilaku dua request default bersamaan atau create dengan `is_default=true`, dan bagaimana menjaga konsistensi default aktif saat transisi status/penghapusan? | **OPEN QUESTION TEKNIS/REKOMENDASI** - `B-06` sudah menetapkan prinsip (pending/rejected tidak boleh default; hapus default tidak memindahkan default otomatis; seller memilih pengganti manual) dan tidak dipertanyakan ulang; detail locking/uniqueness/race/konsistensi teknis belum dirancang; source lock semua akun aktif dan memiliki partial unique index. | Implementasi default, penanganan error concurrency, test race, observability. |
| **OQ-P0D2-06** | Detail state machine/lifecycle yang belum ditetapkan Owner: apakah `pending_review`/`rejected` boleh dihapus seller, representasi status review-ulang, apakah ada state transien lain, dan bagaimana definisi final status? | **OPEN QUESTION** - Owner menetapkan aturan add-only/no-restore/pending-rejected tidak default/hapus hanya jika tidak dipakai withdrawal aktif; aturan `B-06` tentang hapus default (tidak pindah otomatis; seller memilih pengganti manual) tidak dipertanyakan ulang; transisi lain tidak dirinci. | DC-32, controller/aksi UI, migrasi/enum, audit, test. |
| **OQ-P0D2-07** | Bagaimana kebijakan retensi, purge, dan anonimisasi data sensitif rekening bank (termasuk snapshot withdrawal) serta relasinya dengan financial records sesuai `B-14` dan penghapusan data terkait? | **OPEN QUESTION** - Rekening `deleted`/`rejected` tidak dapat direstore sesuai `B-06`; pertanyaan ini hanya tentang retensi/purge/anonimisasi data sensitif dan relasi financial records, bukan tentang menghidupkan kembali rekening yang dihapus/rejected; `B-14` retensi belum berangka; tidak ditemukan policy/worker. | Retensi/privasi, cleanup, migration data, kepatuhan. |
| **OQ-P0D2-08** | Bukti runtime/live yang diperlukan: aktivasi worker/provider, hasil test, kondisi DB live/constraints, perilaku provider payout terhadap kode bank/e-wallet, dan tidak ada drift data/audit? | **UNVERIFIED/OPEN EVIDENCE** — audit statis, tidak ada build/test/DB/worker/provider yang dijalankan; production lock `B-05`/`B-12`. | Rencana evidence read-only, gate rollout, acceptance implementasi. |
| **OQ-P0D2-09** | Apa daftar canonical bank/e-wallet final, apakah e-wallet didukung dan bagaimana dukungannya, apa mekanisme perubahan/approval katalog, dan bagaimana pemetaan dukungan provider (Midtrans) vs produk? | **OPEN QUESTION** — `B-05`/`B-12` menetapkan backend owns/validates canonical list dan metode tak didukung tidak ditawarkan; isi daftar/e-wallet/mekanisme perubahan belum ditetapkan; Phase 1 OQ-06. | DC-34, katalog/endpoint, validasi registrasi, mapping provider, UI mobile/admin. |
| **OQ-P0D2-10** | Bagaimana prosedur pembuktian kecocokan nama pemilik rekening dengan identitas legal KYC: field/bukti minimum apa yang disimpan/ditampilkan ke Finance, bagaimana format/katalog alasan penolakan, dan apakah validasi otomatis akan diperkenalkan (kapan)? | **OPEN QUESTION** — `B-05` menetapkan manual tahap awal, mismatch ditolak dengan alasan jelas, otomatis dapat dipertimbangkan kemudian; detail field/evidence/reason belum ditetapkan Owner/Governance. | DC-30, form admin, audit metadata, notifikasi/penolakan, kontrak legal identity DC-19. |
| **OQ-P0D2-11** | Status withdrawal internal mana yang dianggap “active/berjalan” untuk memblokir delete rekening (DC-35): hanya `REQUESTED`/`PROCESSING` atau seluruh status non-final/in-flight (`SUBMITTED`, `SETTLING`, `AWAITING_APPROVAL`, `SUBMISSION_UNCERTAIN`, `FAILED_RETRYABLE`, `PILOT_BLOCKED`), dan apakah cakupannya per akun atau per seller? | **OPEN QUESTION** — `B-06` mengikat larangan hapus saat withdrawal aktif bergantung; pemetaan status operasional belum ditetapkan; source hanya `REQUESTED`/`PROCESSING` tanpa filter akun (Phase 1 OQ-09). | DC-35, guard delete, lock/race, UX. |
| **OQ-P0D2-12** | Apa nama capability final dan bentuk migrasi katalog/assignment untuk memisahkan review kepemilikan rekening Finance dari capability review KYC `seller.verification.review` (termasuk route/namespace Admin/UI)? | **OPEN QUESTION/Platform-Governance** — `B-07` menetapkan pemisahan; nama/migrasi wire belum ditetapkan; `capability.go:178-182` menyebut legacy wire dipertahankan sementara. | Capability catalog P0-B DC-05, route/admin UI, keamanan akses, migrasi. |
| **OQ-P0D2-13** | Event/notifikasi/katalog Bank Account apa saja yang wajib (jenis, versi, audience user/admin, isi alasan penolakan yang ditampilkan, apakah default change/delete butuh notifikasi), dan bagaimana keterkaitannya dengan P0-A yang telah OWNER-APPROVED? | **OPEN QUESTION** — `B-19` mewajibkan reliable events/notifikasi penting dan alasan penolakan; katalog detail/audience/versi belum ditetapkan; P0-A telah OWNER-APPROVED (rancangan desain). | Implementasi outbox/notification/Admin work projection, test event, privasi payload. |
| **OQ-P0D2-14** | Apakah gate operasi Bank Account (selain gate KYC penambahan) harus memakai seller identity/authority via kontrak Commerce/Seller (PRELIMINARY) atau cukup `IsSeller`/seller_subscriptions seperti source, dan bagaimana jika seller expired? | **OPEN QUESTION/PRELIMINARY** — `B-01`/`B-15` menetapkan Commerce/Seller owns seller authority; Phase 1 OQ-10 mencatat source `IsSeller` dan boundary Commerce belum tervalidasi; source route memakai `RequireSellerIdentityMiddleware` `IsSeller`. | Gate route/service/consumer, integrasi Identity/Commerce, UX seller expired, validasi kontrak domain lanjutan. |

---

## 11. Acceptance Criteria dan Bukti yang Masih Diperlukan

Spesifikasi P0-D.2 dapat diterima untuk melanjutkan review/desain berikutnya hanya bila kriteria berikut terpenuhi melalui review terpisah (**bukan** persetujuan implementasi pada dokumen ini):

### 11.1 Kelengkapan dan kepatuhan keputusan Owner

- [ ] Tujuan/ruang lingkup, acuan Owner, pemetaan DC-30/DC-32/DC-33/DC-34/DC-35 (dan rujukan DC-31 P0-D.1), fakta source/migration, ownership/single-writer, target lifecycle, kontrak, security, integrasi, dampak empat aplikasi, gap, risiko, rekomendasi, open questions, dan acceptance criteria tersedia konsisten.
- [ ] Semua keputusan Owner dipertahankan tanpa perubahan: `B-05` (nama pemilik sesuai legal KYC, Finance manual tahap awal, mismatch ditolak alasan jelas, canonical list/validasi bank code, metode tak didukung tidak ditawarkan, production lock/pilot), `B-06` (add-only, data salah rekening baru+review, hapus hanya jika tidak dipakai withdrawal aktif, hapus default tidak pindah otomatis dan seller memilih pengganti manual, pending/rejected tidak default, no restore), `B-07` (review KYC Verification vs review kepemilikan Finance terpisah), `B-08`/`B-11` (KYC approved wajib add rekening & withdrawal baru; suspended/revoked mencegah keduanya; perubahan status KYC membatasi penambahan rekening baru dan request withdrawal baru, withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked; aturan tidak diperluas ke semua perubahan bank account; nama legal → review ulang rekening approved sebelum withdrawal berikutnya dengan dampak ke withdrawal berjalan OPEN; KYC bukan syarat seller umum), `B-14` (enkripsi/masking/akses/retensi; angka belum diputuskan), `B-13`, `B-19`, `B-16`/`B-17`/`B-20`, `B-01`/`B-15`.
- [ ] Tidak ada aturan bisnis baru yang dikarang untuk periode retensi numerik, self-review, prosedur review ulang nama legal, kebijakan retensi/purge/anonimisasi data sensitif (dengan rekening `deleted`/`rejected` tetap tidak dapat direstore sesuai `B-06`), daftar final bank/e-wallet/e-wallet support, atau detail lifecycle yang belum ditetapkan Owner.
- [ ] Klasifikasi **FAKTA**, **KEPUTUSAN OWNER**, **REKOMENDASI**, **OPEN QUESTION**, **UNVERIFIED** konsisten; tidak ada klaim runtime/live/test.
- [ ] P0-A hanya dirujuk sebagai rancangan **DRAFT UNTUK OWNER REVIEW**; kewajiban `B-13`/`B-19` yang mengikat dibedakan dari mekanisme P0-A; P0-B/P0-C/P0-D.1 (OWNER-APPROVED) tidak didesain ulang.

### 11.2 Kriteria kontrak

- [ ] **Ownership/single-writer:** Bank Account hanya memiliki data/lifecycle `bank_accounts` dan menyediakan data rekening untuk withdrawal (tidak memiliki/menyimpan snapshot withdrawal); Finance authority review DC-30 terpisah dengan capability terpisah; Verification memiliki KYC/legal identity; Withdrawal memiliki `withdrawals` dan menyimpan snapshot withdrawal; tidak ada SQL/tulis lintas domain; reset nama legal via kontrak/event (bukan tulis langsung) dan tidak mengklaim sudah diimplementasikan.
- [ ] **Lifecycle:** add-only/no-edit/no-restore; create selalu `pending_review`; KYC approved gate pada add/create (`B-11`); pending/rejected tidak default; hanya approved default; hapus default tidak pindah otomatis dan seller memilih pengganti manual (`B-06`); delete via DC-35; state/transisi yang belum diputuskan tercatat OPEN; perubahan status KYC tidak diperluas menjadi aturan reset/nonaktif untuk semua perubahan bank account; withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked (`B-08`); mekanisme nama legal OPEN.
- [ ] **DC-30:** review Finance manual, capability terpisah KYC, KYC approved prerequisite, rejection reason wajib + audit `B-13`/`B-19`, idempotensi/CAS, self-review OPEN (bukan diklaim Owner), tanpa nomor rekening lengkap/NIK/secret, event via DC-33.
- [ ] **DC-32/DC-35:** query default/eligible/data rekening untuk withdrawal; snapshot dimiliki, disimpan, immutable, dan terenkripsi oleh Withdrawal; delete guard account-specific + definisi active status + fail-closed/atomik (race OPEN); withdrawal approved/in-progress tetap berjalan meski KYC suspended/revoked (`B-08`), tanpa memperluas aturan ke semua perubahan bank account; dampak nama legal terhadap withdrawal berjalan OPEN.
- [ ] **DC-33:** enkripsi at-rest target (`B-14`), masking server-side API/UI, akses asli restricted/audited, retensi menunggu angka Owner, audit/event/notifikasi fail-closed untuk transisi wajib, tanpa full account number/NIK/secret, internal retry tidak membuat notifikasi user.
- [ ] **DC-34:** backend canonical list/validasi bank code saat registrasi; client mengonsumsi backend; mapping provider di Integration/Payment; metode tak didukung tidak ditawarkan; daftar final/e-wallet OPEN; production gate `B-05`/`B-12`.
- [ ] **Gap & risiko:** gap/GAP dan risiko/RSK lengkap dengan evidence; tidak diklaim sudah diperbaiki; rekomendasi/REC dan open questions/OQ dapat ditelusuri.

### 11.3 Dampak client, integrasi, dan kesiapan

- [ ] Dampak backend/API/worker/database, Mobile, Admin, Website tercatat dengan path/evidence; website tetap read-only tanpa endpoint sensitif; tidak ada endpoint/DTO/migration final baru; perubahan `apps/web/*` paralel tidak disentuh.
- [ ] Integrasi Identity (account status/seller identity), Verification/DC-18/DC-19/DC-22, Finance/DC-30, Withdrawal/DC-32/DC-35, Platform/masking/capability/outbox/audit dan batas DC-31 P0-D.1 eksplisit.
- [ ] Open questions dijadwalkan sesuai pemilik (Owner untuk retensi/purge/anonimisasi data, self-review, state/lifecycle/prosedur review ulang, daftar final/e-wallet, definisi active withdrawal; Governance/Platform/Architecture untuk capability naming, event catalog, race/lock order, read model/contracts).
- [ ] Bukti yang masih diperlukan disetujui sebelum implementasi: (a) bukti read-only DB live/constraints/data drift; (b) hasil test/contract test yang dijalankan kemudian (tidak dijalankan pada audit ini); (c) evidence provider/katalog/mapping dan pembatasan production; (d) evidence konkurensi/lock order dan perilaku worker; (e) keputusan Owner atas OQ bisnis; (f) persetujuan Owner atas rancangan P0-A/event/audit; (g) rencana migrasi enkripsi/retensi yang aman. Tidak ada bukti runtime yang diklaim di dokumen ini.

---

## 12. Penutup

**STOP.** Deliverable P0-D.2 selesai setelah dokumen ini ditulis dan diperiksa. Tidak ada perubahan source code, database, migration, konfigurasi, deployment, atau dokumen lain. Perubahan `apps/web/*` yang bukan milik tugas ini tidak disentuh. Dokumen telah **OWNER-APPROVED**; P0-D.3 dan implementasi tidak dimulai tanpa instruksi baru.

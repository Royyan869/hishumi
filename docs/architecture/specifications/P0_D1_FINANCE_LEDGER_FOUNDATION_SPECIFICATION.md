# P0-D.1 — Spesifikasi Target Architecture: Finance & Ledger Foundation

> **Status dokumen:** **OWNER-APPROVED** — spesifikasi kontrak target **Finance/Ledger** untuk **DC-27, DC-28, DC-29, dan DC-31** sesuai `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`. Dokumen ini bukan persetujuan implementasi, bukan migration plan, dan bukan penetapan endpoint/DTO/migration final.
>
> **Acuan wajib:** `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`), `docs/architecture/TARGET_ARCHITECTURE.md`, `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`, `docs/architecture/archive/discovery/PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md`, `docs/architecture/archive/discovery/PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md`, `docs/architecture/specifications/P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md` (**OWNER-APPROVED** — referensi desain yang telah disetujui Owner), `docs/architecture/specifications/P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md` (**OWNER-APPROVED**), dan `docs/architecture/specifications/P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md` (**OWNER-APPROVED**). Seluruh keputusan Owner yang tercatat bersifat mengikat dan tidak dibuka ulang di dokumen ini.
>
> **Batas tugas:** Dokumentasi saja. Audit dilakukan secara statis pada source code dan migration committed; tidak ada build, test, migration, query database, worker, server, atau provider yang dijalankan. Perilaku runtime/live tetap **UNVERIFIED**. Tidak ada perubahan source code, database, migration, konfigurasi, deployment, atau file lain selain dokumen ini dan pembaruan label status header P0-C. P0-A (DC-11/DC-12) yang berstatus **OWNER-APPROVED** dirujuk sebagai referensi desain; P0-B (Identity & Access) dan P0-C (Verification & KYC) yang berstatus **OWNER-APPROVED** dirujuk sebagai fondasi; semuanya tidak didesain ulang. P0-D.2 dan P0-D.3 tidak dimulai.

---

## 1. Tujuan, Ruang Lingkup, dan Konvensi

### 1.1 Tujuan

1. Menetapkan **ownership** dan **single-writer authority** Finance/Ledger berdasarkan source aktual, keputusan Owner, dan arsitektur target yang sudah disetujui.
2. Menetapkan model ledger target (akun, double-entry, debit/kredit, saldo, transaksi), invariant uang, serta batas bahwa ledger dan saldo tidak boleh ditulis langsung di luar authority aplikasi Finance/Ledger.
3. Menetapkan kontrak target **DC-27** (posting authority & single-writer), **DC-28** (authoritative balance/available/payable/withdrawable), **DC-29** (withdrawal ledger lifecycle: reserve, commit, restore, settlement), dan **DC-31** (reconciliation & ledger integrity monitoring).
4. Memetakan fakta seluruh jalur penulisan ledger aktual (FinanceService, worker, webhook, recovery, bootstrap, billing/refund/promotion/order/subscription) serta pelanggaran direct repository write.
5. Menetapkan integrasi dengan P0-A/P0-B/P0-C tanpa mendesain ulang ketiganya, dampak terhadap Admin, Mobile, Website, dan backend API, risiko, rekomendasi teknis, open questions yang benar-benar belum diputuskan, dan acceptance criteria.

### 1.2 Ruang lingkup

- **DC-27** — Ledger posting authority dan single-writer.
- **DC-28** — Authoritative balance, available balance, payable, dan withdrawable.
- **DC-29** — Withdrawal ledger lifecycle — reserve, commit, restore, settlement.
- **DC-31** — Reconciliation dan monitoring integritas ledger.

Audit statis mencakup:

- `backend/internal/finance/*` (application, infrastructure/repository, delivery/http, worker, verifier, entity, refund, billing, bankaccount boundary, withdrawal fee, account types).
- `backend/internal/worker/reconciliation_worker_v2.go`, `alert_detection_rules.go`, dan pembaca lintas-domain ledger/saldo (`platform/admin`, `pricing/promotion`, `integration/payment` recon, `commerce/*` consumer FinanceService).
- Migrasi `backend/migrations/000001_canonical_schema.up.sql` (tabel/constraint/enum/index terkait).
- Route/wiring `backend/cmd/core_server/routes_core.go` dan `backend/internal/serverboot/dependencies.go`.
- Client `apps/admin`, `apps/mobile`, `apps/web` pada kontrak saldo/withdrawal/ledger/reconciliation.

### 1.3 Di luar lingkup

- Desain ulang P0-A (DC-11 AuditPort / DC-12 Outbox Event Envelope), P0-B (Identity & Access), P0-C (Verification/KYC Foundation).
- Kontrak rinci **DC-30** (review kepemilikan rekening oleh Finance), **DC-32–DC-38** (Bank Account/Withdrawal/Provider) — dirujuk hanya pada batas yang memengaruhi ledger; tidak didesain di sini sebagai P0-D.2/P0-D.3.
- Menetapkan aturan bisnis baru untuk order, escrow, refund, billing, promotion, reversal pasca-settlement, atau fee di luar yang sudah diputuskan Owner (`B-09`/`B-10`).
- Menetapkan endpoint, DTO, nama struct/fungsi/interface final, DDL/migration final, atau implementasi.
- Perubahan source code, database, migration, konfigurasi, deployment, build, test, atau operasi database.

### 1.4 Konvensi label

- **FAKTA** — terverifikasi dari source/migration committed pada audit ini atau tercatat di dokumen Phase 0/1/P0 yang dirujuk.
- **KEPUTUSAN OWNER** — aturan mengikat dari `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`); tidak dibuka ulang.
- **REKOMENDASI** — usulan teknis/arsitektur yang memerlukan review/persetujuan; bukan keputusan bisnis Owner.
- **OPEN QUESTION** — hal yang belum diputuskan atau membutuhkan klarifikasi/review; tidak diisi dengan asumsi.
- **UNVERIFIED** — perilaku runtime/live, database live, provider, worker aktif, atau test yang tidak dijalankan/diperiksa.

### 1.5 Repository state dan batas bukti

**FAKTA:** Branch `main`, HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01`; `docs/architecture/` berstatus untracked; tidak ada perubahan source tracked. Semua temuan berasal dari pembacaan statis source/migration; tidak ada runtime, DB live, provider, worker, atau test yang dijalankan.

### 1.6 Keputusan Owner yang mengikat P0-D.1

| Keputusan Owner | Substansi mengikat | Konsekuensi arsitektur P0-D.1 |
|---|---|---|
| **`B-09`** | Status seller-facing withdrawal: **Menunggu diproses, Sedang diproses, Berhasil, Gagal**; admin/system boleh memakai status operasional lebih rinci. Withdrawal gagal mengembalikan uang ke **available balance** seller. **Retry tidak boleh menyebabkan duplicate debit atau refund.** **Saldo ledger harus akurat.** | DC-29 wajib memiliki invariant reserve/restore/settle sekali per withdrawal dan idempotensi yang mencegah double debit/refund; DC-28 wajib authoritative; DC-31 mendeteksi mismatch. Vocabulary seller dipisahkan dari status operasional internal. |
| **`B-10`** | Min gross Rp10.000; max gross Rp50.000.000; min net Rp10.000; fee default Rp5.000 configurable lewat platform config; zero fee allowed; fee ≥ gross ditolak; seller menanggung fee; fee dipotong dari gross; **fee di-snapshot dan dikunci saat request**; **reserve gross penuh**; settlement memenuhi **gross = net + fee**; **fee adalah platform revenue**; gagal mengembalikan **seluruh gross**; retry tidak boleh duplicate debit/refund. Catatan §21.2: jangan mengarang aturan idempotency Owner baru; **desain teknis idempotency adalah tanggung jawab arsitektur**. | ValidateWithdrawalFee, snapshot fee, settlement legs `DR WITHDRAWAL_COMMITTED gross / CR PLATFORM_BANK net / CR PLATFORM_REVENUE fee`, reserve gross penuh, restore gross penuh, dan idempotensi canonical per movement. Tidak ada fee yang dibukukan pada failed withdrawal karena gross penuh dikembalikan. |
| **`B-13`** | Audit tindakan admin penting: actor, action, affected object, timestamp, reason bila relevan. Audit tidak pernah memuat password, token, NIK asli, atau nomor rekening lengkap. | Semua perubahan/repair admin pada withdrawal/ledger/reconciliation memakai audit transaksional (P0-A AuditPort); payload ledger/audit/event tidak membawa nomor rekening/nilainya. |
| **`B-14`** | Nomor rekening dan snapshot withdrawal dienkripsi di DB; akses dibatasi role/kebutuhan; API/UI masked; data rekening/snapshot dipertahankan untuk kebutuhan operasional/audit/financial lalu dihapus/dianonimkan; **periode retensi numerik belum diputuskan Owner**. | Ledger dan saldo tidak boleh bergantung pada/menyimpan nomor rekening penuh. Snapshot rekening milik Withdrawal/Bank; retensi numerik tetap OPEN QUESTION Owner, bukan asumsi arsitektur. |
| **`B-19`** | Transisi penting wajib reliable events; notifikasi user untuk perubahan penting KYC/bank/withdrawal/pembatasan-pemulihan akun/aktivitas transaksi penting; notifikasi admin untuk tugas actionable; **internal retry/worker/reconciliation tidak boleh membuat notifikasi user**; FCM/realtime/session eviction/outbox wajib kontrak lintas-domain formal. | Event withdrawal/ledger penting lewat transactional outbox P0-A; error outbox tidak boleh diabaikan pada transisi yang diwajibkan; worker/reconciliation internal tidak memicu notifikasi user. |
| **`B-07`** | Review KYC milik Verification; review kepemilikan rekening milik **Finance**; capability dan kontrak lintas-domain terpisah. | Finance memiliki kewenangan review kepemilikan rekening (DC-30 di luar fokus P0-D.1); capability Finance terpisah dari capability review KYC (P0-C). Tidak mendesain ulang DC-30. |
| **`B-08`/`B-11`** | Approved KYC wajib untuk request withdrawal dan penambahan rekening bank; KYC suspended/revoked mencegah request withdrawal baru; **withdrawal approved/in-progress tetap berjalan meski KYC berubah**; KYC restriction hanya untuk request baru. | Gate KYC adalah syarat request withdrawal baru, bukan pembatalan withdrawal yang sudah berjalan; implementasi target wajib selaras dengan P0-C (yang mencatat konflik re-check KYC pada approval di source). |
| **`B-05`/`B-12`** | Production withdrawal terkunci sampai integrasi provider terverifikasi dan disetujui Owner; pilot withdrawal hanya seller whitelist; backend memiliki daftar canonical bank/e-wallet; metode tak didukung tidak ditawarkan. | Gate aktivasi provider/payout berada di luar logika ledger dan tidak boleh dilewati oleh jalur internal/ledger. Canonical bank list milik Bank Account (di luar P0-D.1). |
| **`B-20`** | `SystemCallerID` hanya untuk operasi internal sah, dibatasi, diaudit, tidak boleh dipakai melewati security checks. | Jalur `SystemCallerID` pada withdrawal approval/recovery (`withdraw_service.go:513-517,119-123`) harus ditinjau terhadap batas ini; tidak boleh menjadi bypass capability tanpa batas/audit. |
| **`B-16`/`B-17`/`B-18`** | Identity owns account status/user role; Platform/Governance owns capability catalog/grants; role canonical `user`/`admin`; capability action-level; `user_verifications.status` KYC source of truth. | Finance/Withdrawal mengonsumsi account-status dan KYC via kontrak P0-B/P0-C; capability `finance.*` mengikuti katalog Platform/Governance (P0-B DC-05); tidak mengarang role/capability baru. |

### 1.7 Pemetaan kontrak Phase 1

| Kontrak | Provider → Consumer | Ringkasan yang dirujuk P0-D.1 |
|---|---|---|
| **DC-27** | Finance/Ledger → Withdrawal, Commerce/Seller, Pricing/Promotion, Billing/Refund/Integration/Payment (sesuai ownership detail) | Satu jalur aplikasi authority untuk posting pergerakan keuangan/ledger; mencegah worker/webhook menulis ledger langsung; command idempoten dalam transaksi lokal; tanpa nomor rekening mentah. |
| **DC-28** | Finance/Ledger → Withdrawal, Admin/Finance BFF, Commerce/Seller (earnings display) | Query saldo/available/payable/withdrawable authoritative; gate sinkron sebelum reserve withdrawal; bukan saldo turunan UI; tanpa data rekening. |
| **DC-29** | Finance/Ledger → Withdrawal | Kontrak siklus dana withdrawal: reserve gross saat request, commit, restore seluruh gross saat gagal/reject, settlement net+fee; idempoten; konsisten dengan status withdrawal; tidak ada debit/refund ganda. |
| **DC-31** | Finance/Ledger → Background Processing (monitoring/reconciliation), Admin/Governance (query & repair command) | Laporan/reconciliation discrepancy read-only dan command repair idempoten/teraudit; pisahkan deteksi dan perbaikan; worker tidak menulis langsung. |
| **DC-16** (terkait, Platform) | Platform idempotency store/guard → Withdrawal, Finance/Ledger, Integration/Payment | Mekanisme penjagaan idempotensi teknis; tidak menambah aturan bisnis Owner; integrasi dengan outbox/state transition. |
| **DC-11/DC-12** (P0-A) | Governance/Audit & Platform → semua domain | AuditPort transaksional dan Outbox/Event Envelope; dirujuk, tidak didesain ulang. |
| **DC-18/DC-19/DC-22** (P0-C) | Verification → Bank/Finance/Withdrawal/Admin | Status KYC authoritative, legal identity (tanpa NIK/fingerprint/last4 default), event perubahan KYC/nama legal; dirujuk, tidak didesain ulang. |
| **DC-38/DC-50** (terkait) | Integration/Payment ↔ Withdrawal/Finance | Webhook provider memverifikasi signature dan memanggil command domain owning, bukan repository/ledger langsung; detail di luar P0-D.1. |

---

## 2. Executive Summary

**FAKTA —** Ledger double-entry aktual terdiri dari `financial_accounts`, `ledger_transactions`, dan `ledger_entries` dengan akun system/user/promotion, formula saldo class-aware (Asset/Expense: DR menambah; Liability/Revenue/Equity: CR menambah), CHECK `balance >= 0`, `amount > 0`, transaksi balanced `total_debit = total_credit`, dan UNIQUE `idempotency_key` (`backend/internal/finance/account_types.go:13-78`; `backend/internal/finance/infrastructure/repository/ledger_repository.go:52-241`; `backend/migrations/000001_canonical_schema.up.sql:1118-1208,2523-2526,3235-3238`).

**FAKTA —** `FinanceService` mendeklarasikan dirinya sebagai single entry point ledger (`finance_service.go:23-42`), dan `postLedger` adalah wrapper internalnya (`:71-102`). Namun penulisan ledger aktual **tidak single-writer di layer aplikasi**:

- `PayoutWorker.markSubmissionFailed` memanggil `LedgerRepository.CreateTransaction` langsung untuk kegagalan permanen dengan key `withdrawal_gateway_restore_<id>` dan reference type `WITHDRAWAL_FAIL_RETURN` (`payout_worker.go:30-35,823-843`).
- `WebhookHandler` memanggil `LedgerRepository.CreateTransaction` langsung untuk settlement sukses dengan key `withdraw_settle_<id>` / reference type `WITHDRAWAL_SETTLE` (`webhook_handler.go:335-373`) dan untuk failure restore dengan key `withdrawal_gateway_restore_<id>` / `WITHDRAWAL_FAIL_RETURN` (`:520-551`).
- Jalur manual/recovery memakai `FinanceService` dengan key berbeda: restore `withdrawal_restore_<id>` (`finance_service.go:1386-1438`) dan settlement `withdrawal_complete_<id>` (`:1451-1517`).
- `SystemAccountBootstrap` membuat akun system dan mengisi saldo awal float Rp9.000.000.000.000.000 pada `PLATFORM_BANK`/`BANK_SETTLEMENT` tanpa ledger entry (`system_account_bootstrap.go:47-116,178-182`).

**FAKTA —** `ReconciliationWorkerV2.checkWithdrawalConsistency` membandingkan `SUM(amount)` withdrawal berstatus `REQUESTED` **dan** `PROCESSING` terhadap saldo global `WITHDRAWAL_PENDING` (`reconciliation_worker_v2.go:768-819`), padahal approval memindahkan dana `WITHDRAWAL_PENDING → WITHDRAWAL_COMMITTED` (`finance_service.go:1251-1303`; `withdraw_service.go:601-620`). Ini mismatch definisi expected balance pada source.

**FAKTA —** Source memiliki 12 status withdrawal internal (`withdrawal_status_enum`, migration `:343`; `withdraw_repository.go:12-75`), dua status terminal sukses (`SETTLED` gateway vs `COMPLETED` manual), summary `PILOT_BLOCKED` yang bukan final backend tetapi diperlakukan berbeda di sebagian client, dan pemetaan ke empat status seller `B-09` belum ada di source/`OWNER_DECISIONS.md`. Snapshot rekening withdrawal masih text biasa di DB menurut audit Phase 0.2 (`PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md` §4.4), bertentangan dengan target `B-14`.

**FAKTA —** Outbox error diabaikan (`_ =`) pada withdrawal request/approve/reject (`withdraw_service.go:448-459,639-648,755-766`), tetapi fail-closed pada manual completion dan webhook completed/failed (`withdraw_service.go:875-889`; `webhook_handler.go:403-419,577-594`). Recovery operator diaudit tetapi tidak mengeluarkan outbox (`withdraw_recovery.go:232-248`).

**KEPUTUSAN OWNER —** Untuk withdrawal: reserve gross penuh; fee dipotong dari gross dan snapshot dikunci saat request; settlement `gross = net + fee`; fee adalah platform revenue; failure mengembalikan gross penuh ke available balance; retry tidak boleh duplicate debit/refund; saldo ledger harus akurat (`B-09`/`B-10`). Desain teknis idempotency/transaksi adalah tanggung jawab arsitektur (`B-10` §21.2); dokumen ini tidak mengarang aturan bisnis idempotency baru. Audit penting mengikuti `B-13`; event andal dan batas notifikasi mengikuti `B-19`; data sensitif mengikuti `B-14`; provider gate/pilot mengikuti `B-05`/`B-12`; KYC gate/continuity mengikuti `B-08`/`B-11`.

**REKOMENDASI —** (1) Finance/Ledger menjadi **satu-satunya application authority** untuk `financial_accounts`, `ledger_transactions`, `ledger_entries`, dan akun system; repository menjadi internal. (2) Withdrawal tetap pemilik `withdrawals` dan status, tetapi semua pergerakan ledger (reserve/commit/reject/restore/settle) dipanggil melalui kontrak command Finance/Ledger dalam transaksi lokal yang sama; worker/webhook/reconciliation memanggil application service Withdrawal/Finance, bukan `LedgerRepository`. (3) Satu identitas idempotensi kanonik per pergerakan withdrawal (mis. `withdrawal_request_<id>`, `withdrawal_commit_<id>`, `withdrawal_restore_<id>`, `withdrawal_settle_<id>`) sehingga double restore/settle tidak mungkin; migrasi key lama dibahas sebagai OPEN QUESTION teknis. (4) Kontrak DC-28 mendefinisikan ulang secara eksplisit available/payable/withdrawable/reserved/in-flight/lifetime/total withdrawn dengan fail-closed dan tanpa data rekening. (5) DC-31 memisahkan deteksi read-only dan repair command teraudit; expected balance model diselaraskan dengan formula class-aware dan seed terdokumentasi. (6) Event/audit memakai P0-A DC-12/DC-11 secara fail-closed.

**OPEN QUESTION / UNVERIFIED —** Periode retensi numerik rekening/snapshot (`B-14`) belum diputuskan Owner. Kebijakan reversal/koreksi setelah settlement, aturan bisnis ledger untuk order/escrow/refund/billing/promotion, pemetaan status internal→seller/admin, definisi "approved/in-progress" untuk `B-08`, larangan self-review, dan otorisasi repair belum ditetapkan Owner. Perilaku runtime worker/provider/DB live dan hasil verifikasi/reconciliation aktual **UNVERIFIED**.

---

## 3. Fakta Implementasi dan Bukti Source

> Seluruh bagian ini **FAKTA statis** dari source/migration committed; runtime/live **UNVERIFIED**.

### 3.1 Model data dan constraint database

| Objek | Fakta (path/baris) |
|---|---|
| `financial_accounts` | Kolom `id`, `user_id` nullable, `account_type varchar`, `balance bigint default 0`, `currency varchar(8) default 'IDR'`, `name`, `is_active`, `holder_type`, `holder_id`, timestamps; CHECK `balance >= 0`; CHECK promotion scope (`PROMOTION_ALLOCATION` wajib `user_id/ holder_type/ holder_id`, selain itu `holder_*` null) (`000001_canonical_schema.up.sql:1118-1132`). Partial unique index: system account `(account_type) WHERE user_id IS NULL`; user account `(user_id, account_type) WHERE user_id IS NOT NULL AND account_type <> 'PROMOTION_ALLOCATION'`; promotion holder `(user_id, account_type, holder_id)` (`:3044-3046`). |
| `ledger_transactions` | `id`, `idempotency_key varchar`, `reference_type`, `reference_id`, `order_id`, `payment_id`, `total_debit`, `total_credit`, `created_at bigint`; CHECK `total_debit = total_credit`, non-negatif; UNIQUE `idempotency_key` (`:1195-1208,2523-2526`); index `order_id`, `payment_id`, `(reference_type, reference_id)` (`:2842-2844`). |
| `ledger_entries` | `id`, `transaction_id`, `account_id`, `entry_type varchar` CHECK `debit`/`credit`, `amount bigint > 0`, `balance_after`, `created_at bigint`, `entry_sequence` dari sequence; index `(account_id, created_at)`, unique partial `entry_sequence`, index `transaction_id`; FK ke `financial_accounts(id)` dan `ledger_transactions(id)` `ON DELETE RESTRICT` (`:1177-1208,2839-2841,3235-3238`). |
| `withdrawals` | `id`, `amount`, `status withdrawal_status_enum default 'REQUESTED'`, `seller_id`, `bank_account_id`, `idempotency_key text default ''`, snapshot `bank_name_snapshot`, `bank_code_snapshot`, `account_number_snapshot`, `account_holder_snapshot`, `external_reference_id`, `gateway_response`, `failure_reason`, `submitted_at`, `settled_at`, `retry_count`, `fee_amount bigint default 0`, `gateway_reference_no`; CHECK `fee_amount >= 0`, CHECK `(amount - fee_amount) >= 10000`, CHECK `amount > 0` (`:2390-2416`); UNIQUE partial `idx_withdrawals_idempotency_key` WHERE `idempotency_key <> ''` (`:3033`); composite FK `(seller_id, bank_account_id) → bank_accounts(user_id, id)` `ON DELETE RESTRICT` (`:3467-3468`). |
| `withdrawal_status_enum` | 12 nilai: `REQUESTED`, `PROCESSING`, `SUBMITTED`, `SETTLING`, `SETTLED`, `FAILED_RETRYABLE`, `FAILED_FINAL`, `PILOT_BLOCKED`, `COMPLETED`, `FAILED`, `SUBMISSION_UNCERTAIN`, `AWAITING_APPROVAL` (`:343`; entity `withdraw_repository.go:12-63`). |
| `idempotency_records` | Tabel idempotency generik Platform (`:1165-1175`), terpisah dari idempotency ledger/withdrawal. |

**FAKTA lanjutan dari audit Phase 0.2:** kolom `account_number_snapshot`/nomor rekening dianggap masih plaintext di DB pada audit tersebut (`PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md` §4.4, §13(18)); tidak ada trigger/constraint yang melarang `UPDATE`/`DELETE` pada `financial_accounts`/`ledger_*` selain FK `RESTRICT`; tidak ada kolom versi/key untuk enkripsi snapshot.

### 3.2 Chart of accounts dan formula saldo

**FAKTA** (`backend/internal/finance/account_types.go`):

- `AccountClass` membedakan `Asset`, `Liability`, `Revenue`, `Expense`, `Equity`; `DebitIncreasesBalance()` true hanya `Asset`/`Expense` (`:13-51`).
- `AccountClassOf` memetakan liability: `GATEWAY_CLEARING`, `SELLER_PAYABLE`, `WITHDRAWAL_PENDING`, `WITHDRAWAL_COMMITTED`, `BUYER_REFUNDABLE`, `PROMOTION_CREDIT`, `PROMOTION_ALLOCATION`, `PROMOTION_REFUND_PENDING`; revenue: `PLATFORM_REVENUE`; asset: `PLATFORM_BANK`; default: `BANK_SETTLEMENT` liability dan unknown asset (`:24-45`).
- Konstanta akun: system `GATEWAY_CLEARING`, `SELLER_PAYABLE`, `PLATFORM_REVENUE`, `BANK_SETTLEMENT`, `WITHDRAWAL_PENDING`, `WITHDRAWAL_COMMITTED`, `PLATFORM_BANK`; user `BUYER_REFUNDABLE`; promotion `PROMOTION_CREDIT`, `PROMOTION_ALLOCATION`, `PROMOTION_REFUND_PENDING` (`:53-78`).
- Konvensi tanda: positif = debit (`+`), negatif = credit (`-`); ledger repository menghitung `newBalance = oldBalance + Amount` untuk Asset/Expense dan `newBalance = oldBalance - Amount` untuk Liability/Revenue/Equity (`ledger_repository.go:179-205`). Semua saldo disimpan positif dan CHECK `balance >= 0`.
- `GetSellerEarningsLedger` menghitung `available_balance` dari `SELLER_PAYABLE.balance`, dan `lifetime_earnings` dari credit entry dengan reference type release (`order_release`, `partial_refund_release`) dikurangi debit `refund_reversal`; withdrawal request/restore tidak dihitung sebagai earnings (`ledger_repository.go:625-678`; `finance_service.go:108-158`).

### 3.3 Mekanisme `LedgerRepository.CreateTransaction`

**FAKTA** (`ledger_repository.go:30-241,279-382`):

1. Validasi input entry tidak kosong; jumlah bertanda harus nol; jika tidak, **panic** (`:63-82`).
2. Kumpulkan account ID unik lalu **sort** sebelum lock (`:84-99`).
3. Normalisasi payload kanonik (multiset `(account_id, signed_amount)` terurut) (`:101-113,263-277`).
4. Jika `idempotency_key` sudah ada: muat transaksi tersimpan; payload identik → `(false, id, nil)` tanpa menulis; payload berbeda → `*ledgerepo.IdempotencyConflictError` tanpa menulis (`:105-113,279-382`).
5. INSERT `ledger_transactions ... ON CONFLICT (idempotency_key) DO NOTHING`; jika kalah race, re-select winner lalu bandingkan payload (`:115-143`).
6. Lock akun terkait `SELECT ... FOR UPDATE`, urut berdasarkan account ID (sudah di-sort) (`:145-177`).
7. Ambil `account_type` tiap akun, lalu untuk setiap entry hitung saldo baru class-aware, `UPDATE financial_accounts SET balance = ...`, dan INSERT `ledger_entries` (`:179-238`).
8. Tidak ada method untuk update/delete/reverse ledger transaction/entry; koreksi hanya mungkin melalui transaksi baru (kompensasi).

**FAKTA — helper saldo/akun:** `GetAccountBalance` dan `GetAccountBalanceForUpdate` (`:391-433`); `GetSystemAccountID` (`user_id IS NULL`) (`:435-455`); `GetUserAccountID`/`GetOrCreateUserAccount` dengan partial unique ON CONFLICT (`:457-517`); `GetHolderAccountID`/`GetOrCreateHolderAccount` untuk `PROMOTION_ALLOCATION` (`:519-588`); `TransactionExistsByKey` (`:590-610`); `CountTransactionsByEntityID` (`:692-710`).

### 3.4 Semua jalur penulisan ledger aktual (FAKTA)

Pemeriksaan statis non-test menemukan pemanggilan `CreateTransaction(` hanya di:

1. `FinanceService.postLedger` (`finance_service.go:78-102`), dipakai oleh method berikut:
   - Order/escrow: `RecordOrderRelease` (`:186-236`; key `order_release_<order_id>`; reference type `order_release`; DR `GATEWAY_CLEARING` / CR `SELLER_PAYABLE` sellerNet / CR `PLATFORM_REVENUE` commission).
   - Subscription: `RecordSubscriptionRevenue` (`:263-293`; key `seller_subscription_payment_<payment_id>`; ref `seller_subscription_payment`), `RecordSubscriptionPaymentFeeRevenue` (`:312-366`; key `subscription_fee_revenue_<payment_id>`; ref `subscription_fee_revenue`).
   - Gateway payment settlement: `RecordGatewayPaymentSettlement` (`:401-475`; key `payment_settlement_<provider_transaction_id>`; ref `payment_settlement`; DR `BANK_SETTLEMENT` +gross / CR `GATEWAY_CLEARING` -gross pada source) dan `RecordBuyerPaymentFeeRevenue` (`:506-555`; key `payment_fee_revenue_<payment_id>`; ref `payment_fee_revenue`).
   - Billing fee: `RecordBillingPaymentFeeRevenue` (`:578-628`; key `billing_fee_revenue_<payment_id>`; ref `billing_fee_revenue`).
   - Refund: `RecordRefundReversal` (`:742-925`; key `refund_reversal_<refund_id>`; ref `refund_reversal`) dan `RecordPartialRefundRelease` (`:968-1040`; key `partial_release_<refund_id>`; ref `partial_refund_release`).
   - Withdrawal manual/recovery: `RecordWithdrawalRequest` (`:1177-1229`; key `withdrawal_request_<withdrawal_id>`; ref `withdrawal_request`; DR `SELLER_PAYABLE` / CR `WITHDRAWAL_PENDING`), `RecordWithdrawalCommit` (`:1251-1303`; key `withdrawal_commit_<id>`; ref `withdrawal_commit`; DR `WITHDRAWAL_PENDING` / CR `WITHDRAWAL_COMMITTED`), `RecordWithdrawalReject` (`:1323-1375`; key `withdrawal_reject_<id>`; ref `withdrawal_reject`; DR `WITHDRAWAL_PENDING` / CR `SELLER_PAYABLE`), `RecordWithdrawalRestore` (`:1386-1438`; key `withdrawal_restore_<id>`; ref `withdrawal_restore`; DR `WITHDRAWAL_COMMITTED` / CR `SELLER_PAYABLE`), `RecordWithdrawalComplete` (`:1451-1517`; key `withdrawal_complete_<id>`; ref `withdrawal_complete`; legs dari `BuildWithdrawalSettlementLegs`).
   - Promotion (`promotion_finance.go`): `RecordPromotionCreditAllocation`/`ApplyPromotionCreditToBudget` (key `promotion_credit_allocation_<promotion_id>`), `RecordQualifiedImpression` (key `promotion_qi_<qualified_impression_id>`), `RecordPromotionAllocationReleaseSplit` (key `promotion_allocation_release_<promotion_id>`), `RecordPromotionContractFunding` (key `promotion_contract_funding_<contract_id>`), `RecordPromotionLateCaptureRefund` (key `promotion_late_capture_refund_<payment_id>`), `RecordPromotionRefundSettlement` (key `promotion_refund_settlement_<refund_reference_id>`) (`promotion_finance.go:116-187,208-281,319-406,438-542,555-610,618-670,694-751`).
2. **`PayoutWorker.markSubmissionFailed`** — direct `w.ledgerRepo.CreateTransaction(...)` untuk `ErrorTypePermanent` (`payout_worker.go:782-866`, khusus `:823-843`): key `withdrawal_gateway_restore_<id>` (konstanta `:35`), reference type `WITHDRAWAL_FAIL_RETURN`, DR `WITHDRAWAL_COMMITTED` / CR `SELLER_PAYABLE` sebesar gross.
3. **`WebhookHandler`** — direct `h.ledgerRepo.CreateTransaction(...)`:
   - `handleSuccessCallback` (`webhook_handler.go:268-422`): key `withdraw_settle_<id>` (`:335`), ref `WITHDRAWAL_SETTLE` (`:368`), legs `BuildWithdrawalSettlementLegs`; setelah ledger `MarkSettled`, outbox `withdrawal.completed` fail-closed (`:386-419`).
   - `handleFailedCallback` (`:488-602`): key `withdrawal_gateway_restore_<id>` (`:520`), ref `WITHDRAWAL_FAIL_RETURN` (`:546`), restore gross; `MarkFailed`, outbox `withdrawal.failed` fail-closed (`:570-594`).
4. `SystemAccountBootstrap.EnsureSystemAccounts` — INSERT akun system dengan seed `PLATFORM_BANK` dan `BANK_SETTLEMENT` Rp9e15 tanpa ledger entry (`system_account_bootstrap.go:89-116,121-202`).
5. `LedgerRepository.GetOrCreateUserAccount`/`GetOrCreateHolderAccount` — INSERT akun user/promotion (`ledger_repository.go:481-517,551-588`).

**FAKTA — consumer yang memanggil FinanceService (bukan langsung ledger):** Order (`commerce/order/application/order_payment_service.go:30-34,277`; `order_completion_service.go:1059`), Subscription (`commerce/subscription/application/subscription_payment_service.go:51-59,236-239`), Billing (`finance/billing/application/billing_service.go:57,68`; `billing_settlement.go:151-164`), Refund (`finance/refund/application/refund_gateway.go:42-44,512-520,558` via `SetFinanceReverser`), Promotion (`pricing/promotion/contract/application/contract_service.go:6-7,1482,1532,2119`; `delivery/application/qualification_service.go:270` memakai `FinanceService`), Integration payment (`integration/payment/application/canonical_finalization_service.go:101-111`; `payment_webhook.go:126-213`), Seller handler (`commerce/seller/delivery/http/seller_handler.go:36,46,1019-1196` untuk snapshot/history). Semua pemanggil memakai `FinanceService` sebagai pintu, kecuali worker/webhook withdrawal dan bootstrap.

**FAKTA — pembaca ledger:** `admin_finance_handler.go` (ListLedger/GetSummary/RunVerifier), `admin_reconciliation_handler.go`, `ReconciliationWorkerV2`, `TotalMoneyInvariantChecker`, `monitoring` (`internal/monitoring`/alert), `finance/verifier`, `platform/admin` (`admin_repository_impl.go:268` join `SELLER_PAYABLE`; `:510` `PLATFORM_REVENUE`), `pricing/promotion/monitoring` (`monitoring_repository_impl.go`), `integration/payment/application/recon/audit/resolver.go`, `worker` alert rules. Pemeriksaan ini tidak menjalankan query live.

### 3.5 Kontrak fee dan settlement withdrawal di source (FAKTA)

- `withdrawal_fee.go`: `MinNetWithdrawalPayout = 10_000` (`:16`); `ValidateWithdrawalFee(gross, fee)` menolak gross ≤0, fee negatif, `fee >= gross`, dan `net < 10_000`; mengembalikan `net = gross - fee` (`:78-93`). Komentar menyebut fungsi ini sebagai satu-satunya authority validitas fee dan semua settlement path wajib memanggilnya (`:62-77`).
- `BuildWithdrawalSettlementLegs(gross, fee)` membangun 3 leg kanonik: `DR WITHDRAWAL_COMMITTED +gross`, `CR PLATFORM_BANK -net`, `CR PLATFORM_REVENUE -fee`; invariant `gross = net + fee`, Σ leg = 0 (`:95-137`).
- `WithdrawalSettlementBlockedMarker = "SETTLEMENT_BLOCKED_INVALID_FEE"` untuk menandai fee snapshot invalid pada webhook success tanpa posting ledger/status (`:105-110`; disebut juga Phase 0.2 Bank §6.6).
- `withdraw_service.go`: konstanta `MinWithdrawalAmount=10_000`, `MaxWithdrawalAmount=50_000_000` (`:40-44`); request mengambil fee dari `WithdrawalFeeProvider` (`:351-366`), lalu `ValidateWithdrawalFee`; settlement manual memakai `BuildWithdrawalSettlementLegs` (`finance_service.go:1465-1474`); worker/webhook memakai `BuildWithdrawalSettlementLegs` (`webhook_handler.go:299-333`) / validasi fee sesuai Phase 0.2 Bank.

### 3.6 Withdrawal application service, worker, webhook, dan recovery (FAKTA)

| Jalur | Fakta path/baris |
|---|---|
| Request withdrawal | `WithdrawService.RequestWithdrawal` (`withdraw_service.go:305-479`): validasi seller ID/amount range; guard account active `EnsureActive` (`:326-333`); guard seller identity `IsSeller` (`:335-347`); dalam tx: `GetSellerWithdrawalFee` → `ValidateWithdrawalFee` (`:351-366`); `IsUserVerifiedTx` (`:368-376`); `AssertSellerWithdrawalAllowed` mengunci `SELLER_PAYABLE` FOR UPDATE + ceiling (`:383-385`; `finance_service.go:1115-1156`); single active withdrawal `GetActiveBySellerID` (`:387-400`); default bank lock + wajib `approved` (`:402-418`); insert row dengan `idempotency_key=withdrawal_request_<id>` + snapshot bank (`:420-438`); `RecordWithdrawalRequest` (`:440-445`); outbox `withdrawal.requested` error **diabaikan** (`:447-459`). Komentar menyebut HTTP tidak menerima idempotency key dari client (`:300-304`). |
| Approve | `WithdrawService.ApproveWithdraw` (`:501-653`): validasi caller; capability `finance.withdraw.review` **kecuali** `auth.IsSystemCaller` (`:511-517`); lock withdrawal, wajib `REQUESTED` (`:523-533`); **re-check KYC** `IsUserVerifiedTx` (`:535-546`); lock bank account terkait, wajib milik seller, belum deleted, `approved` (`:548-599`); `RecordWithdrawalCommit` (`:601-605`); CAS `REQUESTED→PROCESSING` (`:607-620`); audit `withdraw_approved` via `adminAuditLogger.LogTx` (`:624-635`); outbox `withdrawal.approved` error diabaikan (`:637-649`). |
| Reject | `WithdrawService.RejectWithdraw` (`:678-770`): capability; untuk `REQUESTED` pakai `RecordWithdrawalReject`, untuk `PROCESSING` pakai `RecordWithdrawalRestore` (`:708-715`); update status `FAILED`; audit; outbox `withdrawal.rejected` error diabaikan (`:755-766`). |
| Manual completion | `WithdrawService.MarkProcessed` (`:796-895`): capability; status harus `PROCESSING`; external reference harus kosong; `RecordWithdrawalComplete` (`:837`); status `COMPLETED` CAS; audit; outbox `withdrawal.completed` **fail-closed** (`:875-889`). |
| Operator recovery | `WithdrawService.RecoverWithdrawal` (`withdraw_recovery.go:110-257`): capability `finance.withdraw.review` kecuali `SystemCaller`; reason wajib; `refund` hanya `FAILED_RETRYABLE` → `RecordWithdrawalRestore` + `FAILED`; `retry` hanya `FAILED_RETRYABLE` → reset retry + `PROCESSING`; `attach_reference` hanya `SUBMISSION_UNCERTAIN` → set `gateway_reference_no` tanpa ubah status/ledger; audit `withdraw_recovered` (`:232-248`); **tidak ada outbox**. |
| Payout worker | `PayoutWorker` (`payout_worker.go`): aktif hanya bila dikonfigurasi `PAYOUT_ENABLE_WORKER=true` (Phase 0.2 Bank §3.4); memproses `PROCESSING` dan `FAILED_RETRYABLE`; pilot whitelist → `PILOT_BLOCKED` tanpa ledger; claim submission sebelum HTTP; success/queued/uncertain/retryable tidak memposting ledger; permanent failure memposting restore langsung (`:782-866`, `:823-843`). Tidak memeriksa KYC (Phase 0.2 Bank §7.4). |
| Webhook | `WebhookHandler.HandleCallback` (`webhook_handler.go:105-602`): success settlement direct ledger + `MarkSettled` + outbox fail-closed (`:268-422`); failed restore direct ledger + `MarkFailed` + outbox fail-closed (`:488-602`); pending/queued/approved mengubah status; final duplicate diabaikan; fee invalid success memblokir settlement tanpa ledger/status (Phase 0.2 Bank §6.6). Signature diverifikasi di delivery adapter (Phase 0.2 Bank §6.6). Tidak memeriksa KYC. |
| Payout reconciliation | `PayoutReconciliationService` (`payout_reconciliation.go`): query provider lalu memanggil `WebhookHandler.HandleCallback`; aktif hanya jika `PAYOUT_ENABLE_RECONCILIATION` (`default false` per Phase 0.2 Bank §3.4–§3.5). |
| Reconciliation V2 | `ReconciliationWorkerV2` (`internal/worker/reconciliation_worker_v2.go`): cek transaksi tidak balanced (`:551-594`), saldo akun vs hasil rekonstruksi class-aware + seed (`:596-716`), akun kritikal negatif (`:718-766`), konsistensi withdrawal `REQUESTED`+`PROCESSING` vs `WITHDRAWAL_PENDING` (`:768-819`) — **mismatch** dengan perpindahan commit ke `WITHDRAWAL_COMMITTED`. |
| Total money invariant | `TotalMoneyInvariantChecker` (`finance/application/total_money_invariant_checker.go:43-225`): read-only per-account `stored == computed + seed` untuk `BANK_SETTLEMENT`/`PLATFORM_BANK`; default shadow mode; worker gate `TOTAL_MONEY_INVARIANT_WORKER` default true (`:14-19`); alert hanya bila bukan shadow (`:106-118`). |
| Verifier | `finance/verifier/verifier.go` (`Verify`: `:233-248`): snapshot read-only dari accounts/transactions/entries/payments/orders/withdrawals/refunds/outbox/promotion; section double-entry (`:377`), account balance (`:416`), settlement release (`:464`), withdrawal invariants (`:550-765`), refund, promotion, QI reconciliation, outbox correlation (`:1169`). Verifier memetakan reference type/key/status (termasuk `withdrawal_request`, `withdrawal_commit`, `withdrawal_reject`, `withdrawal_restore`, `withdrawal_complete`, `WITHDRAWAL_SETTLE`, `WITHDRAWAL_FAIL_RETURN`) dan mengharapkan pola per status (`:550-765`). |
| Reconciliation result | `entity/reconciliation_result.go`: severity/action; `ActionAutoRepaired` hanya dipertahankan untuk row historis, tidak ada code path baru; komentar menyatakan reconciliation verification-only dan koreksi melalui method FinanceService dengan operator (`:46-64`); `WithAction/WithDoubleCheck` (`:110-130`). |
| Admin read-only & audit | `admin_finance_handler.go`: `ListLedger` (`:84`), `RunVerifier` (`:354`), `GetSummary` (`:652`), audit `LogSafe` (`:120,388`); `admin_reconciliation_handler.go`: list/get/latest (`:179,229,264`); `admin_payout_handler.go`: approve/reject/mark-processed/approve-iris/recover + `LogSafe`/`LogTx`; route capability `finance.withdraw.read` untuk ledger/verifier/summary/reconciliation/whitelist audit dan `finance.withdraw.review` untuk aksi payout (`routes_core.go:1149-1257,1385-1398`). |

### 3.7 Rekonsiliasi, monitoring, dan audit/outbox (FAKTA)

- `ReconciliationWorkerV2` melakukan query read-only dan menyimpan hasil rekonsiliasi (bukan mutasi ledger); beberapa worker monitoring/alert membaca ledger/withdrawal (Phase 0.2 Bank §11.3; runtime aktivasi **UNVERIFIED**).
- `verifier` dan `TotalMoneyInvariantChecker` read-only; tidak ada auto-fix. `ReconciliationWorkerV2` juga tidak mengoreksi state; hasil dilaporkan.
- Event withdrawal yang ditemukan di source: `withdrawal.requested`, `withdrawal.approved`, `withdrawal.rejected`, `withdrawal.completed`, `withdrawal.failed` (`withdraw_service.go:458,648,765,877`; `webhook_handler.go:416,591`).
- Audit admin withdrawal: `LogTx` pada approve/reject/mark-processed/recovery (`withdraw_service.go:624,739,860`; `withdraw_recovery.go:232`); beberapa handler/aksi lain memakai `LogSafe` (`admin_finance_handler.go:120,388`; `admin_payout_handler.go`).
- Phase 0.2 Bank §7.3 dan §13(9) mencatat direct ledger write worker/webhook, key berbeda, dan mismatch expected balance — kontradiksi dengan komentar kontrak `FinanceService` (`finance_service.go:23-35`).
- Phase 0.2 Bank §7.4 mencatat tidak ada pemeriksaan KYC di `WebhookHandler`, reconciliation, manual completion, atau recovery; hanya request/approval yang memeriksa. P0-C mencatat re-check approval sebagai konflik terhadap `B-08` (R-P0C-02).

### 3.8 Ringkasan gap implementasi terhadap keputusan Owner/target

| Area | Fakta source | Gap terhadap target/Owner |
|---|---|---|
| Single-writer ledger (DC-27) | `FinanceService` choke point, tetapi `PayoutWorker` dan `WebhookHandler` memanggil `LedgerRepository.CreateTransaction` langsung (`payout_worker.go:823-843`; `webhook_handler.go:364-373,542-551`). | Tidak ada single application authority yang ditegakkan; target AP-01/AP-07 terlanggar. |
| Idempotency withdrawal | Key restore/settle berbeda antar jalur: `withdrawal_restore_<id>` vs `withdrawal_gateway_restore_<id>`; `withdraw_settle_<id>` vs `withdrawal_complete_<id>`; guard status/CAS menjadi pelindung utama. | Risiko duplicate movement bila guard status/race/bypass salah; tidak ada satu identitas gerakan kanonik per withdrawal. Desain teknis idempotency wajib ditetapkan arsitektur (`B-10` §21.2). |
| Invariant uang withdrawal | Gross min/max, net min, fee ≥ gross ditolak, `ValidateWithdrawalFee`, `BuildWithdrawalSettlementLegs`, DB CHECK `net>=10000`, reserve gross, restore gross di source. | Sebagian besar invariant sudah ada; penegakan terpusat & fail-closed lintas jalur (termasuk direct writer) belum. |
| Reconciliation consistency | `ReconciliationWorkerV2` menjumlah `REQUESTED`+`PROCESSING` lalu dibandingkan `WITHDRAWAL_PENDING`, padahal `PROCESSING` sudah pindah ke `WITHDRAWAL_COMMITTED`. | Expected model salah; dapat memicu false mismatch/alert. |
| Balance semantics (DC-28) | `GetSellerWithdrawable` mengembalikan `PayableBalance = Withdrawable = SELLER_PAYABLE.balance`; `GetSellerEarningsSnapshot` menamai `AvailableBalance` dari `SELLER_PAYABLE.balance`; saldo akun system `WITHDRAWAL_*` global (tanpa `user_id`). | Istilah available/payable/withdrawable/reserved/in-flight belum didefinisikan formal; atribusi per-seller in-flight hanya lewat tabel `withdrawals`. |
| Status withdrawal | 12 status internal; dua terminal sukses (`SETTLED`/`COMPLETED`); `PILOT_BLOCKED` bukan final backend; client/admin/mobile belum seragam; empat status seller `B-09` belum dipetakan. | Vocabulary seller/admin dan projection target belum ditetapkan; status ganda berisiko kebingungan laporan/kontrak. |
| KYC continuity | Approval memeriksa ulang `IsUserVerifiedTx` (`withdraw_service.go:535-546`); worker/webhook/recovery tidak memeriksa. | `B-08`: withdrawal approved/in-progress tetap berjalan meski KYC berubah; selaras dengan temuan P0-C R-P0C-02 (perlu penyelesaian kontrak, bukan aturan baru). |
| Data sensitif (B-14) | Snapshot rekening disimpan di `withdrawals`; audit Phase 0.2 mencatat plaintext di DB; ledger/audit/event tidak semestinya membawa nomor rekening; retensi numerik belum diputuskan. | Enkripsi/masking/retensi snapshot harus mengikuti B-14; P0-D.1 hanya menetapkan ledger tidak membutuhkan/menyimpan nomor rekening. |
| Outbox/audit (P0-A/B-13/B-19) | Outbox request/approve/reject diabaikan; recovery tanpa outbox; completed/failed fail-closed; `LogSafe`/`LogTx` bercampur. | Transisi penting tidak selalu atomik dengan event/audit; perlu migrasi ke P0-A AuditPort/outbox fail-closed. |
| Otorisasi (B-20/B-17) | `ApproveWithdraw`/`RecoverWithdrawal` memberi bypass capability untuk `SystemCallerID` (`withdraw_service.go:513-517`; `withdraw_recovery.go:119-123`); self-review withdrawal tidak dicegah (Phase 0.2 Bank). | `B-20` membatasi `SystemCallerID`; larangan self-review belum tercatat di `OWNER_DECISIONS.md` (OPEN QUESTION). |
| Bootstrap saldo | Saldo awal Rp9e15 untuk `PLATFORM_BANK`/`BANK_SETTLEMENT` tanpa ledger entry; verifier/recon checker memberi offset seed. | Perlu perlakuan/dokumentasi accounting formal; tanpa aturan baru di P0-D.1 (OPEN QUESTION). |

---

## 4. Finance/Ledger Ownership dan Single-Writer Authority (Target)

### 4.1 Data dan agregat yang dimiliki Finance/Ledger

**REKOMENDASI** (mengikuti `TARGET_ARCHITECTURE.md` §5–§6 dan `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`):

| Data/agregat | Pemilik target | Jalur tulis yang diizinkan | Catatan |
|---|---|---|---|
| `financial_accounts` (system, user, holder/promotion) | Finance/Ledger | Finance/Ledger application service/repository internal; pembuatan akun system via bootstrap/command Finance; akun user via command Finance | Tidak boleh INSERT/UPDATE langsung dari domain lain, worker, webhook, atau admin. |
| `ledger_transactions`, `ledger_entries` | Finance/Ledger | Hanya lewat command posting Finance/Ledger (termasuk withdrawal ledger commands) | Append-only; tidak ada update/delete; koreksi hanya compensating transaction. |
| Aturan posting, saldo, fee/settlement mechanics, idempotency ledger, reconciliation read model Finance | Finance/Ledger | Finance/Ledger application service | Command/query contract dipublikasikan; detail repository internal. |
| Kewenangan review kepemilikan rekening bank | Finance (DC-30, di luar fokus P0-D.1) | Capability/kontrak Finance terpisah dari review KYC (`B-07`) | Data `bank_accounts` tetap milik Bank Account; Finance memutuskan review, Bank menjalankan transisi via kontrak (tidak didesain di sini). |
| Kewenangan review KYC | Verification (P0-C) | Kontrak P0-C | Bukan milik Finance; Finance mengonsumsi status/legal identity via DC-19/DC-22. |

**REKOMENDASI — bukan milik Finance/Ledger:**

- `withdrawals`, lifecycle/status withdrawal, snapshot rekening withdrawal, dan keputusan transisi withdrawal → milik **Withdrawal** (dengan kewenangan review kepemilikan rekening Finance sesuai `B-07` hanya untuk DC-30).
- `bank_accounts` dan canonical bank/e-wallet list → milik **Bank Account** (`B-05`/`B-06`/`B-12`).
- `orders`, `escrows`, `refunds`, `billing`, `promotion` aggregate rows → dimiliki domain masing-masing (Commerce/Refund/Billing/Pricing; detail ownership domain di luar P0-D.1, masih PRELIMINARY kecuali yang ditetapkan Owner).
- `user_verifications`, KYC evidence/NIK binding → **Verification/KYC** (P0-C).
- `users`, `user_profiles`, `users.account_status`, role → **Identity & Access** (P0-B); leadership capability catalog/grants → Platform/Governance (`B-17`).
- Audit append-only dan outbox infrastructure → governance/Platform sesuai P0-A DC-11/DC-12.
- Integration/Payment provider adapter/payload references → Integration/Payment ACL (DC-38/DC-50).

### 4.2 Aturan single-writer

**REKOMENDASI:**

1. **Satu application authority** untuk ledger: seluruh posting/posting reversal/refund/release/settlement/reserve/commit/restore masuk melalui command contract Finance/Ledger (DC-27/DC-29); repository PostgreSQL adalah detail internal yang tidak boleh diimpor/dipanggil worker, webhook, admin, atau domain lain.
2. **Forbidden:** SQL langsung lintas domain ke `financial_accounts`/`ledger_transactions`/`ledger_entries`; `LedgerRepository.CreateTransaction` dari worker/webhook/reconciliation/admin; mutasi `balance` langsung (saat ini hanya `LedgerRepository` yang melakukannya pada source non-test — fakta yang harus dipertahankan sebagai invariant).
3. **Withdrawal** tetap authority atas row `withdrawals`/status/snapshot; Withdrawal orchestration memanggil command Finance/Ledger di transaksi lokal yang sama (model saat ini yang dipertahankan di monolith; bila nanti dipisah, butuh kontrak/saga eksplisit — tidak didesain di sini). Finance tidak menulis `withdrawals`; Withdrawal tidak menulis ledger langsung.
4. **Worker/webhook/reconciliation** adalah delivery mechanism (AP-07): worker memanggil application service owning domain (Withdrawal untuk perubahan status; Finance untuk posting ledger) dengan idempotency; webhook payout diverifikasi di Integration/Payment ACL lalu memanggil command Withdrawal (DC-38), bukan repository/ledger langsung.
5. **Admin** adalah delivery/query/command composition (AP-09/`B-07`); admin action memanggil command domain owning, capability-gated, audit via P0-A AuditPort; admin tidak melakukan repair SQL langsung.
6. **Penegakan:** architecture/import test (delivery→application; application→domain/port; domain lain hanya ke contract publik; larangan import `repository`/`infrastructure` modul lain), ownership registry tabel, code review checklist, dan (opsional target) database role yang tidak memberi DML ledger ke service non-Finance — detail implementasi di luar dokumen ini.

### 4.3 Authority keputusan dan kepemilikan idempotency

**REKOMENDASI:**

- **Finance/Ledger** memiliki validitas idempotency ledger (key unik, payload canonical, replay/conflict) dan atomisitas double-entry/balance (ledger transaction + entries + balance update dalam satu tx).
- **Withdrawal** memiliki identitas withdrawal, otorisasi transisi status, snapshot fee/rekening, dan keputusan kapan movement (reserve/commit/restore/settle) dipicu. Withdrawal memanggil command Finance/Ledger dengan `withdrawal_id`, gross, fee snapshot, net, movement type, dan idempotency identity per movement.
- **Platform (DC-16)** menyediakan mekanisme idempotency teknis umum untuk command/HTTP (check/reserve/commit) bila disetujui; tidak menetapkan aturan bisnis baru dan tidak menggantikan idempotency ledger/withdrawal.
- **Outbox (P0-A DC-12)** menyimpan event penting dalam transaksi yang sama; error insert tidak boleh diabaikan untuk transisi penting (`B-19`).
- **AuditPort (P0-A DC-11)** mencatat aksi admin penting secara transaksional (`B-13`), tanpa secret/PII/nomor rekening lengkap.

---

## 5. Target Ledger Model dan Invariants

### 5.1 Model akun dan konvensi tanda

**REKOMENDASI —** Pertahankan model dan konvensi kanonik yang sudah ada (`account_types.go`; `ledger_repository.go`):

- Setiap akun memiliki `account_type`, class ekonomi (`Asset`/`Liability`/`Revenue`/`Equity`/`Expense`), saldo Rupiah integer (IDR), dan pemilik scope (`system` dengan `user_id NULL`, `user` dengan `user_id`, atau `holder` untuk `PROMOTION_ALLOCATION`).
- Entry memiliki `debit` (positif) atau `credit` (negatif) dengan `amount > 0` tersimpan; saldo baru dihitung class-aware: Asset/Expense `old + signedAmount`; Liability/Revenue/Equity `old - signedAmount`.
- Semua saldo tersimpan non-negatif (CHECK `balance >= 0`); tidak ada saldo negatif yang sah.
- Saldo awal seed `PLATFORM_BANK` dan `BANK_SETTLEMENT` (Rp9e15) adalah fakta bootstrap saat ini; target harus memperlakukannya sebagai **opening balance terdokumentasi** yang konsisten di ledger/verifier/reconciliation (lihat OPEN QUESTION accounting).
- Chart of accounts tetap sesuai konstanta source; **tidak menambah akun/aturan bisnis baru** untuk order/escrow/refund/billing/promotion di dokumen ini. Pemetaan akun per use case bisnis yang belum diputuskan Owner tetap OPEN (`OWNER_DECISIONS.md` tidak memuat aturan tersebut).

### 5.2 Katalog invariant (target)

**REKOMENDASI** — Invariant yang berlaku untuk seluruh transaksi ledger (mengikat untuk withdrawal sesuai `B-09`/`B-10`):

| ID | Invariant | Fakta source pendukung | Penegakan target |
|---|---|---|---|
| **INV-L01** | Setiap transaksi ledger balanced: Σ debit = Σ credit (Σ signed entry = 0). | Validasi + panic `ledger_repository.go:70-82`; CHECK `total_debit = total_credit` (`000001:1205`); verifier/recon check. | Tolak command dengan error domain (bukan panic) sebelum menulis; CHECK DB sebagai backstop. |
| **INV-L02** | Setiap entry memiliki amount > 0 dan entry_type debit/credit; FK account/transaction RESTRICT. | DDL `:1183-1194,3235-3238`. | Pertahankan constraint; tidak ada orphan entry/transaksi. |
| **INV-L03** | `idempotency_key` transaksi unik; key sama + payload sama = replay tanpa perubahan; key sama + payload beda = conflict error tanpa perubahan. | `ledger_repository.go:52-143,279-382`; UNIQUE `:2523-2526`. | Publish semantik replay/conflict pada DC-27/DC-29; jangan menelan conflict. |
| **INV-L04** | Saldo tersimpan setiap akun = saldo hasil rekonstruksi ledger class-aware (+ opening seed terdokumentasi untuk akun ber-seed); CHECK `balance >= 0`. | `ledger_repository.go:179-238`; `total_money_invariant_checker.go:127-186`; `reconciliation_worker_v2.go:596-716`. | Verifikasi/reconciliation read-only; tidak ada mutasi saldo langsung; repair melalui command teraudit. |
| **INV-L05** | Tidak ada update/delete pada `ledger_transactions`/`ledger_entries`; koreksi hanya melalui transaksi baru (compensating). | Tidak ada method update/delete; FK RESTRICT. | Append-only secara kontrak; pertimbangkan pengawasan/role DB; kebijakan reversal pasca-settlement tetap OPEN. |
| **INV-L06** | Withdrawal: reserve satu kali sebesar gross penuh; commit satu kali memindahkan reserve; restore satu kali mengembalikan gross penuh; settlement satu kali dengan `gross = net + fee`. | `finance_service.go:1177-1517`; `withdrawal_fee.go:95-137`; `withdraw_service.go:305-479,501-653,796-895`; worker/webhook. | Satu identitas gerakan/idempotency kanonik per withdrawal; state guard + ledger key; invariant test/verifier. |
| **INV-L07** | Failure withdrawal mengembalikan seluruh gross ke available balance; retry tidak boleh duplicate debit/refund. | `B-09`/`B-10`; `webhook_handler.go:512-554`; `payout_worker.go:816-851`; `withdraw_recovery.go:158-189`. | Restore gross penuh tepat satu kali; retry/duplicate no-op idempoten; tidak ada fee revenue pada failed. |
| **INV-L08** | Settlement sukses: `DR WITHDRAWAL_COMMITTED gross`, `CR PLATFORM_BANK net`, `CR PLATFORM_REVENUE fee`; fee adalah revenue platform; net ≥ Rp10.000. | `withdrawal_fee.go:16,62-137`; `finance_service.go:1451-1517`; `webhook_handler.go:299-373`. | Satu builder leg kanonik dipakai semua settlement writer; validasi snapshot fee fail-closed; fee invalid = block, bukan settlement parsial. |
| **INV-L09** | Transaksi domain + ledger + audit/outbox wajib berjalan atomik dalam satu tx lokal; error audit/outbox wajib tidak boleh diabaikan; external provider call di luar tx DB setelah intent/claim tersimpan. | `B-19`; P0-A AP-04; source memakai `WithTx` tetapi outbox request/approve/reject diabaikan. | Fail-closed untuk event/audit wajib; perbaiki `_ =`; outbox/audit lewat P0-A. |
| **INV-L10** | Ledger/event/audit tidak memuat nomor rekening penuh, NIK, token, atau secret; data rekening tetap di domain Bank/Withdrawal dengan enkripsi/masking sesuai `B-13`/`B-14`. | `B-13`/`B-14`; ledger hanya account ID/reference ID. | Record data minimum; validasi redaksi; akses terbatas/teraudit; retensi numerik OPEN. |
| **INV-L11** | Tidak ada domain/worker/webhook/admin yang menulis ledger/financial_accounts di luar command Finance/Ledger; tidak ada SQL lintas domain. | Target AP-01/AP-02/AP-07; fakta pelanggaran §3.4. | Enforced modular monolith/architecture tests; migrasi jalur worker/webhook. |
| **INV-L12** | Saldo/available/payable/withdrawable berasal dari authority Finance; UI bukan authority; gate withdrawal fail-closed bila authority tidak tersedia. | `B-09`/`B-10`; DC-28. | Query contract DC-28 transaksional/as-of; error fail-closed; tidak ada fallback saldo UI. |

### 5.3 Retensi dan imutabilitas

**KEPUTUSAN OWNER `B-14` —** historical snapshots dan financial records dipertahankan untuk audit dan kebutuhan financial record; original bank number harus dihapus/dianonimkan setelah periode retensi; **periode retensi numerik bank data/snapshot belum diputuskan Owner**. **REKOMENDASI —** ledger transactions/entries diperlakukan sebagai catatan finansial append-only; jangan menghapus/mengubahnya tanpa kebijakan retensi/legal yang disetujui; jangan mengarang angka retensi.

---

## 6. Spesifikasi Kontrak DC-27, DC-28, DC-29, dan DC-31

> Kontrak berikut adalah kontrak **semantik/teknis target** (command/query, invariant, data minimum, error), bukan endpoint/DTO/DDL final.

### 6.1 DC-27 — Ledger Posting Authority dan Single-Writer Contract

**Tujuan:** satu jalur aplikasi authority untuk seluruh posting pergerakan keuangan/ledger; mencegah worker/webhook/reconciliation/admin/domain lain menulis ledger langsung.

**Provider → Consumer:** Finance/Ledger → Withdrawal, Commerce/Seller, Pricing/Promotion, Billing/Refund, Integration/Payment, Subscription, Admin (read/repair command), Background Processing (reconciliation read/repair terotorisasi).

**Operasi semantik minimum (command):**
- post movement untuk use case domain (release, settlement, fee revenue, refund/reversal, partial release, subscription/billing revenue, promotion funding/allocation/charge/refund, withdrawal reserve/commit/reject/restore/settle) dengan `reference_type`, `reference_id` (order/payment/refund/subscription/billing/promotion/withdrawal ID), opsional `order_id`/`payment_id`, daftar entry/leg dan nominal Rupiah;
- replay idempotent berdasarkan `idempotency_key` + payload canonical;
- query hasil transaksi ledger (status/idempotency/replay reference/error) untuk caller.

**Input kontrak minimum:** tipe command/use case, `reference_type`, `reference_id`, nominal gross/kredit/debit/leg dalam integer Rupiah, `idempotency_key`, caller/actor internal, correlation/causation ID (P0-A), metadata aman non-PII. **Tanpa** nomor rekening, nama rekening, NIK, token, atau payload provider mentah.

**Output kontrak minimum:** transaction ID, status created/replayed, reference transaksi, error terstruktur (`invalid`, `conflict`, `idempotency_conflict`, `insufficient`, `not_found`, `invalid_state`), tanpa data sensitif.

**Aturan target:**
1. Semua command dieksekusi dalam transaksi lokal PG yang sama dengan perubahan state domain owning bila command merupakan bagian use case tersebut; tidak ada partial write (ledger tanpa state domain atau sebaliknya).
2. Idempotency key unik dan payload canonical; key sama + payload beda wajib conflict tanpa perubahan.
3. Lock account ID terurut sebelum update saldo untuk mencegah deadlock; lock order end-to-end didokumentasikan per use case.
4. Tidak ada domain/worker/webhook/admin yang memanggil repository ledger langsung (termasuk `PayoutWorker`/`WebhookHandler` saat ini).
5. Validasi fee/settlement withdrawal memakai aturan kanonik `B-10` (lihat DC-29).
6. Event hasil/penting dan audit admin memakai P0-A DC-12/DC-11; transisi penting fail-closed untuk outbox/audit wajib.
7. Kontrak bisnis untuk order/escrow/refund/billing/promotion (siapa memicu, akun mana, reversal) **tidak ditetapkan di sini** dan tetap mengikuti keputusan domain/Owner masing-masing; source hanya bukti mekanik yang ada.

**Forbidden:** SQL tulis tabel ledger/financial_accounts dari luar Finance/Ledger; direct writer repository dari worker/webhook; mengabaikan error outbox/audit pada transisi penting; menyimpan data rekening/NIK di ledger/event/audit; menjadikan proof provider sebagai sumber state tanpa verifikasi/signature ACL.

**Acceptance kontrak:** seluruh command tercatat idempoten; replay/conflict teruji; tidak ada writer non-Finance di audit statis/architecture test; semua invariant DC-27 terverifikasi lewat test/evidence runtime (test tidak dijalankan sekarang).

### 6.2 DC-28 — Authoritative Balance, Available Balance, Payable, Withdrawable

**Tujuan:** query saldo authoritative untuk gate withdrawal, admin/Finance BFF, dan tampilan earnings Commerce/Seller; bukan saldo turunan UI.

**Provider → Consumer:** Finance/Ledger → Withdrawal, Admin/Finance BFF, Commerce/Seller (earnings display), Pricing/Promotion bila membutuhkan saldo yang relevan.

**Data minimum:** `seller_id`/`user_id`, jenis saldo (available/payable/withdrawable/lifetime earnings/total withdrawn/reserved/in-flight), nilai integer Rupiah, currency IDR, as-of/versi/transaksi snapshot, status cukup/tidak cukup, alasan bila gagal; **tanpa** data rekening, NIK, atau data sensitif.

**Definisi target (usulan yang konsisten dengan fakta source dan Owner `B-09`/`B-10`; detail terbuka di §7):**

- **Payable** — kewajiban ledger platform kepada seller dari earnings yang sudah dirilis; sumber fakta adalah saldo akun ledger `SELLER_PAYABLE` (source memakai `SELLER_PAYABLE.balance` untuk available/payable/withdrawable).
- **Available balance** — dana seller yang belum direservasi; pada source, reservasi request langsung mengurangi `SELLER_PAYABLE.balance` dan memindahkannya ke `WITHDRAWAL_PENDING`, sehingga `SELLER_PAYABLE.balance` yang tersisa adalah dana yang tersedia untuk withdrawal baru.
- **Withdrawable** — batas nominal yang boleh diminta seller untuk withdrawal baru berdasarkan authority ledger (`SELLER_PAYABLE` balance) dan tetap tunduk pada gate non-saldo (KYC approved untuk request baru, seller identity, bank approved, tidak ada in-flight lain, status akun, provider readiness/pilot) sesuai keputusan Owner. Query saldo tidak boleh mengarang gate bisnis; consumer/orchestrator Withdrawal menegakkan gate-nya.
- **Reserved / in-flight** — dana yang sudah direservasi tetapi belum selesai; di source dana berada di system account global `WITHDRAWAL_PENDING` (setelah request) dan `WITHDRAWAL_COMMITTED` (setelah approval) tanpa `user_id`; atribusi per seller hanya dari row `withdrawals` berstatus non-terminal. Target query per-seller reserved/in-flight memerlukan kontrak Withdrawal/ledger (OPEN QUESTION).
- **Lifetime earnings** — metrik ledger dari credit release dikurangi debit refund reversal pada `SELLER_PAYABLE` (source `GetSellerEarningsLedger`; catatan source menyebut earnings finality, tetapi status keputusan Owner atas aturan itu tidak tercatat di `OWNER_DECISIONS.md` — OPEN QUESTION).
- **Total withdrawn** — gross withdrawal selesai/settled dari `withdrawals` (source `GetWithdrawnTotal`; bukan earnings).
- **Platform revenue / fee** — saldo akun system `PLATFORM_REVENUE`; fee withdrawal masuk saat settlement sukses.

**Aturan target:**
1. Gate saldo withdrawal wajib memanggil Finance/Ledger dalam transaksi/lock yang sama dengan reserve (saat ini `AssertSellerWithdrawalAllowed` mengunci `SELLER_PAYABLE` FOR UPDATE; `GetSellerWithdrawable` read-only tanpa lock untuk tampilan/admin). Read-only non-gate tidak boleh dipakai untuk mengizinkan withdrawal.
2. Gagal membaca authority (DB/ledger tidak tersedia) → fail-closed untuk gate; error terstruktur.
3. Query tidak boleh memakai saldo proyeksi UI/read model basi sebagai authority gate; proyeksi harus menyertakan as-of/version dan dapat direkonsiliasi.
4. Consumer tidak boleh query tabel `financial_accounts` langsung; memakai DC-28 contract.
5. Tidak membocorkan data rekening/NIK; masking tetap B-14.

**Acceptance:** definisi setiap metrik saldo eksplisit; query gate memakai lock/konsistensi transaksi; tidak ada consumer UI menjadi authority; test/evidence saldo vs ledger; open question atribusi in-flight tercatat.

### 6.3 DC-29 — Withdrawal Ledger Lifecycle Contract

**Tujuan:** kontrak pergerakan dana withdrawal yang idempoten dan konsisten dengan status withdrawal; tidak ada debit/restore/refund/settle ganda.

**Provider → Consumer:** Finance/Ledger → Withdrawal (orchestrator status/command).

**Petakan gerakan kanonik (target; berdasarkan fakta source dan `B-09`/`B-10`):**

| Movement | Trigger semantik | Leg ledger (class-aware) | Nilai | Fakta source |
|---|---|---|---|---|
| **Reserve** | request withdrawal baru setelah seluruh guard lolos | `DR SELLER_PAYABLE[seller]` / `CR WITHDRAWAL_PENDING` | gross penuh | `RecordWithdrawalRequest` (`finance_service.go:1177-1229`; key `withdrawal_request_<id>`); request memanggil setelah insert row + snapshot (`withdraw_service.go:420-445`). |
| **Commit** | approval admin (atau mekanisme approval kanonik lain yang diputuskan) | `DR WITHDRAWAL_PENDING` / `CR WITHDRAWAL_COMMITTED` | gross penuh | `RecordWithdrawalCommit` (`finance_service.go:1251-1303`; key `withdrawal_commit_<id>`); approval `withdraw_service.go:601-620`. |
| **Reject/Restore (dari pending)** | reject sebelum commit | `DR WITHDRAWAL_PENDING` / `CR SELLER_PAYABLE[seller]` | gross penuh | `RecordWithdrawalReject` (`finance_service.go:1323-1375`; key `withdrawal_reject_<id>`); `withdraw_service.go:708-715`. |
| **Restore (dari committed)** | reject/cancel setelah commit, failure permanen, recovery refund | `DR WITHDRAWAL_COMMITTED` / `CR SELLER_PAYABLE[seller]` | gross penuh | `RecordWithdrawalRestore` (`finance_service.go:1386-1438`; key `withdrawal_restore_<id>`) atau direct `WebhookHandler`/`PayoutWorker` (key `withdrawal_gateway_restore_<id>`; ref `WITHDRAWAL_FAIL_RETURN`). Target wajib satu identitas gerakan restore. |
| **Settlement / Complete** | sukses final gateway atau manual completion setelah payout sukses | `DR WITHDRAWAL_COMMITTED` / `CR PLATFORM_BANK` / `CR PLATFORM_REVENUE` | gross / net / fee | `RecordWithdrawalComplete` (`finance_service.go:1451-1517`; key `withdrawal_complete_<id>`) atau direct `WebhookHandler` (key `withdraw_settle_<id>`; ref `WITHDRAWAL_SETTLE`); leg builder `withdrawal_fee.go:95-137`. |
| **Retryable failure** | kegagalan sementara gateway | **tidak ada movement ledger**; dana tetap di `WITHDRAWAL_COMMITTED` | — | `payout_worker.go:782-866` hanya restore untuk `ErrorTypePermanent`; Phase 0.2 Bank §7.2. |
| **Uncertain / Awaiting / Pilot blocked** | submission unknown/AWAITING_APPROVAL/pilot block | **tidak ada movement ledger**; dana tetap di `WITHDRAWAL_COMMITTED` | — | Phase 0.2 Bank §7.2; `withdraw_recovery.go`; walkthrough source. |
| **Invalid fee settlement** | success callback dengan snapshot fee invalid | **tidak ada movement ledger**; status tidak berubah; marker `SETTLEMENT_BLOCKED_INVALID_FEE` | — | `withdrawal_fee.go:105-110`; Phase 0.2 Bank §6.6; `webhook_handler.go:299-333`. |

**Aturan kontrak DC-29:**
1. `reserve` wajib terjadi tepat satu kali per withdrawal dan hanya setelah seluruh guard request lolos (termasuk fee snapshot valid, KYC approved untuk request baru, saldo cukup, bank approved, tidak ada in-flight lain—ketentuan owner/guard mengikuti `B-08`/`B-10`/`B-11` dan domain Withdrawal).
2. `commit` hanya dari reserved/pending dan tepat satu kali; `restore` mengembalikan **gross penuh** ke `SELLER_PAYABLE` (available balance) dan hanya berlaku untuk dana yang memang masih reserved/committed; `settle` hanya dari committed dan tepat satu kali, dengan `gross = net + fee`, net ≥ Rp10.000, fee ≥ 0 dan fee < gross, fee revenue ke `PLATFORM_REVENUE`.
3. Tidak ada movement untuk retryable failure, uncertain, awaiting approval, atau pilot blocked; dana tetap committed sampai ada resolusi kanonik (callback/recovery teraudit).
4. Replay/retry dengan identitas gerakan sama dan payload sama → no-op idempoten mengembalikan hasil sebelumnya; payload berbeda → conflict tanpa perubahan. Status guard di Withdrawal + idempotency key ledger keduanya wajib; salah satu tidak cukup untuk mencegah double movement.
5. Setiap movement berjalan dalam transaksi lokal yang sama dengan transisi status withdrawal terkait, audit/outbox yang diwajibkan, dan validasi state; provider HTTP dilakukan di luar tx setelah claim/intent tersimpan.
6. Tidak ada reversal pasca-settlement yang dikarang di kontrak ini; source tidak menemukan jalur reversal setelah `SETTLED`/`COMPLETED` (Phase 0.2 Bank §13(15–16)); bila dibutuhkan, itu OPEN QUESTION Owner.
7. Recovery operator (`refund`/`retry`/`attach_reference`) hanya menerima status yang didefinisikan source (`FAILED_RETRYABLE`/`SUBMISSION_UNCERTAIN`) sampai aturan lain diputuskan; aksi recovery wajib alasan, capability, audit; tidak membuat notifikasi user internal (`B-19`).
8. Data minimum kontrak: `withdrawal_id`, `seller_id`, gross, fee snapshot, net, movement type, idempotency identity, reference ledger transaction; **tanpa** nomor rekening/nama pemilik rekening/snapshot mentah.
9. Error mapping: `invalid_state`, `invalid_amount/fee`, `insufficient`, `idempotency_conflict`, `not_found`, `blocked` (mis. settlement fee block); error tidak membawa PII.

**Acceptance:** matriks status→movement eksplisit (lihat §8); seluruh jalur (service, worker, webhook, reconciliation, recovery) memanggil authority yang sama; test/evidence untuk retry, duplicate callback, race, partial failure, fee boundary, full-gross restore, dan fee revenue.

### 6.4 DC-31 — Reconciliation & Integrity Monitoring Contract

**Tujuan:** menyediakan laporan/reconciliation discrepancy read-only dan command repair idempoten/teraudit; memisahkan deteksi dari perbaikan; menjaga invariant uang tanpa worker menulis langsung.

**Provider → Consumer:** Finance/Ledger → Background Processing (monitoring/reconciliation), Admin/Governance (query & repair command).

**Klasifikasi kontrak:**

1. **Detection / read-only report** (tidak pernah mengubah state):
   - double-entry integrity: transaksi tidak balanced, entry invalid;
   - account balance drift: stored vs computed class-aware + documented opening seed;
   - withdrawal consistency: jumlah withdrawal per status vs saldo system account yang sesuai (`REQUESTED` → `WITHDRAWAL_PENDING`; `PROCESSING` dan status setelah commit yang belum final → `WITHDRAWAL_COMMITTED`; status terminal/failed sesuai pola verifier) dan pola movement per withdrawal;
   - transaksi/saldo kritikal negatif;
   - outbox/event correlation untuk event keuangan yang diwajibkan (P0-A);
   - fee/settlement invariant (`gross = net + fee`, fee revenue).
2. **Repair command** (terpisah, idempoten, teraudit, capability-gated, dengan actor + reason):
   - hanya melalui command domain owning (Finance/Ledger untuk koreksi ledger; Withdrawal untuk koreksi state) dengan idempotency;
   - tidak boleh auto-fix oleh worker/monitoring; tidak boleh SQL langsung;
   - approval/dual-control/kewenangan repair belum diputuskan Owner (OPEN QUESTION); P0-D.1 tidak mengarang aturan otorisasi baru.
3. **Alerting/observability:** severity, metrics, last checked, hasil persisten; alert internal tidak membuat notifikasi user (`B-19`); data laporan tanpa PII/nomor rekening lengkap (`B-13`/`B-14`).
4. **Konsistensi model expected:** perbaiki definisi `ReconciliationWorkerV2` yang saat ini membandingkan `REQUESTED`+`PROCESSING` terhadap `WITHDRAWAL_PENDING` (`reconciliation_worker_v2.go:768-819`); selaraskan dengan class-aware formula, seed `BANK_SETTLEMENT`/`PLATFORM_BANK`, dan verifier (`verifier.go:550-765`).
5. **Runtime:** worker aktif/tidak, konfigurasi, dan data hasil live **UNVERIFIED**; kontrak ini tidak mengklaim sudah berjalan.

**Data minimum laporan:** reference type/ID, account ID/tipe (tanpa data rekening), expected vs actual/difference, status mismatch, severity, timestamp, versi/rentang data, rekomendasi/aksi yang dilakukan (hanya untuk command repair), actor/reason/audit ref untuk repair. **Tanpa** nomor rekening, NIK, token, atau payload provider mentah.

**Acceptance:** deteksi dan repair terpisah; verifier/reconciliation tidak menulis ledger; expected model benar dan teruji; laporan dapat ditelusuri ke evidence; repair idempoten/audited; tidak ada notifikasi user dari internal retry/reconciliation.

---

## 7. Balance Authority dan Definisi Saldo

### 7.1 Pemetaan source aktual

| Metrik source | Implementasi | Fakta |
|---|---|---|
| `SellerWithdrawableSummary.PayableBalance` / `Withdrawable` | `FinanceService.GetSellerWithdrawable` (`finance_service.go:1077-1101`) | Keduanya diisi dari saldo akun `SELLER_PAYABLE`; tanpa lock; tanpa akun → 0. |
| `SellerEarningsSnapshot.AvailableBalance` | `GetSellerEarningsSnapshot` (`:131-158`) | Diisi dari `GetSellerEarningsLedger` → `SELLER_PAYABLE.balance` (`ledger_repository.go:625-678`). |
| `LifetimeEarnings` | `GetSellerEarningsLedger` | Jumlah credit release (`order_release`, `partial_refund_release`) minus debit `refund_reversal` pada `SELLER_PAYABLE`; withdrawal request/restore tidak dihitung earnings. |
| `TotalWithdrawn` | `withdrawRepo.GetWithdrawnTotal` (`finance_service.go:148-151`) | Metrik gross withdrawal selesai/settled (bukan earnings) — komentar source `:108-117`. |
| Gate saldo withdrawal | `AssertSellerWithdrawalAllowed` (`:1115-1156`) | Lock `SELLER_PAYABLE FOR UPDATE`, withdrawable = saldo payable; tolak `amount > withdrawable` dengan `ErrWithdrawalBlockedByWithdrawableBalance`. |
| Saldo system withdrawal | `WITHDRAWAL_PENDING`, `WITHDRAWAL_COMMITTED` | Akun system global (`user_id NULL`), tidak per seller; saldo dihitung dari semua seller. Atribusi per seller hanya lewat `withdrawals`. |
| Saldo platform | `PLATFORM_REVENUE`, `PLATFORM_BANK`, `BANK_SETTLEMENT` | Akun system; `PLATFORM_BANK`/`BANK_SETTLEMENT` memiliki seed Rp9e15; fee withdrawal masuk `PLATFORM_REVENUE` saat settlement. |

### 7.2 Definisi target yang direkomendasikan

| Istilah target | Definisi | Basis | Batas/OPEN |
|---|---|---|---|
| **Payable balance** | Kewajiban ledger platform kepada seller atas earnings yang telah dirilis (saldo `SELLER_PAYABLE`). | `GetSellerEarningsLedger`; `B-09`/`B-10` menyebut available balance. | Apakah payable dan available identik secara bisnis harus dikonfirmasi (`OQ-P0D1-04`). |
| **Available balance** | Dana seller yang tersedia untuk withdrawal baru; pada model source sama dengan saldo `SELLER_PAYABLE` setelah reservasi in-flight dikeluarkan. | Request reserve mengurangi `SELLER_PAYABLE` → `WITHDRAWAL_PENDING`. | Definisi formal available vs payable, dan apakah in-flight perlu ditampilkan terpisah: OPEN. |
| **Withdrawable** | Batas nominal withdrawal baru dari authority ledger, tetap tunduk pada gate KYC/bank/identity/account/provider. | `AssertSellerWithdrawalAllowed`; `B-08`/`B-10`/`B-11`/`B-12`. | Apakah withdrawable = available atau dapat lebih kecil karena kebijakan lain: tidak dikarang; hanya gate yang ditetapkan Owner. |
| **Reserved / in-flight** | Dana yang sudah direservasi dan berada di `WITHDRAWAL_PENDING`/`WITHDRAWAL_COMMITTED`; belum menjadi payout. | Fakta saldo global + row withdrawals. | Atribusi per seller dan apakah ledger perlu sub-account per seller: OPEN (`OQ-P0D1-04`). |
| **Lifetime earnings** | Metrik historis earnings (release minus refund reversal sesuai source). | `ledger_repository.go:625-678`. | Lihat `OQ-P0D1-03` tentang aturan finality yang tidak tercatat di `OWNER_DECISIONS.md`. |
| **Total withdrawn** | Gross withdrawal yang selesai (SETTLED/COMPLETED) — metrik payout, bukan earnings. | `finance_service.go:108-117,148-151`. | Definisi status selesai mengikuti `OQ-P0D1-05`/`OQ-P0D1-14`. |
| **Platform revenue** | Saldo akun revenue platform, termasuk fee withdrawal saat settlement. | `BuildWithdrawalSettlementLegs`; `B-10`. | — |
| **Reserved fee** | Fee yang di-snapshot saat request dan belum direalisasi sebagai revenue sampai settlement sukses. | `withdrawals.fee_amount`; `B-10`. | — |

### 7.3 Kontrak query dan consumer

**REKOMENDASI:**

- DC-28 query mengembalikan nilai authoritative untuk seller/user dengan mode: read-only (tampilan) dan transactional gate (dengan lock/consistency transaksi).
- Gate withdrawal wajib memakai mode transactional gate dan fail-closed; tampilan UI/read model tidak boleh menjadi authority.
- Consumer: Withdrawal (gate & riwayat), Admin/Finance BFF (detail saldo seller, ringkasan ledger), Commerce/Seller (earnings display/history), bukan Website (tidak ada endpoint finance).
- Query tidak mengembalikan data rekening/NIK; hanya nilai saldo/metrik dan referensi ledger yang aman.
- Jika query memakai read model/proyeksi, sertakan as-of/version dan jalur rebuild/rekonsiliasi; target bukan mengganti ledger authority dengan proyeksi.

---

## 8. Withdrawal Ledger Lifecycle

### 8.1 Status internal vs status seller

**KEPUTUSAN OWNER `B-09` —** Seller-facing status: Menunggu diproses, Sedang diproses, Berhasil, Gagal; admin/system boleh status operasional lebih rinci. **FAKTA —** source memiliki 12 status internal (`withdrawal_status_enum`) dan dua status final sukses (`SETTLED` gateway dan `COMPLETED` manual), serta `PILOT_BLOCKED`, `AWAITING_APPROVAL`, `SUBMISSION_UNCERTAIN`. **OPEN QUESTION** — pemetaan 12 status internal → 4 status seller dan ke status operasional admin belum ditetapkan Owner; jangan mengarang mapping final di P0-D.1. **REKOMENDASI —** implementasi berikutnya mempublikasikan projection seller 4-status dan projection admin detail terpisah dari state machine internal, dengan kontrak/test lintas client.

### 8.2 Matriks transisi → ledger movement

| Transisi/status (fakta source) | Ledger movement target | Fee/revenue | Status akhir source | Catatan |
|---|---|---|---|---|
| Request valid (baru) | Reserve gross penuh: `DR SELLER_PAYABLE / CR WITHDRAWAL_PENDING` | Fee di-snapshot; belum revenue | `REQUESTED` | Wajib semua guard request lolos; fee snapshot divalidasi `B-10`. |
| Admin approve (`REQUESTED→PROCESSING`) | Commit gross: `DR WITHDRAWAL_PENDING / CR WITHDRAWAL_COMMITTED` | Belum revenue | `PROCESSING` | Re-check KYC source vs `B-08` (open/konflik P0-C). |
| Reject dari `REQUESTED` | Restore gross: `DR WITHDRAWAL_PENDING / CR SELLER_PAYABLE` | Tidak ada revenue | `FAILED` | Gross penuh kembali ke available. |
| Reject/cancel dari `PROCESSING` | Restore gross dari committed: `DR WITHDRAWAL_COMMITTED / CR SELLER_PAYABLE` | Tidak ada revenue | `FAILED` | Gross penuh kembali. |
| Payout submission mulai | Tidak ada movement (claim/status intent; dana tetap committed) | — | `SUBMISSION_UNCERTAIN`/`AWAITING_APPROVAL`/`SUBMITTED` | Provider HTTP di luar tx. |
| Payout retryable failure | Tidak ada movement; dana tetap committed | — | `FAILED_RETRYABLE` | Retry tidak boleh duplicate debit/refund. |
| Payout permanent failure / callback failed | Restore gross dari committed ke seller | Tidak ada revenue | `FAILED_FINAL` | Source `PayoutWorker`/`WebhookHandler`; target via authority. |
| Gateway success callback | Settlement: `DR COMMITTED gross / CR PLATFORM_BANK net / CR PLATFORM_REVENUE fee` | Fee revenue | `SETTLED` | Fee snapshot divalidasi; invalid → block tanpa movement. |
| Manual completion | Settlement yang sama (builder kanonik) | Fee revenue | `COMPLETED` | Hanya `PROCESSING` tanpa external ref (source). |
| Operator recovery `refund` | Restore gross dari committed | Tidak ada revenue | `FAILED` | Hanya `FAILED_RETRYABLE` (source); audited. |
| Operator recovery `retry` | Tidak ada movement; reset retry + `PROCESSING` | — | `PROCESSING` | Hanya `FAILED_RETRYABLE`; audited. |
| Operator recovery `attach_reference` | Tidak ada movement | — | tetap `SUBMISSION_UNCERTAIN` | Hanya `SUBMISSION_UNCERTAIN`; audited. |
| Pilot blocked | Tidak ada movement; dana tetap committed | — | `PILOT_BLOCKED` | Gate provider/pilot `B-05`/`B-12`; bukan final backend (source). |
| Reconciliation/webhook duplicate final | No-op idempoten | — | tetap | Duplicate callback ignored (source). |

**Catatan:** tabel ini merefleksikan perilaku/aturan yang ada di source dan keputusan Owner; tidak menambah aturan bisnis baru untuk status yang belum diputuskan. Pemetaan seller/admin tetap OPEN.

### 8.3 Fee, batas, dan settlement

**KEPUTUSAN OWNER `B-10` —** gross min Rp10.000, max Rp50.000.000; net min Rp10.000; fee default Rp5.000 configurable; zero fee allowed; fee ≥ gross ditolak; seller menanggung fee; fee dipotong dari gross; fee di-snapshot dan dikunci saat request; reserve gross penuh; settlement `gross = net + fee`; fee adalah platform revenue; failure restore gross penuh; retry tidak duplicate debit/refund.

**FAKTA —** source memvalidasi melalui `ValidateWithdrawalFee` (`withdrawal_fee.go:78-93`), menyimpan `fee_amount` di `withdrawals`, membuat CHECK `(amount - fee_amount) >= 10000`, dan memakai `BuildWithdrawalSettlementLegs` (`:95-137`) pada settlement manual/webhook; worker memvalidasi fee snapshot (Phase 0.2 Bank §6.5–§6.6). Fee tidak dibukukan saat request/approve; baru menjadi revenue saat settlement sukses, sehingga failure yang mengembalikan gross penuh tidak meninggalkan fee revenue.

**REKOMENDASI —** jadikan validasi/snapshot fee dan builder leg sebagai satu-satunya authority di semua jalur termasuk setelah direct writer dikonsolidasikan; tolak command settlement jika snapshot fee invalid (fail-closed, status/jurnal tidak berubah, dicatat untuk operator review); jangan menghitung ulang fee saat settlement (snapshot dikunci).

### 8.4 Retry, duplikasi, dan idempotency

**REKOMENDASI teknis (B-10 §21.2 — bukan aturan bisnis baru):**

- Gunakan satu identitas gerakan kanonik per withdrawal, misalnya key per tipe gerakan (`withdrawal_request_<id>`, `withdrawal_commit_<id>`, `withdrawal_reject_<id>` atau `withdrawal_restore_<id>`, `withdrawal_settle_<id>`), bersama hasil replay/conflict standar DC-27. Source saat ini memiliki dua key restore (`withdrawal_restore_` vs `withdrawal_gateway_restore_`) dan dua key settle (`withdrawal_complete_` vs `withdraw_settle_`) — target wajib menghilangkan duplikasi identitas gerakan; migrasi kompatibilitas key lama dibahas sebagai OPEN QUESTION teknis (`OQ-P0D1-09`).
- State guard + compare-and-set status withdrawal dan UNIQUE idempotency ledger keduanya dipertahankan; key ledger tidak boleh menjadi satu-satunya pelindung bila status/race salah, dan status guard tidak boleh menjadi satu-satunya pelindung bila replay lintas jalur bisa menulis key berbeda.
- Replay payload sama → hasil sebelumnya/no-op; payload berbeda → `idempotency_conflict` tanpa mutasi.
- Retry provider eksternal: klaim intent persisten sebelum HTTP; response ambigu tidak memposting ledger; retryable failure tidak memposting ledger; restore/settle hanya pada keputusan final kanonik.
- HTTP withdrawal tidak menerima client idempotency key pada source (single in-flight guard); apakah API target menerima client key adalah OPEN QUESTION teknis (`OQ-P0D1-09`), bukan aturan bisnis Owner.

### 8.5 Kegagalan, recovery, dan otorisasi

- Recovery operator tersedia untuk status yang didefinisikan source (`FAILED_RETRYABLE`, `SUBMISSION_UNCERTAIN`); refund hanya untuk `FAILED_RETRYABLE` karena `SUBMISSION_UNCERTAIN` tidak boleh di-refund tanpa verifikasi provider (source `withdraw_recovery.go:158-230`).
- Semua recovery wajib alasan dan audit (`B-13`), capability review; `SystemCallerID` harus dibatasi/diaudit sesuai `B-20`.
- Self-review withdrawal tidak dicegah pada source (Phase 0.2 Bank §13(10,14)); `OWNER_DECISIONS.md` belum memuat larangan self-review — OPEN QUESTION (`OQ-P0D1-07`).
- Tidak ada reversal setelah `SETTLED`/`COMPLETED` di source; kebijakan koreksi pasca-settlement OPEN (`OQ-P0D1-02`).

---

## 9. Idempotency, Transaksi, Retry, dan Reconciliation

### 9.1 Lapisan idempotency

| Lapisan | Fakta source | Target/rekomendasi |
|---|---|---|
| HTTP/client | Tidak ada client idempotency key untuk `POST /withdraw`; single in-flight per seller mengembalikan `ErrWithdrawalPendingExists` dengan existing ID (`withdraw_service.go:300-304,387-400`). | Boleh tetap atau ditambah kontrak idempotency HTTP/DC-16; keputusan teknis OPEN, bukan aturan bisnis baru. |
| Withdrawal row | `withdrawals.idempotency_key` = `withdrawal_request_<id>`, UNIQUE partial index WHERE key <> '' (`000001:3033`). | Pertahankan sebagai identitas request; row/status tetap milik Withdrawal. |
| Ledger transaction | UNIQUE `ledger_transactions.idempotency_key`; replay/conflict payload canonical (`ledger_repository.go:52-143,279-382`). | Pertahankan; semua movement memakai key kanonik per gerakan. |
| Platform idempotency (DC-16) | Tabel `idempotency_records` ada (`000001:1165-1175`); mekanisme generik. | Rujuk sebagai dukungan teknis; jangan ganti idempotency ledger/withdrawal; tidak didesain di sini. |
| Outbox (P0-A DC-12) | Outbox registry/envelope; error insert diabaikan pada sebagian withdrawal. | Idempotency consumer/outbox mengikuti P0-A; transisi penting fail-closed. |

### 9.2 Batas transaksi

**REKOMENDASI —**

1. Satu command withdrawal lokal (request/approve/reject/mark-processed/recovery) menjalankan perubahan state withdrawal + command ledger + audit/outbox yang diwajibkan dalam **satu transaksi PostgreSQL lokal** (`db.WithTx`), dengan lock order terdokumentasi (source saat ini: `SELLER_PAYABLE` → withdrawal → bank account → ledger account terurut pada request/approval; verifikasi lintas KYC/bank/withdrawal perlu konsistensi urutan — lihat risiko).
2. Panggilan provider eksternal (Midtrans/Iris payout) dilakukan **di luar** transaksi DB setelah intent/claim tersimpan; kegagalan/ambiguitas dipetakan ke status dan diperbaiki lewat callback/reconciliation/recovery kanonik.
3. Jangan mengklaim distributed transaction/saga lintas proses pada monolith saat ini; bila domain dipisah nanti, perubahan boundary harus melalui review arsitektur terpisah.
4. Ledger `CreateTransaction` tetap menjadi operasi atomik internal (validasi idempotency, insert tx/entries, lock/update balance) di dalam transaksi pemanggil. Untuk error validasi (mis. entry tidak balanced), kembalikan error domain, bukan panic (`ledger_repository.go:80-82`).

### 9.3 Retry dan failure

- Retryable payout failure: tidak ada posting ledger; dana tetap committed; retry dibatasi (`MaxRetries`, source repository/worker) dan tidak boleh mengubah status terminal final.
- Permanent failure: restore gross penuh satu kali; duplicate callback/retry no-op via idempotency.
- Settlement success: settle satu kali; duplicate callback no-op; fee invalid → blokir settlement tanpa posting.
- Recovery operator: hanya status/aksi yang diizinkan; idempoten via key + state guard + audit.
- Outbox/notification retry: mengikuti P0-A; internal retry/worker/reconciliation tidak membuat notifikasi user (`B-19`).

### 9.4 Desain reconciliation target

**REKOMENDASI —**

- Pisahkan **deteksi** (read-only, scheduled/manual query) dari **perbaikan** (command domain idempoten, actor+reason+audit, capability sesuai keputusan yang masih OPEN).
- Model expected balance mengikuti class-aware formula ledger + opening seed terdokumentasi; untuk withdrawal: withdrawal `REQUESTED` ↔ `WITHDRAWAL_PENDING`; withdrawal yang sudah `PROCESSING`/committed (dan status setelah approval) ↔ `WITHDRAWAL_COMMITTED`; pola movement per withdrawal diverifikasi seperti `verifier.go:550-765` (request/commit/settle/restore/fail-return).
- Selaraskan `ReconciliationWorkerV2` (`:768-819`) dengan model tersebut sebelum dipakai sebagai monitoring live; jangan mengandalkan worker yang diketahui mismatch.
- Verifier/TotalMoneyInvariantChecker/reconciliation membaca snapshot secara konsisten; laporkan severity/audit; tidak ada auto-fix; jangan menulis tabel ledger dari worker.
- Sertakan pengecekan event/outbox correlation yang diwajibkan P0-A, dengan katalog event final OPEN.
- Akses laporan/repair: capability-gated, audit `B-13`, tanpa data rekening; runtime worker/live **UNVERIFIED**.

### 9.5 Audit dan outbox

**REKOMENDASI —** semua transisi/aksi penting finance/withdrawal:
- audit admin/recovery/repair via P0-A AuditPort (actor, action, affected object, timestamp, reason, correlation; tanpa secret/PII/nomor rekening lengkap sesuai `B-13`);
- event penting via P0-A transactional outbox (envelope/versioning/idempotency sesuai DC-12); error insert mengembalikan transaksi (fail-closed) untuk event wajib; `withdrawal.requested/approved/rejected/completed/failed` serta event finance lain mengikuti katalog final OPEN;
- internal retry/worker/reconciliation tidak memicu notifikasi user (`B-19`).

---

## 10. Integrasi dengan P0-A, P0-B, dan P0-C

### 10.1 P0-A (DC-11 AuditPort & DC-12 Outbox Event Envelope)

- **Dirujuk, tidak didesain ulang.** P0-A telah berstatus **OWNER-APPROVED**. Spesifikasi P0-A (DC-11/DC-12) adalah referensi desain yang telah disetujui Owner; P0-D.1 tidak mendesain ulang P0-A. Persetujuan arsitektur ini bukan persetujuan implementasi.
- **Kewajiban yang sudah mengikat berasal dari keputusan Owner, bukan dari status P0-A:** `B-13` mewajibkan audit tindakan admin penting (actor, action, affected object, timestamp, reason bila relevan; tanpa password, token, NIK asli, atau nomor rekening lengkap), dan `B-19` mewajibkan reliable events untuk transisi penting serta pembatasan notifikasi (termasuk internal retry/worker/reconciliation tidak membuat notifikasi user). Kewajiban `B-13`/`B-19` berlaku terlepas dari status persetujuan P0-A.
- **Ketentuan P0-A yang telah OWNER-APPROVED:** kontrak AuditPort (DC-11) dan Outbox/Event Envelope (DC-12) — antara lain detail record/operasi audit, field/versioning envelope, jaminan penyimpanan/publikasi/retry/DLQ/replay, dan tanggung jawab producer/consumer — telah disetujui Owner sebagai bagian dari P0-A. Target P0-D.1 merujuk ketentuan tersebut (termasuk transaksi domain + ledger + outbox/audit atomik, payload tanpa data rekening/NIK/secret, replay/DLQ, serta outbox/audit fail-closed untuk transisi penting) sebagai **design reference yang telah OWNER-APPROVED**, bukan sebagai persetujuan implementasi.
- Fakta source tetap: error outbox diabaikan pada withdrawal request/approve/reject (`withdraw_service.go:448-459,639-648,755-766`), recovery tanpa outbox (`withdraw_recovery.go`), mirror `LogSafe`/`LogTx`; gap ini dicatat terhadap kewajiban `B-13`/`B-19` dan rancangan P0-A.
- Katalog event finance/withdrawal final, versi, dan payload belum ditetapkan (OPEN QUESTION `OQ-P0D1-11`); jangan mengarang di P0-D.1.

### 10.2 P0-B (Identity & Access)

- **Dirujuk, tidak didesain ulang.** P0-B **OWNER-APPROVED** memuat kontrak Identity/account status/session/role/capability/SystemCallerID.
- Integrasi:
  - Withdrawal request memeriksa account aktif via account-status checker (source `EnsureActive`); account status adalah authority Identity (`B-16`), Finance/Withdrawal tidak menulis status akun.
  - `B-20`: `SystemCallerID` hanya operasi internal sah, terbatas, teraudit, tidak boleh melewati security checks. **FAKTA:** `ApproveWithdraw`/`RecoverWithdrawal` mengecualikan `auth.IsSystemCaller` dari capability check (`withdraw_service.go:513-517`; `withdraw_recovery.go:119-123`); target wajib meninjau ulang pembatasan/audit dan tidak menjadikannya bypass.
  - `B-17`: capability catalog/grants milik Platform/Governance; source memakai `finance.withdraw.read`, `finance.withdraw.review`, `finance.resolution.manage` pada route/admin (`routes_core.go:807-816,1149-1257,1385-1398`). Pemisahan capability Finance review vs KYC review (`B-07`) mengikuti P0-C dan P0-B DC-05; nama/migrasi capability final OPEN (di luar fokus P0-D.1).
  - Admin session/refresh/logout/revocation mengikuti P0-B (`B-20`); admin tidak menjadi penulis ledger langsung.
  - Actor fail-closed P0-B: command finance/withdrawal wajib actor valid/otorisasi; audit aktor; `SystemCallerID` tidak boleh dipakai klien eksternal.

### 10.3 P0-C (Verification & KYC — OWNER-APPROVED)

- **Dirujuk, tidak didesain ulang.** Status P0-C diubah menjadi **OWNER-APPROVED** pada header; isi tidak diubah.
- Integrasi:
  - `user_verifications.status` adalah source of truth KYC (`B-14`/`B-18`/P0-C); `user_profiles.is_verified` bukan authority.
  - `B-08`/`B-11`: approved KYC wajib untuk request withdrawal baru; KYC suspended/revoked mencegah request withdrawal baru; withdrawal approved/in-progress **tetap berjalan** meski KYC berubah; perubahan nama legal memicu review ulang rekening approved oleh Finance sebelum withdrawal berikutnya.
  - **FAKTA & konflik:** source memeriksa `IsUserVerifiedTx` pada request dan approval (`withdraw_service.go:368-376,535-546`), tidak memeriksa pada worker/webhook/reconciliation/manual/recovery. P0-C mencatat re-check approval sebagai konflik terhadap `B-08` (R-P0C-02, OQ-P0C-09). P0-D.1 mencatat gap ini tanpa mengubah aturan Owner; penyelesaian status "approved/in-progress" adalah OPEN QUESTION (`OQ-P0D1-06`) yang harus selaras dengan P0-C.
  - Legal identity/status KYC dikonsumsi via DC-19 (tanpa NIK asli/fingerprint; `national_id_last4` bukan field default) untuk review kepemilikan rekening milik Finance (`B-07`, DC-30 di luar P0-D.1) dan validasi bank; Finance/ledger tidak menyimpan/menerima NIK/evidence.
  - Event KYC/legal-name via DC-22 P0-C; Finance/Withdrawal consumer idempoten; tidak ada reset/nonaktif otomatis pada ledger/saldo; event tidak membawa NIK/evidence.

### 10.4 Matriks consumer domain

| Consumer | Kontrak yang dipakai | Batas |
|---|---|---|
| Withdrawal | DC-27/DC-28/DC-29; DC-18/DC-22 (KYC gate/event); Bank contract (snapshot/default); DC-13 config fee; DC-16 idempotency; P0-A audit/outbox; Integration/Payment payout | Tidak menulis ledger langsung; status/snapshot dimiliki Withdrawal; KYC baru hanya untuk request baru sesuai `B-08`; provider gate `B-05`/`B-12`. |
| Bank Account | DC-30 (Finance review authority, di luar fokus), DC-32/DC-33; DC-19 legal identity; DC-18 KYC approved add | Tidak menulis ledger/withdrawal; tidak otomatis reset karena KYC; nomor rekening terenkripsi/masked (`B-14`). |
| Commerce/Order/Escrow | DC-27 command (release/refund/reversal) yang ada di source; aturan bisnis order/escrow belum diputuskan Owner | Tidak SQL/ledger langsung; target command Finance; jangan mengarang aturan escrow/refund baru. |
| Subscription/Billing/Refund | DC-27 command subscription/fee/refund/reversal; API FinanceService | Source sudah memakai FinanceService; aturan bisnis billing/refund detail belum diputuskan Owner. |
| Pricing/Promotion | DC-27 promotion funding/allocation/charge/refund; membaca saldo via kontrak | Source menulis via FinanceService; aturan bisnis promosi belum diaudit/diputuskan; tidak menulis ledger langsung. |
| Integration/Payment | DC-38/DC-50 webhook ACL + command Domain; fee settlement | Verifikasi signature di adapter; tidak menulis repository/ledger; payload provider tidak bocor ke domain; production gate `B-05`/`B-12`. |
| Admin/Finance BFF | DC-28 query; DC-27 repair command (jika disetujui); DC-31 laporan | Read-only surface tidak mutasi; repair terpisah, capability/audit; tanpa nomor rekening penuh. |
| Notification/Background Processing | P0-A outbox/event; DC-31 read-only detection; job cleanup/ops | Tidak menulis domain state langsung; internal retry/reconciliation tanpa notifikasi user (`B-19`). |
| Governance/Audit | P0-A AuditPort; audit query | Append-only; tanpa secret/PII/nomor rekening lengkap (`B-13`). |

---

## 11. Dampak Empat Aplikasi

### 11.1 Admin (React)

**FAKTA:**
- Admin memiliki halaman `/finance/withdrawals`, `/finance/verifier`, `/finance/ledger`, `/finance/reconciliation` (`apps/admin/src/App.tsx:85,229,237,245`; `Sidebar.tsx:59-62`), capability `finance.withdraw.read` untuk ledger/verifier/reconciliation/withdraw-list dan `finance.withdraw.review` untuk approve/reject/mark-processed/approve-iris/recover (`routes_core.go:1149-1257,1385-1398`).
- Admin modal withdrawal menampilkan `fee_amount` (`WithdrawalDetailModal.tsx:693`), status internal; `FINANCE FINAL_STATUSES` mencakup `SETTLED`, `COMPLETED`, `FAILED`, `FAILED_FINAL`, `PILOT_BLOCKED` (`WithdrawalDetailModal.tsx:75-77`), sementara source backend `PILOT_BLOCKED` bukan final (`withdraw_repository.go:67-75`) — potensi ketidakselarasan.
- Admin user detail menampilkan `seller_payable` (`UserDetailModal.tsx:867-870`; tipe `types/user.ts:139-148`); finance summary menampilkan status reconciliation internal vs external/bank yang belum diimplementasi (`FinanceSummaryPanel.tsx:94-99,202-238`; admin type `finance-summary.ts`).
- Admin field/action lain: `net_payout_amount`/`seller_email`/`gateway_reference_no`, filter tanggal, `PILOT_BLOCKED` treatment tercatat mismatch di Phase 0.2 Bank §10.2 dan Cross-Domain.

**Dampak target (REKOMENDASI; implementasi berikutnya, bukan sekarang):**
- Admin tetap read-only untuk ledger/verifier/reconciliation; aksi withdrawal memakai command domain/contract; capability Finance terpisah dari capability review KYC (`B-07`).
- Tampilkan saldo/available/payable/withdrawable dari DC-28 dan status seller projection/operasional yang disepakati; jangan menganggap `PILOT_BLOCKED` final tanpa aturan status; selaraskan field/status pada contract test lintas client.
- Repair command (jika disetujui) tampil sebagai explicit command dengan actor/reason/audit; admin tidak pernah SQL/tulis langsung; audit `B-13` tanpa data rekening.
- `finance.withdraw.read`/`finance.withdraw.review` naming/migrasi mengikuti P0-B/P0-C capability separation; jangan mengarang capability final.

### 11.2 Mobile (Flutter)

**FAKTA:**
- Mobile memiliki rute `/seller/earnings` (`apps/mobile/lib/core/src/router/route_paths.dart:120`; `app_router.dart:450-456`) dan layar `SellerEarningsScreen`; notification trigger mencakup `withdrawal.requested/approved/rejected/completed/failed` (`i_notification_trigger.dart:77-83`).
- Mobile memakai kontrak user-scoped; tidak ditemukan endpoint finance/ledger langsung di grep client; status withdrawal seller dan nominal berasal dari response API.
- Phase 0.2 Bank §9.3/§10.1 mencatat mobile belum mengenal beberapa status internal withdrawal; source backend memakai 12 status.

**Dampak target:**
- Mobile hanya menampilkan empat status seller (`B-09`) dari projection backend; status operasional internal tidak diekspos ke seller.
- Tampilkan saldo/earnings/withdrawable dari DC-28; jangan menghitung authority saldo di client; error/gate KYC/bank/provider mengikuti kontrak backend; tidak ada nomor rekening penuh (masked `B-14`).
- Retry submission/request aman terhadap duplicate effect (backend idempotency/state guard); notification user hanya untuk transisi penting, bukan internal retry (`B-19`).

### 11.3 Website (Next.js)

**FAKTA:**
- Website read-only publish; pada grep yang dilakukan tidak ditemukan endpoint finance/ledger/withdraw atau integrasi finance; Phase 0.1/0.2 mencatat website hanya membaca public API dan copy legal.

**Dampak target:**
- Tidak ada penambahan endpoint finance/private balance/ledger untuk website pada P0-D.1; website tidak boleh menerima status internal, saldo privat, snapshot rekening, atau audit.
- Jika kelak ada halaman publik tentang withdrawal/earnings, hanya data publik yang diizinkan; keputusan produk/legal terpisah. Tidak ada perubahan website sekarang.

### 11.4 Backend API, Worker, dan Database

| Area | Fakta source | Dampak target (REKOMENDASI, bukan implementasi) |
|---|---|---|
| Route API user | `POST /api/v1/withdraw` (request), `GET /api/v1/withdraw/history` (`routes_core.go:742-758`); route active-account; service guards. | Pertahankan kontrak existing; tambahkan idempotency/validation/error yang selaras tanpa membuat endpoint/DTO final di dokumen ini. |
| Route admin | `/api/v1/admin/payouts/withdrawals...` (list/detail/approve/reject/mark-processed/approve-iris/recover), `/admin/payouts/whitelist/audit`, `/admin/finance/ledger|verify|summary`, `/admin/reconciliation` (`routes_core.go:89-92,1149-1257,1385-1398`; webhooks `/webhooks/payout` tanpa auth aplikasi). | Pisahkan capability review/recovery; webhook payout diverifikasi di Integration/Payment ACL (DC-38) lalu command Withdrawal; admin read-only untuk ledger/reconciliation; audit `B-13`. |
| DTO/response | Response withdrawal menyertakan field internal/status; admin/mobile field mismatch tercatat (Phase 0.2 Bank §10). | Publikasikan DTO aman tanpa nomor rekening/secret; projection seller 4-status; contract test lintas client; jangan menyertakan data ledger internal yang tidak perlu. |
| Worker | `PayoutWorker`, `PayoutReconciliationService`, `WebhookHandler`, `ReconciliationWorkerV2`, `TotalMoneyInvariantChecker`, monitoring/alert; aktivasi/konfigurasi **UNVERIFIED**; production gate `B-05`/`B-12`. | Worker hanya delivery/consumer; direct ledger write dihapus/diganti command authority; reconciliation read-only; repair command terpisah/audit; internal retry tanpa notifikasi user; runtime evidence diperlukan sebelum implementasi. |
| Database/migration | Tabel ledger/withdrawal di `000001_canonical_schema.up.sql`; CHECK/UNIQUE/FK ada; snapshot withdrawal plaintext menurut Phase 0.2; seed akun system Rp9e15; tidak ada trigger append-only. | Jangan ubah schema/migration di P0-D.1. Target: pertahankan constraint; pertimbangkan migration terpisah untuk enkripsi snapshot/retensi (`B-14`), idempotency key kanonik, audit/observability, dan penegakan append-only setelah desain disetujui. |
| Outbox/audit | Event withdrawal 5 jenis; error diabaikan sebagian; `LogSafe`/`LogTx` bercampur. | Migrasi ke P0-A AuditPort/outbox fail-closed; katalog event final OPEN. |

---

## 12. Risiko dan Rekomendasi Teknis

### 12.1 Risiko

| ID | Risiko | Evidence | Dampak | Kontrol/mitigasi target |
|---|---|---|---|---|
| **RSK-P0D1-01** | Multiple writer ledger: `PayoutWorker`/`WebhookHandler` memanggil `LedgerRepository` langsung di luar `FinanceService`. | `payout_worker.go:823-843`; `webhook_handler.go:364-373,542-551` vs `finance_service.go:23-35`. | Pelanggaran single authority; sulit menegakkan idempotency/validasi/fee seragam; regresi saat perubahan skema. | Konsolidasi ke command authority Finance/Withdrawal; hapus direct write; architecture test. |
| **RSK-P0D1-02** | Identitas gerakan restore/settle berbeda antar jalur (`withdrawal_restore_` vs `withdrawal_gateway_restore_`; `withdrawal_complete_` vs `withdraw_settle_`). | `finance_service.go:1422,1499`; `payout_worker.go:35,825`; `webhook_handler.go:335,520`. | Retry/race lintas jalur berpotensi double restore/settle bila guard status/race gagal; rekonsiliasi/verifier bingung pola key. | Satu identitas gerakan kanonik per withdrawal + replay/conflict + state guard; rencana migrasi key lama (OPEN teknis). |
| **RSK-P0D1-03** | `ReconciliationWorkerV2` memakai expected balance salah (`REQUESTED`+`PROCESSING` vs `WITHDRAWAL_PENDING`). | `reconciliation_worker_v2.go:768-819`; `finance_service.go:1251-1303`. | False mismatch/alert; monitoring tidak dapat dipercaya untuk withdrawal. | Perbaiki formula per status (`REQUESTED` pending; `PROCESSING+` committed); test dengan data berstatus campuran. |
| **RSK-P0D1-04** | Semantik available/payable/withdrawable/reserved bercampur; akun system `WITHDRAWAL_*` global tanpa atribusi seller. | `finance_service.go:1077-1101,131-158`; `account_types.go:53-78`; `000001:1118-1132`. | Konsumer salah menghitung saldo; query in-flight per seller tidak akurat; laporan/UX keliru. | Kontrak DC-28 eksplisit; atribusi in-flight via kontrak Withdrawal/ledger; definisi formal (OPEN Owner/arch). |
| **RSK-P0D1-05** | Outbox/audit tidak konsisten: error outbox diabaikan pada request/approve/reject; recovery tanpa outbox; `LogSafe`/`LogTx` bercampur. | `withdraw_service.go:448-459,639-648,755-766`; `withdraw_recovery.go:232-248`; `admin_finance_handler.go:120,388`. | Event/notifikasi/audit hilang; tidak memenuhi `B-13`/`B-19`/AP-04. | Fail-closed outbox/audit untuk transisi penting; migrasi ke P0-A AuditPort/outbox. |
| **RSK-P0D1-06** | Tidak ada kebijakan reversal/koreksi pasca-settlement; source tidak memiliki jalur reversal setelah `SETTLED`/`COMPLETED`. | Phase 0.2 Bank §13(15–16); verifier menuntut tepat satu settle per status; tidak ada command reversal. | Kebutuhan koreksi nyata tidak dapat dijalankan atau berisiko ditambal manual; larangan mengarang aturan. | Catat sebagai OPEN QUESTION Owner; jangan menambah reversal ad hoc; semua koreksi masa depan harus via command teraudit. |
| **RSK-P0D1-07** | Aturan bisnis ledger order/escrow/refund/billing/promotion dan finality earnings tidak tercatat di `OWNER_DECISIONS.md`; sebagian hanya komentar source/test. | `finance_service.go:108-117,633-740,941-1039`; `promotion_finance.go`; `OWNER_DECISIONS.md`; `order/README.md` comment. | Implementasi dapat dianggap "sudah diputuskan" padahal bukan sumber kanonik; konflik prioritas. | Bedakan FAKTA mekanik vs keputusan Owner; klarifikasi Owner (OPEN QUESTION); jangan menambah aturan baru. |
| **RSK-P0D1-08** | KYC approval re-check bertentangan dengan `B-08` (approved/in-progress tetap berjalan); worker/webhook tidak memeriksa KYC. | `withdraw_service.go:368-376,535-546`; Phase 0.2 Bank §7.4; P0-C R-P0C-02. | Withdrawal approved/in-progress dapat gagal karena perubahan KYC; kepatuhan Owner terganggu. | Selaraskan kontrak status approved/in-progress dengan P0-C (OPEN); gate KYC hanya request baru. |
| **RSK-P0D1-09** | Vocabulary status tidak seragam: 12 internal, dua final sukses, `PILOT_BLOCKED` diperlakukan final di admin; empat status seller belum dipetakan. | `000001:343`; `withdraw_repository.go:12-75`; `WithdrawalDetailModal.tsx:75-77`; `B-09`. | Seller/admin melihat status berbeda; laporan/notifikasi/aksi salah; kontrak client retak. | Projection seller 4-status + projection admin terpisah; definisi final status (OPEN); contract test lintas app. |
| **RSK-P0D1-10** | Otorisasi: bypass `SystemCallerID` pada approve/recover; self-review withdrawal tidak dicegah; capability Finance bercampur dengan legacy KYC review. | `withdraw_service.go:513-517`; `withdraw_recovery.go:119-123`; Phase 0.2 Bank §9; `B-20`/`B-07`; `TARGET_ARCHITECTURE.md` §15.4. | Penyalahgunaan wewenang/bypass security; pemisahan kewenangan Owner dilanggar; audit tidak memadai. | Batasi/audit `SystemCallerID`; capability Finance terpisah (P0-B/P0-C); self-review OPEN; audit actor/reason. |
| **RSK-P0D1-11** | Snapshot/rekening sensitif: snapshot withdrawal plaintext di DB (Phase 0.2), retensi numerik belum diputuskan; risiko bocor via log/event/audit/ledger. | `B-14`; `000001:2390-2416`; Phase 0.2 Bank §4.4; `withdraw_service.go`/`webhook_handler.go` payload tidak berisi nomor rekening tetapi snapshot DB sensitif. | Pelanggaran privasi/`B-14`; data sensitif tersimpan melebihi kebijakan. | Ledger tidak menyimpan nomor rekening; enkripsi/masking snapshot sesuai `B-14` (desain terpisah); retensi OPEN Owner; audit/event redaksi. |
| **RSK-P0D1-12** | Bootstrap seed Rp9e15 tanpa ledger entry untuk `PLATFORM_BANK`/`BANK_SETTLEMENT`. | `system_account_bootstrap.go:47-116,178-182`; `total_money_invariant_checker.go:33-41,131-163`; `reconciliation_worker_v2.go:677-686`. | Saldo/reporting bergantung offset seed yang tidak berasal dari ledger; salah tafsir total money/verifikasi. | Dokumentasikan sebagai opening balance policy; konsistensi offset di semua checker; accounting treatment OPEN. |
| **RSK-P0D1-13** | Runtime/aktivasi worker, provider readiness, pilot whitelist, dan hasil test/reconciliation live tidak diverifikasi; data live berpotensi drift. | `B-05`/`B-12`; Phase 0.2 Bank §11.3; P0-C OQ-16; audit ini tidak menjalankan runtime. | Produksi dapat mengaktifkan payout/reconciliation tanpa gate; mismatch live tidak terdeteksi; kesiapan tidak terbukti. | Evidence plan read-only/approval Owner; gate provider/pilot; uji reconciliation/verifier dengan data aman sebelum aktivasi. |
| **RSK-P0D1-14** | Lock order dan konkurensi lintas domain (KYC↔Bank↔Withdrawal↔Ledger) berbeda; KYC check bukan lock; runtime deadlock/race belum terbukti. | Phase 0.2 Bank §7.3, §8.3, §13; P0-C R-P0C-10; `withdraw_service.go:383-445,523-620`; `ledger_repository.go:94-151`. | Deadlock/serialization error, double spend/race bila guard status/idempotency tidak konsisten. | Dokumentasikan/uji lock order; transaksi lokal + canonical key; hilangkan cross-domain write langsung; bukti runtime. |
| **RSK-P0D1-15** | Kontrak client drift: admin field/status, mobile status/label, admin menganggap `PILOT_BLOCKED` final, summary reconciliation external "not implemented", error/validation tidak seragam. | `WithdrawalDetailModal.tsx:75-77,693`; `FinanceSummaryPanel.tsx:94-99,202-238`; `UserDetailModal.tsx:867-870`; Phase 0.2 Bank §10; grep mobile. | UI/aksi salah; mismatch laporan; customer support confusion. | Contract test lintas Admin/Mobile/Website; projection eksplisit; jangan ubah client secara ad hoc di P0-D.1. |

### 12.2 Rekomendasi teknis

| ID | Rekomendasi (REKOMENDASI, belum disetujui) | Dasar/evidence | Status |
|---|---|---|---|
| **REC-P0D1-01** | Tetapkan Finance/Ledger sebagai satu-satunya application authority ledger; hapus/ migrasikan direct `LedgerRepository.CreateTransaction` dari `PayoutWorker`/`WebhookHandler`; worker/webhook memanggil application service domain; repository internal. | `finance_service.go:23-35`; `payout_worker.go:823-843`; `webhook_handler.go:364-373,542-551`; AP-01/AP-07. | **REKOMENDASI** |
| **REC-P0D1-02** | Publikasikan kontrak command DC-27 dan query DC-28; jangan biarkan domain lain mengimpor repository/entity Finance; pasang architecture/import test dan ownership registry tabel. | AP-01/AP-02/AP-03; `TARGET_ARCHITECTURE.md` §7–§8; DC-27/DC-28. | **REKOMENDASI** |
| **REC-P0D1-03** | Withdrawal tetap pemilik `withdrawals`/status/snapshot; orchestration memanggil command Finance/Ledger dalam transaksi lokal yang sama; webhook payout lewat ACL Integration/Payment lalu command Withdrawal; tidak ada SQL/tulis ledger lintas domain. | `withdraw_service.go`; `webhook_handler.go`; DC-29/DC-38; AP-04/AP-07. | **REKOMENDASI** |
| **REC-P0D1-04** | Tetapkan identitas/idempotency kanonik per gerakan withdrawal (reserve/commit/restore/settle) dengan semantik replay/conflict; satukan key restore dan settle; buat rencana kompatibilitas data/key lama. | `finance_service.go:1213,1287,1359,1422,1499`; `payout_worker.go:35,825`; `webhook_handler.go:335,520`; `B-10` §21.2; DC-16. | **REKOMENDASI/OPEN** (migrasi key) |
| **REC-P0D1-05** | Tegakkan invariant withdrawal end-to-end: reserve gross sekali, commit sekali, restore gross penuh sekali, settle sekali `gross=net+fee`, fee revenue, failure full gross, retry no duplicate; validasi fee snapshot fail-closed di semua jalur dan satu settlement leg builder. | `withdrawal_fee.go:78-137`; `finance_service.go:1177-1517`; `B-09`/`B-10`; `withdraw_service.go`; `payout_worker.go`; `webhook_handler.go`. | **REKOMENDASI** |
| **REC-P0D1-06** | Definisikan kontrak saldo DC-28 untuk available/payable/withdrawable/lifetime/total withdrawn/reserved-inflight; query gate transaksional fail-closed; tampilan read-only ber-as-of/versi; tanpa data rekening; consumer berhenti query tabel langsung. | `finance_service.go:1077-1156`; `ledger_repository.go:625-678`; `B-09`/`B-10`; DC-28. | **REKOMENDASI** |
| **REC-P0D1-07** | Pisahkan deteksi/reconciliation read-only dari repair command; repair hanya via command domain owning dengan idempotency, actor, reason, audit, capability; tidak ada auto-fix/SQL langsung/notifikasi user internal. | `ReconciliationWorkerV2`; `TotalMoneyInvariantChecker`; `verifier`; `reconciliation_result.go:46-64`; `B-13`/`B-19`/DC-31. | **REKOMENDASI** |
| **REC-P0D1-08** | Perbaiki expected balance `ReconciliationWorkerV2` (REQUESTED→PENDING; status committed→COMMITTED) dan selaraskan dengan class-aware balance, seed `BANK_SETTLEMENT`/`PLATFORM_BANK`, serta invariant verifier per status. | `reconciliation_worker_v2.go:604-716,768-819`; `verifier.go:550-765`; `total_money_invariant_checker.go:131-163`. | **REKOMENDASI** |
| **REC-P0D1-09** | Jadikan outbox/audit transaksional fail-closed untuk transisi finance/withdrawal penting lewat P0-A; hapus `_ =` pada request/approve/reject; tambah event/audit untuk recovery bila diwajibkan; sanitasi payload tanpa nomor rekening/PII. | `withdraw_service.go:448-459,639-648,755-766,875-889`; `webhook_handler.go:403-419,577-594`; `withdraw_recovery.go:232-248`; P0-A; `B-13`/`B-19`. | **REKOMENDASI** |
| **REC-P0D1-10** | Publicasikan projection seller 4-status (`B-09`) terpisah dari status operasional internal/admin; tetapkan satu status final sukses yang jelas dan konsisten lintas backend/client; selaraskan DTO/UI/contract test Admin/Mobile. | `withdrawal_status_enum`; `withdraw_repository.go:12-75`; `WithdrawalDetailModal.tsx:75-77`; `B-09`; Phase 0.2 Bank §10. | **REKOMENDASI/OPEN** (definisi final) |
| **REC-P0D1-11** | Batasi dan audit `SystemCallerID` pada jalur approve/recover sesuai `B-20`; pisahkan capability Finance review dari KYC review (`B-07`) via Platform/Governance (P0-B/P0-C); jangan menjadikan admin role bypass. | `withdraw_service.go:513-517`; `withdraw_recovery.go:119-123`; `routes_core.go:807-816,1149-1257`; `B-17`/`B-20`; P0-B/P0-C. | **REKOMENDASI/OPEN** (nama/migrasi capability) |
| **REC-P0D1-12** | Ledger tidak menyimpan/menerima nomor rekening/NIK; snapshot withdrawal mengikuti enkripsi/masking `B-14` (desain domain Bank/Withdrawal terpisah); audit/event/verifier redaksi; retensi numerik menunggu Owner. | `B-14`; Phase 0.2 Bank §4.4; `withdrawals` schema `:2390-2416`. | **REKOMENDASI/OPEN** (angka retensi Owner) |
| **REC-P0D1-13** | Perlakukan seed `PLATFORM_BANK`/`BANK_SETTLEMENT` sebagai opening balance policy terdokumentasi; gunakan offset yang sama di verifier/reconciliation/checker; jangan menyesuaikan saldo diam-diam. | `system_account_bootstrap.go:47-116,178-182`; `total_money_invariant_checker.go:127-163`; `reconciliation_worker_v2.go:677-686`. | **REKOMENDASI/OPEN** (accounting treatment) |
| **REC-P0D1-14** | Jaga transaksi lokal + outbox dan panggilan provider di luar tx setelah claim; dokumentasikan/uji lock order lintas Withdrawal/Bank/KYC/Ledger dan evidence runtime sebelum perubahan. | `withdraw_service.go:350-473,523-652`; `payout_worker.go`; `webhook_handler.go`; `B-10` §21.2; Phase 0.2 Bank §8.3. | **REKOMENDASI** |
| **REC-P0D1-15** | Tetapkan katalog/versioning event finance/withdrawal di atas envelope P0-A; bedakan notifikasi user penting vs internal retry/worker/reconciliation (`B-19`); jangan menambah tipe event bisnis tanpa katalog disetujui. | P0-A; `withdrawal.*` events; `B-19`; DC-12/DC-22/DC-26/DC-31. | **REKOMENDASI/OPEN** (katalog/versi) |
| **REC-P0D1-16** | Selaraskan kontrak client/API/admin/mobile/website pada implementasi berikutnya (status, field saldo, `PILOT_BLOCKED`, reconciliation summary, error mapping, masking) dengan contract test lintas app; website tetap read-only tanpa endpoint finance. | Phase 0.2 Bank §10; `WithdrawalDetailModal.tsx`; `FinanceSummaryPanel.tsx`; `UserDetailModal.tsx`; mobile routes/notification; `apps/web`. | **REKOMENDASI** |

---

## 13. Open Questions

> Hanya hal yang belum diputuskan/membutuhkan klarifikasi/review. Keputusan Owner `B-01`–`B-20` tidak dibuka ulang. Detail teknis yang oleh `B-10` §21.2 dinyatakan sebagai tanggung jawab arsitektur tetap dicatat sebagai technical open question dan tidak diperlakukan sebagai aturan bisnis Owner.

| ID | Open Question | Status/batas | Dampak |
|---|---|---|---|
| **OQ-P0D1-01** | Berapa periode retensi numerik untuk data rekening bank dan snapshot withdrawal (termasuk setelah kebutuhan operasional/audit/financial)? | **BELUM DIPUTUSKAN OWNER** — `B-14`/`OWNER_DECISIONS.md` §21.1 secara eksplisit belum menetapkan angka; jangan mengarang. | Desain enkripsi/purge/anonimisasi snapshot, audit, kepatuhan privasi. |
| **OQ-P0D1-02** | Apakah dibutuhkan aturan/koreksi/reversal setelah withdrawal `SETTLED`/`COMPLETED` (mis. payout salah, dispute, recall bank) dan bagaimana bentuknya? Source tidak menemukan reversal pasca-settlement. | **OPEN QUESTION** — tidak ada keputusan Owner/aturan source; jangan mengarang. | Desain command koreksi, akun ledger, audit/approval, kontrak client/ops. |
| **OQ-P0D1-03** | Apakah aturan bisnis ledger untuk order/escrow/refund/billing/promotion dan pernyataan source seperti "SELLER EARNINGS FINALITY (Owner decision, final)" (`finance_service.go:108-117`; `order/README.md`) tercatat/sah sebagai keputusan Owner di luar `OWNER_DECISIONS.md`? Bagaimana aturan bisnis masing-masing domain yang belum diputuskan? | **OPEN QUESTION/PRELIMINARY** — `OWNER_DECISIONS.md` tidak memuat aturan tersebut; komentar/test source bukan sumber kanonik. | Tidak boleh mengklaim aturan final atau menambah reversal/akun bisnis baru tanpa keputusan Owner; desain kontrak domain lanjutan. |
| **OQ-P0D1-04** | Apa definisi formal dan perbedaan available balance vs payable vs withdrawable vs reserved/in-flight, dan apakah perlu atribusi reserved/in-flight per seller (mis. sub-akun/ledger per seller) selain row `withdrawals`? | **OPEN QUESTION** — `B-09`/`B-10` menyebut available balance/gross; source menyamakan `SELLER_PAYABLE` untuk payable/available/withdrawable dan system account global. | Kontrak DC-28, query in-flight, tampilan seller/admin, reconciliation per seller. |
| **OQ-P0D1-05** | Bagaimana pemetaan persis 12 status internal withdrawal ke 4 status seller (`B-09`) dan ke status operasional admin yang lebih rinci? | **OPEN QUESTION** — `B-09` menetapkan 4 status seller + admin boleh lebih rinci, tetapi tidak memetakan status internal; source belum punya projection. | Projection API/Admin/Mobile, notification, filter admin, contract test. |
| **OQ-P0D1-06** | Status internal mana yang dianggap "approved/in-progress" untuk kontinuitas `B-08` (withdrawal tetap berjalan meski KYC berubah), dan apakah re-check KYC pada approval (`withdraw_service.go:535-546`) harus dihapus/dipindahkan sesuai P0-C R-P0C-02? | **OPEN QUESTION** — `B-08`/`B-11` mengikat prinsip kontinuitas; semantik status dan konflik source belum diputuskan (lihat P0-C OQ-P0C-09). | Gate KYC pada Withdrawal, race KYC↔Withdrawal, kepatuhan Owner, test. |
| **OQ-P0D1-07** | Apakah ada larangan self-review untuk approval/recovery withdrawal dan repair ledger/reconciliation, dan bagaimana cakupan/auditnya? | **OPEN QUESTION** — `OWNER_DECISIONS.md` tidak memuat larangan self-review; `TARGET_ARCHITECTURE.md` §15.4/Phase 0.2 mencatat belum diputuskan. | Policy guard, otorisasi Admin/Finance, audit, UX. |
| **OQ-P0D1-08** | Siapa satu-satunya approver/otoritas yang boleh menjalankan repair command reconciliation/ledger, apakah butuh dual control, dan capability apa yang dipakai? | **OPEN QUESTION** — `B-13` mewajibkan audit, tetapi aturan approval/otorisasi repair tidak ditetapkan Owner; P0-D.1 tidak mengarang. | Desain DC-31 repair command, capability P0-B, audit/approval. |
| **OQ-P0D1-09** | Apakah kontrak target memakai key kanonik tunggal per gerakan withdrawal (dan bagaimana migrasi/kompatibilitas key lama `withdrawal_restore_`/`withdrawal_gateway_restore_`, `withdrawal_complete_`/`withdraw_settle_`), serta apakah `POST /withdraw` menerima client idempotency key? | **OPEN QUESTION TEKNIS** — `B-10` §21.2 menyerahkan desain idempotency ke arsitektur; bukan aturan bisnis Owner baru. | Implementasi DC-29/DC-16, kompatibilitas data/test, HTTP contract. |
| **OQ-P0D1-10** | Bagaimana perlakuan akuntansi/ledger formal atas opening balance seed Rp9e15 pada `PLATFORM_BANK`/`BANK_SETTLEMENT` (dokumentasi opening entry, kebijakan seed, atau desain lain tanpa mengubah angka secara diam-diam)? | **OPEN QUESTION** — source bootstrap/checker hanya meng-offset seed; tidak ada keputusan akuntansi Owner/desain. | Verifier/reconciliation, laporan keuangan, total money meaning. |
| **OQ-P0D1-11** | Apa katalog event final finance/withdrawal (termasuk order/refund/billing/promotion yang sudah ada tetapi belum terdokumentasi), versi/payload, dan event mana yang wajib outbox/audit fail-closed? | **OPEN QUESTION/REKOMENDASI** — P0-A telah **OWNER-APPROVED** dan menetapkan fondasi envelope, sementara katalog per domain belum final; kewajiban `B-13` dan `B-19` tetap mengikat berdasarkan keputusan Owner terlepas dari status P0-A. | Implementasi outbox/audit, notification worker, contract test event, DLQ/replay. |
| **OQ-P0D1-12** | Apakah pembaca lintas-domain ledger/saldo (admin user detail, promotion monitoring, integration payment recon audit, alert/monitoring) akan dipindahkan ke query/read model DC-28/DC-31 atau tetap membaca tabel dengan kontrak khusus? | **OPEN QUESTION/REKOMENDASI** — source banyak membaca `financial_accounts`/`ledger_*` langsung; target AP-01/AP-02 menuntut kontrak. | Desain read model/contract, migrasi bertahap, performa/ownership. |
| **OQ-P0D1-13** | Apakah status final sukses ganda (`SETTLED` gateway vs `COMPLETED` manual) dipertahankan sebagai dua status bisnis/operasional atau disatukan/dideduplikasi dalam model target? | **OPEN QUESTION** — source membedakan keduanya dan verifier mengharapkan key berbeda; `B-09` hanya menetapkan status seller "Berhasil", bukan status internal. | State machine, laporan, verifier, admin UI, migrasi data. |
| **OQ-P0D1-14** | Apakah ada bukti runtime/live yang diperlukan untuk menerima kesiapan finance/withdrawal: aktivasi worker payout/reconciliation/monitoring/total-money, konfigurasi fee/pilot whitelist/provider, hasil test/reconciliation aktual, dan kondisi saldo/ledger live? | **UNVERIFIED/OPEN EVIDENCE** — audit ini statis, tidak menjalankan build/test/DB/worker/provider; `B-05`/`B-12` mengunci production sampai provider terverifikasi/Owner menyetujui. | Rencana evidence read-only, gate rollout, acceptance implementasi. |

---

## 14. Acceptance Criteria

Spesifikasi P0-D.1 dapat diterima untuk melanjutkan review/desain berikutnya hanya bila kriteria berikut terpenuhi melalui review terpisah (**bukan** persetujuan implementasi pada dokumen ini):

### 14.1 Kelengkapan dan kepatuhan keputusan Owner

- [ ] Tujuan/ruang lingkup, acuan Owner, pemetaan DC-27/DC-28/DC-29/DC-31, fakta seluruh jalur tulis ledger (FinanceService, worker, webhook, recovery, bootstrap, consumer), single-writer, ledger model/invariant, definisi saldo, withdrawal lifecycle, idempotency/transaksi/reconciliation, integrasi P0-A/P0-B/P0-C, dampak empat aplikasi, risiko, rekomendasi, open questions, dan acceptance criteria tersedia dan konsisten.
- [ ] Semua keputusan Owner dipertahankan tanpa diubah: `B-09`/`B-10` (status seller 4 nilai, min/max gross Rp10.000/Rp50.000.000, net min Rp10.000, fee default Rp5.000 configurable, fee Rp0 boleh, fee ≥ gross ditolak, fee dipotong dari gross & snapshot dikunci saat request, reserve gross penuh, settlement gross = net + fee, fee platform revenue, failure restore full gross, retry no duplicate debit/refund, saldo ledger akurat, desain teknis idempotency tanggung jawab arsitektur), `B-13`, `B-14`, `B-19`, `B-07`, `B-08`/`B-11`, `B-05`/`B-12`, `B-20`, `B-16`/`B-17`/`B-18`.
- [ ] Tidak ada aturan bisnis baru yang dikarang untuk reversal pasca-settlement, order, escrow, refund, billing, promotion, retensi numerik bank/snapshot, atau self-review.
- [ ] Klasifikasi **FAKTA**, **KEPUTUSAN OWNER**, **REKOMENDASI**, **OPEN QUESTION**, **UNVERIFIED** dipakai konsisten; tidak ada klaim runtime/live/test.
- [ ] P0-A/P0-B/P0-C hanya dirujuk, tidak didesain ulang; P0-C hanya berubah label status header menjadi **OWNER-APPROVED**.

### 14.2 Kontrak DC-27, DC-28, DC-29, DC-31

- [ ] **DC-27:** Finance/Ledger adalah satu-satunya application authority ledger; seluruh jalur (termasuk `PayoutWorker`, `WebhookHandler`, recovery, bootstrap, consumer) diarahkan ke command authority; direct repository write teridentifikasi dan dilarang di target; idempotency/replay/conflict dan transaksi lokal jelas.
- [ ] **DC-28:** Definisi available/payable/withdrawable/reserved/in-flight/lifetime/total withdrawn/platform revenue tersedia dengan basis source/Owner; query gate fail-closed; consumer berhenti SQL langsung; tanpa data rekening; as-of/version/read model dicatat; OPEN QUESTION definisi/atribusi tercatat.
- [ ] **DC-29:** Matriks status→ledger movement lengkap (reserve, commit, reject, restore, settle, retryable/uncertain/pilot no-ledger, fee invalid block, recovery); invariant `gross = net + fee`, fee revenue, restore gross penuh, retry no duplicate, satu identitas gerakan per withdrawal, transaksi atomik dengan status; tidak ada reversal pasca-settlement yang dikarang.
- [ ] **DC-31:** Deteksi read-only dipisahkan dari repair command; invariant double-entry/balance/withdrawal/outbox/seed jelas; mismatch `ReconciliationWorkerV2` tercatat dan rekomendasi perbaikan tersedia; tidak ada auto-fix/worker menulis ledger; audit/capability/approval OPEN; tidak ada notifikasi user internal.
- [ ] **Gap source:** direct writer, key restore/settle berbeda, reconciliation mismatch, semantic saldo, status ganda, KYC approval vs `B-08`, outbox error diabaikan, recovery tanpa outbox, seed bootstrap, data sensitif/snapshot, `SystemCallerID` bypass, self-review, dan client drift tercatat sebagai FAKTA/gap/rekomendasi; tidak diklaim sudah diperbaiki.

### 14.3 Integrasi, risiko, rekomendasi, kesiapan

- [ ] Integrasi P0-A (AuditPort/Outbox), P0-B (Identity/access/SystemCallerID/capability), P0-C (KYC/legal identity/event) eksplisit tanpa duplikasi desain; `B-07` pemisahan review KYC vs Finance dipertahankan.
- [ ] Dampak Admin, Mobile, Website, backend API/worker/database tercatat dengan path/evidence; website tetap read-only tanpa endpoint finance; tidak ada endpoint/DTO/migration final baru.
- [ ] Risiko (RSK-P0D1), rekomendasi (REC-P0D1), dan open questions (OQ-P0D1) lengkap, dapat ditelusuri ke evidence, tidak mencampur keputusan Owner dengan usulan teknis.
- [ ] Open questions dikelompokkan sesuai pemilik: Owner untuk kebijakan yang belum diputuskan (retensi numerik `B-14`, reversal pasca-settlement, aturan bisnis ledger domain, definisi saldo/status/semantic KYC in-flight, self-review, repair authorization); arsitektur/Platform untuk idempotency key, event catalog, accounting seed, read model.
- [ ] Evidence plan runtime/live/test disetujui sebelum implementasi; tidak ada klaim runtime pada dokumen ini.
- [ ] Dokumen direview dan disetujui melalui proses review terpisah; P0-D.2 dan P0-D.3 tidak dimulai tanpa instruksi baru.

---

## 15. Penutup

**STOP.** Deliverable P0-D.1 selesai setelah dokumen ini ditulis dan diperiksa. Perubahan file hanya pada dokumen baru ini dan label status header P0-C; tidak ada perubahan source code, database, migration, konfigurasi, deployment, atau file lain. Dokumen telah **OWNER-APPROVED**; tidak memulai P0-D.2, P0-D.3, atau implementasi tanpa instruksi baru.

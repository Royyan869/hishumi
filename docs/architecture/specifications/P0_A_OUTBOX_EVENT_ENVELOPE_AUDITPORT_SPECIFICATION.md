# P0-A — Spesifikasi Fondasi Outbox/Event Envelope dan AuditPort

> **Status dokumen:** **OWNER-APPROVED** - spesifikasi kontrak fondasi untuk **DC-12 (Outbox/Event Envelope)** dan **DC-11 (AuditPort)**. Dokumen ini bukan persetujuan implementasi, bukan migration plan, dan bukan katalog event bisnis lintas-domain lengkap. Tidak ada perubahan source code, database, migration, konfigurasi, deployment, build, test, atau Git commit/branch yang dilakukan.
>
> **Acuan:** `docs/architecture/OWNER_DECISIONS.md` (`B-01`-`B-20`) memuat keputusan Owner yang mengikat; `docs/architecture/TARGET_ARCHITECTURE.md`, `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`, serta spesifikasi P0-B, P0-C, P0-D.1, P0-D.2, dan P0-D.3 digunakan sebagai referensi sesuai status pada header masing-masing dokumen. Spesifikasi P0-A ini mengacu pada kontrak **DC-12** dan **DC-11** tanpa menetapkan ulang keputusan bisnis Owner; seluruh rancangan teknis di dalamnya telah melalui review dan persetujuan Owner, dan persetujuan ini bukan izin implementasi.
>
> **Catatan status:** P0-A telah **OWNER-APPROVED**; persetujuan arsitektur ini bukan persetujuan implementasi dan tidak mengubah substansi spesifikasi.

---

## 1. Tujuan dan Ruang Lingkup

### 1.1 Tujuan

1. Menyusun spesifikasi kontrak fondasi lintas-domain untuk:
   - **Outbox dan Event Envelope (DC-12)** — envelope event, identitas, sumber, waktu, versi, payload minimum, correlation/causation, idempotensi, jaminan penyimpanan/publikasi/retry/kegagalan/konsumsi, serta batas tanggung jawab producer, outbox, dispatcher, dan consumer.
   - **AuditPort (DC-11)** — kontrak pencatatan audit lintas-domain untuk tindakan admin penting/akses terotorisasi, termasuk actor, action, affected object, timestamp, reason bila relevan, konteks tambahan, batas data sensitif, dan tanggung jawab pemanggil vs pemilik infrastruktur audit.
2. Memisahkan secara tegas antara **FAKTA implementasi saat ini** (path dan simbol kode), **KEPUTUSAN OWNER**, dan **REKOMENDASI teknis** yang belum disetujui.
3. Menetapkan **kriteria penerimaan spesifikasi** dan **open questions** yang harus diselesaikan sebelum implementasi.

### 1.2 Ruang lingkup

**Dalam lingkup:**

- Investigasi statis implementasi `outbox`, model event, worker/dispatcher/registry, archival, dead-letter replay, dan mekanisme audit yang ada di repository.
- Kontrak target Outbox/Event Envelope DC-12 pada level prinsip, field envelope konseptual, semantik, jaminan, failure handling, dan security considerations.
- Kontrak target AuditPort DC-11 pada level record audit konseptual, operasi semantik, batas data sensitif, tanggung jawab, failure handling, dan security considerations.
- Referensi silang ke kontrak Phase 1 terkait (`PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`) dan keputusan Owner `B-01`–`B-20`.

**Di luar lingkup:**

- Katalog lengkap tipe event bisnis lintas-domain (tidak disusun di sini; hanya fondasi envelope/registry).
- Spesifikasi endpoint HTTP, struct Go final, DDL/migration final, nama package/interface final, atau desain implementasi.
- Penetapan domain owner baru, aturan bisnis baru, atau perubahan keputusan Owner.
- Perubahan source code, database, migration, konfigurasi, deployment, atau operasi build/test/database.
- Persetujuan implementasi; seluruh rekomendasi teknis di dokumen ini tetap memerlukan review/persetujuan terpisah.

### 1.3 Konvensi label

- **FAKTA** — pernyataan yang terverifikasi dari source code/migration pada repository saat ini atau dari dokumen Phase 0/1 yang dirujuk.
- **KEPUTUSAN OWNER** — aturan yang tercatat kanonik di `OWNER_DECISIONS.md` (`B-01`–`B-20`); mengikat dan tidak dibuka ulang.
- **REKOMENDASI** — usulan kontrak/teknis yang memerlukan review/persetujuan; bukan keputusan bisnis Owner.
- **OPEN** — hal yang belum diputuskan atau belum memiliki bukti cukup.
- **UNVERIFIED** — perilaku runtime/live, database live, worker aktif, atau test yang tidak dijalankan/diperiksa.

---

## 2. Referensi Keputusan Owner dan Kontrak Phase 1 Terkait

### 2.1 Keputusan Owner yang mengikat

Seluruh `B-01`–`B-20` tetap mengikat; yang paling langsung membatasi fondasi P0-A:

| Keputusan Owner | Substansi yang relevan untuk P0-A | Konsekuensi kontrak |
|---|---|---|
| **`B-13`** | Tindakan admin penting harus auditable: actor, action, affected object, timestamp, reason bila relevan. Audit **tidak pernah** memuat password, token, NIK asli, atau nomor rekening lengkap. | AuditPort wajib mendukung elemen minimum tersebut, memisahkan data sensitif yang dilarang, dan tidak menggantungkan audit required pada log best-effort. |
| **`B-19`** | Transisi penting harus menghasilkan reliable events; notifikasi user untuk perubahan penting KYC, bank, withdrawal, pembatasan/pemulihan akun, aktivitas transaksi penting; notifikasi admin untuk actionable tasks; internal retry/worker/reconciliation **tidak** membuat notifikasi user; penolakan rekening wajib reason yang aman + audit; FCM/realtime/session eviction/outbox memiliki kontrak lintas-domain formal. | Outbox/Event Envelope harus mendukung penyimpanan atomik, delivery andal, retry/DLQ/replay, ownership event, idempotensi consumer, dan pemisahan efek notifikasi dari internal retry. Penolakan rekening wajib menyertakan reason yang aman + audit (`B-19`). |
| **`B-14`** | Data sensitif/NIK/bank: enkripsi/masking/akses terbatas; API/UI seller hanya masked; audit tidak memuat NIK asli/nomor rekening lengkap; periode retensi numerik bank/snapshot **belum diputuskan Owner**. | Event payload dan audit metadata wajib minimized/redacted; reference ID menggantikan data sensitif; tidak mengarang angka retensi baru untuk outbox/audit. |
| **`B-03`** | Retensi KTP/selfie verifikasi + 90 hari setelah keputusan final lalu dihapus; NIK asli terenkripsi tidak selamanya; key rotation wajib; fingerprint stabil. | Event/audit tidak boleh membawa evidence/NIK asli; cleanup/retensi evidence tetap tanggung jawab domain KYC dan kontrak terkait (DC-23), bukan disamakan dengan retensi outbox. |
| **`B-09`/`B-10`** | Retry withdrawal tidak boleh menyebabkan duplicate debit/refund; failure restore full gross; saldo ledger akurat; desain teknis idempotency adalah tanggung jawab arsitektur (catatan Owner §21.2). | Outbox/consumer idempotency harus mendukung invariant tersebut tanpa menciptakan aturan bisnis idempotency baru; detail key/dedup teknis tetap **REKOMENDASI/OPEN**. |
| **`B-16`** | Identity owns lifecycle `users.account_status`; worker tidak boleh menulis account status di luar kontrak Identity. | Event/worker tidak menjadi alasan worker menulis langsung domain table lain; handler mengikuti boundary domain owning. |
| **`B-20`** | `SystemCallerID` hanya untuk operasi internal sah, dibatasi, diaudit, tidak boleh bypass security checks; admin session/security boundary. | Audit/replay/outbox operator action memerlukan actor/capability yang sah; system caller tidak boleh menjadi bypass tanpa audit/scope. |
| **`B-05`/`B-07`/`B-12`/`B-19`** | Review KYC milik Verification, review kepemilikan rekening milik Finance; mismatch rekening ditolak dengan alasan jelas (`B-05`); penolakan rekening wajib reason + audit (`B-19`); production withdrawal terkunci sampai verifikasi/provider + persetujuan Owner (`B-05`/`B-12`). | Audit/review events tidak menggabungkan authority review; replay/queue operasi sensitif tetap capability-gated; provider readiness gate tidak dilewati event internal. |
| **`B-06`/`B-08`/`B-11`** | Lifecycle Bank Account (`B-06`), perubahan KYC selama withdrawal (`B-08`), dan requirement KYC untuk bank/withdrawal (`B-11`) tetap aturan domain owning; approved/in-progress withdrawal berlanjut meski KYC kemudian suspended/revoked; KYC restriction hanya untuk request withdrawal baru. | Event/audit/outbox P0-A tidak mengubah gate, eligibility, atau ownership data/lifecycle domain; event/notifikasi/audit memakai referensi/status aman sesuai kontrak domain owning. |
| **`B-01`/`B-02`/`B-04`/`B-15`/`B-17`/`B-18`** | Batas KYC/seller authority/role-capability/terms-address; `B-02`/`B-04` mewajibkan perubahan status KYC memiliki reason dan audit records; `B-18` source of truth KYC; `B-17` capability catalog/grants. | Event proposal tidak boleh menetapkan ownership baru; payload event/audit mengikuti kontrak domain owning; capability/permission tetap dari kontrak terkait; kewajiban reason tetap mengikuti keputusan Owner eksplisit dan tidak digeneralisasi ke semua tindakan. |

### 2.2 Kontrak Phase 1 terkait

| Kontrak inventaris | Ringkasan yang relevan dengan P0-A |
|---|---|
| **DC-12** (`PHASE_1_DOMAIN_CONTRACT_INVENTORY.md` §3.2) | Platform outbox/event envelope & relay; provider Platform → seluruh domain produsen dan consumer/relay; interaksi S (penulisan outbox dalam transaksi domain) + A (delivery at-least-once); payload minimal tanpa PII; katalog/versioning event final per domain dan DLQ/replay teknis masih perlu keputusan/evidence. |
| **DC-11** (§3.2) | Governance & Audit (AuditPort) → seluruh domain + Admin/Governance query; audit append-only transaksional; actor, action, affected object, timestamp, reason bila relevan; larangan password/token/NIK asli/nomor rekening lengkap; konsolidasi `LogTx`/`LogSafe` ke AuditPort masih **REKOMENDASI**; skema/immutability/retensi audit belum ditetapkan. |
| **DC-03, DC-22, DC-33, DC-36, DC-41, DC-49** (terkait) | Consumer/event notification, KYC/bank/withdrawal lifecycle, worker background. P0-A menyediakan fondasi transport/envelope dan audit; katalog event per domain tetap mengikuti kontrak masing-masing dan tidak disusun lengkap di sini. |
| **DC-13, DC-15, DC-16** (terkait) | Config/feature gate, object storage/evidence, idempotency guard. P0-A tidak menggantikan kontrak tersebut; event/audit harus menghormati masking/minimisasi dan idempotensi. |
| **DC-04** (terkait) | `SystemCallerID`/identitas layanan internal. P0-A menyebut batas audit/replay untuk actor internal tanpa menetapkan desain final identitas layanan. |

### 2.3 Prinsip target architecture yang dirujuk

- **AP-04** — local transaction integrity + transactional outbox: state domain dan event ditulis dalam transaksi lokal yang sama; error outbox tidak boleh diabaikan; integrasi eksternal di luar transaksi DB (**REKOMENDASI** yang tercantum sebagai prinsip arsitektur target; status `TARGET_ARCHITECTURE.md` mengikuti header dokumen).
- **AP-07** — worker adalah delivery mechanism, bukan domain authority; handler memanggil application service owning domain; internal retry/worker/reconciliation tidak membuat notifikasi user.
- **AP-10** — observability dan audit adalah architecture feature; audit transaksional via AuditPort, tanpa PII/secret; outbox/DLQ/worker liveness dapat ditelusuri.
- **TARGET_ARCHITECTURE.md §9.2, §10.3, §13.1** — aturan transaksi, event envelope/versioning, at-least-once + idempotent consumer, DLQ/replay, payload minimization, dan audit/retensi.

Prinsip AP-04, AP-07, dan AP-10 di atas adalah rancangan arsitektur target, bukan keputusan bisnis Owner; kewajiban yang sudah mengikat tetap bersumber dari keputusan Owner `B-01`–`B-20`.

---

## 3. Kondisi Implementasi Saat Ini

> Bagian ini adalah **FAKTA** statis pada repository (HEAD lokal `3e8465df737ca781a51d3609250ca39cd1f97ba2`; perubahan sejak baseline audit backend `3c12aeefb4cee408a65d28eff5f64aa173267f01` hanya pada `apps/web/*`, sehingga temuan source backend tetap berlaku; tidak ada build/test/runtime/database yang dijalankan). Perilaku runtime/live tetap **UNVERIFIED**.

### 3.1 Outbox dan Event Envelope saat ini

#### 3.1.1 Skema database dan status

| Fakta | Bukti path/simbol |
|---|---|
| Tabel `public.outbox` memiliki kolom `id`, `aggregate_type`, `aggregate_id`, `event_type`, `payload` (jsonb), `status` (enum `outbox_status_enum`), `retry_count`, `next_attempt_at`, `idempotency_key`, `created_at`, `updated_at`, `last_error`, `dead_letter_at`. | `backend/migrations/000001_canonical_schema.up.sql` (`CREATE TABLE public.outbox`, ±baris 1409–1424) |
| Enum status: `pending`, `processing`, `succeeded`, `failed`, `dead_letter`. | `backend/migrations/000001_canonical_schema.up.sql` (`outbox_status_enum`, ±baris 171–176) |
| `outbox.idempotency_key` memiliki UNIQUE constraint `outbox_idempotency_key_key`; `outbox_archive` juga memiliki unique `idempotency_key`. | `000001_canonical_schema.up.sql` (±baris 2559–2566) |
| Index: `idx_outbox_status` pada `(status, next_attempt_at)` WHERE status pending/processing; `idx_outbox_dead_letter_at` pada `dead_letter_at` WHERE status dead_letter. | `000001_canonical_schema.up.sql` (±baris 2889–2890) |
| `outbox_archive` menyimpan kolom event + `archived_at`, `last_error`, `dead_letter_at`; arsip menggunakan DELETE…RETURNING + INSERT atomik dalam satu transaksi. | `000001_canonical_schema.up.sql` (±baris 1425–1440); `backend/internal/platform/outbox/infrastructure/repository/outbox_archive_repository.go` (`ArchiveBatch`, `MoveToArchive`) |
| Tidak ada kolom/envelope untuk `event_version`, `occurred_at`, `correlation_id`, `causation_id`, `producer/source`, atau schema version pada tabel `outbox`/`outbox_archive` di baseline source. Waktu yang tersedia adalah `created_at`/`updated_at` operasional outbox. | `000001_canonical_schema.up.sql`; `backend/internal/platform/outbox/infrastructure/db/models/outbox_message.go` |

#### 3.1.2 Model/domain event dan repository

| Fakta | Bukti path/simbol |
|---|---|
| Struct event in-memory `platform/event.OutboxEvent` hanya memiliki `ID`, `AggregateType`, `AggregateID`, `EventType`, `Payload []byte`. Tidak ada field versi, waktu kejadian, correlation/causation, atau producer. | `backend/internal/platform/event/outbox_event.go` (`type OutboxEvent`) |
| Model repository `OutboxMessageDB`/`repository.Event` memiliki `ID`, `AggregateType`, `AggregateID`, `EventType`, `Payload`, `Status`, `RetryCount`, `NextAttemptAt`, `CreatedAt`, `UpdatedAt`; versi operator view menambah `IdempotencyKey`, `LastError`, `DeadLetterAt`. | `backend/internal/platform/outbox/infrastructure/db/models/outbox_message.go`; `backend/internal/platform/outbox/infrastructure/repository/outbox_repository.go` (`type Event`, `type OutboxEventState`) |
| Producer menulis event dalam transaksi domain melalui `OutboxRepository.InsertEvent`, `InsertEventWithSuffix`, atau `InsertTx`. `InsertEvent` membentuk idempotency key `<eventType>.<entityID>`; `InsertEventWithSuffix` membentuk `<eventType>.<entityID>.<suffix>`; `InsertTx` membentuk `<eventType>.<idempotencyKey>` dan memakai `aggregate_id = uuid.Nil` dengan payload JSON hasil `json.Marshal`. | `outbox_repository.go` (`InsertEvent` ±baris 110–120, `InsertEventWithSuffix` ±132–141, `InsertTx` ±202–257) |
| Semua insert memakai `ON CONFLICT (idempotency_key) DO NOTHING`; duplikat idempotency key di-swallow sebagai no-op. `aggregate_type` diturunkan dari prefix `event_type` (prefix sebelum dot pertama pada `InsertEvent`; prefix sebelum dot terakhir pada `InsertTx`). | `outbox_repository.go` (`insertEventKeyed`, `InsertTx`) |
| Repository menyediakan `FetchPendingBatch` dengan `FOR UPDATE SKIP LOCKED`, filter status pending/failed dan `next_attempt_at <= NOW()`, serta `EventOwnershipScope` (`All`/`Include`/`Exclude`) untuk pembatasan event type per consumer. | `outbox_repository.go` (`FetchPendingBatch`, `EventOwnershipScope.validate`) |
| Status transition tersedia: `MarkProcessing` (pending/failed → processing), `MarkSucceeded`, `MarkFailedWithRetry`, `MoveToDeadLetter`, `ResetStuckEvents`, `ReplayDeadLetter`; dead-letter listing tidak mengembalikan payload (`OutboxEventState`). | `outbox_repository.go` |
| Konstanta nama event terpusat sebagian di `internal/platform/events/events.go`; masih banyak event type berupa string langsung di domain/worker (mis. `withdrawal.requested` di `withdraw_service.go`, `support.ticket.created` di `support_service.go`, event realtime di worker/chat). | `backend/internal/platform/events/events.go`; `backend/internal/finance/application/withdraw_service.go`; `backend/internal/governance/support/application/support_service.go`; hasil pencarian kode |
| Beberapa producer mengabaikan error insert outbox: `_ = s.outboxRepo.InsertEvent(...)` pada `withdrawal.requested`/`withdrawal.approved`/`withdrawal.rejected` dan `_ = s.outboxRepo.InsertEvent(...)` pada verification submitted. Sebaliknya `withdrawal.completed` dan beberapa service lain memeriksa error. | `backend/internal/finance/application/withdraw_service.go` (±baris 458, 648, 765, 888); `backend/internal/governance/verification/application/verification_document_service.go` (line 292) |
| `InsertEvent`/`InsertTx` menerima payload bebas (JSON-serializable/[]byte) tanpa schema validation atau redaction otomatis di repository. | `outbox_repository.go`; `outbox_message.go` |

#### 3.1.3 Worker, dispatcher, registry, retry/DLQ/replay/archival

| Fakta | Bukti path/simbol |
|---|---|
| `OutboxWorker` dikonfigurasi default: poll interval 250 ms, batch bisnis 100, lane realtime 25, max attempts 20, backoff dasar 1 detik, max backoff 1 jam, processing timeout 5 menit, stuck-event check interval 1 menit. `OUTBOX_MAX_ATTEMPTS` dapat menimpa max attempts di `serverboot/dependencies.go`. | `backend/internal/worker/outbox_worker.go` (`DefaultOutboxPollInterval`, `DefaultOutboxBatchSize`, `DefaultRealtimeLaneBatchSize`, `MaxOutboxAttempts`, `OutboxBaseBackoff`, `OutboxMaxBackoff`, `DefaultProcessingTimeout`, `DefaultStuckEventCheckInterval`, `DefaultOutboxWorkerConfig`) |
| Worker dijalankan dan di-wire di composition root `serverboot/dependencies.go` (konstruksi `worker.NewOutboxWorker`, registrasi handler, `addWorkerLifecycle`/`Start`). | `backend/internal/serverboot/dependencies.go` (±baris 1320–1360 dan seterusnya) |
| Worker memproses dua lane per tick: realtime (`realtime.DeliveredEventTypes`) lebih dulu, lalu business (`Exclude` realtime); setiap event diproses melalui `processSingleEvent` dalam transaksi sendiri (`db.WithTx`). Di dalam transaksi: `MarkProcessing`, `dispatcher.DispatchWithResult`, lalu `MarkSucceeded` atau `handleFailureInTx`. | `outbox_worker.go` (`processOutboxBatch`, `processLane`, `processSingleEvent`, `processEventInTx`) |
| Handler dieksekusi **di dalam transaksi** `processEventInTx`; error handler ditangani sebagai `failed` dengan retry atau `dead_letter`, sedangkan error infrastruktur transaksi membuat rollback dan status baris tidak berubah. | `outbox_worker.go` (`processEventInTx`, `handleFailureInTx`) |
| Retry memakai exponential backoff `base * 2^(attempt-1)` cap `maxBackoff`; setelah `newRetryCount >= maxAttempts`, event dipindah ke `dead_letter` dengan `last_error` dan `dead_letter_at`; event stuck di `processing` di-reset ke `pending` dan `retry_count` dinaikkan oleh `ResetStuckEvents`. | `outbox_worker.go` (`handleFailureInTx`, `calculateBackoff`, `recoverStuckEvents`); `outbox_repository.go` (`ResetStuckEvents`) |
| Dispatcher berbasis registry `map[string]EventHandler`; `Register` menolak duplikasi dengan panic; `RegisterFanout` menjalankan beberapa handler berurutan dan jika satu gagal, retry mengulang seluruh handler (handler wajib idempoten). `EventHandler` adalah `Handle(ctx, platformevent.OutboxEvent) error`. | `outbox_worker.go` (`OutboxDispatcher.Register`, `RegisterFanout`, `fanoutHandler.Handle`, `EventHandler`, `DispatchWithResult`) |
| Event tanpa handler: jika terdaftar di `AcknowledgedNoHandlerEvents` (kelas audit_only/future_hook/handler_unregistered/disabled_gate) dianggap sukses `no_handler`; jika tidak terdaftar, dispatcher mengembalikan error yang masuk jalur retry → dead_letter. Registry guard test membaca allowlist ini, tetapi test tidak dijalankan pada tugas ini. | `backend/internal/worker/outbox_event_registry.go` (`AcknowledgedNoHandlerEvents`, `NoHandlerClass`); `outbox_worker.go` (`DispatchWithResult`) |
| `SetupDefaultHandlers` mendaftarkan handler no-op untuk `payment.completed`/`payment.expired`/`payment.failed` dan `user.created`/`user.role_changed` (log-only). | `outbox_worker.go` (`PaymentEventHandler`, `UserEventHandler`, `SetupDefaultHandlers`) |
| Dead-letter replay: `AdminReplayService.ReplayDeadLetter` mengunci baris `FOR UPDATE`, memeriksa status `dead_letter`, me-reset ke `pending` tanpa mengubah ID/payload/idempotency key (retry_count reset 0), dan menulis audit `admin_outbox_dead_letter_replayed` via `LogTx` dalam transaksi yang sama. Listing/replay route `/api/v1/admin/outbox/dead-letters` dengan capability `governance.outbox.replay`; listing mengecualikan payload. | `backend/internal/platform/outbox/application/admin_replay.go`; `backend/cmd/core_server/routes_core.go` (±baris 1041–1047); `outbox_repository.go` (`ListDeadLetters`, `GetEventForReplay`, `ReplayDeadLetter`) |
| Archival worker: `OutboxArchivalWorker` mengarsipkan hanya event `succeeded` yang lebih tua dari retention (default 30 hari; `Outbox.RetentionDays`/`OUTBOX_RETENTION_DAYS`), `ArchiveBatch` atomik dalam satu transaksi, dan hanya tabel arsip yang menyimpan payload. | `backend/internal/worker/outbox_archival_worker.go` (`DefaultRetentionDays = 30`, `Process`, `OutboxArchiveConfig`); `backend/internal/config/config.go` (`OutboxConfig`, `OUTBOX_RETENTION_DAYS`); `outbox_archive_repository.go` (`ArchiveBatch`) |
| Fakta provider tidak terverifikasi: aktivasi/konfigurasi runtime worker, isi outbox live, coverage event/registry, DLQ/retry aktual adalah **UNVERIFIED** (`Q-07`/`U-07` pada Phase 0.3); tidak ada test yang dijalankan di sini. | Phase 0.3 §9 (`Q-07`/`U-07`); task ini hanya pemeriksaan statis |

#### 3.1.4 Kesenjangan implementasi saat ini terhadap target (ringkas)

- **Envelope belum lengkap:** tidak ada field/dukungan eksplisit untuk versi event, waktu kejadian domain, correlation/causation, producer/source, atau schema version di source saat ini (**FAKTA**); target architecture memerlukan versioning, occurred_at, correlation/causation bila diperlukan, payload minimum, dan idempotensi (**REKOMENDASI**).
- **Error outbox belum seragam:** beberapa producer masih mengabaikan error insert (`_ =`) (**FAKTA**), bertentangan dengan target atomicity/outbox error tidak boleh diabaikan (**REKOMENDASI/AP-04**).
- **Tidak ada registry runtime penuh/validasi schema terpusat:** daftar `AcknowledgedNoHandlerEvents` + test adalah guard no-handler; konstanta event hanya sebagian di `platform/events`; belum ditemukan validator envelope/payload runtime yang memeriksa versi/schema/redaction (**FAKTA**).
- **Consumer idempotency bersifat tanggung jawab handler/domain:** tidak ditemukan inbox/offset consumer terpusat di package outbox; handler harus idempoten, dan fanout mengulang semua handler saat salah satu gagal (**FAKTA**); kontrak dedup/offset lintas consumer masih perlu ditetapkan (**OPEN/REKOMENDASI**).
- **Handler dijalankan dalam transaksi worker:** sumber saat ini memanggil handler di dalam `processEventInTx` (**FAKTA**); apakah efek eksternal harus dipisahkan dari transaksi dan bagaimana ack/state consumer dibuat atomik adalah keputusan desain teknis (**OPEN/REKOMENDASI**).
- **Observability/DLQ/archival ada secara kode:** metric hooks, alert rule outbox stuck/DLQ spike, route replay, dan archival worker tersedia di source (**FAKTA**), tetapi perilaku runtime, konfigurasi aktif, dan test **UNVERIFIED**.

### 3.2 AuditPort dan mekanisme audit saat ini

#### 3.2.1 `AdminAuditLogger` (`admin_audit_logs`)

| Fakta | Bukti path/simbol |
|---|---|
| Interface `AdminAuditLogger` memiliki tiga metode: `Log` (mengembalikan error), `LogSafe` (best-effort, mengabaikan error), `LogTx` (menulis dalam transaksi; error memicu rollback pemanggil). | `backend/internal/audit/admin_audit_logger.go` (`type AdminAuditLogger`, `Log`, `LogSafe`, `LogTx`) |
| Implementasi `AdminAuditLoggerDB` menulis ke tabel `admin_audit_logs` dengan kolom `actor_id`, `action_type`, `target_type`, `target_id`, `metadata` (jsonb); timestamp memakai default DB `created_at`. Tidak ada kolom `reason` terpisah; reason harus diletakkan dalam metadata oleh pemanggil. | `admin_audit_logger.go` (`AdminAuditLoggerDB.Log`, `LogTx`); `backend/migrations/000001_canonical_schema.up.sql` (`CREATE TABLE public.admin_audit_logs`, ±baris 643–651) |
| `Log`/`LogTx` melewati pencatatan jika `actorID == SystemCallerID` (`SystemCallerID = 00000000-0000-0000-0000-000000000001`) dan mengembalikan `nil` tanpa menulis audit. | `admin_audit_logger.go` (`SystemCallerID`, `IsSystemCaller`, `Log`, `LogTx`) |
| `LogSafe` memanggil `Log` lalu mengabaikan error. Berbagai handler admin memakai `LogSafe` (mis. withdrawal admin handler, support handler, moderation warning/report/appeal handler) sehingga audit bersifat best-effort; beberapa service memakai `LogTx` (mis. `VerificationService`, `BankAccountService`, `WithdrawService` approval/reject/completed, `AdminReplayService`, `RoleCheckerDB`). | hasil pencarian penggunaan `LogSafe`/`LogTx`; `backend/internal/finance/delivery/http/admin_payout_handler.go`; `backend/internal/governance/support/delivery/http/support_handler.go`; `backend/internal/governance/verification/application/verification_service.go`; `bank_account_service.go`; `withdraw_service.go`; `admin_replay.go`; `identity/auth/role_checker_db.go` |
| Metadata diserialisasi `json.Marshal`; jika serialisasi gagal, `metadataJSON` menjadi `nil` dan operasi tetap dilanjutkan. Tidak ditemukan validator/redactor field terlarang (password/token/NIK asli/nomor rekening lengkap) di logger ini. | `admin_audit_logger.go` (`Log`, `LogTx`) |
| `admin_audit_logs` di baseline hanya memiliki primary key + index (`idx_admin_audit_logs_action_type`, `actor_id`, `created_at`, `target_type,target_id`); tidak ditemukan trigger immutable seperti pada `audit_events`. | `000001_canonical_schema.up.sql` (±baris 2419–2420, 2750–2753, 3074) |
| Query audit admin: `GET /api/v1/admin/audit-logs` capability `governance.audit.read` → `AdminHandler.GetAuditLogs` → `AdminService.ListAuditLogs` → `AdminRepositoryImpl.ListAuditLogs` membaca `admin_audit_logs`; handler menulis audit `admin_audit_logs_viewed` via `LogSafe`. | `backend/internal/platform/admin/delivery/http/admin_handler.go` (`GetAuditLogs`); `backend/internal/platform/admin/application/admin_service.go` (`ListAuditLogs`); `backend/internal/platform/admin/infrastructure/repository/admin_repository_impl.go` (`ListAuditLogs`); `backend/cmd/core_server/routes_core.go` (±baris 994–996) |

#### 3.2.2 `AuditService` (`audit_events`)

| Fakta | Bukti path/simbol |
|---|---|
| `AuditService` menulis `audit_events` melalui `AuditEventRepository.Emit`; tabel memiliki `id`, `event_type`, `entity_type`, `entity_id`, `actor_type`, `actor_id`, `payload_json`, `created_at`. | `backend/internal/governance/audit/application/audit_service.go`; `backend/internal/governance/audit/repository/audit_event_repository.go` (`Emit`); `000001_canonical_schema.up.sql` (`CREATE TABLE public.audit_events`, ±baris 710–719) |
| `AuditService.Emit` (dan convenience `EmitUser`, `EmitSystem`, `EmitAdmin`, `EmitWorker`) menelan error: error hanya di-log, tidak dikembalikan ke pemanggil. `GovernanceDecisionCreated` adalah pengecualian yang mengembalikan error agar pemanggil dapat rollback transaksi (mandatory governance audit). | `audit_service.go` (`Emit`, `emitWithTx`, `logError`, `GovernanceDecisionCreated`) |
| Actor type entity: `user`, `admin`, `system`, `worker`, `api`; `AuditService.Emit` mencoba me-resolve `actor_name` dari `user_profiles.username` dan menyimpannya dalam `payload_json` pada saat event. | `backend/internal/governance/audit/entity/audit_event.go` (`ActorType`, `NewAuditEvent`); `audit_service.go` (`resolveActorName`) |
| `audit_events` memiliki trigger `trg_audit_events_immutable` (`BEFORE DELETE OR UPDATE`) yang memanggil `prevent_audit_events_mutation` dan melempar exception; baseline juga memiliki FK `actor_id → users(id) ON DELETE SET NULL`. | `000001_canonical_schema.up.sql` (`prevent_audit_events_mutation` ±baris 452–464, `trg_audit_events_immutable` ±baris 3074, FK ±baris 3107–3108) |
| Query audit event tersedia (`GetByEntity`, `GetByActor`, `GetByEventType`, `GetByEntityIDs`, `GetAuditTrailForEntity`) dan route audit case governance `/api/v1/admin/governance/cases/:id/audit`. | `audit_service.go` (bagian QUERY METHODS); `backend/cmd/core_server/routes_core.go` (±baris 896–899) |
| Seperti `admin_audit_logs`, `AuditService` menerima payload bebas; tidak ditemukan validator/redactor field sensitif terlarang di service/logger. | `audit_service.go`; `audit_event_repository.go` |

#### 3.2.3 `payout_whitelist_audit_logs` (log terpisah)

| Fakta | Bukti path/simbol |
|---|---|
| Terdapat tabel terpisah `payout_whitelist_audit_logs` (`seller_id`, `action`, `actor_id`, `reason`, `source`, `metadata`, `created_at`). | `000001_canonical_schema.up.sql` (±baris 1524–1533) |
| `WhitelistAuditRepository` bersifat append-only (hanya `Append`/`List`/`ListBySeller`, tanpa update/delete); `Append` fail-closed mengembalikan error DB; list memakai keyset pagination. | `backend/internal/finance/infrastructure/repository/whitelist_audit_repository.go` (`WhitelistAuditRepository`, `WhitelistAuditRecord`, `Append`, `ListBySeller`) |

#### 3.2.4 Ringkasan kesenjangan audit saat ini

- **Tiga jalur/penyimpanan audit:** `admin_audit_logs` (logger admin), `audit_events` (AuditService governance), `payout_whitelist_audit_logs` (whitelist payout), ditambah outbox/log aplikasi (**FAKTA**); belum ada satu kontrak `AuditPort` lintas-domain yang menyatukan semantik.
- **Failure semantics tidak seragam:** `AdminAuditLogger.LogSafe` best-effort, `AuditService.Emit` menelan error, `GovernanceDecisionCreated`/`LogTx`/whitelist append fail-closed (**FAKTA**).
- **Immutability tidak seragam:** `audit_events` memiliki trigger immutable, sedangkan `admin_audit_logs` tidak memiliki trigger immutable di baseline (**FAKTA**).
- **Field minimum belum seragam:** `admin_audit_logs` memiliki actor/action/target/timestamp/metadata tetapi tidak ada kolom `reason` khusus; `audit_events` memakai `event_type`/`entity_type`/`entity_id`/`actor_type`/`actor_id`/`payload_json`/`created_at`; audit whitelist memiliki `reason`/`source` terpisah (**FAKTA**).
- **Tidak ada validasi/redaksi sensitif bawaan di logger/service audit yang diperiksa:** metadata/payload dapat berisi apa saja jika pemanggil salah; larangan `B-13`/`B-14` harus ditegakkan kontrak dan validasi (**FAKTA** atas kode; **REKOMENDASI** untuk target).
- **`SystemCallerID` di-skip tanpa audit di AdminAuditLogger**, sementara `B-20` melarang bypass security dan menuntut operasi internal sah dibatasi/teraudit; pemetaan tindakan sistem mana yang perlu audit resmi masih **OPEN**.
- **Live/runtime:** perilaku audit live, kelengkapan trail, dan test `Q-07`/`Q-11`/`U-07` tetap **UNVERIFIED**.

---

## 4. Spesifikasi Kontrak Target Outbox/Event Envelope (DC-12)

> **Status bagian:** **REKOMENDASI** kontrak target. Keputusan Owner yang relevan (`B-03`, `B-09`, `B-10`, `B-13`, `B-14`, `B-16`, `B-19`, `B-20`, dll.) mengikat; detail field/versioning/envelope di bawah adalah usulan teknis untuk review, bukan aturan bisnis baru dan bukan persetujuan implementasi.

### 4.1 Identitas dan arah kontrak

- **Nama kontrak:** DC-12 — Outbox Reliable Event Envelope & Delivery Contract.
- **Provider:** Platform (infrastruktur outbox, envelope, registry/validator, relay/worker runtime). **Bukan pemilik aturan bisnis event**; event type/domain content dimiliki domain produsen.
- **Producer:** domain owning yang mengubah state dan menulis event melalui outbox port dalam transaksi lokal domainnya.
- **Consumer/dispatcher:** `Background Processing` (relay/worker runtime) dan handler/consumer domain yang terdaftar atas event type; consumer tidak boleh membaca/menulis tabel domain lain secara langsung.
- **Tidak termasuk kontrak ini:** daftar final seluruh event type bisnis; event type per domain tetap menjadi katalog domain yang disusun bertahap setelah audit/desain domain owning.

### 4.2 Envelope event konseptual

Setiap event outbox yang dipublikasikan harus memiliki **envelope** yang setara secara semantik dengan field berikut. Nama field final/penyimpanan kolom adalah **OPEN** untuk desain teknis, tetapi makna berikut wajib ada:

| Elemen envelope | Semantik yang diusulkan (**REKOMENDASI**) | Aturan wajib |
|---|---|---|
| **Event ID** | Identitas unik event (UUID/ID unik global), stabil sepanjang seluruh retry, replay, dan archival. | Tidak berubah saat retry/replay; berbeda untuk event bisnis yang berbeda; tidak memakai ulang ID event lama untuk event baru. |
| **Event type** | Nama kanonik bertipe/dot-namespace yang menunjukkan jenis kejadian dan domain produsen (contoh format yang ada: `withdrawal.requested`, `seller.verification.approved`). | Terdaftar di registry event; dimiliki domain produsen; consumer tidak mengubah makna; nama final katalog ditetapkan per domain. |
| **Event version** | Versi kontrak/schema payload event (mis. `v1`). | Wajib untuk perubahan schema; perubahan backward-compatible harus dapat dikonsumsi consumer lama; breaking change memerlukan versi baru atau event type baru sesuai kebijakan registry (**OPEN** detail kapan versi dinaikkan). |
| **Producer/source** | Identitas domain/layanan yang menghasilkan event (dapat diturunkan dari namespace + metadata tervalidasi). | Tidak boleh dimanipulasi consumer; menjadi atribusi kepemilikan event; field eksplisit atau turunan yang tervalidasi (**OPEN** bentuk final). |
| **Aggregate type & aggregate ID** | Jenis dan identitas agregat/objek domain yang menjadi sumber event. | Harus bermakna untuk event agregat; penanganan event non-agregat/broadcast (saat ini `InsertTx` memakai `uuid.Nil` dan payload) harus ditetapkan (**OPEN**), bukan mengandalkan `uuid.Nil` tanpa semantik. |
| **Occurred at** | Waktu kejadian bisnis di domain produsen (bukan sekadar waktu insert outbox). | Harus dibedakan dari waktu penyimpanan/relay; timestamp memakai UTC/timezone konsisten; clock source dan presisi ditetapkan. |
| **Recorded/created at** | Waktu baris outbox dibuat/disimpan infrastruktur. | Dipakai observability/retensi/arsip; tidak boleh dianggap waktu kejadian bisnis jika berbeda. |
| **Payload** | Data minimum yang dibutuhkan consumer untuk bereaksi/merujuk; JSON terstruktur sesuai schema event. | Berisi ID/referensi/status yang diperlukan; **tidak** memuat password, token, NIK asli, nomor rekening lengkap, evidence KYC, secret, atau PII berlebih; detail sensitif diambil lewat query contract terotorisasi dengan ID referensi. |
| **Idempotency/dedup key producer** | Kunci unik tingkat penyimpanan outbox untuk mencegah duplikasi event akibat retry di transaksi/operasi yang sama. | Unik di outbox; duplikat insert dengan key sama adalah no-op yang aman dan tidak boleh membatalkan transaksi; event bisnis berbeda mendapat key berbeda; suffix/varian untuk event yang sah berulang pada agregat sama (seperti pola `InsertEventWithSuffix` saat ini) harus dirancang eksplisit. |
| **Correlation ID (opsional/terukur)** | ID korelasi alur request/process manager untuk observability dan penelusuran lintas event/command. | **REKOMENDASI:** nullable/opsional bila belum tersedia di producer; tidak boleh diisi dengan PII; tidak mengubah aturan bisnis; kebutuhan wajib/tidaknya ditetapkan di review teknis. |
| **Causation ID (opsional/terukur)** | ID event/command yang menyebabkan event ini, untuk penelusuran rantai sebab-akibat. | **REKOMENDASI:** nullable; bila diisi harus merujuk ID yang valid; bukan pengganti idempotensi consumer; detail retensi/traceability **OPEN**. |
| **Metadata envelope (minimum)** | Metadata teknis non-bisnis (mis. schema version, correlation/causation, trace/request ID, retry/attempt hanya sebagai state outbox bukan payload event). | Status/retry/error operator tidak menjadi bagian payload bisnis; payload immutable setelah outbox tersimpan; metadata tidak memuat secret/PII. |

**Catatan fakta vs target:** Implementasi saat ini hanya memiliki subset (`ID`, `AggregateType`, `AggregateID`, `EventType`, `Payload`, plus `created_at`/status outbox di DB). Field `event_version`, `occurred_at`, `producer/source`, `correlation_id`, dan `causation_id` **belum ada dukungan eksplisit di source saat ini** dan ditandai **REKOMENDASI/OPEN** untuk desain migrasi berikutnya; dokumen ini tidak mengklaim field tersebut sudah diimplementasikan.

### 4.3 Kontrak operasi producer → outbox

1. **Satu transaksi lokal domain:** perubahan state domain dan penulisan event outbox dilakukan dalam transaksi PostgreSQL yang sama. Jika insert outbox gagal, command domain harus gagal/rollback — tidak boleh ada pola `_ = InsertEvent` (**REKOMENDASI**, konsisten AP-04 dan `B-19`).
2. **Port tulis minimum:** producer menyediakan/memanggil operasi konseptual `Append/InsertEvent` dengan: event type terdaftar, aggregate/reference, event version, occurred_at, payload tervalidasi, idempotency key; tidak perlu mengetahui detail tabel/worker.
3. **Idempotensi producer:** key deterministik per efek bisnis; insert kedua dengan key sama adalah no-op dan bukan error transaksi; producer tidak boleh mengandalkan `uuid.Nil` atau string bebas tanpa aturan yang dapat dipertanggungjawabkan.
4. **Payload ownership:** domain produsen bertanggung jawab atas isi payload, skema, dan minimisasi data; infrastruktur outbox menyediakan validasi/redaksi defensif dan menolak payload yang melanggar aturan sensitif (**REKOMENDASI**).
5. **Tidak ada publish langsung di luar outbox:** domain tidak boleh memanggil worker/broker/WebSocket/FCM langsung untuk efek lintas-domain yang wajib andal; efek dilakukan consumer/port terkait setelah event tersimpan (**REKOMENDASI**, mengikuti boundary target).

### 4.4 Jaminan penyimpanan, publikasi, konsumsi, retry, dan kegagalan

#### 4.4.1 Jaminan inti

- **Durability/atomicity:** event tersimpan durable hanya jika transaksi domain commit; rollback domain membatalkan event; error outbox membatalkan/ menggagalkan command (fail-closed) (**REKOMENDASI**).
- **At-least-once delivery:** event dapat dikirim/diproses lebih dari sekali (crash, retry, replay, fanout); **tidak ada klaim exactly-once**.
- **Event ID stabil:** retry/replay mempertahankan event ID, payload, dan idempotency key; replay operator tidak membuat event baru.
- **Immutability payload:** setelah outbox tersimpan, payload/event type/ID tidak diubah oleh worker; perubahan status/retry/error hanya pada metadata operasional outbox.
- **Claim concurrency:** worker boleh konkuren; klaim baris harus mencegah dua worker memproses event yang sama secara bersamaan (pola `FOR UPDATE SKIP LOCKED` + CAS status yang ada dapat dipertahankan/dievaluasi) tanpa menjanjikan urutan global.
- **Ordering:** **tidak ada jaminan urutan global**; urutan per agregat juga tidak dijamin oleh desain polling/lane/retry saat ini. Consumer harus toleran terhadap event duplikat/terlambat/out-of-order, atau kebutuhan urutan per agregat harus dirancang eksplisit (**OPEN/REKOMENDASI**).

#### 4.4.2 Siklus status dan retry (konseptual)

Status minimum yang perlu dipertahankan konsisten dengan kebutuhan operasional: `pending`, `processing`, `succeeded`, `failed` (retryable), `dead_letter` (**REKOMENDASI**, selaras dengan implementasi saat ini). Aturan:

1. Event baru tersimpan `pending` dengan jadwal percobaan tersedia.
2. Worker mengklaim secara atomik; hanya satu pemilik aktif per event; status `processing`.
3. Handler sukses → `succeeded`; handler gagal sementara → `failed` dengan jadwal retry/backoff; setelah batas percobaan → `dead_letter` dengan error terakhir yang aman (tidak memuat secret/PII).
4. Event macet di `processing` melewati batas waktu → dipulihkan ke antrean dengan pencatatan percobaan; tidak boleh hilang diam-diam.
5. Event tanpa handler terdaftar harus gagal menuju retry/DLQ kecuali secara eksplisit dinyatakan no-handler yang disengaja melalui registry allowlist; allowlist tidak boleh menjadi jalan pintas menelan event baru secara diam-diam (**REKOMENDASI**, mempertahankan semangat registry test saat ini).
6. Dead-letter hanya dipulihkan melalui operator/command berotorisasi + capability, mengubah status ke `pending` dengan ID/payload/idempotency key yang sama, dan menulis audit transaksional (**REKOMENDASI**, selaras dengan `AdminReplayService` saat ini).
7. Archival hanya untuk event `succeeded` yang melewati retensi; arsip tidak boleh menghapus event yang belum selesai/dead-letter tanpa kebijakan eksplisit (**REKOMENDASI**). Angka retensi/archival adalah keputusan teknis/operasional, bukan aturan bisnis Owner; nilai default source saat ini (30 hari) adalah **FAKTA implementasi**, bukan keputusan Owner.

#### 4.4.3 Batas eksekusi handler dan transaksi

- Kontrak wajib menyatakan handler **harus idempoten** karena at-least-once dan fanout retry dapat memanggil ulang handler/effect yang sama.
- **FAKTA:** worker saat ini menjalankan handler di dalam transaksi DB yang sama dengan perubahan status outbox (`processEventInTx`). **REKOMENDASI/OPEN:** target harus menghindari panggilan jaringan/efek eksternal di dalam transaksi DB, dan memisahkan/mengelola ack outbox vs transaksi state consumer secara aman; pilihan pola (handler tx terpisah + idempotensi, inbox/dedup, atau process manager) adalah keputusan desain teknis yang perlu review, bukan aturan bisnis baru.
- Handler domain memanggil application service owning domain, bukan menulis tabel domain lain langsung (**REKOMENDASI**, konsisten AP-07); worker/runtime bukan authority domain.
- Internal retry/worker/reconciliation tidak boleh membuat notifikasi user (`B-19`); efek notifikasi hanya dihasilkan dari transisi/event yang memang berhak memicu notifikasi.

### 4.5 Registry, versioning, dan validasi event

- Setiap event type wajib terdaftar di registry terpusat yang mencantumkan: nama, pemilik domain produsen, versi schema, status (aktif/deprecated/retired), dan consumer/acknowledgement aturan (**REKOMENDASI**).
- Perubahan schema/versioning mengikuti aturan kompatibilitas: field tambahan yang aman untuk consumer lama vs breaking change yang memerlukan versi baru/event type baru; perubahan event tidak boleh diam-diam mengubah arti field (**REKOMENDASI**).
- Validasi runtime minimal (**REKOMENDASI/OPEN**): event type dikenal, versi didukung, field wajib envelope ada, payload sesuai schema/izin sensitif; validasi ini harus dapat diuji dan tidak menggantikan validasi bisnis domain.
- Registry saat ini hanya sebagian: `platform/events/events.go` memuat konstanta sebagian, `AcknowledgedNoHandlerEvents` memuat allowlist no-handler, dan test registry guard ada tetapi tidak dijalankan pada tugas ini (**FAKTA**). Katalog lengkap event per domain **di luar lingkup** P0-A dan mengikuti kontrak domain masing-masing.

### 4.6 Kontrak baca/operasional (bukan API detail)

- Operator dapat melihat dead-letter **tanpa payload sensitif** (Listing saat ini sudah payload-free: `OutboxEventState`/`DeadLetterEvent`; **FAKTA**), lalu melakukan replay dengan capability dan audit (**REKOMENDASI**, sudah ada pola source).
- Observability minimum: metrik throughput/success/failure/retry/DLQ/stuck, liveness worker, umur event tertua; alert untuk stuck/DLQ; correlation ID untuk penelusuran (**REKOMENDASI**; metric hooks/rule source sudah ada sebagian, runtime **UNVERIFIED**).
- Semua operasi operator/replay wajib melewati otorisasi fail-closed dan tercatat di audit; `SystemCallerID` tidak boleh dipakai untuk melewati security checks (`B-20`).

---

## 5. Spesifikasi Kontrak Target AuditPort (DC-11)

> **Status bagian:** **REKOMENDASI** kontrak target. `B-13` (isi audit, larangan secret/PII), `B-19` (reason penolakan bank + audit), `B-02`/`B-04` (reason + audit records perubahan status KYC), `B-14` (data sensitif/masking/akses), `B-20` (`SystemCallerID`/security), dan `B-16`/`B-07`/`B-05` mengikat. Detail schema/port/transaksi di bawah adalah usulan teknis yang memerlukan review, bukan aturan bisnis baru.

### 5.1 Identitas dan arah kontrak

- **Nama kontrak:** DC-11 — Audit Write & Query Contract (AuditPort).
- **Provider/pemilik infrastruktur audit:** Governance & Audit (audit append-only/AuditPort) sesuai `TARGET_ARCHITECTURE.md`/Phase 1; pemilik data bisnis tetap domain masing-masing.
- **Consumer/pemanggil:** seluruh domain yang melakukan tindakan admin penting, review/otorisasi, akses data sensitif terbatas, atau command domain yang wajib diaudit; Admin/Governance sebagai consumer query audit terotorisasi.
- **Pemisahan dari domain event:** AuditPort mencatat **jejak audit** (actor, action, affected object, timestamp, reason bila relevan, konteks) untuk akuntabilitas; DC-12 mencatat **event domain** untuk integrasi/efek antar-domain. Keduanya tidak boleh dianggap identik atau saling menggantikan tanpa keputusan desain; satu command dapat menulis event domain dan audit jika keduanya diwajibkan, dalam transaksi yang sama (**REKOMENDASI**).
- **Tidak termasuk:** katalog lengkap action audit tiap domain dan kebijakan retensi numerik audit; detail final tetap menjadi pekerjaan desain lanjutan/evidence.

### 5.2 Record audit konseptual

Setiap entri audit yang dicatat melalui AuditPort harus memiliki makna minimum berikut; nama field/kolom final adalah **REKOMENDASI/OPEN** untuk desain teknis:

| Elemen | Semantik | Kewajiban dan batas |
|---|---|---|
| **Audit ID** | Identitas unik entri audit, stabil, append-only. | Tidak diubah/dihapus melalui jalur aplikasi setelah tercatat; retensi mengikuti kebijakan yang belum ditetapkan (`OPEN`) dan tidak boleh mengarang angka; dapat dipakai sebagai referensi korelasi. |
| **Timestamp** | Waktu kejadian audit di server (UTC/timezone konsisten). | Harus akurat; dibedakan dari timestamp event bisnis bila berbeda. |
| **Actor** | Pelaku: user/admin/worker/system/service internal dengan identitas yang dapat ditelusuri (`actor_type` + `actor_id`/identitas layanan eksplisit). | Tidak boleh anonymous untuk tindakan admin penting; `SystemCallerID` tidak boleh menjadi bypass tanpa batas (`B-20`); identitas service internal perlu desain eksplisit (DC-04). |
| **Action** | Kode/aksi audit yang stabil dan terdaftar/terdefinisi domain pemilik tindakan; merepresentasikan tindakan yang dilakukan. | Konsisten dengan aksi domain; bukan teks bebas tanpa makna; katalog action minimum per domain dapat disusun bertahap. |
| **Affected object** | Objek/agregat utama yang terdampak: tipe + ID; bila perlu referensi objek terkait dapat ditambahkan secara terbatas melalui konteks. | Menggunakan ID/referensi, bukan data sensitif mentah; minimal satu target utama yang bermakna. |
| **Reason** | Alasan tindakan bila relevan. **Kewajiban eksplisit Owner:** perubahan status KYC wajib memiliki reason dan audit records (`B-02`/`B-04`); penolakan rekening wajib reason yang aman + audit (`B-19`); mismatch rekening wajib ditolak dengan alasan jelas (`B-05`); audit tindakan admin penting memuat reason bila relevan (`B-13`). Kebutuhan reason wajib untuk perubahan status akun non-KYC, recovery, replay dead-letter, atau aksi admin lain **belum ditetapkan eksplisit sebagai keputusan Owner**; usulan agar reason wajib pada action tersebut ditandai **REKOMENDASI/OPEN** (lihat OQ-P0A-09). | **KEPUTUSAN OWNER:** reason bila relevan (`B-13`); reason + audit penolakan rekening (`B-19`); reason + audit records perubahan status KYC (`B-02`/`B-04`); alasan jelas mismatch rekening (`B-05`). Tidak boleh memuat secret/NIK asli/nomor rekening lengkap; reason teks harus disaring/dikendalikan sesuai batas sensitif. Kewajiban reason tambahan di luar dasar eksplisit tersebut adalah **REKOMENDASI/OPEN**, bukan keputusan Owner. |
| **Context/metadata** | Konteks teknis minimum yang diperlukan: correlation/request ID, sumber delivery, referensi keputusan/approval, versi/aturan yang relevan; boleh `metadata` terstruktur. | Allowlist/minimisasi; **tidak boleh** memuat password, token, NIK asli, nomor rekening lengkap, evidence KYC mentah, secret provider, atau PII berlebih; ukuran dan field ditetapkan di desain teknis. |
| **Outcome/result (opsional)** | Hasil tindakan (mis. berhasil/ditolak/alasan kegagalan aman) bila diperlukan untuk audit trail. | Tidak boleh menggantikan reason; tidak memuat data sensitif; pemakaian field ini **OPEN** sesuai kebutuhan domain. |
| **Source domain** | Domain pemanggil/pemilik tindakan untuk atribusi dan query. | Tidak mengubah plot originasi; membantu pemisahan kewajiban dan konsolidasi audit. |

### 5.3 Operasi AuditPort (semantik, bukan API detail)

1. **Append/record transaksional:**
   - Audit wajib untuk tindakan admin penting/review/akses sensitif harus dicatat melalui AuditPort dalam transaksi yang sama dengan perubahan state domain (atau mekanisme fail-closed setara yang menjamin audit tersimpan bila command commit) (**REKOMENDASI**, mengikuti AP-10 dan untuk menggantikan ketidakseragaman `LogSafe`/`Emit` yang menelan error).
   - Jika pencatatan audit mandatory gagal, command tidak boleh dilaporkan berhasil; transaksi harus rollback/ditolak (**REKOMENDASI**). Pengecualian best-effort hanya boleh untuk aksi non-wajib yang secara eksplisit diizinkan, bukan untuk tindakan admin penting (`B-13`).
   - **FAKTA:** saat ini `AdminAuditLogger` menyediakan `LogTx` (rollback) dan `LogSafe` (best-effort), `AuditService.Emit` menelan error, sedangkan `GovernanceDecisionCreated`/whitelist append fail-closed; konsolidasi perilaku ini adalah target AuditPort.
2. **Idempotensi/retry:** retry command/transaction tidak boleh menghasilkan duplikasi audit yang menyesatkan; kebutuhan idempotency audit (audit ID/command reference/dedup) adalah desain teknis **OPEN**, harus konsisten dengan transaksi command.
3. **Query:**
   - Query audit hanya untuk consumer terotorisasi (capability/role, least privilege) dan akses query audit sendiri teraudit bila diperlukan (**REKOMENDASI**, konsisten `B-13`/`B-14` dan route admin yang ada).
   - Query harus dapat memfilter minimal menurut actor, action, affected object, waktu; dukungan filter lain mengikuti kebutuhan dan tidak boleh mengekspos data terlarang.
   - Hasil query tidak boleh membocorkan secret/PII yang dilarang; field sensitif harus masked/direferensikan dengan ID.
4. **Append-only/immutability:**
   - Audit record tidak boleh di-update/delete melalui jalur aplikasi; target harus memiliki mekanisme perlindungan immutable/append-only yang konsisten untuk seluruh audit resmi (**REKOMENDASI**, mengingat `audit_events` sudah memiliki trigger immutable sedangkan `admin_audit_logs` belum).
   - Replay/archival/retensi audit tidak boleh menghapus jejak yang masih wajib disimpan; periode retensi audit belum ditetapkan Owner dan harus **OPEN** (tidak mengarang angka).
5. **Audit read/akses data sensitif:** akses ke evidence/field sensitif melalui endpoint/command wajib teraudit dengan actor/action/target/timestamp/reason bila relevan; nilai sensitif tidak masuk audit (`B-13`/`B-14`).

### 5.4 Batas data sensitif yang tidak boleh masuk audit

**KEPUTUSAN OWNER `B-13` (mengikat):** audit records **tidak pernah** memuat:

- password,
- token (termasuk access/refresh token/secret),
- NIK asli,
- nomor rekening lengkap.

**Konsekuensi tambahan dari `B-03`/`B-14`/`B-19` (mengikat):**

- Tidak membawa evidence KTP/selfie, NIK terenkripsi/plaintext, nomor rekening penuh/snapshot penuh, atau data provider sensitif mentah ke audit metadata.
- **KEPUTUSAN OWNER `B-19`:** alasan penolakan rekening wajib dicatat bersama audit dan aman; gunakan alasan/kode yang tidak mengandung data terlarang.
- Referensi objek memakai ID/reference (mis. verification ID, bank account ID, withdrawal ID) bukan nilai sensitif; jika masked display diperlukan, harus mengikuti aturan masking yang disetujui dan tidak dijadikan izin akses data asli (**REKOMENDASI**).
- Validator/redactor AuditPort harus menolak atau membersihkan field terlarang; perilaku `Log` saat ini yang hanya men-drop metadata jika JSON gagal tidak cukup sebagai kontrol keamanan (**FAKTA** atas source; **REKOMENDASI** target).
- Akses data asli tetap dibatasi role/business need; AuditPort tidak menjadi jalur samping untuk membaca NIK/nomor rekening penuh (`B-14`).

### 5.5 Perbandingan singkat Audit vs Event (batas konsep)

| Aspek | Outbox/Event Envelope (DC-12) | AuditPort (DC-11) |
|---|---|---|
| Tujuan | Integrasi/efek samping/proyeksi/notifikasi antar-domain yang andal | Akuntabilitas tindakan admin/review/akses sensitif |
| Pemilik isi | Domain produsen event | Domain pemanggil tindakan; infrastruktur Governance & Audit |
| Data minimum | Envelope event + payload minimum tanpa PII/secret | Actor, action, affected object, timestamp, reason bila relevan, konteks aman |
| Konsumsi | Consumer/handler idempoten, at-least-once | Query audit terotorisasi; append-only |
| Kegagalan | Retry/DLQ/replay; producer tx atomik | Mandatory audit harus fail-closed bersama command; query failure tidak mengubah data bisnis |
| Larangan | PII/secret/nomor rekening penuh di payload | Password/token/NIK asli/nomor rekening lengkap; data sensitif lain diminimalkan |
| Retensi | Kebijakan outbox/arsip teknis + evidence runtime | Kebijakan retensi audit **OPEN**; tidak mengarang angka |

---

## 6. Tanggung Jawab dan Batas Antar Komponen

### 6.1 Outbox/Event Envelope

| Komponen | Tanggung jawab | Tidak boleh | Batas/interface |
|---|---|---|---|
| **Domain producer** | Menulis state + event dalam transaksi lokal; menentukan event type/versi/payload minimum; memastikan idempotency key bisnis; gagal/rollback bila outbox insert gagal; mematuhi larangan data sensitif | Menulis event di luar transaksi state; memakai `_ =` untuk mengabaikan error outbox; mempublikasikan langsung ke broker/WebSocket/FCM; mengklaim event milik domain lain; memasukkan secret/PII | Memanggil outbox port/append contract; event type terdaftar |
| **Outbox store/repository** | Menyimpan envelope/payload durable; unique idempotency; status/retry/error; lock claim/CAS; archival atomik; replay hanya dead-letter; tidak mengetahui aturan bisnis | Mengubah payload event setelah tersimpan; menelan insert error; menghapus event non-succeeded tanpa kebijakan; memuat aturan domain | Infrastruktur teknis Platform; tabel/implementasi internal |
| **Outbox dispatcher/worker/relay** | Claim event secara aman/konkuren; memanggil handler terdaftar; mengelola retry/backoff/timeout/stuck recovery/DLQ; mencatat metrik/liveness; tidak memilih handler berdasarkan switch business | Menjadi authority domain; menulis tabel domain langsung; membuat notifikasi user untuk internal retry/worker/reconciliation; memanggil provider eksternal tanpa idempotensi/batas transaksi | Runtime Background Processing; registry handler; event envelope |
| **Consumer/EventHandler domain** | Handler idempoten terhadap event ID/efek; memanggil application service owning domain; menangani duplicate/out-of-order; tidak mengandalkan exactly-once; mematuhi boundary notifikasi `B-19` | Mengubah state domain lain langsung; menciptakan notifikasi user untuk internal retry; menelan error tanpa jejak; menganggap urutan global | Kontrak event type/versi; application service domain owning |
| **Operator/Admin replay** | Melihat dead-letter tanpa payload sensitif; replay hanya event dead-letter dengan capability; audit replay tersimpan; memahami bahwa replay memakai ID/payload asli. Kewajiban reason untuk replay dead-letter belum ditetapkan Owner dan ditandai **REKOMENDASI/OPEN** (OQ-P0A-09) | Replay event non-dead-letter; mengubah payload/key saat replay; bypass capability/audit; memakai `SystemCallerID` untuk melewati security checks | Route/command admin terotorisasi + AuditPort |
| **Background Processing runtime** | Scheduling/polling/lease/liveness/retry runtime; memanggil domain handler; observability | Menyimpan aturan bisnis; menulis tabel bisnis domain | Shared runtime; event handler terdaftar |
| **Identity & Access security context (dengan Audit/Platform, DC-04)** | Menyediakan identitas layanan internal eksplisit/scoped/audited untuk operasi internal (bukan sentinel bypass) | Mengizinkan sentinel/system caller melewati security/audit checks | Kontrak identitas internal; dipakai replay/worker bila relevan |

### 6.2 AuditPort

| Komponen | Tanggung jawab | Tidak boleh | Batas/interface |
|---|---|---|---|
| **Domain pemanggil (admin command/review/access)** | Menyediakan actor valid, action, target, timestamp, reason bila relevan, konteks minimum; memanggil AuditPort pada jalur transaksi yang benar; menolak tindakan bila audit mandatory gagal; tidak meletakkan secret/PII di metadata/reason | Menulis langsung ke tabel audit lintas domain; memakai `LogSafe`/best-effort untuk audit wajib; mengaudit password/token/NIK asli/nomor rekening lengkap; mengubah/menghapus audit | AuditPort write/query contract; application service domain; AuditPort owner |
| **AuditPort/infrastruktur Governance & Audit** | Menyimpan append-only, validasi field minimum/terlarang, masking/redaksi, query terotorisasi, immutability/tamper protection, observability/kegagalan, konsolidasi/migrasi history audit | Menjadi pemilik data bisnis domain; mengubah state domain; mengizinkan query tanpa otorisasi; menghapus audit tanpa kebijakan | Audit store/port; kontrak query; tidak mendefinisikan aturan bisnis review |
| **Admin/Governance query consumer** | Query audit dengan capability/least privilege; menampilkan data aman; mengaudit akses query bila diwajibkan | Membaca/menampilkan secret/PII terlarang; memakai query audit untuk bypass akses data asli | Query contract terotorisasi |
| **Audit caller vs event producer** | Command yang perlu event + audit menulis keduanya sesuai kontrak masing-masing; tidak menganggap event menggantikan audit atau sebaliknya | Menyalin payload event mentah ke audit secara otomatis; mencampur event operasional dengan audit trail tanpa keputusan desain | DC-12 dan DC-11 terpisah tetapi dapat ditulis dalam transaksi command yang sama |
| **Sistem internal/worker** | Tindakan internal yang wajib diaudit memakai identitas layanan eksplisit/scoped; tindakan non-audit tidak boleh mengaku sebagai admin | Memakai `SystemCallerID` untuk diam-diam melewati audit/security checks (`B-20`) | Kontrak identitas layanan (DC-04); kebijakan audit action sistem **OPEN** |

---

## 7. Failure Handling dan Security Considerations

### 7.1 Failure handling Outbox/Event

| Skenario | Perilaku target (**REKOMENDASI**) | Fakta/implementasi saat ini yang relevan |
|---|---|---|
| Domain state berubah, insert outbox gagal | Transaksi domain gagal/rollback; command gagal dengan error terstruktur; tidak ada dual-write parsial | Outbox repository mengembalikan error, tetapi beberapa producer mengabaikannya (`_ = InsertEvent`) — **FAKTA** |
| Insert duplikat dengan idempotency key sama | No-op aman dalam transaksi; tidak abort transaksi | `ON CONFLICT DO NOTHING` + fallback `23505` di `OutboxRepository` — **FAKTA** |
| Worker crash setelah claim / sebelum selesai | Event stuck di processing dipulihkan setelah timeout; retry count tercatat; tidak hilang | `ResetStuckEvents` + worker `recoverStuckEvents` — **FAKTA**; runtime interval/aktif **UNVERIFIED** |
| Handler gagal sementara | Status failed, exponential backoff, retry sampai max attempts | `handleFailureInTx`/`calculateBackoff` — **FAKTA** (parameter adalah implementasi saat ini) |
| Handler gagal permanen/max attempts | Pindah `dead_letter` dengan error aman; operator dapat replay | `MoveToDeadLetter`; listing payload-free; `AdminReplayService` — **FAKTA** |
| Event type tidak dikenal/tanpa handler | Error → retry/DLQ, kecuali secara eksplisit acknowledge di allowlist no-handler | `DispatchWithResult`/`AcknowledgedNoHandlerEvents` — **FAKTA** |
| Fanout salah satu handler gagal | Retry memanggil ulang seluruh handler; semua handler harus idempoten; tidak ada partial ack per handler | `fanoutHandler.Handle` komentar & implementasi — **FAKTA** |
| Handler melakukan efek eksternal (HTTP/FCM/WS) lalu transaksi gagal | Efek dapat terulang (at-least-once); handler/effect wajib idempoten; hindari I/O eksternal di dalam transaksi DB | Worker saat ini memanggil handler di dalam tx — **FAKTA**; target **OPEN/REKOMENDASI** |
| Event out-of-order/terlambat | Consumer toleran; gate kritis memakai query sinkron terkini, bukan hanya event | Tidak ada jaminan urutan global/per-agregat saat ini — **FAKTA** desain worker; kontrak consumer **REKOMENDASI** |
| Replay dead-letter | Hanya dead_letter; ID/payload/key tetap; reset retry; audit transaksional; capability wajib | `AdminReplayService` + route capability `governance.outbox.replay` — **FAKTA** |
| Retensi/archival | Hanya event succeeded yang diarsip sesuai kebijakan; tidak menghapus DLQ/aktif tanpa keputusan | Archival worker default 30 hari, atomik; nilai retensi final **OPEN** — **FAKTA** default source |
| Notifikasi internal retry/worker/reconciliation | Tidak membuat notifikasi user; hanya transisi/event berhak yang memicu notifikasi | `B-19` — **KEPUTUSAN OWNER**; kontrak consumer notifikasi harus mengikuti |

### 7.2 Failure handling Audit

| Skenario | Perilaku target (**REKOMENDASI**) | Fakta/implementasi saat ini |
|---|---|---|
| Audit mandatory gagal saat command admin/review | Command gagal/rollback; tidak ada perubahan state tanpa audit | `LogTx`/`GovernanceDecisionCreated`/whitelist append fail-closed — **FAKTA**; `LogSafe`/`Emit` swallow error — **FAKTA** gap |
| Serialization metadata gagal | Audit wajib untuk tindakan penting harus gagal (bukan diam-diam kehilangan metadata); untuk non-wajib ditolak/dilaporkan dengan jelas | `AdminAuditLogger.Log`/`LogTx` menjadikan metadata `nil` lalu tetap insert — **FAKTA** |
| Audit query gagal | Kembalikan error; tidak mengubah state bisnis | Handler mengembalikan 500 — **FAKTA** |
| Duplikasi audit akibat retry | Tidak menggandakan secara menyesatkan; mekanisme idempotensi/relasi command ditetapkan (**OPEN**) | Belum ada kontrak idempotensi audit terpusat — **FAKTA** |
| Update/delete audit | Ditolak/ gagal; append-only | `audit_events` trigger immutable (`prevent_audit_events_mutation`) — **FAKTA**; `admin_audit_logs` belum punya trigger immutable — **FAKTA** gap |
| Sensitive data masuk metadata/reason | Validasi menolak/menghapus; tidak boleh menulis ke storage/query/log | Saat ini tidak ada validator/redactor di logger/service yang diperiksa — **FAKTA** gap |
| `SystemCallerID` pada aksi internal | Identitas layanan eksplisit/scoped; audit/review sesuai kebijakan; tidak bypass security | `AdminAuditLogger` melewati `SystemCallerID` — **FAKTA**; target `B-20` — **KEPUTUSAN OWNER/OPEN kebijakan detail** |
| Akses audit/evidence sensitif | Capability/least privilege; akses teraudit bila perlu; data masked/referensi | Route admin audit capability-gated (`governance.audit.read`) — **FAKTA**; kebijakan access audit detail **OPEN** |

### 7.3 Security considerations

1. **Sensitive data minimization:** event payload dan audit metadata wajib mengikuti `B-13`/`B-14`/`B-03`; ID/referensi menggantikan NIK/nomor rekening/evidence/token/secret. Validasi harus dilakukan di producer/AuditPort, bukan hanya diserahkan pada kebiasaan pemanggil (**REKOMENDASI**).
2. **No secret in logs/DLQ/errors:** `last_error`/DLQ metadata, metric labels, dan log tidak boleh memuat payload sensitif; listing dead-letter saat ini payload-free (**FAKTA**) dan harus dipertahankan (**REKOMENDASI**).
3. **Otorisasi operasi operator:** replay dead-letter, query audit, akses evidence wajib capability/least privilege + audit; `SystemCallerID` hanya operasi internal sah, dibatasi, diaudit, tidak boleh melewati security checks (`B-20`).
4. **Actor integrity:** actor/identity tidak boleh dipercaya dari input client tanpa verifikasi; internal service identity harus eksplisit/scoped (DC-04) dan tidak memakai sentinel bypass.
5. **Immutability/tamper resistance:** audit resmi append-only; mekanisme teknis konsisten dan teruji; `admin_audit_logs` tanpa trigger immutable saat ini adalah gap yang harus ditangani desain target (**FAKTA/REKOMENDASI**).
6. **Payload/event validation:** schema/version/type validation dan redaction mencegah event salah bentuk atau bocor; registry/validator harus menjadi gate produksi, bukan hanya test allowlist (**REKOMENDASI**).
7. **Replay security:** replay tidak mengubah payload/ID, tidak mengeksekusi handler dari request HTTP secara langsung (saat ini hanya reset baris ke pending; worker normal yang memproses — **FAKTA**), dan audit replay tersimpan transaksional.
8. **Retention:** tidak ada angka retensi audit/outbox final yang ditetapkan Owner pada dokumen ini; angka default archival 30 hari adalah fakta source, bukan aturan bisnis; kebijakan retensi audit/outbox dan B-14 bank/snapshot tetap **OPEN** dan tidak boleh dicampur.

---

## 8. Open Questions dan Rekomendasi Teknis yang Belum Diputuskan

### 8.1 Open questions

| # | Pertanyaan/open question | Status | Dampak |
|---|---|---|---|
| **OQ-P0A-01** | Apakah `event_version`, `occurred_at`, `producer/source`, `correlation_id`, `causation_id` wajib di envelope sejak implementasi pertama, atau bertahap? Bagaimana semantik field untuk event non-agregat/broadcast yang saat ini dapat memakai `aggregate_id = uuid.Nil`? | **OPEN/REKOMENDASI** — tidak ada keputusan Owner khusus untuk detail envelope teknis ini | Menentukan schema/port event dan migrasi producer/consumer; `correlation`/`causation` belum didukung source |
| **OQ-P0A-02** | Bagaimana bentuk final registry/validator event, aturan penamaan/versioning, dan siapa/apa yang menyetujui perubahan event type/versi? | **OPEN/REKOMENDASI** — katalog event lengkap di luar scope P0-A | Menentukan tata kelola perubahan event; saat ini konstanta hanya sebagian dan allowlist no-handler berbasis test |
| **OQ-P0A-03** | Apakah consumer idempotency cukup mengandalkan handler/domain unique constraints, atau perlu inbox/dedup store per consumer (berbasis `event_id`/offset)? Bagaimana retensi dedup? | **OPEN/REKOMENDASI** — belum ada inbox/offset konsumen terpusat di source | Menentukan jaminan duplicate-safe lintas consumer dan kompleksitas operasional |
| **OQ-P0A-04** | Apakah diperlukan jaminan urutan per agregat atau cukup at-least-once/out-of-order-tolerant? Jika perlu, bagaimana caranya tanpa mengorbankan throughput/lane realtime? | **OPEN/REKOMENDASI** — implementasi saat ini tidak menjanjikan urutan | Menentukan kontrak consumer dan desain claim/partition |
| **OQ-P0A-05** | Bagaimana batas transaksi eksekusi handler: apakah handler tetap dalam tx worker, dipisah dengan idempotensi, atau memakai process manager/inbox? Bagaimana ack outbox dan state consumer dijaga konsisten? | **OPEN/REKOMENDASI** — source saat ini menjalankan handler di dalam tx `processEventInTx`; target AP-04/AP-07 menuntut efek eksternal di luar tx | Menentukan failure/duplicate behavior dan risiko side-effect ganda |
| **OQ-P0A-06** | Apakah parameter retry/backoff/max attempts/poll interval/processing timeout/archival retention dijadikan konfigurasi target dengan nilai default berapa? Nilai source saat ini adalah fakta implementasi, bukan keputusan Owner. | **OPEN/REKOMENDASI** — angka final bukan keputusan Owner | Menentukan perilaku operasional/DLQ dan SLA; cukup dicatat sebagai technical config |
| **OQ-P0A-07** | Bagaimana kebijakan retensi outbox/outbox_archive dan audit (termasuk `admin_audit_logs` vs `audit_events` vs whitelist audit), serta apakah archival/replay diperlukan untuk semua event atau subset? | **OPEN** — angka retensi audit tidak ditetapkan Owner; `B-14` periode retensi bank/snapshot juga belum diputuskan dan tidak boleh diasumsikan sama | Menentukan cleanup/arsip dan kepatuhan; jangan mengarang angka retensi |
| **OQ-P0A-08** | Konsolidasi audit: apakah target menggabungkan/memigrasikan `admin_audit_logs`, `audit_events`, `payout_whitelist_audit_logs` ke satu AuditPort/storage, atau mempertahankan penyimpanan dengan kontrak seragam? Bagaimana dual-write/backfill selama transisi? | **OPEN/REKOMENDASI** — belum ada ADR/desain migrasi; target Phase 1 menyatakan konsolidasi sebagai rekomendasi | Menentukan schema/migrasi/query/semantik immutability dan risiko regresi |
| **OQ-P0A-09** | Kebijakan mandatori vs best-effort audit per action: action mana yang wajib `fail-closed` transaksional, dan apakah `LogSafe` masih diizinkan untuk aksi tertentu? Bagaimana katalog action minimum dan kewajiban reason per domain? **Catatan batas reason:** kewajiban eksplisit Owner saat ini adalah reason + audit records untuk perubahan status KYC (`B-02`/`B-04`), reason + audit untuk penolakan rekening (`B-19`), alasan jelas untuk mismatch rekening (`B-05`), serta reason bila relevan untuk audit tindakan admin penting (`B-13`). Usulan reason wajib untuk perubahan status akun non-KYC, recovery, replay dead-letter, dan aksi admin lain belum ditetapkan Owner dan harus diputuskan/review sebagai **REKOMENDASI/OPEN**. | **OPEN/REKOMENDASI** — `B-13` mewajibkan audit tindakan admin penting; `B-19` mewajibkan reason + audit penolakan rekening; `B-02`/`B-04` mewajibkan reason + audit perubahan status KYC; kewajiban reason tambahan belum ada dasar eksplisit | Menentukan kontrak write AuditPort, perilaku error, dan katalog reason; tidak boleh mengklaim kewajiban reason tambahan sebagai keputusan Owner |
| **OQ-P0A-10** | Bagaimana penanganan `SystemCallerID` pada audit dan identitas layanan internal: tindakan sistem/worker mana yang harus tercatat sebagai audit resmi, dengan actor/scope apa, dan bagaimana kaitannya dengan DC-04? | **OPEN/REKOMENDASI** — source `AdminAuditLogger` skip `SystemCallerID`; `B-20` menetapkan batas namun detail implementasi belum ada | Menghindari bypass audit/security; menentukan aktor internal dan migrasi sentinel |
| **OQ-P0A-11** | Bagaimana mekanisme validasi/redaksi field terlarang pada payload event dan audit metadata (allowlist key, scanner reason bebas, penolakan vs redaction, false positive)? Apakah diperlukan masking utility Platform (DC-17)? | **OPEN/REKOMENDASI** — source tidak memiliki validator bawaan | Menentukan kontrol keamanan `B-13`/`B-14`; tidak boleh dianggap implementasi sudah memenuhi tanpa evidence |
| **OQ-P0A-12** | Bagaimana kualitas/kelengkapan bukti runtime: apakah worker/registry/DLQ/replay/archival aktif, apakah handler/consumer benar-benar idempoten, apakah outbox/audit live konsisten? | **UNVERIFIED** (`Q-07`/`U-07`, `Q-11`/`U-10`, `Q-01`/`U-01`; test tidak dijalankan) | Menentukan kesiapan implementasi dan acceptance evidence; tidak ada klaim runtime di dokumen ini |
| **OQ-P0A-13** | Apakah `payout_whitelist_audit_logs` termasuk cakupan AuditPort generik atau tetap sebagai log compliance khusus dengan kontrak query/append sendiri? | **OPEN** — ownership/domain detail perlu validasi desain | Menentukan cakupan migrasi/query dan apakah ada duplikasi audit |

### 8.2 Rekomendasi teknis (belum disetujui)

| ID | Rekomendasi teknis | Alasan/evidence | Status |
|---|---|---|---|
| **R-P0A-01** | Tetapkan envelope minimum target (event ID, type, version, produced/occurred time, aggregate/reference, payload schema, idempotency key, producer/source; correlation/causation opsional) dan definisikan field mana yang wajib pada tahap awal. | Source hanya punya subset envelope; target architecture/DC-12 memerlukan versioning, occurred_at, correlation/causation bila didukung, payload min. | **REKOMENDASI/OPEN** — review teknis |
| **R-P0A-02** | Jadikan transactional outbox fail-closed: larang pola `_ = InsertEvent`; error outbox membatalkan command/commit. | AP-04; temuan source `withdraw_service.go`/`verification_document_service.go`; `B-19` reliable events. | **REKOMENDASI** |
| **R-P0A-03** | Tetapkan registry/validator event runtime + aturan versioning/backward compatibility; jangan hanya mengandalkan allowlist test no-handler. | Source registry test/allowlist ada; katalog event final per domain belum disusun; target §10.3. | **REKOMENDASI/OPEN** detail |
| **R-P0A-04** | Tetapkan kontrak idempotensi consumer (event ID + dedup/inbox atau unique constraint domain) dan dokumentasikan perilaku duplicate/out-of-order/fanout retry. | At-least-once + fanout retry; tidak ditemukan inbox/offset terpusat; `B-09`/`B-10`/`B-19` invariant harus tetap aman. | **REKOMENDASI/OPEN** desain |
| **R-P0A-05** | Pisahkan/tata kelola eksekusi handler dan efek eksternal: jangan menjalankan I/O eksternal di dalam transaksi DB; pastikan ack/state consumer aman melalui desain teknis yang disetujui. | Worker saat ini memanggil handler di tx `processEventInTx`; AP-04/AP-07; risiko duplicate/side-effect. | **REKOMENDASI/OPEN** desain |
| **R-P0A-06** | Konsolidasikan audit ke AuditPort dengan write transaksional mandatory untuk tindakan admin/review/akses sensitif; `LogSafe`/error-swallowing hanya bila eksplisit diizinkan untuk aksi non-wajib. | `B-13`/`B-19`/`B-14`; source memiliki `LogSafe`/`Emit` swallow vs `LogTx`/`GovernanceDecisionCreated`/whitelist fail-closed. | **REKOMENDASI** |
| **R-P0A-07** | Tambahkan penegakan batas data sensitif di AuditPort/event producer: validator/allowlist metadata, redaksi, larangan field `B-13`/`B-14`; gunakan ID/reference dan masking utility yang disetujui. | Tidak ada validator di logger/service source; `B-13`/`B-14`/`B-03`. | **REKOMENDASI** |
| **R-P0A-08** | Tetapkan immutability/append-only konsisten untuk semua audit resmi (termasuk gap `admin_audit_logs`), serta query/otorisasi/audit akses dan kebijakan retensi yang tidak mengarang angka. | `audit_events` trigger vs `admin_audit_logs` tanpa trigger; target AP-10; retensi audit **OPEN**. | **REKOMENDASI/OPEN** |
| **R-P0A-09** | Tetapkan operator replay/observability minimum: capability/audit replay, listing payload-free, metrik stuck/DLQ/liveness/retry, alert, dan bukti runtime (`Q-07`/`U-07`). | Source sudah punya route/metric hooks/alert rule/archival; runtime **UNVERIFIED**; `B-20`. | **REKOMENDASI** |
| **R-P0A-10** | Petakan tindakan internal/worker yang perlu audit resmi ke identitas layanan eksplisit/scoped (DC-04), bukan `SystemCallerID`; jangan memperluas bypass. | `B-20`; source `AdminAuditLogger` skip `SystemCallerID`. | **REKOMENDASI/OPEN** |

---

## 9. Kriteria Penerimaan Spesifikasi

Spesifikasi ini dapat diterima untuk melanjutkan desain/implementasi hanya bila seluruh kriteria berikut terpenuhi dan disetujui melalui review terpisah (**bukan** persetujuan implementasi pada dokumen ini):

### 9.1 Kelengkapan dan konsistensi dokumen

- [ ] Tujuan/ruang lingkup, referensi Owner/Phase 1, kondisi implementasi saat ini (dengan path/simbol kode), spesifikasi target DC-12/DC-11, tanggung jawab, failure handling/security, open questions, dan rekomendasi teknis tersedia dan saling konsisten.
- [ ] Seluruh keputusan Owner `B-01`–`B-20` tidak diubah/dibuka ulang; keputusan yang dirujuk eksplisit di §2.1 dipertahankan dan tidak bertentangan dengan `TARGET_ARCHITECTURE.md` (rancangan arsitektur target) maupun kontrak terkait.
- [ ] Perbedaan **FAKTA implementasi saat ini** vs **REKOMENDASI target** vs **OPEN/UNVERIFIED** ditandai eksplisit; tidak ada klaim implementasi sudah dilakukan.
- [ ] Tidak ada katalog event bisnis lengkap lintas-domain yang melampaui lingkup P0-A; tidak ada domain owner baru yang ditetapkan tanpa dasar.

### 9.2 Kriteria kontrak Outbox/Event Envelope (DC-12)

- [ ] Envelope target mendefinisikan identitas event, event type/ownership, versi, waktu kejadian, aggregate/reference, payload minimum, idempotency key producer, producer/source, serta status correlation/causation (wajib/opsional) dengan jelas.
- [ ] Aturan transaksi producer menyatakan state domain + outbox atomik; insert outbox gagal menggagalkan command; duplikat idempotency key no-op; tidak ada praktik `_ =` yang diizinkan.
- [ ] Jaminan konsumsi menyatakan at-least-once dan idempotensi consumer; tidak mengklaim exactly-once; urutan/duplikasi/retry/fanout/out-of-order ditangani eksplisit.
- [ ] Retry/backoff/stuck recovery/DLQ/replay/archival memiliki perilaku target yang jelas, operator replay terotorisasi + teraudit, dan listing dead-letter aman.
- [ ] Batas tanggung jawab producer, outbox store, dispatcher/worker, consumer, operator, dan Background Processing disepakati.
- [ ] Security/payload/retensi: tidak ada secret/PII/NIK asli/nomor rekening lengkap di event; kebijakan retensi/versioning/validasi yang belum diputuskan tercantum sebagai OPEN.

### 9.3 Kriteria kontrak AuditPort (DC-11)

- [ ] Record audit target memuat actor, action, affected object, timestamp, reason bila relevan, dan konteks minimum; konteks tambahan dibatasi/minimized. Kewajiban reason mengikuti dasar eksplisit (`B-02`/`B-04` untuk perubahan status KYC; `B-19` untuk penolakan rekening; `B-05` untuk alasan jelas mismatch rekening; `B-13` reason bila relevan), sedangkan kewajiban reason tambahan untuk perubahan status akun non-KYC, recovery, replay dead-letter, dan aksi admin lain ditandai **REKOMENDASI/OPEN**, bukan keputusan Owner.
- [ ] Batas data sensitif mengikuti `B-13`/`B-14`/`B-03`: password, token, NIK asli, nomor rekening lengkap, evidence mentah, secret tidak boleh masuk audit; mekanisme validasi/redaksi ditetapkan.
- [ ] Perilaku audit mandatory vs best-effort jelas; tindakan admin/review penting tidak kehilangan audit karena kegagalan best-effort; error audit mandatory fail-closed; query terotorisasi/teraudit.
- [ ] Immutability/append-only, duplikasi/retry, akses query, `SystemCallerID`/identitas layanan internal, dan retensi audit memiliki open question/rekomendasi eksplisit tanpa mengarang aturan bisnis.
- [ ] Batas tanggung jawab domain pemanggil vs pemilik infrastruktur audit vs query consumer jelas; Audit vs Event tidak dicampur tanpa kontrak.

### 9.4 Kriteria kesiapan lanjut (evidence & approval)

- [ ] Open questions pada §8.1 diputuskan/dijadwalkan sesuai pemiliknya (Owner untuk hal bisnis; arsitektur/teknis untuk detail teknis) dan rekomendasi teknis disetujui/tidak disetujui secara eksplisit.
- [ ] Tidak ada perubahan source code/database/migration/konfigurasi/deployment yang dianggap disetujui oleh dokumen ini.
- [ ] Evidence runtime/live (`Q-01`, `Q-07`/`U-07`, `Q-11`/`U-10`, serta bukti audit/imutability live) direncanakan dan dilakukan hanya setelah persetujuan Owner; hasilnya melengkapi acceptance criteria implementasi berikutnya.
- [ ] Dokumen telah ditinjau dan disetujui Owner; status berubah dari **DRAFT UNTUK OWNER REVIEW** menjadi **APPROVED BY OWNER**; pekerjaan P0 berikutnya tidak dimulai tanpa instruksi baru.

**STOP.** Deliverable review P0-A selesai dan diperiksa. Tidak ada implementasi atau perubahan file lain; status **OWNER-APPROVED**. Implementasi tetap memerlukan instruksi Owner terpisah.

# HiShumi Architecture Documentation - README

Seluruh dokumentasi arsitektur HiShumi dipusatkan di folder `docs/architecture/` beserta seluruh subfoldernya. Folder ini adalah **sumber tunggal** dokumentasi arsitektur untuk Owner, developer, dan sesi/agen AI berikutnya; dokumen arsitektur tidak disimpan atau dicari di luar `docs/architecture/`.

Dokumen ini adalah **pintu masuk utama** ke folder `docs/architecture/`. README ini membantu Owner, developer, dan agen AI memahami tujuan redesign arsitektur HiShumi, hubungan antardokumen, status persetujuan aktual, serta aturan sebelum membaca, mengubah, atau mengerjakan dokumen arsitektur.

> **Sifat dokumen:** README ini adalah panduan navigasi dan tata kelola dokumentasi. README bukan spesifikasi kontrak, bukan keputusan bisnis Owner, dan bukan persetujuan implementasi.

---

## 1. Project Purpose

HiShumi sedang menjalani **perencanaan ulang arsitektur secara menyeluruh**. Pekerjaan ini bukan sekadar refactoring, perbaikan bug, atau perapian struktur folder. Tujuan akhirnya adalah **satu arsitektur terpadu** yang menjadi blueprint pembangunan sistem HiShumi secara terstruktur untuk empat aplikasi:

- Go Backend
- Flutter Mobile
- React/Vite Admin
- Next.js Website

Masalah mendasar yang ingin diselesaikan bukan hanya gejala pada kode lama, melainkan kejelasan **siapa memiliki data dan aturan bisnis, siapa boleh mengubahnya, bagaimana domain berkomunikasi, dan bagaimana efek samping dijalankan secara andal**. Dokumentasi di folder ini menjadi blueprint untuk membangun sistem secara terstruktur, bukan sekadar kumpulan catatan audit.

Hasil yang ingin dicapai:

- **Clear domain ownership dan boundary** untuk setiap data, lifecycle, dan business rule.
- **Single authority** untuk setiap data dan business lifecycle, dengan satu jalur tulis aplikasi resmi.
- **Konsistensi business rules lintas aplikasi**, sehingga backend, mobile, admin, dan website memakai vocabulary serta kontrak yang sama.
- **Keamanan dan kontrol akses** yang fail-closed, capability-gated, dan teraudit.
- **Reliable event processing dan auditability** untuk transisi penting dan tindakan admin penting.
- **Konsistensi transaksi finansial dan ledger** untuk reserve, commit, restore, settlement, refund, dan retry.
- **Maintainability dan pengurangan kompleksitas** melalui batas modul yang ditegakkan.
- **Scalability dan operational reliability** dengan worker, observability, retry/DLQ, dan reconciliation yang jelas.
- **Kontrak API dan integrasi antardomain yang eksplisit** antara command/query sinkron dan event asinkron.
- **Testability dan verifiability** melalui acceptance criteria, contract test, dan evidence runtime.

Kode lama adalah **factual baseline** untuk memahami kondisi aktual, bukan desain target yang wajib dipertahankan. Struktur dan tanggung jawab sistem boleh didesain ulang agar lebih sederhana dan benar, tetapi **tidak boleh melanggar keputusan bisnis Owner yang sudah disepakati**.

---

## 2. Target System

### 2.1 Empat aplikasi

| Aplikasi | Peran target | Batas utama |
|---|---|---|
| **Go Backend** | Otoritas bisnis dan pemilik data/domain; menyediakan API dan application service untuk command, query, event, audit, dan integrasi eksternal. | Tidak boleh ada client yang menjadi authority bisnis atau menulis data langsung. Detail endpoint, DTO, skema final, dan deployment belum ditetapkan oleh README ini. |
| **Flutter Mobile** | Consumer API domain untuk user; menampilkan status/projection, mengirim command user, dan mengikuti kontrak status kanonik. | Tidak menyimpan secret, tidak menghitung aturan bisnis final, tidak mengakses database/storage/provider secara langsung, dan tidak menjadikan field legacy sebagai authority. |
| **React/Vite Admin** | Client operasional admin yang **capability-gated**; memanggil API admin/domain, menampilkan data masked, dan mengirim command review/operasi yang diizinkan. | Bukan authority bisnis, bukan penulis tabel/SQL langsung, dan tidak boleh melewati capability, audit, atau aturan keamanan. |
| **Next.js Website** | Kanal publik read-only untuk halaman publik, SEO, dan OG. | Tanpa login, mutasi, secret, atau data sensitif; bukan kanal admin dan tidak membaca tabel domain langsung. |

### 2.2 Hubungan frontend dengan Go Backend

- **Go Backend adalah otoritas bisnis.** Semua aplikasi frontend mengonsumsi kontrak API/query/command yang disediakan backend; frontend tidak memiliki business rule final sendiri.
- **Kontrak harus eksplisit dan stabil.** Perubahan status, enum, DTO, error, atau vocabulary yang memengaruhi mobile/admin harus melewati review kontrak dan contract test lintas aplikasi.
- **Client adalah consumer, bukan authority.** Mobile, admin, dan website tidak membaca/menulis database domain secara langsung dan tidak menyimpan secret backend/provider.
- **Status seller dan status operasional dibedakan.** Keputusan Owner `B-09` membedakan status seller-facing dari status operasional admin/system; detail DTO dan tampilan final tetap mengikuti spesifikasi domain.
- **Admin dan user memiliki batas akses berbeda.** Admin memakai capability dan masked data; user hanya melihat data miliknya; website hanya public projection.
- Detail teknis yang belum ditetapkan (endpoint final, DTO final, versi kontrak baru, skema tabel, mekanisme deployment) tidak ditentukan oleh README ini dan harus mengikuti spesifikasi serta persetujuan terpisah.

### 2.3 Kepemilikan data dan domain

- Setiap tabel/agregat dan business lifecycle memiliki **satu owning domain** dan **satu jalur tulis aplikasi resmi**.
- Domain lain hanya mengakses data lewat **explicit query/command contract**, read model/projection, atau event/outbox, bukan SQL lintas domain.
- **Platform** memiliki kapabilitas teknis bersama seperti outbox/event envelope, config/gate, idempotency, masking, dan layanan teknis lain; Platform bukan pemilik data bisnis domain.
- **Governance & Audit** memiliki infrastruktur AuditPort append-only dan mekanisme audit; domain pemanggil tetap bertanggung jawab menyediakan aktor, aksi, objek, waktu, dan reason bila relevan sesuai keputusan Owner.
- **Background Processing** adalah runtime/worker/relay, bukan pemilik aturan bisnis. Handler memanggil application service domain owning dan tidak menulis tabel domain lain secara langsung.
- **Provider eksternal** diakses melalui port/adapter anti-corruption; tipe, enum, credential, dan error mentah provider tidak boleh bocor ke domain.

---

## 3. Architecture Principles

### 3.1 Keputusan Owner yang mengikat (`B-01`-`B-20`)

Keputusan bisnis Owner yang tercatat kanonik di [`OWNER_DECISIONS.md`](OWNER_DECISIONS.md) mengikat seluruh desain dan implementasi. Ringkasan area yang diatur:

- **KYC dan seller authority:** KYC untuk Buy/Bid threshold, bank account, dan withdrawal; KYC bukan seller authority; KYC status memiliki semantics, reason, dan audit (`B-01`, `B-02`, `B-04`, `B-08`, `B-11`, `B-15`).
- **Privasi dan data sensitif:** retensi evidence KTP/selfie, NIK binding/fingerprint, key rotation, enkripsi/masking data rekening/snapshot, dan batas akses (`B-03`, `B-06`, `B-14`).
- **Review ownership:** review KYC milik Verification; review kepemilikan rekening milik Finance; capability dan kontrak terpisah (`B-05`, `B-07`).
- **Withdrawal:** status seller empat nilai, lifecycle, nominal/fee/reserve/settlement/failure, retry tanpa duplicate debit/refund, provider production lock/pilot whitelist, dan canonical bank/e-wallet list (`B-05`, `B-08`-`B-12`).
- **Audit:** tindakan admin penting mencatat actor, action, affected object, timestamp, reason bila relevan; tidak pernah memuat password, token, NIK asli, atau nomor rekening lengkap; penolakan rekening wajib reason + audit (`B-13`, `B-19`).
- **Ownership identitas dan akses:** Identity memiliki lifecycle `users.account_status`, role canonical, terms/address; Platform/Governance memiliki capability catalog/grants; batas `SystemCallerID`, sesi admin, dan deactivation mobile (`B-16`-`B-18`, `B-20`).
- **Event dan notifikasi:** transisi penting menghasilkan reliable events; notifikasi user/admin sesuai kebutuhan; internal retry/worker/reconciliation tidak membuat notifikasi user; kontrak lintas-domain formal untuk FCM, realtime, session eviction, dan outbox (`B-19`).

Kewajiban yang sudah eksplisit dalam keputusan Owner tidak boleh diperluas diam-diam. Misalnya, kewajiban reason harus mengikuti dasar eksplisit (`B-13`, `B-19`, `B-02`/`B-04`, `B-05`); kewajiban reason tambahan untuk aksi lain hanya boleh ditetapkan sebagai keputusan Owner baru atau diusulkan sebagai **REKOMENDASI/OPEN**.

### 3.2 Prinsip arsitektur teknis (bagian dari `TARGET_ARCHITECTURE.md` yang telah disetujui Owner)

Prinsip berikut dirujuk dari [`TARGET_ARCHITECTURE.md`](TARGET_ARCHITECTURE.md) §4 dan merupakan bagian dari dokumen arsitektur target yang telah disetujui Owner. Persetujuan ini adalah persetujuan arsitektur, bukan izin implementasi; bagian yang merefleksikan keputusan Owner tetap mengikat.

- **AP-01 - Domain owns its data and rules:** setiap tabel/agregat memiliki satu owning domain dan satu jalur tulis aplikasi resmi.
- **AP-02 - Explicit and directional cross-domain communication:** keputusan langsung memakai application/query contract; efek samping/proyeksi memakai domain event/outbox.
- **AP-03 - Enforced modular monolith:** batas modul/import dan ownership ditegakkan, bukan sekadar pembagian folder.
- **AP-04 - Local transaction integrity + transactional outbox:** state domain dan event ditulis dalam transaksi lokal yang sama; error outbox tidak boleh diabaikan; integrasi eksternal di luar transaksi DB.
- **AP-05 - Fail-closed authorization with domain ownership check:** autentikasi/otorisasi default-deny; domain owning memeriksa kepemilikan resource; `SystemCallerID` tidak boleh melewati security checks.
- **AP-06 - Sensitive data minimized, domain-scoped, and explicitly projected:** data sensitif tidak keluar dari domain pemilik kecuali lewat projection yang disetujui; masking/enkripsi/retensi mengikuti keputusan Owner.
- **AP-07 - Workers are delivery mechanisms, not domain authorities:** worker memanggil application service owning domain dan tidak menulis repository domain lain.
- **AP-08 - Providers are behind anti-corruption ports:** provider eksternal diakses lewat adapter/port; tipe dan error provider tidak bocor ke domain.
- **AP-09 - API contract is explicit, versioned, and client-aware:** kontrak API dan vocabulary status harus konsisten lintas aplikasi dan diuji.
- **AP-10 - Observability and audit are architecture features:** transisi penting, outbox/DLQ, worker liveness, invariant uang, dan akses data sensitif dapat ditelusuri.
- **AP-11 - Business policy separated from mechanism:** keputusan bisnis Owner mengikat; mekanisme teknis tidak boleh mengarang aturan bisnis baru.
- **AP-12 - Incremental strangler migration:** perubahan dilakukan bertahap dengan adapter/dual-read/contract test; jangan rewrite serentak atau memutus client aktif.

---

## 4. Documentation Structure

> **Cara membaca:** mulai dari keputusan Owner dan prinsip arsitektur target, lalu baca inventaris kontrak, kemudian spesifikasi domain/fondasi yang relevan. README ini memisahkan **Owner Approval Status** (persetujuan eksplisit Owner yang mengikat) dari **Document Header Status** (status administratif yang tertulis di header file). Header seluruh dokumen arsitektur yang disetujui Owner telah diselaraskan menjadi **OWNER-APPROVED**.

**Struktur folder aktual:**

```text
docs/architecture/
├── README.md
├── OWNER_DECISIONS.md
├── TARGET_ARCHITECTURE.md
├── PHASE_1_DOMAIN_CONTRACT_INVENTORY.md
├── specifications/
│   ├── P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md
│   ├── P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md
│   ├── P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md
│   ├── P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md
│   ├── P0_D2_BANK_ACCOUNT_FINANCE_REVIEW_FOUNDATION_SPECIFICATION.md
│   ├── P0_D3_WITHDRAWAL_LIFECYCLE_PAYOUT_INTEGRATION_SPECIFICATION.md
│   └── P1_A_COMMERCE_SELLER_PRICING_PROMOTION_SPECIFICATION.md  # DRAFT FOR OWNER REVIEW; belum OWNER-APPROVED
├── archive/
│   └── discovery/
│       ├── PHASE_0_1_FACTUAL_BASELINE.md
│       ├── PHASE_0_2_IDENTITY_ACCESS_BOUNDARY.md
│       ├── PHASE_0_2_VERIFICATION_KYC_BOUNDARY.md
│       ├── PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md
│       ├── PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md
│       └── PHASE_0_3_FOUNDATIONAL_OWNER_DECISIONS.md
└── roadmap/                         # kosong; belum ada dokumen roadmap
```

Fungsi subfolder:

- **`specifications/`** — spesifikasi fondasi P0-A sampai P0-D.3 yang telah disetujui Owner dan menjadi kontrak acuan domain/fondasi, serta spesifikasi **P1-A** (`P1_A_COMMERCE_SELLER_PRICING_PROMOTION_SPECIFICATION.md`) yang berstatus **DRAFT FOR OWNER REVIEW** dan belum **OWNER-APPROVED**.
- **`archive/discovery/`** — arsip dokumen historis Phase 0.1–0.3 (factual baseline, domain boundary mapping, cross-domain assessment, dan urutan keputusan Owner). Dokumen di sini bersifat read-only, bukan spesifikasi kontrak approved, dan tidak boleh diperlakukan sebagai pengganti keputusan Owner saat ini.
- **`roadmap/`** — disediakan untuk dokumen roadmap implementasi pada tahap berikutnya; saat ini masih kosong dan belum ada dokumen roadmap.

Dokumen pada §4.1–§4.3 berada di arsip `docs/architecture/archive/discovery/`; dokumen pada §4.7 berada di `docs/architecture/specifications/`; dokumen inti lain berada langsung di `docs/architecture/`. Semua dokumen arsitektur, termasuk arsip historis, berada di dalam `docs/architecture/`; jangan mencari dokumen arsitektur di luar folder ini.

### 4.1 Factual Baseline

| Dokumen | Isi | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`PHASE_0_1_FACTUAL_BASELINE.md`](archive/discovery/PHASE_0_1_FACTUAL_BASELINE.md) | Baseline faktual repository, aplikasi, package, database, infrastruktur, integrasi, dan hal yang belum terverifikasi. | Dokumen faktual; tidak dicantumkan sebagai dokumen yang disetujui Owner dalam daftar approval arsitektur. | Dokumen fakta read-only; tidak mencantumkan label approval di header. |

### 4.2 Domain Boundary Mapping

| Dokumen | Isi | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`PHASE_0_2_IDENTITY_ACCESS_BOUNDARY.md`](archive/discovery/PHASE_0_2_IDENTITY_ACCESS_BOUNDARY.md) | Pemetaan boundary faktual Identity & Access. | Dokumen faktual; tidak dicantumkan sebagai dokumen yang disetujui Owner dalam daftar approval arsitektur. | Read-only factual mapping; tanpa label approval di header. |
| [`PHASE_0_2_VERIFICATION_KYC_BOUNDARY.md`](archive/discovery/PHASE_0_2_VERIFICATION_KYC_BOUNDARY.md) | Pemetaan boundary faktual Verification & KYC. | Dokumen faktual; tidak dicantumkan sebagai dokumen yang disetujui Owner dalam daftar approval arsitektur. | Read-only factual mapping; tanpa label approval di header. |
| [`PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md`](archive/discovery/PHASE_0_2_BANK_ACCOUNT_WITHDRAWAL_BOUNDARY.md) | Pemetaan boundary faktual Bank Account, Withdrawal, KYC, Finance/Ledger, Admin, dan provider. | Dokumen faktual; tidak dicantumkan sebagai dokumen yang disetujui Owner dalam daftar approval arsitektur. | Pemetaan faktual read-only; bukan acuan desain final; tanpa label approval di header. |

### 4.3 Cross-Domain Assessment

| Dokumen | Isi | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md`](archive/discovery/PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md) | Assessment lintas-domain: ownership, konflik, risiko, dependency, dan pertanyaan yang membutuhkan evidence/keputusan. | Dokumen assessment; tidak dicantumkan sebagai dokumen yang disetujui Owner dalam daftar approval arsitektur. | Read-only cross-domain assessment; tanpa label approval di header. |
| [`PHASE_0_3_FOUNDATIONAL_OWNER_DECISIONS.md`](archive/discovery/PHASE_0_3_FOUNDATIONAL_OWNER_DECISIONS.md) | Urutan dan ketergantungan pembahasan keputusan Owner berdasarkan assessment lintas-domain. | Dokumen urutan/ketergantungan; tidak memilih atau menetapkan keputusan bisnis dan tidak dicantumkan dalam daftar approval arsitektur. | Dokumen urutan/ketergantungan; tanpa label approval di header. |

### 4.4 Owner Decisions

| Dokumen | Isi | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`OWNER_DECISIONS.md`](OWNER_DECISIONS.md) | Keputusan bisnis Owner `B-01`-`B-20`, batas teknis, dan unresolved matters. | **Disetujui Owner**; seluruh `B-01`-`B-20` telah disepakati Owner dan menjadi acuan bisnis yang mengikat. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |

### 4.5 Target Architecture

| Dokumen | Isi | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`TARGET_ARCHITECTURE.md`](TARGET_ARCHITECTURE.md) | Arsitektur target: prinsip AP-01-AP-12, peta domain, ownership matrix, dependency rules, transaction boundary, synchronous/asynchronous integration, API/client, security, worker/provider, risiko, dan urutan tugas berikutnya. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |

### 4.6 Domain Contract Inventory

| Dokumen | Isi | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`](PHASE_1_DOMAIN_CONTRACT_INVENTORY.md) | Inventaris kontrak antardomain `DC-01`-`DC-50` (termasuk kandidat/preliminary), provider-consumer, prioritas kontrak, open questions, dan rekomendasi urutan pekerjaan. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |

### 4.7 Foundation Specifications (P0)

| Dokumen | Kontrak utama | Owner Approval Status | Document Header Status |
|---|---|---|---|
| [`P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md`](specifications/P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md) | `DC-12` (Outbox/Event Envelope) dan `DC-11` (AuditPort). | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |
| [`P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md`](specifications/P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md) | Identity & Access: `DC-01`, `DC-02`, `DC-03`, `DC-04`, `DC-05`, `DC-06`, `DC-08`, `DC-09`, `DC-10`. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |
| [`P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md`](specifications/P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md) | Verification & KYC: `DC-18`, `DC-19`, `DC-20`, `DC-21`, `DC-22`, `DC-23`. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |
| [`P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md`](specifications/P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md) | Finance/Ledger: `DC-27`, `DC-28`, `DC-29`, `DC-31`. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |
| [`P0_D2_BANK_ACCOUNT_FINANCE_REVIEW_FOUNDATION_SPECIFICATION.md`](specifications/P0_D2_BANK_ACCOUNT_FINANCE_REVIEW_FOUNDATION_SPECIFICATION.md) | Bank Account & Finance Review: `DC-30`, `DC-32`, `DC-33`, `DC-34`, `DC-35`. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |
| [`P0_D3_WITHDRAWAL_LIFECYCLE_PAYOUT_INTEGRATION_SPECIFICATION.md`](specifications/P0_D3_WITHDRAWAL_LIFECYCLE_PAYOUT_INTEGRATION_SPECIFICATION.md) | Withdrawal Lifecycle & Payout Integration: `DC-36`, `DC-37`, `DC-38`. | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. |

### 4.8 Tahapan arsitektur berikutnya

Spesifikasi **P1-A (Commerce/Seller & Pricing/Promotion)** telah disusun sebagai **DRAFT FOR OWNER REVIEW** di [`specifications/P1_A_COMMERCE_SELLER_PRICING_PROMOTION_SPECIFICATION.md`](specifications/P1_A_COMMERCE_SELLER_PRICING_PROMOTION_SPECIFICATION.md). Dokumen ini mencakup `DC-24`, `DC-25`, `DC-26`, `DC-07` (consumer Commerce/address), `DC-13`, `DC-14`, `DC-15`, `DC-46`, dan `DC-47`. Status dokumen dan header-nya adalah **DRAFT FOR OWNER REVIEW** — belum disetujui Owner dan tidak boleh diperlakukan sebagai kontrak approved atau izin implementasi.

Tahap berikutnya setelah P1-A (P1-B, P2, P3) belum memiliki dokumen spesifikasi di `docs/architecture/`. Urutan pekerjaan berikutnya tetap mengikuti **REKOMENDASI** di [`TARGET_ARCHITECTURE.md`](TARGET_ARCHITECTURE.md) §17 dan [`PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`](PHASE_1_DOMAIN_CONTRACT_INVENTORY.md) §7, disesuaikan dengan status P0 yang sudah selesai dan P1-A yang masih menunggu review Owner. Jangan membuat tautan atau menganggap spesifikasi tahap tersebut sudah ada sebelum dokumennya benar-benar dibuat dan disetujui.

### 4.9 Implementation Roadmap

Folder `roadmap/` telah disediakan tetapi masih kosong; belum ada dokumen **Implementation Roadmap** terpisah. Urutan implementasi, evidence, dan prasyarat belum menjadi roadmap implementasi final. Jangan memulai implementasi berdasarkan README ini; ikuti proses persetujuan dan pembuatan roadmap pada tahap berikutnya.

---

## 5. Current Project Status

**Baseline repository saat README diperbarui:** branch `main`, HEAD `1bf5c0c48cb7ca332ea454cd169d0dabd2e270f8`. README ini mencatat **Owner Approval Status** dari persetujuan eksplisit Owner secara terpisah dari **Document Header Status** yang berasal dari header file. Seluruh dokumen arsitektur P0 yang telah disetujui Owner memiliki Document Header Status **OWNER-APPROVED**; P1-A berstatus **DRAFT FOR OWNER REVIEW**.

### 5.1 Ringkasan status persetujuan dokumen

| Area/Dokumen | Owner Approval Status | Document Header Status | Catatan/konsekuensi |
|---|---|---|---|
| Keputusan bisnis Owner `B-01`-`B-20` | **Disepakati Owner** dan mengikat. | Tercatat di `OWNER_DECISIONS.md` dengan header **OWNER-APPROVED**. | Selaras; isi keputusan mengikat. |
| `OWNER_DECISIONS.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `TARGET_ARCHITECTURE.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras; `DC-11`/`DC-12` telah disetujui Owner. |
| `P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `P0_D2_BANK_ACCOUNT_FINANCE_REVIEW_FOUNDATION_SPECIFICATION.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `P0_D3_WITHDRAWAL_LIFECYCLE_PAYOUT_INTEGRATION_SPECIFICATION.md` | **Disetujui Owner**. | **OWNER-APPROVED**. | Selaras. |
| `P1_A_COMMERCE_SELLER_PRICING_PROMOTION_SPECIFICATION.md` | **Belum disetujui Owner — DRAFT FOR OWNER REVIEW**. | **DRAFT FOR OWNER REVIEW** — belum OWNER-APPROVED. | Spesifikasi P1-A disusun dari audit statis; tidak boleh diperlakukan sebagai kontrak approved atau izin implementasi sampai review/persetujuan Owner. |
| Dokumen faktual Phase 0.1/0.2/0.3 | Tidak dicantumkan sebagai dokumen yang disetujui Owner dalam daftar approval arsitektur; berfungsi sebagai baseline/assessment. | Read-only factual mapping/assessment; tanpa label approval di header. | Tidak boleh diperlakukan sebagai spesifikasi kontrak approved atau pengganti keputusan Owner. |
| Tahapan arsitektur berikutnya | P1-A tersedia sebagai draft belum disetujui; P1-B, P2, dan P3 belum memiliki dokumen. | P1-A **DRAFT FOR OWNER REVIEW**; tahap lain belum ada dokumen/header. | Hanya tersedia rekomendasi urutan di dokumen target/inventory; menunggu review/persetujuan Owner. |
| Implementation Roadmap | Belum ada roadmap implementasi yang disetujui. | Belum ada dokumen/header. | Implementasi belum dimulai dan tetap memerlukan roadmap, spesifikasi approved, acceptance criteria, serta instruksi Owner. |

### 5.2 Status header yang telah diselaraskan

- **Dokumen yang disetujui Owner:** `OWNER_DECISIONS.md`, `TARGET_ARCHITECTURE.md`, `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`, dan seluruh `P0-A` sampai `P0-D.3` telah mendapatkan persetujuan eksplisit Owner. Seluruh `B-01`-`B-20` juga telah disepakati Owner.
- **Document Header Status:** seluruh sembilan dokumen arsitektur tersebut kini berstatus **OWNER-APPROVED**, selaras dengan Owner Approval Status **Disetujui Owner**.
- **Dokumen faktual Phase 0.1/0.2/0.3:** tetap berupa baseline/assessment read-only tanpa label approval di header dan tidak diperlakukan sebagai spesifikasi kontrak approved.
- **Cakupan penyelarasan:** perubahan hanya pada status header administratif dokumen; substansi keputusan, spesifikasi, rekomendasi, kontrak, open questions, dan acceptance criteria tidak diubah.
- **Tidak ada ketidaksesuaian header tersisa** untuk sembilan dokumen arsitektur yang telah disetujui Owner.

### 5.3 Persetujuan spesifikasi bukan izin implementasi

Meskipun dokumen arsitektur telah disetujui Owner, persetujuan tersebut **bukan** persetujuan untuk langsung mengimplementasikan seluruh sistem. Setiap implementasi tetap memerlukan roadmap, scope task yang disetujui, acceptance criteria, verifikasi, dan instruksi terpisah dari Owner.

---

## 6. Architecture Workflow

Alur kerja arsitektur HiShumi:

**Factual Baseline -> Domain Boundaries -> Cross-Domain Assessment -> Owner Decisions -> Target Architecture -> Domain Contracts -> Cross-Domain Specifications -> Implementation Roadmap -> Owner Approval -> Implementation & Verification**

Status persetujuan Owner dan status header tiap tahap saat README dibuat:

| Tahap | Artefak | Owner Approval Status | Document Header Status | Gate/keluaran |
|---|---|---|---|---|
| 1. Factual Baseline | `PHASE_0_1_FACTUAL_BASELINE.md` | Tidak dicantumkan dalam daftar persetujuan Owner untuk spesifikasi arsitektur. | Tanpa label approval; dokumen fakta read-only. | Fakta, evidence, dan hal yang UNVERIFIED. |
| 2. Domain Boundaries | `PHASE_0_2_*` (Identity, Verification/KYC, Bank Account/Withdrawal) | Tidak dicantumkan dalam daftar persetujuan Owner untuk spesifikasi arsitektur. | Tanpa label approval; read-only factual mapping. | Batas dan coupling aktual, pertanyaan terbuka. |
| 3. Cross-Domain Assessment | `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md`, `PHASE_0_3_FOUNDATIONAL_OWNER_DECISIONS.md` | Tidak dicantumkan dalam daftar persetujuan Owner untuk spesifikasi arsitektur; berfungsi sebagai assessment dan urutan pembahasan. | Tanpa label approval; read-only assessment/urutan keputusan. | Konflik, risiko, dependency, dan bahan keputusan Owner. |
| 4. Owner Decisions | `OWNER_DECISIONS.md` | **Disetujui Owner**; `B-01`-`B-20` telah disepakati Owner dan mengikat. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. | Keputusan bisnis Owner yang mengikat; tidak boleh dikarang ulang. |
| 5. Target Architecture | `TARGET_ARCHITECTURE.md` | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. | Peta domain, ownership, prinsip, dan aturan dependency target. |
| 6. Domain Contracts | `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md` | **Disetujui Owner**. | **OWNER-APPROVED** - selaras dengan Owner Approval Status. | Inventaris kontrak, provider-consumer, prioritas, dan open questions. |
| 7. Cross-Domain Specifications | `P0-A` sampai `P0-D.3`; `P1-A` | **Disetujui Owner** untuk seluruh `P0-A` sampai `P0-D.3`; `P1-A` **DRAFT FOR OWNER REVIEW** (belum disetujui). | Seluruh `P0-A` sampai `P0-D.3`: **OWNER-APPROVED** - selaras dengan Owner Approval Status. `P1-A`: **DRAFT FOR OWNER REVIEW**. | Spesifikasi kontrak per gelombang P0 telah disetujui Owner; detail implementasi tetap ditunda sampai roadmap/approval implementasi. P1-A menunggu review/persetujuan Owner. |
| 8. Implementation Roadmap | Belum ada dokumen roadmap implementasi terpisah. | Belum ada roadmap implementasi yang disetujui. | Belum ada dokumen/header. | Roadmap implementasi bertahap, acceptance criteria, dan evidence plan harus disetujui terlebih dahulu. |
| 9. Owner Approval | Gerbang persetujuan Owner. | Approval dokumen arsitektur telah diberikan sesuai §5; approval untuk roadmap/implementasi tetap memerlukan keputusan Owner terpisah. | Header seluruh dokumen arsitektur yang disetujui Owner telah **OWNER-APPROVED** dan selaras dengan Owner Approval Status. | Tidak ada implementasi sebelum roadmap, scope, dan spesifikasi implementasi disetujui. |
| 10. Implementation & Verification | Belum dimulai. | Belum ada approval implementasi; memerlukan roadmap, spesifikasi approved, task scope, dan instruksi Owner. | Belum ada dokumen/header implementasi. | Implementasi bertahap dengan acceptance criteria, contract test, dan verifikasi. |

Jangan menyatakan tahap yang belum selesai sebagai selesai. Document Header Status seluruh dokumen arsitektur yang disetujui Owner telah selaras (**OWNER-APPROVED**); Owner Approval Status dan Document Header Status tetap ditampilkan terpisah, dan persetujuan arsitektur tetap bukan izin implementasi.

---

## 7. Rules for AI Agents and Developers

Aturan berikut wajib dipatuhi sebelum membaca, mengubah, atau menambahkan dokumen di folder ini:

1. **Selalu baca README ini terlebih dahulu** sebelum mengerjakan dokumen di folder `docs/architecture/`. Seluruh dokumentasi arsitektur berada di `docs/architecture/` beserta subfoldernya (`specifications/`, `archive/discovery/`, dan `roadmap/`); jangan mencari dokumen arsitektur di luar folder tersebut.
2. **Periksa dokumen terkait** sebelum mengubah atau menambahkan spesifikasi, termasuk status header, keputusan Owner, dan kontrak yang dirujuk.
3. **Jangan mengulang keputusan Owner yang sudah final.** Rujuk `OWNER_DECISIONS.md` tanpa menetapkan ulang atau mengubah maknanya.
4. **Jangan mengubah keputusan bisnis tanpa persetujuan Owner.** Jangan membuat aturan bisnis baru atas nama Owner.
5. **Jangan menganggap implementasi lama sebagai desain target.** Kode lama adalah factual baseline; gunakan sebagai bukti, bukan sebagai pembenaran mempertahankan desain yang salah.
6. **Jangan membuat asumsi tentang business rules yang belum diputuskan.** Tandai sebagai **OPEN QUESTION** atau **REKOMENDASI**.
7. **Bedakan dengan tegas:** FAKTA source code, REKOMENDASI arsitektur, KEPUTUSAN OWNER, dan OPEN QUESTION/UNVERIFIED.
8. **Setiap klaim faktual harus memiliki bukti** berupa path/simbol source, migration, dokumen, test, atau evidence lain yang dapat diverifikasi.
9. **Hindari duplikasi dokumen dan kontrak.** Rujuk dokumen pemilik kontrak; jangan menyalin atau mendesain ulang kontrak milik domain/fondasi lain tanpa instruksi.
10. **Sederhanakan desain.** Jangan menambah abstraksi, layer, event, tabel, atau kontrak tanpa kebutuhan yang terverifikasi.
11. **Kerjakan satu task dengan scope terbatas.** Jangan mengubah file di luar scope task.
12. **Jangan melanjutkan ke task lain sebelum hasil task saat ini dilaporkan dan ditinjau.** Setelah laporan, berhenti dan tunggu review Owner.

Aturan tambahan untuk status dan konflik:

- Jangan mengubah status approval, header status, atau label keputusan Owner tanpa persetujuan Owner.
- Owner Approval Status mengikuti persetujuan eksplisit Owner; Document Header Status mengikuti header file. Jika keduanya berbeda, catat sebagai ketidaksesuaian administrasi header dan jangan menurunkan atau membatalkan Owner Approval Status hanya berdasarkan header.
- Jangan menjalankan source code, database, migration, worker, provider, atau deployment sebagai bagian dari task dokumentasi kecuali diperintahkan secara eksplisit.
- Jangan mengklaim perilaku runtime/live sebagai FAKTA jika hanya diverifikasi secara statis; gunakan **UNVERIFIED** bila sesuai.

---

## 8. Implementation Guardrails

**Dokumentasi arsitektur bukan izin implementasi.** Pekerjaan arsitektur dan persetujuan dokumen tidak otomatis memberikan izin untuk mengubah:

- Source code
- Database
- Migration
- Environment/configuration
- Deployment
- Runtime infrastructure

Implementasi hanya dimulai berdasarkan:

1. Roadmap implementasi yang disetujui.
2. Spesifikasi/kontrak yang sudah melewati review dan persetujuan Owner.
3. Scope task yang terbatas dan jelas.
4. Acceptance criteria yang terukur.
5. Rencana verifikasi yang memadai.

Implementasi harus bertahap, menjaga kompatibilitas kontrak yang masih dipakai, tidak memutus client aktif, dan diverifikasi terhadap acceptance criteria sebelum dianggap selesai. Bila spesifikasi atau status approval belum jelas, **berhenti dan minta klarifikasi Owner**; jangan mengarang aturan bisnis atau mengambil alih kepemilikan domain lain.

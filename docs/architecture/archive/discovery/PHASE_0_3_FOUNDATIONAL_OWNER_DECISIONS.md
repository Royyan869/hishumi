# Phase 0.3 — Task 02: Foundational Owner Decisions

> **Status:** Dokumen urutan dan ketergantungan keputusan Owner. Berdasarkan `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md`, `PHASE_0_1_FACTUAL_BASELINE.md`, dan tiga laporan boundary Phase 0.2 yang telah disetujui Owner. Dokumen ini **tidak** memilih opsi B-01–B-20, **tidak** menetapkan keputusan bisnis atas nama Owner, **tidak** menetapkan target architecture, dan **tidak** melakukan implementasi atau perubahan source code/migration/konfigurasi/database. Dokumen ini hanya mengurutkan pembahasan berdasarkan ketergantungan yang didukung dokumen sumber.

> **Catatan status historis (penyelarasan dokumentasi, bukan perubahan temuan):** Dokumen ini adalah catatan proses perencanaan pembahasan sebelum keputusan Owner diselesaikan dan dikonsolidasikan. Kelompok pembahasan `G1`–`G9`, penomoran `B-01`–`B-20`, dan seluruh status "belum dipilih/belum ada keputusan" di dalamnya adalah **snapshot historis**, bukan pekerjaan pengambilan keputusan yang masih tertunda dan bukan ID kanonik. Keputusan bisnis Owner yang berlaku dan menjadi acuan ID/substansi kanonik untuk dokumen arsitektur terkini adalah `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`); pemetaan penomoran historis ke ID kanonik ada di §6.1 dan `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §2.4. Substansi/kronologi historis dokumen ini tidak diubah.

**Label analisis yang digunakan:**
- **FAKTA** — tercantum dalam dokumen sumber yang disetujui.
- **INFERENSI** — hubungan/urutan analitis berdasarkan fakta tersebut; bukan keputusan Owner.
- **REKOMENDASI URUTAN** — usulan urutan pembahasan; bukan penetapan opsi atau target architecture.
- **BUKTI BELUM TERSEDIA** — pertanyaan/evidence gap dari assessment yang belum dapat dijawab dari source statis.

---

## 1. Executive Summary

**FAKTA —** Cross-Domain Assessment mencatat 20 keputusan Owner (`B-01`–`B-20`) yang mencakup ownership domain, semantik lifecycle, aturan bisnis, retensi data, kontrak klien, dan kesiapan operasional (`PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §8.1). Assessment juga mencatat bahwa dependency aktual antar-domain bukan DAG bersih: terdapat kitaran dan shared-table coupling, terutama Verification ↔ Bank Account, Identity ↔ Commerce, dan simpang withdrawal yang menghubungkan Verification, Bank Account, Finance/Ledger, provider, Admin, serta outbox (`§7.2`). Semua opsi B-01–B-20 belum dipilih Owner; seluruh perilaku runtime/live tetap **UNVERIFIED** (`§11`).

**REKOMENDASI URUTAN —** Keputusan Owner perlu diurutkan sebelum target architecture dirancang karena keputusan-keputusan tersebut tidak berdiri sendiri:

1. **Beberapa keputusan menentukan batas domain dan otoritas.** Misalnya `B-01` (makna/cakupan KYC) terikat dengan `B-15` (ownership seller authority), `B-16`/`B-17` menentukan ownership account status dan role/capability, `B-07` menentukan ownership review rekening bank, dan `B-11` menentukan model status withdrawal (`§8.1`, `§10`).
2. **Beberapa keputusan membutuhkan keputusan lain sebagai prasyarat.** `B-08` (konsekuensi perubahan KYC/nama legal terhadap rekening dan withdrawal) membutuhkan kejelasan `B-01` dan `B-02`; `B-04` membutuhkan `B-01`; `B-18` membutuhkan `B-17`; `B-13` membutuhkan kejelasan lifecycle/event lintas domain (`§8.1`, `§8.2`).
3. **Beberapa keputusan dapat ditunda** karena bersifat parameter/kesiapan operasional atau membutuhkan bukti eksternal, tanpa menghambat desain batas domain awal (`B-05`, `B-12`; ditambah bukti untuk `B-03`, `B-14`, `B-18`).

Membahas ke-20 keputusan sekaligus berisiko menghasilkan jawaban yang saling bertentangan (misalnya menetapkan gate KYC tanpa menentukan apakah KYC bagian seller authority, atau menetapkan reset rekening sebelum semantik status KYC dan status withdrawal jelas). Karena itu dokumen ini memisahkan **prioritas keputusan**, **peta dependency**, dan **urutan pembahasan bertahap** tanpa mengambil keputusan apa pun untuk Owner.

---

## 2. Decision Dependency Map

> **Catatan historis (penyelarasan dokumentasi):** Peta dependency dan seluruh nomor `B-*` di bagian ini memakai penomoran register historis `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §8.1 sebelum keputusan Owner dikonsolidasikan; ini bukan ID kanonik dan bukan agenda keputusan yang masih tertunda. Lihat catatan top dan pemetaan §6.1.

### 2.1 Cara membaca peta

**INFERENSI —** Arah panah `A → B` berarti **B membutuhkan keputusan atau kejelasan dari A** (A adalah prasyarat). Tanda `<-->` berarti **coupling dua arah** yang didukung assessment: kedua keputusan saling menentukan dan sebaiknya dibahas bersama atau berurutan dekat. Garis putus-putus tanpa panah `-.-` berarti **koordinasi kebijakan bersama / shared privacy dependency**, bukan klaim ketergantungan dua arah. Tidak ada dependency yang ditambahkan tanpa dasar dari assessment; kolom “Dasar” merujuk bagian/opsi yang relevan.

### 2.2 Ringkasan visual

```mermaid
flowchart TB
  subgraph P1["Priority 1 — Foundational"]
    B01["B-01 Makna/cakupan KYC global"]
    B02["B-02 Semantik lifecycle KYC"]
    B07["B-07 Ownership review rekening bank"]
    B08["B-08 Konsekuensi KYC/nama legal → rekening & withdrawal"]
    B11["B-11 Model status withdrawal"]
    B15["B-15 Ownership seller authority & KYC"]
    B16["B-16 Ownership account status & admin account"]
    B17["B-17 Ownership role vs capability"]
  end

  subgraph P2["Priority 2 — Dependent"]
    B03["B-03 Evidence, NIK permanen, retensi, rotasi kunci"]
    B04["B-04 Threshold & cakupan KYC transaksi"]
    B06["B-06 Lifecycle rekening"]
    B09["B-09 Batas self-review admin"]
    B10["B-10 Uang, fee, limit, idempotency withdrawal"]
    B13["B-13 Cakupan notifikasi & audit lintas domain"]
    B14["B-14 Data sensitif & retensi rekening/withdrawal"]
    B18["B-18 Terms, address, legacy fields"]
    B19["B-19 Kontrak deaktivasi akun & sesi admin"]
    B20["B-20 Kontrak FCM/realtime/outbox & SystemCallerID bypass"]
  end

  subgraph P3["Priority 3 — Deferrable"]
    B05["B-05 Validasi kepemilikan rekening bank"]
    B12["B-12 Pilot mode, provider production, daftar bank"]
  end

  B01 <--> B15
  B16 <--> B17
  B01 <--> B07
  B08 <--> B11
  B03 -.- B14

  B01 --> B02
  B01 --> B03
  B01 --> B04
  B01 --> B05
  B01 --> B08
  B01 --> B13
  B01 --> B18
  B02 --> B08
  B07 --> B05
  B07 --> B06
  B07 --> B09
  B08 --> B06
  B08 --> B13
  B11 --> B06
  B11 --> B09
  B11 --> B10
  B11 --> B12
  B11 --> B13
  B11 --> B14
  B06 --> B12
  B06 --> B14
  B16 --> B13
  B16 --> B19
  B16 --> B20
  B17 --> B18
  B17 --> B20
  B18 --> B19
  B20 --> B13
```

### 2.3 Tabel dependency (dasar per edge)

**INFERENSI** untuk arah prasyarat; **FAKTA** untuk rujukan assessment yang mendasari.

| Prasyarat → Keputusan | Jenis | Dasar dari assessment | Catatan |
|---|---|---|---|
| `B-01` ↔ `B-15` | Coupling dua arah | `§8.1 B-01` (opsi 2: KYC bagian seller authority; opsi 4 koordinasi B-07/B-08); `§8.1 B-15` (opsi 4: KYC sebagai komponen selling authority); `§8.4` V2 → B-01/B-15, I3 → B-15/B-01; `§10(1)` | Makna/cakupan KYC dan ownership seller authority saling menentukan. |
| `B-16` ↔ `B-17` | Coupling dua arah | `§8.1 B-16` (route admin users/role/capability tersebar di `platform/admin` + `identity/auth` + `platform/capability`); `§8.1 B-17`; `§10(1)` | Penempatan admin account management dan ownership role/capability saling berkaitan. |
| `B-01` ↔ `B-07` | Coupling dua arah | `§8.1 B-01` (gate approval rekening bank; opsi 4 menyebut koordinasi dengan B-07); `§8.1 B-07` (review bank memakai capability/ruang KYC dan cek KYC approved) | Cakupan gate KYC bank dan pemilik proses review bank saling menentukan. |
| `B-08` ↔ `B-11` | Coupling dua arah | `§8.1 B-08` (opsi 2 dapat memerlukan restore ledger/status baru; worker/webhook/recovery status); `§8.1 B-11` (model status withdrawal, jalur `PILOT_BLOCKED`, status operasional) | Konsekuensi KYC terhadap dana committed dan model status/aksi withdrawal saling memengaruhi. |
| `B-03` ↔ `B-14` | Koordinasi kebijakan bersama / shared privacy dependency | `§8.1 B-14` (menyebut data pribadi tambahan KYC lihat B-03); `§9` Q-12; `§8.3` U-11 | Kebijakan privasi/retensi data sensitif KYC dan rekening/withdrawal sebaiknya dibahas bersama karena sama-sama bergantung kebijakan legal/privasi; **bukan** klaim ketergantungan dua arah. |
| `B-01` → `B-02` | Prasyarat | `§8.1 B-02` opsi 3 (semantik dipetakan ke aturan efek lintas domain); `§8.1 B-01` (cakupan/consumer KYC) | Semantik status KYC perlu selaras dengan cakupan dan consumer KYC yang ditetapkan B-01. |
| `B-01` → `B-03` | Prasyarat | `§8.1 B-01` (cakupan/consumer); `§8.1 B-03` (evidence/NIK/retensi); `§8.2 T-10` (terkait B-01/B-03/B-18) | Tujuan dan cakupan data KYC memengaruhi kebijakan evidence/retensi. |
| `B-01` → `B-04` | Prasyarat | `§8.1 B-04` (threshold Buy/Bid; perubahan gate withdrawal/bank adalah keputusan terpisah; cakupan KYC) | Cakupan KYC dan gate yang ada ditetapkan B-01 sebelum aturan threshold/cakupan transaksi ditetapkan. |
| `B-01` → `B-05` | Prasyarat | `§8.1 B-05` (validasi nama pemilik terhadap `user_verifications.full_name`; approval bank memerlukan KYC approved); `§8.1 B-01` | Validasi kepemilikan rekening memakai identitas legal/KYC yang cakupannya ditetapkan B-01. |
| `B-01` → `B-08` | Prasyarat | `§8.1 B-08` (perubahan status KYC/nama legal terhadap rekening/withdrawal); `§8.1 B-01` (gate dan consumer KYC) | Konsekuensi perubahan KYC harus mengikuti cakupan KYC yang diputuskan. |
| `B-01` → `B-13` | Prasyarat | `§8.1 B-13` (cakupan notifikasi/audit lintas domain termasuk KYC/verification); `§8.1 B-01` | Daftar transisi KYC yang perlu diumumkan/diaudit mengikuti cakupan KYC. |
| `B-01` → `B-18` | Prasyarat | `§8.1 B-18` (`user_profiles.is_verified` legacy terpisah dari KYC); `§8.2 T-10` (terkait B-01/B-03/B-18); `§8.4` V3 → B-18/U-05 | Makna field legacy/verified perlu ditentukan relatif terhadap otoritas KYC dari B-01. |
| `B-02` → `B-08` | Prasyarat | `§8.1 B-02` (semantik `under_investigation`/`suspended`/`revoked`/`restore`/reason); `§8.1 B-08` opsi 3/4 (reset/aksi per state KYC) | Konsekuensi lintas domain per status KYC membutuhkan semantik status KYC. |
| `B-07` → `B-05` | Prasyarat | `§8.1 B-05` (validasi dilakukan dalam proses review rekening/approval); `§8.1 B-07` (pemilik proses review/capability) | Aturan validasi kepemilikan berada di dalam proses review yang pemiliknya ditetapkan B-07. |
| `B-07` → `B-06` | Prasyarat | `§8.1 B-06` (opsi restore/reopen admin, reject, edit sebelum/setelah review); `§8.1 B-07` (ownership review, capability, alasan reject) | Lifecycle rekening/admin restore dan alasan reject bergantung pada pemilik proses review. |
| `B-07` → `B-09` | Prasyarat | `§8.1 B-09` (self-review KYC/bank vs withdrawal); `§8.1 B-07` (lintas review bank) | Batas self-review admin perlu mengetahui siapa pemilik dan pemisahan review bank/KYC. |
| `B-08` → `B-06` | Prasyarat | `§8.1 B-06` (reset/guard delete terhadap withdrawal in-flight); `§8.1 B-08` (konsekuensi perubahan status/nama KYC terhadap rekening) | Guard/hapus/reset rekening bergantung aturan konsekuensi KYC. |
| `B-11` → `B-06` | Prasyarat | `§8.1 B-06` (delete guard memeriksa status withdrawal `REQUESTED`/`PROCESSING` dan in-flight lain); `§8.1 B-11` (model status withdrawal) | Status withdrawal yang dianggap in-flight/final ditetapkan B-11. |
| `B-11` → `B-09` | Prasyarat | `§8.1 B-09` (self-review untuk approve/reject/mark-processed/recover withdrawal); `§8.1 B-11` (status/aksi operasional withdrawal) | Cakupan aksi review withdrawal yang diatur bergantung model status/aksi B-11. |
| `B-11` → `B-10` | Prasyarat | `§8.1 B-10` (opsi retry/idempotency/single in-flight); `§8.1 B-11` (opsi kriteria failed/retry/final) | Kontrak retry/idempotency mengikuti model status dan kriteria final/retry withdrawal. |
| `B-11` → `B-12` | Prasyarat | `§8.1 B-12` (pilot mode/production provider); `§8.1 B-11` (jalur `PILOT_BLOCKED`) | Perlakuan pilot dan `PILOT_BLOCKED` membutuhkan model status/path dari B-11. |
| `B-11` → `B-13` | Prasyarat | `§8.1 B-13` (cakupan event/notifikasi/audit transisi withdrawal); `§8.1 B-11` (status/transisi withdrawal) | Daftar kejadian withdrawal yang wajib diumumkan/diaudit mengikuti model status B-11. |
| `B-11` → `B-14` | Prasyarat | `§8.1 B-14` (snapshot rekening tetap setelah soft delete; retensi rekening/withdrawal); `§8.1 B-11` (status terminal/final) | Kebijakan retensi snapshot bergantung status terminal/final dan lifecycle B-11. |
| `B-06` → `B-12` | Prasyarat | `§8.1 B-12` opsi 4 (validasi bank code saat registrasi vs payout); `§8.1 B-06` (tidak ada validasi bank code saat create); `§8.1 B-12` (daftar bank mobile vs provider) | Jika validasi bank code dipindah ke registrasi, lifecycle create/review rekening terpengaruh. |
| `B-06` → `B-14` | Prasyarat | `§8.1 B-14` (snapshot tetap setelah soft delete; tidak ada cleanup/retensi); `§8.1 B-06` (soft delete/status deleted) | Retensi rekening dan snapshot bergantung lifecycle hapus/status rekening. |
| `B-16` → `B-20` | Prasyarat | `§8.1 B-20` (bypass `SystemCallerID` pada `AccountStatusCheckerDB`; mutasi `users.account_status` termasuk moderation worker); `§8.1 B-16` (ownership account status lifecycle) | Kontrak bypass dan batas penulisan status akun bergantung pemilik lifecycle account status. |
| `B-17` → `B-20` | Prasyarat | `§8.1 B-20` (bypass `SystemCallerID` pada `RoleCheckerDB` seller capability); `§8.1 B-17` (ownership role/capability) | Cakupan bypass otorisasi bergantung ownership role/capability. |
| `B-17` → `B-18` | Prasyarat | `§8.1 B-18` (`user_capabilities.resource_id`/`expires_at`; alias role legacy); `§8.2 T-03` (terkait B-18/B-17); `§8.4` I7 → B-18/T-03/U-05 | Status kontrak kolom capability dan alias role mengikuti keputusan ownership role vs capability. |
| `B-16` → `B-19` | Prasyarat | `§8.1 B-19` (deaktivasi/self-delete, sesi admin, soft-delete + revoke sessions); `§8.1 B-16` (account status lifecycle & admin account management) | Kontrak deaktivasi akun dan penempatan admin account management bergantung pemilik lifecycle status akun. |
| `B-18` → `B-19` | Prasyarat | `§8.2 T-12` (kontrak deaktivasi/sesi/legacy role; terkait B-18/B-19); `§8.4` I10/I11 → B-19, I15 → B-18/T-12 | Kontrak deaktivasi/sesi perlu konsisten dengan keputusan field/role legacy. |
| `B-16` → `B-13` | Prasyarat | `§8.1 B-13` (efek notifikasi/audit perubahan status akun oleh moderation worker/admin); `§10(6)` (T-02 setelah keputusan B-13/B-16/B-20) | Transisi status akun yang wajib diumumkan/diaudit mengikuti ownership B-16. |
| `B-20` → `B-13` | Prasyarat | `§8.1 B-13` (efek realtime/FCM/session eviction/outbox sebagai kontrak resmi Identity); `§8.1 B-20` (kontrak lintas domain FCM/realtime/outbox); `§10(6)` | Cakupan notifikasi/audit/efek lintas domain bergantung kontrak B-20. |
| `B-08` → `B-13` | Prasyarat | `§8.1 B-13` (audit/notifikasi transisi KYC/bank); `§8.1 B-08` (konsekuensi KYC terhadap rekening/withdrawal) | Kejadian lintas domain yang wajib diumumkan/diaudit mengikuti konsekuensi B-08. |

**Catatan integritas dependency:** Rujukan silang di `§8.2` (misalnya T-05/T-06 terkait `B-10`/`B-11`, T-07 terkait `B-13`/`B-11`, T-09 terkait `B-07`/`B-11`/`B-13`, T-10 terkait `B-01`/`B-03`/`B-18`, T-12 terkait `B-18`/`B-19`, T-13 terkait `B-08`) tidak menambah keputusan Owner baru; itu adalah rekomendasi teknis yang tetap menunggu keputusan Owner terkait.

---

## 3. Foundational Decisions

> **Catatan historis (penyelarasan dokumentasi):** Klasifikasi prioritas dan uraian `B-01`–`B-20` di bagian ini adalah snapshot penomoran/substansi historis sebelum keputusan Owner dikonsolidasikan; ini bukan daftar keputusan yang masih tertunda. Keputusan Owner yang berlaku dibaca dari `OWNER_DECISIONS.md` dengan ID kanonik (lihat pemetaan §6.1).

**Kriteria penempatan (REKOMENDASI URUTAN):**
- **Priority 1 — Foundational:** menentukan ownership/authority domain, semantik inti, atau aturan lintas domain yang menjadi prasyarat keputusan lain; tanpa kejelasan ini batas domain target tidak dapat ditetapkan.
- **Priority 2 — Dependent:** membutuhkan keputusan/kejelasan Priority 1; penting untuk kontrak dan desain lanjutan pada domain yang sudah dibatasi, serta sebagian membutuhkan bukti tambahan.
- **Priority 3 — Deferrable:** aturan/parameter operasional atau kesiapan yang dapat dibahas kemudian tanpa menghambat desain batas domain tahap awal; tetap harus diselesaikan sebelum implementasi terkait.

### 3.1 Priority 1 — Foundational

| ID & Judul | Alasan penempatan | Domain terdampak | Dependency | Konsekuensi jika ditunda |
|---|---|---|---|---|
| **B-01 — Makna, cakupan, dan penamaan Verification/KYC global** | Menentukan apakah KYC adalah identitas global user atau bagian selling/market authority, daftar consumer `is_kyc_verified`, cakupan gate (approval rekening bank, withdrawal, Buy/Bid, badge publik), dan status kontrak nama `seller_*`. Assessment `§8.1 B-01` dan `§10(1)` menempatkannya sebagai penentu boundary utama. | Verification/KYC, Identity/User, Bank Account, Withdrawal/Finance, Commerce (order/auction), Admin, Notification/Audit, Social/Search/Chat/Public card/sellerdisplay, platform/capability | Tidak ada prasyarat P1; **coupling** dengan `B-15`; terkait `B-07`, tetapi `B-01` tidak menetapkan ownership proses review rekening bank. Menjadi prasyarat `B-02`, `B-03`, `B-04`, `B-05`, `B-08`, `B-13`, `B-18`. | Makna gate/consumer/naming ambigu; keputusan lanjutan tentang bank, withdrawal, threshold, lifecycle, dan event KYC tidak dapat difinalkan; risiko mempertahankan atau mengubah gate/naming legacy tanpa keputusan Owner. |
| **B-02 — Semantik lifecycle KYC (`under_investigation`, `suspended`, `revoked`, `restore`, reason)** | Menentukan makna operasional 8 status KYC, termasuk state non-terminal `approved` dan transisi ke `suspended`/`revoked`/`under_investigation`/restore; assessment `§8.1 B-02` opsi 3 menautkan semantik ini ke aturan efek lintas domain. | Verification/KYC, Admin review/UI, consumer `IsUserVerifiedTx`/`publickyc`, Bank Account/Withdrawal (melalui `B-08`), audit/outbox | Prasyarat `B-01` (cakupan/consumer); menjadi prasyarat `B-08`. | Semantik downgrade/restore dan alasan tidak jelas; keputusan konsekuensi rekening/withdrawal (`B-08`) dan event/audit (`B-13`) tidak dapat ditetapkan secara konsisten. |
| **B-07 — Ownership review rekening bank, capability, dan alasan reject** | Menentukan pemilik proses review rekening (Verification vs Finance/Payout vs gabungan), capability yang dipakai, penempatan route/UI, kewajiban alasan reject, dan audit/notifikasi. Merupakan batas domain langsung antara Verification dan Finance/Bank Account (`§8.1 B-07`; `§10(1)`). Dibahas sebagai G2 segera setelah G1; bukan bagian yang ditetapkan oleh `B-01`. | Finance/Bank Account, Verification/KYC, Admin/Admin UI, platform/capability, audit/notifikasi | **Coupling** dengan `B-01`; menjadi prasyarat `B-05`, `B-06`, `B-09` | Route/capability/UI/audit review tetap tersebar lintas Verification dan Finance; lifecycle rekening (`B-06`), validasi pemilik (`B-05`), self-review (`B-09`), dan kontrak admin (`T-09`) tidak dapat dikunci. |
| **B-08 — Konsekuensi perubahan status KYC/nama legal terhadap rekening dan withdrawal** | Menetapkan aturan lintas domain yang menyangkut uang dan status in-flight: apakah KYC dicek ulang setelah approval, apakah downgrade menghentikan payout committed, dan apakah reset rekening berlaku untuk semua perubahan status/nama. Assessment `§8.1 B-08` dan `§10(1)` menandainya penentu boundary utama. | Verification/KYC, Bank Account, Withdrawal, Finance/Ledger, payout worker/webhook/reconciliation/recovery, Admin, Notification/Audit, Identity (nama legal) | Prasyarat `B-01` dan `B-02`; **coupling** dengan `B-11`; menjadi prasyarat `B-06` dan `B-13`. | Aturan dana committed, reset rekening, dan pengecekan KYC pasca-approval ambigu; desain batas Verification↔Bank↔Withdrawal dan penyelesaian race/lock tidak dapat difinalkan; risiko inkonsistensi dana/status. |
| **B-11 — Model status withdrawal, status operasional, dan jalur `PILOT_BLOCKED`** | Menentukan vocabulary dan semantik 12 status withdrawal, status mana yang final/retry/operasional, visibilitas per client (mobile/admin/work inbox), dan penyelesaian `PILOT_BLOCKED`. Berdampak langsung pada state machine, worker/webhook/reconciliation/recovery, dan kontrak klien (`§8.1 B-11`; `§10(1)`). | Withdrawal/Finance, payout worker/webhook/reconciliation/recovery, Admin, mobile, work inbox, notification/outbox, audit, monitoring/reconciliation, provider adapter | **Coupling** dengan `B-08`; menjadi prasyarat `B-06`, `B-09`, `B-10`, `B-12`, `B-13`, `B-14` | Model status dan jalur operasional tidak konsisten; keputusan retry/idempotency, delete guard rekening, self-review, notifikasi/audit, retensi, dan jalur `PILOT_BLOCKED` tertunda atau saling bertentangan; kontrak lintas app tidak dapat diselaraskan. |
| **B-15 — Ownership seller identity/market authority dan hubungan dengan KYC** | Menentukan pemilik definisi seller identity/market authority (Commerce/Seller, Identity, atau platform/capability terpusat) dan apakah KYC menjadi komponen selling authority. Assessment `§8.1 B-15` dan `§10(1)` menandainya penentu boundary utama; `§8.4` V2/I3 menautkannya dua arah dengan `B-01`. | Identity/auth, Commerce/Seller & Subscription, Verification/KYC, platform/capability, middleware, Finance/Bank/Withdrawal route gates | **Coupling** dengan `B-01`; memengaruhi `B-20` (bypass role/capability) secara tidak langsung. | Predicate seller authority tetap tersebar di beberapa package; keputusan KYC (`B-01`) tidak dapat diterjemahkan ke gate seller/bank/withdraw; perilaku seller expired/workspace dan penegakan authority tidak jelas. |
| **B-16 — Ownership account status lifecycle dan penempatan admin account management** | Menentukan pemilik transisi `users.account_status` (Identity, Governance/Moderation, Platform Admin, atau dibagi per status) dan penempatan admin account management; menjawab multiple writer yang tercatat di assessment dan menjadi prasyarat `T-01`/`T-02` (`§8.1 B-16`; `§10(1)`). | Identity & Access (auth/user), platform/admin, Governance/Moderation worker, middleware, audit/outbox, Notification | **Coupling** dengan `B-17`; menjadi prasyarat `B-13`, `B-19`, `B-20` | Multiple writer dan batas target auth/admin/moderation tidak jelas; invariant, audit, outbox, dan kontrak transisi status akun tidak dapat dirancang konsisten; `T-01`/`T-02` terblokir. |
| **B-17 — Ownership role vs capability** | Menentukan apakah role dan capability satu domain atau dua (Identity vs Platform/Governance), termasuk lokasi handler/service/invariant dan implikasi kolom `user_capabilities` legacy. Penentu boundary authorization (`§8.1 B-17`; `§10(1)`). | Identity/auth, platform/capability, platform/admin, Governance, middleware, admin UI, audit/invariant | **Coupling** dengan `B-16`; menjadi prasyarat `B-18` dan `B-20` | Kepemilikan role/capability dan lokasi invariant tidak jelas; `T-03` (ketidakselarasan `resource_id`/`expires_at`) tidak dapat diputuskan; desain otorisasi lintas admin/middleware berisiko berubah arah. |

### 3.2 Priority 2 — Dependent

| ID & Judul | Alasan penempatan | Domain terdampak | Dependency | Konsekuensi jika ditunda |
|---|---|---|---|---|
| **B-03 — Evidence KYC, permanensi NIK, retensi, dan rotasi kunci** | Kebijakan privasi/retensi data pribadi dan kontrak key management; membutuhkan kejelasan cakupan KYC (`B-01`) serta evidence `Q-06`/`U-06`/`Q-12`/`U-11`. Meskipun `§10(1)` menyebutnya penentu boundary data, keputusan ini tidak memblokir penetapan batas domain awal; harus selesai sebelum desain akhir data/storage KYC. | Verification/KYC, Identity (penghapusan akun/soft delete), Admin detail, audit/legal/compliance, operasi kunci | Prasyarat `B-01`; **koordinasi kebijakan bersama / shared privacy dependency** dengan `B-14`; membutuhkan evidence `Q-06`/`Q-12` | Retensi evidence, permanensi binding NIK tanpa FK, dan rotasi kunci belum ditetapkan; desain data/penghapusan akun berisiko mengubah kontrak atau melanggar kebijakan privasi; `T-10` terkait data sensitif KYC tidak dapat dikunci. |
| **B-04 — Aturan threshold dan cakupan KYC untuk transaksi** | Aturan bisnis threshold Buy/Bid dan cakupan transaksi; assessment secara eksplisit memisahkan perubahan gate withdrawal/bank dari threshold (`§8.1 B-04`). Bergantung pada cakupan KYC `B-01`. | Commerce (order/auction), Verification/KYC, mobile error/breadcrumb contract, Admin/config | Prasyarat `B-01`; sebagian mengacu keputusan terpisah `B-07`/`B-08` untuk gate withdrawal/bank | Threshold dan cakupan transaksi tidak final; desain gate order/auction dan kontrak error mobile belum dapat dikunci; risiko mencampur aturan threshold dengan gate bank/withdrawal. |
| **B-06 — Lifecycle rekening: add-only, edit, reject, restore, default, dan delete** | Aturan lifecycle rekening (edit, restore, reject, default, guard delete) bergantung pada pemilik review `B-07`, konsekuensi KYC `B-08`, dan status in-flight withdrawal `B-11`. | Bank Account/Finance, Withdrawal (snapshot/delete guard), Admin/Admin UI, audit/notifikasi | Prasyarat `B-07`, `B-08`, `B-11`; menjadi prasyarat `B-12` dan `B-14` | Perilaku edit/restore/default/delete dan perlindungan withdrawal in-flight belum jelas; desain lifecycle Bank Account dan guard withdraw tidak dapat difinalkan; risiko data rekening/snapshot tidak konsisten. |
| **B-09 — Batas self-review admin** | Kebijakan conflict-of-interest lintas review admin; membutuhkan kejelasan pemilik review bank `B-07` dan cakupan aksi/status withdrawal `B-11`. | Admin/otorisasi, Verification/KYC, Bank Account, Withdrawal/recovery | Prasyarat `B-07`, `B-11` | Guard self-review tidak seragam antar review KYC/bank/withdrawal/recovery; kebijakan empat-eyes/otorisasi admin belum dapat dirancang; risiko conflict-of-interest pada review dana. |
| **B-10 — Aturan uang, fee, limit, dan idempotency withdrawal** | Aturan bisnis/produk (fee, limit, floor net, retry, idempotency) bergantung pada model status/retry/final `B-11`; perubahan idempotency memengaruhi API/schema/ledger. | Withdrawal/Finance, Ledger/settlement, config platform, mobile/admin constants/UI, dokumen/report | Prasyarat `B-11`; terkait rekomendasi teknis `T-05`/`T-06` | Nilai/limit/fee dan kontrak retry/idempotency belum final; desain API withdrawal, settlement ledger, dan pengujian idempotency belum dapat dikunci; risiko ketidakselarasan validasi DB CHECK/mobile/ledger. |
| **B-13 — Cakupan notifikasi dan audit lintas domain** | Menentukan transisi/kejadian wajib diumumkan/diaudit dan apakah efek realtime/FCM/session eviction/outbox adalah kontrak resmi. Bergantung pada cakupan KYC `B-01`, konsekuensi `B-08`, status withdrawal `B-11`, status akun `B-16`, dan kontrak efek `B-20`. | Notification/Outbox, audit, Verification, Bank Account, Withdrawal, Identity, Admin, realtime/FCM/worker | Prasyarat `B-01`, `B-08`, `B-11`, `B-16`, `B-20`; terkait `T-07` | Cakupan event/audit dan atomisitas outbox tidak seragam; `T-07` tidak dapat dirancang; risiko transisi penting tanpa event/audit atau duplikasi audit. |
| **B-14 — Data sensitif dan retensi rekening/withdrawal** | Kebijakan privasi/retensi data sensitif (nomor rekening/snapshot, soft delete, snapshot terminal) bergantung pada model status terminal `B-11`, lifecycle hapus `B-06`, dan evidence legal `Q-12`/`U-11`; `§10(1)` menyebutnya penentu boundary data. | Finance/Bank Account, Withdrawal, Ledger/snapshot, Identity (user deletion), Admin/API masking, legal/compliance | Prasyarat `B-11`, `B-06`; **koordinasi kebijakan bersama / shared privacy dependency** dengan `B-03`; membutuhkan evidence `Q-12`/`U-11` | Perlindungan/retensi nomor rekening dan snapshot belum final; desain schema/enkripsi/tokenisasi/retensi dan kepatuhan privasi belum dapat difinalkan; risiko data sensitif tersimpan tanpa aturan yang disetujui. |
| **B-18 — Ownership terms acceptance, address, dan "verified" legacy fields** | Menentukan ownership terms acceptance/address serta status kontrak field/kolom legacy (`user_profiles.is_verified`, `user_capabilities.resource_id`/`expires_at`, alias role). Bergantung pada ownership role/capability `B-17`, makna KYC `B-01`, dan evidence `Q-05`/`U-05`; `§10(1)` menyebutnya penentu boundary. | Identity/auth, Identity/address, Platform/config, Governance, Commerce/Geography, Verification/legacy field, platform/capability, Admin/mobile/website contract | Prasyarat `B-01`, `B-17`; membutuhkan evidence `Q-05`; terkait `T-03`/`T-12` | Ownership terms/address dan status field legacy belum jelas; desain data model/DTO/authorization dapat mengandalkan atau menghapus kontrak yang salah; `T-03`/`T-12` tertunda. |
| **B-19 — Kontrak deaktivasi akun dan sesi admin** | Menentukan kontrak endpoint deaktivasi mobile/backend dan keamanan sesi admin (access-token-only vs refresh/logout backend). Bergantung pada ownership account status/admin `B-16`, legacy role `B-18`, dan evidence `Q-03`/`U-03`/`U-04`. | Identity/auth & user, mobile, Admin (React), keamanan sesi/token, audit/outbox | Prasyarat `B-16`, `B-18`; membutuhkan evidence `Q-03`/`U-04`; terkait `T-12` | Kontrak mobile/backend dan sesi admin tetap mismatch; desain keamanan sesi admin dan endpoint deaktivasi belum dapat dikunci; risiko drift kontrak klien berlanjut. |
| **B-20 — Kontrak lintas domain FCM/realtime/outbox dan `SystemCallerID` bypass** | Menentukan apakah efek FCM/realtime/outbox adalah kontrak resmi Identity dan batas bypass system caller. Bergantung pada ownership account status `B-16` dan role/capability `B-17`; menjadi prasyarat `B-13` dan terkait `T-04`. | Identity/auth, platform/capability, middleware, worker/outbox, realtime, FCM/notification, audit/keamanan | Prasyarat `B-16`, `B-17`; menjadi prasyarat `B-13`; sebagian membutuhkan evidence runtime `Q-02`/`U-02` | Kontrak efek lintas domain dan batas bypass tidak jelas; desain keamanan/otorisasi system caller dan isolasi efek identity tertunda; `B-13` dan `T-04` terblokir. |

### 3.3 Priority 3 — Deferrable

| ID & Judul | Alasan penempatan | Domain terdampak | Dependency | Konsekuensi jika ditunda |
|---|---|---|---|---|
| **B-05 — Validasi kepemilikan rekening bank** | Aturan validasi nama pemilik (manual admin, otomatis, provider, atau kombinasi) berada di dalam alur review yang sudah ditetapkan `B-07` dan memakai identitas legal dari `B-01`. Dapat dibahas setelah batas review bank jelas tanpa menghambat desain batas domain awal; opsi provider menambah integrasi eksternal yang perlu keputusan terpisah. | Bank Account, Verification/KYC, Admin review/UI, integrasi provider/bank (jika opsi 3/4) | Prasyarat `B-01`, `B-07` | Validasi pemilik tetap manual/operasional tanpa aturan resmi; jika kelak dipilih otomatis/provider, desain review/UI/integrasi perlu penyesuaian; tidak menghambat penetapan ownership review bank. |
| **B-12 — Pilot mode, provider production, dan daftar bank/e-wallet yang didukung** | Kesiapan operasional/provider dan daftar kanonik bank/e-wallet; sangat bergantung pada bukti eksternal `Q-08`/`Q-09`/`U-08`/`U-09`. Dapat ditunda tanpa menghambat desain batas domain awal; perlu sebelum aktivasi payout production dan validasi registrasi rekening jika itu dipilih. | Withdrawal/payout worker, provider adapter/Midtrans, Bank Account, mobile bank list, config/pilot whitelist, Admin/operasional | Prasyarat `B-11`, `B-06`; membutuhkan evidence `Q-08`/`Q-09` | Pilot/production tetap pada kondisi terkunci saat ini dan daftar bank mobile/backend belum selaras; aktivasi production dan validasi bank code tertunda; tidak memblokir desain ownership/status inti. |

---

## 4. Proposed Discussion Sequence

> **Catatan historis (penyelarasan dokumentasi):** Kelompok `G1`–`G9` dan urutan pembahasan di bagian ini adalah rencana pembahasan historis sebelum keputusan Owner diselesaikan; **bukan** pekerjaan pengambilan keputusan yang masih tertunda. Keputusan Owner yang sudah dikonsolidasikan tercatat di `OWNER_DECISIONS.md` dengan ID kanonik (pemetaan §6.1); kelompok historis ini dipertahankan sebagai catatan proses.

**REKOMENDASI URUTAN —** Kelompok disusun kecil (2–3 keputusan per sesi) agar Owner tidak menerima 20 pertanyaan sekaligus. Urutan mengikuti dependency di §2; keputusan yang berpasangan karena coupling dibahas dalam kelompok yang sama.

| Kelompok | Fokus pembahasan | Keputusan | Alasan urutan |
|---|---|---|---|
| **G1** | **Makna KYC dan seller authority** | `B-01`, `B-15` | Pasangan coupling paling dasar; menentukan cakupan/consumer KYC, naming/gate, dan pemilik seller authority. Hampir seluruh keputusan KYC/Bank/Withdrawal/Commerce/Identity berikutnya membutuhkan kejelasan ini. **G1 tidak sekaligus menetapkan keputusan tentang kepemilikan proses review rekening bank (`B-07`).** |
| **G2** | **Ownership review rekening bank** | `B-07` | Dibahas segera setelah G1 karena terkait dengan cakupan gate KYC (`B-01`), tetapi pemilik proses review/capability/alasan reject adalah keputusan tersendiri yang tidak diselesaikan oleh G1. Menjadi prasyarat `B-05`/`B-06`/`B-09`. |
| **G3** | **Account status, role, dan capability** | `B-16`, `B-17` | Dua keputusan ownership inti Identity/Admin/Platform; saling terikat dan menjadi prasyarat keputusan admin/sesi/efek lintas domain. |
| **G4** | **Semantik lifecycle KYC dan gate transaksi** | `B-02`, `B-04` | Melanjutkan `B-01`: semantik status KYC dan aturan threshold/cakupan transaksi; `B-02` menjadi prasyarat konsekuensi `B-08`. |
| **G5** | **Batas KYC ↔ Bank ↔ Withdrawal** | `B-08`, `B-11` | Dua keputusan yang saling terkait langsung: konsekuensi KYC terhadap rekening/withdrawal (`B-08`) dan model status withdrawal (`B-11`). Ownership review bank (`B-07`) sudah dibahas terpisah di G2; membahas `B-08`/`B-11` bersama mencegah aturan dana/status/reset saling bertentangan. |
| **G6** | **Lifecycle rekening, self-review, dan aturan uang** | `B-06`, `B-09`, `B-10` | Bergantung pada `B-07` (G2), `B-08`/`B-11` (G5). Permintaan/izin/parameter withdrawal dibahas setelah status dan ownership review jelas. |
| **G7** | **Data pribadi, retensi, dan legacy field** | `B-03`, `B-14`, `B-18` | `B-18` membutuhkan `B-17`; `B-03`/`B-14` adalah kebijakan privasi/retensi dengan koordinasi kebijakan bersama / shared privacy dependency dan membutuhkan evidence legal/data (`Q-05`, `Q-06`, `Q-12`, `U-05`, `U-06`, `U-11`). Tidak memblokir G1–G5, tetapi harus selesai sebelum desain data/storage final. |
| **G8** | **Efek lintas domain dan kontrak klien/admin** | `B-13`, `B-20`, `B-19` | Semua membutuhkan ownership/status/legacy dari kelompok sebelumnya. `B-13` dan `B-20` perlu dibahas bersamaan karena cakupan audit/notifikasi bergantung kontrak efek FCM/realtime/outbox. |
| **G9** | **Aturan/kesiapan yang dapat ditunda** | `B-05`, `B-12` | Bergantung pada keputusan sebelumnya dan/atau bukti provider. Dapat dijadwalkan setelah fondasi domain stabil tanpa menghambat desain tahap awal. |

**Catatan urutan:** `G1` hanya membahas `B-01` dan `B-15`; `G1` tidak menetapkan ownership proses review rekening bank (`B-07`). `B-07` dibahas pada `G2` segera setelah `G1`, sebelum keputusan yang bergantung pada kepemilikan bank review (`B-05`, `B-06`, `B-09`). Dalam setiap sesi, sampaikan hanya konteks, fakta, opsi, dan konsekuensi yang sudah tercantum di `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §8.1 untuk keputusan kelompok tersebut. Jangan menggabungkan opsi antar-keputusan atau memilih opsi untuk Owner.

---

## 5. Architecture Readiness

> **Catatan historis (penyelarasan dokumentasi):** Daftar prasyarat/readiness di bagian ini menggambarkan kondisi perencanaan sebelum keputusan Owner dikonsolidasikan; ini bukan pernyataan bahwa keputusan-keputusan tersebut masih tertunda. Status keputusan terkini ada di `OWNER_DECISIONS.md` (ID kanonik; pemetaan §6.1); klasifikasi "harus jelas sebelum..." dipertahankan sebagai catatan proses historis.

### 5.1 Keputusan yang harus jelas sebelum target architecture mulai dirancang

**REKOMENDASI URUTAN berdasarkan dependency §2:**

1. **Mutlak untuk memulai desain batas domain target:** `B-01` dan `B-15` (G1). Tanpa keduanya, makna/cakupan KYC, daftar consumer, gate, naming legacy, dan pemilik seller authority belum dapat ditetapkan; seluruh desain KYC/Bank/Withdrawal/Commerce/Identity berikutnya berisiko berubah arah. **G1 tidak menetapkan ownership proses review rekening bank (`B-07`).**
2. **Harus jelas sebelum desain review rekening bank dan keputusan yang bergantung padanya:** `B-07` (G2, dijadwalkan segera setelah G1) — prasyarat bagi `B-05`, `B-06`, dan `B-09`.
3. **Harus jelas sebelum desain batas Identity/Admin/otorisasi:** `B-16` dan `B-17` (G3).
4. **Harus jelas sebelum desain batas Verification↔Bank↔Withdrawal dan kontrak status:** `B-02` (G4), lalu `B-08` dan `B-11` (G5). `B-08` dan `B-11` khususnya saling terikat pada aturan dana committed dan status operasional.
5. **Harus jelas sebelum desain data/storage/privasi final (bukan syarat untuk memulai batas domain):** `B-03`, `B-14`, `B-18` (G7), dengan evidence yang masih belum tersedia.
6. **Harus jelas sebelum desain kontrak event/notifikasi/efek lintas domain dan sesi klien/admin final:** `B-13`, `B-20`, `B-19` (G8), serta keputusan dependent di G6 (`B-06`, `B-09`, `B-10`).

Dengan kata lain, target architecture secara utuh **tidak boleh** ditetapkan sebelum seluruh Priority 1 selesai; `P2` menjadi input wajib untuk lapisan kontrak/data masing-masing; `P3` dapat menyusul tanpa menahan desain batas domain awal.

### 5.2 Bagian yang masih dapat dirancang/dianalisis secara independen

**INFERENSI dari fakta assessment:**

- **Inventarisasi fakta dan evidence read-only:** pengumpulan bukti untuk `Q-01`–`Q-12`/`U-01`–`U-12` (schema live, seed, penggunaan field legacy, status worker/config non-secret, kontrak provider, hasil test, konkurensi) dapat disiapkan secara paralel tanpa menunggu keputusan Owner dan tanpa mengubah data/source. Hasilnya justru mengurangi ketidakpastian keputusan.
- **Inventaris kontrak client-backend (`§10(3)`):** penyusunan daftar mismatch status withdrawal, field admin/backend, endpoint deaktivasi mobile, sesi admin, daftar bank, dan DTO/field KYC dapat dilakukan sebagai inventaris faktual; penetapan kontrak finalnya tetap menunggu keputusan Owner terkait.
- **Area internal dengan single writer yang sudah jelas di laporan:** assessment mencatat bahwa `user_verifications`/evidence/binding ditulis oleh Verification, `bank_accounts` oleh Bank Account/Finance, `withdrawals` oleh Finance/Withdrawal, dan tabel ledger oleh `LedgerRepository` (`§4.9`). Fakta ini dapat menjadi bahan awal analisis internal, tetapi **bukan** penetapan boundary lintas domain atau jalur tulis aplikasi final karena masih bergantung pada `B-01`, `B-07`, `B-08`, `B-10`/`B-11`, dan keputusan ownership lainnya.
- **Catatan teknis yang tidak mengubah kebijakan:** rekomendasi teknis `T-01`–`T-14` (`§8.2`) dapat dipetakan ke keputusan Owner masing-masing sebagai daftar ketergantungan, tetapi belum boleh dilaksanakan sebelum keputusan terkait disetujui Owner.

### 5.3 Informasi yang belum tersedia dan benar-benar menghambat keputusan

**FAKTA —** Assessment mencatat seluruh perilaku runtime/live **UNVERIFIED** dan tidak ada database live, test, provider, atau client runtime yang diperiksa (`§11`). Informasi berikut adalah **BUKTI BELUM TERSEDIA** yang menghambat keputusan/verifikasi tertentu (bukan jawaban yang boleh dikarang):

| Bukti yang belum tersedia | ID terkait | Keputusan/verifikasi yang terhambat |
|---|---|---|
| Schema live, `schema_migrations`, seed `seller_withdrawal_fee_rupiah`, constraint/index aktual | `Q-01`/`U-01` | Semua asumsi constraint/schema; khususnya `B-10` (fee), `B-11` (enum status), `B-14` (kolom sensitif), `B-18` (field legacy) dan validasi baseline |
| Perilaku runtime auth/session/refresh/reuse/logout/eviction/FCM | `Q-02`/`U-02` | `B-20` (kontrak efek), `B-13` (event/efek), `B-19` (sesi admin/deaktivasi) |
| Apakah route `/users/:id/deactivate` dihapus/tertinggal dan perilaku sesi admin | `Q-03`/`U-03`/`U-04` | `B-19` |
| Dampak aktual multiple writer `users`/`user_profiles`/`account_status` dan race | `Q-04`/`U-10` | Verifikasi risiko `B-16`/`B-01`; pengujian ulang bukan pengganti keputusan ownership |
| Data/pemakaian aktual `user_profiles.is_verified`, `user_capabilities.resource_id`/`expires_at`, alias role legacy | `Q-05`/`U-05` | `B-18` (dan `B-17`/`T-03`) |
| Validasi key KYC di semua entry point, penggunaan `DecryptNIK` non-test, kebutuhan rotasi kunci | `Q-06`/`U-06` | `B-03` |
| Perilaku aktual outbox/registry/notification worker dan dead-letter/retry event | `Q-07`/`U-07` | `B-13` (dan `T-07`) |
| Aktivasi nyata worker payout/reconciliation/monitoring, pilot whitelist, config non-secret | `Q-08`/`U-08` | `B-12`, verifikasi `B-11` |
| Kontrak provider Midtrans Iris sandbox/production, signature, callback, status, bank code map | `Q-09`/`U-09` | `B-12` |
| Hasil test/CI aktual dan bukti konkurensi lock order KYC↔Bank↔Withdrawal | `Q-10`/`Q-11`/`U-10` | Verifikasi risiko `B-08` (dan `T-13`); tidak boleh disimpulkan dari source saja |
| Data sensitif live, kewajiban privasi/legal eksternal, perilaku retensi/soft delete/pemanenan NIK | `Q-12`/`U-11` | `B-03`, `B-14` |
| Kesesuaian runtime UI/admin/mobile/website dengan kontrak backend | `U-12` | Verifikasi kontrak untuk `B-11`, `B-13`, `B-19` |

**Catatan:** Research/evidence di atas tidak mengubah dokumen Phase 0.1, Phase 0.2, atau Phase 0.3 Task 01. Jika Owner mengizinkan pengumpulan bukti read-only, hasilnya menjadi input untuk keputusan terkait tanpa menetapkan keputusan terlebih dahulu.

---

## 6. Traceability

**Verifikasi cakupan:** seluruh `B-01`–`B-20` tercantum **tepat satu kali** dalam klasifikasi utama §3 (Priority 1: 8 item; Priority 2: 10 item; Priority 3: 2 item; total 20). ID dan substansi dipertahankan sesuai `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §8.1; tidak ada keputusan yang dihapus atau digabung.

| ID | Judul sesuai sumber | Sumber utama | Prioritas | Kelompok diskusi | Dependensi utama |
|---|---|---|---|---|---|
| `B-01` | Makna, cakupan, dan penamaan Verification/KYC global | Assessment §8.1 B-01 | Priority 1 | G1 | Coupling `B-15`; terkait `B-07` (G2; ownership review bank tidak ditetapkan `B-01`); prasyarat `B-02`/`B-03`/`B-04`/`B-05`/`B-08`/`B-13`/`B-18` |
| `B-02` | Semantik lifecycle KYC (`under_investigation`, `suspended`, `revoked`, `restore`, reason) | Assessment §8.1 B-02 | Priority 1 | G4 | Prasyarat `B-01`; prasyarat `B-08` |
| `B-03` | Evidence KYC, permanensi NIK, retensi, dan rotasi kunci | Assessment §8.1 B-03 | Priority 2 | G7 | Prasyarat `B-01`; koordinasi kebijakan bersama / shared privacy dependency `B-14`; evidence `Q-06`/`Q-12` |
| `B-04` | Aturan threshold dan cakupan KYC untuk transaksi | Assessment §8.1 B-04 | Priority 2 | G4 | Prasyarat `B-01`; terkait gate terpisah `B-07`/`B-08` |
| `B-05` | Validasi kepemilikan rekening bank | Assessment §8.1 B-05 | Priority 3 | G9 | Prasyarat `B-01`, `B-07` |
| `B-06` | Lifecycle rekening: add-only, edit, reject, restore, default, dan delete | Assessment §8.1 B-06 | Priority 2 | G6 | Prasyarat `B-07`, `B-08`, `B-11`; prasyarat `B-12`/`B-14` |
| `B-07` | Ownership review rekening bank, capability, dan alasan reject | Assessment §8.1 B-07 | Priority 1 | G2 | Coupling `B-01`; prasyarat `B-05`/`B-06`/`B-09` |
| `B-08` | Konsekuensi perubahan status KYC/nama legal terhadap rekening dan withdrawal | Assessment §8.1 B-08 | Priority 1 | G5 | Prasyarat `B-01`, `B-02`; coupling `B-11`; prasyarat `B-06`/`B-13` |
| `B-09` | Batas self-review admin | Assessment §8.1 B-09 | Priority 2 | G6 | Prasyarat `B-07`, `B-11` |
| `B-10` | Aturan uang, fee, limit, dan idempotency withdrawal | Assessment §8.1 B-10 | Priority 2 | G6 | Prasyarat `B-11`; terkait `T-05`/`T-06` |
| `B-11` | Model status withdrawal, status operasional, dan jalur `PILOT_BLOCKED` | Assessment §8.1 B-11 | Priority 1 | G5 | Coupling `B-08`; prasyarat `B-06`/`B-09`/`B-10`/`B-12`/`B-13`/`B-14` |
| `B-12` | Pilot mode, provider production, dan daftar bank/e-wallet yang didukung | Assessment §8.1 B-12 | Priority 3 | G9 | Prasyarat `B-11`, `B-06`; evidence `Q-08`/`Q-09` |
| `B-13` | Cakupan notifikasi dan audit lintas domain | Assessment §8.1 B-13 | Priority 2 | G8 | Prasyarat `B-01`/`B-08`/`B-11`/`B-16`/`B-20`; terkait `T-07` |
| `B-14` | Data sensitif dan retensi rekening/withdrawal | Assessment §8.1 B-14 | Priority 2 | G7 | Prasyarat `B-11`, `B-06`; koordinasi kebijakan bersama / shared privacy dependency `B-03`; evidence `Q-12` |
| `B-15` | Ownership seller identity/market authority dan hubungan dengan KYC | Assessment §8.1 B-15 | Priority 1 | G1 | Coupling `B-01`; memengaruhi `B-20` secara tidak langsung |
| `B-16` | Ownership account status lifecycle dan penempatan admin account management | Assessment §8.1 B-16 | Priority 1 | G3 | Coupling `B-17`; prasyarat `B-13`/`B-19`/`B-20` |
| `B-17` | Ownership role vs capability | Assessment §8.1 B-17 | Priority 1 | G3 | Coupling `B-16`; prasyarat `B-18`/`B-20` |
| `B-18` | Ownership terms acceptance, address, dan "verified" legacy fields | Assessment §8.1 B-18 | Priority 2 | G7 | Prasyarat `B-01`, `B-17`; evidence `Q-05`; terkait `T-03`/`T-12` |
| `B-19` | Kontrak deaktivasi akun dan sesi admin | Assessment §8.1 B-19 | Priority 2 | G8 | Prasyarat `B-16`, `B-18`; evidence `Q-03`/`U-03`/`U-04`; terkait `T-12` |
| `B-20` | Kontrak lintas domain FCM/realtime/outbox dan `SystemCallerID` bypass | Assessment §8.1 B-20 | Priority 2 | G8 | Prasyarat `B-16`, `B-17`; prasyarat `B-13`; terkait `T-04` |

**Catatan traceability tambahan:** pemetaan pertanyaan sumber ke keputusan konsolidasi tetap mengikuti `§8.4` assessment (`Identity §8.1` 1–15, `Verification §9.1` 1–12, `Bank §14` 1–16). Tidak ada pertanyaan sumber yang ditambahkan atau dihapus dalam dokumen ini.

### 6.1 Pemetaan ID historis dokumen ini ke ID kanonik `OWNER_DECISIONS.md`

**Catatan historis:** Penomoran `B-01`–`B-20` di dokumen ini mengikuti register historis `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §8.1, bukan ID kanonik `OWNER_DECISIONS.md`. Tabel ini hanya memetakan referensi untuk pembaca; substansi/urutan historis tidak diubah. Pemetaan lengkap dengan catatan ada di `PHASE_0_3_CROSS_DOMAIN_ASSESSMENT.md` §2.4.

| ID historis dokumen ini | ID kanonik terkait (`OWNER_DECISIONS.md`) | Catatan singkat |
|---|---|---|
| `B-01` | `B-01`, `B-15`, `B-04` | KYC scope/seller authority dan consequences. |
| `B-02` | `B-02`, `B-04` | Semantik lifecycle KYC dan consequences. |
| `B-03` | `B-03`, `B-14` | Evidence/NIK/retensi/key rotation. |
| `B-04` | `B-01`, `B-04` | Threshold dan cakupan KYC transaksi. |
| `B-05` | `B-05`, `B-12` | Validasi kepemilikan rekening/provider/bank list. |
| `B-06` | `B-06` | Lifecycle rekening add-only/default/delete/no restore. |
| `B-07` | `B-07` | Review KYC Verification vs review kepemilikan rekening Finance. |
| `B-08` | `B-08`, `B-11` | Konsekuensi perubahan KYC/nama legal terhadap rekening/withdrawal. |
| `B-09` | **Tidak ada ID kanonik setara** | Batas self-review admin tidak tercatat di `OWNER_DECISIONS.md`; tetap pertanyaan/opsi historis, perlu klarifikasi Owner. |
| `B-10` | `B-10`, `B-09` | Fee/limit/uang withdrawal; failure/status/retry. |
| `B-11` | `B-09`, `B-12` | Status withdrawal/operasional; pilot/provider. Bukan `B-11` kanonik (KYC requirement). |
| `B-12` | `B-05`, `B-12` | Pilot/production lock/bank list/provider. |
| `B-13` | `B-13`, `B-19` | Audit (`B-13`) vs events/notifikasi/contracts (`B-19`). |
| `B-14` | `B-14`, `B-03` | Data sensitif/retensi rekening/snapshot/KYC. |
| `B-15` | `B-01`, `B-15` | Seller authority dan KYC bukan penentunya. |
| `B-16` | `B-16` | Ownership account status lifecycle. |
| `B-17` | `B-17` | Role vs capability ownership. |
| `B-18` | `B-14`, `B-18`, `B-17` | Terms/address/legacy fields/role alias. |
| `B-19` | `B-20` | Kontrak deaktivasi/sesi admin. Bukan `B-19` kanonik (events/notifications). |
| `B-20` | `B-19`, `B-20` | Kontrak FCM/realtime/outbox (`B-19`) dan security/session/`SystemCallerID` (`B-20`). |

---

## 7. Final Recommendation

> **Catatan historis (penyelarasan dokumentasi):** Rekomendasi urutan pada bagian ini adalah catatan proses sebelum keputusan Owner diselesaikan dan dikonsolidasikan; bukan instruksi pekerjaan pengambilan keputusan yang masih tertunda. Keputusan bisnis Owner yang berlaku beserta ID kanoniknya ada di `OWNER_DECISIONS.md` (pemetaan §6.1).

**REKOMENDASI URUTAN —** Bawa kepada Owner **satu kelompok pertama saja: G1 = `B-01` dan `B-15`**, sebagai satu sesi pembahasan terpadu tentang **makna/cakupan Verification/KYC global dan ownership seller identity/market authority**. **G1 tidak sekaligus menetapkan keputusan tentang kepemilikan proses review rekening bank (`B-07`);** `B-07` dijadwalkan sebagai `G2` segera setelah `G1`.

Alasan merekomendasikan kelompok ini lebih dahulu:

1. **Kedua keputusan saling terikat secara eksplisit.** Assessment menautkan `B-01` dan `B-15` dua arah (`§8.4` V2 → B-01/B-15, I3 → B-15/B-01) dan keduanya disebut sebagai penentu boundary utama (`§10(1)`). Membahas salah satunya tanpa yang lain berisiko menghasilkan jawaban yang bertentangan.
2. **Dampaknya paling luas.** `B-01` menyentuh Verification, Bank Account, Withdrawal, Commerce, Identity/User, Admin, Notification/Audit, dan seluruh consumer public KYC; `B-15` menyentuh Identity/auth, Commerce/Seller/Subscription, platform/capability, middleware, serta gate bank/withdraw.
3. **Menjadi prasyarat langsung/tidak langsung bagi banyak keputusan lain.** Kejelasan `B-01`/`B-15` diperlukan sebagai konteks awal sebelum membahas `B-02`, `B-04`, `B-07` (dibahas terpisah di G2), `B-08`, `B-13`, `B-18`, dan sebelum menetapkan apakah KYC masuk ke seller authority.
4. **Tidak mengajukan seluruh 20 pertanyaan sekaligus.** Sesi pertama cukup menampilkan konteks, fakta, empat opsi yang sudah tercantum di `§8.1 B-01`, dan lima opsi `§8.1 B-15` beserta konsekuensi teknisnya; Owner tidak diminta memutuskan keputusan lain di luar kelompok ini. Setelah arah G1 jelas, `B-07` dijadwalkan sebagai G2 segera, sebelum G3 (`B-16`/`B-17`) dan keputusan yang bergantung pada kepemilikan bank review.

**STOP.** Dokumen ini selesai diverifikasi. Jangan melanjutkan ke Task 03, target architecture, atau implementasi; tunggu review dan persetujuan Owner.

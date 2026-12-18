# KYC Data Retention Policy Proposal — HiShumi

**Mode:** READ-ONLY investigation + rekomendasi. Tidak ada perubahan kode/database/migration/konfigurasi/perilaku. Tidak ada operasi destruktif. Rekomendasi tidak diimplementasikan di sini.
**Status dokumen:** PROPOSED-FINAL — membutuhkan persetujuan Owner (C1) + penunjukan otoritas (C2) + legal review (D1-D5) sebelum berlaku. Dokumen ini BUKAN persetujuan implementasi; tidak ada worker, hold, atau purge yang boleh dibangun darinya sampai status berubah.
**Sumber audit:** `docs/audit/SENSITIVE_DATA_RETENTION_LIFECYCLE_AUDIT.md` + investigasi implementasi aktual pada revisi kerja ini.
**Catatan worktree:** file di bawah `backend/internal/commerce`, `apps/mobile/lib/domains/commerce`, dan sebagian checkout/order sedang dimodifikasi pekerjaan paralel. Temuan ambang (§2, §5, §6) dibaca dari worktree kotor — dikutip apa adanya dan ditandai.

> **Catatan rekonsiliasi dokumen (Stage 4B–4F):** Dokumen ini adalah proposal retensi historis yang belum diimplementasikan; angka dan rekomendasi lama dipertahankan dan tidak diubah menjadi keputusan. Referensi desain yang sudah usang ditandai **SUPERSEDED** dan tidak boleh dibaca sebagai aturan aktif. Kondisi canonical saat ini: KYC identity name disimpan di `user_verifications.full_name`; review rekening adalah authority terpisah pada `bank_accounts.status` (`pending_review` / `approved` / `rejected` / `deleted`) — setiap rekening baru mulai `pending_review`, approve mensyaratkan KYC `approved`, dan perubahan nama KYC mereset rekening approved menjadi `pending_review`; withdrawal terikat `bank_account_id` dengan composite FK ownership dan approval memvalidasi rekening terikat; read API nomor rekening dimasking Stage 4C sedangkan snapshot payout internal tetap lengkap; capability `can_set_primary` berasal dari backend. Desain lama “snapshot bank pada approval KYC” dan “bank reviewed pada withdrawal” di bawah sudah tidak berlaku.

**Keputusan bisnis Owner (tidak diubah/ditafsir ulang):**
1. KYC tidak wajib saat registrasi.
2. KYC wajib ketika pengguna bertransaksi Rp1.000.000 atau lebih — **CONFIRMED BY OWNER: dihitung dari akumulasi seluruh transaksi pembelian yang berhasil diselesaikan (prior completed + kandidat ≥ Rp1.000.000), bukan nilai satu transaksi.** Bukti implementasi: `order_kyc_gate.go:60-64`, `order_repository_extensions.go:304-333`, `app_id.arb:2191-2192`. Berlaku sama untuk bid lelang.
3. Penarikan dana hanya untuk seller.
4. KYC wajib sebelum seller menarik dana.
5. Buyer tidak wajib KYC sebelum mencapai kondisi yang mewajibkannya.
6. HiShumi mempertahankan informasi minimum untuk mengenali pelanggar, termasuk setelah akun dihapus.

---

## 1. Executive Summary

- **Ambang Rp1.000.000 = AKUMULASI lifetime — CONFIRMED BY OWNER.** Aturan kanonis: `priorCompleted + candidate >= 1_000_000` (`backend/internal/commerce/order/application/order_kyc_gate.go:14,21,60-64`), dengan `priorCompleted = SUM(buyer_funded_base_amount)` order yang `completed_at IS NOT NULL` (`order_repository_extensions.go:304-333`). Berlaku sama untuk bid lelang. Copy mobile selaras ("akumulasi pembelian"). Tidak ada aturan per-transaksi di kode. Konsisten di seluruh dokumen ini.
- **Model data minimum anti-evasion sudah ada dan permanen:** `verified_nik_bindings.fingerprint` PRIMARY KEY tanpa FK ke `users` (`migrations/000001_canonical_schema.up.sql:2388-2389`). Satu NIK tidak dapat diverifikasi dua akun, bahkan setelah akun asal dihapus (`409 NIK_ALREADY_VERIFIED`).
- **Tidak ada tier sanksi ringan/berat/permanen di kode.** Yang ada: level peringatan (`info/warning/severe`, tanpa bobot), `account_status` (`active/suspended/banned`; ban permanen kecuali `UnbanUser` berkapabilitas), verifikasi `revoked` terminal, dan counter+expiry `commerce_restrictions`. Tidak ada logika eskalasi ringan→berat. Proposal di §5 bekerja dengan apa yang ada, tanpa mengarang tier.
- **Rekomendasi inti (PROPOSED-FINAL, menunggu persetujuan C1):** hapus gambar KTP/selfie + ciphertext NIK + last4 pada keputusan final + 90 hari grace; pertahankan fingerprint+binding+status+sanksi selama relevan (arsip sanksi kedaluwarsa 2 tahun); tinjau kebutuhan binding tiap 2 tahun dengan keluaran tercatat; jangan simpan seluruh profil hanya demi anti-abuse; jangan klaim UU 8/1997 mewajibkan 10 tahun foto identitas (tidak benar — §8). Angka-angka ini adalah rekomendasi teknis profesional dengan rasional di §4 — Owner menyetujui paket, bukan merancang angkanya.
- **Status keputusan:** ambang akumulasi CONFIRMED; parameter retensi = rekomendasi yang diusulkan (bukan keputusan); tersisa persetujuan paket (C1) + penunjukan otoritas (C2) dan 5 butir LEGAL REVIEW (§10-D). Tanpa ketiganya selesai, tidak ada worker penghapusan yang boleh dibangun.

---

## 2. Kondisi Implementasi Saat Ini (fakta + path:line)

### 2.1 Kapan KYC dipicu

| Pemicu | Implementasi | Bukti |
|---|---|---|
| Registrasi | Tanpa KYC; hanya Firebase + username | `auth_handler.go:73-152` (tanpa cek usia/KYC); `complete_profile_screen.dart:101` |
| Akumulasi pembelian ≥ Rp1jt | `PurchaseKYCRequired(priorCompleted, candidate) = prior + candidate >= 1_000_000`; dievaluasi saat create + completion order; bid memakai otoritas yang sama (`EvaluatePurchaseKYC`) | `order_kyc_gate.go:14,21,60-64,99-116,162-222`; `order_repository_extensions.go:304-333`; `auction_service.go:187-251` |
| Otoritas ambang | Backend penuh; mobile tidak menghitung ("backend is the only authority") | `api_error_codes.dart:20-33`; `kyc_required_presenter.dart:9-76`; error `403 KYC_REQUIRED` (`error_mapper.go:205-211`, `order_handler.go:1496-1499,1828-1831`, `auction_handler.go:1099-1102`) |
| Withdrawal seller | Boolean `approved` (GUARD 1), tanpa ambang nominal; min/maks penarikan terpisah dan tak-terkait KYC | `withdraw_service.go:278-286,383-389,419-427`; `entity/user_verification.go:237-246` |
| Buyer di bawah ambang | Short-circuit tanpa konsultasi otoritas KYC | `order_kyc_gate.go:117-119`; tes `BelowThresholdDoesNotConsultAuthority` (`order_kyc_gate_test.go:124-129`) |

Tes membuktikan akumulasi: `{0,500k→false}`, `{500k+400k→false}`, `{900k+100k→true}`, `{1M+1→true}` (`order_kyc_gate_test.go:88-101`); bid `{700k+200k→false}` (`auction_kyc_gate_test.go:86-97`). Copy mobile: "saat akumulasi pembelian Anda mencapai Rp1.000.000" (`app_id.arb:2191-2192`, `app_en.arb:923-924`).

### 2.2 Data KYC yang tersimpan

| Data | Penyimpanan | Bukti |
|---|---|---|
| Foto KTP + selfie | S3 privat `hishumi-kyc` (`ap-southeast-1`), key `kyc/{userID}/{docType}/{millis}.{ext}`; DB hanya `storage_key`; presign PUT 15 mnt, view admin 5 mnt; Lambda tidak menyentuh prefix `kyc/`; tanpa jalur hapus | `.env.example:184-188`; `config.go:115-124`; `verification_handler.go:37-39,83-138`; `admin_verification_handler.go:37-39,250-263,295-358`; `image-processor/index.js:22-35,208-213`; mobile `user_verification_repository.dart:141-150` (`UnsupportedError` hapus) |
| NIK ciphertext+nonce | `user_verifications` AES-256-GCM + nonce 96-bit + AD `hishumi.kyc.nik.v1`; kunci env 32B berbeda, fail-closed (boot exit, runtime 503); **tidak ada dekripsi di produksi** (hanya test) | `migrations/000001…:2310-2311,2315,2320-2321`; `nikcrypto.go:31-179`; `config.go:133-186`; `main.go:67-72`; `verification_document_service.go:73-137` |
| Fingerprint HMAC | `verified_nik_bindings.fingerprint` PK + `user_id` (tanpa FK) + `verified_at`; kolom pending di `user_verifications`; tidak diserialisasi ke HTTP mana pun | `migrations/000001…:2382-2389,2728-2729,3025`; `user_verification_repository.go:490-609`; `verification_service.go:851-906` |
| last4 | Hanya label bantu-tampil admin SELAMA pending/under-review; dihapus bersama paket bukti (§4.1-4.2), tidak ikut retensi panjang | `migrations/000001…:2313,2316,2323`; `verification_dtos.go:214` |
| Status/history | 8 status, `UNIQUE(user_id)`, `nik_verified_at` tak-pernah-dibersihkan; audit `admin_audit_logs` atomik; outbox `seller.verification.*` | `migrations/000001…:2299-2324,641-649,1407-1438`; `entity/user_verification.go:15-250`; `verification_service.go:192-224,275-807` |
| Sanksi | `user_warnings` (level tanpa bobot, tanpa cascade), `commerce_violations` (append-only, trigger immutable), `commerce_restrictions` (counter+expiry), `users.account_status`; resolusi via `ResolveConflictingBinding` | `migrations/000001…:969-987,2325-2339,336-340,3069,3177-3182,3451-3458`; `warning.go:28-43`; `admin_service.go:117-134,214-256,336-370`; `verification_service.go:851-906` |

### 2.3 Efek hapus akun: tidak ada yang terhapus

`SelfDeleteAccount` = `UPDATE users SET deleted_at` + revoke sesi + event + evict socket (`user_profile_service.go:278-327`). Seluruh data §2.2 bertahan; FK cascade tidak aktif saat soft-delete; binding bertahan bahkan saat hard-delete. Blokir daftar ulang: `403 ACCOUNT_DELETED` (exchange by UID/email — `auth_handler.go:167-197,551-564`), `409 USERNAME_TAKEN` dipertahankan (`auth_handler.go:100-102,915-917,963-965`), `409 NIK_ALREADY_VERIFIED` (`verification_handler.go:266-269`). Tidak ada batas percobaan KYC ulang (rejected/needs_resubmission → pending tanpa batas).

### 2.4 Yang tidak ada (terbukti absen)

Worker purge KYC; kolom `legal_hold_*` (grep nihil); versioning/lifecycle/replikasi S3 (grep nihil — hanya backup DB manual lokal `scripts/db_backup.sh:1-114`, retensi 7 hari, tanpa scheduler); penjelasan retensi di layar KYC (grep nihil — retensi hanya di dialog hapus akun `app_id.arb:389`).

---

## 3. Klasifikasi Data dan Tingkat Sensitivitas

| Kategori | Isi | Sensitivitas | Alasan |
|---|---|---|---|
| NIK (teks + ciphertext) | Nomor identitas 16 digit; tersimpan terenkripsi, tak-pernah-didekripsi di produksi | **Tinggi** | Identifier tunggal terkuat; UU PDP Psl 4(3)f (kombinasi pengidentifikasi; penjelasan: phone+IP sebagai contoh) — status "spesifik vs umum" untuk NIK tidak eksplisit di Pasal 4 → LEGAL REVIEW |
| Foto KTP | Dokumen identitas berfoto | **Sangat tinggi** | Memuat NIK + foto + data kependudukan lain; satu kebocoran = identitas penuh |
| Selfie/verifikasi wajah | Foto wajah (+ pegang KTP) | **Sangat tinggi — data spesifik** | Gambar wajah = data biometrik (penjelasan Psl 4(2)b UU PDP); pemrosesannya memicu kewajiban DPIA (Psl 34(2)b) |
| Hasil & status verifikasi | Status, alasan, reviewed_by/at, snapshot bank (hanya desain historis; **SUPERSEDED Stage 4B–4D** — review rekening kini authority terpisah pada `bank_accounts.status`) | **Sedang** | Operasional; terkait akun tetapi bukan identitas biometrik |
| Fingerprint HMAC | Hash 64-hex tak-terbalikkan (tanpa last4) | **Rendah-Sedang (tetap data pribadi)** | Bukan NIK dan tak-dapat dibalik, tetapi melekat pada subjek → tetap PDP; jangan anggap anonim. Fungsi BERBEDA dari last4: fingerprint = kunci uniqueness/anti-evasion; last4 = label bantu-tampil admin saat review — last4 tidak punya fungsi anti-evasion dan tidak ikut retensi panjang (§4.1-4.2) |
| Riwayat pelanggaran & sanksi | Warnings, violations, restrictions, account_status | **Sedang-Tinggi** | Bukan "catatan kejahatan" Psl 4(2)d (itu catatan kepolisian/pidana) — jangan samakan; tetapi sensitif reputasi |
| Relasi identitas–akun | Baris binding `{fingerprint→user_id, verified_at}` | **Sedang** | Kunci anti-evasion; akses ops saja |

---

## 4. Rekomendasi Retensi per Kategori

Format: Tujuan | Dasar kebutuhan | Durasi/kondisi hapus | Akses | Risiko hapus-cepat | Risiko simpan-lama. Semua durasi bernomor = REKOMENDASI TEKNIS yang diusulkan (rasional di bawah; menunggu persetujuan C1). Bukan angka undang-undang — tidak ada pasal yang menetapkan angka untuk data ini.

### 4.0 Jam retensi — dihitung per baris bukti/keputusan, bukan per akun

Aturan jam (prasyarat implementasi; belum ada di kode — kolom `retention_started_at` belum tersedia, fakta §2.4):

1. **Submit awal** (ciphertext+NIK+fingerprint + tiap dokumen): jam tiap baris mulai saat baris itu ditulis.
2. **Resubmit** (dari `rejected`/`needs_resubmission`): baris baru mendapat jam baru. **Presedensi guard (mengikat): guard lifecycle aktif selalu menang — jika akun masih memiliki proses KYC aktif (`pending_review`/`under_investigation`), worker DILARANG menghapus bukti KYC apa pun yang mungkin terkait dengan proses tersebut, berapa pun umur barisnya.** Selektivitas per umur baris HANYA berlaku bila tidak ada lifecycle aktif yang melindungi bukti tersebut. Jika relasi bukti lama dengan ronde aktif belum dapat dipastikan (append-vs-replace AMBIGU — `verification_document_service.go:166-185` tanpa delete baris lama; perilaku aktual wajib diverifikasi sebelum implementasi), gunakan fail-closed: jangan purge.
3. **Keputusan final** (`approved`/`rejected`): mengunci jam; grace 90 hari berjalan dari `submitted_at`/`reviewed_at` keputusan tersebut.
4. **Abandoned** (`pending_review`/`needs_resubmission` tanpa aktivitas baru): rekomendasi timeout **180 hari** sejak tulis terakhir, lalu masuk antrean hapus (tanpa hold). "Aktivitas baru" = kejadian tulis yang relevan (submit, resubmit, keputusan, perubahan legal hold); pembacaan/admin-view TIDAK memperpanjang timeout. Rasional 180 hari: 2x grace normal — memberi ruang keterlambatan pengguna tanpa menyamakan dengan penyimpanan tak-batas; angka rekomendasi, menunggu C1.
5. **Hapus akun** tidak me-reset jam (fakta §7 dipertahankan): grace berjalan dari keputusan final masing-masing baris.
6. **Investigasi/sanksi aktif atau hold**: jam dibekukan (bukan di-reset); setelah rilis, grace 90 hari baru berjalan.

### 4.1 NIK (ciphertext + nonce) — HAPUS setelah grace

- Tujuan: bukti apa yang disubmit; deteksi duplikat saat pending.
- Dasar: kepentingan sah + keamanan (UU PDP Psl 20(2)f, 35, 39). Setelah binding terbentuk, uniqueness hanya butuh fingerprint.
- Durasi: keputusan final + grace **90 hari (G_cipher, diusulkan — menunggu C1)** untuk pengajuan ulang/peninjauan ulang/investigasi; hapus bersama gambar (§4.2) kecuali legal hold. Jam dihitung per baris sesuai §4.0 (submit → jam baris; resubmit → jam baru + perlindungan ronde aktif; abandoned → §4.0 butir 4). Rasional 90 hari: mencakup 2–3 siklus review admin + jendela sengketa order (auto-complete/expiry berjalan mingguan), selaras dengan jendela operasional 30-hari yang sudah ada (trash/notifikasi/outbox) tanpa menyamai penyimpanan tak-terbatas; cukup pendek untuk memenuhi asas minimisasi UU PDP Psl 16(2)a–b.
- Akses: tidak ada pembaca produksi (fakta) — tidak perlu dibuka.
- Risiko hapus-cepat: pengajuan ulang tanpa bukti pendukung (mitigasi: grace + hold). Risiko simpan-lama: honeypot NIK terenkripsi; kunci global bocor = seluruh NIK terbuka.

### 4.2 Foto KTP + selfie — HAPUS setelah grace, kecuali hold

- Tujuan: keputusan visual + bukti sengketa/fraud.
- Dasar: sama dengan §4.1. **Bukan** UU 8/1997 (Psl 11 hanya dokumen keuangan; §8).
- Durasi: keputusan final + grace **90 hari (G_img, diusulkan — menunggu C1)**; sengketa/investigasi/sanksi aktif → hold sampai penutupan + 90 hari. Jam dihitung per baris sesuai §4.0; dokumen ronde aktif (`pending_review`/`under_investigation`) tidak boleh masuk antrean hapus. Rasional: sama dengan G_cipher (satu pemicu penghapusan untuk paket bukti visual+sandi+last4 agar tidak terpisah); wajah adalah data yang tak-dapat-diganti sehingga jendela disimpan sesingkat yang masih operasional.
- Akses: admin review berkapabilitas, presign 5 mnt (sudah benar — pertahankan).
- Risiko hapus-cepat: kehilangan bukti visual (mitigasi: ciphertext+metadata tetap selama grace; hold mengunci). Risiko simpan-lama: kebocoran biometrik yang tak-dapat diganti (wajah ≠ password).

### 4.3 Hasil & status verifikasi — PERTAHANKAN selama relevan

- Tujuan: gate payout, audit, riwayat keputusan.
- Dasar: kewajiban perekaman (UU PDP Psl 31), akuntabilitas (Psl 47), penegakan.
- Durasi: selama akun ada + pasca-hapus sebagai riwayat (ikut binding); `nik_verified_at` tidak dibersihkan (fakta).
- Akses: self (status), admin, payout gate (boolean).

### 4.4 Fingerprint + binding — PERTAHANKAN (satu-satunya retensi panjang; last4 TIDAK ikut)

- Tujuan: cegah NIK dipakai ulang (kebenaran #5/#6).
- Dasar utama (untuk dinilai counsel): kepentingan sah + uji keseimbangan terdokumentasi (UU PDP Psl 20(2)f, 35, 39) — pengendalian fraud/anti-evasion sebagai kepentingan sah pengendali dengan memperhatikan tujuan, kebutuhan, dan keseimbangan hak subjek data. Pengecualian penegakan hukum (Psl 15(2)/50) hanya KANDIDAT yang harus dikonfirmasi counsel — frasa tersebut lazim dibaca sebagai penegakan oleh aparat, belum tentu mencakup anti-fraud swasta; jangan menjadikannya dasar yang dianggap pasti.
- Durasi: dipertahankan selama tujuan anti-evasion berlaku (keputusan bisnis #6); **tinjauan kebutuhan tiap 2 tahun (diusulkan — menunggu C1)** — Owner menilai ulang proporsionalitas dan mencatat hasilnya. Rasional 2 tahun: cukup lama agar tidak menjadi beban operasional, cukup rutin untuk memenuhi akuntabilitas (UU PDP Psl 47) dan asas minimisasi.
- Keluaran tinjauan WAJIB tercatat (salah satu): (a) pertahankan + alasan tertulis; (b) persempit (mis. hapus sisa status lama/last4 bila masih ada); atau (c) hapus binding dengan prosedur pelepasan yang ditetapkan counsel (termasuk pemberitahuan Psl 45 bila masih memungkinkan). Tinjauan tanpa keputusan terdokumentasi dianggap tidak memenuhi akuntabilitas Psl 47.
- Akses: `FindBindingByFingerprint` saja; tanpa log, tanpa ekspos ke user lain (sudah ditegakkan).
- last4 dikecualikan dari bagian ini: last4 dihapus bersama ciphertext/gambar (§4.1-4.2) dan hanya dipertahankan selama status `pending_review`/`under_investigation` bila masih diperlukan untuk proses verifikasi berjalan.
- Risiko hapus: NIK pelanggar bebas dipakai ulang (tujuan #6 gagal). Risiko simpan: sidik identitas permanen → wajib tinjauan + dasar tertulis.

### 4.5 Riwayat pelanggaran & sanksi — PERTAHANKAN selama relevan, arsipkan yang kedaluwarsa

- Aktif (suspend/ban berjalan, restriction berlaku, investigasi): pertahankan penuh + legal hold otomatis.
- Kedaluwarsa/tutup tanpa sengketa: arsip ringkas (jenis, tanggal, putusan) selama **2 tahun pasca-penutupan (A_sanction, diusulkan — menunggu C1)** untuk residivis; detail penuh mengikuti nasib baris sanksi (tetap dapat dibaca via binding selama relevan, lalu diarsipkan). Rasional 2 tahun: jendela residivisme yang proporsional untuk marketplace (satu-dua siklus musim belanja tahunan), tanpa mengklaim daluwarsa hukum tertentu.
- Akses: admin berkapabilitas; ringkasan arsip untuk review residivis; tidak ke pengguna lain.
- **Pengecualian eksplisit (CR-2):** aturan 2 tahun TIDAK berlaku untuk sanksi yang masih ditegakkan — ban permanen (kecuali `UnbanUser`), suspend berjalan, `commerce_restrictions` yang belum lewat `restricted_until`, investigasi terbuka, dan `revoked` KYC. Sanksi semacam itu dipertahankan penuh + hold sampai penegakannya berakhir; definisi "kedaluwarsa" per jenis: `banned` = tidak pernah kedaluwarsa kecuali di-unban; `suspended` = sampai status dipulihkan; restriction = lewat `restricted_until`; warning = lewat `expires_at` atau di-revoke.

---

## 5. Mekanisme Anti-Sanction Evasion

Pertahanan berlapis (tidak bergantung pada satu titik):

1. **Binding permanen (lapis identitas).** `verified_nik_bindings.fingerprint` PK tanpa FK (`migrations/000001_canonical_schema.up.sql:2388-2389`). NIK yang sudah terverifikasi tidak dapat diverifikasi akun lain, bahkan setelah akun asal dihapus - terbukti `TestNIKBinding_SurvivesUserDeletionAndBlocksSecondAccount`.
2. **Blokir daftar ulang (lapis akun).** Soft-delete + `403 ACCOUNT_DELETED` saat exchange (`auth_handler.go:167-197,551-564`); username lama tetap `409 USERNAME_TAKEN` (`auth_handler.go:100-102,915-917`); profil publik deleted menjadi 404 non-bocor (`user_profile_service.go:334-354`).
3. **Gate transaksi (lapis aksi).** Akun baru tanpa KYC tidak bisa melewati ambang akumulasi (`403 KYC_REQUIRED`); saat mencoba KYC dengan NIK lama → `409 NIK_ALREADY_VERIFIED` (`verification_handler.go:266-269`). Jalur evasi "hapus lalu daftar baru lalu verifikasi" tertutup di titik ini.
4. **Resolusi sanksi (lapis review).** `ResolveConflictingBinding` + sinyal `duplicate_identity_binding` di admin GetDetail (`verification_service.go:851-906`; `admin_verification_handler.go:278-303`) memungkinkan reviewer membuka riwayat sanksi akun asal via query `user_id`-keyed yang tetap terbaca pasca-hapus (terbukti tes integrasi resolver).
5. **Ban permanen (lapis status).** `banned` tidak dapat di-restore (`admin_service.go:162-185,336-370`; `moderation_event_handler.go:969-979`); `revoked` KYC terminal (`entity/user_verification.go:15-35`); keduanya bertahan lewat soft-delete.

Tidak ada tier ringan/berat di kode - proposal tidak mengarangnya. Pembedaan operasional yang didukung fakta: sanksi **aktif** (hold penuh) vs **kedaluwarsa** (arsip ringkas 2 tahun). Keputusan eskalasi kasus-per-kasus tetap wewenang reviewer berkapabilitas + (bila perlu) Owner.

---

## 6. Siklus Hidup Data KYC (9 kondisi)

| Kondisi | Data dibuat/berubah | Data dihapus | Keterangan |
|---|---|---|---|
| Pengguna baru mendaftar | Tanpa data KYC; hanya Firebase + username | - | Non-KYC bebas tanpa profiling (keputusan #1, #5) |
| Pengguna belum wajib KYC | Tanpa data KYC; transaksi di bawah ambang short-circuit tanpa baca otoritas | - | `order_kyc_gate.go:117-119`; tes `BelowThresholdDoesNotConsultAuthority` |
| Mencapai syarat wajib KYC | Submit: ciphertext+nonce+fingerprint+last4 + 2 dokumen; status pending | - | `verification_document_service.go:103-189`; presign TTL 15 mnt |
| KYC berhasil | Binding atomik + `nik_verified_at` + snapshot bank + audit + outbox; retensi G (rekomendasi, belum berjalan) mulai jalan pasca-persetujuan (**snapshot bank di sini SUPERSEDED Stage 4B–4D:** review rekening terpisah dari approval KYC) | - | `verification_service.go:289-404` |
| KYC gagal | Status rejected/needs_resubmission + alasan wajib; data tetap; resubmit menimpa NIK pending; tanpa batas percobaan | - | `entity/user_verification.go:26-35,117-174`; `SetPendingNIKTx:490-516` |
| Transaksi | Gate baca status boolean; snapshot order/ledger tak-terkait retensi KYC | - | GUARD payout; `order_kyc_gate.go:99-191` |
| Seller withdrawal | Cek `approved` + bank reviewed; snapshot payout immutable (**“bank reviewed” SUPERSEDED Stage 4B–4D:** withdrawal mengikat `bank_account_id`; approval memvalidasi rekening terikat milik seller, aktif, dan `approved`; snapshot payout internal tetap immutable) | - | `withdraw_service.go:419-469` |
| Terkena sanksi | Hold otomatis pada paket identitas + sanksi terkait (rekomendasi — belum ada di kode) | - | Rekomendasi §4.5 + §7 |
| Hapus akun | Tidak ada yang terhapus (semua §2.2 bertahan); blokir daftar ulang aktif | - | `user_profile_service.go:278-327` |
| Daftar ulang | NIK lama → 409; UID/email lama → 403; username lama → 409 | - | §5 lapis 2-3 |

---

## 7. Penghapusan Akun dan Pendaftaran Ulang

**Fakta hapus akun:** soft-delete + revoke sesi + event + evict (`user_profile_service.go:278-327`); idempoten; pasca-hapus fail-closed (401/403/404 per lapisan). Seluruh data KYC, bank, transaksi, media, chat bertahan. Dialog hapus akun sudah jujur (penonaktifan + retensi identitas/sanksi, `app_id.arb:389`).

**Retensi pasca-hapus (rekomendasi):** binding+fingerprint+status+sanksi mengikuti §4.3-4.5; gambar+ciphertext mengikuti grace-nya sendiri-sendiri (G_img/G_cipher berjalan dari keputusan final, TIDAK di-reset oleh hapus akun - jika grace sudah lewat saat hapus, paket bukti masuk antrean hapus; binding/sanksi tetap). Rasional: hapus akun tidak boleh mempercepat hilangnya bukti yang sedang dalam grace/hold, dan tidak boleh menghapus kunci anti-evasion.

**Pendaftaran ulang (rekomendasi):** pertahankan 4 lapis blokir §5 apa adanya; tanpa masa kedaluwarsa blokir NIK/UID/email/username (blokir adalah konsekuensi keputusan #5/#6, bukan retensi data). Pengecualian hanya lewat jalur formal yang sudah ada (unban/re-review berkapabilitas), bukan lewat waktu.

**Persyaratan desain purge & hold (prasyarat implementasi — BELUM tersedia di kode, fakta §2.4):**

1. Two-phase purge per baris dengan tiga tingkat kepastian yang dibedakan (HEAD 404 saja TIDAK membuktikan unrecoverable): tandai `pending_purge` → hapus S3 → verifikasi → hapus baris DB + nonce/ciphertext/last4 dalam satu transaksi → tulis audit log (mencatat tingkat yang tercapai) + notifikasi subjek (Psl 45). Tingkat yang dicatat: **Inaccessible** (akses aplikasi/DB/key sudah tidak tersedia, tetapi bytes mungkin masih ada), **Deleted** (key tak-dapat-diakses DAN pemeriksaan versi objek menunjukkan tidak ada versi aktif yang dapat dipulihkan normal), **Unrecoverable** (tidak ada salinan dari versioning, replikasi, maupun backup setelah jendelanya berakhir). Standar keberhasilan purge = Deleted; Unrecoverable TIDAK boleh dijanjikan sebelum versioning, replikasi, dan backup diverifikasi (prasyarat B6). Kegagalan di tengah = status tetap + retry TERBATAS ber-idempotency-key (batas + backoff ditetapkan saat implementasi); kegagalan S3 berulang → antrean pemeriksaan manual + audit; data TIDAK PERNAH ditandai terhapus jika penghapusan S3 gagal; tidak ada status "setengah terhapus".
2. Guard dalam transaksi yang sama dengan eksekusi: lewati baris bila status `pending_review`/`under_investigation`, hold aktif, atau akun terkait baru saja resubmit (cek ulang fingerprint pending). Mutex per user + idempotency key per baris; eksekusi ganda dan balapan resubmit tidak boleh menghapus bukti ronde aktif. Presedensi §4.0 butir 2 berlaku: guard lifecycle aktif mengalahkan selektivitas umur baris.
3. Urutan hold anti-race (persyaratan desain, BELUM tersedia di kode): cek-hold → tandai → **cek-ulang hold tepat sebelum S3 DELETE** → eksekusi. Pemeriksaan akhir memakai mekanisme concurrency-safe/compare-and-set (batal bila flag hold berubah sejak penandaan); hold yang dibuat kapan pun SEBELUM verifikasi akhir memenangkan keputusan dan membatalkan purge baris tersebut. Pemicu hold TERTUTUP: sengketa terbuka, investigasi, sanksi aktif, permintaan aparat. Rilis hold → grace 90 hari baru berjalan (bukan hapus seketika). Setiap pasang/lepas hold tercatat (siapa, kapan, alasan, perkara).
4. Purge tidak pernah menyentuh: binding/fingerprint, status/history, sanksi aktif/arsip, ledger/transaksi/snapshot payout — ditegakkan lewat negative test pada implementasi nanti.

---

## 8. Kepatuhan Hukum

Sumber resmi: JDIH Komdigi (UU 27/2022, PP 71/2019), Kemenkeu fiskal PDF + BPHN (UU 8/1997). Semua kutipan di bawah dari teks resmi; interpretasi ditandai.

### 8.1 UU 27/2022 PDP — berlaku penuh sejak 17 Okt 2024 (Psl 74)

| Ketentuan | Isi | Relevansi KYC |
|---|---|---|
| Psl 4(2)b + penjelasan | Data biometrik = data fisik/fisiologis termasuk gambar wajah | Selfie/foto KTP = data spesifik → proteksi + DPIA lebih tinggi |
| Psl 4(3) | Data umum: nama lengkap; data kombinasi pengidentifikasi | Nama lengkap = umum; NIK: tidak disebut eksplisit → LEGAL REVIEW (D1) |
| Psl 5-14 | Hak subjek: informasi, perbaiki, akses+salinan, hapus/musnahkan, tarik persetujuan, keberatan otomatis, batasi, gugat+ganti rugi, portabilitas | Fondasi DSR; dilaksanakan via kanal tercatat (Psl 14) |
| Psl 15(2), 50 | Pengecualian hak/penghapusan untuk penegakan hukum, dst. | Kandidat dasar (D2) — bukan dasar pasti: jadikan kepentingan sah + uji keseimbangan (Psl 20(2)f) sebagai dasar utama yang dinilai counsel |
| Psl 16(2)a-b,g | Prinsip: terbatas-spesifik-sah-transparan; sesuai tujuan; musnahkan setelah retensi/permintaan kecuali diatur lain | Fondasi grace-then-delete; melarang simpan-selamanya-tanpa-tujuan |
| Psl 20(2) | 6 dasar pemrosesan (persetujuan, kontrak, kewajiban hukum, vital, publik, kepentingan sah) | Rekomendasi: persetujuan eksplisit (saat submit) + kepentingan sah keamanan/anti-fraud |
| Psl 21 | Info wajib saat berbasis persetujuan: legalitas, tujuan, jenis+relevansi, **jangka waktu retensi**, rincian, jangka pemrosesan, hak | Mewajibkan pengungkapan retensi di UX/persiapan DSR — belum ada di layar KYC (fakta §2.4) |
| Psl 25 | Data anak: khusus + wajib persetujuan ortu/wali | Relevan karena batas usia tanpa penegakan (risiko terpisah; di luar scope retensi) |
| Psl 31, 32, 45, 47 | Perekaman kegiatan; akses 3x24 jam; pemberitahuan hapus/musnah; akuntabilitas | Fondasi audit trail + notifikasi penghapusan |
| Psl 34(2)b,e | DPIA wajib bila pemrosesan berisiko tinggi: data spesifik, pencocokan/penggabungan | KYC (wajah = biometrik spesifik + pencocokan NIK) memenuhi pemicu di atas kertas — perlakukan DPIA sebagai prasyarat yang hampir pasti wajib; ruang lingkup dan penerapan dikonfirmasi counsel — D5 |
| Psl 42-44 | Akhiri saat retensi/tujuan tercapai/permintaan; hapus bila tak-diperlukan/ditarik/diminta/melawan hukum; musnahkan saat retensi habis-per-jadwal/permintaan/tak-terkait-perkara/melawan hukum | Fondasi matriks §4; "musnahkan" = tak-dapat-identifikasi-lagi (penjelasan Psl 44) |
| Psl 57-58, 65-73 | Sanksi administratif (termasuk denda s.d. 2% pendapatan tahunan) + pidana memperoleh/mengungkapkan/memakai/memalsukan data | Insentif kepatuhan; larangan keras penyalahgunaan NIK oleh siapa pun |

### 8.2 PP 71/2019 PSTE — masih berlaku

Psl 14: musnahkan/hapus kecuali masa retensi menurut ketentuan. Psl 15-18: hak hapus atas data tak-relevan; mekanisme penghapusan wajib memuat (a) saluran komunikasi, (b) fitur penghapusan oleh pemilik data, (c) pendataan permintaan; permohonan yang ditolak dapat ke pengadilan. Implikasi: kanal DSR + fitur hapus + log permintaan adalah kewajiban PSE — disiapkan di implementasi (C2), bukan opsional selamanya.

### 8.3 UU 8/1997 — 10 tahun HANYA dokumen keuangan

Psl 11(1): catatan (Psl 5), bukti pembukuan (Psl 6), data pendukung admin-keuangan (Psl 7(2)a) wajib 10 tahun sejak akhir tahun buku. Psl 11(2): 7(2)b sesuai kebutuhan perusahaan. Psl 11(3-4): dokumen lain sesuai nilai guna + jadwal retensi pimpinan. Foto KTP/selfie/ciphertext NIK BUKAN ketiganya → tidak ada kewajiban 10 tahun. **Dilarang mengklaim sebaliknya.** Jadwal retensi tertulis pimpinan (Psl 11(4)) adalah praktik yang direkomendasikan untuk kebijakan ini.

### 8.4 Batas klaim (jujur)

Angka 90 hari / 2 tahun / 2 tahunan = rekomendasi operasional §4, BUKAN angka undang-undang. Klaim kepatuhan yang dapat dibuktikan hari ini: enkripsi+AAD, kunci fail-closed, akses berkapabilitas, presign pendek, tanpa ekspos NIK/fingerprint, audit atomik, copy jujur. Klaim yang BELUM dapat dibuktikan: penghapusan terjadwal, DSR penuh, DPIA, Lembaga PDP putusan.

---

## 9. Risiko dan Trade-off

| Keputusan | Risiko jika terlalu cepat/pendek | Risiko jika terlalu lama | Mitigasi dalam proposal |
|---|---|---|---|
| Hapus gambar 90 hari | Pengajuan ulang/investigasi butuh bukti visual | Kebocoran biometrik tak-tergantikan | Hold otomatis; ciphertext+metadata tetap selama grace |
| Hapus ciphertext 90 hari | Tak-dapat verifikasi ulang bukti submit | Honeypot NIK; kunci global = single point | Grace + hold; fingerprint tetap untuk uniqueness |
| Binding permanen | Sidik identitas tak-terhapuskan | NIK pelanggar dipakai ulang (tujuan #6 gagal) | Tinjauan 2 tahunan + dasar tertulis; akses ops saja |
| Arsip sanksi 2 tahun | Residivis tak-terdeteksi | Stigma berkepanjangan | Ringkas (bukan detail penuh); aktif vs arsip dipisah |
| Tanpa tier sanksi | Perlakuan seragam untuk kasus beda | Mengarang tier = kebijakan palsu | Keputusan kasus-per-kasus oleh reviewer berkapabilitas |
| Backup 7 hari vs hapus | Salinan di backup bertahan mengikuti siklus backup | Klaim hapus total tidak benar | Verifikasi versioning/lifecycle + cakupan backup sebelum klaim tuntas |

Risiko lintas: kunci enkripsi global (kompromi = seluruh ciphertext terbuka) - di luar scope retensi, catat untuk hardening kunci/rotasi terpisah. Backup DB di luar repo (tak-terbukti) - legal review harus mencakup cakupan penghapusan pada backup produksi.

---

## 10. Owner Decision Register — hasil triase final

### A. Sudah diputuskan Owner (CONFIRMED)

- **A1. Ambang = akumulasi pembelian terselesaikan** (keputusan #2). Konsisten kode + copy. Tanpa tindak lanjut.
- **A2. Anti-evasion permanen** (keputusan #5/#6): binding bertahan; hapus akun tidak membebaskan NIK; sanksi terkoneksi.
- **A3. Aturan internal tidak diumumkan; UI hanya menjelaskan KYC saat relevan** (fakta: grep UI nihil).

### B. Rekomendasi teknis PROPOSED-FINAL (belum disetujui — menunggu C1)

- **B1. Grace 90 hari** gambar + ciphertext (§4.1-4.2).
- **B2. Arsip sanksi kedaluwarsa 2 tahun** (§4.5).
- **B3. Tinjauan binding tiap 2 tahun** (§4.4).
- **B4. Legal hold otomatis** + rilis pasca-penutupan + grace (§7).
- **B5. Redaksi publik** jujur (sudah di dialog hapus akun).
- **B6. Verifikasi backup/versioning sebagai prasyarat (bukan fakta):** pastikan versioning S3 mati (atau lifecycle-deny bila menyala), petakan lifecycle/replikasi bucket produksi, petakan cakupan backup DB produksi + siklusnya, dan definisikan bukti penghapusan (audit log + verifikasi baca-gagal + notifikasi Psl 45). Keadaan aktual belum terverifikasi di repo (fakta §2.4) — jangan mengklaimnya sampai diverifikasi.

### C. Benar-benar perlu keputusan Owner (2 butir)

- **C1. Persetujuan paket kebijakan ini** (terima semua parameter B1-B6 atau sesuaikan angkanya).
- **C2. Penunjukan otoritas legal-hold & DSR** (peran yang berwenang + penasihat hukum untuk §10-D). Sub-keputusan C2: pemisahan kewenangan pemasangan vs pelepasan hold (satu peran dengan audit, atau maker-checker untuk hold sensitif) — ditetapkan Owner, bukan oleh dokumen ini.

### D. Wajib legal review (5 butir)

- **D1. Klasifikasi NIK** (Psl 4 UU PDP).
- **D2. Proporsionalitas binding permanen** (Psl 16, 20(2)f, 44-45, 50).
- **D3. Retensi fiskal/bea** (PP 80/2019 / pajak atas data transaksi-identitas).
- **D4. Aturan pelaksana terbaru** (PP 33/2026 dilaporkan berlaku Jan 2027; DSR 3x24 jam; DPIA).
- **D5. Pemicu DPIA formal** (Psl 34: biometrik + pencocokan NIK).

Tanpa C1 + C2 dan tanpa D selesai: tidak ada worker, tidak ada klaim kepatuhan baru.

---

## 11. Penutup — paket siap tinjau

### Kebijakan yang direkomendasikan (proposed-final — menunggu persetujuan C1; dokumen ini bukan persetujuan)

1. Gambar KTP/selfie + ciphertext NIK + last4: hapus pada keputusan final + 90 hari (jam per baris, §4.0; abandoned → §4.0 butir 4), kecuali legal hold (hold → hapus 90 hari pasca-penutupan).
2. Fingerprint + binding: satu-satunya retensi panjang anti-evasion; akses ops; tinjau tiap 2 tahun dengan keluaran tercatat.
3. Status + audit + outbox: dipertahankan selama relevan.
4. Sanksi aktif: penuh + hold (dikecualikan dari arsip 2 tahun); sanksi yang sudah berakhir/ditutup: arsip ringkas 2 tahun; tanpa profil penuh.
5. Threshold: akumulasi lifetime (CONFIRMED); backend satu-satunya otoritas.
6. Daftar ulang: 4 lapis blokir; tanpa multi-account detection untuk non-KYC.

### Keputusan Owner yang sudah final

A1 (akumulasi), A2 (anti-evasion permanen), A3 (non-pengumuman) + keputusan bisnis #1-#6 tugas induk.

### Menunggu legal review

D1-D5: klasifikasi NIK, proporsionalitas binding, retensi fiskal, PP 33/2026, DPIA.

### Persiapan implementasi setelah persetujuan (berurutan, belum dikerjakan)

1. C1 + C2 + D selesai.
2. Skema: `retention_started_at`, `legal_hold_*`; jadwal retensi tertulis pimpinan (praktik Psl 11(4) UU 8/1997).
3. Worker hapus KYC (S3 `PresignDELETE` + hapus baris + audit + notifikasi Psl 45) dengan pengecualian hold; tanpa sentuh binding/sanksi/ledger.
4. Perkakas admin (hold/rilis/pratinjau) + uji batas (race, idempoten, fail-closed).
5. DSR: kanal `privacy@hishumi.com` + tiket dengan triase per jenis hak — 3x24 jam untuk perbaikan/akses/penarikan persetujuan/pembatasan (Psl 30/32/40/41; hitung sejak permintaan tercatat diterima); penghapusan/pemusnahan/portabilitas mengikuti ketentuan PP pelaksana (D4) + pendataan setiap permintaan (PP 71/2019 Psl 18(2)c; UU Psl 31). SLA internal sementara untuk hapus/musnah dapat menjadi agenda Owner + counsel (bukan SLA undang-undang — jangan menyatakannya sebagai kewajiban statutori). Redaksi Privacy Policy/UX final memuat jangka waktu retensi (wajib Psl 21) — belum ada di layar KYC (fakta §2.4).
6. Bukti: uji integrasi retensi + residue sweep + laporan penutupan.
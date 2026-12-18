# KYC Identity & Anti-Abuse Lifecycle — Convergence Record

**Mode:** Focused implementation on approved business truth. No global audit, no Privacy Policy rewrite, no transaction/ledger/subscription changes.
**Business truth (Owner):** satu identitas terverifikasi ↔ satu akun; non-KYC bebas tanpa multi-account detection; KYC wajib di ambang Rp1.000.000+ (per-transaksi vs akumulasi belum diputus — tidak diubah di sini) dan sebelum seller withdrawal (seller-only); binding tetap dikenali pasca-hapus; riwayat sanksi relevan tetap terkoneksi; aturan internal tidak diumumkan di UI; UI hanya menjelaskan KYC saat relevan.
**Parallel work:** checkout/order files (`order_creation_service*.go`, `order_handler.go`, checkout provider/repo, `api_error_codes.dart`) were already modified by others — untouched. New mobile test file `backend/tests/checkout_idempotency_token_refresh_integration_test.go` — untouched.

> **Catatan rekonsiliasi dokumen (Stage 4B–4F):** Dokumen ini adalah rekaman historis convergence slice lama, bukan spesifikasi perilaku canonical saat ini. Temuan dan klaim historis dipertahankan sebagai bukti; bagian yang sudah digantikan implementasi canonical ditandai **SUPERSEDED** dan tidak boleh dibaca sebagai aturan aktif. Kondisi canonical saat ini: KYC identity name disimpan di `user_verifications.full_name`; review rekening adalah authority terpisah pada `bank_accounts.status` (`pending_review` / `approved` / `rejected` / `deleted`) — setiap rekening baru mulai `pending_review`, approve mensyaratkan KYC `approved`, dan perubahan nama KYC mereset rekening approved menjadi `pending_review`; withdrawal terikat `bank_account_id` dengan composite FK ownership dan approval memvalidasi rekening terikat; read API nomor rekening dimasking Stage 4C sedangkan snapshot payout internal tetap lengkap; capability `can_set_primary` berasal dari backend.

---

## 1. Canonical Authority

| Concern | Single authority | Evidence |
|---|---|---|
| Keunikan identitas | `verified_nik_bindings.fingerprint` PRIMARY KEY (HMAC-SHA256 hex, `migrations/000001_canonical_schema.up.sql:2728-2729,2386`) | DB constraint, bukan validasi UI |
| Atomicity balapan | `BindNIKTx` `INSERT … ON CONFLICT DO NOTHING` + baca pemenang (`user_verification_repository.go:539-572`; komen "PRIMARY KEY is race-proof authority") | `TestBindNIK_ConcurrentApprovalsAllowExactlyOneIdentity` |
| Hubungan identitas–akun | Baris binding `{fingerprint → user_id, verified_at}` tanpa FK ke `users` (`000001:2388-2389`) | `TestNIKBinding_SurvivesUserDeletionAndBlocksSecondAccount` |
| Status lifecycle KYC | `user_verifications.status` (8 status, `entity/user_verification.go:15-250`) | `GetStatus`/`GetVerificationWithUsername` |
| Bukti vs uniqueness | Dipisah: uniqueness = binding; bukti = `verification_documents` (storage_key saja) | Komen `verification_document_repository.go:13-30` |
| Otoritas payout | `HasPayoutAuthority()==approved` (`entity:237-241`), dipakai `WithdrawService` GUARD 1+5 | Tidak diubah |
| Sanksi | Tetap keyed `user_id` (`user_warnings`, `commerce_restrictions/violations`, `users.account_status`); binding adalah jembatan resolusi, bukan registry kedua | `ResolveConflictingBinding` + §5 |

Tidak ada identity registry kedua: grep `verified_nik_bindings|identity_registry|nik_registry` di `backend/internal` hanya mengenai tabel kanonis + tesnya. Tidak ada fallback/compat path.

## 2. Identity Lifecycle

1. Kumpul: form + kamera KTP/selfie → presign PUT (`POST /verification/documents/upload-url`) → `POST /verification/submit {full_name,national_id,ktp_storage_key,selfie_storage_key}`.
2. Validasi format-only 16 digit (`canonical_nik_validator.go:19-40`, `nikcrypto.go:127-141`); tanpa cek Dukcapil.
3. Pending: enkripsi AES-256-GCM + nonce, fingerprint HMAC-SHA256 + last4 (`verification_document_service.go:103-189`); guard `pending_review AND nik_verified_at IS NULL` (`SetPendingNIKTx:487-516`).
4. Review admin (kapabilitas `seller.verification.review`, larang self-approve): bukti lengkap → `BindNIKTx` (atomik) → `MarkNIKVerifiedTx` + snapshot bank → approve (`verification_service.go:289-404`). **SUPERSEDED (Stage 4B–4D):** `snapshot bank` bukan bagian dari approval KYC; review rekening adalah authority terpisah pada `bank_accounts.status` (`pending_review` / `approved` / `rejected` / `deleted`) dan tidak di-snapshot oleh KYC approval.
5. Pasca-approve: NIK immutable; suspend/revoke/investigate tidak menyentuh kolom NIK (`000001:2324` "Never cleared").
6. Konflik: NIK yang sudah terikat → `409 NIK_ALREADY_VERIFIED` (`verification_handler.go:266-278`); tidak ada relink ke akun baru.

## 3. Account Deletion Behavior

- `DELETE /users/me` → `SelfDeleteAccount`: soft-delete (`deleted_at`) + revoke sesi + event `user.deleted` + evict (`user_profile_service.go:278-327`). Idempoten (`alreadyDeleted → nil`).
- Binding, NIK, dokumen KYC, sanksi, bank, transaksi, media, chat: **dipertahankan** (tidak ada purge; FK cascade tidak aktif saat soft-delete).
- Copy UI yang lama mengklaim "hapus secara permanen" (ID/EN) telah diperbaiki menjadi penonaktifan + retensi identitas/sanksi (arb + regen, §7).
- Klaim "permanent deletion" dalam bentuk apa pun dilarang sampai mekanisme hapus permanen benar-benar ada.

## 4. KTP/Selfie Lifecycle

- Simpan: bucket privat `hishumi-kyc`, key `kyc/{userID}/…`; DB hanya `storage_key`; baca via presigned GET 5 mnt (`AdminDocViewTTL`); admin hanya lihat last4.
- Retensi pasca-verifikasi: **STOP — belum diputus** (butuh dasar hukum/keputusan Owner; lihat §10). Tidak ada worker penghapusan; tidak ada klaim retensi di kode (komen menegaskan tidak mengarang lifecycle).
- Batas keras: bukti yang masih dibutuhkan sengketa/investigasi/legal hold tidak boleh dihapus — penegakannya menunggu matriks retensi yang disetujui.

## 5. Violation/Sanction Linkage (implementasi baru)

Sebelumnya: mapping permanen ada, tetapi tidak ada jalur baca yang didukung untuk mencapai sanksi dari identitas (pencarian repo: nol pemakaian `verified_nik_bindings` di luar paket verification).

Perubahan (semua di `backend/internal/governance/verification`):

1. `UserVerificationRepository.FindBindingByFingerprint` — satu-satunya read path kanonis fingerprint→akun asal (+waktu binding); tidak pernah me-log fingerprint; tidak mengembalikan NIK (`user_verification_repository.go:518-563`).
2. `VerificationService.ResolveConflictingBinding(ctx, userID)` — mengembalikan binding hanya bila NIK yang disubmit akun ini terikat ke akun LAIN; nil bila belum submit/terikat-sendiri/tak-ada-binding (fail-open untuk non-KYC: tanpa profiling multi-account) (`verification_service.go:851-891`).
3. Admin `GetDetail` mengekspos `duplicate_identity_binding: {bound_user_id, verified_at}` (omitempty, fail-open, tanpa fingerprint/NIK) sehingga reviewer membuka permukaan sanksi `user_id`-keyed yang sudah ada (`verification_dtos.go:199-215`, `admin_verification_handler.go:278-303`).

Sanksi tetap di otoritasnya masing-masing (`user_warnings`, `commerce_restrictions/violations`, `users.account_status`); tidak ada duplikasi baris sanksi, tidak ada registry kedua, tidak ada perubahan skema (tanpa migration).

## 6. Data Protection & Retention Rationale

| Data | Tujuan | Yang disimpan | Dasar simpan | Mulai | Berakhir | Legal hold | Penghapusan | Akses |
|---|---|---|---|---|---|---|---|---|
| NIK ciphertext+nonce | Bukti verifikasi + deteksi duplikat | Cipher AES-256-GCM + nonce; tidak pernah plaintext di log | Anti-abuse #1/#5 | Saat submit | **TBD Owner/legal** | Sengketa/investigasi/kewajiban hukum | Belum ada — STOP | Self (status), admin review (last4+presigned), payout gate (boolean) |
| HMAC fingerprint | Kunci uniqueness | Hex di `verified_nik_bindings` (PK) | Anti-abuse #1/#5/#6 | Saat approve | Permanen sesuai truth #5 (tidak melepas NIK) | n/a (bukan bukti) | Dilarang bila membebaskan NIK (forbidden) | Hanya via `FindBindingByFingerprint` (ops), tidak ke user lain |
| Last4 | Tampilan review | 4 digit | Operasional review | Saat submit | Ikut baris verifikasi (TBD) | Ikut hold baris | Ikut baris | Admin review saja |
| KTP/selfie S3+key | Bukti visual identitas | File privat + `storage_key` | Verifikasi + bukti sengketa | Saat upload | **TBD Owner/legal** | Wajib ditahan bila relevan | Belum ada — STOP | Presigned GET admin; tidak ada URL publik |
| Status/lifecycle | Gate payout & sanksi | 8 status + audit + outbox | Operasional | Submit | Permanen sebagai riwayat (soft) | Ikut hold | Tanpa hapus | Sesuai kapabilitas |
| Sanksi (`user_id`-keyed) | Penegakan + anti-evasion | warnings/restrictions/violations/status | Truth #6 | Saat dijatuhkan | **TBD Owner/legal** (dipertahankan selama relevan) | Sengketa berjalan | Tanpa hapus otomatis | Admin/penegakan; tidak ke pengguna lain |

Fingerprint diperlakukan sebagai data pribadi yang dilindungi: tidak di-log, tidak diserialisasi ke HTTP (grep `national_id_fingerprint|Fingerprint` di `delivery/http` nihil), tidak dipakai sebagai pengganti NIK.

## 7. Implementation Changes

| # | File | Perubahan |
|---|---|---|
| 1 | `infrastructure/repository/user_verification_repository.go` | `IdentityBinding` + `FindBindingByFingerprint` (read path kanonis) |
| 2 | `application/verification_service.go` | `ResolveConflictingBinding` (resolusi anti-abuse) |
| 3 | `delivery/http/verification_dtos.go` | `DuplicateIdentityBindingInfo` + field omitempty (aditif, tanpa ubah builder) |
| 4 | `delivery/http/admin_verification_handler.go` | Sinyal fail-open di `GetDetail` |
| 5 | `infrastructure/repository/verification_document_repository.go` | Komen: pemisahan bukti vs uniqueness + retensi TBD |
| 6 | `apps/mobile/lib/l10n/app_id.arb`, `app_en.arb` | `deleteAccountConfirm` jujur (tanpa klaim hapus permanen) |
| 7 | `apps/mobile/lib/generated/app_localizations*.dart` (3 file) | Regen via `flutter gen-l10n` (exit 0) |
| 8 | `application/identity_binding_resolution_integration_test.go` | 3 tes integrasi baru (baru) |
| 9 | Dokumen ini | Deliverable §10 task |

Tidak menyentuh: commerce/order/checkout, ledger/payment/subscription, threshold Rp1jt, alur withdrawal, migration, rute non-verification.

## 8. Positive Proof

- `go build ./internal/governance/verification/...` → exit 0.
- `go vet` paket yang sama → exit 0.
- `go test ./internal/governance/verification/...` (unit) → semua `ok`.
- Integrasi baru (`-tags integration`, DB nyata): `TestResolveConflictingBinding_SurfacesDeletedOwnerForReview`, `TestResolveConflictingBinding_NoNIKSubmittedReturnsNil`, `TestFindBindingByFingerprint_AbsentReturnsNil` → `ok` (133.5s).
- Regresi kanonis: `TestNIKBinding_SurvivesUserDeletionAndBlocksSecondAccount`, `TestBindNIK_ConcurrentApprovalsAllowExactlyOneIdentity`, `TestApproveVerification_GlobalNIKBinding_AtomicAndPermanent` → `ok`.
- Mobile: `flutter gen-l10n` exit 0; diff generated terbatas pada `deleteAccountConfirm` (7 ins/7 del total, hanya 5 file l10n); grep repo-wide memastikan tidak ada tes yang mengassert nilai lama (nihil di `apps/mobile/test`).

## 9. Negative Proof

- NIK sama di dua akun: diblokir atomik (`TestBindNIK_ConcurrentApprovals…` 1 menang/1 kalah; second bind pasca-hapus → false).
- Akun hapus tidak membebaskan NIK: binding menunjuk `userA` asli setelah `deleted_at` diset; `ResolveConflictingBinding(B)` tetap mengembalikan A (tes baru).
- Fingerprint/NIK tidak bocor: tidak ada serialisasi fingerprint di HTTP; respons hanya `bound_user_id` + waktu; log hanya `user_id`.
- UI multi-account: grep `multi.?account|satu identitas|one identity|single identity` di `apps/mobile/lib/l10n` → nihil. Backend hanya punya error API 409 (bukan pengumuman UI); KYC screen tanpa copy threshold/identitas ganda.
- Registry ganda: grep hanya menemukan `verified_nik_bindings` + tesnya; tidak ada tabel/tipe registry kedua, fallback, atau compat path.
- Copy lama: grep `permanently delete your account|menghapus akun Anda secara permanen` repo-wide → nihil (sudah tergantikan + regen).

## 10. Unresolved Legal/Owner Decisions (STOP — tidak dikarang)

1. **Masa retensi KTP/selfie + NIK ciphertext** (berapa lama setelah verifikasi/penolakan/hapus akun; dasar hukum apa). Tanpa ini: tidak ada worker penghapusan, tidak ada janji di dokumen.
2. **Masa relevansi riwayat sanksi** (kapan sanksi lama kedaluwarsa; kapan binding boleh dilupakan, jika boleh).
3. **Minimisasi profil akun terhapus** (kolom apa yang boleh disamarkan/dihapus tanpa merusak FK/ledger/riwayat; perlu basis hukum + uji dampak) — saat ini soft-delete mempertahankan semuanya; tidak diubah di sini.
4. **Ambang Rp1.000.000**: per-transaksi vs akumulasi (menunggu kepastian Owner; penegakan ada di domain commerce/paralel — tidak disentuh).
5. **Kanal & redaksi DSR** untuk permintaan hapus/akses atas data identitas (masih via tiket login + Help Center; `privacy@hishumi.com` belum live).

## 11. Out-of-Scope Findings (dicatat, tidak dikerjakan)

- Penegakan ambang Rp1jt hidup di domain commerce (paralel) — sengaja tidak diverifikasi/diubah; mobile mendelegasikan ke backend (`kyc_required_presenter.dart:26-31`).
- Deaktivasi akun (`POST /users/:id/deactivate`) adalah dead path (tanpa rute backend) — di luar scope lifecycle ini; gefährdet copy/discovery terpisah.
- `reply_to_message_id` pada chat (kolom ada, API/entity abai, contract test bertentangan) — residue domain chat, tidak disentuh.
- Bank account plaintext + ledger `RESTRICT` — fakta dari audit sebelumnya; enkripsi/purge butuh keputusan tersendiri. **Catatan canonical Stage 4C:** penyimpanan DB/snapshot tetap plaintext dan lengkap untuk payout internal, tetapi read API menampilkan masking nomor rekening.

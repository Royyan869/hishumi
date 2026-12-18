# Privacy Policy Implementation Audit — HiShumi

**Scope:** Klaim Kebijakan Privasi lama vs implementasi aktual.
**Mode:** STRICT READ-ONLY (satu-satunya file baru adalah laporan ini).
**Tanggal dokumen lama:** 5 Januari 2026 (`apps/mobile/lib/l10n/app_id.arb:5562`, `app_en.arb:3110`). Jangan dipakai ulang tanpa pembaruan.
**Sumber dokumen lama:** `apps/mobile/lib/l10n/app_id.arb:5561-5589`, `app_en.arb:3109-3137`, dirender oleh `apps/mobile/lib/domains/user/profile/presentation/screens/privacy_policy_screen.dart:10-167`.
**Dokumen acuan:** `PENGEMBANGAN_WEB.MD`, `cara-kerja.md`, `HISHUMI_CLEANUP_FIRST.md`.

> **Catatan revisi dokumen (Stage 4B–4F):** Dokumen ini adalah audit historis; temuan dan konteks audit dipertahankan. Referensi dialog lama `add_edit_bank_account_dialog.dart` sudah tidak berlaku karena dialog tersebut telah dihapus dan diganti dialog add-only `add_bank_account_dialog.dart`. Perilaku canonical saat ini: nomor rekening pada read API dimasking (Stage 4C), sedangkan snapshot payout internal tetap lengkap; review rekening adalah authority terpisah pada `bank_accounts.status` (`pending_review` / `approved` / `rejected` / `deleted`), bukan bagian dari KYC approval.

---

## 1. Executive Summary

- Sebagian besar kategori data yang diklaim dokumen memang dikumpulkan dan terbukti di kode (identitas, profil, transaksi, komunikasi, media, sesi/auth, lokasi atas izin). Status umum: **PARTIALLY VERIFIED** — rinciannya benar arahnya, tetapi ada item yang overclaim (IP address, browser/OS, "browser type") dan ada data sensitif nyata yang justru tidak disebut dokumen (KTP/NIK + selfie, bank payout, FCM token/device, GPS presisi, analytics/crash).
- Penggunaan data untuk operasi inti (auth, marketplace, transaksi, komunikasi, notifikasi, moderasi) **VERIFIED**. Personalisasi hanya sebagian (search history, feed) — klaim "menampilkan konten yang relevan" terlalu luas.
- Pembagian data ke pihak ketiga **PARTIALLY VERIFIED**: Firebase Auth/Messaging/Analytics/Crashlytics/Performance, AWS S3 (`ap-southeast-1`), Midtrans via backend + WebView, Google Maps/Places terbukti dipanggil. Tidak ada bukti pengiriman seluruh data ke satu provider; tidak ada email/SMTP pihak ketiga langsung dari mobile.
- Klaim cookie **CONTRADICTED**: tidak ada cookie di `apps/web`, `apps/mobile`, maupun backend (auth via `Authorization: Bearer`, refresh via JSON body). Yang ada: `localStorage` web untuk tema/banner, `SharedPreferences` + `flutter_secure_storage` di mobile, dan Firebase Analytics (tracking, bukan cookie).
- Retensi/penghapusan **PARTIALLY VERIFIED** dan menyesatkan bila dibaca harfiah: hapus akun = soft-delete (`users.deleted_at`) + revoke sesi, bukan hapus semua data. NIK binding permanen. Tidak ada TTL untuk akun/data utama. Trash post 30 hari, notifikasi/outbox/idempotency 30 hari, chat-media pending 24 jam — itu pun sebagian hanya DB, S3 diurus lifecycle terpisah.
- Hak pengguna: akses/koreksi/penghapusan akun **VERIFIED**; ekspor portabel, tarik persetujuan, keberatan pemrosesan **NOT VERIFIED** (hanya teks di dokumen).
- Privasi anak **NOT VERIFIED**: tidak ada pengumpulan DOB/validasi usia/age gate/parental consent. Kolom `date_of_birth` mati. KTP tidak dipakai sebagai age gate.
- Transfer internasional **PARTIALLY VERIFIED**: S3 `ap-southeast-1` (Singapura) terbukti; Firebase/Google/Maps/Midtrans = region tidak dibuktikan di repo (jangan dikarang).
- Kontak privasi **CONTRADICTED** untuk publik: dokumen menunjuk "Bantuan & Dukungan di aplikasi", sedangkan tiket support wajib login dan tidak ada jalur DSR khusus; `privacy@hishumi.com` (keputusan Owner) belum terpasang di mana pun user-facing.
- Rekomendasi dominan: **UPDATE** dokumen, beberapa bagian **OWNER DECISION**, dua klaim **REMOVE** (cookie-browser, janji hapus/ekspor tanpa syarat), nol bagian yang bisa **KEEP** verbatim tanpa perubahan kontak/tanggal/identitas.

---

## 2. Inventaris Klaim Dokumen Lama

Teks ID di bawah disalin dari `app_id.arb` (EN sejajar di `app_en.arb`).

| # | Klaim dokumen lama | Sumber |
|---|---|---|
| 0 | Judul "Kebijakan Privasi", tanggal "Terakhir diperbarui: 5 Januari 2026", intro HISHUMI melindungi data pribadi | `app_id.arb:5561-5563` |
| 1 | Kumpulkan: nama, email, telepon; avatar, bio, lokasi; transaksi (pembelian, penjualan, pembayaran); komunikasi (pesan, ulasan, komentar); perangkat (IP, tipe browser, OS). Catatan: `privacyCollectBody` masih berbahasa Inggris di file ID | `app_id.arb:5564-5565` |
| 2 | Gunakan untuk: sediakan/pelihara/tingkatkan layanan; proses transaksi; notifikasi teknis/dukungan; tanggapi komentar/pertanyaan; deteksi/cegah fraud & keamanan; personalisasi & konten relevan | `app_id.arb:5566-5567` |
| 3 | Bagikan: ke pengguna lain (profil, produk, ulasan); penyedia layanan; kepatuhan hukum; pengalihan/akuisisi bisnis; dengan persetujuan/arahan | `app_id.arb:5568-5569` |
| 4 | Keamanan: langkah teknis & organisasi yang tepat; tidak ada transmisi 100% aman | `app_id.arb:5570-5571` |
| 5 | Retensi: simpan selama akun aktif / sesuai kebutuhan; dapat minta penghapusan akun dan data kapan saja | `app_id.arb:5572-5573` |
| 6 | Hak: akses, koreksi, hapus, tolak pemrosesan, ekspor portabel, tarik persetujuan kapan saja | `app_id.arb:5574-5575` |
| 7 | Cookie: pakai cookie + teknologi pelacakan untuk aktivitas penjelajahan; kontrol via pengaturan browser | `app_id.arb:5576-5577` |
| 8 | Pihak ketiga: dapat berisi tautan/situs pihak ketiga; kami tidak bertanggung jawab atas praktik privasi mereka | `app_id.arb:5578-5579` |
| 9 | Anak: tidak untuk <13 tahun; tidak sengaja kumpulkan data anak <13 | `app_id.arb:5580-5581` |
| 10 | Transfer: dapat ditransfer/diproses di negara lain; perlindungan memadai dipastikan | `app_id.arb:5582-5583` |
| 11 | Perubahan: dapat diperbarui; pemberitahuan via posting di halaman + tanggal "Terakhir diperbarui" | `app_id.arb:5584-5585` |
| 12 | Kontak: pertanyaan via "Bantuan & Dukungan di aplikasi". Footer: "Privasi Anda Penting" | `app_id.arb:5586-5589` |

---

## 3. Data yang Benar-Benar Dikumpulkan

Aturan: DTO saja bukan bukti. Status VERIFIED hanya bila ada jalur kirim/terima/simpan aktual.

### 3.1 Identitas & akun — VERIFIED (dengan catatan)

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Nama / email / telepon | Email+password via Firebase Auth: `apps/mobile/lib/domains/user/identity/authentication/data/repositories/auth_core_repository.dart:22-25`, signup `auth_signup_repository.dart:26`, verifikasi/reset `auth_profile_repository.dart:42,55`; exchange ke backend `apps/mobile/lib/domains/user/profile/data/datasources/user_api_datasource.dart:39-55` (`POST /auth/firebase/exchange {firebase_id_token, username?}`); profil `GET /users/me` → `user_api_models.dart:288,451`, domain `auth_user.dart:30-35`; telepon via Firebase `verifyPhoneNumber` +62 normalisasi `phone_verification_service.dart:63,98,119-161,186-209`, provider `phone_verification_provider.dart:123,200`, backend `users.phone_number` tampil di `user_api_models.dart:554`, domain `auth_user.dart:35`; display hanya mask `profile_entity.dart:207`, `user_api_mapper.dart:233` | VERIFIED |
| Nama lengkap + NIK 16 digit (KTP) — tidak disebut dokumen | Form `user_verification_screen.dart:40,860,910` → provider `user_verification_provider.dart:283` → repo `user_verification_repository.dart:93` → datasource `verification_datasource.dart:115-135,203` (`SubmitKYCRequest{full_name,national_id,ktp_storage_key,selfie_storage_key}` → `POST /verification/submit`); backend simpan `user_verifications.national_id_ciphertext bytea` + nonce (`migrations/000001_canonical_schema.up.sql:2310-2321`, komen "AES-256-GCM ciphertext of the NIK"); binding permanen `verified_nik_bindings` (`:2382-2389`: "deleting an account must not release the NIK") | VERIFIED (kelebihan pengumpulan vs dokumen — dokumen underclaim) |
| Foto KTP + selfie pegang KTP — tidak disebut dokumen | `ktp_camera_screen.dart`, `selfie_camera_screen.dart`, spec `core/media/identity_capture_spec.dart:15-42`; upload `core/services/s3_service.dart:90-129` (`POST /verification/documents/upload-url` → PUT presigned → kembalikan `storage_key` saja, bucket privat `:44-48,88`); submit hanya kirim key, bukan URL | VERIFIED (underclaim) |
| Password | Hanya ke Firebase SDK (`auth_core_repository.dart:22`, `auth_signup_repository.dart:26`); tidak ada key password di `i_local_storage_service.dart:58-73`; tidak disimpan di app storage | VERIFIED (transien, tidak disimpan) |
| Provider login (email/google/apple/phone) | `auth_google_repository.dart:20-27,54-82,109` (scope email/openid, credential link); entity `auth_user.dart:299`; analytics param `method` (`analytics_events.dart:63-82`) | VERIFIED |

### 3.2 Profil & lokasi — VERIFIED

| Data | Bukti |
|---|---|
| Bio, avatar/cover, gender, bahasa, sosmed | `edit_profile_personal_section.dart` → `edit_profile_save_handler.dart:257,286,463` → `UpdateProfileApiRequest{bio,avatarUrl,coverPhotoUrl,gender,preferredLang,social handles}` (`user_api_models.dart:219-282`) → `PATCH /users/me/profile` (`routes_core.go:267`); avatar `avatar_upload_service.dart:31-69` (key `images/avatars/{userId}/{millis}.jpg:48`), cover `cover_photo_upload_service.dart:43+`, orkestrasi `s3_service.dart:153-219` (`POST /media/upload-url` → `read_url`); backend `UserProfileApiResponse:707-734,789-828`; domain `auth_user.dart`, `profile_entity.dart:268` (tanpa farm bio terpisah) |
| Alamat (tanpa nama/telepon penerima) + lat/lng + peta | `address_form_dialog.dart:17+`, `address_api_models.dart:14-52` → `address_api_datasource.dart:10-66` (`POST/GET/PUT/DELETE /addresses`, `POST /{id}/primary`) → `address_repository_api.dart:57`; entity `address_entity.dart:21-68` eksplisit tanpa nama/telepon (`:12-15`); publik hanya `publicOriginLine/publicMapLocation` bila opt-in (`profile_entity.dart:82-89`, `user_api_models.dart:604-619`); GPS `location_service.dart:122-193` (izin + HIGH accuracy), simpan terakhir `SharedPreferences last_known_latitude/longitude:14-35,39-61`; places `places_autocomplete_service.dart`, `geography_api_service.dart` |
| Bank payout (tidak disebut dokumen) | `add_bank_account_dialog.dart` (dialog add-only; dialog historis `add_edit_bank_account_dialog.dart` sudah dihapus) → `bank_account_entity.dart:35-56` → `bank_account_repository_impl.dart:53-76` (`POST/GET/DELETE/PATCH /bank-accounts`); dipakai `seller_earnings_screen.dart:872,1030`, `withdraw_dialog.dart:564`, `withdraw_dto.dart:106-132`; read API `account_number` dimasking Stage 4C, snapshot payout internal tetap lengkap |

### 3.3 Transaksi, komunikasi, media — VERIFIED

| Data | Bukti |
|---|---|
| Order snapshot + pembayaran | `shipping_info.dart:12-66`, `order_api_response_dtos.dart:59-575`, `order_api_datasource_impl.dart:31+`; pembayaran `payment_dto.dart:219-246` (`CreatePaymentRequestDto{order_id,payment_method_code}` — amount dihitung backend) → `payment_remote_datasource.dart:20-59,61-92` (`POST /payments`, `GET /payments/methods`, `POST /payments/:id/sync`); webview `payment_webview_screen.dart:69-78,128-210`; rating `rating_submit_sheet.dart:51-70` → `rating_api_models.dart:24-38` (`POST /orders/{id}/ratings`) |
| Chat/komentar/tiket/laporan/search | Chat `message_dto.dart:428-466` → `chat_repository_impl.dart:90,187`, upload `media_upload_orchestrator.dart:37-40`, WS `websocket_service.dart`; komentar `comment_dto.dart:368-389` (`POST /posts/{id}/comments`); tiket `pre_chat_form_sheet.dart:112`, `support_repository.dart:37,95`, `support_repository_api.dart:35,175`, `support_api_datasource.dart:134,284`, DTO `support_ticket_dto.dart:16`, `support_message_dto.dart:13-32`, entity `support_ticket.dart:95-140`, backend `routes_core.go:1529-1537,1068-1101`; laporan `report_submission_screen.dart:210`, `report_dto.dart:132-151`, `report_api_datasource.dart:12-22` (`POST /reports`, `reporter_id` tersimpan); search history backend `search_history_repository_impl.dart:15-60`, `search_api_service.dart`; notifikasi `notification_api_datasource.dart:57-99` |
| Foto/video/file | Otoritas tunggal `media_upload_orchestrator.dart:27-120` + `media_picker_helper.dart`, `custom_camera_screen.dart`, `s3_service.dart:146-219,278-298,441-783`; presign `POST /media/upload-url {content_type,folder,storage_key?,creation_intent_id?}`; chat `POST /chat/rooms/:room_id/media` (`s3_service.dart:345-395`); tidak ada `/media/delete-url` publik; avatar delete hanya clear referensi DB (`avatar_upload_service.dart:91-100`) |

### 3.4 IP & perangkat — PARTIALLY VERIFIED / klaim berlebih

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| IP address | Tidak ada pengumpulan IP sisi klien; `AuthSessionDto` menegaskan `ip_hash` tidak dikirim ke klien (`user_api_models.dart:169`); sisi server: `logger.go:25,33` (`c.ClientIP()`), `rate_limiter.go:65`, `websocket_handler.go:137`, webhook pembayaran `payment_webhook_handler.go:48-71` + `payment_attempt_repository.go:56,68,323` (`ip_address,user_agent`); auth simpan hash saja `refresh_session.go:82` (`IPHash *string // hash, never raw`) | PARTIALLY VERIFIED (server-side logging/hash ada; "kami kumpulkan IP" sebagai data profil tidak terbukti di mobile) |
| Browser type | Tidak ada WebView UA collection; web publik tanpa auth tanpa cookie (`api.ts:93-101`, tidak kirim `Authorization`/cookie); satu-satunya "browser" adalah buka link eksternal atas aksi pengguna (`url_launcher`, `external_link_interstitial.dart:31`) | NOT VERIFIED sebagai pengumpulan |
| OS / device | `platform ios\|android\|web` + `deviceId` (SharedPrefs `StorageKeys.deviceId/pushToken:69-70`) + FCM token sebagai deviceId (`notification_remote_datasource.dart:65-72,97-112`: `POST /notifications/fcm/token {token,platform,deviceId=token}`, `DELETE ?device_id=`); sesi `user_api_models.dart:171-216` (`familyId,deviceId,deviceName,platform,appVersion,issuedAt/expiresAt/lastUsedAt,fcmTokenActive`), UI `login_sessions_screen.dart:290-350`; header `X-App-Version: 1.0.0` (`api_config.dart:116-121`); tidak ada `device_info_plus`/advertising ID di `lib/` | PARTIALLY VERIFIED (platform+token+app version ya; "OS" generik tidak dirinci) |

---

## 4. Penggunaan dan Pembagian Data

### 4.1 Penggunaan aktual

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Sediakan/pelihara/tingkatkan layanan | Profil CRUD `GET/PATCH /users/me` (`routes_core.go:266-273`, `user_handler.go:167`, `user_repository_impl.go:616-674`); feed/post/komentar/chat/order/payment seperti §3 | VERIFIED |
| Proses transaksi + info terkait | Order/payment §3; Midtrans via backend (`payment_webview_screen.dart:35` → `serverboot/midtrans_snap_builder.go`), DTO parse `midtrans_order_id/transaction_id/payment_type/payment_url` (`payment_dto.dart:80-92`) | VERIFIED |
| Notifikasi teknis & dukungan | FCM §4.2; tiket support §4.2; log redaksi token (`detailed_logging_interceptor.dart:37-56`, `auth_interceptor.dart:241-260`, `logger_service.dart`, `user_api_mapper.dart:638` email redacted) | VERIFIED |
| Tanggapi komentar/pertanyaan | Komentar, tiket messages, laporan (§3) | VERIFIED |
| Deteksi/cegah fraud & keamanan | Token hash unik + rotasi (`refresh_session_repository.go:29-132,289-313`, `refresh_session.go:56-123`, test `refresh_session_test.go:81-158`); single-flight refresh (`auth_interceptor.dart:386-578`); suspend/ban/warning admin (`routes_core.go:969-1000,1524-1525`); moderasi laporan; rate limit by IP; `creation_intent_id` anti-abuse (`creation_intent_store.dart`) | VERIFIED |
| Personalisasi & konten relevan | Search history backend, sugesti, presence (`presence_api_datasource.dart:12`), follow/unfollow events (`analytics_events.dart`); tidak ada mesin rekomendasi umum yang terbukti | PARTIALLY VERIFIED (klaim terlalu luas) |

### 4.2 Pembagian ke pihak ketiga — integrasi yang benar-benar dipanggil

| Provider | Data yang dikirim | Bukti pemanggilan |
|---|---|---|
| Firebase Auth (Google) | email+password, Google account email/profile + OAuth `accessToken/idToken`, nomor HP +62 + SMS code + verificationId, email untuk verifikasi/reset | `pubspec.yaml:20-25`; `firebase_options.dart:12-64` (`projectId=hishumi`, `senderId=1079914053843`, `measurementId=G-8P59DL46RC`); `main.dart:154-167`; `auth_core_repository.dart:22-46`, `auth_signup_repository.dart:26,37`, `auth_profile_repository.dart:42,55`, `auth_google_repository.dart:20-109`, `phone_verification_service.dart:119-209`, exchange `user_api_datasource.dart:39-55`, listener `auth_controller.dart:1570-1571,2434` |
| Firebase Messaging (Google) | FCM token + platform + deviceId (=token) ke backend; notif title/body+data via FCM | `fcm_service_impl.dart:2-108`, `fcm_message_handler.dart:43-54`, `notification_api_datasource.dart:121-137`, `notification_remote_datasource.dart:65-112`, `auth_api_datasource.dart:127-159` (`POST /auth/logout {fcm_token,device_id}`), `main.dart:190-214`; lokal saja `flutter_local_notifications` (`pubspec.yaml:61`, `main.dart:185-204`) |
| Firebase Analytics (Google) | events `login,sign_up,logout,session_restored,session_refreshed,account_deactivated,follow,unfollow` + params `{method,follower_id,following_id,reason}` + `setUserId` + screen view | `main.dart:219-221` (enabled true), `firebase_analytics_service.dart:20-76`, `firebase_analytics_repository_impl.dart:28`, `analytics_events.dart:12-92`, pemanggil `auth_controller.dart:2282-3719`, `screen_view_route_observer.dart:51` |
| Firebase Crashlytics/Performance (Google) | stacktrace/error/fatal, trace jaringan | `main.dart:172-174`, `crash_reporting.dart:13-58`, `performance_monitor.dart:23-58`, `performance_interceptor.dart:2,26`; tanpa scrub PII di file crash; dilarang tambah Sentry/Mixpanel (`observability_foundation_test.dart:48-49`) |
| AWS S3-compatible (via presigned URL backend, tanpa AWS SDK; `aws_s3_api` hanya komentar `pubspec.yaml:28-29`) | bytes file + Content-Type + header kondisional; kredensial tidak di klien | `s3_service.dart:29-38,90-129,153-219,278-783` (KYC privat `:44-48,88`; umum `POST /media/upload-url`; chat `POST /chat/rooms/:id/media`); region §10 |
| Midtrans Snap via backend (tanpa SDK mobile; hanya `webview_flutter` `pubspec.yaml:40` + `url_launcher`) | `order_id,payment_method_code` ke backend; terima `payment_url,midtrans_*`; buka `app.midtrans.com` + handoff wallet (`gojek://` dsb, `payment_method_handoff.dart:6`); callback `hishumi://payment` | `payment_remote_datasource.dart:20-92`, `payment_dto.dart:80-92,219-246`, `payment_webview_screen.dart:35,69-210`, `seller_upgrade_wizard_screen.dart:2176-2202`, `AndroidManifest.xml:56-62`, `Info.plist:62-72` |
| Google Maps/Places/Geocoding (Google) | query ketikan + `placeId` → lat/lng/alamat; kunci via build env, tidak di-commit | `google_config.dart:21-45`, `AndroidManifest.xml:28-31`, `Info.plist:56-57`; autocomplete `places_autocomplete_service.dart:25-76` (`POST places.googleapis.com/v1/places:autocomplete`, GET detail + `X-Goog-Api-Key/FieldMask`); map `interactive_map_picker_bottom_sheet.dart:322`, `map_picker_handlers.dart:96-102`, `coordinate_preview_modal.dart:65-82`, `location_map_link.dart:105,115`; GPS `location_service.dart:127-163` + izin `AndroidManifest.xml:17-18`, `Info.plist:52-53`; deps `google_maps_flutter/google_places_flutter` (`pubspec.yaml:85-86`) |
| Email/SMTP langsung | Tidak ada | Tidak ada import `sendgrid/mailgun/smtp/postmark/resend` di `lib/`; email hanya via Firebase Auth di atas |
| CDN/presigned GET, share sheet, browser eksternal | GET `read_url` atas aksi lihat; share URL peta/pembayaran atas aksi pengguna | `app_image.dart:94,122` (`CachedNetworkImage(readUrl)`), `share_plus` (`profile_qr_screen.dart:6`, `native_share_service.dart:3,47-101`), `external_link_interstitial.dart:31` |

Jangan menyimpulkan seluruh data dikirim ke tiap provider — tabel di atas adalah batas verifikasinya. Klaim dokumen "dengan penyedia layanan yang membantu operasi kami" terlalu generik dan wajib dirinci (lihat §12).

---

## 5. Cookie, Storage, dan Tracking

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Cookie + pelacakan aktivitas penjelajahan, kontrol via pengaturan browser | Web: `document.cookie`=0, `js-cookie/Cookies.`=0, `cookies()/Set-Cookie`=0, `middleware.*` tidak ada, `next.config.mjs:1-9` tanpa header rewrite; deps `package.json:17-32` hanya next/react; tracking SDK (`gtag/gtm/fb/hotjar/mixpanel/segment/posthog/amplitude`)=0 selain false-positive `tracking-tight`; satu `<Script>` hanya theme bootstrap (`layout.tsx:57-59`); storage web hanya `localStorage` tema (`theme-config.ts:3`, `use-theme.ts:15,75`) + banner (`app-install-banner.tsx:5,18,44-55`); tanpa `sessionStorage`/auth/session/jwt (`api.ts:93-101` `fetchPublic` tanpa `Authorization`/`credentials:include`, proxy `app/api/search/route.ts:6-15` no-store, test menegaskan `headers.Authorization===undefined` di `web/test/user-profile-api.test.mjs:229`). Mobile: `cookie_jar/dio_cookie/CookieManager`=0, `hive/sqflite/drift/objectbox`=0 (sqflite hanya transitif `pubspec.lock:1836-1871`); `device_info/advertisingId`=0. Backend: `Set-Cookie/CookieParser/HttpOnly/SameSite/sessions/csrf`=0 di `internal/`; auth hanya `Authorization: Bearer` (`middleware/hishumi_auth.go:15,22-29`, `hishumi_strict_browse.go:15-17,34`, `auth_handler.go:882,887` + test Bearer); refresh via JSON body (`auth_api_datasource.dart:107-137`, `token_service.go:18,173`); sesi server = DB `auth_refresh_sessions` (hash, bukan cookie: `refresh_session.go:56-116`, repo `:29`, test `:435` "raw token never stored"). Mobile storage: `SharedPreferences` non-sekure (`local_storage_service.dart:24-120`, keys `i_local_storage_service.dart:58-72` termasuk `device_id,push_token,last_known_lat/lng,creation_intents_v1,theme_mode,language`) + `flutter_secure_storage` Keychain/Keystore (`local_storage_service.dart:14-19,350-423`, antar-muka `:31-55`); transport WS header Bearer (`websocket_service.dart:81,100`); token `user_api_models.dart:31-165`. Tracking nyata non-cookie: Firebase Analytics/Crash/Perf + FCM + lokasi (lihat §4.2). | CONTRADICTED untuk cookie; PARTIALLY VERIFIED untuk "teknologi pelacakan" bila diartikan Firebase analytics (bukan cookie) |

Larangan: jangan sebut `localStorage`/`SharedPreferences`/`secure storage`/sesi DB sebagai cookie.

---

## 6. Retensi dan Penghapusan

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Simpan selama akun aktif / sesuai kebutuhan; minta hapus akun dan data kapan saja | Hapus akun mandiri: `DELETE /api/v1/users/me` (`routes_core.go:273`) → `UserHandler.DeleteMyAccount:617-639` (`204`, komen: mobile wajib `Firebase currentUser.delete()` setelahnya) → `UserProfileService.SelfDeleteAccount:278-327` (tx: `SoftDeleteUser` → `RevokeAllForUser` → `InsertEvent(user.deleted)` → commit → `EvictUser`); repo `SoftDeleteUser` (`user_repository_impl.go:604-614`: `UPDATE users SET deleted_at=NOW()`, idempoten); revoke `refresh_session_repository.go:289-313`; outbox `outbox_event_registry.go:248-251` ("in-flight orders follow normal lifecycle" — tanpa hapus transaksi); mobile `account_management_screen.dart:72-78,272-308` → `auth_controller.dart:3738-3748` → `auth_profile_repository.dart:256-294` (backend lalu Firebase best-effort, `requires-recent-login`) → datasource `auth_api_datasource.dart:95-99` (harap `204`); tidak ada UI hapus di web. Deaktivasi: UI `account_management_screen.dart:62-68,97-270` → `POST /users/$userId/deactivate` (`auth_api_datasource.dart:83-93`) tetapi backend tanpa rute tersebut (hanya `discount/:id` + komen legacy purge di `routes_core.go:773,1627`) = jalur mati/UI-only. Logout/revoke: `POST /auth/logout`, `POST /auth/logout-all`, `GET/DELETE /auth/sessions` (`routes_core.go:148-151`, `auth_handler.go:1042-1182`, `logout_current_session_service.go:252-763`), mobile `auth_api_datasource.dart:122-159` + `sign_out_flow.dart`. TTL/worker: trash post 30 hari + purge 6 jam/batch 100 (`post.go:30-47,166-175`, `post_trash_purge_worker.go:31-214`, `post_repository_impl.go:574-735` — S3 sengaja tidak dihapus di sini; gate `DISABLE_POST_TRASH_PURGE_WORKER=false` di `.env.example:302-304`, `main.go:962-965`); chat-media pending 24 jam hanya DB (`chat_media_cleanup_worker.go:3-181`, S3 milik bucket lifecycle); orphan S3 via `PresignDELETE` (`media_orphan_reconciliation_worker.go:3-563`, tanpa `/media/delete-url` publik); notifikasi 30 hari, idempotency 30 hari (tanpa sentuh ledger/refund/withdrawal), outbox arsip 30 hari (`.env.example:293-300`, `config.go:448`, worker masing-masing); store image rekonsiliasi (`reconciliation_worker_v2.go:256`); presence cascade saat user delete (`db_repository_integration_test.go:159` satu-satunya cascade terbukti). Tanpa worker/TTL untuk `users.deleted_at` (index ada `migrations/...:3020`, tanpa purge) = soft-delete tak terbatas; tanpa cascade terbukti untuk orders/ledger/KYC/chat/media/NIK (NIK justru permanen, lihat §3.1). | PARTIALLY VERIFIED (hapus akun & revoke sesi ya; "hapus data kapan saja / selama akun aktif" menyesatkan bila dibaca hapus total) |

---

## 7. Hak Pengguna

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Akses data pribadi | Backend `GET /api/v1/users/me` → `GetMyProfile` + `GET /users/me/ratings/given` self-scoped; publik `GET /users/:id` browse anon → `GetPublicUser` (coarsened, filter `deleted_at`) (`routes_core.go:189-198,262-277,1607-1610`, `user_handler.go`); mobile `profile_screen.dart`, `personal_information_screen.dart`, `settings_screen.dart`; web hanya proyeksi publik (`public-profile.tsx:29`, `profile-tabs/about/cover.tsx`) | VERIFIED |
| Koreksi data tidak akurat | `PATCH /api/v1/users/me/profile` → `UpdateMyProfile` (`routes_core.go:267`, `user_handler.go:167`, `user_repository_impl.go:616-674`) + `POST /me/profile/locale/sync`, `POST /me/verification/refresh`; mobile `unified_edit_profile_screen.dart`, `personal_information_section.dart`, `bank_account_screen.dart`, `phone_verification_*`; web nihil | VERIFIED (mobile+backend; web absent) |
| Minta penghapusan | Lihat §6 (soft-delete + revoke; bukan hard-delete total) | PARTIALLY VERIFIED |
| Ekspor portabel | Tidak ada `GET /users/me/export|download|portability` (grep hanya noise `export` keyword); tidak ada layar ekspor mobile/web; hanya teks `privacyRightsBody` (`app_en.arb:3123`, `app_id.arb:5575`) + render `privacy_policy_screen.dart:47-51` | NOT VERIFIED |
| Tarik persetujuan kapan saja | Tidak ada endpoint/repo `consent/withdraw`; hanya teks yang sama | NOT VERIFIED |
| Tolak pemrosesan | Tidak ada endpoint `object/restrict`; hanya teks yang sama | NOT VERIFIED |

---

## 8. Privasi Anak

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Tidak untuk <13; tidak sengaja kumpulkan data anak <13 | Signup `POST /auth/firebase/exchange` (`auth_handler.go:73-152,678-704`) hanya validasi `firebase_id_token` + `username` (normalize/format/reserved/uniqueness), tanpa cek `age/DOB/birth/under13/18`; mobile validator hanya username/phone/password (`canonical_username_validator.dart`, `username_field.dart:100-157`, `password_strength_indicator.dart`), grep `dateOfBirth/tanggalLahir/birthDate/ageGate/under13` di `apps/mobile/lib` nihil; kolom `user_profiles.date_of_birth date` nullable tanpa komen/constraint (`migrations/...:2282`) dan nol referensi kode di luar migrasi (kolom mati); KYC `POST /verification/upload-url` + `POST /verification/submit` (`verification_handler.go:87-203`, `verification_service.go:340-369`, repo `:460-594`) cek keunikan/bukti NIK + enkripsi, tanpa parsing usia/aturan ≥17/18; UI `ktp/selfie_camera_screen.dart`, `user_verification_screen.dart:1063` hanya capture; web tanpa signup/age gate; satu-satunya dasar adalah teks `privacyChildrenBody` (`app_en.arb:3129`, `app_id.arb:5581`, render `privacy_policy_screen.dart:62-66`) | NOT VERIFIED (janji tanpa penegakan terbukti; kepemilikan KTP mengisyaratkan usia ID Indonesia 17+ secara tidak langsung tetapi TIDAK BOLEH diklaim sebagai age assurance) |

---

## 9. Transfer Internasional

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Ditransfer/diproses di negara lain; perlindungan memadai | S3/presign region kanonis `ap-southeast-1` (Singapura): `.env.example:180,185` (`AWS_REGION`, `S3_BUCKET_REGION`), `config.go:118,400-404`, URL `https://hishumi-*.s3.ap-southeast-1.amazonaws.com/*` di banyak test (`post_media_resolution_test.go:21,112,140`, `feed_media_resolution_test.go:19,81,124`, `search_post_media_resolution_test.go:23,137,170`, `presign_test.go:11,76,414`, `mediaupload/handler_test.go` dsb). Firebase Auth/Messaging/Analytics/Crashlytics/Perf, Google Maps/Places, Midtrans: dipakai (§4.2) tetapi region pemrosesan tidak dinyatakan di repo; dilarang mengarang lokasi Google/Midtrans dari pengetahuan umum. "Perlindungan memadai": ada kontrol terkait (hash token/IP, enkripsi NIK AES-256-GCM + HMAC fingerprint, presigned URL singkat, redaksi log) tetapi bukan bukti kecukupan transfer lintas negara. | PARTIALLY VERIFIED (Singapura untuk S3 ya; selebihnya lokasi tak terbukti; kalimat generik "negara lain" tidak cukup untuk dokumen publik) |

---

## 10. Kontak Privasi

| Klaim lama | Bukti implementasi | Status |
|---|---|---|
| Hubungi via "Bantuan & Dukungan di aplikasi" | Teks `privacyContactBody` (`app_en.arb:3135`, `app_id.arb:5587`, render `privacy_policy_screen.dart:77-81`). Help center `/help`, `/help/category/:category`, `/help/article` tidak login-gated (`support_module.dart:58-129`, `help_center_screen.dart:302-396`, reader nullable). Tetapi tiket `v1.POST/GET /support/tickets`, `.../:id/messages` dll di grup auth (`HiShumiAuth+UserLookup+ActorContextInject`) (`routes_core.go:1529-1537`) + admin mirror kapabilitas `support.ticket.*` + worker SLA (`:1068-1101`, migrasi `support_tickets/events` `:2192-2203`); mobile `supportTickets/supportTicketThread` (`support_module.dart:40-52`), tombol My Tickets wajib auth (`settings_support_section.dart:56-66`: tidak auth → `navigateToSignIn`); entry Settings `settings_support_section.dart:19-66`, `settings_screen.dart:213,235`. Tidak ada endpoint/kategori DSR khusus ("privacy request"); `privacy@`/`support@` user-facing nihil — hanya anotasi swagger `main.go:37` (`@contact.email support@hishumi.com`) dan test web menegaskan tanpa alamat support/mailto (`footer.integration.test.mjs:113-114`); footer web sengaja tanpa link legal/kontak (`site-footer.tsx:12-29,109-147`); badge store non-link (`GOOGLE_PLAY_URL=null`). | CONTRADICTED untuk klaim "cukup via aplikasi" bagi anonim/publik; PARTIALLY VERIFIED hanya untuk pengguna login via tiket umum (bukan kanal privasi khusus). Keputusan Owner `privacy@hishumi.com` (mailbox belum dibuat, tanpa telepon — `PENGEMBANGAN_WEB.MD:56-63`) belum terpasang. |

---

## 11. Kontradiksi dan Klaim yang Belum Terbukti

1. Cookie/browser (`§5`): dokumen menjanjikan cookie + kontrol browser; implementasi nol cookie. Wajib **UPDATE/REMOVE**, bukan KEEP.
2. "Hapus akun dan data kapan saja" (`§6`): hapus = soft-delete + revoke; NIK permanen; transaksi/ledger/KYC/chat/media tanpa hapus terbukti. Klaim tanpa kualifikasi = menyesatkan.
3. Ekspor/tarik/keberatan (`§7`): hanya teks, tanpa endpoint/UI. Jangan publikasikan sebagai janji aktif.
4. Anak <13 (`§8`): tanpa age gate/DOB/consent wali. Jangan klaim "tidak mengumpulkan" bila pendaftaran tidak mencegahnya.
5. IP/browser/OS (`§3.4`): IP hanya log/hash server; browser tidak dikumpulkan; OS hanya platform/token/version. Rincian dokumen tidak akurat.
6. Underclaim sensitif: KTP/NIK+selfie, bank payout, FCM token/device, GPS presisi, analytics/crash — nyata dikumpulkan tetapi tak disebut dokumen. Dokumen baru wajib memuatnya atau menjelaskan dasarnya.
7. Pihak ketiga generik (`§4.2`): "penyedia layanan" + "pengalihan/akuisisi" tanpa nama/tujuan/region. Untuk publik wajib dirinci seperlunya atau ditahan sampai Owner kunci daftarnya.
8. Transfer "negara lain" (`§9`): hanya S3 Singapura terbukti; selebihnya tak terbukti. Jangan tulis negara spesifik tanpa sumber.
9. Kontak in-app saja (`§10`): menutup akses anonim; bertentangan dengan kebutuhan halaman publik + keputusan `privacy@hishumi.com`.
10. Tanggal 5 Jan 2026 + tanpa versi/operator: jangan dipakai ulang. Dokumen publik butuh tanggal publikasi baru, versi, dan identitas PT LABUDA CIPTA ABADI (keputusan `PENGEMBANGAN_WEB.MD`).

---

## 12. Matriks Rekomendasi per Bagian Dokumen

| Klaim dokumen lama | Status | Rekomendasi |
|---|---|---|
| Judul + tanggal 5 Jan 2026 + intro | PARTIALLY VERIFIED (judul benar; tanggal/operator tak layak pakai ulang) | UPDATE (tanggal+versi+operator baru) |
| 1. Informasi yang dikumpulkan | PARTIALLY VERIFIED (inti benar; IP/browser/OS berlebih; KTP/bank/FCM/GPS/analytics kurang) | UPDATE |
| 2. Cara penggunaan | PARTIALLY VERIFIED (inti operasional ya; personalisasi berlebih) | UPDATE (sempitkan personalisasi pada yang terbukti) |
| 3. Pembagian informasi | PARTIALLY VERIFIED | UPDATE (rincikan provider aktual + tujuan; "akuisisi" butuh OWNER DECISION) |
| 4. Keamanan data | PARTIALLY VERIFIED (kontrol hash/enkripsi/presign/redaksi ada; "organisasi" tak terbukti; "100% tidak aman" generik) | UPDATE (tulis kontrol yang terbukti saja) |
| 5. Penyimpanan & penghapusan | PARTIALLY VERIFIED | UPDATE (soft-delete + revoke + NIK permanen + tanpa TTL akun; hapus klaim "hapus semua data kapan saja") |
| 6. Hak pengguna | PARTIALLY VERIFIED (akses/koreksi/hapus-akun ya; ekspor/tarik/keberatan tidak) | UPDATE (turunkan janji yang belum ada; ekspor/tarik/keberatan = OWNER DECISION atau FURTHER AUDIT) |
| 7. Cookie & pelacakan | CONTRADICTED (cookie) | REMOVE klaim cookie browser; UPDATE dengan storage/auth + Firebase analytics yang terbukti (bedakan cookie vs storage) |
| 8. Layanan pihak ketiga | PARTIALLY VERIFIED (tautan eksternal ya; penafian sepihak belum cukup) | UPDATE (daftar tindakan pengguna + batas tanggung jawab yang disetujui legal/Owner) |
| 9. Privasi anak | NOT VERIFIED | OWNER DECISION (tetapkan usia + penegakan, atau hapus janji; FURTHER AUDIT bila klaim tetap) |
| 10. Transfer internasional | PARTIALLY VERIFIED | UPDATE (S3 ap-southeast-1; selebihnya "belum dipublikasikan" sampai terbukti) + OWNER DECISION |
| 11. Perubahan kebijakan | NOT VERIFIED (mekanisme notifikasi perubahan tak terbukti selain teks) | UPDATE + OWNER DECISION (tetapkan kanal notifikasi + tanggal/versi) |
| 12. Kanal kontak | CONTRADICTED untuk publik | UPDATE (`privacy@hishumi.com` + tiket login; tanpa telepon sesuai keputusan) |

---

## 13. Pertanyaan yang Benar-Benar Membutuhkan Keputusan Owner

1. Daftar pihak ketiga final yang boleh disebut publik (Firebase Auth/Messaging/Analytics/Crashlytics/Performance, AWS S3, Midtrans, Google Maps/Places — ya/tidak, dengan tujuan + region apa)?
2. Bahasa cookie: hapus total atau ganti dengan penjelasan storage/auth + analytics yang terbukti?
3. Retensi: bolehkah dokumen menyatakan soft-delete + NIK permanen + tanpa TTL akun, atau Owner ingin kebijakan retensi baru?
4. Hak ekspor portabel / tarik persetujuan / keberatan: dijanjikan (maka butuh pembangunan) atau ditahan dari dokumen?
5. Batas usia: tetap 13, naik ke 17/18 mengikuti KTP, atau tanpa angka sampai ada age gate? Bagaimana penegakan + consent wali?
6. Transfer internasional: cukup sebut S3 Singapura + "provider global", atau tahan sampai region Firebase/Midtrans/Google terkonfirmasi tertulis?
7. Kontak: `privacy@hishumi.com` sebagai kanal tunggal + tiket login sebagai pendukung — kapan mailbox dibuat dan siapa SLA-nya? Tanpa telepon tetap?
8. Tanggal/versi/operator publik baru + kanal notifikasi perubahan kebijakan?
9. Data sensitif (NIK/selfie KTP, bank, GPS, FCM/device, analytics) ditulis eksplisit di dokumen baru? Jika ya, dengan redaksi apa?
10. Klaim "pengalihan/akuisisi bisnis" dan "kepatuhan hukum": pertahankan, persempit, atau hapus sampai ada dasar legal?

---

## 14. Batas Audit dan Bukti yang Belum Tersedia

- READ-ONLY; tanpa runtime/prod. Klaim "tidak ditemukan" = tidak ditemukan di `apps/mobile/lib`, `apps/web/src`, `backend/{cmd,internal,migrations,config}` pada revisi kerja ini, bukan bukti ketiadaan mutlak.
- Test tidak dipakai sebagai satu-satunya bukti; semua status di atas bersandar pada kode produksi + rute + migrasi + config. Jalur yang hanya disebut test dicatat tetapi tidak dihitung VERIFIED.
- Belum diverifikasi: isi kontrak Firebase/Google/Midtrans/AWS di luar repo; region pemrosesan Firebase/Midtrans/Google; log/retensi prod, backup S3/DB, lifecycle bucket; SLA/efektivitas tiket privasi; perilaku runtime (token refresh 401, revoke menyeluruh, penghapusan Firebase sisi klien) — butuh bukti runtime bila Owner meminta.
- Tidak mengaudit/mengubah Syarat & Ketentuan, kebijakan transaksi/seller/lelang, atau halaman website. Tidak menulis ulang Kebijakan Privasi di task ini.
- Setiap baris bukti di atas dapat ditelusur ulang dari path:line yang tercantum; bila ragu, baca file tersebut sebelum mengambil keputusan bisnis.

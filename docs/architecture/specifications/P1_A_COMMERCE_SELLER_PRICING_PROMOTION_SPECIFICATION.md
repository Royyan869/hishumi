# P1-A — Spesifikasi Target Architecture: Commerce/Seller & Pricing/Promotion

> **Status dokumen:** **DRAFT FOR OWNER REVIEW** — belum **OWNER-APPROVED**. Dokumen ini disusun dari audit statis source code, schema/migration, route, worker, event, test, dan consumer client pada repository lokal. Dokumen ini bukan persetujuan implementasi, bukan migration plan, dan bukan penetapan endpoint/DTO/schema final.
>
> **Batas bukti:** Tidak ada build, test, migration, query database live, worker, server, provider, atau client yang dijalankan. Perilaku runtime/live/provider tetap **UNVERIFIED**.
>
> **Acuan wajib:** `docs/architecture/OWNER_DECISIONS.md` (`B-01`–`B-20`), `docs/architecture/TARGET_ARCHITECTURE.md`, `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md`, serta spesifikasi P0-A sampai P0-D.3 yang telah **OWNER-APPROVED**. Dokumen ini tidak membuka ulang atau mengubah keputusan Owner tersebut.

---

## 1. Tujuan dan Ruang Lingkup

### 1.1 Tujuan

1. Melakukan audit boundary statis untuk domain **Commerce/Seller** dan **Pricing/Promotion** beserta kontrak bersama yang dikonsumsinya.
2. Menetapkan secara faktual ownership, single-writer authority, producer-consumer, lifecycle, invariant, dependency, security, event/audit, dan batas konsistensi berdasarkan source lokal.
3. Menyusun spesifikasi kontrak target gelombang **P1-A** untuk sembilan kontrak:
   - `DC-24` — Commerce/Seller authority dan seller facts
   - `DC-25` — Seller facts/public projection
   - `DC-26` — Commerce lifecycle events
   - `DC-07` — Commerce consumption of Identity Address (dirujuk sebagai `DC-09 Address` pada P0-B)
   - `DC-13` — Platform configuration/feature gates
   - `DC-14` — Geography reference
   - `DC-15` — Media/object storage
   - `DC-46` — Pricing/Promotion eligibility, quote, token
   - `DC-47` — Promotion delivery dan measurement events
4. Menandai secara tegas **FAKTA**, **KEPUTUSAN OWNER**, **REKOMENDASI**, **OPEN QUESTION**, dan **UNVERIFIED**.
5. Menghasilkan dokumen siap review Owner tanpa mengarang aturan bisnis baru.

### 1.2 Dalam lingkup

- Audit statis `backend/internal/commerce/*`, `backend/internal/pricing/*`, `backend/internal/identity/address/*`, `backend/internal/platform/{config,geography,mediaresolve,mediaupload,mediastaging,s3presign,events,outbox,capability,idempotency}/*`, `backend/internal/worker/*`, `backend/internal/governance/verification/*` yang relevan, route di `backend/cmd/core_server/routes_core.go`, wiring di `backend/internal/serverboot/dependencies.go`, migration `backend/migrations/`, serta consumer client Mobile/Admin/Website yang relevan.
- Kontrak target P1-A pada level semantik: ownership, operasi, input/output informasi, invariant, error/failure, authorization, event/audit, idempotensi, dan acceptance criteria.
- Identifikasi gap implementasi dan risiko; identifikasi pekerjaan follow-up yang berada di luar P1-A tanpa mengeksekusinya.

### 1.3 Di luar lingkup

- Implementasi source code, perubahan schema/migration/database, konfigurasi, deployment, atau runtime.
- Desain ulang `P0-A`–`P0-D.3`.
- Spesifikasi final P1-B, P2, atau P3; implementation roadmap; kontrak client-facing final; katalog event seluruh perusahaan.
- Penetapan endpoint HTTP final, payload JSON final, DDL, nama package/interface, atau strategi migrasi final.
- Mengubah aturan bisnis Owner atau mengaktifkan production withdrawal/promotion/payout.

### 1.4 Konvensi label

- **FAKTA** — terverifikasi dari source/migration/route/wiring/test yang dirujuk, atau dari dokumen Phase 0/1 yang dirujuk.
- **KEPUTUSAN OWNER** — aturan bisnis/ownership kanonik di `OWNER_DECISIONS.md` (`B-01`–`B-20`); mengikat dan tidak diubah di dokumen ini.
- **REKOMENDASI** — usulan teknis/arsitektur yang memerlukan review/persetujuan; bukan keputusan bisnis Owner.
- **OPEN QUESTION** — hal yang belum diputuskan atau memerlukan klarifikasi/review.
- **UNVERIFIED** — perilaku runtime/live/provider/test yang belum dijalankan/diperiksa.

### 1.5 Repository state saat audit

**FAKTA:**

- Branch: `main`; HEAD: `1bf5c0c48cb7ca332ea454cd169d0dabd2e270f8` (`docs(architecture): consolidate architecture documentation`).
- Working tree bersih pada awal audit.
- Migration lokal: `000001_canonical_schema.up.sql` dan `000003_terms_acceptance.up.sql`; dokumen `backend/migrations/README.md` menyatakan chain forward-only dengan head `000003`.
- Audit ini statis; tidak ada runtime/DB/worker/provider/client yang dijalankan.

---

## 2. Acuan dan Keputusan Owner

### 2.1 Dokumen acuan

| Dokumen | Status | Peran untuk P1-A |
|---|---|---|
| `docs/architecture/OWNER_DECISIONS.md` | **OWNER-APPROVED** | Sumber kanonik `B-01`–`B-20`. |
| `docs/architecture/TARGET_ARCHITECTURE.md` | **OWNER-APPROVED** | Prinsip AP-01–AP-12, ownership target, dependency rules, transaksi/outbox, risiko; rekomendasi teknisnya bukan keputusan bisnis. |
| `docs/architecture/PHASE_1_DOMAIN_CONTRACT_INVENTORY.md` | **OWNER-APPROVED** | Definisi `DC-xx`, prioritas P1-A, open questions/evidence gap. |
| `P0_A_OUTBOX_EVENT_ENVELOPE_AUDITPORT_SPECIFICATION.md` | **OWNER-APPROVED** | Envelope outbox `DC-12` dan `AuditPort` `DC-11`; detail teknisnya tetap open di P0-A. |
| `P0_B_IDENTITY_ACCESS_FOUNDATION_SPECIFICATION.md` | **OWNER-APPROVED** | Identity/account status/role/capability/session/address/terms. Catatan penamaan: P0-B memakai `DC-09 Address` untuk address; inventaris Phase 1 memakai `DC-07`; P0-B §2.2 mencatat pemetaan tersebut. |
| `P0_C_VERIFICATION_KYC_FOUNDATION_SPECIFICATION.md` | **OWNER-APPROVED** | Status KYC authoritative, legal identity, review/retensi, event KYC. |
| `P0_D1_FINANCE_LEDGER_FOUNDATION_SPECIFICATION.md` | **OWNER-APPROVED** | Finance/Ledger single-writer, saldo, settlement/refund/escrow boundary. |
| `P0_D2_BANK_ACCOUNT_FINANCE_REVIEW_FOUNDATION_SPECIFICATION.md` | **OWNER-APPROVED** | Bank Account lifecycle dan review Finance. |
| `P0_D3_WITHDRAWAL_LIFECYCLE_PAYOUT_INTEGRATION_SPECIFICATION.md` | **OWNER-APPROVED** | Withdrawal/seller status/provider boundary. |

### 2.2 Keputusan Owner yang paling langsung membatasi P1-A

| Keputusan Owner | Substansi yang mengikat P1-A | Konsekuensi kontrak |
|---|---|---|
| `B-01`, `B-15` | Seller authority = account status + seller profile + subscription; Commerce/Seller owns business rules; Platform/Capability enforces; Identity owns identity/account status; KYC bukan penentu seller authority; For Sale dan Auction sama; KYC wajib saat akumulasi Buy+Bid mencapai Rp1.000.000 atau lebih sebelum Buy/Bid berikutnya; Bid dihitung meski kalah. | `DC-24` wajib memisahkan seller authority dari KYC; gate Buy/Bid mengonsumsi `DC-18` dan fakta transaksi Commerce; jangan menaruh aturan seller authority di Platform/Verification. |
| `B-04`, `B-02` | KYC memengaruhi Buy/Bid threshold, bank account add, dan withdrawal; perubahan status KYC harus beralasan dan diaudit; KYC tidak otomatis mencabut seller authority. | Commerce/Pricing tidak menciptakan gate KYC baru; `DC-18`/`DC-22` menjadi input status; `DC-26`/`DC-47` tidak boleh menjadi sarana mengubah authority. |
| `B-07` | Review KYC milik Verification; review kepemilikan rekening milik Finance; capability/kontrak terpisah. | Promotion/Commerce tidak menggabungkan review atau capability tersebut. |
| `B-05`, `B-12` | Nama pemilik rekening sesuai identitas legal KYC; Finance review manual tahap awal; mismatch ditolak beralasan; backend canonical bank/e-wallet; production withdrawal terkunci sampai provider terverifikasi dan disetujui Owner; pilot whitelist. | Kontrak Commerce yang dikonsumsi Bank/Withdrawal tidak boleh melemahkan gate tersebut; consumer seller authority Bank/Withdrawal tetap OPEN QUESTION. |
| `B-06`, `B-08`, `B-11` | Bank add-only/lifecycle; KYC approved required untuk tambah rekening dan withdrawal baru; KYC suspended/revoked mencegah keduanya; withdrawal approved/in-progress berlanjut; perubahan nama legal → review ulang Finance rekening approved sebelum withdrawal berikutnya. | `DC-24` consumer matrix harus menandai Bank/Withdrawal sebagai consumer yang belum tervalidasi; jangan mengasumsikan `IsSeller` source sebagai aturan final. |
| `B-14`, `B-18` | Address milik Identity dikonsumsi Commerce lewat kontrak eksplisit; terms acceptance dicatat Identity; Platform mengelola konten/versi terms; `user_verifications.status` source of truth KYC; `user_profiles.is_verified` bukan otoritas; `resource_id`/`expires_at` di luar kontrak aktif; hapus legacy setelah dependency/migration check. | `DC-07` address harus kontrak eksplisit; `DC-13` config/terms boundary; `DC-48`/legacy not authority; jangan menghapus field/alias sebelum checks. |
| `B-16`, `B-17` | Identity memiliki lifecycle `users.account_status` dan user role canonical `user`/`admin`; Platform/Governance memiliki capability catalog/grants; admin role tidak otomatis semua capability; worker tidak menulis account status di luar kontrak Identity. | Seller authority contract tidak boleh menduplikasi role/capability; consumer Identity hanya melalui `DC-01`/`DC-05`/`DC-10`; worker tidak boleh direct-write status/domain table. |
| `B-03`, `B-13`, `B-14` | Retensi KTP/selfie verifikasi + 90 hari setelah keputusan final; NIK binding/fingerprint; key rotation; audit tanpa secret/NIK asli/nomor rekening lengkap; data sensitif diminimalkan; periode numerik retensi bank/snapshot belum diputuskan. | `DC-15` media memisahkan evidence KYC privat; `DC-26`/`DC-47` payload minimum; `DC-11` AuditPort; jangan mengarang angka retensi. |
| `B-19` | Transisi penting menghasilkan reliable events; notifikasi user untuk perubahan penting KYC, bank, withdrawal, pembatasan/pemulihan akun, aktivitas transaksi penting; notifikasi admin untuk actionable tasks; internal retry/worker/reconciliation tidak membuat notifikasi user; FCM/realtime/session eviction/outbox kontrak formal; alasan penolakan rekening wajib + audit. | `DC-26`/`DC-47` harus membedakan business event dan efek notifikasi; `DC-47` measurement event tidak otomatis notifikasi user; katalog final tetap OPEN. |
| `B-20` | `SystemCallerID` hanya operasi internal sah, dibatasi, diaudit, tidak boleh bypass security checks; mobile `DELETE /users/me`; admin session refresh/logout/revocation; admin auth tidak hanya token lokal. | Semua kontrak P1-A fail-closed; `SystemCallerID` bypass source harus dicatat sebagai gap; admin review promotion/stop harus terotorisasi capability dan diaudit. |

**Catatan sumber:** Beberapa komentar source menyebut "Owner decision" atau "owner approved" untuk aturan yang **tidak tercatat** di `OWNER_DECISIONS.md` (misalnya aturan diskon `DISCOUNT-003`/`DISCOUNT-007`, aturan promotion pacing/pause/funding, pengecualian subscription pada auction, dan exclusion seller expired). Komentar source bukan sumber kanonik keputusan bisnis; aturan tersebut dicatat sebagai **FAKTA perilaku source** dan, bila perlu dijadikan aturan target/produk, menjadi **OPEN QUESTION/OWNER DECISION REQUIRED** di §13.

---

## 3. Baseline Implementasi Faktual dengan Bukti Source

### 3.1 Schema, migration, dan seed

**FAKTA:**

- Baseline schema tunggal ada di `backend/migrations/000001_canonical_schema.up.sql`; chain head `000003_terms_acceptance.up.sql` (`backend/migrations/README.md`).
- Tabel utama P1-A beserta lokasi definisinya:
  - Commerce/Identity: `addresses` (`000001` baris 619), `canonical_geographies` (793), `for_sales` (1133), `auction_bids` (667), `auctions` (677), `orders` (1349), `order_items` (1283), `order_summaries` (1327), `products` (1676), `negotiation_sessions` (1239), `negotiation_price_history` (1229), `seller_profiles` (2052), `seller_subscriptions` (2092), `seller_subscription_configs` (2081), `shipping_options` (2129), `shipping_coverages` (2119), `shipping_quotes` (2139), `seller_reputation_state` (2066), `product_view_events` (1670).
  - Pricing/Promotion: `discounts` (1012), `discount_usages` (1005), `pricing_tokens` (1625), `promotion_contracts` (1767), `promotion_contract_targets` (1758), `promotion_contract_geographies` (1734), `promotion_contract_creatives` (1714), `promotion_contract_creative_media` (1706), `promotion_contract_review_history` (1743), `promotion_creative_media_assets` (1817), `promotion_delivery_tickets` (1840), `promotion_qualified_impressions` (1857), `canonical_promotion_delivery_events` (805), `promotion_cutover_freeze` (1830); legacy archive tables `external_products` (1084), `external_product_media` (1060), `external_product_review_history` (1073) masih ada di schema.
  - Platform: `platform_configs` (1534), `media_staging` (1209), `outbox` (1409), `outbox_archive` (1425), `idempotency_records` (1165), `financial_accounts`/ledger tables (definisi terkait P0-D1).
- Enum status yang relevan:
  - `for_sale_status_enum`: `active`, `sold`, `withdrawn`, `deferred` (`000001` baris 114–119).
  - `auction_status_enum`: `scheduled`, `active`, `waiting_settlement`, `ended`, `cancelled`, `lapsed` (27–34).
  - `order_status_enum`: `pending_payment`, `paid`, `shipped`, `completed`, `cancelled`, `cancelled_timeout`, `expired`, `refunded`, `partially_refunded` (160–170).
  - `promotion_contract_status_enum`: `pending_review`, `prepared`, `active`, `paused`, `finalizing`, `rejected`, `finalized` (221–229).
  - `promotion_contract_kind_enum`: `internal`, `external` (217–220).
  - `promotion_target_type_enum`: `for_sale`, `auction`, `external_product`, `external_creative` (230–235).
  - `promotion_ticket_status_enum`: `issued`, `consumed`, `invalidated` (236–240).
  - `discount_type_enum`: `percentage`, `flat_amount`; `discount_applies_to_enum`: `for_sale`, `auction`, `both` (88–96).
  - `subscription_status_enum`: `inactive`, `active`, `expired` (303–307).
- Seed `platform_configs` (`000001` baris 3478–3483) berisi:
  - `auction_commission_percent = 4`, `for_sale_commission_percent = 4`
  - `promotion_cpm = 7500`, `promotion_min_daily_budget = 10000`, `promotion_delivery_enabled = 'disabled'`
  - `seller_withdrawal_fee_rupiah = 5000` (selaras dengan default `B-10`; live seed **UNVERIFIED**).
- Constraint/index penting:
  - `discounts.code` unik (`discounts_code_canonical_key`, baris 2743); `discount_usages` unik per `(user_id, order_id)` dan `(discount_id, user_id, order_id)` (2490, 2494).
  - `orders` unik `(buyer_id, idempotency_key)` dan unik `pricing_token_id` (2878, 2882); `pricing_tokens.order_id` unik (2924).
  - `promotion_contracts` memiliki partial unique index satu kontrak non-finalized per seller per kind internal/external (3064–3065); `promotion_contract_review_history` unik satu submit dan satu approve/reject per contract (3061–3062); `promotion_contract_targets` unik target per contract (index/constraint terkait).
  - `promotion_qualified_impressions` unik `ticket_id` (implisit/constraint) dan evidence unik (`promotion_qualified_impressions_evidence_unique`, 3036); `canonical_promotion_delivery_events` unik exposure per event type (`included`/`impression`/`click`, 2737–2740).
  - `shipping_quotes` unique active context per `(chat_id, product_id, source_type, source_id, seller_id, buyer_id)` (3054).
- **Cross-domain database trigger:** `addresses_sync_auctions_location` dan `addresses_sync_for_sales_location` (`000001` 3067–3068) menjalankan fungsi `sync_auctions_location`/`sync_for_sales_location` (529–597) yang melakukan `UPDATE auctions`/`UPDATE for_sales` saat primary address berubah. Ini adalah cross-domain write di level database.
- **FAKTA:** definisi schema live dan seed aktual belum diverifikasi; dokumen ini hanya membaca migration source.

### 3.2 Commerce/Seller — fakta implementasi

**Struktur package (FAKTA):** `backend/internal/commerce/{auction,forsale,governance,media,negotiation,order,paymentmethod,product,productview,promotion,response,seller,shared,shipping,subscription}`. Subpackage memuat entity/application/repository/delivery/worker/consumer.

#### 3.2.1 Seller authority dan route gate

**FAKTA:**

- **Satu predikat yang dideklarasikan source** untuk market authority:
  - `platform/capability.CanonicalMarketAuthorityVerdict` (`backend/internal/platform/capability/market_authority.go:6-33`): `accountActive && hasSellerProfile && hasActiveSubscription`.
  - `identity/auth/role_checker_db.go:56-105` (`HasActiveSellerCapabilityTx`) dan `:169-232` (`HasActiveSellerCapability`) mengevaluasi ketiga gate: account status, `seller_profiles`, `seller_subscriptions` in-window (`status='active' AND started_at <= NOW() AND NOW() < expires_at`).
- **Seller identity** berbeda dari market authority: `RoleCheckerDB.IsSeller` hanya mengecek keberadaan baris `seller_subscriptions` (active atau expired; `role_checker_db.go:247-268`); bukan keberadaan `seller_profiles`.
- **Middleware route** (`backend/internal/middleware/role_middleware.go`):
  - `RequireSellerMiddleware` (82–114) memakai `HasActiveSellerCapability` dan fail-closed saat error; pesan denial membedakan `expired` vs belum pernah aktif (28–48).
  - `RequireSellerIdentityMiddleware` (122–148) memakai `IsSeller` (identity only, subscription boleh expired) untuk workspace/payout-prep.
- **Pemakaian route (`backend/cmd/core_server/routes_core.go`):**
  - Auction seller mutation (`POST /auctions`, update, cancel, relist) memakai `RequireActiveAccount` + `RequireSellerMiddleware` (328–340).
  - For Sale seller mutation (`POST /for-sale`, publish/relist/update/delete) memakai `RequireActiveAccount` + `RequireSellerIdentityMiddleware` (380–418), sementara service `ForSaleService` tetap menegakkan `HasActiveSellerCapabilityTx` di transaksi create/publish (`for_sale_service.go:50-53, 277-289, 489`).
  - Product shipping mutation memakai `RequireSellerMiddleware` (422–432); seller workspace/earnings/analytics, bank account routes, dan discount seller routes memakai `RequireSellerIdentityMiddleware` atau `RequireSellerMiddleware` sesuai group (638–660, 688–700, 763–777).
  - Withdrawal route (`POST /withdraw`) hanya memasang `RequireActiveAccount` (rute 733–743); komentar route menyatakan payout authority independen dan `RequireSellerMiddleware` sengaja tidak dipasang; guard service disebut ada di service withdrawal (P0-D specs).
- **Bypass system caller:** `HasActiveSellerCapability`/`Tx` dan `HasSellerAccountAuthorityTx` mengembalikan `true` bila `IsSystemCaller(sellerID)` (`role_checker_db.go:57-59, 170-172`). Ini bypass yang harus mengikuti batas `B-20` dan kontrak `DC-04` P0-B; bukan perluasan hak baru.
- **Exception source untuk subscription yang klaimnya tidak tercatat di `OWNER_DECISIONS.md`:**
  - `AuctionService` membedakan `HasActiveSellerCapabilityTx` (create/relist/activation) dan `HasSellerAccountAuthorityTx` (subscription-exempt, account+profile only) untuk `PlaceBid` pada auction aktif (`auction_service.go:55-62, 79-90`, `role_checker_db.go:108-156`). Komentar menyebut "Owner decision WS-AUCTION Q1 Option B".
  - `OrderCreationService` derives the existing transaction obligation from the locked Auction and its persisted settlement proof, and excludes it from market-entry Guard 6 (`order_creation_service.go:1188-1327`).
  - `SellerSubscriptionExpiredHandler` melakukan `UPDATE auctions SET status='lapsed' WHERE seller_id=$1 AND status='scheduled'` langsung (`seller_subscription_expired_handler.go:71-107`); komentar menyebut "owner decision, Oct 2026" dan menyatakan For Sale aktif tidak diubah, auction running dibiarkan selesai.
  - `commerce/shared/seller_market_authority_sql.go:5-28` memakai predicate latest subscription in-window; komentar menyebut "Owner decision (Oct 2026)" tentang expired seller exclusion. **Semua ini FAKTA perilaku/komentar source, bukan KEPUTUSAN OWNER yang tercatat**; lihat §13.

#### 3.2.2 Seller onboarding, profile, subscription

**FAKTA:**

- `SellerOnboardingService.ValidateOnboarding` (`backend/internal/commerce/subscription/application/seller_onboarding_service.go:70-160+`) memvalidasi kelengkapan user: email verified, username/profile, phone number, primary address, dan seller profile. Ia membaca entity/repository Identity `userEntity.User`, `addressEntity.Address` dan seller repo secara langsung (import `identity/user/domain/entity`, `identity/address/entity` dan repository interface).
- `SellerHandler.Onboarding` (`backend/internal/commerce/seller/delivery/http/seller_handler.go:404+`) membuat/memvalidasi seller profile melalui `SellerRepository` dalam transaksi; `PUT/PATCH /seller/profile` mengubah `seller_profiles` melalui `SellerRepository` (profile store name/photo/tier; entity `seller_profile.go:24-54`).
- `SellerSubscriptionPaymentService.ProcessSuccessfulPaymentTx` (`backend/internal/commerce/subscription/application/subscription_payment_service.go:106-300`) melakukan:
  - lock baris `payments` lewat SQL langsung (`SELECT id FROM payments WHERE id=$1 FOR UPDATE`), idempotency `seller_subscriptions WHERE payment_id=$1`;
  - validasi onboarding;
  - lock `seller_profiles` (`sellerRepo.GetByUserIDForUpdate`);
  - membaca `payments` melalui `paymentRepo` (Integration/Payment) dan snapshot `SubscriptionDurationDays`;
  - memanggil `FinanceService.RecordSubscriptionRevenue` dan `RecordSubscriptionPaymentFeeRevenue` (bukan menulis ledger sendiri);
  - insert `seller_subscriptions`;
  - emit `seller.subscription.activated` lewat outbox dalam tx yang sama (`subscription_payment_service.go:266-297`).
- `SellerSubscriptionExpiryWorker` (`backend/internal/worker/seller_subscription_expiry_worker.go:230-290`) mengubah `active→expired` lewat subscription repository dan emit `seller.subscription.expired` dengan key deterministik `seller.subscription.expired.<subID>`; `ProcessExpiringReminders` (310–400) emit `seller.subscription.expiring.<subID>.<days>d` tanpa mengubah status.
- Worker `SellerSubscriptionExpiredHandler` (lihat §3.2.1) adalah konsumen event yang menulis langsung tabel `auctions` (bukan melalui `AuctionService`).
- `AdminSubscriptionConfigHandler`/`AdminSubscriptionRecoveryHandler` memakai capability `config.view`/`config.update.financial`/`seller.subscription.recover` dan audit `LogSafe` (`admin_subscription_config_handler.go:30,46,212`; `admin_subscription_recovery_handler.go:146`).

#### 3.2.3 Listing, auction, order, negotiation, shipping

**FAKTA:**

- `ForSaleService.Create` (`for_sale_service.go:145-480+`) memeriksa workspace authority + market authority di dalam tx, menyimpan product/for_sale, menulis `for_sale.created` outbox, dan memakai idempotency repository (`create_for_sale_usecase.go:37-65`; key `for_sale.create`); `Publish` dan `Relist` menulis `for_sale.published`; `Withdraw` menulis `for_sale.withdrawn` dengan suffix `lifecycle_seq`; `ForSale` entity mendefinisikan visibilitas private/public dan lifecycle (`forsale/entity/for_sale.go`, `for_sale_visibility.go`).
- `AuctionService` (`auction_service.go`) membuat/menjadwalkan/mengaktifkan/membatalkan/menyelesaikan auction dan `PlaceBid`; event: `auction.created`, `auction.scheduled`, `auction.activated`, `auction.cancelled`, `auction.ended`/`auction.waiting_settlement`, `auction.bid.placed`, `auction.bid.updated`, `auction.extended` (lihat baris 720–755, 979–1188, 1342–1385, 1612–1622, 1916–2103). `PlaceBid` memakai row lock auction, idempotency per auction+bidder, gate account/restriction/block, dan KYC gate.
- `OrderCreationService` (`backend/internal/commerce/order/application/order_creation_service.go`) membuat order dari For Sale/Auction di dalam tx; memvalidasi `PricingSnapshot` (bukan menghitung ulang harga), menyimpan snapshot toko/alamat/kontak, memeriksa KYC (`enforceOrderCreationKYC`), menulis `order.created` + `order.chat_link_requested` + audit call; `CreateFromSaleSurface` meng-consume pricing token lewat handler. `CreateFromAuction` mengunci Auction (`GetForUpdate`), membuktikan obligation bid-win (status, `settlement_method`, winner, `auction_bids` row, deadline, kecocokan Product/Seller, pricing token authoritative) dan mengikat `auction.order_id` dalam tx yang sama; input caller tidak menentukan settlement type/winner/winning bid (`order_creation_service.go:1051-1525`). Event order/turunan lain ada di `order_completion_service.go` (`order.paid`, `order.shipped`, `order.completed`, `money.released`, `order.confirmation_extended`, `order.cancelled`, `order.cancelled_timeout`, `order.expired`).
- **KYC threshold gate source (`order_kyc_gate.go`):**
  - `KYCRequiredLifetimePurchaseThreshold = 1_000_000` (baris 21).
  - `PurchaseKYCRequired(priorCompleted, candidateBuyerFundedBase)` = `priorCompleted + candidate >= 1_000_000` (60–65).
  - `EvaluatePurchaseKYC` membaca `OrderRepository.SumCompletedBuyerFundedBaseTx` (110–131); implementasi query (`order_repository_extensions.go:325-350`) menjumlahkan **order yang `completed_at IS NOT NULL`**, dikurangi **refund gateway sukses** (`refunds.gateway_status='succeeded'` + status yang `RefundOwesBuyerStatusList`), per order di-floor 0. **Bid yang kalah tidak termasuk karena tidak menjadi order**; `PlaceBid` hanya menambahkan `candidateBuyerFundedBase` dari bid yang sedang dipropose (`auction_service.go:187-249`). Ini adalah gap terhadap `B-01`/`B-04` "Bid amounts count even when the user loses the auction" dan dicatat sebagai OPEN QUESTION/IMPLEMENTASI (`OQ-P1A-04`).
  - Gate memakai `pg_advisory_xact_lock(hashtextextended("order.purchase.kyc:"+buyerID,0))` untuk serialisasi (`order_kyc_gate.go:73-86`).
- **Address coupling (FAKTA):**
  - `ForSaleService` dan `AuctionService` resolve origin lewat `commerce/shared.ResolveListingOriginForWrite` (`commerce/shared/listing_origin.go`), yang memanggil `addressRepo.LockAddressBook` + `GetPrimaryByUserID` (Identity repository) dalam tx Commerce dan menyalin `province_id`/`city_id` ke `for_sales`/`auctions` (`for_sale_service.go:317-323`, `auction_service.go:594-600`).
  - `commerce/shared/PublicSellerOrigin`/`PublicSellerMapLocation` memanggil langung `addressRepo.ResolvePublicOrigin`/`ResolvePublicMapLocation` dari Identity addresses (`commerce/shared/public_origin.go`), dan `ForSaleService.PublicOriginLine`/`PublicMapLocation` meneruskannya (`for_sale_service.go:942-970`).
  - Database trigger `addresses_sync_*` (lihat §3.1) menulis `for_sales`/`auctions` ketika primary address berubah.
  - `AddressService` (Identity) mengimpor `commerce/forsale/application` dan memanggil `forSaleApp.HealDeferredListings` di dalam transaksi mutasi alamat (`identity/address/application/address_service.go:10-11, 486-489`); `ForSaleService.HealDeferredListings` membaca address repo lalu mengubah for_sale deferred→active (`for_sale_service.go:895-917`). Ini adalah dependency dua arah Identity↔Commerce dan cross-domain write.
- **Negotiation/shipping:**
  - Negosiasi (`commerce/negotiation`) menulis `negotiation_sessions`/`negotiation_price_history` dan emit `negotiation.started`, `negotiation.message_sent`, `negotiation.accepted`, `negotiation.cancelled`, `negotiation.expired` (`negotiation_service.go:382-388, 594-605, 928-934, 1057-1063, 1136-1142`).
  - `ForSaleLifecycleEventHandler` (`commerce/negotiation/consumer/for_sale_lifecycle_event_handler.go`) adalah consumer `for_sale.sold`/`for_sale.withdrawn`; ia menutup sesi dan menulis obligasi delivery `negotiation.for_sale_closed_message` lewat outbox dalam tx.
  - Shipping (`commerce/shipping`) memakai `platform/geography.Validator.ResolveProvinceCity` (`seller_shipping_service.go:51,91-99`, `shipping_quote_service.go:199,488`) tetapi juga mengimpor `interaction/chat/entity`/`attachmentvalidator` dan `platform/geography` (`shipping_quote_service.go:18-20`). Komentar source menyebut shipping quote trigger inline tanpa outbox handler (`shipping_quote_service.go:1037+`).
- **Order handler dan cross-domain transaction (FAKTA):**
  - `OrderHandler.CreateOrder` membuka `h.db.WithTx` lalu di dalam satu transaksi memanggil `pricingTokenService.ValidateForOrderLocked`, `orderService.CreateFromSaleSurface`/`CreateFromAuction`, dan `pricingTokenService.FinalizeOrderConsumption` (yang juga memanggil `DiscountService.RecordUsage`); `OrderCreationService.CreateFromAuction` mengunci/membuktikan Auction dan mengikat `auction.order_id` di tx yang sama (`backend/internal/commerce/order/delivery/http/order_handler.go:1045-1450`; `backend/internal/commerce/order/application/order_creation_service.go:1094-1525`). Ini berarti satu transaksi database menulis/mengubah state Commerce/Order, Commerce/Auction, Pricing/Promotion (`pricing_tokens`, `discount_usages`, `discounts`). Ini bertentangan dengan prinsip target `AP-04`/`TARGET_ARCHITECTURE` §9.2 "tidak ada transaksi DB yang menulis tabel dua domain"; dicatat sebagai risiko/OPEN desain.
  - `order_handler.go` juga membaca `payments`/`escrows`/`refunds` via SQL/repository langsung di beberapa query (mis. `order_handler.go:499,527,1799`; `admin_order_handler.go:461,630,732`), dan `order_query_service.go` membaca `refunds`/`payments`/`user_profiles`/`seller_profiles` langsung.
- **Audit/event:** Order `auditService.OrderCreated` dipanggil setelah persist; komentar menyatakan kegagalan audit hanya log dan tidak membatalkan flow (`order_creation_service.go:1581-1584`). Event order/auction/for_sale/negotiation memakai transactional outbox dan error InsertEvent dikembalikan (tidak ditemukan `_ = InsertEvent` di non-test commerce/pricing); outbox handler/registry test/allowlist ada di `worker/outbox_event_registry.go` dan `worker/outbox_worker.go`.
- **Admin:** admin auction cancel memakai `governance.auction.cancel` + audit `LogSafe` (`admin_auction_handler.go:153-155`); admin order read routes memakai `order.read`; admin order handler membaca `orders`/`escrows`/`refunds`/`for_sales`/`auctions`/`outbox` langsung.

### 3.3 Pricing/Promotion — fakta implementasi

#### 3.3.1 Discount

**FAKTA:**

- `DiscountService` (`backend/internal/pricing/discount/application/discount_service.go:1-470`) menyatakan model: seller-funded & seller-created, applies to selling surface (`for_sale`/`auction`/`both`), type `percentage`/`flat_amount`, expiry-only `valid_until`, optional `total_usage_limit` (0 unlimited), optional `min_purchase` terhadap final transaction price, anyone knowing code may attempt, `PricingToken` sole transaction-pricing authority, discount does not mutate `for_sales.price`/auction price, calculated server-side at checkout (`discount_service.go:5-26`; entity `discount.go:226-240`).
- Code canonicalization/validation: ASCII trim+upper, A-Z/0-9, length 3–20; `ValidateDiscountCode` (`discount.go:59-132`); `discounts_code_canonical_key` unique.
- Economic cap `MaxDiscountPercentage = 50` (`discount.go:143-148`); validation checks active/expiry, cap, seller ownership, surface, min purchase, usage limit (`discount_service.go:324-434`).
- Once used (`current_usage_count > 0`), `UpdateDiscount` freezes code/type/value/applies_to/min_purchase and rejects changes (`discount_service.go:128-223`); ownership enforced on locked row (`155-157`). `RecordUsage` locks discount row, rechecks active/expiry/limit, dedups by user+order, inserts usage and increments count (`460-530`).
- Routes: public/authenticated read/validate endpoints under `/discounts`; seller create/update/deactivate under `RequireActiveAccount`+`RequireSellerMiddleware` (`routes_core.go:763-777`), but service itself enforces ownership and seller-funded creation inputs. **Tidak ditemukan outbox/event/audit emission untuk perubahan discount di source** (`rg` pada pricing/discount tidak menemukan InsertEvent/audit); ini gap event/audit untuk perubahan penting bila Owner memerlukannya.

#### 3.3.2 Pricing token

**FAKTA:**

- `PricingTokenService` (`backend/internal/pricing/token/application/pricing_token_service.go`) adalah authority snapshot:
  - Header dokumen source: values computed once at token generation and never recomputed; commission on `(subtotal - discount)`, safety `final_order_value >= commission_amount`, discount percentage capped 50% (`pricing_token_service.go:8-15`).
  - Fields token (`pricing_token.go:60-110`; schema `000001` 1625–1662): `user_id`, `quantity`, `unit_price`, `subtotal`, `shipping_total`, `commission_percent`, `commission_amount`, `escrow_amount`, `discount_code/type/value/amount`, `shipping_option_id/name/transport_type`, `address_id`, `address_snapshot` JSONB, `negotiation_id`, `auction_id`, `discounted_product_amount`, `service_fee_amount`, `total_payable_amount`, `is_used`, `order_id`, `expires_at`, `source_type`, `source_id`, `product_id`, `shipping_quote_id`, `chat_id`, `discount_id`.
  - `GenerateForForSale` (289–552): validates request shipping source mutually exclusive (quote vs setup), reads shipping quote/setup via shipping repositories, calls `DiscountService.ApplyDiscountAtCheckout`, reads commission config via `Platform ConfigService`, computes money flow `calculatePostDiscountMoneyFlow`, reads address snapshot via `addressRepo` from Identity, writes `pricing_tokens`. `GenerateForAuction`/`GenerateForNegotiation` exist (929–1264+).
  - `ValidateForOrderLocked` (572–615) locks token row `FOR UPDATE`, validates no reuse/expiry/ownership/source/product/quantity/address/shipping; `FinalizeOrderConsumption` (621–655) calls `DiscountService.RecordUsage` then marks token used + links order ID in same tx.
  - `PricingTokenHandler.GetToken`/preview/validate routes are authenticated under v1 (`routes_core.go:288-291`); token snapshot is returned for client display; no direct endpoint evidence of raw address fields in pricing snapshot; address JSON stored in DB.
- **Cross-domain reads:** service imports `commerce/auction`, `commerce/forsale`, `commerce/negotiation`, `commerce/order`, `commerce/shipping`, `identity/address` entities/repos and queries those tables directly; it uses `commerce/shared` helper; this is source coupling that target `DC-46` is meant to replace with explicit contracts/projections.
- **Cross-domain transaction:** token consumption and discount usage are executed inside OrderHandler's transaction alongside order/auction writes (see §3.2.3).

#### 3.3.3 Promotion contract

**FAKTA:**

- `PromotionContractService` (`backend/internal/pricing/promotion/contract/application/contract_service.go`):
  - Entity lifecycle statuses/kind/target vocabulary: `pricing/promotion/contract/entity/contract.go:1-260`; statuses `pending_review`, `prepared`, `active`, `paused`, `finalizing`, `rejected`, `finalized`; kind `internal`/`external`; target types in `pricing/promotion/entity/target_type.go`; `promotion_contract_*` tables.
  - `Submit` (475–718) is canonical creation path:
    - validates kind/budget/duration (duration > 0; technical representation bound only; source comment asserts no business max duration), target queue (internal requires ≥1; external requires creative and exactly one server-created external creative target; internal max queue = `MaxTargetsPerContract`), geography selection (nationwide XOR non-empty city IDs), idempotency key required;
    - external media validated via `CreativeMediaValidator` before tx; validation inspects exact object bytes (`ExternalProductMediaValidator` in `promotion/application/external_product_media_validation.go` using platform mediaresolve/mediaupload/s3presign);
    - transaction order: `cutover.AssertWritable` first; platform gate `promotion_delivery_enabled` via `ConfigService`; seller eligibility gate `SellerEligibilityGate.EnsureCanPromote`; min daily budget × duration check; CPM config read; canonicalize city IDs against `canonical_geographies`; idempotency claim FIRST WRITE (`promotion.submit:<seller>:<rawKey>` fingerprint); create zero-balance `PROMOTION_ALLOCATION` holder via `ledger.GetOrCreateHolderAccount`; create contract `pending_review` with zero funding snapshot; targets/geography/provider; review history submit; emit `promotion.campaign.submitted`; all within one tx.
  - `SellerEligibilityGate` production implementation `RoleCheckerSellerEligibilityGate` delegates to `RoleChecker.HasActiveSellerCapability` (`seller_eligibility_gate.go:12-73`) (account active + seller profile + active subscription).
  - `Approve` (910–1030+): locks contract, checks status pending_review, `fundingEligible` (seller/target/creative currently eligible by `roleChecker`/operability), reads DB clock, calls `finance.ApplyPromotionCreditToBudget` (FinanceService), computes amount due, updates contract fields and status (if due=0 → `active` immediately; if due>0 → `prepared` with funding deadline 24h from approval), persists contract, if due>0 creates one `billing_transactions` funding row via `BillingService.CreateBillingTransaction` with `SystemCallerID` as system actor, records review history approve, emits `promotion.campaign.approved`; all in one tx.
  - `Reject` (1041–1108+): requires non-empty reason, pending_review only, status `rejected`, review history reject, emits `promotion.campaign.rejected`, no billing/ledger movement.
  - `FinalizePromotionContractFunding`/`FinalizeBySystem`/`Finalize`/`AdminStop`/`Cancel`: lock contract, `cutover.AssertWritable`, billing lock/failed handling, read allocation balance via direct ledger repo, `finance.RecordPromotionContractFunding`, `finance.RecordPromotionAllocationReleaseSplit`, status updates, terminal events (`promotion.campaign.funding_expired`, `completed`, `admin_stopped`); source comments describe silent reasons (SELLER_STOPPED/FUNDING_FAILED/TARGET_INELIGIBLE no event by policy) — **FAKTA perilaku source, bukan teks `OWNER_DECISIONS.md`**.
  - `Pause`/`PauseBySystem`/`Resume` (`pause_service.go`): pause invalidates issued tickets and sets `paused`; resume restores planned finish by paused duration; `PauseBySystem` reason `TARGET_INELIGIBLE`; pause/resume emit `promotion.campaign.auto_paused`; seller ownership enforced; authority/capability route.
  - `TargetOperabilityAdapter` calls `OperabilityCheckerImpl`; `Approve`/`Submit`/selection/qualification use it.
  - Admin routes (`routes_core.go:928-963`): monitoring reads `finance.withdraw.read`, admin stop `promotion.contract.stop`, review list/history/approve/reject/creative invalidate/restore `promotion.contract.review`. These handler paths do NOT call existing `audit.AdminAuditLogger`/AuditPort; they only write `promotion_contract_review_history` (domain table) (`rg audit` pada pricing/promotion/contract kosong). This is a gap against `B-13`/`B-19` to be closed by target contract.
  - `PromotionFinalizationWorker` (`worker/promotion_planned_finish_worker.go`) only triggers `FinalizeDueContracts` and `FinalizeContractsWithoutOperableTargets` on canonical service; respects cutover freeze. `seller.subscription.expired` event is consumed by `SellerSubscriptionExpiredHandler` (direct UPSERT auctions) and notification worker.
  - `cutover.AssertWritable` is called as first statement in promotion mutating tx; `promotion_cutover_freeze` row is a legacy cutover safety gate (`promotion/cutover/cutover.go:1-100`), still seeded in canonical schema. External product legacy tables remain archive; source comments state legacy external product user APIs/review are purged; `pricing/promotion/application/promotion_service.go` now only media validation hook.
  - `platform config` gate `promotion_delivery_enabled` seeded `disabled`; promotion contract submit explicitly returns `ErrPromotionDisabled` when disabled (`contract_service.go:566-572`); selection/delivery also enforce same gate (`selection_service.go:167-177`; `delivery_service.go:267-272`).
- **Budget/config authority:** `ConfigService` reads `promotion_cpm`, `promotion_min_daily_budget`, `promotion_delivery_enabled`; `GetPromotionCPM`/min daily validate positive whole Rupiah; delivery disabled gate also used by selection/delivery. Config keys seeded values are source facts; whether promotion business policies are Owner-approved is not in `OWNER_DECISIONS.md` (see §13).

#### 3.3.4 Promotion delivery, measurement, qualification

**FAKTA:**

- `DeliveryHandoffService.SelectForDelivery`/`SelectForDeliveryTargets` (`contract/application/selection_service.go:1-260+`):
  - transaction/read-only; checks `promotion_delivery_enabled` via `ConfigService`; samples active contracts inside planned window (`status='active'` + `planned_start <= now < planned_finish` query in `listCandidateContracts`) with random order/fairness; requires positive ledger allocation balance read via `financial_accounts`; resolves first operable target via `OperabilityChecker`; returns `DeliveryCandidate{ContractID, SellerID, Kind, TargetType, TargetID}`; narrows target types for commerce tabs.
  - It reads `promotion_contracts`, `promotion_contract_targets`, `financial_accounts` and uses `OperabilityCheckerImpl` which directly queries `for_sales`, `auctions`, `auction_bids`, `products`, `users`, `seller_profiles`, `seller_subscriptions` (see §3.3.3/§3.4); this is cross-domain source coupling.
- `DeliveryService.IssueTicket` (`delivery/application/delivery_service.go:355-500`):
  - validates contract/target/viewer, surface (`feed`/`marketplace`), placement set closed V1: `feed_slot_1`, `feed_slot_2`, `marketplace_for_sale`, `marketplace_auction` (`delivery_service.go:61-86`), TTL default 15m (`DefaultTicketTTL` 59);
  - tx order: `cutover.AssertWritable` → config gate → lock contract → DB clock → contract active/delivering → **direct `ledger.GetAccountBalanceForUpdate` positive allocation check** → kind-aware billable target (`promoentity.IsBillableForContractKind`) → placement target type rule → reject seller self-delivery → block/mute check via `blockcheck.IneligibleSet` → geographic eligibility via contract geography and direct `addresses` query in `resolveViewerCityTx` (`delivery_service.go:291-304`) → pacing envelope via `EvaluatePacing` → insert `promotion_delivery_tickets` (`issued`, expires at DB now+TTL). No money movement on issuance.
  - `TargetEligibility` interface (`delivery/application/target_eligibility.go`) says concrete `OperabilityCheckerImpl` reads commerce authority directly; target state revalidated at qualification time.
- `DeliveryMeasurementService` (`delivery/application/measurement.go`):
  - `RecordIncluded` (server-side inclusion observation) writes immutable `canonical_promotion_delivery_events` rows `event_type='included'` with unique server-issued `exposure_id` per contract/viewer; returns exposure ID for the card; no outbox row; DB clock.
  - `AcknowledgeImpression`/`AcknowledgeClick` (client-explicit ack) validate echoed exposure belongs to contract/viewer and is an issued inclusion; record one `impression`/`click` per exposure with DB uniqueness; unknown exposure is safe no-op; repeated ack idempotent success; mismatch errors; no money movement.
  - `GetContractAnalytics` returns projection; handler route `/promotions/impressions`, `/promotions/clicks`, `/promotions/qualifications` under authenticated v1 + `RequireActiveAccount` (`routes_core.go:1684-1691`).
- `DeliveryService.RecordQualifiedView` (`qualification_service.go:40-295`):
  - preflight locks/reads ticket/viewer; validates evidence: `min_visible_fraction` 0.5–1.0, `continuous_ms >= 1000`, `sample_count >= 2`, continuous ms cannot exceed server-observed ticket age; checks idempotent QVI by ticket/evidence; tx: cutover → delivery gate → contract lock → ticket lock → ticket `issued` only, surface/placement billable, kind-aware target billable, placement target type, expiry DB clock, seller self-delivery reject, block/mute viewer ineligible, contract active + before planned finish, target operability revalidation tx/locked, geographic eligibility direct addresses, count QVI sequence N, `finance.PromotionCharge(n, c.CPMRupiah)`, insert `promotion_qualified_impressions`, call **`finance.RecordQualifiedImpression`** with same tx (ledger charge), mark ticket consumed, all in one transaction. Completion returns duplicate=true for retried ticket/evidence.
  - `platform/events` lacks promotion measurement event constants; `canonical_promotion_delivery_events` rows are written directly, not via outbox. `promotion_campaign` events exist and are consumed by notification worker.
- **Consumer bridges:** `commerce/promotion/commerce_promotion_injector.go` (marketplace For Sale/Auction tabs) and feed/search injectors call selection → ticket issuer → measurement inclusion/ack; bridge comments restrict one promoted card per page/tab and use canonical pipeline. It directly queries `for_sales`, `products`, `auctions`, `auction_bids`, `promotion_contract_creatives`, `promotion_contract_creative_media`, `promotion_creative_media_assets`, `users`, `user_profiles`, `seller_profiles` for hydration and joins (lines 690–830).

### 3.4 Platform shared contracts — fakta implementasi

#### 3.4.1 Config / feature gate (`DC-13`)

**FAKTA:**

- `platform/config/entity/config.go` model `platform_configs` key/value numeric/text/updated_by/updated_at; `ConfigService` (`platform/config/application/config_service.go`) menyediakan typed getters fail-fast (panic on missing/invalid for commission/withdrawal fee), controlled error getters untuk promotion CPM/min daily/delivery enabled. Keys used by P1-A (`config_service.go:30-45`): `for_sale_commission_percent`, `auction_commission_percent`, `seller_withdrawal_fee_rupiah`, `promotion_cpm`, `promotion_min_daily_budget`, `promotion_delivery_enabled`.
- Admin config routes (`routes_core.go:1274-1298`): `GET /admin/config`, `GET /admin/config/:key` require `config.view`; `PUT /admin/config/:key` requires `config.update.general` or `config.update.financial`. Handler further enforces financial key set and value validators (`platform/config/delivery/http/platform_config_handler.go:42-88, 145-180`); non-editable keys `min_withdrawal`, `max_withdrawal`, `withdrawal_threshold` rejected (`49-56`); mutation logs `adminAuditLogger.LogSafe` (`411`); config repository writes `platform_configs` with `INSERT ... ON CONFLICT`? (repository `platform_config_repository_impl.go:132,159`) — no outbox event emitted on config change.
- Public feature flag endpoint `GET /api/v1/config/feature/:key` (`routes_core.go:1402-1404`, handler `430-505`) is authenticated by v1 middleware and reads **any** config key via `ConfigService.GetConfig`, then maps numeric `>0` or `0` to `true` (`isFeatureEnabled`, `513-528`); it returns only key+enabled but lacks an allowlist of feature keys.
- `platform_configs` seed values listed §3.1; `promotion_delivery_enabled` disabled by default. `seller_subscription_configs` is a separate commerce/subscription table, not `platform_configs`.

#### 3.4.2 Geography (`DC-14`)

**FAKTA:**

- `platform/geography/geography.go` declares Geography Master ownership: `canonical_geographies` is the ONE master; normalized BPS codes; levels province/regency/district/village; `Validator.ValidateAddressScope`/`ResolveAddressScope`/`ResolveProvinceCity`/`ValidateProvinceCity` enforce parent links in tx; `seed.go` embeds `data/geography.tsv.gz` and seeds once when table empty (idempotent); `cmd/migrate` always seeds geography per `backend/migrations/README.md:65-67`.
- Geography API routes (`routes_core.go:720-730`) under authenticated v1: `/geographies/provinces`, `/provinces/:code/regencies`, `/regencies/:code/districts`, `/districts/:code/villages`, `/villages/:code`; no separate write API.
- Consumers:
  - Identity `AddressService` uses `GeographyScopeValidator.ResolveAddressScope` (`address_service.go:42-54, 495-503`) and stores canonical names/postal.
  - Commerce shipping `seller_shipping_service.go` and `shipping_quote_service.go` use `ResolveProvinceCity` for destination coverage/quote.
  - Promotion contract `canonicalizeCityIDs` (`contract_service.go:2598+`) queries `canonical_geographies` directly via SQL for city_name/parent_code rather than a Geography query contract/service; promotion delivery uses stored contract geographies (`promotion_contract_geographies`) and direct `addresses` city lookup for viewer geo eligibility.

#### 3.4.3 Media/object storage (`DC-15`)

**FAKTA:**

- `platform/mediaupload/handler.go` exposes `POST /media/upload-url` under authenticated v1, no seller gate (`routes_core.go:285`). It accepts content types jpeg/png/webp/gif/mp4, folders `images/content`, `images/commerce`, `images/chat`, `images/evidence`, `videos/content`, `videos/commerce`, `videos/chat`, `videos/evidence` (`handler.go:29-51`); mints timestamped user-scoped keys for folder uploads or validates fixed/versioned identity keys (`images/avatars/{user_id}/{version}.jpg|png`, `images/stores/{user_id}.jpg`, `images/profile-covers/{user_id}/{version}.jpg`) and owned commerce keys (`handler.go:210-415`); create-once headers `If-None-Match: *` for non-store keys; presign TTL 15m (`MediaUploadTTL` 27); optional `media_staging` upsert with `creation_intent_id` and 7-day TTL (`MediaStagingTTL` 115; `upsertStaging` 163–178); optional attached external product media key check rejects re-upload.
- `platform/mediaresolve/mediaresolve.go` is read projection: canonical order CDN URL → fresh presigned GET (if CDN unset) → absolute external URL pass-through; supports storage key or legacy bucket/CDN URL normalization; optional helpers fail-open to trimmed reference on resolution error (`ResolveOptional`, `ResolveOptionalValue`, lines 96–129). `ResolveMediaReadURL` returns error for malformed refs; `mediaresolve` has default config set at bootstrap.
- `platform/mediastaging/mediastaging.go` defines staging live-marker contract: `LockIntent` selects staging rows FOR SHARE, `ConsumeIntent` deletes on successful create, `RequireKeysLive` rejects creates with expired/missing staging rows for creation prefixes (`images/content`, `videos/content`, `images/commerce`, `videos/commerce`), `ErrStagingExpired`. `platform/s3presign/presign.go` issues SigV4 presigned PUT/GET/DELETE and supports If-None-Match/ETag conditions.
- **Boundary/security facts:**
  - KYC evidence uses a separate Verification endpoint in `governance/verification/delivery/http/verification_handler.go:85-145` with `kyc/{userID}/{docType}/{ts}{ext}` key prefix and private bucket/presigned PUT; documents validated in `verification_document_service.go:131-132`. General `/media/upload-url` still accepts folder names `images/evidence`/`videos/evidence` and writes presigned URLs against its configured bucket (bucket separation/config live **UNVERIFIED**). The source distinguishes general `evidence` namespace from KYC `kyc/` namespace, but the naming overlap is a security boundary risk to make explicit in target contracts.
  - Media storage ownership is fragmented across domain tables: `products.media_urls` JSONB (`000001` 1676–1698), `post_media`, `comment_media`, `chat_media_assets`/`chat_message_media_assets`, `promotion_creative_media_assets`, legacy `external_product_media`; `worker/media_orphan_reconciliation_worker.go` scans general content/commerce prefixes and reads `post_media`, `comment_media`, `promotion_creative_media_assets`, `external_product_media`, `products.media_urls` directly (worker cross-domain read/cleanup boundary; worker handles staging claim `UPDATE media_staging`).
  - `media_resolve` and media upload are platform technical services; media metadata/content ownership must remain domain-specific (`Product`, `Promotion`, `Social`, `Interaction`, `Verification`).

### 3.5 Consumer client facts

**FAKTA (statis; runtime UNVERIFIED):**

- **Mobile Flutter** consumes seller onboarding/subscription endpoints (`/seller/onboarding`, `/seller/subscription`, `/seller/subscription/config`, `/seller/subscription/payment-methods`, `/seller/subscription/initiate`), address/geography, pricing token preview/validate, order flows, discount and promotion contract surfaces, feed/search promoted card endpoints (`/promotions/impressions`, `/promotions/qualifications`, `/promotions/clicks`), and public browse/search. Representative paths: `apps/mobile/lib/shared/promotion/promotion_acknowledgement.dart:34-51`, `promotion_viewability_tracker.dart:246`, `apps/mobile/lib/domains/user/preference/seller/...`, tests under `apps/mobile/test/domains/commerce/pricing/promotion/*`, `features/marketplace/*`, `features/search/*`.
- **Admin React** consumes promo monitoring/read endpoints (`finance.withdraw.read`), promotion review/approve/reject/creative endpoints (`promotion.contract.review`), admin stop (`promotion.contract.stop`), and seller subscription config/recovery; representative `apps/admin/src/lib/api/promotionMonitoring.ts`, `promotionReviews.ts`, `apps/admin/src/pages/PromotionMonitoringPage.tsx`, `apps/admin/src/types/promotion-monitoring.ts`.
- **Website Next.js** is read-only public consumer of For Sale/Auction/Search/Profile public APIs (e.g. `apps/web/src/components/for-sale/*`, `components/auction/*`, `test/seller-dual-avatar.test.mjs`, `profile-status.integration.test.mjs`); no mutation/admin auth, no direct DB.

### 3.6 Ringkasan temuan baseline P1-A

| ID | Temuan (FAKTA) | Evidence |
|---|---|---|
| F-P1A-01 | Seller authority tersebar di beberapa implementasi (Identity `RoleCheckerDB`, Platform capability predicate, Commerce `seller_market_authority_sql`, middleware, order/auction/for-sale checks) dengan variasi predicate (subscription-exempt exception, system caller bypass). | §3.2.1; `role_checker_db.go`, `market_authority.go`, `seller_market_authority_sql.go` |
| F-P1A-02 | KYC accumulation source menghitung order completed net refund gateway-succeeded, belum menghitung Bid yang kalah sesuai `B-01`/`B-04`. | `order_kyc_gate.go:14-131`, `order_repository_extensions.go:305-350` |
| F-P1A-03 | Identity Address dan Commerce saling menulis/membaca langsung: DB trigger addresses→for_sales/auctions; `AddressService` memanggil `HealDeferredListings`; Commerce memakai address repo/entity langsung; Order/Token menyimpan address snapshot. | §3.2.3, §3.4.2; migration 529–597, 3067–3068; `address_service.go:10-11,486-489`; `pricing_token_service.go:45-46,749+` |
| F-P1A-04 | Order checkout menjalankan tulisan lintas domain Order/Auction/PricingToken/Discount dalam satu DB transaction. | `order_handler.go:1045-1450`; `order_creation_service.go:1094-1525`; `pricing_token_service.go:621-655` |
| F-P1A-05 | Promotion contract/approval/delivery/qualification memanggil Finance/Billing di dalam transaksi yang sama dan membaca/menulis sebagian ledger melalui `LedgerRepository` langsung; lock order terdokumentasi di source tetapi belum terbukti runtime. | `contract_service.go:640,910-1030,1482-1485,2056-2119`; `delivery_service.go:425`; `qualification_service.go:232-275` |
| F-P1A-06 | Operability/promotion selection/delivery/monitoring/Injector membaca tabel Commerce/Identity/Finance langsung via SQL/join (tanpa kontrak publik); monitoring join `users`/`user_profiles`/`financial_accounts`/`billing_transactions`/`ledger_transactions`/`ledger_entries`; `commerce/promotion` join tabel commerce/identity/promotion langsung. | `pricing/promotion/application/operability_checker.go`; `pricing/promotion/monitoring/.../monitoring_repository_impl.go:68-142,550-610`; `commerce/promotion/commerce_promotion_injector.go:690-830`; `selection_service.go` |
| F-P1A-07 | Promotion measurement (`included`/`impression`/`click`) ditulis langsung ke `canonical_promotion_delivery_events`; QVI charge via FinanceService; tidak ada outbox untuk measurement events; `promotion.campaign.*` event via outbox dan notification worker; admin review/stop tidak memakai AuditPort/AdminAuditLogger. | `measurement.go`; `qualification_service.go`; `contract_service.go:1196-1235,2140+`; routes 928–963 |
| F-P1A-08 | Generic media upload endpoint mengizinkan folder `images/evidence`/`videos/evidence` sementara KYC memakai namespace privat `kyc/`; orphan worker dan beberapa domain membaca metadata media lintas-domain langsung. | `mediaupload/handler.go:30-51`; `verification_handler.go:85-145`; `media_orphan_reconciliation_worker.go:45-80,360-420` |
| F-P1A-09 | Banyak aturan perilaku source (discount 50% cap/immutability, promotion lifecycle/funding/pacing/duration, auction subscription-exempt bid, expired seller exclusion, beberapa wording "Owner decision") tidak tercatat di `OWNER_DECISIONS.md`; source comments bukan kanonik. | §2.2 note; source files cited §3.2–3.3 |
| F-P1A-10 | `platform/config/feature/:key` dapat membaca config key apa pun untuk user terautentikasi dan menilai numeric `>=0` sebagai enabled; tidak ada allowlist key feature; config mutation tidak emit outbox. | `platform_config_handler.go:430-528`; `platform_config_repository_impl.go` |
| F-P1A-11 | `DC-15` staging/lifecycle dan `DC-13`/`DC-14` teknis ada sebagai service, tetapi ownership metadata media dan kontrak baca/tulis lintas-domain belum eksplisit; promotion contract membaca `canonical_geographies` langsung, monitoring/promotion injector join lintas domain. | §3.4; source paths |
| F-P1A-12 | Domain PRELIMINARY Commerce/Seller dan Pricing/Promotion belum memiliki audit boundary mendalam sebelumnya; dokumen ini adalah audit pertama yang memetakan source aktual dan dependency-nya. | `PHASE_1_DOMAIN_CONTRACT_INVENTORY.md` §7; `TARGET_ARCHITECTURE.md` §15 |

---

## 4. Domain Boundary dan Ownership (Target)

> **Status:** boundary/ownership di bawah adalah **REKOMENDASI** yang diturunkan dari `B-01`–`B-20`, `TARGET_ARCHITECTURE.md`, dan audit statis ini. Domain yang sebelumnya **PRELIMINARY** (Commerce/Seller, Pricing/Promotion, Platform) tetap memerlukan approval Owner/arsitektur; keputusan Owner yang sudah mengikat tidak diubah.

### 4.1 Peta ownership target P1-A

| Domain target | Data/agregat yang dimiliki | Aturan yang dimiliki | Bukan milik domain |
|---|---|---|---|
| **Commerce/Seller** (PRELIMINARY; boundary kini terpetakan) | `seller_profiles`, `seller_subscriptions`, `seller_subscription_configs`, `seller_reputation_state`, `seller_monthly_metrics`; `products`, `for_sales`, `auctions`, `auction_bids`, `orders`, `order_items`, `order_summaries`, `order_ratings`, `shipping_proofs`, `order_overdue_reminders`, `resolution_cases`/events, `negotiation_sessions`/`negotiation_price_history`, `shipping_options`/`shipping_coverages`/`shipping_quotes`/`shipping_city_overrides`/`product_shipping_options`, `payment_methods`/catalog (Commerce checkout/payment method configuration; Finance tetap ledger authority), `product_view_events`/analytics, Commerce governance `commerce_violations` sesuai boundary Governance. | Seller authority rules (account status + seller profile + subscription, For Sale/Auction sama; KYC bukan authority); seller onboarding/profile/subscription lifecycle; catalog/listing/auction/bid/order/negotiation/shipping lifecycle; order KYC threshold consumption (`B-01`/`B-04`) dengan menggabungkan status KYC authoritative + data akumulasi Buy+Bid milik Commerce; Commerce lifecycle events/read projections. | Tidak memiliki Identity/account status/user role/address/terms; tidak memiliki KYC status/evidence/NIK; tidak memiliki ledger/saldo/finance billing; tidak memiliki bank account/withdrawal; tidak memiliki capability catalog/grants; tidak memiliki notifikasi/FCM/realtime transport; tidak memiliki search index authority. |
| **Pricing/Promotion** (PRELIMINARY; boundary kini terpetakan) | `discounts`, `discount_usages`, `pricing_tokens`; `promotion_contracts`, `promotion_contract_targets`, `promotion_contract_geographies`, `promotion_contract_creatives`, `promotion_contract_creative_media`, `promotion_contract_review_history`, `promotion_creative_media_assets`, `promotion_delivery_tickets`, `promotion_qualified_impressions`, `canonical_promotion_delivery_events`, `promotion_cutover_freeze` (cutover safety, legacy transition), legacy archive `external_products`/`external_product_media` (tidak authority baru). | Discount rules (seller-funded/created, code canonicalization, expiry/usage/min/cap, immutable-after-use source rules — canonical decision status OPEN §13); pricing quote/token snapshot authority; promotion contract lifecycle, targeting/creative validation, funding/pacing/delivery gating, delivery ticket/QVI measurement projection, promotion business events. | Tidak memiliki Commerce listing/auction/order state; tidak memiliki ledger/balance/billing financial records (memakai Finance/Ledger contract); tidak memiliki Identity address/user/seller profile; tidak memiliki KYC/evidence; tidak memiliki capability catalog/grants (Platform/Governance); tidak memiliki canonical geography master (Platform); tidak memiliki media storage infrastructure (Platform) atau notification/realtime (Interaction/Presence). |
| **Identity & Access** (approved P0-B scope) | `users`, `user_profiles`, `auth_refresh_sessions`, `addresses`, `terms_acceptances`, `users.role`, lifecycle `users.account_status`; privacy/contact/identity data. | Account status/role/session/address/terms acceptance; public profile basic identity; `DC-01`/`DC-05`/`DC-07` (P0-B `DC-09 Address`) contracts; address validation against Platform geography. | Tidak memiliki seller authority rules/seller subscription; tidak memiliki KYC status (`user_verifications.status` milik Verification); tidak memiliki capability grants (Platform/Governance); tidak memiliki bank/withdrawal/ledger. |
| **Verification/KYC** (approved P0-C scope) | `user_verifications`, verification documents/evidence, NIK binding/fingerprint, public KYC projection. | KYC review/lifecycle/status semantics (`B-02`/`B-04`/`B-07`/`B-18`), evidence retention/key rotation, legal identity query/projection; `DC-18`–`DC-23`. | Tidak memiliki seller authority, listing/order/auction, discount/promotion, address (Identity), or ledger. |
| **Finance/Ledger** (approved P0-D scope) | financial accounts/ledger transactions/entries, balance/withdrawable projections, billing/financial refund records sesuai P0-D1; review kepemilikan rekening authority (`DC-30`). | Single ledger write authority; fee/settlement/reserve/restore/posting commands; reconciliation read/repair command (`DC-27`–`DC-31`); billing transaction authority. | Tidak memiliki Commerce listing/order lifecycle, promotion contract lifecycle/delivery measurement, bank account lifecycle, withdrawal lifecycle, or user/KYC data. |
| **Platform (shared technical)** (PRELIMINARY) | `platform_configs`, `canonical_geographies` + seed, `media_staging`, `outbox`/`outbox_archive` envelope infrastructure, `idempotency_records`, service config/geography/media/event infrastructure; capability catalog/grants bersama Governance (`B-17`). | Platform config/feature gate authority; Geography master/validation; media presign/read/staging infrastructure; event envelope/outbox infrastructure; idempotency technical guard; masking utility; capability catalog/grants (bersama Governance). | Bukan domain bisnis; tidak memiliki user/account status/role/terms acceptance/address; tidak memiliki seller authority rules; tidak memiliki Commerce ordering/listing data; tidak memiliki ledger; tidak memiliki promotion lifecycle data; tidak memiliki KYC evidence. |
| **Governance & Audit** (PRELIMINARY) | AuditPort records/append-only audit, moderation/review policy/reason definitions, governance/support cases bila tercakup; `audit_events`/audit capability. | Policy/reason catalog & enforcement commands ke owning domain (`B-16`), AuditPort append-only (`B-13`/`B-19`), review capability separation (`B-07`), moderation action orchestration; tidak menulis data domain langsung. | Tidak memiliki account status transitions (Identity), KYC/bank review decisions (Verification/Finance), ledger, listing/order/auction state, promotion contract state, atau capability grants milik Platform/Governance sesuai `B-17` (dibatasi keputusan bersama). |
| **Interaction/Notification, Social, Discovery/Search, Realtime/Presence, Background Processing** | Consumer/projection runtime dan read model masing-masing; notification/chat/social/feed/search/transport; worker runtime. | Notification/inbox/push/realtime effects, projection/read model, runtime scheduling/retry/DLQ; mengonsumsi event Commerce/Promotion. | Bukan pemilik data Commerce/Pricing/Identity/KYC/Finance; tidak boleh menulis tabel domain owning. |

### 4.2 Batas yang harus ditegakkan untuk P1-A

**REKOMENDASI (turunan `AP-01`–`AP-04`, `B-01`/`B-15`/`B-17`/`B-18`):**

1. **Seller authority:** Commerce/Seller adalah satu-satunya pemilik evaluasi aturan seller authority (account status dari Identity, seller profile + subscription dari Commerce). Identity hanya menyediakan status akun/role; Platform/Capability hanya menegakkan capability dan tidak mengevaluasi seller profile/subscription; consumer (Commerce routes, Withdrawal/Bank Account, Promotion, Order/Auction) memakai kontrak `DC-24`, bukan SQL/import repo langsung. Predicate duplikat di `RoleCheckerDB`/`platform/capability/role_querier_adapter`/`commerce/shared` harus direkonsiliasi menjadi satu kontrak publik; source comments mengenai pengecualian auction harus menjadi Owner decision atau dihapus dari desain target (lihat §13).
2. **Commerce data:** `seller_profiles`, `seller_subscriptions`, `for_sales`, `auctions`, `auction_bids`, `orders`, `negotiation_*`, `shipping_*`, `products` hanya ditulis application service Commerce/Seller. Tidak ada trigger DB lintas domain, tidak ada `AddressService` yang memanggil `HealDeferredListings`, tidak ada worker yang `UPDATE auctions`/`products` langsung, tidak ada admin/query layer yang menulis langsung.
3. **Pricing/Promotion data:** discount, pricing token, promotion contract/target/creative/delivery/qualification hanya ditulis layer application Pricing/Promotion. Tidak ada Commerce/Order/Auction/Worker yang menulis tabel Pricing/Promotion (termasuk consumption token/discount usage) di luar kontrak/command Pricing/Promotion; tidak ada Pricing/Promotion yang menulis tabel Commerce/Identity/Ledger/Billing.
4. **Platform data:** `platform_configs` hanya ditulis Config service/admin config use case; `canonical_geographies` hanya ditulis seed/Platform migration; `media_staging` hanya ditulis media upload/staging use case (cleanup worker klaim staging via kontrak platform); `outbox`/`outbox_archive` hanya ditulis outbox infrastructure atas nama producer transaksi domain; `idempotency_records` hanya ditulis idempotency port.
5. **Cross-domain read:** query lintas domain hanya lewat published query/read contract atau read model/projection; join SQL langsung (`users`, `user_profiles`, `seller_profiles`, `financial_accounts`, `ledger_*`, `billing_transactions`, `addresses`, `for_sales`, `auctions`, `promotion_*`) adalah pelanggaran target yang harus dihapus bertahap setelah pengganti disetujui.
6. **Domain boundary `PRELIMINARY`:** Commerce/Seller dan Pricing/Promotion kini memiliki bukti audit yang cukup untuk boundary target, tetapi keputusan bisnis source-only dan open question tetap harus ditandai; jangan mengklaim aturan source-only sebagai keputusan Owner.

---

## 5. Single-Writer Authority

| Data/agregat | Owning domain target | Jalur tulis resmi target | Fakta jalur tulis source / gap |
|---|---|---|---|
| `seller_profiles` | Commerce/Seller | Commerce/Seller seller application service/repository | `SellerRepositoryImpl` writes; `SellerOnboardingService` reads Identity user/address; `SellerHandler` profile update via seller repo. Target: onboarding contract mengonsumsi Identity query tanpa entity/repo import. |
| `seller_subscriptions`, `seller_subscription_configs` | Commerce/Seller | Commerce/Seller subscription service/repository; admin config handler via subscription service/repo | `SubscriptionRepositoryImpl`; `SellerSubscriptionPaymentService` reads/locks `payments` langsung; `SellerSubscriptionExpiryWorker` updates subscription repo + outbox. |
| Seller market authority (derived, no separate table) | Commerce/Seller rules; Identity accounts; Platform capability enforcement | Commerce/Seller `DC-24` evaluation contract; consumer route/service memanggil kontrak | Predicate diduplikasi di `RoleCheckerDB`, `platform/capability/market_authority.go`, `commerce/shared/seller_market_authority_sql.go`, middleware, order/auction/for-sale; system-caller bypass di role checker. |
| `for_sales`, `products`, `seller_reputation_state`, `product_view_events` | Commerce/Seller | Commerce/Seller product/forsale application services | `ForSaleService`/`ForSaleRepositoryImpl`/`ProductRepositoryImpl`; DB trigger addresses→for_sales; `AddressService`→`HealDeferredListings`; promotion injector reads direct. |
| `auctions`, `auction_bids` | Commerce/Seller | `AuctionService`/auction repo, bid repo | `AuctionService` writes; DB trigger addresses→auctions; `SellerSubscriptionExpiredHandler` direct SQL `UPDATE auctions`; `OrderHandler` locks/updates auction in order tx; `AuctionService.PlaceBid` reads order repo for KYC accumulation. |
| `orders`, `order_items`, `order_summaries`, `order_ratings`, `resolution_cases`, `shipping_proofs` | Commerce/Seller | Order application services/repositories | OrderHandler orchestrates order + pricing token + auction updates in one tx; order query/admin handlers read `payments`/`escrows`/`refunds`/`users` etc direct. |
| `negotiation_sessions`, `negotiation_price_history` | Commerce/Seller | Negotiation service/repository | Writes via negotiation repo; outbox events; consumer `for_sale_lifecycle_event_handler` writes obligation via outbox; shipping quote service imports chat entity/repo. |
| `shipping_options`, `shipping_coverages`, `shipping_quotes`, `shipping_city_overrides`, `product_shipping_options` | Commerce/Seller | Shipping application services/repositories | Writes via shipping repos; reads `canonical_geographies` via Geography validator; shipping quote uses Chat entities; no direct Pricing writes. |
| `discounts`, `discount_usages` | Pricing/Promotion | Discount application service/repository | `DiscountService`/`DiscountRepositoryImpl`; **OrderHandler invokes pricing token consumption which invokes DiscountService.RecordUsage within order tx** (cross-domain tx); no outbox/audit events found. |
| `pricing_tokens` | Pricing/Promotion | PricingTokenService/repository | `PricingTokenRepositoryImpl`; `OrderHandler` validates/finalizes token within order tx (cross-domain write orchestration); token service reads Commerce/Identity repos directly. |
| `promotion_contracts`, targets, geographies, creatives, review history, creative assets | Pricing/Promotion | PromotionContractService and creative/pause services/repositories | Writes via contract repo/creative repo/target repo/geography repo/review history; direct `canonical_geographies` SQL read; direct ledger repo `GetOrCreateHolderAccount`/`GetAccountBalanceForUpdate`; admin review/stop writes review history but no AuditPort; admin monitoring/injector SQL joins lintas domain. |
| `promotion_delivery_tickets` | Pricing/Promotion | DeliveryService/DeliveryRepository | `IssueTicket` writes ticket; pause/finalize invalidates tickets via delivery repo; `selection_service` read-only; direct address query for viewer city; direct ledger read for allocation. |
| `promotion_qualified_impressions` | Pricing/Promotion | DeliveryService/QualificationService + DeliveryRepository | `RecordQualifiedView` inserts QI, calls FinanceService in same tx, marks ticket consumed; QI unique ticket/evidence; no outbox event. |
| `canonical_promotion_delivery_events` | Pricing/Promotion | DeliveryMeasurementService/MeasurementRepository | Direct insert/select; no outbox; unique exposure per event type. |
| `addresses` | Identity & Access | Identity address application service/repository | Address write only via Identity; but mutating tx calls Commerce `HealDeferredListings` and triggers Commerce table updates. Target: Identity owns address, publishes address event/projection; Commerce consumes contract/event. |
| `platform_configs` | Platform | Platform ConfigService/config handler | `PlatformConfigRepositoryImpl` writes; handler logs `LogSafe`; no outbox; public feature endpoint reads any key. |
| `canonical_geographies` | Platform | Platform geography seed/migration/service | `seed.go` copy rows; read by Identity validator, shipping validator, promotion contract direct SQL. |
| `media_staging` | Platform | media upload handler/mediastaging use case + cleanup worker claim | `mediaupload` upsert; create handlers consume via `mediastaging`; orphan worker claims/updates staging; media metadata tables owned per domain (Product, Social, Interaction, Promotion, Verification). |
| Outbox / Audit | Platform outbox infra / Governance & Audit | Producer tx + outbox repository for events; AuditPort for audit | Commerce/Pricing mostly call outbox insert in tx; some events/audit not covered; admin promotion review/stop no AuditPort; order audit best-effort; `LogSafe` config/subscription admin. |

**REKOMENDASI:** setiap baris "gap" di atas ditutup dengan kontrak publik yang terdokumentasi atau dihapus setelah replacement terbukti; jangan menambah compatibility layer baru.

---

## 6. Matriks Producer–Consumer

| Kontrak | Provider (domain owning) | Consumer utama | Interaksi target | Data/aturan yang dipertukarkan | Aturan wajib |
|---|---|---|---|---|---|
| **DC-24** Seller authority & seller facts | Commerce/Seller | Platform/Capability, middleware/delivery, Admin BFF, Order/Auction/ForSale, Withdrawal/Bank Account (validasi consumer OPEN), Promotion | S query/command evaluasi + A event perubahan profile/subscription | `user_id`/seller ID, verdict allow/deny + reason, fakta input: account status dari Identity (`DC-01`), seller profile, subscription window/status; **bukan** KYC status/NIK | Fail-closed; gate KYC tidak menjadi seller authority; `B-01`/`B-15`/`B-16`/`B-17`; consumer tidak menduplikasi aturan. |
| **DC-25** Seller/public facts | Commerce/Seller | Identity public profile composition/BFF, Social, Interaction, Discovery/Search, public web/mobile | S query / A projection update | seller ID/store name/public profile facts, subscription visibility sesuai role, review/seller status aman; tanpa KYC/bank/private data | Hanya field publik yang disepakati; KYC badge dari `DC-21`; tidak membaca tabel Commerce langsung. |
| **DC-26** Commerce lifecycle events | Commerce/Seller | Interaction/Notification, Discovery/Search, Social projection, Pricing/Promotion operability, Governance/Audit, Admin work inbox, Background Processing, client read model | A transactional outbox (at-least-once, idempotent consumer) + S query bila perlu | event type/version, aggregate ID, status/transition, seller/buyer/resource ID aman, correlation/causation, payload minimal; tanpa PII sensitif | Ditulis atomik dengan state (`AP-04`); error outbox tidak boleh diabaikan; event internal retry tidak membuat notifikasi user (`B-19`); katalog final OPEN. |
| **DC-07** Address consumption | Identity & Access | Commerce/Seller (Order, ForSale, Auction, Shipping, PricingToken through Order/Pricing) | S query/snapshot contract (+ A event perubahan address untuk projection/listing effects) | address snapshot fields yang disepakati untuk checkout/shipping/origin (province/city/district/village/street/postal), primary/availability, versi/waktu; public origin hanya City+Province; map location hanya opt-in | `B-14`/`B-18`; Identity owns address; Commerce tidak memakai repository/trigger langsung; snapshot order immutable; efek perubahan alamat ke listing/order harus lewat kontrak (kebijakan OPEN). |
| **DC-13** Platform config/feature gates | Platform | Commerce/Seller (commission, subscription config? seller subscription config is Commerce table), Pricing/Promotion (promotion keys), Withdrawal/Finance, Admin, clients (flag read) | S typed query/gate; A config-change event/audit bila required | key allowlist, value typed, effective/updated_at/version, feature enabled boolean (public allowlist only); secret tidak pernah keluar | Nilai di-snapshot saat domain entity dibuat; fail-closed untuk gate keamanan/uang; perubahan config dicatat/audit; key yang tidak editable ditolak; jangan membaca secret. |
| **DC-14** Geography reference | Platform | Identity Address, Commerce Shipping/ForSale/Auction origin, Promotion targeting/geography, Admin/Mobile pickers | S query reference + S validation dalam tx consumer write | kode/nama/level/parent/postal canonical; hasil validasi chain Province→Regency→District→Village; versi/referensi | Satu master; nama/postal dari master; consumer tidak menyalin label client; promotion targeting memakai kontrak/validator, bukan SQL langsung. |
| **DC-15** Media/object storage | Platform (infrastruktur) + domain owning metadata | Commerce Product/ForSale/Auction/Shipping, Pricing/Promotion creative, Identity profile/address? (avatar/media identity), Social, Interaction, Verification (KYC bucket), Admin/Mobile | S presign upload/read URL + staging lock/consume; A cleanup/reconlice | storage key, bucket class/namespace (`kyc/` privat vs content/commerce/chat/evidence), content type/size/TTL, staging intent/live marker, readable URL; **tanpa** credential/secret, evidence mentah di event/log | Bucket KYC terpisah/akses terbatas; key milik user/domain; create-once untuk non-replace; staging race guard; cleanup idempoten; masking/fail-closed untuk data sensitif; `B-03`/`B-13`/`B-14`. |
| **DC-46** Pricing/Promotion eligibility, quote, token | Pricing/Promotion | Commerce/Seller Order/Checkout, Mobile/Admin checkout surfaces, Payment (via order snapshot), Promotion delivery | S preview/eligibility/quote/token validation/consume contract (+ A event perubahan bila perlu) | discount code/type/value/applies_to/min/expiry/usage; pricing snapshot fields (subtotal, discount, shipping, commission, service fee, escrow, total payable, source/product/user/qty), token identity/expiry/used/order link; **tanpa** client authority atas harga | Server-side canonical price; token immutable snapshot; token one-use/order-bound; discount usage once; seller-funded/ownership; fail-closed; cross-domain transaction boundary explicit; source-only business rules OPEN §13. |
| **DC-47** Promotion delivery/measurement events | Pricing/Promotion | Feed/Search/Commerce marketplace presentation, Interaction/Notification, Admin/Finance monitoring/read models, Background processing | A durable delivery measurement events/outbox + S query analytics/status | canonical contract ID, campaign status/target, issued ticket/exposure, event type `included`/`impression`/`click`, billable `qualified_impression` reference, charge/sequence, surface/placement, safely projected viewer/target references; tanpa data sensitif | Server-issued exposure/ticket; no fabricated impressions/clicks; one QVI per ticket/exposure; Finance ledger authority; delivery gate fail-closed; internal retries no user notifications; event catalog/outbox decision OPEN. |

---

## 7. Spesifikasi Kontrak untuk Sembilan DC

> Format kontrak di bawah adalah **semantik kontrak**, bukan penetapan nama endpoint/DTO/interface final. Nama operasi hanya label konseptual.

### 7.1 DC-24 — Commerce/Seller Authority & Seller Facts

**Provider/owner:** Commerce/Seller. **Status:** PRELIMINARY boundary menjadi target kontrak P1-A; aturan bisnis mengikuti `B-01`/`B-15`.

**Kontrak:**

- **Input fakta:**
  - Identity `DC-01`: account status (`active`/non-active/deleted) dan identitas dasar user.
  - Identity `DC-05`/`DC-10`: role canonical hanya untuk konteks non-seller-authority; bukan pengganti seller profile/subscription.
  - Commerce internal: existence `seller_profiles`, latest subscription window/status, subscription config/entitlement sesuai `seller_subscriptions`; source saat ini memakai latest row `ORDER BY created_at DESC LIMIT 1` atau latest `started_at DESC` untuk active window; kontrak harus menetapkan semantik "current/latest" secara eksplisit.
  - Verification KYC **tidak** menjadi input seller authority (`B-01`/`B-15`).
- **Operasi konseptual:**
  - `EvaluateSellerAuthority(user_id)` → verdict `allow/deny` + reason code (`account_inactive`, `seller_profile_missing`, `subscription_missing`, `subscription_expired`, `restricted` bila policy Commerce restriction termasuk dalam kontrak target—status restriction saat ini dicek di service ForSale/Auction melalui `commercegov`, bukan di predicate authority; perlu keputusan desain apakah restriction masuk verdict authority).
  - `GetSellerFacts(user_id)` untuk consumer/internal/admin BFF: profile/subscription facts aman; tidak membocorkan data pribadi/KYC.
  - Event perubahan seller profile/subscription/authority (`DC-26`) untuk consumer yang membutuhkan projection; event tidak boleh menjadi gate sinkron pengganti verifikasi.
- **Invariant:**
  - Authority tidak pernah diberikan hanya karena `seller_profiles` ada, atau hanya karena subscription ada tanpa profile, atau saat account tidak aktif (`B-01`/`B-15`; `CanonicalMarketAuthorityVerdict` source).
  - KYC approved/revoked/suspended tidak mengubah seller authority secara otomatis (`B-02`/`B-15`).
  - `SystemCallerID` tidak boleh melewati pemeriksaan authority/keamanan; identitas layanan internal harus eksplisit, terbatas, teraudit sesuai `B-20` dan `DC-04` P0-B.
  - Consumer Withdrawal/Bank Account tidak boleh mengasumsikan `IsSeller` source sebagai aturan final; consumer tersebut ditandai OPEN sampai `B-01`/`B-15` + P0-D2/P0-D3 divalidasi Owner (`OQ-P1A-01`).
- **Current gap:** predicate tersebar di banyak package, system-caller bypass, subscription-exempt auction bid (`HasSellerAccountAuthorityTx`) dan `WonAuctionSettlement` exception hanya tercatat di komentar source; status "expired seller exclusion" SQL predicate dipakai di read side. Target wajib satu evaluasi + kontrak; exception source tidak boleh dianggap canonical tanpa Owner decision.
- **Failure:** fail-closed; unreadable status/profile/subscription → deny + error terstruktur; jangan fallback ke source role/capability.
- **Acceptance (kontrak):** satu provider contract; tidak ada consumer yang query tabel seller authority langsung; semua keputusan authority dapat ditelusuri ke input/aturan; source duplicate predicate dijadwalkan removal setelah consumer pindah.

### 7.2 DC-25 — Seller Facts/Public Projection

**Provider/owner:** Commerce/Seller.

**Kontrak:**

- **Data minimum:** seller/user ID, store name, store image reference aman, tier (badge bila disepakati), seller lifecycle/availability projection yang aman untuk publik/admin, status subscription yang relevan untuk publik sesuai visibilitas, seller public origin line (“City, Province”) dari address contract (bukan alamat lengkap), opt-in map location bila diizinkan; **bukan** NIK/KYC detail/legal name/address lengkap/bank.
- **Arah:** query sinkron untuk detail publik/seller card dan admin read; event/projection update untuk feed/search/social/profile.
- **Aturan:** KYC badge berasal dari `DC-21`/`user_verifications.status`; seller tier/status tidak boleh mengubah KYC status; seller profile data adalah Commerce-owned; Identity public profile tidak boleh join `seller_profiles` langsung (source `identity/user_profile_service` saat ini membaca seller profile/subscription—boundary violation).
- **Failure:** missing seller profile/expired subscription → hide/deny projection sesuai aturan; jangan fabricate data; error query fail-closed untuk halaman seller/admin, atau degrade aman untuk read non-kritis hanya jika kontrak menyatakan.
- **Open:** field publik final (store name/image/tier/origin/map opt-in) belum diputuskan Owner; `public_profile`/website client contract ditunda ke P3.

### 7.3 DC-26 — Commerce Lifecycle Events

**Provider/owner:** Commerce/Seller (event types per aggregate Commerce).

**Kontrak:**

- **Event envelope:** mengikuti `DC-12` P0-A (event ID, type/version, aggregate type/ID, occurred_at, correlation/causation, payload minimum, idempotency key) tanpa mengubah detail teknis P0-A.
- **Domain events source yang ada (FAKTA; katalog final belum approved):**
  - For Sale: `for_sale.created`, `for_sale.published`, `for_sale.updated` (konstanta ada; pemakaian perlu verifikasi), `for_sale.withdrawn`, `for_sale.sold`.
  - Auction: `auction.created`, `auction.scheduled`, `auction.activated`, `auction.cancelled`, `auction.ended`, `auction.waiting_settlement`, `auction.bid.placed`, `auction.bid.updated`, `auction.extended`, `auction.settlement_failed`, `auction.order.created`.
  - Order/refund/fulfillment: `order.created`, `order.paid`, `order.shipped`, `order.completed`, `order.cancelled`, `order.cancelled_timeout`, `order.expired`, `order.refunded`, `order.partially_refunded`, `order.confirmation_extended`, `order.chat_link_requested`, `money.released`, event resolution (`resolution.*` — lihat `resolution_service.go`).
  - Seller subscription: `seller.subscription.activated`, `seller.subscription.expired`, `seller.subscription.expiring`.
  - Negotiation: `negotiation.started`, `negotiation.message_sent`, `negotiation.accepted`, `negotiation.cancelled`, `negotiation.expired`, `negotiation.for_sale_closed_message`.
- **Aturan event:**
  - Event bisnis ditulis dalam transaksi yang sama dengan state mutation; error outbox wajib menggagalkan command. Source saat ini memenuhi pola ini pada event yang ditelusuri, tetapi **tidak boleh** dianggap jaminan untuk seluruh command; audit/event coverage harus diverifikasi.
  - Event payload minimum/aman: ID/reference, status, uang (bila perlu), alasan aman; **tidak** NIK/evidence/nomor rekening lengkap/secret/PII berlebih (`B-13`/`B-14`/`B-19`).
  - Consumer idempoten; internal worker/retry/reconciliation tidak membuat notifikasi user; notifikasi user/admin dibuat oleh Interaction/Notification berdasarkan event/aturan (`B-19`).
  - `for_sale.sold`/`withdrawn` consumer canonical saat ini `ForSaleLifecycleEventHandler` untuk penutupan negosiasi; `order.chat_link_requested` consumer chat terpisah; event audit-only/no-handler harus tetap terdaftar/terklasifikasi (source `outbox_event_registry.go`).
  - **FAQ sumber:** `for_sale.updated` dan beberapa event diklasifikasikan audit-only/no-handler; status final event/consumer bukan keputusan P1-A. Katalog target final wajib mendapat review lintas consumer (Interaction/Discovery/Promotion/Admin) sebelum implementasi.
- **Audit:** perubahan penting admin/review (moderation cancel, resolution) memakai AuditPort; event Commerce bukan pengganti AuditPort untuk tindakan admin (`B-13`).

### 7.4 DC-07 — Commerce Consumption of Identity Address

**Provider/owner:** Identity & Access (`addresses` lawful owner). **Consumer:** Commerce/Seller (Order, ForSale, Auction, Shipping, PricingToken via Order/Pricing). **Mapping:** P0-B menyebut `DC-09 Address`; inventaris Phase 1 menyebut `DC-07`; rujuk pemetaan P0-B §2.2.

**Kontrak konseptual:**

- **Query/snapshot checkout:** consumer memberikan `user_id` + `address_id` (atau primary sesuai kontrak); Identity memvalidasi ownership/availability dan mengembalikan snapshot fields yang disepakati (province/city/district/village IDs/names, street, postal, recipient contact?—kontak saat ini berada di order/bukan address; source address sudah tidak menyimpan recipient/phone), versi/waktu. Consumer menyimpan snapshot pada order/pricing token yang bersifat immutable untuk transaksi tersebut (`orders.address_snapshot`, `pricing_tokens.address_snapshot`).
- **Public origin query/projection:** Identity menyediakan public origin line (“City, Province”) dan opt-in map location; Commerce detail/listing tidak boleh membaca repository/entity Identity langsung.
- **Address change propagation:** perubahan primary/availability alamat Identity tidak boleh menulis `for_sales`/`auctions` langsung (hapus ketergantungan trigger DB target) dan tidak boleh mengubah `AddressService` menjadi penulis data Commerce. Identity menerbitkan event perubahan alamat (atau Commerce memanggil query/command contract) ke consumer Commerce yang relevan; Commerce menentukan sendiri apakah listing origin perlu diperbarui/deferred berdasarkan kontrak yang disepakati. Efek kebijakan (apakah perubahan alamat memicu deferred/heal/revalidasi) **OPEN QUESTION** (`OQ-P1A-06`; P0-B `OQ-P0B-10`).
- **Authorization/failure:** query address hanya untuk pemilik/actor berwenang; fail-closed untuk checkout/shipping gate (tidak dapat memvalidasi alamat → tolak order/publish sesuai kontrak); read publik origin boleh degrade ke empty string sesuai aturan masking, tetapi tidak boleh fabricate.
- **Data minimum/masking:** public display hanya City+Province (+ opt-in map); full address hanya untuk transaksi/shipping/order snapshot sesuai kebutuhan; jangan pernah di event/audit/log.
- **Boundary cleanup:** hapus import `commerce` dari Identity address service, hapus trigger `addresses_sync_*` setelah pengganti/ migrasi disetujui, hapus query `addressRepo` dari PricingToken/ForSale/Auction dan ganti dengan `DC-07` query contract/read projection; jangan hapus route/field legacy sebelum dependency/migration check (`B-14`/`B-18`).

### 7.5 DC-13 — Platform Configuration & Feature Gates

**Provider/owner:** Platform. **Consumer:** Commerce/Seller (commission, operational config), Pricing/Promotion (promotion CPM, min daily budget, delivery enabled), Withdrawal/Finance (fee/limit config), Admin, clients (feature flag surface).

**Kontrak:**

- **Key registry:** kontrak harus mendaftar key yang valid, tipe (numeric/text), rentang/validator, consumer yang berhak, apakah key financial/config/general, dan apakah public feature flag boleh dibaca client. Key source saat ini: `for_sale_commission_percent`, `auction_commission_percent`, `seller_withdrawal_fee_rupiah`, `promotion_cpm`, `promotion_min_daily_budget`, `promotion_delivery_enabled`; legacy non-editable `min_withdrawal`, `max_withdrawal`, `withdrawal_threshold` tetap ditolak sampai dipromosikan melalui keputusan baru.
- **Query/gate:** typed getter/gate fail-closed untuk gate keselamatan/uang (missing/invalid/out of range → error/deny, bukan default diam-diam); nilai yang dipakai domain wajib di-snapshot pada entity/aggregate saat pembuatan (fee, commission, CPM, funding deadline) agar perubahan config tidak mengubah transaksi historis.
- **Mutation:** hanya admin dengan capability `config.update.general`/`config.update.financial` (`B-17`/`B-20`); validasi tipe/range; audit wajib untuk perubahan config admin (`B-13`); event perubahan config untuk consumer yang memerlukan cache/projection (katalog/versioning OPEN); tidak boleh ada secret di response/event/log.
- **Public feature flag:** hanya key yang terdaftar allowlist yang boleh dibaca via `/config/feature/:key`; nilai boolean tidak boleh membocorkan angka finansial; source saat ini membaca key apa pun dan menganggap numerik `0` enabled — target harus fail-closed/allowlist.
- **Ownership check:** `seller_subscription_configs` tetap milik Commerce/Subscription, bukan Platform Config; Platform config tidak boleh menjadi tempat aturan seller authority.

### 7.6 DC-14 — Geography Reference

**Provider/owner:** Platform (`canonical_geographies`). **Consumer:** Identity Address, Commerce/Seller shipping/origin/listing, Pricing/Promotion targeting/geography, Admin/Mobile pickers.

**Kontrak:**

- **Query read:** level/province/regency/district/village dengan kode canonical BPS (dots removed), nama, parent, postal; lookup by code/parent; versi/status referensi bila ada.
- **Validasi write-side:** consumer memanggil validator dalam transaksi tulisnya untuk memastikan chain Province→Regency→District→Village valid dan mengambil nama/postal canonical; client tidak boleh menentukan nama wilayah. Identity Address memakai `ResolveAddressScope`; shipping memakai `ResolveProvinceCity`; Promotion targeting memakai validasi city/regency terhadap master (source masih SQL langsung).
- **Invariant:** satu master; tidak ada tabel/daftar wilayah kedua di Commerce/Identity/Promotion; `province_id`/`city_id` pada `for_sales`/`auctions` adalah proyeksi/copy yang harus disinkronkan lewat kontrak/event, bukan trigger lintas domain; kota/kabupaten promotion harus ada pada master.
- **Failure:** kode tidak ada/salah level/parent salah → error validasi fail-closed; consumer tidak boleh fallback ke input client. Read publik geography dapat read-only; seed idempoten dan bukan runtime authority.
- **Data:** tidak ada PII; postal code hanya untuk pengiriman/validasi; jangan pernah mengarang data wilayah di luar seed.

### 7.7 DC-15 — Media / Object Storage

**Provider/owner:** Platform untuk infrastruktur object storage/presign/resolve/staging; domain owning untuk metadata dan referensi media.

**Kontrak:**

- **Upload URL (presign PUT):** caller terautentikasi; input content type/size/folder/namespace/kebutuhan staging; server menentukan key/namespace, TTL, header kondisional; key harus user/domain-owned dan tidak dapat menimpa objek attach/create-once (kecuali replacement key yang diizinkan kontrak, mis. store photo).
- **Namespace/kelas bucket:**
  - `kyc/` hanya untuk Verification/KYC melalui endpoint/otorisasi Verification dan bucket privat terpisah; tidak boleh melalui generic media upload; retensi/akses mengikuti `B-03`/`B-14` (bukan domain P1-A untuk mendesain ulang, tetapi kontrak batas wajib).
  - `images/content`, `videos/content` untuk Social/Content; `images/commerce`, `videos/commerce` untuk Product/Commerce/Promotion creative; `images/chat`, `videos/chat` untuk Interaction/Chat; `images/evidence`, `videos/evidence` adalah namespace terpisah yang harus didefinisikan pemiliknya (bukti non-KYC/refund/resolution?) dan tidak boleh ambigu dengan bukti KYC.
  - Namespace publik vs privat, masking, akses URL; KYC evidence tidak boleh bocor ke event/log/response publik.
- **Read resolve:** server-side projection storage key/legacy URL/CDN/presigned GET; canonical order CDN → presigned GET only if CDN unset → external URL; jangan membocorkan credentials; kegagalan resolve pada data sensitif harus fail-closed; untuk data non-sensitif boleh degrade hanya jika ditetapkan. `mediaresolve.ResolveOptional` source fail-open harus ditinjau untuk konteks sensitif.
- **Staging/cleanup:** creation intent live marker (`media_staging`), lock/consume dalam transaksi create, worker orphan cleanup hanya menghapus objek yang tidak direferensikan dan sudah melewati safety TTL; worker tidak boleh menulis tabel domain owning; cleanup harus idempoten dan terobservasi (`B-13`/`B-14`).
- **Metadata ownership:** Commerce owns `products.media_urls`/product media references, `promotion_creative_media_assets`/creative associations; Social owns `post_media`/`comment_media`; Interaction owns chat media; Verification owns KYC document metadata; Platform owns storage/presign/staging infrastructure, not business metadata. Target event/cleanup contract harus menghentikan worker membaca tabel domain lain langsung atau memindahkan ke handler/projection per domain (P1-B coordination; P1-A menetapkan batasnya).
- **Security:** fixed-key validation harus menolak traversal/cross-user/wrong MIME; create-once; TTL; upload validation (content-type/size); no secret; deletion/retention sesuai kebijakan domain/`B-14`; `images/evidence` generic namespace harus ditinjau.

### 7.8 DC-46 — Pricing/Promotion Eligibility, Quote, Token

**Provider/owner:** Pricing/Promotion (Discount + Pricing Token; Pricing/Promotion eligibility/quote).

**Kontrak:**

- **Pricing context/inputs:** source identity (`for_sale`, `auction`, `negotiation`), user/buyer/seller, product/source ID, quantity (server/token authority untuk order), shipping selection/quote, address snapshot via `DC-07`, discount code optional, payment method/fee context sesuai kontrak Payment/Commerce.
- **Eligibility/validation:**
  - discount: canonical code; active+not expired; seller-owned; applies_to surface; min_purchase terhadap final transaction price; usage limit; economic cap source (50%); one discount per order/usage uniqueness. Aturan ini **source-only/OPEN** sampai dikonfirmasi Owner (§13).
  - pricing token generation: server-side quote; commission/ fee dari Platform config snapshot; shipping cost dari shipping contract; discount calculation server-side; no client price authority. Token fields/snapshot immutable for its TTL; token bound to user/product/source/quantity/address/shipping/negotiation/auction context.
- **Consumption/order binding:**
  - token one-use; order bound to token (`pricing_tokens.order_id` unique; `orders.pricing_token_id` unique); replay/recovery idempotent; discount usage recorded once per order/user; pricing snapshot immutable on order.
  - Current source does validation + order creation + auction binding + token finalization + discount usage in one cross-domain transaction (`F-P1A-04`). **Target:** transaction boundary and failure/compensation semantics must be explicitly designed/approved; order must never double-consume token/discount; token consumption and order creation must be idempotent/recoverable; no cross-domain silent writes; if process manager/outbox/saga chosen, define uniqueness/idempotency and cleanup of orphan token/order.
- **Failure/error:** invalid/expired/used/mismatch token → structured client error; no order/ledger mutation; infrastructure failure fail-closed; conflict `already used` returns existing order only via authorized idempotent recovery; no double discount usage.
- **Events/audit:** changes to pricing token/discount/promotion quote should have minimal events where consumers need; audit for admin changes/overrides if any; source currently no outbox events for discount/token (fact).
- **Idempotency:** discount usage unique keys; token consumption idempotency; promotion quote/funding not in this contract? `DC-46` includes promotion eligibility/quote/token; promotion contract funding is Pricing/Promotion contract lifecycle (DC-47? Actually promotion contract lifecycle part of DC-46? Inventory DC-46 is Pricing/Promotion eligibility/quote/token; DC-47 measurement. Contract lifecycle events included DC-46/DC-26? We should include promotion eligibility/quote/token plus promotion contract eligibility/funding? In our DC-46 section mention promotion contract lifecycle is Pricing/Promotion internal, events DC-47? The inventory DC-46 says Pricing/Promotion eligibility, quote, token; DC-47 measurement. Promotion contract lifecycle belongs DC-46 provider/consumer adjacent; include concise facts.)

### 7.9 DC-47 — Promotion Delivery & Measurement Events

**Provider/owner:** Pricing/Promotion (delivery selection/ticket/measurement/qualification); Platform outbox/Audit; Finance/Ledger for money.

**Kontrak:**

- **Eligibility/selection:** contract `active`, within planned window/funding valid, delivery config gate enabled, seller/target operable at current state, positive allocation balance from ledger query (not local counter), geography eligibility (contract geography vs viewer address via `DC-07`/Identity query), viewer relationship eligibility (block/mute via canonical relationship authority), pacing envelope; selection read-only not a billing authority.
- **Delivery ticket:** server-issued authorization bound to contract/target/viewer/surface/placement/TTL; **no money movement**; state `issued→consumed|invalidated`; viewer != seller (`self-delivery` never billable); target must be in allowed billable kind/placement; pause/finalize invalidates issued tickets.
- **Measurement events:** canonical observation types `included` (server inclusion + exposure identity), `impression` (client explicit ack echoing exposure), `click` (client explicit ack echoing exposure); immutable, server DB clock, contract ID attribution, viewer binding, uniqueness per event type/exposure, idempotent repeated ack; no fabricated impressions/clicks; no client-supplied contract/target authority for click.
- **Qualification/QVI:** one QVI per ticket/exposure; validate evidence (visibility fraction/continuous duration/sample count), ticket active/unexpired/viewer, contract active/within window, target operable in-tx, not seller self, relationship eligible, geo eligible; compute canonical charge (`finance.PromotionCharge(N, CPM)`); delegate ledger charge to FinanceService (`RecordQualifiedImpression`); mark ticket consumed; idempotent retry returns existing QVI; no duplicate charge. Current source executes Promotion + Finance in one tx; target transaction boundary/consistency pattern must be explicit (`F-P1A-05`).
- **Events/outbox:** promotion contract lifecycle events (`promotion.campaign.submitted/approved/rejected/activated/auto_paused/funding_expired/admin_stopped/completed`) are outbox events consumed by notification worker; measurement delivery events currently direct DB projection, not outbox. Target DC-47 must define which delivery/measurement changes must be durable outbox events vs read projection; katalog/versioning OPEN. No internal worker/reconciliation notification to user (`B-19`); user notification for important seller-facing promotion campaign state/lifecycle must respect `B-19` only after Owner/Notification contract; do not invent notification rules.
- **Admin/Finance projection:** admin monitoring read-only over contract/QVI/tickets/events/ledger/billing; no direct cross-domain join in target; admin review/stop capability + AuditPort; no self-review assumption (not in OWNER_DECISIONS).
- **Security/privacy:** payload minimum; no viewer PII in public events except safe IDs/reference; no secret/provider payload; evidence/raw viewability data retention not Owner-decided; do not invent numbers.

---

## 8. Lifecycle dan Event Contract

### 8.1 State machine ringkas (target semantic, bukan DDL)

| Aggregate | State/transisi yang terbukti di source | Invariant penting | Status target |
|---|---|---|---|
| Seller profile/subscription | `seller_profiles` existence; `seller_subscriptions.status`: `inactive`, `active`, `expired`; activation via settled subscription payment; expiry worker `active→expired` | Profile tidak memberi seller authority tanpa subscription; subscription window `started_at <= now < expires_at`; expiry tidak otomatis mengubah seller authority? Source read predicate excludes expired from market operations; B-01/B-15 defines authority active when requirements incl subscription met. | Kontrak DC-24; aturan exception auction source OPEN §13. |
| For Sale | `active`, `sold`, `withdrawn`, `deferred`; visibility `private`/`public`; private→public via Publish; deferred→active via healing (source), deferred/active→withdrawn; sold via order; relist rules source | Stock quantity; unique active per product; private recipient; order consume stock; event per terminal transition with lifecycle_seq suffix; origin from address snapshot/trigger source. | Kontrak DC-26/DC-07; healing/deferred policy OPEN. |
| Auction | `scheduled`, `active`, `waiting_settlement`, `ended`, `cancelled`, `lapsed`; bids via `auction_bids`; settlement window source | Active auction bids; settlement/order binding; no duplicate bid by idempotency; KYC gate proposed bid+completed purchases; winner settlement after seller lapse source exception; `lapsed` direct worker write gap. | Kontrak DC-26/DC-24; exception OPEN. |
| Order/escrow/refund | `pending_payment`, `paid`, `shipped`, `completed`, `cancelled`, `cancelled_timeout`, `expired`, `refunded`, `partially_refunded`; resolution cases; escrow/refund in Finance/P0-D | Pricing snapshot immutable; seller store/contact/address snapshots; KYC gate at creation+completion; idempotency key per buyer; order creation/consumption uniqueness; money/ledger authority Finance. | Contract DC-26; detailed payment/refund/escrow P2/P0-D reference, not redesigned. |
| Negotiation/shipping quote | negotiation `active/accepted/cancelled/expired`; shipping quote `ACTIVE/USED/EXPIRED/INVALID`; source lifecycle comments | Session closure on for_sale sold/withdrawn; shipping quote context validation/consumption; no direct cross-domain chat writes from shipping? source imports chat entity/validator; event gaps. | Contract DC-26; boundary cleanup. |
| Discount | active until `valid_until`; active flag; current_usage_count vs limit; immutable fields after usage; code canonical | Seller-owned; applies surface; 50% cap source; once used fields frozen; usage unique per user/order; no outbox source. | Contract DC-46; source-only rules OPEN. |
| Pricing token | issued snapshot (`expires_at`), `is_used`, linked `order_id`; `ValidateForOrderLocked` then `FinalizeOrderConsumption`; unique `orders.pricing_token_id` | Immutable snapshot; one-use/one order; context binding; discount usage once; cross-domain tx boundary gap. | Contract DC-46; transaction pattern OPEN/technical. |
| Promotion contract | `pending_review→prepared|active|rejected`; `prepared→active` when funding settled/credit sufficient; `active↔paused`; `active/paused→finalizing→finalized`; `rejected` terminal; `finalized` terminal; events listed §7.9 | One non-finalized internal/external contract per seller kind; review only on pending; approval only producer funding snapshot; no money on reject; pause invalidates tickets; resume restores finish; finalization releases allocation exactly once; billing/ledger via Finance/Billing authority. | Contract DC-46/DC-47; business policy source OPEN unless Owner confirms. |
| Delivery ticket/QVI | ticket `issued→consumed|invalidated`; measurement events immutable `included`/`impression`/`click`; QVI one per ticket/evidence | no money on issue; no fabricated measurement; self-delivery/blocked/ineligible target never bill; QVI charge exact cumulative CPM; duplicate retry safe; Finance ledger authority. | Contract DC-47; outbox/transaction pattern OPEN. |

### 8.2 Event obligation matrix (source-derived; katalog final belum diputuskan)

| Produsen | Event source yang ada | Consumer source | Target obligation |
|---|---|---|---|
| Commerce/ForSale | `for_sale.created`, `for_sale.published`, `for_sale.withdrawn`, `for_sale.sold` (+ konstanta `for_sale.updated`) | negotiation lifecycle handler (`sold/withdrawn`), notification worker untuk event terdaftar, discovery/search projection/audit | Pertahankan event minimal; katalog/versi final; `for_sale.updated` pemakaian/consumer perlu verifikasi; tidak ada event untuk admin moderation? event moderation channel terpisah. |
| Commerce/Auction | `auction.created`, `auction.scheduled`, `auction.activated`, `auction.cancelled`, `auction.ended`, `auction.waiting_settlement`, `auction.bid.placed`, `auction.bid.updated`, `auction.extended`, `auction.settlement_failed`, `auction.order.created` | notification worker (bid/outbid/ended/settlement failed), realtime per-bid `auction.bid.updated`, projection/audit-only allowlist | Event penting reliable; `auction.cancelled` saat ini audit-only/no notification (source pilihan); notification user untuk outbid/ended sesuai B-19; target katalog/audience OPEN. |
| Commerce/Order | `order.created`, `order.paid`, `order.shipped`, `order.completed`, `order.cancelled`, `order.cancelled_timeout`, `order.expired`, `order.refunded`, `order.partially_refunded`, `order.confirmation_extended`, `order.chat_link_requested`, `money.released` | notification worker (buyer/seller), chat link consumer, projection/search worker, finance reconciliation/audit consumers | Transactional outbox; notifikasi user untuk transaksi penting (`B-19`); event refund/partial harus sinkron dengan Finance; no duplicate notifications on retry. |
| Commerce/Negotiation & Shipping | `negotiation.started`, `negotiation.message_sent`, `negotiation.accepted`, `negotiation.expired`, `negotiation.cancelled`, `negotiation.for_sale_closed_message`; shipping quote source inline invalidations/no outbox | chat/realtime consumers, notification worker, per-sale lifecycle handler; shipping quote internal/sync | Event negosiasi reliable; shipping quote lifecycle event bila diperlukan consumer lintas-domain (OPEN); jangan buat notifikasi untuk internal retry. |
| Commerce/Subscription | `seller.subscription.activated`, `seller.subscription.expired`, `seller.subscription.expiring` | expiry worker emits; `SellerSubscriptionExpiredHandler` cancels/lapses scheduled auction direct SQL; notification worker (expiring/expired) | Event activation/expiry reliable; consumer handler harus memanggil Commerce contract/service, bukan direct table update; notifikasi seller sesuai B-19. |
| Pricing/Promotion | `promotion.campaign.submitted`, `.approved`, `.rejected`, `.activated`, `.auto_paused`, `.funding_expired`, `.admin_stopped`, `.completed`; no outbox for delivery `included`/`impression`/`click`/QVI; no outbox for discount/pricing token changes | notification worker for campaign lifecycle; feed/search/commerce injectors call delivery measurement/qualification directly; monitoring reads direct | Campaign lifecycle events reliable; measurement event katalog/outbox/delivery boundary harus diputuskan; audit admin review/stop via AuditPort; jangan mengarang aturan notifikasi baru di luar B-19. |

**Catatan katalog:** daftar di atas adalah **FAKTA event source/consumer**, bukan katalog final P1-A. Katalog final/versioning harus mengikuti `P0-A` `DC-12` dan review lintas consumer; tidak ada event baru yang ditetapkan di sini.

---

## 9. Cross-Domain Dependency Matrix

| Dari → Ke | Ketergantungan target | Pola | Fakta source saat ini | Gap / batas target |
|---|---|---|---|---|
| Commerce/Seller → Identity & Access | Account status/identity (`DC-01`), role canonical (`DC-05`), address (`DC-07`/P0-B DC-09), terms/acceptance tidak dipakai untuk seller authority | S query untuk account/address; A event perubahan | Direct import/query `users`, `user_profiles`, `addresses` repos/entities di onboarding/order/for_sale/auction/shipping/pricing token; DB trigger addresses→Commerce | Harus melalui contract; hapus cross-write/trigger; KYC status bukan input authority. |
| Commerce/Seller → Verification/KYC | Hanya status KYC authoritative sebagai input gate Buy/Bid (`DC-18`); legal identity untuk bank (`DC-19`) | S query fail-closed; A event KYC (`DC-22`) untuk projection/efek | Order/Auction memakai `BuyerKYCGuard`/`IsUserVerifiedTx` (contract-like); `auction_service` imports verification entity error; `user_profiles.is_verified` legacy | Jangan jadikan Verification pemilik agregasi Buy+Bid (`DC-18` batas); target evaluasi gate Commerce memakai status + data Commerce; `is_verified` bukan authority (`B-14`/`B-18`). |
| Commerce/Seller → Finance/Ledger | Ledger/balance/charge/settlement/refund; Finance owns `financial_accounts`/`ledger_*`/billing/refund financial records; Finance review rekening | S command/query melalui application service Finance (idempotent); A event hasil | Order/refund/escrow/subscription/promotion memakai FinanceService (sebagian); order/subscription/merchant handlers kadang membaca payments/escrows/refunds/ledger langsung; promotion contract/delivery direct ledger repo reads | Single ledger writer (`P0-D1`); jangan gabung tx lintas domain tanpa desain; `system` caller dalam billing approval perlu audit/otorisasi. |
| Commerce/Seller → Pricing/Promotion | Pricing token snapshot, discount eligibility/usage, promotion target operability/measurement | S query/command; A event/projection | Order handler tx lintas domain (Order+Auction+PricingToken+Discount); Order imports pricing token service; product media validation imports pricing? `commerce/promotion` imports pricing promotion app; promotion operability queries Commerce | Pertahankan Commerce sebagai pemilik order/listing; Pricing/Promotion pemilik quote/token/discount/promotion; hapus cross-write tx/direct joins; kontrak idempotensi/process manager OPEN. |
| Pricing/Promotion → Commerce/Seller | Listing/auction/product/order facts untuk operability/target/pricing token/delivery/hydration | S query kontrak / A event perubahan | `pricing/token` imports commerce repos/entities and queries tables; `promotion/application/operability_checker.go` queries `for_sales`/`auctions`/`auction_bids`/`users`/`seller_profiles`/`seller_subscriptions`; `commerce/promotion` join `for_sales`/`products`/`auctions`/`users`/`user_profiles`/`seller_profiles`/promotion tables | Target `Commerce Seller/listing facts query`/operability read contract; pricing/promotion tidak boleh read SQL tabel Commerce langsung; update owner Commerce. |
| Pricing/Promotion → Identity & Access | Seller/product owner/user existing/address for pricing token/viewer geo; seller authority input account status | S query; A event profile/account changes | `promotion/operability_checker` joins `users`/`seller_profiles`/`seller_subscriptions`; `delivery_service` query `addresses` directly for viewer city; pricing token imports address repo | Gunakan `DC-24` seller facts/authority + `DC-07` address/geography query; hapus join langsung; fail-closed. |
| Pricing/Promotion → Platform | Config/feature gates, geography reference, media presign/read/staging, idempotency, outbox/audit infrastructure | S query/command + A events | ConfigService used; promotion contract reads `canonical_geographies` direct SQL; media validator uses platform mediaresolve/mediaupload/s3presign; outboxSetOutbox wired; measurement not outbox; admin review not AuditPort | Semua lewat kontrak `DC-13`/`DC-14`/`DC-15`/`DC-12`/`DC-11`; jangan baca tabel Platform langsung; event/audit decision OPEN. |
| Pricing/Promotion → Finance/Ledger/Billing | Credit allocation, funding, release, QVI charge, billing funding obligation | S command Finance/Billing via application service; A event/reconciliation | Contract approval calls FinanceService + BillingService in contract tx; finalization calls FinanceService release; delivery qualification calls FinanceService charge in delivery tx; direct `ledger` repo read/write helper in contract/delivery | Finance/Ledger single authority; cross-domain tx boundary must be explicit; no direct ledger repo; idempotency/reconciliation invariant P0-D1/P0-D3. |
| Platform → Commerce/Pricing | Shared config/geography/media/outbox/capability events; Platform needs config values? no business authority | S query; A events | Platform config read by domain via service; capability lookup joins commerce tables via `role_querier_adapter`? (`platform/capability/role_querier_adapter.go` reads users/seller_subscriptions/seller_profiles directly) | Platform capability must not query Commerce tables directly; use Commerce/Identity contracts; platform config/geography/media remain technical. |
| Commerce/Pricing → Governance/Interaction/Social/Discovery | Audit/notification/projection consumers; moderation enforcement triggers; search/feed read models | A event outbox; S admin query/BFF | Outbox events consumed by notification worker/projection/realtime; moderation worker triggers Commerce services; discovery/search injectors query commerce read tables/select candidates; monitoring admin joins finance/identity | Consumers tidak boleh menulis domain; admin query via query contract/BFF; event payload aman; `B-13`/`B-19`; no internal retry notifications. |
| Background Processing → all | Worker runtime executes jobs/handlers | A job/event; memanggil application service owning | `SellerSubscriptionExpiredHandler` direct `UPDATE auctions`; media orphan worker direct reads/claims; promotion finalization worker delegates canonical service; order auto-complete/overdue workers via services? (not fully audited) | Worker tidak boleh menulis tabel lintas domain/direct SQL; event/job idempoten, retry/DLQ/liveness; `B-16`/`B-19`; evidence runtime UNVERIFIED. |

---

## 10. Security dan Authorization

**FAKTA + REKOMENDASI batas P1-A:**

| Area | Fakta source | Target requirement / catatan |
|---|---|---|
| Authentication/actor | `/api/v1` memakai auth JWT, UserLookup, `ActorContextInject`; `ActorContextInject` fail-open source dicatat P0-B; `RequireActiveAccount` dipasang selektif pada route mutation (routes_core.go). | Semua endpoint P1-A fail-closed; actor valid wajib untuk endpoint terautentikasi; tidak ada route mutation tanpa active-account/subject gate yang sesuai; ikuti fix `P0-B` `DC-01`/`DC-04`, jangan menambah bypass. |
| Seller route gates | ForSale create/publish memakai `RequireSellerIdentityMiddleware` + service `HasActiveSellerCapabilityTx`; Auction seller memakai `RequireSellerMiddleware`; seller workspace/bank/discount berbeda-beda (`RequireSellerIdentity` vs `RequireSellerMiddleware`); withdrawal hanya active account + service guards. | Kontrak `DC-24` harus menjadi sumber keputusan; route gate tidak boleh menjadi satu-satunya otorisasi; service wajib resource ownership + authority contract; consumer Bank/Withdrawal OPEN §13. |
| System caller | `RoleCheckerDB` mengembalikan true untuk `IsSystemCaller` di seller authority (`role_checker_db.go:57-59,170-172`); `SystemCallerID` juga dipakai billing funding approval (`auth.SystemCallerID`). | `B-20`: hanya internal sah, terbatas, teraudit, tidak bypass security checks; adopsi `DC-04` P0-B; jangan perluas bypass; audit aktor sistem. |
| Resource ownership | ForSale/Auction update/publish/cancel/relabel memeriksa `OwnershipValidator`/seller ID; Discount update checks seller owner on locked row; PricingToken validates user/source/product ownership; Promotion contract checks seller ownership; DeliveryTicket checks viewer; QVI checks ticket viewer/seller self. | Pertahankan resource-level authorization di owning domain; jangan andalkan ID client; admin query/BFF tidak boleh melewati domain ownership; support/ticket akses mengikuti P1-B. |
| Admin capability | Admin routes memakai `RequireAdminMiddleware` + `RequireCapability`; promotion monitoring/review/stop capabilities distinct (`finance.withdraw.read`, `promotion.contract.review`, `promotion.contract.stop`); config split general/financial; subscription recovery capability. | `B-07`/`B-13`/`B-17`/`B-20`: jangan campur capability review KYC/rekening; admin role tidak otomatis capability; audit admin action; self-review policy belum tercatat (jangan klaim). |
| Sensitive data | Pricing token/address snapshot/order snapshots hold address/contact; media generic endpoint has `evidence` folder names; KYC `kyc/` separate private bucket; audit LogSafe used for config/subscription; `B-03`/`B-14` limits. | Data minimum di DTO/event/log; masking; KYC evidence hanya Verification; jangan mengirim full address/NIK/bank; raw external provider payload/evidence retention OPEN; `mediaresolve` fail-open reviewed for sensitive contexts. |
| Input validation | Discount code canonical; media fixed key validation; promotion geography/target/creative validation; pricing token context validation; UUID field validation; route bindings. | Fail-closed validation; reject unsupported values; no client-supplied price/authority; idempotency key required for promotion submit; stable error codes without PII; no trust client URLs/metadata. |
| Webhook/provider | Promotion delivery/qualification no external provider callback in this scope; Finance/Payment integration webhook covered P0-D; promotion contract funding billing uses BillingService/integration payment. | Provider types/errors not leak; webhook canonical command & signature/dedup remain P0-D/P2; promotion/Commerce must not bypass `B-05`/`B-12` production gates. |
| Feature flag | `/config/feature/:key` any authenticated user can probe any config key; numeric 0 true. | Allowlist public flags only; no leakage of financial config values; explicit false/fail-closed for unknown/disabled; audit/config mutation protected. |
| Evidence privacy | `images/evidence` generic upload folder; KYC docs `kyc/{userID}/{docType}/...` private bucket endpoint; orphan worker scans content/commerce prefixes only. | Definisikan ownership/namespace `evidence` generic vs KYC; ensure no KYC object accessible via generic upload/read; retention/access audit per `B-03`/`B-14`; no cleanup of referenced domain media. |

---

## 11. Transaction, Consistency, dan Idempotency

### 11.1 Fakta transaksi dan invariant source

**FAKTA:**

- `OrderHandler.CreateOrder` (`order_handler.go:1045-1450`) melakukan validasi/consumption pricing token dan `FinalizeOrderConsumption` (Discount usage) dalam satu `h.db.WithTx`; pembuatan Order dan provenance/binding Auction terjadi lewat `OrderCreationService.CreateFromAuction` (`order_creation_service.go:1094-1525`) yang mengunci Auction dan memverifikasi obligation proof di transaksi yang sama. Ini menjamin uniqueness source saat ini tetapi melintasi domain Commerce/Order, Commerce/Auction, Pricing/Promotion.
- `PromotionContractService`:
  - Submit/Approve/Reject/Pause/Resume/Finalize memakai satu `db.WithTx` per command; `Approve` memanggil `FinanceService.ApplyPromotionCreditToBudget` dan `BillingService.CreateBillingTransaction` dalam tx yang sama; finalization memanggil `FinanceService.RecordPromotionContractFunding`/`RecordPromotionAllocationReleaseSplit` dalam tx yang sama; lock order promotion didokumentasikan `contract → ticket → allocation → credit` (`delivery_service.go:29-54`).
  - `DeliveryService.RecordQualifiedView` (`qualification_service.go:96-295`) memanggil `FinanceService.RecordQualifiedImpression` dalam tx yang sama dengan insert QVI + ticket consumed.
  - Delivery `IssueTicket` membaca balance `financial_accounts` langsung lewat `ledger.GetAccountBalanceForUpdate`; contract submit `GetOrCreateHolderAccount`; finalization/pause direct ledger repo `GetAccountBalanceForUpdate`.
- Constraint/idempotency source yang terverifikasi (`000001` + repository):
  - `orders`: unique `(buyer_id,idempotency_key)`, unique `pricing_token_id`; `pricing_tokens.order_id` unique; `discount_usages` unique `(user_id,order_id)`/`(discount_id,user_id,order_id)`.
  - Promotion: unique seller slot per kind, unique review submit/decision per contract, unique external creative target per contract, unique evidence/ticket QVI, unique delivery event exposure per type.
  - `promotion.submit:<seller>:<rawkey>` idempotency claim with fingerprint (`contract_service.go:607-631,724-726`); `for_sale.create` idempotency via `idempotency_records` (`create_for_sale_usecase.go:37-65`); auction bid idempotency per auction+bidder (`auction_service.go:1245-1254`; `auction_bids` unique index likely `(auction_id,bidder_id,idempotency_key)`—check migration if needed); subscription activation idempotency by payment_id service checks (`subscription_payment_service.go:130-180`).
  - Outbox `InsertEvent` errors returned in commerce/pricing paths audited; some worker/handler `emitCampaignEvent` no-op when outbox nil (production wired in serverboot `SetOutbox`), which is safe only if wiring validated; no `_ = InsertEvent` found in non-test P1-A packages, but audit/other domains not covered here.
- **Invarian yang wajib dipertahankan (turunan KEPUTUSAN OWNER + target):**
  - `B-01`/`B-04`: KYC threshold buy+bid Rp1.000.000, Bid dihitung meski kalah; source belum memenuhi Bid kalah (F-P1A-02).
  - `B-09`/`B-10`: withdrawal/ledger invariant (covered P0-D); P1-A tidak boleh merusak lewat promotion/Commerce finance calls; fee/commission snapshot tidak boleh berubah retroaktif.
  - `B-14`: data sensitif tidak keluar domain; encryption/masking/retention; address snapshots/order contact tidak boleh bocor ke event/audit.
  - `B-19`: transaksi penting reliable event; payload minimum; internal retry no user notification; audit/reason rules.
  - `B-20`: system caller/authorization fail-closed.
- **Kelemahan konsistensi yang belum terbukti runtime (UNVERIFIED):** lock order/advisory locks; concurrent token consumption; concurrent discount last usage; concurrent bid/auction settlement/order binding; promotion select vs pause/finalize race; QVI charge vs finalize; worker retries/DLQ; DB live constraints/seeds. Tidak ada runtime proof dijalankan.

### 11.2 Target consistency requirements

**REKOMENDASI:**

1. **Satu command owning domain = satu transaksi lokal** untuk state domain + outbox; jangan menulis tabel dua domain dalam satu transaksi DB (`AP-04`). Untuk alur yang saat ini lintas domain dalam satu tx (Order+PricingToken+Discount/Auction; Promotion+Finance/Billing; QVI+Finance), pilih dan setujui pola target eksplisit:
   - synchronous idempotent command/port dengan penyimpanan intent/state owned domain dan kompensasi/retry terkontrol; atau
   - process manager/saga dengan langkah idempoten dan reconciliation read-only + repair command; atau
   - bila ada pengecualian atomicity bisnis yang tak dapat dihindari, dokumentasikan sebagai keputusan arsitektur/ADR dengan invariant dan alasan; jangan diam-diam mempertahankan cross-domain tx.
2. **Idempotency teknis** harus didefinisikan per command lintas batas (token consumption, order creation, discount usage, promotion submit/approve/finalize/pause/resume, QVI qualification, delivery ticket issuance, subscription activation, bid placement); key/scope/dedup/TTL adalah desain teknis (bukan aturan bisnis Owner); tidak boleh mengubah invariant Owner `B-09`/`B-10`.
3. **Failure/retry/recovery:** setiap command/konsumsi harus idempoten; duplicate/retry tidak boleh membuat double order/token/discount usage/QVI/ledger charge; gunakan constraint unik + idempotency record/outbox; kegagalan infrastruktur fail-closed atau retry-safe sesuai jenis operasi; jangan membuat notifikasi user untuk internal retry/worker/reconciliation (`B-19`).
4. **Event/outbox:** event domain wajib ditulis dalam tx state owning domain; error outbox menggagalkan command; consumer idempoten; event measurement/audit yang belum outbox harus masuk desain `DC-47`/`DC-11`/`DC-12`.
5. **Reconciliation/observability:** reconciliation Finance/Ledger/Promotion/Order read-only; repair sebagai command terotorisasi + audit; metrik stuck/DLQ/liveness worker; evidence runtime diperlukan sebelum implementasi/rollout.

---

## 12. Risiko dan Implementation Constraints

### 12.1 Risiko

| ID | Risiko | Evidence | Dampak | Kontrol target |
|---|---|---|---|---|
| R-P1A-01 | Seller authority drift/dual rule | predicate tersebar di Identity/Platform/Commerce/middleware; exception source-only | Seller salah allow/deny; route & service berbeda; KYC/seller authority tercampur | Satu `DC-24` contract/provider; hapus duplicate predicate; Owner confirm exception; test matrix account/profile/subscription/KYC/role. |
| R-P1A-02 | KYC threshold tidak menghitung Bid kalah | `SumCompletedBuyerFundedBaseTx` hanya completed orders + refund gateway sukses; `PlaceBid` hanya menambah proposed bid | Pelanggaran `B-01`/`B-04`; user dapat melewati threshold | Kontrak agregasi Buy+Bid Commerce termasuk losing bids; uji boundary; jangan mengarang detail tambahan sebelum Owner jawab OQ-P1A-04. |
| R-P1A-03 | Address cycle/cross-domain write | DB trigger addresses→Commerce; `AddressService`→`HealDeferredListings`; Commerce direct address repo; pricing token address repo | Boundary rusak; perubahan alamat memicu efek tak terkontrol; lock/race | `DC-07` explicit contract/event; hapus trigger/import; snapshot immutable; test concurrency; OPEN policy effects. |
| R-P1A-04 | Cross-domain DB transactions | OrderHandler tx writes Order/Auction/PricingToken/Discount; approval/finalize/QVI writes Promotion/Finance/Billing | Partial failure/retry inconsistency; violation AP-04; lock contention | Explicit transaction/process manager design; idempotency/compensation; ledger single authority; runtime evidence. |
| R-P1A-05 | Direct ledger repo access/double write path | promotion contract/delivery direct `LedgerRepository` calls/reads + FinanceService calls | Bypass single writer; divergence/reconciliation | Finance/Ledger port only; remove direct repo from promotion/Commerce; reconcile; test invariants. |
| R-P1A-06 | Promotion measurement/audit gaps | measurement events direct table no outbox; promotion admin review/stop no AuditPort; order audit best-effort | Missing durable delivery/audit evidence; `B-13`/`B-19` compliance risk | Define outbox/event catalog; AuditPort for admin review/stop & sensitive access; fail-closed audit where mandatory. |
| R-P1A-07 | Source-only business rules not canonical | discount/promotion/auction comments "Owner decision" not in `OWNER_DECISIONS.md` | Implementation may treat arbitrary source as business truth; conflict with Owner | List OQ; ask Owner; do not implement new/retain old as canonical without approval. |
| R-P1A-08 | Media namespace/evidence exposure | generic upload allows `images/evidence`/`videos/evidence`; KYC `kyc/` separate; fail-open mediaresolve optional | KYC evidence leakage/misuse or cleanup errors | Explicit namespace/bucket/access contract `DC-15`; restrict generic evidence; non-KYC evidence ownership; audit; test negative contract. |
| R-P1A-09 | Promotion product policy/legacy cutover residue | legacy `external_products` tables, `promotion_cutover_freeze`, comments on purged packages, admin joins | Confusion/resurrection; old design leaks into new | Explicit forbidden legacy list; no new reads/writes; remove after dependency checks/migration approved; preserve Owner decision not resurrect. |
| R-P1A-10 | Runtime/provider/test unverified | static audit only; no build/test/DB/worker/provider | Migration/rollout failures unknown | Approve evidence plan; run contract/integration/runtime proof per acceptance; production gates remain. |

### 12.2 Implementation constraints

- **Zero-to-one doctrine / no resurrection:** source yang terbukti obsolete harus dihapus setelah replacement/approval, bukan dipertahankan sebagai compatibility; jangan menghidupkan desain lama hanya karena test/fixture/komentar.
- **Preserve Owner decisions:** `B-01`–`B-20` mengikat; jangan mengubah makna KYC/seller authority/fee/KYC/audit/data/status rules; jangan mengklaim `source comment` sebagai Owner decision.
- **Compatibility & migration:** pertahankan `/api/v1` dan client aktif sampai pengganti disetujui; kontrak API/status/DTO yang memengaruhi mobile/admin/work inbox perlu contract test; penghapusan field/alias/route legacy hanya setelah dependency/data/migration check (`B-14`/`B-17`/`B-18`/`B-20`).
- **Security/data:** fail-closed authorization; no direct cross-domain table access; event/log/audit minimal and masked; no secret/PII; use `AuditPort`/outbox contracts; Jangan membuat aturan retensi baru.
- **Scope:** implementasi dilakukan per task terpisah setelah P1-A approved; jangan menggabungkan P1-B/P2/P3; jangan mengubah P0 contracts.
- **Evidence:** runtime/live/provider mesti diberi label **UNVERIFIED** sampai evidence plan disetujui dan dijalankan; production withdrawal/provider gate tetap terkunci sesuai `B-05`/`B-12`.

---

## 13. Owner Decisions Required

> Bagian ini hanya memuat hal yang **tidak dapat dijawab dari dokumen/repository** dan membutuhkan keputusan/klarifikasi Owner. Tidak ada keputusan `B-01`–`B-20` yang dibuka ulang. Semua butir di bawah ditandai **OPEN QUESTION OWNER**; bukan blocker untuk review dokumen P1-A, tetapi dapat menjadi blocker implementasi kontrak terkait.

| ID | Pertanyaan yang membutuhkan Owner | Bukti/konteks | Dampak bila belum diputuskan |
|---|---|---|---|
| **OQ-P1A-01** | Apakah operasi **Bank Account dan Withdrawal** mensyaratkan seller authority aktif (subscription in-window) atau cukup seller identity/account status? Source route memakai `RequireSellerIdentityMiddleware` untuk bank account, `RequireActiveAccount` untuk withdrawal, dan service withdrawal memiliki guard sendiri; `B-01`/`B-15` menetapkan seller authority = account status + seller profile + subscription, tetapi tidak menyatakan consumer Bank/Withdrawal. | `routes_core.go:688-700,733-743`; `role_checker_db.go:247-268`; `P0-D2`/`P0-D3` open `OQ-10`/`OQ-P0D2-14`/`OQ-P0D3-14` | Finalisasi consumer matrix `DC-24` dan kontrak Bank/Withdrawal; jangan mengasumsikan source `IsSeller` sebagai final. |
| **OQ-P1A-02** | Apakah aturan perilaku source untuk **Promotion** merupakan business truth Owner yang harus dipertahankan: lifecycle review-before-funding, satu contract non-finalized per seller per kind, budget/CPM/min daily budget, funding window 24 jam, pacing envelope 1.33x, pause/resume termasuk restore duration, internal/external kind, external creative/media, target queue max/rolling queue, delivery placement dan QVI billing? Komentar source menyebut Owner decision tetapi tidak tercatat di `OWNER_DECISIONS.md`. | `contract_service.go`, `pause_service.go`, `pacing.go`, `delivery_service.go`, `qualification_service.go`, `contract/entity/contract.go`; `OWNER_DECISIONS.md` tidak memuat rincian tersebut | Menentukan apakah kontrak `DC-46`/`DC-47` mengunci perilaku source atau harus didesain ulang; tanpa keputusan, implementasi tidak boleh mengklaim aturan baru. |
| **OQ-P1A-03** | Apakah aturan **Discount** source (`DISCOUNT-003`/`DISCOUNT-007`: seller-funded/created, applies_to selling surface, expiry-only, min purchase, 50% cap, usage limit, immutable after usage, one discount per order) merupakan business truth yang disetujui Owner? | `discount/entity/discount.go:1-240`; `discount_service.go:5-26,128-223`; tidak ada `DISCOUNT-*` di `OWNER_DECISIONS.md` | Menentukan apakah aturan discount dipertahankan sebagai kontrak target atau perlu keputusan produk baru. |
| **OQ-P1A-04** | Bagaimana **akumulasi Buy+Bid** harus menghitung Bid yang kalah, order yang dibatalkan/di-expire/di-refund, dan apakah refund gateway-sukses mengurangi akumulasi? `B-01`/`B-04` jelas bahwa Bid kalah dihitung dan threshold Rp1.000.000; source saat ini hanya menjumlahkan order `completed_at IS NOT NULL` dikurangi refund gateway-sukses dan hanya menambahkan bid yang sedang dipropose (`PlaceBid`). | `order_kyc_gate.go:14-131`; `order_repository_extensions.go:305-350`; `auction_service.go:187-249` | Kontrak `DC-24`/gate Buy/Bid tidak dapat final tanpa definisi sumber/agregasi; source berpotensi melanggar `B-01`/`B-04`. |
| **OQ-P1A-05** | Apakah pengecualian source untuk **seller subscription** pada auction adalah business truth Owner: auction aktif tetap menerima bid setelah subscription seller expired; auction running/ended tetap selesai dan settlement menang tetap bisa jalan; For Sale aktif tidak diturunkan saat subscription expired (hanya disembunyikan/di-block pada read/checkout)? Komentar source menyebut "Owner final decisions 1-3/Option A" dan "owner decision Oct 2026", tetapi tidak tercatat di `OWNER_DECISIONS.md`. | `role_checker_db.go:108-156`; `auction_service.go:55-90`; `order_creation_service.go:580-600`; `seller_subscription_expired_handler.go:1-20,60-90`; `seller_market_authority_sql.go:5-28` | Menentukan apa yang dipertahankan di `DC-24`/`DC-26`; aturan ini memengaruhi seller authority temporality, auction fairness, dan order settlement. |
| **OQ-P1A-06** | Bagaimana **dampak perubahan alamat** (primary/delete/update) terhadap listing dan order: apakah listing origin harus otomatis mengikuti alamat primary (source trigger), apakah listing deferred di-heal otomatis (source `HealDeferredListings`), apakah order/listing yang sedang berjalan boleh terdampak, dan bagaimana jika alamat dihapus/dinonaktifkan? | `migration 529-597,3067-3068`; `address_service.go:486-489`; `for_sale_service.go:895-917`; P0-B `OQ-P0B-10` | Kontrak `DC-07` event/command dan lifecycle listing; tanpa keputusan, pilihan desain akan mengarang aturan produk. |
| **OQ-P1A-07** | Apakah laporan/analitik/measurement promotion (included/impression/click/QVI, unique visitor, CPM charge, delivery pacing) dan status kampanye Public/Admin memiliki aturan visibilitas/audience atau definisi metrik yang perlu ditetapkan Owner? | `delivery_service.go:61-110`; `measurement.go:41-77`; `qualification_service.go`; `monitoring`; `B-19` | Menentukan kontrak `DC-47`/client projection; jangan mengarang definisi metric/SLA. |

**Catatan Owner decision vs technical:** Pertanyaan di atas tidak mengubah `B-01`–`B-20`; bila Owner sudah pernah memutuskan aturan source-only di luar `OWNER_DECISIONS.md`, mohon dicatat ID/substansinya agar dokumen arsitektur dapat merujuk secara kanonik.

---

## 14. Open Questions dan UNVERIFIED Evidence

### 14.1 Open questions teknis/arsitektur (bukan pertanyaan bisnis Owner)

| ID | Open question | Dampak | Status |
|---|---|---|---|
| **OQ-P1A-08** | Bagaimana pola transaksi lintas domain target untuk Order↔PricingToken↔Discount/Auction dan Promotion↔Finance/Billing/QVI: process manager/saga, idempotent command, atau pengecualian atomicity? | Menentukan kontrak application/port, outbox, recovery, test; saat ini source memakai satu DB tx lintas domain (`F-P1A-04`/`F-P1A-05`). | **OPEN/TEKNIS** |
| **OQ-P1A-09** | Apakah delivery measurement (`included`/`impression`/`click`) dan QVI harus menjadi outbox events atau cukup projection/internal measurement dengan kontrak read? Bagaimana katalog/versioning event `promotion.campaign.*` dan event Commerce? | Menentukan `DC-47` dan integrasi `P0-A` `DC-12`/`DC-11`; source measurement tidak outbox dan admin review tidak AuditPort. | **OPEN/TEKNIS** |
| **OQ-P1A-10** | Bagaimana pemisahan exact antara `DC-24` seller authority dan Commerce restriction (`commerce_gov`/`commerce_violations`) pada verdict, serta bagaimana consumer route/service promotion/order mengonsumsi keduanya tanpa duplikasi? | Menentukan input/verdict `DC-24`; source restriction dicek terpisah di create/publish/auction/bid. | **OPEN/TEKNIS** |
| **OQ-P1A-11** | Bagaimana kontrak `DC-07` untuk address change propagation: sinkron query saat checkout vs event/projection; bagaimana menangani race address update vs listing/order tx tanpa trigger DB? | Menentukan desain `DC-07`/lifecycle listing; source trigger/HealDeferredListings adalah coupling yang harus dihapus bertahap. | **OPEN/TEKNIS** |
| **OQ-P1A-12** | Bagaimana ownership metadata media lintas domain dan cleanup worker (Product/Promotion/Social/Interaction/Verification/Platform), serta apakah generic `images/evidence` folder boleh tetap ada? | Menentukan `DC-15`/Background worker boundary; source orphan worker membaca tabel lintas domain dan generic endpoint punya folder evidence. | **OPEN/TEKNIS/KEAMANAN** |
| **OQ-P1A-13** | Bagaimana registry/allowlist public feature flags (`DC-13`), apakah config mutation perlu outbox event dan konsumen mana yang menyimpan snapshot/cache? | Menentukan kontrak `DC-13`; source public flag endpoint membaca key apa pun dan config mutation tidak emit event. | **OPEN/TEKNIS** |
| **OQ-P1A-14** | Bagaimana konsolidasi query promotion monitoring/admin ke read model/BFF yang memakai query contract Identity/Finance/Commerce, bukan join SQL langsung? | Menentukan boundary admin/BFF dan query contract P1-A/P1-B; source monitoring join lintas domain langsung. | **OPEN/TEKNIS** |
| **OQ-P1A-15** | Bagaimana perlakuan legacy `external_products`/`external_product_media`/`promotion_cutover_freeze` setelah cutover: dipertahankan sebagai archive read-only, dihapus, atau dimigrasikan? Bagaimana `promotion_contract_creatives`/assets menggantikan legacy? | Menentukan removal manifest/negative contract; source masih ada archive/table/cutover freeze dan beberapa worker masih membaca `external_product_media`. | **OPEN/TEKNIS** |
| **OQ-P1A-16** | Apakah `for_sale.updated` benar-benar dipancarkan/dikonsumsi; apakah event shipping quote/subscription expiry consumer harus memanggil service (bukan SQL langsung); bagaimana event catalog/consumer allowlist final? | Menentukan `DC-26` event coverage/cleanup; source `for_sale.updated` konstanta ada tetapi pemancaran perlu verifikasi, subscription expired handler direct SQL. | **OPEN/TEKNIS** |
| **OQ-P1A-17** | Bagaimana kontrak error/retry/timeout untuk query sinkron Commerce/Pricing dan public projection pada saat dependency unavailable (fail-closed vs degrade aman) per endpoint? | Menentukan `DC-24`/`DC-25`/`DC-46`/`DC-47` error semantics; source beberapa read fail-open (`mediaresolve`, some projection) dan beberapa panic config getter. | **OPEN/TEKNIS** |

### 14.2 Evidence gaps / UNVERIFIED

| ID | Evidence yang belum tersedia | Status |
|---|---|---|
| **E-P1A-01** | Live schema/constraint/index/seed `platform_configs`, `canonical_geographies`, table data, triggers di database live. | **UNVERIFIED** (audit statis migration source; live DB tidak diperiksa) |
| **E-P1A-02** | Runtime behavior auth/actor/lock protection, system caller call sites, seller authority route/service, token/discount concurrency, bid/auction settlement, promotion selection/pause/finalize race, QVI charge/finalize, worker retries/DLQ/liveness. | **UNVERIFIED** |
| **E-P1A-03** | Provider integration/billing/promotion funding callback/refund/escrow/payment behavior; production readiness/gate. | **UNVERIFIED** (provider tidak diakses; production lock tetap) |
| **E-P1A-04** | Client runtime contract Mobile/Admin/Website (actual DTO/field/status, rendering, admin auth session, feature flags) terhadap backend source; hanya file/test statis yang diperiksa. | **UNVERIFIED** |
| **E-P1A-05** | Test/build/CI execution & coverage untuk Commerce/Seller/Pricing/Promotion (banyak file test ada, tidak dijalankan). | **UNVERIFIED** |
| **E-P1A-06** | Keseluruhan event producer/consumer runtime/DLQ/registry, event payload aktual live, notifikasi yang terkirim/terduplikasi, audit trail live. | **UNVERIFIED** |
| **E-P1A-07** | Data usage/consumer field legacy (`user_profiles.is_verified`, `resource_id`/`expires_at`, role alias, external product archive) dan migration readiness. | **UNVERIFIED/OPEN** (rujuk P0-B/P0-C/P0-D evidence gaps `Q-xx`/`U-xx`) |
| **E-P1A-08** | Kesediaan `SystemCallerID`/identitas layanan internal konsisten dengan `DC-04` P0-B dan apakah ada bypass lain di luar package yang diaudit. | **UNVERIFIED** (rujuk P0-B call-site inventory; P1-A hanya menemukan penggunaan di role checker & billing) |
| **E-P1A-09** | Ketentuan teknis key rotation/media retention/kebijakan retensi numerik bank/snapshot; tetap mengikuti P0-C/P0-D open questions, bukan ditetapkan di sini. | **UNVERIFIED/OPEN** |

---

## 15. Acceptance Criteria

### 15.1 Kriteria kelengkapan dokumen/review P1-A

- [ ] Tujuan, ruang lingkup, batas bukti, dan klasifikasi **FAKTA/KEPUTUSAN OWNER/REKOMENDASI/OPEN QUESTION/UNVERIFIED** tersedia dan konsisten.
- [ ] Seluruh sembilan kontrak P1-A (`DC-24`, `DC-25`, `DC-26`, `DC-07`, `DC-13`, `DC-14`, `DC-15`, `DC-46`, `DC-47`) memiliki provider/consumer, tanggung jawab, data/informasi, interaksi, dependency, aturan Owner yang dirujuk, serta open question/evidence.
- [ ] Baseline faktual setiap klaim utama memiliki path/simbol/baris source atau migration yang dapat diverifikasi; tidak ada klaim runtime/live/provider/test yang tidak dijalankan.
- [ ] Keputusan Owner `B-01`–`B-20` tidak diubah/dibuka ulang; aturan source-only tidak diklaim sebagai keputusan Owner dan tercatat sebagai Owner decision required/OPEN.
- [ ] Ownership target dan single-writer authority mencakup seluruh data/agregat P1-A dan mengidentifikasi seluruh direct cross-domain write/read/trigger/worker coupling yang ditemukan.
- [ ] Matriks producer-consumer, lifecycle/event, dependency, security, transaction/idempotency, risiko, dan implementasi constraint saling konsisten.
- [ ] Open questions dibedakan menjadi Owner decision, technical open question, dan evidence gap; tidak semuanya dijadikan blocker review P1-A.
- [ ] Tidak ada perubahan source code, database, schema, migration, config, deployment, atau runtime sebagai bagian task dokumentasi.
- [ ] Dokumen belum ditandai **OWNER-APPROVED** sampai review/persetujuan eksplisit Owner.

### 15.2 Kriteria kesiapan implementasi berikutnya (gate terpisah setelah approval)

- [ ] Owner menyetujui atau mengklarifikasi `OQ-P1A-01`–`OQ-P1A-07` yang memengaruhi aturan bisnis/kontrak final; tidak ada aturan bisnis baru dikarang.
- [ ] `DC-24` memiliki satu kontrak seller authority; semua consumer (route/middleware/order/auction/for-sale/withdrawal/bank/promotion) memakai kontrak yang sama; tidak ada predicate duplikat/direct SQL/trigger.
- [ ] `DC-07`/`DC-13`/`DC-14`/`DC-15` menggantikan direct repo/SQL/trigger lintas domain dengan query/command/event/projection yang disetujui; boundary media/KYC evidence terverifikasi; worker tidak direct-write domain table.
- [ ] `DC-26`/`DC-46`/`DC-47` memiliki katalog event/versioning dan transaction/idempotency pattern yang disetujui; event outbox atomik; AuditPort untuk aksi admin penting; tidak ada direct ledger repo; semua invariant `B-09`/`B-10`/`B-13`/`B-19`/`B-20` terjaga.
- [ ] Test matrix/contract test lintas client/domain, concurrency proof, negative proof/residue search untuk desain yang dihapus, dan runtime evidence sesuai evidence plan yang disetujui.
- [ ] Tidak ada implementasi sebelum roadmap/scope task/acceptance criteria dan instruksi Owner terpisah disetujui; production withdrawal/provider gate tetap terkunci sampai verifikasi dan persetujuan Owner.

---

## 16. Penutup

**STOP.** Dokumen P1-A selesai disusun sebagai **DRAFT FOR OWNER REVIEW**. Tidak ada source code, database, migration, konfigurasi, deployment, atau runtime yang diubah. Dokumen ini tidak menyatakan P1-A **OWNER-APPROVED**; review dan keputusan Owner diperlukan sebelum pekerjaan tahap berikutnya.

// SCOPE 4 CATALOG BATCH 1 (CREATE FOR SALE / CREATE AUCTION / SHARED KOI
// PRODUCT FORM) — NEGATIVE CONTRACT.
//
// These create surfaces own UI copy through the localization catalog only.
// This gate fails if a migrated literal returns, if the static certificate
// labels come back as a second authority, or if a catalog key disappears from
// either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart',
  'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
  'lib/domains/commerce/catalog/shared/presentation/widgets/commerce_koi_product_form.dart',
  'lib/domains/commerce/catalog/shared/presentation/widgets/commerce_certificate_selector.dart',
  'lib/domains/commerce/catalog/shared/presentation/widgets/commerce_preparation_time_selector.dart',
];

const _forbiddenLiterals = <String>[
  // Shared section copy
  "'Media Produk'",
  "'Informasi Produk'",
  "'Harga'",
  "'Pengiriman'",
  "'Gagal memuat daftar varietas. Periksa koneksi lalu coba lagi.'",
  "'Minimal 1 media wajib diupload'",
  // Shared gate copy
  "'Login Diperlukan'",
  "'Silakan login untuk melanjutkan.'",
  "'Masuk'",
  "'Jadi Seller Dulu'",
  "'Mulai Jualan'",
  "'Langganan Seller Habis'",
  "'Langganan Belum Aktif'",
  "'Perpanjang Langganan'",
  "'Aktifkan Langganan'",
  "'Kembali'",
  // Shared product fields
  "'Judul'",
  "'Contoh: Kohaku 50cm Grade A'",
  "'Judul wajib diisi'",
  "'Judul maksimal 200 karakter'",
  "'Deskripsi'",
  "'Ceritakan tentang koi Anda...'",
  "'Deskripsi maksimal 5000 karakter'",
  // For Sale mechanism
  "'Bisa Nego'",
  "'Pembeli dapat melakukan negosiasi harga'",
  "'Produk punya stock'",
  "'Stok'",
  "'Jumlah tersedia'",
  "'Untuk koi unik, biarkan 1. Untuk produk stok, sesuaikan jumlahnya.'",
  "'Stok wajib diisi'",
  "'Stok minimal 1'",
  "'Harga (Rp)'",
  "'Contoh: 500000'",
  "'Harga wajib diisi'",
  "'Minimal harga Rp 10.000'",
  "'Informasikan kepada pembeli berapa lama waktu yang Anda butuhkan untuk menyiapkan ikan sebelum dikirim.'",
  "'Opsi Pengiriman untuk For Sale Ini (Opsional)'",
  "'Publikasikan For Sale'",
  "'Buat For Sale Baru'",
  "'Gagal membuat For Sale'",
  "'For Sale sedang dibuat. Lihat progres di marketplace.'",
  "'Harga wajib diisi untuk For Sale'",
  "'Detail koi wajib diisi untuk For Sale'",
  // Auction mechanism
  "'Buat Lelang'",
  "'Lelang sedang dibuat. Lihat progres di marketplace.'",
  "'Detail koi wajib diisi untuk lelang'",
  "'Harga awal tidak boleh negatif.'",
  "'Kenaikan bid harus lebih dari 0.'",
  "'Buy now minimal harga awal + 1x kenaikan bid.'",
  "'Pilih waktu berakhir lelang.'",
  "'Pilih waktu mulai terjadwal yang valid dulu, lalu atur waktu berakhir.'",
  "'Atur waktu berakhir lewat pemilih waktu.'",
  "'Pilih tanggal dan waktu'",
  "'Pilih tanggal dan waktu berakhir'",
  "'Waktu Mulai *'",
  "'Mulai Sekarang'",
  "'Jadwalkan'",
  "'Waktu Mulai Terjadwal (WIB) *'",
  "'Waktu Berakhir *'",
  "'Waktu Berakhir (WIB) *'",
  "'Atur ulang waktu akhir'",
  "'Harga Awal'",
  "'Harga awal wajib diisi'",
  "'Kenaikan Bid'",
  "'Kenaikan bid wajib diisi'",
  "'Format angka tidak valid'",
  "'Buy Now Price (opsional)'",
  "'Opsi Pengiriman (Opsional)'",
  // Koi product form
  "'Varietas'",
  "'Pilih varietas'",
  "'Custom'",
  "'Varietas wajib diisi'",
  "'Nama varietas custom wajib diisi'",
  "'Nama Varietas'",
  "'Contoh: Kohaku Red, Arwana, Louhan'",
  "'Jenis Kelamin'",
  "'Pilih jenis kelamin'",
  "'Jenis kelamin wajib dipilih'",
  "'Ukuran (cm)'",
  "'Contoh: 50'",
  "'Ukuran wajib diisi'",
  "'Ukuran diisi angka bulat cm (contoh: 50)'",
  "'Ukuran harus lebih dari 0'",
  "'Informasi tambahan'",
  "'Usia, breeder, bloodline, dan sertifikat'",
  "'Usia (bulan)'",
  "'Contoh: 24'",
  "'bulan'",
  "'Usia diisi angka 0 atau lebih'",
  "'Breeder'",
  "'Nama breeder'",
  "'Bloodline'",
  "'Keturunan/bloodline'",
  "'Pilih jenis sertifikat yang ikan ini miliki. Sertifikat adalah '",
  // Certificate selector (labels must resolve through the catalog)
  "'Sertifikat'",
  "'Berdasarkan pernyataan seller'",
  "CommerceCertificateOption('breeder', 'Breeder')",
  "CommerceCertificateOption('contest', 'Kontes')",
  "CommerceCertificateOption('import', 'Import')",
  "CommerceCertificateOption('health', 'Kesehatan')",
  // Preparation selector
  "'Waktu Persiapan *'",
];

const _keys = <String>[
  'catalogCreateForSaleAppBar',
  'catalogCreateForSalePublish',
  'catalogCreateForSaleSuccess',
  'catalogCreateForSaleFailed',
  'catalogCreateForSaleSellerProfileBody',
  'catalogCreateForSaleSubscriptionExpiredBody',
  'catalogCreateForSaleSubscriptionInactiveBody',
  'catalogCreateForSaleAccessSellerProfile',
  'catalogCreateForSaleAccessExpired',
  'catalogCreateForSaleAccessInactive',
  'catalogCreateForSaleAccessNotReady',
  'catalogCreateForSalePriceRequired',
  'catalogCreateForSaleKoiRequired',
  'catalogCreateAuctionAppBar',
  'catalogCreateAuctionSubmit',
  'catalogCreateAuctionSuccess',
  'catalogCreateAuctionSellerProfileBody',
  'catalogCreateAuctionAccessSellerProfile',
  'catalogCreateAuctionAccessExpired',
  'catalogCreateAuctionAccessInactive',
  'catalogCreateAuctionSubscriptionExpiredBody',
  'catalogCreateAuctionSubscriptionInactiveBody',
  'catalogCreateAuctionKoiRequired',
  'catalogCreateAuctionOpeningBidNegative',
  'catalogCreateAuctionBidIncrementInvalid',
  'catalogCreateAuctionBuyNowFloor',
  'catalogCreateAuctionEndMissing',
  'catalogCreateAuctionResetEndInvalidStart',
  'catalogCreateAuctionResetEndUsePicker',
  'catalogCreateAuctionStartTimeTitle',
  'catalogCreateAuctionStartNow',
  'catalogCreateAuctionSchedule',
  'catalogCreateAuctionScheduledStartLabel',
  'catalogCreateAuctionEndTimeTitle',
  'catalogCreateAuctionEndTimeLabel',
  'catalogCreateAuctionEndTimePlaceholder',
  'catalogCreateAuctionDateTimePlaceholder',
  'auctionDurationPreview',
  'catalogCreateAuctionResetEndAction',
  'catalogCreateAuctionOpeningBidLabel',
  'catalogCreateAuctionOpeningBidRequired',
  'catalogCreateAuctionBidIncrementLabel',
  'catalogCreateAuctionBidIncrementRequired',
  'catalogCreateAuctionNumberInvalid',
  'catalogCreateAuctionBuyNowLabel',
  'catalogCreateAuctionShippingOptionsTitle',
  'catalogCreateAuctionShippingOptionsHelper',
  'catalogCreateMediaSection',
  'catalogCreateProductInfoSection',
  'catalogCreatePriceSection',
  'catalogCreateShippingSection',
  'catalogCreateVarietiesLoadFailed',
  'catalogCreateMediaRequired',
  'catalogCreateLoginHeadline',
  'catalogCreateLoginBody',
  'catalogCreateSignIn',
  'catalogCreateSellerFirstHeadline',
  'catalogCreateStartSelling',
  'catalogCreateSubscriptionExpiredHeadline',
  'catalogCreateSubscriptionInactiveHeadline',
  'catalogCreateRenewSubscription',
  'catalogCreateActivateSubscription',
  'catalogCreateBackSemantic',
  'catalogCreateTitleLabel',
  'catalogCreateTitleHint',
  'catalogCreateTitleRequired',
  'catalogCreateTitleMaxLength',
  'catalogCreateDescriptionLabel',
  'catalogCreateDescriptionHint',
  'catalogCreateDescriptionMaxLength',
  'catalogCreateNegotiableTitle',
  'catalogCreateNegotiableSubtitle',
  'catalogCreateStockTitle',
  'catalogCreateStockLabel',
  'catalogCreateStockHint',
  'catalogCreateStockHelper',
  'catalogCreateStockRequired',
  'catalogCreateStockMinimum',
  'catalogCreatePriceLabel',
  'catalogCreatePriceHint',
  'catalogCreatePriceRequired',
  'catalogCreatePriceMinimum',
  'catalogCreateShippingReadinessBody',
  'catalogCreateForSaleShippingOptionsTitle',
  'catalogCreateForSaleShippingOptionsHelper',
  'commerceKoiVarietyLabel',
  'commerceKoiVarietyHint',
  'commerceKoiVarietyCustomOption',
  'commerceKoiVarietyRequired',
  'commerceKoiVarietyCustomNameRequired',
  'commerceKoiVarietyCustomLabel',
  'commerceKoiVarietyCustomHint',
  'commerceKoiGenderLabel',
  'commerceKoiGenderHint',
  'commerceKoiGenderRequired',
  'commerceKoiSizeLabel',
  'commerceKoiSizeHint',
  'commerceKoiSizeRequired',
  'commerceKoiSizeWholeNumber',
  'commerceKoiSizePositive',
  'commerceKoiAdditionalTitle',
  'commerceKoiAdditionalSubtitle',
  'commerceKoiAgeLabel',
  'commerceKoiAgeHint',
  'commerceKoiAgeSuffix',
  'commerceKoiAgeInvalid',
  'commerceKoiBreederLabel',
  'commerceKoiBreederHint',
  'commerceKoiBloodlineLabel',
  'commerceKoiBloodlineHint',
  'commerceKoiCertificateHelper',
  'commerceKoiCertificateTitle',
  'commerceKoiCertificateDisclaimer',
  'commerceKoiCertificateBreeder',
  'commerceKoiCertificateContest',
  'commerceKoiCertificateImport',
  'commerceKoiCertificateHealth',
  'commerceKoiPreparationTitle',
];

void main() {
  test('catalog create surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final path in _files) {
      final source = File(path).readAsStringSync();
      for (final literal in _forbiddenLiterals) {
        if (source.contains(literal)) {
          offenders.add('$path: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('certificate labels resolve through the catalog authority', () {
    final selector = File(
      'lib/domains/commerce/catalog/shared/presentation/widgets/commerce_certificate_selector.dart',
    ).readAsStringSync();
    expect(
      selector,
      contains('commerceCertificateLabel(context.l10n, option.value)'),
    );
    expect(
      selector,
      contains('commerceCertificateLabel(AppLocalizations l10n'),
    );
  });

  test('every catalog create key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}

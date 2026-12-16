// SELLER BATCH 2D (RENEWAL / SHIPPING / PERFORMANCE / ANALYTICS) — NEGATIVE
// CONTRACT.
//
// Scope 4 seller batch 2d. These surfaces own UI copy through the localization
// catalog only. This gate fails if a migrated literal returns, or if a catalog
// key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String>[
  'lib/domains/user/preference/seller/presentation/screens/seller_renewal_screen.dart',
  'lib/domains/user/preference/seller/presentation/screens/seller_shipping_screen.dart',
  'lib/domains/user/preference/seller/presentation/screens/seller_performance_screen.dart',
  'lib/domains/user/preference/seller/presentation/screens/seller_analytics_screen.dart',
  'lib/domains/user/preference/seller/presentation/providers/seller_payment_confirmation.dart',
];

const _forbiddenLiterals = <String>[
  // Renewal
  "'Konfigurasi langganan belum tersedia.'",
  "'Gagal memuat metode pembayaran.'",
  "'Pilih metode pembayaran terlebih dahulu'",
  "'Gagal mendapatkan URL pembayaran'",
  "'Gagal memproses pembayaran. Coba lagi.'",
  "'Perpanjangan seller berhasil diproses'",
  "'Langganan Seller'",
  "'Tutup'",
  "'Status seller belum tersedia.'",
  "'Perpanjang Seller'",
  "'Gagal memuat konfigurasi: ",
  "'Mode perpanjang'",
  "'Mode perpanjang dini'",
  "'Profil seller terdeteksi. Perpanjang untuk memulihkan otoritas jualan tanpa membuat identitas baru.'",
  "'Profil seller terdeteksi. Perpanjang dini menjaga identitas seller Anda tetap utuh.'",
  "'Seller Payment Summary'",
  "'Yearly subscription'",
  "'Biaya layanan'",
  "'Belum dipilih'",
  "'Cek status pembayaran'",
  "'Bayar & Perpanjang'",
  // Shipping
  "'Pengiriman'",
  "'Tambah Opsi'",
  "'Opsi pengiriman ditambahkan.'",
  "'Opsi pengiriman diperbarui.'",
  "'Hapus Opsi Pengiriman'",
  "'Hapus \"",
  "'Hapus'",
  "'Batal'",
  "'Opsi pengiriman dihapus.'",
  "'Opsi tidak dapat dihapus karena masih ter-link ke For Sale.'",
  "'Tentukan sendiri opsi pengiriman sesuai ekspedisi langganan ",
  "'Belum Ada Opsi Pengiriman'",
  "'Buat satu paket opsi pengiriman:",
  "'Tambah Opsi Pengiriman'",
  "'Gagal memuat opsi pengiriman'",
  "'Coba Lagi'",
  "'Catatan: ",
  "' provinsi'",
  "'Edit paket'",
  // Performance
  "'Login Diperlukan'",
  "'Performa Penjual'",
  "'Gagal memuat performa'",
  "'Terjadi kesalahan saat mengambil data performa Anda.'",
  "'Ringkasan keandalan dan reputasi Anda sebagai penjual di HiShumi.'",
  "'Tingkat Penjual'",
  "'Penjual Elite'",
  "'Performa terbaik berdasarkan penilaian pembeli.'",
  "'Penjual Pro'",
  "'Penjual terpercaya dengan rekam jejak yang kuat.'",
  "'Penjual Dasar'",
  "'Tingkat awal — tingkatkan dengan pesanan yang selesai.'",
  "'Tingkat penjual saat ini.'",
  "'Keandalan Pesanan'",
  "'Data 90 hari terakhir'",
  "'Tingkat Pemenuhan'",
  "'Pesanan Selesai'",
  "'Tidak Dikirim'",
  "'Tidak Dikirim = pesanan yang dibatalkan",
  "'Penilaian Pembeli'",
  "' ulasan'",
  "'Belum ada ulasan'",
  "'Belum ada ulasan dari pembeli.'",
  "'Dari ",
  // Analytics
  "'Analitik Penjual'",
  "'Produk'",
  "'Belum ada produk.'",
  "'Gagal memuat analitik: ",
  "'Produk Dilihat'",
  "'Produk Terjual'",
  "'Lelang'",
  "'For Sale'",
  "'Aktif'",
  "'Terjual'",
  "'Ditarik'",
  "'Terjadwal'",
  "'Menunggu Penyelesaian'",
  "'Selesai'",
  "'Dibatalkan'",
  "'Kedaluwarsa'",
  "'Belum terjual'",
  "' views'",
  "' bid'",
  // Payment confirmation copy
  "'Pembayaran terkonfirmasi. Menyelesaikan aktivasi seller Anda.'",
  "'Konfirmasi status gagal. Tetap di sini",
];

const _keys = <String>[
  'sellerRenewalConfigLoadError',
  'sellerRenewalConfigUnavailable',
  'sellerRenewalSelectPaymentFirst',
  'sellerRenewalPaymentUrlFailed',
  'sellerRenewalPaymentFailed',
  'sellerRenewalSuccess',
  'sellerRenewalAppBarTitle',
  'sellerRenewalStatusUnavailable',
  'sellerRenewalTitle',
  'sellerRenewalModeExpired',
  'sellerRenewalModeEarly',
  'sellerRenewalModeExpiredBody',
  'sellerRenewalModeEarlyBody',
  'sellerRenewalPayAction',
  'sellerShippingAddOptionShort',
  'sellerShippingAdded',
  'sellerShippingUpdated',
  'sellerShippingDeleteTitle',
  'sellerShippingDeleteBody',
  'sellerShippingDelete',
  'sellerShippingDeleted',
  'sellerShippingDeleteLinked',
  'sellerShippingHonestyBody',
  'sellerShippingEmptyTitle',
  'sellerShippingEmptyBody',
  'sellerShippingEmptyAction',
  'sellerShippingLoadFailed',
  'sellerShippingNote',
  'sellerShippingProvinceCount',
  'sellerShippingEditPackage',
  'sellerPerformanceTitle',
  'sellerPerformanceLoadFailed',
  'sellerPerformanceLoadFailedBody',
  'sellerPerformanceOverview',
  'sellerPerformanceTierLabel',
  'sellerPerformanceTierEliteDesc',
  'sellerPerformanceTierProDesc',
  'sellerPerformanceTierBasic',
  'sellerPerformanceTierBasicDesc',
  'sellerPerformanceTierUnknownDesc',
  'sellerPerformanceFulfillmentTitle',
  'sellerPerformanceFulfillmentSubtitle',
  'sellerPerformanceFulfillmentLabel',
  'sellerPerformanceCompletedOrders',
  'sellerPerformanceNotShipped',
  'sellerPerformanceNotShippedNote',
  'sellerPerformanceRatingTitle',
  'sellerPerformanceReviewCount',
  'sellerPerformanceNoReviews',
  'sellerPerformanceNoReviewsBody',
  'sellerPerformanceFromReviews',
  'sellerAnalyticsTitle',
  'sellerAnalyticsEmpty',
  'sellerAnalyticsLoadFailed',
  'sellerAnalyticsViews',
  'sellerAnalyticsProductsViewed',
  'sellerAnalyticsProductsSold',
  'sellerAnalyticsAuction',
  'sellerAnalyticsForSale',
  'sellerAnalyticsStateActive',
  'sellerAnalyticsStateSold',
  'sellerAnalyticsStateWithdrawn',
  'sellerAnalyticsStateScheduled',
  'sellerAnalyticsStateWaitingSettlement',
  'sellerAnalyticsStateEnded',
  'sellerAnalyticsStateCancelled',
  'sellerAnalyticsStateLapsed',
  'sellerAnalyticsNotSold',
  'sellerAnalyticsViewsCount',
  'sellerAnalyticsBidCount',
  'sellerPaymentSettledNotActive',
  'sellerPaymentConfirmationFailed',
];

void main() {
  test('seller 2d surfaces own no hardcoded UI copy', () {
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

  test('every seller 2d key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}

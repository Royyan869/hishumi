// SHARED BATCH 3 (CREATION / PAYMENT / MAP / WILAYAH / BADGES) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _creation = 'lib/shared/creation/creation_tasks_card.dart';
const _feeText = 'lib/shared/payment/payment_method_fee_text.dart';
const _trigger = 'lib/shared/payment/payment_method_trigger.dart';
const _externalLink = 'lib/shared/widgets/external_link_interstitial.dart';
const _pinpoint = 'lib/shared/widgets/coordinate_preview_modal.dart';
const _mapWidgets = 'lib/shared/widgets/map_picker/map_picker_widgets.dart';
const _mapHandlers = 'lib/shared/widgets/map_picker/map_picker_handlers.dart';
const _interactiveMap =
    'lib/shared/widgets/interactive_map_picker_bottom_sheet.dart';
const _province = 'lib/shared/widgets/wilayah/province_dropdown.dart';
const _city = 'lib/shared/widgets/wilayah/city_dropdown.dart';
const _district = 'lib/shared/widgets/wilayah/district_dropdown.dart';
const _village = 'lib/shared/widgets/village_dropdown.dart';
const _shippingCard = 'lib/shared/widgets/shipping_address_card.dart';
const _follow = 'lib/shared/widgets/follow_button.dart';
const _blockedBanner = 'lib/shared/widgets/blocked_user_banner.dart';
const _promotedBadge = 'lib/shared/widgets/promoted_badge.dart';
const _inactiveBadge = 'lib/shared/governance/seller_inactive_badge.dart';

const _copyFiles = <String, List<String>>{
  _creation: [
    "'Post'",
    "'For Sale'",
    "'Lelang'",
    "'Mengunggah media ",
    "'Menyelesaikan pembuatan di server...'",
    "'Berhasil dibuat'",
    "'Belum pasti tersimpan: ",
    "'respons server tidak lengkap'",
    "'Gagal membuat'",
    "'Coba lagi'",
    "'Hapus tugas'",
    "'Hapus tugas \$_kindLabel?'",
    "'Tugas \${_kindLabel.toLowerCase()} yang gagal ini akan dihapus",
  ],
  _feeText: ["'Biaya layanan ", "'Tanpa biaya layanan'"],
  _trigger: [
    "'Memuat metode pembayaran...'",
    "'Tidak ada metode pembayaran tersedia'",
    "'Pilih metode pembayaran'",
    "'Coba lagi'",
    "this.label = 'Payment method'",
  ],
  _externalLink: [
    "'Tautan tidak valid'",
    "'Gagal membuka tautan'",
    "'Buka tautan eksternal?'",
    "'Anda akan meninggalkan HiShumi dan membuka situs eksternal.'",
    "'HiShumi tidak bertanggung jawab atas konten di situs eksternal.'",
    "'Batal'",
    "'Buka'",
  ],
  _pinpoint: [
    "'Pinpoint Location'",
    "'Tutup'",
    "'Coordinates'",
    "'Preview not available'",
    "'View Maps'",
    "'Tidak dapat membuka Google Maps'",
    "'Edit'",
  ],
  _mapWidgets: [
    "'Pilih Lokasi'",
    "'Tutup'",
    "'Cari lokasi...'",
    "'Bersihkan'",
    "'Lokasi yang Dipilih'",
    "'Default Location'",
    "'Mendapatkan alamat...'",
    "'Pilih lokasi di peta'",
    "'Pilih Lokasi Ini'",
  ],
  _mapHandlers: [
    "'GPS tidak terdeteksi. Menggunakan lokasi default.'",
    "'Gagal mendapatkan lokasi'",
    "'Gagal mendapatkan lokasi saat ini'",
  ],
  _interactiveMap: [
    "'Mendapatkan lokasi...'",
    "'GPS Tidak Terdeteksi'",
    "'Menggunakan lokasi default (Jakarta)'",
    "'Coba Lagi'",
  ],
  _province: [
    "'Memuat provinsi...'",
    "'Gagal memuat provinsi'",
    "'Pilih Provinsi'",
  ],
  _city: [
    "'Pilih provinsi dulu'",
    "'Tidak ada kota tersedia'",
    "'Memuat kota...'",
    "'Gagal memuat kota'",
    "'Pilih Kota/Kabupaten'",
  ],
  _district: [
    "'Pilih kota dulu'",
    "'Tidak ada kecamatan tersedia'",
    "'Memuat kecamatan...'",
    "'Gagal memuat kecamatan'",
    "'Pilih Kecamatan'",
  ],
  _village: [
    "'Pilih kecamatan dulu'",
    "'Tidak ada desa tersedia'",
    "'Memuat desa...'",
    "'Gagal memuat desa'",
    "'Pilih Desa/Kelurahan'",
  ],
  _shippingCard: [
    "'pilih alamat pengiriman ini'",
    "'Utama'",
    "'Belum ada alamat pengiriman'",
    "'Tambahkan alamat pengiriman terlebih dahulu'",
    "'Tambah Alamat'",
  ],
  _follow: [
    "'Follow'",
    "'Following'",
    "'Mulai mengikuti'",
    "'Berhenti mengikuti'",
  ],
  _blockedBanner: [
    "'Kamu telah memblokir \$displayName'",
    "'Kamu telah memblokir user ini'",
    "'Unblock'",
  ],
  _promotedBadge: ["'Dipromosikan'"],
  _inactiveBadge: ["this.label = 'Penjual tidak aktif'"],
};

/// Copy-free presentation vocabulary: payment method labels are canonical
/// brand/proper names owned by the ONE visuals map (never locale copy).
const _copyFreeFiles = <String>[
  'lib/shared/payment/payment_method_visuals.dart',
];

const _keys = <String>[
  'creationTaskKindPost',
  'creationTaskKindForSale',
  'creationTaskKindAuction',
  'creationTaskUploading',
  'creationTaskCreating',
  'creationTaskSucceeded',
  'creationTaskOutcomeUnknown',
  'creationTaskOutcomeUnknownFallback',
  'creationTaskFailed',
  'creationTaskRetry',
  'creationTaskDismissSemantic',
  'creationTaskDismissTitle',
  'creationTaskDismissUnknownBody',
  'creationTaskDismissBody',
  'paymentFeeService',
  'paymentFeeNone',
  'paymentMethodLoading',
  'paymentMethodUnavailable',
  'paymentMethodLabelDefault',
  'externalLinkInvalid',
  'externalLinkOpenFailed',
  'externalLinkDialogTitle',
  'externalLinkDialogBody',
  'externalLinkDialogWarning',
  'externalLinkOpen',
  'pinpointLocationTitle',
  'pinpointCoordinates',
  'pinpointCoordinatesUnavailable',
  'pinpointViewMaps',
  'pinpointEdit',
  'pinpointMapsOpenFailed',
  'mapPickerTitle',
  'mapSearchHint',
  'mapLoadingLocation',
  'mapNoGpsTitle',
  'mapNoGpsBody',
  'mapSelectedLocation',
  'mapDefaultLocationBadge',
  'mapLoadingAddress',
  'mapPickLocationPlaceholder',
  'mapConfirmAction',
  'mapCurrentLocationFailed',
  'mapCurrentLocationFailedDetail',
  'mapGpsFallbackWarning',
  'wilayahSelectProvinceFirst',
  'wilayahSelectCityFirst',
  'wilayahSelectDistrictFirst',
  'wilayahNoCity',
  'wilayahNoDistrict',
  'wilayahNoVillage',
  'wilayahLoadingProvince',
  'wilayahLoadingCity',
  'wilayahLoadingDistrict',
  'wilayahLoadingVillage',
  'wilayahLoadProvinceFailed',
  'wilayahLoadCityFailed',
  'wilayahLoadDistrictFailed',
  'wilayahLoadVillageFailed',
  'wilayahSelectProvince',
  'wilayahSelectCity',
  'wilayahSelectDistrict',
  'wilayahSelectVillage',
  'shippingAddressEmptyTitle',
  'shippingAddressEmptyBody',
  'shippingAddressAddAction',
  'shippingAddressPrimaryBadge',
  'shippingAddressSelectHint',
  'followAction',
  'followingAction',
  'followSuccess',
  'unfollowSuccess',
  'followFailed',
  'unfollowFailed',
  'blockedUserBannerWithName',
  'blockedUserBanner',
  'blockedUserUnblock',
  'sellerInactiveBadge',
  'promotedBadge',
];

const _reusedKeys = <String>[
  'close',
  'delete',
  'cancel',
  'retryAction',
  'chatRetryLower',
  'discountCodeClear',
  'promotionSelectPaymentMethod',
];

void main() {
  test('shared 3 surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _copyFiles.entries) {
      final source = File(entry.key).readAsStringSync();
      for (final literal in entry.value) {
        if (source.contains(literal)) {
          offenders.add('${entry.key}: $literal');
        }
      }
    }
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('shared 3 surfaces resolve copy through the catalog', () {
    for (final path in _copyFiles.keys) {
      if (_copyFreeFiles.contains(path)) continue;
      expect(
        File(path).readAsStringSync(),
        contains('l10n.'),
        reason: '$path must read copy from the l10n catalog',
      );
    }
  });

  test('badge and trigger defaults are nullable catalog fallbacks', () {
    expect(
      File(_trigger).readAsStringSync(),
      isNot(contains("label = 'Payment method'")),
    );
    expect(
      File(_inactiveBadge).readAsStringSync(),
      isNot(contains("label = 'Penjual tidak aktif'")),
    );
    expect(
      File(_inactiveBadge).readAsStringSync(),
      contains('sellerInactiveBadge'),
    );
    expect(File(_promotedBadge).readAsStringSync(), contains('promotedBadge'));
  });

  test('payment method visuals stay proper-noun brand labels', () {
    final visuals = File(
      'lib/shared/payment/payment_method_visuals.dart',
    ).readAsStringSync();
    for (final brand in const ['QRIS', 'DANA', 'GoPay', 'OVO', 'ShopeePay']) {
      expect(visuals, contains(brand), reason: '$brand must stay a brand name');
    }
  });

  test('every shared 3 key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    final missing = <String>[];
    for (final key in [..._keys, ..._reusedKeys]) {
      if (!id.contains('"$key"')) missing.add('app_id.arb missing $key');
      if (!en.contains('"$key"')) missing.add('app_en.arb missing $key');
    }
    expect(missing, isEmpty, reason: missing.join(', '));
  });
}

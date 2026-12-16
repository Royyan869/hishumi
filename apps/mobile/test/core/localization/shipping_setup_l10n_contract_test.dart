// SHIPPING OPTION SETUP — NEGATIVE CONTRACT (4a-2a: page + province card).
//
// The city sheet/tariff dialog is a later batch; this gate covers only copy
// that has already moved into the catalog. It fails if a migrated literal
// returns, or if a catalog key disappears from either locale.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _file =
    'lib/domains/commerce/transaction/shipping/presentation/widgets/shipping_option_setup_screen.dart';

const _forbiddenLiterals = <String>[
  "'Opsi Pengiriman'",
  "'Kembali'",
  "'Gagal memuat detail opsi pengiriman. Coba lagi.'",
  "'Gagal memuat detail opsi pengiriman'",
  "'Coba Lagi'",
  "'Info'",
  "'Gagal memuat provinsi'",
  "'Jenis transportasi'",
  "'Pilih jenis transportasi'",
  "'Nama ekspedisi / layanan'",
  "'Contoh: Bus Kencana'",
  "'Catatan Pribadi'",
  "'Pengingat pribadi untuk memilih opsi ini",
  "'Contoh: kantong besar, untuk 10 ekor'",
  "'Tujuan dan tarif'",
  "'Input biaya pengiriman beserta biaya packing",
  "'Belum ada data provinsi. Coba muat ulang halaman ini.'",
  "'Simpan Ekspedisi'",
  "'Satu paket pengiriman'",
  "'Jenis transportasi, nama ekspedisi/layanan, dan catatan pribadi",
  "'Tujuan, cakupan, dan tarif'",
  "'Aktifkan provinsi yang Anda layani",
  "'Penyimpanan'",
  "'Seluruh provinsi, tarif, dan pengecualian",
  "'Pilih jenis transportasi.'",
  "'Nama opsi wajib diisi.'",
  "'Aktifkan minimal satu provinsi",
  "'Tarif untuk \${",
  "'tidak cocok dengan provinsi \${",
  "'Tarif khusus untuk \${",
  "'Masukkan tarif provinsi yang valid",
  "'Buang perubahan?'",
  "'Ada perubahan yang belum disimpan",
  "'Buang'",
  "'Tetap di sini'",
  "'Gagal membuat opsi pengiriman.'",
  "'Format tarif tidak valid",
  "'Gagal menyimpan aturan kota/kabupaten",
  "'Provinsi ditandai tidak tersedia'",
  "'Tarif provinsi (ongkir + packing)'",
  "'Atur kota/kabupaten'",
  "'Semua kota/kabupaten mengikuti tarif provinsi.'",
  "'Informasi'",
  "'Tutup'",
  "'Tarif dasar provinsi: '",
  "' tarif khusus'",
  "' nonaktif'",
  "'Provinsi ini ditandai tidak tersedia. Kota tidak '",
  "'Cari kota/kabupaten'",
  "'Hapus pencarian'",
  "'Gagal memuat kota/kabupaten. Coba lagi.'",
  "'Belum ada data kota/kabupaten.'",
  "'Kota/kabupaten tidak ditemukan.'",
  "'Selesai'",
  "'Tidak dilayani'",
  "'tarif khusus tersimpan '",
  "'Tarif khusus: '",
  "'Mengikuti tarif provinsi: '",
  "'Atur tarif'",
  "'Masukkan tarif khusus yang valid.'",
  "'Tarif provinsi saat ini: '",
  "'Tarif khusus (ongkir + packing)'",
  "'Menggantikan tarif provinsi",
  "'Batal'",
  "'Gunakan tarif provinsi'",
  "'Simpan'",
];

const _keys = <String>[
  'shippingSetupTitle',
  'shippingDetailLoadFailedBody',
  'shippingDetailLoadFailedTitle',
  'infoLabel',
  'shippingProvincesLoadFailed',
  'shippingTypeLabel',
  'shippingTypeHint',
  'shippingNameLabel',
  'shippingNameHint',
  'shippingPersonalNote',
  'shippingPersonalNoteTooltip',
  'shippingPersonalNoteHint',
  'shippingDestinationsAndRates',
  'shippingAllInTooltip',
  'shippingNoProvinceData',
  'saveShippingSetup',
  'shippingInfoPackageTitle',
  'shippingInfoPackageBody',
  'shippingInfoCoverageTitle',
  'shippingInfoCoverageBody',
  'shippingInfoSaveTitle',
  'shippingInfoSaveBody',
  'shippingValidationTypeRequired',
  'shippingValidationNameRequired',
  'shippingValidationNoProvince',
  'shippingValidationProvinceRate',
  'shippingValidationCityProvinceMismatch',
  'shippingValidationCityRate',
  'shippingValidationProvinceTariffRequired',
  'shippingDiscardTitle',
  'shippingDiscardBody',
  'shippingDiscardConfirm',
  'shippingDiscardCancel',
  'shippingCreateFailed',
  'shippingInvalidRateFormat',
  'shippingCityRuleSaveFailed',
  'shippingProvinceUnavailable',
  'shippingProvinceRateLabel',
  'shippingManageCities',
  'shippingAllCitiesInherit',
  'shippingProvinceSummary',
  'informationLabel',
  'shippingProvinceBaseRate',
  'shippingCitiesCount',
  'shippingSpecialRatesCount',
  'shippingInactiveCount',
  'shippingProvinceUnavailableNotice',
  'searchCitiesHint',
  'clearSearch',
  'shippingCitiesLoadFailed',
  'shippingNoCityData',
  'shippingNoCityFound',
  'doneLabel',
  'shippingNotServed',
  'shippingNotServedWithRate',
  'shippingSpecialRate',
  'shippingInheritsProvinceRate',
  'shippingSetRate',
  'shippingSetRateForCity',
  'shippingSpecialRateInvalid',
  'shippingCityRateTitle',
  'shippingCurrentProvinceRate',
  'shippingSpecialRateLabel',
  'shippingSpecialRateHelper',
  'shippingUseProvinceRate',
];

void main() {
  test('shipping setup page owns no hardcoded UI copy', () {
    final source = File(_file).readAsStringSync();
    final offenders = <String>[
      for (final literal in _forbiddenLiterals)
        if (source.contains(literal)) literal,
    ];
    expect(
      offenders,
      isEmpty,
      reason: 'move this copy into the l10n catalog: $offenders',
    );
  });

  test('every shipping setup key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}

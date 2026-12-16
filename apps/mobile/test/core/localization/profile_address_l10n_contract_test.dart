// PROFILE BATCH 1 (ADDRESS BOOK) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _files = <String, List<String>>{
  'lib/domains/user/profile/presentation/widgets/address_form_dialog.dart': [
    "'Ubah Alamat'",
    "'Tambah Alamat Baru'",
    "'Perbaiki kesalahan pada formulir'",
    "'Lengkapi semua kolom alamat'",
    "'Alamat berhasil diperbarui'",
    "'Alamat berhasil ditambahkan'",
    "'Gagal menyimpan alamat. Coba lagi.'",
    "'Provinsi'",
    "'Pilih provinsi'",
    "'Provinsi wajib dipilih'",
    "'Kota/Kabupaten'",
    "'Kecamatan'",
    "'Desa/Kelurahan'",
    "'Alamat Lengkap'",
    "'Nama jalan, nomor rumah, RT/RW, dst.'",
    "'Alamat lengkap wajib diisi'",
    "'Ditentukan dari desa/kelurahan'",
    "'Kode pos harus 5 digit'",
    "'Perbarui Alamat'",
    "'Simpan Alamat'",
    "'Label Alamat'",
    "'Pilih label'",
    "'Label Kustom'",
    "'Pinpoint Location Saved'",
    "'Select Location on Map'",
    "'Pinpoint location to facilitate delivery'",
  ],
  'lib/domains/user/profile/presentation/screens/address_list_screen.dart': [
    "'Addresses'",
    "'Please login to continue'",
    "'Address Information'",
    "'Got it'",
    "'A saved place where you receive or ship from'",
    "'Jadikan alamat utama'",
    "'Tidak dapat menghapus. Anda harus memiliki minimal 1 alamat.'",
    "'Tidak dapat menghapus alamat utama. Jadikan alamat lain sebagai utama terlebih dahulu.'",
    "'Delete Address'",
    "'Are you sure you want to delete this address?",
    "'Alamat berhasil dihapus'",
    "'Gagal menghapus alamat. Coba lagi.'",
    "'Alamat ini sudah menjadi utama'",
    "'Alamat utama diperbarui'",
    "'Gagal menetapkan alamat utama. Coba lagi.'",
    "'Titik lokasi berhasil diperbarui'",
    "'Gagal memperbarui titik lokasi. Coba lagi.'",
  ],
  'lib/domains/user/profile/presentation/widgets/address_picker_sheet.dart': [
    "'Pilih Alamat Pengiriman'",
    "'Gagal memuat alamat:",
    "'Coba lagi'",
  ],
  'lib/domains/user/profile/presentation/widgets/address_selection_summary.dart':
      ["'Alamat Pengiriman'", "'Ubah alamat'", "'Gagal memuat alamat:"],
};

const _keys = <String>[
  'addressEditTitle',
  'addressAddTitle',
  'addressNicknameHome',
  'addressNicknameOffice',
  'addressNicknameApartment',
  'addressNicknameWarehouse',
  'addressNicknameBoardingHouse',
  'addressNicknameOther',
  'addressFixFormErrors',
  'addressCompleteAllFields',
  'addressUpdated',
  'addressAdded',
  'addressSaveFailed',
  'addressProvinceLabel',
  'addressProvinceHint',
  'addressProvinceRequired',
  'addressCityLabel',
  'addressCityHint',
  'addressCityRequired',
  'addressDistrictLabel',
  'addressDistrictHint',
  'addressDistrictRequired',
  'addressVillageLabel',
  'addressVillageHint',
  'addressVillageRequired',
  'addressStreetLabel',
  'addressStreetHint',
  'addressStreetRequired',
  'addressPostalHelper',
  'addressPostalInvalid',
  'addressUpdateSubmit',
  'addressSaveSubmit',
  'addressLabelField',
  'addressLabelHint',
  'addressCustomLabel',
  'addressCustomLabelHint',
  'addressPinSaved',
  'addressPinSelect',
  'addressPinHint',
  'addressListTitle',
  'addressLoginRequired',
  'addressInfoTooltip',
  'addressInfoTitle',
  'addressInfoClose',
  'addressInfoAddressTitle',
  'addressInfoAddressBody',
  'addressInfoPrimaryTitle',
  'addressInfoPrimaryBody',
  'addressInfoPrimaryNote',
  'addressPrimaryBadge',
  'addressMenuSetPrimary',
  'addressDeleteMinOne',
  'addressDeletePrimaryBlocked',
  'addressDeleteTitle',
  'addressDeleteMessage',
  'addressDeleted',
  'addressDeleteFailed',
  'addressAlreadyPrimary',
  'addressPrimaryUpdated',
  'addressPrimaryFailed',
  'addressPinUpdated',
  'addressPinUpdateFailed',
  'addressPickerTitle',
  'addressLoadFailed',
  'addressSummaryTitle',
  'addressChange',
];

void main() {
  test('address surfaces own no hardcoded UI copy', () {
    final offenders = <String>[];
    for (final entry in _files.entries) {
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

  test('every address key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in _keys) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}

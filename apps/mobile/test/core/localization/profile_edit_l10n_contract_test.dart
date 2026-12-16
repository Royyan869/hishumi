// PROFILE BATCH 3B-5 (EDIT PROFILE + STORE NAME FIELD) — NEGATIVE CONTRACT.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _screen =
    'lib/domains/user/profile/presentation/screens/unified_edit_profile_screen.dart';
const _personal =
    'lib/domains/user/profile/presentation/screens/edit_profile/'
    'edit_profile_personal_section.dart';
const _contact =
    'lib/domains/user/profile/presentation/screens/edit_profile/'
    'edit_profile_contact_section.dart';
const _avatar =
    'lib/domains/user/profile/presentation/screens/edit_profile/'
    'edit_profile_avatar_section.dart';
const _cover =
    'lib/domains/user/profile/presentation/screens/edit_profile/'
    'edit_profile_cover_section.dart';
const _saveHandler =
    'lib/domains/user/profile/presentation/screens/edit_profile/'
    'edit_profile_save_handler.dart';
const _storeName =
    'lib/domains/user/preference/seller/presentation/widgets/'
    'wizard/store_name_form_field.dart';

const _files = <String, List<String>>{
  _screen: [
    "'Edit Profile'",
    "'Informasi Profile'",
    "'Farm Information'",
    "'Contact & Social Media'",
    "'Cancel'",
    "'Save'",
    "'Potong Foto Sampul'",
    "'Potong Foto Toko'",
  ],
  _personal: [
    "'Username'",
    "'Username is permanent and cannot be changed'",
    "'Bio'",
    "'Tell us about yourself'",
  ],
  _contact: [
    "'Social Media (opsional)'",
    "'Akun yang diisi akan tampil publik di profile. Kosongkan untuk menyembunyikan.'",
    "'@username atau username'",
    "'Page Name atau username'",
  ],
  _avatar: ["'Personal Avatar'", "'Farm Photo'", "'Profile Photo'", "'Remove'"],
  _cover: ["'Cover Photo'", "'Remove Cover'"],
  _saveHandler: [
    "'Nama toko/farm wajib diisi'",
    "'Foto profil gagal diunggah. Coba lagi.'",
    "'Foto sampul gagal diunggah. Coba lagi.'",
    "'Foto toko gagal disimpan. Coba lagi.'",
    "'Foto toko gagal diunggah. Coba lagi.'",
    "'Foto toko sudah berubah di perangkat lain. '",
    "'Nama atau foto toko belum bisa disimpan. Coba lagi.'",
    "'Profile berhasil diperbarui'",
    "'Perubahan profile belum bisa disimpan. Periksa isian lalu coba lagi.'",
  ],
  _storeName: [
    "'Nama Toko/Farm'",
    "'Example: Mutiara Koi Farm'",
    "'Nama toko/farm wajib diisi'",
  ],
};

const _keys = <String>[
  'editProfilePersonalSection',
  'editProfileFarmSection',
  'editProfileContactSection',
  'editProfileUsernameImmutable',
  'editProfileBioLabel',
  'editProfileBioHint',
  'editProfileSocialSection',
  'editProfileSocialSectionBody',
  'editProfileSocialHandleHint',
  'editProfileSocialPageHint',
  'editProfileCoverPhoto',
  'editProfileRemoveCover',
  'editProfilePersonalAvatar',
  'editProfileFarmPhoto',
  'editProfileProfilePhoto',
  'editProfileRemove',
  'editProfileCropCover',
  'editProfileCropStore',
  'storeNameLabel',
  'storeNameHint',
  'storeNameRequired',
  'editProfileAvatarUploadFailed',
  'editProfileCoverUploadFailed',
  'editProfileStorePhotoSaveFailed',
  'editProfileStorePhotoUploadFailed',
  'editProfileStorePhotoConflict',
  'editProfileStoreSaveFailed',
  'editProfileSaved',
  'editProfileSaveFailed',
];

const _reusedKeys = <String>['editProfile', 'usernameLabel', 'cancel', 'save'];

void main() {
  test('edit profile surfaces own no hardcoded UI copy', () {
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

  test('edit profile surfaces resolve copy through the catalog', () {
    for (final path in _files.keys) {
      expect(
        File(path).readAsStringSync(),
        contains('.l10n'),
        reason: '$path must read copy from context.l10n',
      );
    }
  });

  test('social platform names stay canonical proper nouns', () {
    final source = File(_contact).readAsStringSync();
    for (final platform in const [
      'Instagram',
      'Facebook',
      'TikTok',
      'Twitter',
    ]) {
      expect(
        source.contains("'$platform'"),
        isTrue,
        reason: 'platform names must not be translated: $platform',
      );
    }
  });

  test('every edit profile key exists in both catalogs', () {
    final id = File('lib/l10n/app_id.arb').readAsStringSync();
    final en = File('lib/l10n/app_en.arb').readAsStringSync();
    for (final key in [..._keys, ..._reusedKeys]) {
      expect(id.contains('"$key"'), isTrue, reason: 'app_id.arb missing $key');
      expect(en.contains('"$key"'), isTrue, reason: 'app_en.arb missing $key');
    }
  });
}

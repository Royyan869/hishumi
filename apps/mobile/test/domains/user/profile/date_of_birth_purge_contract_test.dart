import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';

// Owner decision: no birth dates in the app, no join date on About.
// This contract pins the purge across UI source and wire contracts.
void main() {
  group('date-of-birth purge contract', () {
    test('PersonalInformationSection has no DOB surface', () {
      final source = File(
        'lib/domains/user/profile/presentation/widgets/personal_information_section.dart',
      ).readAsStringSync();
      expect(source, isNot(contains('dateOfBirth')));
      expect(source, isNot(contains('Date of Birth')));
      expect(source, isNot(contains('_buildDateOfBirthPicker')));
      // Phone save path stays intact.
      expect(source, contains('_buildPhoneVerificationSection'));
    });

    test('PersonalInformationScreen has no DOB state or save', () {
      final source = File(
        'lib/domains/user/profile/presentation/screens/personal_information_screen.dart',
      ).readAsStringSync();
      expect(source, isNot(contains('DateOfBirth')));
      expect(source, isNot(contains('dateOfBirth')));
      expect(source, isNot(contains('date_of_birth')));
    });

    test('no update-profile payload carries date_of_birth', () {
      for (final path in [
        'lib/domains/user/profile/data/models/api/user_api_models.dart',
        'lib/domains/user/profile/data/mappers/user_api_mapper.dart',
        'lib/domains/user/identity/authentication/data/datasources/auth_api_datasource.dart',
      ]) {
        final source = File(path).readAsStringSync();
        expect(source, isNot(contains('dateOfBirth')), reason: path);
        expect(source, isNot(contains('date_of_birth')), reason: path);
      }
    });

    test('update-profile payload carries no date_of_birth', () {
      final req = UserApiMapper.toUpdateProfileRequest(bio: 'hello');
      expect(req.toJson().containsKey('date_of_birth'), isFalse);
      // Canonical fields still travel.
      expect(req.toJson()['bio'], 'hello');
      // NEGATIVE PROOF: the retired free-text profile location is not part of
      // the update contract — public location comes from the primary address.
      expect(req.toJson().containsKey('location'), isFalse);
    });
  });

  group('about join-date removal contract', () {
    test('About tab has no join-date row or formatter', () {
      final source = File(
        'lib/domains/user/profile/presentation/screens/profile_screen/profile_about_tab.dart',
      ).readAsStringSync();
      expect(source, isNot(contains('_formatJoinDate')));
      expect(source, isNot(contains("Joined \$")));
      expect(source, isNot(contains('Joined ')));
    });

    test('account creation metadata stays available on system paths', () {
      // users.created_at must survive: AuthUser.createdAt and the
      // profile joinedAt mapping are system contracts, not About display.
      final aboutProvider = File(
        'lib/domains/user/profile/presentation/providers/profile_about_provider.dart',
      ).readAsStringSync();
      expect(aboutProvider, contains('user.createdAt'));
      final mapper = File(
        'lib/domains/user/profile/data/mappers/user_api_mapper.dart',
      ).readAsStringSync();
      expect(mapper, contains('joinedAt: response.createdAt'));
    });
  });
}

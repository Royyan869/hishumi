import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';
import 'package:hishumi/domains/social/share/presentation/utils/share_text.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  test('profile share target resolves to external public profile URL', () {
    final target = ShareTarget(
      id: 'user-42',
      type: ExternalShareType.profile,
      title: 'Alice',
      description: 'Profile description',
    );

    expect(target.publicShareUrl, equals('$kPublicBaseUrl/profile/user-42'));
    final text = shareTextFor(
      lookupAppLocalizations(const Locale('id')),
      target,
    );
    expect(text, contains('$kPublicBaseUrl/profile/user-42'));
  });
}

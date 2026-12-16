// APPLICATION BOOTSTRAP — DATE-FORMATTING INITIALIZATION CONTRACT.
//
// Canonical ownership: `initializeAppDateFormatting()` in lib/main.dart is the
// ONE production initializer for intl date symbols. It must load symbols for
// EVERY supported locale, because the app can switch between Indonesian and
// English at runtime and `AppFormatters` is locale-scoped.
//
// This gate invokes the production startup step (never intl directly) and then
// asserts the dependent production formatting behavior end to end.
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/main.dart' show initializeAppDateFormatting;
import 'package:hishumi/shared/utils/app_formatters.dart';

void main() {
  group('bootstrap date-formatting contract', () {
    test('canonical startup step loads every supported locale', () async {
      await initializeAppDateFormatting();

      final id = AppFormatters.forLanguageCode('id');
      final en = AppFormatters.forLanguageCode('en');

      // Month names prove each locale got its own symbols: Mei vs May.
      expect(id.formatDate(DateTime(2024, 5, 15)), '15 Mei 2024');
      expect(en.formatDate(DateTime(2024, 5, 15)), '15 May 2024');

      expect(
        id.formatDateTime(DateTime(2024, 5, 15, 14, 30)),
        '15 Mei 2024, 14:30',
      );
      expect(id.formatShortDate(DateTime(2024, 5, 15)), '15/05/2024');
      expect(id.formatTime(DateTime(2024, 5, 15, 14, 30)), '14:30');
    });

    test('startup step is idempotent', () async {
      await initializeAppDateFormatting();
      await initializeAppDateFormatting();

      expect(
        AppFormatters.forLanguageCode('id').formatDate(DateTime(2024, 1, 15)),
        '15 Jan 2024',
      );
    });
  });
}

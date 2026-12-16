// RELATIVE TIME + LOCALE-SCOPED DATE FORMATTING — CANONICAL AUTHORITY GATE.
//
// Domain truth: `TimeFormatService.resolve` returns a locale-neutral
// `RelativeTime` bucket. Presentation renders it through the localization
// catalog (`AppLocalizations.formatRelativeTime`). Absolute dates render
// through the locale-scoped `AppFormatters`.
//
// Every test passes an explicit `now` reference — nothing depends on the wall
// clock. Assertions pin exact strings, not merely "does not throw".
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';

import 'package:hishumi/domains/system/shared/domain/services/time_format_service.dart';
import 'package:hishumi/generated/app_localizations_en.dart';
import 'package:hishumi/generated/app_localizations_id.dart';
import 'package:hishumi/shared/presentation/labels/relative_time_labels.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';

void main() {
  const service = TimeFormatService();
  final now = DateTime(2026, 3, 15, 12, 0, 0);
  final id = AppLocalizationsId();
  final en = AppLocalizationsEn();

  group('resolve — locale-neutral buckets', () {
    test('sub-minute and future timestamps resolve to justNow', () {
      expect(
        service.resolve(now.subtract(const Duration(seconds: 30)), now: now),
        const RelativeTime.justNow(),
      );
      expect(service.resolve(now, now: now), const RelativeTime.justNow());
      expect(
        service.resolve(now.add(const Duration(days: 2)), now: now),
        const RelativeTime.justNow(),
      );
    });

    test('minute / hour / day boundaries', () {
      expect(
        service.resolve(now.subtract(const Duration(minutes: 1)), now: now),
        const RelativeTime.minutes(1),
      );
      expect(
        service.resolve(now.subtract(const Duration(minutes: 59)), now: now),
        const RelativeTime.minutes(59),
      );
      expect(
        service.resolve(now.subtract(const Duration(minutes: 60)), now: now),
        const RelativeTime.hours(1),
      );
      expect(
        service.resolve(now.subtract(const Duration(hours: 23)), now: now),
        const RelativeTime.hours(23),
      );
      expect(
        service.resolve(now.subtract(const Duration(hours: 24)), now: now),
        const RelativeTime.days(1),
      );
      expect(
        service.resolve(
          now.subtract(const Duration(days: 6, hours: 23)),
          now: now,
        ),
        const RelativeTime.days(6),
      );
    });

    test('week / month / year boundaries truncate down', () {
      expect(
        service.resolve(now.subtract(const Duration(days: 7)), now: now),
        const RelativeTime.weeks(1),
      );
      expect(
        service.resolve(now.subtract(const Duration(days: 29)), now: now),
        const RelativeTime.weeks(4),
      );
      expect(
        service.resolve(now.subtract(const Duration(days: 30)), now: now),
        const RelativeTime.months(1),
      );
      expect(
        service.resolve(now.subtract(const Duration(days: 364)), now: now),
        const RelativeTime.months(12),
      );
      expect(
        service.resolve(now.subtract(const Duration(days: 365)), now: now),
        const RelativeTime.years(1),
      );
      expect(
        service.resolve(now.subtract(const Duration(days: 730)), now: now),
        const RelativeTime.years(2),
      );
    });

    test('mixed UTC input resolves against a local reference', () {
      final utcInput = now.toUtc().subtract(const Duration(hours: 3));
      expect(service.resolve(utcInput, now: now), const RelativeTime.hours(3));
    });
  });

  group('Indonesian rendering (copy authority)', () {
    test('just now', () {
      expect(id.formatRelativeTime(now, now: now), 'baru saja');
    });

    test('counts share one shape (no Indonesian plural)', () {
      expect(
        id.formatRelativeTime(
          now.subtract(const Duration(minutes: 1)),
          now: now,
        ),
        '1 menit lalu',
      );
      expect(
        id.formatRelativeTime(
          now.subtract(const Duration(minutes: 5)),
          now: now,
        ),
        '5 menit lalu',
      );
      expect(
        id.formatRelativeTime(now.subtract(const Duration(hours: 3)), now: now),
        '3 jam lalu',
      );
      expect(
        id.formatRelativeTime(now.subtract(const Duration(days: 14)), now: now),
        '2 minggu lalu',
      );
      expect(
        id.formatRelativeTime(now.subtract(const Duration(days: 90)), now: now),
        '3 bulan lalu',
      );
      expect(
        id.formatRelativeTime(
          now.subtract(const Duration(days: 365)),
          now: now,
        ),
        '1 tahun lalu',
      );
    });
  });

  group('English rendering (translation)', () {
    test('just now', () {
      expect(en.formatRelativeTime(now, now: now), 'just now');
    });

    test('singular and plural forms', () {
      expect(
        en.formatRelativeTime(
          now.subtract(const Duration(minutes: 1)),
          now: now,
        ),
        '1 minute ago',
      );
      expect(
        en.formatRelativeTime(
          now.subtract(const Duration(minutes: 5)),
          now: now,
        ),
        '5 minutes ago',
      );
      expect(
        en.formatRelativeTime(now.subtract(const Duration(hours: 1)), now: now),
        '1 hour ago',
      );
      expect(
        en.formatRelativeTime(now.subtract(const Duration(days: 2)), now: now),
        '2 days ago',
      );
      expect(
        en.formatRelativeTime(now.subtract(const Duration(days: 7)), now: now),
        '1 week ago',
      );
      expect(
        en.formatRelativeTime(now.subtract(const Duration(days: 30)), now: now),
        '1 month ago',
      );
      expect(
        en.formatRelativeTime(
          now.subtract(const Duration(days: 365)),
          now: now,
        ),
        '1 year ago',
      );
    });
  });

  group('AppFormatters — locale-scoped absolute dates', () {
    setUpAll(() async {
      await initializeDateFormatting('id');
      await initializeDateFormatting('en');
    });

    test('Indonesian and English month names differ', () {
      final may = DateTime(2024, 5, 15);

      expect(
        AppFormatters.forLanguageCode('id').formatDate(may),
        '15 Mei 2024',
      );
      expect(
        AppFormatters.forLanguageCode('en').formatDate(may),
        '15 May 2024',
      );
    });

    test('short date and time patterns stay canonical', () {
      final value = DateTime(2024, 1, 15, 14, 30);
      final idFormatter = AppFormatters.forLanguageCode('id');

      expect(idFormatter.formatShortDate(value), '15/01/2024');
      expect(idFormatter.formatTime(value), '14:30');
      expect(idFormatter.formatDateTime(value), '15 Jan 2024, 14:30');
    });

    test('one cached formatter per language code', () {
      expect(
        identical(
          AppFormatters.forLanguageCode('id'),
          AppFormatters.forLanguageCode('id'),
        ),
        isTrue,
      );
      expect(
        identical(
          AppFormatters.forLanguageCode('id'),
          AppFormatters.forLanguageCode('en'),
        ),
        isFalse,
      );
    });
  });
}

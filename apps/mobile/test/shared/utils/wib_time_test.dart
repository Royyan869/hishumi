import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/shared/utils/wib_time.dart';

void main() {
  group('WibTime', () {
    test('WIB wall clock converts to the correct UTC instant', () {
      final utc = WibTime.toUtc(
        year: 2026,
        month: 1,
        day: 1,
        hour: 0,
        minute: 0,
      );

      expect(utc.isUtc, isTrue);
      expect(utc, DateTime.utc(2025, 12, 31, 17, 0));
    });

    test(
      'UTC instant renders back as WIB wall clock (no double conversion)',
      () {
        expect(
          WibTime.formatDateTime(DateTime.utc(2025, 12, 31, 17, 0)),
          '01/01/2026 00:00 WIB',
        );
      },
    );

    test('round trip preserves the WIB wall clock and +07:00 offset', () {
      final utc = WibTime.toUtc(
        year: 2026,
        month: 7,
        day: 1,
        hour: 12,
        minute: 30,
      );
      final wib = WibTime.fromInstant(utc);

      expect(wib.year, 2026);
      expect(wib.month, 7);
      expect(wib.day, 1);
      expect(wib.hour, 12);
      expect(wib.minute, 30);
      expect(wib.timeZoneOffset, const Duration(hours: 7));
    });
  });
}

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/auction_timing_rules.dart';

void main() {
  final now = DateTime.utc(2026, 1, 1, 0, 0);

  group('initial duration bounds', () {
    test('exactly 1 minute is accepted', () {
      expect(
        AuctionTimingRules.validateEnd(
          now.add(const Duration(minutes: 1)),
          now,
        ),
        isNull,
      );
    });

    test('less than 1 minute is rejected', () {
      expect(
        AuctionTimingRules.validateEnd(
          now.add(const Duration(seconds: 59)),
          now,
        ),
        AuctionTimingIssue.durationTooShort,
      );
    });

    test('exactly 96 hours is accepted', () {
      expect(
        AuctionTimingRules.validateEnd(now.add(const Duration(hours: 96)), now),
        isNull,
      );
    });

    test('more than 96 hours is rejected', () {
      expect(
        AuctionTimingRules.validateEnd(
          now.add(const Duration(hours: 96, seconds: 1)),
          now,
        ),
        AuctionTimingIssue.durationTooLong,
      );
    });

    test('exactly 4 days (the 96-hour maximum) is accepted', () {
      expect(
        AuctionTimingRules.validateEnd(now.add(const Duration(days: 4)), now),
        isNull,
      );
    });

    test('a 5 day initial duration is rejected', () {
      expect(
        AuctionTimingRules.validateEnd(now.add(const Duration(days: 5)), now),
        AuctionTimingIssue.durationTooLong,
      );
    });

    test('end before start is rejected', () {
      expect(
        AuctionTimingRules.validateEnd(
          now.subtract(const Duration(minutes: 1)),
          now,
        ),
        AuctionTimingIssue.endNotAfterStart,
      );
    });
  });

  group('scheduled start', () {
    test('accepts a future start within 30 days', () {
      expect(
        AuctionTimingRules.validateScheduledStart(
          now.add(const Duration(days: 30)),
          nowUtc: now,
        ),
        isNull,
      );
    });

    test('rejects a start beyond 30 days', () {
      expect(
        AuctionTimingRules.validateScheduledStart(
          now.add(const Duration(days: 30, seconds: 1)),
          nowUtc: now,
        ),
        AuctionTimingIssue.scheduledStartBeyondHorizon,
      );
    });

    test('rejects a past start', () {
      expect(
        AuctionTimingRules.validateScheduledStart(
          now.subtract(const Duration(minutes: 1)),
          nowUtc: now,
        ),
        AuctionTimingIssue.scheduledStartNotFuture,
      );
    });
  });

  // ONE timing verdict shared by the create form's preview, error indicator,
  // submit-button gate, and submit handler.
  group('feedback (single timing verdict)', () {
    test('now: no end chosen → no error, no duration', () {
      final f = AuctionTimingRules.feedback(
        startMode: 'now',
        endAt: null,
        nowUtc: now,
      );
      expect(f.startIssue, isNull);
      expect(f.endIssue, isNull);
      expect(f.duration, isNull);
      expect(f.isInvalid, isFalse);
    });

    test('now: end within bounds → duration, no error', () {
      final f = AuctionTimingRules.feedback(
        startMode: 'now',
        endAt: now.add(const Duration(days: 2)),
        nowUtc: now,
      );
      expect(f.endIssue, isNull);
      expect(f.duration, const Duration(days: 2));
      expect(f.isInvalid, isFalse);
    });

    test('exactly 1 minute valid; 59 seconds invalid', () {
      expect(
        AuctionTimingRules.feedback(
          startMode: 'now',
          endAt: now.add(const Duration(minutes: 1)),
          nowUtc: now,
        ).endIssue,
        isNull,
      );
      expect(
        AuctionTimingRules.feedback(
          startMode: 'now',
          endAt: now.add(const Duration(seconds: 59)),
          nowUtc: now,
        ).endIssue,
        AuctionTimingIssue.durationTooShort,
      );
    });

    test('exactly 96 hours valid; one second more invalid', () {
      expect(
        AuctionTimingRules.feedback(
          startMode: 'now',
          endAt: now.add(const Duration(hours: 96)),
          nowUtc: now,
        ).endIssue,
        isNull,
      );
      expect(
        AuctionTimingRules.feedback(
          startMode: 'now',
          endAt: now.add(const Duration(hours: 96, seconds: 1)),
          nowUtc: now,
        ).endIssue,
        AuctionTimingIssue.durationTooLong,
      );
    });

    test('end == start (not after) is invalid', () {
      expect(
        AuctionTimingRules.feedback(
          startMode: 'now',
          endAt: now,
          nowUtc: now,
        ).endIssue,
        AuctionTimingIssue.endNotAfterStart,
      );
    });

    test('scheduled: valid start + end → duration, no error', () {
      final start = now.add(const Duration(days: 2));
      final f = AuctionTimingRules.feedback(
        startMode: 'scheduled',
        scheduledStartAt: start,
        endAt: start.add(const Duration(hours: 96)),
        nowUtc: now,
      );
      expect(f.startIssue, isNull);
      expect(f.endIssue, isNull);
      expect(f.duration, const Duration(hours: 96));
    });

    test(
      'scheduled -> now mode switch re-derives validity from the same end',
      () {
        final start = now.add(const Duration(days: 2));
        final end = start.add(const Duration(hours: 96)); // 96h from scheduled

        // Valid while scheduled (exactly the 96-hour maximum)...
        expect(
          AuctionTimingRules.feedback(
            startMode: 'scheduled',
            scheduledStartAt: start,
            endAt: end,
            nowUtc: now,
          ).endIssue,
          isNull,
        );
        // ...but the SAME end is 144 hours from now: invalid, and the verdict
        // moves in lockstep so every consumer sees the same decision.
        final switched = AuctionTimingRules.feedback(
          startMode: 'now',
          endAt: end,
          nowUtc: now,
        );
        expect(switched.endIssue, AuctionTimingIssue.durationTooLong);
        expect(switched.duration, isNull);
        expect(switched.isInvalid, isTrue);
      },
    );

    test('scheduled: missing start → start error', () {
      final f = AuctionTimingRules.feedback(
        startMode: 'scheduled',
        scheduledStartAt: null,
        endAt: now.add(const Duration(days: 1)),
        nowUtc: now,
      );
      expect(f.startIssue, AuctionTimingIssue.scheduledStartMissing);
      expect(f.isInvalid, isTrue);
    });

    test('scheduled: start beyond 30 days → start error', () {
      final f = AuctionTimingRules.feedback(
        startMode: 'scheduled',
        scheduledStartAt: now.add(const Duration(days: 31)),
        endAt: now.add(const Duration(days: 32)),
        nowUtc: now,
      );
      expect(f.startIssue, AuctionTimingIssue.scheduledStartBeyondHorizon);
    });
  });

  group('calendar range (end-date picker)', () {
    test('calendar window spans 3 days', () {
      expect(AuctionTimingRules.maxCalendarDays, 3);
    });

    test('last selectable date is the start date plus 3 days', () {
      expect(
        AuctionTimingRules.maxCalendarDate(year: 2026, month: 1, day: 1),
        DateTime(2026, 1, 4),
      );
    });

    test('last selectable date rolls over month boundaries', () {
      expect(
        AuctionTimingRules.maxCalendarDate(year: 2026, month: 1, day: 31),
        DateTime(2026, 2, 3),
      );
    });

    test('23:59 on the last calendar date always fits the 96-hour cap', () {
      // Latest possible end on the last date (start 00:00): 3d 23h59m < 96h.
      // Earliest start (23:59) is even shorter. The whole last date is valid
      // for every start time, so the picker can offer the full day.
      final basis = DateTime.utc(2026, 1, 1, 0, 0);
      final lastDateEnd = DateTime.utc(2026, 1, 4, 23, 59);
      expect(
        AuctionTimingRules.validateEnd(lastDateEnd, basis),
        isNull,
      );
    });
  });
}

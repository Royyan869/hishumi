import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_countdown_core.dart';

Widget _host({
  required DateTime target,
  required DateTime Function() now,
  required void Function(AuctionCountdownSnapshot) onSnapshot,
  VoidCallback? onReachedZero,
  String label = 'Berakhir dalam',
  String endedLabel = 'Berakhir',
}) {
  return Directionality(
    textDirection: TextDirection.ltr,
    child: AuctionCountdown(
      target: target,
      label: label,
      endedLabel: endedLabel,
      now: now,
      onReachedZero: onReachedZero,
      builder: (context, snapshot) {
        onSnapshot(snapshot);
        return Text('${snapshot.label}|${snapshot.time}|${snapshot.hasEnded}');
      },
    ),
  );
}

void main() {
  group('formatAuctionCountdown', () {
    test('always renders four padded segments', () {
      expect(
        formatAuctionCountdown(
          const Duration(days: 2, hours: 13, minutes: 5, seconds: 9),
        ),
        '02:13:05:09',
      );
      expect(
        formatAuctionCountdown(
          const Duration(hours: 1, minutes: 2, seconds: 3),
        ),
        '00:01:02:03',
      );
      expect(formatAuctionCountdown(Duration.zero), '00:00:00:00');
    });

    test('hours stay inside 00-23 and days keep the total', () {
      expect(
        formatAuctionCountdown(const Duration(hours: 25, minutes: 1)),
        '01:01:01:00',
      );
      expect(
        formatAuctionCountdown(
          const Duration(days: 123, hours: 4, minutes: 6, seconds: 8),
        ),
        '123:04:06:08',
      );
    });

    test('pads minutes and seconds below ten', () {
      expect(
        formatAuctionCountdown(const Duration(minutes: 4, seconds: 7)),
        '00:00:04:07',
      );
    });

    test('clamps negative durations to zero', () {
      expect(
        formatAuctionCountdown(const Duration(seconds: -30)),
        '00:00:00:00',
      );
    });
  });

  group('auctionCountdownUrgency', () {
    test('exactly six hours is normal, one second less is warning', () {
      expect(
        auctionCountdownUrgency(const Duration(hours: 6)),
        AuctionCountdownUrgency.normal,
      );
      expect(
        auctionCountdownUrgency(
          const Duration(hours: 5, minutes: 59, seconds: 59),
        ),
        AuctionCountdownUrgency.warning,
      );
    });

    test('exactly one hour is warning, one second less is critical', () {
      expect(
        auctionCountdownUrgency(const Duration(hours: 1)),
        AuctionCountdownUrgency.warning,
      );
      expect(
        auctionCountdownUrgency(const Duration(minutes: 59, seconds: 59)),
        AuctionCountdownUrgency.critical,
      );
    });

    test('zero and negative are critical', () {
      expect(
        auctionCountdownUrgency(Duration.zero),
        AuctionCountdownUrgency.critical,
      );
      expect(
        auctionCountdownUrgency(const Duration(seconds: -1)),
        AuctionCountdownUrgency.critical,
      );
    });
  });

  group('AuctionCountdown', () {
    testWidgets('renders four segments and recomputes from the clock', (
      tester,
    ) async {
      var now = DateTime(2026, 1, 1, 12);
      late AuctionCountdownSnapshot snapshot;
      final target = now.add(
        const Duration(days: 1, hours: 2, minutes: 3, seconds: 4),
      );

      await tester.pumpWidget(
        _host(target: target, now: () => now, onSnapshot: (s) => snapshot = s),
      );

      expect(snapshot.label, 'Berakhir dalam');
      expect(snapshot.time, '01:02:03:04');
      expect(snapshot.hasEnded, isFalse);

      // Jump the clock ten seconds while pumping only one tick: the display
      // must follow the clock, not subtract one second per tick.
      now = now.add(const Duration(seconds: 10));
      await tester.pump(const Duration(seconds: 1));
      expect(snapshot.time, '01:02:02:54');
    });

    testWidgets('clamps at zero, stops ticking and refreshes once', (
      tester,
    ) async {
      var now = DateTime(2026, 1, 1, 12);
      var refreshes = 0;
      late AuctionCountdownSnapshot snapshot;
      final target = now.add(const Duration(seconds: 2));

      await tester.pumpWidget(
        _host(
          target: target,
          now: () => now,
          onSnapshot: (s) => snapshot = s,
          onReachedZero: () => refreshes++,
        ),
      );

      expect(snapshot.time, '00:00:00:02');

      now = now.add(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      expect(snapshot.time, '00:00:00:01');

      now = now.add(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();

      expect(snapshot.time, '00:00:00:00');
      expect(snapshot.label, 'Berakhir');
      expect(snapshot.hasEnded, isTrue);
      expect(refreshes, 1);

      // No further ticks and no repeated refresh once already at zero.
      now = now.add(const Duration(seconds: 30));
      await tester.pump(const Duration(seconds: 5));
      await tester.pump();
      expect(refreshes, 1);

      // Settles only because the periodic timer was cancelled at zero.
      await tester.pumpAndSettle();
    });

    testWidgets('uses the context-specific zero label when provided', (
      tester,
    ) async {
      var now = DateTime(2026, 1, 1, 12);
      late AuctionCountdownSnapshot snapshot;
      final target = now.add(const Duration(seconds: 2));

      await tester.pumpWidget(
        Directionality(
          textDirection: TextDirection.ltr,
          child: AuctionCountdown(
            target: target,
            label: 'Dimulai dalam',
            endedLabel: 'Dimulai',
            now: () => now,
            builder: (context, value) {
              snapshot = value;
              return const SizedBox();
            },
          ),
        ),
      );

      expect(snapshot.label, 'Dimulai dalam');
      expect(snapshot.hasEnded, isFalse);

      now = target;
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();

      expect(snapshot.time, '00:00:00:00');
      expect(snapshot.label, 'Dimulai');
      expect(snapshot.hasEnded, isTrue);
      await tester.pumpAndSettle();
    });

    testWidgets('already elapsed at mount refreshes once, not every tick', (
      tester,
    ) async {
      final now = DateTime(2026, 1, 1, 12);
      var refreshes = 0;
      late AuctionCountdownSnapshot snapshot;

      await tester.pumpWidget(
        _host(
          target: now.subtract(const Duration(seconds: 1)),
          now: () => now,
          onSnapshot: (s) => snapshot = s,
          onReachedZero: () => refreshes++,
        ),
      );
      await tester.pump();

      expect(snapshot.time, '00:00:00:00');
      expect(snapshot.label, 'Berakhir');
      expect(refreshes, 1);

      await tester.pump(const Duration(seconds: 10));
      await tester.pump();
      expect(refreshes, 1);
      await tester.pumpAndSettle();
    });

    testWidgets('dispose cancels the ticker and never refreshes', (
      tester,
    ) async {
      var now = DateTime(2026, 1, 1, 12);
      var refreshes = 0;

      await tester.pumpWidget(
        _host(
          target: now.add(const Duration(seconds: 1)),
          now: () => now,
          onSnapshot: (_) {},
          onReachedZero: () => refreshes++,
        ),
      );

      await tester.pumpWidget(const SizedBox());
      now = now.add(const Duration(seconds: 10));
      await tester.pump(const Duration(seconds: 5));

      expect(refreshes, 0);
    });

    testWidgets('a new target starts a new cycle and resumes ticking', (
      tester,
    ) async {
      var now = DateTime(2026, 1, 1, 12);
      var refreshes = 0;
      late AuctionCountdownSnapshot snapshot;

      Widget host(DateTime target) => _host(
        target: target,
        now: () => now,
        onSnapshot: (s) => snapshot = s,
        onReachedZero: () => refreshes++,
      );

      await tester.pumpWidget(host(now.add(const Duration(seconds: 1))));
      now = now.add(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();
      expect(refreshes, 1);
      expect(snapshot.hasEnded, isTrue);

      // Anti-snipe extension style: a later target arrives after zero.
      await tester.pumpWidget(host(now.add(const Duration(seconds: 5))));
      expect(snapshot.time, '00:00:00:05');
      expect(snapshot.hasEnded, isFalse);

      now = now.add(const Duration(seconds: 1));
      await tester.pump(const Duration(seconds: 1));
      expect(snapshot.time, '00:00:00:04');

      // The second cycle fires its own single refresh at zero.
      now = now.add(const Duration(seconds: 4));
      await tester.pump(const Duration(seconds: 1));
      await tester.pump();
      expect(refreshes, 2);
      await tester.pumpAndSettle();
    });
  });
}

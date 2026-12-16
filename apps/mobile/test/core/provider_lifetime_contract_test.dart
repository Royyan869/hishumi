// S3 — provider lifetime contract.
//
// Locks the ONE rule that the responsiveness convergence established:
//
//   A per-entity read (autoDispose family) must release its entry when the
//   last listener leaves. It must NEVER be made immortal by an unconditional
//   `ref.keepAlive()` that nobody closes.
//
// Why this matters (the proven S3 root cause): with `autoDispose.family` and
// no `KeepAliveLink.close()`, one `ref.keepAlive()` call per build makes every
// visited key immortal for the app session. Browsing N detail pages therefore
// retained N payloads + N provider elements forever — monotonic memory and GC
// growth, felt as "the app gets heavier the longer I use it" and "loading keeps
// going".
//
// This test is a BEHAVIOURAL proof of the lifetime rule, plus a source lock
// that the obsolete pattern cannot return to these providers.

import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

/// Mirrors the CORRECT shape now used by forSaleDetailProvider /
/// auctionDetailProvider / the follow stream providers.
final _owned = FutureProvider.autoDispose.family<String, String>((
  ref,
  id,
) async {
  ref.onDispose(() => disposed.add(id));
  return 'payload-$id';
});

/// Mirrors the PURGED shape: autoDispose + unconditional keepAlive, never closed.
final _leaky = FutureProvider.autoDispose.family<String, String>((
  ref,
  id,
) async {
  ref.keepAlive();
  ref.onDispose(() => disposed.add(id));
  return 'payload-$id';
});

final disposed = <String>[];

Future<int> _visitAndLeave(ProviderContainer c, int count) async {
  for (var i = 0; i < count; i++) {
    final key = 'item-$i';
    final sub = c.listen(_owned(key), (_, _) {});
    await c.read(_owned(key).future);
    sub.close();
  }
  await pumpEventQueue();
  return disposed.length;
}

void main() {
  group('S3 — per-entity provider lifetime', () {
    test('a visited entity is RELEASED once its listener leaves', () async {
      disposed.clear();
      final container = ProviderContainer();
      addTearDown(container.dispose);

      const visited = 25;
      final released = await _visitAndLeave(container, visited);

      expect(
        released,
        visited,
        reason: 'every visited key must be disposed after the screen leaves',
      );
    });

    test('the purged pattern would retain every visited key (negative proof)',
        () async {
      disposed.clear();
      final container = ProviderContainer();
      addTearDown(container.dispose);

      for (var i = 0; i < 10; i++) {
        final sub = container.listen(_leaky('k-$i'), (_, _) {});
        await container.read(_leaky('k-$i').future);
        sub.close();
      }
      await pumpEventQueue();

      // This is exactly the leak that was removed from production.
      expect(
        disposed,
        isEmpty,
        reason: 'unconditional keepAlive() with no close() is immortal',
      );
    });

    test('an awaited `.future` read still resolves without a listener', () async {
      disposed.clear();
      final container = ProviderContainer();
      addTearDown(container.dispose);

      // Imperative consumers (checkout / shipping quote) read `.future`
      // without watching — removing keepAlive must not break them.
      final value = await container.read(_owned('one-shot').future);
      expect(value, 'payload-one-shot');
    });
  });

  group('S3 — source lock: the obsolete pattern cannot return', () {
    String read(String path) => File(path).readAsStringSync();

    test('commerce detail providers do not call ref.keepAlive()', () {
      final forSale = read(
        'lib/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart',
      );
      final auction = read(
        'lib/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart',
      );

      // Doc comments are allowed to name the removed pattern; executable code
      // is not. Strip comment lines before asserting.
      String codeOnly(String src) => src
          .split('\n')
          .where((l) {
            final t = l.trimLeft();
            return !t.startsWith('///') && !t.startsWith('//');
          })
          .join('\n');

      expect(codeOnly(forSale), isNot(contains('ref.keepAlive()')));
      expect(codeOnly(auction), isNot(contains('ref.keepAlive()')));
    });

    test('follow stream providers do not call ref.keepAlive()', () {
      final source = read(
        'lib/domains/social/follow/presentation/providers/follow_stream_provider.dart',
      );
      final code = source
          .split('\n')
          .where((l) {
            final t = l.trimLeft();
            return !t.startsWith('///') && !t.startsWith('//');
          })
          .join('\n');

      expect(code, isNot(contains('ref.keepAlive()')));
    });

    test('the detail providers stay autoDispose', () {
      final forSale = read(
        'lib/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart',
      );
      final auction = read(
        'lib/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart',
      );

      expect(
        forSale,
        contains('final forSaleDetailProvider = FutureProvider.autoDispose'),
      );
      expect(
        auction,
        contains('final auctionDetailProvider = FutureProvider.autoDispose'),
      );
      expect(
        auction,
        contains('final auctionBidsProvider = FutureProvider.autoDispose'),
      );
    });
  });
}

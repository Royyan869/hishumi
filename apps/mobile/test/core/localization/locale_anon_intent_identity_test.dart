import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:hishumi/core/core.dart';

// T3.1.1 — anonymous locale intent identity.
//
// The guest code alone is not an intent identity: the same guest may choose
// the same language twice. These tests prove the store distinguishes those
// writes and that conditional consumption cannot delete a newer intent.

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('LocalePendingStore anonymous intent identity', () {
    test('legacy raw code migrates without losing the intent', () async {
      SharedPreferences.setMockInitialValues({kAnonLocalePreferenceKey: 'en'});
      final store = LocalePendingStore();

      final first = await store.readAnonymousIntent();
      expect(first, isNotNull);
      expect(first!.code, 'en');
      expect(first.intentId, isNotEmpty);
      expect(await store.readAnonymous(), 'en');

      // The minted identity is durable, not regenerated on every read.
      final second = await store.readAnonymousIntent();
      expect(second, first);
    });

    test('a newer write with the same code has a different identity', () async {
      SharedPreferences.setMockInitialValues({});
      final store = LocalePendingStore();

      await store.saveAnonymous('en');
      final oldIntent = await store.readAnonymousIntent();
      expect(oldIntent, isNotNull);

      await store.saveAnonymous('en');
      final fresh = await store.readAnonymousIntent();
      expect(fresh, isNotNull);
      expect(fresh!.code, 'en');
      expect(fresh.intentId, isNot(oldIntent!.intentId));

      // Conditional consume with the old identity must not delete the newer
      // intent, even though the language code is identical.
      expect(await store.consumeAnonymousIfIntent(oldIntent), isFalse);
      expect(await store.readAnonymousIntent(), fresh);

      expect(await store.consumeAnonymousIfIntent(fresh), isTrue);
      expect(await store.readAnonymous(), isNull);
    });

    test(
      'conditional consume with an old identity never deletes a changed intent',
      () async {
        SharedPreferences.setMockInitialValues({});
        final store = LocalePendingStore();

        await store.saveAnonymous('en');
        final oldIntent = await store.readAnonymousIntent();
        await store.saveAnonymous('id');
        final fresh = await store.readAnonymousIntent();

        expect(await store.consumeAnonymousIfIntent(oldIntent!), isFalse);
        expect(await store.readAnonymous(), 'id');
        expect(await store.readAnonymousIntent(), fresh);
      },
    );

    test(
      'legacy payload without identity is never consumed conditionally',
      () async {
        SharedPreferences.setMockInitialValues({
          kAnonLocalePreferenceKey: 'en',
        });
        final store = LocalePendingStore();

        expect(
          await store.consumeAnonymousIfIntent((
            code: 'en',
            intentId: 'legacy-without-identity',
          )),
          isFalse,
        );
        expect(await store.readAnonymous(), 'en');
      },
    );

    test(
      'concurrent writes stay serialized and preserve the newest identity',
      () async {
        SharedPreferences.setMockInitialValues({});
        final store = LocalePendingStore();

        await store.saveAnonymous('en');
        final oldIntent = await store.readAnonymousIntent();

        await Future.wait([
          store.saveAnonymous('id'),
          store.saveAnonymous('en'),
        ]);

        expect(await store.consumeAnonymousIfIntent(oldIntent!), isFalse);

        final current = await store.readAnonymousIntent();
        expect(current, isNotNull);
        expect(current!.code, isIn(['id', 'en']));
        expect(current.intentId, isNot(oldIntent.intentId));
        expect(await store.consumeAnonymousIfIntent(current), isTrue);
        expect(await store.readAnonymous(), isNull);
      },
    );
  });

  group('LocalePendingStore pending intent identity', () {
    test('legacy pending map migrates without losing the value', () async {
      SharedPreferences.setMockInitialValues({
        kPendingLocaleMapKey: jsonEncode({'u-A': 'en'}),
      });
      final store = LocalePendingStore();

      final first = await store.readPendingIntent('u-A');
      expect(first, isNotNull);
      expect(first!.code, 'en');
      expect(first.intentId, isNotEmpty);
      expect(await store.readPending('u-A'), 'en');

      expect(await store.readPendingIntent('u-A'), first);
    });

    test('same-code pending rewrite has a different identity', () async {
      SharedPreferences.setMockInitialValues({});
      final store = LocalePendingStore();

      await store.savePending('u-A', 'en');
      final oldIntent = await store.readPendingIntent('u-A');

      await store.savePending('u-A', 'en');
      final fresh = await store.readPendingIntent('u-A');

      expect(fresh!.code, 'en');
      expect(fresh.intentId, isNot(oldIntent!.intentId));
      expect(await store.clearPendingIfIntent('u-A', oldIntent), isFalse);
      expect(await store.readPendingIntent('u-A'), fresh);
      expect(await store.clearPendingIfIntent('u-A', fresh), isTrue);
      expect(await store.readPending('u-A'), isNull);
    });

    test('pending clear only affects the owning account', () async {
      SharedPreferences.setMockInitialValues({});
      final store = LocalePendingStore();
      await store.savePending('u-A', 'en');
      await store.savePending('u-B', 'id');
      final a = await store.readPendingIntent('u-A');
      final b = await store.readPendingIntent('u-B');

      expect(await store.clearPendingIfIntent('u-A', b!), isFalse);
      expect(await store.readPending('u-A'), 'en');
      expect(await store.readPendingIntent('u-B'), b);
      expect(await store.clearPendingIfIntent('u-A', a!), isTrue);
      expect(await store.readPending('u-A'), isNull);
      expect(await store.readPending('u-B'), 'id');
    });
  });
}

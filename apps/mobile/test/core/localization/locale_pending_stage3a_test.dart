import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:hishumi/core/src/localization/locale_pending_store.dart';
import 'package:hishumi/core/src/localization/localization_provider.dart';

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues({});
  });

  group('LocalePendingStore anonymous locale', () {
    test('guest en is stored as anon en', () async {
      final store = LocalePendingStore();
      await store.saveAnonymous('en');
      expect(await store.readAnonymous(), 'en');
    });

    test('guest id is stored as anon id', () async {
      final store = LocalePendingStore();
      await store.saveAnonymous('id');
      expect(await store.readAnonymous(), 'id');
    });

    test('invalid anon code is ignored', () async {
      final store = LocalePendingStore();
      await store.saveAnonymous('fr');
      expect(await store.readAnonymous(), isNull);
    });

    test('anonymous intent can be consumed exactly once', () async {
      final store = LocalePendingStore();
      await store.saveAnonymous('en');

      expect(await store.consumeAnonymous(), 'en');
      expect(await store.readAnonymous(), isNull,
          reason: 'consumed anon must be gone');
      expect(await store.consumeAnonymous(), isNull,
          reason: 'second consume yields nothing: no leak to a second account');
    });

    test('consume on empty store yields null', () async {
      expect(await LocalePendingStore().consumeAnonymous(), isNull);
    });
  });

  group('LocalePendingStore per-account pending', () {
    test('user A pending en is visible only to A', () async {
      final store = LocalePendingStore();
      await store.savePending('user-A', 'en');

      expect(await store.readPending('user-A'), 'en');
      expect(await store.readPending('user-B'), isNull,
          reason: 'B must never read A intent');
    });

    test('logout does not delete pending entries', () async {
      final store = LocalePendingStore();
      await store.savePending('user-A', 'en');

      // Logout performs no pending deletion by design: a fresh store
      // instance (new session, same device) still observes A's intent.
      final afterLogout = LocalePendingStore();
      expect(await afterLogout.readPending('user-A'), 'en');
      expect(await afterLogout.readPending('user-B'), isNull);
    });

    test('invalid pending code is ignored', () async {
      final store = LocalePendingStore();
      await store.savePending('user-A', 'xx');
      expect(await store.readPending('user-A'), isNull);
      await store.savePending('', 'en');
      expect(await store.readPending(''), isNull);
    });

    test('concurrent writes never drop another account entry', () async {
      final store = LocalePendingStore();
      await Future.wait([
        for (var i = 0; i < 20; i++) store.savePending('user-A', i.isEven ? 'en' : 'id'),
        for (var i = 0; i < 20; i++) store.savePending('user-B', i.isEven ? 'id' : 'en'),
      ]);

      final a = await store.readPending('user-A');
      final b = await store.readPending('user-B');
      expect(a, isIn(['id', 'en']),
          reason: 'A entry must survive the interleave with a canonical value');
      expect(b, isIn(['id', 'en']),
          reason: 'B entry must survive the interleave with a canonical value');
    });

    test('corrupt map payload fails closed without bricking reads', () async {
      SharedPreferences.setMockInitialValues({
        kPendingLocaleMapKey: 'not-json{{{',
      });
      final store = LocalePendingStore();
      expect(await store.readPending('user-A'), isNull);

      // Store recovers: later writes work normally.
      await store.savePending('user-A', 'id');
      expect(await store.readPending('user-A'), 'id');
    });

    test('corrupt anon payload reads as absent', () async {
      SharedPreferences.setMockInitialValues({
        kAnonLocalePreferenceKey: 'zz',
      });
      expect(await LocalePendingStore().readAnonymous(), isNull);
    });

    test('clearPending removes only the owning account', () async {
      final store = LocalePendingStore();
      await store.savePending('user-A', 'en');
      await store.savePending('user-B', 'id');

      await store.clearPending('user-A');
      expect(await store.readPending('user-A'), isNull);
      expect(await store.readPending('user-B'), 'id');
    });
  });

  group('LocalizationController.setExplicitLocale', () {
    test('guest explicit change stores anon + active locale', () async {
      final container = ProviderContainer();
      addTearDown(container.dispose);

      await container
          .read(localizationControllerProvider.notifier)
          .setExplicitLocale(const Locale('en'));

      expect(container.read(localizationControllerProvider).languageCode, 'en');
      final prefs = await SharedPreferences.getInstance();
      expect(prefs.getString(kLocalePreferenceKey), 'en');
      expect(await LocalePendingStore().readAnonymous(), 'en');
      expect(await LocalePendingStore().readPending('user-A'), isNull);
    });

    test('authenticated explicit change stores pending + active locale', () async {
      final container = ProviderContainer();
      addTearDown(container.dispose);

      await container
          .read(localizationControllerProvider.notifier)
          .setExplicitLocale(const Locale('en'), userId: 'user-A');

      expect(container.read(localizationControllerProvider).languageCode, 'en');
      final prefs = await SharedPreferences.getInstance();
      expect(prefs.getString(kLocalePreferenceKey), 'en');
      expect(await LocalePendingStore().readPending('user-A'), 'en');
      expect(await LocalePendingStore().readAnonymous(), isNull,
          reason: 'authenticated change must not write the anon slot');
      expect(await LocalePendingStore().readPending('user-B'), isNull);
    });

    test('unsupported locale is ignored entirely', () async {
      final container = ProviderContainer();
      addTearDown(container.dispose);

      await container
          .read(localizationControllerProvider.notifier)
          .setExplicitLocale(const Locale('fr'), userId: 'user-A');

      expect(await LocalePendingStore().readPending('user-A'), isNull);
      expect(await LocalePendingStore().readAnonymous(), isNull);
      final prefs = await SharedPreferences.getInstance();
      expect(prefs.getString(kLocalePreferenceKey), isNull);
    });
  });
}

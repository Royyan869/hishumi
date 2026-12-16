import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';
import 'package:hishumi/domains/user/preference/saved_item/screens/saved_item_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

AuthUser _authUser({required String id}) {
  final now = DateTime.utc(2026, 8, 2);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: id,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    lifecycle: ContentLifecycle.active,
  );
}

SavedItemModel _forSaleItem({required String id}) {
  return SavedItemModel(
    id: '$id-saved',
    userId: 'buyer-1',
    targetType: TargetType.forSale,
    targetId: id,
    intentType: IntentType.bookmark,
    sellerId: 'seller-1',
    createdAt: DateTime.utc(2026, 8, 2),
    forSaleTitle: 'Saved ForSale',
    forSalePrice: 1250000,
  );
}

/// Controllable fake: scriptable remove outcomes + call ledger.
/// `failQueue` decides per-call success/failure in order; when empty,
/// [failOnRemove] applies. [blocker] holds every call open when set, to
/// simulate an in-flight request for double-submit tests.
class _RetryFakeRepository extends SavedItemRepository {
  _RetryFakeRepository({List<SavedItemModel>? initialItems})
      : super(apiClient: ApiClient(baseUrl: 'http://localhost')) {
    _items.addAll(initialItems ?? const []);
  }

  final List<SavedItemModel> _items = <SavedItemModel>[];
  final List<String> removeTargets = <String>[];
  final List<String> removeTypes = <String>[];
  final List<bool> failQueue = <bool>[];
  bool failOnRemove = false;
  Completer<Result<void>>? blocker;
  int get removeCalls => removeTargets.length;

  @override
  Future<Result<List<SavedItemModel>>> getSavedItems({String? type}) async {
    return Result.success(List<SavedItemModel>.unmodifiable(_items));
  }

  @override
  Future<Result<void>> removeSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    removeTargets.add(targetId);
    removeTypes.add(targetType);
    final blocker = this.blocker;
    if (blocker != null) return blocker.future;
    final shouldFail =
        failQueue.isNotEmpty ? failQueue.removeAt(0) : failOnRemove;
    if (shouldFail) return Result.error('remove failed');
    _items.removeWhere((item) => item.targetId == targetId);
    return Result.success(null);
  }

  @override
  Future<Result<int>> getSavedItemsCount({String? type}) async =>
      Result.success(_items.length);
}

Widget _wrap({
  required SavedItemRepository repository,
  required String userId,
}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(
        () => _FakeAuthController(
          AuthState.authenticated(_authUser(id: userId), emailVerified: true),
        ),
      ),
      savedItemRepositoryProvider.overrideWithValue(repository),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: const Scaffold(body: SavedItemScreen()),
    ),
  );
}

Future<void> _confirmRemove(WidgetTester tester) async {
  await tester.tap(find.byIcon(Icons.bookmark_remove));
  await tester.pumpAndSettle();
  await tester.tap(find.text('Hapus'));
  await tester.pumpAndSettle();
}

void main() {
  group('SavedItemScreen remove retry (snackbar action)', () {
    testWidgets('remove failure preserves item + shows retry action',
        (tester) async {
      final repository = _RetryFakeRepository(
        initialItems: [_forSaleItem(id: 'fs-keep')],
      )..failOnRemove = true;

      await tester.pumpWidget(_wrap(repository: repository, userId: 'buyer-1'));
      await tester.pumpAndSettle();

      await _confirmRemove(tester);

      // 1. item preserved (no optimistic removal)
      expect(repository.removeCalls, 1);
      expect(find.text('Saved ForSale'), findsOneWidget);
      // 2. snackbar feedback + explicit retry action
      expect(find.text('Gagal menghapus dari disimpan'), findsOneWidget);
      expect(find.text('Coba Lagi'), findsOneWidget);
    });

    testWidgets('retry repeats remove on the same target and succeeds',
        (tester) async {
      final repository = _RetryFakeRepository(
        initialItems: [_forSaleItem(id: 'fs-retry')],
      )
        ..failQueue.addAll([true, false]);

      await tester.pumpWidget(_wrap(repository: repository, userId: 'buyer-1'));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);

      expect(find.text('Coba Lagi'), findsOneWidget);

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      // 3. same target retried; success converges list to empty
      expect(repository.removeCalls, 2);
      expect(repository.removeTargets, ['fs-retry', 'fs-retry']);
      expect(repository.removeTypes, ['for_sale', 'for_sale']);
      expect(find.text('Saved ForSale'), findsNothing);
      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      // 7. count follows backend
      expect((await repository.getSavedItemsCount()).data, 0);
    });

    testWidgets('retry failure re-shows feedback with retry', (tester) async {
      final repository = _RetryFakeRepository(
        initialItems: [_forSaleItem(id: 'fs-refail')],
      )..failOnRemove = true;

      await tester.pumpWidget(_wrap(repository: repository, userId: 'buyer-1'));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);
      expect(repository.removeCalls, 1);

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      // 4. second failure is actionable again; item still present
      expect(repository.removeCalls, 2);
      expect(find.text('Saved ForSale'), findsOneWidget);
      expect(find.text('Gagal menghapus dari disimpan'), findsOneWidget);
      expect(find.text('Coba Lagi'), findsOneWidget);
    });

    testWidgets('double-tap retry does not send parallel requests',
        (tester) async {
      final repository = _RetryFakeRepository(
        initialItems: [_forSaleItem(id: 'fs-double')],
      )..failQueue.add(true);
      // After the first (fast) failure, the retry request blocks.
      final blocker = Completer<Result<void>>();
      var firstDone = false;

      await tester.pumpWidget(_wrap(repository: repository, userId: 'buyer-1'));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);
      expect(find.text('Coba Lagi'), findsOneWidget);

      repository.blocker = blocker;
      // 5. two rapid retry taps while the retry is in flight
      await tester.tap(find.text('Coba Lagi'));
      await tester.pump();
      await tester.tap(find.text('Coba Lagi'));
      await tester.pump();
      expect(repository.removeCalls, 2);

      firstDone = true;
      blocker.complete(Result.error('remove failed'));
      await tester.pumpAndSettle();

      expect(firstDone, isTrue);
      expect(repository.removeCalls, 2);
      expect(find.text('Coba Lagi'), findsOneWidget);
    });

    testWidgets('trailing button cannot start a second request in-flight',
        (tester) async {
      final repository = _RetryFakeRepository(
        initialItems: [_forSaleItem(id: 'fs-guard')],
      );
      repository.blocker = Completer<Result<void>>();

      await tester.pumpWidget(_wrap(repository: repository, userId: 'buyer-1'));
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pump();

      expect(repository.removeCalls, 1);
      // 6. row button disabled while its target is being removed
      final button = tester.widget<IconButton>(
        find.widgetWithIcon(IconButton, Icons.bookmark_remove),
      );
      expect(button.onPressed, isNull);

      repository.blocker!.complete(Result.success(null));
      repository.blocker = null;
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
    });

    testWidgets('dispose during in-flight remove is safe', (tester) async {
      final repository = _RetryFakeRepository(
        initialItems: [_forSaleItem(id: 'fs-dispose')],
      );
      final blocker = Completer<Result<void>>();
      repository.blocker = blocker;

      await tester.pumpWidget(_wrap(repository: repository, userId: 'buyer-1'));
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pump();

      // 8. dispose the screen while the DELETE is still in flight.
      await tester.pumpWidget(const MaterialApp(home: Scaffold()));
      blocker.complete(Result.error('remove failed'));
      await tester.pumpAndSettle();

      expect(tester.takeException(), isNull);
      expect(repository.removeCalls, 1);
    });
  });
}

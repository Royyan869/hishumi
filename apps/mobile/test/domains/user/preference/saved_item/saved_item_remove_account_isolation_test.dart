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

class _SwitchableAuth extends AuthController {
  _SwitchableAuth(this._current);

  AuthState _current;

  @override
  AuthState build() => _current;

  void switchTo(AuthState next) {
    _current = next;
    state = next;
  }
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

AuthState _authenticated(String id) =>
    AuthState.authenticated(_authUser(id: id), emailVerified: true);

SavedItemModel _forSaleItem({
  required String ownerId,
  required String targetId,
  String title = 'Saved ForSale',
}) {
  return SavedItemModel(
    id: '$targetId-saved',
    userId: ownerId,
    targetType: TargetType.forSale,
    targetId: targetId,
    intentType: IntentType.bookmark,
    sellerId: 'seller-1',
    createdAt: DateTime.utc(2026, 8, 2),
    forSaleTitle: title,
    forSalePrice: 1250000,
  );
}

/// Backend-scoped fake: items live per user, and [activeUser] mirrors the
/// JWT identity the backend would see. The test keeps [activeUser] in sync
/// with the auth switch, exactly as a token rotation would.
class _ScopedFakeRepository extends SavedItemRepository {
  _ScopedFakeRepository() : super(apiClient: ApiClient(baseUrl: 'http://localhost'));

  final Map<String, List<SavedItemModel>> itemsByUser = <String, List<SavedItemModel>>{};
  String activeUser = 'buyer-a';

  /// (requestingUser, targetType, targetId) ledger in call order.
  final List<(String, String, String)> removeLedger = [];
  final List<bool> failQueue = [];
  bool failOnRemove = false;

  /// Per-call gate queue: each remove enqueues a completer the test owns,
  /// so A and B in-flight requests can be completed independently.
  final List<Completer<Result<void>>> pending = [];
  bool usePendingGates = false;

  int loadCalls = 0;
  int get removeCalls => removeLedger.length;

  @override
  Future<Result<List<SavedItemModel>>> getSavedItems({String? type}) async {
    loadCalls++;
    if (activeUser.isEmpty) return Result.error('unauthorized');
    return Result.success(
      List<SavedItemModel>.unmodifiable(itemsByUser[activeUser] ?? const []),
    );
  }

  @override
  Future<Result<void>> removeSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    // The requesting identity is pinned at call time, mirroring how the
    // backend scopes the mutation to the JWT sender — never to whoever is
    // active when the response lands.
    final requester = activeUser;
    removeLedger.add((requester, targetType, targetId));
    if (usePendingGates) {
      final gate = Completer<Result<void>>();
      pending.add(gate);
      final outcome = await gate.future;
      if (outcome.isSuccess) {
        itemsByUser[requester]?.removeWhere(
          (item) => item.targetId == targetId,
        );
      }
      return outcome;
    }
    final shouldFail =
        failQueue.isNotEmpty ? failQueue.removeAt(0) : failOnRemove;
    if (shouldFail) return Result.error('remove failed');
    itemsByUser[requester]?.removeWhere((item) => item.targetId == targetId);
    return Result.success(null);
  }

  @override
  Future<Result<int>> getSavedItemsCount({String? type}) async {
    if (activeUser.isEmpty) return Result.error('unauthorized');
    return Result.success(itemsByUser[activeUser]?.length ?? 0);
  }
}

Widget _wrap({
  required _ScopedFakeRepository repository,
  required _SwitchableAuth auth,
}) {
  return ProviderScope(
    overrides: [
      authControllerProvider.overrideWith(() => auth),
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
  group('SavedItemScreen remove account isolation', () {
    testWidgets(
        '1. retry after account switch sends no second DELETE (stale '
        'callback neutralized)', (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-a1')]
        ..itemsByUser['buyer-b'] = [_forSaleItem(ownerId: 'buyer-b', targetId: 'fs-b1')]
        ..failOnRemove = true;
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);
      expect(repository.removeCalls, 1);
      expect(find.text('Coba Lagi'), findsOneWidget);

      // Switch WITHOUT pumping: the stale snackbar is still visible, so the
      // old retry callback can still be tapped — it must refuse to send.
      repository.activeUser = 'buyer-b';
      auth.switchTo(_authenticated('buyer-b'));

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      expect(repository.removeLedger.single.$1, 'buyer-a');
      // B's list is intact and the stale retry surface is gone.
      expect(find.text('Coba Lagi'), findsNothing);
      expect(find.text('Gagal menghapus dari disimpan'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('2. A retry does not delete B item for the same target',
        (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-shared')]
        ..itemsByUser['buyer-b'] = [_forSaleItem(ownerId: 'buyer-b', targetId: 'fs-shared')]
        ..failOnRemove = true;
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);
      expect(find.text('Coba Lagi'), findsOneWidget);

      repository.activeUser = 'buyer-b';
      auth.switchTo(_authenticated('buyer-b'));

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      // B's row for the shared target survives.
      expect(repository.itemsByUser['buyer-b'], hasLength(1));
      expect(find.text('Saved ForSale'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('3. in-flight request keeps owner A across account switch',
        (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-a1')]
        ..itemsByUser['buyer-b'] = [_forSaleItem(ownerId: 'buyer-b', targetId: 'fs-b1')]
        ..usePendingGates = true;
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();
      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pump();
      expect(repository.removeCalls, 1);
      expect(repository.pending, hasLength(1));

      // Switch mid-flight; the sent request is never cancelled and still
      // belongs to A.
      repository.activeUser = 'buyer-b';
      auth.switchTo(_authenticated('buyer-b'));
      await tester.pumpAndSettle();

      repository.pending.single.complete(Result.success(null));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      expect(repository.removeLedger.single.$1, 'buyer-a');
      expect(repository.itemsByUser['buyer-a'], isEmpty);
      expect(repository.itemsByUser['buyer-b'], hasLength(1));
      expect(tester.takeException(), isNull);
    });

    testWidgets('4+5. A completion after switch invalidates only A and '
        'shows no snackbar on B', (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-a1')]
        ..itemsByUser['buyer-b'] = [_forSaleItem(ownerId: 'buyer-b', targetId: 'fs-b1')]
        ..usePendingGates = true;
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();
      final loadsAfterFirstPaint = repository.loadCalls;

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pump();

      repository.activeUser = 'buyer-b';
      auth.switchTo(_authenticated('buyer-b'));
      await tester.pumpAndSettle();
      final loadsAfterSwitch = repository.loadCalls;
      // Switch evaluated B's provider exactly once.
      expect(loadsAfterSwitch, loadsAfterFirstPaint + 1);

      repository.pending.single.complete(Result.error('remove failed'));
      await tester.pumpAndSettle();

      // B's watched provider was never invalidated by A's completion: no
      // refetch while B is on screen (unwatched A's invalidation refreshes
      // lazily — proven by the switch-back below).
      expect(repository.loadCalls, loadsAfterSwitch);
      // 5. A's failure surface never appears on B's screen.
      expect(find.text('Gagal menghapus dari disimpan'), findsNothing);
      expect(find.text('Coba Lagi'), findsNothing);
      expect(find.text('Saved ForSale'), findsOneWidget);

      // 4. Only A's provider was invalidated: switching back to A refetches
      // A's (failed, item still present) while B needed no refetch above.
      repository.activeUser = 'buyer-a';
      auth.switchTo(_authenticated('buyer-a'));
      await tester.pumpAndSettle();
      expect(repository.loadCalls, loadsAfterSwitch + 1);
      expect(find.text('Saved ForSale'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('6. logout before retry sends no unauthenticated DELETE',
        (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-a1')]
        ..failOnRemove = true;
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);
      expect(find.text('Coba Lagi'), findsOneWidget);

      repository.activeUser = '';
      auth.switchTo(const AuthState.unauthenticated());

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      expect(tester.takeException(), isNull);
    });

    testWidgets('7. dialog open across account switch cannot mutate as B',
        (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-a1')]
        ..itemsByUser['buyer-b'] = [_forSaleItem(ownerId: 'buyer-b', targetId: 'fs-b1')];
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      expect(find.text('Hapus dari Tersimpan?'), findsOneWidget);
      expect(repository.removeCalls, 0);

      // Account changes while the stale dialog is still open.
      repository.activeUser = 'buyer-b';
      auth.switchTo(_authenticated('buyer-b'));
      await tester.pumpAndSettle();

      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 0);
      expect(repository.itemsByUser['buyer-a'], hasLength(1));
      expect(repository.itemsByUser['buyer-b'], hasLength(1));
      expect(tester.takeException(), isNull);
    });

    testWidgets('8+9. same-target ops across accounts do not block each '
        'other and complete independently', (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-shared')]
        ..itemsByUser['buyer-b'] = [_forSaleItem(ownerId: 'buyer-b', targetId: 'fs-shared')]
        ..usePendingGates = true;
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();

      // A starts a remove and it stays in flight.
      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pump();
      expect(repository.removeCalls, 1);

      // Switch: B's row for the same target must NOT be disabled by A's key.
      repository.activeUser = 'buyer-b';
      auth.switchTo(_authenticated('buyer-b'));
      await tester.pumpAndSettle();

      final removeButton = tester.widget<IconButton>(
        find.widgetWithIcon(IconButton, Icons.bookmark_remove),
      );
      expect(removeButton.onPressed, isNotNull);

      // B starts its own remove for the same target.
      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pump();
      expect(repository.removeCalls, 2);
      expect(repository.removeLedger[1].$1, 'buyer-b');

      // 9. Completing A clears only A's guard: B's row stays disabled.
      repository.pending[0].complete(Result.error('remove failed'));
      await tester.pumpAndSettle();

      final stillRemoving = tester.widget<IconButton>(
        find.widgetWithIcon(IconButton, Icons.bookmark_remove),
      );
      expect(stillRemoving.onPressed, isNull);
      expect(repository.itemsByUser['buyer-b'], hasLength(1));

      repository.pending[1].complete(Result.success(null));
      await tester.pumpAndSettle();
      expect(repository.itemsByUser['buyer-b'], isEmpty);
      expect(tester.takeException(), isNull);
    });

    testWidgets('10. same-account retry still works end to end',
        (tester) async {
      final repository = _ScopedFakeRepository()
        ..itemsByUser['buyer-a'] = [_forSaleItem(ownerId: 'buyer-a', targetId: 'fs-a1')]
        ..failQueue.addAll([true, false]);
      final auth = _SwitchableAuth(_authenticated('buyer-a'));

      await tester.pumpWidget(_wrap(repository: repository, auth: auth));
      await tester.pumpAndSettle();
      await _confirmRemove(tester);
      expect(find.text('Coba Lagi'), findsOneWidget);

      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 2);
      expect(repository.removeLedger.every((e) => e.$1 == 'buyer-a'), isTrue);
      expect(find.text('Saved ForSale'), findsNothing);
      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  });
}

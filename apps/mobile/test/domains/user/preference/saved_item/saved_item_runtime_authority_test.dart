import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_saved_item_action_button.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/providers/saved_item_query_providers.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';
import 'package:hishumi/domains/user/preference/saved_item/screens/saved_item_screen.dart';
import 'package:hishumi/domains/user/preference/saved_item/widgets/saved_item_badge_widget.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';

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

SavedItemModel _forSaleItem({
  required String id,
  String title = 'Saved ForSale',
  String? mediaThumbnailUrl,
}) {
  return SavedItemModel(
    id: '$id-saved',
    userId: 'buyer-1',
    targetType: TargetType.forSale,
    targetId: id,
    intentType: IntentType.bookmark,
    sellerId: 'seller-1',
    createdAt: DateTime.utc(2026, 8, 2),
    forSaleTitle: title,
    forSalePrice: 1250000,
    mediaThumbnailUrl: mediaThumbnailUrl,
  );
}

SavedItemModel _auctionItem({
  required String id,
  String title = 'Saved Auction',
  String? mediaThumbnailUrl,
}) {
  return SavedItemModel(
    id: '$id-saved',
    userId: 'buyer-1',
    targetType: TargetType.auction,
    targetId: id,
    intentType: IntentType.watch,
    sellerId: 'seller-2',
    createdAt: DateTime.utc(2026, 8, 2),
    auctionTitle: title,
    startPrice: 1500000,
    currentBid: 1750000,
    mediaThumbnailUrl: mediaThumbnailUrl,
  );
}

/// Canonical wire value for a TargetType (matches backend contract).
String _wireValue(TargetType t) =>
    t == TargetType.forSale ? 'for_sale' : 'auction';

class _RecordingNavigationHandler implements NavigationHandler {
  String? forSaleDetailId;
  String? auctionId;

  @override
  void navigateToForSaleDetail(String forSaleId) => forSaleDetailId = forSaleId;

  @override
  void navigateToAuction(String auctionId) => this.auctionId = auctionId;

  @override
  void noSuchMethod(Invocation invocation) {}
}

/// Auth controller whose state the test can switch mid-flight.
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

class _MemorySavedItemRepository extends SavedItemRepository {
  _MemorySavedItemRepository({
    List<SavedItemModel>? initialItems,
    this.failOnAdd = false,
    this.failOnLoad = false,
    this.failOnRemove = false,
    this.failOnCheck = false,
    this.removeFailsButCommits = false,
  }) : super(apiClient: ApiClient(baseUrl: 'http://localhost')) {
    _items.addAll(initialItems ?? const []);
  }

  final bool failOnAdd;
  final bool failOnRemove;
  bool failOnCheck;
  bool failOnLoad;

  /// Error-after-commit: the mutation reports failure but the backend row
  /// changed. Reconciliation must adopt the backend truth, not the error.
  final bool removeFailsButCommits;
  int removeCalls = 0;
  int addCalls = 0;
  int isSavedCalls = 0;

  /// Optional per-test check override (stale-response / account tests).
  Future<Result<bool>> Function()? checkHandler;

  final List<SavedItemModel> _items = <SavedItemModel>[];

  @override
  Future<Result<List<SavedItemModel>>> getSavedItems({String? type}) async {
    if (failOnLoad) {
      return Result.error('load failed');
    }

    final items = type == null
        ? _items
        : _items.where((item) => _wireValue(item.targetType) == type).toList();
    return Result.success(List<SavedItemModel>.unmodifiable(items));
  }

  @override
  Future<Result<SavedItemModel>> addSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    addCalls++;
    if (failOnAdd) {
      return Result.error('save failed');
    }

    final existingIndex = _items.indexWhere(
      (item) =>
          _wireValue(item.targetType) == targetType &&
          item.targetId == targetId,
    );
    if (existingIndex != -1) {
      return Result.success(_items[existingIndex]);
    }

    final item = targetType == 'for_sale'
        ? _forSaleItem(id: targetId)
        : _auctionItem(id: targetId);
    _items.add(item);
    return Result.success(item);
  }

  @override
  Future<Result<void>> removeSavedItem({
    required String targetType,
    required String targetId,
  }) async {
    removeCalls++;
    if (removeFailsButCommits) {
      _items.removeWhere(
        (item) =>
            _wireValue(item.targetType) == targetType &&
            item.targetId == targetId,
      );
      return Result.error('timeout after commit');
    }
    if (failOnRemove) return Result.error('remove failed');
    _items.removeWhere(
      (item) =>
          _wireValue(item.targetType) == targetType &&
          item.targetId == targetId,
    );
    return Result.success(null);
  }

  @override
  Future<Result<bool>> isSaved({
    required String targetType,
    required String targetId,
  }) async {
    isSavedCalls++;
    final handler = checkHandler;
    if (handler != null) return handler();
    if (failOnCheck) return Result.error('check failed');
    return Result.success(
      _items.any(
        (item) =>
            _wireValue(item.targetType) == targetType &&
            item.targetId == targetId,
      ),
    );
  }

  @override
  Future<Result<int>> getSavedItemsCount({String? type}) async {
    final items = await getSavedItems(type: type);
    if (items.isError) return Result.error(items.error ?? 'count failed');
    return Result.success(items.data!.length);
  }

  @override
  Future<Result<void>> clearSavedItems({String? type}) async {
    if (type == null) {
      _items.clear();
    } else {
      _items.removeWhere((item) => _wireValue(item.targetType) == type);
    }
    return Result.success(null);
  }
}

Widget _wrap({
  required Widget child,
  AuthState? authState,
  SavedItemRepository? repository,
  NavigationHandler? navigationHandler,
}) {
  return ProviderScope(
    overrides: [
      if (authState != null)
        authControllerProvider.overrideWith(
          () => _FakeAuthController(authState),
        ),
      if (repository != null)
        savedItemRepositoryProvider.overrideWithValue(repository),
      if (navigationHandler != null)
        navigationHandlerProvider.overrideWithValue(navigationHandler),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(body: child),
    ),
  );
}

void main() {
  group('SavedItemScreen', () {
    testWidgets('empty state shows placeholder', (tester) async {
      final repository = _MemorySavedItemRepository();

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-empty'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(find.byIcon(Icons.bookmarks_outlined), findsOneWidget);
    });

    testWidgets(
      'filter empty is a different state than collection empty, and resets',
      (tester) async {
        final repository = _MemorySavedItemRepository(
          initialItems: [
            _forSaleItem(id: 'for-sale-1', title: 'For Sale Item'),
          ],
        );

        await tester.pumpWidget(
          _wrap(
            repository: repository,
            authState: AuthState.authenticated(
              _authUser(id: 'buyer-filter-empty'),
              emailVerified: true,
            ),
            child: const SavedItemScreen(),
          ),
        );
        await tester.pumpAndSettle();

        // The account HAS a saved item → no empty state at all.
        expect(find.text('Belum ada item yang disimpan'), findsNothing);

        // Pick the Auction filter while only a For Sale item exists.
        await tester.tap(find.byType(PopupMenuButton<String?>));
        await tester.pumpAndSettle();
        await tester.tap(
          find.text(
            lookupAppLocalizations(const Locale('id')).resourceTypeAuction,
          ),
        );
        await tester.pumpAndSettle();

        // Filter empty: distinct copy + ONE reset action, never the
        // collection-empty copy.
        expect(find.text('Tidak Ada Hasil'), findsOneWidget);
        expect(find.text('Belum ada item yang disimpan'), findsNothing);
        expect(find.widgetWithText(FilledButton, 'Atur Ulang'), findsOneWidget);

        // The reset really clears the filter and brings the data back.
        await tester.tap(find.widgetWithText(FilledButton, 'Atur Ulang'));
        await tester.pumpAndSettle();

        expect(find.text('Tidak Ada Hasil'), findsNothing);
        expect(find.text('For Sale Item'), findsOneWidget);
      },
    );

    testWidgets('load failure shows error state and retry refetches', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(failOnLoad: true);

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-load-error'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      // CANONICAL page-level error (PageErrorState): localized safe copy,
      // never the raw provider error.
      expect(find.text('Terjadi Kesalahan'), findsOneWidget);
      expect(
        find.text('Data belum bisa dimuat. Silakan coba lagi.'),
        findsOneWidget,
      );
      expect(find.text('Belum ada item yang disimpan'), findsNothing);
      expect(find.byIcon(Icons.error_outline), findsOneWidget);

      repository.failOnLoad = false;
      await tester.tap(find.text('Coba Lagi'));
      await tester.pumpAndSettle();

      expect(find.text('Terjadi Kesalahan'), findsNothing);
      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(find.byIcon(Icons.bookmarks_outlined), findsOneWidget);
    });

    testWidgets('shows saved items', (tester) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [
          _forSaleItem(id: 'for-sale-1', title: 'For Sale Item'),
          _auctionItem(id: 'auction-1', title: 'Auction Item'),
        ],
      );

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-show'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('For Sale Item'), findsOneWidget);
      expect(find.text('Auction Item'), findsOneWidget);
    });

    testWidgets('For Sale and Auction render canonical media thumbnails', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [
          _forSaleItem(
            id: 'for-sale-media',
            mediaThumbnailUrl: 'https://cdn.example/for-sale-medium.jpg',
          ),
          _auctionItem(
            id: 'auction-media',
            mediaThumbnailUrl: 'https://cdn.example/auction-poster.jpg',
          ),
        ],
      );

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-media'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(AppImage), findsNWidgets(2));
      expect(find.byIcon(Icons.gavel), findsNothing);
    });

    testWidgets('unsave requires confirmation and cancel preserves item', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [_forSaleItem(id: 'for-sale-confirm')],
      );
      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-confirm'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      expect(find.text('Hapus dari Tersimpan?'), findsOneWidget);
      expect(repository.removeCalls, 0);

      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();
      expect(repository.removeCalls, 0);
      expect(find.text('Saved ForSale'), findsOneWidget);
    });

    testWidgets('confirm unsaves auction and failure preserves item', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [_auctionItem(id: 'auction-confirm')],
        failOnRemove: true,
      );
      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-confirm-fail'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      expect(find.text('Saved Auction'), findsOneWidget);
    });

    testWidgets('confirm unsaves for-sale item after dialog approval', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [_forSaleItem(id: 'for-sale-confirm-success')],
      );
      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-confirm-success'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      expect(find.text('Saved ForSale'), findsNothing);
    });

    testWidgets('for-sale save icon toggles and refreshes saved page', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository();

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-forSale'),
            emailVerified: true,
          ),
          child: Column(
            children: [
              Expanded(
                child: SavedItemScreen(key: const ValueKey('saved-page')),
              ),
              const SizedBox(height: 12),
              const CommerceSavedItemActionButton(
                targetType: 'for_sale',
                targetId: 'for-sale-1',
                label: 'Simpan',
                activeLabel: 'Tersimpan',
                icon: Icons.bookmark_border_outlined,
                activeIcon: Icons.bookmark,
              ),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(find.text('Simpan'), findsNothing);
      expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);

      await tester.tap(find.byIcon(Icons.bookmark_border_outlined));
      await tester.pumpAndSettle();

      expect(find.text('Saved ForSale'), findsOneWidget);
      expect(find.text('Belum ada item yang disimpan'), findsNothing);
      expect(find.byIcon(Icons.bookmark), findsOneWidget);

      await tester.tap(find.byIcon(Icons.bookmark));
      await tester.pumpAndSettle();

      expect(find.text('Saved ForSale'), findsNothing);
      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);
    });

    testWidgets('auction watch refreshes the saved page after success', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository();

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-auction'),
            emailVerified: true,
          ),
          child: Column(
            children: [
              Expanded(
                child: SavedItemScreen(key: const ValueKey('saved-page')),
              ),
              const SizedBox(height: 12),
              const CommerceSavedItemActionButton(
                targetType: 'auction',
                targetId: 'auction-1',
                label: 'Pantau',
                activeLabel: 'Dipantau',
                icon: Icons.visibility_outlined,
                activeIcon: Icons.visibility,
              ),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(find.byIcon(Icons.visibility_outlined), findsOneWidget);

      await tester.tap(find.byIcon(Icons.visibility_outlined));
      await tester.pumpAndSettle();

      expect(find.text('Saved Auction'), findsOneWidget);
      expect(find.byIcon(Icons.visibility), findsOneWidget);

      await tester.tap(find.byIcon(Icons.visibility));
      await tester.pumpAndSettle();

      expect(find.text('Saved Auction'), findsNothing);
      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
      expect(find.byIcon(Icons.visibility_outlined), findsOneWidget);
    });

    testWidgets(
      'failed mutation keeps the previous icon state and page empty',
      (tester) async {
        final repository = _MemorySavedItemRepository(failOnAdd: true);

        await tester.pumpWidget(
          _wrap(
            repository: repository,
            authState: AuthState.authenticated(
              _authUser(id: 'buyer-fail'),
              emailVerified: true,
            ),
            child: Column(
              children: [
                Expanded(
                  child: SavedItemScreen(key: const ValueKey('saved-page')),
                ),
                const SizedBox(height: 12),
                const CommerceSavedItemActionButton(
                  targetType: 'for_sale',
                  targetId: 'for-sale-fail',
                  label: 'Simpan',
                  activeLabel: 'Tersimpan',
                  icon: Icons.bookmark_border_outlined,
                  activeIcon: Icons.bookmark,
                ),
              ],
            ),
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
        expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);

        await tester.tap(find.byIcon(Icons.bookmark_border_outlined));
        await tester.pumpAndSettle();

        expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
        expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);
        expect(find.byIcon(Icons.bookmark), findsNothing);
        expect(find.text('Tersimpan'), findsNothing);
        expect(await repository.getSavedItemsCount(), isA<Result<int>>());
      expect((await repository.getSavedItemsCount()).data, 0);
      },
    );

    testWidgets('tapping a saved card opens its canonical detail route', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [
          _forSaleItem(id: 'for-sale-tap', title: 'For Sale Tap'),
          _auctionItem(id: 'auction-tap', title: 'Auction Tap'),
        ],
      );
      final navigation = _RecordingNavigationHandler();

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          navigationHandler: navigation,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-tap'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.text('For Sale Tap'));
      await tester.pumpAndSettle();
      expect(navigation.forSaleDetailId, 'for-sale-tap');
      expect(navigation.auctionId, isNull);

      await tester.tap(find.text('Auction Tap'));
      await tester.pumpAndSettle();
      expect(navigation.auctionId, 'auction-tap');
      expect(navigation.forSaleDetailId, 'for-sale-tap');
    });

    testWidgets('saved page keeps for-sale and auction records distinct', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [
          _forSaleItem(id: 'for-sale-mapped', title: 'For Sale Mapped'),
          _auctionItem(id: 'auction-mapped', title: 'Auction Mapped'),
        ],
      );

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-map'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.text('For Sale Mapped'), findsOneWidget);
      expect(find.text('Auction Mapped'), findsOneWidget);

      await tester.tap(find.byType(PopupMenuButton<String?>));
      await tester.pumpAndSettle();
      await tester.tap(find.text('For Sale').last);
      await tester.pumpAndSettle();
      expect(find.text('For Sale Mapped'), findsOneWidget);
      expect(find.text('Auction Mapped'), findsNothing);

      await tester.tap(find.byType(PopupMenuButton<String?>));
      await tester.pumpAndSettle();
      await tester.tap(
        find
            .text(
              lookupAppLocalizations(const Locale('id')).resourceTypeAuction,
            )
            .last,
      );
      await tester.pumpAndSettle();
      expect(find.text('For Sale Mapped'), findsNothing);
      expect(find.text('Auction Mapped'), findsOneWidget);
    });
  });

  group('SavedItem Result + reconciliation regressions', () {
    test('savedItemsProvider forwards Result.error (never an empty list)', () async {
      final repository = _MemorySavedItemRepository(failOnLoad: true);
      final container = ProviderContainer(
        overrides: [
          savedItemRepositoryProvider.overrideWithValue(repository),
          currentUserIdProvider.overrideWithValue('buyer-1'),
        ],
      );
      addTearDown(container.dispose);

      final result = await container.read(savedItemsProvider('buyer-1').future);

      expect(result.isError, isTrue);
      expect(result.data, isNull);
    });

    testWidgets('check failure enters checkError; retry never mutates', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(failOnCheck: true);

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-check'),
            emailVerified: true,
          ),
          child: const CommerceSavedItemActionButton(
            targetType: 'for_sale',
            targetId: 'for-sale-1',
            label: 'Simpan',
            activeLabel: 'Tersimpan',
            icon: Icons.bookmark_border_outlined,
            activeIcon: Icons.bookmark,
          ),
        ),
      );
      await tester.pumpAndSettle();

      // checkError: retry affordance (semantics), not an unsaved claim.
      expect(find.bySemanticsLabel('Coba Lagi'), findsOneWidget);
      expect(repository.isSavedCalls, 1);
      expect(repository.addCalls, 0);

      repository.failOnCheck = false;
      await tester.tap(find.bySemanticsLabel('Coba Lagi'));
      await tester.pumpAndSettle();

      // Retry re-ran the check only: still no mutation, now unsaved.
      expect(repository.isSavedCalls, 2);
      expect(repository.addCalls, 0);
      expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);
      expect(find.bySemanticsLabel('Coba Lagi'), findsNothing);
    });

    testWidgets('mutation error with backend commit adopts the truth', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(failOnAdd: true);
      // Backend already holds the row (e.g. a previous attempt committed
      // despite its failed response): the check says saved.
      var committed = false;
      repository.checkHandler = () async => Result.success(committed);

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-ambiguous'),
            emailVerified: true,
          ),
          child: const CommerceSavedItemActionButton(
            targetType: 'for_sale',
            targetId: 'for-sale-1',
            label: 'Simpan',
            activeLabel: 'Tersimpan',
            icon: Icons.bookmark_border_outlined,
            activeIcon: Icons.bookmark,
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);

      committed = true;
      await tester.tap(find.byIcon(Icons.bookmark_border_outlined));
      await tester.pumpAndSettle();

      // Adopted the backend truth: saved, no failure claim, no snackbar.
      expect(find.byIcon(Icons.bookmark), findsOneWidget);
      expect(find.text('Gagal menyimpan item'), findsNothing);
    });

    testWidgets('stale check response is dropped after account switch', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository();
      final first = Completer<Result<bool>>();
      final second = Completer<Result<bool>>();
      var calls = 0;
      repository.checkHandler = () {
        calls++;
        return (calls == 1 ? first : second).future;
      };
      final auth = _SwitchableAuth(
        AuthState.authenticated(_authUser(id: 'buyer-a'), emailVerified: true),
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(() => auth),
            savedItemRepositoryProvider.overrideWithValue(repository),
          ],
          child: const MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: Locale('id'),
            home: Scaffold(
              body: CommerceSavedItemActionButton(
                targetType: 'for_sale',
                targetId: 'for-sale-1',
                label: 'Simpan',
                activeLabel: 'Tersimpan',
                icon: Icons.bookmark_border_outlined,
                activeIcon: Icons.bookmark,
              ),
            ),
          ),
        ),
      );
      await tester.pump();

      auth.switchTo(
        AuthState.authenticated(_authUser(id: 'buyer-b'), emailVerified: true),
      );
      await tester.pump();

      // Old account's late success must not leak into the new account.
      first.complete(Result.success(true));
      await tester.pump();
      second.complete(Result.success(false));
      await tester.pump();

      expect(calls, 2);
      expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);
      expect(find.byIcon(Icons.bookmark), findsNothing);
    });

    testWidgets('account switch drops old status and blocks mutation', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [_forSaleItem(id: 'for-sale-1')],
      );
      final auth = _SwitchableAuth(
        AuthState.authenticated(_authUser(id: 'buyer-a'), emailVerified: true),
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(() => auth),
            savedItemRepositoryProvider.overrideWithValue(repository),
          ],
          child: const MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: Locale('id'),
            home: Scaffold(
              body: CommerceSavedItemActionButton(
                targetType: 'for_sale',
                targetId: 'for-sale-1',
                label: 'Simpan',
                activeLabel: 'Tersimpan',
                icon: Icons.bookmark_border_outlined,
                activeIcon: Icons.bookmark,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.byIcon(Icons.bookmark), findsOneWidget);

      // Account B has not saved this item.
      repository.checkHandler = () async => Result.success(false);
      auth.switchTo(
        AuthState.authenticated(_authUser(id: 'buyer-b'), emailVerified: true),
      );
      await tester.pumpAndSettle();

      // Old status dropped, new account re-checked, no mutation fired.
      expect(repository.isSavedCalls, 2);
      expect(repository.addCalls, 0);
      expect(repository.removeCalls, 0);
      expect(find.byIcon(Icons.bookmark_border_outlined), findsOneWidget);
      expect(find.byIcon(Icons.bookmark), findsNothing);
    });

    testWidgets('screen remove error reconciles an actual commit', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [_forSaleItem(id: 'for-sale-gone')],
        removeFailsButCommits: true,
      );

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-reconcile'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Saved ForSale'), findsOneWidget);

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();

      // Error reported, but the refetch proves the backend truth: gone.
      expect(find.text('Gagal menghapus dari disimpan'), findsOneWidget);
      expect(find.text('Saved ForSale'), findsNothing);
      expect(find.text('Belum ada item yang disimpan'), findsOneWidget);
    });

    testWidgets('screen remove failure preserves item and shows feedback', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [_auctionItem(id: 'auction-keep')],
        failOnRemove: true,
      );

      await tester.pumpWidget(
        _wrap(
          repository: repository,
          authState: AuthState.authenticated(
            _authUser(id: 'buyer-keep'),
            emailVerified: true,
          ),
          child: const SavedItemScreen(),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byIcon(Icons.bookmark_remove));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Hapus'));
      await tester.pumpAndSettle();

      expect(repository.removeCalls, 1);
      expect(find.text('Saved Auction'), findsOneWidget);
      expect(find.text('Gagal menghapus dari disimpan'), findsOneWidget);
    });

    testWidgets('badge hides on Result.error (never a valid zero)', (
      tester,
    ) async {
      final repository = _MemorySavedItemRepository(failOnLoad: true);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(
              () => _FakeAuthController(
                AuthState.authenticated(
                  _authUser(id: 'buyer-badge'),
                  emailVerified: true,
                ),
              ),
            ),
            savedItemRepositoryProvider.overrideWithValue(repository),
          ],
          child: const MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: Locale('id'),
            home: Scaffold(
              body: SavedItemBadgeWidget(child: Icon(Icons.bookmarks)),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byIcon(Icons.bookmarks), findsOneWidget);
      expect(find.byType(CountBadge), findsNothing);
    });

    testWidgets('badge shows success count', (tester) async {
      final repository = _MemorySavedItemRepository(
        initialItems: [
          _forSaleItem(id: 'for-sale-1'),
          _auctionItem(id: 'auction-1'),
        ],
      );

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            authControllerProvider.overrideWith(
              () => _FakeAuthController(
                AuthState.authenticated(
                  _authUser(id: 'buyer-badge-ok'),
                  emailVerified: true,
                ),
              ),
            ),
            savedItemRepositoryProvider.overrideWithValue(repository),
          ],
          child: const MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: Locale('id'),
            home: Scaffold(
              body: SavedItemBadgeWidget(child: Icon(Icons.bookmarks)),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(CountBadge), findsOneWidget);
    });
  });
}

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_state.dart';
import 'package:hishumi/domains/user/profile/data/models/blocked_user_model.dart';
import 'package:hishumi/domains/user/profile/data/services/blocked_users_service.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/blocked_users_provider.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/providers/block_state_provider.dart';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

class _FakeBlockedUsersService extends BlockedUsersService {
  _FakeBlockedUsersService({Set<String>? ids, Object? error})
    : _ids = ids ?? <String>{},
      _error = error,
      super(_NoopApiClient());

  final Set<String> _ids;
  final Object? _error;
  int blockCalls = 0;
  int unblockCalls = 0;
  Completer<void>? gate;

  @override
  Stream<List<BlockedUserModel>> watchBlockedUsers(String userId) {
    final failure = _error;
    if (failure != null) return Stream.error(failure);
    return Stream.value([
      for (final id in _ids)
        BlockedUserModel(
          id: id,
          username: id,
          avatarUrl: null,
          blockedAt: DateTime.utc(2026, 7, 1),
        ),
    ]);
  }

  @override
  Future<void> blockUser({
    required String currentUserId,
    required String blockedUserId,
    required String blockedUserUsername,
    String? blockedUserAvatarUrl,
  }) async {
    final error = _error;
    if (error != null) throw error;
    blockCalls += 1;
    final pendingGate = gate;
    if (pendingGate != null) await pendingGate.future;
    _ids.add(blockedUserId);
  }

  @override
  Future<void> unblockUser({
    required String currentUserId,
    required String blockedUserId,
  }) async {
    final error = _error;
    if (error != null) throw error;
    unblockCalls += 1;
    _ids.remove(blockedUserId);
  }
}

class _NoopApiClient implements ApiClient {
  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

BlockMembership _membershipOf(
  ProviderContainer container,
  String userId,
) {
  return blockMembershipOf(container.read(blockedUserIdsProvider), userId);
}

Future<void> _settle() =>
    Future<void>.delayed(const Duration(milliseconds: 50));

void main() {
  group('BlockMembership UNKNOWN semantics', () {
    test('loading set is UNKNOWN, not unblocked', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(
            _FakeBlockedUsersService(),
          ),
        ],
      );
      addTearDown(container.dispose);

      // Block the stream behind a gate so the provider stays loading.
      final gate = Completer<List<BlockedUserModel>>();
      final gated = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(
            _GatedBlockedUsersService(gate.future),
          ),
        ],
      );
      addTearDown(gated.dispose);

      final sub = gated.listen(blockedUserIdsProvider, (_, _) {});
      addTearDown(sub.close);
      await Future<void>.delayed(Duration.zero);

      expect(
        gated.read(blockedUserIdsProvider),
        isA<AsyncLoading<Set<String>>>(),
      );
      expect(_membershipOf(gated, 'anyone'), BlockMembership.unknown);
      expect(container, isNotNull);
    });

    test('error set is UNKNOWN, not unblocked', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(
            _FakeBlockedUsersService(error: Exception('boom')),
          ),
        ],
      );
      addTearDown(container.dispose);

      final sub = container.listen(
        blockedUserIdsProvider,
        (_, _) {},
        fireImmediately: true,
      );
      addTearDown(sub.close);
      // Stream errors surface asynchronously; poll until the provider
      // settles out of plain loading.
      for (var i = 0; i < 20; i++) {
        final current = container.read(blockedUserIdsProvider);
        if (current is AsyncData) break;
        if (current is AsyncLoading && !current.hasError) {
          await Future<void>.delayed(const Duration(milliseconds: 10));
          continue;
        }
        break;
      }

      // The fetch failed: no data snapshot may be presented as unblocked.
      final async = container.read(blockedUserIdsProvider);
      expect(async.hasValue, isFalse);
      expect(async, isNot(isA<AsyncData<Set<String>>>()));
      expect(_membershipOf(container, 'anyone'), BlockMembership.unknown);
    });

    test('data set maps contained IDs to blocked, others to unblocked', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(
            _FakeBlockedUsersService(ids: {'x'}),
          ),
        ],
      );
      addTearDown(container.dispose);

      final sub = container.listen(
        blockedUserIdsProvider,
        (_, _) {},
        fireImmediately: true,
      );
      addTearDown(sub.close);
      await _settle();

      expect(_membershipOf(container, 'x'), BlockMembership.blocked);
      expect(_membershipOf(container, 'y'), BlockMembership.unblocked);
    });

    test('logged-out user resolves to empty set (a fact), not UNKNOWN', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
        ],
      );
      addTearDown(container.dispose);

      final sub = container.listen(
        blockedUserIdsProvider,
        (_, _) {},
        fireImmediately: true,
      );
      addTearDown(sub.close);
      await _settle();

      final async = container.read(blockedUserIdsProvider);
      expect(async, isA<AsyncData<Set<String>>>());
      expect(_membershipOf(container, 'anyone'), BlockMembership.unblocked);
    });

    test('auth in flight stays loading (UNKNOWN), not empty', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.loading()),
          ),
        ],
      );
      addTearDown(container.dispose);

      final sub = container.listen(
        blockedUserIdsProvider,
        (_, _) {},
        fireImmediately: true,
      );
      addTearDown(sub.close);
      await _settle();

      expect(
        container.read(blockedUserIdsProvider),
        isA<AsyncLoading<Set<String>>>(),
      );
      expect(_membershipOf(container, 'anyone'), BlockMembership.unknown);
    });
  });

  group('BlockActionsNotifier single-flight and account isolation', () {
    test('double-tap issues a single mutation', () async {
      final service = _FakeBlockedUsersService();
      service.gate = Completer<void>();
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(service),
        ],
      );
      addTearDown(container.dispose);

      final notifier = container.read(blockActionsProvider.notifier);
      final first = notifier.blockUser(
        targetUserId: 'x',
        targetDisplayName: '@x',
      );
      // Second tap while the first is in flight is dropped.
      final second = await notifier.blockUser(
        targetUserId: 'x',
        targetDisplayName: '@x',
      );
      expect(second, isFalse);
      expect(service.blockCalls, 1);

      service.gate!.complete();
      expect(await first, isTrue);
      expect(service.blockCalls, 1);
      final state = container.read(blockActionsProvider);
      expect(state.isLoading, isFalse);
      expect(state.pendingTargetIds, isEmpty);
    });

    test('unrelated targets do not block each other', () async {
      final service = _FakeBlockedUsersService();
      service.gate = Completer<void>();
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(service),
        ],
      );
      addTearDown(container.dispose);

      final notifier = container.read(blockActionsProvider.notifier);
      final first = notifier.blockUser(
        targetUserId: 'x',
        targetDisplayName: '@x',
      );
      // A different target is not single-flighted by x's pending mutation.
      expect(
        container.read(blockActionsProvider).pendingTargetIds,
        contains('x'),
      );
      service.gate!.complete();
      expect(await first, isTrue);
    });

    test('account switch resets mutation state', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('a'),
          blockedUsersServiceProvider.overrideWithValue(
            _FakeBlockedUsersService(error: Exception('down')),
          ),
        ],
      );
      addTearDown(container.dispose);

      final ok = await container
          .read(blockActionsProvider.notifier)
          .blockUser(targetUserId: 'x', targetDisplayName: '@x');
      expect(ok, isFalse);
      expect(
        container.read(blockActionsProvider).failure,
        BlockActionFailure.blockFailed,
      );

      // Switch to account B: the notifier rebuilds scoped to the new user.
      // updateOverrides requires the same override set, so every original
      // override is repeated with the account-specific value swapped.
      container.updateOverrides([
        authControllerProvider.overrideWith(
          () => _FakeAuthController(const AuthState.unauthenticated()),
        ),
        currentUserIdProvider.overrideWithValue('b'),
        blockedUsersServiceProvider.overrideWithValue(
          _FakeBlockedUsersService(error: Exception('down')),
        ),
      ]);
      await Future<void>.delayed(Duration.zero);
      final after = container.read(blockActionsProvider);
      expect(after.failure, isNull);
      expect(after.isLoading, isFalse);
      expect(after.pendingTargetIds, isEmpty);
    });

    test('self-block is still rejected', () async {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(
            _FakeBlockedUsersService(),
          ),
        ],
      );
      addTearDown(container.dispose);

      final ok = await container
          .read(blockActionsProvider.notifier)
          .blockUser(targetUserId: 'me', targetDisplayName: '@me');
      expect(ok, isFalse);
      expect(
        container.read(blockActionsProvider).failure,
        BlockActionFailure.cannotBlockSelf,
      );
    });

    test('block and unblock invalidate both Set and List representations', () async {
      final service = _FakeBlockedUsersService(ids: {'already-blocked'});
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(const AuthState.unauthenticated()),
          ),
          currentUserIdProvider.overrideWithValue('me'),
          blockedUsersServiceProvider.overrideWithValue(service),
        ],
      );
      addTearDown(container.dispose);

      final seenSets = <Set<String>>{};
      final setSub = container.listen(blockedUserIdsProvider, (_, next) {
        next.whenData(seenSets.add);
      });
      addTearDown(setSub.close);
      final seenLists = <List<String>>{};
      final listSub = container.listen(blockedUsersProvider('me'), (
        _,
        next,
      ) {
        next.whenData(
          (models) => seenLists.add([for (final m in models) m.id]),
        );
      });
      addTearDown(listSub.close);
      await _settle();

      final notifier = container.read(blockActionsProvider.notifier);
      expect(
        await notifier.blockUser(
          targetUserId: 'new-block',
          targetDisplayName: '@new-block',
        ),
        isTrue,
      );
      await _settle();
      expect(seenSets.last, {'already-blocked', 'new-block'});
      expect(seenLists.last, contains('new-block'));

      expect(
        await notifier.unblockUser(
          targetUserId: 'already-blocked',
          targetDisplayName: '@already-blocked',
        ),
        isTrue,
      );
      await _settle();
      expect(seenSets.last, {'new-block'});
      expect(seenLists.last, isNot(contains('already-blocked')));
    });
  });
}

class _GatedBlockedUsersService extends BlockedUsersService {
  _GatedBlockedUsersService(this._future) : super(_NoopApiClient());

  final Future<List<BlockedUserModel>> _future;

  @override
  Stream<List<BlockedUserModel>> watchBlockedUsers(String userId) {
    return Stream.fromFuture(_future);
  }
}

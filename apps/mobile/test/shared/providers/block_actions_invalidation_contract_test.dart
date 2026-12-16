import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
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
  _FakeBlockedUsersService(this._ids) : super(_NoopApiClient());

  final Set<String> _ids;
  int blockCalls = 0;
  int unblockCalls = 0;

  @override
  Stream<List<BlockedUserModel>> watchBlockedUsers(String userId) {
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
    blockCalls += 1;
    _ids.add(blockedUserId);
  }

  @override
  Future<void> unblockUser({
    required String currentUserId,
    required String blockedUserId,
  }) async {
    unblockCalls += 1;
    _ids.remove(blockedUserId);
  }
}

class _NoopApiClient implements ApiClient {
  @override
  noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Reads the latest non-loading emission of [blockedUserIdsProvider].
/// A completed StreamProvider re-emits after invalidate only once a listener
/// is attached, so we listen explicitly instead of awaiting `.future`
/// (which hangs on an already-completed stream after rebuild).
Future<Set<String>> _readBlockedIds(ProviderContainer container) async {
  final completer = <Set<String>>{};
  final sub = container.listen(blockedUserIdsProvider, (_, next) {
    next.whenData(completer.add);
  });
  addTearDown(sub.close);
  // First emission may already be buffered; give the microtask queue a turn.
  await Future<void>.delayed(Duration.zero);
  if (completer.isEmpty) {
    await Future<void>.delayed(const Duration(milliseconds: 50));
  }
  return completer.single;
}

void main() {
  test(
    'successful block and unblock invalidate blockedUserIdsProvider',
    () async {
      final service = _FakeBlockedUsersService({'already-blocked'});
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(
            () =>
                _FakeAuthController(const AuthState.unauthenticated()),
          ),
          blockedUsersServiceProvider.overrideWithValue(service),
          currentUserIdProvider.overrideWithValue('me'),
        ],
      );
      addTearDown(container.dispose);

      final before = await _readBlockedIds(container);
      expect(before, {'already-blocked'});

      final notifier = container.read(blockActionsProvider.notifier);

      final blocked = await notifier.blockUser(
        targetUserId: 'new-block',
        targetDisplayName: '@new-block',
      );
      expect(blocked, isTrue);
      expect(service.blockCalls, 1);

      // Without invalidation the stream cache would still emit the old set.
      final afterBlock = await _readBlockedIds(container);
      expect(afterBlock, {'already-blocked', 'new-block'});

      final unblocked = await notifier.unblockUser(
        targetUserId: 'already-blocked',
        targetDisplayName: '@already-blocked',
      );
      expect(unblocked, isTrue);
      expect(service.unblockCalls, 1);

      final afterUnblock = await _readBlockedIds(container);
      expect(afterUnblock, {'new-block'});
    },
  );
}

/// Block State Provider
///
/// Block functionality is owned by the profile domain
/// (domains/user/profile/data/services/blocked_users_service.dart) which
/// targets the canonical backend routes
/// `GET /api/v1/blocks`, `POST /api/v1/users/:id/block`,
/// `DELETE /api/v1/users/:id/block`. This file lives in `shared/` because
/// block filtering is a cross-feature primitive (content, chat, profile),
/// and the streamed UUID set surfaced here is the single source of truth
/// the rest of the app reads from.
///
/// Backend has no block-status check endpoint — derive "is X blocked" from
/// the cached set below. Do not add an async per-id check provider.
///
/// UNKNOWN semantics: [blockedUserIdsProvider] loading or error means the
/// block status is UNKNOWN, never unblocked. Consumers must branch on the
/// [AsyncValue] (see [blockMembershipOf]) instead of collapsing to `false`.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/domains/user/profile/profile.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/providers/block_action_state.dart';

export 'block_action_state.dart';

/// Block membership of one target user, as known locally.
///
/// [unknown] covers provider loading, provider error, and auth states where
/// no account identity exists yet. It must never be rendered as unblocked.
enum BlockMembership { blocked, unblocked, unknown }

/// Maps a blocked-IDs [AsyncValue] to a [BlockMembership] for [userId].
BlockMembership blockMembershipOf(
  AsyncValue<Set<String>> blockedIdsAsync,
  String userId,
) {
  return blockedIdsAsync.when(
    data:
        (blockedIds) =>
            blockedIds.contains(userId)
                ? BlockMembership.blocked
                : BlockMembership.unblocked,
    loading: () => BlockMembership.unknown,
    error: (_, _) => BlockMembership.unknown,
  );
}

/// Stream provider untuk blocked user IDs (untuk filtering efisien)
final blockedUserIdsProvider = StreamProvider<Set<String>>((ref) {
  final authState = ref.watch(authControllerProvider);
  final currentUserId = ref.watch(currentUserIdProvider);
  if (currentUserId.isEmpty) {
    // Logged out: empty set is a proven fact, not an unknown.
    if (authState is AuthStateUnauthenticated) {
      return Stream.value(<String>{});
    }
    // Auth in flight (initial/loading/syncing/error/...): no identity yet,
    // so no statement about block status is possible. A never-emitting
    // stream keeps consumers in loading (UNKNOWN) instead of data-empty.
    return const Stream.empty();
  }

  final service = ref.watch(blockedUsersServiceProvider);
  return service.watchBlockedUsers(currentUserId).map((blockedUsers) {
    return blockedUsers.map((user) => user.id).toSet();
  });
});

/// Notifier untuk block/unblock actions
///
/// Single mutation authority: every block/unblock in the app goes through
/// here. On success both representations are invalidated
/// ([blockedUserIdsProvider] and the current user's [blockedUsersProvider]
/// list entry), so no consumer keeps showing a stale state.
///
/// The build watches [currentUserIdProvider], so an account switch drops any
/// in-flight or failed state of the previous account instead of leaking it.
class BlockActionsNotifier extends Notifier<BlockActionState> {
  @override
  BlockActionState build() {
    ref.watch(currentUserIdProvider);
    return const BlockActionState();
  }

  void _invalidateAll(String currentUserId) {
    ref.invalidate(blockedUserIdsProvider);
    ref.invalidate(blockedUsersProvider(currentUserId));
  }

  Set<String> _withPending(String targetUserId) => {
    ...state.pendingTargetIds,
    targetUserId,
  };

  Set<String> _withoutPending(String targetUserId) =>
      state.pendingTargetIds.where((id) => id != targetUserId).toSet();

  Future<bool> blockUser({
    required String targetUserId,
    required String targetDisplayName,
    String? targetAvatarUrl,
  }) async {
    final currentUserId = ref.read(currentUserIdProvider);

    if (currentUserId.isEmpty) {
      state = state.copyWith(failure: BlockActionFailure.loginRequired);
      return false;
    }
    if (currentUserId == targetUserId) {
      state = state.copyWith(failure: BlockActionFailure.cannotBlockSelf);
      return false;
    }
    // Single-flight per target: ignore repeated taps while this target's
    // mutation is still running. Backend confirms success; no optimistic
    // state is ever shown.
    if (state.pendingTargetIds.contains(targetUserId)) return false;

    state = state.copyWith(
      isLoading: true,
      failure: null,
      pendingTargetIds: _withPending(targetUserId),
    );

    try {
      final service = ref.read(blockedUsersServiceProvider);
      await service.blockUser(
        currentUserId: currentUserId,
        blockedUserId: targetUserId,
        blockedUserUsername: targetDisplayName.replaceFirst('@', ''),
        blockedUserAvatarUrl: targetAvatarUrl,
      );
      // The account may have switched mid-flight (build re-runs on user
      // change and disposes this instance): never touch a dead ref.
      if (!ref.mounted) return true;
      // Refresh both representations so profile/chat guards and the manage
      // list see the new block immediately.
      _invalidateAll(currentUserId);
      final remaining = _withoutPending(targetUserId);
      state = state.copyWith(
        isLoading: remaining.isNotEmpty,
        pendingTargetIds: remaining,
      );
      return true;
    } catch (_) {
      if (!ref.mounted) return false;
      final remaining = _withoutPending(targetUserId);
      state = state.copyWith(
        isLoading: remaining.isNotEmpty,
        failure: BlockActionFailure.blockFailed,
        pendingTargetIds: remaining,
      );
      return false;
    }
  }

  Future<bool> unblockUser({
    required String targetUserId,
    String? targetDisplayName,
  }) async {
    final currentUserId = ref.read(currentUserIdProvider);
    if (currentUserId.isEmpty) {
      state = state.copyWith(failure: BlockActionFailure.unblockLoginRequired);
      return false;
    }
    // Single-flight per target (see blockUser).
    if (state.pendingTargetIds.contains(targetUserId)) return false;

    state = state.copyWith(
      isLoading: true,
      failure: null,
      pendingTargetIds: _withPending(targetUserId),
    );

    try {
      final service = ref.read(blockedUsersServiceProvider);
      await service.unblockUser(
        currentUserId: currentUserId,
        blockedUserId: targetUserId,
      );
      // Same mid-flight account-switch guard as blockUser.
      if (!ref.mounted) return true;
      // Refresh both representations so profile/chat guards drop the stale
      // entry and the manage list no longer shows the row.
      _invalidateAll(currentUserId);
      final remaining = _withoutPending(targetUserId);
      state = state.copyWith(
        isLoading: remaining.isNotEmpty,
        pendingTargetIds: remaining,
      );
      return true;
    } catch (_) {
      if (!ref.mounted) return false;
      final remaining = _withoutPending(targetUserId);
      state = state.copyWith(
        isLoading: remaining.isNotEmpty,
        failure: BlockActionFailure.unblockFailed,
        pendingTargetIds: remaining,
      );
      return false;
    }
  }

  void clearMessages() {
    state = state.copyWith(failure: null);
  }
}

/// Provider untuk block actions
final blockActionsProvider =
    NotifierProvider<BlockActionsNotifier, BlockActionState>(() {
      return BlockActionsNotifier();
    });

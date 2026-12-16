/// Block Action State
///
/// State class untuk BlockActionsNotifier. The state carries a typed failure
/// code (never user-facing copy); the presentation layer resolves labels.
library;

/// Typed block/unblock failure codes.
enum BlockActionFailure {
  loginRequired,
  cannotBlockSelf,
  blockFailed,
  unblockLoginRequired,
  unblockFailed,
}

/// Block actions state
class BlockActionState {
  final bool isLoading;
  final BlockActionFailure? failure;

  /// Targets with an in-flight block/unblock mutation. UI disables only
  /// these targets (single-flight per target) instead of a global lock.
  final Set<String> pendingTargetIds;

  const BlockActionState({
    this.isLoading = false,
    this.failure,
    this.pendingTargetIds = const {},
  });

  BlockActionState copyWith({
    bool? isLoading,
    BlockActionFailure? failure,
    Set<String>? pendingTargetIds,
  }) {
    return BlockActionState(
      isLoading: isLoading ?? this.isLoading,
      failure: failure,
      pendingTargetIds: pendingTargetIds ?? this.pendingTargetIds,
    );
  }
}

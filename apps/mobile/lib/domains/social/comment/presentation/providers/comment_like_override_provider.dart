import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Optimistic like override for a single comment, keyed by comment id.
///
/// Holds the locally-assumed `{liked, count}` plus an in-flight flag so a
/// second tap on the same comment while a toggle is running is ignored.
/// Overrides never persist: the embedded server engagement wins whenever
/// fresh list data arrives ([syncWithServer]), on mutation failure (caller
/// clears the entry → rollback to embedded), and on authoritative reconcile
/// (caller overwrites with toggle-response values).
class CommentLikeOverride {
  final bool liked;
  final int count;
  final bool inFlight;

  const CommentLikeOverride({
    required this.liked,
    required this.count,
    this.inFlight = false,
  });

  CommentLikeOverride copyWith({bool? liked, int? count, bool? inFlight}) {
    return CommentLikeOverride(
      liked: liked ?? this.liked,
      count: count ?? this.count,
      inFlight: inFlight ?? this.inFlight,
    );
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is CommentLikeOverride &&
        other.liked == liked &&
        other.count == count &&
        other.inFlight == inFlight;
  }

  @override
  int get hashCode => Object.hash(liked, count, inFlight);
}

/// Id-keyed optimistic like overrides for comment rows.
///
/// One entry per comment id with a pending or reconciled local state.
/// Widget rebuilds never mutate this store — only [setOptimistic],
/// [setAuthoritative], [clear], and [syncWithServer] do.
class CommentLikeOverrideNotifier
    extends Notifier<Map<String, CommentLikeOverride>> {
  @override
  Map<String, CommentLikeOverride> build() => const {};

  /// Stage an optimistic toggle. No-op when an operation for [commentId] is
  /// already in flight (prevents duplicate dispatches and double counting).
  /// Returns false when the tap must be ignored.
  bool setOptimistic({
    required String commentId,
    required bool baseLiked,
    required int baseCount,
  }) {
    final current = state[commentId];
    if (current != null && current.inFlight) return false;
    final liked = !baseLiked;
    final count = liked ? baseCount + 1 : (baseCount > 0 ? baseCount - 1 : 0);
    state = {
      ...state,
      commentId: CommentLikeOverride(
        liked: liked,
        count: count,
        inFlight: true,
      ),
    };
    return true;
  }

  /// Settle to the authoritative toggle-response values. Clears in-flight.
  void setAuthoritative({
    required String commentId,
    required bool liked,
    required int count,
  }) {
    state = {
      ...state,
      commentId: CommentLikeOverride(
        liked: liked,
        count: count,
        inFlight: false,
      ),
    };
  }

  /// Drop the override (mutation failure → rollback to embedded server data).
  void clear(String commentId) {
    if (!state.containsKey(commentId)) return;
    state = {...state}..remove(commentId);
  }

  /// Server data wins: drop overrides for every id present in fresh list
  /// data. Ids absent from the fresh page keep their override (their server
  /// state is unchanged).
  void syncWithServer(Iterable<String> freshIds) {
    final fresh = freshIds.toSet();
    if (fresh.isEmpty) return;
    var changed = false;
    final next = {...state};
    for (final id in fresh) {
      if (next.remove(id) != null) changed = true;
    }
    if (changed) state = next;
  }
}

final commentLikeOverrideProvider =
    NotifierProvider<CommentLikeOverrideNotifier, Map<String, CommentLikeOverride>>(
      CommentLikeOverrideNotifier.new,
    );

/// Target types that can be liked
///
/// CANONICAL POST CONTRACT:
/// - post: Social Post
/// - comment: Comments on a Post
///
/// Aligned with backend: backend/internal/social/like/entity/like.go
/// Backend validates: oneof=post comment
enum LikeTargetType { post, comment }

/// Authoritative post-mutation state of a comment like toggle.
///
/// Returned by `POST /likes/toggle` as `{liked, count}`. The comment
/// optimistic flow settles its override to exactly these values — no
/// follow-up stats fetch needed.
class LikeToggleOutcome {
  final bool liked;
  final int count;

  const LikeToggleOutcome({required this.liked, required this.count});

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is LikeToggleOutcome &&
        other.liked == liked &&
        other.count == count;
  }

  @override
  int get hashCode => liked.hashCode ^ count.hashCode;

  @override
  String toString() => 'LikeToggleOutcome(liked: $liked, count: $count)';
}

import 'package:equatable/equatable.dart';

/// One canonical Post Mention occurrence.
///
/// For the write contract, only [userId], [startOffset], and [endOffset] are
/// sent. Read responses additionally carry the display-only [username],
/// [avatarUrl], and the backend [lifecycle] string.
///
/// [startOffset] and [endOffset] are Unicode code point offsets into the
/// caption, using the half-open interval `[startOffset, endOffset)`. They are
/// never UTF-16 code unit offsets.
class MentionOccurrence extends Equatable {
  const MentionOccurrence({
    required this.userId,
    required this.startOffset,
    required this.endOffset,
    this.username,
    this.avatarUrl,
    this.lifecycle,
  });

  /// Identity authority — never the username.
  final String userId;
  final int startOffset;
  final int endOffset;

  // Read projection attributes. Display only; never identity authority.
  final String? username;
  final String? avatarUrl;

  /// Raw backend lifecycle string: `active`, `unavailable`, or `removed`.
  final String? lifecycle;

  /// Write payload: the canonical occurrence fields only.
  Map<String, Object?> toJson() => {
    'user_id': userId,
    'start_offset': startOffset,
    'end_offset': endOffset,
  };

  factory MentionOccurrence.fromJson(Map<String, dynamic> json) {
    return MentionOccurrence(
      userId: json['user_id']! as String,
      startOffset: (json['start_offset']! as num).toInt(),
      endOffset: (json['end_offset']! as num).toInt(),
      username: json['username'] as String?,
      avatarUrl: json['avatar_url'] as String?,
      lifecycle: json['lifecycle'] as String?,
    );
  }

  @override
  List<Object?> get props => [
    userId,
    startOffset,
    endOffset,
    username,
    avatarUrl,
    lifecycle,
  ];
}

// Composer → Post create request contract: canonical `mentions`.
// Proves the legacy `mentioned_user_ids` field is never emitted.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

void main() {
  const occurrences = [
    MentionOccurrence(userId: 'user-a', startOffset: 3, endOffset: 9),
    MentionOccurrence(userId: 'user-a', startOffset: 14, endOffset: 20),
  ];

  test('CreatePostDto sends mentions and never mentioned_user_ids', () {
    final json = const CreatePostDto(
      post: 'hi @alice and @alice',
      mentions: occurrences,
      taggedUserIds: ['tagged-1'],
    ).toJson();

    final sentMentions = (json['mentions'] as List)
        .cast<MentionOccurrence>()
        .map((occurrence) => occurrence.toJson())
        .toList();
    expect(sentMentions, [
      {'user_id': 'user-a', 'start_offset': 3, 'end_offset': 9},
      {'user_id': 'user-a', 'start_offset': 14, 'end_offset': 20},
    ]);
    expect(json.containsKey('mentioned_user_ids'), isFalse);
  });

  test('PostCreationPayload persists canonical occurrences', () {
    const payload = PostCreationPayload(
      authorId: 'author-1',
      content: 'hi @alice and @alice',
      hashtags: [],
      mentions: occurrences,
      taggedUserIds: [],
      visibility: 'Public',
    );

    final json = payload.toJson();
    expect(json['mentions'], [
      {'user_id': 'user-a', 'start_offset': 3, 'end_offset': 9},
      {'user_id': 'user-a', 'start_offset': 14, 'end_offset': 20},
    ]);
    expect(json.containsKey('mentionedUserIds'), isFalse);

    final restored = PostCreationPayload.fromJson(
      Map<String, Object?>.from(json),
    );
    expect(restored.mentions, occurrences);
  });
}

import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/data/post_repository_impl.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/mappers/post_mapper.dart';
import 'package:hishumi/domains/social/post/data/remote/post_api_datasource.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';
import 'package:hishumi/domains/social/post/presentation/providers/post_state.dart';

class _NoopApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Map<String, dynamic> _profileProjectionJson({
  String state = 'LIVE',
  String resourceId = 'profile-77',
  String username = 'canonical-alice',
}) {
  final json = <String, dynamic>{
    'state': state,
    'resource_type': 'profile',
    'resource_id': resourceId,
    'viewer_capabilities': <String, dynamic>{
      'can_view': state == 'LIVE',
      'can_interact': false,
      'blocked_by_tombstone': state != 'LIVE',
    },
  };
  if (state == 'LIVE') {
    json['profile'] = <String, dynamic>{
      'username': username,
      'avatar_url': 'https://example.com/profile.jpg',
      'lifecycle': 'active',
    };
  }
  return json;
}

Map<String, dynamic> _contentJson({
  required String id,
  required String caption,
  required Map<String, dynamic> resourceProjection,
}) {
  return <String, dynamic>{
    'id': id,
    'caption': caption,
    'author_id': 'author-1',
    'author_username': 'author',
    'author_city': null,
    'author_province': null,
    'status': 'active',
    'lifecycle': 'active',
    'visibility': 'public',
    'media': <Map<String, dynamic>>[],
    'tags': <String>[],
    'location': null,
    'engagement': <String, dynamic>{'likeCount': 0, 'commentCount': 0},
    'moderation_info': null,
    'published_at': null,
    'created_at': '2026-07-23T00:00:00.000Z',
    'updated_at': '2026-07-23T00:00:00.000Z',
    'is_liked': null,
    'original_author_id': null,
    'resource_projection': resourceProjection,
    'card': <String, dynamic>{
      'id': id,
      'author': <String, dynamic>{
        'id': 'author-1',
        'username': 'author',
        'avatar_url': null,
        'lifecycle': 'active',
      },
    },
  };
}

class _RecordingUpdateDatasource extends PostApiDatasource {
  _RecordingUpdateDatasource(this.response) : super(_NoopApiClient());

  final PostDto response;
  UpdatePostDto? lastRequest;
  String? lastPostId;

  @override
  Future<PostDto> updatePost(String postId, UpdatePostDto request) async {
    lastPostId = postId;
    lastRequest = request;
    return response;
  }
}

void main() {
  test(
    'update response preserves canonical projection through repository and notifier state',
    () async {
      final projectionJson = _profileProjectionJson();

      final currentPost = PostMapper.toEntity(
        PostDto.fromJson(
          _contentJson(
            id: 'post-77',
            caption: 'before update',
            resourceProjection: projectionJson,
          ),
        ),
      );

      final responseDto = PostDto.fromJson(
        _contentJson(
          id: 'post-77',
          caption: 'after update',
          resourceProjection: projectionJson,
        ),
      );

      final datasource = _RecordingUpdateDatasource(responseDto);
      final repository = PostRepositoryImpl(datasource, _NoopApiClient());
      final container = ProviderContainer(
        overrides: [postRepositoryProvider.overrideWithValue(repository)],
      );

      try {
        final notifier = container.read(postActionsProvider.notifier);
        final result = await notifier.updatePost(
          currentPost.id,
          currentPost.copyWith(post: 'after update'),
        );

        expect(datasource.lastPostId, 'post-77');
        expect(datasource.lastRequest, isNotNull);

        final requestJson =
            jsonDecode(jsonEncode(datasource.lastRequest!.toJson()))
                as Map<String, dynamic>;
        expect(requestJson['caption'], 'after update');
        expect(requestJson.containsKey('share_reference'), isFalse);
        expect(requestJson.containsKey('resource_occurrence'), isFalse);
        expect(requestJson.containsKey('targetType'), isFalse);
        expect(requestJson.containsKey('targetId'), isFalse);
        expect(requestJson.containsKey('preview'), isFalse);

        expect(result.isSuccess, isTrue);
        final updated = result.data!;
        expect(updated.resourceProjection, isNotNull);
        expect(
          updated.resourceProjection!.resourceType,
          ResourceProjectionType.profile,
        );
        expect(updated.resourceProjection!.state, ResourceProjectionState.live);
        expect(updated.resourceProjection!.canonicalPath, '/user/profile-77');
        expect(updated.resourceProjection!.rawTitle, '@canonical-alice');

        final state = container.read(postActionsProvider);
        state.maybeMap(
          success: (success) {
            expect(success.post.resourceProjection, isNotNull);
            expect(
              success.post.resourceProjection!.canonicalPath,
              '/user/profile-77',
            );
          },
          orElse: () => fail('expected PostFormState.success'),
        );
      } finally {
        container.dispose();
      }
    },
  );
}

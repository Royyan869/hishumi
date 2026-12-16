// C3 — Comment Mention composer + read contract.
//
// Proves:
// - create/reply/update/commerce-reference requests serialize canonical
//   `mentions` (user_id + code point offsets) and never `mentioned_user_ids`;
// - update always sends the full occurrence set (empty array clears);
// - CommentDto/CommentMapper preserve every occurrence and lifecycle;
// - the Comment composer only emits an occurrence after explicit autocomplete
//   selection, with UTF-16 → Unicode code point conversion.

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';
import 'package:hishumi/domains/social/comment/data/mappers/comment_mapper.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_input_with_commerce_reference.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show avatarCacheServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/avatar_cache_service.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'package:hishumi/shared/widgets/mentions/mention_text_field.dart';

class _FakeApiClient extends Fake implements ApiClient {
  _FakeApiClient({this.users = const []});

  final List<Map<String, dynamic>> users;

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    final q = '${queryParameters?['q'] ?? ''}'.toLowerCase().trim();
    final matches = users
        .where((u) => '${u['username'] ?? ''}'.toLowerCase().contains(q))
        .toList();
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data:
          <String, dynamic>{
                'data': <String, dynamic>{'users': matches},
              }
              as T,
    );
  }
}

class _FakeUserApiDatasource extends Fake implements UserApiDatasource {}

class _StubLogger extends Fake implements ILoggerService {
  @override
  Future<Result<void>> info(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
  @override
  Future<Result<void>> error(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);
  @override
  Future<Result<void>> warning(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
}

class _NoOpAvatarCacheService extends AvatarCacheService {
  _NoOpAvatarCacheService() : super(datasource: _FakeUserApiDatasource());
  @override
  Future<String?> getUserAvatarUrl(String userId) async => null;
}

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);
  final AuthState _state;
  @override
  AuthState build() => _state;
}

AuthUser _authUser() => AuthUser(
  id: 'viewer',
  createdAt: DateTime(2025),
  updatedAt: DateTime(2025),
  email: 'viewer@test.local',
  username: 'viewer',
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

Widget _wrapComposer({
  required _FakeApiClient api,
  required Future<bool> Function(
    String,
    ResourceIdentity?,
    List<MentionOccurrence>,
  )
  onSubmit,
  ResourceIdentity? initialResource,
}) {
  return ProviderScope(
    overrides: [
      apiClientProvider.overrideWith((ref) => api),
      currentUserIdProvider.overrideWith((ref) => 'viewer'),
      loggerServiceProvider.overrideWith((ref) => _StubLogger()),
      authControllerProvider.overrideWith(
        () => _FakeAuthController(
          AuthState.authenticated(_authUser(), emailVerified: true),
        ),
      ),
      avatarCacheServiceProvider.overrideWith(
        (ref) => _NoOpAvatarCacheService(),
      ),
    ],
    child: MaterialApp(
      locale: const Locale('id'),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(
        body: CommentInputWithCommerceReference(
          onSubmit: onSubmit,
          initialResource: initialResource,
        ),
      ),
    ),
  );
}

Widget _wrapMentionField({
  required _FakeApiClient api,
  required TextEditingController controller,
  required List<MentionOccurrence> initialMentions,
  required ValueChanged<List<MentionOccurrence>> onMentionsChanged,
}) {
  return ProviderScope(
    overrides: [
      apiClientProvider.overrideWith((ref) => api),
      currentUserIdProvider.overrideWith((ref) => 'viewer'),
      loggerServiceProvider.overrideWith((ref) => _StubLogger()),
      authControllerProvider.overrideWith(
        () => _FakeAuthController(
          AuthState.authenticated(_authUser(), emailVerified: true),
        ),
      ),
      avatarCacheServiceProvider.overrideWith(
        (ref) => _NoOpAvatarCacheService(),
      ),
    ],
    child: MaterialApp(
      locale: const Locale('id'),
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      home: Scaffold(
        body: MentionTextField(
          controller: controller,
          initialMentions: initialMentions,
          onMentionsChanged: onMentionsChanged,
        ),
      ),
    ),
  );
}

Future<void> _selectAutocomplete(WidgetTester tester, String query) async {
  final field = find.byType(TextField);
  await tester.tap(field);
  await tester.enterText(field, query);
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 400));
  await tester.pumpAndSettle();
  final suggestion = find.text('@alice');
  expect(suggestion, findsWidgets, reason: 'autocomplete must render the user');
  await tester.tap(suggestion.first);
  await tester.pump();
  await tester.pumpAndSettle();
}

Map<String, dynamic> _commentJson({
  required List<Map<String, dynamic>> mentions,
}) => {
  'id': 'comment-1',
  'target_id': 'post-1',
  'author_id': 'author-1',
  'author_username': 'author',
  'type': 'normal',
  'created_at': '2026-11-01T10:00:00.000Z',
  'mentions': mentions,
};

void main() {
  group('Comment request contract', () {
    test('create and reply serialize ordered repeated mentions', () {
      const mentions = [
        MentionOccurrence(userId: 'u1', startOffset: 4, endOffset: 6),
        MentionOccurrence(userId: 'u2', startOffset: 7, endOffset: 9),
        MentionOccurrence(userId: 'u1', startOffset: 10, endOffset: 12),
      ];
      const request = CreateCommentDto(
        content: 'hai @a @b @a',
        parentId: 'parent-1',
        mentions: mentions,
      );
      final json = request.toJson();

      expect(json['parent_id'], 'parent-1');
      expect(json['mentions'], [
        {'user_id': 'u1', 'start_offset': 4, 'end_offset': 6},
        {'user_id': 'u2', 'start_offset': 7, 'end_offset': 9},
        {'user_id': 'u1', 'start_offset': 10, 'end_offset': 12},
      ]);
      expect(json.containsKey('mentioned_user_ids'), isFalse);
    });

    test('create without mentions omits the field (no empty noise)', () {
      const request = CreateCommentDto(content: 'plain');
      expect(request.toJson().containsKey('mentions'), isFalse);
    });

    test('update always serializes the full occurrence set', () {
      const withMentions = UpdateCommentDto(
        body: 'baru @a',
        mentions: [
          MentionOccurrence(userId: 'u1', startOffset: 5, endOffset: 7),
        ],
      );
      expect(withMentions.toJson(), {
        'body': 'baru @a',
        'mentions': [
          {'user_id': 'u1', 'start_offset': 5, 'end_offset': 7},
        ],
      });

      const cleared = UpdateCommentDto(body: 'tanpa mention');
      expect(cleared.toJson(), {'body': 'tanpa mention', 'mentions': []});
    });

    test('commerce-reference serializes mentions on the same request', () {
      const request = CreateCommerceReferenceCommentDto(
        resourceReference: ResourceReferenceRequest(
          resourceType: 'for_sale',
          resourceId: 'fps-1',
        ),
        body: 'cek @a',
        mentions: [
          MentionOccurrence(userId: 'u1', startOffset: 4, endOffset: 6),
        ],
      );
      final json = request.toJson();
      expect(json['mentions'], [
        {'user_id': 'u1', 'start_offset': 4, 'end_offset': 6},
      ]);
      final ref = json['resource_reference'] as Map<String, dynamic>;
      expect(ref['resource_type'], 'for_sale');
      expect(ref['resource_id'], 'fps-1');

      const withoutMentions = CreateCommerceReferenceCommentDto(
        resourceReference: ResourceReferenceRequest(
          resourceType: 'for_sale',
          resourceId: 'fps-1',
        ),
      );
      expect(withoutMentions.toJson().containsKey('mentions'), isFalse);
    });
  });

  group('Comment read contract', () {
    test('parses every occurrence and preserves repeated users/order', () {
      final dto = CommentDto.fromJson(
        _commentJson(
          mentions: [
            {
              'user_id': 'u1',
              'username': 'alice',
              'avatar_url': 'https://cdn/a.jpg',
              'lifecycle': 'active',
              'start_offset': 4,
              'end_offset': 6,
            },
            {
              'user_id': 'u2',
              'username': 'bob',
              'avatar_url': null,
              'lifecycle': 'unavailable',
              'start_offset': 7,
              'end_offset': 9,
            },
            {
              'user_id': 'u1',
              'username': 'alice',
              'avatar_url': 'https://cdn/a.jpg',
              'lifecycle': 'active',
              'start_offset': 10,
              'end_offset': 12,
            },
          ],
        ),
      );

      expect(dto.mentions, hasLength(3));
      expect(dto.mentions.map((m) => m.userId), ['u1', 'u2', 'u1']);
      expect(dto.mentions[0].startOffset, 4);
      expect(dto.mentions[1].lifecycle, 'unavailable');
      expect(dto.mentions[2].startOffset, 10);

      final entity = CommentMapper.toEntity(dto);
      expect(entity.mentions, hasLength(3));
      expect(entity.mentions[1].userId, 'u2');
      expect(entity.mentions[1].lifecycle, 'unavailable');
      expect(CommentMapper.toDto(entity).mentions.map((m) => m.startOffset), [
        4,
        7,
        10,
      ]);
    });

    test('missing mentions parse as an empty list (no legacy fallback)', () {
      final dto = CommentDto.fromJson({
        'id': 'comment-1',
        'target_id': 'post-1',
        'author_id': 'author-1',
        'type': 'normal',
        'created_at': '2026-11-01T10:00:00.000Z',
      });
      expect(dto.mentions, isEmpty);
      expect(CommentMapper.toEntity(dto).mentions, isEmpty);
    });
  });

  group('Comment composer Mention contract', () {
    testWidgets('edit seeds existing occurrences and shifts their offsets', (
      tester,
    ) async {
      final api = _FakeApiClient();
      final controller = TextEditingController(text: '😀 @alice hi');
      List<MentionOccurrence>? latest;
      await tester.pumpWidget(
        _wrapMentionField(
          api: api,
          controller: controller,
          initialMentions: const [
            MentionOccurrence(userId: 'u1', startOffset: 2, endOffset: 8),
          ],
          onMentionsChanged: (mentions) => latest = List.of(mentions),
        ),
      );

      // Insert two UTF-16 units before the emoji. The existing occurrence must
      // survive and move by two code points, not be dropped.
      controller.text = 'X 😀 @alice hi';
      controller.selection = TextSelection.collapsed(
        offset: controller.text.length,
      );
      await tester.pump();
      await tester.pumpAndSettle();

      expect(latest, hasLength(1));
      expect(latest!.single.userId, 'u1');
      expect(latest!.single.startOffset, 4);
      expect(latest!.single.endOffset, 10);
    });

    testWidgets('typed @username alone never becomes a Mention', (
      tester,
    ) async {
      final api = _FakeApiClient(
        users: const [
          {'id': 'u1', 'username': 'alice'},
        ],
      );
      List<MentionOccurrence>? submitted;
      await tester.pumpWidget(
        _wrapComposer(
          api: api,
          onSubmit: (body, resource, mentions) async {
            submitted = mentions;
            return true;
          },
        ),
      );

      await tester.enterText(find.byType(TextField), '@alice hello');
      await tester.pump();
      await tester.tap(find.byKey(const ValueKey('comment-send-button')));
      await tester.pump();
      await tester.pump();

      expect(submitted, isNotNull);
      expect(
        submitted,
        isEmpty,
        reason: 'text typed without autocomplete selection is not a Mention',
      );
    });

    testWidgets('autocomplete selection sends user_id + Unicode offsets', (
      tester,
    ) async {
      final api = _FakeApiClient(
        users: const [
          {'id': 'u1', 'username': 'alice'},
        ],
      );
      List<MentionOccurrence>? submitted;
      await tester.pumpWidget(
        _wrapComposer(
          api: api,
          onSubmit: (body, resource, mentions) async {
            submitted = mentions;
            return true;
          },
        ),
      );

      final field = find.byType(TextField);
      await tester.tap(field);
      await tester.enterText(field, '😀 @ali');
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pumpAndSettle();
      final suggestion = find.text('@alice');
      expect(suggestion, findsWidgets);
      await tester.tap(suggestion.first);
      await tester.pump();
      await tester.pumpAndSettle();

      await tester.tap(find.byKey(const ValueKey('comment-send-button')));
      await tester.pump();
      await tester.pump();

      expect(submitted, hasLength(1));
      expect(submitted!.single.userId, 'u1');
      expect(
        submitted!.single.startOffset,
        2,
        reason: 'emoji + space are 2 code points, not 3 UTF-16 units',
      );
      expect(submitted!.single.endOffset, 8);
    });

    testWidgets('commerce-reference submission carries the same occurrences', (
      tester,
    ) async {
      final api = _FakeApiClient(
        users: const [
          {'id': 'u1', 'username': 'alice'},
        ],
      );
      List<MentionOccurrence>? submitted;
      ResourceIdentity? submittedResource;
      await tester.pumpWidget(
        _wrapComposer(
          api: api,
          initialResource: const ResourceIdentity(
            resourceType: ResourceType.forSale,
            resourceId: 'fps-1',
          ),
          onSubmit: (body, resource, mentions) async {
            submitted = mentions;
            submittedResource = resource;
            return true;
          },
        ),
      );

      await _selectAutocomplete(tester, '@ali');
      await tester.tap(find.byKey(const ValueKey('comment-send-button')));
      await tester.pump();
      await tester.pump();

      expect(submittedResource, isNotNull);
      expect(submitted, hasLength(1));
      expect(submitted!.single.userId, 'u1');
      expect(submitted!.single.startOffset, 0);
      expect(submitted!.single.endOffset, 6);
    });
  });
}

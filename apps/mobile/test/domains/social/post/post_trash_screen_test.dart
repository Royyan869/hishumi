import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/data/mappers/post_mapper.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:intl/date_symbol_data_local.dart';

class _FakeTrashRepository implements PostRepository {
  _FakeTrashRepository({
    Result<PostTrashPage>? pageResult,
    Result<void>? restoreResult,
    Result<void>? permanentDeleteResult,
    this.pageFuture,
  }) : pageResult =
           pageResult ??
           Result.success(
             const PostTrashPage(
               items: <TrashPost>[],
               hasMore: false,
               nextCursor: null,
             ),
           ),
       restoreResult = restoreResult ?? Result.success(null),
       permanentDeleteResult = permanentDeleteResult ?? Result.success(null);

  Result<PostTrashPage> pageResult;
  final Result<void> restoreResult;
  final Result<void> permanentDeleteResult;
  final Future<Result<PostTrashPage>>? pageFuture;

  int getTrashCalls = 0;
  int restoreCalls = 0;
  int permanentDeleteCalls = 0;
  String? lastMutationId;

  @override
  Future<Result<PostTrashPage>> getTrashPosts({
    int limit = 20,
    String? cursor,
  }) {
    getTrashCalls++;
    final pending = pageFuture;
    if (pending != null) return pending;
    return Future<Result<PostTrashPage>>.value(pageResult);
  }

  @override
  Future<Result<void>> restorePost(String postId) async {
    restoreCalls++;
    lastMutationId = postId;
    return restoreResult;
  }

  @override
  Future<Result<void>> deletePostPermanently(String postId) async {
    permanentDeleteCalls++;
    lastMutationId = postId;
    return permanentDeleteResult;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Post _post(String id, String caption, {List<MediaEntity> media = const []}) {
  return Post(
    id: id,
    post: caption,
    authorId: 'owner',
    status: PostStatus.deleted,
    media: media,
    engagement: const PostEngagement(),
    createdAt: DateTime.utc(2026),
    updatedAt: DateTime.utc(2026),
  );
}

MediaEntity _media(
  String id, {
  String? thumbnailUrl,
  MediaType type = MediaType.image,
}) {
  return MediaEntity(
    id: id,
    originalUrl: 'https://cdn.example.test/$id/original.jpg',
    type: type,
    createdAt: DateTime.utc(2026),
    variants: {'thumbnail': ?thumbnailUrl},
  );
}

TrashPost _trashPost(
  String id,
  String caption, {
  List<MediaEntity> media = const [],
}) {
  final deletedAt = DateTime.now().subtract(const Duration(days: 2));
  return TrashPost(
    post: _post(id, caption, media: media),
    deletedAt: deletedAt,
    expiresAt: deletedAt.add(const Duration(days: 30)),
  );
}

/// The flat wire item emitted by the backend for one Trash row
/// (`TrashPostResponse` = PostResponse + retention facts).
String _trashItemWire(
  String id, {
  String caption = '',
  List<Map<String, dynamic>> media = const [],
}) {
  return jsonEncode({
    'id': id,
    'author_id': 'owner',
    'caption': caption,
    'media': media,
    'visibility': 'public',
    'status': 'removed',
    'lifecycle': 'removed',
    'created_at': '2026-01-01T00:00:00Z',
    'updated_at': '2026-01-01T00:00:00Z',
    'deleted_at': '2026-01-02T00:00:00Z',
    'expires_at': '2026-02-01T00:00:00Z',
  });
}

/// Parse the same path the repository uses: Trash wire -> DTO -> entity.
TrashPost _parseTrashWire(String rawJson) {
  final dto = TrashPostDto.fromJson(
    jsonDecode(rawJson) as Map<String, dynamic>,
  );
  return TrashPost(
    post: PostMapper.toEntity(dto.post),
    deletedAt: dto.deletedAt,
    expiresAt: dto.expiresAt,
  );
}

Map<String, dynamic> _imageMediaWire({String? thumbnailUrl}) {
  return {
    'id': 'm1',
    'url': 'https://cdn.example.test/images/content/p1.jpg',
    'type': 'image',
    'position': 0,
    // No blurhash: the widget assertions target the thumbnail URL, and the
    // blurhash widget would open a real NetworkImage in the test environment.
    'width': 1080,
    'height': 1350,
    'status': 'ready',
    'thumbnail_url': ?thumbnailUrl,
  };
}

Map<String, dynamic> _videoMediaWire({String? thumbnailUrl}) {
  return {
    'id': 'm1',
    'url': 'https://cdn.example.test/videos/content/p1.mp4',
    'type': 'video',
    'position': 0,
    'duration_ms': 12000,
    'width': 1080,
    'height': 1920,
    'status': 'ready',
    'thumbnail_url': ?thumbnailUrl,
  };
}

Future<void> _pump(
  WidgetTester tester,
  _FakeTrashRepository repository, {
  ThemeData? theme,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [postRepositoryProvider.overrideWithValue(repository)],
      child: MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        theme: theme ?? AppTheme.lightTheme,
        home: const PostTrashScreen(),
      ),
    ),
  );
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets('shows loading then the owner trash list', (tester) async {
    final completer = Completer<Result<PostTrashPage>>();
    final repository = _FakeTrashRepository(pageFuture: completer.future);

    await _pump(tester, repository);
    expect(find.byType(LoadingIndicator), findsOneWidget);

    completer.complete(
      Result.success(
        PostTrashPage(
          items: [_trashPost('p1', 'Post pertama')],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('Post pertama'), findsOneWidget);
    expect(find.text('Pulihkan'), findsOneWidget);
    expect(find.text('Hapus permanen'), findsOneWidget);
  });

  testWidgets('text-only post renders no media slot or media placeholder', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [_trashPost('p1', 'Post tanpa media')],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository);
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('trash-media-p1')), findsNothing);
    expect(find.byType(AppImage), findsNothing);
    expect(find.byIcon(Icons.photo_outlined), findsNothing);
    expect(find.byIcon(Icons.broken_image_outlined), findsNothing);
    expect(find.text('Post tanpa media'), findsOneWidget);
    expect(find.textContaining('Dihapus'), findsOneWidget);
    expect(find.text('Pulihkan'), findsOneWidget);
    expect(find.text('Hapus permanen'), findsOneWidget);
  });

  testWidgets('media post renders the actual thumbnail at a 4:5 ratio', (
    tester,
  ) async {
    const thumbnailUrl =
        'https://cdn.example.test/images/medium/trash-thumbnail.jpg';
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [
            _trashPost(
              'p1',
              'Post dengan media',
              media: [
                _media('m1', thumbnailUrl: thumbnailUrl),
                _media('m2'),
              ],
            ),
          ],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository);
    await tester.pump();
    await tester.pump();

    expect(find.byKey(const ValueKey('trash-media-p1')), findsOneWidget);
    final frame = tester.widget<AspectRatio>(
      find.byKey(const ValueKey('trash-media-p1')),
    );
    expect(frame.aspectRatio, 4 / 5);

    final image = tester.widget<AppImage>(find.byType(AppImage));
    expect(image.imageUrl, thumbnailUrl);
    expect(image.fit, BoxFit.cover);
    expect(find.text('Post dengan media'), findsOneWidget);
    expect(find.text('2 media'), findsOneWidget);
    expect(find.text('Pulihkan'), findsOneWidget);
    expect(find.text('Hapus permanen'), findsOneWidget);
  });

  testWidgets('media-only post keeps a complete card without empty copy', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [
            _trashPost(
              'p1',
              '',
              media: [_media('m1', thumbnailUrl: 'https://cdn.example.test/a')],
            ),
          ],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository);
    await tester.pump();
    await tester.pump();

    expect(find.byKey(const ValueKey('trash-media-p1')), findsOneWidget);
    expect(find.text('Tanpa teks'), findsNothing);
    expect(find.textContaining('Dihapus'), findsOneWidget);
    expect(find.text('Pulihkan'), findsOneWidget);
    expect(find.text('Hapus permanen'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('dark mode renders both card shapes with theme ink', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [
            _trashPost('p1', 'Post teks'),
            _trashPost(
              'p2',
              'Post media',
              media: [
                _media('m1', thumbnailUrl: 'https://cdn.example.test/dark.jpg'),
              ],
            ),
          ],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository, theme: AppTheme.darkTheme);
    await tester.pump();
    await tester.pump();

    final darkScheme = AppTheme.darkTheme.colorScheme;
    expect(find.byKey(const ValueKey('trash-media-p2')), findsOneWidget);
    expect(find.byKey(const ValueKey('trash-media-p1')), findsNothing);
    expect(
      tester.widget<Text>(find.text('Post teks')).style?.color,
      darkScheme.onSurface,
    );
    expect(
      tester.widget<Text>(find.textContaining('Dihapus').first).style?.color,
      darkScheme.onSurfaceVariant,
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('mixed cards fit a 320px screen without overflow', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(320, 720);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);

    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [
            _trashPost(
              'p1',
              'Post teks yang cukup panjang untuk menguji pemotongan baris '
                  'pada layar sempit tanpa membuat kartu kehilangan aksi.',
            ),
            _trashPost(
              'p2',
              '',
              media: [
                _media(
                  'm1',
                  thumbnailUrl: 'https://cdn.example.test/narrow.jpg',
                ),
              ],
            ),
          ],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository);
    await tester.pump();
    await tester.pump();

    expect(find.byKey(const ValueKey('trash-media-p1')), findsNothing);
    expect(find.byKey(const ValueKey('trash-media-p2')), findsOneWidget);
    expect(find.text('Pulihkan'), findsNWidgets(2));
    expect(find.text('Hapus permanen'), findsNWidgets(2));
    expect(tester.takeException(), isNull);
  });

  testWidgets('restore removes the item after a successful API call', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [_trashPost('p1', 'Post pertama')],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository);
    await tester.pumpAndSettle();

    await tester.tap(find.text('Pulihkan'));
    await tester.pumpAndSettle();

    expect(repository.restoreCalls, 1);
    expect(repository.lastMutationId, 'p1');
    expect(find.text('Post pertama'), findsNothing);
    expect(find.text('Sampah kosong'), findsOneWidget);
  });

  testWidgets('permanent delete requires confirmation and removes the item', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [_trashPost('p1', 'Post pertama')],
          hasMore: false,
          nextCursor: null,
        ),
      ),
    );

    await _pump(tester, repository);
    await tester.pumpAndSettle();

    await tester.tap(find.text('Hapus permanen'));
    await tester.pumpAndSettle();

    // Confirmation dialog is present; nothing is deleted yet.
    expect(find.text('Hapus permanen Post?'), findsOneWidget);
    expect(repository.permanentDeleteCalls, 0);

    await tester.tap(find.text('Hapus permanen').last);
    await tester.pumpAndSettle();

    expect(repository.permanentDeleteCalls, 1);
    expect(repository.lastMutationId, 'p1');
    expect(find.text('Post pertama'), findsNothing);
  });

  testWidgets('failed delete keeps the item and shows feedback', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.success(
        PostTrashPage(
          items: [_trashPost('p1', 'Post pertama')],
          hasMore: false,
          nextCursor: null,
        ),
      ),
      permanentDeleteResult: Result.error('gagal'),
    );

    await _pump(tester, repository);
    await tester.pumpAndSettle();

    await tester.tap(find.text('Hapus permanen'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Hapus permanen').last);
    await tester.pumpAndSettle();

    expect(repository.permanentDeleteCalls, 1);
    expect(find.text('Post pertama'), findsOneWidget);
  });

  testWidgets('renders the empty state when Trash has no items', (
    tester,
  ) async {
    final repository = _FakeTrashRepository();

    await _pump(tester, repository);
    await tester.pumpAndSettle();

    expect(find.text('Sampah kosong'), findsOneWidget);
  });

  testWidgets('renders the error state and retries through the same loader', (
    tester,
  ) async {
    final repository = _FakeTrashRepository(
      pageResult: Result.error('gagal memuat'),
    );

    await _pump(tester, repository);
    await tester.pumpAndSettle();

    expect(find.byType(PageErrorState), findsOneWidget);

    repository.pageResult = Result.success(
      PostTrashPage(
        items: [_trashPost('p1', 'Post pertama')],
        hasMore: false,
        nextCursor: null,
      ),
    );

    await tester.tap(find.byIcon(Icons.refresh));
    await tester.pumpAndSettle();

    expect(repository.getTrashCalls, 2);
    expect(find.text('Post pertama'), findsOneWidget);
  });

  group('Trash media wire contract', () {
    const imageThumb = 'https://cdn.example.test/images/content/medium/p1.jpg';
    const videoPoster = 'https://cdn.example.test/videos/content/p1_poster.jpg';

    test('MediaDto parses thumbnail_url and never camelCase thumbnailUrl', () {
      final snake = MediaDto.fromJson(
        jsonDecode(
              '{"url":"https://cdn.example.test/images/content/p1.jpg",'
              '"type":"image","thumbnail_url":"$imageThumb"}',
            )
            as Map<String, dynamic>,
      );
      expect(snake.thumbnailUrl, imageThumb);
      expect(snake.toJson()['thumbnail_url'], imageThumb);
      expect(snake.toJson().containsKey('thumbnailUrl'), isFalse);

      final camel = MediaDto.fromJson(
        jsonDecode(
              '{"url":"https://cdn.example.test/images/content/p1.jpg",'
              '"type":"image","thumbnailUrl":"https://cdn.example.test/wrong.jpg"}',
            )
            as Map<String, dynamic>,
      );
      expect(camel.thumbnailUrl, isNull);
    });

    testWidgets('image thumbnail_url becomes the rendered Trash preview', (
      tester,
    ) async {
      final item = _parseTrashWire(
        _trashItemWire(
          'p1',
          caption: 'Post gambar',
          media: [_imageMediaWire(thumbnailUrl: imageThumb)],
        ),
      );

      final media = item.post.media.single;
      expect(media.variants['thumbnail'], imageThumb);
      expect(media.thumbnailUrl, imageThumb);

      final repository = _FakeTrashRepository(
        pageResult: Result.success(
          PostTrashPage(items: [item], hasMore: false, nextCursor: null),
        ),
      );

      await _pump(tester, repository);
      await tester.pump();
      await tester.pump();

      final frame = tester.widget<AspectRatio>(
        find.byKey(const ValueKey('trash-media-p1')),
      );
      expect(frame.aspectRatio, 4 / 5);

      final image = tester.widget<AppImage>(find.byType(AppImage));
      expect(image.imageUrl, imageThumb);
      expect(image.fit, BoxFit.cover);
    });

    testWidgets('video poster thumbnail_url becomes the Trash preview', (
      tester,
    ) async {
      final item = _parseTrashWire(
        _trashItemWire(
          'p1',
          caption: 'Post video',
          media: [_videoMediaWire(thumbnailUrl: videoPoster)],
        ),
      );

      final media = item.post.media.single;
      expect(media.type, MediaType.video);
      expect(media.variants['thumbnail'], videoPoster);
      expect(media.thumbnailUrl, videoPoster);
      expect(media.originalUrl, endsWith('.mp4'));

      final repository = _FakeTrashRepository(
        pageResult: Result.success(
          PostTrashPage(items: [item], hasMore: false, nextCursor: null),
        ),
      );

      await _pump(tester, repository);
      await tester.pump();
      await tester.pump();

      final image = tester.widget<AppImage>(find.byType(AppImage));
      expect(image.imageUrl, videoPoster);
      expect(image.imageUrl, isNot(contains('.mp4')));
    });

    testWidgets('video without thumbnail_url never reaches the image decoder', (
      tester,
    ) async {
      final item = _parseTrashWire(
        _trashItemWire(
          'p1',
          caption: 'Video tanpa poster',
          media: [_videoMediaWire()],
        ),
      );

      final media = item.post.media.single;
      expect(media.type, MediaType.video);
      expect(media.thumbnailUrl, isNull);
      expect(media.originalUrl, endsWith('.mp4'));

      final repository = _FakeTrashRepository(
        pageResult: Result.success(
          PostTrashPage(items: [item], hasMore: false, nextCursor: null),
        ),
      );

      await _pump(tester, repository);
      await tester.pump();
      await tester.pump();

      expect(find.byType(AppImage), findsNothing);
      expect(find.byIcon(Icons.play_circle_fill), findsOneWidget);
      expect(tester.takeException(), isNull);
    });

    testWidgets('wire item without media renders no media frame', (
      tester,
    ) async {
      final item = _parseTrashWire(
        _trashItemWire('p1', caption: 'Tanpa media'),
      );
      expect(item.post.media, isEmpty);

      final repository = _FakeTrashRepository(
        pageResult: Result.success(
          PostTrashPage(items: [item], hasMore: false, nextCursor: null),
        ),
      );

      await _pump(tester, repository);
      await tester.pumpAndSettle();

      expect(find.byKey(const ValueKey('trash-media-p1')), findsNothing);
      expect(find.byType(AppImage), findsNothing);
      expect(find.text('Tanpa media'), findsOneWidget);
    });
  });
}

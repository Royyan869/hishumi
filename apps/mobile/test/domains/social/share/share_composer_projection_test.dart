import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_source_preview_card.dart';
import 'package:hishumi/domains/social/share/domain/domain.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_providers.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/share_as_post_dialog.dart';
import 'package:hishumi/domains/social/share/presentation/widgets/share_projection_preview.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

/// The Share composer preview must be the CANONICAL projection card, fed by the
/// canonical projection endpoint — the same renderer the Feed uses — and a
/// TOMBSTONE must never block publication.
void main() {
  // Public original is the precondition for the "tombstone still shareable"
  // case below; a non-public/unknown Post now fails closed by design.
  final target = ShareTarget(
    id: '11111111-1111-1111-1111-111111111111',
    type: ExternalShareType.post,
    title: 'Preview',
    description: 'desc',
    originalVisibility: 'public',
  );

  Widget wrap(Widget child, ShareRepository repository) {
    return ProviderScope(
      overrides: [shareRepositoryProvider.overrideWithValue(repository)],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        // The canonical projection cards (especially the TOMBSTONE shell, which
        // reserves a 4:5 media frame) require a scrollable/bounded parent — in
        // the real app every host is scrollable (AppBottomSheetBase wraps sheet
        // content in a SingleChildScrollView, ShareAsPostDialog in its own).
        // The test harness must give them the same contract instead of a bare
        // 600px Scaffold body, which overflows.
        home: Scaffold(body: SingleChildScrollView(child: child)),
      ),
    );
  }

  testWidgets(
    'renders the canonical projection card for a LIVE content target',
    (tester) async {
      await tester.pumpWidget(
        wrap(
          ShareProjectionPreview(target: target),
          _FakeShareRepository(projection: _liveContentProjection()),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byKey(PostSourcePreviewCard.cardKey), findsOneWidget);
      expect(find.byKey(ShareProjectionPreview.errorKey), findsNothing);
    },
  );

  testWidgets('renders the canonical unavailable card for a TOMBSTONE target', (
    tester,
  ) async {
    await tester.pumpWidget(
      wrap(
        ShareProjectionPreview(target: target),
        _FakeShareRepository(projection: _tombstoneProjection()),
      ),
    );
    await tester.pumpAndSettle();

    // Canonical tombstone treatment (no source-preview card), and no error.
    expect(find.byKey(PostSourcePreviewCard.cardKey), findsNothing);
    expect(find.byKey(ShareProjectionPreview.errorKey), findsNothing);
    expect(find.text('Tidak tersedia'), findsWidgets);
  });

  testWidgets('a fetch failure is an ERROR state, never a fake tombstone', (
    tester,
  ) async {
    await tester.pumpWidget(
      wrap(
        ShareProjectionPreview(target: target),
        _FakeShareRepository(error: 'backend unreachable'),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(ShareProjectionPreview.errorKey), findsOneWidget);
    expect(find.text('Gagal memuat pratinjau'), findsOneWidget);
    // The failure must NOT be rendered as an unavailable resource.
    expect(find.text('TOMBSTONE'), findsNothing);
    expect(find.byKey(PostSourcePreviewCard.cardKey), findsNothing);
  });

  testWidgets('TOMBSTONE does not block the Share-to-Feed publication CTA', (
    tester,
  ) async {
    await tester.pumpWidget(
      wrap(
        ShareAsPostDialog(target: target),
        _FakeShareRepository(projection: _tombstoneProjection()),
      ),
    );
    await tester.pumpAndSettle();

    final publishButton = tester.widget<ElevatedButton>(
      find.widgetWithText(ElevatedButton, 'Bagikan ke Feed'),
    );
    expect(
      publishButton.onPressed,
      isNotNull,
      reason: 'a tombstoned target stays shareable — only the preview changes',
    );
  });

  test('SharePreviewCard is deleted (one renderer only)', () {
    expect(
      File(
        'lib/domains/social/share/presentation/widgets/share_preview_card.dart',
      ).existsSync(),
      isFalse,
      reason:
          'the composer must not own a second preview card; it renders '
          'PostResourceProjectionCard',
    );
  });
}

Map<String, dynamic> _liveContentProjection() => {
  'state': 'LIVE',
  'resource_type': 'post',
  'resource_id': '11111111-1111-1111-1111-111111111111',
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': false,
    'can_manage': false,
    'blocked_by_tombstone': false,
  },
  'post': {
    'caption': 'Konten contoh',
    'media': <dynamic>[],
    'lifecycle': 'active',
    'created_at': '2026-10-18T00:00:00Z',
    'author': {
      'id': '22222222-2222-2222-2222-222222222222',
      'username': 'budi',
      'lifecycle': 'active',
    },
  },
};

Map<String, dynamic> _tombstoneProjection() => {
  'state': 'TOMBSTONE',
  'resource_type': 'post',
  'resource_id': '11111111-1111-1111-1111-111111111111',
  'viewer_capabilities': {
    'can_view': false,
    'can_interact': false,
    'can_manage': false,
    'blocked_by_tombstone': true,
  },
};

/// Minimal repository double: only the projection read is exercised.
class _FakeShareRepository implements ShareRepository {
  _FakeShareRepository({Map<String, dynamic>? projection, String? error})
    : _projection = projection,
      _error = error;

  final Map<String, dynamic>? _projection;
  final String? _error;

  @override
  Future<Result<ResourceProjection>> fetchResourceProjection({
    required ShareTarget target,
  }) async {
    final error = _error;
    if (error != null) {
      return Result.error(error);
    }
    return Result.success(ResourceProjection.fromJson(_projection!));
  }

  @override
  Future<Result<ShareResult>> shareViaExternal({
    required ShareTarget target,
    required ShareDestinationType destination,
    required String shareText,
  }) async => Result.success(ShareResult.success(destination));

  @override
  Future<Result<String>> shareAsPost({
    required ShareTarget target,
    String? caption,
  }) async => Result.success('post-id');

  @override
  Future<Result<ShareResult>> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  }) async =>
      Result.success(ShareResult.success(ShareDestinationType.sendToChat));

  @override
  Future<Result<ShareResult>> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  }) async =>
      Result.success(ShareResult.success(ShareDestinationType.sendToChat));
}

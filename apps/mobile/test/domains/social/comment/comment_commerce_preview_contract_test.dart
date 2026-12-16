import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';
import 'package:hishumi/domains/social/comment/data/mappers/comment_mapper.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/comment_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/object/presentation/widgets/object_preview_card.dart';

/// Canonical fixtures — the wire shapes the backend projection authority emits
/// for a commerce-reference comment (see CommentResponse.resource_projection).
/// Product attributes live on the payload; a TOMBSTONE carries no payload but
/// always keeps the id.
Map<String, dynamic> _liveEnvelope(String resourceType, String id) => {
  'state': 'LIVE',
  'resource_type': resourceType,
  'resource_id': id,
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': true,
    'blocked_by_tombstone': false,
  },
};

Map<String, dynamic> _tombstoneEnvelope(String resourceType, String id) => {
  'state': 'TOMBSTONE',
  'resource_type': resourceType,
  'resource_id': id,
  'viewer_capabilities': {
    'can_view': false,
    'can_interact': false,
    'blocked_by_tombstone': true,
  },
};

ResourceProjection _forSaleProjection({
  String id = 'sale-1',
  String state = 'LIVE',
  bool negotiationEnabled = true,
}) {
  if (state == 'TOMBSTONE') {
    return ResourceProjection.fromJson(_tombstoneEnvelope('for_sale', id));
  }
  return ResourceProjection.fromJson({
    ..._liveEnvelope('for_sale', id),
    'for_sale': {
      'title': 'Kohaku 50cm',
      'media': <Map<String, dynamic>>[],
      'price': {'amount': 500000, 'currency': 'IDR'},
      'status': 'active',
      'quantity_available': 3,
      'negotiation_enabled': negotiationEnabled,
      'seller': {
        'user': {'id': 'seller-1', 'username': 'seller'},
      },
    },
  });
}

ResourceProjection _auctionProjection({String id = 'auction-1'}) {
  return ResourceProjection.fromJson({
    ..._liveEnvelope('auction', id),
    'auction': const {
      'title': 'Lelang Kohaku',
      'media': <Map<String, dynamic>>[],
      'end_at': '2026-10-01T00:00:00Z',
      'lifecycle': 'active',
      'current_bid': 150000,
      'seller': {
        'user': {'id': 'seller-1', 'username': 'seller'},
      },
    },
  });
}

Comment _commerceComment(ResourceProjection projection) {
  return Comment(
    id: 'c1',
    authorId: 'u1',
    postId: 'content-1',
    authorUsername: 'seller',
    type: 'commerce_reference',
    body: 'cek listing',
    createdAt: DateTime.utc(2026, 1, 1),
    reference: ShareReference.forSale(
      forSaleId: projection.resourceId,
      title: 'snapshot-title',
    ),
    resourceProjection: projection,
  );
}

/// Locations the real router visited, plus the path parameters each detail
/// route received — the proof that the card hands the projection's identity to
/// the canonical destination instead of composing a route of its own.
class _RouteLog {
  final List<String> locations = <String>[];
  final List<Map<String, String>> parameters = <Map<String, String>>[];
}

Widget _wrap(CommentCard card, {_RouteLog? log}) => ProviderScope(
  child: MaterialApp.router(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    routerConfig: GoRouter(
      initialLocation: '/comment/post/content-1',
      routes: [
        GoRoute(
          path: '/comment/post/:postId',
          // The production surface is a ListView — scrollable, unbounded height.
          builder: (context, state) =>
              Scaffold(body: SingleChildScrollView(child: card)),
        ),
        GoRoute(
          path: RoutePaths.forSaleDetail,
          builder: (context, state) {
            log?.locations.add(state.uri.toString());
            log?.parameters.add(state.pathParameters);
            return const Scaffold(body: Text('for-sale-detail'));
          },
        ),
        GoRoute(
          path: RoutePaths.auctionDetails,
          builder: (context, state) {
            log?.locations.add(state.uri.toString());
            log?.parameters.add(state.pathParameters);
            return const Scaffold(body: Text('auction-detail'));
          },
        ),
      ],
    ),
  ),
);

void main() {
  group('comment commerce reference identity', () {
    test('backend wire fixed_price_sale maps to canonical object type', () {
      final ref = ShareReference.fromJson(const {
        'targetType': 'for_sale',
        'targetId': 'sale-1',
        'preview': {
          'title': 'Kohaku 50cm',
          'imageUrl': 'https://example.com/sale.jpg',
          'isAvailable': true,
          'isSold': false,
          'isClosed': false,
          'isDeleted': false,
        },
      });

      expect(ref.targetType, ShareTargetType.forSale);
      expect(ref.objectType, 'for_sale');
    });

    test('rejected legacy target type fails closed (zero-legacy)', () {
      expect(
        () => ShareReference.fromJson(const {
          'targetType': 'forSale',
          'targetId': 'sale-1',
          'preview': {'title': 'x'},
        }),
        throwsA(isA<FormatException>()),
      );
    });
  });

  group('create response maps into the FE model', () {
    test('commerce create response maps reference and projection intact', () {
      final projection = _forSaleProjection();
      final dto = CommentDto.fromJson({
        'id': 'c1',
        'target_id': 'post-1',
        'author_id': 'seller-1',
        'author_username': 'seller',
        'type': 'commerce_reference',
        'reference': {'targetType': 'for_sale', 'targetId': 'sale-1'},
        'resource_projection': projection.toJson(),
        'created_at': '2026-01-01T00:00:00.000Z',
      });

      final entity = CommentMapper.toEntity(dto);

      expect(entity.type, 'commerce_reference');
      expect(entity.reference?.targetId, 'sale-1');
      expect(entity.resourceProjection?.resourceId, 'sale-1');
      expect(
        entity.resourceProjection?.resourceType,
        ResourceProjectionType.forSale,
      );
      expect(entity.media, isEmpty);
    });
  });

  group('comment resource projection contract', () {
    testWidgets('commerce comment renders the canonical projection envelope', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          CommentCard(
            comment: _commerceComment(_forSaleProjection()),
            userName: '@seller',
          ),
        ),
      );
      await tester.pumpAndSettle();

      expect(find.byType(PostResourceProjectionCard), findsOneWidget);
      expect(find.text('Kohaku 50cm'), findsOneWidget);

      // Negative proof: the comment surface must never fall back to the
      // legacy snapshot/detail-endpoint card.
      expect(find.byType(ObjectPreviewCard), findsNothing);
    });

    testWidgets(
      'for-sale attachment opens /for-sale/<id> with the canonical resource id',
      (tester) async {
        final log = _RouteLog();
        await tester.pumpWidget(
          _wrap(
            CommentCard(
              comment: _commerceComment(_forSaleProjection()),
              userName: '@seller',
            ),
            log: log,
          ),
        );
        await tester.pumpAndSettle();

        await tester.tap(find.byType(PostResourceProjectionCard));
        await tester.pumpAndSettle();

        expect(log.locations, <String>['/for-sale/sale-1']);
        expect(log.parameters.single['forSaleId'], 'sale-1');
        expect(find.text('for-sale-detail'), findsOneWidget);
      },
    );

    testWidgets(
      'auction attachment opens /auction/<id> with the canonical resource id',
      (tester) async {
        final log = _RouteLog();
        await tester.pumpWidget(
          _wrap(
            CommentCard(
              comment: _commerceComment(_auctionProjection()),
              userName: '@seller',
            ),
            log: log,
          ),
        );
        await tester.pumpAndSettle();

        expect(find.text('Lelang Kohaku'), findsOneWidget);

        await tester.tap(find.byType(PostResourceProjectionCard));
        await tester.pumpAndSettle();

        expect(log.locations, <String>['/auction/auction-1']);
        expect(log.parameters.single['auctionId'], 'auction-1');
        expect(find.text('auction-detail'), findsOneWidget);
      },
    );

    testWidgets(
      'the generic product reference renders the Nego product attribute',
      (tester) async {
        await tester.pumpWidget(
          _wrap(
            CommentCard(
              comment: _commerceComment(
                _forSaleProjection(negotiationEnabled: true),
              ),
              userName: '@seller',
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.text('Nego'), findsOneWidget);

        await tester.pumpWidget(
          _wrap(
            CommentCard(
              comment: _commerceComment(
                _forSaleProjection(negotiationEnabled: false),
              ),
              userName: '@seller',
            ),
          ),
        );
        await tester.pumpAndSettle();
        expect(find.text('Nego'), findsNothing);
      },
    );

    testWidgets(
      'TOMBSTONE envelope disables attachment navigation (fail-closed)',
      (tester) async {
        final log = _RouteLog();
        await tester.pumpWidget(
          _wrap(
            CommentCard(
              comment: _commerceComment(_forSaleProjection(state: 'TOMBSTONE')),
              userName: '@seller',
            ),
            log: log,
          ),
        );
        await tester.pumpAndSettle();

        await tester.tap(find.byType(PostResourceProjectionCard));
        await tester.pumpAndSettle();

        expect(
          log.locations,
          isEmpty,
          reason: 'a tombstoned resource is never tappable',
        );
        expect(find.byType(ObjectPreviewCard), findsNothing);
      },
    );
  });

  // The legacy chat path this file used to exercise — a per-row client-side
  // resolver (`objectPreviewProvider` keyed on a client-built `ObjectReference`)
  // — is deleted; see `shared/object/reference_attachment_live_fetch_purge_test.dart`.
}

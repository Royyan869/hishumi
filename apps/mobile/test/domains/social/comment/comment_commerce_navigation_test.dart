// COMMENT COMMERCE NAVIGATION AUTHORITY.
//
// End-to-end proof on the REAL DiscussionScreen + REAL CommentCard + REAL
// GoRouter + REAL detail screens:
//
//   * tapping a For Sale projection opens `/for-sale/<projection.resourceId>`
//     and the For Sale detail loader receives exactly that id;
//   * tapping an Auction projection opens `/auction/<projection.resourceId>`
//     and the Auction detail loader receives exactly that id;
//   * a failed/absent detail load lands on the canonical error / not-found
//     surface (never an endless spinner);
//   * the obsolete `:fixedPriceSaleId` token has no active path left in the
//     comment domain and the Comment domain builds no Commerce route of its
//     own.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_providers.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/screens/auction_detail_screen.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart'
    show ForSale;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show forSaleDetailProvider;
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/screens/for_sale_detail_screen.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_providers.dart';
import 'package:hishumi/domains/social/comment/presentation/screens/discussion_screen.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

const String _postId = 'content-commerce-nav';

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

ResourceProjection _forSaleProjection(String id) =>
    ResourceProjection.fromJson({
      ..._liveEnvelope('for_sale', id),
      'for_sale': {
        'title': 'Kohaku 50cm',
        'media': <Map<String, dynamic>>[],
        'price': {'amount': 500000, 'currency': 'IDR'},
        'status': 'active',
        'quantity_available': 3,
        'negotiation_enabled': true,
        'seller': {
          'user': {'id': 'seller-1', 'username': 'seller'},
        },
      },
    });

ResourceProjection _auctionProjection(String id) =>
    ResourceProjection.fromJson({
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

Comment _commerceComment(ResourceProjection projection) => Comment(
  id: 'c1',
  authorId: 'u1',
  postId: _postId,
  authorUsername: 'seller',
  type: 'commerce_reference',
  body: 'cek listing',
  createdAt: DateTime.utc(2026, 1, 1),
  reference: ShareReference.forSale(
    forSaleId: projection.resourceId,
    title: 'attachment',
  ),
  resourceProjection: projection,
);

class _NavCommentRepository implements CommentRepository {
  _NavCommentRepository(this.seededComments);

  final List<Comment> seededComments;

  @override
  Future<Result<CommentPage>> getComments({
    required String targetId,
    required CommentTargetType targetType,
    String? cursor,
    int limit = 20,
  }) async {
    return Result.success(CommentPage(comments: seededComments));
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopPostRepository implements PostRepository {
  @override
  Future<Result<Post>> getPostById(String postId) async =>
      Result.error('commerce nav flow gate: content payload not seeded');

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _SignedOutAuthController extends AuthController {
  @override
  AuthState build() => AuthStateUnauthenticated();
}

/// The auction notifier reads the app logger at build time; tests must not
/// depend on main.dart's external wiring.
class _NoopLoggerService implements ILoggerService {
  const _NoopLoggerService();

  Result<void> _ok() => Result.success(null);

  @override
  Future<Result<void>> clearLogs() async => _ok();

  @override
  Future<Result<void>> debug(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();

  @override
  Future<void> debugCallingGetCurrentUser() async {}

  @override
  Future<void> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async {}

  @override
  Future<void> debugGetCurrentUserSuccess(
    String userId,
    bool isEmailVerified,
  ) async {}

  @override
  Future<void> debugRouterCheck(
    String userId,
    bool isEmailVerified,
    String location,
    bool isVerificationRoute,
  ) async {}

  @override
  Future<void> debugSync(String userId) async {}

  @override
  Future<void> debugSyncException(
    String userId,
    String errorMessage,
    String stackTrace,
  ) async {}

  @override
  Future<void> debugSyncFailed(String userId, String? errorMessage) async {}

  @override
  Future<void> debugSyncSuccess(String userId) async {}

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _ok();

  @override
  Future<Result<List<LogEntry>>> getLogs({
    LogLevel? minLevel,
    DateTime? startDate,
    DateTime? endDate,
    int? limit,
  }) async => Result.success(const <LogEntry>[]);

  @override
  Future<Result<void>> fatal(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _ok();

  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();

  @override
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}

  @override
  Future<Result<void>> setLogLevel(LogLevel level) async => _ok();

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _ok();
}

/// Fails the detail fetch while recording the id the loader received.
class _FailingAuctionRepository implements AuctionRepository {
  String? requestedId;

  @override
  Future<Result<Auction>> getAuctionById(String auctionId) async {
    requestedId = auctionId;
    return Result.error('auction backend unavailable');
  }

  @override
  Future<Result<List<AuctionBid>>> getAuctionBids({
    required String auctionId,
    int limit = 50,
  }) async => Result.success(const <AuctionBid>[]);

  @override
  Stream<Auction?> watchAuction(String auctionId) =>
      const Stream<Auction?>.empty();

  @override
  Stream<List<AuctionBid>> watchAuctionBids(
    String auctionId, {
    int limit = 50,
  }) => const Stream<List<AuctionBid>>.empty();

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Future<void> _pumpDiscussion(
  WidgetTester tester, {
  required Comment comment,
  Future<ForSale?> Function(Ref ref, String forSaleId)? loadForSale,
  AuctionRepository? auctionRepository,
}) async {
  final router = GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => const DiscussionScreen(postId: _postId),
      ),
      GoRoute(
        path: RoutePaths.forSaleDetail,
        builder: (context, state) =>
            ForSaleDetailScreen(forSaleId: state.pathParameters['forSaleId']!),
      ),
      GoRoute(
        path: RoutePaths.auctionDetails,
        builder: (context, state) =>
            AuctionDetailScreen(auctionId: state.pathParameters['auctionId']!),
      ),
    ],
  );

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        commentRepositoryProvider.overrideWithValue(
          _NavCommentRepository([comment]),
        ),
        postRepositoryProvider.overrideWithValue(_NoopPostRepository()),
        authControllerProvider.overrideWith(() => _SignedOutAuthController()),
        loggerServiceProvider.overrideWithValue(const _NoopLoggerService()),
        if (loadForSale != null)
          forSaleDetailProvider.overrideWith(loadForSale),
        auctionRepositoryProvider.overrideWithValue(
          auctionRepository ?? _FailingAuctionRepository(),
        ),
      ],
      child: MaterialApp.router(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        routerConfig: router,
        theme: AppTheme.lightTheme,
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 50));
}

void main() {
  testWidgets(
    'For Sale card opens the canonical detail with the projection id',
    (tester) async {
      String? loadedId;
      await _pumpDiscussion(
        tester,
        comment: _commerceComment(_forSaleProjection('sale-1')),
        loadForSale: (ref, id) async {
          loadedId = id;
          return null;
        },
      );

      await tester.tap(find.byType(PostResourceProjectionCard));
      await tester.pumpAndSettle();

      expect(loadedId, 'sale-1');
      expect(find.text('For Sale Tidak Ditemukan'), findsOneWidget);
      expect(
        find.byType(CircularProgressIndicator),
        findsNothing,
        reason: 'a resolved not-found state must never keep loading',
      );
    },
  );

  testWidgets(
    'For Sale detail load failure renders the canonical error state',
    (tester) async {
      await _pumpDiscussion(
        tester,
        comment: _commerceComment(_forSaleProjection('sale-1')),
        loadForSale: (ref, id) async =>
            throw Exception('detail backend unavailable'),
      );

      await tester.tap(find.byType(PostResourceProjectionCard));
      await tester.pumpAndSettle();

      expect(find.text('Gagal Memuat For Sale'), findsOneWidget);
      expect(
        find.byType(CircularProgressIndicator),
        findsNothing,
        reason: 'a resolved error state must never keep loading',
      );
    },
  );

  testWidgets(
    'Auction card opens the canonical detail with the projection id',
    (tester) async {
      final repository = _FailingAuctionRepository();
      await _pumpDiscussion(
        tester,
        comment: _commerceComment(_auctionProjection('auction-1')),
        auctionRepository: repository,
      );

      await tester.tap(find.byType(PostResourceProjectionCard));
      await tester.pumpAndSettle();

      expect(repository.requestedId, 'auction-1');
      expect(find.text('Gagal Memuat Lelang'), findsOneWidget);
      expect(
        find.byType(CircularProgressIndicator),
        findsNothing,
        reason: 'a resolved error state must never keep loading',
      );
    },
  );

  test('the obsolete fixedPriceSaleId route token has no active path', () {
    final commentDomain = Directory('lib/domains/social/comment');
    final offenders = <String>[];

    for (final entity in commentDomain.listSync(recursive: true)) {
      if (entity is! File || !entity.path.endsWith('.dart')) continue;
      final source = entity.readAsStringSync();
      if (source.contains(':fixedPriceSaleId')) {
        offenders.add(entity.path);
      }
    }

    expect(offenders, isEmpty);
  });

  test('the Comment domain builds no Commerce route of its own', () {
    final screen = File(
      'lib/domains/social/comment/presentation/screens/discussion_screen.dart',
    ).readAsStringSync();
    final card = File(
      'lib/domains/social/comment/presentation/widgets/comment_card.dart',
    ).readAsStringSync();

    expect(screen.contains('forSaleDetail'), isFalse);
    expect(screen.contains('auctionDetail('), isFalse);
    expect(card.contains('onFixedPriceSaleTap'), isFalse);
    expect(card.contains('onAuctionTap'), isFalse);
    expect(card.contains('PostResourceProjectionCard('), isTrue);
  });
}

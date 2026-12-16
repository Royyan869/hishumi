import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/rating/data/datasources/rating_api_datasource.dart';
import 'package:hishumi/domains/social/rating/data/dto/rating_api_models.dart';
import 'package:hishumi/domains/social/rating/data/repositories/api/rating_repository_api.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_reviews_tab.dart';

// WIRING PROOF — the REAL repository → REAL datasource → HTTP path for the
// rating SUMMARY on BOTH subtabs.
//
// The chip counts are driven by these two requests. The widget tests fake the
// repository (so they cannot see a wrong URL or a wrong direction), and the
// datasource test overrides `getRatingSummary` (so it cannot see the URL
// either). This test closes that gap: it drives the canonical notifier through
// the production repository + datasource and asserts BOTH the request path and
// the resulting `state.summary`.
class _SummaryRoutingApiClient implements ApiClient {
  final List<String> paths = <String>[];

  static Map<String, dynamic> _map({
    required int total,
    int one = 0,
    int two = 0,
    int three = 0,
    int four = 0,
    int five = 0,
  }) => <String, dynamic>{
    'total_ratings': total,
    'average_rating': total == 0
        ? 0.0
        : (one * 1 + two * 2 + three * 3 + four * 4 + five * 5) / total,
    'one_star_count': one,
    'two_star_count': two,
    'three_star_count': three,
    'four_star_count': four,
    'five_star_count': five,
  };

  @override
  dynamic noSuchMethod(Invocation invocation) {
    if (invocation.memberName == #get) {
      final path = invocation.positionalArguments.first as String;
      paths.add(path);

      // The list endpoints are not the subject here — they answer empty.
      final dynamic data = path.endsWith('/ratings/given/summary')
          ? _map(total: 2, one: 2) // GIVEN: two 1★ ratings
          : path.endsWith('/ratings/summary')
          ? _map(total: 3, four: 1, five: 2) // RECEIVED: 4★ + two 5★
          : <dynamic>[];

      return Future<Response<dynamic>>.value(
        Response<dynamic>(
          requestOptions: RequestOptions(path: path),
          data: <String, dynamic>{'success': true, 'data': data},
          statusCode: 200,
        ),
      );
    }
    return super.noSuchMethod(invocation);
  }
}

void main() {
  test(
    'the received and given subtabs fetch THEIR OWN summary from THEIR OWN endpoint',
    () async {
      final client = _SummaryRoutingApiClient();
      final container = ProviderContainer(
        overrides: [
          ratingRepositoryProvider.overrideWithValue(
            RatingRepositoryApi(RatingApiDatasource(client)),
          ),
        ],
      );
      addTearDown(container.dispose);
      // Pin the autoDispose notifiers for the whole test.
      container.listen(ratingProvider(RatingSummaryDirection.received), (_, _) {});
      container.listen(ratingProvider(RatingSummaryDirection.given), (_, _) {});

      // Received subtab.
      await container
          .read(ratingProvider(RatingSummaryDirection.received).notifier)
          .loadUserRatings(userId: 'owner-1');
      expect(
        client.paths.last,
        '/users/owner-1/ratings/summary',
        reason: 'received must read the received summary endpoint',
      );
      final received =
          container.read(ratingProvider(RatingSummaryDirection.received)).summary;
      expect(received, isNotNull);
      expect(received!.totalRatings, 3);

      // Given subtab.
      await container
          .read(ratingProvider(RatingSummaryDirection.given).notifier)
          .loadUserRatings(userId: 'owner-1');
      expect(
        client.paths.last,
        '/users/owner-1/ratings/given/summary',
        reason: 'given must read the GIVEN summary endpoint',
      );
      final given =
          container.read(ratingProvider(RatingSummaryDirection.given)).summary;
      expect(given, isNotNull, reason: 'the given subtab must carry a summary');
      expect(given!.totalRatings, 2);
      expect(given.oneStarCount, 2);
      expect(given.fiveStarCount, 0);
    },
  );

  test(
    'a failed given summary leaves summary null (never the received numbers)',
    () async {
      final client = _SummaryRoutingApiClient();
      final container = ProviderContainer(
        overrides: [
          ratingRepositoryProvider.overrideWithValue(
            RatingRepositoryApi(_FailingGivenSummaryDatasource(client)),
          ),
        ],
      );
      addTearDown(container.dispose);
      container.listen(ratingProvider(RatingSummaryDirection.received), (_, _) {});
      container.listen(ratingProvider(RatingSummaryDirection.given), (_, _) {});

      await container
          .read(ratingProvider(RatingSummaryDirection.received).notifier)
          .loadUserRatings(userId: 'owner-1');
      expect(
        container.read(ratingProvider(RatingSummaryDirection.received)).summary,
        isNotNull,
      );

      await container
          .read(ratingProvider(RatingSummaryDirection.given).notifier)
          .loadUserRatings(userId: 'owner-1');
      expect(
        container.read(ratingProvider(RatingSummaryDirection.given)).summary,
        isNull,
        reason: 'no fallback to the received summary',
      );
    },
  );

  // The FULL runtime path: real widget → real notifier → real repository →
  // real datasource → HTTP. Neither the fake-repository widget tests nor the
  // datasource test covers this end together, which is exactly where a
  // "Given shows no count" regression would hide.
  testWidgets(
    'the reviews widget shows counts from the ACTIVE subtab summary',
    (tester) async {
      final client = _SummaryRoutingApiClient();
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            ratingRepositoryProvider.overrideWithValue(
              RatingRepositoryApi(RatingApiDatasource(client)),
            ),
          ],
          child: MaterialApp(
            theme: AppTheme.lightTheme,
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: const _SellerReviewsHost(userId: 'owner-1'),
          ),
        ),
      );
      await tester.pumpAndSettle();

      // Received subtab: the received summary's counts.
      expect(find.text('(3)'), findsOneWidget); // All
      expect(find.text('(2)'), findsOneWidget); // 5 Stars
      expect(find.text('(1)'), findsOneWidget); // 4 Stars

      await tester.tap(find.text('Diberikan'));
      await tester.pumpAndSettle();

      // Given subtab: the GIVEN summary's counts — never the received ones.
      expect(find.text('(2)'), findsNWidgets(2)); // All + 1 Star
      expect(find.text('(0)'), findsNWidgets(4)); // 5/4/3/2 Stars
      expect(find.text('(3)'), findsNothing);
      expect(
        client.paths,
        contains('/users/owner-1/ratings/given/summary'),
        reason: 'the given subtab must request the GIVEN summary endpoint',
      );
    },
  );
}

/// Host mirroring the production composition: the profile screen owns the
/// received/given sub-tab TabController and the pinned TabBar; the tab
/// renders the swipeable panels.
class _SellerReviewsHost extends StatefulWidget {
  const _SellerReviewsHost({required this.userId});

  final String userId;

  @override
  State<_SellerReviewsHost> createState() => _SellerReviewsHostState();
}

class _SellerReviewsHostState extends State<_SellerReviewsHost>
    with SingleTickerProviderStateMixin {
  late TabController _controller;

  @override
  void initState() {
    super.initState();
    _controller = TabController(length: 2, vsync: this);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    return Scaffold(
      body: Column(
        children: [
          TabBar(
            controller: _controller,
            tabs: [
              Tab(text: l10n.profileReviewsReceived),
              Tab(text: l10n.profileReviewsGiven),
            ],
          ),
          Expanded(
            child: ProfileReviewsTab(
              userId: widget.userId,
              isSeller: true,
              subTabController: _controller,
            ),
          ),
        ],
      ),
    );
  }
}

/// Real datasource whose GIVEN summary read fails — everything else is real.
class _FailingGivenSummaryDatasource extends RatingApiDatasource {
  _FailingGivenSummaryDatasource(super.apiClient);

  @override
  Future<Result<RatingSummaryApiResponse>> getRatingSummary(
    String ownerId, {
    required RatingSummaryDirection direction,
  }) async {
    if (direction == RatingSummaryDirection.given) {
      return Result.error('given summary unavailable');
    }
    return super.getRatingSummary(ownerId, direction: direction);
  }
}

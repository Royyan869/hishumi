import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_reviews_tab.dart';

// R-07 CANONICAL PAGINATION + SERVER-SIDE FILTER TEST — ProfileReviewsTab.
//
// Proves on the real notifier and the real widget:
//   - the canonical backend cursor (Unix-ns of the last item's createdAt) is
//     forwarded to the next request
//   - load-more appends WITHOUT duplicates (dedup by canonical rating id)
//   - a short (terminal) page stops further requests
//   - load-more failure keeps existing rows and is retryable
//   - changing the star filter resets list+cursor and reloads the FILTERED
//     first page; stale responses for the old filter are dropped
//   - switching user context never reuses the previous cursor or rows
//   - given-list pagination behaves like received

const String _userId = 'user-page-1';
const String _otherUser = 'user-page-2';

List<Rating> _makeRatings(int count, {String prefix = 'r', int stars = 5}) {
  final base = DateTime.utc(2026, 7, 1, 12);
  return List.generate(count, (i) {
    final id = '$prefix$i';
    return Rating(
      id: id,
      orderId: 'o-$id',
      buyerId: 'buyer-$id',
      sellerId: _userId,
      ratingValue: stars,
      comment: 'comment-$id',
      createdAt: base.subtract(Duration(minutes: i)),
    );
  });
}

const RatingSummary _summary = RatingSummary(
  totalRatings: 21,
  averageRating: 5,
  oneStarCount: 0,
  twoStarCount: 0,
  threeStarCount: 0,
  fourStarCount: 0,
  fiveStarCount: 21,
);

/// Parent-side host mirroring [ProfileScreen]: owns the received/given
/// sub-tab TabController and renders the pinned TabBar + the tab panels.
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

/// Programmable paged repository: each call consumes the next scripted
/// response (Result or a held Completer) and records its parameters.
class _PagedRepository implements IRatingRepository {
  final List<Object> receivedResponses = <Object>[];
  final List<Object> givenResponses = <Object>[];
  final List<Map<String, dynamic>> receivedCalls = <Map<String, dynamic>>[];
  final List<Map<String, dynamic>> givenCalls = <Map<String, dynamic>>[];

  int _next(
    List<Object> responses,
    List<Map<String, dynamic>> calls,
    Map<String, dynamic> call,
  ) {
    calls.add(call);
    return calls.length - 1 < responses.length
        ? calls.length - 1
        : responses.length - 1;
  }

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    final i = _next(receivedResponses, receivedCalls, {
      'sellerId': sellerId,
      'limit': limit,
      'cursor': cursor,
      'ratingValue': ratingValue,
    });
    final scripted = receivedResponses[i];
    if (scripted is Completer<Result<List<Rating>>>) return scripted.future;
    return Future.value(scripted as Result<List<Rating>>);
  }

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    final i = _next(givenResponses, givenCalls, {
      'userId': userId,
      'limit': limit,
      'cursor': cursor,
      'ratingValue': ratingValue,
    });
    final scripted = givenResponses[i];
    if (scripted is Completer<Result<List<Rating>>>) return scripted.future;
    return Future.value(scripted as Result<List<Rating>>);
  }

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    final i = _next(givenResponses, givenCalls, {
      'userId': null,
      'limit': limit,
      'cursor': cursor,
      'ratingValue': ratingValue,
    });
    final scripted = givenResponses[i];
    if (scripted is Completer<Result<List<Rating>>>) return scripted.future;
    return Future.value(scripted as Result<List<Rating>>);
  }

  @override
  Future<Result<Rating>> createRatingForOrder({
    required String orderId,
    required int ratingValue,
    String? comment,
  }) async => Result.error('not used');

  @override
  Future<Result<Rating?>> getRatingForOrder({required String orderId}) async =>
      Result.success(null);

  @override
  Future<Result<RatingSummary>> getRatingSummary({
    required String ownerId,
    required RatingSummaryDirection direction,
  }) async => Result.success(_summary);
}

({ProviderContainer container, _PagedRepository repo}) _harness(
  _PagedRepository repo,
) {
  final container = ProviderContainer(
    overrides: [ratingRepositoryProvider.overrideWithValue(repo)],
  );
  // Pin the autoDispose rating providers for the whole test so concurrent
  // in-flight invocations cannot be invalidated by a mid-test recreation.
  container.listen(ratingProvider(RatingSummaryDirection.received), (_, _) {});
  container.listen(ratingProvider(RatingSummaryDirection.given), (_, _) {});
  addTearDown(container.dispose);
  return (container: container, repo: repo);
}

void main() {
  group('RatingNotifier pagination (canonical cursor)', () {
    test(
      'forwards the last item createdAt as the next cursor, dedups, and stops at the terminal page',
      () async {
        final page1 = _makeRatings(20, prefix: 'a');
        // Page 2 repeats the boundary item (a19) and adds one new row.
        final page2 = [page1.last, ..._makeRatings(1, prefix: 'b')];
        final repo = _PagedRepository()
          ..receivedResponses.addAll([
            Result.success(page1),
            Result.success(page2),
          ]);
        final h = _harness(repo);
        final notifier = h.container.read(ratingProvider(RatingSummaryDirection.received).notifier);

        await notifier.loadUserRatings(userId: _userId);
        var state = h.container.read(ratingProvider(RatingSummaryDirection.received));
        expect(state.ratings, hasLength(20));
        expect(
          state.hasMore,
          isTrue,
          reason: 'full page ⇒ another page may exist',
        );
        expect(
          state.nextCursor,
          RatingNotifier.encodeListCursor(page1.last),
          reason: 'cursor is the canonical opaque composite of the last item',
        );

        await notifier.loadMore();
        state = h.container.read(ratingProvider(RatingSummaryDirection.received));

        // Cursor forwarded verbatim to the next request.
        expect(h.repo.receivedCalls, hasLength(2));
        expect(
          h.repo.receivedCalls[1]['cursor'],
          RatingNotifier.encodeListCursor(page1.last),
        );
        expect(h.repo.receivedCalls[1]['limit'], RatingNotifier.pageSize);

        // Dedup by canonical rating id: a19 not duplicated; b-page appended.
        final ids = [for (final r in state.ratings) r.id];
        expect(ids.toSet().length, ids.length, reason: 'no duplicate ids');
        expect(state.ratings, hasLength(21));
        expect(state.ratings.last.id, startsWith('b'));

        // Terminal page (2 < pageSize) stops further requests.
        expect(state.hasMore, isFalse);
        await notifier.loadMore();
        expect(
          h.repo.receivedCalls,
          hasLength(2),
          reason: 'terminal page ⇒ no-op',
        );
      },
    );

    test(
      'load-more failure keeps existing rows; retry appends the page',
      () async {
        final page1 = _makeRatings(20, prefix: 'a');
        final nextPage = _makeRatings(1, prefix: 'c');
        final repo = _PagedRepository()
          ..receivedResponses.addAll([
            Result.success(page1),
            Result<List<Rating>>.error('network blip'),
            Result.success(nextPage),
          ]);
        final h = _harness(repo);
        final notifier = h.container.read(ratingProvider(RatingSummaryDirection.received).notifier);

        await notifier.loadUserRatings(userId: _userId);
        await notifier.loadMore();

        var state = h.container.read(ratingProvider(RatingSummaryDirection.received));
        expect(state.loadMoreError, 'network blip');
        expect(
          state.ratings,
          hasLength(20),
          reason: 'existing rows stay intact',
        );
        expect(state.isLoadingMore, isFalse);

        await notifier.retryLoadMore();
        state = h.container.read(ratingProvider(RatingSummaryDirection.received));
        expect(state.loadMoreError, isNull);
        expect(state.ratings, hasLength(21));
        expect(state.ratings.last.id, startsWith('c'));
      },
    );

    test(
      'changing the star filter resets list+cursor, requests the filtered stream, and drops stale results',
      () async {
        final page1 = _makeRatings(20, prefix: 'a');
        final filteredPage = _makeRatings(1, prefix: 'one', stars: 1);
        final staleCompleter = Completer<Result<List<Rating>>>();
        final repo = _PagedRepository()
          ..receivedResponses.addAll([
            Result.success(page1), // initial load
            staleCompleter, // setFilter(1) — held pending
            Result.success(filteredPage), // setFilter(2) — completes
          ]);
        final h = _harness(repo);
        final notifier = h.container.read(ratingProvider(RatingSummaryDirection.received).notifier);

        await notifier.loadUserRatings(userId: _userId);
        expect(h.container.read(ratingProvider(RatingSummaryDirection.received)).starFilter, isNull);

        // Filter → 1★ stays in flight.
        final staleLoad = notifier.setFilter(1);
        var state = h.container.read(ratingProvider(RatingSummaryDirection.received));
        expect(state.isLoading, isTrue);
        expect(state.starFilter, 1);
        expect(
          state.ratings,
          isEmpty,
          reason: 'old rows never mix into a new filter',
        );
        expect(
          state.nextCursor,
          isNull,
          reason: 'cursor resets with the filter',
        );

        // Switch to 2★ while 1★ is still in flight.
        await notifier.setFilter(2);
        state = h.container.read(ratingProvider(RatingSummaryDirection.received));
        expect(state.starFilter, 2);
        expect(state.ratings, hasLength(1));

        // The stale 1★ response arrives late — it must be dropped.
        staleCompleter.complete(
          Result.success(_makeRatings(5, prefix: 'stale', stars: 1)),
        );
        await staleLoad;
        await Future<void>.delayed(Duration.zero);
        state = h.container.read(ratingProvider(RatingSummaryDirection.received));
        expect(state.starFilter, 2);
        expect(
          state.ratings,
          hasLength(1),
          reason: 'stale page must not pollute',
        );
        expect([
          for (final r in state.ratings) r.id,
        ], isNot(contains('stale0')));

        // The filter is forwarded to the canonical API on every request.
        expect(h.repo.receivedCalls[1]['ratingValue'], 1);
        expect(h.repo.receivedCalls[2]['ratingValue'], 2);
        expect(h.repo.receivedCalls[2]['cursor'], isNull);
      },
    );

    test(
      'switching user context never reuses the previous cursor or rows',
      () async {
        final pageA = _makeRatings(20, prefix: 'a');
        final pageB = _makeRatings(1, prefix: 'u2');
        final repo = _PagedRepository()
          ..receivedResponses.addAll([
            Result.success(pageA),
            Result.success(pageB),
          ]);
        final h = _harness(repo);
        final notifier = h.container.read(ratingProvider(RatingSummaryDirection.received).notifier);

        await notifier.loadUserRatings(userId: _userId);
        expect(h.container.read(ratingProvider(RatingSummaryDirection.received)).ratings, hasLength(20));

        await notifier.loadUserRatings(userId: _otherUser);
        final state = h.container.read(ratingProvider(RatingSummaryDirection.received));

        expect(h.repo.receivedCalls[1]['sellerId'], _otherUser);
        expect(
          h.repo.receivedCalls[1]['cursor'],
          isNull,
          reason: 'fresh context',
        );
        expect(
          h.repo.receivedCalls[1]['ratingValue'],
          isNull,
          reason: 'filter resets',
        );
        expect(state.ratings, hasLength(1));
        expect(state.ratings.single.id, startsWith('u2'));
        expect(state.starFilter, isNull);
      },
    );

    test(
      'given-list paginates with the same canonical cursor contract',
      () async {
        final page1 = _makeRatings(20, prefix: 'g');
        final page2 = _makeRatings(1, prefix: 'g2');
        final repo = _PagedRepository()
          ..givenResponses.addAll([
            Result.success(page1),
            Result.success(page2),
          ]);
        final h = _harness(repo);
        final notifier = h.container.read(ratingProvider(RatingSummaryDirection.given).notifier);

        await notifier.loadUserRatings(userId: _userId);
        await notifier.loadMore();

        final state = h.container.read(ratingProvider(RatingSummaryDirection.given));
        expect(h.repo.givenCalls, hasLength(2));
        // OWNER-SCOPED: the profile userId — never the viewer — is the
        // filter on both pages.
        expect(h.repo.givenCalls[0]['userId'], _userId);
        expect(h.repo.givenCalls[1]['userId'], _userId);
        expect(
          h.repo.givenCalls[1]['cursor'],
          RatingNotifier.encodeListCursor(page1.last),
        );
        expect(state.ratings, hasLength(21));
        expect(state.hasMore, isFalse);
      },
    );

    test(
      'given-list forwards the profile owner on context switch (no viewer leak)',
      () async {
        final pageA = _makeRatings(1, prefix: 'ga');
        final pageB = _makeRatings(1, prefix: 'gb');
        final repo = _PagedRepository()
          ..givenResponses.addAll([
            Result.success(pageA),
            Result.success(pageB),
          ]);
        final h = _harness(repo);
        final notifier = h.container.read(ratingProvider(RatingSummaryDirection.given).notifier);

        await notifier.loadUserRatings(userId: _userId);
        await notifier.loadUserRatings(userId: _otherUser);

        final state = h.container.read(ratingProvider(RatingSummaryDirection.given));
        expect(h.repo.givenCalls, hasLength(2));
        expect(h.repo.givenCalls[0]['userId'], _userId);
        expect(h.repo.givenCalls[1]['userId'], _otherUser);
        expect(state.ratings, hasLength(1));
        expect(state.ratings.single.id, startsWith('gb'));
      },
    );
  });

  group('ProfileReviewsTab load-more UI', () {
    // Mirrors the production composition: the parent (profile screen) owns
    // the sub-tab TabController; the tab renders the swipeable panels.
    Future<void> pumpTab(WidgetTester tester, _PagedRepository repo) async {
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            ratingRepositoryProvider.overrideWithValue(repo),
          ],
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            theme: AppTheme.lightTheme,
            home: const _SellerReviewsHost(userId: _userId),
          ),
        ),
      );
      await tester.pump();
      await tester.pumpAndSettle();
    }

    testWidgets(
      '"Muat Lebih Banyak" appends the next page and disappears at the terminal page',
      (tester) async {
        final page1 = _makeRatings(20, prefix: 'a');
        final page2 = _makeRatings(1, prefix: 'z');
        final repo = _PagedRepository()
          ..receivedResponses.addAll([
            Result.success(page1),
            Result.success(page2),
          ])
          // The sibling panel (given) is scripted too — its lazy build must
          // not consume an unscripted (empty) response.
          ..givenResponses.add(Result.success(const <Rating>[]));
        await pumpTab(tester, repo);

        // The footer sits below the first full page — scroll it into view
        // (CustomScrollView builds distant slivers lazily).
        await tester.scrollUntilVisible(
          find.text('Muat Lebih Banyak'),
          400,
          scrollable: find.descendant(
            of: find.byKey(const ValueKey('reviews-panel-received')),
            matching: find.byWidgetPredicate(
              (w) => w is Scrollable && w.axisDirection == AxisDirection.down,
            ),
          ),
        );
        expect(find.text('Muat Lebih Banyak'), findsOneWidget);

        await tester.tap(find.text('Muat Lebih Banyak'));
        await tester.pumpAndSettle();

        // The appended page's row is rendered; the button is gone (terminal).
        expect(find.text('comment-z0'), findsOneWidget);
        expect(find.text('Muat Lebih Banyak'), findsNothing);
      },
    );

    testWidgets(
      'load-more failure shows an inline retry without dropping rows',
      (tester) async {
        final page1 = _makeRatings(20, prefix: 'a');
        final page2 = _makeRatings(1, prefix: 'z');
        final repo = _PagedRepository()
          ..receivedResponses.addAll([
            Result.success(page1),
            Result<List<Rating>>.error('load-more failed'),
            Result.success(page2),
          ])
          // The sibling panel (given) is scripted too — its lazy build must
          // not consume an unscripted (empty) response.
          ..givenResponses.add(Result.success(const <Rating>[]));
        await pumpTab(tester, repo);

        await tester.scrollUntilVisible(
          find.text('Muat Lebih Banyak'),
          400,
          scrollable: find.descendant(
            of: find.byKey(const ValueKey('reviews-panel-received')),
            matching: find.byWidgetPredicate(
              (w) => w is Scrollable && w.axisDirection == AxisDirection.down,
            ),
          ),
        );
        await tester.tap(find.text('Muat Lebih Banyak'));
        await tester.pumpAndSettle();

        // Inline load-more error + retry; existing rows intact.
        expect(find.text('Gagal memuat review berikutnya.'), findsOneWidget);
        expect(
          find.text('comment-a19'),
          findsOneWidget,
          reason: 'rows preserved',
        );

        await tester.tap(find.text('Coba Lagi'));
        await tester.pumpAndSettle();
        expect(find.text('Gagal memuat review berikutnya.'), findsNothing);
        expect(find.text('comment-z0'), findsOneWidget);
      },
    );
  });
}

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_reviews_tab.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/profile_reviews_tab/reviews_empty_state.dart';

// R-03 CANONICAL STATE-MACHINE TEST — ProfileReviewsTab.
//
// Locks the list-region state machine against the REAL widget:
//   loading  = the list request's own isLoading (never summary-derived)
//   error    = list failure shows an explicit error + retry (never swallowed,
//              never an empty state, never a permanent spinner)
//   empty    = successful request with zero rows → ReviewsEmptyState
//   data     = list renders; star filter still works
//   retry    = error → tap "Coba Lagi" → loading → data/empty

const String _userId = 'user-reviews-1';
const String _reviewerId = 'reviewer-9';

Rating _rating(String id, {int value = 5}) => Rating(
  id: id,
  orderId: 'o-$id',
  buyerId: _reviewerId,
  sellerId: _userId,
  ratingValue: value,
  createdAt: DateTime.utc(2026, 7, 1),
);

const RatingSummary _summaryWithReviews = RatingSummary(
  totalRatings: 3,
  averageRating: 4.5,
  oneStarCount: 0,
  twoStarCount: 0,
  threeStarCount: 0,
  fourStarCount: 1,
  fiveStarCount: 2,
);

const RatingSummary _summaryEmpty = RatingSummary(
  totalRatings: 0,
  averageRating: 0,
  oneStarCount: 0,
  twoStarCount: 0,
  threeStarCount: 0,
  fourStarCount: 0,
  fiveStarCount: 0,
);

/// The GIVEN-side counterpart of [_summaryWithReviews]: deliberately a
/// different shape (2× 1★) so a test can tell the two subtabs' counts apart.
const RatingSummary _summaryGiven = RatingSummary(
  totalRatings: 2,
  averageRating: 1,
  oneStarCount: 2,
  twoStarCount: 0,
  threeStarCount: 0,
  fourStarCount: 0,
  fiveStarCount: 0,
);

/// Controllable repository: each read method resolves from a mutable
/// handler, so tests can sequence failure → retry → success. Records the
/// server-side star filter of every received-list call (R-07) and the
/// owner userId of every given-list call (owner-scoped Diberikan).
class _FakeRatingRepository implements IRatingRepository {
  _FakeRatingRepository({
    List<Result<List<Rating>>>? receivedSequence,
    List<Result<List<Rating>>>? givenSequence,
    RatingSummary receivedSummary = _summaryEmpty,
    RatingSummary givenSummary = _summaryEmpty,
    this.failGivenSummary = false,
  }) : _receivedSequence = receivedSequence ?? <Result<List<Rating>>>[],
       _givenSequence = givenSequence ?? <Result<List<Rating>>>[],
       _receivedSummary = receivedSummary,
       _givenSummary = givenSummary;

  final List<Result<List<Rating>>> _receivedSequence;
  final List<Result<List<Rating>>> _givenSequence;

  /// Summaries returned by the canonical summary read, one per side — the
  /// source of the filter-chip counts. Deliberately distinct values let a test
  /// prove the active subtab reads ITS OWN summary.
  final RatingSummary _receivedSummary;
  final RatingSummary _givenSummary;

  /// When true the GIVEN-side summary read fails — proves there is no fallback
  /// to the received summary.
  final bool failGivenSummary;

  /// Directions requested from [getRatingSummary], in call order.
  final List<RatingSummaryDirection> summaryDirections =
      <RatingSummaryDirection>[];
  int receivedCalls = 0;
  int givenCalls = 0;
  final List<int?> receivedRatingValueCalls = <int?>[];
  final List<String?> givenUserIds = <String?>[];

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    receivedRatingValueCalls.add(ratingValue);
    final index = receivedCalls < _receivedSequence.length
        ? receivedCalls
        : _receivedSequence.length - 1;
    receivedCalls++;
    return _receivedSequence[index];
  }

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    givenUserIds.add(userId);
    final index = givenCalls < _givenSequence.length
        ? givenCalls
        : _givenSequence.length - 1;
    givenCalls++;
    return _givenSequence[index];
  }

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    givenUserIds.add(null);
    final index = givenCalls < _givenSequence.length
        ? givenCalls
        : _givenSequence.length - 1;
    givenCalls++;
    return _givenSequence[index];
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
  }) async {
    summaryDirections.add(direction);
    if (direction == RatingSummaryDirection.given && failGivenSummary) {
      return Result.error('given summary unavailable');
    }
    return Result.success(
      direction == RatingSummaryDirection.received
          ? _receivedSummary
          : _givenSummary,
    );
  }
}

/// Repository whose list read stays pending until the test releases it.
class _PendingRatingRepository implements IRatingRepository {
  final Completer<Result<List<Rating>>> received = Completer();
  int receivedCalls = 0;

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    receivedCalls++;
    return received.future;
  }

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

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
  }) async => Result.success(_summaryEmpty);
}

/// Repository whose FIRST page resolves immediately and whose FILTERED page
/// stays pending until the test releases it. Lets a test observe the rail while
/// a filter request is genuinely in flight (the flash window).
class _FilterPendingRepository implements IRatingRepository {
  final Completer<Result<List<Rating>>> filtered = Completer();
  final List<int?> receivedRatingValues = <int?>[];
  final List<int?> givenRatingValues = <int?>[];
  int summaryCalls = 0;

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    receivedRatingValues.add(ratingValue);
    if (ratingValue != null) return filtered.future;
    return Future.value(Result.success([_rating('r1')]));
  }

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    givenRatingValues.add(ratingValue);
    if (ratingValue != null) return filtered.future;
    return Future.value(Result.success([_rating('g1', value: 4)]));
  }

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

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
  }) async {
    summaryCalls++;
    return Result.success(_summaryWithReviews);
  }
}

/// First read fails; the retry read stays pending until the test releases it
/// so the intermediate loading state is observable.
class _RetryPendingRepository implements IRatingRepository {
  int calls = 0;
  final pendingRetry = Completer<Result<List<Rating>>>();

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) {
    calls++;
    if (calls == 1) {
      return Future.value(Result.error('first attempt fails'));
    }
    return pendingRetry.future;
  }

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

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
  }) async => Result.success(_summaryEmpty);
}

/// Host mirroring the production composition: the profile screen owns the
/// received/given sub-tab TabController and the pinned TabBar; the tab
/// renders the swipeable panels.
class _ReviewsHost extends StatefulWidget {
  const _ReviewsHost({required this.userId, required this.isSeller});

  final String userId;
  final bool isSeller;

  @override
  State<_ReviewsHost> createState() => _ReviewsHostState();
}

class _ReviewsHostState extends State<_ReviewsHost>
    with SingleTickerProviderStateMixin {
  late final TabController _controller;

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
    if (!widget.isSeller) {
      return Scaffold(
        body: ProfileReviewsTab(userId: widget.userId, isSeller: false),
      );
    }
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

Future<void> _pumpTab(
  WidgetTester tester, {
  required bool isSeller,
  required IRatingRepository repository,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        ratingRepositoryProvider.overrideWithValue(repository),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: _ReviewsHost(userId: _userId, isSeller: isSeller),
      ),
    ),
  );
  // First frame → post-frame callback starts the canonical list load.
  await tester.pump();
}

void main() {
  testWidgets('loading shows a spinner while the list request is in flight', (
    tester,
  ) async {
    final repo = _PendingRatingRepository();
    await _pumpTab(
      tester,
      isSeller: true,
      repository: repo,
    );
    await tester.pump();

    expect(repo.receivedCalls, 1);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    // The old R-03 bug: summary.totalRatings>0 + empty list = permanent
    // spinner even after failure. Loading must be request-driven only —
    // and empty/error states must NOT show during a real load.
    expect(find.byType(ReviewsEmptyState), findsNothing);
    expect(find.text('Data belum bisa dimuat.'), findsNothing);
  });

  testWidgets(
    'list error with summary.totalRatings>0 shows error + retry, not a spinner or empty state',
    (tester) async {
      final repo = _FakeRatingRepository(
        receivedSequence: [Result.error('network down')],
      );
      await _pumpTab(
        tester,
        isSeller: true,
        repository: repo,
      );
      await tester.pumpAndSettle();

      expect(find.text('Data belum bisa dimuat.'), findsOneWidget);
      expect(find.text('Coba Lagi'), findsOneWidget);
      // Error must never masquerade as empty or loading.
      expect(find.byType(ReviewsEmptyState), findsNothing);
      expect(find.byType(CircularProgressIndicator), findsNothing);
      // The rating distribution overview (average + 5→1 breakdown) is
      // deliberately gone; the list error stands on its own source.
      expect(find.text('3 reviews'), findsNothing);
    },
  );

  testWidgets('successful empty list shows the empty state (received tab)', (
    tester,
  ) async {
    final repo = _FakeRatingRepository(
      receivedSequence: [Result.success(const <Rating>[])],
    );
    await _pumpTab(
      tester,
      isSeller: true,
      repository: repo,
    );
    await tester.pumpAndSettle();

    expect(find.byType(ReviewsEmptyState), findsOneWidget);
    expect(find.text('Data belum bisa dimuat.'), findsNothing);
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });

  testWidgets('buyer tab (ratings given) empty list shows the empty state', (
    tester,
  ) async {
    final repo = _FakeRatingRepository(
      givenSequence: [Result.success(const <Rating>[])],
    );
    await _pumpTab(
      tester,
      isSeller: false,
      repository: repo,
    );
    await tester.pumpAndSettle();

    expect(find.byType(ReviewsEmptyState), findsOneWidget);
    expect(repo.givenCalls, 1);
  });

  testWidgets(
    'available data renders and the star filter drives a server reload',
    (tester) async {
      final repo = _FakeRatingRepository(
        receivedSequence: [
          // Page 1 (no filter): a 5★ review.
          Result.success([_rating('r1', value: 5)]),
          // Filter=1★ → the SERVER answers with zero matches.
          Result.success(const <Rating>[]),
          // Reset filter → unfiltered page 1 again.
          Result.success([_rating('r1', value: 5)]),
        ],
      );
      await _pumpTab(
        tester,
        isSeller: true,
        repository: repo,
      );
      await tester.pumpAndSettle();

      // Data available: the review card renders.
      expect(find.text('Pembelian Terverifikasi'), findsOneWidget);

      // Filter with no match on the server → filter-empty (distinct from
      // ReviewsEmptyState) and a rating_value=1 request was issued. The rail
      // is horizontally scrollable, so bring the chip into view first.
      await tester.ensureVisible(find.text('1 Star'));
      await tester.tap(find.text('1 Star'));
      await tester.pumpAndSettle();
      expect(find.textContaining('No ratings with filter'), findsOneWidget);
      expect(find.text('Reset Filter'), findsOneWidget);
      expect(find.byType(ReviewsEmptyState), findsNothing);
      expect(repo.receivedRatingValueCalls, [null, 1]);

      // Reset → unfiltered first page reloads; data back.
      await tester.tap(find.text('Reset Filter'));
      await tester.pumpAndSettle();
      expect(repo.receivedRatingValueCalls, [null, 1, null]);
      expect(find.text('Pembelian Terverifikasi'), findsOneWidget);
    },
  );

  testWidgets('retry from list error transitions error → loading → data', (
    tester,
  ) async {
    final repo = _RetryPendingRepository();
    await _pumpTab(
      tester,
      isSeller: true,
      repository: repo,
    );
    await tester.pumpAndSettle();
    expect(find.text('Coba Lagi'), findsOneWidget);
    expect(repo.calls, 1);

    // Retry → the canonical notifier reload enters loading (held pending so
    // the intermediate state is observable).
    await tester.tap(find.text('Coba Lagi'));
    await tester.pump();
    expect(repo.calls, 2);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.text('Data belum bisa dimuat.'), findsNothing);

    // Release the retry with data → error cleared, list rendered.
    repo.pendingRetry.complete(Result.success([_rating('r-retry')]));
    await tester.pumpAndSettle();

    expect(find.text('Data belum bisa dimuat.'), findsNothing);
    expect(find.byType(ReviewsEmptyState), findsNothing);
    expect(find.text('Pembelian Terverifikasi'), findsOneWidget);
  });

  testWidgets(
    'seller switches to the Diberikan sub-tab and loads the OWNER given ratings',
    (tester) async {
      final repo = _FakeRatingRepository(
        receivedSequence: [Result.success(const <Rating>[])],
        givenSequence: [
          Result.success([_rating('r-given', value: 4)]),
        ],
      );
      await _pumpTab(
        tester,
        isSeller: true,
        repository: repo,
      );
      await tester.pumpAndSettle();
      expect(repo.receivedCalls, 1);
      expect(find.byType(ReviewsEmptyState), findsOneWidget);

      await tester.tap(find.text('Diberikan'));
      await tester.pumpAndSettle();

      expect(repo.givenCalls, 1);
      // OWNER-SCOPED REGRESSION: the Diberikan tab must filter by the
      // profile owner — never by the viewer login. A null owner id means
      // the old self-scoped /me call leaked back in.
      expect(repo.givenUserIds, [_userId]);
      // Given tab shows the given rating's card.
      expect(find.text('Pembelian Terverifikasi'), findsOneWidget);
    },
  );

  group('ProfileReviewsTab filter rail (scrollable, counted)', () {
    Future<void> pumpReceived(
      WidgetTester tester,
      _FakeRatingRepository repo,
    ) async {
      // A wide surface keeps all six chips on-screen so taps are unambiguous.
      tester.view.physicalSize = const Size(1000, 800);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() {
        tester.view.resetPhysicalSize();
        tester.view.resetDevicePixelRatio();
      });
      await _pumpTab(
        tester,
        isSeller: true,
        repository: repo,
      );
      await tester.pumpAndSettle();
    }

    Future<void> tapChip(WidgetTester tester, String label) async {
      final chip = find.ancestor(
        of: find.text(label),
        matching: find.byType(FilterChip),
      );
      await tester.ensureVisible(chip);
      await tester.pump();
      await tester.tap(chip);
      await tester.pumpAndSettle();
    }

    testWidgets('the rating distribution overview is removed', (tester) async {
      final repo = _FakeRatingRepository(
        receivedSummary: _summaryWithReviews,
        receivedSequence: [
          Result.success([_rating('r1', value: 5)]),
        ],
      );
      await pumpReceived(tester, repo);

      // Average score, "N reviews" and the 5→1 breakdown row are gone...
      expect(find.text('3 reviews'), findsNothing);
      // ...while the filter rail and the review list remain.
      expect(find.text('All'), findsOneWidget);
      expect(find.text('Pembelian Terverifikasi'), findsOneWidget);
    });

    testWidgets('the six chips sit on ONE horizontally scrollable row', (
      tester,
    ) async {
      final repo = _FakeRatingRepository(
        receivedSummary: _summaryWithReviews,
        receivedSequence: [
          Result.success([_rating('r1', value: 5)]),
        ],
      );
      await pumpReceived(tester, repo);

      const labels = [
        'All',
        '5 Stars',
        '4 Stars',
        '3 Stars',
        '2 Stars',
        '1 Star',
      ];
      for (final label in labels) {
        expect(find.text(label), findsOneWidget, reason: label);
      }

      // The rail scrolls horizontally and never wraps to a second line.
      final rail = tester.widget<SingleChildScrollView>(
        find.ancestor(
          of: find.text('All'),
          matching: find.byType(SingleChildScrollView),
        ),
      );
      expect(rail.scrollDirection, Axis.horizontal);
      expect(
        find.ancestor(of: find.text('All'), matching: find.byType(Wrap)),
        findsNothing,
        reason: 'chips must not wrap',
      );

      // Every chip shares a single vertical band → one row.
      final tops = [
        for (final label in labels) tester.getRect(find.text(label)).top,
      ];
      expect(
        tops.toSet(),
        hasLength(1),
        reason: 'all six chips must share one row: $tops',
      );
    });

    testWidgets('chips carry the received-subtab counts', (tester) async {
      final repo = _FakeRatingRepository(
        receivedSummary: _summaryWithReviews, // total 3 · 5★=2 · 4★=1
        receivedSequence: [
          Result.success([_rating('r1', value: 5)]),
        ],
      );
      await pumpReceived(tester, repo);

      expect(find.text('(3)'), findsOneWidget); // All
      expect(find.text('(2)'), findsOneWidget); // 5 Stars
      expect(find.text('(1)'), findsOneWidget); // 4 Stars
      expect(find.text('(0)'), findsNWidgets(3)); // 3 / 2 / 1 Star
    });

    testWidgets('All is the default selected filter', (tester) async {
      final repo = _FakeRatingRepository(
        receivedSummary: _summaryWithReviews,
        receivedSequence: [
          Result.success([_rating('r1', value: 5)]),
        ],
      );
      await pumpReceived(tester, repo);

      FilterChip chipOf(String label) => tester.widget<FilterChip>(
        find.ancestor(of: find.text(label), matching: find.byType(FilterChip)),
      );
      expect(chipOf('All').selected, isTrue);
      expect(chipOf('5 Stars').selected, isFalse);
    });

    testWidgets('selecting a star filters server-side; All resets it', (
      tester,
    ) async {
      final repo = _FakeRatingRepository(
        receivedSummary: _summaryWithReviews,
        receivedSequence: [
          Result.success([_rating('r1', value: 5)]),
          Result.success([_rating('r5', value: 5)]),
          Result.success([_rating('r1', value: 5)]),
        ],
      );
      await pumpReceived(tester, repo);
      expect(repo.receivedRatingValueCalls, [null]);

      await tapChip(tester, '5 Stars');
      expect(repo.receivedRatingValueCalls, [null, 5]);

      await tapChip(tester, 'All');
      expect(repo.receivedRatingValueCalls, [null, 5, null]);
    });

    testWidgets('each subtab shows ITS OWN summary counts (never mixed)', (
      tester,
    ) async {
      // Distinct per-side summaries: received 3 (5★2, 4★1), given 2 (1★2).
      // Both sets cannot hold at once if the chips read the wrong side.
      final repo = _FakeRatingRepository(
        receivedSummary: _summaryWithReviews,
        givenSummary: _summaryGiven,
        receivedSequence: [Result.success(const <Rating>[])],
        givenSequence: [
          Result.success([_rating('g1', value: 1)]),
        ],
      );
      await pumpReceived(tester, repo);

      // Received subtab: the received summary's counts.
      expect(find.text('(3)'), findsOneWidget); // All
      expect(find.text('(2)'), findsOneWidget); // 5 Stars
      expect(find.text('(1)'), findsOneWidget); // 4 Stars

      await tester.tap(find.text('Diberikan'));
      await tester.pumpAndSettle();

      // Given subtab: the GIVEN summary's counts — not the received ones.
      expect(find.text('(2)'), findsNWidgets(2)); // All + 1 Star
      expect(find.text('(0)'), findsNWidgets(4)); // 5/4/3/2 Stars
      expect(find.text('(3)'), findsNothing); // received value never leaks
      // The notifier asked each side for ITS OWN summary, in order.
      expect(repo.summaryDirections, [
        RatingSummaryDirection.received,
        RatingSummaryDirection.given,
      ]);
    });

    testWidgets(
      'a missing side summary shows no counts (no cross-side fallback)',
      (tester) async {
        final repo = _FakeRatingRepository(
          receivedSummary: _summaryWithReviews,
          failGivenSummary: true,
          receivedSequence: [Result.success(const <Rating>[])],
          givenSequence: [
            Result.success([_rating('g1', value: 1)]),
          ],
        );
        await pumpReceived(tester, repo);
        expect(find.text('(3)'), findsOneWidget); // received counts present

        await tester.tap(find.text('Diberikan'));
        await tester.pumpAndSettle();

        // The given summary failed → no counts anywhere, and nothing falls
        // back to the received summary's numbers.
        expect(find.text('(3)'), findsNothing);
        expect(find.text('(2)'), findsNothing);
        expect(find.text('(1)'), findsNothing);
        expect(find.text('(0)'), findsNothing);
        expect(find.text('All'), findsOneWidget);
        expect(find.text('5 Stars'), findsOneWidget);
      },
    );

    testWidgets(
      'a failed list page keeps the counts (summary is a separate source)',
      (tester) async {
        final repo = _FakeRatingRepository(
          receivedSummary: _summaryWithReviews,
          receivedSequence: [Result.error('list boom')],
        );
        await pumpReceived(tester, repo);

        // The list region reports its own failure...
        expect(find.text('Data belum bisa dimuat.'), findsOneWidget);
        // ...while the chips keep the summary's counts, so one subtab's list
        // failure can never make the counts vanish.
        expect(find.text('(3)'), findsOneWidget); // All
        expect(find.text('(2)'), findsOneWidget); // 5 Stars
        expect(find.text('(1)'), findsOneWidget); // 4 Stars
      },
    );

    // FLICKER REGRESSION (received): selecting a chip used to reset
    // hasLoadedOnce, so `if (userRatingsAsync.hasLoadedOnce)` removed the
    // whole rail for the duration of the filtered request — every chip
    // unmounted and remounted, which is the visible flash.
    testWidgets(
      'the received rail and its chips stay mounted while the filtered page loads',
      (tester) async {
        tester.view.physicalSize = const Size(1000, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(() {
          tester.view.resetPhysicalSize();
          tester.view.resetDevicePixelRatio();
        });

        final repo = _FilterPendingRepository();
        await _pumpTab(
          tester,
          isSeller: true,
          repository: repo,
        );
        await tester.pumpAndSettle();
        expect(repo.summaryCalls, 1);

        Finder chipOf(String label) => find.ancestor(
          of: find.text(label),
          matching: find.byType(FilterChip),
        );

        // The rail is horizontally scrollable — bring the last chip into view.
        await tester.ensureVisible(chipOf('1 Star'));
        await tester.pumpAndSettle();

        final allChipElement = tester.element(chipOf('All'));
        final oneStarElement = tester.element(chipOf('1 Star'));

        await tester.tap(chipOf('1 Star'));
        await tester.pump(); // filtered page is still pending

        // The rail is still there — not even one frame without it.
        expect(find.byType(FilterChip), findsNWidgets(6));
        expect(find.text('All'), findsOneWidget);
        expect(find.text('1 Star'), findsOneWidget);
        expect(
          identical(tester.element(chipOf('All')), allChipElement),
          isTrue,
          reason: 'rail elements must be reused, never unmounted',
        );
        expect(
          identical(tester.element(chipOf('1 Star')), oneStarElement),
          isTrue,
          reason: 'the selected chip keeps its element (no flash)',
        );

        // Selection is applied immediately, not after the request completes.
        expect(tester.widget<FilterChip>(chipOf('1 Star')).selected, isTrue);
        expect(tester.widget<FilterChip>(chipOf('All')).selected, isFalse);

        // Only the list region shows loading; the summary is not re-fetched
        // for a list-filter change.
        expect(find.byType(CircularProgressIndicator), findsOneWidget);
        expect(repo.summaryCalls, 1, reason: 'summary only changes per side');
        expect(repo.receivedRatingValues, [null, 1]);

        repo.filtered.complete(Result.success([_rating('r5', value: 5)]));
        await tester.pumpAndSettle();

        expect(tester.widget<FilterChip>(chipOf('1 Star')).selected, isTrue);
        expect(find.text('Pembelian Terverifikasi'), findsOneWidget);
        expect(repo.summaryCalls, 1);
      },
    );

    // Same guarantee on the Diberikan side: filter selection updates
    // immediately, the rail survives the in-flight request, and the request
    // carries the star filter.
    testWidgets(
      'the given rail stays mounted and filters server-side while loading',
      (tester) async {
        tester.view.physicalSize = const Size(1000, 800);
        tester.view.devicePixelRatio = 1.0;
        addTearDown(() {
          tester.view.resetPhysicalSize();
          tester.view.resetDevicePixelRatio();
        });

        final repo = _FilterPendingRepository();
        await _pumpTab(
          tester,
          isSeller: true,
          repository: repo,
        );
        await tester.pumpAndSettle();

        await tester.tap(find.text('Diberikan'));
        await tester.pumpAndSettle();
        expect(repo.givenRatingValues, [null]);

        Finder chipOf(String label) => find.ancestor(
          of: find.text(label),
          matching: find.byType(FilterChip),
        );
        final fiveStarElement = tester.element(chipOf('5 Stars'));

        await tester.tap(chipOf('5 Stars'));
        await tester.pump();

        expect(find.byType(FilterChip), findsNWidgets(6));
        expect(
          identical(tester.element(chipOf('5 Stars')), fiveStarElement),
          isTrue,
        );
        expect(tester.widget<FilterChip>(chipOf('5 Stars')).selected, isTrue);
        expect(repo.givenRatingValues, [null, 5]);

        repo.filtered.complete(Result.success([_rating('g5', value: 5)]));
        await tester.pumpAndSettle();

        expect(tester.widget<FilterChip>(chipOf('5 Stars')).selected, isTrue);
        expect(find.text('Pembelian Terverifikasi'), findsOneWidget);
      },
    );
  });
}

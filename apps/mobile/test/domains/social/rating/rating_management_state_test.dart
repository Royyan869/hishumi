import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/rating/rating.dart';

// R-MGMT CANONICAL STATE TEST — RatingManagementState / RatingManagement.
//
// Locks the explicit error-reset contract (same as RatingListState):
//   - copyWith() with no error args PRESERVES the current error
//   - copyWith(clearError: true) clears the error and preserves everything else
//   - a submit start clears any previous error (in-flight is clean)
//   - success never leaves a stale error; a new failure stores the newest error
//   - clearError() genuinely produces an error-free state

Rating _rating(String id) => Rating(
  id: id,
  orderId: 'o-$id',
  buyerId: 'b1',
  sellerId: 's1',
  ratingValue: 4,
  createdAt: DateTime.utc(2026, 7, 1),
);

/// Controllable canonical repository: sequenced create results or a held
/// pending future for observing in-flight state.
class _FakeCreateRepository implements IRatingRepository {
  final List<Result<Rating>> results = <Result<Rating>>[];
  Completer<Result<Rating>>? pending;
  int createCalls = 0;
  String? lastOrderId;
  int? lastRatingValue;
  String? lastComment;

  @override
  Future<Result<Rating>> createRatingForOrder({
    required String orderId,
    required int ratingValue,
    String? comment,
  }) {
    createCalls++;
    lastOrderId = orderId;
    lastRatingValue = ratingValue;
    lastComment = comment;
    final held = pending;
    if (held != null) return held.future;
    if (results.isNotEmpty) return Future.value(results.removeAt(0));
    throw StateError('no canned create result');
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
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<Rating?>> getRatingForOrder({required String orderId}) async =>
      Result.success(null);

  @override
  Future<Result<RatingSummary>> getRatingSummary({
    required String ownerId,
    required RatingSummaryDirection direction,
  }) async => Result.success(
    const RatingSummary(
      totalRatings: 0,
      averageRating: 0,
      oneStarCount: 0,
      twoStarCount: 0,
      threeStarCount: 0,
      fourStarCount: 0,
      fiveStarCount: 0,
    ),
  );
}

({ProviderContainer container, _FakeCreateRepository repo}) _createHarness(
  _FakeCreateRepository repo,
) {
  final container = ProviderContainer(
    overrides: [ratingRepositoryProvider.overrideWithValue(repo)],
  );
  addTearDown(container.dispose);
  return (container: container, repo: repo);
}

void main() {
  group('RatingManagementState.copyWith contract', () {
    test('no error args → current error is preserved', () {
      const state = RatingManagementState(isProcessing: true, error: 'old');
      final next = state.copyWith();
      expect(next.error, 'old');
      expect(next.isProcessing, isTrue);
    });

    test('clearError:true clears the error and preserves other fields', () {
      const state = RatingManagementState(isProcessing: true, error: 'old');
      final next = state.copyWith(clearError: true);
      expect(next.error, isNull);
      expect(
        next.isProcessing,
        isTrue,
        reason: 'isProcessing must be untouched',
      );
    });

    test('a non-null error still replaces the previous error', () {
      const state = RatingManagementState(error: 'old');
      expect(state.copyWith(error: 'new').error, 'new');
    });

    test('clearError on a clean state keeps it clean', () {
      const state = RatingManagementState(isProcessing: false);
      final next = state.copyWith(clearError: true);
      expect(next.error, isNull);
      expect(next.isProcessing, isFalse);
    });
  });

  group('RatingManagement.clearError()', () {
    test(
      'a state with an error is genuinely cleared (other fields kept)',
      () async {
        final h = _createHarness(
          _FakeCreateRepository()..results.add(Result.error('server rejected')),
        );
        final notifier = h.container.read(ratingManagementProvider.notifier);

        final failed = await notifier.createRatingForOrder(
          orderId: 'o1',
          ratingValue: 4,
        );
        expect(failed, isNull);
        expect(
          h.container.read(ratingManagementProvider).error,
          'server rejected',
        );

        notifier.clearError();
        final state = h.container.read(ratingManagementProvider);
        expect(state.error, isNull, reason: 'clearError must actually clear');
        expect(state.isProcessing, isFalse);
      },
    );

    test('an already-clean state stays clean after clearError', () async {
      final h = _createHarness(_FakeCreateRepository());
      final notifier = h.container.read(ratingManagementProvider.notifier);

      notifier.clearError();
      final state = h.container.read(ratingManagementProvider);
      expect(state.error, isNull);
      expect(state.isProcessing, isFalse);
    });
  });

  group('RatingManagement.createRatingForOrder state cycles', () {
    test(
      'error → retry start clears the error in-flight → success leaves no error',
      () async {
        final repo = _FakeCreateRepository()
          ..results.add(Result.error('first attempt failed'));
        final h = _createHarness(repo);
        final notifier = h.container.read(ratingManagementProvider.notifier);

        // Cycle 1: failure stores its error.
        expect(
          await notifier.createRatingForOrder(orderId: 'o1', ratingValue: 3),
          isNull,
        );
        expect(
          h.container.read(ratingManagementProvider).error,
          'first attempt failed',
        );

        // Cycle 2: retry held pending so the in-flight state is observable.
        repo.pending = Completer<Result<Rating>>();
        final retry = notifier.createRatingForOrder(
          orderId: 'o1',
          ratingValue: 5,
        );

        var state = h.container.read(ratingManagementProvider);
        expect(state.isProcessing, isTrue);
        expect(
          state.error,
          isNull,
          reason: 'a new submit must clear the previous error before in-flight',
        );

        repo.pending!.complete(Result.success(_rating('r-ok')));
        final created = await retry;

        expect(created, isNotNull);
        state = h.container.read(ratingManagementProvider);
        expect(state.isProcessing, isFalse);
        expect(
          state.error,
          isNull,
          reason: 'success must not leave a stale error',
        );
      },
    );

    test('error → retry → NEW error stores the newest error', () async {
      final repo = _FakeCreateRepository()
        ..results.add(Result.error('first failure'))
        ..results.add(Result.error('second failure'));
      final h = _createHarness(repo);
      final notifier = h.container.read(ratingManagementProvider.notifier);

      await notifier.createRatingForOrder(orderId: 'o1', ratingValue: 4);
      expect(h.container.read(ratingManagementProvider).error, 'first failure');

      await notifier.createRatingForOrder(orderId: 'o1', ratingValue: 4);
      expect(
        h.container.read(ratingManagementProvider).error,
        'second failure',
      );
      expect(repo.createCalls, 2);
    });

    test(
      'validation failure sets its error; a later success clears it',
      () async {
        final repo = _FakeCreateRepository()
          ..results.add(Result.success(_rating('r-new')));
        final h = _createHarness(repo);
        final notifier = h.container.read(ratingManagementProvider.notifier);

        final invalid = await notifier.createRatingForOrder(
          orderId: 'o1',
          ratingValue: 0,
        );
        expect(invalid, isNull);
        expect(
          h.container.read(ratingManagementProvider).error,
          'RATING_OUT_OF_RANGE',
        );
        expect(repo.createCalls, 0, reason: 'invalid value never hits the API');

        final created = await notifier.createRatingForOrder(
          orderId: 'o1',
          ratingValue: 4,
        );
        expect(created, isNotNull);
        final state = h.container.read(ratingManagementProvider);
        expect(state.error, isNull);
        expect(state.isProcessing, isFalse);
      },
    );

    test(
      'create-flow regression: success maps canonically, exactly once',
      () async {
        final repo = _FakeCreateRepository()
          ..results.add(Result.success(_rating('r-new')));
        final h = _createHarness(repo);
        final notifier = h.container.read(ratingManagementProvider.notifier);

        final created = await notifier.createRatingForOrder(
          orderId: 'order-77',
          ratingValue: 5,
          comment: 'mantap',
        );

        expect(created, isNotNull);
        expect(created!.id, 'r-new');
        expect(repo.createCalls, 1);
        expect(repo.lastOrderId, 'order-77');
        expect(repo.lastRatingValue, 5);
        expect(repo.lastComment, 'mantap');
      },
    );
  });
}

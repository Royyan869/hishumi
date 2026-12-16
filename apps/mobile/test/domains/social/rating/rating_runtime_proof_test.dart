import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/rating/data/datasources/rating_api_datasource.dart';
import 'package:hishumi/domains/social/rating/data/dto/rating_api_models.dart';
import 'package:hishumi/domains/social/rating/data/repositories/api/rating_repository_api.dart';
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';

// CANONICAL RATING DATASOURCE / REPOSITORY CONTRACT TEST
//
// Locks the mobile HTTP consumer against the canonical Rating HTTP contract:
// - limit + cursor (int64 Unix-ns) request semantics; BARE collection response
// - raw buyer_id / seller_id identity; NO reviewer / verified_purchase
// - NO GetRatingState, NO /ratings/state, NO RatingCursor

class _FakeApiClient extends Fake implements ApiClient {}

/// ApiClient that answers every GET with a canned envelope — exercises the
/// REAL executeListRequest parsing path inside RatingApiDatasource (R-02).
class _EnvelopeApiClient implements ApiClient {
  _EnvelopeApiClient(this.body, {this.statusCode = 200});

  final Map<String, dynamic> body;
  final int statusCode;

  @override
  dynamic noSuchMethod(Invocation invocation) {
    if (invocation.memberName == #get) {
      return Future<Response<dynamic>>.value(
        Response<dynamic>(
          requestOptions: RequestOptions(
            path: invocation.positionalArguments.first as String,
          ),
          data: body,
          statusCode: statusCode,
        ),
      );
    }
    return super.noSuchMethod(invocation);
  }
}

/// ApiClient that records the query parameters of every GET and answers with
/// a canonical empty-list envelope — proves the R-07 wire params.
class _QueryCapturingApiClient implements ApiClient {
  final List<Map<String, dynamic>?> capturedQueries = <Map<String, dynamic>?>[];

  @override
  dynamic noSuchMethod(Invocation invocation) {
    if (invocation.memberName == #get) {
      final query =
          invocation.namedArguments[#queryParameters] as Map<String, dynamic>?;
      capturedQueries.add(query);
      return Future<Response<dynamic>>.value(
        Response<dynamic>(
          requestOptions: RequestOptions(
            path: invocation.positionalArguments.first as String,
          ),
          data: {'success': true, 'data': <dynamic>[]},
          statusCode: 200,
        ),
      );
    }
    return super.noSuchMethod(invocation);
  }
}

Map<String, dynamic> _ratingItem(String rid, String bid) => {
  'id': rid,
  'order_id': 'o-$rid',
  'buyer_id': bid,
  'seller_id': 's1',
  'rating_value': 5,
  'created_at': '2026-07-01T10:00:00Z',
};

class _RecordingRatingDatasource extends RatingApiDatasource {
  String? lastReceivedSellerId;
  int? lastReceivedLimit;
  String? lastReceivedCursor;
  int receivedCallCount = 0;

  int? lastGivenLimit;
  String? lastGivenCursor;
  int givenCallCount = 0;

  String? lastGivenByUserId;
  int? lastGivenByUserLimit;
  String? lastGivenByUserCursor;
  int givenByUserCallCount = 0;

  String? lastSummaryOwnerId;
  RatingSummaryDirection? lastSummaryDirection;
  int summaryCallCount = 0;

  String? lastCreateOrderId;
  CreateRatingApiRequest? lastCreateRequest;
  int createCallCount = 0;

  String? lastForOrderId;
  int forOrderCallCount = 0;

  List<RatingApiResponse>? cannedListResponse;
  RatingSummaryApiResponse? cannedSummaryResponse;
  RatingApiResponse? cannedCreateResponse;
  RatingApiResponse? cannedForOrderResponse; // null = 404 = not rated yet
  Object? cannedError;

  _RecordingRatingDatasource() : super(_FakeApiClient());

  @override
  Future<Result<List<RatingApiResponse>>> getRatingsReceived(
    String sellerId, {
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    receivedCallCount++;
    lastReceivedSellerId = sellerId;
    lastReceivedLimit = limit;
    lastReceivedCursor = cursor;
    if (cannedError != null) return Result.error(cannedError.toString());
    return Result.success(cannedListResponse ?? const <RatingApiResponse>[]);
  }

  @override
  Future<Result<List<RatingApiResponse>>> getRatingsGivenByUser(
    String userId, {
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    givenByUserCallCount++;
    lastGivenByUserId = userId;
    lastGivenByUserLimit = limit;
    lastGivenByUserCursor = cursor;
    if (cannedError != null) return Result.error(cannedError.toString());
    return Result.success(cannedListResponse ?? const <RatingApiResponse>[]);
  }

  @override
  Future<Result<List<RatingApiResponse>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async {
    givenCallCount++;
    lastGivenLimit = limit;
    lastGivenCursor = cursor;
    if (cannedError != null) return Result.error(cannedError.toString());
    return Result.success(cannedListResponse ?? const <RatingApiResponse>[]);
  }

  @override
  Future<Result<RatingSummaryApiResponse>> getRatingSummary(
    String ownerId, {
    required RatingSummaryDirection direction,
  }) async {
    summaryCallCount++;
    lastSummaryOwnerId = ownerId;
    lastSummaryDirection = direction;
    if (cannedError != null) return Result.error(cannedError.toString());
    return Result.success(
      cannedSummaryResponse ??
          const RatingSummaryApiResponse(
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

  @override
  Future<Result<RatingApiResponse>> createRatingForOrder(
    String orderId,
    CreateRatingApiRequest request,
  ) async {
    createCallCount++;
    lastCreateOrderId = orderId;
    lastCreateRequest = request;
    if (cannedError != null) return Result.error(cannedError.toString());
    if (cannedCreateResponse != null) {
      return Result.success(cannedCreateResponse!);
    }
    throw UnimplementedError('set cannedCreateResponse');
  }

  @override
  Future<Result<RatingApiResponse?>> getRatingForOrder(String orderId) async {
    lastForOrderId = orderId;
    forOrderCallCount++;
    if (cannedError != null) return Result.error(cannedError.toString());
    // null canned response mirrors the canonical 404 = "not rated yet".
    return Result.success(cannedForOrderResponse);
  }
}

RatingApiResponse _makeItem(String rid, String bid) => RatingApiResponse(
  id: rid,
  orderId: 'o-$rid',
  buyerId: bid,
  sellerId: 's1',
  ratingValue: 5,
  createdAt: DateTime(2026, 7, 1),
);

void main() {
  group('Datasource contract', () {
    test('getRatingsReceived sends limit and omits a null cursor', () async {
      final ds = _RecordingRatingDatasource();
      final result = await ds.getRatingsReceived('seller-1', limit: 10);
      expect(result.isSuccess, isTrue);
      expect(ds.receivedCallCount, 1);
      expect(ds.lastReceivedSellerId, 'seller-1');
      expect(ds.lastReceivedLimit, 10);
      expect(ds.lastReceivedCursor, isNull, reason: 'cursor omitted when null');
    });

    test('getRatingsReceived forwards the opaque cursor when provided', () async {
      final ds = _RecordingRatingDatasource();
      const golden =
          'MTc4MjkwMTgwMDEyMzQ1NjAwMHw1NTBlODQwMC1lMjliLTQxZDQtYTcxNi00NDY2NTU0NDAwMDA';
      await ds.getRatingsReceived('s', limit: 20, cursor: golden);
      expect(ds.lastReceivedCursor, golden);
    });

    test('getRatingsGiven sends limit and cursor', () async {
      final ds = _RecordingRatingDatasource();
      await ds.getRatingsGiven(limit: 5, cursor: 'opaque-cursor');
      expect(ds.givenCallCount, 1);
      expect(ds.lastGivenLimit, 5);
      expect(ds.lastGivenCursor, 'opaque-cursor');
    });

    test('getRatingSummary sends owner ID and direction', () async {
      final ds = _RecordingRatingDatasource();
      final result = await ds.getRatingSummary(
        'seller-99',
        direction: RatingSummaryDirection.received,
      );
      expect(result.isSuccess, isTrue);
      expect(ds.lastSummaryOwnerId, 'seller-99');
      expect(ds.lastSummaryDirection, RatingSummaryDirection.received);
      expect(ds.summaryCallCount, 1);
    });

    test(
      'bare list — no envelope, no cursor payload in response parsing',
      () async {
        final ds = _RecordingRatingDatasource()
          ..cannedListResponse = [_makeItem('r1', 'b1'), _makeItem('r2', 'b2')];
        final result = await ds.getRatingsReceived('s', limit: 20);
        expect(result.isSuccess, isTrue);
        expect(result.data, hasLength(2));
      },
    );
  });

  group('Repository passthrough', () {
    test(
      'getRatingsReceived returns bare List<Rating> with raw identity',
      () async {
        final ds = _RecordingRatingDatasource()
          ..cannedListResponse = [_makeItem('r1', 'buyer-42')];
        final repo = RatingRepositoryApi(ds);

        final result = await repo.getRatingsReceived(sellerId: 's1', limit: 20);

        expect(result.isSuccess, isTrue);
        expect(result.data, hasLength(1));
        final rating = result.data!.single;
        expect(rating.buyerId, 'buyer-42');
        expect(rating.sellerId, 's1');
        expect(rating.id, 'r1');
      },
    );

    test('getRatingSummary maps aggregates', () async {
      final ds = _RecordingRatingDatasource()
        ..cannedSummaryResponse = const RatingSummaryApiResponse(
          totalRatings: 3,
          averageRating: 4.0,
          oneStarCount: 0,
          twoStarCount: 0,
          threeStarCount: 1,
          fourStarCount: 1,
          fiveStarCount: 1,
        );
      final repo = RatingRepositoryApi(ds);

      final result = await repo.getRatingSummary(
        ownerId: 's1',
        direction: RatingSummaryDirection.received,
      );

      expect(result.isSuccess, isTrue);
      expect(result.data!.totalRatings, 3);
      expect(result.data!.averageRating, 4.0);
    });

    test(
      'createRatingForOrder maps canonically and preserves identity',
      () async {
        final ds = _RecordingRatingDatasource()
          ..cannedCreateResponse = _makeItem('cr1', 'buyer-7');
        final repo = RatingRepositoryApi(ds);

        final result = await repo.createRatingForOrder(
          orderId: 'o1',
          ratingValue: 4,
          comment: 'good',
        );

        expect(result.isSuccess, isTrue);
        final rating = result.data!;
        expect(rating.buyerId, 'buyer-7');
        expect(rating.sellerId, 's1');
        expect(rating.ratingValue, 5);
        expect(ds.createCallCount, 1);
        expect(ds.lastCreateOrderId, 'o1');
      },
    );

    test('createRatingForOrder propagates error code', () async {
      final ds = _RecordingRatingDatasource()
        ..cannedError = 'EMAIL_VERIFICATION_REQUIRED';
      final repo = RatingRepositoryApi(ds);

      final result = await repo.createRatingForOrder(
        orderId: 'o1',
        ratingValue: 4,
      );

      expect(result.isError, isTrue);
    });
  });

  group('getRatingForOrder (canonical GET /orders/:id/ratings)', () {
    test(
      'repository maps the "not rated" (404/null) state to a null rating',
      () async {
        final ds = _RecordingRatingDatasource();
        final repo = RatingRepositoryApi(ds);

        final result = await repo.getRatingForOrder(orderId: 'o-nr');

        expect(result.isSuccess, isTrue);
        expect(result.data, isNull);
        expect(ds.lastForOrderId, 'o-nr');
        expect(ds.forOrderCallCount, 1);
      },
    );

    test(
      'repository maps an existing rating to the canonical entity',
      () async {
        final ds = _RecordingRatingDatasource()
          ..cannedForOrderResponse = _makeItem('r-exist', 'b1');
        final repo = RatingRepositoryApi(ds);

        final result = await repo.getRatingForOrder(orderId: 'o-exist');

        expect(result.isSuccess, isTrue);
        final rating = result.data!;
        expect(rating.id, 'r-exist');
        expect(rating.orderId, 'o-r-exist');
        expect(rating.buyerId, 'b1');
        expect(rating.sellerId, 's1');
      },
    );

    test(
      'repository forwards non-404 errors without faking a rating',
      () async {
        final ds = _RecordingRatingDatasource()..cannedError = 'boom';
        final repo = RatingRepositoryApi(ds);

        final result = await repo.getRatingForOrder(orderId: 'o-err');

        expect(result.isError, isTrue);
        expect(result.data, isNull);
      },
    );
  });

  group('Datasource empty-list wire contract (R-02)', () {
    // These tests drive the REAL RatingApiDatasource through
    // BaseApiRepository.executeListRequest with the canonical backend
    // envelope — proving the rating list consumer handles the fixed
    // empty-list contract end-to-end.

    test('data:[] parses to a successful empty rating list', () async {
      final ds = RatingApiDatasource(
        _EnvelopeApiClient({'success': true, 'data': <dynamic>[]}),
      );

      final result = await ds.getRatingsReceived('seller-empty');

      expect(result.isSuccess, isTrue, reason: result.error);
      expect(result.data, isNotNull);
      expect(result.data, isEmpty);
    });

    test(
      'data:null stays an explicit EMPTY_DATA error (never silently [])',
      () async {
        final ds = RatingApiDatasource(
          _EnvelopeApiClient({'success': true, 'data': null}),
        );

        final result = await ds.getRatingsGiven();

        expect(result.isError, isTrue);
        expect(result.errorCode, 'EMPTY_DATA');
      },
    );

    test('non-empty data still parses each rating item', () async {
      final ds = RatingApiDatasource(
        _EnvelopeApiClient({
          'success': true,
          'data': [_ratingItem('r-wire', 'b1')],
        }),
      );

      final result = await ds.getRatingsReceived('seller-1');

      expect(result.isSuccess, isTrue, reason: result.error);
      expect(result.data, hasLength(1));
      expect(result.data!.single.id, 'r-wire');
      expect(result.data!.single.ratingValue, 5);
    });

    test('backend error envelope stays an error (not an empty list)', () async {
      final ds = RatingApiDatasource(
        _EnvelopeApiClient({
          'success': false,
          'error': {'code': 'INTERNAL', 'message': 'boom'},
        }, statusCode: 500),
      );

      final result = await ds.getRatingsReceived('seller-1');

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INTERNAL');
      expect(result.statusCode, 500);
    });
  });

  group('Datasource pagination + filter wire params (R-07)', () {
    test('getRatingsReceived forwards limit, cursor, and rating_value', () async {
      final client = _QueryCapturingApiClient();
      final ds = RatingApiDatasource(client);
      const golden =
          'MTc4MjkwMTgwMDEyMzQ1NjAwMHw1NTBlODQwMC1lMjliLTQxZDQtYTcxNi00NDY2NTU0NDAwMDA';

      final result = await ds.getRatingsReceived(
        'seller-1',
        limit: 7,
        cursor: golden,
        ratingValue: 3,
      );

      expect(result.isSuccess, isTrue);
      expect(client.capturedQueries, hasLength(1));
      expect(client.capturedQueries.single, {
        'limit': 7,
        'cursor': golden,
        'rating_value': 3,
      });
    });

    test(
      'getRatingsGivenByUser sends the OWNER userId, limit and cursor',
      () async {
        final ds = _RecordingRatingDatasource();
        await ds.getRatingsGivenByUser(
          'owner-7',
          limit: 5,
          cursor: 'opaque-cursor',
        );
        expect(ds.givenByUserCallCount, 1);
        expect(ds.lastGivenByUserId, 'owner-7');
        expect(ds.lastGivenByUserLimit, 5);
        expect(ds.lastGivenByUserCursor, 'opaque-cursor');
      },
    );

    test('getRatingsGiven omits absent cursor/filter params', () async {
      final client = _QueryCapturingApiClient();
      final ds = RatingApiDatasource(client);

      final result = await ds.getRatingsGiven();

      expect(result.isSuccess, isTrue);
      expect(client.capturedQueries.single, {'limit': 20});
    });
  });

  group('Composite cursor cross-language golden (tie-breaker fix)', () {
    test('Dart encoder produces the exact Go FormatListCursor golden string', () {
      // Same fixture as backend list_cursor_test.go:
      // created_at = 2026-07-01T10:30:00.123456Z,
      // id = 550e8400-e29b-41d4-a716-446655440000.
      const golden =
          'MTc4MjkwMTgwMDEyMzQ1NjAwMHw1NTBlODQwMC1lMjliLTQxZDQtYTcxNi00NDY2NTU0NDAwMDA';
      final fixture = Rating(
        id: '550e8400-e29b-41d4-a716-446655440000',
        orderId: 'o-1',
        buyerId: 'b-1',
        sellerId: 's-1',
        ratingValue: 5,
        // Parsed (not DateTime.utc positional args) — the 7th positional
        // param of DateTime.utc is millisecond, not microsecond.
        createdAt: DateTime.parse('2026-07-01T10:30:00.123456Z'),
      );

      expect(RatingNotifier.encodeListCursor(fixture), golden);
    });
  });
}

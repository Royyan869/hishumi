/// HTTP contract tests for [SavedItemRepository].
///
/// Proves the six saved-items endpoints against the backend contract
/// (verified in WS-03 Deep-Dive 02) through the REAL production pipeline:
///
///   scripted [HttpClientAdapter] → Dio → AuthInterceptor → ErrorInterceptor
///   → BaseApiRepository.executeRequest/executeVoidRequest → Result
///
/// Only the transport is replaced (`client.dio.httpClientAdapter`), the same
/// seam used by `test/core/api/transport_failure_classification_contract_test.dart`.
/// Interceptors stay active, so requests are representative of production.
/// No refresh-token behavior is claimed here: the test [ApiClient] has no
/// credential storage, so a 401 simply propagates as [Result.error].
///
/// What must NEVER regress (negative proof in every error test):
/// an [isSaved] failure must surface as [Result.error] — never as
/// `Result.success(false)`.
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';

/// Scripted transport. Routes by handler set per test; records requests so
/// tests can assert the representative request config (method, path, query,
/// body) actually hit the wire.
class _ScriptedAdapter implements HttpClientAdapter {
  _ScriptedAdapter(this.respond);

  final Future<ResponseBody> Function(RequestOptions options) respond;
  final List<RequestOptions> requests = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) {
    requests.add(options);
    return respond(options);
  }

  @override
  void close({bool force = false}) {}
}

ResponseBody _json(Map<String, dynamic> envelope, int status) =>
    ResponseBody.fromString(
      jsonEncode(envelope),
      status,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );

Map<String, dynamic> _ok(dynamic data) => <String, dynamic>{
  'success': true,
  'data': data,
};

Map<String, dynamic> _fail(String code, String message) => <String, dynamic>{
  'success': false,
  'error': <String, dynamic>{'code': code, 'message': message},
};

Map<String, dynamic> _forSaleItemJson() => <String, dynamic>{
  'id': 'saved-1',
  'user_id': 'user-1',
  'target_type': 'for_sale',
  'target_id': 'fs-1',
  'intent_type': 'bookmark',
  'seller_id': 'seller-1',
  'created_at': '2026-08-02T10:00:00Z',
  'for_sale_title': 'Showa Koi',
  'for_sale_price': 1250000,
  'quantity_available': 3,
  'for_sale_status': 'active',
  'for_sale_visibility': 'public',
  'media_thumbnail_url': 'https://cdn.example.com/koi-medium.jpg',
};

Map<String, dynamic> _auctionItemJson() => <String, dynamic>{
  'id': 'saved-2',
  'user_id': 'user-1',
  'target_type': 'auction',
  'target_id': 'au-1',
  'intent_type': 'watch',
  'created_at': '2026-08-02T10:00:00Z',
  'auction_title': 'Auction Koi',
  'auction_status': 'active',
  'start_price': 1500000,
  'current_bid': 1750000,
  'end_at': '2026-08-02T12:00:00Z',
};

class _Harness {
  late final _ScriptedAdapter adapter;
  late final SavedItemRepository repo;

  void use(Future<ResponseBody> Function(RequestOptions options) respond) {
    final client = ApiClient(baseUrl: 'http://127.0.0.1:9');
    adapter = _ScriptedAdapter(respond);
    client.dio.httpClientAdapter = adapter;
    repo = SavedItemRepository(apiClient: client);
  }
}

void main() {
  group('GET /saved-items', () {
    test('success parses items + auctions (snake_case)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{
          'user_id': 'user-1',
          'items': [_forSaleItemJson()],
          'auctions': [_auctionItemJson()],
          'total': 2,
          'page': 0,
          'per_page': 0,
        }), 200),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isSuccess, isTrue);
      expect(result.data, hasLength(2));
      final forSale = result.data!.firstWhere((e) => e.isForSale);
      expect(forSale.targetId, 'fs-1');
      expect(forSale.forSaleTitle, 'Showa Koi');
      expect(forSale.forSalePrice, 1250000);
      expect(forSale.mediaThumbnailUrl, contains('koi-medium.jpg'));
      final auction = result.data!.firstWhere((e) => e.isAuction);
      expect(auction.targetId, 'au-1');
      expect(auction.currentBid, 1750000);
      // Representative request: no type filter by default.
      final req = h.adapter.requests.single;
      expect(req.method, 'GET');
      expect(req.uri.path, '/saved-items');
      expect(req.queryParameters.containsKey('type'), isFalse);
    });

    test('type filter is forwarded as query param', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{
          'user_id': 'user-1',
          'items': [_forSaleItemJson()],
          'auctions': null,
          'total': 1,
        }), 200),
      );

      final result = await h.repo.getSavedItems(type: 'for_sale');

      expect(result.isSuccess, isTrue);
      expect(result.data, hasLength(1));
      expect(h.adapter.requests.single.queryParameters['type'], 'for_sale');
    });

    test('items:null becomes empty (backend nil slice)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{
          'user_id': 'user-1',
          'items': null,
          'auctions': [_auctionItemJson()],
          'total': 1,
        }), 200),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isSuccess, isTrue);
      expect(result.data, hasLength(1));
    });

    test('auctions:null becomes empty', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{
          'user_id': 'user-1',
          'items': [_forSaleItemJson()],
          'auctions': null,
          'total': 1,
        }), 200),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isSuccess, isTrue);
      expect(result.data, hasLength(1));
    });

    test('both null becomes empty list (visible-nothing account)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{
          'user_id': 'user-1',
          'items': null,
          'auctions': null,
          'total': 0,
        }), 200),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isSuccess, isTrue);
      expect(result.data, isEmpty);
    });

    test('business error envelope (200 + success:false) is Result.error', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Failed to retrieve'), 200),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INTERNAL_SERVER_ERROR');
      expect(result.statusCode, 200);
    });

    test('HTTP 500 keeps code + status', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Database error'), 500),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isError, isTrue);
      expect(result.errorCode, 'INTERNAL_SERVER_ERROR');
      expect(result.statusCode, 500);
    });

    test('HTTP 401 is Result.error (no silent empty list)', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('UNAUTHORIZED', 'User not authenticated'), 401),
      );

      final result = await h.repo.getSavedItems();

      expect(result.isError, isTrue);
      expect(result.data, isNull);
    });
  });

  group('POST /saved-items', () {
    test('HTTP 201 parses the created SavedItem', () async {
      final h = _Harness();
      h.use((options) async => _json(_ok(_forSaleItemJson()), 201));

      final result = await h.repo.addSavedItem(
        targetType: 'for_sale',
        targetId: 'fs-1',
      );

      expect(result.isSuccess, isTrue);
      expect(result.data!.id, 'saved-1');
      expect(result.data!.targetId, 'fs-1');
      expect(result.data!.isBookmark, isTrue);
      final req = h.adapter.requests.single;
      expect(req.method, 'POST');
      expect(req.uri.path, '/saved-items');
      final body = req.data as Map<String, dynamic>;
      expect(body['target_type'], 'for_sale');
      expect(body['target_id'], 'fs-1');
    });

    test('business error keeps backend code + status', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('OWN_FOR_SALE', 'Cannot save your own forSale'), 400),
      );

      final result = await h.repo.addSavedItem(
        targetType: 'for_sale',
        targetId: 'fs-own',
      );

      expect(result.isError, isTrue);
      expect(result.errorCode, 'OWN_FOR_SALE');
      expect(result.statusCode, 400);
    });

    test('HTTP 500 is Result.error', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Failed to add'), 500),
      );

      final result = await h.repo.addSavedItem(
        targetType: 'auction',
        targetId: 'au-1',
      );

      expect(result.isError, isTrue);
      expect(result.statusCode, 500);
    });
  });

  group('DELETE /saved-items/:id', () {
    test('HTTP 200 is Result success (no optimistic claim needed)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{
          'target_type': 'for_sale',
          'target_id': 'fs-1',
        }), 200),
      );

      final result = await h.repo.removeSavedItem(
        targetType: 'for_sale',
        targetId: 'fs-1',
      );

      expect(result.isSuccess, isTrue);
      final req = h.adapter.requests.single;
      expect(req.method, 'DELETE');
      expect(req.uri.path, '/saved-items/fs-1');
      expect(req.queryParameters['type'], 'for_sale');
    });

    test('missing type param (400) is Result.error', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('BAD_REQUEST', "Missing 'type' query parameter"), 400),
      );

      final result = await h.repo.removeSavedItem(
        targetType: 'bogus',
        targetId: 'fs-1',
      );

      expect(result.isError, isTrue);
      expect(result.statusCode, 400);
    });

    test('HTTP 500 is Result.error', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Failed to remove'), 500),
      );

      final result = await h.repo.removeSavedItem(
        targetType: 'auction',
        targetId: 'au-1',
      );

      expect(result.isError, isTrue);
      expect(result.statusCode, 500);
    });
  });

  group('DELETE /saved-items (clear)', () {
    test('HTTP 200 with data:null is Result success', () async {
      final h = _Harness();
      h.use((options) async => _json(_ok(null), 200));

      final result = await h.repo.clearSavedItems();

      expect(result.isSuccess, isTrue);
      final req = h.adapter.requests.single;
      expect(req.method, 'DELETE');
      expect(req.uri.path, '/saved-items');
    });

    test('error is Result.error', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Failed to clear'), 500),
      );

      final result = await h.repo.clearSavedItems(type: 'auction');

      expect(result.isError, isTrue);
      expect(h.adapter.requests.single.queryParameters['type'], 'auction');
    });
  });

  group('GET /saved-items/count', () {
    test('count:int is Result.success', () async {
      final h = _Harness();
      h.use((options) async => _json(_ok(<String, dynamic>{'count': 3}), 200));

      final result = await h.repo.getSavedItemsCount();

      expect(result.isSuccess, isTrue);
      expect(result.data, 3);
      expect(h.adapter.requests.single.uri.path, '/saved-items/count');
    });

    test('non-int count is a structured parse error (not success)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{'count': '3'}), 200),
      );

      final result = await h.repo.getSavedItemsCount();

      expect(result.isError, isTrue);
      expect(result.error, ApiFailure.invalidResponse.name);
      expect(result.data, isNull);
    });

    test('backend error is Result.error', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Failed to count'), 500),
      );

      final result = await h.repo.getSavedItemsCount();

      expect(result.isError, isTrue);
      expect(result.statusCode, 500);
    });
  });

  group('GET /saved-items/check', () {
    test('is_saved:true is Result.success(true)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{'is_saved': true}), 200),
      );

      final result = await h.repo.isSaved(
        targetType: 'for_sale',
        targetId: 'fs-1',
      );

      expect(result.isSuccess, isTrue);
      expect(result.data, isTrue);
      final req = h.adapter.requests.single;
      expect(req.uri.path, '/saved-items/check');
      expect(req.queryParameters['type'], 'for_sale');
      expect(req.queryParameters['id'], 'fs-1');
    });

    test('is_saved:false (200) is Result.success(false)', () async {
      final h = _Harness();
      h.use(
        (options) async => _json(_ok(<String, dynamic>{'is_saved': false}), 200),
      );

      final result = await h.repo.isSaved(
        targetType: 'auction',
        targetId: 'au-9',
      );

      expect(result.isSuccess, isTrue);
      expect(result.data, isFalse);
    });

    test('HTTP 400 is Result.error — never success(false)', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('BAD_REQUEST', "Missing 'type' query parameter"), 400),
      );

      final result = await h.repo.isSaved(
        targetType: 'bogus',
        targetId: 'x',
      );

      expect(result.isSuccess, isFalse);
      expect(result.isError, isTrue);
      expect(result.data, isNull);
    });

    test('HTTP 401 is Result.error — never success(false)', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('UNAUTHORIZED', 'User not authenticated'), 401),
      );

      final result = await h.repo.isSaved(
        targetType: 'for_sale',
        targetId: 'fs-1',
      );

      expect(result.isError, isTrue);
      expect(result.data, isNull);
    });

    test('HTTP 500 is Result.error — never success(false)', () async {
      final h = _Harness();
      h.use(
        (options) async =>
            _json(_fail('INTERNAL_SERVER_ERROR', 'Failed to check'), 500),
      );

      final result = await h.repo.isSaved(
        targetType: 'for_sale',
        targetId: 'fs-1',
      );

      expect(result.isError, isTrue);
      expect(result.data, isNull);
      expect(result.statusCode, 500);
    });

    test('malformed payload is Result.error — never success(false)', () async {
      final h = _Harness();
      h.use((options) async => _json(_ok(<String, dynamic>{}), 200));

      final result = await h.repo.isSaved(
        targetType: 'for_sale',
        targetId: 'fs-1',
      );

      expect(result.isError, isTrue);
      expect(result.data, isNull);
    });
  });
}

import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/user/preference/seller/data/datasources/seller_api_datasource.dart';
import 'package:hishumi/domains/user/preference/seller/data/mappers/seller_mapper.dart';
import 'package:hishumi/domains/user/preference/seller/data/models/api/seller_api_models.dart';

class _CannedAdapter implements HttpClientAdapter {
  _CannedAdapter({required this.statusCode, required this.body});

  final int statusCode;
  final Map<String, dynamic> body;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    return ResponseBody.fromBytes(
      utf8.encode(jsonEncode(body)),
      statusCode,
      headers: {
        Headers.contentTypeHeader: ['application/json'],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

SellerApiDatasource _datasource(_CannedAdapter adapter) {
  final client = ApiClient(baseUrl: 'http://127.0.0.1:9');
  client.dio.httpClientAdapter = adapter;
  return SellerApiDatasource(apiClient: client);
}

void main() {
  group('Seller earnings canonical contract', () {
    test('API model parses only canonical fields', () {
      final model = SellerEarningsApiModel.fromJson(const {
        'lifetime_earnings': 115000,
        'available_balance': 65000,
        'total_withdrawn': 50000,
        'withdrawal_fee_amount': 5000,
      });

      expect(model.lifetimeEarnings, 115000);
      expect(model.availableBalance, 65000);
      expect(model.totalWithdrawn, 50000);
      expect(model.withdrawalFeeAmount, 5000);

      final json = model.toJson();
      expect(json.keys.toSet(), {
        'lifetime_earnings',
        'available_balance',
        'total_withdrawn',
        'withdrawal_fee_amount',
      });

      expect(
        () => SellerEarningsApiModel.fromJson(const {
          'lifetime_earnings': 115000,
        }),
        throwsA(anything),
        reason: 'a missing canonical field must not silently become zero',
      );
    });

    test('mapper maps the canonical API model to one entity', () {
      final entity = SellerEarningsMapper.fromApiModel(
        sellerId: 'seller-1',
        apiModel: const SellerEarningsApiModel(
          lifetimeEarnings: 115000,
          availableBalance: 65000,
          totalWithdrawn: 50000,
          withdrawalFeeAmount: 5000,
        ),
      );

      expect(entity.sellerId, 'seller-1');
      expect(entity.lifetimeEarnings, 115000);
      expect(entity.availableBalance, 65000);
      expect(entity.totalWithdrawn, 50000);
      expect(entity.withdrawalFeeAmount, 5000);
    });

    test('datasource parses canonical success response', () async {
      final datasource = _datasource(
        _CannedAdapter(
          statusCode: 200,
          body: const {
            'success': true,
            'data': {
              'lifetime_earnings': 115000,
              'available_balance': 65000,
              'total_withdrawn': 50000,
              'withdrawal_fee_amount': 5000,
            },
          },
        ),
      );

      final model = await datasource.getEarnings('seller-1');
      expect(model.lifetimeEarnings, 115000);
      expect(model.availableBalance, 65000);
      expect(model.totalWithdrawn, 50000);
      expect(model.withdrawalFeeAmount, 5000);
    });

    test(
      'datasource propagates a server error instead of returning zero',
      () async {
        final datasource = _datasource(
          _CannedAdapter(
            statusCode: 500,
            body: const {'success': false, 'message': 'boom'},
          ),
        );

        await expectLater(
          datasource.getEarnings('seller-1'),
          throwsA(anything),
        );
      },
    );

    test('datasource rejects a malformed success response', () async {
      final datasource = _datasource(
        _CannedAdapter(statusCode: 200, body: const {'success': true}),
      );

      await expectLater(
        datasource.getEarnings('seller-1'),
        throwsA(isA<FormatException>()),
      );
    });
  });
}

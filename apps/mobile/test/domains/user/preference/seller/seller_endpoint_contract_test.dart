import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription.dart';
import 'package:hishumi/domains/user/preference/seller/data/remote/seller_remote_datasource.dart';
import 'package:hishumi/domains/user/preference/seller/data/repositories/seller_repository_impl.dart';

class _RecordingApiClient implements ApiClient {
  String? lastGetPath;
  String? lastPostPath;
  dynamic lastPostData;
  Map<String, dynamic>? lastGetQuery;
  int responseStatusCode = 200;

  dynamic getPayload = <String, dynamic>{'data': <String, dynamic>{}};
  dynamic postPayload = <String, dynamic>{'data': <String, dynamic>{}};

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastGetPath = path;
    lastGetQuery = queryParameters;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: getPayload as T,
      statusCode: responseStatusCode,
    );
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastPostPath = path;
    lastPostData = data;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: postPayload as T,
      statusCode: responseStatusCode,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeSellerRemoteDatasource extends SellerRemoteDatasource {
  final Map<String, dynamic> subscriptionPayload;

  _FakeSellerRemoteDatasource(this.subscriptionPayload)
    : super(apiClient: _RecordingApiClient());

  @override
  Future<Map<String, dynamic>> getSubscription(String sellerId) async {
    return subscriptionPayload;
  }
}

void main() {
  group('Seller endpoint contract', () {
    test(
      'subscription/performance endpoints use self route (no sellerId segment)',
      () async {
        final client = _RecordingApiClient()
          ..getPayload = {'data': <String, dynamic>{}};
        final ds = SellerRemoteDatasource(apiClient: client);

        await ds.getSubscription('seller-123');
        expect(client.lastGetPath, '/seller/subscription');

        await ds.getPerformance('seller-123');
        expect(client.lastGetPath, '/seller/performance');
      },
    );

    test(
      'null subscription data throws instead of fabricating status',
      () async {
        // Negative contract (OWNER TRUTH T1): a user who never paid is
        // 'none', never 'expired'. The datasource must surface missing data
        // as an error — it must never synthesize an 'expired' payload.
        final client = _RecordingApiClient()
          ..getPayload = <String, dynamic>{'data': null};
        final ds = SellerRemoteDatasource(apiClient: client);

        await expectLater(ds.getSubscription('seller-123'), throwsA(anything));
      },
    );

    test('onboarding/initiate keep canonical seller routes', () async {
      final client = _RecordingApiClient();
      final ds = SellerRemoteDatasource(apiClient: client);

      await ds.performOnboarding('Store Name');
      expect(client.lastPostPath, '/seller/onboarding');

      client.postPayload = {
        'data': {
          'payment_id': 'p1',
          'payment_url': 'https://pay',
          'gross_amount': 1000,
          'expired_at': '2026-01-01T00:00:00Z',
        },
      };
      await ds.initiateSubscriptionPayment(paymentMethodCode: 'bca_va');
      expect(client.lastPostPath, '/seller/subscription/initiate');
      // PMF-02: the seller's explicit method choice is the only payment input
      // the client sends — never a fee or a gross amount.
      expect(client.lastPostData, {'payment_method_code': 'bca_va'});
    });

    test(
      'subscription payment methods use the canonical disclosure route',
      () async {
        final client = _RecordingApiClient()
          ..getPayload = {
            'data': {
              'principal_amount': 150000,
              'currency': 'IDR',
              'methods': [
                {
                  'method_code': 'bca_va',
                  'display_name': 'BCA Virtual Account',
                  'service_fee_amount': 3750,
                  'gross_amount': 153750,
                  'fee_disclosure': {
                    'fee_type': 'percent',
                    'percent_bps': 250,
                    'flat_amount_rupiah': 0,
                    'min_fee_rupiah': null,
                    'max_fee_rupiah': null,
                    'fee_base_amount': 150000,
                    'rate_source': 'public_baseline',
                    'label': '2,5% dari Rp150.000',
                  },
                },
              ],
            },
          };
        final ds = SellerRemoteDatasource(apiClient: client);

        final methods = await ds.getSubscriptionPaymentMethods();

        expect(client.lastGetPath, '/seller/subscription/payment-methods');
        expect(methods.principalAmount, 150000);
        expect(methods.methods.single.methodCode, 'bca_va');
        expect(methods.methods.single.serviceFeeAmount, 3750);
        expect(methods.methods.single.grossAmount, 153750);
        expect(
          methods.methods.single.feeDisclosure?.label,
          '2,5% dari Rp150.000',
        );
      },
    );

    test(
      'seller onboarding 400 becomes typed exception and blocks payment',
      () async {
        final client = _RecordingApiClient()
          ..responseStatusCode = 400
          ..postPayload = {
            'success': false,
            'error': {
              'code': 'MISSING_REQUIREMENTS',
              'message': 'Missing verification requirements',
              'details': {
                'requires_verification': ['phone_number', 'username'],
              },
            },
          };
        final ds = SellerRemoteDatasource(apiClient: client);

        await expectLater(
          () => ds.performOnboarding('Store Name'),
          throwsA(
            isA<BadRequestException>().having(
              (e) => e.code,
              'code',
              'MISSING_REQUIREMENTS',
            ),
          ),
        );
      },
    );
  });

  group('Seller DTO/status mapping', () {
    test('subscription parses snake_case backend payload', () async {
      final repo = SellerRepositoryImpl(
        remoteDatasource: _FakeSellerRemoteDatasource({
          'is_active': true,
          'yearly_fee': 1250000,
          'start_date': '2026-01-01T00:00:00Z',
          'expiry_date': '2027-01-01T00:00:00Z',
          'status': 'expired',
          'payment_id': 'pay_123',
          'created_at': '2026-01-01T00:00:00Z',
        }),
      );

      final result = await repo.getSubscription('seller-123');
      expect(result.isSuccess, isTrue);
      final sub = result.data!;
      expect(sub.isActive, isTrue);
      expect(sub.paymentId, 'pay_123');
      expect(sub.status, SubscriptionStatus.expired);
    });
  });
}

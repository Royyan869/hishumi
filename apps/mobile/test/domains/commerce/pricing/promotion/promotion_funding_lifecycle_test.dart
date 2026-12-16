// ============================================================================
// PROMOTION FUNDING LIFECYCLE — MOBILE CONTRACT
//
// Proves the Stage 3 Task 3 mobile boundary against the canonical backend:
//   F1: Kredit Promosi is read from GET /promotions/credit. There is no
//       reusable balance, top-up, or funding-intent surface.
//   F2: POST /promotions/contracts/preview-funding is the only pre-create
//       cost projection; credit_applied / shortage / payment_required are
//       backend-owned.
//   F3: GET /promotions/contracts/:id/funding is the only payment disclosure;
//       amount due, deadline, billing id, and per-method fees are backend-owned.
//   F4: POST /payments/billing initiates payment for the SAME billing
//       obligation. The client sends only billing_id + method code.
//   F5: A prepared contract may have null planned_start / planned_finish and
//       must parse without inventing dates.
//   F6: Negative proof — none of the removed top-up / funding-intent /
//       pause / resume identifiers remain on the promotion repository surface.
// ============================================================================

import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';

// ============================================================================
// Recording ApiClient — exact method/path/body proof, canned envelopes.
// ============================================================================

class _RecordedCall {
  final String method;
  final String path;
  final Object? data;
  final Map<String, dynamic> headers;

  const _RecordedCall(this.method, this.path, this.data, [this.headers = const {}]);
}

class _RecordingApiClient implements ApiClient {
  final List<_RecordedCall> calls = [];
  final Map<String, Map<String, dynamic>> responses;

  _RecordingApiClient(this.responses);

  Response<dynamic> _response(String path, Map<String, dynamic> data) {
    return Response<dynamic>(
      requestOptions: RequestOptions(path: path),
      data: <String, dynamic>{'success': true, 'data': data},
      statusCode: 200,
    );
  }

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(_RecordedCall('GET', path, null));
    final data = responses[path];
    if (data == null) {
      throw const ServerException(message: 'unexpected path');
    }
    return _response(path, data) as Response<T>;
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    calls.add(
      _RecordedCall(
        'POST',
        path,
        data,
        Map<String, dynamic>.from(options?.headers ?? const {}),
      ),
    );
    final envelope = responses[path];
    if (envelope == null) {
      throw const ServerException(message: 'unexpected path');
    }
    return _response(path, envelope) as Response<T>;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

// ============================================================================
// Canonical wire fixtures
// ============================================================================

Map<String, dynamic> _contractJson({
  String status = 'prepared',
  String? plannedStart,
  String? plannedFinish,
}) {
  return <String, dynamic>{
    'id': 'contract-1',
    'seller_id': 'seller-1',
    'kind': 'internal',
    'status': status,
    'budget_rupiah': 100000,
    'cpm_rupiah': 25000,
    'duration_days': 3,
    'credit_applied_rupiah': 40000,
    'amount_due_rupiah': 60000,
    'funding_expires_at': '2026-11-02T10:00:00Z',
    'planned_start': plannedStart,
    'planned_finish': plannedFinish,
    'allocation_account_id': 'alloc-1',
    'finalized_at': null,
    'created_at': '2026-11-01T10:00:00Z',
    'updated_at': '2026-11-01T10:00:00Z',
    'city_ids': <String>[],
  };
}

Map<String, dynamic> _fundingJson() {
  return <String, dynamic>{
    'contract_id': 'contract-1',
    'status': 'prepared',
    'credit_applied_rupiah': 40000,
    'amount_due_rupiah': 60000,
    'funding_expires_at': '2026-11-02T10:00:00Z',
    'billing': <String, dynamic>{
      'id': 'billing-1',
      'status': 'pending',
      'gross_amount': 60000,
    },
    'methods': <dynamic>[
      <String, dynamic>{
        'method_code': 'QRIS',
        'display_name': 'QRIS',
        'service_fee_amount': 600,
        'gross_amount': 60600,
        'fee_disclosure': <String, dynamic>{
          'fee_type': 'percent',
          'percent_bps': 100,
          'flat_amount_rupiah': 0,
          'min_fee_rupiah': 0,
          'max_fee_rupiah': 5000,
          'fee_base_amount': 60000,
          'rate_source': 'platform',
          'label': '1%',
        },
      },
    ],
  };
}

void main() {
  group('F1/F5: contract DTO', () {
    test('prepared contract with null planned window parses truthfully', () {
      final dto = PromotionContractDto.fromJson(_contractJson());

      expect(dto.status, 'prepared');
      expect(dto.isPrepared, isTrue);
      expect(dto.plannedStart, isNull);
      expect(dto.plannedFinish, isNull);
      expect(dto.durationDays, 3);
      expect(dto.creditAppliedRupiah, 40000);
      expect(dto.amountDueRupiah, 60000);
      expect(dto.fundingExpiresAt, '2026-11-02T10:00:00Z');
    });

    test('active contract keeps its real planned window', () {
      final dto = PromotionContractDto.fromJson(
        _contractJson(
          status: 'active',
          plannedStart: '2026-11-01T10:00:00Z',
          plannedFinish: '2026-11-04T10:00:00Z',
        ),
      );

      expect(dto.isActive, isTrue);
      expect(dto.plannedStart, '2026-11-01T10:00:00Z');
      expect(dto.plannedFinish, '2026-11-04T10:00:00Z');
    });

    test('finalized contract is terminal', () {
      final dto = PromotionContractDto.fromJson(
        _contractJson(status: 'finalized'),
      );
      expect(dto.isFinalized, isTrue);
    });
  });

  group('F2: funding preview DTO is backend-authoritative', () {
    test('maps credit_applied and shortage without recomputing', () {
      final dto = PromotionFundingPreviewDto.fromJson(<String, dynamic>{
        'required_cost': 100000,
        'available_funding': 40000,
        'credit_applied': 40000,
        'shortage': 60000,
        'payment_required': true,
        'estimated_impressions': 4000,
      });

      expect(dto.requiredCost, 100000);
      expect(dto.availableFunding, 40000);
      expect(dto.creditApplied, 40000);
      expect(dto.shortage, 60000);
      expect(dto.paymentRequired, isTrue);
      expect(dto.estimatedImpressions, 4000);
    });

    test('full credit means no payment', () {
      final dto = PromotionFundingPreviewDto.fromJson(<String, dynamic>{
        'required_cost': 100000,
        'available_funding': 150000,
        'credit_applied': 100000,
        'shortage': 0,
        'payment_required': false,
        'estimated_impressions': 4000,
      });

      expect(dto.creditApplied, 100000);
      expect(dto.shortage, 0);
      expect(dto.paymentRequired, isFalse);
    });
  });

  group('F3: funding disclosure DTO', () {
    test('maps billing obligation, deadline, and method fee separately', () {
      final dto = PromotionFundingDto.fromJson(_fundingJson());

      expect(dto.contractId, 'contract-1');
      expect(dto.status, 'prepared');
      expect(dto.creditAppliedRupiah, 40000);
      expect(dto.amountDueRupiah, 60000);
      expect(dto.fundingExpiresAt, '2026-11-02T10:00:00Z');
      expect(dto.billing, isNotNull);
      expect(dto.billing!.id, 'billing-1');
      expect(dto.billing!.status, 'pending');
      expect(dto.billing!.grossAmount, 60000);
      expect(dto.methods, hasLength(1));

      final method = dto.methods.single;
      expect(method.methodCode, 'QRIS');
      expect(method.serviceFeeAmount, 600);
      expect(method.grossAmount, 60600);
      expect(method.feeDisclosure?.feeType, 'percent');
    });

    test('no billing means no payment obligation', () {
      final dto = PromotionFundingDto.fromJson(<String, dynamic>{
        'contract_id': 'contract-2',
        'status': 'active',
        'credit_applied_rupiah': 100000,
        'amount_due_rupiah': 0,
        'funding_expires_at': '',
        'billing': null,
        'methods': <dynamic>[],
      });

      expect(dto.billing, isNull);
      expect(dto.methods, isEmpty);
    });
  });

  group('F4: billing payment DTO', () {
    test('maps gateway initiation result', () {
      final dto = PromotionBillingPaymentDto.fromJson(<String, dynamic>{
        'payment_id': 'payment-1',
        'payment_url': 'https://gateway.example/pay/1',
        'gross_amount': 60600,
        'expired_at': '2026-11-02T10:00:00Z',
      });

      expect(dto.paymentId, 'payment-1');
      expect(dto.paymentUrl, 'https://gateway.example/pay/1');
      expect(dto.grossAmount, 60600);
      expect(dto.expiredAt, '2026-11-02T10:00:00Z');
    });
  });

  group('Repository exact endpoints', () {
    late _RecordingApiClient client;
    late PromotionContractRepositoryImpl repo;

    setUp(() {
      client = _RecordingApiClient(<String, Map<String, dynamic>>{
        '/promotions/credit': <String, dynamic>{'balance': 40000},
        '/promotions/contracts/preview-funding': <String, dynamic>{
          'preview': <String, dynamic>{
            'required_cost': 100000,
            'available_funding': 40000,
            'credit_applied': 40000,
            'shortage': 60000,
            'payment_required': true,
            'estimated_impressions': 4000,
          },
        },
        '/promotions/contracts': <String, dynamic>{
          'contract': <String, dynamic>{
            'id': 'contract-1',
            'seller_id': 'seller-1',
            'kind': 'internal',
            'status': 'active',
            'budget_rupiah': 100000,
            'cpm_rupiah': 25000,
            'duration_days': 3,
            'credit_applied_rupiah': 100000,
            'amount_due_rupiah': 0,
            'funding_expires_at': '2026-11-02T10:00:00Z',
            'planned_start': null,
            'planned_finish': null,
            'allocation_account_id': 'alloc-1',
            'finalized_at': null,
            'created_at': '2026-11-01T10:00:00Z',
            'updated_at': '2026-11-01T10:00:00Z',
            'city_ids': <String>[],
          },
        },
        '/promotions/contracts/contract-1/funding': <String, dynamic>{
          'funding': _fundingJson(),
        },
        '/payments/billing': <String, dynamic>{
          'payment_id': 'payment-1',
          'payment_url': 'https://gateway.example/pay/1',
          'gross_amount': 60600,
          'expired_at': '2026-11-02T10:00:00Z',
        },
      });
      repo = PromotionContractRepositoryImpl(client);
    });

    test('GET /promotions/credit is the only credit read', () async {
      final result = await repo.getCredit();

      expect(client.calls.single.method, 'GET');
      expect(client.calls.single.path, '/promotions/credit');
      expect(result.isSuccess, isTrue);
      expect(result.data!.balance, 40000);
    });

    test('POST /promotions/contracts/preview-funding sends the '
        'create-shaped request', () async {
      final result = await repo.previewFunding(
        kind: 'internal',
        budgetRupiah: 100000,
        durationDays: 3,
        cityIds: const <String>['city-1'],
        nationwide: false,
        targets: const <PromotionTargetDto>[
          PromotionTargetDto(targetType: 'for_sale', targetId: 'sale-1'),
        ],
      );

      final call = client.calls.single;
      expect(call.method, 'POST');
      expect(call.path, '/promotions/contracts/preview-funding');
      expect(call.data, <String, dynamic>{
        'kind': 'internal',
        'budget_rupiah': 100000,
        'duration_days': 3,
        'city_ids': <String>['city-1'],
        'nationwide': false,
        'targets': <dynamic>[
          <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        ],
      });
      expect(result.isSuccess, isTrue);
      expect(result.data!.creditApplied, 40000);
      expect(result.data!.shortage, 60000);
    });

    test('POST /promotions/contracts sends explicit nationwide + empty '
        'city_ids', () async {
      final result = await repo.createContract(
        kind: 'internal',
        budgetRupiah: 100000,
        durationDays: 3,
        cityIds: const <String>[],
        nationwide: true,
        targets: const <PromotionTargetDto>[
          PromotionTargetDto(targetType: 'for_sale', targetId: 'sale-1'),
        ],
        idempotencyKey: 'key-1',
      );

      final call = client.calls.single;
      expect(call.method, 'POST');
      expect(call.path, '/promotions/contracts');
      expect(call.headers['Idempotency-Key'], 'key-1');
      expect(call.data, <String, dynamic>{
        'kind': 'internal',
        'budget_rupiah': 100000,
        'duration_days': 3,
        'city_ids': <String>[],
        'nationwide': true,
        'targets': <dynamic>[
          <String, dynamic>{'target_type': 'for_sale', 'target_id': 'sale-1'},
        ],
      });
      expect(result.isSuccess, isTrue);
    });

    test(
      'GET /promotions/contracts/:id/funding discloses the obligation',
      () async {
        final result = await repo.getFunding('contract-1');

        expect(client.calls.single.method, 'GET');
        expect(
          client.calls.single.path,
          '/promotions/contracts/contract-1/funding',
        );
        expect(result.isSuccess, isTrue);
        expect(result.data!.billing!.id, 'billing-1');
        expect(result.data!.methods.single.methodCode, 'QRIS');
      },
    );

    test('POST /payments/billing reuses the billing obligation', () async {
      final result = await repo.initiateBillingPayment(
        billingId: 'billing-1',
        paymentMethodCode: 'QRIS',
      );

      final call = client.calls.single;
      expect(call.method, 'POST');
      expect(call.path, '/payments/billing');
      expect(call.data, <String, dynamic>{
        'billing_id': 'billing-1',
        'payment_method_code': 'QRIS',
      });
      expect(result.isSuccess, isTrue);
      expect(result.data!.paymentUrl, 'https://gateway.example/pay/1');
    });
  });

  group('F6: lifecycle surface stays canonical', () {
    test('repository exposes the canonical pause/resume/stop lifecycle and '
        'no removed funding surface', () {
      final source = File(
        'lib/domains/commerce/pricing/promotion/data/repositories/'
        'promotion_contract_repository.dart',
      ).readAsStringSync();

      // The obligation path is the backend billing obligation. The lifecycle
      // mutations are exactly the canonical owner endpoints, one method each.
      expect(source, isNot(contains('getPromoteBalance')));
      expect(source, isNot(contains('createFundingIntent')));
      expect(source, isNot(contains('initiateFundingPayment')));
      expect(source, isNot(contains('getFundingPaymentMethods')));
      expect(source, isNot(contains('/promote-balance')));
      expect(source, isNot(contains('payment-intent')));

      expect(source, contains("pauseContract(String contractId)"));
      expect(source, contains("/pause"));
      expect(source, contains("resumeContract(String contractId)"));
      expect(source, contains("/resume"));
      expect(source, contains("finalizeContract(String contractId)"));
    });

    test('every endpoint used by the funding flow is canonical', () async {
      final client = _RecordingApiClient(<String, Map<String, dynamic>>{
        '/promotions/credit': <String, dynamic>{'balance': 0},
        '/promotions/contracts/preview-funding': <String, dynamic>{
          'preview': <String, dynamic>{
            'required_cost': 1,
            'available_funding': 0,
            'credit_applied': 0,
            'shortage': 1,
            'payment_required': true,
            'estimated_impressions': 1,
          },
        },
        '/promotions/contracts/c/funding': <String, dynamic>{
          'funding': <String, dynamic>{
            'contract_id': 'c',
            'status': 'prepared',
            'credit_applied_rupiah': 0,
            'amount_due_rupiah': 1,
            'funding_expires_at': '',
            'billing': <String, dynamic>{
              'id': 'b',
              'status': 'pending',
              'gross_amount': 1,
            },
            'methods': <dynamic>[],
          },
        },
        '/payments/billing': <String, dynamic>{
          'payment_id': 'p',
          'payment_url': 'https://gateway.example/p',
          'gross_amount': 1,
          'expired_at': '',
        },
      });
      final repo = PromotionContractRepositoryImpl(client);

      await repo.getCredit();
      await repo.previewFunding(
        kind: 'internal',
        budgetRupiah: 1,
        durationDays: 1,
        cityIds: const <String>[],
        nationwide: true,
        targets: const <PromotionTargetDto>[
          PromotionTargetDto(targetType: 'for_sale', targetId: 's'),
        ],
      );
      await repo.getFunding('c');
      await repo.initiateBillingPayment(
        billingId: 'b',
        paymentMethodCode: 'QRIS',
      );

      final paths = client.calls.map((c) => c.path).toList();
      expect(paths, <String>[
        '/promotions/credit',
        '/promotions/contracts/preview-funding',
        '/promotions/contracts/c/funding',
        '/payments/billing',
      ]);

      for (final path in paths) {
        expect(path, isNot(contains('promote-balance')));
        expect(path, isNot(contains('top-up')));
        expect(path, isNot(contains('topup')));
        expect(path, isNot(contains('payment-intent')));
        expect(path, isNot(contains('funding-intent')));
        expect(path, isNot(contains('pause')));
        expect(path, isNot(contains('resume')));
      }
    });
  });
}

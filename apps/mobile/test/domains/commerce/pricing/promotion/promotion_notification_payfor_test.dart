// ============================================================================
// PROMOTION NOTIFICATION payFor — BATCH 6B.2 CURRENT-CONTRACT AUTHORITY
//
// Proves that an approved-campaign notification tap (?payFor=) opens the
// EXISTING funding flow only under the CURRENT backend contract:
//
//   canPay == true  -> the canonical funding sheet opens (GET .../funding
//                      + payment sheet mechanism, no new payment flow).
//   canPay == false -> no payment opens; neutral feedback, seller stays on
//                      the list (stale approved snapshot after payment,
//                      expiry, cancel, or finalization).
//   fetch failure   -> neutral feedback, seller stays on the list and the
//                      contract is never treated as someone else's (no
//                      existence oracle, no analytics fallback).
//
// A fake ApiClient stands in for the backend; no shared environment.
// ============================================================================

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/screens/canonical_promotion_list_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _PayForApiClient implements ApiClient {
  final List<String> pathsCalled = [];
  final Map<String, Response<dynamic>> responses;
  final Map<String, Exception> errors;

  _PayForApiClient({required this.responses, this.errors = const {}});

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    pathsCalled.add(path);
    final error = errors[path];
    if (error != null) throw error;
    final response = responses[path];
    if (response == null) {
      throw const ServerException(message: 'not stubbed');
    }
    return response as Response<T>;
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Response<dynamic> _response(String path, Map<String, dynamic> data) {
  return Response<dynamic>(
    requestOptions: RequestOptions(path: path),
    data: <String, dynamic>{'success': true, 'data': data},
    statusCode: 200,
  );
}

Map<String, dynamic> _preparedPayload({
  required String id,
  required bool canPay,
}) {
  return <String, dynamic>{
    'id': id,
    'seller_id': 'seller-1',
    'kind': 'internal',
    'status': 'prepared',
    'budget_rupiah': 30000,
    'cpm_rupiah': 15000,
    'duration_days': 3,
    'credit_applied_rupiah': 10000,
    'amount_due_rupiah': 20000,
    'funding_expires_at': '2026-12-31T00:00:00Z',
    'planned_start': null,
    'planned_finish': null,
    'allocation_account_id': 'alloc-1',
    'finalized_at': null,
    'paused_at': null,
    'pause_reason': null,
    'terminal_reason': null,
    'submitted_at': '2026-12-01T00:00:00Z',
    'approved_at': '2026-12-02T00:00:00Z',
    'rejected_at': null,
    'reviewed_at': '2026-12-02T00:00:00Z',
    'review_reason': null,
    'approval_source': 'admin',
    'can_pay': canPay,
    'can_cancel': true,
    'created_at': '2026-12-01T00:00:00Z',
    'updated_at': '2026-12-02T00:00:00Z',
    'city_ids': <String>[],
  };
}

Map<String, dynamic> _fundingPayload(String id) {
  return <String, dynamic>{
    'contract_id': id,
    'status': 'prepared',
    'credit_applied_rupiah': 10000,
    'amount_due_rupiah': 20000,
    'funding_expires_at': '2026-12-31T00:00:00Z',
    'billing': <String, dynamic>{
      'id': 'billing-1',
      'status': 'pending',
      'gross_amount': 20000,
    },
    'methods': <dynamic>[
      <String, dynamic>{
        'method_code': 'QRIS',
        'display_name': 'QRIS',
        'service_fee_amount': 0,
        'gross_amount': 20000,
        'fee_disclosure': null,
      },
    ],
  };
}

Widget _harness(_PayForApiClient client, {String? payFor}) {
  return ProviderScope(
    overrides: [apiClientProvider.overrideWithValue(client)],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: CanonicalPromotionListScreen(payForContractId: payFor),
    ),
  );
}

Future<void> _flush(WidgetTester tester) async {
  await tester.pump();
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 100));
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting('id');
  });

  group('6B.2 payFor current-contract authority', () {
    testWidgets('current canPay=true opens the existing funding sheet', (
      tester,
    ) async {
      const id = 'C-PAY';
      final client = _PayForApiClient(
        responses: {
          '/promotions/contracts': _response('/promotions/contracts', {
            'contracts': [_preparedPayload(id: id, canPay: true)],
            'count': 1,
          }),
          '/promotions/contracts/$id': _response(
            '/promotions/contracts/$id',
            {'contract': _preparedPayload(id: id, canPay: true)},
          ),
          '/promotions/contracts/$id/funding': _response(
            '/promotions/contracts/$id/funding',
            {'funding': _fundingPayload(id)},
          ),
        },
      );

      await tester.pumpWidget(_harness(client, payFor: id));
      await _flush(tester);

      // The CURRENT contract was re-read (never the notification snapshot),
      // then the existing funding mechanism was used.
      expect(
        client.pathsCalled,
        contains('/promotions/contracts/$id'),
        reason: 'tap must fetch the current contract before deciding',
      );
      expect(
        client.pathsCalled,
        contains('/promotions/contracts/$id/funding'),
        reason: 'payment uses the existing GET .../funding mechanism',
      );
      // The canonical funding sheet is on screen.
      expect(find.text('Pembayaran Promosi'), findsOneWidget);
      expect(find.text('Metode pembayaran'), findsOneWidget);
    });

    testWidgets('stale canPay=false opens nothing and stays on the list', (
      tester,
    ) async {
      const id = 'C-STALE';
      final client = _PayForApiClient(
        responses: {
          '/promotions/contracts': _response('/promotions/contracts', {
            'contracts': [_preparedPayload(id: id, canPay: false)],
            'count': 1,
          }),
          '/promotions/contracts/$id': _response(
            '/promotions/contracts/$id',
            {'contract': _preparedPayload(id: id, canPay: false)},
          ),
        },
      );

      await tester.pumpWidget(_harness(client, payFor: id));
      await _flush(tester);

      // Current truth was consulted, but payment must not start.
      expect(
        client.pathsCalled,
        contains('/promotions/contracts/$id'),
      );
      expect(
        client.pathsCalled.where((p) => p.endsWith('/funding')),
        isEmpty,
        reason: 'stale approved snapshot must not open payment',
      );
      expect(find.text('Pembayaran Promosi'), findsNothing);
      // Neutral feedback; the seller stays on the list.
      expect(
        find.text(
          'Tidak dapat membuka promosi dari notifikasi. Menampilkan daftar terbaru.',
        ),
        findsOneWidget,
      );
      expect(find.text('Internal'), findsOneWidget);
    });

    testWidgets('fetch failure shows neutral feedback and stays on list', (
      tester,
    ) async {
      const id = 'C-MISSING';
      final client = _PayForApiClient(
        responses: {
          '/promotions/contracts': _response('/promotions/contracts', {
            'contracts': <dynamic>[],
            'count': 0,
          }),
        },
        errors: {
          '/promotions/contracts/$id': const ServerException(
            message: 'not found',
          ),
        },
      );

      await tester.pumpWidget(_harness(client, payFor: id));
      await _flush(tester);

      expect(
        client.pathsCalled,
        contains('/promotions/contracts/$id'),
      );
      expect(
        client.pathsCalled.where((p) => p.endsWith('/funding')),
        isEmpty,
      );
      expect(find.text('Pembayaran Promosi'), findsNothing);
      expect(
        find.text(
          'Tidak dapat membuka promosi dari notifikasi. Menampilkan daftar terbaru.',
        ),
        findsOneWidget,
      );
      // The list itself still renders (empty is a valid state).
      expect(find.text('Belum ada promosi'), findsOneWidget);
    });

    testWidgets('plain entry without payFor never auto-opens payment', (
      tester,
    ) async {
      const id = 'C-PLAIN';
      final client = _PayForApiClient(
        responses: {
          '/promotions/contracts': _response('/promotions/contracts', {
            'contracts': [_preparedPayload(id: id, canPay: true)],
            'count': 1,
          }),
        },
      );

      await tester.pumpWidget(_harness(client));
      await _flush(tester);

      expect(
        client.pathsCalled,
        <String>['/promotions/contracts'],
        reason: 'no payFor hint means no single-contract or funding fetch',
      );
      expect(find.text('Pembayaran Promosi'), findsNothing);
      expect(find.text('Internal'), findsOneWidget);
    });
  });
}

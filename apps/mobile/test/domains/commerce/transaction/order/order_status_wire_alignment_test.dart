// Order Status Wire Alignment Test
//
// Verifies that the mobile OrderStatus parser correctly handles ALL
// backend wire values, including:
// - "pending_payment" (backend canonical for StatusPending)
// - "cancelled_timeout" (backend StatusCancelledTimeout)
// - No legacy aliases exist; unknown/legacy strings are rejected
//
// Backend source of truth: backend/internal/commerce/order/entity/order_status.go

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order_status.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/mappers/order_mapper.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/models/api/order_api_response_dtos.dart';

void main() {
  // =========================================================================
  // OrderStatusExtension.parse — canonical wire values
  // =========================================================================
  group('OrderStatusExtension.parse — backend canonical wire values', () {
    test('"pending_payment" parses to OrderStatus.pending', () {
      expect(
        OrderStatusExtension.parse('pending_payment'),
        equals(OrderStatus.pending),
      );
    });

    test('"pending" (legacy non-canonical) is rejected', () {
      // Canonical pending-payment wire value is "pending_payment"; the legacy
      // frontend-only "pending" representation has no mapping.
      expect(OrderStatusExtension.parse('pending'), isNull);
    });

    test('"paid" parses to OrderStatus.paid', () {
      expect(OrderStatusExtension.parse('paid'), equals(OrderStatus.paid));
    });

    test('"shipped" parses to OrderStatus.shipped', () {
      expect(
        OrderStatusExtension.parse('shipped'),
        equals(OrderStatus.shipped),
      );
    });

    test('"completed" parses to OrderStatus.completed', () {
      expect(
        OrderStatusExtension.parse('completed'),
        equals(OrderStatus.completed),
      );
    });

    test('"cancelled" parses to OrderStatus.cancelled', () {
      expect(
        OrderStatusExtension.parse('cancelled'),
        equals(OrderStatus.cancelled),
      );
    });

    test('"cancelled_timeout" parses to OrderStatus.cancelledTimeout', () {
      expect(
        OrderStatusExtension.parse('cancelled_timeout'),
        equals(OrderStatus.cancelledTimeout),
      );
    });

    test('"refunded" parses to OrderStatus.refunded', () {
      expect(
        OrderStatusExtension.parse('refunded'),
        equals(OrderStatus.refunded),
      );
    });

    test('"partially_refunded" parses to OrderStatus.partiallyRefunded', () {
      expect(
        OrderStatusExtension.parse('partially_refunded'),
        equals(OrderStatus.partiallyRefunded),
      );
    });

    test('"expired" parses to OrderStatus.expired', () {
      expect(
        OrderStatusExtension.parse('expired'),
        equals(OrderStatus.expired),
      );
    });
  });

  // =========================================================================
  // No legacy aliases — negative contract
  // =========================================================================
  // The app is built from zero with no production data, so the old pre-P11
  // vocabulary must stay dead: it is rejected, never coerced into a live state.
  group('OrderStatusExtension.parse — legacy aliases are dead', () {
    for (final legacy in const [
      'waiting_payment',
      'waitingpayment',
      'confirmed',
      'processing',
      'disputed',
      'cancelledtimeout',
      'disputeopen',
      'dispute_open',
      'partiallyrefunded',
    ]) {
      test('"$legacy" is rejected', () {
        expect(OrderStatusExtension.parse(legacy), isNull);
      });
    }
  });

  // =========================================================================
  // OrderStatusExtension.parse — case insensitivity
  // =========================================================================
  group('OrderStatusExtension.parse — case insensitivity', () {
    test('"PENDING_PAYMENT" uppercase parses correctly', () {
      expect(
        OrderStatusExtension.parse('PENDING_PAYMENT'),
        equals(OrderStatus.pending),
      );
    });

    test('"Cancelled_Timeout" mixed case parses correctly', () {
      expect(
        OrderStatusExtension.parse('Cancelled_Timeout'),
        equals(OrderStatus.cancelledTimeout),
      );
    });
  });

  // =========================================================================
  // OrderStatusExtension.parse — null and unknown
  // =========================================================================
  group('OrderStatusExtension.parse — null and unknown', () {
    test('null returns null', () {
      expect(OrderStatusExtension.parse(null), isNull);
    });

    test('unknown string returns null', () {
      expect(OrderStatusExtension.parse('nonexistent_status'), isNull);
    });
  });

  // =========================================================================
  // OrderStatusExtension.value — round-trip
  // =========================================================================
  group('OrderStatusExtension.value — round-trip', () {
    test('cancelledTimeout serializes to "cancelled_timeout"', () {
      expect(OrderStatus.cancelledTimeout.value, equals('cancelled_timeout'));
    });

    test('pending serializes to "pending_payment"', () {
      expect(OrderStatus.pending.value, equals('pending_payment'));
    });

    test('all statuses round-trip through parse(value)', () {
      for (final status in OrderStatus.values) {
        final serialized = status.value;
        final parsed = OrderStatusExtension.parse(serialized);
        expect(
          parsed,
          equals(status),
          reason: 'Round-trip failed for $status (serialized: "$serialized")',
        );
      }
    });
  });

  // =========================================================================
  // OrderMapper._mapOrderStatus — fail-loud behavior
  // =========================================================================
  group('OrderMapper mapper — wire alignment', () {
    test('"pending_payment" maps via mapper toString', () {
      // mapOrderStatusToString uses the enum's canonical value
      expect(
        OrderMapper.mapOrderStatusToString(OrderStatus.pending),
        equals('pending_payment'),
      );
    });

    test('"cancelled_timeout" maps via mapper toString', () {
      expect(
        OrderMapper.mapOrderStatusToString(OrderStatus.cancelledTimeout),
        equals('cancelled_timeout'),
      );
    });
  });

  // =========================================================================
  // Incoming Orders query filter — one status authority
  // =========================================================================
  group('OrderFilterParams — canonical query status', () {
    test('pending filter serializes to "pending_payment"', () {
      final params = OrderFilterParams(status: OrderStatus.pending);
      expect(params.toQueryParams()['status'], equals('pending_payment'));
    });

    test('non-pending filters keep their canonical wire values', () {
      expect(
        OrderFilterParams(status: OrderStatus.paid).toQueryParams()['status'],
        equals('paid'),
      );
      expect(
        OrderFilterParams(
          status: OrderStatus.shipped,
        ).toQueryParams()['status'],
        equals('shipped'),
      );
      expect(
        OrderFilterParams(
          status: OrderStatus.cancelledTimeout,
        ).toQueryParams()['status'],
        equals('cancelled_timeout'),
      );
    });

    test('no status filter emits no status key', () {
      expect(
        OrderFilterParams().toQueryParams().containsKey('status'),
        isFalse,
      );
    });
  });

  // =========================================================================
  // Backend completeness — every backend wire value has a mobile mapping
  // =========================================================================
  group('Backend completeness — no unmapped wire values', () {
    // These are ALL the wire values from backend order_status.go
    // (dispute_open was purged with the dispute domain and must NOT parse).
    final backendWireValues = [
      'pending_payment',
      'paid',
      'shipped',
      'completed',
      'cancelled',
      'cancelled_timeout',
      'refunded',
      'partially_refunded',
      'expired',
    ];

    for (final wire in backendWireValues) {
      test('backend wire value "$wire" parses to a non-null OrderStatus', () {
        final parsed = OrderStatusExtension.parse(wire);
        expect(
          parsed,
          isNotNull,
          reason:
              'Backend wire value "$wire" has no mobile mapping — this will '
              'cause silent data corruption (fallback to pending) or crash '
              '(FormatException in mapper)',
        );
      });
    }
  });

  // =========================================================================
  // Enum count — guard against silent additions
  // =========================================================================
  group('Enum count guard', () {
    test('OrderStatus has exactly 9 values (matching backend)', () {
      // Backend has 9 statuses after the delivered and dispute_open purges.
      // If this fails, a new status was added to the enum without updating
      // this test or the backend alignment.
      expect(OrderStatus.values.length, equals(9));
    });
  });

  // =========================================================================
  // auto_release_at — the shipped protection deadline the UI renders
  // =========================================================================
  // Backend sets orders.auto_release_at when MarkShipped() runs and emits it as
  // `auto_release_at`. Dropping it on the client used to leave the shipped
  // order with NO protection-window information at all.
  group('auto_release_at — canonical shipped-protection deadline', () {
    test('OrderApiResponse parses auto_release_at', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'status': 'shipped',
        'created_at': '2026-01-01T00:00:00Z',
        'auto_release_at': '2026-01-06T00:00:00Z',
      });

      expect(dto.autoReleaseAt, DateTime.utc(2026, 1, 6));
    });

    test('absent auto_release_at stays null — never invented', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'status': 'pending_payment',
        'created_at': '2026-01-01T00:00:00Z',
      });

      expect(dto.autoReleaseAt, isNull);
    });

    test('mapper carries auto_release_at onto the order entity', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'buyer_id': 'buyer-1',
        'seller_id': 'seller-1',
        'source_type': 'for_sale',
        'source_id': 'source-1',
        'status': 'shipped',
        'created_at': '2026-01-01T00:00:00Z',
        'auto_release_at': '2026-01-06T00:00:00Z',
      });

      final order = OrderMapper.toOrder(dto);

      expect(order.autoReleaseAt, DateTime.utc(2026, 1, 6));
    });
  });

  // =========================================================================
  // Lifecycle timestamps — paid_at + shipped_at
  // =========================================================================
  // The order timeline renders "Pembayaran Berhasil" and "Dalam Pengiriman"
  // with real times. paid_at is the gateway acceptance moment; shipped_at is
  // the server's exact inversion of MarkShipped(). Neither is invented.
  group('lifecycle timestamps — paid_at and shipped_at', () {
    test('OrderApiResponse parses both', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'status': 'shipped',
        'created_at': '2026-01-01T00:00:00Z',
        'paid_at': '2026-01-01T09:30:00Z',
        'shipped_at': '2026-01-02T10:00:00Z',
      });

      expect(dto.paidAt, DateTime.utc(2026, 1, 1, 9, 30));
      expect(dto.shippedAt, DateTime.utc(2026, 1, 2, 10));
    });

    test('absent timestamps stay null — never invented', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'status': 'pending_payment',
        'created_at': '2026-01-01T00:00:00Z',
      });

      expect(dto.paidAt, isNull);
      expect(dto.shippedAt, isNull);
    });

    test('mapper carries both onto the order entity', () {
      final dto = OrderApiResponse.fromJson({
        'id': 'order-1',
        'buyer_id': 'buyer-1',
        'seller_id': 'seller-1',
        'source_type': 'for_sale',
        'source_id': 'source-1',
        'status': 'shipped',
        'created_at': '2026-01-01T00:00:00Z',
        'paid_at': '2026-01-01T09:30:00Z',
        'shipped_at': '2026-01-02T10:00:00Z',
        'auto_release_at': '2026-01-07T10:00:00Z',
      });

      final order = OrderMapper.toOrder(dto);

      expect(order.paidAt, DateTime.utc(2026, 1, 1, 9, 30));
      expect(order.shippedAt, DateTime.utc(2026, 1, 2, 10));
    });
  });
}

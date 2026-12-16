import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_resource_projection_card.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_embedded_product_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

String _read(String path) => File(path).readAsStringSync();

ResourceProjection _orderProjection() {
  return ResourceProjection.fromJson({
    'state': 'LIVE',
    'resource_type': 'order',
    'resource_id': '11111111-1111-4111-8111-111111111111',
    'viewer_capabilities': {
      'can_view': true,
      'can_interact': true,
      'can_manage': false,
      'blocked_by_tombstone': false,
    },
    'order': {
      'order_number': 'ORD-20260101-ABCDEF12',
      'thumbnail_url': 'https://cdn.example/order-product.jpg',
      'total': {'amount': 1250000, 'currency': 'IDR'},
    },
  });
}

void main() {
  group('Order context attachment', () {
    test('pending order attachment sends a canonical order occurrence', () {
      final pending = PendingCommerceAttachment.order(
        orderId: '11111111-1111-4111-8111-111111111111',
        title: 'ORD-20260101-ABCDEF12',
        imageUrl: 'https://cdn.example/order-product.jpg',
        price: 1250000,
      );

      final request = pending.toSendRequest();
      expect(request.resourceType, ChatResourceOccurrenceResourceType.order);
      expect(request.toJson()['resource_type'], 'order');
      expect(request.toJson()['operation'], 'direct_commerce_insert_chat');
    });

    test('order projection parses identity, media and total', () {
      final projection = _orderProjection();

      expect(projection.resourceType, ResourceProjectionType.order);
      expect(projection.rawTitle, 'ORD-20260101-ABCDEF12');
      expect(
        projection.primaryImageUrl,
        'https://cdn.example/order-product.jpg',
      );
      expect(
        projection.canonicalPath,
        '/orders/11111111-1111-4111-8111-111111111111',
      );

      final payload = projection.payload as OrderLivePayload;
      expect(payload.formattedTotal, 'Rp 1.250.000');
      expect(payload.orderNumber, 'ORD-20260101-ABCDEF12');
      expect(payload.thumbnailUrl, 'https://cdn.example/order-product.jpg');
    });

    testWidgets('order card renders the order media and identity', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: ChatResourceProjectionCard(
              resourceProjection: _orderProjection(),
            ),
          ),
        ),
      );
      await tester.pump();

      expect(find.byType(CommerceEmbeddedProductCard), findsOneWidget);
      expect(find.byKey(CommerceEmbeddedProductCard.cardKey), findsOneWidget);
      expect(find.byKey(CommerceEmbeddedProductCard.mediaKey), findsOneWidget);
      expect(find.text('ORD-20260101-ABCDEF12'), findsOneWidget);
      expect(find.text('Rp 1.250.000'), findsOneWidget);
    });

    test('order tombstone renders unavailable, never a fabricated status', () {
      final projection = ResourceProjection.fromJson({
        'state': 'TOMBSTONE',
        'resource_type': 'order',
        'resource_id': '11111111-1111-4111-8111-111111111111',
        'viewer_capabilities': {
          'can_view': false,
          'can_interact': false,
          'can_manage': false,
          'blocked_by_tombstone': true,
        },
      });

      expect(projection.isLive, isFalse);
      expect(projection.primaryImageUrl, isNull);
      expect(projection.payload, isNull);
    });

    test('the rejected banner is gone and cannot resurrect', () {
      final screen = _read(
        'lib/domains/chat/chat/presentation/screens/chat_detail_screen.dart',
      );
      expect(screen, isNot(contains('ChatOrderStatusBanner')));
      expect(screen, isNot(contains('Pesanan Terkait')));
      expect(screen, isNot(contains('Tap untuk melihat detail')));
      expect(
        File(
          'lib/domains/chat/chat/presentation/widgets/chat/'
          'chat_order_status_banner.dart',
        ).existsSync(),
        isFalse,
      );
    });

    test('both order parties carry the order context through one helper', () {
      final widgetImpl = _read(
        'lib/domains/commerce/transaction/order/presentation/widgets/'
        'order_widgets_impl.dart',
      );
      expect(widgetImpl, contains('PendingCommerceAttachment.order('));
      expect(widgetImpl, contains(r"'orderId': order.id"));

      final detail = _read(
        'lib/domains/commerce/transaction/order/presentation/screens/'
        'order_detail_screen.dart',
      );
      expect(detail, contains('isBuyer || isSeller'));
      expect(detail, contains('orderActionChatBuyer'));

      final shipping = _read(
        'lib/domains/commerce/transaction/order/presentation/widgets/'
        'order_shipping_info_card.dart',
      );
      expect(shipping, isNot(contains('orderActionChatBuyer')));
      expect(shipping, isNot(contains('openOrderCommerceChat(')));

      final help = _read(
        'lib/domains/commerce/transaction/order/presentation/widgets/'
        'order_help_section.dart',
      );
      expect(help, contains('orderNeedHelp'));
      expect(help, contains('orderContactSupport'));
    });
  });
}

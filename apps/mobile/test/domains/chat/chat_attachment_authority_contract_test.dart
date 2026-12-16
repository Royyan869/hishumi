import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:intl/date_symbol_data_local.dart';

import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/message_bubble.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

// ============================================================================
// F6 — ATTACHMENT AUTHORITY
//
// - A product attached from the product-detail page is IDENTITY ONLY; another
//   seller's product is valid (no ownership input, no ownership rule).
// - Historical attachment_json.reference stays readable.
// - When the backend provides the canonical ResourceProjection, the legacy
//   client snapshot is NOT rendered as product truth.
// ============================================================================

const _productId = '11111111-1111-1111-1111-111111111111';
const _roomId = 'room-1';
const _senderId = 'sender-1';

Map<String, dynamic> _historicalReferenceMessageJson({
  String targetType = 'for_sale',
  String title = 'Historical product title',
}) {
  return {
    'id': 'msg-1',
    'room_id': _roomId,
    'sender_id': _senderId,
    'message_type': 'text',
    'content': 'still readable',
    'created_at': '2026-06-01T10:00:00.000Z',
    'attachment_json': {
      'type': 'reference',
      'data': {
        'target_type': targetType,
        'target_id': _productId,
        'preview': {
          'title': title,
          'imageUrl': null,
          'isAvailable': true,
          'isSold': false,
          'isClosed': false,
          'isDeleted': false,
        },
      },
    },
  };
}

LiveResourceProjection _canonicalSaleProjection() {
  return LiveResourceProjection(
    state: ResourceProjectionState.live,
    resourceType: ResourceProjectionType.forSale,
    viewerCapabilities: const ResourceViewerCapabilities.live(
      canInteract: false,
    ),
    resourceId: _productId,
    payload: const ForSaleLivePayload(
      title: 'CANONICAL PRODUCT TITLE',
      media: [],
      price: LivePrice(amount: 125000, currency: 'IDR'),
      status: 'active',
      quantityAvailable: 1,
      seller: ResourceSellerCard(
        user: ResourceUserCard(id: 'seller-9', username: 'seller'),
      ),
    ),
  );
}

Widget _bubble(Message message) {
  return ProviderScope(
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: SingleChildScrollView(
          child: MessageBubble(message: message, isFromUser: false),
        ),
      ),
    ),
  );
}

void main() {
  setUpAll(() async {
    await initializeDateFormatting();
  });

  test(
    'product-detail attachment for another seller carries identity only',
    () {
      // The product deliberately belongs to someone else: Chat receives only
      // the product ID. There is no seller/owner/preview field on the wire.
      final pending = PendingCommerceAttachment.forSale(
        forSaleId: _productId,
        title: 'Other seller product',
        imageUrl: 'https://example.invalid/product.jpg',
        price: 125000,
      );

      final json = pending.toSendRequest().toJson();

      expect(json, {
        'operation': 'direct_commerce_insert_chat',
        'resource_type': 'for_sale',
        'resource_id': _productId,
      });
      for (final forbidden in <String>[
        'seller_id',
        'sellerId',
        'owner_id',
        'ownerId',
        'preview',
        'title',
        'price',
        'image',
        'imageUrl',
      ]) {
        expect(json.containsKey(forbidden), isFalse, reason: forbidden);
      }
    },
  );

  test('historical attachment_json.reference remains readable', () {
    final dto = MessageDto.fromJson(_historicalReferenceMessageJson());
    final message = ChatMapper.messageToDomain(dto);

    expect(dto.content, 'still readable');
    expect(message.objectReference, isNotNull);
    expect(message.objectReference!.targetId, _productId);
    expect(
      message.objectReference!.preview.title,
      'Historical product title',
      reason: 'the historical transport snapshot stays readable',
    );
  });

  testWidgets('canonical projection suppresses the legacy client snapshot', (
    tester,
  ) async {
    final message = Message(
      id: 'msg-1',
      chatId: _roomId,
      senderId: _senderId,
      senderName: 'Seller',
      content: '',
      createdAt: DateTime.utc(2026, 6, 1, 10),
      // Legacy snapshot that must NOT win over the canonical projection.
      objectReference: ShareReference.forSale(
        forSaleId: _productId,
        title: 'FAKE CLIENT SNAPSHOT',
        imageUrl: 'https://example.invalid/fake.jpg',
      ),
      resourceProjection: _canonicalSaleProjection(),
    );

    await tester.pumpWidget(_bubble(message));
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.text('CANONICAL PRODUCT TITLE'), findsOneWidget);
    expect(
      find.text('FAKE CLIENT SNAPSHOT'),
      findsNothing,
      reason: 'the client-supplied snapshot is not product authority',
    );
  });

  testWidgets(
    'historical legacy-only attachment stays readable without current facts',
    (tester) async {
      final dto = MessageDto.fromJson(_historicalReferenceMessageJson());
      final message = ChatMapper.messageToDomain(dto);

      await tester.pumpWidget(_bubble(message));
      await tester.pump(const Duration(milliseconds: 300));

      expect(find.text('Historical product title'), findsOneWidget);
      // The transport shell carries no money/availability/current status.
      expect(find.textContaining('Rp'), findsNothing);
      expect(find.text('Tersedia'), findsNothing);
      expect(find.text('Terjual'), findsNothing);
    },
  );
}

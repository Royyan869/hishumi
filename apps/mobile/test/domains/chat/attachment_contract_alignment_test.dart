import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/chat/chat/data/dto/attachment_dto.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/shared/attachment/entities/attachment.dart';
import 'package:hishumi/shared/attachment/entities/share_reference.dart';

void main() {
  group('Attachment contract alignment', () {
    test('reference DTO writes canonical snake_case keys', () {
      final dto = ShareReferenceAttachmentDto(
        targetType: ShareTargetType.forSale,
        targetId: 'forSale-123',
        preview: const SharePreviewDto(title: 'Produk'),
      );

      final data = dto.toJson()['data'] as Map<String, dynamic>;
      expect(data['target_type'], 'for_sale');
      expect(data['target_id'], 'forSale-123');
      expect(data.containsKey('targetType'), isFalse);
      expect(data.containsKey('targetId'), isFalse);
    });

    test('reference DTO reads canonical snake_case keys', () {
      final dto = ShareReferenceAttachmentDto.fromJson({
        'type': 'reference',
        'data': {
          'target_type': 'auction',
          'target_id': 'auction-456',
          'preview': {'title': 'Lelang'},
        },
      });

      expect(dto.targetType, ShareTargetType.auction);
      expect(dto.targetId, 'auction-456');
    });

    test('reference DTO preserves profile wire target type', () {
      final dto = ShareReferenceAttachmentDto.fromJson({
        'type': 'reference',
        'data': {
          'target_type': 'profile',
          'target_id': 'user-123',
          'preview': {'title': 'Owner Profile'},
        },
      });

      expect(dto.targetType, ShareTargetType.profile);
      expect(dto.wireTargetType, 'profile');
      expect(dto.toJson()['data']['target_type'], 'profile');
    });

    test('reference DTO rejects legacy request/listing wire types', () {
      for (final wireType in <String>['request', 'listing']) {
        expect(
          () => ShareReferenceAttachmentDto.fromJson({
            'type': 'reference',
            'data': {
              'target_type': wireType,
              'target_id': 'post-123',
              'preview': {'title': 'Post'},
            },
          }),
          throwsFormatException,
        );
      }
    });

    test('reference DTO rejects legacy camelCase keys', () {
      expect(
        () => ShareReferenceAttachmentDto.fromJson({
          'type': 'reference',
          'data': {
            'targetType': 'auction',
            'targetId': 'auction-456',
            'preview': {'title': 'Lelang'},
          },
        }),
        throwsFormatException,
      );
    });

    test(
      'parseAttachmentDto rejects legacy forSale/auction/post/request types',
      () {
        final legacyTypes = <String>['forSale', 'auction', 'post', 'request'];
        for (final t in legacyTypes) {
          expect(
            () => parseAttachmentDto({
              'type': t,
              'data': {'id': 'legacy-1'},
            }),
            throwsFormatException,
          );
        }
      },
    );

    test('negotiation_proposal parses canonical nested data', () {
      final dto =
          parseAttachmentDto({
                'type': 'negotiation_proposal',
                'data': {
                  'session_id': 's1',
                  'proposal_sequence': 2,
                  'price': 150000,
                },
              })
              as NegotiationProposalAttachmentDto;

      expect(dto.sessionId, 's1');
      expect(dto.proposalSequence, 2);
      expect(dto.price, 150000);
    });

    test('negotiation_proposal rejects flat payload shape', () {
      expect(
        () => parseAttachmentDto({
          'type': 'negotiation_proposal',
          'session_id': 's1',
          'proposal_sequence': 1,
          'price': 100000,
        }),
        throwsFormatException,
      );
    });

    test(
      'parseAttachmentDto rejects dead negotiation_offer/negotiation_result types',
      () {
        // NEGOTIATION ATTACHMENT PURGE (Z3): negotiation_offer and
        // negotiation_result are forbidden legacy types — no backend or
        // mobile producer ever emits them. Only negotiation_proposal is
        // canonical. These tests lock the negative contract.
        for (final t in <String>['negotiation_offer', 'negotiation_result']) {
          expect(
            () => parseAttachmentDto({
              'type': t,
              'data': {
                'negotiation_id': 'nego-1',
                'for_sale_id': 'fps-1',
                'status': 'active',
              },
            }),
            throwsFormatException,
          );
        }
      },
    );

    test('shipping_quote DTO omits legacy seller_name transport', () {
      final dto = ShippingQuoteAttachmentDto(
        offerId: 'offer-1',
        linkedItemId: 'item-1',
        linkedItemType: 'forSale',
        transportType: 'train',
        courierName: 'Bus Kencana',
        rate: 25000,
        status: 'ACTIVE',
        sellerId: 'seller-1',
      );

      final data = dto.toJson()['data'] as Map<String, dynamic>;
      expect(data.containsKey('seller_name'), isFalse);
      expect(data['seller_id'], 'seller-1');
    });

    test(
      'shipping_quote DTO preserves linked item and auction identifiers',
      () {
        final forSaleDto = ShippingQuoteAttachmentDto(
          offerId: 'offer-1',
          linkedItemId: 'forSale-1',
          linkedItemType: 'forSale',
          linkedItemName: 'ForSale title',
          linkedItemPrice: 1000,
          transportType: 'train',
          courierName: 'Bus Kencana',
          rate: 25000,
          status: 'ACTIVE',
          sellerId: 'seller-1',
        );
        final forSaleData = forSaleDto.toJson()['data'] as Map<String, dynamic>;
        expect(forSaleData['linked_item_id'], 'forSale-1');
        expect(forSaleData['linked_item_type'], 'forSale');
        expect(forSaleData.containsKey('for_sale_id'), isFalse);
        expect(forSaleData.containsKey('auction_id'), isFalse);

        final auctionDto = ShippingQuoteAttachmentDto(
          offerId: 'offer-2',
          linkedItemId: 'auction-1',
          linkedItemType: 'auction',
          linkedItemName: 'Auction title',
          linkedItemPrice: 1200,
          transportType: 'train',
          courierName: 'Bus Kencana',
          rate: 25000,
          status: 'ACTIVE',
          sellerId: 'seller-1',
        );
        final auctionData = auctionDto.toJson()['data'] as Map<String, dynamic>;
        expect(auctionData.containsKey('auction_id'), isFalse);
        expect(auctionData['linked_item_id'], 'auction-1');
        expect(auctionData['linked_item_type'], 'auction');
        expect(auctionData.containsKey('for_sale_id'), isFalse);
      },
    );

    test('shipping_quote DTO parses without legacy seller_name', () {
      final dto =
          parseAttachmentDto({
                'type': 'shipping_quote',
                'data': {
                  'offer_id': 'offer-1',
                  'linked_item_id': 'item-1',
                  'linked_item_type': 'forSale',
                  'transport_type': 'train',
                  'courier_name': 'Bus Kencana',
                  'rate': 25000,
                  'status': 'ACTIVE',
                  'seller_id': 'seller-1',
                },
              })
              as ShippingQuoteAttachmentDto;

      expect(dto.sellerId, 'seller-1');
      expect(dto.toJson()['data'].containsKey('seller_name'), isFalse);
    });

    test('shipping_quote mapper tolerates missing optional preview fields', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          attachmentJson: {
            'type': 'shipping_quote',
            'data': {
              'offer_id': 'offer-1',
              'linked_item_id': 'forSale-1',
              'linked_item_type': 'forSale',
              'transport_type': 'train',
              'courier_name': 'Bus Kencana',
              'rate': 25000,
              'status': 'ACTIVE',
              'seller_id': 'seller-1',
            },
          },
        ),
      );

      final message = ChatMapper.messageToDomain(dto);
      expect(message.shippingQuote, isNotNull);
      // The data layer never fabricates display copy: an absent title stays
      // empty and the presentation resolves its localized fallback.
      expect(message.shippingQuote!.linkedItemName, isEmpty);
      expect(message.shippingQuote!.linkedItemPrice, 0);
    });

    test(
      'shipping quote checkout target resolves forSale and auction surfaces',
      () async {
        final forSaleQuote = ShippingQuoteAttachment(
          offerId: 'offer-1',
          linkedItemId: 'forSale-1',
          linkedItemType: 'forSale',
          linkedItemName: 'ForSale title',
          linkedItemPrice: 1000,
          transportType: 'train',
          courierName: 'Bus Kencana',
          rate: 25000,
          validUntil: DateTime.utc(2026, 6, 1),
          status: 'ACTIVE',
          sellerId: 'seller-1',
        );

        final forSaleTarget = await resolveShippingQuoteCheckoutTarget(
          shippingQuote: forSaleQuote,
        );
        expect(forSaleTarget?.forSaleId, 'forSale-1');
        expect(forSaleTarget?.auctionId, isNull);

        final auctionQuote = ShippingQuoteAttachment(
          offerId: 'offer-2',
          linkedItemId: 'auction-1',
          linkedItemType: 'auction',
          linkedItemName: 'Auction title',
          linkedItemPrice: 1200,
          transportType: 'train',
          courierName: 'Bus Kencana',
          rate: 25000,
          validUntil: DateTime.utc(2026, 6, 1),
          status: 'ACTIVE',
          sellerId: 'seller-1',
        );

        final auctionTarget = await resolveShippingQuoteCheckoutTarget(
          shippingQuote: auctionQuote,
        );

        // Auction path: chat forwards the auctionId surface only; the physical
        // product id is resolved by the Commerce winner CLAIM authority
        // (POST /auctions/:id/claim), and forSaleId must be null.
        expect(auctionTarget?.auctionId, 'auction-1');
        expect(auctionTarget?.forSaleId, isNull);
      },
    );

    test('message DTO reads lifecycle from attachment_metadata as primary', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          attachmentMetadata: {'seller_trust_lifecycle': 'suspended'},
          attachmentJson: {
            'type': 'reference',
            'data': {
              'target_type': 'for_sale',
              'target_id': 'forSale-1',
              'preview': {'title': 'Produk'},
            },
            'seller_trust_lifecycle': 'active',
          },
        ),
      );

      expect(dto.attachmentSellerTrustLifecycle, 'suspended');
    });

    test('message DTO fallback old lifecycle key still works', () {
      final dto = MessageDto.fromJson(
        _messageJson(
          attachmentJson: {
            'type': 'reference',
            'data': {
              'target_type': 'for_sale',
              'target_id': 'forSale-1',
              'preview': {'title': 'Produk'},
            },
            'seller_trust_lifecycle': 'active',
          },
        ),
      );

      expect(dto.attachmentSellerTrustLifecycle, 'active');
    });
  });
}

Map<String, dynamic> _messageJson({
  Map<String, dynamic>? attachmentMetadata,
  Map<String, dynamic>? attachmentJson,
}) {
  final json = <String, dynamic>{
    'id': 'm1',
    'chat_room_id': 'c1',
    'sender_id': 'u1',
    'sender_name': 'Sender',
    'content': 'hello',
    'type': 'text',
    'status': 'sent',
    'is_read': false,
    'is_edited': false,
    'created_at': '2026-06-01T00:00:00.000Z',
    'updated_at': '2026-06-01T00:00:00.000Z',
  };

  if (attachmentMetadata != null) {
    json['attachment_metadata'] = attachmentMetadata;
  }
  if (attachmentJson != null) {
    json['attachment_json'] = attachmentJson;
  }

  return json;
}

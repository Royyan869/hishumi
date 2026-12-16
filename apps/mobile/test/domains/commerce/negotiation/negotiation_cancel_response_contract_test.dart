// CANCEL RESPONSE CONTRACT — mobile side (Step 3).
//
// The backend cancel mutation now returns the same session envelope as
// accept/start/counter/get. Mobile must parse that envelope into a cancelled
// session. The removed message-only body ({"message":"Negotiation cancelled"})
// parsed as a null id and was the false-failure defect; it must stay a parse
// failure, never a silent success.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/data/dto/negotiation_dto.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/data/mappers/negotiation_mapper.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/domain/entities/negotiation.dart';

Map<String, dynamic> _cancelledSessionJson() => <String, dynamic>{
  'id': 'session-cancelled-1',
  'resource_type': 'for_sale',
  'for_sale_id': 'for-sale-1',
  'buyer_id': 'buyer-1',
  'seller_id': 'seller-1',
  'chat_room_id': 'room-1',
  'status': 'cancelled',
  'proposal_sequence': 2,
  'current_price': 450000,
  'viewer_can_act': false,
  'is_expired': false,
  'created_at': '2026-10-30T10:00:00Z',
  'updated_at': '2026-10-30T10:05:00Z',
};

void main() {
  test('cancelled session envelope maps to a cancelled negotiation entity', () {
    final dto = NegotiationResponseDto.fromJson(_cancelledSessionJson());
    final entity = NegotiationMapper.toEntity(dto, chatRoomId: 'room-1');

    expect(entity.id, 'session-cancelled-1');
    expect(entity.status, NegotiationStatus.cancelled);
    expect(entity.status.isTerminal, isTrue);
    expect(entity.forSaleId, 'for-sale-1');
    expect(entity.chatId, 'room-1');
    expect(entity.currentOfferPrice, 450000);
    expect(entity.round, 2);
    expect(entity.viewerCanAct, isFalse);
    expect(entity.agreedPrice, isNull);
  });

  test('message-only cancel body remains a parse failure, never success', () {
    expect(
      () => NegotiationResponseDto.fromJson(<String, dynamic>{
        'message': 'Negotiation cancelled',
      }),
      throwsA(anything),
      reason: 'a non-session body cannot be accepted as a cancelled session',
    );
  });
}

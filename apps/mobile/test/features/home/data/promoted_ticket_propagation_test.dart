import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';

void main() {
  test('promoted feed DTO propagates canonical_ticket_id to FeedItem', () {
    final dto = PromotedFeedItemDto.fromJson(<String, dynamic>{
      'type': 'promoted_for_sale',
      'contract_id': 'contract-1',
      'target_type': 'for_sale',
      'for_sale_id': 'sale-1',
      'title': 'Koi',
      'canonical_exposure_id': 'exposure-1',
      'canonical_ticket_id': 'ticket-1',
    });

    expect(dto.canonicalTicketId, 'ticket-1');

    final item = dto.toFeedItem();
    expect(item.additionalData['canonicalTicketId'], 'ticket-1');
    expect(item.additionalData['canonicalExposureId'], 'exposure-1');
  });
}

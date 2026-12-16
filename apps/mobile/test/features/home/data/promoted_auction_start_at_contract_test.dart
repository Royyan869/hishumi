import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/home/data/dto/feed_dto.dart';
import 'package:hishumi/features/home/data/mappers/feed_mapper.dart';

Map<String, dynamic> _baseJson() => {
  'type': 'promoted_auction',
  'contract_id': 'promo-1',
  'target_type': 'auction',
  'auction_id': 'auction-1',
  'start_price': 1000000,
  'current_bid': 1500000,
  'status': 'scheduled',
  'end_at': '2026-07-04T17:00:00Z',
};

void main() {
  test('promoted auction preserves start_at through DTO and mapper', () {
    final json = {..._baseJson(), 'start_at': '2026-07-02T17:00:00Z'};

    final dto = PromotedFeedItemDto.fromJson(json);
    expect(dto.startAt, '2026-07-02T17:00:00Z');
    expect(dto.endAt, '2026-07-04T17:00:00Z');

    final item = dto.toFeedItem();
    expect(item.additionalData['startAt'], '2026-07-02T17:00:00Z');
    expect(item.additionalData['endAt'], '2026-07-04T17:00:00Z');
  });

  test(
    'legacy payload without start_at stays null, never falls back to end_at',
    () {
      final dto = PromotedFeedItemDto.fromJson(_baseJson());
      expect(dto.startAt, isNull);

      final item = dto.toFeedItem();
      expect(item.additionalData['startAt'], isNull);
      expect(item.additionalData['endAt'], '2026-07-04T17:00:00Z');
    },
  );
}

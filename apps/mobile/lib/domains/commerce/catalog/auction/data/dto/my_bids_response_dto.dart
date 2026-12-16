import 'bidding_item_dto.dart';

class MyBidsResponseDto {
  final List<BiddingItemDto> items;
  final int activeCount;

  const MyBidsResponseDto({required this.items, required this.activeCount});

  factory MyBidsResponseDto.fromJson(Map<String, dynamic> json) {
    final rawItems = json['items'];
    final items = rawItems is List
        ? rawItems
              .map(
                (item) => BiddingItemDto.fromJson(item as Map<String, dynamic>),
              )
              .toList()
        : <BiddingItemDto>[];
    final rawCount = json['active_count'];
    return MyBidsResponseDto(
      items: items,
      activeCount: rawCount is int ? rawCount : 0,
    );
  }
}

class BiddingItemDto {
  final String auctionId;
  final String title;
  final String? mediaThumbnailUrl;
  final int yourLastBid;
  final int currentBid;

  /// Canonical wire status: leading | outbid | waiting_claim | lost.
  /// Never rendered raw — presentation maps every value to defined copy.
  final String status;

  /// Viewer's 1-based rank among distinct bidders (best bid descending),
  /// computed by the backend. Null when the viewer has no bid or rank cannot
  /// be determined. Clients must never recompute rank.
  final int? viewerRank;
  final DateTime endAt;

  const BiddingItemDto({
    required this.auctionId,
    required this.title,
    this.mediaThumbnailUrl,
    required this.yourLastBid,
    required this.currentBid,
    required this.status,
    this.viewerRank,
    required this.endAt,
  });

  factory BiddingItemDto.fromJson(Map<String, dynamic> json) {
    return BiddingItemDto(
      auctionId: json['auction_id'] as String,
      title: json['title'] as String? ?? '',
      mediaThumbnailUrl: json['media_thumbnail_url'] as String?,
      yourLastBid: (json['your_last_bid'] as num?)?.toInt() ?? 0,
      currentBid: (json['current_bid'] as num?)?.toInt() ?? 0,
      status: json['status'] as String? ?? '',
      viewerRank: (json['viewer_rank'] as num?)?.toInt(),
      endAt: DateTime.parse(json['end_at'] as String),
    );
  }
}

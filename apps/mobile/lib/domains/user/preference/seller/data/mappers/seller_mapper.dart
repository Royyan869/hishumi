/// Seller Mappers
///
/// Converts canonical backend models into domain entities.
library;

import 'package:hishumi/domains/user/preference/seller/data/models/api/seller_api_models.dart';

import '../../domain/entities/seller_earnings.dart';
import '../../domain/entities/seller_performance.dart';

/// Performance Mapper
///
/// Decodes the canonical backend wire for GET /seller/performance. The backend
/// is the sole aggregation authority (Reputation + Rating); this mapper only
/// decodes the returned numbers.
class SellerPerformanceMapper {
  /// Convert JSON to Entity
  static SellerPerformance toEntity({
    required String sellerId,
    required Map<String, dynamic> json,
  }) {
    return SellerPerformance(
      sellerId: sellerId,
      tier: json['tier'] as String? ?? 'basic',
      fulfillmentRate: (json['fulfillment_rate'] as num?)?.toDouble() ?? 0.0,
      completedOrders: (json['completed_orders'] as num?)?.toInt() ?? 0,
      cancelledTimeout: (json['cancelled_timeout'] as num?)?.toInt() ?? 0,
      averageRating: (json['average_rating'] as num?)?.toDouble() ?? 0.0,
      reviewCount: (json['review_count'] as num?)?.toInt() ?? 0,
      oneStarCount: (json['one_star_count'] as num?)?.toInt() ?? 0,
      twoStarCount: (json['two_star_count'] as num?)?.toInt() ?? 0,
      threeStarCount: (json['three_star_count'] as num?)?.toInt() ?? 0,
      fourStarCount: (json['four_star_count'] as num?)?.toInt() ?? 0,
      fiveStarCount: (json['five_star_count'] as num?)?.toInt() ?? 0,
    );
  }
}

/// Earnings Mapper
class SellerEarningsMapper {
  /// Convert the canonical API model to the domain entity.
  static SellerEarnings fromApiModel({
    required String sellerId,
    required SellerEarningsApiModel apiModel,
  }) {
    return SellerEarnings(
      sellerId: sellerId,
      lifetimeEarnings: apiModel.lifetimeEarnings,
      availableBalance: apiModel.availableBalance,
      totalWithdrawn: apiModel.totalWithdrawn,
      withdrawalFeeAmount: apiModel.withdrawalFeeAmount,
    );
  }
}

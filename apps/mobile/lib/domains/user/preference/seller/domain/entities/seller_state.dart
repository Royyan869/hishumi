/// Seller State Entity
///
/// **OWNER:** Seller Domain
/// **REALIGNMENT:** ONE authority — `seller_subscriptions`. Identity is defined
/// by ACTIVATION: a user is a Seller iff they own a seller subscription (active
/// or expired). Saving a seller profile (store name/photo) without a successful
/// activation payment does NOT make a user a Seller.
///
/// **DERIVED FROM THE BACKEND SNAPSHOT:**
/// - `sellerSubscriptionStatus` ('active' | 'expired' | 'none') is the
///   lifecycle/identity authority.
/// - `hasMarketAuthority` is the backend CAPABILITY verdict (active, in-window
///   subscription).
/// - `hasSellerProfile` is the backend IDENTITY verdict (activated at least
///   once) — it mirrors `sellerSubscriptionStatus != 'none'`.
///
/// **RULE (anti-regression):** only `subscriptionStatus == 'expired'` may be
/// rendered as "Berakhir" / "Perpanjang Langganan". A never-paid user is NOT a
/// seller and must never be shown as one.
///
/// **3 STATES:**
/// 1. NOT_SELLER - No activation (no seller subscription).
/// 2. ACTIVE - Active seller subscription.
/// 3. EXPIRED - Subscription that has ENDED (can renew).
library;

import 'package:equatable/equatable.dart';

/// Canonical seller identity axis.
///
/// This is intentionally separate from capability so that "unknown" can
/// remain distinct from "non-seller" during hydration and transient states.
enum SellerIdentityStatus { unknown, seller, nonSeller }

/// Canonical seller capability axis.
///
/// This is intentionally separate from identity so that "unknown" can remain
/// distinct from "inactive" when no backend snapshot is available yet.
enum SellerCapabilityStatus { unknown, active, inactive }

/// Seller state enum - represents the honest states
enum SellerStateType {
  /// User is NOT a Seller: no activation (no seller subscription row).
  /// Saving store data does not change this.
  notSeller,

  /// User has an active seller subscription. Can create forSales and auctions.
  active,

  /// User owns a subscription whose period has ENDED
  /// (backend `seller_subscription_status == 'expired'`).
  /// Cannot create forSales/auctions until renewed.
  expired,
}

/// Seller state entity - holds the state and related data
class SellerState extends Equatable {
  /// Current state type
  final SellerStateType type;

  /// Backend identity verdict: activated at least once (owns a subscription).
  final bool hasSellerProfile;

  /// Subscription status from backend ('active', 'expired', 'none')
  final String? subscriptionStatus;

  /// Has market authority (active, in-window subscription)
  final bool? hasMarketAuthority;

  const SellerState({
    required this.type,
    required this.hasSellerProfile,
    this.subscriptionStatus,
    this.hasMarketAuthority,
  });

  /// Factory: Create NOT_SELLER state
  const factory SellerState.notSeller() = SellerState._notSeller;

  /// Factory: Create ACTIVE state
  const factory SellerState.active() = SellerState._active;

  /// Factory: Create EXPIRED state
  const factory SellerState.expired() = SellerState._expired;

  // Private constructors for factory
  const SellerState._notSeller()
    : type = SellerStateType.notSeller,
      hasSellerProfile = false,
      subscriptionStatus = 'none',
      hasMarketAuthority = false;

  const SellerState._active()
    : type = SellerStateType.active,
      hasSellerProfile = true,
      subscriptionStatus = 'active',
      hasMarketAuthority = true;

  const SellerState._expired()
    : type = SellerStateType.expired,
      hasSellerProfile = true,
      subscriptionStatus = 'expired',
      hasMarketAuthority = false;

  /// Create from AuthUser - canonical factory.
  ///
  /// Derives seller state from the backend snapshot, in this order:
  /// - market authority (backend capability verdict) OR 'active' → ACTIVE
  /// - 'expired' → EXPIRED
  /// - otherwise ('none'/absent) → NOT_SELLER
  ///
  /// Capability is checked before expiry so a wire surface that omits
  /// `seller_subscription_status` can never downgrade an active seller. A
  /// never-paid user ('none') is a plain user, never a seller state.
  factory SellerState.fromAuthUser(dynamic authUser) {
    // Handle null user
    if (authUser == null) {
      return const SellerState.notSeller();
    }

    final hasMarketAuthority = authUser.hasMarketAuthority ?? false;
    final subscriptionStatus = authUser.sellerSubscriptionStatus as String?;

    if (hasMarketAuthority || subscriptionStatus == 'active') {
      return const SellerState.active();
    }

    // Only an ENDED subscription period is "expired".
    if (subscriptionStatus == 'expired') {
      return const SellerState.expired();
    }

    // 'none'/absent: the account has never activated → not a Seller.
    return const SellerState.notSeller();
  }

  /// Check if user is a seller (active or expired)
  bool get isSeller =>
      type == SellerStateType.active || type == SellerStateType.expired;

  /// Check if seller is active (not expired)
  bool get isActive => type == SellerStateType.active;

  /// Check if seller is expired
  bool get isExpired => type == SellerStateType.expired;

  @override
  List<Object?> get props => [
    type,
    hasSellerProfile,
    subscriptionStatus,
    hasMarketAuthority,
  ];
}

/// Extension for easy seller state checking
extension SellerStateExtension on SellerState {
  /// True if NOT_SELLER state
  bool get isNotSeller => type == SellerStateType.notSeller;

  /// True if EXPIRED state
  bool get needsRenewal => type == SellerStateType.expired;

  /// Get color for badge display
  int get badgeColorValue {
    switch (type) {
      case SellerStateType.notSeller:
        return 0xFF9E9E9E; // Grey
      case SellerStateType.active:
        return 0xFF4CAF50; // Green
      case SellerStateType.expired:
        return 0xFFF44336; // Red
    }
  }
}

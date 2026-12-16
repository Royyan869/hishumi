import 'package:equatable/equatable.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_user.dart';
import 'package:hishumi/shared/entities/map_location.dart';

/// User verification info and badges
///
/// **IMPORTANT: This is a DERIVED display model, NOT a source of truth.**
///
/// Verification flags are derived from AuthUser, which is the single source of truth.
/// This class combines verification flags with computed badges for UI display convenience.
///
/// DO NOT use this class as an independent owner of verification data.
/// Always read/write verification flags through AuthUser.
class UserVerificationInfo extends Equatable {
  final bool isPhoneVerified;
  final bool isEmailVerified;
  final List<ProfileBadge> badges;

  const UserVerificationInfo({
    required this.isPhoneVerified,
    required this.isEmailVerified,
    required this.badges,
  });

  /// Create UserVerificationInfo from AuthUser (canonical source of truth)
  ///
  /// This factory derives verification flags from AuthUser, ensuring
  /// that AuthUser remains the single source of truth for verification data.
  factory UserVerificationInfo.fromAuthUser(AuthUser user) {
    final badges = <ProfileBadge>[];

    // Add verification badges based on AuthUser verification flags
    if (user.isPhoneVerified == true) {
      badges.add(ProfileBadge.phoneVerified);
    }
    if (user.isEmailVerified) {
      badges.add(ProfileBadge.emailVerified);
    }

    return UserVerificationInfo(
      isPhoneVerified: user.isPhoneVerified ?? false,
      isEmailVerified: user.isEmailVerified,
      badges: badges,
    );
  }

  @override
  List<Object> get props => [isPhoneVerified, isEmailVerified, badges];
}

/// Profile-level badges (verification only)
///
/// ⚠️ HONEST UI POLICY: Only verification badges that are backed by backend data
/// are included here. All fake/placeholder badges have been removed.
///
/// Global KYC is intentionally not part of this legacy display model. Its
/// authority is the canonical user verification status.
enum ProfileBadge { phoneVerified, emailVerified }

/// Profile Entity - Extended social features only (no duplicate fields)
///
/// Core user data now comes from AuthUser (Single Source of Truth)
/// This entity only contains profile-specific social features and extended data.
class ProfileEntity extends Equatable {
  final String id;
  final String userId; // ← Reference to AuthUser.id

  // Profile-specific fields only
  final String? coverPhotoUrl;

  /// Buyer-facing public origin of the user's primary address
  /// ("City, Province"), rendered by the backend's single redaction rule.
  /// Null hides the line — the client never composes one from raw addresses.
  final String? publicOriginLine;

  /// The map location this user EXPLICITLY chose to share, or null. Null means
  /// the address is plain text with no map affordance.
  final MapLocation? publicMapLocation;
  final DateTime joinedAt;
  final DateTime? lastActiveAt;

  // Social Stats
  final ProfileStats stats;

  // Verification
  final UserVerificationInfo verification;

  // REMOVED: userType (now in AuthUser.role as single source)
  // REMOVED: roles (replaced by AuthUser.role enum)
  // REMOVED: achievements (NO backend support - deleted in PROFILE PURGE)

  // Contact Info (masked for privacy)
  final ContactInfo? contactInfo;

  // Farm Info (untuk sellers)
  final FarmInfo? farmInfo;

  const ProfileEntity({
    required this.id,
    required this.userId,
    this.coverPhotoUrl,
    this.publicOriginLine,
    this.publicMapLocation,
    required this.joinedAt,
    this.lastActiveAt,
    required this.stats,
    required this.verification,
    // REMOVED: userType, roles (now AuthUser.role)
    // REMOVED: achievements (NO backend support - deleted in PROFILE PURGE)
    this.contactInfo,
    this.farmInfo,
  });

  @override
  List<Object?> get props => [
    id,
    userId,
    coverPhotoUrl,
    publicOriginLine,
    joinedAt,
    lastActiveAt,
    stats,
    verification,
    // REMOVED: userType, roles (now AuthUser.role)
    // REMOVED: achievements (NO backend support - deleted in PROFILE PURGE)
    contactInfo,
    farmInfo,
  ];

  ProfileEntity copyWith({
    String? id,
    String? userId,
    String? coverPhotoUrl,
    DateTime? joinedAt,
    DateTime? lastActiveAt,
    ProfileStats? stats,
    UserVerificationInfo? verification,
    // REMOVED: userType, roles (now AuthUser.role)
    // REMOVED: achievements (NO backend support - deleted in PROFILE PURGE)
    ContactInfo? contactInfo,
    FarmInfo? farmInfo,
  }) {
    return ProfileEntity(
      id: id ?? this.id,
      userId: userId ?? this.userId,
      coverPhotoUrl: coverPhotoUrl ?? this.coverPhotoUrl,
      joinedAt: joinedAt ?? this.joinedAt,
      lastActiveAt: lastActiveAt ?? this.lastActiveAt,
      stats: stats ?? this.stats,
      verification: verification ?? this.verification,
      // REMOVED: userType, roles (now AuthUser.role)
      // REMOVED: achievements (NO backend support - deleted in PROFILE PURGE)
      contactInfo: contactInfo ?? this.contactInfo,
      farmInfo: farmInfo ?? this.farmInfo,
    );
  }
}

/// Social Statistics for profile
///
/// ⚠️ HONEST UI POLICY: Only fields backed by real backend data are included.
/// All fake/placeholder stats have been removed in PROFILE PURGE.
///
/// NOTE: Rating data (averageRating, totalReviews) is provided by the separate
/// Rating module via getUserRatingSummaryProvider. Do NOT add rating fields here.
class ProfileStats extends Equatable {
  final int followersCount;
  final int followingCount;

  // REMOVED: postsCount (no backend support, deleted in PROFILE PURGE)
  // REMOVED: averageRating (use rating module instead, deleted in PROFILE PURGE)
  // REMOVED: totalReviews (use rating module instead, deleted in PROFILE PURGE)
  // REMOVED: collectionsCount (no backend support, deleted in PROFILE PURGE)
  // REMOVED: transactionsCount (no backend support, deleted in PROFILE PURGE)

  const ProfileStats({
    required this.followersCount,
    required this.followingCount,
  });

  @override
  List<Object> get props => [followersCount, followingCount];
}

// REMOVED: UserType enum (now using AuthUser.UserRole as single source)

// REMOVED: Achievement class - NO backend support, deleted in PROFILE PURGE
// REMOVED: AchievementType enum - NO backend support, deleted in PROFILE PURGE

/// Contact information (masked contact + optional social media handles).
///
/// Social media has NO visibility toggle: presence of a handle is the
/// visibility authority. An absent (null) handle means the account is not
/// displayed.
class ContactInfo extends Equatable {
  final String? maskedPhone; // "081234***789"
  final String? maskedEmail; // "user***@email.com"

  // Social Media Links (store handles/usernames only, not full URLs)
  final String? instagramHandle; // "@username" or "username"
  final String? facebookHandle; // "Page Name" or "username"
  final String? tiktokHandle; // "@username" or "username"
  final String? twitterHandle; // "@username" or "username"

  const ContactInfo({
    this.maskedPhone,
    this.maskedEmail,
    this.instagramHandle,
    this.facebookHandle,
    this.tiktokHandle,
    this.twitterHandle,
  });

  bool get hasSocialMedia =>
      instagramHandle != null ||
      facebookHandle != null ||
      tiktokHandle != null ||
      twitterHandle != null;

  @override
  List<Object?> get props => [
    maskedPhone,
    maskedEmail,
    instagramHandle,
    facebookHandle,
    tiktokHandle,
    twitterHandle,
  ];

  ContactInfo copyWith({
    String? maskedPhone,
    String? maskedEmail,
    String? instagramHandle,
    String? facebookHandle,
    String? tiktokHandle,
    String? twitterHandle,
  }) {
    return ContactInfo(
      maskedPhone: maskedPhone ?? this.maskedPhone,
      maskedEmail: maskedEmail ?? this.maskedEmail,
      instagramHandle: instagramHandle ?? this.instagramHandle,
      facebookHandle: facebookHandle ?? this.facebookHandle,
      tiktokHandle: tiktokHandle ?? this.tiktokHandle,
      twitterHandle: twitterHandle ?? this.twitterHandle,
    );
  }
}

/// Farm/seller information for sellers (Farm-specific data ONLY).
///
/// Canonical seller surface is exactly: store name + store image. All other
/// identity facts come from AuthUser/AddressEntity.
///
/// ✅ Single Source of Truth Implementation:
/// - Email: Use AuthUser.email ❌ NO farmEmail
/// - Phone: Use AuthUser.phoneNumber ❌ NO farmPhone
/// - Personal Bio: Use AuthUser.bio (canonical seller/store description too)
/// - Primary address: use the account's primary AddressEntity — there is no
///   farm address, sender tag, or per-seller address copy.
class FarmInfo extends Equatable {
  final String farmName; // Farm/store name (different from personal name)
  final String?
  farmPhotoUrl; // Farm/brand logo (different from personal avatar)

  const FarmInfo({required this.farmName, this.farmPhotoUrl});

  @override
  List<Object?> get props => [farmName, farmPhotoUrl];

  FarmInfo copyWith({String? farmName, String? farmPhotoUrl}) {
    return FarmInfo(
      farmName: farmName ?? this.farmName,
      farmPhotoUrl: farmPhotoUrl ?? this.farmPhotoUrl,
    );
  }
}

import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/seller_tier.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';

/// Mapper to convert between API models and domain entities
class UserApiMapper {
  /// Convert UserApiResponse to AuthUser domain entity.
  ///
  /// [includeCommerceRestriction] guards the SELF-ONLY fields: `GET /users/me`
  /// owns its account snapshot, while the same [UserApiResponse] shape also
  /// parses `GET /users/:id`. Public profiles must never inherit a restriction
  /// status, so the default is false and only the authenticated self paths opt
  /// in.
  static AuthUser toAuthUser(
    UserApiResponse response, {
    bool includeCommerceRestriction = false,
  }) {
    final profile = response.profile;
    final restriction = includeCommerceRestriction
        ? response.commerceRestriction
        : null;

    // CONTRACT DISTINCTION: the self envelope nests identity under `profile`,
    // the public contract (GET /users/:id) is flat with NO `profile` object.
    // Nested wins when present; the flat public projection is the fallback so
    // a public response yields a complete viewed identity instead of empties.
    return AuthUser(
      id: response.id,
      createdAt: response.createdAt,
      updatedAt: response.updatedAt,
      email: response.email,
      username: profile?.username ?? response.username ?? '',
      avatarUrl: profile?.avatarUrl ?? response.publicAvatarUrl,
      bio: profile?.bio ?? response.publicBio,
      isEmailVerified: response.isEmailVerified ?? false, // From backend
      phoneNumber: response.phoneNumber,
      isPhoneVerified: response
          .isPhoneVerified, // From backend (aligned with other verification flags)
      phoneVerifiedAt: response.phoneVerifiedAt,
      // Backend authority fields
      accountStatus: response.accountStatus.isNotEmpty
          ? AccountStatus.fromApiValue(response.accountStatus)
          : null,
      sellerTier: response.sellerTier != null
          ? SellerTier.fromApiValue(response.sellerTier)
          : null,
      // S2: Seller state fields from backend
      hasSellerProfile: response.hasSellerProfile,
      sellerSubscriptionStatus: response.sellerSubscriptionStatus,
      hasMarketAuthority: response.hasMarketAuthority,
      storeName: response.storeName,
      storeImageUrl: response.storeImageUrl,
      totalPenaltyPoints: response.totalPenaltyPoints,
      activePenaltyPoints: response.activePenaltyPoints,
      isKycVerified: response.isKycVerified,
      roles: _mapBackendRoles(
        response.roles,
      ), // Roles from PostgreSQL (Single Source of Truth)
      provider: AuthProvider.email, // Default, could be enhanced
      // Lifecycle follows ONLY `identity.lifecycle` (public contract,
      // GET /users/:id). The self envelope carries no `identity` object, so
      // this keeps the default there. Never derived from accountStatus.
      lifecycle: response.publicLifecycle != null
          ? ContentLifecycleParse.fromWire(response.publicLifecycle)
          : ContentLifecycle.active,
      commerceRestriction: restriction == null
          ? null
          : CommerceRestriction(
              status: _mapRestrictionStatus(restriction.status),
              restrictedUntil: restriction.restrictedUntil,
            ),
    );
  }

  /// Fail-closed wire → domain status mapping: anything that is not explicitly
  /// `active` or `inactive` becomes `unknown`, never a confirmed state.
  static CommerceRestrictionStatus _mapRestrictionStatus(String status) {
    switch (status) {
      case 'active':
        return CommerceRestrictionStatus.active;
      case 'inactive':
        return CommerceRestrictionStatus.inactive;
      default:
        return CommerceRestrictionStatus.unknown;
    }
  }

  /// Convert UserApiResponse to ProfileEntity — canonical seller identity is
  /// the public projection (UserApiResponse.store* via GET /users/{id}).
  static ProfileEntity toProfileEntity(
    UserApiResponse response, {
    FarmInfo? farmInfo,
  }) {
    final profile = response.profile;
    final canonicalFarm =
        (response.storeName != null && response.storeName!.trim().isNotEmpty)
        ? FarmInfo(
            farmName: response.storeName!.trim(),
            farmPhotoUrl: response.storeImageUrl,
          )
        : null;

    return ProfileEntity(
      id: profile?.id ?? response.id,
      userId: response.id,
      coverPhotoUrl: response.coverPhotoUrl ?? profile?.coverPhotoUrl,
      publicOriginLine: response.publicOriginLine,
      publicMapLocation: response.publicMapLocation,
      joinedAt: response.createdAt,
      lastActiveAt: profile?.lastActiveAt,
      stats: ProfileStats(
        // Self envelope nests counts under `profile`; the public contract
        // carries them flat. Nested wins when present.
        followersCount: profile?.followersCount ?? response.publicFollowersCount,
        followingCount: profile?.followingCount ?? response.publicFollowingCount,
      ),
      verification: _createVerificationInfo(response),
      contactInfo: _mapContactInfo(response),
      farmInfo: canonicalFarm ?? farmInfo,
    );
  }

  /// Convert profile update parameters to UpdateProfileApiRequest
  static UpdateProfileApiRequest toUpdateProfileRequest({
    String? bio,
    String? avatarUrl,
    String? coverPhotoUrl,
    String? gender,
    String? instagramHandle,
    String? facebookHandle,
    String? twitterHandle,
    String? tiktokHandle,
  }) {
    return UpdateProfileApiRequest(
      bio: bio,
      avatarUrl: avatarUrl,
      coverPhotoUrl: coverPhotoUrl,
      gender: gender,
      instagramHandle: instagramHandle,
      facebookHandle: facebookHandle,
      twitterHandle: twitterHandle,
      tiktokHandle: tiktokHandle,
    );
  }

  // ============ Private Helpers ============

  /// Map backend roles (from PostgreSQL) to UserRole enums
  /// Backend returns: ["buyer", "seller", "admin", "super_admin"]
  /// Canonical: ["user", "seller", "admin"]
  static List<UserRole> _mapBackendRoles(List<String> backendRoles) {
    if (backendRoles.isEmpty) {
      return [UserRole.user]; // Default role (canonical: user replaces buyer)
    }

    final roles = <UserRole>[];
    for (final roleStr in backendRoles) {
      final role = _mapStringToRole(roleStr);
      if (role != null) {
        roles.add(role);
      }
    }

    // Always ensure at least user role (canonical: user replaces buyer)
    if (roles.isEmpty) {
      return [UserRole.user];
    }

    return roles;
  }

  /// Map single role string to UserRole enum
  ///
  /// **CANONICAL MAPPING:** Uses UserRoleParser.fromApiValue() from core/src/auth/app_role.dart
  /// - "buyer" → UserRole.user (legacy "buyer" becomes canonical "user")
  /// - "user" → UserRole.user
  /// - "admin", "super_admin", "support_admin" → UserRole.admin
  /// - "moderator" → UserRole.user (ghost role, no longer valid)
  /// - "verifier" → null (ghost role, filtered out)
  static UserRole? _mapStringToRole(String roleStr) {
    // Filter out ghost roles explicitly
    if (roleStr.toLowerCase() == 'verifier') {
      return null;
    }

    return UserRoleParser.fromApiValue(roleStr);
  }

  /// Create UserVerificationInfo from backend response
  ///
  /// **IMPORTANT: This derives from the same backend source as AuthUser.**
  /// AuthUser is the canonical owner of verification flags.
  /// This method creates a display model for ProfileEntity convenience.
  /// Use UserVerificationInfo.fromAuthUser() when AuthUser is available.
  static UserVerificationInfo _createVerificationInfo(
    UserApiResponse response,
  ) {
    final badges = <ProfileBadge>[];

    // Add verification badges based on backend response
    // (Same source as AuthUser verification flags)
    if (response.isPhoneVerified == true) {
      badges.add(ProfileBadge.phoneVerified);
    }
    if (response.isEmailVerified == true) {
      badges.add(ProfileBadge.emailVerified);
    }

    return UserVerificationInfo(
      isPhoneVerified: response.isPhoneVerified ?? false,
      isEmailVerified: response.isEmailVerified ?? false, // From backend
      badges: badges,
    );
  }

  static ContactInfo? _mapContactInfo(UserApiResponse response) {
    final profile = response.profile;
    // Self envelope nests handles under `profile.socialMedia`; the public
    // contract (GET /users/:id) carries them flat. Nested wins when present.
    // Masked PII stays absent on public responses (no email/phone on the
    // wire), so a public ContactInfo carries social handles only.
    final socialMedia = profile?.socialMedia ?? response.publicSocialMedia;

    final maskedPhone = response.phoneNumber != null
        ? _maskPhone(response.phoneNumber!)
        : null;
    final maskedEmail = response.email.isNotEmpty
        ? _maskEmail(response.email)
        : null;

    if (socialMedia == null && maskedPhone == null && maskedEmail == null) {
      return null;
    }

    return ContactInfo(
      maskedPhone: maskedPhone,
      maskedEmail: maskedEmail,
      instagramHandle: socialMedia?.instagramHandle,
      facebookHandle: socialMedia?.facebookHandle,
      tiktokHandle: socialMedia?.tiktokHandle,
      twitterHandle: socialMedia?.twitterHandle,
    );
  }

  static String _maskPhone(String phone) {
    if (phone.length < 6) return '***';
    return '${phone.substring(0, 3)}***${phone.substring(phone.length - 3)}';
  }

  static String _maskEmail(String email) {
    final parts = email.split('@');
    if (parts.length != 2) return '***@***';

    final name = parts[0];
    final domain = parts[1];

    if (name.length <= 2) return '***@$domain';
    return '${name.substring(0, 2)}***@$domain';
  }
}

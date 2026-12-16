// User API Models for Go Backend Integration
//
// These models match the Go backend DTOs in:
// backend/internal/domain/user/dto/user_dto.go

import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

/// Response from POST /api/v1/auth/firebase/exchange when the profile is incomplete.
class FirebaseExchangeIncompleteResponse {
  final String userId;
  final String accessToken;
  final String expiresAt;
  final bool requiresProfileCompletion;
  final String? email;

  const FirebaseExchangeIncompleteResponse({
    required this.userId,
    required this.accessToken,
    required this.expiresAt,
    required this.requiresProfileCompletion,
    this.email,
  });

  factory FirebaseExchangeIncompleteResponse.fromJson(
    Map<String, dynamic> json,
  ) {
    return FirebaseExchangeIncompleteResponse(
      userId: json['user_id'] as String? ?? '',
      accessToken: json['access_token'] as String? ?? '',
      expiresAt: json['expires_at'] as String? ?? '',
      requiresProfileCompletion:
          json['requires_profile_completion'] as bool? ?? false,
      email: json['email'] as String?,
    );
  }
}

/// Response from POST /api/v1/auth/firebase/exchange and
/// POST /api/v1/auth/complete-profile when the session is complete.
class FirebaseExchangeCompleteResponse {
  final String userId;
  final String accessToken;
  final String refreshToken;
  final String expiresAt;
  final String refreshExpiresAt;
  final bool requiresProfileCompletion;
  final bool created;

  const FirebaseExchangeCompleteResponse({
    required this.userId,
    required this.accessToken,
    required this.refreshToken,
    required this.expiresAt,
    required this.refreshExpiresAt,
    required this.requiresProfileCompletion,
    required this.created,
  });

  factory FirebaseExchangeCompleteResponse.fromJson(Map<String, dynamic> json) {
    return FirebaseExchangeCompleteResponse(
      userId: json['user_id'] as String? ?? '',
      accessToken: json['access_token'] as String? ?? '',
      refreshToken: json['refresh_token'] as String? ?? '',
      expiresAt: json['expires_at'] as String? ?? '',
      refreshExpiresAt: json['refresh_expires_at'] as String? ?? '',
      requiresProfileCompletion:
          json['requires_profile_completion'] as bool? ?? false,
      created: json['created'] as bool? ?? false,
    );
  }
}

/// Unified response from POST /api/v1/auth/firebase/exchange.
///
/// The backend returns either an incomplete-session payload (restricted
/// completion token only) or a complete-session payload (access + refresh).
class FirebaseExchangeResponse {
  final String userId;
  final String accessToken;
  final String? refreshToken;
  final String expiresAt;
  final String? refreshExpiresAt;
  final bool requiresProfileCompletion;
  final bool created;
  final String? email;

  const FirebaseExchangeResponse({
    required this.userId,
    required this.accessToken,
    required this.expiresAt,
    required this.requiresProfileCompletion,
    required this.created,
    this.refreshToken,
    this.refreshExpiresAt,
    this.email,
  });

  bool get isComplete =>
      refreshToken != null &&
      refreshToken!.isNotEmpty &&
      refreshExpiresAt != null;

  factory FirebaseExchangeResponse.fromJson(Map<String, dynamic> json) {
    final refreshToken = json['refresh_token'] as String?;
    final refreshExpiresAt = json['refresh_expires_at'] as String?;
    final requiresProfileCompletion =
        json['requires_profile_completion'] as bool? ?? false;
    final created = json['created'] as bool? ?? false;
    return FirebaseExchangeResponse(
      userId: json['user_id'] as String? ?? '',
      accessToken: json['access_token'] as String? ?? '',
      refreshToken: refreshToken,
      expiresAt: json['expires_at'] as String? ?? '',
      refreshExpiresAt: refreshExpiresAt,
      requiresProfileCompletion: requiresProfileCompletion,
      created: created,
      email: json['email'] as String?,
    );
  }

  FirebaseExchangeCompleteResponse? get asCompleteResponse {
    if (!isComplete || refreshExpiresAt == null) {
      return null;
    }
    return FirebaseExchangeCompleteResponse(
      userId: userId,
      accessToken: accessToken,
      refreshToken: refreshToken!,
      expiresAt: expiresAt,
      refreshExpiresAt: refreshExpiresAt!,
      requiresProfileCompletion: requiresProfileCompletion,
      created: created,
    );
  }
}

/// Response from POST /api/v1/auth/refresh
///
/// Returned by the backend when a platform refresh token is rotated.
/// Both access_token and refresh_token are new single-use tokens.
/// Mobile must persist both and discard the old refresh token.
class BackendRefreshResponse {
  final String accessToken;
  final String refreshToken; // new single-use rotation token
  final String expiresAt;
  final String refreshExpiresAt;

  const BackendRefreshResponse({
    required this.accessToken,
    required this.refreshToken,
    required this.expiresAt,
    required this.refreshExpiresAt,
  });

  factory BackendRefreshResponse.fromJson(Map<String, dynamic> json) {
    return BackendRefreshResponse(
      accessToken: json['access_token'] as String? ?? '',
      refreshToken: json['refresh_token'] as String? ?? '',
      expiresAt: json['expires_at'] as String? ?? '',
      refreshExpiresAt: json['refresh_expires_at'] as String? ?? '',
    );
  }
}

/// Single active session entry from GET /api/v1/auth/sessions.
///
/// Maps directly to the safe fields emitted by mapSessionDeviceSummaries.
/// Sensitive fields (token_hash, jti, ip_hash, raw token) are never present.
class AuthSessionDto {
  final String familyId;
  final String? deviceId;
  final String? deviceName;
  final String? platform;
  final String? appVersion;
  final DateTime issuedAt;
  final DateTime expiresAt;
  final DateTime? lastUsedAt;
  final bool? fcmTokenActive;

  const AuthSessionDto({
    required this.familyId,
    this.deviceId,
    this.deviceName,
    this.platform,
    this.appVersion,
    required this.issuedAt,
    required this.expiresAt,
    this.lastUsedAt,
    this.fcmTokenActive,
  });

  factory AuthSessionDto.fromJson(Map<String, dynamic> json) {
    return AuthSessionDto(
      familyId: json['family_id'] as String? ?? '',
      deviceId: json['device_id'] as String?,
      deviceName: json['device_name'] as String?,
      platform: json['platform'] as String?,
      appVersion: json['app_version'] as String?,
      issuedAt: _parseDateTime(json['issued_at']) ?? DateTime.now(),
      expiresAt: _parseDateTime(json['expires_at']) ?? DateTime.now(),
      lastUsedAt: _parseDateTime(json['last_used_at']),
      fcmTokenActive: json['fcm_token_active'] as bool?,
    );
  }

  static DateTime? _parseDateTime(dynamic v) {
    if (v == null) return null;
    try {
      return DateTime.parse(v.toString());
    } catch (_) {
      return null;
    }
  }
}

/// Request to update user profile
class UpdateProfileApiRequest {
  final String? bio;
  final String? avatarUrl;
  final String? gender;
  final String? preferredLang;

  // Optional social media handles. Empty string clears the handle; presence of
  // a value is the visibility authority (no separate toggle).
  final String? instagramHandle;
  final String? facebookHandle;
  final String? twitterHandle;
  final String? tiktokHandle;

  /// Canonical cover photo reference. Persisted as a versioned STORAGE KEY
  /// (images/profile-covers/{userId}/{version}.jpg); an empty string clears the cover.
  final String? coverPhotoUrl;

  const UpdateProfileApiRequest({
    this.bio,
    this.avatarUrl,
    this.coverPhotoUrl,
    this.gender,
    this.preferredLang,
    this.instagramHandle,
    this.facebookHandle,
    this.twitterHandle,
    this.tiktokHandle,
  });

  Map<String, dynamic> toJson() {
    final map = <String, dynamic>{};

    if (bio != null) {
      map['bio'] = bio;
    }
    if (avatarUrl != null) {
      map['avatar_url'] = avatarUrl;
    }
    if (coverPhotoUrl != null) {
      // Empty string is the canonical clear signal (backend → NULL).
      map['cover_photo_url'] = coverPhotoUrl;
    }
    if (gender != null) {
      map['gender'] = gender;
    }
    if (preferredLang != null) {
      map['preferred_lang'] = preferredLang;
    }

    if (instagramHandle != null) {
      map['instagram_handle'] = instagramHandle;
    }
    if (facebookHandle != null) {
      map['facebook_handle'] = facebookHandle;
    }
    if (twitterHandle != null) {
      map['twitter_handle'] = twitterHandle;
    }
    if (tiktokHandle != null) {
      map['tiktok_handle'] = tiktokHandle;
    }

    return map;
  }
}

/// User response from Go backend
class UserApiResponse extends Equatable {
  final String id;
  final String email;
  final String? phoneNumber;
  final String?
  username; // Username comes from the backend user profile, not Firebase display data.
  final String accountStatus;
  final List<String> roles; // Roles from PostgreSQL (Single Source of Truth)
  // SellerBadge removed in PHASE 1A remediation - use sellerTier instead
  final String?
  sellerTier; // Canonical seller performance tier (basic, pro, elite)

  // === Seller State (BACKEND AUTHORITY) ===
  // These fields provide honest seller state from backend - no guessing from role
  final bool?
  hasSellerProfile; // Has created a seller profile (workspace identity)
  final String? sellerSubscriptionStatus; // active, expired, none
  final bool?
  hasMarketAuthority; // MARKET authority: has profile + active subscription

  // === Penalty Points (BACKEND AUTHORITY) ===
  final int? totalPenaltyPoints;
  final int? activePenaltyPoints;

  // === Verification Flags (BACKEND AUTHORITY) ===
  // Public KYC is parsed from the canonical `is_kyc_verified` projection
  // (user_verifications.status == approved). The authenticated owner's own
  // KYC screen/badge still uses userVerificationNotifierProvider
  // (GET /verification/status).
  final bool? isPhoneVerified;
  final bool? isEmailVerified;
  final DateTime? phoneVerifiedAt;
  final DateTime? emailVerifiedAt;

  /// Canonical PUBLIC KYC indicator from the backend `is_kyc_verified`
  /// (top-level PublicUserResponse, or nested `identity.is_kyc_verified`).
  /// Missing/null fails closed to false.
  final bool isKycVerified;

  final DateTime createdAt;
  final DateTime updatedAt;
  final UserProfileApiResponse? profile;

  // Seller store identity — public projection (GET /users/{id}) ownership stays seller_profiles.
  // Null when no seller profile or when identity lifecycle degraded. Never fallback to avatar.
  final String? storeName;
  final String? storeImageUrl;
  final DateTime? storeImageUpdatedAt;

  // Buyer-facing origin of the target's primary address ("City, Province") —
  // public profile projection. Null when no primary address exists; the wire
  // never carries street/district/phone.
  final String? publicOriginLine;

  /// The map location the target EXPLICITLY chose to share, or null. Null means
  /// no map affordance may be offered — a stored pinpoint is never implied.
  final MapLocation? publicMapLocation;

  // Resolved cover photo read URL. Public profile (GET /users/{id}) emits it at
  // the top level; the self envelope (GET /users/me) nests it under `profile`.
  // `UserApiResponse` intentionally models both contracts, so this carries the
  // public projection while `profile.coverPhotoUrl` carries the self
  // projection.
  final String? coverPhotoUrl;

  // SELF-ONLY: commerce restriction status emitted by GET /users/me. Public
  // profile responses never carry this key. The mapper only projects it on the
  // authenticated self path (see UserApiMapper.toAuthUser).
  final CommerceRestrictionApiResponse? commerceRestriction;

  // PUBLIC FLAT PROJECTION (GET /users/:id only). The public contract is
  // flat: identity scalars live at top level and there is NO nested `profile`
  // object. These fields are parsed ONLY from the flat top-level keys and
  // never from `profile.*`, so the self envelope (`{user, profile}` merged by
  // UserApiDatasource.getCurrentUser) path is untouched.
  //
  // Null/omitted follows the backend contract: a missing key means "not
  // provided", never a fabricated value. Counts default to 0 following the
  // existing UserProfileApiResponse convention.
  final String? publicBio;
  final String? publicAvatarUrl;
  final int publicFollowersCount;
  final int publicFollowingCount;
  final SocialMediaApiResponse? publicSocialMedia;

  /// Raw `identity.lifecycle` wire value ({active, unavailable, removed}),
  /// present ONLY on the public contract. Null when the `identity` object is
  /// absent (self envelope) — the mapper keeps the default in that case and
  /// applies ContentLifecycleParse.fromWire only when this is non-null.
  final String? publicLifecycle;

  const UserApiResponse({
    required this.id,
    required this.email,
    this.phoneNumber,
    this.username, // Username comes from the backend user profile, not Firebase display data.
    required this.accountStatus,
    required this.roles,
    this.sellerTier,
    this.hasSellerProfile,
    this.sellerSubscriptionStatus,
    this.hasMarketAuthority,
    this.totalPenaltyPoints,
    this.activePenaltyPoints,
    this.isPhoneVerified,
    this.isEmailVerified,
    this.phoneVerifiedAt,
    this.emailVerifiedAt,
    this.isKycVerified = false,
    required this.createdAt,
    required this.updatedAt,
    this.profile,
    this.storeName,
    this.storeImageUrl,
    this.storeImageUpdatedAt,
    this.publicOriginLine,
    this.publicMapLocation,
    this.coverPhotoUrl,
    this.commerceRestriction,
    this.publicBio,
    this.publicAvatarUrl,
    this.publicFollowersCount = 0,
    this.publicFollowingCount = 0,
    this.publicSocialMedia,
    this.publicLifecycle,
  });

  factory UserApiResponse.fromJson(Map<String, dynamic> json) {
    LoggerService.instance.debug('UserApiResponse.fromJson - parsing');

    // Helper function for safe string parsing
    String safeString(String key, {String defaultValue = ''}) {
      final value = json[key];
      if (value == null) {
        LoggerService.instance.warning(
          'Field "$key" is null, using default: "$defaultValue"',
        );
        return defaultValue;
      }
      return value.toString();
    }

    // Helper function for safe DateTime parsing
    DateTime? safeDateTime(String key) {
      final value = json[key];
      if (value == null) return null;
      try {
        return DateTime.parse(value.toString());
      } catch (e) {
        LoggerService.instance.warning(
          'Failed to parse DateTime for "$key": $value',
        );
        return null;
      }
    }

    // Parse required fields with defaults.
    // Only `id` is hard-required; email remains best-effort because the
    // backend can omit it for phone-only identities.
    final id = safeString('id');
    final email = safeString('email');

    if (id.isEmpty) {
      LoggerService.instance.error(
        'UserApiResponse: "id" is empty — raw keys: ${json.keys.toList()}',
      );
      throw Exception('Required field "id" is missing in UserApiResponse');
    }

    if (email.isEmpty) {
      LoggerService.instance.warning(
        'UserApiResponse: "email" is empty or null (id=$id)',
      );
    }

    // Parse roles from backend (array of strings)
    List<String> parsedRoles = ['buyer']; // Default role
    if (json['roles'] != null) {
      if (json['roles'] is List) {
        parsedRoles = (json['roles'] as List).map((e) => e.toString()).toList();
      } else if (json['roles'] is String) {
        parsedRoles = [json['roles'] as String];
      }
    }

    // Canonical seller-state convergence (OWNER TRUTH):
    // - Private/self (GET /users/me) uses has_seller_profile + has_market_authority (capability)
    // - Public (GET /users/:id) uses is_seller (identity = owns a seller subscription) + store_name
    // Expired sellers remain sellers for display/showcase; only market actions are gated
    // by hasMarketAuthority. Therefore is_seller MUST NOT be used to infer capability.
    final isSellerPublic = json['is_seller'] as bool?;
    bool? hasSellerProfileVal = json['has_seller_profile'] as bool?;
    final hasMarketAuthorityVal = json['has_market_authority'] as bool?;
    final sellerSubStatusVal = json['seller_subscription_status']?.toString();
    if (isSellerPublic != null) {
      if (isSellerPublic) {
        hasSellerProfileVal ??= true;
      } else {
        final store = json['store_name']?.toString().trim();
        if (store != null && store.isNotEmpty) {
          hasSellerProfileVal ??= true;
        }
      }
      // DO NOT infer hasMarketAuthority / subscription status from is_seller;
      // public wire carries identity only. Capability stays null for public.
    } else {
      final store = json['store_name']?.toString().trim();
      if (store != null && store.isNotEmpty) {
        hasSellerProfileVal ??= true;
      }
    }

    // SELF-ONLY commerce restriction. Absent on public profiles; parse only
    // when the canonical self projection actually carries the object.
    final restrictionRaw = json['commerce_restriction'];
    final commerceRestriction = restrictionRaw is Map
        ? CommerceRestrictionApiResponse.fromJson(
            Map<String, dynamic>.from(restrictionRaw),
          )
        : null;

    // PUBLIC FLAT PROJECTION (GET /users/:id). Parsed strictly from the flat
    // top-level keys; never from `profile.*`. On the self envelope these keys
    // are absent, so every field below stays at its empty default and the
    // self path is unaffected.
    String? publicBio;
    final rawPublicBio = json['bio'];
    if (rawPublicBio != null) {
      final trimmed = rawPublicBio.toString().trim();
      publicBio = trimmed.isEmpty ? null : trimmed;
    }
    String? publicAvatarUrl;
    final rawPublicAvatar = json['avatar_url'];
    if (rawPublicAvatar != null) {
      final trimmed = rawPublicAvatar.toString().trim();
      publicAvatarUrl = trimmed.isEmpty ? null : trimmed;
    }
    final publicFollowersCount =
        (json['followers_count'] as num?)?.toInt() ?? 0;
    final publicFollowingCount =
        (json['following_count'] as num?)?.toInt() ?? 0;
    SocialMediaApiResponse? publicSocialMedia;
    final rawPublicSocial = json['social_media'];
    if (rawPublicSocial is Map) {
      publicSocialMedia = SocialMediaApiResponse.fromJson(
        Map<String, dynamic>.from(rawPublicSocial),
      );
    }
    // Lifecycle follows ONLY `identity.lifecycle` (public contract). The self
    // envelope carries no `identity` key, so this stays null there and the
    // mapper keeps its default.
    String? publicLifecycle;
    final identityRaw = json['identity'];
    if (identityRaw is Map) {
      final lifecycleRaw = identityRaw['lifecycle'];
      if (lifecycleRaw is String && lifecycleRaw.trim().isNotEmpty) {
        publicLifecycle = lifecycleRaw.trim();
      }
    }

    final parsed = UserApiResponse(
      id: id,
      email: email,
      phoneNumber: json['phone_number']?.toString(),
      username: safeString(
        'username',
      ), // Phase 1: Preserve backend username when present
    // Public responses carry NO account_status: fail closed to `suspended`,
    // matching the raw auth parser (absent → suspended). The self envelope
    // keeps its historical `active` default. This field NEVER drives public
    // visibility — `identity.lifecycle` (parsed above) is the sole authority
    // for public redaction; accountStatus here exists only so a future
    // consumer cannot mistake a missing public value for an active account.
    accountStatus: safeString(
      'account_status',
      defaultValue: json['identity'] is Map ? 'suspended' : 'active',
    ),
      roles: parsedRoles,
      sellerTier: json['seller_tier']?.toString(),
      hasSellerProfile: hasSellerProfileVal,
      sellerSubscriptionStatus: sellerSubStatusVal,
      hasMarketAuthority: hasMarketAuthorityVal,
      // Penalty points
      totalPenaltyPoints: json['total_penalty_points'] as int?,
      activePenaltyPoints: json['active_penalty_points'] as int?,
      // Verification flags
      isPhoneVerified:
          (json['is_phone_verified'] ?? json['phone_verified']) as bool?,
      isEmailVerified:
          (json['is_email_verified'] ?? json['email_verified']) as bool?,
      phoneVerifiedAt: safeDateTime('phone_verified_at'),
      emailVerifiedAt: safeDateTime('email_verified_at'),
      isKycVerified: publicKycVerifiedFromProfileEnvelope(json),
      createdAt: safeDateTime('created_at') ?? DateTime.now(),
      updatedAt: safeDateTime('updated_at') ?? DateTime.now(),
      profile: json['profile'] != null
          ? UserProfileApiResponse.fromJson(json['profile'])
          : null,
      storeName: (() {
        final v = json['store_name'];
        if (v == null) return null;
        final s = v.toString().trim();
        return s.isEmpty ? null : s;
      })(),
      storeImageUrl: (() {
        final v = json['store_image_url'];
        if (v == null) return null;
        final s = v.toString().trim();
        return s.isEmpty ? null : s;
      })(),
      storeImageUpdatedAt: safeDateTime('store_image_updated_at'),
      publicOriginLine: (() {
        final v = json['public_origin_line'];
        if (v == null) return null;
        final s = v.toString().trim();
        return s.isEmpty ? null : s;
      })(),
      publicMapLocation: (() {
        final v = json['public_map_location'];
        if (v is! Map) return null;
        try {
          return MapLocation.fromJson(Map<String, dynamic>.from(v));
        } catch (_) {
          // A malformed shared location is dropped: never a fabricated pin.
          return null;
        }
      })(),
      coverPhotoUrl: (() {
        final v = json['cover_photo_url'];
        if (v == null) return null;
        final s = v.toString().trim();
        return s.isEmpty ? null : s;
      })(),
      commerceRestriction: commerceRestriction,
      publicBio: publicBio,
      publicAvatarUrl: publicAvatarUrl,
      publicFollowersCount: publicFollowersCount,
      publicFollowingCount: publicFollowingCount,
      publicSocialMedia: publicSocialMedia,
      publicLifecycle: publicLifecycle,
    );

    // 🔍 DEBUG: Log parsed values
    LoggerService.instance.debug('UserApiResponse.fromJson - parsed values');
    LoggerService.instance.debug('UserApiResponse: id=${parsed.id}');
    LoggerService.instance.debug('UserApiResponse: email=(redacted)');
    LoggerService.instance.debug(
      'UserApiResponse: isEmailVerified=${parsed.isEmailVerified}',
    );
    LoggerService.instance.debug(
      'UserApiResponse: isPhoneVerified=${parsed.isPhoneVerified}',
    );
    LoggerService.instance.debug(
      'UserApiResponse: emailVerifiedAt=${parsed.emailVerifiedAt}',
    );

    return parsed;
  }

  @override
  List<Object?> get props => [
    id,
    email,
    username,
    accountStatus,
    roles,
    sellerTier,
    totalPenaltyPoints,
    activePenaltyPoints,
    commerceRestriction,
  ];
}

/// Self-only commerce restriction payload (`GET /users/me`).
///
/// `status` is the backend verdict: `active`, `inactive`, or `unknown`.
/// A missing/malformed status is parsed as `unknown` (fail closed) — never as
/// active or inactive. `restrictedUntil` is parsed best-effort; when the
/// backend marks the status unknown it omits the deadline.
class CommerceRestrictionApiResponse extends Equatable {
  final String status;
  final DateTime? restrictedUntil;

  const CommerceRestrictionApiResponse({
    required this.status,
    this.restrictedUntil,
  });

  factory CommerceRestrictionApiResponse.fromJson(Map<String, dynamic> json) {
    final rawStatus = json['status'];
    final status = rawStatus is String && rawStatus.isNotEmpty
        ? rawStatus
        : 'unknown';

    final rawUntil = json['restricted_until'];
    DateTime? restrictedUntil;
    if (rawUntil is String && rawUntil.isNotEmpty) {
      restrictedUntil = DateTime.tryParse(rawUntil);
    }
    return CommerceRestrictionApiResponse(
      status: status,
      restrictedUntil: restrictedUntil,
    );
  }

  @override
  List<Object?> get props => [status, restrictedUntil];
}

/// User profile response from Go backend
class UserProfileApiResponse extends Equatable {
  final String id;
  final String username;
  final String? bio;
  final String? avatarUrl;

  /// Resolved cover photo read URL (backend resolves the persisted storage
  /// key through mediaresolve). Null when the user has no cover.
  final String? coverPhotoUrl;
  final int followersCount;
  final int followingCount;
  final String? gender;
  final String preferredLang;

  /// Raw account-level locale as established on the server, or null when the
  /// server has no preference yet (`preferred_lang` absent or null).
  ///
  /// Unlike [preferredLang] (which defaults to `'id'` for rendering), this
  /// preserves the NULL-vs-`"id"` distinction the B5.1-A initial-sync contract
  /// requires: only a null here authorizes pushing the local preference.
  final String? serverPreferredLang;

  /// CAS revision counter for [serverPreferredLang] (`locale_version`).
  ///
  /// Null means the baseline is UNTRUSTED: the key was absent, explicitly
  /// null, mistyped, or negative — never a silent 0. Only a present
  /// non-negative integer is accepted, so `0` unambiguously means the valid
  /// baseline revision (including for accounts that already have an
  /// established preference; establishment is determined solely by
  /// `preferred_lang` NULL vs non-NULL). Callers must refuse to build a CAS
  /// PATCH from a null version here.
  final int? localeVersion;
  final DateTime? lastActiveAt;
  final SocialMediaApiResponse? socialMedia;

  const UserProfileApiResponse({
    required this.id,
    required this.username,
    this.bio,
    this.avatarUrl,
    this.coverPhotoUrl,
    this.followersCount = 0,
    this.followingCount = 0,
    this.gender,
    required this.preferredLang,
    this.serverPreferredLang,
    this.localeVersion,
    this.lastActiveAt,
    this.socialMedia,
  });

  factory UserProfileApiResponse.fromJson(Map<String, dynamic> json) {
    LoggerService.instance.debug('UserProfileApiResponse.fromJson - parsing');

    // Helper function for safe string parsing
    String? safeString(String key) {
      final value = json[key];
      return value?.toString();
    }

    // Raw nullable locale: preserves the absent/null vs explicit distinction.
    // Only non-empty strings pass through; anything else means "no server
    // preference established". Never defaults — defaulting would erase the
    // NULL signal the initial-sync contract depends on.
    String? rawPreferredLang(Object? value) {
      if (value is String && value.isNotEmpty) return value;
      return null;
    }

    // Raw locale revision: only a present non-negative integer is a
    // trustworthy baseline (0 included). Absent, null, mistyped, fractional,
    // or negative values all mean "no trustworthy version" — never a silent
    // default 0, which would authorize a CAS PATCH against an unknown state.
    int? rawLocaleVersion(Object? value) {
      if (value is int && value >= 0) return value;
      return null;
    }

    return UserProfileApiResponse(
      id: safeString('id') ?? '',
      username: safeString('username') ?? '',
      bio: safeString('bio'),
      avatarUrl: safeString('avatar_url'),
      coverPhotoUrl: safeString('cover_photo_url'),
      followersCount: (json['followers_count'] as num?)?.toInt() ?? 0,
      followingCount: (json['following_count'] as num?)?.toInt() ?? 0,
      gender: safeString('gender'),
      preferredLang: safeString('preferred_lang') ?? 'id',
      serverPreferredLang: rawPreferredLang(json['preferred_lang']),
      localeVersion: rawLocaleVersion(json['locale_version']),
      lastActiveAt: json['last_active_at'] != null
          ? DateTime.parse(json['last_active_at'].toString())
          : null,
      socialMedia: json['social_media'] != null
          ? SocialMediaApiResponse.fromJson(json['social_media'])
          : null,
    );
  }

  @override
  List<Object?> get props => [id, username, followersCount, followingCount];
}

/// Social media handles response. Presence of a value is the visibility
/// authority; absent handles are omitted from the wire.
class SocialMediaApiResponse extends Equatable {
  final String? instagramHandle;
  final String? facebookHandle;
  final String? twitterHandle;
  final String? tiktokHandle;

  const SocialMediaApiResponse({
    this.instagramHandle,
    this.facebookHandle,
    this.twitterHandle,
    this.tiktokHandle,
  });

  factory SocialMediaApiResponse.fromJson(Map<String, dynamic> json) {
    return SocialMediaApiResponse(
      instagramHandle: json['instagram_handle'] as String?,
      facebookHandle: json['facebook_handle'] as String?,
      twitterHandle: json['twitter_handle'] as String?,
      tiktokHandle: json['tiktok_handle'] as String?,
    );
  }

  @override
  List<Object?> get props => [
    instagramHandle,
    facebookHandle,
    twitterHandle,
    tiktokHandle,
  ];
}

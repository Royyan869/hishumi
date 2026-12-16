// Follow API Models for Go Backend Integration
//
// These models match the Go backend DTOs in:
// backend/internal/social/graph/delivery/http/follow_response.go
// (FollowUserCardResponse) served by FollowHandler
// (backend/internal/social/graph/delivery/http/follow_handler.go).
//
// Coverage:
// - Follow status (follow_handler.go GetFollowStatus)
// - Follow list cards (ListFollowers / ListFollowing)
// - Follow stats via public profile counts
// - User search previews (search_handler.go SearchUsers)

import 'package:equatable/equatable.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';

// =============================================================================
// Follow Response DTOs
// =============================================================================

/// Follow statistics response
class FollowStatsApiResponse {
  final String userId;
  final int followersCount;
  final int followingCount;

  const FollowStatsApiResponse({
    required this.userId,
    required this.followersCount,
    required this.followingCount,
  });

  factory FollowStatsApiResponse.fromJson(Map<String, dynamic> json) {
    return FollowStatsApiResponse(
      userId: json['user_id'] as String? ?? json['id'] as String? ?? '',
      followersCount: (json['followers_count'] as num?)?.toInt() ?? 0,
      followingCount: (json['following_count'] as num?)?.toInt() ?? 0,
    );
  }

  @override
  String toString() =>
      'FollowStatsApiResponse(userId: $userId, followers: $followersCount, following: $followingCount)';
}

/// Follow status between two users
class FollowStatusApiResponse {
  final bool isFollowing;
  final bool isFollowedBy;
  final bool isMutual;

  const FollowStatusApiResponse({
    required this.isFollowing,
    required this.isFollowedBy,
    required this.isMutual,
  });

  /// Wire keys are the backend canonical contract from
  /// FollowHandler.GetFollowStatus: `following`, `followed_by`, `mutual`.
  factory FollowStatusApiResponse.fromJson(Map<String, dynamic> json) {
    return FollowStatusApiResponse(
      isFollowing: json['following'] as bool? ?? false,
      isFollowedBy: json['followed_by'] as bool? ?? false,
      isMutual: json['mutual'] as bool? ?? false,
    );
  }

  @override
  String toString() =>
      'FollowStatusApiResponse(isFollowing: $isFollowing, isFollowedBy: $isFollowedBy, isMutual: $isMutual)';
}

// =============================================================================
// S5 — Follow List UserCard DTOs
// Matches backend publiccard.UserCard shape emitted by GET /users/:id/followers
// and GET /users/:id/following after S5 hydration.
// =============================================================================

/// Single lifecycle-aware user card in a follow list response.
/// Maps backend publiccard.UserCard: {id, username, avatar_url, lifecycle}.
class FollowListUserCardDto extends Equatable {
  final String id;
  final String username;
  final String? avatarUrl;
  final int followersCount;
  final int followingCount;

  /// Coarsened public lifecycle: "active" | "unavailable" | "removed".
  /// Null treated as "active" by callers (pre-S5 backend compat).
  final String? lifecycle;

  /// Canonical public KYC indicator (`is_kyc_verified`).
  final bool isKycVerified;

  const FollowListUserCardDto({
    required this.id,
    required this.username,
    this.avatarUrl,
    this.followersCount = 0,
    this.followingCount = 0,
    this.lifecycle,
    this.isKycVerified = false,
  });

  factory FollowListUserCardDto.fromJson(Map<String, dynamic> json) {
    return FollowListUserCardDto(
      id: json['id'] as String,
      username: json['username'] as String? ?? '',
      avatarUrl: json['avatar_url'] as String?,
      followersCount: (json['followers_count'] as num?)?.toInt() ?? 0,
      followingCount: (json['following_count'] as num?)?.toInt() ?? 0,
      lifecycle: json['lifecycle'] as String?,
      isKycVerified: publicKycVerifiedFromUserCard(json),
    );
  }

  @override
  List<Object?> get props => [
    id,
    username,
    avatarUrl,
    followersCount,
    followingCount,
    lifecycle,
    isKycVerified,
  ];
}

/// Response body for GET /users/:id/followers and GET /users/:id/following.
/// Backend emits: {"followers": [...UserCard], "limit": 20, "next_cursor": "…"}
/// or             {"following": [...UserCard], "limit": 20, "next_cursor": null}.
/// next_cursor is an opaque continuation token; null marks the last page.
class FollowListResponseDto extends Equatable {
  final List<FollowListUserCardDto> items;
  final int limit;
  final String? nextCursor;

  const FollowListResponseDto({
    required this.items,
    required this.limit,
    this.nextCursor,
  });

  factory FollowListResponseDto.fromFollowersJson(Map<String, dynamic> json) {
    return FollowListResponseDto(
      items: (json['followers'] as List<dynamic>? ?? [])
          .map((e) => FollowListUserCardDto.fromJson(e as Map<String, dynamic>))
          .toList(),
      limit: json['limit'] as int? ?? 20,
      nextCursor: json['next_cursor'] as String?,
    );
  }

  factory FollowListResponseDto.fromFollowingJson(Map<String, dynamic> json) {
    return FollowListResponseDto(
      items: (json['following'] as List<dynamic>? ?? [])
          .map((e) => FollowListUserCardDto.fromJson(e as Map<String, dynamic>))
          .toList(),
      limit: json['limit'] as int? ?? 20,
      nextCursor: json['next_cursor'] as String?,
    );
  }

  @override
  List<Object?> get props => [items, limit, nextCursor];
}

// =============================================================================
// User Search DTOs
// Matches GET /api/v1/search/users response shape.
// Backend: search_handler.go SearchUsers → userPreviewsToResponse
// Per-user fields: {id, username, avatar_url} only.
// Lifecycle defaults to 'active' (SQL: account_status='active' AND deleted_at IS NULL).
// =============================================================================

/// Single user preview from GET /api/v1/search/users.
class UserSearchPreviewDto extends Equatable {
  final String id;
  final String username;
  final String? avatarUrl;

  /// Whether the authenticated viewer already follows this user.
  /// Backend populates this from user_follows; defaults false when absent.
  final bool isFollowedByCurrentUser;

  /// Canonical public KYC indicator (`is_kyc_verified`).
  final bool isKycVerified;

  const UserSearchPreviewDto({
    required this.id,
    required this.username,
    this.avatarUrl,
    this.isFollowedByCurrentUser = false,
    this.isKycVerified = false,
  });

  factory UserSearchPreviewDto.fromJson(Map<String, dynamic> json) {
    return UserSearchPreviewDto(
      id: json['id'] as String,
      username: json['username'] as String? ?? '',
      avatarUrl: json['avatar_url'] as String?,
      isFollowedByCurrentUser:
          json['is_followed_by_current_user'] as bool? ?? false,
      isKycVerified: publicKycVerifiedFromUserCard(json),
    );
  }

  @override
  List<Object?> get props => [
    id,
    username,
    avatarUrl,
    isFollowedByCurrentUser,
    isKycVerified,
  ];
}

/// Response envelope for GET /api/v1/search/users.
/// Backend emits: {"query": "...", "users": [...], "total": 5, "limit": 20, "offset": 0}
class UserSearchResponseDto {
  final String query;
  final List<UserSearchPreviewDto> users;
  final int total;
  final int limit;
  final int offset;

  const UserSearchResponseDto({
    required this.query,
    required this.users,
    required this.total,
    required this.limit,
    required this.offset,
  });

  factory UserSearchResponseDto.fromJson(Map<String, dynamic> json) {
    return UserSearchResponseDto(
      query: json['query'] as String? ?? '',
      users: (json['users'] as List<dynamic>? ?? [])
          .map((e) => UserSearchPreviewDto.fromJson(e as Map<String, dynamic>))
          .toList(),
      total: (json['total'] as num?)?.toInt() ?? 0,
      limit: (json['limit'] as num?)?.toInt() ?? 20,
      offset: (json['offset'] as num?)?.toInt() ?? 0,
    );
  }
}

import 'package:equatable/equatable.dart';

/// User Profile untuk follow system — canonical user identity is username only.
class FollowableUser extends Equatable {
  final String id;
  final String username;
  final String? avatar;
  final String? bio;
  final UserType userType;
  final int followersCount;
  final int followingCount;
  final bool isFollowedByCurrentUser;
  final bool isFollowingCurrentUser;
  final DateTime? lastActiveAt;

  /// S5 — Coarsened public lifecycle from backend: "active" | "unavailable" | "removed".
  final String lifecycle;

  /// Canonical public KYC indicator (`is_kyc_verified`). Missing → false.
  final bool isKycVerified;

  const FollowableUser({
    required this.id,
    required this.username,
    this.avatar,
    this.bio,
    required this.userType,
    this.followersCount = 0,
    this.followingCount = 0,
    this.isFollowedByCurrentUser = false,
    this.isFollowingCurrentUser = false,
    this.lastActiveAt,
    this.lifecycle = 'active',
    this.isKycVerified = false,
  });

  bool get isDegraded => lifecycle != 'active';

  @override
  List<Object?> get props => [
    id,
    username,
    avatar,
    bio,
    userType,
    followersCount,
    followingCount,
    isFollowedByCurrentUser,
    isFollowingCurrentUser,
    lastActiveAt,
    lifecycle,
    isKycVerified,
  ];

  FollowableUser copyWith({
    String? id,
    String? username,
    String? avatar,
    String? bio,
    UserType? userType,
    int? followersCount,
    int? followingCount,
    bool? isFollowedByCurrentUser,
    bool? isFollowingCurrentUser,
    DateTime? lastActiveAt,
    String? lifecycle,
    bool? isKycVerified,
  }) {
    return FollowableUser(
      id: id ?? this.id,
      username: username ?? this.username,
      avatar: avatar ?? this.avatar,
      bio: bio ?? this.bio,
      userType: userType ?? this.userType,
      followersCount: followersCount ?? this.followersCount,
      followingCount: followingCount ?? this.followingCount,
      isFollowedByCurrentUser:
          isFollowedByCurrentUser ?? this.isFollowedByCurrentUser,
      isFollowingCurrentUser:
          isFollowingCurrentUser ?? this.isFollowingCurrentUser,
      lastActiveAt: lastActiveAt ?? this.lastActiveAt,
      lifecycle: lifecycle ?? this.lifecycle,
      isKycVerified: isKycVerified ?? this.isKycVerified,
    );
  }
}

/// One page of a followers/following list.
///
/// [nextCursor] is the opaque cursor echoed back to the API for the next
/// page; null means the last page has been reached. The cursor must be
/// treated as a pass-through token — never parsed or reconstructed.
class FollowListPage extends Equatable {
  final List<FollowableUser> items;
  final String? nextCursor;

  const FollowListPage({required this.items, this.nextCursor});

  const FollowListPage.empty() : items = const [], nextCursor = null;

  @override
  List<Object?> get props => [items, nextCursor];
}

/// Follow Statistics
class FollowStats extends Equatable {
  final String userId;
  final int followersCount;
  final int followingCount;
  final int mutualFollowsCount; // Mutual follows dengan current user
  final List<FollowableUser> topFollowers; // Top followers
  final List<FollowableUser> suggestedUsers; // Users to follow
  final DateTime lastUpdated;

  const FollowStats({
    required this.userId,
    required this.followersCount,
    required this.followingCount,
    this.mutualFollowsCount = 0,
    this.topFollowers = const [],
    this.suggestedUsers = const [],
    required this.lastUpdated,
  });

  @override
  List<Object?> get props => [
    userId,
    followersCount,
    followingCount,
    mutualFollowsCount,
    topFollowers,
    suggestedUsers,
    lastUpdated,
  ];
}

/// User Type untuk kategorisasi
enum UserType { buyer, seller, breeder, enthusiast, judge }

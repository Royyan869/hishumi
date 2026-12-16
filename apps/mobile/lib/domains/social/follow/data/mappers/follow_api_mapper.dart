import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';
import 'package:hishumi/domains/social/follow/data/dto/follow_api_models.dart';

/// Mapper for Follow API models to domain entities
class FollowApiMapper {
  // ===========================================
  // S5 — FOLLOW LIST CARD MAPPINGS
  // ===========================================

  /// Convert a lifecycle-aware FollowListUserCardDto (from backend publiccard)
  /// to a FollowableUser domain entity.
  static FollowableUser fromFollowListCard(FollowListUserCardDto card) {
    final resolvedUsername = card.username.trim();
    return FollowableUser(
      id: card.id,
      username: resolvedUsername,
      avatar: card.avatarUrl,
      userType: UserType.buyer,
      lifecycle: card.lifecycle ?? 'active',
      isKycVerified: card.isKycVerified,
      followersCount: card.followersCount,
      followingCount: card.followingCount,
      isFollowedByCurrentUser: false,
      isFollowingCurrentUser: false,
    );
  }

  /// Convert list of FollowListUserCardDto to list of FollowableUser.
  static List<FollowableUser> fromFollowListCards(
    List<FollowListUserCardDto> cards,
  ) {
    return cards.map(fromFollowListCard).toList();
  }

  // ===========================================
  // USER SEARCH MAPPINGS
  // ===========================================

  /// Convert a UserSearchPreviewDto (from GET /api/v1/search/users) to FollowableUser.
  ///
  /// lifecycle defaults to 'active': the backend SQL already filters
  /// account_status='active' AND deleted_at IS NULL so all results are active.
  /// isFollowedByCurrentUser defaults to false (not provided; caller fetches
  /// follow state via a separate request if needed).
  static FollowableUser fromUserSearchPreview(UserSearchPreviewDto preview) {
    final resolvedUsername = preview.username.trim();
    return FollowableUser(
      id: preview.id,
      username: resolvedUsername,
      avatar: preview.avatarUrl,
      userType: UserType.buyer,
      lifecycle: 'active',
      isKycVerified: preview.isKycVerified,
      followersCount: 0,
      followingCount: 0,
      isFollowedByCurrentUser: preview.isFollowedByCurrentUser,
      isFollowingCurrentUser: false,
    );
  }

  /// Convert list of UserSearchPreviewDto to list of FollowableUser.
  static List<FollowableUser> fromUserSearchPreviews(
    List<UserSearchPreviewDto> previews,
  ) {
    return previews.map(fromUserSearchPreview).toList();
  }
}

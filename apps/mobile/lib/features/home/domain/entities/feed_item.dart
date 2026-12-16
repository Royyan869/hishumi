/// Feed item entity for home feed display
///
/// PROJECTION LAYER ONLY: This is a UI projection entity, NOT domain truth.
/// Source of truth is the canonical Post entity from Post domain.
///
/// R3.1: Created to replace missing shared FeedItem entity
/// This entity represents a single item in the user's home feed
///
/// CONTRACT:
/// - Only universal social content appears in home feed
/// - Commerce types (auction) are filtered by backend
/// - Engagement counts and per-viewer Like state are provided by backend
///
/// MEDIA INTEGRATION: Uses canonical MediaEntity from Post domain
/// Feed projection may have simplified media - resolve full Post for complete media data
library;

import 'package:hishumi/domains/social/post/domain/entities/post.dart'; // For MediaEntity
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Feed item types
enum FeedItemType {
  /// Universal social content item
  content,

  /// P3A — Promoted forSale injected by backend feed promotion injector.
  promotedForSale,

  /// P3A — Promoted auction injected by backend feed promotion injector.
  promotedAuction,

  /// P3A — Promoted external product injected by backend feed promotion injector.
  promotedExternal,
}

/// R3.1: Feed item type vocabulary.

/// Feed item entity
///
/// PROJECTION LAYER: UI view of Post entity for feed display.
/// This is NOT the source of truth - always resolve canonical Post for business logic.
///
/// Represents a single content item in the user's home feed.
/// Used across home and profile features for consistent feed display.
///
/// MEDIA INTEGRATION: Uses `List<MediaEntity>` instead of `List<String>` mediaUrls
/// Source of truth: canonical Post.media from content_media table
class FeedItem {
  final String id;
  final String content;
  final String authorId;
  final String? authorUsername;
  final String? authorAvatarUrl;
  final String? visibility;
  final FeedItemType type;
  final DateTime createdAt;

  /// MEDIA INTEGRATION: Media from canonical Post.media
  /// Contract: Sourced from content_media table via backend Feed API
  final List<MediaEntity> media;

  /// Canonical Post Mention occurrences. Every occurrence is preserved,
  /// including repeated mentions of the same user. Independent from Tag People.
  final List<MentionOccurrence> mentions;

  /// Independent Tag People preview (max 3) and full total count.
  /// Never derived from Mention.
  final List<TaggedUser> taggedUsersPreview;
  final int taggedUsersCount;

  /// Canonical per-viewer Like state from the Post feed projection.
  /// Backend owns the relationship; this projection only carries it to UI.
  final bool isLiked;

  /// Canonical Post engagement counts (same value object as the Post entity).
  final PostEngagement engagement;

  final Map<String, dynamic> additionalData;

  /// Canonical governance lifecycle. Defaults to active for null/unknown
  /// wire values so legacy payloads keep rendering today's behavior.
  final ContentLifecycle lifecycle;

  /// E2.1 — Canonical governance lifecycle for the AUTHOR identity
  /// (PublicCard.UserCard.Lifecycle). Independent of [lifecycle]; the
  /// author may be unavailable/removed while the content itself is still
  /// active. Defaults to active for null / unknown / missing wire values
  /// so legacy payloads keep rendering today's behavior.
  ///
  /// Active feed surface only — non-feed surfaces (chat, comments,
  /// notifications, profile, search) still receive null and degrade to
  /// active per the same fallback.
  final ContentLifecycle authorLifecycle;

  /// Canonical PUBLIC KYC indicator for the author, sourced from the feed
  /// `author.is_kyc_verified` / `card.author.is_kyc_verified` wire value.
  final bool authorIsKycVerified;

  /// FIX-3 — Canonical governance lifecycle for the ORIGINAL AUTHOR of a
  /// repost. Sourced from `original_author_lifecycle` on the feed wire.
  /// Only meaningful when [isRepost] is true. Defaults to active for null /
  /// unknown / missing wire values (legacy reposts degrade safely to current
  /// behavior). When degraded, attribution display shows a placeholder.
  final ContentLifecycle originalAuthorLifecycle;

  const FeedItem({
    required this.id,
    required this.content,
    required this.authorId,
    this.authorUsername,
    this.authorAvatarUrl,
    this.visibility,
    required this.type,
    required this.createdAt,
    this.media = const [],
    this.mentions = const [],
    this.taggedUsersPreview = const [],
    this.taggedUsersCount = 0,
    this.isLiked = false,
    this.engagement = const PostEngagement(),
    this.additionalData = const {},
    this.lifecycle = ContentLifecycle.active,
    this.authorLifecycle = ContentLifecycle.active,
    this.authorIsKycVerified = false,
    this.originalAuthorLifecycle = ContentLifecycle.active,
  });

  /// Check if this is a repost
  bool get isRepost => additionalData['isRepost'] as bool? ?? false;

  /// Get original author ID for reposts
  String? get originalAuthorId => additionalData['originalAuthorId'] as String?;

  /// Check if item has media
  bool get hasMedia => media.isNotEmpty;

  /// Create a copy with modified fields
  FeedItem copyWith({
    String? id,
    String? content,
    String? authorId,
    String? authorUsername,
    String? authorAvatarUrl,
    String? visibility,
    FeedItemType? type,
    DateTime? createdAt,
    List<MediaEntity>? media,
    List<MentionOccurrence>? mentions,
    List<TaggedUser>? taggedUsersPreview,
    int? taggedUsersCount,
    bool? isLiked,
    PostEngagement? engagement,
    Map<String, dynamic>? additionalData,
    ContentLifecycle? lifecycle,
    ContentLifecycle? authorLifecycle,
    bool? authorIsKycVerified,
    ContentLifecycle? originalAuthorLifecycle,
  }) {
    return FeedItem(
      id: id ?? this.id,
      content: content ?? this.content,
      authorId: authorId ?? this.authorId,
      authorUsername: authorUsername ?? this.authorUsername,
      authorAvatarUrl: authorAvatarUrl ?? this.authorAvatarUrl,
      visibility: visibility ?? this.visibility,
      type: type ?? this.type,
      createdAt: createdAt ?? this.createdAt,
      media: media ?? this.media,
      mentions: mentions ?? this.mentions,
      taggedUsersPreview: taggedUsersPreview ?? this.taggedUsersPreview,
      taggedUsersCount: taggedUsersCount ?? this.taggedUsersCount,
      isLiked: isLiked ?? this.isLiked,
      engagement: engagement ?? this.engagement,
      additionalData: additionalData ?? this.additionalData,
      lifecycle: lifecycle ?? this.lifecycle,
      authorLifecycle: authorLifecycle ?? this.authorLifecycle,
      authorIsKycVerified: authorIsKycVerified ?? this.authorIsKycVerified,
      originalAuthorLifecycle:
          originalAuthorLifecycle ?? this.originalAuthorLifecycle,
    );
  }

  @override
  bool operator ==(Object other) {
    if (identical(this, other)) return true;
    return other is FeedItem && other.id == id;
  }

  @override
  int get hashCode => id.hashCode;

  @override
  String toString() {
    return 'FeedItem(id: $id, type: $type, authorId: $authorId, createdAt: $createdAt, mediaCount: ${media.length})';
  }
}

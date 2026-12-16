/// Canonical public base URL for every externally shared HiShumi link
/// (profile, content, for-sale, auction). Single authority: the Owner
/// decision H.4.6-B/C fixes this to https://hishumi.com — Firebase
/// `*.web.app` hostnames must never be used as permanent share domains.
const String kPublicBaseUrl = 'https://hishumi.com';

/// Entity representing content that can be shared externally
/// Domain entity - pure, no Flutter dependencies
///
/// This is for generating share links, rich previews, and external sharing
/// (e.g., to WhatsApp, Telegram). NOT for internal entity references.
class ShareTarget {
  final String id;
  final ExternalShareType type;
  final String title;
  final String description;
  final String? imageUrl;
  final String? _publicShareUrl;
  final Map<String, dynamic> metadata;

  /// Visibility of the ORIGINAL Post this target points at, using the canonical
  /// wire vocabulary (`public` / `followers_only` / `private`).
  ///
  /// Single source of truth for the Public-only repost rule. Set ONLY for
  /// Post targets; For Sale, Auction and Profile targets leave it null because
  /// that rule does not apply to them. A null Post value means "not available"
  /// and Share to Post fails closed. This is a carrier of the value already
  /// owned by the Post projection — never a second authority.
  final String? originalVisibility;

  const ShareTarget({
    required this.id,
    required this.type,
    required this.title,
    required this.description,
    this.imageUrl,
    String? publicShareUrl,
    this.originalVisibility,
    this.metadata = const {},
  }) : _publicShareUrl = publicShareUrl;

  /// Generate public share URL for external sharing.
  String generatePublicShareUrl([String? baseUrl]) {
    final base = baseUrl ?? kPublicBaseUrl;
    switch (type) {
      case ExternalShareType.post:
        return '$base/post/$id';
      case ExternalShareType.forSale:
        return '$base/for-sale/$id';
      case ExternalShareType.auction:
        return '$base/auction/$id';
      case ExternalShareType.profile:
        return '$base/profile/$id';
    }
  }

  /// Public URL used in native share, copy-link, and QR flows.
  String get publicShareUrl => _publicShareUrl ?? generatePublicShareUrl();

  /// Copy with modified fields
  ShareTarget copyWith({
    String? id,
    ExternalShareType? type,
    String? title,
    String? description,
    String? imageUrl,
    String? publicShareUrl,
    String? originalVisibility,
    Map<String, dynamic>? metadata,
  }) {
    return ShareTarget(
      id: id ?? this.id,
      type: type ?? this.type,
      title: title ?? this.title,
      description: description ?? this.description,
      imageUrl: imageUrl ?? this.imageUrl,
      publicShareUrl: publicShareUrl ?? _publicShareUrl,
      originalVisibility: originalVisibility ?? this.originalVisibility,
      metadata: metadata ?? this.metadata,
    );
  }

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ShareTarget &&
          runtimeType == other.runtimeType &&
          id == other.id &&
          type == other.type;

  @override
  int get hashCode => id.hashCode ^ type.hashCode;
}

/// Types of content that can be shared externally
/// Used for generating share links and rich previews
enum ExternalShareType { post, forSale, auction, profile }

/// Extension for ExternalShareType helpers
extension ExternalShareTypeExtension on ExternalShareType {
  /// Canonical chat wire-type for [ChatResourceOccurrenceResourceType.fromWire].
  /// Maps every [ExternalShareType] to the chat resource wire vocabulary
  /// (profile/post/for_sale/auction).
  String get wireTargetType {
    switch (this) {
      case ExternalShareType.post:
        return 'post';
      case ExternalShareType.forSale:
        return 'for_sale';
      case ExternalShareType.auction:
        return 'auction';
      case ExternalShareType.profile:
        return 'profile';
    }
  }

  String get collectionName {
    switch (this) {
      case ExternalShareType.post:
        return 'posts'; // Unified Post collection
      case ExternalShareType.forSale:
        return 'forSales';
      case ExternalShareType.auction:
        return 'auctions';
      case ExternalShareType.profile:
        return 'users';
    }
  }
}

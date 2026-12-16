/// Represents where content can be shared to
/// Domain entity - pure, minimal Flutter dependencies (only IconData for UI)
/// Display copy lives in the presentation resolver, never in this entity.
class ShareDestination {
  final ShareDestinationType type;
  final String iconName; // Icon name instead of IconData to keep domain pure
  final String? colorHex; // Color as hex string instead of Color
  final bool isInternal; // Internal (HISHUMI) vs External (WhatsApp, etc)

  const ShareDestination({
    required this.type,
    required this.iconName,
    this.colorHex,
    this.isInternal = false,
  });

  // Predefined destinations
  static const whatsapp = ShareDestination(
    type: ShareDestinationType.whatsapp,
    iconName: 'chat',
    colorHex: '#25D366',
  );

  static const instagram = ShareDestination(
    type: ShareDestinationType.instagram,
    iconName: 'camera_alt',
    colorHex: '#E4405F',
  );

  static const telegram = ShareDestination(
    type: ShareDestinationType.telegram,
    iconName: 'send',
    colorHex: '#0088CC',
  );

  static const copyLink = ShareDestination(
    type: ShareDestinationType.copyLink,
    iconName: 'link',
  );

  static const email = ShareDestination(
    type: ShareDestinationType.email,
    iconName: 'email',
  );

  static const shareToFeed = ShareDestination(
    type: ShareDestinationType.shareToFeed,
    iconName: 'home',
    isInternal: true,
  );

  /// Send to Chat - shares the object as a chat message carrying a
  /// canonical `share_to_chat` resource occurrence (identity only).
  static const sendToChat = ShareDestination(
    type: ShareDestinationType.sendToChat,
    iconName: 'message',
    colorHex: '#075E54',
    isInternal: true,
  );

  static const more = ShareDestination(
    type: ShareDestinationType.more,
    iconName: 'more_horiz',
  );

  /// Get all external destinations
  static List<ShareDestination> get externalDestinations => [
    whatsapp,
    instagram,
    telegram,
    copyLink,
    email,
    more,
  ];

  /// Get all internal destinations
  static List<ShareDestination> get internalDestinations => [
    shareToFeed,
    sendToChat,
  ];

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ShareDestination &&
          runtimeType == other.runtimeType &&
          type == other.type;

  @override
  int get hashCode => type.hashCode;
}

/// Types of share destinations
enum ShareDestinationType {
  whatsapp,
  instagram,
  telegram,
  copyLink,
  email,
  shareToFeed,
  sendToChat,
  more, // System share dialog
}

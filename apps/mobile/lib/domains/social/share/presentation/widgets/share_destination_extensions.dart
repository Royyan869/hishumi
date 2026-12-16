import 'package:flutter/material.dart';
import 'package:hishumi/generated/app_localizations.dart';
import '../../domain/entities/share_destination.dart';

/// Extension to convert ShareDestination to IconData
extension ShareDestinationIconExtension on ShareDestination {
  IconData get iconData {
    switch (iconName) {
      case 'chat':
        return Icons.chat;
      case 'camera_alt':
        return Icons.camera_alt;
      case 'send':
        return Icons.send;
      case 'link':
        return Icons.link;
      case 'email':
        return Icons.email;
      case 'home':
        return Icons.home;
      case 'message':
        return Icons.message;
      case 'bookmark':
        return Icons.bookmark;
      case 'more_horiz':
        return Icons.more_horiz;
      case 'repeat':
        return Icons.repeat;
      case 'gavel':
        return Icons.gavel;
      case 'article':
        return Icons.article;
      case 'shopping_bag':
        return Icons.shopping_bag;
      case 'help_outline':
        return Icons.help_outline;
      case 'person':
        return Icons.person;
      case 'emoji_events':
        return Icons.emoji_events;
      default:
        return Icons.share;
    }
  }

  /// Localized destination label. The domain entity never stores copy.
  String label(AppLocalizations l10n) {
    switch (type) {
      case ShareDestinationType.whatsapp:
        return l10n.shareDestinationWhatsapp;
      case ShareDestinationType.instagram:
        return l10n.shareDestinationInstagramStory;
      case ShareDestinationType.telegram:
        return l10n.shareDestinationTelegram;
      case ShareDestinationType.copyLink:
        return l10n.shareDestinationCopyLink;
      case ShareDestinationType.email:
        return l10n.shareDestinationEmail;
      case ShareDestinationType.shareToFeed:
        return l10n.shareDestinationShareToFeed;
      case ShareDestinationType.sendToChat:
        return l10n.shareDestinationSendToChat;
      case ShareDestinationType.more:
        return l10n.shareDestinationMore;
    }
  }

  /// Get color from hex string
  Color? get color {
    if (colorHex == null) return null;
    try {
      final colorValue = int.parse(colorHex!.replaceFirst('#', '0xFF'));
      return Color(colorValue);
    } catch (_) {
      return null;
    }
  }
}

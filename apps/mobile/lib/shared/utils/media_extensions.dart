/// Extension methods for MediaEntity list
/// Provides convenient accessors for working with media entities
library;

import 'package:hishumi/domains/social/post/domain/entities/post.dart';

/// Extension on `List<MediaEntity>` for convenient URL extraction
extension MediaEntityListExtensions on List<MediaEntity> {
  /// Check if media list has any items
  bool get isNotEmptyUrls => isNotEmpty;

  /// THE preview authority — client mirror of the backend's
  /// `ResolveReadableCardThumbnailURL`, ONE rule for every preview surface
  /// (card, gallery thumbnails, embedded references):
  ///
  /// - first IMAGE → its proven display derivative when one exists
  ///   (persisted thumbnail wins, written only after a worker proved the
  ///   derivative exists), else the original read URL — an image never fails
  ///   to render merely because a derivative is absent;
  /// - else the first VIDEO → its display derivative (poster), only when the
  ///   worker proved one exists, never the raw video file;
  /// - else null → placeholder.
  ///
  /// A stale derivative can never shadow an image's original: when the
  /// persisted value is missing the original is the fallback by law.
  MediaEntity? get previewMedia {
    for (final m in this) {
      if (m.type == MediaType.image) return m;
    }
    return isNotEmpty ? first : null;
  }

  /// The URL the preview surfaces render for [previewMedia], or null when
  /// none exists (placeholder).
  String? get previewImageUrl {
    final picked = previewMedia;
    if (picked == null) return null;
    final thumb = picked.thumbnailUrl?.trim();
    if (thumb != null && thumb.isNotEmpty) return thumb;
    if (picked.type == MediaType.image) {
      final original = picked.originalUrl.trim();
      return original.isEmpty ? null : original;
    }
    return null;
  }
}

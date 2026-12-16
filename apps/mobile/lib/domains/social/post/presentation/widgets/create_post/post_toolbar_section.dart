import 'dart:io';
import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_toolbar_widget.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_event_handlers.dart';

/// Widget for post creation toolbar with keyboard-aware padding
class PostToolbarSection extends StatelessWidget {
  final List<SelectedPostMedia> selectedMedia;
  final int taggedPeopleCount;
  final bool hasLocation;

  /// Receives picked files in picker order — caller appends without
  /// rebucketing image/video.
  final Function(List<File> files) onMediaAdded;
  final VoidCallback onTagPeople;
  final VoidCallback onAddLocation;

  const PostToolbarSection({
    super.key,
    required this.selectedMedia,
    required this.taggedPeopleCount,
    required this.hasLocation,
    required this.onMediaAdded,
    required this.onTagPeople,
    required this.onAddLocation,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      decoration: BoxDecoration(
        color: scheme.surface,
        border: Border(top: BorderSide(color: scheme.outlineVariant, width: 1)),
      ),
      padding: EdgeInsets.only(
        bottom: MediaQuery.of(context).viewInsets.bottom > AppMetrics.p0
            ? AppMetrics.p0
            : MediaQuery.of(context).padding.bottom,
      ),
      child: PostToolbarWidget(
        onGalleryTap: () => _handleGalleryTap(context),
        onCameraTap: () => _handleCameraTap(context),
        onTagPeopleTap: onTagPeople,
        onLocationTap: onAddLocation,
        taggedPeopleCount: taggedPeopleCount,
        hasLocation: hasLocation,
      ),
    );
  }

  MediaCounts get _currentCounts => MediaCounts(
    images: selectedMedia.where((m) => !m.isVideo).length,
    videos: selectedMedia.where((m) => m.isVideo).length,
  );

  Future<void> _handleGalleryTap(BuildContext context) async {
    final media = await PostEventHandlers.handleGalleryPick(
      context: context,
      current: _currentCounts,
    );
    if (media.isNotEmpty) {
      onMediaAdded(media);
    }
  }

  Future<void> _handleCameraTap(BuildContext context) async {
    final media = await PostEventHandlers.handleCamera(
      context: context,
      current: _currentCounts,
    );
    if (media.isNotEmpty) {
      onMediaAdded(media);
    }
  }
}

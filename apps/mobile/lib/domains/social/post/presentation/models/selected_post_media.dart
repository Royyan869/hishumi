import 'dart:io';

/// One selected media item on Create Post — canonical ordered selection.
///
/// Owner law (Task 14): image and video share ONE ordered list. The list
/// order is the visual strip order AND the final published media order
/// (backend stores `position` from request index; it does not rebucket).
/// [id] is a stable identity for ReorderableListView keys — never the list
/// index.
class SelectedPostMedia {
  const SelectedPostMedia({
    required this.id,
    required this.file,
    required this.isVideo,
  });

  /// Stable identity for the lifetime of this selection (not an index).
  final String id;

  final File file;

  /// True when the pick was a video (extension / videos/ path via orchestrator).
  final bool isVideo;
}

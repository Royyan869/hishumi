/// The TWO kinds of media the product renders. There is no third kind: a
/// caption-less post/comment/message is still a `MediaKind.image` or
/// `MediaKind.video`; "media only" is a content shape, not a media type.
enum MediaKind { image, video }

/// Display-derivative lifecycle, the ONE status vocabulary for every surface.
///
/// - `ready`      — a valid display URL exists (image: medium or original;
///                  video: verified poster).
/// - `processing` — no derivative yet. An image still has a valid display (its
///                  original); a video renders its play mat.
/// - `failed`     — the display genuinely failed; the tile renders an error.
///
/// The read path never predicts a derivative URL, so this status is the only
/// thing a renderer needs in order to choose the right visual.
enum MediaProcessingStatus {
  processing,
  ready,
  failed;

  static MediaProcessingStatus fromWire(String? value) {
    switch (value?.trim().toLowerCase()) {
      case 'ready':
        return ready;
      case 'failed':
        return failed;
      default:
        return processing;
    }
  }
}

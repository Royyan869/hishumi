/// IDENTITY CAPTURE GEOMETRY — the ONE authority for KYC photo framing.
///
/// A KTP is a landscape document (85.6 mm x 53.98 mm); a selfie is a portrait
/// face frame (3/4 with a bounded width). The two must never share one aspect.
///
/// The upload frames, the KTP camera guide and the selfie camera guide all read
/// these constants; width and height are always derived from [aspectRatio],
/// never from a fixed extent.
library;

import 'package:flutter/foundation.dart';

/// The two capture surfaces of identity verification.
enum IdentityCaptureKind { ktp, selfie }

/// Frame geometry for one capture kind.
///
/// [aspectRatio] is the ONLY size authority for the frame: width and height are
/// derived from it, never from a fixed extent. [maxWidth] bounds the frame when
/// the kind is intentionally narrower than the content column.
@immutable
class IdentityCaptureSpec {
  const IdentityCaptureSpec({required this.aspectRatio, this.maxWidth});

  final double aspectRatio;
  final double? maxWidth;

  /// e-KTP landscape ratio (85.6 mm x 53.98 mm).
  static const IdentityCaptureSpec ktp = IdentityCaptureSpec(
    aspectRatio: 85.6 / 53.98,
  );

  /// Selfie/face portrait ratio with the bounded width the face guide declared.
  static const IdentityCaptureSpec selfie = IdentityCaptureSpec(
    aspectRatio: 3 / 4,
    maxWidth: 320,
  );

  static IdentityCaptureSpec of(IdentityCaptureKind kind) => switch (kind) {
    IdentityCaptureKind.ktp => ktp,
    IdentityCaptureKind.selfie => selfie,
  };
}

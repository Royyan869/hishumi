import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// Canonical Verified badge visual for a public user identity.
///
/// The same glyph/size/colour the own-profile header uses for the canonical
/// global KYC status. Callers MUST gate rendering on the canonical public
/// `is_kyc_verified` boolean; this widget performs no lookup and has no
/// legacy fallback.
class VerifiedBadge extends StatelessWidget {
  final double? size;

  const VerifiedBadge({super.key, this.size});

  @override
  Widget build(BuildContext context) {
    return Icon(
      Icons.verified,
      size: size ?? AppIconSize.inlineGlyph,
      color: context.statusColors.info,
    );
  }
}

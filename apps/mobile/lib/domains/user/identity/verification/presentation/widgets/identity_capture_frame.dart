/// THE identity-capture frame (KTP + selfie upload tiles).
///
/// One widget renders both the empty placeholder and the captured thumbnail so
/// the two states can never drift apart in size, radius, border or centring.
/// Geometry comes from [IdentityCaptureSpec] — the same constants the camera
/// guides read — so the frame a seller taps always matches the guide they aim
/// through.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:hishumi/core/media/identity_capture_spec.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

class IdentityCaptureFrame extends StatelessWidget {
  const IdentityCaptureFrame({
    super.key,
    required this.kind,
    required this.icon,
    required this.title,
    required this.hint,
    required this.onTap,
    this.image,
    this.onClear,
  });

  final IdentityCaptureKind kind;
  final IconData icon;
  final String title;
  final String hint;
  final VoidCallback onTap;
  final File? image;
  final VoidCallback? onClear;

  /// Test handle for the framed box itself (its size IS the capture ratio).
  static ValueKey<String> frameKey(IdentityCaptureKind kind) =>
      ValueKey('identity-capture-frame-${kind.name}');

  /// Test handle for the empty placeholder inside the frame.
  static ValueKey<String> placeholderKey(IdentityCaptureKind kind) =>
      ValueKey('identity-capture-placeholder-${kind.name}');

  @override
  Widget build(BuildContext context) {
    final IdentityCaptureSpec spec = IdentityCaptureSpec.of(kind);
    final ColorScheme scheme = Theme.of(context).colorScheme;

    final Widget tapTarget = InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(AppShape.r12),
      child: AspectRatio(
        key: frameKey(kind),
        aspectRatio: spec.aspectRatio,
        child: Container(
          clipBehavior: Clip.antiAlias,
          decoration: BoxDecoration(
            color: scheme.surfaceContainer,
            borderRadius: BorderRadius.circular(AppShape.r12),
            border: Border.all(
              color: scheme.outlineVariant,
              width: image != null ? 2 : 1,
            ),
          ),
          child: image != null
              ? Stack(
                  fit: StackFit.expand,
                  children: [
                    // Display-only fit. The uploaded bytes are the FULL camera
                    // frame (guide-only capture, no crop), so the thumbnail
                    // must not hide any of it.
                    Image.file(image!, fit: BoxFit.contain),
                    Positioned(
                      top: 8,
                      right: 8,
                      child: IconButton(
                        onPressed: onClear,
                        icon: Icon(
                          Icons.close,
                          color: scheme.onPrimary,
                          semanticLabel: context.l10n.delete,
                        ),
                        style: IconButton.styleFrom(
                          backgroundColor: scheme.scrim.withValues(alpha: 0.54),
                        ),
                      ),
                    ),
                  ],
                )
              : Column(
                  key: placeholderKey(kind),
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    Icon(
                      icon,
                      size: AppIconSize.display,
                      color: scheme.onSurfaceVariant,
                    ),
                    const SizedBox(height: 12),
                    Text(
                      title,
                      style: TextStyle(color: scheme.onSurfaceVariant),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      hint,
                      style: context.typeRoles.labelMicro.copyWith(
                        color: scheme.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
        ),
      ),
    );

    // A bounded kind (selfie) keeps its declared width and sits centred in the
    // content column; an unbounded kind (KTP) fills the available width.
    return spec.maxWidth == null
        ? tapTarget
        : Center(
            child: ConstrainedBox(
              constraints: BoxConstraints(maxWidth: spec.maxWidth!),
              child: tapTarget,
            ),
          );
  }
}

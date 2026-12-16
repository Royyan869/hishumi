import 'package:flutter/material.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

/// Canonical cover state for the Profile header.
///
/// The "no URL" states are deliberately distinct:
/// - [loading]   — cover existence has not been established yet.
/// - [missing]   — the backend confirmed there is no uploaded cover.
/// - [redacted]  — the viewed identity is degraded and the backend suppressed
///                 all media. This is NOT a confirmed absence of a cover; the
///                 cover is unavailable to the public projection.
/// - [error]     — the profile read failed; this is NOT a confirmed miss.
///
/// Only [missing] and [redacted] may render the official default cover. The
/// default is the established public placeholder for an unavailable cover,
/// while [missing] is the only confirmed-absence condition.
enum ProfileCoverState { loading, missing, redacted, present, error }

/// Cover photo section untuk Profile V2
///
/// Features:
/// - State-driven cover rendering: loading, missing, redacted, present, error
/// - Gradient fade to background di bottom (transparent effect)
/// - Edit button telah dipindahkan ke AppBar
class ProfileCover extends StatelessWidget {
  /// The backend-resolved uploaded cover URL. Required only for
  /// [ProfileCoverState.present].
  final String? coverPhotoUrl;

  /// Canonical state authority for the cover. The official default is rendered
  /// for a confirmed missing cover and for a redacted (backend-suppressed)
  /// identity; never for loading or retrieval failure.
  final ProfileCoverState coverState;

  final double height;
  final double collapseProgress; // 0.0 (expanded) to 1.0 (collapsed)

  const ProfileCover({
    super.key,
    required this.coverState,
    this.coverPhotoUrl,
    this.height = 180,
    this.collapseProgress = 0.0, // Default: fully expanded
  }) : assert(
         coverState != ProfileCoverState.present ||
             (coverPhotoUrl != null && coverPhotoUrl != ''),
         'A present cover state requires a non-empty coverPhotoUrl',
       );

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      height: height,
      width: double.infinity,
      child: Stack(
        fit: StackFit.expand,
        children: [
          // Cover photo, neutral loading/error surface, or default cover.
          _buildCoverImage(context),

          // Gradient overlay di bottom untuk readability
          _buildGradientOverlay(context),

          // Collapse overlay - fades in saat scroll collapse untuk readability
          _buildCollapseOverlay(context),
        ],
      ),
    );
  }

  Widget _buildCoverImage(BuildContext context) {
    switch (coverState) {
      case ProfileCoverState.present:
        return AppImage(
          imageUrl: coverPhotoUrl,
          fit: BoxFit.cover,
          // An image that fails to load is an error, not a confirmed
          // missing cover: never fall back to the official default here.
          errorWidget: _buildNeutralSurface(
            context,
            icon: Icons.broken_image_outlined,
          ),
        );
      case ProfileCoverState.missing:
        return _buildCoverFallback();
      case ProfileCoverState.redacted:
        // The backend suppresses the cover for a degraded identity. The
        // official default is the established public placeholder; this is
        // distinct from a confirmed missing cover.
        return _buildCoverFallback();
      case ProfileCoverState.loading:
        return _buildNeutralSurface(context);
      case ProfileCoverState.error:
        return _buildNeutralSurface(context, icon: Icons.broken_image_outlined);
    }
  }

  /// The official default cover — used for a confirmed missing cover and for
  /// a degraded identity whose cover media the backend suppresses. It is never
  /// used for loading or retrieval failure.
  Widget _buildCoverFallback() {
    return Image.asset('assets/images/cover_profile.png', fit: BoxFit.cover);
  }

  /// Neutral surface for unknown/loading and retrieval/image failures.
  ///
  /// It deliberately does NOT use the official default asset: a temporary
  /// absence of data (or a failed read) is not a confirmed missing cover.
  Widget _buildNeutralSurface(BuildContext context, {IconData? icon}) {
    final scheme = Theme.of(context).colorScheme;

    return ColoredBox(
      color: scheme.surfaceContainerLow,
      child: icon == null
          ? const SizedBox.expand()
          : Center(
              child: Icon(
                icon,
                size: 32,
                color: scheme.onSurfaceVariant.withValues(alpha: 0.5),
              ),
            ),
    );
  }

  Widget _buildGradientOverlay(BuildContext context) {
    // Background color based on theme (matches ProfileScreen container)
    final backgroundColor = Theme.of(context).colorScheme.surface;

    return Positioned(
      left: 0,
      right: 0,
      bottom: 0,
      height: height * 0.6, // Extended gradient area
      child: Container(
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [
              Colors.transparent,
              backgroundColor.withValues(alpha: 0.3),
              backgroundColor.withValues(alpha: 0.7),
              backgroundColor,
            ],
            stops: const [0.0, 0.3, 0.7, 1.0],
          ),
        ),
      ),
    );
  }

  /// Overlay yang fade in saat AppBar collapse untuk readability
  Widget _buildCollapseOverlay(BuildContext context) {
    // Background color matches AppBar backgroundColor
    final backgroundColor = Theme.of(context).colorScheme.surface;

    return Opacity(
      opacity: collapseProgress,
      child: Container(color: backgroundColor),
    );
  }
}

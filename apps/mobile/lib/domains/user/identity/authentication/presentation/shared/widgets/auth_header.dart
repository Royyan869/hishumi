import 'package:flutter/material.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Authentication screen header
///
/// Provides consistent header styling with logo, title, and subtitle.
/// Supports optional animations.
///
/// Example usage:
/// ```dart
/// AuthHeader(
///   title: 'Welcome Back',
///   subtitle: 'Sign in to your HISHUMI account',
/// )
///
/// // With animations
/// AuthHeader.animated(
///   title: 'Create Account',
///   subtitle: 'Join HISHUMI today',
///   fadeAnimation: _fadeAnimation,
///   slideAnimation: _slideAnimation,
/// )
/// ```
class AuthHeader extends StatelessWidget {
  final String title;
  final String? subtitle;
  final bool showLogo;
  final String? logoPath;
  final Animation<double>? fadeAnimation;
  final Animation<Offset>? slideAnimation;
  final EdgeInsetsGeometry? margin;

  const AuthHeader({
    super.key,
    required this.title,
    this.subtitle,
    this.showLogo = true,
    this.logoPath,
    this.fadeAnimation,
    this.slideAnimation,
    this.margin,
  });

  /// Header with animations
  const AuthHeader.animated({
    super.key,
    required this.title,
    this.subtitle,
    this.showLogo = true,
    this.logoPath,
    required this.fadeAnimation,
    required this.slideAnimation,
    this.margin,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    final headerPost = Column(
      children: [
        if (showLogo) ...[_buildLogo(context)],
        const SizedBox(height: AppMetrics.heroGap),
        Text(
          title,
          style: Theme.of(context).textTheme.headlineMedium?.copyWith(
            fontWeight: FontWeight.bold,
            color: scheme.onSurface,
          ),
          textAlign: TextAlign.center,
        ),
        if (subtitle != null) ...[
          const SizedBox(height: AppMetrics.titleGap),
          Text(
            subtitle!,
            style: Theme.of(
              context,
            ).textTheme.bodyLarge?.copyWith(color: scheme.onSurfaceVariant),
            textAlign: TextAlign.center,
          ),
        ],
        const SizedBox(height: AppMetrics.heroToContent),
      ],
    );

    final wrappedPost = Padding(
      padding: margin ?? EdgeInsets.zero,
      child: headerPost,
    );

    // Apply animations if provided
    if (fadeAnimation != null && slideAnimation != null) {
      return FadeTransition(
        opacity: fadeAnimation!,
        child: SlideTransition(position: slideAnimation!, child: wrappedPost),
      );
    }

    if (fadeAnimation != null) {
      return FadeTransition(opacity: fadeAnimation!, child: wrappedPost);
    }

    return wrappedPost;
  }

  Widget _buildLogo(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    const logoSize = AppBrandSize.logoMark;
    return Center(
      child: Container(
        width: logoSize,
        height: logoSize,
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(AppShape.r16),
        ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(AppShape.r16),
          child: Image.asset(
            logoPath ?? 'assets/images/app_logo.png',
            width: logoSize,
            height: logoSize,
            fit: BoxFit.contain,
            errorBuilder: (context, error, stackTrace) {
              // Fallback if logo image not found
              return Container(
                width: logoSize,
                height: logoSize,
                decoration: BoxDecoration(
                  color: scheme.primary,
                  borderRadius: BorderRadius.circular(AppShape.r16),
                ),
                child: Icon(
                  Icons.lock_person,
                  size: AppIconSize.display,
                  color: scheme.onPrimary,
                ),
              );
            },
          ),
        ),
      ),
    );
  }
}

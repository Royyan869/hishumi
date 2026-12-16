import 'package:flutter/material.dart';

/// Reusable App Logo component dengan styling konsisten
///
/// Features:
/// - Hero animation support
/// - Customizable size
/// - Consistent branding
class AppLogo extends StatelessWidget {
  final double size;
  final String? heroTag;

  const AppLogo({super.key, this.size = 80, this.heroTag});

  /// Small logo untuk navbar
  const AppLogo.small({super.key, this.heroTag}) : size = 40;

  /// Large logo untuk splash/onboarding
  const AppLogo.large({super.key, this.heroTag}) : size = 120;

  @override
  Widget build(BuildContext context) {
    final logo = ClipRRect(
      borderRadius: BorderRadius.circular(size * 0.2),
      child: Image.asset(
        'assets/images/app_logo.png',
        width: size,
        height: size,
        fit: BoxFit.cover,
      ),
    );

    if (heroTag != null) {
      return Hero(tag: heroTag!, child: logo);
    }

    return logo;
  }
}

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/config/google_config.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/widgets/address_location_view.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:url_launcher/url_launcher.dart';

/// THE canonical shared-location affordance + read-only viewer.
///
/// Business truth:
///   * HiShumi is not a maps app. A shared location opens a READ-ONLY viewer in
///     a Hishumi sheet (not a fullscreen route, no routing/navigation).
///   * The viewer offers one CTA — "Buka di Maps" — which hands off to the
///     native Maps app / Maps URL.
///   * Only an EXPLICITLY shared [MapLocation] is clickable. Address text alone
///     is never clickable, so plain text and shared map locations stay distinct.
class LocationMapLink extends StatelessWidget {
  /// The shared map location. When null (nothing was explicitly shared) the
  /// caller should render plain text instead; this widget renders nothing.
  final MapLocation? location;

  /// The primary text to show. For a post this is the place label; for a
  /// profile it is the address text. It is NEVER derived from map data.
  final String text;

  final AddressLocationMode mode;
  final TextStyle? style;

  const LocationMapLink({
    super.key,
    required this.location,
    required this.text,
    this.mode = AddressLocationMode.compact,
    this.style,
  });

  bool get _isClickable => location?.isValid == true;

  @override
  Widget build(BuildContext context) {
    final textWidget = AddressLocationText(
      location: text,
      mode: mode,
      style: style,
    );

    // NOT clickable: render plain text exactly as the caller would.
    if (!_isClickable) return textWidget;

    final scheme = Theme.of(context).colorScheme;
    return InkWell(
      onTap: () => LocationViewerSheet.show(context, location!),
      borderRadius: BorderRadius.circular(AppShape.r4),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(child: textWidget),
          const SizedBox(width: 4),
          Icon(
            Icons.map_outlined,
            size: AppIconSize.inlineGlyph,
            color: scheme.secondary,
          ),
        ],
      ),
    );
  }
}

/// Read-only map viewer presented as a Hishumi bottom sheet.
///
/// Height is derived from the canonical usable-height ceiling
/// ([AppBottomSheetBase.availableHeight]) at a bounded fraction, so it is a
/// sheet — never a fullscreen route — and it reuses the app's one sheet surface
/// (surface/shape/elevation from `bottomSheetTheme`).
class LocationViewerSheet extends StatelessWidget {
  final MapLocation location;

  const LocationViewerSheet({super.key, required this.location});

  static Future<void> show(BuildContext context, MapLocation location) {
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.locationViewerTitle,
      leading: Icon(
        Icons.location_on,
        color: Theme.of(context).colorScheme.primary,
      ),
      content: LocationViewerSheet(location: location),
    );
  }

  String get _staticMapUrl {
    final marker = '${location.latitude},${location.longitude}';
    return 'https://maps.googleapis.com/maps/api/staticmap'
        '?center=$marker'
        '&zoom=16'
        '&size=600x300'
        '&maptype=roadmap'
        '&markers=color:red%7C$marker'
        '&key=${GoogleConfig.apiKey}';
  }

  Future<void> _openInMaps(BuildContext context) async {
    final url = Uri.parse(
      'https://www.google.com/maps/search/?api=1'
      '&query=${location.latitude},${location.longitude}',
    );

    if (await canLaunchUrl(url)) {
      await launchUrl(url, mode: LaunchMode.externalApplication);
    } else if (context.mounted) {
      AppSnackBar.showError(context, context.l10n.pinpointMapsOpenFailed);
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        // Static preview — read-only. No map engine, no routing.
        Container(
          height: AppPostSize.preview,
          width: double.infinity,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(AppShape.r12),
            color: scheme.surfaceContainerHighest,
          ),
          clipBehavior: Clip.antiAlias,
          child: GoogleConfig.isConfigured
              ? AppImage(
                  imageUrl: _staticMapUrl,
                  fit: BoxFit.cover,
                  backgroundColor: scheme.surfaceContainerHighest,
                  errorWidget: _placeholder(context, scheme),
                )
              : _placeholder(context, scheme),
        ),

        // The place label the owner shared (never address text rewritten).
        if (location.label.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: AppMetrics.p16),
            child: AddressLocationText(
              location: location.label,
              mode: AddressLocationMode.detail,
              maxLines: 2,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                fontWeight: FontWeight.w500,
                color: scheme.onSurface,
              ),
            ),
          ),

        // CTA: hand off to the real Maps app. The only action here.
        Padding(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
          child: SizedBox(
            width: double.infinity,
            child: ElevatedButton.icon(
              onPressed: () => _openInMaps(context),
              icon: const Icon(Icons.map_outlined, size: AppIconSize.action),
              label: Text(context.l10n.locationOpenInMaps),
              style: ElevatedButton.styleFrom(
                padding: const EdgeInsets.symmetric(
                  vertical: AppMetrics.p12,
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }

  Widget _placeholder(BuildContext context, ColorScheme scheme) {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.map_outlined,
            size: AppIconSize.display,
            color: scheme.onSurfaceVariant,
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.pinpointCoordinatesUnavailable,
            style: context.typeRoles.labelMicro.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

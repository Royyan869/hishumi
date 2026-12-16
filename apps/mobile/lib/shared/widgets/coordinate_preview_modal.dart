import 'package:flutter/material.dart';
import 'package:hishumi/core/src/config/google_config.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/entities/post_location.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Modal untuk preview koordinat dengan opsi Edit dan Lihat Maps
///
/// Features:
/// - Static map preview dari Google Maps
/// - Koordinat display
/// - Tombol "Edit" untuk membuka map picker
/// - Tombol "Lihat Maps" untuk membuka Google Maps eksternal
class CoordinatePreviewModal extends StatelessWidget {
  final double latitude;
  final double longitude;
  final String? address;

  /// Callback ketika user tap Edit dan memilih koordinat baru
  /// Jika null, tombol Edit tidak akan ditampilkan
  final Function(double lat, double lng)? onCoordinatesChanged;

  const CoordinatePreviewModal({
    super.key,
    required this.latitude,
    required this.longitude,
    this.address,
    this.onCoordinatesChanged,
  });

  /// Show modal sebagai bottom sheet
  static Future<void> show(
    BuildContext context, {
    required double latitude,
    required double longitude,
    String? address,
    Function(double lat, double lng)? onCoordinatesChanged,
  }) {
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.pinpointLocationTitle,
      leading: Icon(
        Icons.location_on,
        color: Theme.of(context).colorScheme.primary,
        size: AppIconSize.header,
      ),
      trailing: IconButton(
        onPressed: () => Navigator.of(context).pop(),
        icon: Icon(Icons.close, semanticLabel: context.l10n.close),
        padding: EdgeInsets.zero,
        constraints: const BoxConstraints(),
      ),
      content: CoordinatePreviewModal(
        latitude: latitude,
        longitude: longitude,
        address: address,
        onCoordinatesChanged: onCoordinatesChanged,
      ),
    );
  }

  String get _staticMapUrl {
    final apiKey = GoogleConfig.apiKey;
    final marker = '$latitude,$longitude';
    return 'https://maps.googleapis.com/maps/api/staticmap'
        '?center=$marker'
        '&zoom=16'
        '&size=600x300'
        '&maptype=roadmap'
        '&markers=color:red%7C$marker'
        '&key=$apiKey';
  }

  Future<void> _openInGoogleMaps(BuildContext context) async {
    final url = Uri.parse(
      'https://www.google.com/maps/search/?api=1&query=$latitude,$longitude',
    );

    if (await canLaunchUrl(url)) {
      await launchUrl(url, mode: LaunchMode.externalApplication);
    } else {
      if (context.mounted) {
        AppSnackBar.showError(context, context.l10n.pinpointMapsOpenFailed);
      }
    }
  }

  Future<void> _openMapPicker(BuildContext context) async {
    Navigator.pop(context); // Close this modal first

    final location = await InteractiveMapPickerBottomSheet.show(
      context: context,
      initialLocation: PostLocation(
        address: address ?? '',
        latitude: latitude,
        longitude: longitude,
      ),
      googleApiKey: GoogleConfig.apiKey,
    );

    if (location != null && location.hasCoordinates) {
      onCoordinatesChanged?.call(location.latitude!, location.longitude!);
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    // Surface, shape, handle, header and safe area come from the canonical
    // base — this body owns no header of its own.
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        // Static Map Preview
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
                  errorWidget: _buildMapPlaceholder(context, scheme),
                )
              : _buildMapPlaceholder(context, scheme),
        ),

        // Coordinates Display
        Padding(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
          child: Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHighest,
              borderRadius: BorderRadius.circular(AppShape.r8),
              border: Border.all(color: scheme.outlineVariant),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.pin_drop,
                  size: AppIconSize.action,
                  color: scheme.primary,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        context.l10n.pinpointCoordinates,
                        style: context.typeRoles.labelMicro.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        '${latitude.toStringAsFixed(6)}, ${longitude.toStringAsFixed(6)}',
                        style: context.typeRoles.bodyDense.copyWith(
                          fontFamily: 'monospace',
                          fontWeight: FontWeight.w500,
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),

        // Address if available
        if (address != null && address!.isNotEmpty)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
            child: AddressLocationText(
              location: address!,
              mode: AddressLocationMode.detail,
              maxLines: 2,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),

        // Action Buttons
        Padding(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
          child: Row(
            children: [
              // Edit Button (only if callback provided)
              if (onCoordinatesChanged != null) ...[
                Expanded(
                  child: OutlinedButton.icon(
                    onPressed: () => _openMapPicker(context),
                    icon: const Icon(
                      Icons.edit_location,
                      size: AppIconSize.action,
                    ),
                    label: Text(context.l10n.pinpointEdit),
                    style: OutlinedButton.styleFrom(
                      padding: const EdgeInsets.symmetric(
                        vertical: AppMetrics.p12,
                      ),
                    ),
                  ),
                ),
                const SizedBox(width: 12),
              ],

              // View in Maps Button
              Expanded(
                child: ElevatedButton.icon(
                  onPressed: () => _openInGoogleMaps(context),
                  icon: const Icon(
                    Icons.map_outlined,
                    size: AppIconSize.action,
                  ),
                  label: Text(context.l10n.pinpointViewMaps),
                  style: ElevatedButton.styleFrom(
                    padding: const EdgeInsets.symmetric(
                      vertical: AppMetrics.p12,
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildMapPlaceholder(BuildContext context, ColorScheme scheme) {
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

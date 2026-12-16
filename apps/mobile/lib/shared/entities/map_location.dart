/// THE canonical shared map location concept.
///
/// A [MapLocation] is a place pin a user EXPLICITLY chose to share so another
/// user can open it. It is deliberately separate from address TEXT:
///
/// - the text a user typed (address or post place) is never replaced by a map
///   result, and a map result is never presented as the typed text;
/// - a map location exists only when a user attached one, so its presence is
///   the clickability authority — plain text is never clickable on its own.
///
/// The backend is the publication authority for shared locations (an address
/// opt-in, or a post pin). This entity is the single client-side shape both
/// surfaces carry across the wire.
class MapLocation {
  /// The place label shown when opening the map. It may be the owner's own
  /// label or a neutral area label; it is never used to overwrite address text.
  final String label;
  final double latitude;
  final double longitude;

  const MapLocation({
    required this.label,
    required this.latitude,
    required this.longitude,
  });

  factory MapLocation.fromJson(Map<String, dynamic> json) {
    return MapLocation(
      label: (json['label'] as String?)?.trim() ?? '',
      latitude: (json['latitude'] as num).toDouble(),
      longitude: (json['longitude'] as num).toDouble(),
    );
  }

  Map<String, dynamic> toJson() => {
    'label': label,
    'latitude': latitude,
    'longitude': longitude,
  };

  /// Coordinates in range. A malformed pair is not a valid shared location, so
  /// callers must not offer a map affordance for it.
  bool get isValid =>
      latitude >= -90 &&
      latitude <= 90 &&
      longitude >= -180 &&
      longitude <= 180;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is MapLocation &&
          runtimeType == other.runtimeType &&
          label == other.label &&
          latitude == other.latitude &&
          longitude == other.longitude;

  @override
  int get hashCode => label.hashCode ^ latitude.hashCode ^ longitude.hashCode;
}

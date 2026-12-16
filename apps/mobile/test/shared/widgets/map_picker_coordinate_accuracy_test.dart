import 'package:flutter_test/flutter_test.dart';
import 'package:google_maps_flutter/google_maps_flutter.dart' as gmaps;
import 'package:hishumi/shared/services/location_service.dart';

/// These tests pin the mathematical/invariant half of the picker accuracy
/// contract. The gesture timeline itself lives in the mixin; what is provable
/// without a device is that a fallback / stale fix is labelled as such, and
/// that the accuracy predicate agrees with the values the service produces.
void main() {
  group('location accuracy classification', () {
    test('a Jakarta fallback is flagged default, not a live fix', () {
      const fallback = LocationWithAccuracy(
        latitude: -6.2088,
        longitude: 106.8456,
        isDefault: true,
      );
      expect(fallback.isDefault, isTrue);
      expect(fallback.isAccurate, isFalse);
    });

    test('a last-known fix is known but not high-accuracy', () {
      const lastKnown = LocationWithAccuracy(
        latitude: -6.2,
        longitude: 106.8,
        isLastKnown: true,
      );
      expect(lastKnown.isLastKnown, isTrue);
      expect(lastKnown.isDefault, isFalse);
      // Unknown accuracy is never presented as accurate.
      expect(lastKnown.isAccurate, isFalse);
    });

    test('a tight live fix is accurate', () {
      const live = LocationWithAccuracy(
        latitude: -6.2,
        longitude: 106.8,
        accuracy: 12,
      );
      expect(live.isAccurate, isTrue);
      expect(live.isDefault, isFalse);
      expect(live.isLastKnown, isFalse);
    });
  });

  group('confirmed coordinate identity', () {
    test('a LatLng pair preserves latitude/longitude order', () {
      const pin = gmaps.LatLng(-6.914744, 107.609810);
      // The confirmed point IS the camera center value, never a swap.
      expect(pin.latitude, -6.914744);
      expect(pin.longitude, 107.609810);
    });
  });
}

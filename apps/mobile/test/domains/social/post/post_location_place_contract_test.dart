import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/entities/map_location.dart';

void main() {
  group('Post place — label is authority, pin is optional', () {
    test('a named place with no pin displays its label and is not clickable', () {
      const info = PostLocationInfo(label: 'Agung Koi');

      expect(info.displayLocation, 'Agung Koi');
      // No shared map location => no map affordance.
      expect(info.validMapLocation, isNull);
      expect(info.mapLocation, isNull);
    });

    test('a named place WITH a pin keeps BOTH, and the pin is clickable', () {
      const info = PostLocationInfo(
        label: 'Agung Koi',
        mapLocation: MapLocation(
          label: 'Agung Koi',
          latitude: -6.914744,
          longitude: 107.609810,
        ),
      );

      // POSITIVE: label is still the display text.
      expect(info.displayLocation, 'Agung Koi');
      // POSITIVE: the pin survives and is valid.
      expect(info.validMapLocation, isNotNull);
      expect(info.validMapLocation!.latitude, -6.914744);
    });

    test('a pin alone never invents a label (no address fallback)', () {
      const info = PostLocationInfo(
        mapLocation: MapLocation(label: '', latitude: 1, longitude: 2),
      );

      // displayLocation is null: the client must NOT substitute a profile
      // address or a map result for the missing place text.
      expect(info.displayLocation, isNull);
    });

    test('a malformed pin is not a valid shared location', () {
      const info = PostLocationInfo(
        label: 'Somewhere',
        mapLocation: MapLocation(label: 'x', latitude: 999, longitude: 999),
      );
      expect(info.validMapLocation, isNull);
    });
  });

  group('Post place — wire contract', () {
    test('label + pin round-trip through the DTO', () {
      final dto = PostLocationDto.fromJson({
        'label': 'Agung Koi',
        'latitude': -6.914744,
        'longitude': 107.609810,
      });

      expect(dto.label, 'Agung Koi');
      expect(dto.latitude, -6.914744);
      expect(dto.longitude, 107.609810);
    });

    test('a post without a pin stays valid: label-only serializes no pin', () {
      final dto = PostLocationDto(label: 'Agung Koi');
      final json = dto.toJson();

      expect(json['label'], 'Agung Koi');
      // NEGATIVE: no lone/absent pin keys are emitted.
      expect(json.containsKey('latitude'), isFalse);
      expect(json.containsKey('longitude'), isFalse);
    });

    test('the DTO never emits the purged address text fields', () {
      final json = PostLocationDto(label: 'Agung Koi').toJson();
      expect(json.containsKey('city'), isFalse);
      expect(json.containsKey('province'), isFalse);
    });

    test('a half pin (latitude only) is dropped from the wire', () {
      final json = PostLocationDto(label: 'X', latitude: 1.0).toJson();
      expect(json.containsKey('latitude'), isFalse);
      expect(json.containsKey('longitude'), isFalse);
    });
  });
}

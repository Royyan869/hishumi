import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

Map<String, dynamic> _liveProfileProjectionJson() => <String, dynamic>{
  'state': 'LIVE',
  'resource_type': 'profile',
  'resource_id': 'user-resource-1',
  'viewer_capabilities': {
    'can_view': true,
    'can_interact': false,
    'blocked_by_tombstone': false,
  },
  'profile': {
    'username': 'alice',
    'avatar_url': null,
    'store_name': 'Toko Alice',
    'is_seller': true,
    'tier': 'pro',
    'lifecycle': 'active',
  },
};

void main() {
  group('resource projection contract', () {
    test(
      'resource_projection parser parses LIVE profile projection canonically',
      () {
        final projection = ResourceProjection.fromJson(
          _liveProfileProjectionJson(),
        );
        expect(projection.state, ResourceProjectionState.live);
        expect(projection.resourceType, ResourceProjectionType.profile);
        expect(projection.canonicalPath, '/user/user-resource-1');
        expect(projection.rawTitle, '@alice');

        // Tier is the GatedSellerTier wire value — parsed verbatim, never
        // recomputed client-side.
        final payload = projection.payload! as ProfileLivePayload;
        expect(payload.isSeller, isTrue);
        expect(payload.storeName, 'Toko Alice');
        expect(payload.tier, 'pro');
      },
    );

    test('profile tier is optional — absent key parses as null', () {
      final json = _liveProfileProjectionJson();
      (json['profile'] as Map<String, dynamic>).remove('tier');
      final projection = ResourceProjection.fromJson(json);
      final payload = projection.payload! as ProfileLivePayload;
      expect(payload.tier, isNull);
    });

    test('resource_projection parser rejects UNKNOWN_STATE state', () {
      expect(
        () => ResourceProjection.fromJson({
          'state': 'UNKNOWN_STATE',
          'resource_type': 'profile',
          'viewer_capabilities': {
            'can_view': true,
            'can_interact': false,
            'blocked_by_tombstone': false,
          },
        }),
        throwsFormatException,
      );
    });

    group('optional capability parsing is defensive', () {
      Map<String, dynamic> jsonWithCaps(Map<String, dynamic> caps) {
        final json = _liveProfileProjectionJson();
        json['viewer_capabilities'] = Map<String, dynamic>.from(caps);
        return json;
      }

      Map<String, dynamic> baseCaps() => {
        'can_view': true,
        'can_interact': false,
        'blocked_by_tombstone': false,
      };

      test('can_offer_shipping_quote true/false is preserved', () {
        final trueCaps = ResourceProjection.fromJson(
          jsonWithCaps({...baseCaps(), 'can_offer_shipping_quote': true}),
        );
        expect(trueCaps.viewerCapabilities.canOfferShippingQuote, isTrue);

        final falseCaps = ResourceProjection.fromJson(
          jsonWithCaps({...baseCaps(), 'can_offer_shipping_quote': false}),
        );
        expect(falseCaps.viewerCapabilities.canOfferShippingQuote, isFalse);
      });

      test('missing or null can_offer_shipping_quote defaults false', () {
        expect(
          ResourceProjection.fromJson(
            jsonWithCaps(baseCaps()),
          ).viewerCapabilities.canOfferShippingQuote,
          isFalse,
        );
        expect(
          ResourceProjection.fromJson(
            jsonWithCaps({...baseCaps(), 'can_offer_shipping_quote': null}),
          ).viewerCapabilities.canOfferShippingQuote,
          isFalse,
        );
      });

      test(
        'string/number can_offer_shipping_quote fails closed, not throws',
        () {
          expect(
            ResourceProjection.fromJson(
              jsonWithCaps({...baseCaps(), 'can_offer_shipping_quote': 'yes'}),
            ).viewerCapabilities.canOfferShippingQuote,
            isFalse,
          );
          expect(
            ResourceProjection.fromJson(
              jsonWithCaps({...baseCaps(), 'can_offer_shipping_quote': 1}),
            ).viewerCapabilities.canOfferShippingQuote,
            isFalse,
          );
        },
      );

      test('malformed can_manage fails closed instead of TypeError', () {
        final caps = ResourceProjection.fromJson(
          jsonWithCaps({...baseCaps(), 'can_manage': 'true'}),
        ).viewerCapabilities;
        expect(caps.canManage, isFalse);
      });

      test('TOMBSTONE cannot carry can_offer_shipping_quote=true', () {
        expect(
          () => ResourceProjection.fromJson({
            'state': 'TOMBSTONE',
            'resource_type': 'profile',
            'resource_id': 'user-resource-1',
            'viewer_capabilities': {
              'can_view': false,
              'can_interact': false,
              'can_manage': false,
              'can_offer_shipping_quote': true,
              'blocked_by_tombstone': true,
            },
          }),
          throwsFormatException,
        );
      });
    });
  });
}

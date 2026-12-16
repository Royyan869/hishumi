// PRODUCT REFERENCE LIFECYCLE LABEL — shared presentation mapping.
//
// `commerceLifecycleLabelOf` is the ONE mapping used by both the Chat and the
// Comment product reference cards. It reads the Commerce projection verbatim
// (ForSaleLivePayload.status / AuctionLivePayload.lifecycle + hasWinner) and
// maps it to a localized display label. It never calculates lifecycle.

import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import 'package:hishumi/shared/presentation/labels/resource_projection_labels.dart';

final _id = lookupAppLocalizations(const Locale('id'));

String? label(ResourceProjectionPayload? payload) =>
    commerceLifecycleLabelOf(_id, payload);

ForSaleLivePayload _forSale(String status) => ForSaleLivePayload(
  title: 'Koi',
  media: const [],
  price: const LivePrice(amount: 1000, currency: 'IDR'),
  status: status,
  quantityAvailable: 1,
  seller: const ResourceSellerCard(
    user: ResourceUserCard(id: 's1', username: 'seller'),
  ),
);

AuctionLivePayload _auction(String lifecycle, {bool hasWinner = false}) =>
    AuctionLivePayload(
      title: 'Lelang Koi',
      media: const [],
      endAt: '2026-12-10T12:34:56Z',
      lifecycle: lifecycle,
      hasWinner: hasWinner,
      seller: const ResourceSellerCard(
        user: ResourceUserCard(id: 's1', username: 'seller'),
      ),
    );

void main() {
  group('For Sale (PublicLifecycle)', () {
    test('active → Tersedia', () {
      expect(label(_forSale('active')), 'Tersedia');
    });

    test('available synonym → Tersedia (wire synonym tolerated)', () {
      expect(label(_forSale('available')), 'Tersedia');
    });

    test('sold → Terjual', () {
      expect(label(_forSale('sold')), 'Terjual');
    });

    test('unavailable → Tidak tersedia', () {
      expect(label(_forSale('unavailable')), 'Tidak tersedia');
    });

    test('unknown value → neutral (never reinterpreted)', () {
      expect(label(_forSale('something-new')), 'Status tidak tersedia');
    });
  });

  group('Auction (PublicPhase + has_winner)', () {
    test('scheduled → Terjadwal', () {
      expect(label(_auction('scheduled')), 'Terjadwal');
    });

    test('active → Aktif', () {
      expect(label(_auction('active')), 'Aktif');
    });

    test('waiting_settlement → Menunggu Penyelesaian', () {
      expect(label(_auction('waiting_settlement')), 'Menunggu Penyelesaian');
    });

    test('ended + has_winner=true → Terjual', () {
      expect(label(_auction('ended', hasWinner: true)), 'Terjual');
    });

    test('ended + has_winner=false → Berakhir tanpa pemenang', () {
      expect(
        label(_auction('ended', hasWinner: false)),
        'Berakhir tanpa pemenang',
      );
    });

    test('cancelled → Dibatalkan', () {
      expect(label(_auction('cancelled')), 'Dibatalkan');
    });

    test('unknown value → neutral (never reinterpreted)', () {
      expect(label(_auction('mystery')), 'Status tidak tersedia');
    });

    test('has_winner does not alter non-ended labels', () {
      for (final phase in const [
        'scheduled',
        'active',
        'waiting_settlement',
        'cancelled',
      ]) {
        expect(
          label(_auction(phase, hasWinner: true)),
          label(_auction(phase, hasWinner: false)),
          reason: 'has_winner must not change the $phase label',
        );
      }
    });
  });

  test('non-commerce payload → null (surface keeps its own fallback)', () {
    expect(
      label(const ProfileLivePayload(username: 'alice', lifecycle: 'active')),
      isNull,
    );
  });
}

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';

/// SCOPE 3 — for_sale status boundary (mobile side, parity with auction).
///
/// The backend coarsens the public `status` wire field to the public
/// lifecycle vocabulary ({active, sold, unavailable}) — internal states
/// `withdrawn` (and the purged legacy `draft`) NEVER cross the public
/// boundary; `sold` is honest public business truth (honest-labeling
/// decision). The exact internal state crosses ONLY via `seller_status`,
/// and only on owner surfaces. The mapper must prefer `seller_status` (owner
/// precision) and resolve through the public vocabulary otherwise.
///
/// DRAFT IS PURGED (owner decision, Oct 2026): create = publish. A legacy
/// 'draft' value resolves to 'withdrawn' — the conservative not-buyable state.
void main() {
  Map<String, dynamic> baseJson({String? status, String? sellerStatus}) {
    return <String, dynamic>{
      'id': 'for-sale-status-boundary',
      'seller_id': 'seller-1',
      'title': 'Koi Boundary',
      'description': 'desc',
      'media_urls': <String>['https://cdn.example.com/koi.jpg'],
      'price': 1500000,
      'quantity': 3,
      'inventory_model': 'inventory',
      'visibility': 'public',
      'status': status ?? 'active',
      if (sellerStatus != null) 'seller_status': sellerStatus,
      'created_at': '2026-07-28T00:00:00.000Z',
      'updated_at': '2026-07-28T00:00:00.000Z',
    };
  }

  test(
    'public viewer: coarsened status resolves through public vocabulary',
    () {
      final forSale = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(baseJson(status: 'active')),
      );
      expect(forSale.status, ForSaleStatus.active);
    },
  );

  test(
    'unavailable coarsens non-buyable states into one value (sold crosses honestly)',
    () {
      final forSale = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(baseJson(status: 'unavailable')),
      );
      // Public viewers only need "not buyable" — unavailable resolves to the
      // conservative withdrawn (not-buyable) domain state.
      expect(forSale.status, ForSaleStatus.withdrawn);
      expect(forSale.isAvailable, isFalse);
    },
  );

  test('sold crosses the wire honestly (public business truth)', () {
    final forSale = ForSaleDtoMapper.toEntity(
      ForSaleResponseDto.fromJson(baseJson(status: 'sold')),
    );
    expect(forSale.status, ForSaleStatus.sold);
    expect(forSale.isAvailable, isFalse);
  });

  test(
    'owner viewer: seller_status (exact internal state) takes precedence over public status',
    () {
      // Public lifecycle says unavailable; the owner slot carries the exact
      // sold terminal state. The owner must see the true state.
      final forSale = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(
          baseJson(status: 'unavailable', sellerStatus: 'sold'),
        ),
      );
      expect(forSale.status, ForSaleStatus.sold);
    },
  );

  test('owner viewer: withdrawn state survives the boundary', () {
    final forSale = ForSaleDtoMapper.toEntity(
      ForSaleResponseDto.fromJson(
        baseJson(status: 'unavailable', sellerStatus: 'withdrawn'),
      ),
    );
    expect(forSale.status, ForSaleStatus.withdrawn);
  });

  test('anonymous viewer: null seller_status falls back to public status', () {
    // Owner endpoint hit without auth coarsens seller_status to null —
    // mapper must fall back to public status, never crash.
    final forSale = ForSaleDtoMapper.toEntity(
      ForSaleResponseDto.fromJson(baseJson(status: 'active')),
    );
    expect(forSale.status, ForSaleStatus.active);
  });

  test(
    'legacy draft value maps to withdrawn, never to a phantom enum state',
    () {
      final forSale = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(baseJson(status: 'draft')),
      );
      expect(forSale.status, ForSaleStatus.withdrawn);
      expect(forSale.isAvailable, isFalse);
    },
  );

  test('unknown public value falls back conservatively (not buyable)', () {
    final forSale = ForSaleDtoMapper.toEntity(
      ForSaleResponseDto.fromJson(baseJson(status: 'mystery_state')),
    );
    expect(forSale.status, ForSaleStatus.withdrawn);
  });
}

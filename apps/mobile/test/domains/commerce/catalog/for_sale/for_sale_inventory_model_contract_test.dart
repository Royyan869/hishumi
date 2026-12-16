import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';

Map<String, dynamic> _responseJson({
  required String inventoryModel,
  int quantity = 1,
}) => {
  'id': 'sale-1',
  'seller_id': 'seller-1',
  'title': 'Koi',
  'description': 'desc',
  'price': 500000,
  'quantity': quantity,
  'inventory_model': inventoryModel,
  'status': 'active',
  'visibility': 'public',
  'created_at': '2026-01-01T00:00:00Z',
  'updated_at': '2026-01-01T00:00:00Z',
};

void main() {
  group('ForSale response inventory model', () {
    test('parses unique', () {
      final dto = ForSaleResponseDto.fromJson(
        _responseJson(inventoryModel: 'unique'),
      );
      expect(dto.inventoryModel, ForSaleInventoryModel.unique);
    });

    test('parses inventory', () {
      final dto = ForSaleResponseDto.fromJson(
        _responseJson(inventoryModel: 'inventory'),
      );
      expect(dto.inventoryModel, ForSaleInventoryModel.inventory);
    });

    test('missing model is a contract violation, never a default', () {
      final json = _responseJson(inventoryModel: 'unique')
        ..remove('inventory_model');
      expect(
        () => ForSaleResponseDto.fromJson(json),
        throwsA(isA<FormatException>()),
      );
    });

    test('unknown model is a contract violation', () {
      expect(
        () =>
            ForSaleResponseDto.fromJson(_responseJson(inventoryModel: 'mass')),
        throwsA(isA<FormatException>()),
      );
    });

    test('quantity never derives the model', () {
      final unique = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(
          _responseJson(inventoryModel: 'unique', quantity: 1),
        ),
      );
      final inventory = ForSaleDtoMapper.toEntity(
        ForSaleResponseDto.fromJson(
          _responseJson(inventoryModel: 'inventory', quantity: 1),
        ),
      );

      expect(unique.inventoryModel, ForSaleInventoryModel.unique);
      expect(inventory.inventoryModel, ForSaleInventoryModel.inventory);
      expect(unique.stock, inventory.stock);
    });

    test('inventory remains inventory with 1 or 0 remaining', () {
      for (final quantity in [1, 0]) {
        final entity = ForSaleDtoMapper.toEntity(
          ForSaleResponseDto.fromJson(
            _responseJson(inventoryModel: 'inventory', quantity: quantity),
          ),
        );
        expect(entity.inventoryModel, ForSaleInventoryModel.inventory);
        expect(entity.stock, quantity);
      }
    });
  });

  group('ForSale create contract', () {
    test('unique serializes explicitly', () {
      final json = CreateForSaleRequestDto(
        title: 'Koi',
        description: 'desc',
        price: 500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
      ).toJson();

      expect(json['inventory_model'], 'unique');
      expect(json['quantity'], 1);
    });

    test('inventory serializes explicitly with seller quantity', () {
      final json = CreateForSaleRequestDto(
        title: 'Koi',
        description: 'desc',
        price: 500000,
        quantity: 5,
        inventoryModel: ForSaleInventoryModel.inventory,
      ).toJson();

      expect(json['inventory_model'], 'inventory');
      expect(json['quantity'], 5);
    });

    test('creation payload round-trips the model', () {
      const unique = ForSaleCreationPayload(
        title: 'Koi',
        description: 'desc',
        price: 500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
        negotiationEnabled: false,
        sizeCm: 20,
        ageMonths: 12,
        certificates: [],
        shippingSetupIds: [],
        preparationTime: PreparationTime.days1_3,
      );
      const inventory = ForSaleCreationPayload(
        title: 'Koi',
        description: 'desc',
        price: 500000,
        quantity: 5,
        inventoryModel: ForSaleInventoryModel.inventory,
        negotiationEnabled: false,
        sizeCm: 20,
        ageMonths: 12,
        certificates: [],
        shippingSetupIds: [],
        preparationTime: PreparationTime.days1_3,
      );

      expect(
        ForSaleCreationPayload.fromJson(unique.toJson()).inventoryModel,
        ForSaleInventoryModel.unique,
      );
      expect(
        ForSaleCreationPayload.fromJson(inventory.toJson()).inventoryModel,
        ForSaleInventoryModel.inventory,
      );
    });
  });
}

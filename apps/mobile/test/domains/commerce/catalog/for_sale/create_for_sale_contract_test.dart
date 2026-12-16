import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';

void main() {
  group('Create forSale contract', () {
    test('preserves canonical quantity and negotiation combinations', () {
      final cases = [
        (quantity: 1, negotiation: false),
        (quantity: 10, negotiation: false),
        (quantity: 1, negotiation: true),
        (quantity: 10, negotiation: true),
      ];

      for (final value in cases) {
        final json = CreateForSaleRequestDto(
          title: 'ForSale',
          description: 'Description',
          price: 1500000,
          quantity: value.quantity,
          inventoryModel: ForSaleInventoryModel.inventory,
          negotiationEnabled: value.negotiation,
        ).toJson();

        expect(json['quantity'], value.quantity);
        expect(json['inventory_model'], 'inventory');
        expect(json['negotiation_enabled'], value.negotiation);
      }
    });

    test('always serializes the explicit inventory model', () {
      final unique = CreateForSaleRequestDto(
        title: 'Unique',
        description: 'Description',
        price: 1500000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
      ).toJson();
      final inventory = CreateForSaleRequestDto(
        title: 'Inventory',
        description: 'Description',
        price: 1500000,
        quantity: 5,
        inventoryModel: ForSaleInventoryModel.inventory,
      ).toJson();

      expect(unique['inventory_model'], 'unique');
      expect(unique['quantity'], 1);
      expect(inventory['inventory_model'], 'inventory');
      expect(inventory['quantity'], 5);
      expect(unique.containsKey('inventory_model'), isTrue);
      expect(inventory.containsKey('inventory_model'), isTrue);
    });

    test('create screen maps _hasStock to the explicit model and quantity', () {
      final source = File(
        'lib/domains/commerce/catalog/for_sale/presentation/screens/create_for_sale_screen.dart',
      ).readAsStringSync();

      expect(source, contains('inventoryModel: _hasStock'));
      expect(source, contains('? ForSaleInventoryModel.inventory'));
      expect(source, contains(': ForSaleInventoryModel.unique'));
      expect(source, contains('quantity: _hasStock ? _quantity : 1'));
      expect(
        source,
        isNot(contains('quantity == 1')),
        reason: 'quantity must never infer the inventory model',
      );
    });

    test(
      'CreateForSaleRequestDto sends typed media[] and never legacy media_urls',
      () {
        final dto = CreateForSaleRequestDto(
          title: 'Typed ForSale',
          description: 'Typed payload',
          price: 1500000,
          quantity: 1,
          inventoryModel: ForSaleInventoryModel.unique,
          media: const [
            {
              'type': 'image',
              'url': 'https://legacy.example.com/a.jpg',
              'blurhash': 'LKO2?U%2Tw=w]~RBVZRi};RPxuwH',
            },
          ],
        );

        final json = dto.toJson();

        expect(json['media'], const [
          {
            'type': 'image',
            'url': 'https://legacy.example.com/a.jpg',
            'blurhash': 'LKO2?U%2Tw=w]~RBVZRi};RPxuwH',
          },
        ]);
        expect(json.containsKey('media_urls'), isFalse);
      },
    );
  });
}

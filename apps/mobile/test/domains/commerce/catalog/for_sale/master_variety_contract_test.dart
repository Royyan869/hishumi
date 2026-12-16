import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_koi_product_form.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  group('VarietyMasterDto', () {
    test('parses id, slug, display_name from backend JSON', () {
      final dto = VarietyMasterDto.fromJson({
        'id': '10000000-0000-4000-8000-000000000001',
        'slug': 'kohaku',
        'display_name': 'Kohaku',
      });
      expect(dto.id, '10000000-0000-4000-8000-000000000001');
      expect(dto.slug, 'kohaku');
      expect(dto.displayName, 'Kohaku');
    });
  });

  group('VarietyListResponseDto', () {
    test('parses varieties array from envelope data', () {
      final response = VarietyListResponseDto.fromJson({
        'varieties': [
          {'id': 'a', 'slug': 'kohaku', 'display_name': 'Kohaku'},
          {'id': 'b', 'slug': 'sanke', 'display_name': 'Sanke'},
        ],
      });
      expect(response.varieties, hasLength(2));
      expect(response.varieties.first.displayName, 'Kohaku');
      expect(response.varieties.last.id, 'b');
    });

    test('missing or non-list varieties yields empty list', () {
      expect(VarietyListResponseDto.fromJson({}).varieties, isEmpty);
      expect(
        VarietyListResponseDto.fromJson({'varieties': 'not-a-list'}).varieties,
        isEmpty,
      );
    });
  });

  group('CreateForSaleRequestDto variety source', () {
    test('master selection sends variety_id only, never variety_custom', () {
      final json = CreateForSaleRequestDto(
        title: 'T',
        description: 'D',
        price: 150000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
        varietyId: '10000000-0000-4000-8000-000000000001',
      ).toJson();
      expect(json['variety_id'], '10000000-0000-4000-8000-000000000001');
      expect(json.containsKey('variety_custom'), isFalse);
      expect(
        json.containsKey('variety'),
        isFalse,
        reason: 'legacy string source removed',
      );
    });

    test('custom selection sends variety_custom only, never variety_id', () {
      final json = CreateForSaleRequestDto(
        title: 'T',
        description: 'D',
        price: 150000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
        varietyCustom: 'Red Arowana',
      ).toJson();
      expect(json['variety_custom'], 'Red Arowana');
      expect(json.containsKey('variety_id'), isFalse);
      expect(json.containsKey('variety'), isFalse);
    });

    test('neither source omits both keys (backend rejects)', () {
      final json = CreateForSaleRequestDto(
        title: 'T',
        description: 'D',
        price: 150000,
        quantity: 1,
        inventoryModel: ForSaleInventoryModel.unique,
      ).toJson();
      expect(json.containsKey('variety_id'), isFalse);
      expect(json.containsKey('variety_custom'), isFalse);
    });
  });

  group('CommerceKoiCoreFields variety source', () {
    Future<void> pumpForm(
      WidgetTester tester, {
      required ValueChanged<String?> onVarietyIdChanged,
      required ValueChanged<String?> onVarietyCustomChanged,
    }) async {
      await tester.pumpWidget(
        ProviderScope(
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: Scaffold(
              body: CommerceKoiCoreFields(
                varietyId: null,
                varietyCustom: null,
                onVarietyIdChanged: onVarietyIdChanged,
                onVarietyCustomChanged: onVarietyCustomChanged,
                masterVarieties: const [
                  VarietyMasterOption(
                    id: 'master-1',
                    slug: 'kohaku',
                    displayName: 'Kohaku',
                  ),
                ],
                gender: null,
                onGenderChanged: (_) {},
                sizeInCm: null,
                onSizeChanged: (_) {},
              ),
            ),
          ),
        ),
      );
    }

    testWidgets('selecting master calls onVarietyIdChanged with UUID', (
      tester,
    ) async {
      String? capturedId;
      String? capturedCustom;
      await pumpForm(
        tester,
        onVarietyIdChanged: (v) => capturedId = v,
        onVarietyCustomChanged: (v) => capturedCustom = v,
      );

      // Open the variety dropdown (first DropdownButtonFormField), then
      // select the master option.
      await tester.tap(
        find.byWidgetPredicate(
          (w) =>
              w is DropdownButtonFormField<String> &&
              w.decoration.hintText == 'Pilih varietas',
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Kohaku').last);
      await tester.pumpAndSettle();

      expect(capturedId, 'master-1');
      expect(capturedCustom, isNull, reason: 'master must clear custom');
    });

    testWidgets('selecting Custom calls onVarietyCustomChanged, clears id', (
      tester,
    ) async {
      String? capturedId;
      String? capturedCustom = 'stale';
      await pumpForm(
        tester,
        onVarietyIdChanged: (v) => capturedId = v,
        onVarietyCustomChanged: (v) => capturedCustom = v,
      );

      await tester.tap(
        find.byWidgetPredicate(
          (w) =>
              w is DropdownButtonFormField<String> &&
              w.decoration.hintText == 'Pilih varietas',
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Custom').last);
      await tester.pumpAndSettle();

      expect(capturedId, isNull, reason: 'custom must clear master id');
      expect(capturedCustom, isNotNull, reason: 'custom path activates input');
    });

    testWidgets('Custom with empty name fails validation', (tester) async {
      final formKey = GlobalKey<FormState>();
      String? customValue = '';
      await tester.pumpWidget(
        ProviderScope(
          child: MaterialApp(
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            locale: const Locale('id'),
            home: StatefulBuilder(
              builder: (context, setState) => Scaffold(
                body: Form(
                  key: formKey,
                  child: CommerceKoiCoreFields(
                    varietyId: null,
                    varietyCustom: customValue,
                    onVarietyIdChanged: (_) {},
                    onVarietyCustomChanged: (v) =>
                        setState(() => customValue = v),
                    masterVarieties: const [
                      VarietyMasterOption(
                        id: 'master-1',
                        slug: 'kohaku',
                        displayName: 'Kohaku',
                      ),
                    ],
                    gender: null,
                    onGenderChanged: (_) {},
                    sizeInCm: null,
                    onSizeChanged: (_) {},
                  ),
                ),
              ),
            ),
          ),
        ),
      );

      // Select Custom so the sentinel is active with empty name.
      await tester.tap(
        find.byWidgetPredicate(
          (w) =>
              w is DropdownButtonFormField<String> &&
              w.decoration.hintText == 'Pilih varietas',
        ),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Custom').last);
      await tester.pumpAndSettle();

      expect(
        formKey.currentState!.validate(),
        isFalse,
        reason: 'Custom with empty name must fail form validation',
      );
    });
  });
}

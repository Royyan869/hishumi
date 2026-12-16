/// LIST MEDIA FRAME CONVERGENCE CONTRACT — Saved, My Bids, Order.
///
/// Owner media law: a tile that DISPLAYS a medium renders the canonical 4:5
/// frame, with the WIDTH decided by the slot and the HEIGHT derived from the
/// ratio (the ratio never forces an excessive height). The renderer is the
/// canonical [AppImage] and the URL is the backend-resolved thumbnail
/// (`media_thumbnail_url`) — image variant or video poster — which is ALWAYS
/// image-renderable. A video file (mp4) must never reach the image decoder.
///
/// Proof is split: a source contract locks the ratio derivation, the field
/// and the absence of a video-URL path per surface; a widget assertion proves
/// the Saved surface actually renders the 4:5 frame.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';
import 'package:hishumi/domains/user/preference/saved_item/screens/saved_item_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/widgets/app_image.dart';

String _read(String path) => File(path).readAsStringSync();

class _FakeAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.utc(2026, 8, 2);
    return AuthState.authenticated(
      AuthUser(
        id: 'buyer-media',
        createdAt: now,
        updatedAt: now,
        email: 'buyer@example.com',
        username: 'buyer',
        isEmailVerified: true,
        roles: const [UserRole.user],
        provider: AuthProvider.email,
        lifecycle: ContentLifecycle.active,
      ),
      emailVerified: true,
    );
  }
}

class _StaticSavedItemRepository extends SavedItemRepository {
  _StaticSavedItemRepository(this._items)
    : super(apiClient: ApiClient(baseUrl: 'http://localhost'));

  final List<SavedItemModel> _items;

  @override
  Future<Result<List<SavedItemModel>>> getSavedItems({String? type}) async =>
      Result.success(_items);
}

void main() {
  group('source contract', () {
    test(
      'Saved renders the backend thumbnail through AppImage at a 4:5 frame',
      () {
        final source = _read(
          'lib/domains/user/preference/saved_item/screens/saved_item_screen.dart',
        );
        expect(source, contains('_thumbHeight = _thumbWidth * 5 / 4'));
        expect(source, contains('imageUrl: photoUrl'));
        // NEGATIVE: no video/original URL path may reach the image renderer.
        expect(source, isNot(contains('originalUrl')));
        expect(source, isNot(contains('Image.network')));
      },
    );

    test('My Bids renders the backend thumbnail at the 4:5 frame (72x90)', () {
      final source = _read(
        'lib/domains/commerce/catalog/auction/presentation/screens/my_bids_screen.dart',
      );
      expect(source, contains('imageUrl: item.mediaThumbnailUrl'));
      expect(source, contains('height: 90'));
      expect(source, isNot(contains('originalUrl')));
      expect(source, isNot(contains('Image.network')));
    });

    test('Order list renders the order thumbnail at a 4:5 frame', () {
      final source = _read(
        'lib/domains/commerce/transaction/order/presentation/screens/order_list_screen.dart',
      );
      expect(source, contains('_orderThumbHeight = _orderThumbWidth * 5 / 4'));
      expect(source, contains('imageUrl: order.mediaThumbnailUrl'));
      expect(source, isNot(contains('originalUrl')));
      expect(source, isNot(contains('Image.network')));
    });

    test('Order line items render the order thumbnail at a 4:5 frame', () {
      final source = _read(
        'lib/domains/commerce/transaction/order/presentation/widgets/order_items_card.dart',
      );
      expect(
        source,
        contains('_orderItemThumbHeight = _orderItemThumbWidth * 5 / 4'),
      );
      expect(source, contains('imageUrl: order.mediaThumbnailUrl'));
      expect(source, isNot(contains('originalUrl')));
      expect(source, isNot(contains('Image.network')));
    });

    test('Seller Dashboard order tile renders at a 4:5 frame (48x60)', () {
      final source = _read(
        'lib/domains/user/preference/seller/presentation/screens/seller_dashboard_screen.dart',
      );
      expect(source, contains('_orderThumbHeight = _orderThumbWidth * 5 / 4'));
      expect(source, contains('imageUrl: order.mediaThumbnailUrl'));
      expect(source, isNot(contains('originalUrl')));
      expect(source, isNot(contains('Image.network')));
    });
  });

  testWidgets('Saved media tile renders the canonical 4:5 frame', (
    tester,
  ) async {
    final now = DateTime.utc(2026, 8, 2);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(_FakeAuthController.new),
          savedItemRepositoryProvider.overrideWithValue(
            _StaticSavedItemRepository([
              SavedItemModel(
                id: 'saved-1',
                userId: 'buyer-media',
                targetType: TargetType.forSale,
                targetId: 'for-sale-1',
                intentType: IntentType.bookmark,
                createdAt: now,
                forSaleTitle: 'Saved ForSale',
                forSalePrice: 1250000,
                mediaThumbnailUrl: 'https://cdn.example/koi-medium.jpg',
              ),
            ]),
          ),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: const SavedItemScreen(),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final image = tester.widget<AppImage>(find.byType(AppImage).first);
    expect(image.imageUrl, 'https://cdn.example/koi-medium.jpg');
    expect(
      image.height! / image.width!,
      closeTo(5 / 4, 0.001),
      reason: 'saved media tile must render the canonical 4:5 frame',
    );
  });
}

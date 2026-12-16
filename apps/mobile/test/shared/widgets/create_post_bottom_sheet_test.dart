import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_state.dart';
import 'package:hishumi/shared/widgets/create_post_bottom_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';

void main() {
  testWidgets('universal create content entry is available to active sellers', (
    tester,
  ) async {
    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: CreatePostBottomSheet(
            sellerIdentityStatus: SellerIdentityStatus.seller,
            sellerCapabilityStatus: SellerCapabilityStatus.active,
            onCreatePost: () {},
            onCreateAuction: () {},
          ),
        ),
      ),
    );

    expect(find.text('Buat Post'), findsOneWidget);
    expect(find.text('Minta Koi (Request)'), findsNothing);
  });

  testWidgets('active sellers can tap the auction option on mobile', (
    tester,
  ) async {
    var auctionTapped = false;

    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: CreatePostBottomSheet(
            sellerIdentityStatus: SellerIdentityStatus.seller,
            sellerCapabilityStatus: SellerCapabilityStatus.active,
            onCreatePost: () {},
            onCreateAuction: () {
              auctionTapped = true;
            },
          ),
        ),
      ),
    );

    expect(find.text('Lelang (Auction)'), findsOneWidget);
    expect(find.text('Buat lelang dari mobile'), findsOneWidget);

    await tester.tap(find.text('Lelang (Auction)'));
    await tester.pump();

    expect(auctionTapped, isTrue);
  });
}

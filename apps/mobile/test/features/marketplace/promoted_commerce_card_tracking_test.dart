import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/domain/entities/commerce_promotion.dart';
import 'package:hishumi/features/marketplace/presentation/widgets/promoted_commerce_card.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/promotion/promotion_acknowledgement.dart';
import 'package:hishumi/shared/promotion/promotion_viewability_tracker.dart';
import 'package:visibility_detector/visibility_detector.dart';

class _CapturedPost {
  const _CapturedPost(this.path, this.body);
  final String path;
  final Map<String, dynamic> body;
}

class _CaptureAdapter implements HttpClientAdapter {
  final List<_CapturedPost> posts = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<List<int>>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    if (options.method == 'POST' && options.data != null) {
      final body = options.data is Map<String, dynamic>
          ? Map<String, dynamic>.from(options.data as Map<String, dynamic>)
          : <String, dynamic>{};
      posts.add(_CapturedPost(options.path, body));
    }
    return ResponseBody.fromString(
      jsonEncode(<String, dynamic>{
        'success': true,
        'data': <String, dynamic>{},
      }),
      200,
      headers: {
        'content-type': ['application/json'],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}

PromotedCommerceItem _item() {
  return const PromotedCommerceItem(
    contractId: 'contract-1',
    kind: PromotedCommerceKind.forSale,
    placement: CommercePromotionPlacement.forSale,
    injectAt: 0,
    title: 'Promoted Tracked Koi',
    imageUrl: 'https://example.com/koi.jpg',
    forSaleId: 'sale-1',
    pricePerUnit: 750000,
    sellerUsername: 'seller',
    sellerLifecycle: 'active',
    canonicalTicketId: 'ticket-1',
    canonicalExposureId: 'exposure-1',
  );
}

Widget _harness(_CaptureAdapter adapter, GoRouter router) {
  final client = ApiClient(logger: null);
  client.dio.httpClientAdapter = adapter;
  return ProviderScope(
    overrides: [apiClientProvider.overrideWithValue(client)],
    child: MaterialApp.router(
      routerConfig: router,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
    ),
  );
}

GoRouter _router([PromotedCommerceItem? item]) {
  return GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => Scaffold(
          body: ListView(
            children: [PromotedCommerceCard(item: item ?? _item())],
          ),
        ),
      ),
      GoRoute(
        path: '/for-sale/:id',
        builder: (context, state) =>
            Scaffold(body: Text('detail:${state.pathParameters['id']}')),
      ),
    ],
  );
}

void main() {
  setUp(() {
    resetCanonicalPromotionAcks();
    resetPromotionViewabilityState();
    VisibilityDetectorController.instance.updateInterval = Duration.zero;
  });

  testWidgets(
    'promoted commerce card acknowledges exposure and carries ticket',
    (tester) async {
      tester.view.physicalSize = const Size(1080, 2400);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(() {
        tester.view.resetPhysicalSize();
        tester.view.resetDevicePixelRatio();
      });

      final adapter = _CaptureAdapter();
      await tester.pumpWidget(_harness(adapter, _router()));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 1100));
      await tester.pump(const Duration(milliseconds: 100));

      final impressions = adapter.posts
          .where((p) => p.path.contains('promotions/impressions'))
          .toList();

      expect(impressions, hasLength(1));
      expect(impressions.single.body['exposure_id'], 'exposure-1');
      expect(impressions.single.body['contract_id'], 'contract-1');

      // QVI authority is the shared tracker; the commerce card must hand it the
      // server-issued delivery ticket (never a client-made one).
      final tracker = tester.widget<PromotionViewabilityTracker>(
        find.byType(PromotionViewabilityTracker),
      );
      expect(tracker.ticketId, 'ticket-1');
    },
  );

  testWidgets('promoted seller identity is redacted by lifecycle', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    const removedSeller = PromotedCommerceItem(
      contractId: 'contract-removed',
      kind: PromotedCommerceKind.forSale,
      placement: CommercePromotionPlacement.forSale,
      injectAt: 0,
      title: 'Removed Seller Koi',
      imageUrl: 'https://example.com/koi.jpg',
      forSaleId: 'sale-removed',
      pricePerUnit: 750000,
      sellerUsername: 'seller',
      sellerFarmName: 'Farm',
      sellerLifecycle: 'removed',
    );

    final adapter = _CaptureAdapter();
    await tester.pumpWidget(_harness(adapter, _router(removedSeller)));
    await tester.pump();

    expect(find.text('Pengguna dihapus'), findsOneWidget);
    expect(find.text('@seller • Farm'), findsNothing);
  });

  testWidgets('tap acknowledges click with exposure and navigates', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1080, 2400);
    tester.view.devicePixelRatio = 1.0;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });

    final adapter = _CaptureAdapter();
    await tester.pumpWidget(_harness(adapter, _router()));
    await tester.pump();

    await tester.tap(find.byType(PromotedCommerceCard));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    final clicks = adapter.posts
        .where((p) => p.path.contains('promotions/clicks'))
        .toList();
    expect(clicks, hasLength(1));
    expect(clicks.single.body['exposure_id'], 'exposure-1');
    expect(find.text('detail:sale-1'), findsOneWidget);
  });
}

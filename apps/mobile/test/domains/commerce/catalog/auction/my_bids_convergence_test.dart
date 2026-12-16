// My Bids convergence proof (Owner-final business truth).
//
//   - My Bids = open auctions only (active + waiting_settlement); the backend
//     is the single visibility authority, mobile is pure projection.
//   - "Bid saya" = latest bid by time (your_last_bid, snake_case wire).
//   - Countdown reads end_at, ticks realtime, never mutates business state.
//   - Error is distinct from valid empty; tap navigates to canonical detail.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/observability/screen_view_route_observer.dart';
import 'package:hishumi/core/src/router/modules/auction_module.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/bidding_item_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/my_bids_response_dto.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/my_bids_provider.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/screens/my_bids_screen.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/features/home/presentation/widgets/main_app_bar.dart';
import 'package:hishumi/shared/widgets/app_image.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

BiddingItemDto _item({
  required String id,
  required String title,
  required int yourLastBid,
  required int currentBid,
  required String status,
  int? viewerRank,
  String? mediaThumbnailUrl,
  required DateTime endAt,
}) {
  return BiddingItemDto(
    auctionId: id,
    title: title,
    yourLastBid: yourLastBid,
    currentBid: currentBid,
    status: status,
    viewerRank: viewerRank,
    mediaThumbnailUrl: mediaThumbnailUrl,
    endAt: endAt,
  );
}

class _FakeAnalyticsRepository implements IAnalyticsRepository {
  @override
  Future<Result<void>> logEvent(
    String eventName, {
    Map<String, dynamic>? parameters,
    String? userId,
  }) async => Result.error('unused');

  @override
  Future<Result<void>> logScreenView({
    required String screenName,
    String? screenClass,
  }) async => Result.error('unused');
}

class _FakeScreenViewRouteObserver extends ScreenViewRouteObserver {
  _FakeScreenViewRouteObserver() : super(_FakeAnalyticsRepository());
}

class _SwitchingAuthController extends AuthController {
  _SwitchingAuthController(this._value);
  AuthState _value;

  @override
  AuthState build() => _value;

  void switchTo(AuthState value) {
    _value = value;
    state = value;
  }
}

class _FakeNavigation extends Fake implements NavigationHandler {}

AuthUser _user(String id) {
  final now = DateTime.utc(2026, 8, 2);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: id,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    lifecycle: ContentLifecycle.active,
  );
}

Widget _wrap(List<BiddingItemDto> items) {
  return ProviderScope(
    overrides: [
      currentUserIdProvider.overrideWithValue('user-a'),
      myBidsProvider.overrideWith(
        (ref, userId) async =>
            MyBidsResponseDto(items: items, activeCount: items.length),
      ),
      screenViewRouteObserverProvider.overrideWithValue(
        _FakeScreenViewRouteObserver(),
      ),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: const MyBidsScreen(),
    ),
  );
}

void main() {
  test('MyBidsResponseDto parses active_count independently from items', () {
    final response = MyBidsResponseDto.fromJson({
      'items': [
        {'auction_id': 'a1', 'end_at': '2026-10-01T10:00:00.000Z'},
      ],
      'active_count': 3,
    });

    expect(response.items, hasLength(1));
    expect(response.activeCount, 3);
  });

  test('MyBidsResponseDto renders zero active_count as zero', () {
    final response = MyBidsResponseDto.fromJson({
      'items': [
        {
          'auction_id': 'historical-projection',
          'end_at': '2026-10-01T10:00:00.000Z',
        },
      ],
      'active_count': 0,
    });

    expect(response.items, hasLength(1));
    expect(response.activeCount, 0);
  });

  testWidgets('AppBar badge uses active_count, including zero visibility', (
    tester,
  ) async {
    final auth = _SwitchingAuthController(
      AuthStateAuthenticated(_user('user-a'), emailVerified: true),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(() => auth),
          navigationHandlerProvider.overrideWithValue(_FakeNavigation()),
          myBidsProvider.overrideWith(
            (ref, userId) async =>
                const MyBidsResponseDto(items: [], activeCount: 3),
          ),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(appBar: const MainAppBar()),
        ),
      ),
    );
    await tester.pump();
    expect(find.text('3'), findsOneWidget);

    auth.switchTo(const AuthStateUnauthenticated());
    await tester.pump();
    expect(find.text('3'), findsNothing);
  });

  testWidgets('guest AppBar does not start My Bids request', (tester) async {
    var calls = 0;
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(
            () => _SwitchingAuthController(const AuthStateUnauthenticated()),
          ),
          navigationHandlerProvider.overrideWithValue(_FakeNavigation()),
          myBidsProvider.overrideWith((ref, userId) async {
            calls++;
            return const MyBidsResponseDto(items: [], activeCount: 9);
          }),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(appBar: const MainAppBar()),
        ),
      ),
    );
    await tester.pump();
    expect(calls, 0);
    expect(find.text('9'), findsNothing);
  });

  testWidgets('late account A response cannot replace account B badge', (
    tester,
  ) async {
    final auth = _SwitchingAuthController(
      AuthStateAuthenticated(_user('user-a'), emailVerified: true),
    );
    final a = Completer<MyBidsResponseDto>();
    final b = Completer<MyBidsResponseDto>();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(() => auth),
          navigationHandlerProvider.overrideWithValue(_FakeNavigation()),
          myBidsProvider.overrideWith((ref, userId) {
            return userId == 'user-a' ? a.future : b.future;
          }),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(appBar: const MainAppBar()),
        ),
      ),
    );
    await tester.pump();

    auth.switchTo(AuthStateAuthenticated(_user('user-b'), emailVerified: true));
    await tester.pump();
    b.complete(const MyBidsResponseDto(items: [], activeCount: 2));
    await tester.pump();
    expect(find.text('2'), findsOneWidget);

    a.complete(const MyBidsResponseDto(items: [], activeCount: 7));
    await tester.pump();
    expect(find.text('2'), findsOneWidget);
    expect(find.text('7'), findsNothing);
  });

  test('BiddingItemDto parses canonical snake_case JSON', () {
    final dto = BiddingItemDto.fromJson({
      'auction_id': 'a1',
      'title': 'Kohaku 30cm',
      'your_last_bid': 120000,
      'current_bid': 150000,
      'status': 'leading',
      'viewer_rank': 1,
      'end_at': '2026-10-01T10:00:00.000Z',
    });
    expect(dto.auctionId, 'a1');
    expect(dto.title, 'Kohaku 30cm');
    expect(dto.yourLastBid, 120000);
    expect(dto.currentBid, 150000);
    expect(dto.status, 'leading');
    expect(dto.viewerRank, 1);
    expect(dto.endAt, DateTime.parse('2026-10-01T10:00:00.000Z'));
  });

  test('BiddingItemDto tolerates missing optional presentation fields', () {
    final dto = BiddingItemDto.fromJson({
      'auction_id': 'a1',
      'end_at': '2026-10-01T10:00:00.000Z',
    });
    expect(dto.title, '');
    expect(dto.yourLastBid, 0);
    expect(dto.currentBid, 0);
    expect(dto.status, '');
    expect(dto.viewerRank, isNull);
  });

  testWidgets('My Bids renders latest bid and canonical status labels', (
    tester,
  ) async {
    final now = DateTime.now();
    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'a1',
          title: 'Kohaku Lead',
          yourLastBid: 120000,
          currentBid: 120000,
          status: 'leading',
          viewerRank: 1,
          endAt: now.add(const Duration(hours: 2)),
        ),
        _item(
          id: 'a2',
          title: 'Sanke Outbid',
          yourLastBid: 180000,
          currentBid: 200000,
          status: 'outbid',
          viewerRank: 2,
          endAt: now.add(const Duration(hours: 1)),
        ),
        _item(
          id: 'a3',
          title: 'Showa Claim',
          yourLastBid: 300000,
          currentBid: 300000,
          status: 'waiting_claim',
          viewerRank: 1,
          endAt: now.subtract(const Duration(hours: 1)),
        ),
      ]),
    );
    await tester.pump();

    expect(find.text('Bid Saya'), findsOneWidget);
    expect(find.text('Kohaku Lead'), findsOneWidget);
    // Latest-by-time bid is displayed, not the highest ever.
    expect(find.textContaining('Bid saya'), findsNWidgets(3));
    expect(find.textContaining('120'), findsWidgets);
    expect(find.textContaining('Terkini'), findsNWidgets(3));
    // Defined copy for every wire status — no raw wire strings.
    expect(find.text('Kamu memimpin'), findsOneWidget);
    expect(find.text('Bid terlewati'), findsOneWidget);
    expect(find.text('Menunggu Penyelesaian'), findsOneWidget);
    // Canonical rank badges from the wire.
    expect(find.textContaining('Peringkat'), findsNWidgets(3));
    // Negative proof: no final-loss copy.
    expect(find.text('Ter-Lelang'), findsNothing);
    expect(find.text('Kamu telah dikalahkan'), findsNothing);
  });

  testWidgets('My Bids renders canonical thumbnail and keeps bid details', (
    tester,
  ) async {
    final now = DateTime.now();
    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'a1',
          title: 'Kohaku Media',
          yourLastBid: 120000,
          currentBid: 150000,
          status: 'leading',
          viewerRank: 1,
          mediaThumbnailUrl: 'https://cdn.example/koi-medium.jpg',
          endAt: now.add(const Duration(hours: 2)),
        ),
      ]),
    );
    await tester.pump();

    expect(find.byType(AppImage), findsOneWidget);
    expect(find.text('Kohaku Media'), findsOneWidget);
    expect(find.textContaining('Bid saya'), findsOneWidget);
    expect(find.textContaining('Terkini'), findsOneWidget);
    expect(find.text('Kamu memimpin'), findsOneWidget);
  });

  testWidgets('My Bids card fits narrow width with long title and media', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));

    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'narrow-auction',
          title: 'Koi Auction Title That Is Long Enough To Need Wrapping',
          yourLastBid: 123456789,
          currentBid: 234567890,
          status: 'outbid',
          viewerRank: 12,
          mediaThumbnailUrl: 'https://cdn.example/narrow-medium.jpg',
          endAt: DateTime.now().add(const Duration(hours: 2)),
        ),
      ]),
    );
    await tester.pump();

    expect(tester.takeException(), isNull);
    expect(find.byIcon(Icons.chevron_right), findsNothing);
    expect(
      find.text('Koi Auction Title That Is Long Enough To Need Wrapping'),
      findsOneWidget,
    );
    expect(find.textContaining('Bid saya'), findsOneWidget);
    expect(find.textContaining('Terkini'), findsOneWidget);
    expect(find.text('Bid terlewati'), findsOneWidget);
  });

  testWidgets('My Bids lost status shows defined copy, never raw wire string', (
    tester,
  ) async {
    final now = DateTime.now();
    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'a1',
          title: 'Waiting Lost',
          yourLastBid: 200000,
          currentBid: 300000,
          status: 'lost',
          viewerRank: 2,
          endAt: now.subtract(const Duration(hours: 1)),
        ),
      ]),
    );
    await tester.pump();

    expect(find.text('Kamu tidak menang'), findsOneWidget);
    expect(find.text('lost'), findsNothing);
    expect(find.textContaining('Peringkat 2'), findsOneWidget);
    expect(find.text('Ter-Lelang'), findsNothing);
  });

  testWidgets('My Bids null media keeps fallback and bid content', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'no-media',
          title: 'No Media Auction',
          yourLastBid: 100000,
          currentBid: 110000,
          status: 'leading',
          viewerRank: 1,
          endAt: DateTime.now().add(const Duration(hours: 1)),
        ),
      ]),
    );
    await tester.pump();

    expect(find.byType(AppImage), findsOneWidget);
    expect(find.text('No Media Auction'), findsOneWidget);
    expect(find.textContaining('Bid saya'), findsOneWidget);
    expect(find.byIcon(Icons.chevron_right), findsNothing);
  });

  testWidgets('My Bids countdown ticks realtime from end_at', (tester) async {
    var fakeNow = DateTime(2026, 10, 1, 12, 0, 0);
    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: MyBidCountdown(
            endAt: fakeNow.add(const Duration(hours: 1, seconds: 5)),
            now: () => fakeNow,
          ),
        ),
      ),
    );
    await tester.pump();

    final countdown = find.textContaining(RegExp(r'\d{2}:\d{2}:\d{2}:\d{2}'));
    expect(countdown, findsOneWidget);
    expect(tester.widget<Text>(countdown).data, '00:01:00:05');
    // Advance both the ticker (fake clock) and the injected wall clock:
    // the presentation countdown must move without any backend round-trip.
    fakeNow = fakeNow.add(const Duration(seconds: 3));
    await tester.pump(const Duration(seconds: 3));
    expect(tester.widget<Text>(countdown).data, '00:01:00:02');
  });

  testWidgets('My Bids countdown zero shows Berakhir and stops', (
    tester,
  ) async {
    var fakeNow = DateTime(2026, 10, 1, 12, 0, 0);
    final endAt = fakeNow.add(const Duration(seconds: 2));
    await tester.pumpWidget(
      MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: MyBidCountdown(endAt: endAt, now: () => fakeNow),
        ),
      ),
    );
    await tester.pump();

    expect(find.text('00:00:00:02'), findsOneWidget);

    fakeNow = endAt;
    await tester.pump(const Duration(seconds: 1));
    await tester.pump();

    expect(find.text('Berakhir 00:00:00:00'), findsOneWidget);
    // Only settles because the canonical ticker stopped at zero.
    await tester.pumpAndSettle();
  });

  testWidgets('waiting_claim shows settlement state, not a bid countdown', (
    tester,
  ) async {
    final now = DateTime.now();
    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'a1',
          title: 'Active One',
          yourLastBid: 100000,
          currentBid: 100000,
          status: 'leading',
          endAt: now.add(const Duration(hours: 1)),
        ),
        _item(
          id: 'a2',
          title: 'Claim One',
          yourLastBid: 300000,
          currentBid: 300000,
          status: 'waiting_claim',
          endAt: now.subtract(const Duration(hours: 1)),
        ),
      ]),
    );
    await tester.pump();

    // Exactly one realtime countdown: the active auction.
    expect(
      find.textContaining(RegExp(r'\d{2}:\d{2}:\d{2}:\d{2}')),
      findsOneWidget,
    );
    expect(find.text('Menunggu Penyelesaian'), findsOneWidget);
  });

  testWidgets('unknown status never fabricates a valid position', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap([
        _item(
          id: 'a9',
          title: 'Stale',
          yourLastBid: 50000,
          currentBid: 50000,
          status: 'mystery_status',
          endAt: DateTime.now().add(const Duration(hours: 1)),
        ),
      ]),
    );
    await tester.pump();

    expect(find.text('Kamu memimpin'), findsNothing);
    expect(find.text('Bid terlewati'), findsNothing);
    expect(find.text('Menunggu Penyelesaian'), findsNothing);
    expect(find.text('Kamu tidak menang'), findsNothing);
    // Defensive neutral label — never the raw wire string.
    expect(find.text('Status tidak diketahui'), findsOneWidget);
  });

  testWidgets('empty result is distinct from error', (tester) async {
    await tester.pumpWidget(_wrap(const []));
    await tester.pump();
    expect(find.text('Belum ada lelang aktif yang kamu bid'), findsOneWidget);
    expect(find.byType(PageErrorState), findsNothing);
  });

  testWidgets('API failure renders error, never silent empty', (tester) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          // Deterministic AsyncError: proves the failure surface without
          // depending on future timing.
          currentUserIdProvider.overrideWithValue('user-a'),
          myBidsProvider('user-a').overrideWithValue(
            AsyncValue<MyBidsResponseDto>.error(
              Exception('boom'),
              StackTrace.empty,
            ),
          ),
          screenViewRouteObserverProvider.overrideWithValue(
            _FakeScreenViewRouteObserver(),
          ),
        ],
        child: MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: const MyBidsScreen(),
        ),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.byType(PageErrorState), findsOneWidget);
    expect(find.text('Belum ada lelang aktif yang kamu bid'), findsNothing);
  });

  testWidgets('tap navigates to canonical auction detail', (tester) async {
    final now = DateTime.now();
    String? openedAuctionId;
    final router = GoRouter(
      initialLocation: RoutePaths.myBids,
      routes: [
        GoRoute(
          path: RoutePaths.myBids,
          builder: (_, _) => const MyBidsScreen(),
        ),
        GoRoute(
          path: RoutePaths.auctionDetails,
          builder: (_, state) {
            openedAuctionId = state.pathParameters['auctionId'];
            return Scaffold(body: Text('DETAIL:$openedAuctionId'));
          },
        ),
      ],
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          currentUserIdProvider.overrideWithValue('user-a'),
          myBidsProvider.overrideWith(
            (ref, userId) async => MyBidsResponseDto(
              items: [
                _item(
                  id: 'auction-42',
                  title: 'Tap Me',
                  yourLastBid: 120000,
                  currentBid: 130000,
                  status: 'outbid',
                  endAt: now.add(const Duration(hours: 1)),
                ),
              ],
              activeCount: 1,
            ),
          ),
          screenViewRouteObserverProvider.overrideWithValue(
            _FakeScreenViewRouteObserver(),
          ),
        ],
        child: MaterialApp.router(
          routerConfig: router,
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
        ),
      ),
    );
    await tester.pump();

    await tester.tap(find.text('Tap Me'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(openedAuctionId, 'auction-42');
    expect(find.text('DETAIL:auction-42'), findsOneWidget);
  });

  test('canonical route table exposes exactly one /my-bids route', () {
    expect(RoutePaths.myBids, '/my-bids');
    final hits = AuctionModule().routes.where(
      (r) => r.path == RoutePaths.myBids,
    );
    expect(hits.length, 1);
  });
}

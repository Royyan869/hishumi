// CANONICAL RATE FLOW — OrderDetailScreen end-to-end proof.
//
// Proves the full mobile chain on the REAL screen (no handler-level mocks):
//   Decision V2 rate action → DynamicActionButtons renders "Beri Penilaian"
//   → tap opens the canonical RatingSubmitSheet
//   → stars + comment submit through ratingRepositoryProvider
//     (canonical Rating domain repository)
//   → success closes the form and surfaces the confirmation.
//
// Also locks the failure contract (duplicate rejected → no false success,
// form stays open) and the persistence contract (already-rated order whose
// decision carries NO rate action never offers submit again).
import 'package:flutter/material.dart' hide Action;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/auth/app_role.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/order.dart'
    show Action;
import 'package:hishumi/domains/commerce/transaction/order/order.dart'
    hide Action;
import 'package:hishumi/domains/social/rating/rating.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/identity/authentication/authentication.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

const String _orderId = 'order-rate-1';
const String _buyerId = 'buyer-rate-1';
const String _sellerId = 'seller-rate-1';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._userId);

  final String _userId;

  @override
  AuthState build() {
    final now = DateTime.parse('2026-07-01T00:00:00.000Z');
    final user = AuthUser(
      id: _userId,
      createdAt: now,
      updatedAt: now,
      email: 'user@example.com',
      username: 'user1',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      sellerSubscriptionStatus: 'none',
      hasMarketAuthority: false,
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

/// Recording canonical repository — asserts the exact submit params that
/// reach the Rating domain boundary (the same interface the live API
/// implementation uses).
class _RecordingRatingRepository implements IRatingRepository {
  int createCallCount = 0;
  String? lastOrderId;
  int? lastRatingValue;
  String? lastComment;
  Result<Rating> createResult = Result.error('set createResult');

  @override
  Future<Result<Rating>> createRatingForOrder({
    required String orderId,
    required int ratingValue,
    String? comment,
  }) async {
    createCallCount++;
    lastOrderId = orderId;
    lastRatingValue = ratingValue;
    lastComment = comment;
    return createResult;
  }

  @override
  Future<Result<Rating?>> getRatingForOrder({required String orderId}) async {
    return Result.success(null);
  }

  @override
  Future<Result<RatingSummary>> getRatingSummary({
    required String ownerId,
    required RatingSummaryDirection direction,
  }) async {
    return Result.success(
      const RatingSummary(
        totalRatings: 0,
        averageRating: 0,
        oneStarCount: 0,
        twoStarCount: 0,
        threeStarCount: 0,
        fourStarCount: 0,
        fiveStarCount: 0,
      ),
    );
  }

  @override
  Future<Result<List<Rating>>> getRatingsGivenByUser({
    required String userId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<List<Rating>>> getRatingsGiven({
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);

  @override
  Future<Result<List<Rating>>> getRatingsReceived({
    required String sellerId,
    int limit = 20,
    String? cursor,
    int? ratingValue,
  }) async => Result.success(const <Rating>[]);
}

const _shippingInfo = ShippingInfo(
  recipientName: 'Buyer',
  phone: '08123456789',
  address: 'Some address',
  method: ShippingMethod.bus,
  shippingCost: 10000,
);

const _pricing = OrderPricing(
  subtotal: 100000,
  shippingCost: 10000,
  commissionAmount: 0,
  buyerFundedBaseAmount: 110000,
  totalPayableAmount: 110000,
);

/// The Decision V2 wire shape the backend emits for a completed, unrated
/// buyer order (mirrors backend decision_rate_action_test.go).
const _rateDecision = DecisionContract(
  state: 'completed',
  primaryAction: Action(
    type: 'rate',
    labelKey: 'action.rate_seller',
    enabled: true,
    endpoint: '/api/v1/orders/order-rate-1/ratings',
    method: 'POST',
    requiresIdempotency: false,
    financial: false,
  ),
);

/// The Decision V2 wire shape for a completed order ALREADY rated (backend
/// withholds the action — one rating per order, immutable).
const _alreadyRatedDecision = DecisionContract(state: 'completed');

Order _completedOrder({DecisionContract? decision}) {
  return Order(
    id: _orderId,
    buyerId: _buyerId,
    sellerId: _sellerId,
    items: const [],
    status: OrderStatus.completed,
    paymentMethodCode: 'bank_transfer',
    paymentStatus: PaymentStatus.paid,
    shippingInfo: _shippingInfo,
    pricing: _pricing,
    createdAt: DateTime.utc(2026, 7, 1),
    source: OrderSource.forSale,
    decision: decision ?? _rateDecision,
  );
}

Future<void> _pumpOrderDetail(
  WidgetTester tester, {
  required String authUserId,
  required Order order,
  required IRatingRepository ratingRepository,
}) async {
  tester.view.physicalSize = const Size(1080, 4000);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(
          () => _FakeAuthController(authUserId),
        ),
        watchOrderProvider(order.id).overrideWith((ref) => Stream.value(order)),
        ratingRepositoryProvider.overrideWithValue(ratingRepository),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        theme: AppTheme.lightTheme,
        home: OrderDetailScreen(orderId: order.id),
      ),
    ),
  );
  await tester.pump();
  await tester.pump();
}

void main() {
  testWidgets(
    'unrated completed order: rate action → form → canonical repository submit',
    (tester) async {
      final repo = _RecordingRatingRepository()
        ..createResult = Result.success(
          Rating(
            id: 'r-new',
            orderId: _orderId,
            buyerId: _buyerId,
            sellerId: _sellerId,
            ratingValue: 5,
            createdAt: DateTime.utc(2026, 7, 2),
          ),
        );

      await _pumpOrderDetail(
        tester,
        authUserId: _buyerId,
        order: _completedOrder(),
        ratingRepository: repo,
      );

      // 1. The Decision V2 rate action renders the canonical CTA.
      expect(find.text('Beri Penilaian'), findsWidgets);

      // 2. Tapping it opens the canonical rating form.
      await tester.tap(find.widgetWithText(ElevatedButton, 'Beri Penilaian'));
      await tester.pumpAndSettle();
      expect(find.text('Kirim Penilaian'), findsOneWidget);

      // 3. Pick 5 stars + comment, submit through the canonical repository.
      await tester.tap(find.byTooltip('5 bintang'));
      await tester.pump();
      await tester.enterText(find.byType(TextField).first, 'top');
      await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
      await tester.pumpAndSettle();

      // 4. The repository received the exact canonical request.
      expect(repo.createCallCount, 1);
      expect(repo.lastOrderId, _orderId);
      expect(repo.lastRatingValue, 5);
      expect(repo.lastComment, 'top');

      // 5. Success: form closed + confirmation surfaced.
      expect(find.text('Kirim Penilaian'), findsNothing);
      expect(find.text('Rating berhasil dikirim'), findsOneWidget);
    },
  );

  testWidgets('duplicate submit (ALREADY_RATED) never shows a false success', (
    tester,
  ) async {
    final repo = _RecordingRatingRepository()
      ..createResult = Result.error(
        'Order has already been rated',
        code: 'ALREADY_RATED',
        statusCode: 409,
      );

    await _pumpOrderDetail(
      tester,
      authUserId: _buyerId,
      order: _completedOrder(),
      ratingRepository: repo,
    );

    await tester.tap(find.widgetWithText(ElevatedButton, 'Beri Penilaian'));
    await tester.pumpAndSettle();

    await tester.tap(find.byTooltip('3 bintang'));
    await tester.pump();
    await tester.tap(find.widgetWithText(ElevatedButton, 'Kirim Penilaian'));
    await tester.pumpAndSettle();

    expect(repo.createCallCount, 1);
    // Duplicate surfaced as an error — form stays open, no success copy.
    expect(
      find.text('Pesanan ini sudah pernah diberi rating.'),
      findsOneWidget,
    );
    expect(find.text('Rating berhasil dikirim'), findsNothing);
    expect(find.text('Kirim Penilaian'), findsOneWidget);
  });

  testWidgets(
    'already-rated order (decision without rate action) never offers submit',
    (tester) async {
      final repo = _RecordingRatingRepository();

      await _pumpOrderDetail(
        tester,
        authUserId: _buyerId,
        order: _completedOrder(decision: _alreadyRatedDecision),
        ratingRepository: repo,
      );

      // Backend withheld the rate action → no submit affordance anywhere.
      expect(find.text('Beri Penilaian'), findsNothing);
      expect(find.text('Kirim Penilaian'), findsNothing);
      expect(repo.createCallCount, 0);
    },
  );
}

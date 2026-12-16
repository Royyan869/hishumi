// RF-02 follow-up — profile About tab expiry consumer contract.
//
// The About tab's own-profile seller status used to derive EXPIRY from the
// CAPABILITY axis (`capability != active → SellerState.expired()`), which told
// fresh sellers ('none') their subscription had ended. The fix delegates to the
// canonical seller-domain authority (`SellerState.fromAuthUser`) over the
// hydrated account snapshot, so ONLY `sellerSubscriptionStatus == 'expired'`
// may render the expired badge / renewal banner.
//
// These tests lock the three canonical subscription states at the UI seam:
//   'none'    → pending-activation badge, NO expiry copy
//   'expired' → expired badge + renewal banner
//   'active'  → active badge, NO expiry copy
//
// Harness follows the repo's lightweight profile widget-test pattern
// (profile_header_identity_polish_test.dart): fake ApiClient/Logger +
// overridden authControllerProvider, so the profileAboutDataProvider
// pipeline runs against fakes only.
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/domains/user/profile/presentation/screens/profile_screen/profile_about_tab.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FakeApiClient implements ApiClient {
  const _FakeApiClient();

  @override
  Dio get dio => throw UnimplementedError('Not used in about-tab tests');

  @override
  Future<Response<T>> delete<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in about-tab tests');

  @override
  ApiException extractException(DioException e) =>
      UnknownApiException(message: e.message ?? 'unknown', details: e.error);

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in about-tab tests');

  @override
  bool isNotFound(DioException e) => false;

  @override
  bool isUnauthorized(DioException e) => false;

  @override
  bool isValidationError(DioException e) => false;

  @override
  Future<Response<T>> patch<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in about-tab tests');

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in about-tab tests');

  @override
  Future<Response<T>> put<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async => throw UnimplementedError('Not used in about-tab tests');

  @override
  Future<Response<T>> uploadFile<T>(
    String path, {
    required String filePath,
    required String fieldName,
    Map<String, dynamic>? additionalFields,
    Options? options,
    CancelToken? cancelToken,
    void Function(int, int)? onSendProgress,
  }) async => throw UnimplementedError('Not used in about-tab tests');
}

class _FakeLoggerService implements ILoggerService {
  const _FakeLoggerService();

  Result<void> _okVoid() => Result.success(null);

  @override
  Future<Result<void>> clearLogs() async => _okVoid();

  @override
  Future<Result<void>> debug(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _okVoid();

  @override
  Future<Result<void>> debugCallingGetCurrentUser() async => _okVoid();

  @override
  Future<Result<void>> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async => _okVoid();

  @override
  Future<Result<void>> debugGetCurrentUserSuccess(
    String userId,
    bool isEmailVerified,
  ) async => _okVoid();

  @override
  Future<void> debugRouterCheck(
    String userId,
    bool isEmailVerified,
    String location,
    bool isVerificationRoute,
  ) async {}

  @override
  Future<void> debugSync(String userId) async {}

  @override
  Future<void> debugSyncException(
    String userId,
    String errorMessage,
    String stackTrace,
  ) async {}

  @override
  Future<void> debugSyncFailed(String userId, String? errorMessage) async {}

  @override
  Future<void> debugSyncSuccess(String userId) async {}

  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _okVoid();

  @override
  Future<Result<List<LogEntry>>> getLogs({
    LogLevel? minLevel,
    DateTime? startDate,
    DateTime? endDate,
    int? limit,
  }) async => Result.success(const <LogEntry>[]);

  @override
  Future<Result<void>> fatal(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => _okVoid();

  @override
  Future<Result<void>> info(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _okVoid();

  @override
  Future<Result<void>> log(
    String message, {
    LogLevel level = LogLevel.debug,
  }) async => _okVoid();

  @override
  Future<Result<void>> setLogLevel(LogLevel level) async => _okVoid();

  @override
  Future<Result<void>> warning(
    String message, {
    Map<String, dynamic>? extra,
  }) async => _okVoid();
}

/// Auth controller stub that hydrates the authenticated account with a seller
/// whose subscription status is the parameter under test.
class _HarnessAuthController extends AuthController {
  _HarnessAuthController(this._user);

  final AuthUser _user;

  @override
  bool get shouldInitializeAuthListener => false;

  @override
  AuthState build() {
    return AuthState.authenticated(_user, emailVerified: true);
  }
}

AuthUser _sellerUser({required String sellerSubscriptionStatus}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: 'seller-1',
    createdAt: now,
    updatedAt: now,
    email: 'seller@example.com',
    username: 'sellerone',
    isEmailVerified: true,
    accountStatus: AccountStatus.active,
    hasSellerProfile: true,
    sellerSubscriptionStatus: sellerSubscriptionStatus,
    // Capability is FALSE in every scenario: proving the About tab no longer
    // derives expiry from capability. Only the subscription axis decides.
    hasMarketAuthority: false,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    lifecycle: ContentLifecycle.active,
  );
}

/// Minimal profile extension: the expiry tests lock the seller-status badge,
/// which derives from the AuthUser snapshot — not from extension fields.
ProfileEntity _emptyProfile(String userId) {
  final now = DateTime.utc(2026, 1, 1);
  return ProfileEntity(
    id: 'profile-$userId',
    userId: userId,
    joinedAt: now,
    stats: const ProfileStats(followersCount: 0, followingCount: 0),
    verification: const UserVerificationInfo(
      isPhoneVerified: false,
      isEmailVerified: false,
      badges: <ProfileBadge>[],
    ),
  );
}

Widget _wrap(AuthUser user) {
  return ProviderScope(
    overrides: [
      apiClientProvider.overrideWithValue(const _FakeApiClient()),
      loggerServiceProvider.overrideWithValue(const _FakeLoggerService()),
      authControllerProvider.overrideWith(() => _HarnessAuthController(user)),
      // About-tab data pipeline (TASK 3): the single canonical provider is
      // overridden with the hydrated snapshot under test. The extended
      // profile is empty (non-expiry behavior only).
      profileViewDataProvider(
        user.id,
      ).overrideWithValue(AsyncData(ProfileViewData(user: user, profile: _emptyProfile(user.id)))),
    ],
    child: const MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: Locale('id'),
      home: Scaffold(body: ProfileAboutTab(userId: 'seller-1', isOwnProfile: true)),
    ),
  );
}

void main() {
  testWidgets('subscription none: seller is NOT shown as expired', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(_sellerUser(sellerSubscriptionStatus: 'none')),
    );
    await tester.pumpAndSettle();

    // Never-paid user (status 'none') is NOT shown as expired: no expiry
    // copy and no renewal CTA anywhere. On the own profile the seller
    // status card itself is still shown with the not-seller label — that is
    // long-standing own-profile behavior, unrelated to expiry.
    expect(find.text('Berakhir'), findsNothing);
    expect(find.text('Langganan Anda telah berakhir'), findsNothing);
    expect(find.text('Perpanjang Langganan'), findsNothing);
    expect(find.text('Bukan Penjual'), findsOneWidget);
  });

  testWidgets('subscription expired: seller IS shown as expired', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(_sellerUser(sellerSubscriptionStatus: 'expired')),
    );
    await tester.pumpAndSettle();

    expect(find.text('Kedaluwarsa'), findsOneWidget);
    expect(find.text('Langganan Anda telah berakhir'), findsOneWidget);
  });

  testWidgets('subscription active: seller is NOT shown as expired', (
    tester,
  ) async {
    await tester.pumpWidget(
      _wrap(_sellerUser(sellerSubscriptionStatus: 'active')),
    );
    await tester.pumpAndSettle();

    expect(find.text('Aktif'), findsOneWidget);
    expect(find.text('Berakhir'), findsNothing);
    expect(find.text('Langganan Anda telah berakhir'), findsNothing);
    expect(find.text('Perpanjang Langganan'), findsNothing);
  });
}

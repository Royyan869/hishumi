// PHONE VERIFICATION DIALOG — runtime layout proof on the canonical form shell.
//
// Surface, width, header, scroll region and action placement are owned by
// `AppDialog.form`; this file proves the consumer's layout still holds inside
// that shell:
//   * narrow + short screen (320x480): the six OTP boxes and the pinned action
//     row coexist; the canonical body region scrolls when height runs out;
//   * keyboard open: the Dialog's own `viewInsets + insetPadding` padding
//     (material/dialog.dart) lifts the panel fully above the keyboard, while
//     the actions stay pinned below the scroll region;
//   * large text scale (2.0): no RenderFlex overflow;
//   * error banner + codeSent OTP row render together without overflow.
//
// RENDER-BASED on purpose: every claim comes from the actually-rendered
// dialog under injected window metrics.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/services/phone_verification_service.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/phone_verification_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/phone_verification_dialog.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

void _noop() {}

/// Fake OTP service: sendOTP reports codeSent AND a failure so the dialog
/// renders the OTP row and the error banner together (worst-case height).
/// Never instantiates the real service (FirebaseAuth at field init).
class _FakePhoneVerificationService implements PhoneVerificationService {
  @override
  String formatPhoneNumber(String phoneNumber) => '+628123456789';

  @override
  bool isValidPhoneNumber(String phoneNumber) => true;

  @override
  bool isTestPhoneNumber(String phoneNumber) => false;

  @override
  Future<void> sendOTP({
    required String phoneNumber,
    Function(String verificationId)? onCodeSent,
    Function(String error)? onVerificationFailed,
    Function()? onVerificationCompleted,
    int? resendToken,
  }) async {
    onCodeSent?.call('verification-id-1');
    onVerificationFailed?.call(
      'Wrong code. Please try again with the latest SMS.',
    );
  }

  @override
  void clearSession() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _SuccessPhoneVerificationService implements PhoneVerificationService {
  @override
  String formatPhoneNumber(String phoneNumber) => '+628123456789';

  @override
  bool isValidPhoneNumber(String phoneNumber) => true;

  @override
  bool isTestPhoneNumber(String phoneNumber) => false;

  @override
  Future<void> sendOTP({
    required String phoneNumber,
    Function(String verificationId)? onCodeSent,
    Function(String error)? onVerificationFailed,
    Function()? onVerificationCompleted,
    int? resendToken,
  }) async {
    onCodeSent?.call('verification-id-success');
  }

  @override
  Future<bool> verifyOTP(String otp) async => true;

  @override
  void clearSession() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _RejectingPhoneVerificationService implements PhoneVerificationService {
  @override
  String formatPhoneNumber(String phoneNumber) => '+628123456789';

  @override
  bool isValidPhoneNumber(String phoneNumber) => true;

  @override
  bool isTestPhoneNumber(String phoneNumber) => false;

  @override
  Future<void> sendOTP({
    required String phoneNumber,
    Function(String verificationId)? onCodeSent,
    Function(String error)? onVerificationFailed,
    Function()? onVerificationCompleted,
    int? resendToken,
  }) async {
    onCodeSent?.call('verification-id-reject');
  }

  @override
  Future<bool> verifyOTP(String otp) async {
    throw Exception(
      'Nomor ini belum tersimpan pada profil. Simpan nomor terlebih dahulu, '
      'lalu verifikasi ulang.',
    );
  }

  @override
  void clearSession() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _AutoVerifyingPhoneVerificationService
    implements PhoneVerificationService {
  _AutoVerifyingPhoneVerificationService({this.callbackCount = 1});

  final int callbackCount;

  @override
  String formatPhoneNumber(String phoneNumber) => '+628123456789';

  @override
  bool isValidPhoneNumber(String phoneNumber) => true;

  @override
  bool isTestPhoneNumber(String phoneNumber) => false;

  @override
  Future<void> sendOTP({
    required String phoneNumber,
    Function(String verificationId)? onCodeSent,
    Function(String error)? onVerificationFailed,
    Function()? onVerificationCompleted,
    int? resendToken,
  }) async {
    // Firebase auto-retrieval (iOS-style): no six-digit entry is required.
    for (var i = 0; i < callbackCount; i++) {
      onVerificationCompleted?.call();
    }
  }

  @override
  Future<bool> verifyOTP(String otp) async => true;

  @override
  void clearSession() {}

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

AuthUser _refreshTestUser({required bool phoneVerified}) {
  return AuthUser(
    id: 'user-1',
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
    email: 'user@example.com',
    username: 'user1',
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    isPhoneVerified: phoneVerified,
  );
}

class _CountingRefreshController extends AuthController {
  _CountingRefreshController({
    this.phoneVerified = false,
    this.refreshResult = true,
    this.throwOnRefresh = false,
    this.verifiedAfterRefresh = true,
  });

  /// Initial (possibly stale) snapshot before the refresh attempt.
  final bool phoneVerified;
  final bool refreshResult;
  final bool throwOnRefresh;
  final bool verifiedAfterRefresh;
  int refreshCalls = 0;

  @override
  AuthState build() => AuthState.authenticated(
    _refreshTestUser(phoneVerified: phoneVerified),
    emailVerified: true,
  );

  @override
  Future<bool> forceRefreshAuthStateWithResult() async {
    refreshCalls++;
    if (throwOnRefresh) {
      throw Exception('auth refresh failed');
    }
    if (!refreshResult) {
      return false;
    }
    state = AuthState.authenticated(
      _refreshTestUser(phoneVerified: verifiedAfterRefresh),
      emailVerified: true,
    );
    return true;
  }
}

/// Shows the real dialog route and returns the container so the test can
/// cancel the resend-countdown Timer (started by codeSent) before the
/// pending-timer check.
Future<ProviderContainer> _showDialog(
  WidgetTester tester, {
  required Size surface,
  double textScale = 1.0,
  PhoneVerificationService? service,
  AuthController Function()? authController,
  VoidCallback? onSuccess,
}) async {
  await tester.binding.setSurfaceSize(surface);
  addTearDown(() => tester.binding.setSurfaceSize(null));

  final ProviderContainer container = ProviderContainer(
    overrides: [
      phoneVerificationServiceProvider.overrideWithValue(
        service ?? _FakePhoneVerificationService(),
      ),
      if (authController != null)
        authControllerProvider.overrideWith(authController),
    ],
  );
  addTearDown(container.dispose);

  await tester.pumpWidget(
    UncontrolledProviderScope(
      container: container,
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('en'),
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(
            context,
          ).copyWith(textScaler: TextScaler.linear(textScale)),
          child: child!,
        ),
        home: Builder(
          builder: (context) => Scaffold(
            body: Center(
              child: ElevatedButton(
                onPressed: () => AppDialog.showForm<void>(
                  context: context,
                  barrierDismissible: false,
                  builder: (_) => PhoneVerificationDialog(
                    phoneNumber: '081234567890',
                    onVerificationSuccess: onSuccess ?? _noop,
                  ),
                ),
                child: const Text('open-verify'),
              ),
            ),
          ),
        ),
      ),
    ),
  );

  await tester.tap(find.text('open-verify'));
  await tester.pumpAndSettle();
  return container;
}

/// Cancels the resend countdown Timer (codeSent starts a 60s periodic tick)
/// so the test never ends with a pending timer.
void _releaseCountdown(ProviderContainer container) {
  container.read(phoneVerificationProvider.notifier).reset();
}

void _noOverflow(WidgetTester tester) {
  expect(
    tester.takeException(),
    isNull,
    reason: 'layout overflow/exception in the verification dialog',
  );
}

void main() {
  testWidgets(
    'narrow + short screen (320x480): OTP row + error + buttons coexist '
    'and the content scrolls',
    (tester) async {
      final ProviderContainer container = await _showDialog(
        tester,
        surface: const Size(320, 480),
      );
      _noOverflow(tester);

      // Six digit boxes render (codeSent state) and the error banner shows
      // (failed send) at the same time.
      expect(find.byType(TextFormField), findsNWidgets(6));
      expect(
        find.text('Verification failed. Please try again.'),
        findsOneWidget,
      );
      expect(find.text('Verify'), findsNothing);
      expect(find.text('Cancel'), findsOneWidget);

      // The panel is shorter than its content on 480px — the
      // SingleChildScrollView must keep the action row reachable.
      final Finder scroller = find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(SingleChildScrollView),
      );
      expect(scroller, findsOneWidget);
      // The SingleChildScrollView's own Scrollable (each OTP EditableText
      // hosts one too — take the panel scroller, built first).
      final ScrollableState scrollable = tester.state<ScrollableState>(
        find.descendant(of: scroller, matching: find.byType(Scrollable)).first,
      );
      expect(
        scrollable.position.maxScrollExtent,
        greaterThan(0),
        reason: 'content taller than the dialog viewport must be scrollable',
      );
      _releaseCountdown(container);
      _noOverflow(tester);
    },
  );

  testWidgets('keyboard open (300): the dialog lifts fully above the '
      'keyboard', (tester) async {
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(320, 480),
    );
    _noOverflow(tester);

    // Platform semantics: the keyboard consumes the bottom system padding.
    final double dpr = tester.view.devicePixelRatio;
    tester.view.padding = FakeViewPadding(top: 24 * dpr);
    tester.view.viewPadding = FakeViewPadding(top: 24 * dpr, bottom: 24 * dpr);
    tester.view.viewInsets = FakeViewPadding(bottom: 300 * dpr);
    addTearDown(tester.view.reset);
    await tester.pumpAndSettle();

    // Dialog's own AnimatedPadding = viewInsets + insetPadding, so the
    // scroll viewport bottom must sit at surface − keyboard − inset.
    final Finder scroller = find.descendant(
      of: find.byType(Dialog),
      matching: find.byType(SingleChildScrollView),
    );
    final double scrollBottom = tester.getBottomRight(scroller).dy;
    expect(
      scrollBottom,
      lessThanOrEqualTo(480 - 300 + 0.01),
      reason:
          'the dialog content must be lifted above the keyboard by the '
          "Dialog's viewInsets padding (bottom $scrollBottom)",
    );
    // Boxes stay mounted and reachable through the scroll view.
    expect(find.byType(TextFormField), findsNWidgets(6));
    _releaseCountdown(container);
    _noOverflow(tester);
  });

  testWidgets('text scale 2.0 on 320x480: no RenderFlex overflow', (
    tester,
  ) async {
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(320, 480),
      textScale: 2.0,
    );
    _noOverflow(tester);

    expect(find.byType(TextFormField), findsNWidgets(6));
    expect(find.text('Verification failed. Please try again.'), findsOneWidget);
    // The action row is still laid out (scrollable if below the fold).
    expect(find.text('Cancel'), findsOneWidget);
    _releaseCountdown(container);
    _noOverflow(tester);
  });

  testWidgets('baseline 360x640: full dialog renders cleanly', (tester) async {
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(360, 640),
    );
    _noOverflow(tester);

    expect(find.byType(TextFormField), findsNWidgets(6));
    expect(find.text('Verify'), findsNothing);
    expect(find.text('Cancel'), findsOneWidget);
    _releaseCountdown(container);
    _noOverflow(tester);
  });

  testWidgets(
    'six digits auto-verify, cannot double-submit, and refresh auth truth',
    (tester) async {
      final controller = _CountingRefreshController();
      var successCalls = 0;
      final ProviderContainer container = await _showDialog(
        tester,
        surface: const Size(360, 640),
        service: _SuccessPhoneVerificationService(),
        authController: () => controller,
        onSuccess: () => successCalls++,
      );
      _noOverflow(tester);

      // OTP entry owns verification: there is no manual Verify action.
      expect(find.text('Verify'), findsNothing);

      final boxes = find.byType(TextFormField);
      for (var i = 0; i < 6; i++) {
        await tester.enterText(boxes.at(i), '1');
        await tester.pump();
      }
      await tester.pumpAndSettle();

      expect(controller.refreshCalls, 1);
      expect(successCalls, 1);
      _releaseCountdown(container);
      _noOverflow(tester);
    },
  );

  testWidgets(
    'backend-confirmed OTP does not report success when auth snapshot is not verified',
    (tester) async {
      final controller = _CountingRefreshController(
        refreshResult: true,
        verifiedAfterRefresh: false,
      );
      var successCalls = 0;
      final ProviderContainer container = await _showDialog(
        tester,
        surface: const Size(360, 640),
        service: _SuccessPhoneVerificationService(),
        authController: () => controller,
        onSuccess: () => successCalls++,
      );

      final boxes = find.byType(TextFormField);
      for (var i = 0; i < 6; i++) {
        await tester.enterText(boxes.at(i), '1');
        await tester.pump();
      }
      await tester.pumpAndSettle();

      expect(controller.refreshCalls, 1);
      expect(successCalls, 0);
      _releaseCountdown(container);
      _noOverflow(tester);
    },
  );

  testWidgets('auth refresh exception never reports OTP success', (
    tester,
  ) async {
    final controller = _CountingRefreshController(throwOnRefresh: true);
    var successCalls = 0;
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(360, 640),
      service: _SuccessPhoneVerificationService(),
      authController: () => controller,
      onSuccess: () => successCalls++,
    );

    final boxes = find.byType(TextFormField);
    for (var i = 0; i < 6; i++) {
      await tester.enterText(boxes.at(i), '1');
      await tester.pump();
    }
    await tester.pumpAndSettle();

    expect(controller.refreshCalls, 1);
    expect(successCalls, 0);
    _releaseCountdown(container);
    _noOverflow(tester);
  });

  testWidgets('auth refresh false result never reports OTP success', (
    tester,
  ) async {
    final controller = _CountingRefreshController(refreshResult: false);
    var successCalls = 0;
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(360, 640),
      service: _SuccessPhoneVerificationService(),
      authController: () => controller,
      onSuccess: () => successCalls++,
    );

    final boxes = find.byType(TextFormField);
    for (var i = 0; i < 6; i++) {
      await tester.enterText(boxes.at(i), '1');
      await tester.pump();
    }
    await tester.pumpAndSettle();

    expect(controller.refreshCalls, 1);
    expect(successCalls, 0);
    _releaseCountdown(container);
    _noOverflow(tester);
  });

  testWidgets(
    'stale verified snapshot is not accepted after a failed refresh',
    (tester) async {
      // Initial snapshot is verified, but the refresh fails and the old
      // snapshot must not be mistaken for fresh proof.
      final controller = _CountingRefreshController(
        phoneVerified: true,
        refreshResult: false,
      );
      var successCalls = 0;
      final ProviderContainer container = await _showDialog(
        tester,
        surface: const Size(360, 640),
        service: _SuccessPhoneVerificationService(),
        authController: () => controller,
        onSuccess: () => successCalls++,
      );

      final boxes = find.byType(TextFormField);
      for (var i = 0; i < 6; i++) {
        await tester.enterText(boxes.at(i), '1');
        await tester.pump();
      }
      await tester.pumpAndSettle();

      expect(controller.refreshCalls, 1);
      expect(successCalls, 0);
      _releaseCountdown(container);
      _noOverflow(tester);
    },
  );

  testWidgets(
    'unconfirmed backend verification never reports success or refreshes auth',
    (tester) async {
      final controller = _CountingRefreshController();
      final ProviderContainer container = await _showDialog(
        tester,
        surface: const Size(360, 640),
        service: _RejectingPhoneVerificationService(),
        authController: () => controller,
      );
      _noOverflow(tester);

      final boxes = find.byType(TextFormField);
      for (var i = 0; i < 6; i++) {
        await tester.enterText(boxes.at(i), '1');
        await tester.pump();
      }
      await tester.pumpAndSettle();

      expect(
        find.text('Verification failed. Please try again.'),
        findsOneWidget,
      );
      expect(controller.refreshCalls, 0);
      _releaseCountdown(container);
      _noOverflow(tester);
    },
  );

  testWidgets('automatic Firebase verification refreshes auth exactly once', (
    tester,
  ) async {
    final controller = _CountingRefreshController();
    var successCalls = 0;
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(360, 640),
      service: _AutoVerifyingPhoneVerificationService(),
      authController: () => controller,
      onSuccess: () => successCalls++,
    );
    await tester.pumpAndSettle();

    expect(controller.refreshCalls, 1);
    expect(successCalls, 1);
    expect(find.text('Verify'), findsNothing);
    _releaseCountdown(container);
    _noOverflow(tester);
  });

  testWidgets('duplicate auto-verification callbacks cannot double success', (
    tester,
  ) async {
    final controller = _CountingRefreshController();
    var successCalls = 0;
    final ProviderContainer container = await _showDialog(
      tester,
      surface: const Size(360, 640),
      service: _AutoVerifyingPhoneVerificationService(callbackCount: 2),
      authController: () => controller,
      onSuccess: () => successCalls++,
    );
    await tester.pumpAndSettle();

    expect(controller.refreshCalls, 1);
    expect(successCalls, 1);
    _releaseCountdown(container);
    _noOverflow(tester);
  });
}

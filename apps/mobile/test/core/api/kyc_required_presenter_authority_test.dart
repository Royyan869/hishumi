/// Canonical presentation authority tests for `KycRequiredPresenter`.
///
/// Scope:
/// - only the exact backend code `KYC_REQUIRED` is consumed;
/// - Buy and Bid get their agreed Indonesian copy;
/// - the CTA routes through the canonical `NavigationHandler` to the global
///   `/settings/verification` surface;
/// - generic 403s, commerce restrictions, email-verification errors, and
///   transport failures keep their existing paths;
/// - no local threshold / eligibility / cached KYC status exists.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/api/api_error_codes.dart' as codes;
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/api/kyc_required_presenter.dart';
import 'package:hishumi/core/navigation/navigation_handler.dart';
import 'package:hishumi/core/navigation/navigation_provider.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _RecordingNavigationHandler extends Fake implements NavigationHandler {
  int verificationCalls = 0;

  @override
  void navigateToUserVerification() => verificationCalls++;
}

void main() {
  late _RecordingNavigationHandler navigation;

  setUp(() {
    navigation = _RecordingNavigationHandler();
  });

  Future<BuildContext> pumpHarness(WidgetTester tester) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [navigationHandlerProvider.overrideWithValue(navigation)],
        child: const MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: Locale('id'),
          home: Scaffold(body: SizedBox.shrink()),
        ),
      ),
    );
    await tester.pump();
    return tester.element(find.byType(Scaffold));
  }

  group('code identity', () {
    test('KYC_REQUIRED is the canonical backend code', () {
      expect(codes.kycRequired, 'KYC_REQUIRED');
      expect(KycRequiredPresenter.isKycRequired(codes.kycRequired), isTrue);
    });

    test('other errors are never KYC_REQUIRED', () {
      for (final code in [
        codes.forbidden,
        codes.commerceRestricted,
        codes.marketAuthorityRequired,
        codes.emailVerificationRequired,
        codes.networkError,
        codes.backendUnreachable,
        codes.requestTimeout,
        codes.unknownError,
        null,
        '',
      ]) {
        expect(
          KycRequiredPresenter.isKycRequired(code),
          isFalse,
          reason: '$code must not be presented as KYC_REQUIRED',
        );
      }
    });

    test('403 envelope preserves the canonical code and exception family', () {
      final exception = ApiExceptionFactory.fromStatusCode(
        403,
        'Identity verification is required.',
        code: codes.kycRequired,
      );

      expect(exception, isA<ForbiddenException>());
      expect(exception.code, codes.kycRequired);
      expect(KycRequiredPresenter.isKycRequired(exception.code), isTrue);
    });

    test('transport failures are not KYC_REQUIRED', () {
      expect(codes.isTransportFailureCode(codes.networkError), isTrue);
      expect(KycRequiredPresenter.isKycRequired(codes.networkError), isFalse);
    });
  });

  group('Buy presentation', () {
    testWidgets('shows the agreed copy and opens global verification', (
      tester,
    ) async {
      final context = await pumpHarness(tester);

      final result = KycRequiredPresenter.handle(
        context,
        errorCode: codes.kycRequired,
        action: KycRequiredAction.buy,
      );
      await tester.pumpAndSettle();

      expect(find.text('Verifikasi Identitas Diperlukan'), findsOneWidget);
      expect(
        find.text(
          'Demi keamanan transaksi di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat melanjutkan pembelian.',
        ),
        findsOneWidget,
      );
      expect(find.text('Buka Verifikasi Identitas'), findsOneWidget);
      expect(navigation.verificationCalls, 0);

      await tester.tap(find.text('Buka Verifikasi Identitas'));
      await tester.pumpAndSettle();

      expect(await result, isTrue);
      expect(navigation.verificationCalls, 1);
    });

    testWidgets('dismissal does not navigate or mutate anything', (
      tester,
    ) async {
      final context = await pumpHarness(tester);

      final result = KycRequiredPresenter.handle(
        context,
        errorCode: codes.kycRequired,
        action: KycRequiredAction.buy,
      );
      await tester.pumpAndSettle();
      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();

      expect(await result, isTrue);
      expect(navigation.verificationCalls, 0);
    });

    testWidgets('preflight presentation uses the same ONE dialog', (
      tester,
    ) async {
      final context = await pumpHarness(tester);

      final result = KycRequiredPresenter.presentRequired(
        context,
        action: KycRequiredAction.buy,
      );
      await tester.pumpAndSettle();

      expect(find.text('Verifikasi Identitas Diperlukan'), findsOneWidget);
      expect(
        find.text(
          'Demi keamanan transaksi di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat melanjutkan pembelian.',
        ),
        findsOneWidget,
      );

      await tester.tap(find.text('Batal'));
      await tester.pumpAndSettle();
      expect(await result, isFalse);
      expect(navigation.verificationCalls, 0);
    });
  });

  group('Bid presentation', () {
    testWidgets('shows the agreed bid copy and opens global verification', (
      tester,
    ) async {
      final context = await pumpHarness(tester);

      final result = KycRequiredPresenter.handle(
        context,
        errorCode: codes.kycRequired,
        action: KycRequiredAction.bid,
      );
      await tester.pumpAndSettle();

      expect(find.text('Verifikasi Identitas Diperlukan'), findsOneWidget);
      expect(
        find.text(
          'Demi keamanan lelang di HiShumi, verifikasi identitas diperlukan saat akumulasi pembelian Anda mencapai Rp1.000.000.\n\nSilakan verifikasi identitas Anda. Setelah disetujui, Anda dapat kembali mengikuti lelang.',
        ),
        findsOneWidget,
      );

      await tester.tap(find.text('Buka Verifikasi Identitas'));
      await tester.pumpAndSettle();

      expect(await result, isTrue);
      expect(navigation.verificationCalls, 1);
    });
  });

  group('non-KYC errors keep their existing path', () {
    testWidgets('generic FORBIDDEN is not consumed and never navigates', (
      tester,
    ) async {
      final context = await pumpHarness(tester);

      final consumed = await KycRequiredPresenter.handle(
        context,
        errorCode: codes.forbidden,
        action: KycRequiredAction.buy,
      );
      await tester.pump();

      expect(consumed, isFalse);
      expect(find.byType(AlertDialog), findsNothing);
      expect(navigation.verificationCalls, 0);
    });

    testWidgets('network failure is not consumed and never navigates', (
      tester,
    ) async {
      final context = await pumpHarness(tester);

      final consumed = await KycRequiredPresenter.handle(
        context,
        errorCode: codes.networkError,
        action: KycRequiredAction.bid,
      );
      await tester.pump();

      expect(consumed, isFalse);
      expect(find.byType(AlertDialog), findsNothing);
      expect(navigation.verificationCalls, 0);
    });
  });

  group('no local business authority', () {
    test('presenter contains no purchase threshold or KYC status read', () {
      final source = File(
        'lib/core/api/kyc_required_presenter.dart',
      ).readAsStringSync();

      expect(source.contains('1000000'), isFalse);
      expect(source.contains('1_000_000'), isFalse);
      expect(source.contains('userVerificationNotifierProvider'), isFalse);
      expect(source.contains('isKycVerified'), isFalse);
      expect(source.contains('user_verifications'), isFalse);
    });
  });
}

// WithdrawDialog verification-state behavior.
//
// The dialog is the first business decision point on the withdrawal surface.
// It must never turn "unknown", "loading", or "request failed" into the
// business claim "Verifikasi Diperlukan".
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/user/identity/verification/verification.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/withdraw_dialog.dart';

class _FixedVerificationNotifier extends UserVerificationNotifier {
  _FixedVerificationNotifier(this._state);

  final UserVerificationState _state;

  @override
  UserVerificationState build() => _state;

  @override
  Future<void> loadStatus({bool force = false}) async {}
}

class _RetryRecordingNotifier extends UserVerificationNotifier {
  int retryCalls = 0;

  @override
  UserVerificationState build() =>
      const UserVerificationState.failure(errorMessage: 'network');

  @override
  Future<void> loadStatus({bool force = false}) async {}

  @override
  Future<void> retry() async {
    retryCalls++;
  }
}

Future<void> _openWithState(
  WidgetTester tester,
  UserVerificationState state, {
  UserVerificationNotifier Function()? notifierFactory,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        userVerificationNotifierProvider.overrideWith(
          notifierFactory ?? () => _FixedVerificationNotifier(state),
        ),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Builder(
            builder: (context) => Center(
              child: ElevatedButton(
                onPressed: () => showWithdrawDialog(
                  context,
                  125000,
                  withdrawalFeeAmount: 5000,
                ),
                child: const Text('open'),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pump();
  // The neutral checking dialog contains an indeterminate spinner, so
  // pumpAndSettle would never settle.
  if (state.fetchState == UserVerificationFetchState.unknown ||
      state.isLoading) {
    await tester.pump(const Duration(milliseconds: 300));
  } else {
    await tester.pumpAndSettle();
  }
}

void main() {
  group('WithdrawDialog verification state matrix', () {
    testWidgets('unknown shows a neutral checking state, not a denial', (
      tester,
    ) async {
      await _openWithState(tester, const UserVerificationState.unknown());

      expect(find.text('Memeriksa Verifikasi'), findsOneWidget);
      expect(find.text('Verifikasi Diperlukan'), findsNothing);
      expect(find.text('Coba Lagi'), findsNothing);
    });

    testWidgets('loading shows a neutral checking state, not a denial', (
      tester,
    ) async {
      await _openWithState(tester, const UserVerificationState.loading());

      expect(find.text('Memeriksa Verifikasi'), findsOneWidget);
      expect(find.text('Verifikasi Diperlukan'), findsNothing);
    });

    testWidgets('request failure offers retry and never claims not submitted', (
      tester,
    ) async {
      final notifier = _RetryRecordingNotifier();
      await _openWithState(
        tester,
        const UserVerificationState.failure(errorMessage: 'network'),
        notifierFactory: () => notifier,
      );

      expect(find.text('Verifikasi Belum Dapat Diperiksa'), findsOneWidget);
      expect(find.text('Verifikasi Diperlukan'), findsNothing);

      await tester.tap(find.text('Coba Lagi'));
      await tester.pump();
      expect(notifier.retryCalls, 1);
    });

    testWidgets('successful not_submitted shows the correct guidance', (
      tester,
    ) async {
      await _openWithState(
        tester,
        const UserVerificationState.success(
          status: UserVerificationStatus.notSubmitted,
        ),
      );

      expect(find.text('Verifikasi Diperlukan'), findsOneWidget);
      expect(
        find.text(
          'Verifikasi identitas diperlukan sebelum Anda dapat menarik dana atau melakukan tindakan yang memerlukan verifikasi.',
        ),
        findsOneWidget,
      );
      expect(find.text('Verifikasi Sekarang'), findsOneWidget);
    });

    testWidgets('approved allows the withdrawal form', (tester) async {
      await _openWithState(
        tester,
        const UserVerificationState.success(
          status: UserVerificationStatus.approved,
        ),
      );

      expect(find.text('Tarik Dana'), findsOneWidget);
      expect(find.text('Verifikasi Diperlukan'), findsNothing);
      expect(
        find.text(
          'Verifikasi identitas diperlukan sebelum Anda dapat menarik dana atau melakukan tindakan yang memerlukan verifikasi.',
        ),
        findsNothing,
      );
    });

    const Map<UserVerificationStatus, String> titles =
        <UserVerificationStatus, String>{
          UserVerificationStatus.pendingReview: 'Verifikasi Sedang Ditinjau',
          UserVerificationStatus.needsResubmission: 'Perlu Pengajuan Ulang',
          UserVerificationStatus.rejected: 'Verifikasi Ditolak',
          UserVerificationStatus.suspended: 'Verifikasi Ditangguhkan',
          UserVerificationStatus.revoked: 'Verifikasi Dicabut',
          UserVerificationStatus.underInvestigation:
              'Verifikasi Dalam Investigasi',
        };

    titles.forEach((status, title) {
      testWidgets('$status is not represented as not_submitted', (
        tester,
      ) async {
        await _openWithState(
          tester,
          UserVerificationState.success(status: status),
        );

        expect(find.text(title), findsOneWidget);
        expect(find.text('Verifikasi Diperlukan'), findsNothing);
        expect(
          find.text(
            'Verifikasi identitas diperlukan sebelum Anda dapat menarik dana atau melakukan tindakan yang memerlukan verifikasi.',
          ),
          findsNothing,
        );
      });
    });

    const Map<UserVerificationStatus, String> selfServiceCtas =
        <UserVerificationStatus, String>{
          UserVerificationStatus.notSubmitted: 'Verifikasi Sekarang',
          UserVerificationStatus.rejected: 'Verifikasi Sekarang',
          UserVerificationStatus.needsResubmission: 'Ajukan Ulang',
          UserVerificationStatus.pendingReview: 'Lihat Status',
        };
    selfServiceCtas.forEach((status, cta) {
      testWidgets('$status exposes the "$cta" CTA', (tester) async {
        await _openWithState(
          tester,
          UserVerificationState.success(status: status),
        );

        expect(
          find.widgetWithText(ElevatedButton, cta),
          findsOneWidget,
          reason: '$status must expose "$cta"',
        );
      });
    });

    for (final status in const [
      UserVerificationStatus.suspended,
      UserVerificationStatus.revoked,
      UserVerificationStatus.underInvestigation,
    ]) {
      testWidgets('$status exposes no self-serve CTA', (tester) async {
        await _openWithState(
          tester,
          UserVerificationState.success(status: status),
        );

        expect(
          find.widgetWithText(ElevatedButton, 'Verifikasi Sekarang'),
          findsNothing,
          reason: '$status cannot self-serve',
        );
      });
    }
  });
}

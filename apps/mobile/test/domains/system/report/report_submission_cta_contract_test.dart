// 2A.1 — REPORT SUBMISSION CTA CONTRACT (behavior).
//
// Proves the converged Submit CTA preserves the screen's proven lifecycle:
//   * gate: disabled until a reason is chosen (`_canSubmit` — the exact gate
//     expression the in-scroll button used, now rendered by the bar);
//   * payload: the submitted request carries the chosen reason + target
//     (no payload change from the convergence);
//   * loading lock: while the submit is on the wire the CTA shows the
//     canonical spinner, disables, and a second tap cannot issue a second
//     request (single durable write);
//   * error + retry: a backend failure surfaces the backend message via
//     snackbar, re-enables the CTA, and a retry issues exactly one more
//     request.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/report/data/data.dart'
    show ReportRepositoryException;
import 'package:hishumi/domains/system/report/domain/entities/entities.dart';
import 'package:hishumi/domains/system/report/domain/repositories/report_repository.dart';
import 'package:hishumi/domains/system/report/presentation/providers/report_providers.dart';
import 'package:hishumi/domains/system/report/presentation/screens/report_submission_screen.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';
import 'package:hishumi/generated/app_localizations.dart';

const String _ctaLabel = 'Kirim Laporan';

class _FakeReportRepository implements ReportRepository {
  int calls = 0;
  Future<Report> Function(CreateReportRequest request)? respond;

  @override
  Future<Report> createReport({
    required String reporterId,
    required CreateReportRequest request,
  }) async {
    calls++;
    return respond!(request);
  }

  @override
  Future<List<Report>> getReportsByUser({
    required String userId,
    int page = 1,
    int limit = 20,
  }) => throw UnimplementedError();
}

Report _cannedReport() => Report(
  id: 'report-1',
  reporterId: 'user-1',
  subjectId: 'target-1',
  subjectType: ReportTargetType.post,
  reason: ReportReasonType.scamOrFraud,
  createdAt: DateTime.utc(2026, 1, 1),
);

Widget _app(_FakeReportRepository repo) => ProviderScope(
  overrides: [
    reportRepositoryProvider.overrideWithValue(repo),
    currentUserIdProvider.overrideWithValue('user-1'),
  ],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: const ReportSubmissionScreen(
      targetId: 'target-1',
      targetType: ReportTargetType.post,
      targetTitle: 'Target title',
    ),
  ),
);

Finder _cta() => find.widgetWithText(ElevatedButton, _ctaLabel);

VoidCallback? _ctaOnPressed(WidgetTester tester) =>
    tester.widget<ElevatedButton>(_cta()).onPressed;

/// Selects the first reason card (the gate only needs a non-null reason).
Future<void> _selectReason(WidgetTester tester) async {
  await tester.tap(find.text('Penipuan / Fraud'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('gate: the CTA is disabled until a reason is chosen', (
    tester,
  ) async {
    final repo = _FakeReportRepository();
    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();

    expect(
      find.byType(BottomActionBar),
      findsOneWidget,
      reason: 'the Submit CTA must live in BottomActionBar',
    );
    expect(
      _ctaOnPressed(tester),
      isNull,
      reason: 'with no reason chosen the CTA must be disabled',
    );

    await _selectReason(tester);
    expect(
      _ctaOnPressed(tester),
      isNotNull,
      reason: 'choosing a reason must enable the CTA',
    );
    expect(repo.calls, 0, reason: 'selecting a reason must not submit');
  });

  testWidgets('loading lock: one request, spinner, no double submit', (
    tester,
  ) async {
    final repo = _FakeReportRepository();
    final gate = Completer<Report>();
    repo.respond = (_) => gate.future;

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();
    await _selectReason(tester);

    await tester.tap(_cta());
    await tester.pump();

    // Loading presentation is the bar's canonical spinner + disabled CTA.
    // While loading the label is REPLACED by the spinner (canonical bar
    // behavior), so the button is located via the bar, not via its label.
    final Finder barButton = find.descendant(
      of: find.byType(BottomActionBar),
      matching: find.byType(ElevatedButton),
    );
    expect(
      barButton,
      findsOneWidget,
      reason: 'the bar must keep exactly one primary while submitting',
    );
    expect(
      find.descendant(
        of: find.byType(BottomActionBar),
        matching: find.byType(CircularProgressIndicator),
      ),
      findsOneWidget,
      reason: 'while submitting the bar must show its loading spinner',
    );
    expect(
      tester.widget<ElevatedButton>(barButton).onPressed,
      isNull,
      reason: 'while submitting the CTA must be disabled',
    );

    // Second tap while on the wire: still exactly one request.
    await tester.tap(barButton, warnIfMissed: false);
    await tester.pump();
    expect(repo.calls, 1, reason: 'a second tap must not issue a request');

    gate.complete(_cannedReport());
    await tester.pumpAndSettle();

    // Payload preserved through the convergence (asserted in detail below).
    expect(repo.calls, 1);
    expect(
      find.text('Laporan Terkirim'),
      findsOneWidget,
      reason: 'success must acknowledge over the form',
    );

    await tester.tap(find.text('Mengerti'));
    await tester.pumpAndSettle();
    expect(
      find.text('Laporan Terkirim'),
      findsNothing,
      reason: 'acknowledging must dismiss the success notice',
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('error + retry: backend message, re-enable, one more request', (
    tester,
  ) async {
    final repo = _FakeReportRepository();
    repo.respond = (_) =>
        throw const ReportRepositoryException(type: ReportFailureType.network);

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();
    await _selectReason(tester);

    await tester.tap(_cta());
    await tester.pumpAndSettle();

    expect(
      find.text('Gagal mengirim laporan. Coba lagi.'),
      findsOneWidget,
      reason: 'the typed failure resolves to catalog copy, never raw text',
    );
    expect(
      _ctaOnPressed(tester),
      isNotNull,
      reason: 'after an error the CTA must re-enable for retry',
    );
    expect(repo.calls, 1);

    // Retry issues exactly one more request with the same payload.
    await tester.tap(_cta());
    await tester.pumpAndSettle();
    expect(repo.calls, 2, reason: 'retry must re-submit exactly once');
    expect(tester.takeException(), isNull);
  });

  testWidgets('payload: the request carries the chosen reason + target', (
    tester,
  ) async {
    final repo = _FakeReportRepository();
    CreateReportRequest? seen;
    repo.respond = (request) async {
      seen = request;
      return _cannedReport();
    };

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();
    await _selectReason(tester);

    await tester.tap(_cta());
    await tester.pumpAndSettle();

    expect(seen, isNotNull, reason: 'submit must build a request');
    expect(seen!.reason, ReportReasonType.scamOrFraud);
    expect(seen!.subjectId, 'target-1');
    expect(seen!.subjectType, ReportTargetType.post);
    expect(seen!.description, isNull, reason: 'empty description stays null');
  });
}

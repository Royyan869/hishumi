// 2A.1 — PRE-CHAT FORM SHEET CTA CONTRACT (behavior + geometry).
//
// Proves the converged Create Ticket CTA preserves the sheet's proven
// lifecycle:
//   * placement: the CTA lives in an embedded [BottomActionBar] footer
//     (`embeddedInLiftedSheet: true`), NOT in the scroll content — exactly
//     one completion path; Cancel rides the same footer as the secondary
//     dismissal with the identical gate (blocked while submitting);
//   * gate: disabled until a category is chosen (the exact gate expression
//     the in-scroll button used);
//   * loading lock: while creation is on the wire the bar shows its spinner,
//     disables, and a second tap cannot issue a second ticket;
//   * error + retry: a backend failure surfaces via snackbar, the sheet
//     stays open, the CTA re-enables, and a retry issues exactly one more
//     request;
//   * geometry: on a short viewport with the keyboard open the sheet pumps
//     with no overflow and the CTA stays hittable; the embedded bar applies
//     no second keyboard lift and no second system-bottom reservation
//     (BOTTOMSHEET-03).
//
// NOTE (Owner gap, unchanged by 2A.1): the SUCCESS path navigates via
// `context.push(RoutePaths.supportTicketThreadPath(...))`, which needs a
// GoRouter host — it is covered at the wire level by
// support_ticket_creation_canonical_contract_test, not pumped here.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/support/domain/repositories/support_repository.dart';
import 'package:hishumi/domains/system/support/presentation/providers/support_providers.dart';
import 'package:hishumi/domains/system/support/presentation/widgets/pre_chat_form_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';

const String _ctaLabel = 'Buat Tiket';

class _FakeSupportRepository implements SupportRepository {
  int calls = 0;
  Future<Result<String>> Function()? respondCreate;

  @override
  Future<Result<String>> createTicket({
    required String userId,
    required String userName,
    String? userAvatar,
    required SupportCategory category,
    SupportPriority priority = SupportPriority.medium,
    String? subject,
    String? description,
    String? linkedOrderId,
  }) async {
    calls++;
    return respondCreate!();
  }

  @override
  Future<Result<SupportTicket>> getTicket(String ticketId) =>
      throw UnimplementedError();

  @override
  Future<Result<List<SupportTicket>>> getMyTickets({int limit = 50}) =>
      throw UnimplementedError();

  @override
  Future<Result<void>> reopenTicket(ReopenTicketRequest request) =>
      throw UnimplementedError();

  @override
  Future<Result<List<SupportMessage>>> getMessages(
    String ticketId, {
    int limit = 100,
  }) => throw UnimplementedError();

  @override
  Future<Result<void>> sendMessage({
    required String ticketId,
    required String message,
  }) => throw UnimplementedError();

  @override
  Future<Result<List<SupportEvent>>> getEvents(
    String ticketId, {
    int limit = 100,
  }) => throw UnimplementedError();
}

Widget _app(_FakeSupportRepository repo) => ProviderScope(
  overrides: [supportRepositoryProvider.overrideWithValue(repo)],
  child: MaterialApp(
    theme: AppTheme.lightTheme,
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    locale: const Locale('id'),
    home: Scaffold(
      body: Center(
        child: Builder(
          builder: (BuildContext context) => ElevatedButton(
            onPressed: () => showPreChatFormRefactored(
              context,
              userId: 'user-1',
              userName: 'Ayu',
            ),
            child: const Text('open-sheet'),
          ),
        ),
      ),
    ),
  ),
);

Future<void> _openSheet(WidgetTester tester) async {
  await tester.tap(find.text('open-sheet'));
  await tester.pumpAndSettle();
  expect(
    find.byType(BottomActionBar),
    findsOneWidget,
    reason: 'the sheet must render its footer',
  );
}

BottomActionBar _bar(WidgetTester tester) =>
    tester.widget<BottomActionBar>(find.byType(BottomActionBar));

Finder _cta() => find.widgetWithText(ElevatedButton, _ctaLabel);

VoidCallback? _ctaOnPressed(WidgetTester tester) =>
    tester.widget<ElevatedButton>(_cta()).onPressed;

void main() {
  testWidgets('footer grammar: embedded bar, Cancel secondary, gated CTA', (
    tester,
  ) async {
    final repo = _FakeSupportRepository();
    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();
    await _openSheet(tester);

    // Embedded contract: the base owns both insets, the bar neither.
    expect(
      _bar(tester).embeddedInLiftedSheet,
      isTrue,
      reason: 'the footer must be embedded — no second lift/reservation',
    );

    // Cancel stays a secondary dismissal in the same footer.
    expect(
      find.widgetWithText(OutlinedButton, 'Batal'),
      findsOneWidget,
      reason: 'Cancel must ride the footer as the secondary action',
    );

    // Gate: no category → CTA disabled (exact pre-2A.1 gate expression).
    expect(
      _ctaOnPressed(tester),
      isNull,
      reason: 'with no category chosen the CTA must be disabled',
    );

    await tester.tap(find.byType(ChoiceChip).first);
    await tester.pumpAndSettle();
    expect(
      _ctaOnPressed(tester),
      isNotNull,
      reason: 'choosing a category must enable the CTA',
    );
    expect(repo.calls, 0, reason: 'selecting a category must not submit');
  });

  testWidgets('loading lock: one ticket, spinner, no double submit', (
    tester,
  ) async {
    final repo = _FakeSupportRepository();
    final gate = Completer<Result<String>>();
    repo.respondCreate = () => gate.future;

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();
    await _openSheet(tester);
    await tester.tap(find.byType(ChoiceChip).first);
    await tester.pumpAndSettle();

    await tester.tap(_cta());
    await tester.pump();

    // While loading the label is REPLACED by the canonical spinner, so the
    // button is located via the bar, not via its label.
    final Finder barButton = find.descendant(
      of: find.byType(BottomActionBar),
      matching: find.byType(ElevatedButton),
    );
    expect(
      barButton,
      findsOneWidget,
      reason: 'the bar must keep exactly one primary while creating',
    );
    expect(
      find.descendant(
        of: find.byType(BottomActionBar),
        matching: find.byType(CircularProgressIndicator),
      ),
      findsOneWidget,
      reason: 'while creating the bar must show its loading spinner',
    );
    expect(
      tester.widget<ElevatedButton>(barButton).onPressed,
      isNull,
      reason: 'while creating the CTA must be disabled',
    );

    await tester.tap(barButton, warnIfMissed: false);
    await tester.pump();
    expect(repo.calls, 1, reason: 'a second tap must not issue a request');
  });

  testWidgets('error + retry: snackbar, sheet stays open, one more request', (
    tester,
  ) async {
    final repo = _FakeSupportRepository();
    repo.respondCreate = () async =>
        Result.error('Gagal membuat chat dukungan');

    await tester.pumpWidget(_app(repo));
    await tester.pumpAndSettle();
    await _openSheet(tester);
    await tester.tap(find.byType(ChoiceChip).first);
    await tester.pumpAndSettle();

    await tester.tap(_cta());
    await tester.pumpAndSettle();

    expect(
      find.text('Gagal membuat chat dukungan'),
      findsOneWidget,
      reason: 'the backend error message must surface to the user',
    );
    // The sheet stays open on error (no pop) with the CTA re-enabled.
    expect(
      find.byType(BottomActionBar),
      findsOneWidget,
      reason: 'the sheet must stay open after an error',
    );
    expect(
      _ctaOnPressed(tester),
      isNotNull,
      reason: 'after an error the CTA must re-enable for retry',
    );
    expect(repo.calls, 1);

    await tester.tap(_cta());
    await tester.pumpAndSettle();
    expect(repo.calls, 2, reason: 'retry must re-submit exactly once');
    expect(tester.takeException(), isNull);
  });

  testWidgets(
    'geometry: short viewport + open keyboard — no overflow, CTA hittable, '
    'no second lift',
    (tester) async {
      addTearDown(tester.view.reset);
      await tester.binding.setSurfaceSize(const Size(360, 520));
      addTearDown(() => tester.binding.setSurfaceSize(null));

      final double dpr = tester.view.devicePixelRatio;
      tester.view.padding = FakeViewPadding(bottom: 0);
      tester.view.viewPadding = FakeViewPadding(bottom: 24 * dpr);
      tester.view.viewInsets = FakeViewPadding(bottom: 300 * dpr);

      final repo = _FakeSupportRepository();
      await tester.pumpWidget(_app(repo));
      await tester.pumpAndSettle();
      await _openSheet(tester);

      expect(
        tester.takeException(),
        isNull,
        reason: 'layout overflow on a short viewport with keyboard open',
      );
      final Rect surface = tester.getRect(find.byType(Scaffold));
      final Rect ctaRect = tester.getRect(_cta());
      expect(
        ctaRect.top >= surface.top &&
            ctaRect.bottom <= surface.bottom &&
            ctaRect.left >= surface.left &&
            ctaRect.right <= surface.right,
        isTrue,
        reason:
            'the CTA must be fully visible (rect $ctaRect vs '
            'surface $surface)',
      );
      // Really hittable: the gated tap lands (disabled with no category
      // chosen, so nothing submits) with no exception.
      await tester.tap(_cta(), warnIfMissed: false);
      await tester.pumpAndSettle();
      expect(
        find.byType(BottomActionBar),
        findsOneWidget,
        reason: 'a disabled tap must not submit or dismiss the sheet',
      );
      expect(tester.takeException(), isNull);
      expect(
        _bar(tester).embeddedInLiftedSheet,
        isTrue,
        reason: 'embedded footer must not self-lift above the lifted sheet',
      );
      // The scroll region survives: fields stay reachable on a short screen.
      expect(find.byType(ListView), findsWidgets);
    },
  );
}

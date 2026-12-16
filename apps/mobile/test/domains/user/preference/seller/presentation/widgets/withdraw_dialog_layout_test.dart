// MINIMUM DIALOG LAW — WithdrawDialog runtime layout proof (consumer side).
//
// PROVEN ROOT CAUSE (this dialog, pre-fix): both AlertDialog titles were a
// `Row` of [Icon, SizedBox, Text] with the Text as a bare Row child. Row
// gives non-flexible children an unbounded main-axis constraint, so the
// title can never wrap; the dialog width is capped by the framework inset
// (viewport - 80, minWidth 280), so `icon + gap + single-line text` ran
// past the right edge ("Verifikasi Diperlukan" on the earnings/withdraw
// page). The verification content Column also had no scroll bound, so a
// short viewport at large text scale overflowed vertically while covering
// the actions.
//
// The law this file locks (consumer side; the authority side lives in
// `test/shared/widgets/app_dialog_authority_test.dart`):
//   1. TITLE — wraps inside the dialog bounds; never runs past the right
//      edge, never silently truncated.
//   2. SIZE  — fits narrow viewports (320dp) via the framework inset.
//   3. CONTENT — scrolls when taller than the viewport; actions stay
//      pinned and uncovered.
//   4. ACTIONS — stay readable and inside the dialog (framework overflow
//      bar stacking); tap semantics unchanged.
//   5. THEME — light and dark both follow the canonical dialog surface.
//
// RENDER-BASED on purpose: every claim comes from the actually-rendered
// dialog under injected window metrics — a source contract alone cannot
// prove the absence of overflow.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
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

class _Open {
  bool? result;
  late final GoRouter router;
}

/// Opens [showWithdrawDialog] on a real GoRouter host under injected window
/// metrics and text scale.
Future<_Open> _openWithdraw(
  WidgetTester tester, {
  required Size surface,
  double scale = 1.0,
  bool verified = false,
  UserVerificationStatus status = UserVerificationStatus.notSubmitted,
  ThemeData? theme,
}) async {
  await tester.binding.setSurfaceSize(surface);
  addTearDown(() => tester.binding.setSurfaceSize(null));

  final _Open open = _Open();
  open.router = GoRouter(
    initialLocation: '/',
    routes: <RouteBase>[
      GoRoute(
        path: '/',
        builder: (BuildContext context, GoRouterState state) => Scaffold(
          body: Center(
            child: ElevatedButton(
              onPressed: () async {
                open.result = await showWithdrawDialog(
                  context,
                  125000,
                  withdrawalFeeAmount: 5000,
                );
              },
              child: const Text('open'),
            ),
          ),
        ),
      ),
      GoRoute(
        path: RoutePaths.userVerification,
        builder: (BuildContext context, GoRouterState state) =>
            const Scaffold(body: Text('verification-page')),
      ),
    ],
  );
  addTearDown(open.router.dispose);

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        userVerificationNotifierProvider.overrideWith(
          () => _FixedVerificationNotifier(
            verified
                ? const UserVerificationState.success(
                    status: UserVerificationStatus.approved,
                  )
                : UserVerificationState.success(status: status),
          ),
        ),
      ],
      child: MaterialApp.router(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        routerConfig: open.router,
        theme: theme ?? AppTheme.lightTheme,
        builder: (BuildContext context, Widget? child) => MediaQuery(
          data: MediaQuery.of(
            context,
          ).copyWith(textScaler: TextScaler.linear(scale)),
          child: child!,
        ),
      ),
    ),
  );

  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  return open;
}

void _withinDialog(WidgetTester tester, Finder target, {String? reason}) {
  final Rect dialog = tester.getRect(find.byType(Dialog));
  final Rect rect = tester.getRect(target);
  expect(
    rect.left,
    greaterThanOrEqualTo(dialog.left - 0.01),
    reason: reason ?? 'left edge escaped the dialog ($rect vs $dialog)',
  );
  expect(
    rect.right,
    lessThanOrEqualTo(dialog.right + 0.01),
    reason: reason ?? 'right edge escaped the dialog ($rect vs $dialog)',
  );
  expect(
    rect.top,
    greaterThanOrEqualTo(dialog.top - 0.01),
    reason: reason ?? 'top edge escaped the dialog ($rect vs $dialog)',
  );
  expect(
    rect.bottom,
    lessThanOrEqualTo(dialog.bottom + 0.01),
    reason: reason ?? 'bottom edge escaped the dialog ($rect vs $dialog)',
  );
}

/// Horizontal containment only — for content whose vertical position depends
/// on the scroll offset (e.g. a form title that scrolls out of view when the
/// auto-focused field triggers scroll-to-visible under `scrollable: true`).
/// The minimum-dialog-law claim here is that the title never escapes the
/// dialog's left/right edges; vertical overflow is gated by [_noOverflow].
void _withinDialogHorizontally(WidgetTester tester, Finder target) {
  final Rect dialog = tester.getRect(find.byType(Dialog));
  final Rect rect = tester.getRect(target);
  expect(
    rect.left,
    greaterThanOrEqualTo(dialog.left - 0.01),
    reason: 'left edge escaped the dialog ($rect vs $dialog)',
  );
  expect(
    rect.right,
    lessThanOrEqualTo(dialog.right + 0.01),
    reason: 'right edge escaped the dialog ($rect vs $dialog)',
  );
}

void _noOverflow(WidgetTester tester) {
  expect(
    tester.takeException(),
    isNull,
    reason: 'layout overflow/exception in the withdraw dialog',
  );
}

void main() {
  group('verification gate — minimum dialog law (proven overflow case)', () {
    testWidgets('title "Verifikasi Diperlukan" fits at 320x568', (
      tester,
    ) async {
      await _openWithdraw(tester, surface: const Size(320, 568));
      _noOverflow(tester);

      expect(find.text('Verifikasi Diperlukan'), findsOneWidget);
      _withinDialog(tester, find.text('Verifikasi Diperlukan'));
      _withinDialog(tester, find.text('Nanti'));
      _withinDialog(tester, find.text('Verifikasi Sekarang'));
    });

    testWidgets('title fits at 320x568 @textScale 2.0', (tester) async {
      await _openWithdraw(tester, surface: const Size(320, 568), scale: 2.0);
      _noOverflow(tester);

      expect(find.text('Verifikasi Diperlukan'), findsOneWidget);
      _withinDialog(tester, find.text('Verifikasi Diperlukan'));
      _withinDialog(tester, find.text('Nanti'));
      _withinDialog(tester, find.text('Verifikasi Sekarang'));
    });

    const Map<UserVerificationStatus, String> titles =
        <UserVerificationStatus, String>{
          UserVerificationStatus.notSubmitted: 'Verifikasi Diperlukan',
          UserVerificationStatus.pendingReview: 'Verifikasi Sedang Ditinjau',
          UserVerificationStatus.rejected: 'Verifikasi Ditolak',
          UserVerificationStatus.underInvestigation:
              'Verifikasi Dalam Investigasi',
        };
    titles.forEach((UserVerificationStatus status, String title) {
      testWidgets('"$title" renders inside the dialog at 320x480', (
        tester,
      ) async {
        await _openWithdraw(
          tester,
          surface: const Size(320, 480),
          status: status,
        );
        _noOverflow(tester);

        expect(find.text(title), findsOneWidget);
        _withinDialog(tester, find.text(title));
        _withinDialog(tester, find.text('Nanti'));

        await tester.tap(find.text('Nanti'));
        await tester.pumpAndSettle();
        expect(find.byType(AlertDialog), findsNothing);
      });
    });

    testWidgets('short viewport @2.0: content scrolls, actions stay pinned', (
      tester,
    ) async {
      await _openWithdraw(tester, surface: const Size(320, 340), scale: 2.0);
      _noOverflow(tester);

      final Finder scroller = find.descendant(
        of: find.byType(AlertDialog),
        matching: find.byType(Scrollable),
      );
      expect(scroller, findsOneWidget);
      final ScrollableState state = tester.state<ScrollableState>(scroller);
      expect(
        state.position.maxScrollExtent,
        greaterThan(0),
        reason: 'content taller than the dialog viewport must scroll',
      );

      final Finder cancel = find.text('Nanti');
      final Rect before = tester.getRect(cancel);
      await tester.drag(scroller, const Offset(0, -200));
      await tester.pumpAndSettle();
      _noOverflow(tester);

      expect(
        tester.getRect(cancel),
        before,
        reason: 'actions are pinned outside the scroll area',
      );
      _withinDialog(tester, cancel);
      final Rect scrollRect = tester.getRect(scroller);
      expect(
        before.top,
        greaterThanOrEqualTo(scrollRect.bottom - 0.01),
        reason: 'scrolling content must not cover the actions',
      );
    });

    testWidgets('cancel ("Nanti") dismisses and resolves false', (
      tester,
    ) async {
      final _Open open = await _openWithdraw(
        tester,
        surface: const Size(360, 640),
      );
      _noOverflow(tester);
      _withinDialog(tester, find.text('Verifikasi Diperlukan'));

      await tester.tap(find.text('Nanti'));
      await tester.pumpAndSettle();
      expect(open.result, isFalse, reason: 'dismissal is never a success');
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets(
      '"Verifikasi Sekarang" dismisses and opens the verification route',
      (tester) async {
        final _Open open = await _openWithdraw(
          tester,
          surface: const Size(360, 640),
        );
        _noOverflow(tester);

        await tester.tap(find.text('Verifikasi Sekarang'));
        await tester.pumpAndSettle();
        expect(find.byType(AlertDialog), findsNothing);
        expect(find.text('verification-page'), findsOneWidget);
        expect(open.result, isFalse, reason: 'navigation is not a withdraw');
      },
    );
  });

  group('withdraw form — minimum dialog law', () {
    testWidgets(
      'long content scrolls without covering the pinned actions (320x400)',
      (tester) async {
        await _openWithdraw(
          tester,
          surface: const Size(320, 400),
          verified: true,
        );
        _noOverflow(tester);

        expect(find.text('Tarik Dana'), findsOneWidget);
        _withinDialogHorizontally(tester, find.text('Tarik Dana'));

        // With `scrollable: true` the AlertDialog wraps title + content in
        // its own scroll area; the form content adds an inner scroll view.
        // Target the outer one (the ancestor of the title) — that is the
        // scroller that moves title+content while actions stay pinned.
        final Finder scroller = find.ancestor(
          of: find.text('Tarik Dana'),
          matching: find.byType(Scrollable),
        );
        final ScrollableState state = tester.state<ScrollableState>(scroller);
        expect(
          state.position.maxScrollExtent,
          greaterThan(0),
          reason: 'the form is taller than the dialog viewport, so it scrolls',
        );

        final Finder confirm = find.widgetWithText(ElevatedButton, 'Withdraw');
        final Rect before = tester.getRect(confirm);
        await tester.drag(scroller, const Offset(0, -250));
        await tester.pumpAndSettle();
        _noOverflow(tester);

        expect(
          tester.getRect(confirm),
          before,
          reason: 'the action row is pinned outside the scroll area',
        );
        _withinDialog(tester, confirm);
        final Rect scrollRect = tester.getRect(scroller);
        expect(
          before.top,
          greaterThanOrEqualTo(scrollRect.bottom - 0.01),
          reason: 'scrolling content must not cover the actions',
        );
      },
    );

    testWidgets('title stays inside the dialog at 320x480 @2.0', (
      tester,
    ) async {
      await _openWithdraw(
        tester,
        surface: const Size(320, 480),
        verified: true,
        scale: 2.0,
      );
      _noOverflow(tester);

      expect(find.text('Tarik Dana'), findsOneWidget);
      // The form auto-focuses the amount field, which under `scrollable: true`
      // scrolls the outer (title) area; assert horizontal containment only.
      // Vertical overflow is gated by _noOverflow above.
      _withinDialogHorizontally(tester, find.text('Tarik Dana'));
      _withinDialog(tester, find.widgetWithText(ElevatedButton, 'Withdraw'));
    });
  });

  group('theme law (light + dark)', () {
    testWidgets('verification dialog follows the light theme surface', (
      tester,
    ) async {
      await _openWithdraw(tester, surface: const Size(360, 640));
      _noOverflow(tester);

      final BuildContext dialogContext = tester.element(
        find.byType(AlertDialog),
      );
      final ThemeData theme = Theme.of(dialogContext);
      expect(theme.brightness, Brightness.light);
      final Material material = tester.widget<Material>(
        find
            .descendant(
              of: find.byType(Dialog),
              matching: find.byType(Material),
            )
            .first,
      );
      expect(material.color, theme.colorScheme.surfaceContainerHigh);
    });

    testWidgets('verification dialog follows the dark theme surface', (
      tester,
    ) async {
      await _openWithdraw(
        tester,
        surface: const Size(360, 640),
        theme: AppTheme.darkTheme,
      );
      _noOverflow(tester);
      _withinDialog(tester, find.text('Verifikasi Diperlukan'));

      final BuildContext dialogContext = tester.element(
        find.byType(AlertDialog),
      );
      final ThemeData theme = Theme.of(dialogContext);
      expect(theme.brightness, Brightness.dark);
      final Material material = tester.widget<Material>(
        find
            .descendant(
              of: find.byType(Dialog),
              matching: find.byType(Material),
            )
            .first,
      );
      expect(material.color, theme.colorScheme.surfaceContainerHigh);
      expect(
        material.color,
        isNot(AppTheme.lightTheme.colorScheme.surfaceContainerHigh),
        reason: 'the dialog surface must be theme-driven, not a fixed colour',
      );
    });
  });
}

// AppDialog authority contract.
//
// CANONICAL TRUTH: `lib/shared/widgets/app_dialog.dart` is the ONE compositor
// for the app's three dialog categories:
//   * confirm — a yes/no decision that resolves to a `bool`;
//   * info — an acknowledge-only notice;
//   * form — an editable form shell (surface, width, header, bounded scroll
//     region, pinned actions).
//
// CONFIRM and INFO stay on Flutter's `AlertDialog` and own only the action
// grammar, intent tone and result contract. FORM owns its private shell;
// consumers supply state and content only.
//
// This file locks:
//  1. POSITIVE: the confirm/info contract AND the form category's source +
//     render contract (panel tone, field contrast, scroll, pinned actions).
//  2. NEGATIVE: no raw shell in the four form consumers or their hosts, the
//     dead competing authorities stay dead, and the raw `showDialog<bool>`
//     ratchet cannot grow.
//  3. Detector proof: the scoped confirm/info gate is non-vacuous.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Files migrated onto the authority in slice 1. They must never host a raw
/// dialog again.
const _migratedSlice = <String>[
  'lib/domains/commerce/pricing/discount/presentation/screens/'
      'seller_discount_list_screen.dart',
  'lib/domains/commerce/pricing/discount/presentation/screens/'
      'create_discount_screen.dart',
  'lib/domains/commerce/pricing/discount/presentation/screens/'
      'edit_discount_screen.dart',
  'lib/domains/commerce/pricing/promotion/presentation/screens/'
      'canonical_promotion_list_screen.dart',
  // A local private confirm helper folded into the authority in the same slice.
  'lib/domains/user/identity/authentication/presentation/screens/'
      'login_sessions_screen.dart',
];

/// The authority itself is allowed to call `showDialog<bool>` — that is the ONE
/// implementation. Every other call is a competing raw confirmation.
const _authorityPath = 'lib/shared/widgets/app_dialog.dart';

/// The ratchet count measured at Scope 7: exactly TWO raw `showDialog<bool>(`
/// remain outside the authority — the bespoke withdrawal host and the
/// external-link interstitial, both listed in
/// `app_dialog_theme_and_raw_dialog_contract_test.dart`. This cap may only go
/// DOWN; a new raw confirmation turns the gate red.
const _rawConfirmCap = 2;

/// The raw confirmation route the authority replaced.
final _rawConfirm = RegExp(r'showDialog\s*<\s*bool\s*>');

int _rawConfirmCountIn(String source) => _rawConfirm.allMatches(source).length;

List<String> _libDartFiles() => Directory('lib')
    .listSync(recursive: true)
    .whereType<File>()
    .where((f) => f.path.endsWith('.dart'))
    .map((f) => f.path.replaceAll(r'\', '/'))
    .toList();

Widget _host(Future<void> Function(BuildContext) onOpen) => MaterialApp(
  theme: AppTheme.lightTheme,
  home: Builder(
    builder: (context) => Scaffold(
      body: Center(
        child: ElevatedButton(
          onPressed: () => onOpen(context),
          child: const Text('open'),
        ),
      ),
    ),
  ),
);

/// Source with comments removed — prose may describe a forbidden pattern.
String _codeOnly(String source) => source
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

/// The balanced `{...}` body of the first method matching [signature].
///
/// Scoping the confirm/info gate to these bodies is the point: the form
/// category legitimately owns geometry that confirm/info must not.
String _methodBody(String source, String signature) {
  final start = source.indexOf(signature);
  expect(start, greaterThanOrEqualTo(0), reason: '$signature not found');

  // Skip the PARAMETER LIST first: the named-parameter braces are not the
  // method body.
  final signatureOpen = source.indexOf('(', start);
  expect(signatureOpen, greaterThan(start), reason: '$signature has no (');
  var parenDepth = 0;
  var closeParen = -1;
  for (var i = signatureOpen; i < source.length; i++) {
    final ch = source[i];
    if (ch == '(') parenDepth++;
    if (ch == ')') {
      parenDepth--;
      if (parenDepth == 0) {
        closeParen = i;
        break;
      }
    }
  }
  expect(
    closeParen,
    greaterThan(signatureOpen),
    reason: '$signature unbalanced',
  );

  final open = source.indexOf('{', closeParen);
  expect(open, greaterThan(closeParen), reason: '$signature has no body');
  var depth = 0;
  for (var i = open; i < source.length; i++) {
    final ch = source[i];
    if (ch == '{') depth++;
    if (ch == '}') {
      depth--;
      if (depth == 0) return source.substring(open, i + 1);
    }
  }
  fail('unbalanced body for $signature');
}

void main() {
  group('AppDialog positive proof', () {
    testWidgets('confirm resolves true on the confirming action', (
      tester,
    ) async {
      bool? result;
      await tester.pumpWidget(
        _host((context) async {
          result = await AppDialog.confirm(
            context: context,
            title: 'Judul',
            message: 'Pesan',
            confirmLabel: 'Ya',
            cancelLabel: 'Tidak',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      expect(find.text('Judul'), findsOneWidget);
      expect(find.text('Pesan'), findsOneWidget);
      expect(find.text('Tidak'), findsOneWidget);
      await tester.tap(find.text('Ya'));
      await tester.pumpAndSettle();
      expect(result, isTrue);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('cancel resolves false (never null)', (tester) async {
      bool? result;
      await tester.pumpWidget(
        _host((context) async {
          result = await AppDialog.confirm(
            context: context,
            title: 'Judul',
            message: 'Pesan',
            confirmLabel: 'Ya',
            cancelLabel: 'Tidak',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Tidak'));
      await tester.pumpAndSettle();
      expect(result, isFalse);
    });

    testWidgets('a dismissed barrier resolves false', (tester) async {
      bool? result;
      await tester.pumpWidget(
        _host((context) async {
          result = await AppDialog.confirm(
            context: context,
            title: 'Judul',
            message: 'Pesan',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      await tester.tapAt(const Offset(5, 5));
      await tester.pumpAndSettle();
      expect(result, isFalse);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('neutral leaves the confirming fill to the button theme', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.confirm(
            context: context,
            title: 'Judul',
            message: 'Pesan',
            confirmLabel: 'Ya',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      final button = tester.widget<ElevatedButton>(
        find.widgetWithText(ElevatedButton, 'Ya'),
      );
      expect(
        button.style,
        isNull,
        reason: 'the neutral confirming action must inherit the button theme',
      );
    });

    testWidgets('destructive paints the confirming action with scheme.error', (
      tester,
    ) async {
      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.confirm(
            context: context,
            title: 'Hapus',
            message: 'Yakin?',
            confirmLabel: 'Hapus',
            cancelLabel: 'Batal',
            intent: AppDialogIntent.destructive,
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      final scheme = Theme.of(
        tester.element(find.byType(AlertDialog)),
      ).colorScheme;
      final button = tester.widget<ElevatedButton>(
        find.widgetWithText(ElevatedButton, 'Hapus'),
      );
      expect(
        button.style?.backgroundColor?.resolve(const <WidgetState>{}),
        scheme.error,
      );
      expect(
        button.style?.foregroundColor?.resolve(const <WidgetState>{}),
        scheme.onError,
      );
    });

    testWidgets('info closes through its single action', (tester) async {
      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.info(
            context: context,
            title: 'Info',
            message: 'Keterangan',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      expect(find.text('Info'), findsOneWidget);
      expect(find.text('Keterangan'), findsOneWidget);
      await tester.tap(find.text('OK'));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('info can be dismissed through the barrier', (tester) async {
      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.info(
            context: context,
            title: 'Info',
            message: 'Keterangan',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      expect(find.text('Info'), findsOneWidget);
      await tester.tapAt(const Offset(5, 5));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('info accepts custom content', (tester) async {
      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.info(
            context: context,
            title: 'Info',
            content: const Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [Text('Bagian A'), Text('Bagian B')],
            ),
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      expect(find.text('Bagian A'), findsOneWidget);
      expect(find.text('Bagian B'), findsOneWidget);
      await tester.tap(find.text('OK'));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('info bounds long content and scrolls internally', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(400, 640);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.info(
            context: context,
            title: 'Long Info',
            content: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: List<Widget>.generate(
                80,
                (i) => Text('Information line $i'),
              ),
            ),
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      expect(find.text('Long Info'), findsOneWidget);
      // No RenderFlex/layout overflow was thrown on a long payload.
      expect(tester.takeException(), isNull);
      // The framework bounded-scroll contract is active inside the dialog.
      expect(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.byType(Scrollable),
        ),
        findsOneWidget,
      );
      // Still a single-action, dismissible information surface.
      await tester.tap(find.text('OK'));
      await tester.pumpAndSettle();
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('confirm bounds long content and keeps actions usable', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(400, 640);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      bool? result;
      await tester.pumpWidget(
        _host((context) async {
          result = await AppDialog.confirm(
            context: context,
            title: 'Long Confirm',
            content: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: List<Widget>.generate(
                80,
                (i) => Text('Confirmation line $i'),
              ),
            ),
            confirmLabel: 'Ya',
            cancelLabel: 'Tidak',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      expect(find.text('Long Confirm'), findsOneWidget);
      // No RenderFlex/layout overflow was thrown on a long payload.
      expect(tester.takeException(), isNull);
      // The framework bounded-scroll contract is active inside the dialog.
      expect(
        find.descendant(
          of: find.byType(AlertDialog),
          matching: find.byType(Scrollable),
        ),
        findsOneWidget,
      );
      // Both actions stay pinned and usable on the bounded dialog.
      expect(find.text('Tidak'), findsOneWidget);
      await tester.tap(find.text('Ya'));
      await tester.pumpAndSettle();
      expect(result, isTrue);
      expect(find.byType(AlertDialog), findsNothing);
    });

    testWidgets('the long-content probe detects a non-scrollable overflow', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(400, 640);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: Builder(
            builder: (context) => Scaffold(
              body: Center(
                child: ElevatedButton(
                  onPressed: () => showDialog<void>(
                    context: context,
                    builder: (dialogContext) => AlertDialog(
                      title: const Text('Long Info'),
                      content: Column(
                        mainAxisSize: MainAxisSize.min,
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: List<Widget>.generate(
                          80,
                          (i) => Text('Information line $i'),
                        ),
                      ),
                      actions: [
                        TextButton(
                          onPressed: () => Navigator.of(dialogContext).pop(),
                          child: const Text('OK'),
                        ),
                      ],
                    ),
                  ),
                  child: const Text('open'),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      // The probe is sensitive: without `scrollable: true` the same payload
      // overflows. This proves the long-content test above is non-vacuous.
      expect(tester.takeException(), isA<FlutterError>());
    });
  });

  group('AppDialog authority negative gate', () {
    test('the form category owns the shell; confirm/info stay framework', () {
      final source = File(_authorityPath).readAsStringSync();
      // The form category is the ONE owner of its shell, surface, width,
      // header, scroll region and action placement.
      for (final owned in <String>[
        'static Widget form(',
        'static Future<T?> showForm<T>(',
        'class _AppDialogFormShell',
        '_formMaxWidth',
        'surfaceContainerLow',
        'surfaceContainerHighest',
        'SingleChildScrollView',
        'insetPadding:',
      ]) {
        expect(
          source,
          contains(owned),
          reason: 'the form shell must own "$owned"',
        );
      }
      // The two decision categories stay on the framework shell.
      expect(
        RegExp(r'AlertDialog\(').allMatches(source).length,
        2,
        reason: 'confirm and info remain the two AlertDialog categories',
      );
    });

    test('confirm and info leave chrome and geometry to the framework', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      const signatures = <String>[
        'static Future<bool> confirm(',
        'static Future<void> info(',
      ];
      const forbidden = <String>[
        'Colors.',
        'Color(0x',
        'Radius.circular(',
        'BorderRadius',
        'contentPadding:',
        'insetPadding:',
        'shape:',
        'elevation:',
        'fontSize:',
        'AppType',
      ];
      for (final signature in signatures) {
        final body = _methodBody(source, signature);
        expect(
          body,
          contains('AlertDialog('),
          reason: '$signature must use the framework shell',
        );
        expect(
          body,
          contains('scrollable: true'),
          reason: '$signature must keep the bounded-scroll contract',
        );
        for (final token in forbidden) {
          expect(
            body,
            isNot(contains(token)),
            reason: '$signature must not restate "$token"',
          );
        }
      }
      // NON-VACUITY: the forbidden vocabulary DOES exist in the file — it just
      // lives in the form category, outside these two bodies. A gate that
      // forbade nothing would pass silently.
      var outsideConfirmAndInfo = source;
      for (final signature in signatures) {
        outsideConfirmAndInfo = outsideConfirmAndInfo.replaceFirst(
          _methodBody(source, signature),
          '',
        );
      }
      expect(outsideConfirmAndInfo, contains('insetPadding:'));
      expect(outsideConfirmAndInfo, contains('surfaceContainerLow'));
    });

    test(
      'both info and confirm keep the framework bounded-scroll contract',
      () {
        final source = File(_authorityPath).readAsStringSync();
        // Exactly TWO opt-ins: AppDialog.info and AppDialog.confirm share the
        // same bounded-scroll principle. Removing either one turns this gate
        // red — a dialog content area must not overflow merely because caller
        // content is taller than the viewport.
        final scrollableCount = RegExp(
          r'scrollable\s*:\s*true',
        ).allMatches(source).length;
        expect(
          scrollableCount,
          2,
          reason:
              'AppDialog.info and AppDialog.confirm must both opt into bounded '
              'scrolling; removing either reintroduces dialog overflow',
        );
        // The form body is the ONE explicit scroll region, owned separately.
        expect(
          RegExp(r'SingleChildScrollView\(').allMatches(source).length,
          1,
          reason: 'the form body must be exactly one bounded scroll region',
        );
      },
    );

    test('no second Page Info / Help component is introduced', () {
      for (final file in _libDartFiles()) {
        final source = File(file).readAsStringSync();
        for (final name in const [
          'AppInfoDialog',
          'PageInfoDialog',
          'AppInfoSurface',
          'PageInfoSurface',
          'AppHelpDialog',
        ]) {
          expect(
            RegExp('\\bclass\\s+$name\\b').hasMatch(source),
            isFalse,
            reason: '$file introduces a second information authority ($name)',
          );
        }
      }
    });

    test('the dead AppModal authority stays deleted and unexported', () {
      final path = <String>['lib/shared/widgets/app_', 'modal.dart'].join();
      expect(
        File(path).existsSync(),
        isFalse,
        reason: 'AppModal was a zero-consumer competing dialog authority',
      );
      final barrel = File('lib/shared/shared.dart').readAsStringSync();
      expect(
        barrel.contains(<String>['widgets/app_', 'modal.dart'].join()),
        isFalse,
        reason: 'the barrel must not resurrect the dead modal',
      );
      expect(barrel.contains('widgets/app_dialog.dart'), isTrue);
    });

    test('the dead context-extension dialog helpers stay deleted', () {
      final source = File(
        'lib/core/src/utils/extensions/context_extensions.dart',
      ).readAsStringSync();
      for (final dead in <String>[
        'showAlertDialog',
        'showConfirmDialog',
        'showLoadingDialog',
        'hideLoadingDialog',
      ]) {
        expect(
          source.contains(dead),
          isFalse,
          reason: '$dead was a zero-consumer second dialog authority',
        );
      }
    });

    test('the migrated slice carries no raw dialog', () {
      for (final path in _migratedSlice) {
        final source = File(path).readAsStringSync();
        expect(
          source.contains('AlertDialog('),
          isFalse,
          reason: '$path must consume AppDialog, not a raw AlertDialog',
        );
        expect(
          _rawConfirmCountIn(source),
          0,
          reason: '$path must not build a raw confirmation route',
        );
      }
    });

    test('raw showDialog<bool>( never grows (ratchet)', () {
      var total = 0;
      for (final path in _libDartFiles()) {
        if (path == _authorityPath) continue;
        total += _rawConfirmCountIn(File(path).readAsStringSync());
      }
      expect(
        total,
        lessThanOrEqualTo(_rawConfirmCap),
        reason:
            'a new raw confirmation appeared — route it through '
            'AppDialog.confirm instead of calling showDialog<bool> directly',
      );
    });

    test('the ratchet detector can actually fail (negative proof)', () {
      expect(
        _rawConfirmCountIn('final ok = await showDialog<bool>('),
        1,
        reason: 'the detector must catch the raw confirmation route',
      );
      expect(
        _rawConfirmCountIn(
          'final ok = await AppDialog.confirm(context: context, title: x);',
        ),
        0,
        reason: 'the canonical call is not a raw dialog',
      );
    });
  });

  group('minimum dialog law: titles wrap inside the dialog', () {
    const String longTitle =
        'Judul Konfirmasi yang Sangat Panjang Sekali untuk Menguji Wrapping';

    Future<void> openLongTitle(
      WidgetTester tester, {
      required double scale,
      required Future<void> Function(BuildContext context) show,
      ThemeData? theme,
    }) async {
      await tester.binding.setSurfaceSize(const Size(320, 568));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      await tester.pumpWidget(
        MaterialApp(
          theme: theme ?? AppTheme.lightTheme,
          builder: (BuildContext context, Widget? child) => MediaQuery(
            data: MediaQuery.of(
              context,
            ).copyWith(textScaler: TextScaler.linear(scale)),
            child: child!,
          ),
          home: Builder(
            builder: (BuildContext context) => Scaffold(
              body: Center(
                child: ElevatedButton(
                  onPressed: () => show(context),
                  child: const Text('open'),
                ),
              ),
            ),
          ),
        ),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
    }

    void expectTitleInsideDialog(WidgetTester tester) {
      final Rect dialog = tester.getRect(find.byType(Dialog));
      final Rect title = tester.getRect(find.text(longTitle));
      expect(tester.takeException(), isNull, reason: 'title layout overflow');
      expect(
        title.left,
        greaterThanOrEqualTo(dialog.left - 0.01),
        reason: 'title left edge escaped the dialog ($title vs $dialog)',
      );
      expect(
        title.right,
        lessThanOrEqualTo(dialog.right + 0.01),
        reason: 'title right edge escaped the dialog ($title vs $dialog)',
      );
      // A wrapped title still carries its full text — never silently cut.
      expect(find.text(longTitle), findsOneWidget);
    }

    for (final double scale in <double>[1.0, 2.0]) {
      testWidgets('confirm long title stays inside the dialog @scale $scale', (
        tester,
      ) async {
        await openLongTitle(
          tester,
          scale: scale,
          show: (BuildContext context) => AppDialog.confirm(
            context: context,
            title: longTitle,
            message: 'Pesan',
            confirmLabel: 'Ya',
            cancelLabel: 'Tidak',
          ),
        );
        expectTitleInsideDialog(tester);
        final Rect dialog = tester.getRect(find.byType(Dialog));
        for (final Finder action in <Finder>[
          find.text('Tidak'),
          find.text('Ya'),
        ]) {
          expect(
            tester.getRect(action).right,
            lessThanOrEqualTo(dialog.right + 0.01),
            reason: 'action escaped the dialog',
          );
        }
      });

      testWidgets('info long title stays inside the dialog @scale $scale', (
        tester,
      ) async {
        await openLongTitle(
          tester,
          scale: scale,
          show: (BuildContext context) => AppDialog.info(
            context: context,
            title: longTitle,
            message: 'Keterangan',
          ),
        );
        expectTitleInsideDialog(tester);
      });
    }

    testWidgets('dark mode: theme surface and the title stays inside', (
      tester,
    ) async {
      await openLongTitle(
        tester,
        scale: 1.0,
        theme: AppTheme.darkTheme,
        show: (BuildContext context) => AppDialog.confirm(
          context: context,
          title: longTitle,
          message: 'Pesan',
          confirmLabel: 'Ya',
          cancelLabel: 'Tidak',
        ),
      );
      expectTitleInsideDialog(tester);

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

  group('AppDialog.form — the ONE editable-form shell', () {
    const consumers = <String>[
      'lib/domains/user/profile/presentation/widgets/'
          'add_edit_bank_account_dialog.dart',
      'lib/domains/user/profile/presentation/widgets/'
          'phone_verification_dialog.dart',
      'lib/domains/social/comment/presentation/screens/discussion_screen.dart',
    ];

    test('all active consumers use the category and own no shell', () {
      // The canonical route lives in `AppDialog.showForm`.
      const showFormHosts = <String, String>{
        'lib/domains/user/profile/presentation/widgets/'
                'add_edit_bank_account_dialog.dart':
            'lib/domains/user/profile/'
            'presentation/widgets/add_edit_bank_account_dialog.dart',
        'lib/domains/user/profile/presentation/widgets/'
                'phone_verification_dialog.dart':
            'lib/domains/user/profile/'
            'presentation/widgets/phone_verification_dialog.dart',
        'lib/domains/social/comment/presentation/screens/'
                'discussion_screen.dart':
            'lib/domains/social/comment/presentation/screens/'
            'discussion_screen.dart',
      };
      for (final path in consumers) {
        final source = File(path).readAsStringSync();
        expect(
          source,
          contains('AppDialog.form('),
          reason: '$path must build through AppDialog.form',
        );
        expect(
          File(showFormHosts[path]!).readAsStringSync(),
          contains('AppDialog.showForm'),
          reason: '$path must open through the canonical dialog route',
        );
        for (final forbidden in <String>[
          'AlertDialog(',
          'showDialog(',
          'insetPadding:',
          'screenWidth * 0.85',
          'maxWidth',
        ]) {
          expect(
            source,
            isNot(contains(forbidden)),
            reason: '$path still re-decides "$forbidden"',
          );
        }
        expect(
          RegExp(r'[^A-Za-z]Dialog\s*\(').hasMatch(source),
          isFalse,
          reason: '$path still renders a raw Dialog shell',
        );
      }
    });

    test('the host screens own no raw form route', () {
      const hosts = <String>[
        'lib/domains/user/profile/presentation/screens/bank_account_screen.dart',
      ];
      for (final path in hosts) {
        final source = File(path).readAsStringSync();
        expect(
          source,
          isNot(contains('showDialog(')),
          reason: '$path must open the form through the consumer/authority',
        );
      }
      expect(
        File(hosts[0]).readAsStringSync(),
        contains('AddEditBankAccountDialog.show'),
      );
    });

    test('the comment editor has no duplicate field label', () {
      final source = File(consumers[2]).readAsStringSync();
      expect(
        source,
        isNot(contains("labelText: 'Komentar'")),
        reason: 'the header title already says "Edit Komentar"',
      );
      expect(
        source,
        contains('discussionComposerHint'),
        reason: 'the helpful in-field hint stays',
      );
    });

    test('the OTP boxes inherit the canonical field chrome', () {
      final source = File(
        'lib/domains/user/profile/presentation/widgets/phone_verification/'
        'otp_input_field.dart',
      ).readAsStringSync();
      expect(source, contains('contentPadding: EdgeInsets.zero'));
      expect(source, isNot(contains('fillColor')));
      expect(source, isNot(contains('BorderSide')));
      expect(source, isNot(contains('OutlineInputBorder')));
    });

    testWidgets(
      'panel tone, field fill, scroll body and pinned actions are authority',
      (tester) async {
        tester.view.physicalSize = const Size(1080, 2400);
        tester.view.devicePixelRatio = 3.0;
        addTearDown(tester.view.reset);

        await tester.pumpWidget(
          _host((context) async {
            await AppDialog.showForm<void>(
              context: context,
              builder: (_) => AppDialog.form(
                title: 'Form',
                body: Column(
                  children: [
                    const AppTextField(
                      labelText: 'Catatan',
                      hintText: 'Tulis catatan',
                      maxLines: 4,
                    ),
                    ...List<Widget>.generate(40, (i) => Text('baris $i')),
                  ],
                ),
                actions: TextButton(
                  onPressed: () {},
                  child: const Text('Simpan'),
                ),
              ),
            );
          }),
        );
        await tester.tap(find.text('open'));
        await tester.pumpAndSettle();

        final scheme = Theme.of(
          tester.element(find.byType(Dialog)),
        ).colorScheme;
        // The tonal separation that makes a field well visible.
        expect(scheme.surfaceContainerLow, isNot(scheme.surfaceContainerHigh));

        final panelColors = tester
            .widgetList<Container>(
              find.descendant(
                of: find.byType(Dialog),
                matching: find.byType(Container),
              ),
            )
            .map((c) => (c.decoration as BoxDecoration?)?.color)
            .whereType<Color>();
        expect(panelColors, contains(scheme.surfaceContainerLow));
        expect(panelColors, contains(scheme.surfaceContainerHighest));

        final decorator = tester.widget<InputDecorator>(
          find.descendant(
            of: find.byType(AppTextField),
            matching: find.byType(InputDecorator),
          ),
        );
        expect(
          decorator.decoration.fillColor ??
              AppTheme.lightTheme.inputDecorationTheme.fillColor,
          scheme.surfaceContainerHigh,
        );

        // Body is bounded and actually scrolls.
        final scroll = find.descendant(
          of: find.byType(Dialog),
          matching: find.byType(SingleChildScrollView),
        );
        expect(scroll, findsOneWidget);
        final position = tester
            .state<ScrollableState>(
              find
                  .descendant(of: scroll, matching: find.byType(Scrollable))
                  .first,
            )
            .position;
        expect(position.maxScrollExtent, greaterThan(0));

        // Actions are pinned outside the scroll region.
        final action = find.widgetWithText(TextButton, 'Simpan');
        expect(action, findsOneWidget);
        expect(
          tester.getRect(action).bottom,
          lessThanOrEqualTo(tester.getRect(find.byType(Dialog)).bottom),
        );
        await tester.drag(scroll, const Offset(0, -300));
        await tester.pumpAndSettle();
        expect(action, findsOneWidget);
      },
    );
  });
}

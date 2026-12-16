// SCOPE 7 — DIALOG THEME + RAW-DIALOG CONTRACT.
//
// CANONICAL TRUTH:
//   * `lib/shared/widgets/app_dialog.dart` is the ONE generic dialog
//     compositor. `dialogTheme` is the ONE surface/shape authority for it.
//   * Generic dialogs use r20; the form ceiling is 500 px.
//   * `AppDialog.loading` is non-dismissible and closed only through
//     `AppDialogLoadingHandle`.
//   * Raw `showDialog` / `AlertDialog` / `Dialog` outside the authority are
//     bespoke exceptions and must match the explicit per-file allowlist.
//
// The negative half is the point: a new raw dialog, a second compositor, a
// local shell override, `FullScreenLoading`, or a reintroduced 340 px form
// authority turns this suite red.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

const String _authorityPath = 'lib/shared/widgets/app_dialog.dart';

/// One bespoke raw-dialog exception. Counts are per CATEGORY, not just per
/// file, so adding a new dialog to an already-listed file still fails.
class _RawDialogAllowance {
  const _RawDialogAllowance({
    required this.showDialog,
    required this.alertDialog,
    required this.dialogWidget,
    required this.rawConfirm,
    required this.reason,
  });

  final int showDialog;
  final int alertDialog;
  final int dialogWidget;
  final int rawConfirm;
  final String reason;
}

/// Scope 7 baseline, audited from the current filesystem. This is the ONLY
/// place a raw dialog may live outside `AppDialog`.
const Map<String, _RawDialogAllowance> _rawDialogAllowlist =
    <String, _RawDialogAllowance>{
      'lib/domains/chat/chat/presentation/widgets/message_bubble.dart':
          _RawDialogAllowance(
            showDialog: 1,
            alertDialog: 0,
            dialogWidget: 0,
            rawConfirm: 0,
            reason: 'fullscreen MediaViewerWidget scrim dialog',
          ),
      'lib/domains/commerce/catalog/shared/presentation/widgets/'
          'commerce_detail_media.dart': _RawDialogAllowance(
        showDialog: 1,
        alertDialog: 0,
        dialogWidget: 0,
        rawConfirm: 0,
        reason: 'fullscreen MediaViewerWidget scrim dialog',
      ),
      'lib/domains/social/comment/presentation/widgets/comment_card.dart':
          _RawDialogAllowance(
            showDialog: 1,
            alertDialog: 0,
            dialogWidget: 0,
            rawConfirm: 0,
            reason: 'fullscreen MediaViewerWidget scrim dialog',
          ),
      'lib/domains/commerce/catalog/auction/presentation/widgets/'
          'auction_wheel_time_picker.dart': _RawDialogAllowance(
        showDialog: 1,
        alertDialog: 1,
        dialogWidget: 0,
        rawConfirm: 0,
        reason: 'bespoke wheel time picker (complex form control)',
      ),
      'lib/domains/system/notification/services/'
          'notification_navigation_service.dart': _RawDialogAllowance(
        showDialog: 2,
        alertDialog: 2,
        dialogWidget: 0,
        rawConfirm: 0,
        reason: 'announcement/maintenance modals with icon title rows',
      ),
      'lib/domains/user/preference/seller/presentation/widgets/'
          'withdraw_dialog.dart': _RawDialogAllowance(
        showDialog: 1,
        alertDialog: 4,
        dialogWidget: 0,
        rawConfirm: 1,
        reason: 'bespoke withdrawal gate + verification surface',
      ),
      'lib/shared/widgets/external_link_interstitial.dart': _RawDialogAllowance(
        showDialog: 1,
        alertDialog: 1,
        dialogWidget: 0,
        rawConfirm: 1,
        reason: 'branded external-link interstitial (r16 security surface)',
      ),
      'lib/domains/commerce/transaction/order/presentation/screens/'
          'order_detail/resolution_case_dialog.dart': _RawDialogAllowance(
        showDialog: 1,
        alertDialog: 0,
        dialogWidget: 0,
        rawConfirm: 0,
        reason: 'bespoke canonical Resolution Case intake form',
      ),
      'lib/domains/commerce/transaction/order/presentation/screens/'
          'order_detail/resolution_case_detail_dialog.dart':
          _RawDialogAllowance(
            showDialog: 1,
            alertDialog: 1,
            dialogWidget: 0,
            rawConfirm: 0,
            reason: 'bespoke canonical Resolution Case detail surface',
          ),
      'lib/domains/commerce/transaction/order/presentation/screens/'
          'order_detail/seller_resolution_response_dialog.dart':
          _RawDialogAllowance(
            showDialog: 1,
            alertDialog: 0,
            dialogWidget: 0,
            rawConfirm: 0,
            reason: 'bespoke seller Resolution response form',
          ),
    };

final RegExp _showDialogPattern = RegExp(r'\bshowDialog\s*[<(]');
final RegExp _alertDialogPattern = RegExp(r'\bAlertDialog\s*\(');
final RegExp _dialogWidgetPattern = RegExp(r'(?<![A-Za-z0-9_])Dialog\s*\(');
final RegExp _rawConfirmPattern = RegExp(r'\bshowDialog\s*<\s*bool\s*>');

List<File> _libDartFiles() => Directory('lib')
    .listSync(recursive: true)
    .whereType<File>()
    .where((file) => file.path.endsWith('.dart'))
    .toList();

String _normalise(String path) => path.replaceAll(r'\', '/');

/// Source with comments removed — prose may name a forbidden pattern.
String _codeOnly(String source) => source
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

int _count(String source, RegExp pattern) => pattern.allMatches(source).length;

int _showDialogCount(String source) => _count(source, _showDialogPattern);
int _alertDialogCount(String source) => _count(source, _alertDialogPattern);
int _dialogWidgetCount(String source) => _count(source, _dialogWidgetPattern);
int _rawConfirmCount(String source) => _count(source, _rawConfirmPattern);

/// The parameter list of a method, starting at its first `(`.
String _parameters(String source, String signature) {
  final start = source.indexOf(signature);
  expect(start, greaterThanOrEqualTo(0), reason: '$signature not found');
  final open = source.indexOf('(', start);
  var depth = 0;
  for (var i = open; i < source.length; i++) {
    if (source[i] == '(') depth++;
    if (source[i] == ')') {
      depth--;
      if (depth == 0) return source.substring(open, i + 1);
    }
  }
  fail('unbalanced parameter list for $signature');
}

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

void _expectR20Dialog(WidgetTester tester) {
  // `Dialog.shape` is the constructor argument (null here); the resolved
  // shape lives on the Material the framework builds inside the dialog.
  final Material material = tester.widget<Material>(_dialogMaterial(tester));
  final ShapeBorder? shape = material.shape;
  expect(
    shape,
    isA<RoundedRectangleBorder>(),
    reason: 'the generic dialog shell must inherit the theme shape',
  );
  expect(
    (shape! as RoundedRectangleBorder).borderRadius,
    const BorderRadius.all(Radius.circular(AppShape.r20)),
    reason: 'the generic dialog radius is r20',
  );
}

/// The framework's `Dialog` widget fills the route; the painted panel is the
/// first [Material] inside it.
Finder _dialogMaterial(WidgetTester tester) => find
    .descendant(of: find.byType(Dialog), matching: find.byType(Material))
    .first;

void main() {
  group('Scope 7 — theme authority', () {
    test('dialogTheme owns surface + r20 shape in light and dark', () {
      for (final ThemeData theme in <ThemeData>[
        AppTheme.lightTheme,
        AppTheme.darkTheme,
      ]) {
        expect(
          theme.dialogTheme.backgroundColor,
          theme.colorScheme.surfaceContainerHigh,
        );
        expect(
          (theme.dialogTheme.shape! as RoundedRectangleBorder).borderRadius,
          const BorderRadius.all(Radius.circular(AppShape.r20)),
        );
      }
    });

    test('the authority restates no local dialog shell shape', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      // Shape comes from dialogTheme. The form shell may keep its transparent
      // surface and inset, but not a competing RoundedRectangleBorder.
      expect(source, isNot(contains('RoundedRectangleBorder')));
      expect(source, isNot(contains('elevation:')));
      expect(source, contains('shape: dialogTheme.shape'));
    });

    test('the generic API accepts no shell overrides from consumers', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      const signatures = <String>[
        'static AppDialogLoadingHandle loading(',
        'static Future<bool> confirm(',
        'static Future<void> info(',
        'static Widget form(',
        'static Future<T?> showForm<T>(',
      ];
      const forbidden = <String>[
        'ShapeBorder',
        'BorderRadius',
        'elevation',
        'insetPadding',
        'backgroundColor',
        'fontSize',
        'AppType',
      ];
      for (final signature in signatures) {
        final parameters = _parameters(source, signature);
        for (final token in forbidden) {
          expect(
            parameters,
            isNot(contains(token)),
            reason: '$signature must not expose "$token"',
          );
        }
      }
    });

    test('form authority is 500 px and the old 340 token is gone', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      expect(source, contains('_formMaxWidth = 500'));
      expect(source, contains('maxWidth: AppDialog._formMaxWidth'));
      expect(source, isNot(contains('340')));
      expect(
        source,
        isNot(contains('AppPostSize.dialogWidth')),
        reason: 'the form ceiling is not the retired 340 content token',
      );
      final theme = File(
        'lib/core/src/theme/app_theme.dart',
      ).readAsStringSync();
      expect(
        theme,
        isNot(contains('dialogWidth')),
        reason: 'AppPostSize.dialogWidth was a dead 340 authority',
      );
      for (final file in _libDartFiles()) {
        expect(
          _codeOnly(file.readAsStringSync()),
          isNot(contains('dialogWidth')),
          reason:
              '${_normalise(file.path)} still consumes AppPostSize.dialogWidth',
        );
      }
    });

    test('no consumer owns a local dialog theme', () {
      final offenders = <String>[];
      for (final file in _libDartFiles()) {
        final path = _normalise(file.path);
        if (path == 'lib/core/src/theme/app_theme.dart') continue;
        if (RegExp(
          r'\bDialogThemeData\s*\(|\bDialogTheme\s*\(',
        ).hasMatch(_codeOnly(file.readAsStringSync()))) {
          offenders.add(path);
        }
      }
      expect(
        offenders,
        isEmpty,
        reason:
            'the only dialog theme is `dialogTheme` in app_theme.dart; '
            '${offenders.join(', ')} creates a competing one',
      );
    });

    test('no second generic dialog compositor exists', () {
      final forbiddenFiles = <String>{
        'app_dialog2.dart',
        'app_modal.dart',
        'form_dialog.dart',
        'app_form_dialog.dart',
        'generic_dialog.dart',
        'app_dialog_shell.dart',
        'app_dialog_host.dart',
        'app_dialog_family.dart',
      };
      final forbiddenClasses = <String>[
        'AppDialog2',
        'AppModal',
        'FormDialog',
        'AppFormDialog',
        'GenericDialog',
        'AppDialogShell',
        'AppDialogHost',
        'AppDialogFamily',
      ];
      var appDialogDeclarations = 0;
      for (final file in _libDartFiles()) {
        final path = _normalise(file.path);
        final basename = path.split('/').last;
        expect(
          forbiddenFiles.contains(basename),
          isFalse,
          reason: '$path is a competing generic dialog file',
        );
        final source = _codeOnly(file.readAsStringSync());
        for (final name in forbiddenClasses) {
          expect(
            RegExp('\\bclass\\s+$name\\b').hasMatch(source),
            isFalse,
            reason: '$path introduces a second generic compositor ($name)',
          );
        }
        if (RegExp(r'\bclass\s+AppDialog\b').hasMatch(source)) {
          appDialogDeclarations++;
          expect(
            path,
            _authorityPath,
            reason: 'only the canonical file may declare AppDialog',
          );
        }
      }
      expect(appDialogDeclarations, 1);
    });

    test('FullScreenLoading stays purged', () {
      for (final file in _libDartFiles()) {
        final path = _normalise(file.path);
        expect(
          path.toLowerCase().contains('full_screen_loading'),
          isFalse,
          reason: '$path resurrects the purged wrapper file',
        );
        expect(
          _codeOnly(file.readAsStringSync()),
          isNot(contains('FullScreenLoading')),
          reason: '$path references the purged FullScreenLoading wrapper',
        );
      }
    });
  });

  group('Scope 7 — raw dialog allowlist + ratchet', () {
    test('every raw dialog matches its explicit per-file allowance', () {
      final offenders = <String>[];
      var totalShow = 0;
      var totalAlert = 0;
      var totalDialog = 0;
      var totalConfirm = 0;

      for (final file in _libDartFiles()) {
        final path = _normalise(file.path);
        if (path == _authorityPath) continue;
        final source = _codeOnly(file.readAsStringSync());
        final showDialog = _showDialogCount(source);
        final alertDialog = _alertDialogCount(source);
        final dialogWidget = _dialogWidgetCount(source);
        final rawConfirm = _rawConfirmCount(source);
        if (showDialog + alertDialog + dialogWidget + rawConfirm == 0) {
          continue;
        }

        final allowance = _rawDialogAllowlist[path];
        if (allowance == null) {
          offenders.add('$path is not in the raw-dialog allowlist');
          continue;
        }
        if (showDialog != allowance.showDialog ||
            alertDialog != allowance.alertDialog ||
            dialogWidget != allowance.dialogWidget ||
            rawConfirm != allowance.rawConfirm) {
          offenders.add(
            '$path counts changed: '
            'showDialog=$showDialog/${allowance.showDialog}, '
            'AlertDialog=$alertDialog/${allowance.alertDialog}, '
            'Dialog=$dialogWidget/${allowance.dialogWidget}, '
            'showDialog<bool>=$rawConfirm/${allowance.rawConfirm}',
          );
        }
        totalShow += showDialog;
        totalAlert += alertDialog;
        totalDialog += dialogWidget;
        totalConfirm += rawConfirm;
      }

      expect(offenders, isEmpty, reason: offenders.join('\n'));

      final expectedShow = _rawDialogAllowlist.values.fold<int>(
        0,
        (sum, entry) => sum + entry.showDialog,
      );
      final expectedAlert = _rawDialogAllowlist.values.fold<int>(
        0,
        (sum, entry) => sum + entry.alertDialog,
      );
      final expectedDialog = _rawDialogAllowlist.values.fold<int>(
        0,
        (sum, entry) => sum + entry.dialogWidget,
      );
      final expectedConfirm = _rawDialogAllowlist.values.fold<int>(
        0,
        (sum, entry) => sum + entry.rawConfirm,
      );
      expect(totalShow, expectedShow, reason: 'raw showDialog ratchet moved');
      expect(
        totalAlert,
        expectedAlert,
        reason: 'raw AlertDialog ratchet moved',
      );
      expect(totalDialog, expectedDialog, reason: 'raw Dialog ratchet moved');
      expect(totalConfirm, expectedConfirm, reason: 'raw bool ratchet moved');
    });

    test('the allowlist is specific, justified, and not stale', () {
      for (final entry in _rawDialogAllowlist.entries) {
        expect(
          File(entry.key).existsSync(),
          isTrue,
          reason: '${entry.key} no longer exists — remove its allowance',
        );
        expect(
          entry.value.reason.trim(),
          isNotEmpty,
          reason: '${entry.key} needs an explicit reason',
        );
        final source = _codeOnly(File(entry.key).readAsStringSync());
        expect(
          _showDialogCount(source) +
              _alertDialogCount(source) +
              _dialogWidgetCount(source),
          greaterThan(0),
          reason: '${entry.key} has no raw dialog — remove its allowance',
        );
      }
    });

    test('the detector is non-vacuous', () {
      const probe =
          'await showDialog<bool>(... AlertDialog(... Dialog(... '
          'showDialog<void>(...';
      expect(_showDialogCount(probe), 2);
      expect(_alertDialogCount(probe), 1);
      expect(_dialogWidgetCount(probe), 1);
      expect(_rawConfirmCount(probe), 1);
      expect(
        _dialogWidgetCount('class _ExternalLinkDialog extends StatelessWidget'),
        0,
        reason: 'a dialog CLASS is not a dialog SHELL',
      );
    });

    test('generic consumers own no competing raw dialog shell', () {
      final offenders = <String>[];
      for (final file in _libDartFiles()) {
        final path = _normalise(file.path);
        if (path == _authorityPath) continue;
        // Files with an allowlisted bespoke dialog are handled by the exact
        // per-file counts above; every other generic consumer must be clean.
        if (_rawDialogAllowlist.containsKey(path)) continue;
        final source = _codeOnly(file.readAsStringSync());
        final usesGeneric = RegExp(
          r'AppDialog\.(confirm|info|form|showForm|loading)\(',
        ).hasMatch(source);
        if (!usesGeneric) continue;
        if (_showDialogCount(source) > 0 ||
            _alertDialogCount(source) > 0 ||
            _dialogWidgetCount(source) > 0) {
          offenders.add('$path composes a raw dialog beside AppDialog');
        }
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });

    test('bespoke form/media/wheel/dispute/withdraw surfaces stay bespoke', () {
      for (final path in const <String>[
        'lib/domains/commerce/catalog/auction/presentation/widgets/'
            'auction_wheel_time_picker.dart',
        'lib/domains/commerce/catalog/shared/presentation/widgets/'
            'commerce_detail_media.dart',
        'lib/domains/user/preference/seller/presentation/widgets/'
            'withdraw_dialog.dart',
      ]) {
        expect(
          _rawDialogAllowlist.containsKey(path),
          isTrue,
          reason: '$path must remain an allowed bespoke surface',
        );
      }
    });
  });

  group('Scope 7 — canonical loading + info + form contract', () {
    test('loading is non-dismissible and owns an exact-route handle', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      expect(source, contains('barrierDismissible: false'));
      expect(source, contains('canPop: false'));
      expect(source, contains('class AppDialogLoadingHandle'));
      expect(source, contains('_route.isActive'));
      expect(source, contains('_route.isCurrent'));
      expect(source, contains('_navigator.removeRoute(_route)'));
    });

    test('info keeps the official secondary action', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      final parameters = _parameters(source, 'static Future<void> info(');
      expect(parameters, contains('String? secondaryLabel'));
      expect(parameters, contains('VoidCallback? onSecondary'));
    });

    test('simple forms stay on form/showForm', () {
      final source = _codeOnly(File(_authorityPath).readAsStringSync());
      expect(source, contains('static Widget form('));
      expect(source, contains('static Future<T?> showForm<T>('));
    });
  });

  group('Scope 7 — rendered geometry', () {
    testWidgets('confirm renders the r20 theme shell', (tester) async {
      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.confirm(
            context: context,
            title: 'Konfirmasi',
            message: 'Pesan',
            confirmLabel: 'Ya',
            cancelLabel: 'Batal',
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();
      _expectR20Dialog(tester);
      expect(find.byType(AlertDialog), findsOneWidget);
    });

    testWidgets('info renders the r20 theme shell', (tester) async {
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
      _expectR20Dialog(tester);
      expect(find.byType(AlertDialog), findsOneWidget);
    });

    testWidgets('form caps at 500 px on a wide viewport', (tester) async {
      tester.view.physicalSize = const Size(1200, 900);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.showForm<void>(
            context: context,
            builder: (_) => AppDialog.form(
              title: 'Form',
              body: const SizedBox(width: 900, height: 20),
              actions: const SizedBox.shrink(),
            ),
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      _expectR20Dialog(tester);
      final Rect dialog = tester.getRect(_dialogMaterial(tester));
      expect(
        dialog.width,
        lessThanOrEqualTo(500.01),
        reason: 'the form ceiling is 500 px (got ${dialog.width})',
      );
      expect(
        dialog.width,
        greaterThanOrEqualTo(499),
        reason: 'the wide-viewport form should reach, not exceed, the ceiling',
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets('form stays responsive and overflow-free on a phone', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(320, 568);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        _host((context) async {
          await AppDialog.showForm<void>(
            context: context,
            builder: (_) => AppDialog.form(
              title: 'Form',
              body: const SizedBox(width: 900, height: 20),
              actions: const SizedBox.shrink(),
            ),
          );
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pumpAndSettle();

      final Rect dialog = tester.getRect(_dialogMaterial(tester));
      expect(dialog.width, lessThanOrEqualTo(320));
      expect(dialog.width, greaterThan(0));
      expect(tester.takeException(), isNull);
    });

    testWidgets('loading message panel follows the dialog surface + r20', (
      tester,
    ) async {
      late AppDialogLoadingHandle handle;
      await tester.pumpWidget(
        _host((context) async {
          handle = AppDialog.loading(context: context, message: 'Memuat...');
        }),
      );
      await tester.tap(find.text('open'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      final Card card = tester.widget<Card>(find.byType(Card));
      final ThemeData theme = AppTheme.lightTheme;
      expect(card.color, theme.dialogTheme.backgroundColor);
      expect(
        (card.shape! as RoundedRectangleBorder).borderRadius,
        const BorderRadius.all(Radius.circular(AppShape.r20)),
      );

      handle.close();
      await tester.pumpAndSettle();
    });
  });
}

// INPUT / FORM FOUNDATION — convergence contract (Pass 2, owner-locked).
//
// Positive proof: the theme owns every ordinary field state (normal/focused/
// disabled/error/focused-error + label/helper/error/icon), the search factory
// is one flat filled borderless spec, and selection controls resolve their
// selected/disabled inks from the theme.
//
// Negative proof: the competing producers the audit found are gone — no second
// generic field wrapper, no second password producer, no local editable-search
// decoration, no local selection colours, no duplicate username or
// confirm-password rule, no vestigial validation model.
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/app_field_label.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

import '../../support/theme_authority_gate.dart';

const _authPasswordField =
    'lib/domains/user/identity/authentication/presentation/shared/widgets/auth_password_field.dart';
const _authFormState =
    'lib/domains/user/identity/authentication/presentation/shared/models/auth_form_state.dart';
const _signUp =
    'lib/domains/user/identity/authentication/presentation/screens/sign_up_screen.dart';
const _signIn =
    'lib/domains/user/identity/authentication/presentation/screens/sign_in_screen.dart';
const _security =
    'lib/domains/user/profile/presentation/screens/security_screen.dart';
const _sellerUpgrade =
    'lib/domains/user/preference/seller/presentation/screens/seller_upgrade_wizard_screen.dart';

/// Every ordinary flat editable search field must consume the one factory.
const _searchConsumers = <String>[
  'lib/features/search/search/presentation/widgets/global_search_bar.dart',
  'lib/shared/widgets/app_bottom_sheet_list_selection.dart',
  'lib/domains/social/follow/presentation/screens/follow_list_screen.dart',
  'lib/domains/chat/chat/presentation/screens/new_chat_screen.dart',
  'lib/shared/widgets/user_search_bottom_sheet.dart',
  'lib/domains/chat/chat/presentation/screens/chat_list_screen.dart',
  'lib/domains/system/support/presentation/screens/help_center_screen.dart',
];

/// Deliberate non-consumers: a map overlay, a tappable navigation pill, the
/// composer, and domain pickers are NOT flat editable search fields.
const _searchExceptions = <String>[
  'lib/shared/widgets/map_picker/map_picker_widgets.dart',
  'lib/features/home/presentation/widgets/main_app_bar.dart',
];

String _read(String path) => File(path).readAsStringSync();

/// Finds the first span whose literal text is [text] (the label marker lives
/// inside a nested TextSpan).
TextSpan? _spanWithText(InlineSpan span, String text) {
  if (span is! TextSpan) return null;
  if (span.text == text) return span;
  for (final child in span.children ?? const <InlineSpan>[]) {
    final found = _spanWithText(child, text);
    if (found != null) return found;
  }
  return null;
}

/// First concrete colour in a span tree (the rendered paragraph keeps colour on
/// a nested span, not necessarily on the root).
Color? _firstSpanColor(InlineSpan span) {
  if (span is! TextSpan) return null;
  if (span.style?.color != null) return span.style!.color;
  for (final child in span.children ?? const <InlineSpan>[]) {
    final found = _firstSpanColor(child);
    if (found != null) return found;
  }
  return null;
}

/// True when any `InputDecoration(...)` block in [source] carries a label.
/// The label belongs to [AppFieldLabel] above the field, never to the
/// decoration.
bool _inputDecorationHasLabel(String source) {
  const opener = 'InputDecoration(';
  final label = RegExp(r'(?<![A-Za-z])label(?:Text)?\s*:');
  var from = 0;
  while (true) {
    final idx = source.indexOf(opener, from);
    if (idx < 0) return false;
    var depth = 0;
    var end = idx + opener.length - 1;
    for (; end < source.length; end++) {
      final ch = source[end];
      if (ch == '(') depth++;
      if (ch == ')') {
        depth--;
        if (depth == 0) break;
      }
    }
    final block = source.substring(idx, end + 1);
    if (label.hasMatch(block)) return true;
    from = idx + opener.length;
  }
}

void main() {
  group('form-field state authority (theme)', () {
    for (final mode in <String, ThemeData>{
      'light': AppTheme.lightTheme,
      'dark': AppTheme.darkTheme,
    }.entries) {
      test(
        '${mode.key}: error / focused-error / disabled borders are owned',
        () {
          final scheme = mode.value.colorScheme;
          final d = mode.value.inputDecorationTheme;

          final errorBorder = d.errorBorder! as OutlineInputBorder;
          expect(errorBorder.borderSide.color, scheme.error);
          expect(errorBorder.borderRadius, AppShape.containerRadius);

          final focusedError = d.focusedErrorBorder! as OutlineInputBorder;
          expect(focusedError.borderSide.color, scheme.error);
          expect(focusedError.borderSide.width, AppMetrics.focusedBorderWidth);

          final disabled = d.disabledBorder! as OutlineInputBorder;
          expect(
            disabled.borderSide.color,
            scheme.onSurface.withValues(alpha: 0.12),
          );
        },
      );

      test('${mode.key}: helper / error / icon states are owned', () {
        final scheme = mode.value.colorScheme;
        final d = mode.value.inputDecorationTheme;
        // OWNER DECISION 2026-10-24: label above, hint inside. The field
        // authority owns NO label grammar — a standard field must never ask
        // InputDecoration to place or float a label.
        expect(d.labelStyle, isNull);
        expect(d.floatingLabelStyle, isNull);
        expect(d.helperStyle?.color, scheme.onSurfaceVariant);
        expect(d.errorStyle?.color, scheme.error);
        expect(d.prefixIconColor, scheme.onSurfaceVariant);
        expect(d.suffixIconColor, scheme.onSurfaceVariant);
        expect(d.constraints?.minHeight, AppPostSize.control);
      });

      test('${mode.key}: selection controls resolve their inks from theme', () {
        final scheme = mode.value.colorScheme;
        final theme = mode.value;
        expect(
          theme.checkboxTheme.fillColor?.resolve({WidgetState.selected}),
          scheme.primary,
        );
        expect(
          theme.checkboxTheme.fillColor?.resolve({WidgetState.disabled}),
          scheme.onSurface.withValues(alpha: 0.38),
        );
        expect(
          theme.radioTheme.fillColor?.resolve({WidgetState.selected}),
          scheme.primary,
        );
        expect(
          theme.switchTheme.trackColor?.resolve({WidgetState.selected}),
          scheme.primary,
        );
        expect(
          theme.switchTheme.thumbColor?.resolve({WidgetState.selected}),
          scheme.onPrimary,
        );
      });

      test('${mode.key}: searchDecoration is one filled borderless spec', () {
        final scheme = mode.value.colorScheme;
        final d = AppTheme.searchDecoration(scheme, hintText: 'x');
        expect(d.filled, isTrue);
        expect(d.fillColor, scheme.surfaceContainerHigh);
        final border = d.border! as OutlineInputBorder;
        expect(border.borderSide, BorderSide.none);
        expect(
          border.borderRadius,
          const BorderRadius.all(Radius.circular(AppShape.r12)),
        );
        expect(d.contentPadding, AppMetrics.inputPadding);
      });
    }
  });

  group('positive widget proof: field states', () {
    testWidgets('readOnly shows the value without the disabled look', (
      tester,
    ) async {
      final controller = TextEditingController(text: 'immutable');
      addTearDown(controller.dispose);
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: AppTextField(
              controller: controller,
              labelText: 'Username',
              readOnly: true,
            ),
          ),
        ),
      );
      final field = tester.widget<TextField>(find.byType(TextField));
      expect(field.readOnly, isTrue);
      expect(field.enabled, isTrue, reason: 'read-only is not disabled');
    });

    testWidgets('disabled field reports enabled:false', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: const Scaffold(
            body: AppTextField(labelText: 'Locked', enabled: false),
          ),
        ),
      );
      final field = tester.widget<TextField>(find.byType(TextField));
      expect(field.enabled, isFalse);
    });

    testWidgets('server error rides the canonical error slot', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: const Scaffold(
            body: AppTextField(
              labelText: 'Email',
              errorText: 'sudah terdaftar',
            ),
          ),
        ),
      );
      expect(find.text('sudah terdaftar'), findsOneWidget);
    });
  });

  group('negative proof: one generic field producer', () {
    test('no second generic wrapper class and no AuthTextField file', () {
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        if (_read(path).contains('class AuthTextField')) offenders.add(path);
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
      expect(
        File(
          'lib/domains/user/identity/authentication/presentation/shared/widgets/auth_text_field.dart',
        ).existsSync(),
        isFalse,
      );
    });

    test('no AppTextField.password / isPassword path survives lib-wide', () {
      // `isPasswordVisible` is the auth password field's visibility flag and is
      // legitimate; the purged path is the bare `isPassword` named parameter
      // that AppTextField used to own.
      final purged = RegExp(r'isPassword(?!Visible)');
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        final code = _read(
          path,
        ).split('\n').where((l) => !l.trimLeft().startsWith('//')).join('\n');
        if (code.contains('AppTextField.password') || purged.hasMatch(code)) {
          offenders.add(path);
        }
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });
  });

  group('negative proof: password authority', () {
    test('one password producer, canonical Indonesian toggle semantics', () {
      final src = _read(_authPasswordField);
      expect(src.contains('l10n.showPassword'), isTrue);
      expect(src.contains('l10n.hidePassword'), isTrue);
      expect(src.contains('Hide password'), isFalse);
      expect(src.contains('Show password'), isFalse);
    });
  });

  group('negative proof: search visual authority', () {
    test('every flat editable search field consumes the factory', () {
      for (final path in _searchConsumers) {
        expect(
          _read(path).contains('searchDecoration('),
          isTrue,
          reason: '$path must consume AppTheme.searchDecoration',
        );
      }
    });

    test('exceptions do not consume the search factory', () {
      for (final path in _searchExceptions) {
        expect(
          _read(path).contains('searchDecoration('),
          isFalse,
          reason: '$path is not a flat editable search field',
        );
      }
    });

    test('the dead zero-consumer UserSearchBar is gone', () {
      expect(
        File(
          'lib/domains/social/follow/presentation/widgets/user_search_bar.dart',
        ).existsSync(),
        isFalse,
      );
      expect(
        File(
          'lib/domains/social/follow/follow.dart',
        ).readAsStringSync().contains('user_search_bar'),
        isFalse,
      );
    });
  });

  group('negative proof: selection colours are theme-owned', () {
    test('no selection-control block restates a theme-owned colour', () {
      // Selection controls only: a Slider handle or a custom action button's
      // `activeColor` is a different concern and stays out of this rule.
      const ctors = <String>[
        'Checkbox(',
        'Switch(',
        'Radio(',
        'CheckboxListTile(',
        'SwitchListTile(',
        'RadioListTile(',
      ];
      final restated = RegExp(
        r'(active|inactive)(Thumb|Track)?Color:\s*(scheme|Theme\.of)',
      );
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        if (path == 'lib/core/src/theme/app_theme.dart') continue;
        final src = _read(path);
        for (final ctor in ctors) {
          var from = 0;
          while (true) {
            final idx = src.indexOf(ctor, from);
            if (idx < 0) break;
            var depth = 0;
            var end = idx + ctor.length - 1;
            for (; end < src.length; end++) {
              final ch = src[end];
              if (ch == '(') depth++;
              if (ch == ')') {
                depth--;
                if (depth == 0) break;
              }
            }
            final block = src.substring(idx, end + 1);
            if (restated.hasMatch(block)) {
              final line = '\n'.allMatches(src.substring(0, idx)).length + 1;
              offenders.add('$path:$line');
            }
            from = idx + 1;
          }
        }
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });
  });

  group('negative proof: canonical validation', () {
    test('seller upgrade username uses CanonicalUsernameValidator', () {
      expect(
        _read(
          _sellerUpgrade,
        ).contains('CanonicalUsernameValidator.normalizeAndValidate'),
        isTrue,
      );
    });

    test('one confirm-password rule for every consumer', () {
      expect(_read(_signUp).contains('CanonicalPasswordMatch'), isTrue);
      expect(_read(_security).contains('CanonicalPasswordMatch'), isTrue);
      expect(
        _read(_authPasswordField).contains('CanonicalPasswordMatch.matches'),
        isTrue,
      );
    });

    test('vestigial form-validation model is purged', () {
      final src = _read(_authFormState);
      expect(src.contains('FormFieldValidation'), isFalse);
      expect(src.contains('FieldValidationStatus'), isFalse);
    });
  });

  group('owner decisions applied', () {
    test('server field errors ride the field error slot', () {
      final src = _read(_signUp);
      expect(src.contains('errorText: _backendEmailError'), isTrue);
      expect(src.contains('errorText: _backendUsernameError'), isTrue);
    });

    test('the whole auth form locks while submitting', () {
      expect(_read(_signIn).contains('enabled: !isAuthLoading'), isTrue);
      expect(
        _read(_signUp).contains('enabled: !_controller.isLoading'),
        isTrue,
      );
    });
  });

  group('OWNER GRAMMAR 2026-10-24 — label above, hint inside', () {
    Future<void> pumpField(
      WidgetTester tester, {
      String? errorText,
      ThemeData? theme,
    }) {
      return tester.pumpWidget(
        MaterialApp(
          theme: theme ?? AppTheme.lightTheme,
          home: Scaffold(
            body: Padding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              child: AppTextField(
                labelText: 'Email',
                isRequired: true,
                hintText: 'nama@email.com',
                errorText: errorText,
              ),
            ),
          ),
        ),
      );
    }

    Rect labelRect(WidgetTester tester) => tester.getRect(
      find.descendant(
        of: find.byType(AppFieldLabel),
        matching: find.byType(RichText),
      ),
    );

    testWidgets('label sits above the field in every state', (tester) async {
      await pumpField(tester);
      final field = find.byType(TextFormField);
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(field).top),
      );
      // OWNER DECISION: the label-to-field gap is exactly 8 dp.
      expect(
        tester.getRect(field).top - labelRect(tester).bottom,
        closeTo(8, 0.01),
      );

      // Hint lives INSIDE the field while empty.
      expect(find.text('nama@email.com'), findsOneWidget);

      await tester.enterText(field, 'a@b.com');
      await tester.pumpAndSettle();

      // The typed value replaces the hint…
      expect(find.text('a@b.com'), findsOneWidget);
      final hintOpacity = tester.widget<AnimatedOpacity>(
        find
            .ancestor(
              of: find.text('nama@email.com'),
              matching: find.byType(AnimatedOpacity),
            )
            .first,
      );
      expect(hintOpacity.opacity, 0);

      // …and the label has not moved.
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(field).top),
      );
      expect(
        tester.getRect(field).top - labelRect(tester).bottom,
        closeTo(8, 0.01),
      );
    });

    testWidgets('required marker is neutral, never error-coloured', (
      tester,
    ) async {
      await pumpField(tester);
      final scheme = AppTheme.lightTheme.colorScheme;
      final rich = tester.widget<RichText>(
        find.descendant(
          of: find.byType(AppFieldLabel),
          matching: find.byType(RichText),
        ),
      );
      final marker = _spanWithText(rich.text, ' *');
      expect(marker, isNotNull);
      expect(marker!.style?.color, scheme.onSurfaceVariant);
      expect(marker.style?.color, isNot(scheme.error));
    });

    testWidgets('error keeps the label above and paints the error ink', (
      tester,
    ) async {
      await pumpField(tester, errorText: 'Email wajib diisi');
      final field = find.byType(TextFormField);
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(field).top),
      );

      final errorColor = _firstSpanColor(
        tester
            .renderObject<RenderParagraph>(find.text('Email wajib diisi'))
            .text,
      );
      expect(errorColor, AppTheme.lightTheme.colorScheme.error);

      // The marker is still neutral during the error state.
      final rich = tester.widget<RichText>(
        find.descendant(
          of: find.byType(AppFieldLabel),
          matching: find.byType(RichText),
        ),
      );
      final marker = _spanWithText(rich.text, ' *');
      expect(
        marker?.style?.color,
        AppTheme.lightTheme.colorScheme.onSurfaceVariant,
      );
    });

    testWidgets('dropdown follows the same label/hint grammar', (tester) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: Padding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              child: AppDropdownField<String>(
                labelText: 'Varietas',
                isRequired: true,
                hintText: 'Pilih varietas',
                items: const [
                  DropdownMenuItem(value: 'kohaku', child: Text('Kohaku')),
                  DropdownMenuItem(value: 'sanke', child: Text('Sanke')),
                ],
                onChanged: (_) {},
              ),
            ),
          ),
        ),
      );

      final dropdown = find.byType(DropdownButtonFormField<String>);
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(dropdown).top),
      );
      expect(find.text('Pilih varietas'), findsOneWidget);

      await tester.tap(dropdown);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Kohaku').last);
      await tester.pumpAndSettle();
      expect(find.text('Kohaku'), findsOneWidget);
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(dropdown).top),
      );
    });

    testWidgets('dark mode uses the same grammar and roles', (tester) async {
      await pumpField(tester, theme: AppTheme.darkTheme);
      final field = find.byType(TextFormField);
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(field).top),
      );
      final rich = tester.widget<RichText>(
        find.descendant(
          of: find.byType(AppFieldLabel),
          matching: find.byType(RichText),
        ),
      );
      final marker = _spanWithText(rich.text, ' *');
      expect(
        marker?.style?.color,
        AppTheme.darkTheme.colorScheme.onSurfaceVariant,
      );
    });
    testWidgets('text and dropdown share the standard field height', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: Padding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              child: Column(
                children: [
                  AppTextField(labelText: 'Email', hintText: 'nama@email.com'),
                  const SizedBox(height: AppMetrics.p16),
                  AppDropdownField<String>(
                    labelText: 'Varietas',
                    hintText: 'Pilih varietas',
                    items: const [
                      DropdownMenuItem(value: 'kohaku', child: Text('Kohaku')),
                    ],
                    onChanged: (_) {},
                  ),
                ],
              ),
            ),
          ),
        ),
      );

      final textField = tester.getRect(find.byType(TextFormField));
      final dropdown = tester.getRect(
        find.byType(DropdownButtonFormField<String>),
      );
      expect(
        textField.height,
        dropdown.height,
        reason: 'text and dropdown must share the field geometry authority',
      );
      expect(textField.height, greaterThanOrEqualTo(AppPostSize.control));
    });

    testWidgets('multiline keeps the grammar and grows by content', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: Padding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              child: AppTextField(
                labelText: 'Catatan',
                hintText: 'Tulis catatan',
                maxLines: 3,
              ),
            ),
          ),
        ),
      );

      final field = find.byType(TextFormField);
      expect(
        labelRect(tester).bottom,
        lessThanOrEqualTo(tester.getRect(field).top),
      );
      expect(
        tester.getRect(field).top - labelRect(tester).bottom,
        closeTo(8, 0.01),
      );
      expect(find.text('Tulis catatan'), findsOneWidget);
      expect(
        tester.getRect(field).height,
        greaterThan(AppPostSize.control),
        reason: 'multiline grows by content, not by the single-line box',
      );

      await tester.enterText(field, 'Baris satu\nBaris dua\nBaris tiga');
      await tester.pumpAndSettle();
      final editable = tester.widget<EditableText>(find.byType(EditableText));
      expect(editable.controller.text, contains('Baris dua'));
      expect(
        tester.getRect(field).top - labelRect(tester).bottom,
        closeTo(8, 0.01),
      );
      expect(tester.takeException(), isNull);
    });

    testWidgets('disabled and read-only keep distinct meanings', (
      tester,
    ) async {
      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          home: Scaffold(
            body: Padding(
              padding: const EdgeInsets.all(AppMetrics.p16),
              child: Column(
                children: const [
                  AppTextField(labelText: 'Nonaktif', enabled: false),
                  SizedBox(height: AppMetrics.p16),
                  AppTextField(labelText: 'Baca Saja', readOnly: true),
                ],
              ),
            ),
          ),
        ),
      );

      final fields = tester
          .widgetList<TextFormField>(find.byType(TextFormField))
          .toList();
      expect(fields, hasLength(2));
      expect(fields[0].enabled, isFalse);
      expect(fields[1].enabled, isTrue);
      final textFields = tester
          .widgetList<TextField>(find.byType(TextField))
          .toList();
      expect(textFields[1].readOnly, isTrue);

      Color? labelColor(int index) => tester
          .widget<Text>(
            find.descendant(
              of: find.byType(AppFieldLabel).at(index),
              matching: find.byType(Text),
            ),
          )
          .style
          ?.color;
      final scheme = AppTheme.lightTheme.colorScheme;
      expect(labelColor(0), scheme.onSurfaceVariant);
      expect(labelColor(1), scheme.onSurface);
    });

    testWidgets('field grammar holds at 320 dp and text scale 2.0', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(320, 900);
      tester.view.devicePixelRatio = 1.0;
      addTearDown(tester.view.reset);

      await tester.pumpWidget(
        MaterialApp(
          theme: AppTheme.lightTheme,
          builder: (context, child) => MediaQuery(
            data: MediaQuery.of(
              context,
            ).copyWith(textScaler: const TextScaler.linear(2.0)),
            child: child!,
          ),
          home: Scaffold(
            body: SingleChildScrollView(
              padding: const EdgeInsets.all(AppMetrics.p16),
              child: Column(
                children: [
                  AppTextField(
                    labelText: 'Email',
                    isRequired: true,
                    hintText: 'nama@email.com',
                  ),
                  const SizedBox(height: AppMetrics.p16),
                  AppDropdownField<String>(
                    labelText: 'Varietas',
                    isRequired: true,
                    hintText: 'Pilih',
                    items: const [
                      DropdownMenuItem(value: 'kohaku', child: Text('Kohaku')),
                    ],
                    onChanged: (_) {},
                  ),
                ],
              ),
            ),
          ),
        ),
      );

      expect(tester.takeException(), isNull);
      final textField = tester.getRect(find.byType(TextFormField));
      final dropdown = tester.getRect(
        find.byType(DropdownButtonFormField<String>),
      );
      Rect labelAt(int index) => tester.getRect(
        find.descendant(
          of: find.byType(AppFieldLabel).at(index),
          matching: find.byType(RichText),
        ),
      );

      expect(labelAt(0).bottom, lessThanOrEqualTo(textField.top));
      expect(textField.top - labelAt(0).bottom, closeTo(8, 0.01));
      expect(labelAt(1).bottom, lessThanOrEqualTo(dropdown.top));
      expect(dropdown.top - labelAt(1).bottom, closeTo(8, 0.01));
      expect(textField.height, greaterThanOrEqualTo(AppPostSize.control));
      expect(dropdown.height, greaterThanOrEqualTo(AppPostSize.control));

      final rich = tester.widget<RichText>(
        find.descendant(
          of: find.byType(AppFieldLabel).first,
          matching: find.byType(RichText),
        ),
      );
      final marker = _spanWithText(rich.text, ' *');
      expect(
        marker?.style?.color,
        AppTheme.lightTheme.colorScheme.onSurfaceVariant,
      );
    });
  });

  group('source convergence — one field grammar', () {
    const specialFieldFiles = <String>{
      // The producer itself.
      'lib/shared/widgets/app_text_field.dart',
      // Composer primitives (pill chrome, submit semantics).
      'lib/shared/widgets/mentions/mention_text_field.dart',
      'lib/domains/chat/chat/presentation/widgets/chat_input_area.dart',
      'lib/domains/social/comment/presentation/widgets/'
          'comment_input_with_commerce_reference.dart',
      'lib/domains/system/support/presentation/screens/'
          'support_ticket_thread_screen.dart',
      // Search surfaces (borderless search chrome).
      'lib/features/search/search/presentation/widgets/global_search_bar.dart',
      'lib/shared/widgets/user_search_bottom_sheet.dart',
      'lib/shared/widgets/app_bottom_sheet_list_selection.dart',
      'lib/domains/chat/chat/presentation/screens/chat_list_screen.dart',
      'lib/domains/chat/chat/presentation/screens/new_chat_screen.dart',
      'lib/domains/social/follow/presentation/screens/follow_list_screen.dart',
      'lib/domains/system/support/presentation/screens/help_center_screen.dart',
      'lib/domains/social/share/presentation/widgets/chat_room_picker_sheet.dart',
      'lib/shared/widgets/map_picker/map_picker_widgets.dart',
      'lib/domains/commerce/transaction/shipping/presentation/widgets/'
          'shipping_option_setup_screen.dart',
      // OTP boxes (fixed digit cells).
      'lib/domains/user/profile/presentation/widgets/phone_verification/'
          'otp_input_field.dart',
    };

    test('no floating label survives anywhere in lib', () {
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        if (_read(path).contains('floatingLabelBehavior')) offenders.add(path);
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });

    test('no InputDecoration owns a labelText', () {
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        if (_inputDecorationHasLabel(_read(path))) offenders.add(path);
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });

    test('ordinary data-entry fields use the canonical text producer', () {
      final offenders = <String>[];
      final rawField = RegExp(r'(?<![A-Za-z])Text(?:Form)?Field\s*\(');
      for (final path in themeAuthorityDartFiles()) {
        if (specialFieldFiles.contains(path)) continue;
        final code = _read(
          path,
        ).split('\n').where((l) => !l.trimLeft().startsWith('//')).join('\n');
        if (rawField.hasMatch(code)) offenders.add(path);
      }
      expect(
        offenders,
        isEmpty,
        reason:
            'ordinary fields must use AppTextField (or be added to the '
            'documented special list):\n${offenders.join('\n')}',
      );
    });

    test('every dropdown form field uses the canonical producer', () {
      const producer = 'lib/shared/widgets/app_dropdown_field.dart';
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        if (path == producer) continue;
        if (_read(path).contains('DropdownButtonFormField<'))
          offenders.add(path);
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });

    test('the dropdown menu surface is owned by the producer', () {
      expect(
        _read('lib/shared/widgets/app_dropdown_field.dart'),
        contains('dropdownColor: scheme.surfaceContainerHigh'),
      );
    });

    test('the duplicate phone field stays deleted', () {
      expect(
        File(
          'lib/domains/user/profile/presentation/widgets/personal_info/'
          'phone_verification_field.dart',
        ).existsSync(),
        isFalse,
        reason: 'the zero-consumer duplicate phone field must stay purged',
      );
    });

    test('no label text carries a manual asterisk', () {
      final manual = RegExp(r"labelText:\s*'[^']*\*'");
      final offenders = <String>[];
      for (final path in themeAuthorityDartFiles()) {
        if (manual.hasMatch(_read(path))) offenders.add(path);
      }
      expect(offenders, isEmpty, reason: offenders.join('\n'));
    });
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/commerce_restriction_banner.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/shared.dart';

Future<void> _pump(WidgetTester tester, CommerceRestriction restriction) async {
  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      theme: AppTheme.lightTheme,
      home: Scaffold(
        body: SingleChildScrollView(
          child: CommerceRestrictionBanner(restriction: restriction),
        ),
      ),
    ),
  );
}

void main() {
  setUpAll(() => initializeDateFormatting('id'));

  testWidgets('active restriction renders status, deadline, and guidance', (
    tester,
  ) async {
    final until = DateTime(2026, 11, 1, 10, 30);
    await _pump(
      tester,
      CommerceRestriction(
        status: CommerceRestrictionStatus.active,
        restrictedUntil: until,
      ),
    );

    expect(find.text('Aktivitas Commerce Dibatasi'), findsOneWidget);
    expect(
      find.textContaining(
        AppFormatters.forLanguageCode('id').formatDateTime(until.toLocal()),
      ),
      findsOneWidget,
    );
    expect(
      find.textContaining('selama pembatasan aktif'),
      findsNothing,
      reason: 'a known deadline must be shown instead of the generic copy',
    );
    expect(
      find.text('Hubungi dukungan jika Anda merasa ini keliru.'),
      findsOneWidget,
    );
  });

  testWidgets('active restriction without a parsed deadline stays readable', (
    tester,
  ) async {
    await _pump(
      tester,
      const CommerceRestriction(status: CommerceRestrictionStatus.active),
    );

    expect(find.text('Aktivitas Commerce Dibatasi'), findsOneWidget);
    expect(find.textContaining('selama pembatasan aktif'), findsOneWidget);
  });

  testWidgets('the banner cannot be dismissed while active', (tester) async {
    await _pump(
      tester,
      CommerceRestriction(
        status: CommerceRestrictionStatus.active,
        restrictedUntil: DateTime(2026, 11, 1, 10, 30),
      ),
    );

    expect(find.byIcon(Icons.close), findsNothing);
    expect(find.byType(IconButton), findsNothing);
  });

  testWidgets('an expired historical row renders no active banner', (
    tester,
  ) async {
    await _pump(
      tester,
      CommerceRestriction(
        status: CommerceRestrictionStatus.inactive,
        restrictedUntil: DateTime(2026, 1, 15, 8),
      ),
    );

    expect(find.text('Aktivitas Commerce Dibatasi'), findsNothing);
    expect(
      find.textContaining(
        AppFormatters.forLanguageCode(
          'id',
        ).formatDateTime(DateTime(2026, 1, 15)),
      ),
      findsNothing,
    );
  });

  testWidgets('an unknown status renders no active banner', (tester) async {
    await _pump(
      tester,
      const CommerceRestriction(status: CommerceRestrictionStatus.unknown),
    );

    expect(find.text('Aktivitas Commerce Dibatasi'), findsNothing);
    expect(find.textContaining('selama pembatasan aktif'), findsNothing);
  });

  // WIRE SHAPE: the API emits a UTC RFC3339 timestamp. The banner must convert
  // it to the device's local timezone before formatting; formatting the raw UTC
  // value would shift the displayed hour (e.g. 7 hours for WIB).
  testWidgets('a UTC deadline is rendered in the device local timezone', (
    tester,
  ) async {
    final utc = DateTime.parse('2026-11-01T10:00:00Z');
    expect(
      utc.isUtc,
      isTrue,
      reason: 'fixture must exercise the UTC wire shape',
    );

    await _pump(
      tester,
      CommerceRestriction(
        status: CommerceRestrictionStatus.active,
        restrictedUntil: utc,
      ),
    );

    final expectedLocal = AppFormatters.forLanguageCode(
      'id',
    ).formatDateTime(utc.toLocal());
    expect(find.textContaining(expectedLocal), findsOneWidget);

    // On a machine with a non-zero offset, prove the raw UTC wall time is NOT
    // what the user sees. On a UTC-only runner this assertion is vacuous.
    if (utc.toLocal().timeZoneOffset != Duration.zero) {
      expect(
        find.textContaining(
          AppFormatters.forLanguageCode('id').formatDateTime(utc),
        ),
        findsNothing,
        reason: 'the banner must not display the raw UTC wall time',
      );
    }
  });
}

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/entities/map_location.dart';
import 'package:hishumi/shared/widgets/address_location_view.dart';
import 'package:hishumi/shared/widgets/location_map_link.dart';

Widget _wrap(Widget child) {
  return MaterialApp(
    localizationsDelegates: AppLocalizations.localizationsDelegates,
    supportedLocales: AppLocalizations.supportedLocales,
    home: Scaffold(body: Center(child: child)),
  );
}

const _pin = MapLocation(
  label: 'Agung Koi',
  latitude: -6.914744,
  longitude: 107.609810,
);

void main() {
  group('LocationMapLink — only a shared map location is clickable', () {
    testWidgets('no shared location renders PLAIN text, no tap target', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          const LocationMapLink(
            location: null,
            text: 'Jl. Mawar No. 1, Bandung',
            mode: AddressLocationMode.compact,
          ),
        ),
      );

      // The text is present verbatim and remains non-interactive.
      expect(find.text('Jl. Mawar No. 1, Bandung'), findsOneWidget);
      expect(find.byType(InkWell), findsNothing);
      expect(find.byIcon(Icons.map_outlined), findsNothing);
    });

    testWidgets('a shared location is clickable and opens the sheet', (
      tester,
    ) async {
      await tester.pumpWidget(
        _wrap(
          const LocationMapLink(
            location: _pin,
            text: 'Jl. Mawar No. 1, Bandung',
            mode: AddressLocationMode.compact,
          ),
        ),
      );

      // POSITIVE: affordance present.
      expect(find.byType(InkWell), findsOneWidget);
      expect(find.byIcon(Icons.map_outlined), findsOneWidget);
      // The displayed TEXT is never replaced by map data.
      expect(find.text('Jl. Mawar No. 1, Bandung'), findsOneWidget);
      expect(find.text('Agung Koi'), findsNothing);

      await tester.tap(find.byType(InkWell));
      await tester.pumpAndSettle();

      // A SHEET opened (not a fullscreen route): the viewer title is present
      // and the CTA "Open in Maps" is offered.
      expect(find.byType(BottomSheet), findsOneWidget);
      expect(find.text('Open in Maps'), findsOneWidget);
      // The shared label is shown in the viewer.
      expect(find.text('Agung Koi'), findsOneWidget);
    });

    testWidgets('a malformed pin falls back to plain text', (tester) async {
      const bad = MapLocation(label: 'x', latitude: 999, longitude: 999);
      await tester.pumpWidget(
        _wrap(
          const LocationMapLink(
            location: bad,
            text: 'Plain address',
            mode: AddressLocationMode.compact,
          ),
        ),
      );

      expect(find.text('Plain address'), findsOneWidget);
      expect(find.byType(InkWell), findsNothing);
    });
  });
}

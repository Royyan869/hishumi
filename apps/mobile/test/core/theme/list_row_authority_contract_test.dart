// LIST-ROW / SECTION-HEADER AUTHORITY.
//
// Settings and the drawer used to spell the same row six different ways and the
// same section header six more times; the drift showed up as an 8-px indent on
// the Theme/Language rows and two disclosure glyphs (`chevron_right` vs
// `arrow_forward_ios`). The canonical widgets are `AppListRow` and
// `AppSectionHeader`. This suite locks them, so a future session cannot quietly
// reintroduce a second spelling.
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

const _settingsWidgetDir = 'lib/domains/user/profile/presentation/widgets';
const _drawerDir = 'lib/features/home/presentation/widgets/main_drawer';
const _settingsScreens = <String>[
  'lib/domains/user/profile/presentation/screens/settings_screen.dart',
  'lib/domains/user/profile/presentation/screens/security_screen.dart',
  'lib/domains/user/profile/presentation/screens/account_management_screen.dart',
];

String _norm(String path) => path.replaceAll(r'\', '/');

List<File> _settingsSurfaceFiles() {
  final files = <File>[];
  for (final entity in Directory(_settingsWidgetDir).listSync()) {
    if (entity is! File || !entity.path.endsWith('.dart')) continue;
    if (entity.uri.pathSegments.last.startsWith('settings_')) {
      files.add(entity);
    }
  }
  for (final entity in Directory(_drawerDir).listSync()) {
    if (entity is File && entity.path.endsWith('.dart')) files.add(entity);
  }
  for (final path in _settingsScreens) {
    files.add(File(path));
  }
  return files;
}

/// The rules, split out so the negative proof below can fire them on a probe
/// string without writing a file.
List<String> _violationsIn(String source) {
  final out = <String>[];
  if (source.contains('_buildSettingsTile')) {
    out.add('a private settings-row builder survived');
  }
  if (source.contains('Icons.arrow_forward_ios')) {
    out.add('a second disclosure glyph (arrow_forward_ios) survived');
  }
  if (RegExp(r'(?<![A-Za-z])ListTile\(').hasMatch(source)) {
    out.add('a hand-rolled ListTile row survived');
  }
  return out;
}

void main() {
  group('the sweep reads the real Settings surface', () {
    test('it cannot go vacuous', () {
      final files = _settingsSurfaceFiles();
      expect(files.length, greaterThanOrEqualTo(10));
      expect(
        files.where((f) => _norm(f.path).contains('/settings_')).length,
        greaterThanOrEqualTo(6),
        reason: 'the six settings sections must be in the sweep',
      );
    });

    test('no private row builder, second glyph, or raw ListTile remains', () {
      final offenders = <String>[];
      for (final file in _settingsSurfaceFiles()) {
        for (final violation in _violationsIn(file.readAsStringSync())) {
          offenders.add('${_norm(file.path)}: $violation');
        }
      }
      expect(offenders, isEmpty);
    });
  });

  group('the authorities exist and are exported', () {
    test('AppListRow owns one row shape and one chevron', () {
      final row = File(
        'lib/shared/widgets/app_list_row.dart',
      ).readAsStringSync();
      expect(row, contains('class AppListRow'));
      expect(row, contains('enum AppListRowTrailing'));
      expect(row, contains('Icons.chevron_right'));
      expect(row, isNot(contains('Icons.arrow_forward_ios')));
    });

    test('AppSectionHeader owns the section label', () {
      final header = File(
        'lib/shared/widgets/app_section_header.dart',
      ).readAsStringSync();
      expect(header, contains('class AppSectionHeader'));
    });

    test('both are exported from the shared barrel', () {
      final barrel = File('lib/shared/shared.dart').readAsStringSync();
      expect(barrel, contains("export 'widgets/app_list_row.dart'"));
      expect(barrel, contains("export 'widgets/app_section_header.dart'"));
    });

    test('the drawer declares intent explicitly (never a chevron)', () {
      final drawer = File('$_drawerDir/main_drawer.dart').readAsStringSync();
      expect(drawer, contains('AppListRowTrailing.none'));
      final item = File('$_drawerDir/drawer_item.dart').readAsStringSync();
      expect(item, contains('trailing: AppListRowTrailing.none'));
    });
  });

  group('repo-wide: the private helpers stay dead', () {
    test(
      'no _buildSettingsTile / _buildSectionHeaderWithIcon anywhere in lib',
      () {
        final offenders = <String>[];
        for (final entity in Directory(
          'lib',
        ).listSync(recursive: true).whereType<File>()) {
          final path = _norm(entity.path);
          if (!path.endsWith('.dart') || path.contains('/generated/')) continue;
          final source = entity.readAsStringSync();
          if (source.contains('_buildSettingsTile') ||
              source.contains('_buildSectionHeaderWithIcon')) {
            offenders.add(path);
          }
        }
        expect(offenders, isEmpty);
      },
    );
  });

  group('negative proof: the detectors can fail', () {
    test('planted residuals are caught', () {
      expect(_violationsIn('Widget _buildSettingsTile() {}'), isNotEmpty);
      expect(_violationsIn('Icon(Icons.arrow_forward_ios)'), isNotEmpty);
      expect(_violationsIn('ListTile(title: Text("x"))'), isNotEmpty);
    });

    test('the authority usage is spared', () {
      expect(
        _violationsIn('AppListRow(icon: Icons.x, title: "x", onTap: _f)'),
        isEmpty,
      );
    });
  });
}

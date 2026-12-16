import 'dart:io';
import 'dart:ui' show Locale;

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';

final _id = lookupAppLocalizations(const Locale('id'));
final _en = lookupAppLocalizations(const Locale('en'));

String _codeOnly(String path) => File(path)
    .readAsStringSync()
    .replaceAll('\r\n', '\n')
    .replaceAll(RegExp(r'/\*[\s\S]*?\*/'), '')
    .replaceAll(RegExp(r'//[^\n]*'), '');

void main() {
  group('content lifecycle labels', () {
    test('redaction labels follow the active locale', () {
      expect(
        contentLifecycleRedactionLabel(_id, ContentLifecycle.removed),
        'Pengguna dihapus',
      );
      expect(
        contentLifecycleRedactionLabel(_en, ContentLifecycle.removed),
        'User deleted',
      );
      expect(
        contentLifecycleRedactionLabel(_id, ContentLifecycle.unavailable),
        'Pengguna tidak tersedia',
      );
      expect(
        contentLifecycleRedactionLabel(_en, ContentLifecycle.unavailable),
        'User unavailable',
      );
    });

    test('active returns the empty-string contract', () {
      expect(
        contentLifecycleRedactionLabel(_id, ContentLifecycle.active),
        isEmpty,
      );
      expect(
        contentLifecycleRedactionLabel(_en, ContentLifecycle.active),
        isEmpty,
      );
    });

    test('the lifecycle enum carries no display language', () {
      final source = _codeOnly('lib/shared/governance/content_lifecycle.dart');
      for (final literal in const [
        'Pengguna dihapus',
        'Pengguna tidak tersedia',
        'User deleted',
        'User unavailable',
      ]) {
        expect(
          source.contains(literal),
          isFalse,
          reason: 'content_lifecycle.dart still carries "$literal"',
        );
      }
    });
  });
}

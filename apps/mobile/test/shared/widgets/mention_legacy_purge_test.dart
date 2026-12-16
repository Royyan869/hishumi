// FINAL CONVERGENCE — legacy username-parsing Mention artifacts stay dead.
//
// Mention identity comes from stored occurrence user_id, never from parsing
// @username text. These files/tests are the negative contract against
// resurrection.

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

List<String> _dartFiles(String root) {
  final dir = Directory(root);
  if (!dir.existsSync()) return const [];
  return [
    for (final entity in dir.listSync(recursive: true))
      if (entity is File && entity.path.endsWith('.dart')) entity.path,
  ];
}

void main() {
  test(
    'legacy MentionParser / MentionRichText / expandable artifacts are gone',
    () {
      for (final path in const [
        'lib/shared/utils/mention_parser.dart',
        'lib/shared/widgets/mentions/mention_rich_text.dart',
        'lib/shared/src/widgets/expandable_mention_text_widget.dart',
      ]) {
        expect(
          File(path).existsSync(),
          isFalse,
          reason: '$path must stay deleted',
        );
      }

      final shared = File('lib/shared/shared.dart').readAsStringSync();
      expect(shared.contains('MentionParser'), isFalse);
      expect(shared.contains('MentionRichText'), isFalse);
      expect(shared.contains('ExpandableMentionTextWidget'), isFalse);
      expect(shared.contains('MentionOccurrenceText'), isFalse);
      expect(shared.contains('mention_occurrence_text.dart'), isTrue);
    },
  );

  test(
    'social/shared sources contain no username-parsing Mention authority',
    () {
      final offenders = <String>[];
      for (final path in [
        ..._dartFiles('lib/shared'),
        ..._dartFiles('lib/domains/social'),
      ]) {
        final source = File(path).readAsStringSync();
        if (source.contains('MentionParser') ||
            source.contains('MentionRichText') ||
            source.contains('ExpandableMentionTextWidget')) {
          offenders.add(path);
        }
      }
      expect(
        offenders,
        isEmpty,
        reason: 'legacy Mention artifacts: $offenders',
      );
    },
  );

  test('Post and Comment requests have no mentioned_user_ids payload', () {
    final offenders = <String>[];
    for (final path in _dartFiles('lib/domains/social')) {
      final source = File(path).readAsStringSync();
      if (source.contains('mentioned_user_ids')) offenders.add(path);
    }
    expect(offenders, isEmpty, reason: 'legacy Mention payload: $offenders');
  });
}

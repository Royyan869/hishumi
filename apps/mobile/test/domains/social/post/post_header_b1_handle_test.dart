import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// SLICE B1: Post creation header structural contract.
///
/// Source-contract tests verifying that PostVisibilityHeader is a
/// generic visibility/composer header with no type selector.

String _contentHeaderSource() => File(
  'lib/domains/social/post/presentation/widgets/create_post/post_type_visibility_header.dart',
).readAsStringSync();

void main() {
  group('Post header B1 structural contract', () {
    test('uses the generic visibility header name', () {
      final source = _contentHeaderSource();

      expect(
        source.contains('class PostVisibilityHeader extends StatelessWidget'),
        isTrue,
        reason: 'Post header must use the generic visibility header.',
      );
    });

    test('no content kind selector remains in the header source', () {
      final source = _contentHeaderSource();

      expect(
        source.contains('ContentType'),
        isFalse,
        reason: 'Type selector authority must not remain in the header.',
      );
      expect(source.contains('onTypeChanged'), isFalse);
      expect(source.contains('postType'), isFalse);
    });
  });
}

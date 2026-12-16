import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/features/search/search/domain/entities/search_result.dart';
import 'package:hishumi/features/search/search/presentation/utils/search_result_type_helper.dart';

void main() {
  test('post label is rendered as Post', () {
    expect(SearchResultTypeHelper.getLabel(SearchResultType.post), 'Post');
  });
}

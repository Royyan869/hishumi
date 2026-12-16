import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/tagged_people_sheet.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FakePostRepository extends Fake implements PostRepository {
  _FakePostRepository(this.users);

  final List<TaggedUser> users;

  @override
  Future<Result<List<TaggedUser>>> getPostTaggedUsers(String postId) async =>
      Result.success(users);
}

TaggedUser _user(
  String id,
  String username, {
  int position = 0,
  ContentLifecycle lifecycle = ContentLifecycle.active,
}) => TaggedUser(
  userId: id,
  username: username,
  position: position,
  lifecycle: lifecycle,
);

void main() {
  testWidgets(
    'full list fetches beyond preview and disables unavailable user',
    (tester) async {
      final all = [
        _user('1', 'gigi', position: 0),
        _user('2', 'qiqi', position: 1),
        _user(
          '3',
          'rina',
          position: 2,
          lifecycle: ContentLifecycle.unavailable,
        ),
        _user('4', 'mira', position: 3),
      ];
      final repo = _FakePostRepository(all);

      await tester.pumpWidget(
        ProviderScope(
          overrides: [postRepositoryProvider.overrideWithValue(repo)],
          child: MaterialApp(
            locale: const Locale('id'),
            localizationsDelegates: AppLocalizations.localizationsDelegates,
            supportedLocales: AppLocalizations.supportedLocales,
            theme: AppTheme.lightTheme,
            home: Scaffold(
              body: Builder(
                builder: (context) => ElevatedButton(
                  onPressed: () => TaggedPeopleSheet.show(
                    context,
                    postId: 'post-1',
                    initialUsers: all.take(1).toList(),
                    totalCount: 4,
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

      expect(find.text('gigi'), findsOneWidget);
      expect(find.text('qiqi'), findsOneWidget);
      expect(find.text('rina'), findsOneWidget);
      expect(find.text('mira'), findsOneWidget);

      final unavailableTile = tester.widget<ListTile>(
        find.widgetWithText(ListTile, 'rina'),
      );
      expect(unavailableTile.enabled, isFalse);

      final activeTile = tester.widget<ListTile>(
        find.widgetWithText(ListTile, 'qiqi'),
      );
      expect(activeTile.enabled, isTrue);
    },
  );
}

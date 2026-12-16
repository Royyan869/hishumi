import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/features/search/search/search.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/shared/widgets/user_search_bottom_sheet.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _FakeSearchService extends Fake implements SearchApiService {
  _FakeSearchService(this.users);

  final List<UserSearchResultDto> users;

  @override
  Future<UserSearchResponseDto> searchUsers({
    required String query,
    int limit = 20,
    int offset = 0,
  }) async {
    final q = query.toLowerCase();
    final filtered = users
        .where((user) => user.username.toLowerCase().contains(q))
        .take(limit)
        .toList();
    return UserSearchResponseDto(
      query: query,
      users: filtered,
      total: filtered.length,
      limit: limit,
      offset: offset,
    );
  }
}

UserSearchResultDto _dto(String id, String username) =>
    UserSearchResultDto(id: id, username: username);

UserSearch _user(String id, String username) =>
    UserSearch(userId: id, username: username);

Future<List<UserSearch>?> _openAndSelect(
  WidgetTester tester, {
  required List<UserSearchResultDto> results,
  List<UserSearch> seeded = const [],
  int maxSelections = 50,
  required Future<void> Function() interact,
}) async {
  final service = _FakeSearchService(results);
  Future<List<UserSearch>?>? result;

  await tester.pumpWidget(
    ProviderScope(
      overrides: [searchApiServiceProvider.overrideWithValue(service)],
      child: MaterialApp(
        theme: AppTheme.lightTheme,
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: Scaffold(
          body: Builder(
            builder: (context) => ElevatedButton(
              onPressed: () {
                result = UserSearchBottomSheet.show(
                  context: context,
                  alreadyTaggedUsers: seeded,
                  maxSelections: maxSelections,
                );
              },
              child: const Text('open'),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.tap(find.text('open'));
  await tester.pumpAndSettle();
  expect(find.byType(UserSearchBottomSheet), findsOneWidget);

  await interact();

  return result;
}

Future<void> _search(WidgetTester tester, String query) async {
  await tester.enterText(find.byType(TextField), query);
  await tester.pumpAndSettle();
}

Future<void> _tapDone(WidgetTester tester) async {
  await tester.tap(find.text('Selesai'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('selection preserves order and Done returns full users', (
    tester,
  ) async {
    final result = await _openAndSelect(
      tester,
      results: [_dto('u1', 'gigi'), _dto('u2', 'qiqi')],
      interact: () async {
        await _search(tester, 'i');
        await tester.tap(find.text('gigi'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('qiqi'));
        await tester.pumpAndSettle();
        await _tapDone(tester);
      },
    );

    expect(result, isNotNull);
    expect(result!.map((u) => u.userId), ['u1', 'u2']);
  });

  testWidgets('same user cannot be selected twice', (tester) async {
    final result = await _openAndSelect(
      tester,
      results: [_dto('u1', 'gigi')],
      interact: () async {
        await _search(tester, 'g');
        await tester.tap(find.text('gigi'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('gigi'));
        await tester.pumpAndSettle();
        await _tapDone(tester);
      },
    );

    expect(result, isNotNull);
    expect(result!, isEmpty);
  });

  testWidgets('clear all and Done-empty return an empty selection', (
    tester,
  ) async {
    final result = await _openAndSelect(
      tester,
      results: [_dto('u1', 'gigi'), _dto('u2', 'qiqi')],
      interact: () async {
        await _search(tester, 'i');
        await tester.tap(find.text('gigi'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('qiqi'));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Hapus semua'));
        await tester.pumpAndSettle();
        await _tapDone(tester);
      },
    );

    expect(result, isNotNull);
    expect(result!, isEmpty);
  });

  testWidgets('Done works with zero selection', (tester) async {
    final result = await _openAndSelect(
      tester,
      results: [_dto('u1', 'gigi')],
      interact: () async {
        await _tapDone(tester);
      },
    );

    expect(result, isNotNull);
    expect(result!, isEmpty);
  });

  testWidgets('max selection prevents adding another user', (tester) async {
    final seeded = List<UserSearch>.generate(
      50,
      (i) => _user('seed-$i', 'seed$i'),
    );
    final result = await _openAndSelect(
      tester,
      results: [_dto('extra', 'extra')],
      seeded: seeded,
      maxSelections: 50,
      interact: () async {
        await _search(tester, 'extra');
        await tester.tap(find.widgetWithText(ListTile, 'extra'));
        await tester.pumpAndSettle();
        expect(find.textContaining('Maksimal 50'), findsOneWidget);
        await _tapDone(tester);
      },
    );

    expect(result, isNotNull);
    expect(result!.length, 50);
  });
}

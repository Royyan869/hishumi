// C1B3 — MentionTextField canonical occurrence callbacks.
//
// Proves:
// - typed-only @username is plain text (no occurrence);
// - autocomplete selection carries the selected user_id + code point offsets;
// - repeated selections of the same user remain separate occurrences;
// - UTF-16 offsets are converted to Unicode code points (emoji safe);
// - edits before an occurrence shift it, edits inside invalidate it.

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show avatarCacheServiceProvider;
import 'package:hishumi/domains/user/profile/data/services/avatar_cache_service.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'package:hishumi/shared/widgets/mentions/mention_text_field.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _FakeApiClient extends Fake implements ApiClient {
  _FakeApiClient({this.users = const []});

  final List<Map<String, dynamic>> users;
  final List<String> queries = [];

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    final q = '${queryParameters?['q'] ?? ''}'.toLowerCase().trim();
    queries.add(q);
    final limit = int.tryParse('${queryParameters?['limit'] ?? ''}') ?? 20;
    final matches = users
        .where((u) => '${u['username'] ?? ''}'.toLowerCase().contains(q))
        .take(limit)
        .toList();
    final payload = <String, dynamic>{
      'data': <String, dynamic>{'users': matches},
    };
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      data: payload as T,
    );
  }
}

class _FakeUserApiDatasource extends Fake implements UserApiDatasource {}

class _StubLogger extends Fake implements ILoggerService {
  @override
  Future<Result<void>> info(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
  @override
  Future<Result<void>> error(
    String m, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) async => Result.success(null);
  @override
  Future<Result<void>> warning(String m, {Map<String, dynamic>? extra}) async =>
      Result.success(null);
}

class _NoOpAvatarCacheService extends AvatarCacheService {
  _NoOpAvatarCacheService() : super(datasource: _FakeUserApiDatasource());
  @override
  Future<String?> getUserAvatarUrl(String userId) async => null;
}

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._st);
  final AuthState _st;
  @override
  AuthState build() => _st;
}

AuthUser _au(String id) => AuthUser(
  id: id,
  createdAt: DateTime(2025),
  updatedAt: DateTime(2025),
  email: '$id@t.com',
  username: id,
  isEmailVerified: true,
  roles: const [UserRole.user],
  provider: AuthProvider.email,
);

Map<String, dynamic> _u(String id, String username) => {
  'id': id,
  'username': username,
};

Widget _wf({
  required _FakeApiClient api,
  required TextEditingController c,
  ValueChanged<List<MentionOccurrence>>? omc,
  String uid = 'v-1',
}) {
  final au = _au(uid);
  return ProviderScope(
    overrides: [
      apiClientProvider.overrideWith((ref) => api),
      currentUserIdProvider.overrideWith((ref) => uid),
      loggerServiceProvider.overrideWith((ref) => _StubLogger()),
      authControllerProvider.overrideWith(
        () => _FakeAuthController(
          AuthState.authenticated(au, emailVerified: true),
        ),
      ),
      avatarCacheServiceProvider.overrideWith(
        (ref) => _NoOpAvatarCacheService(),
      ),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: Scaffold(
        body: MentionTextField(controller: c, onMentionsChanged: omc),
      ),
    ),
  );
}

Future<void> _setText(
  WidgetTester t,
  TextEditingController c,
  String text,
) async {
  c.text = text;
  c.selection = TextSelection.collapsed(offset: text.length);
  await t.pump();
  await t.pumpAndSettle();
}

Future<void> _selectSuggestion(
  WidgetTester t,
  TextEditingController c,
  _FakeApiClient api,
  String text,
  String username,
) async {
  c.text = text;
  c.selection = TextSelection.collapsed(offset: text.length);
  await t.pump();
  await t.pump(const Duration(milliseconds: 400));
  await t.pumpAndSettle();
  final tile = find.text('@$username');
  if (tile.evaluate().isNotEmpty) {
    await t.tap(tile.first);
    await t.pump();
    await t.pumpAndSettle();
  }
}

void main() {
  group('MentionTextField canonical occurrences', () {
    testWidgets('typed-only @username is plain text — no mention', (t) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _setText(t, c, '@alice');

      expect(c.text, '@alice');
      expect(calls, isNotEmpty);
      expect(
        calls.last,
        isEmpty,
        reason: 'typing @username without selecting must not create a Mention',
      );
    });

    testWidgets('autocomplete selection carries user_id + code point offsets', (
      t,
    ) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _selectSuggestion(t, c, api, '@ali', 'alice');

      expect(c.text, '@alice ');
      expect(calls.last, hasLength(1));
      expect(calls.last.single.userId, 'id-alice');
      expect(calls.last.single.startOffset, 0);
      expect(calls.last.single.endOffset, 6);
    });

    testWidgets(
      'selected Mention after emoji uses Unicode code point offsets',
      (t) async {
        final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
        final c = TextEditingController();
        final calls = <List<MentionOccurrence>>[];

        await t.pumpWidget(
          _wf(
            api: api,
            c: c,
            omc: (occurrences) => calls.add(List.of(occurrences)),
          ),
        );
        await _selectSuggestion(t, c, api, '😀 @ali', 'alice');

        expect(c.text, '😀 @alice ');
        expect(
          calls.last.single.startOffset,
          2,
          reason: 'emoji + space occupy 2 code points, not 3 UTF-16 units',
        );
        expect(calls.last.single.endOffset, 8);
      },
    );

    testWidgets('repeated selection of same user stays two occurrences', (
      t,
    ) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _selectSuggestion(t, c, api, '@ali', 'alice');
      await _selectSuggestion(t, c, api, '@alice @ali', 'alice');

      expect(c.text, '@alice @alice ');
      expect(calls.last, hasLength(2));
      expect(calls.last[0].userId, 'id-alice');
      expect(calls.last[1].userId, 'id-alice');
      expect(calls.last[0].startOffset, 0);
      expect(calls.last[1].startOffset, 7);
      expect(calls.last[0].endOffset, 6);
      expect(calls.last[1].endOffset, 13);
    });

    testWidgets('edit before occurrence shifts its offsets', (t) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _selectSuggestion(t, c, api, '@ali', 'alice');
      await _setText(t, c, '😀 @alice ');

      expect(calls.last, hasLength(1));
      expect(calls.last.single.startOffset, 2);
      expect(calls.last.single.endOffset, 8);
    });

    testWidgets('edit inside occurrence invalidates it', (t) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _selectSuggestion(t, c, api, '@ali', 'alice');
      await _setText(t, c, '@xlice ');

      expect(
        calls.last,
        isEmpty,
        reason:
            'selected identity no longer matches the text, so it must not be sent',
      );
    });

    testWidgets('deleting an occurrence removes it', (t) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _selectSuggestion(t, c, api, '@ali', 'alice');
      await _setText(t, c, 'hello');

      expect(calls.last, isEmpty);
    });

    testWidgets('different users produce ordered separate occurrences', (
      t,
    ) async {
      final api = _FakeApiClient(users: [_u('id-alice', 'alice')]);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];

      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _selectSuggestion(t, c, api, '@ali', 'alice');

      api.users
        ..clear()
        ..add(_u('id-bob', 'bob'));
      await _selectSuggestion(t, c, api, '@alice @bo', 'bob');

      expect(calls.last, hasLength(2));
      expect(calls.last[0].userId, 'id-alice');
      expect(calls.last[1].userId, 'id-bob');
      expect(calls.last[0].startOffset, 0);
      expect(calls.last[1].startOffset, 7);
    });
  });
}

// C1B3 — MentionTextField insertion behavior (canonical occurrence contract).
//
// A Mention is created ONLY by explicit autocomplete selection. Typed-only
// `@username` text is plain text. Callback offsets are Unicode code points.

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
import 'package:hishumi/shared/widgets/mentions/mention_suggestion_overlay.dart';
import 'package:hishumi/shared/widgets/mentions/mention_text_field.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Canned ApiClient at the PRODUCTION seam (`apiClientProvider`): the
/// autocomplete overlay calls the canonical `GET /search/users` endpoint and
/// reads the envelope `{ data: { users: [...] } }`.
class _FakeApiClient extends Fake implements ApiClient {
  _FakeApiClient({this.users = const []});

  List<Map<String, dynamic>> users;
  final List<String> queries = [];
  bool fail = false;

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    final q = '${queryParameters?['q'] ?? ''}'.toLowerCase().trim();
    queries.add(q);
    if (fail) {
      throw Exception('search unavailable');
    }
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
  List<String>? aids,
  ValueChanged<List<MentionOccurrence>>? omc,
  bool ssm = false,
  String uid = 'v-1',
  int ml = 1,
  Alignment? alignment,
}) {
  final au = _au(uid);
  final field = MentionTextField(
    controller: c,
    allowedUserIds: aids,
    onMentionsChanged: omc,
    showSpecialMentions: ssm,
    maxLines: ml,
  );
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
        body: alignment == null
            ? field
            : Align(alignment: alignment, child: field),
      ),
    ),
  );
}

Future<void> _trig(
  WidgetTester t,
  TextEditingController c,
  _FakeApiClient api,
  String txt,
  List<Map<String, dynamic>> users,
) async {
  api.users = users;
  c.text = txt;
  c.selection = TextSelection.collapsed(offset: txt.length);
  await t.pump();
  await t.pump(const Duration(milliseconds: 400));
  await t.pumpAndSettle();
}

void main() {
  group('MentionTextField insertion', () {
    testWidgets('alice → @alice ', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, '@ali', [_u('u1', 'alice')]);
      final tile = find.text('@alice');
      if (tile.evaluate().isNotEmpty) {
        await t.tap(tile.first);
        await t.pump();
      }
      expect(c.text, contains('@alice '));
    });

    testWidgets('uppercase backend username → canonical @alice insert', (
      t,
    ) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, '@ali', [_u('u1', 'ALICE')]);
      final tile = find.text('@alice');
      if (tile.evaluate().isNotEmpty) {
        await t.tap(tile.first);
        await t.pump();
      }
      expect(c.text, contains('@alice '));
      expect(c.text, isNot(contains('@ALICE')));
    });

    testWidgets('empty → nothing inserted', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, 'Hi @em', [_u('u1', '')]);
      expect(c.text, 'Hi @em');
    });

    testWidgets('hyphen → nothing inserted', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, 'Hi @jo', [_u('u1', 'john-doe')]);
      expect(c.text, 'Hi @jo');
    });

    testWidgets('cursor after token', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, '@bo', [_u('u1', 'bob')]);
      final tile = find.text('@bob');
      if (tile.evaluate().isNotEmpty) {
        await t.tap(tile.first);
        await t.pump();
      }
      expect(c.selection.baseOffset, 5);
    });

    testWidgets('text preserved', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, 'Hi @bo world', [_u('u1', 'bob')]);
      final tile = find.text('@bob');
      if (tile.evaluate().isNotEmpty) {
        await t.tap(tile.first);
        await t.pump();
      }
      expect(c.text, startsWith('Hi '));
      expect(c.text, endsWith(' world'));
    });

    testWidgets('non-mention typing unchanged', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      c.text = 'Hello';
      c.selection = TextSelection.collapsed(offset: 5);
      await t.pump();
      expect(c.text, 'Hello');
    });

    testWidgets('@everyone text insertion emits no user occurrence', (t) async {
      final api = _FakeApiClient(users: []);
      final c = TextEditingController();
      final calls = <List<MentionOccurrence>>[];
      await t.pumpWidget(
        _wf(
          api: api,
          c: c,
          aids: ['u1', 'u2', 'u3'],
          ssm: true,
          omc: (occurrences) => calls.add(List.of(occurrences)),
        ),
      );
      await _trig(t, c, api, '@eve', []);
      final tile = find.text('@everyone');
      if (tile.evaluate().isNotEmpty) {
        await t.tap(tile.first);
        await t.pump();
      }
      expect(c.text, contains('@everyone'));
      expect(calls.last, isEmpty);
    });
  });

  group('MentionTextField popup UX', () {
    Finder popupShell() => find
        .descendant(
          of: find.byType(MentionSuggestionOverlay),
          matching: find.byType(Material),
        )
        .first;

    testWidgets('@ shows a prompt, never a fake empty state', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, '@', []);

      expect(find.text('Ketik nama pengguna untuk mencari'), findsOneWidget);
      expect(find.text('Tidak ada pengguna ditemukan'), findsNothing);
      expect(api.queries, isEmpty);
    });

    testWidgets('typing a query finds users and keeps a stable anchor', (
      t,
    ) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));

      await _trig(t, c, api, '@', []);
      final promptTopLeft = t.getTopLeft(popupShell());

      await _trig(t, c, api, '@q', [_u('user-1', 'qiqi')]);
      expect(find.text('@qiqi'), findsOneWidget);
      final firstResultTopLeft = t.getTopLeft(popupShell());
      expect(firstResultTopLeft.dx, closeTo(promptTopLeft.dx, 0.1));
      expect(firstResultTopLeft.dy, closeTo(promptTopLeft.dy, 0.1));

      await _trig(t, c, api, '@qi', [_u('user-1', 'qiqi')]);
      final longerQueryTopLeft = t.getTopLeft(popupShell());
      expect(longerQueryTopLeft.dx, closeTo(promptTopLeft.dx, 0.1));
      expect(longerQueryTopLeft.dy, closeTo(promptTopLeft.dy, 0.1));

      await _trig(t, c, api, '@q', [_u('user-1', 'qiqi')]);
      final deletedQueryTopLeft = t.getTopLeft(popupShell());
      expect(deletedQueryTopLeft.dx, closeTo(promptTopLeft.dx, 0.1));
      expect(deletedQueryTopLeft.dy, closeTo(promptTopLeft.dy, 0.1));
    });

    testWidgets('one result is compact, not a screen-filling panel', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));
      await _trig(t, c, api, '@q', [_u('user-1', 'qiqi')]);

      final size = t.getSize(popupShell());
      expect(size.height, lessThan(120));
      expect(size.width, lessThanOrEqualTo(t.view.physicalSize.width));
    });

    testWidgets('empty and error states are distinct', (t) async {
      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(_wf(api: api, c: c));

      await _trig(t, c, api, '@zzz', []);
      expect(find.text('Tidak ada pengguna ditemukan'), findsOneWidget);
      expect(find.text('Tidak dapat memuat pengguna'), findsNothing);

      api.fail = true;
      await _trig(t, c, api, '@qi', []);
      expect(find.text('Tidak dapat memuat pengguna'), findsOneWidget);
      expect(find.text('Tidak ada pengguna ditemukan'), findsNothing);
      expect(find.text('Coba Lagi'), findsOneWidget);
    });

    testWidgets('keyboard open keeps a bottom composer popup above the field', (
      t,
    ) async {
      t.view.devicePixelRatio = 1.0;
      t.view.physicalSize = const Size(800, 600);
      addTearDown(t.view.reset);

      final api = _FakeApiClient();
      final c = TextEditingController();
      await t.pumpWidget(
        _wf(api: api, c: c, alignment: Alignment.bottomCenter),
      );
      await _trig(t, c, api, '@q', [_u('user-1', 'qiqi')]);

      final fieldRect = t.getRect(find.byType(TextField));
      expect(t.getRect(popupShell()).bottom, lessThanOrEqualTo(fieldRect.top));

      // Open the keyboard: the composer moves up and the popup must stay
      // attached above it, never behind the keyboard.
      t.view.viewInsets = const FakeViewPadding(bottom: 250);
      await t.pumpAndSettle();

      final shiftedFieldRect = t.getRect(find.byType(TextField));
      final popupRect = t.getRect(popupShell());
      expect(popupRect.bottom, lessThanOrEqualTo(shiftedFieldRect.top));
      expect(popupRect.bottom, lessThanOrEqualTo(350));

      await _trig(t, c, api, '@qi', [_u('user-1', 'qiqi')]);
      expect(t.getRect(popupShell()).bottom, closeTo(popupRect.bottom, 0.1));
    });
  });
}

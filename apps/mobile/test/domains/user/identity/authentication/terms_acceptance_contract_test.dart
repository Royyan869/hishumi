// Stage 3A — Canonical Terms acceptance contract (mobile side).
//
// Proves the mobile half of the single-authority design:
//
//  1. The bundled document version is a well-formed, non-empty label
//     ([kTermsDocumentVersion]) — the backend validates it, the client
//     never interprets it.
//  2. The exchange datasource sends `terms_accepted_version` ONLY when an
//     in-session acceptance exists; login/session flows omit it.
//  3. Backend TERMS_* rejections classify to a dedicated, non-sign-out
//     error kind and failure, rendered with the checkbox copy.
//  4. The /settings/terms document is reachable for unauthenticated
//     visitors (readable before agreement); other settings routes stay
//     gated. Reading never implies acceptance.
//  5. Signup screen: the Google button shares the checkbox gate, and the
//     Terms label carries a tap recognizer (readable before agreeing).

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_failure.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/utils/auth_failure_labels.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/generated/app_localizations.dart';

class _RecordingApiClient implements ApiClient {
  dynamic lastData;

  @override
  Dio get dio => throw UnimplementedError();

  @override
  ApiException extractException(DioException e) =>
      UnknownApiException(message: e.message ?? 'unknown');

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) {
    throw UnimplementedError();
  }

  @override
  bool isNotFound(DioException e) => false;

  @override
  bool isUnauthorized(DioException e) => false;

  @override
  bool isValidationError(DioException e) => false;

  @override
  Future<Response<T>> patch<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastData = data;
    final responseData = <String, dynamic>{
      'success': true,
      'data': {
        'user_id': 'user-1',
        'access_token': 'restricted-token',
        'expires_at': '2026-07-19T00:00:00Z',
        'requires_profile_completion': false,
        'created': false,
      },
    };
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      statusCode: 200,
      data: responseData as T,
    );
  }

  @override
  Future<Response<T>> put<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> delete<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) {
    throw UnimplementedError();
  }

  @override
  Future<Response<T>> uploadFile<T>(
    String path, {
    required String filePath,
    required String fieldName,
    Map<String, dynamic>? additionalFields,
    Options? options,
    CancelToken? cancelToken,
    void Function(int, int)? onSendProgress,
  }) {
    throw UnimplementedError();
  }
}

class _TermsReadinessController extends AuthController {
  @override
  AuthState build() => const AuthState.unauthenticated();
}

Future<void> _pumpSignUp(WidgetTester tester) async {
  tester.view.physicalSize = const Size(1080, 2400);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);

  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        authControllerProvider.overrideWith(_TermsReadinessController.new),
      ],
      child: MaterialApp(
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        locale: const Locale('id'),
        home: const SignUpScreen(),
      ),
    ),
  );
  await tester.pump();
}

bool _googleButtonEnabled(WidgetTester tester, String label) {
  final button = tester.widget<OutlinedButton>(
    find.widgetWithText(OutlinedButton, label),
  );
  return button.onPressed != null;
}

/// Finds the "Syarat dan Ketentuan" inline span inside the signup checkbox row.
TextSpan _termsSpan(WidgetTester tester) {
  final l10n = lookupAppLocalizations(const Locale('id'));
  final richTexts = tester.widgetList<RichText>(find.byType(RichText));
  for (final rich in richTexts) {
    TextSpan? found;
    void visit(InlineSpan span) {
      if (found != null) return;
      if (span is TextSpan) {
        if (span.text == l10n.termsAndConditions) found = span;
        span.children?.forEach(visit);
      }
    }
    visit(rich.text);
    if (found != null) return found!;
  }
  throw StateError('terms span not found');
}

void main() {
  group('Terms document version', () {
    test('bundled version is a non-empty date label', () {
      expect(kTermsDocumentVersion, isNotEmpty);
      expect(kTermsDocumentVersion, matches(RegExp(r'^\d{4}-\d{2}-\d{2}$')));
    });

    test('document type matches the backend ledger', () {
      expect(kTermsDocumentType, equals('terms'));
    });
  });

  group('exchange datasource threading', () {
    test('sends terms_accepted_version when an in-session acceptance exists',
        () async {
      final client = _RecordingApiClient();
      final ds = UserApiDatasource(client);
      await ds.exchangeFirebaseSession(
        firebaseIdToken: 'token',
        username: 'alice',
        termsAcceptedVersion: kTermsDocumentVersion,
      );
      final body = client.lastData as Map<String, dynamic>;
      expect(body['terms_accepted_version'], equals(kTermsDocumentVersion));
    });

    test('omits terms_accepted_version for login/session flows', () async {
      final client = _RecordingApiClient();
      final ds = UserApiDatasource(client);
      await ds.exchangeFirebaseSession(firebaseIdToken: 'token');
      final body = client.lastData as Map<String, dynamic>;
      expect(body.containsKey('terms_accepted_version'), isFalse);
    });
  });

  group('backend TERMS_* rejection classification', () {
    test('TERMS_ACCEPTANCE_REQUIRED maps to the dedicated kind', () {
      expect(
        classifyAuthSyncError(
          'rejected',
          errorCode: 'TERMS_ACCEPTANCE_REQUIRED',
          statusCode: 422,
        ),
        equals(AuthSyncErrorKind.termsAcceptanceRequired),
      );
    });

    test('TERMS_VERSION_MISMATCH maps to the dedicated kind', () {
      expect(
        classifyAuthSyncError(
          'rejected',
          errorCode: 'TERMS_VERSION_MISMATCH',
          statusCode: 422,
        ),
        equals(AuthSyncErrorKind.termsAcceptanceRequired),
      );
    });

    test('unrelated codes are unaffected', () {
      expect(
        classifyAuthSyncError(
          'bad token',
          errorCode: 'INVALID_TOKEN',
          statusCode: 401,
        ),
        equals(AuthSyncErrorKind.identityInvalid),
      );
    });

    test('kind maps to the dedicated failure (no sign-out)', () {
      expect(
        authFailureForSyncKind(AuthSyncErrorKind.termsAcceptanceRequired),
        equals(AuthFailure.termsAcceptanceRequired),
      );
    });

    test('failure renders with the agreement copy (id + en)', () {
      final id = lookupAppLocalizations(const Locale('id'));
      final en = lookupAppLocalizations(const Locale('en'));
      expect(
        authFailureMessage(id, AuthFailure.termsAcceptanceRequired),
        equals(id.mustAgreeTerms),
      );
      expect(
        authFailureMessage(en, AuthFailure.termsAcceptanceRequired),
        equals(en.mustAgreeTerms),
      );
    });
  });

  group('unauthenticated router guard — Terms readable, settings gated', () {
    const unauth = AuthStateUnauthenticated();
    const status = AppAuthStatus.unauthenticated;

    test('/settings/terms → no redirect (readable before agreement)', () {
      expect(
        handleAuthRedirectForTest(unauth, status, '/settings/terms'),
        isNull,
      );
    });

    test('/settings/privacy → no redirect (3C: readable before agreement)', () {
      expect(
        handleAuthRedirectForTest(unauth, status, '/settings/privacy'),
        isNull,
      );
    });

    test('/settings stays gated', () {
      expect(
        handleAuthRedirectForTest(unauth, status, '/settings'),
        equals('/welcome'),
      );
    });
  });

  group('signup screen agreement gate', () {
    testWidgets('Google button is disabled until the checkbox is on',
        (tester) async {
      await _pumpSignUp(tester);
      final l10n = lookupAppLocalizations(const Locale('id'));

      expect(
        _googleButtonEnabled(tester, l10n.signUpWithGoogle),
        isFalse,
        reason: 'no agreement yet — Google must not bypass',
      );

      await tester.ensureVisible(find.byType(Checkbox));
      await tester.tap(find.byType(Checkbox));
      await tester.pump();

      expect(
        _googleButtonEnabled(tester, l10n.signUpWithGoogle),
        isTrue,
        reason: 'agreement given — Google signup may proceed with version',
      );
    });

    testWidgets('Terms label carries a tap recognizer (readable first)',
        (tester) async {
      await _pumpSignUp(tester);
      expect(_termsSpan(tester).recognizer, isNotNull);
    });
  });
}

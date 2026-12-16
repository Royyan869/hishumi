import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/request_ownership_metadata.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart'
    show SessionBinding;
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/request_ownership.dart';

SessionBinding _binding(String user, int generation) =>
    SessionBinding(userId: user, generation: generation);

Options _options({Map<String, dynamic>? extra}) =>
    Options(extra: extra ?? <String, dynamic>{});

Map<String, dynamic> _extraOf(Options options) => options.extra ?? {};

void main() {
  group('HishumiRequestClassifier (R1.2-A)', () {
    test('bootstrap paths never bind, regardless of method', () {
      const paths = [
        '/auth/firebase/exchange',
        '/auth/complete-profile',
        '/auth/refresh',
        '/auth/logout',
        '/auth/logout-all',
      ];
      for (final path in paths) {
        for (final method in ['GET', 'POST', 'DELETE']) {
          expect(
            HishumiRequestClassifier.classify(
              path,
              method: method,
              skipAuth: method != 'POST',
            ),
            HishumiAuthMode.bootstrap,
            reason: '$method $path',
          );
        }
      }
    });

    test('api/v1 prefix normalizes to the same classification', () {
      expect(
        HishumiRequestClassifier.classify(
          '/api/v1/auth/refresh',
          method: 'POST',
        ),
        HishumiAuthMode.bootstrap,
      );
      expect(
        HishumiRequestClassifier.classify('/api/v1/feed', method: 'GET'),
        HishumiAuthMode.optional,
      );
      expect(
        HishumiRequestClassifier.classify('/api/v1/users/me', method: 'GET'),
        HishumiAuthMode.required,
      );
    });

    test('explicit bootstrap flag wins on any path', () {
      expect(
        HishumiRequestClassifier.classify(
          '/users/me',
          method: 'GET',
          bootstrap: true,
        ),
        HishumiAuthMode.bootstrap,
      );
    });

    test('bare skipAuth does not imply bootstrap', () {
      expect(
        HishumiRequestClassifier.classify(
          '/feed',
          method: 'GET',
          skipAuth: true,
        ),
        HishumiAuthMode.optional,
      );
      expect(
        HishumiRequestClassifier.classify(
          '/orders',
          method: 'GET',
          skipAuth: true,
        ),
        HishumiAuthMode.required,
      );
    });

    test('optional-auth GET prefixes', () {
      const optionalPaths = [
        '/feed',
        '/for-sale',
        '/for-sale/abc',
        '/search',
        '/posts',
        '/posts/123',
        '/auctions/1',
        '/varieties',
        '/geographies/provinces',
        '/users/some-user-id',
      ];
      for (final path in optionalPaths) {
        expect(
          HishumiRequestClassifier.classify(path, method: 'GET'),
          HishumiAuthMode.optional,
          reason: 'GET $path',
        );
      }
    });

    test('optional prefixes are GET-only; writes stay required', () {
      expect(
        HishumiRequestClassifier.classify('/search/history', method: 'POST'),
        HishumiAuthMode.required,
      );
      expect(
        HishumiRequestClassifier.classify('/posts', method: 'POST'),
        HishumiAuthMode.required,
      );
    });

    test('self projection and authenticated reads stay required', () {
      expect(
        HishumiRequestClassifier.classify('/users/me', method: 'GET'),
        HishumiAuthMode.required,
      );
      expect(
        HishumiRequestClassifier.classify('/users/me', method: 'PATCH'),
        HishumiAuthMode.required,
      );
      expect(
        HishumiRequestClassifier.classify('/orders', method: 'GET'),
        HishumiAuthMode.required,
      );
      expect(
        HishumiRequestClassifier.classify('/auth/sessions', method: 'GET'),
        HishumiAuthMode.required,
      );
      expect(
        HishumiRequestClassifier.classify('/users/abc/extra', method: 'GET'),
        HishumiAuthMode.required,
      );
    });
  });

  group('buildRequestOwnershipStamper (R1.2-A)', () {
    test('stamps the creation-time binding and records required mode', () {
      final binding = _binding('user-1', 3);
      final stamper = buildRequestOwnershipStamper(() => binding);
      final options = _options();
      stamper('/users/me', 'GET', options);

      expect(_extraOf(options)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.required);
      expect(_extraOf(options)[RequestOwnershipKeys.owner], binding);
    });

    test('bootstrap path never receives a binding', () {
      final stamper = buildRequestOwnershipStamper(() => _binding('u', 1));
      final options = _options();
      stamper('/auth/refresh', 'POST', options);

      expect(_extraOf(options)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.bootstrap);
      expect(_extraOf(options).containsKey(RequestOwnershipKeys.owner), isFalse);
    });

    test('explicit bootstrap flag suppresses the binding (startup restore)',
        () {
      final stamper = buildRequestOwnershipStamper(() => _binding('u', 1));
      final options = _options(
        extra: {RequestOwnershipKeys.bootstrap: true},
      );
      stamper('/users/me', 'GET', options);

      expect(_extraOf(options)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.bootstrap);
      expect(_extraOf(options).containsKey(RequestOwnershipKeys.owner), isFalse);
    });

    test('drops a forced owner on a bootstrap path instead of honoring it',
        () {
      final stamper = buildRequestOwnershipStamper(() => _binding('u', 1));
      final forced = _binding('other', 9);
      final options = _options(
        extra: {RequestOwnershipKeys.owner: forced},
      );
      stamper('/auth/logout', 'POST', options);

      expect(_extraOf(options)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.bootstrap);
      expect(_extraOf(options).containsKey(RequestOwnershipKeys.owner), isFalse);
    });

    test('missing binding leaves the request unstamped but classified', () {
      final stamper = buildRequestOwnershipStamper(() => null);
      final required = _options();
      stamper('/users/me', 'GET', required);
      expect(_extraOf(required)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.required);
      expect(_extraOf(required).containsKey(RequestOwnershipKeys.owner), isFalse);

      final optional = _options();
      stamper('/feed', 'GET', optional);
      expect(_extraOf(optional)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.optional);
      expect(_extraOf(optional).containsKey(RequestOwnershipKeys.owner), isFalse);
    });

    test('never overwrites an explicitly assigned owner', () {
      final live = _binding('user-1', 2);
      final explicit = _binding('user-1', 1);
      final stamper = buildRequestOwnershipStamper(() => live);
      final options = _options(
        extra: {RequestOwnershipKeys.owner: explicit},
      );
      stamper('/orders', 'GET', options);

      expect(_extraOf(options)[RequestOwnershipKeys.owner], explicit);
    });

    test('optional request stamps the owner when a session exists', () {
      final binding = _binding('user-1', 4);
      final stamper = buildRequestOwnershipStamper(() => binding);
      final options = _options();
      stamper('/feed', 'GET', options);

      expect(_extraOf(options)[RequestOwnershipKeys.authMode],
          HishumiAuthMode.optional);
      expect(_extraOf(options)[RequestOwnershipKeys.owner], binding);
    });
  });

  group('owner/mode readers', () {    test('round-trip stamped values', () {
      final binding = _binding('user-1', 7);
      final request = RequestOptions(
        path: '/users/me',
        extra: {
          RequestOwnershipKeys.owner: binding,
          RequestOwnershipKeys.authMode: HishumiAuthMode.required,
        },
      );
      expect(readRequestOwner(request), binding);
      expect(readRequestAuthMode(request), HishumiAuthMode.required);
    });

    test('absent or mistyped extras read back as null', () {
      final empty = RequestOptions(path: '/users/me');
      expect(readRequestOwner(empty), isNull);
      expect(readRequestAuthMode(empty), isNull);

      final mistyped = RequestOptions(
        path: '/users/me',
        extra: {
          RequestOwnershipKeys.owner: 'not-a-binding',
          RequestOwnershipKeys.authMode: 'required',
        },
      );
      expect(readRequestOwner(mistyped), isNull);
      expect(readRequestAuthMode(mistyped), isNull);
    });
  });

  group('ApiClient centralized capture (R1.2-A)', () {
    test('ordinary requests carry the creation-time binding; bootstrap do not',
        () async {
      final apiClient = ApiClient();
      addTearDown(apiClient.dio.close);
      addTearDown(() {
        ApiClient.ownershipStamper = null;
      });
      final binding = _binding('user-1', 5);
      ApiClient.ownershipStamper = buildRequestOwnershipStamper(() => binding);
      final adapter = _RecordingAdapter();
      apiClient.dio.httpClientAdapter = adapter;

      await apiClient.get('/api/v1/users/me');
      await apiClient.post(
        '/auth/refresh',
        data: {'refresh_token': 'r'},
        options: Options(extra: {'skipAuth': true}),
      );
      await apiClient.get('/feed');
      await apiClient.get(
        '/users/me',
        options: Options(
          extra: {RequestOwnershipKeys.bootstrap: true},
        ),
      );

      final me = adapter.extrasByPath['/api/v1/users/me']!;
      expect(me[RequestOwnershipKeys.owner], binding);
      expect(me[RequestOwnershipKeys.authMode], HishumiAuthMode.required);

      final refresh = adapter.extrasByPath['/auth/refresh']!;
      expect(refresh.containsKey(RequestOwnershipKeys.owner), isFalse);
      expect(
        refresh[RequestOwnershipKeys.authMode],
        HishumiAuthMode.bootstrap,
      );

      final feed = adapter.extrasByPath['/feed']!;
      expect(feed[RequestOwnershipKeys.owner], binding);
      expect(feed[RequestOwnershipKeys.authMode], HishumiAuthMode.optional);

      // Startup-restore hydration of the same endpoint carries no binding.
      final bootMe = adapter.extrasByPath['/users/me']!;
      expect(bootMe.containsKey(RequestOwnershipKeys.owner), isFalse);
      expect(bootMe[RequestOwnershipKeys.authMode], HishumiAuthMode.bootstrap);
    });
  });
}

/// Records the extras each request carried when it reached the transport.
class _RecordingAdapter implements HttpClientAdapter {
  final Map<String, Map<String, dynamic>> extrasByPath = {};

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? rs,
    Future<void>? cf,
  ) async {
    extrasByPath[options.path] = Map<String, dynamic>.from(options.extra);
    return ResponseBody.fromString(
      '{"success":true,"data":{"ok":true}}',
      200,
      headers: {Headers.contentTypeHeader: ['application/json']},
    );
  }

  @override
  void close({bool force = false}) {}
}

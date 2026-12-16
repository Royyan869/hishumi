// STAGE 3B / CANONICAL FIX: API base-URL convergence.
//
// All dev platforms use localhost:8080.  The Android emulator alias
// 10.0.2.2 has been removed — it silently broke physical devices.
// Physical devices use `adb reverse tcp:8080 tcp:8080` so localhost works.
// An explicit --dart-define=API_BASE_URL / API_WS_URL override takes
// precedence when the default is unsuitable.
//
// Staging targets the canonical Railway backend api-staging.hishumi.com.
// The retired host staging-api.hishumi.com has no DNS record; this suite
// locks the canonical contract so it cannot return.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/config/api_config.dart';

void main() {
  tearDown(() {
    // Restore the canonical environment after each test.
    ApiConfig.setEnvironment(ApiEnvironment.dev);
  });

  group('ApiConfig dev default (no override)', () {
    test('dev default no longer references the hard-coded LAN IP', () {
      ApiConfig.setEnvironment(ApiEnvironment.dev);
      expect(ApiConfig.baseUrl.contains('192.168.1.8'), isFalse);
      expect(ApiConfig.wsUrl.contains('192.168.1.8'), isFalse);
    });

    test('dev default no longer uses emulator-only 10.0.2.2', () {
      ApiConfig.setEnvironment(ApiEnvironment.dev);
      expect(ApiConfig.baseUrl.contains('10.0.2.2'), isFalse);
      expect(ApiConfig.wsUrl.contains('10.0.2.2'), isFalse);
    });

    test('dev default is localhost:8080 on all platforms', () {
      ApiConfig.setEnvironment(ApiEnvironment.dev);
      expect(ApiConfig.baseUrl, equals('http://localhost:8080/api/v1'));
      expect(ApiConfig.wsUrl, equals('ws://localhost:8080/api/v1/ws'));
    });

    test('prod URL stays on api.hishumi.com', () {
      ApiConfig.setEnvironment(ApiEnvironment.prod);
      expect(ApiConfig.baseUrl, equals('https://api.hishumi.com/api/v1'));
      expect(ApiConfig.wsUrl, equals('wss://api.hishumi.com/api/v1/ws'));
    });
  });

  group('ApiConfig canonical staging contract', () {
    test('staging REST base URL is the canonical api-staging host', () {
      ApiConfig.setEnvironment(ApiEnvironment.staging);
      expect(
        ApiConfig.baseUrl,
        equals('https://api-staging.hishumi.com/api/v1'),
      );
    });

    test('staging WS URL uses wss on the canonical api-staging host', () {
      ApiConfig.setEnvironment(ApiEnvironment.staging);
      expect(
        ApiConfig.wsUrl,
        equals('wss://api-staging.hishumi.com/api/v1/ws'),
      );
    });

    test('staging never references the retired staging-api host', () {
      ApiConfig.setEnvironment(ApiEnvironment.staging);
      expect(ApiConfig.baseUrl.contains('staging-api.hishumi.com'), isFalse);
      expect(ApiConfig.wsUrl.contains('staging-api.hishumi.com'), isFalse);
    });

    test('production never points at the staging host', () {
      ApiConfig.setEnvironment(ApiEnvironment.prod);
      expect(ApiConfig.baseUrl.contains('api-staging.hishumi.com'), isFalse);
      expect(ApiConfig.wsUrl.contains('api-staging.hishumi.com'), isFalse);
    });

    test('staging and production remain distinct environments', () {
      ApiConfig.setEnvironment(ApiEnvironment.staging);
      final stagingBase = ApiConfig.baseUrl;
      ApiConfig.setEnvironment(ApiEnvironment.prod);
      expect(ApiConfig.baseUrl, isNot(equals(stagingBase)));
      expect(ApiConfig.isStaging, isFalse);
      ApiConfig.setEnvironment(ApiEnvironment.staging);
      expect(ApiConfig.isStaging, isTrue);
    });
  });
}

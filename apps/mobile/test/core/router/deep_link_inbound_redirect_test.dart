// F8 — Inbound public URL → router redirect contract.
//
// Exercises the EXACT live composition (inbound validation + auth redirect)
// via the `resolveInboundRedirectForTest` seam, using a full URL string so host
// and scheme are the same values the platform delivers.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';

const _unauthState = AuthStateUnauthenticated();
const _unauthStatus = AppAuthStatus.unauthenticated;

String? _inbound(String uri) =>
    resolveInboundRedirectForTest(uri, _unauthState, _unauthStatus);

void main() {
  group('Canonical public URLs — guest is not forced to log in', () {
    test('content URL stays put (path already routes)', () {
      expect(_inbound('https://hishumi.com/post/c1'), isNull);
    });

    test('for-sale URL stays put', () {
      expect(_inbound('https://hishumi.com/for-sale/f1'), isNull);
    });

    test('auction URL stays put', () {
      expect(_inbound('https://hishumi.com/auction/a1'), isNull);
    });

    test('profile URL maps to the internal /user route', () {
      expect(_inbound('https://hishumi.com/profile/u1'), '/user/u1');
    });

    test('query string/fragment do not change the destination', () {
      expect(_inbound('https://hishumi.com/auction/a1?ref=x#y'), isNull);
      expect(_inbound('https://hishumi.com/profile/u1?ref=x'), '/user/u1');
    });

    test('authenticated user may still open a canonical content URL', () {
      expect(
        resolveInboundRedirectForTest(
          'https://hishumi.com/post/c1',
          _unauthState,
          AppAuthStatus.authenticated,
        ),
        isNull,
      );
    });
  });

  group('Non-canonical inbound URLs — refused, never navigated to', () {
    for (final raw in <String>[
      'https://evil.com/auction/a1', // wrong host
      'https://api.hishumi.com/auction/a1', // subdomain
      'https://hishumi.com.evil.com/auction/a1', // lookalike host
      'http://hishumi.com/auction/a1', // wrong scheme
      'https://hishumi.com/unknown/a1', // unknown path
      'https://hishumi.com/auction/a1/extra', // extra segment
      'https://hishumi.com/auction', // missing id
      'https://hishumi.com/post/', // empty id
      'https://hishumi.com/profile/edit', // reserved profile sub-route
    ]) {
      test('$raw -> /welcome', () {
        expect(_inbound(raw), '/welcome');
      });
    }
  });

  group('Internal locations (no host) keep existing behavior', () {
    test('internal /auction/:id -> no redirect', () {
      expect(_inbound('/auction/a1'), isNull);
    });

    test('internal /user/:id -> no redirect', () {
      expect(_inbound('/user/u1'), isNull);
    });

    test('internal /profile/:id -> normalizes to /user/:id', () {
      expect(_inbound('/profile/u1'), '/user/u1');
    });
  });

  group('Redirect convergence — no infinite loop', () {
    // The redirect must settle in one step: feeding the redirect's own output
    // back in must yield null (no further redirect).
    String? settle(String first) {
      final next = _inbound(first);
      if (next == null) return null;
      return _inbound(next);
    }

    test('canonical profile URL converges (profile -> user -> stable)', () {
      expect(_inbound('https://hishumi.com/profile/u1'), '/user/u1');
      expect(_inbound('/user/u1'), isNull);
      expect(settle('https://hishumi.com/profile/u1'), isNull);
    });

    test('internal /profile/:id converges (profile -> user -> stable)', () {
      expect(settle('/profile/u1'), isNull);
    });

    test('refused URL converges on the landing page', () {
      expect(_inbound('https://evil.com/auction/a1'), '/welcome');
      expect(_inbound('/welcome'), isNull);
      expect(settle('https://evil.com/auction/a1'), isNull);
    });

    test('canonical content URL is already stable (no redirect at all)', () {
      expect(settle('https://hishumi.com/post/c1'), isNull);
    });
  });
}

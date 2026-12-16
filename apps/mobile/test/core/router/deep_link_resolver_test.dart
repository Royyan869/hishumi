// F8 — Inbound public URL resolver (pure) contract.
//
// Proves the canonical mapping and the strict validation that guards inbound
// URLs, plus the cold-start holder semantics. Dependency-free: no router, no
// binding.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/src/router/deep_link.dart';

void main() {
  group('resolveCanonicalPublicLocation — canonical mapping', () {
    test('content -> /post/:id', () {
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/post/abc123'),
        ),
        '/post/abc123',
      );
    });

    test('for-sale -> /for-sale/:id', () {
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/for-sale/abc123'),
        ),
        '/for-sale/abc123',
      );
    });

    test('auction -> /auction/:id', () {
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/auction/abc123'),
        ),
        '/auction/abc123',
      );
    });

    test(
      'profile -> internal /user/:id (public path differs from internal route)',
      () {
        expect(
          resolveCanonicalPublicLocation(
            Uri.parse('https://hishumi.com/profile/abc123'),
          ),
          '/user/abc123',
        );
      },
    );

    test('host is case-insensitive; id is preserved verbatim', () {
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://HISHUMI.COM/auction/UUID-1234'),
        ),
        '/auction/UUID-1234',
      );
    });

    test('query string and fragment do not change the destination id', () {
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/auction/123?ref=x#frag'),
        ),
        '/auction/123',
      );
    });
  });

  group('resolveCanonicalPublicLocation — strict rejection', () {
    for (final raw in <String>[
      // wrong scheme
      'http://hishumi.com/auction/123',
      // wrong / lookalike hosts
      'https://evil.com/auction/123',
      'https://api.hishumi.com/auction/123',
      'https://hishumi.com.evil.com/auction/123',
      'https://web.hishumi.com/auction/123',
      // unknown / lookalike paths
      'https://hishumi.com/unknown/123',
      'https://hishumi.com/contentx/123',
      'https://hishumi.com/content',
      // extra segments
      'https://hishumi.com/auction/123/extra',
      // empty / missing id
      'https://hishumi.com/post/',
      'https://hishumi.com/auction',
      // reserved profile sub-routes are app-internal, never a public user id
      'https://hishumi.com/profile/edit',
      'https://hishumi.com/profile/personal-info',
      'https://hishumi.com/profile/addresses',
      // bare host
      'https://hishumi.com/',
      // custom scheme is NOT a public web URL
      'hishumi://app',
    ]) {
      test('rejects $raw', () {
        expect(resolveCanonicalPublicLocation(Uri.parse(raw)), isNull);
      });
    }
  });

  group('resolveCanonicalPublicLocation — id validation', () {
    test('rejects an id that decodes to contain a path separator', () {
      // '%2F' decodes to '/' inside the segment — not a usable id.
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/auction/a%2Fb'),
        ),
        isNull,
      );
    });

    test('rejects an overlong id', () {
      final longId = 'a' * 200;
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/auction/$longId'),
        ),
        isNull,
      );
    });

    test('accepts an opaque non-UUID id (no format is assumed)', () {
      expect(
        resolveCanonicalPublicLocation(
          Uri.parse('https://hishumi.com/auction/ab-12_CD'),
        ),
        '/auction/ab-12_CD',
      );
    });
  });

  group('resolveInboundLocation — router-facing tri-state', () {
    test('canonical web URL -> mapped internal location', () {
      expect(
        resolveInboundLocation(Uri.parse('https://hishumi.com/profile/a')),
        '/user/a',
      );
    });

    test('non-canonical web URL -> null (refused)', () {
      expect(
        resolveInboundLocation(Uri.parse('https://evil.com/auction/a')),
        isNull,
      );
    });

    test('internal location (no scheme) -> passthrough path', () {
      expect(resolveInboundLocation(Uri.parse('/auction/a')), '/auction/a');
      expect(resolveInboundLocation(Uri.parse('/profile/a')), '/profile/a');
    });

    test(
      'non-web scheme (hishumi://) -> passthrough path (does not break other flows)',
      () {
        expect(resolveInboundLocation(Uri.parse('hishumi://payment')), '');
      },
    );
  });

  group('ColdStartDeepLink — deferred, applied once', () {
    test('null / non-canonical default route -> no pending', () {
      expect(ColdStartDeepLink(null).hasPending, isFalse);
      expect(ColdStartDeepLink('/').hasPending, isFalse);
      expect(
        ColdStartDeepLink('https://evil.com/auction/1').hasPending,
        isFalse,
      );
    });

    test('canonical cold-start URL is held, not applied before ready', () {
      final holder = ColdStartDeepLink('https://hishumi.com/auction/cold1');
      expect(holder.hasPending, isTrue);
      // Not ready: still syncing.
      expect(
        holder.consume(isSyncingWithBackend: true, initializing: false),
        isNull,
      );
      expect(holder.hasPending, isTrue);
      // Not ready: still initializing.
      expect(
        holder.consume(isSyncingWithBackend: false, initializing: true),
        isNull,
      );
      expect(holder.hasPending, isTrue);
      // Ready: applied once.
      expect(
        holder.consume(isSyncingWithBackend: false, initializing: false),
        '/auction/cold1',
      );
      expect(holder.hasPending, isFalse);
      // Second call: never again.
      expect(
        holder.consume(isSyncingWithBackend: false, initializing: false),
        isNull,
      );
    });

    test('profile cold-start maps to the internal /user route', () {
      final holder = ColdStartDeepLink('https://hishumi.com/profile/cold2');
      expect(
        holder.consume(isSyncingWithBackend: false, initializing: false),
        '/user/cold2',
      );
    });
  });
}

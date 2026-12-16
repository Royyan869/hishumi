// AuthController profile-update lifecycle contract.
//
// Production call sites pinned here (auth_controller.dart):
//   - updateProfile() SUCCESS: invalidates profileViewDataProvider and clears
//     the initiating user's AvatarCacheService entry (feed cards cache avatar
//     URLs for 5 minutes; without the clear the feed renders the pre-edit
//     avatar until TTL).
//   - updateProfile() FAILURE: returns false WITHOUT mutating the global
//     auth state. AuthState.error maps to AppAuthStatus.unauthenticated,
//     which the router turns into a forced /welcome kick — a transient save
//     failure would discard the edit surface and the user's drafts
//     (same per-form contract as changePassword).
//
// These are source-contract proofs over the canonical AuthController file.
// (The previous revision of this test only exercised its own spy and cited
// call sites that did not exist in production — it now asserts the real
// source.)

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  final controllerSource = File(
    'lib/domains/user/identity/authentication/presentation/providers/auth_controller.dart',
  ).readAsStringSync();

  /// Extracts the updateProfile method body (from its signature to the next
  /// top-level closing at the same indentation).
  String updateProfileBody() {
    final start = controllerSource.indexOf('Future<bool> updateProfile({');
    expect(start, greaterThan(0), reason: 'updateProfile not found');
    // Skip past the parameter list (`}) async {`) so the first `\n  }` we
    // find is the method's own closing brace, not the signature's.
    final bodyStart = controllerSource.indexOf('}) async {', start);
    expect(bodyStart, greaterThan(start));
    final end = controllerSource.indexOf('\n  }', bodyStart);
    expect(end, greaterThan(bodyStart), reason: 'method end not found');
    return controllerSource.substring(start, end);
  }

  group('AuthController.updateProfile success path', () {
    test('clears the initiating user avatar cache entry', () {
      final body = updateProfileBody();
      expect(
        body.contains('clearUserCache(current.user.id)'),
        isTrue,
        reason:
            'AvatarCacheService holds a static 5-minute URL cache; a saved '
            'avatar change must evict it or feed cards stay stale',
      );
      expect(body.contains('avatarCacheServiceProvider'), isTrue);
    });

    test('cache clear is non-fatal (wrapped, cannot fail the save)', () {
      final body = updateProfileBody();
      final clearIdx = body.indexOf('clearUserCache');
      final tryIdx = body.lastIndexOf('try {', clearIdx);
      expect(
        tryIdx,
        greaterThan(0),
        reason: 'clearUserCache must sit in a try',
      );
      final catchIdx = body.indexOf('catch', clearIdx);
      expect(catchIdx, greaterThan(clearIdx));
    });

    test('invalidates the canonical profile cache', () {
      final body = updateProfileBody();
      expect(body.contains('ref.invalidate(profileViewDataProvider)'), isTrue);
      // NOTE 4E-4: the legacy profileStreamProvider invalidation is no longer
      // pinned here (4E-5 owns the legacy read teardown; production still
      // invalidates it until then).
    });
  });

  group('AuthController.updateProfile failure path', () {
    test('does NOT mutate the global auth state on failure', () {
      final body = updateProfileBody();
      expect(
        body.contains('AuthState.error('),
        isFalse,
        reason:
            'AuthState.error → AppAuthStatus.unauthenticated → router kicks '
            'the live session to /welcome. A per-form save failure must only '
            'return false; the caller renders the inline error.',
      );
      expect(
        body.contains('_setState('),
        isFalse,
        reason: 'no state transition at all on the failure path',
      );
    });

    test('failure still returns false to the caller', () {
      final body = updateProfileBody();
      final elseIdx = body.indexOf('} else {');
      expect(elseIdx, greaterThan(0));
      final elseBranch = body.substring(elseIdx);
      expect(elseBranch.contains('return false;'), isTrue);
    });
  });
}

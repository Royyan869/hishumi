// Edit Profile photo save flow — source contract over the canonical save
// orchestrator, screen, and crop processor.
//
// Business truths pinned here (Owner decisions):
//   1. Store-photo replacement sends the optimistic-concurrency token and
//      handles 409 without overwriting the other device's change.
//   2. The seller PATCH runs BEFORE the profile PATCH so a version conflict
//      aborts the whole save with nothing persisted.
//   3. The version token is resolved BEFORE the S3 upload — a save that
//      cannot obtain a token never overwrites the existing bytes.
//   4. Avatar removal persists the explicit '' clear signal (never null,
//      which the datasource would silently drop from the PATCH body).
//   5. Untouched avatar/cover are omitted from the PATCH entirely.
//   6. Crop failure never arms a photo removal (no onCropped(null), and the
//      screen callbacks ignore a null path).
//
// These are source-contract proofs over the production files in the same
// style as edit_profile_username_immutability_test — asserting the actual
// implementation surface, not a parallel stub.

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

String _readSource(String relativePath) =>
    File(relativePath).readAsStringSync();

/// Extracts a balanced-brace block that starts at [startMarker].
String _blockAfter(String source, String startMarker) {
  final start = source.indexOf(startMarker);
  expect(
    start,
    greaterThanOrEqualTo(0),
    reason: 'marker not found: $startMarker',
  );
  final open = source.indexOf('{', start);
  var depth = 1;
  var cursor = open + 1;
  while (cursor < source.length && depth > 0) {
    if (source[cursor] == '{') depth++;
    if (source[cursor] == '}') depth--;
    cursor++;
  }
  return source.substring(open, cursor);
}

void main() {
  final saveHandler = _readSource(
    'lib/domains/user/profile/presentation/screens/edit_profile/edit_profile_save_handler.dart',
  );
  final screen = _readSource(
    'lib/domains/user/profile/presentation/screens/unified_edit_profile_screen.dart',
  );
  final processor = _readSource(
    'lib/shared/widgets/avatar_image_processor.dart',
  );

  group('Store photo version token', () {
    test('seller PATCH carries expected_store_image_version', () {
      expect(
        saveHandler.contains('expectedStoreImageVersion: storeImageVersion'),
        isTrue,
        reason:
            'the backend REQUIRES the token for any store_image_url present; '
            'omitting it guarantees 409 STORE_IMAGE_CONFLICT',
      );
    });

    test('screen hydrates the version token for sellers', () {
      expect(screen.contains('_hydrateStoreImageVersion'), isTrue);
      expect(
        screen.contains("profile['store_image_version']"),
        isTrue,
        reason: 'baseline token comes from GET /seller/profile',
      );
    });

    test('token is resolved BEFORE the S3 upload', () {
      final resolve = _blockAfter(
        saveHandler,
        // The METHOD DEFINITION (typed parameter), not the call site in save().
        '_resolveStoreImageReference(String storeName)',
      );
      final versionIdx = resolve.indexOf('_currentStoreImageVersion()');
      final uploadIdx = resolve.indexOf('uploadStorePhoto');
      expect(versionIdx, greaterThan(0), reason: 'version fetch missing');
      expect(uploadIdx, greaterThan(0), reason: 'upload call missing');
      expect(
        versionIdx,
        lessThan(uploadIdx),
        reason:
            'a save that cannot obtain a token must abort before overwriting '
            'the existing S3 bytes (fixed-key contract)',
      );
    });

    test('version-only failure blocks the photo change', () {
      // Both removal and upload paths must return isError when the token is
      // unavailable — never a tokenless PATCH.
      final resolve = _blockAfter(
        saveHandler,
        '_resolveStoreImageReference(String storeName)',
      );
      expect(resolve.contains('l10n.editProfileStorePhotoSaveFailed'), isTrue);
    });
  });

  group('409 conflict handling', () {
    test('conflict branch keys on STORE_IMAGE_CONFLICT / 409', () {
      expect(saveHandler.contains('STORE_IMAGE_CONFLICT'), isTrue);
      expect(saveHandler.contains('e.statusCode == 409'), isTrue);
    });

    test('conflict refreshes the baseline token and aborts without retry', () {
      final conflictIdx = saveHandler.indexOf('isVersionConflict =');
      expect(conflictIdx, greaterThan(0));
      final branch = saveHandler.substring(conflictIdx);
      final returnIdx = branch.indexOf('return;');
      final refreshIdx = branch.indexOf('_refreshStoreImageVersion()');
      expect(refreshIdx, greaterThan(0), reason: 'must re-read the token');
      expect(
        refreshIdx,
        lessThan(returnIdx),
        reason: 'refresh happens, then the save aborts — no auto-retry loop',
      );
      // There is exactly ONE updateSellerProfile call site — no hidden retry.
      expect(
        'updateSellerProfile('.allMatches(saveHandler).length,
        1,
        reason: 'a second call would overwrite the latest change on conflict',
      );
    });
  });

  group('Save ordering', () {
    test('seller PATCH runs before the profile PATCH', () {
      final sellerIdx = saveHandler.indexOf('.updateSellerProfile(');
      final profileIdx = saveHandler.indexOf('_saveProfile(');
      expect(sellerIdx, greaterThan(0));
      expect(profileIdx, greaterThan(0));
      expect(
        sellerIdx,
        lessThan(profileIdx),
        reason:
            'the seller write is the only one that can 409; running it first '
            'means a conflict aborts with nothing persisted',
      );
    });

    test('canonical profile caches invalidate after the seller write', () {
      // Even when the profile PATCH below then fails, the saved store
      // name/photo must become visible — invalidation after the seller PATCH
      // (and again inside updateProfile on profile success) guarantees it.
      final sellerIdx = saveHandler.indexOf('.updateSellerProfile(');
      final afterSeller = saveHandler.substring(sellerIdx);
      expect(
        afterSeller.contains('ref.invalidate(profileViewDataProvider)'),
        isTrue,
      );
    });
  });

  group('Avatar and cover clear/omit contract', () {
    test('avatar removal persists the explicit empty-string clear signal', () {
      final removal = _blockAfter(saveHandler, 'isAvatarMarkedForRemoval) {');
      expect(
        removal.contains("data: ''"),
        isTrue,
        reason:
            'null would be dropped from the PATCH body (non-null-only build) '
            'and the removal would silently never persist',
      );
    });

    test('untouched avatar is omitted from the PATCH', () {
      expect(
        saveHandler.contains(
          'photoUrl: avatarChanged ? avatarReference : null',
        ),
        isTrue,
        reason: 'an unrelated save must never rewrite the avatar reference',
      );
    });

    test('untouched cover is omitted from the PATCH', () {
      expect(
        saveHandler.contains(
          'coverPhotoUrl: includeCover ? coverReference : null',
        ),
        isTrue,
      );
    });
  });

  group('Crop failure never arms removal', () {
    test('processor has no onCropped(null) on any path', () {
      expect(
        processor.contains('onCropped(null)'),
        isFalse,
        reason:
            'a null here is indistinguishable from an intentional removal on '
            'the Edit Profile screens and would sacrifice the old photo',
      );
    });

    test('screen crop callbacks ignore a null path', () {
      for (final stale in [
        '_isCoverMarkedForRemoval = path == null',
        '_isAvatarMarkedForRemoval = path == null',
        '_isStorePhotoMarkedForRemoval = path == null',
      ]) {
        expect(
          screen.contains(stale),
          isFalse,
          reason: 'crop callbacks must not arm removal ($stale)',
        );
      }
      expect('if (path == null) return;'.allMatches(screen).length, 3);
    });

    test('picking after removal replaces the pending removal', () {
      // Each change callback clears its removal flag when a real path lands.
      expect(screen.contains('_isAvatarMarkedForRemoval = false'), isTrue);
      expect(screen.contains('_isCoverMarkedForRemoval = false'), isTrue);
      expect(screen.contains('_isStorePhotoMarkedForRemoval = false'), isTrue);
    });
  });
}

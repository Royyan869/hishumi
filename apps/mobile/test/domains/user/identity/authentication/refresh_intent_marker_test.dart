import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_local_storage_service.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_intent_marker.dart';

/// Controllable secure-storage double: records every call so tests can
/// prove which storage operations the marker module performs (and that it
/// never deletes).
class _RecordingStorage implements ILocalStorageService {
  final Map<String, String> secure = {};
  final List<String> calls = [];
  bool failWrite = false;
  bool failMarkerRead = false;
  bool failRefreshRead = false;
  bool throwOnWrite = false;

  @override
  Future<Result<void>> setSecureString(String key, String value) async {
    calls.add('write:$key');
    if (throwOnWrite) throw StateError('storage exploded');
    if (failWrite) return Result.error('write failed');
    secure[key] = value;
    return Result.success(null);
  }

  @override
  Future<Result<String?>> getSecureString(String key) async {
    calls.add('read:$key');
    if (failMarkerRead) return Result.error('read failed');
    return Result.success(secure[key]);
  }

  @override
  Future<Result<String?>> readHiShumiRefreshToken() async {
    calls.add('readRefresh');
    if (failRefreshRead) return Result.error('read failed');
    return Result.success(secure['refresh_token']);
  }

  bool get performedAnyDelete =>
      calls.any((c) => c.startsWith('delete') || c.startsWith('remove'));

  @override
  dynamic noSuchMethod(Invocation inv) => super.noSuchMethod(inv);
}

const String _oldToken = 'old-refresh-token-aaa';
const String _newToken = 'new-refresh-token-bbb';

void main() {
  group('RefreshIntentMarker (R2-a foundation)', () {
    test('1. marker can be written and read back', () async {
      final storage = _RecordingStorage()..secure['refresh_token'] = _oldToken;
      final marker = RefreshIntentMarker(storage: storage);

      final recorded = await marker.recordIntent(refreshToken: _oldToken);
      expect(recorded.isSuccess, isTrue);
      expect(
        storage.calls.where((c) => c == 'write:refresh_intent_marker'),
        hasLength(1),
      );

      expect(await marker.inspect(), RefreshIntentInspection.match);
      expect(storage.performedAnyDelete, isFalse);
    });

    test('2. exact match yields match', () async {
      final storage = _RecordingStorage()..secure['refresh_token'] = _oldToken;
      final marker = RefreshIntentMarker(storage: storage);

      await marker.recordIntent(refreshToken: _oldToken);

      expect(await marker.inspect(), RefreshIntentInspection.match);
    });

    test('3. different token yields mismatch', () async {
      final storage = _RecordingStorage()..secure['refresh_token'] = _newToken;
      final marker = RefreshIntentMarker(storage: storage);

      await marker.recordIntent(refreshToken: _oldToken);

      expect(await marker.inspect(), RefreshIntentInspection.mismatch);
    });

    test('4. missing marker yields markerAbsent', () async {
      final storage = _RecordingStorage()..secure['refresh_token'] = _oldToken;
      final marker = RefreshIntentMarker(storage: storage);

      expect(await marker.inspect(), RefreshIntentInspection.markerAbsent);
      expect(storage.performedAnyDelete, isFalse);
    });

    test('5. corrupt marker is not treated as absent', () async {
      final storage = _RecordingStorage()
        ..secure['refresh_token'] = _oldToken
        ..secure[RefreshIntentMarker.markerKey] = 'not-json{{{';
      final marker = RefreshIntentMarker(storage: storage);

      final outcome = await marker.inspect();

      expect(outcome, RefreshIntentInspection.corrupt);
      expect(outcome, isNot(RefreshIntentInspection.markerAbsent));
    });

    test('5b. wrong-version envelope is corrupt, not absent', () async {
      final storage = _RecordingStorage()
        ..secure['refresh_token'] = _oldToken
        ..secure[RefreshIntentMarker.markerKey] =
            '{"v":999,"token":"$_oldToken"}';
      final marker = RefreshIntentMarker(storage: storage);

      expect(await marker.inspect(), RefreshIntentInspection.corrupt);
    });

    test('6. storage read failure is distinguished from absent', () async {
      final failingMarker = _RecordingStorage()..failMarkerRead = true;
      expect(
        await RefreshIntentMarker(storage: failingMarker).inspect(),
        RefreshIntentInspection.storageReadFailure,
      );

      final failingToken = _RecordingStorage()
        ..secure[RefreshIntentMarker.markerKey] =
            '{"v":1,"token":"$_oldToken"}'
        ..failRefreshRead = true;
      expect(
        await RefreshIntentMarker(storage: failingToken).inspect(),
        RefreshIntentInspection.storageReadFailure,
      );

      // Absence is absence: no error, null value reads as markerAbsent.
      final empty = _RecordingStorage();
      expect(
        await RefreshIntentMarker(storage: empty).inspect(),
        RefreshIntentInspection.markerAbsent,
      );
    });

    test('7. write failure never reports success', () async {
      final failing = _RecordingStorage()..failWrite = true;
      final result = await RefreshIntentMarker(
        storage: failing,
      ).recordIntent(refreshToken: _oldToken);
      expect(result.isError, isTrue);
      expect(result.error ?? '', isNot(contains(_oldToken)));

      final throwing = _RecordingStorage()..throwOnWrite = true;
      final thrown = await RefreshIntentMarker(
        storage: throwing,
      ).recordIntent(refreshToken: _oldToken);
      expect(thrown.isError, isTrue);

      // Empty token is refused without touching storage.
      final storage = _RecordingStorage();
      final empty = await RefreshIntentMarker(
        storage: storage,
      ).recordIntent(refreshToken: '   ');
      expect(empty.isError, isTrue);
      expect(storage.calls, isEmpty);
    });

    test('7b. padded token is rejected without normalization or write',
        () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);

      final padded = await marker.recordIntent(refreshToken: '  $_oldToken  ');
      expect(padded.isError, isTrue);
      expect(padded.error ?? '', isNot(contains(_oldToken)));
      expect(storage.calls, isEmpty);

      // Exact comparison: a padded stored value does not match the
      // unpadded snapshot, and vice versa.
      final exact = _RecordingStorage()
        ..secure['refresh_token'] = '  $_oldToken';
      await RefreshIntentMarker(storage: exact).recordIntent(
        refreshToken: _oldToken,
      );
      // recordIntent stores the exact input; craft the padded side manually.
      exact.secure['refresh_token'] = '  $_oldToken';
      expect(
        await RefreshIntentMarker(storage: exact).inspect(),
        RefreshIntentInspection.mismatch,
      );
    });

    test('8. module performs no deletion through any exercised path',
        () async {
      final storage = _RecordingStorage()..secure['refresh_token'] = _oldToken;
      final marker = RefreshIntentMarker(storage: storage);

      await marker.recordIntent(refreshToken: _oldToken);
      await marker.inspect();
      await marker.recordIntent(refreshToken: _newToken);
      await marker.inspect();

      expect(storage.performedAnyDelete, isFalse);
      expect(
        storage.calls.any(
          (c) =>
              c.contains('delete') ||
              c.contains('remove') ||
              c.contains('clear'),
        ),
        isFalse,
      );
    });

    test('9. overwrite replaces the previous snapshot', () async {
      final storage = _RecordingStorage()..secure['refresh_token'] = _newToken;
      final marker = RefreshIntentMarker(storage: storage);

      await marker.recordIntent(refreshToken: _oldToken);
      expect(await marker.inspect(), RefreshIntentInspection.mismatch);

      await marker.recordIntent(refreshToken: _newToken);
      expect(await marker.inspect(), RefreshIntentInspection.match);
      expect(
        storage.calls.where((c) => c == 'write:refresh_intent_marker'),
        hasLength(2),
      );
    });

    test('10. token never appears in logs or error output', () async {
      final storage = _RecordingStorage()
        ..secure['refresh_token'] = _oldToken
        ..failWrite = true;
      final marker = RefreshIntentMarker(storage: storage);

      final writeError = await marker.recordIntent(refreshToken: _oldToken);
      expect(writeError.isError, isTrue);
      expect(writeError.error ?? '', isNot(contains(_oldToken)));
      expect(writeError.error ?? '', isNot(contains('aaa')));

      // Inspection outcomes are bare enums — no credential material.
      final inspectOutcome = await marker.inspect();
      expect('$inspectOutcome', isNot(contains(_oldToken)));
      expect(RefreshIntentInspection.values.map((e) => e.name), isNotEmpty);
    });

    test('missing current token reads as mismatch, not match', () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);

      await marker.recordIntent(refreshToken: _oldToken);

      // Nothing stored to suspect: match must be impossible.
      expect(await marker.inspect(), RefreshIntentInspection.mismatch);
    });
  });

  group('RefreshIntentMarker.inspectToken (R2-c explicit candidate)', () {
    test('marker absent returns markerAbsent', () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);

      expect(
        await marker.inspectToken(refreshToken: _oldToken),
        RefreshIntentInspection.markerAbsent,
      );
    });

    test('exact candidate matching marker returns match', () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);

      expect(
        await marker.inspectToken(refreshToken: _oldToken),
        RefreshIntentInspection.match,
      );
    });

    test('different candidate returns mismatch', () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);

      expect(
        await marker.inspectToken(refreshToken: _newToken),
        RefreshIntentInspection.mismatch,
      );
    });

    test('empty candidate is rejected safely (never a proceed outcome)',
        () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);

      for (final bad in <String>['', '   ']) {
        final outcome = await marker.inspectToken(refreshToken: bad);
        expect(outcome, isNot(RefreshIntentInspection.mismatch));
        expect(outcome, isNot(RefreshIntentInspection.markerAbsent));
        expect(outcome, RefreshIntentInspection.corrupt);
      }
    });

    test('whitespace-padded candidate is rejected safely without matching',
        () async {
      final storage = _RecordingStorage();
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);

      // Byte-exact: the padded candidate is not the recorded snapshot,
      // and refusal must fail closed rather than read as mismatch.
      expect(
        await marker.inspectToken(refreshToken: '  $_oldToken'),
        RefreshIntentInspection.corrupt,
      );
      expect(
        await marker.inspectToken(refreshToken: '$_oldToken '),
        RefreshIntentInspection.corrupt,
      );
    });

    test('corrupt marker returns corrupt', () async {
      final storage = _RecordingStorage()
        ..secure[RefreshIntentMarker.markerKey] = 'not-json{{{';
      final marker = RefreshIntentMarker(storage: storage);

      expect(
        await marker.inspectToken(refreshToken: _oldToken),
        RefreshIntentInspection.corrupt,
      );
    });

    test('marker storage read failure returns storageReadFailure', () async {
      final storage = _RecordingStorage()..failMarkerRead = true;
      final marker = RefreshIntentMarker(storage: storage);

      expect(
        await marker.inspectToken(refreshToken: _oldToken),
        RefreshIntentInspection.storageReadFailure,
      );
    });

    test('explicit inspection does not read credential storage', () async {
      final storage = _RecordingStorage()
        ..secure['refresh_token'] = _newToken;
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);
      storage.calls.clear();

      // The stored credential differs from both the marker and the
      // candidate: a storage-reading implementation would observe it.
      expect(
        await marker.inspectToken(refreshToken: _oldToken),
        RefreshIntentInspection.match,
      );
      expect(
        storage.calls.where((c) => c == 'readRefresh'),
        isEmpty,
      );
      expect(
        storage.calls,
        contains('read:${RefreshIntentMarker.markerKey}'),
      );
    });

    test('explicit inspection mutates neither marker nor credentials',
        () async {
      final storage = _RecordingStorage()
        ..secure['refresh_token'] = _oldToken;
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);
      final markerBefore = storage.secure[RefreshIntentMarker.markerKey];
      storage.calls.clear();

      await marker.inspectToken(refreshToken: _oldToken);
      await marker.inspectToken(refreshToken: _newToken);

      expect(storage.secure[RefreshIntentMarker.markerKey], markerBefore);
      expect(storage.secure['refresh_token'], _oldToken);
      expect(storage.performedAnyDelete, isFalse);
      expect(
        storage.calls.any((c) => c.startsWith('write:')),
        isFalse,
      );
    });

    test('no-argument inspect() boot behavior is unchanged', () async {
      // Match path still consults the live credential.
      final storage = _RecordingStorage()..secure['refresh_token'] = _oldToken;
      final marker = RefreshIntentMarker(storage: storage);
      await marker.recordIntent(refreshToken: _oldToken);

      expect(await marker.inspect(), RefreshIntentInspection.match);
      expect(
        storage.calls.where((c) => c == 'readRefresh'),
        isNotEmpty,
      );
    });
  });
}

import 'dart:async';
import 'dart:collection';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/providers/core_providers.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/repositories/i_auth_repository.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';

/// Scriptable credential store: records write starts/ends in order and can
/// hold individual saves open via per-call gate completers, so concurrency
/// is driven deterministically without arbitrary delays.
class _ScriptedCredentialStore implements ILocalStorageService {
  final List<String> starts = [];
  final List<String> ends = [];
  final Queue<Completer<Result<void>>> saveGates = Queue();
  Result<void>? saveResult;
  Result<void>? clearResult;

  /// When true, the save writes access then reports a refresh-write
  /// failure — a scripted partial write.
  bool failAfterAccessWrite = false;
  bool accessWriteObserved = false;

  @override
  Future<Result<void>> saveHiShumiCredential(
    String accessToken,
    String refreshToken,
  ) async {
    starts.add('save');
    if (failAfterAccessWrite) {
      accessWriteObserved = true;
      ends.add('save');
      return Result<void>.error('refresh write failed', code: 'IO_ERROR');
    }
    if (saveGates.isNotEmpty) {
      final outcome = await saveGates.removeFirst().future;
      ends.add('save');
      return outcome;
    }
    ends.add('save');
    return saveResult ?? Result<void>.success(null);
  }

  @override
  Future<Result<void>> clearHiShumiCredential() async {
    starts.add('clear');
    ends.add('clear');
    return clearResult ?? Result<void>.success(null);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NullLogger implements ILoggerService {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NullAnalytics implements IAnalyticsRepository {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NullAuthRepo implements IAuthRepository {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

/// Real controller wiring with only the async listener disabled, so the
/// credential gate is built exactly as in production.
class _TestAuth extends AuthController {
  @override
  bool get shouldInitializeAuthListener => false;
}

/// Flush queued microtasks/event-loop turns so enqueued gate operations
/// start. Not a timing assumption: gated operations stay parked on their
/// scripted completers regardless of how many turns run.
Future<void> _pump() async {
  await Future<void>.delayed(Duration.zero);
  await Future<void>.delayed(Duration.zero);
  await Future<void>.delayed(Duration.zero);
}

void main() {
  group('CredentialGate (Phase 2A)', () {
    test('1. concurrent saves execute serially in order', () async {
      final store = _ScriptedCredentialStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );
      final releaseFirst = Completer<Result<void>>();
      store.saveGates.add(releaseFirst);

      final first = gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a1',
        refreshToken: 'r1',
      );
      final second = gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a2',
        refreshToken: 'r2',
      );
      await _pump();

      // Second save has not touched storage while the first is parked.
      expect(store.starts, ['save']);

      releaseFirst.complete(Result<void>.success(null));
      final r1 = await first;
      final r2 = await second;

      expect(r1.isSuccess, isTrue);
      expect(r2.isSuccess, isTrue);
      expect(store.starts, ['save', 'save']);
      expect(store.ends, ['save', 'save']);
    });

    test('2. save and clear do not interleave', () async {
      final store = _ScriptedCredentialStore();
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );
      final releaseSave = Completer<Result<void>>();
      store.saveGates.add(releaseSave);

      final save = gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );
      final clear = gate.clearCredentials(ticketGeneration: 1);
      await _pump();

      expect(store.starts, ['save']);

      releaseSave.complete(Result<void>.success(null));
      expect((await save).isSuccess, isTrue);
      expect((await clear).isSuccess, isTrue);
      expect(store.starts, ['save', 'clear']);
    });

    test('3. stale ticket is rejected before storage mutation', () async {
      final store = _ScriptedCredentialStore();
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 2,
      );

      final save = await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );
      final clear = await gate.clearCredentials(ticketGeneration: 1);

      expect(save.isError, isTrue);
      expect(save.errorCode, CredentialGate.staleTicketCode);
      expect(clear.isError, isTrue);
      expect(clear.errorCode, CredentialGate.staleTicketCode);
      expect(store.starts, isEmpty);
    });

    test('4. queued operation gone stale touches no storage', () async {
      final store = _ScriptedCredentialStore();
      var generation = 1;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => generation,
      );
      final releaseFirst = Completer<Result<void>>();
      store.saveGates.add(releaseFirst);

      final first = gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a1',
        refreshToken: 'r1',
      );
      final second = gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a2',
        refreshToken: 'r2',
      );
      await _pump();
      expect(store.starts, ['save']);

      // Generation moves while the first write is parked and the second
      // is queued.
      generation = 2;
      releaseFirst.complete(Result<void>.success(null));

      // First write ran to completion but is marked stale; the queued
      // second never touched storage.
      final r1 = await first;
      final r2 = await second;
      expect(r1.isError, isTrue);
      expect(r1.errorCode, CredentialGate.staleTicketCode);
      expect(r2.isError, isTrue);
      expect(r2.errorCode, CredentialGate.staleTicketCode);
      expect(store.starts, ['save']);
      expect(store.ends, ['save']);
    });

    test('5. storage failure propagates unchanged', () async {
      final store = _ScriptedCredentialStore()
        ..saveResult = Result<void>.error('disk full', code: 'IO_ERROR')
        ..clearResult = Result<void>.error('disk full', code: 'IO_ERROR');
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );

      final save = await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );
      final clear = await gate.clearCredentials(ticketGeneration: 1);

      expect(save.isError, isTrue);
      expect(save.error, 'disk full');
      expect(save.errorCode, 'IO_ERROR');
      expect(clear.isError, isTrue);
      expect(clear.errorCode, 'IO_ERROR');
    });

    test('6. partial write is never reported as success', () async {
      final store = _ScriptedCredentialStore()..failAfterAccessWrite = true;
      final gate = CredentialGate(
        storage: store,
        currentGeneration: () => 1,
      );

      final result = await gate.saveCredentials(
        ticketGeneration: 1,
        accessToken: 'a',
        refreshToken: 'r',
      );

      expect(store.accessWriteObserved, isTrue);
      expect(result.isError, isTrue);
      expect(result.isSuccess, isFalse);
    });

    test('7. gate is a single instance per AuthController', () async {
      final store = _ScriptedCredentialStore();
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(_TestAuth.new),
          loggerServiceProvider.overrideWithValue(_NullLogger()),
          localStorageServiceProvider.overrideWithValue(store),
          coreAnalyticsRepositoryProvider.overrideWithValue(_NullAnalytics()),
          authRepositoryProvider.overrideWithValue(_NullAuthRepo()),
        ],
      );
      addTearDown(container.dispose);

      final controller = container.read(authControllerProvider.notifier);
      expect(identical(controller.credentialGate, controller.credentialGate),
          isTrue);

      final result = await controller.credentialGate.saveCredentials(
        ticketGeneration: 0,
        accessToken: 'a',
        refreshToken: 'r',
      );
      expect(result.isSuccess, isTrue);
      expect(store.starts, ['save']);
    });
  });
}

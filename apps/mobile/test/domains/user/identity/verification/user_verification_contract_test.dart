import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/core/api/exceptions/api_exception.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/user/identity/verification/data/remote/verification_datasource.dart';
import 'package:hishumi/domains/user/identity/verification/data/repositories/user_verification_repository.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';
import 'package:hishumi/domains/user/identity/verification/presentation/providers/user_verification_provider.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/withdraw_dialog.dart';

class _NoopLogger implements ILoggerService {
  @override
  dynamic noSuchMethod(Invocation invocation) =>
      Future.value(Result.success(null));
}

class _DummyApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _FakeVerificationDatasource extends VerificationDatasource {
  _FakeVerificationDatasource() : super(_DummyApiClient());

  final List<Completer<VerificationStatusDto>> pending = [];

  VerificationStatusDto? dto;
  Object? error;
  int calls = 0;

  @override
  Future<VerificationStatusDto> getVerificationStatus() {
    calls++;
    if (error != null) {
      return Future<VerificationStatusDto>.error(error!);
    }
    final value = dto;
    if (value != null) {
      return Future<VerificationStatusDto>.value(value);
    }
    final completer = Completer<VerificationStatusDto>();
    pending.add(completer);
    return completer.future;
  }
}

class _MutableBindingNotifier extends Notifier<SessionBinding?> {
  @override
  SessionBinding? build() =>
      const SessionBinding(userId: 'seller-A', generation: 0);

  void set(SessionBinding? value) => state = value;
}

final _mutableBindingProvider =
    NotifierProvider<_MutableBindingNotifier, SessionBinding?>(
      _MutableBindingNotifier.new,
    );

UserVerificationRepository _repository(_FakeVerificationDatasource ds) {
  return UserVerificationRepository(datasource: ds, logger: _NoopLogger());
}

ProviderContainer _container(_FakeVerificationDatasource ds) {
  return ProviderContainer(
    overrides: [
      sessionBindingProvider.overrideWithValue(
        const SessionBinding(userId: 'seller-A', generation: 0),
      ),
      userVerificationRepositoryProvider.overrideWithValue(_repository(ds)),
    ],
  );
}

ProviderContainer _unboundContainer(_FakeVerificationDatasource ds) {
  return ProviderContainer(
    overrides: [
      sessionBindingProvider.overrideWithValue(null),
      userVerificationRepositoryProvider.overrideWithValue(_repository(ds)),
    ],
  );
}

ProviderContainer _identityContainer(_FakeVerificationDatasource ds) {
  return ProviderContainer(
    overrides: [
      sessionBindingProvider.overrideWith(
        (ref) => ref.watch(_mutableBindingProvider),
      ),
      userVerificationRepositoryProvider.overrideWithValue(_repository(ds)),
    ],
  );
}

DioException _httpFailure({
  required int statusCode,
  required ApiException exception,
}) {
  final requestOptions = RequestOptions(path: '/verification/status');
  return DioException(
    requestOptions: requestOptions,
    response: Response<void>(
      requestOptions: requestOptions,
      statusCode: statusCode,
    ),
    type: DioExceptionType.badResponse,
    error: exception,
  );
}

const _approvedNudge = VerificationStatusDto(status: 'approved');

void main() {
  group('Global user verification state contract', () {
    test('initial state is unknown, not a business-negative status', () {
      const state = UserVerificationState.unknown();

      expect(state.fetchState, UserVerificationFetchState.unknown);
      expect(state.status, isNull);
      expect(state.isLoading, isFalse);
      expect(state.isResolved, isFalse);
      expect(state.isFailure, isFalse);
      expect(state.isVerified, isFalse);
    });

    test('notifier build does not call the network and stays unknown', () {
      final ds = _FakeVerificationDatasource();
      final container = _container(ds);
      addTearDown(container.dispose);

      final state = container.read(userVerificationNotifierProvider);

      expect(state.fetchState, UserVerificationFetchState.unknown);
      expect(state.status, isNull);
      expect(ds.calls, 0);
    });

    test(
      'ensureLoaded fetches approved once and derives payout authority',
      () async {
        final ds = _FakeVerificationDatasource()..dto = _approvedNudge;
        final container = _container(ds);
        addTearDown(container.dispose);

        final notifier = container.read(
          userVerificationNotifierProvider.notifier,
        );
        await notifier.ensureLoaded();
        await notifier.ensureLoaded();

        final state = container.read(userVerificationNotifierProvider);
        expect(state.fetchState, UserVerificationFetchState.success);
        expect(state.status, UserVerificationStatus.approved);
        expect(state.isVerified, isTrue);
        expect(hasPayoutAuthority(state), isTrue);
        expect(ds.calls, 1, reason: 'a resolved status must not refetch');
      },
    );

    test(
      'an unrecognized lifecycle status is an error, not notSubmitted',
      () async {
        final ds = _FakeVerificationDatasource()
          ..dto = const VerificationStatusDto(status: 'mystery_state');
        final container = _container(ds);
        addTearDown(container.dispose);

        await container
            .read(userVerificationNotifierProvider.notifier)
            .loadStatus();

        final state = container.read(userVerificationNotifierProvider);
        expect(state.fetchState, UserVerificationFetchState.failure);
        expect(state.status, isNull);
        expect(state.isResolved, isFalse);
        expect(ds.calls, 1);
      },
    );

    test('HTTP 401 is an error, not notSubmitted', () async {
      final ds = _FakeVerificationDatasource()
        ..error = _httpFailure(
          statusCode: 401,
          exception: const UnauthorizedException(message: 'unauthorized'),
        );
      final container = _container(ds);
      addTearDown(container.dispose);

      await container
          .read(userVerificationNotifierProvider.notifier)
          .loadStatus();

      final state = container.read(userVerificationNotifierProvider);
      expect(state.fetchState, UserVerificationFetchState.failure);
      expect(state.status, isNull);
      expect(state.errorCode, 'UNAUTHORIZED');
    });

    test('a failed refresh preserves the previously approved status', () async {
      final ds = _FakeVerificationDatasource()..dto = _approvedNudge;
      final container = _container(ds);
      addTearDown(container.dispose);

      final notifier = container.read(
        userVerificationNotifierProvider.notifier,
      );
      await notifier.loadStatus();
      expect(
        container.read(userVerificationNotifierProvider).status,
        UserVerificationStatus.approved,
      );

      ds.error = _httpFailure(
        statusCode: 500,
        exception: const ServerException(message: 'boom'),
      );
      await notifier.loadStatus(force: true);

      final state = container.read(userVerificationNotifierProvider);
      expect(state.fetchState, UserVerificationFetchState.success);
      expect(state.status, UserVerificationStatus.approved);
      expect(state.isVerified, isTrue);
      expect(state.errorMessage, isNotNull);
      expect(state.errorCode, isNotNull);
      expect(ds.calls, 2);
    });

    test('no committed session sends no KYC request', () async {
      final ds = _FakeVerificationDatasource()..dto = _approvedNudge;
      final container = _unboundContainer(ds);
      addTearDown(container.dispose);

      await container
          .read(userVerificationNotifierProvider.notifier)
          .loadStatus(force: true);

      final state = container.read(userVerificationNotifierProvider);
      expect(ds.calls, 0);
      expect(state.isFailure, isTrue);
      expect(state.status, isNull);
      expect(state.errorCode, 'SESSION_NOT_READY');
    });

    test('same-user relogin resets stale status via new generation', () async {
      final ds = _FakeVerificationDatasource()..dto = _approvedNudge;
      final container = _identityContainer(ds);
      addTearDown(container.dispose);

      final notifier = container.read(
        userVerificationNotifierProvider.notifier,
      );
      await notifier.loadStatus();
      expect(
        container.read(userVerificationNotifierProvider).status,
        UserVerificationStatus.approved,
      );

      container
          .read(_mutableBindingProvider.notifier)
          .set(const SessionBinding(userId: 'seller-A', generation: 1));
      expect(
        container.read(userVerificationNotifierProvider).fetchState,
        UserVerificationFetchState.unknown,
        reason: 'same-user new generation must reset prior verification state',
      );
      expect(
        container.read(userVerificationNotifierProvider).status,
        isNull,
      );
    });

    test('concurrent loads share one request', () async {
      final ds = _FakeVerificationDatasource();
      final container = _container(ds);
      addTearDown(container.dispose);

      final notifier = container.read(
        userVerificationNotifierProvider.notifier,
      );
      final first = notifier.loadStatus();
      final second = notifier.loadStatus();

      expect(ds.calls, 1, reason: 'single-flight must collapse duplicate GETs');
      expect(ds.pending, hasLength(1));

      ds.pending.single.complete(_approvedNudge);
      await Future.wait([first, second]);

      expect(
        container.read(userVerificationNotifierProvider).status,
        UserVerificationStatus.approved,
      );
    });

    test(
      'a stale identity response cannot overwrite the new identity',
      () async {
        final ds = _FakeVerificationDatasource();
        final container = _identityContainer(ds);
        addTearDown(container.dispose);

        final first = container
            .read(userVerificationNotifierProvider.notifier)
            .loadStatus();
        expect(ds.calls, 1);

        container.read(_mutableBindingProvider.notifier).set(
          const SessionBinding(userId: 'seller-B', generation: 1),
        );
        expect(
          container.read(userVerificationNotifierProvider).fetchState,
          UserVerificationFetchState.unknown,
          reason: 'identity change must reset prior verification state',
        );

        final second = container
            .read(userVerificationNotifierProvider.notifier)
            .loadStatus();
        expect(ds.calls, 2);

        ds.pending[1].complete(_approvedNudge);
        await second;
        expect(
          container.read(userVerificationNotifierProvider).status,
          UserVerificationStatus.approved,
        );

        // The old account's late response must be ignored.
        ds.pending[0].complete(
          const VerificationStatusDto(status: 'not_submitted'),
        );
        await first;
        expect(
          container.read(userVerificationNotifierProvider).status,
          UserVerificationStatus.approved,
        );
      },
    );

    test('retry loads the canonical status after a failure', () async {
      final ds = _FakeVerificationDatasource()..error = Exception('network');
      final container = _container(ds);
      addTearDown(container.dispose);

      final notifier = container.read(
        userVerificationNotifierProvider.notifier,
      );
      await notifier.loadStatus();
      expect(
        container.read(userVerificationNotifierProvider).isFailure,
        isTrue,
      );

      ds.error = null;
      ds.dto = _approvedNudge;
      await notifier.retry();

      final state = container.read(userVerificationNotifierProvider);
      expect(state.status, UserVerificationStatus.approved);
      expect(state.isVerified, isTrue);
      expect(ds.calls, 2);
    });

    test('pending states do not grant payout authority', () {
      const state = UserVerificationState.success(
        status: UserVerificationStatus.pendingReview,
      );
      expect(state.isVerified, isFalse);
      expect(hasPayoutAuthority(state), isFalse);
    });
  });

  group('Global user verification repository contract', () {
    test('maps every canonical lifecycle value exactly', () {
      for (final status in UserVerificationStatus.values) {
        final data = UserVerificationData.fromDto(
          VerificationStatusDto(status: status.apiValue),
        );
        expect(data.status, status, reason: status.apiValue);
      }
    });

    test('unknown status throws instead of becoming notSubmitted', () {
      expect(
        () => UserVerificationData.fromDto(
          const VerificationStatusDto(status: 'future_state'),
        ),
        throwsFormatException,
      );
    });

    test('missing status in the wire payload throws', () {
      expect(
        () => VerificationStatusDto.fromJson(<String, dynamic>{
          'documents': const [],
        }),
        throwsFormatException,
      );
    });

    test('status response carries the derived documents', () async {
      final ds = _FakeVerificationDatasource()
        ..dto = const VerificationStatusDto(
          status: 'pending_review',
          documents: [
            {
              'id': 'doc-1',
              'document_type': 'identity_ktp',
              'status': 'pending_review',
            },
          ],
        );
      final repo = _repository(ds);

      final result = await repo.getVerificationStatus();

      expect(result.isSuccess, isTrue);
      expect(result.data!.documents, hasLength(1));
      expect(result.data!.documents.first['id'], 'doc-1');
      expect(result.data!.status, UserVerificationStatus.pendingReview);
    });

    test('delete document action throws UnsupportedError', () async {
      final repo = _repository(_FakeVerificationDatasource());

      expect(
        () => repo.deleteDocument('doc-1'),
        throwsA(isA<UnsupportedError>()),
      );
    });
  });
}

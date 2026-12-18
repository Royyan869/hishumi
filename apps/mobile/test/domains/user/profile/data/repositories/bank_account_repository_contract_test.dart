import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_client.dart';
import 'package:hishumi/domains/user/profile/data/repositories/bank_account_repository_impl.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';

class _ScriptedApiClient implements ApiClient {
  Map<String, dynamic> getPayload = <String, dynamic>{};
  Map<String, dynamic> postPayload = <String, dynamic>{};
  Object? postError;
  Object? patchError;

  final List<String> getPaths = <String>[];
  final List<String> postPaths = <String>[];
  final List<String> patchPaths = <String>[];
  dynamic lastPostData;

  Response<T> _response<T>(String path, dynamic data) => Response<T>(
    requestOptions: RequestOptions(path: path),
    statusCode: 200,
    data: data as T,
  );

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    getPaths.add(path);
    return _response<T>(path, getPayload);
  }

  @override
  Future<Response<T>> post<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    postPaths.add(path);
    lastPostData = data;
    final failure = postError;
    if (failure != null) throw failure;
    return _response<T>(path, postPayload);
  }

  @override
  Future<Response<T>> patch<T>(
    String path, {
    dynamic data,
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    patchPaths.add(path);
    final failure = patchError;
    if (failure != null) throw failure;
    return _response<T>(path, <String, dynamic>{
      'success': true,
      'data': <String, dynamic>{},
    });
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Map<String, dynamic> _accountJson({
  required String id,
  required String status,
  required bool isDefault,
  required bool canSetPrimary,
  String accountNumber = '******7890',
}) => <String, dynamic>{
  'id': id,
  'bank_name': 'Bank Central Asia',
  'bank_code': 'BCA',
  'account_number': accountNumber,
  'account_holder_name': 'Seller One',
  'is_default': isDefault,
  'status': status,
  'can_set_primary': canSetPrimary,
  'created_at': '2026-08-01T10:00:00Z',
  'updated_at': '2026-08-02T11:00:00Z',
};

Map<String, dynamic> _successEnvelope(dynamic data) => <String, dynamic>{
  'success': true,
  'data': data,
  'timestamp': '2026-08-02T11:00:00Z',
};

void main() {
  group('BankAccountRepositoryImpl wire contract', () {
    test('parses canonical status/capability list from backend JSON', () async {
      final client = _ScriptedApiClient()
        ..getPayload = _successEnvelope(<Map<String, dynamic>>[
          _accountJson(
            id: 'pending',
            status: 'pending_review',
            isDefault: false,
            canSetPrimary: true,
            accountNumber: '******7890',
          ),
          _accountJson(
            id: 'approved',
            status: 'approved',
            isDefault: false,
            canSetPrimary: true,
            accountNumber: '******6677',
          ),
          _accountJson(
            id: 'rejected',
            status: 'rejected',
            isDefault: false,
            canSetPrimary: false,
            accountNumber: '****',
          ),
          _accountJson(
            id: 'deleted',
            status: 'deleted',
            isDefault: true,
            canSetPrimary: false,
            accountNumber: '******1111',
          ),
        ]);
      final repo = BankAccountRepositoryImpl(client);

      final result = await repo.watchBankAccounts('user-1').first;

      expect(result.isSuccess, isTrue);
      expect(client.getPaths, <String>['/bank-accounts']);
      final accounts = result.data!;
      expect(accounts.map((a) => a.status).toList(), <BankAccountStatus>[
        BankAccountStatus.pendingReview,
        BankAccountStatus.approved,
        BankAccountStatus.rejected,
        BankAccountStatus.deleted,
      ]);
      expect(accounts.map((a) => a.canSetPrimary).toList(), <bool>[
        true,
        true,
        false,
        false,
      ]);
      expect(accounts.first.accountNumber, '******7890');
    });

    test(
      'unknown status fails the list Result (contract drift surfaced)',
      () async {
        final client = _ScriptedApiClient()
          ..getPayload = _successEnvelope(<Map<String, dynamic>>[
            _accountJson(
              id: 'drifted',
              status: 'frozen',
              isDefault: false,
              canSetPrimary: true,
            ),
          ]);
        final repo = BankAccountRepositoryImpl(client);

        final result = await repo.watchBankAccounts('user-1').first;

        expect(result.isError, isTrue);
        expect(result.errorCode, 'loadFailed');
        expect(result.data, isNull);
      },
    );

    test('null and empty status fail the list Result explicitly', () async {
      for (final Object? invalid in <Object?>[null, '']) {
        final client = _ScriptedApiClient()
          ..getPayload = _successEnvelope(<Map<String, dynamic>>[
            <String, dynamic>{
              ..._accountJson(
                id: 'invalid',
                status: 'pending_review',
                isDefault: false,
                canSetPrimary: true,
              ),
              'status': invalid,
            },
          ]);
        final repo = BankAccountRepositoryImpl(client);

        final result = await repo.watchBankAccounts('user-1').first;

        expect(result.isError, isTrue, reason: 'status=$invalid');
        expect(result.errorCode, 'loadFailed', reason: 'status=$invalid');
        expect(result.data, isNull, reason: 'status=$invalid');
      }
    });

    test(
      'addBankAccount sends request body only and parses response capability',
      () async {
        final client = _ScriptedApiClient()
          ..postPayload = _successEnvelope(
            _accountJson(
              id: 'new-bank',
              status: 'pending_review',
              isDefault: false,
              canSetPrimary: true,
              accountNumber: '******6666',
            ),
          );
        final repo = BankAccountRepositoryImpl(client);
        final now = DateTime.utc(2026, 8, 1);
        final draft = BankAccountEntity(
          id: '',
          bankName: 'Bank Rakyat Indonesia',
          bankCode: 'BRI',
          accountNumber: '9999888877776666',
          accountHolderName: 'Seller One',
          isDefault: false,
          status: BankAccountStatus.pendingReview,
          canSetPrimary: false,
          createdAt: now,
          updatedAt: now,
        );

        final result = await repo.addBankAccount(draft);

        expect(result.isSuccess, isTrue);
        expect(client.postPaths, <String>['/bank-accounts']);
        expect(client.lastPostData, <String, dynamic>{
          'bank_name': 'Bank Rakyat Indonesia',
          'bank_code': 'BRI',
          'account_number': '9999888877776666',
          'account_holder_name': 'Seller One',
          'is_default': false,
        });
        expect(client.lastPostData.containsKey('can_set_primary'), isFalse);
        expect(result.data!.status, BankAccountStatus.pendingReview);
        expect(result.data!.canSetPrimary, isTrue);
        expect(result.data!.accountNumber, '******6666');
      },
    );

    test(
      'addBankAccount status drift is surfaced as saveFailed at DTO boundary',
      () async {
        final client = _ScriptedApiClient()
          ..postPayload = _successEnvelope(
            _accountJson(
              id: 'new-bank',
              status: 'unknown_status',
              isDefault: false,
              canSetPrimary: true,
            ),
          );
        final repo = BankAccountRepositoryImpl(client);
        final now = DateTime.utc(2026, 8, 1);
        final draft = BankAccountEntity(
          id: '',
          bankName: 'Bank Rakyat Indonesia',
          bankCode: 'BRI',
          accountNumber: '9999888877776666',
          accountHolderName: 'Seller One',
          isDefault: false,
          status: BankAccountStatus.pendingReview,
          canSetPrimary: false,
          createdAt: now,
          updatedAt: now,
        );

        final result = await repo.addBankAccount(draft);

        expect(result.isError, isTrue);
        expect(result.errorCode, 'saveFailed');
        expect(result.data, isNull);
      },
    );

    test(
      'setPrimaryBankAccount sends canonical PATCH and maps failure',
      () async {
        final client = _ScriptedApiClient();
        final repo = BankAccountRepositoryImpl(client);

        final success = await repo.setPrimaryBankAccount('bank-1', 'user-1');
        expect(success.isSuccess, isTrue);
        expect(client.patchPaths, <String>['/bank-accounts/bank-1/default']);

        client.patchError = StateError('server rejected');
        final failure = await repo.setPrimaryBankAccount('bank-1', 'user-1');
        expect(failure.isError, isTrue);
        expect(failure.errorCode, 'setPrimaryFailed');
      },
    );
  });
}

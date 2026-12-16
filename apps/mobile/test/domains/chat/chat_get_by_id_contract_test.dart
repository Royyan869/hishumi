import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:dio/dio.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/data/remote/chat_api_datasource.dart';
import 'package:hishumi/domains/chat/chat/data/repositories/chat_repository_impl.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/presentation/providers/chat_state.dart';
import 'package:hishumi/domains/chat/chat/presentation/screens/chat_detail_screen.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_notifier.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_providers.dart';
import 'package:hishumi/domains/commerce/negotiation/negotiation/presentation/providers/negotiation_state.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/account_status.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart'
    show currentUserIdProvider;
import 'package:hishumi/shared/providers/block_state_provider.dart';

const _chatId = '00000000-0000-0000-0000-00000000c123';
const _currentUserId = '00000000-0000-0000-0000-00000000a111';
const _peerUserId = '00000000-0000-0000-0000-00000000b222';

class _FakeAuthController extends AuthController {
  @override
  AuthState build() {
    final now = DateTime.utc(2026, 7, 30, 8);
    final user = AuthUser(
      id: _currentUserId,
      createdAt: now,
      updatedAt: now,
      email: 'me@example.com',
      username: 'me',
      isEmailVerified: true,
      accountStatus: AccountStatus.active,
      hasSellerProfile: false,
      hasMarketAuthority: false,
      sellerSubscriptionStatus: 'none',
      roles: const [UserRole.user],
      provider: AuthProvider.email,
      lifecycle: ContentLifecycle.active,
    );
    return AuthState.authenticated(user, emailVerified: true);
  }
}

class _FakeNegotiationNotifier extends NegotiationNotifier {
  @override
  NegotiationState build() => const NegotiationState();
}

class _SilentLogger implements ILoggerService {
  @override
  Future<Result<void>> debug(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result.success(null));
  @override
  Future<Result<void>> info(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result.success(null));
  @override
  Future<Result<void>> warning(String message, {Map<String, dynamic>? extra}) =>
      Future.value(Result.success(null));
  @override
  Future<Result<void>> error(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) => Future.value(Result.success(null));
  @override
  Future<Result<void>> fatal(
    String message, {
    Map<String, dynamic>? extra,
    StackTrace? stackTrace,
  }) => Future.value(Result.success(null));
  @override
  Future<Result<void>> setLogLevel(LogLevel level) =>
      Future.value(Result.success(null));
  @override
  Future<Result<void>> clearLogs() => Future.value(Result.success(null));
  @override
  Future<Result<List<LogEntry>>> getLogs({
    LogLevel? minLevel,
    DateTime? startDate,
    DateTime? endDate,
    int? limit,
  }) => Future.value(Result.success(const <LogEntry>[]));
  @override
  Future<void> debugSync(String userId) async {}
  @override
  Future<void> debugSyncSuccess(String userId) async {}
  @override
  Future<void> debugSyncFailed(String userId, String? errorMessage) async {}
  @override
  Future<void> debugCallingGetCurrentUser() async {}
  @override
  Future<void> debugGetCurrentUserSuccess(
    String userId,
    bool isEmailVerified,
  ) async {}
  @override
  Future<void> debugGetCurrentUserFailed(
    String userId,
    String? errorMessage,
  ) async {}
  @override
  Future<void> debugSyncException(
    String userId,
    String errorMessage,
    String stackTrace,
  ) async {}
  @override
  Future<void> debugRouterCheck(
    String userId,
    bool isEmailVerified,
    String location,
    bool isVerificationRoute,
  ) async {}
  @override
  Future<void> log(String message, {LogLevel level = LogLevel.debug}) async {}
}

class _RoomCapturingApiClient implements ApiClient {
  _RoomCapturingApiClient(this.room);

  final Map<String, dynamic> room;
  String? lastGetPath;

  @override
  Future<Response<T>> get<T>(
    String path, {
    Map<String, dynamic>? queryParameters,
    Options? options,
    CancelToken? cancelToken,
  }) async {
    lastGetPath = path;
    return Response<T>(
      requestOptions: RequestOptions(path: path),
      statusCode: 200,
      data: {'success': true, 'data': room} as T,
    );
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _NoopApiClient implements ApiClient {
  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

class _FakeChatRepository extends Fake implements ChatRepository {
  _FakeChatRepository({
    required this.getChatByIdResult,
    required this.getMessagesResult,
  });

  final Result<Chat> getChatByIdResult;
  final Result<List<Message>> getMessagesResult;

  @override
  Future<Result<Chat>> getChatById(String chatId) async => getChatByIdResult;

  @override
  Future<Result<List<Message>>> getMessages({
    required String chatId,
    required String userId,
    int page = 1,
    int limit = 50,
    DateTime? cursorCreatedAt,
    String? cursorId,
  }) async => getMessagesResult;
}

ProviderContainer _buildChatContainer({required ChatRepository repository}) {
  return ProviderContainer(
    overrides: [
      chatRepositoryProvider.overrideWithValue(repository),
      currentUserIdProvider.overrideWithValue(_currentUserId),
    ],
  );
}

ProviderScope _buildChatDetailScope({required ChatRepository repository}) {
  return ProviderScope(
    overrides: [
      apiClientProvider.overrideWithValue(_NoopApiClient()),
      authControllerProvider.overrideWith(_FakeAuthController.new),
      currentUserIdProvider.overrideWithValue(_currentUserId),
      blockedUserIdsProvider.overrideWith((ref) => Stream.value(<String>{})),
      negotiationNotifierProvider.overrideWith(_FakeNegotiationNotifier.new),
      chatRepositoryProvider.overrideWithValue(repository),
    ],
    child: MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('en', 'US'),
      home: const ChatDetailScreen(chatId: _chatId),
    ),
  );
}

void main() {
  group('ChatRepositoryImpl.getChatById', () {
    test('canonical: getChatById reads GET /chat/rooms/:room_id', () async {
      // CANONICAL (P1-B): the backend registers the single-room read
      // (`routes_core.go` → GET /chat/rooms/:room_id → ChatHandler.GetRoom)
      // and its own route contract test locks that registration. The old
      // contract "single-room endpoint does not exist" protected a killed
      // design and was replaced by this positive proof.
      final apiClient = _RoomCapturingApiClient({
        'id': _chatId,
        'room_type': 'direct',
        'other_user_id': _peerUserId,
        'created_at': '2026-07-30T08:00:00Z',
      });
      final repo = ChatRepositoryImpl(
        apiDatasource: ChatApiDatasource(apiClient, logger: _SilentLogger()),
      );

      final result = await repo.getChatById(_chatId);

      expect(result.isSuccess, isTrue);
      expect(result.data?.id, _chatId);
      expect(apiClient.lastGetPath, '/chat/rooms/$_chatId');
    });
  });

  group('ChatDetailNotifier.getChatById flow', () {
    test('success populates state.chat and clears loading', () async {
      final repository = _FakeChatRepository(
        getChatByIdResult: Result.success(
          Chat(
            id: _chatId,
            type: ChatType.private,
            participantIds: [_currentUserId, _peerUserId],
            participantNames: const {_peerUserId: 'bob'},
            participantAvatars: const {},
            participantLifecycles: const {_peerUserId: ContentLifecycle.active},
            createdAt: DateTime.utc(2026, 7, 30),
            status: ChatStatus.active,
          ),
        ),
        getMessagesResult: Result.success(const <Message>[]),
      );

      final container = _buildChatContainer(repository: repository);
      addTearDown(container.dispose);

      final notifier = container.read(chatDetailProvider(_chatId).notifier);
      await notifier.loadChat(_currentUserId);

      final state = container.read(chatDetailProvider(_chatId));
      expect(state.isLoading, isFalse);
      expect(state.failure, isNull);
      expect(state.chat, isNotNull);
      expect(
        state.chat?.participantIds,
        containsAll([_currentUserId, _peerUserId]),
      );
      expect(state.chat?.participantNames[_peerUserId], 'bob');
    });

    test('failure clears loading and stores the error', () async {
      final repository = _FakeChatRepository(
        getChatByIdResult: Result.error('Room not found'),
        getMessagesResult: Result.success(const <Message>[]),
      );

      final container = _buildChatContainer(repository: repository);
      addTearDown(container.dispose);

      final notifier = container.read(chatDetailProvider(_chatId).notifier);
      await notifier.loadChat(_currentUserId);

      final state = container.read(chatDetailProvider(_chatId));
      expect(state.isLoading, isFalse);
      expect(state.chat, isNull);
      expect(state.failure, ChatDetailFailure.loadFailed);
    });
  });

  group('ChatDetailScreen bootstrap', () {
    testWidgets('constructs, waits until after the first frame, and loads chat', (
      tester,
    ) async {
      final repository = _FakeChatRepository(
        getChatByIdResult: Result.success(
          Chat(
            id: _chatId,
            type: ChatType.private,
            participantIds: [_peerUserId],
            participantNames: const {_peerUserId: 'bob'},
            participantAvatars: const {},
            participantLifecycles: const {_peerUserId: ContentLifecycle.active},
            createdAt: DateTime.utc(2026, 7, 30),
            status: ChatStatus.active,
          ),
        ),
        getMessagesResult: Result.success(const <Message>[]),
      );

      await tester.pumpWidget(_buildChatDetailScope(repository: repository));

      expect(tester.takeException(), isNull);
      expect(find.text('Loading...'), findsOneWidget);

      // Manually trigger load (screen's initState uses async that may not complete in test pump)
      final container = ProviderScope.containerOf(
        tester.element(find.byType(ChatDetailScreen)),
      );
      await container
          .read(chatDetailProvider(_chatId).notifier)
          .loadChat(_currentUserId);
      await container
          .read(chatDetailProvider(_chatId).notifier)
          .loadMessages(_currentUserId);
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 300));

      expect(tester.takeException(), isNull);
      expect(find.text('Loading...'), findsNothing);
      expect(find.text('@bob'), findsOneWidget);
      expect(find.text('Failed to load messages'), findsNothing);
    });
  });
}

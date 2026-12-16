// PHASE 2C — canonical mobile realtime coordinator proof.
//
// Proves the app-root authority contract against production code:
//   - exactly one raw WebSocket message + connection-state subscriber;
//   - known events dispatch to their domain synchronization owners;
//   - malformed envelopes/unknown types/malformed payloads are inert;
//   - stable event IDs are deduplicated with bounded storage;
//   - reconnect/recovery fires once per real interruption;
//   - resume with a dead socket defers to the reconnect transition;
//   - account switch/logout clears dedupe and cancels old-session delivery.
import 'dart:async';
import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart' hide NotificationEntity;
import 'package:hishumi/core/websocket/websocket_message.dart';
import 'package:hishumi/core/websocket/websocket_service.dart' as ws;
import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_room_event_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/bidding_item_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/my_bids_response_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart'
    show Auction;
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_notifier.dart'
    show auctionStreamProvider;
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/my_bids_provider.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/domains/system/notification/data/notification_providers.dart';
import 'package:hishumi/domains/system/notification/domain/entities/notification_entity.dart';
import 'package:hishumi/domains/system/notification/domain/repositories/i_notification_repository.dart';
import 'package:hishumi/domains/system/notification/presentation/providers/unread_count_provider.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/services/logger_service.dart';

const _userA = 'user-a';
const _userB = 'user-b';

AuthState _authFor(String userId) => AuthState.authenticated(
  AuthUser(
    id: userId,
    email: '$userId@test.invalid',
    username: userId,
    isEmailVerified: true,
    createdAt: DateTime.utc(2026, 1, 1),
    updatedAt: DateTime.utc(2026, 1, 1),
    roles: const [UserRole.user],
    provider: AuthProvider.email,
  ),
  emailVerified: true,
);

class _MutableAuthController extends AuthController {
  _MutableAuthController(this._current);

  AuthState _current;

  @override
  AuthState build() => _current;

  void switchTo(AuthState next) {
    _current = next;
    state = next;
  }

  @override
  Future<void> forceRefreshAuthState() async {}
}

class _FakeSocket extends ws.WebSocketService {
  _FakeSocket() : super(baseUrl: 'ws://example.invalid') {
    messagesController = StreamController<WebSocketMessage>.broadcast(
      onListen: () => messageListeners++,
    );
    stateController = StreamController<ws.ConnectionState>.broadcast(
      onListen: () => stateListeners++,
    );
  }

  late final StreamController<WebSocketMessage> messagesController;
  late final StreamController<ws.ConnectionState> stateController;

  int messageListeners = 0;
  int stateListeners = 0;
  int reconnectNowCalls = 0;
  int disconnectCalls = 0;
  bool connected = false;

  @override
  Future<void> disconnect() async {
    disconnectCalls++;
    connected = false;
  }

  @override
  Stream<WebSocketMessage> get messages => messagesController.stream;

  @override
  Stream<ws.ConnectionState> get connectionState => stateController.stream;

  @override
  bool get isConnected => connected;

  @override
  void reconnectNow() => reconnectNowCalls++;

  void emit(WebSocketMessage message) => messagesController.add(message);

  void emitError(Object error) => messagesController.addError(error);

  void emitState(ws.ConnectionState state) {
    connected = state == ws.ConnectionState.connected;
    stateController.add(state);
  }
}

class _CountingNotificationRepository implements INotificationRepository {
  _CountingNotificationRepository({this.unread = 0});

  int unread;
  int countCalls = 0;
  int listCalls = 0;

  @override
  Future<Result<int>> getUnreadCount({required String userId}) async {
    countCalls++;
    return Result.success(unread);
  }

  @override
  Future<Result<List<NotificationEntity>>> getNotifications({
    required String userId,
    int limit = 20,
  }) async {
    listCalls++;
    return Result.success(const <NotificationEntity>[]);
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => null;
}

class _CountingOrderRepository implements OrderRepository {
  int orderCalls = 0;
  int buyerListCalls = 0;
  int sellerListCalls = 0;
  OrderStatus status = OrderStatus.pending;
  final Map<String, int> orderCallsById = {};

  @override
  Stream<Order> watchOrder(String orderId) async* {
    orderCalls++;
    orderCallsById.update(orderId, (value) => value + 1, ifAbsent: () => 1);
    yield _order(orderId, status: status);
  }

  @override
  Stream<List<Order>> watchBuyerOrders(WatchOrdersParams params) async* {
    buyerListCalls++;
    yield const <Order>[];
  }

  @override
  Stream<List<Order>> watchSellerOrders(WatchOrdersParams params) async* {
    sellerListCalls++;
    yield const <Order>[];
  }

  @override
  dynamic noSuchMethod(Invocation invocation) => super.noSuchMethod(invocation);
}

Order _order(String id, {OrderStatus status = OrderStatus.pending}) => Order(
  id: id,
  buyerId: _userA,
  sellerId: _userB,
  items: const [],
  status: status,
  source: OrderSource.forSale,
  paymentStatus: PaymentStatus.pending,
  shippingInfo: const ShippingInfo(
    recipientName: 'Buyer',
    phone: '08123',
    address: 'Address',
    method: ShippingMethod.bus,
    shippingCost: 0,
  ),
  pricing: const OrderPricing(subtotal: 0, shippingCost: 0),
  createdAt: DateTime.utc(2026, 1, 1),
);

({
  ProviderContainer container,
  _FakeSocket socket,
  _MutableAuthController auth,
  _CountingNotificationRepository notifications,
  _CountingOrderRepository orders,
  RealtimeCoordinator coordinator,
})
_harness({String user = _userA}) {
  final socket = _FakeSocket();
  final auth = _MutableAuthController(_authFor(user));
  final notifications = _CountingNotificationRepository(unread: 0);
  final orders = _CountingOrderRepository();
  final container = ProviderContainer(
    overrides: [
      webSocketServiceProvider.overrideWithValue(socket),
      authControllerProvider.overrideWith(() => auth),
      notificationRepositoryProvider.overrideWithValue(notifications),
      orderRepositoryProvider.overrideWithValue(orders),
      apiClientProvider.overrideWithValue(ApiClient(baseUrl: 'http://test')),
      loggerServiceProvider.overrideWithValue(LoggerService.instance),
      currentUserIdProvider.overrideWith((ref) {
        final state = ref.watch(authControllerProvider);
        return state is AuthStateAuthenticated ? state.user.id : '';
      }),
    ],
  );
  addTearDown(() async {
    container.dispose();
    await socket.messagesController.close();
    await socket.stateController.close();
  });
  final coordinator = container.read(realtimeCoordinatorProvider);
  return (
    container: container,
    socket: socket,
    auth: auth,
    notifications: notifications,
    orders: orders,
    coordinator: coordinator,
  );
}

({
  ProviderContainer container,
  _FakeSocket socket,
  _MutableAuthController auth,
  int Function() myBidsReads,
  int Function() auctionReads,
  void Function({
    required int nextCurrentBid,
    required int nextViewerRank,
    required String nextStatus,
  })
  setMyBidState,
})
_auctionHarness() {
  final socket = _FakeSocket();
  final auth = _MutableAuthController(_authFor(_userA));
  final notifications = _CountingNotificationRepository(unread: 0);
  final orders = _CountingOrderRepository();
  var myBidsReads = 0;
  var auctionReads = 0;
  var currentBid = 10000;
  var viewerRank = 1;
  var status = 'leading';
  final container = ProviderContainer(
    overrides: [
      webSocketServiceProvider.overrideWithValue(socket),
      authControllerProvider.overrideWith(() => auth),
      notificationRepositoryProvider.overrideWithValue(notifications),
      orderRepositoryProvider.overrideWithValue(orders),
      myBidsProvider.overrideWith((ref, userId) async {
        myBidsReads++;
        return MyBidsResponseDto(
          activeCount: 1,
          items: [
            BiddingItemDto(
              auctionId: 'auction-1',
              title: 'Koi',
              yourLastBid: 10000,
              currentBid: currentBid,
              status: status,
              viewerRank: viewerRank,
              endAt: DateTime.utc(2026, 6, 14, 1),
            ),
          ],
        );
      }),
      auctionStreamProvider.overrideWith((ref, auctionId) {
        auctionReads++;
        return Stream<Auction?>.value(null);
      }),
      apiClientProvider.overrideWithValue(ApiClient(baseUrl: 'http://test')),
      loggerServiceProvider.overrideWithValue(LoggerService.instance),
      currentUserIdProvider.overrideWith((ref) {
        final state = ref.watch(authControllerProvider);
        return state is AuthStateAuthenticated ? state.user.id : '';
      }),
    ],
  );
  addTearDown(() async {
    container.dispose();
    await socket.messagesController.close();
    await socket.stateController.close();
  });
  container.read(realtimeCoordinatorProvider);
  return (
    container: container,
    socket: socket,
    auth: auth,
    myBidsReads: () => myBidsReads,
    auctionReads: () => auctionReads,
    setMyBidState:
        ({
          required int nextCurrentBid,
          required int nextViewerRank,
          required String nextStatus,
        }) {
          currentBid = nextCurrentBid;
          viewerRank = nextViewerRank;
          status = nextStatus;
        },
  );
}

WebSocketMessage _notificationCreated(
  String eventId, {
  String notificationId = 'n1',
  int unreadHint = 99,
}) => WebSocketMessage(
  id: eventId,
  type: RealtimeEventType.notificationCreated,
  from: 'server',
  data: {'notification_id': notificationId, 'unread_count': unreadHint},
);

WebSocketMessage _notificationUpdated(String eventId) => WebSocketMessage(
  id: eventId,
  type: RealtimeEventType.notificationUpdated,
  from: 'server',
  data: const {'unread_count': 1},
);

/// ONE outbound order frame; `status` is a hint only.
WebSocketMessage _orderUpdated(String eventId, String orderId, String status) =>
    WebSocketMessage(
      id: eventId,
      type: RealtimeEventType.orderUpdated,
      from: 'server',
      data: {'order_id': orderId, 'status': status},
    );

WebSocketMessage _chatUpdated(String eventId, {bool valid = true}) =>
    WebSocketMessage(
      id: eventId,
      type: RealtimeEventType.chatRoomUpdated,
      from: 'server',
      data: {
        'room_id': 'room-1',
        'room_type': 'direct',
        'other_user_id': 'other',
        'other_user': {
          'id': 'other',
          'username': 'other_user',
          'avatar_url': 'https://example.com/other.png',
          'lifecycle': 'active',
        },
        if (valid) 'updated_at': '2026-06-02T10:05:00.000Z',
        if (valid) 'last_message_at': '2026-06-02T10:04:00.000Z',
        'created_at': '2026-06-02T10:00:00.000Z',
        'unread_count': 1,
      },
    );

void main() {
  group('RealtimeCoordinator — single raw subscriber', () {
    test('owns exactly one production message + connection subscription', () {
      final h = _harness();
      expect(h.socket.messageListeners, 1);
      expect(h.socket.stateListeners, 1);
      expect(h.coordinator.activeUserId, _userA);
    });

    test('logout cancels delivery; next login restores exactly one', () async {
      final h = _harness();
      h.auth.switchTo(const AuthState.unauthenticated());
      await pumpEventQueue();
      expect(h.socket.messagesController.hasListener, isFalse);
      expect(h.socket.stateController.hasListener, isFalse);
      expect(h.coordinator.activeUserId, isEmpty);
      expect(h.coordinator.rememberedEventCount, 0);

      h.auth.switchTo(_authFor(_userB));
      await pumpEventQueue();
      expect(h.socket.messagesController.hasListener, isTrue);
      expect(h.socket.stateController.hasListener, isTrue);
      expect(h.coordinator.activeUserId, _userB);
    });
  });

  group('RealtimeCoordinator — dispatch', () {
    test(
      'notification event reconciles canonical count; hint is ignored',
      () async {
        final h = _harness();
        h.container.listen(unreadCountProvider(_userA), (_, _) {});
        await pumpEventQueue();
        expect(h.notifications.countCalls, 1);

        h.notifications.unread = 3;
        h.socket.emit(_notificationCreated('evt-n1', unreadHint: 99));
        await pumpEventQueue();

        expect(h.notifications.countCalls, 2);
        expect(h.container.read(unreadCountProvider(_userA)).value, 3);
      },
    );

    test('notification.updated reconciles too', () async {
      final h = _harness();
      h.container.listen(unreadCountProvider(_userA), (_, _) {});
      await pumpEventQueue();
      h.notifications.unread = 4;
      h.socket.emit(_notificationUpdated('evt-n2'));
      await pumpEventQueue();
      expect(h.container.read(unreadCountProvider(_userA)).value, 4);
    });

    test('chat room event reaches the domain gateway only', () async {
      final h = _harness();
      final events = <ChatRoomEventDto>[];
      h.container.listen(chatRoomEventsProvider, (_, next) {
        next.whenData((event) => events.add(event));
      });
      await pumpEventQueue();

      h.socket.emit(_chatUpdated('evt-c1'));
      await pumpEventQueue();
      expect(events, hasLength(1));
      expect(events.single.roomId, 'room-1');
      expect(
        events.single.viewerUserId,
        _userA,
        reason: 'the coordinator stamps the authenticated session',
      );
    });

    test(
      'order.updated (paid) refreshes only the target detail and active lists',
      () async {
        final h = _harness();
        h.container.listen(watchOrderProvider('order-1'), (_, _) {});
        h.container.listen(watchOrderProvider('order-2'), (_, _) {});
        h.container.listen(
          watchBuyerOrdersProvider(buyerId: _userA, status: null),
          (_, _) {},
        );
        h.container.listen(
          watchSellerOrdersProvider(sellerId: _userA, status: null),
          (_, _) {},
        );
        await pumpEventQueue();
        expect(h.orders.orderCalls, 2);
        expect(h.orders.buyerListCalls, 1);
        expect(h.orders.sellerListCalls, 1);

        // The frame carries order_id + a status hint; canonical status is REST.
        h.orders.status = OrderStatus.paid;
        h.socket.emit(_orderUpdated('evt-o1', 'order-1', 'paid'));
        await pumpEventQueue();
        expect(h.orders.orderCallsById['order-1'], 2);
        expect(
          h.container.read(watchOrderProvider('order-1')).value?.status,
          OrderStatus.paid,
        );
        expect(
          h.orders.orderCallsById['order-2'],
          1,
          reason: 'unrelated order detail is not re-read',
        );
        expect(h.orders.buyerListCalls, 2);
        expect(h.orders.sellerListCalls, 2);

        h.socket.emit(_orderUpdated('evt-o1', 'order-1', 'paid'));
        await pumpEventQueue();
        expect(
          h.orders.orderCallsById['order-1'],
          2,
          reason: 'duplicate event is suppressed',
        );
        expect(h.orders.buyerListCalls, 2);
        expect(h.orders.sellerListCalls, 2);
      },
    );

    test(
      'order.updated (shipped) refreshes target detail and both order lists from REST',
      () async {
        final h = _harness();
        h.container.listen(watchOrderProvider('order-1'), (_, _) {});
        h.container.listen(watchOrderProvider('order-2'), (_, _) {});
        h.container.listen(
          watchBuyerOrdersProvider(buyerId: _userA, status: null),
          (_, _) {},
        );
        h.container.listen(
          watchSellerOrdersProvider(sellerId: _userA, status: null),
          (_, _) {},
        );
        await pumpEventQueue();
        expect(h.orders.orderCallsById['order-1'], 1);
        expect(h.orders.orderCallsById['order-2'], 1);
        expect(h.orders.buyerListCalls, 1);
        expect(h.orders.sellerListCalls, 1);

        // The frame carries order_id + a status hint; canonical status is REST.
        h.orders.status = OrderStatus.shipped;
        h.socket.emit(_orderUpdated('evt-s1', 'order-1', 'shipped'));
        await pumpEventQueue();
        expect(h.orders.orderCallsById['order-1'], 2);
        expect(
          h.container.read(watchOrderProvider('order-1')).value?.status,
          OrderStatus.shipped,
        );
        expect(
          h.orders.orderCallsById['order-2'],
          1,
          reason: 'unrelated order detail is not re-read',
        );
        expect(h.orders.buyerListCalls, 2);
        expect(h.orders.sellerListCalls, 2);

        h.socket.emit(_orderUpdated('evt-s1', 'order-1', 'shipped'));
        await pumpEventQueue();
        expect(
          h.orders.orderCallsById['order-1'],
          2,
          reason: 'duplicate event is suppressed',
        );
        expect(h.orders.buyerListCalls, 2);
        expect(h.orders.sellerListCalls, 2);
      },
    );

    test(
      'order.updated (completed) refreshes target detail and both order lists from REST',
      () async {
        final h = _harness();
        h.container.listen(watchOrderProvider('order-1'), (_, _) {});
        h.container.listen(watchOrderProvider('order-2'), (_, _) {});
        h.container.listen(
          watchBuyerOrdersProvider(buyerId: _userA, status: null),
          (_, _) {},
        );
        h.container.listen(
          watchSellerOrdersProvider(sellerId: _userA, status: null),
          (_, _) {},
        );
        await pumpEventQueue();
        expect(h.orders.orderCallsById['order-1'], 1);
        expect(h.orders.orderCallsById['order-2'], 1);
        expect(h.orders.buyerListCalls, 1);
        expect(h.orders.sellerListCalls, 1);

        // The frame carries order_id + a status hint; canonical status is REST.
        h.orders.status = OrderStatus.completed;
        h.socket.emit(_orderUpdated('evt-x1', 'order-1', 'completed'));
        await pumpEventQueue();
        expect(h.orders.orderCallsById['order-1'], 2);
        expect(
          h.container.read(watchOrderProvider('order-1')).value?.status,
          OrderStatus.completed,
        );
        expect(
          h.orders.orderCallsById['order-2'],
          1,
          reason: 'unrelated order detail is not re-read',
        );
        expect(h.orders.buyerListCalls, 2);
        expect(h.orders.sellerListCalls, 2);

        h.socket.emit(_orderUpdated('evt-x1', 'order-1', 'completed'));
        await pumpEventQueue();
        expect(
          h.orders.orderCallsById['order-1'],
          2,
          reason: 'duplicate event is suppressed',
        );
        expect(h.orders.buyerListCalls, 2);
        expect(h.orders.sellerListCalls, 2);
      },
    );

    test(
      'auction bid invalidation updates a rank-3 My Bids entry from REST only',
      () async {
        final h = _auctionHarness();
        h.container.listen(myBidsProvider(_userA), (_, _) {});
        h.container.listen(auctionStreamProvider('auction-1'), (_, _) {});
        await pumpEventQueue();
        expect(h.myBidsReads(), 1);
        expect(h.auctionReads(), 1);

        h.setMyBidState(
          nextCurrentBid: 15000,
          nextViewerRank: 2,
          nextStatus: 'outbid',
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-auction-1',
            type: RealtimeEventType.auctionBidUpdated,
            from: 'server',
            data: const {'auction_id': 'auction-1'},
          ),
        );
        await pumpEventQueue();
        expect(h.myBidsReads(), 2);
        expect(h.auctionReads(), 2);
        var item = h.container.read(myBidsProvider(_userA)).value!.items.single;
        expect(item.currentBid, 15000);
        expect(item.viewerRank, 2);
        expect(item.status, 'outbid');

        // Stable outbox event ID: duplicate delivery is inert.
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-auction-1',
            type: RealtimeEventType.auctionBidUpdated,
            from: 'server',
            data: const {'auction_id': 'auction-1'},
          ),
        );
        await pumpEventQueue();
        expect(h.myBidsReads(), 2);
        expect(h.auctionReads(), 2);

        // Malformed auction payload is ignored.
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-auction-bad',
            type: RealtimeEventType.auctionBidUpdated,
            from: 'server',
            data: const {'reason': 'bid_changed'},
          ),
        );
        await pumpEventQueue();
        expect(h.myBidsReads(), 2);
        expect(h.auctionReads(), 2);

        // Extension is audit-only; it must not add a second auction refresh.
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-auction-ext',
            type: 'auction.extended',
            from: 'server',
            data: const {'auction_id': 'auction-1'},
          ),
        );
        await pumpEventQueue();
        expect(h.myBidsReads(), 2);
        expect(h.auctionReads(), 2);

        // A rank-3 bidder still receives the next bid invalidation and rereads
        // currentBid/viewerRank without manual refresh.
        h.setMyBidState(
          nextCurrentBid: 20000,
          nextViewerRank: 3,
          nextStatus: 'outbid',
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-auction-2',
            type: RealtimeEventType.auctionBidUpdated,
            from: 'server',
            data: const {'auction_id': 'auction-1'},
          ),
        );
        await pumpEventQueue();
        expect(h.myBidsReads(), 3);
        expect(h.auctionReads(), 3);
        item = h.container.read(myBidsProvider(_userA)).value!.items.single;
        expect(item.currentBid, 20000);
        expect(item.viewerRank, 3);
        expect(item.status, 'outbid');
      },
    );

    test('presence.changed applies versioned presence state', () async {
      final h = _harness();
      h.container.listen(presenceProvider, (_, _) {});
      h.socket.emit(
        WebSocketMessage(
          id: 'evt-p1',
          type: RealtimeEventType.presenceChanged,
          from: 'server',
          data: {
            'user_id': 'u1',
            'is_online': true,
            'last_seen_at': null,
            'version': 2,
          },
        ),
      );
      await pumpEventQueue();
      expect(h.container.read(isUserOnlineProvider('u1')), isTrue);

      h.socket.emit(
        WebSocketMessage(
          id: 'evt-p2',
          type: RealtimeEventType.presenceChanged,
          from: 'server',
          data: {
            'user_id': 'u1',
            'is_online': false,
            'last_seen_at': null,
            'version': 1,
          },
        ),
      );
      await pumpEventQueue();
      expect(
        h.container.read(isUserOnlineProvider('u1')),
        isTrue,
        reason: 'older presence version is ignored',
      );
    });
  });

  group('RealtimeCoordinator — validation safety', () {
    test(
      'empty id, unknown type, malformed payloads, stream errors are inert',
      () async {
        final h = _harness();
        h.container.listen(unreadCountProvider(_userA), (_, _) {});
        h.container.listen(watchOrderProvider('order-1'), (_, _) {});
        final chatEvents = <ChatRoomEventDto>[];
        h.container.listen(chatRoomEventsProvider, (_, next) {
          next.whenData(chatEvents.add);
        });
        await pumpEventQueue();
        final countBefore = h.notifications.countCalls;
        final orderBefore = h.orders.orderCalls;

        h.socket.emit(
          WebSocketMessage(
            id: '',
            type: RealtimeEventType.notificationCreated,
            from: 'server',
            data: const {'notification_id': 'n1'},
          ),
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-unknown',
            type: 'chat.message.sent',
            from: 'server',
            data: const {'room_id': 'r1', 'message_id': 'm1'},
          ),
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-bad-notif',
            type: RealtimeEventType.notificationCreated,
            from: 'server',
            data: const {'garbage': true},
          ),
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-bad-order',
            type: RealtimeEventType.orderUpdated,
            from: 'server',
            data: const {'status': 'paid'},
          ),
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-bad-engagement',
            type: RealtimeEventType.postEngagementChanged,
            from: 'server',
            data: const {'status': 'liked'},
          ),
        );
        h.socket.emit(
          WebSocketMessage(
            id: 'evt-bad-graph',
            type: RealtimeEventType.userGraphChanged,
            from: 'server',
            data: const {'user_id': 'u1'},
          ),
        );
        h.socket.emit(_chatUpdated('evt-bad-chat', valid: false));
        h.socket.emitError(FormatException('malformed transport frame'));
        await pumpEventQueue();

        expect(h.notifications.countCalls, countBefore);
        expect(h.orders.orderCalls, orderBefore);
        expect(chatEvents, isEmpty);

        // Subscription survives and later valid events still work.
        h.socket.emit(_notificationCreated('evt-good'));
        await pumpEventQueue();
        expect(h.notifications.countCalls, countBefore + 1);
      },
    );
  });

  group('RealtimeCoordinator — dedupe', () {
    test('same stable event id is processed once', () async {
      final h = _harness();
      h.container.listen(unreadCountProvider(_userA), (_, _) {});
      await pumpEventQueue();
      final before = h.notifications.countCalls;

      h.socket.emit(_notificationCreated('evt-same'));
      h.socket.emit(_notificationCreated('evt-same'));
      await pumpEventQueue();
      expect(h.notifications.countCalls, before + 1);
    });

    test('dedupe storage is bounded and evicts oldest first', () async {
      final h = _harness();
      for (var i = 1; i <= RealtimeCoordinator.maxRememberedEventIds + 1; i++) {
        h.socket.emit(_notificationCreated('evt-$i', notificationId: 'n$i'));
      }
      await pumpEventQueue();

      expect(
        h.coordinator.rememberedEventCount,
        RealtimeCoordinator.maxRememberedEventIds,
      );
      expect(h.coordinator.remembersEvent('evt-1'), isFalse);
      expect(
        h.coordinator.remembersEvent(
          'evt-${RealtimeCoordinator.maxRememberedEventIds + 1}',
        ),
        isTrue,
      );
    });
  });

  group('RealtimeCoordinator — recovery', () {
    test('initial connect never reconciles', () async {
      final h = _harness();
      h.container.listen(unreadCountProvider(_userA), (_, _) {});
      await pumpEventQueue();
      final before = h.notifications.countCalls;

      h.socket.emitState(ws.ConnectionState.connecting);
      h.socket.emitState(ws.ConnectionState.connected);
      await pumpEventQueue();
      expect(h.notifications.countCalls, before);
    });

    test(
      'disconnected → connected reconciles once; repeated healthy state does not',
      () async {
        final h = _harness();
        h.container.listen(unreadCountProvider(_userA), (_, _) {});
        await pumpEventQueue();
        final before = h.notifications.countCalls;

        h.socket.emitState(ws.ConnectionState.disconnected);
        await pumpEventQueue();
        expect(
          h.notifications.countCalls,
          before,
          reason: 'going down alone is not recovery',
        );

        h.socket.emitState(ws.ConnectionState.connected);
        await pumpEventQueue();
        expect(h.notifications.countCalls, before + 1);

        h.socket.emitState(ws.ConnectionState.connected);
        await pumpEventQueue();
        expect(h.notifications.countCalls, before + 1);
      },
    );

    test(
      'app resume with healthy socket reconnects and reconciles once',
      () async {
        final h = _harness();
        h.socket.emitState(ws.ConnectionState.connected);
        h.container.listen(unreadCountProvider(_userA), (_, _) {});
        await pumpEventQueue();
        final before = h.notifications.countCalls;
        final reconnectBefore = h.socket.reconnectNowCalls;

        h.coordinator.handleAppResumed();
        await pumpEventQueue();
        expect(h.socket.reconnectNowCalls, reconnectBefore + 1);
        expect(h.notifications.countCalls, before + 1);

        // A second non-background resume is not produced by the observer; direct
        // calls are separate lifecycle requests and must not stack duplicates.
        h.coordinator.handleAppResumed();
        await pumpEventQueue();
        expect(h.notifications.countCalls, before + 2);
      },
    );

    test(
      'resume with dead socket defers to exactly one reconnect recovery',
      () async {
        final h = _harness();
        h.container.listen(unreadCountProvider(_userA), (_, _) {});
        await pumpEventQueue();
        final before = h.notifications.countCalls;
        final reconnectBefore = h.socket.reconnectNowCalls;

        h.socket.emitState(ws.ConnectionState.disconnected);
        h.coordinator.handleAppResumed();
        await pumpEventQueue();
        expect(h.socket.reconnectNowCalls, reconnectBefore + 1);
        expect(h.notifications.countCalls, before);

        h.socket.emitState(ws.ConnectionState.connected);
        await pumpEventQueue();
        expect(h.notifications.countCalls, before + 1);
      },
    );
  });

  group('negative proof — competing authorities are dead', () {
    test(
      'only the coordinator subscribes to raw socket production streams',
      () {
        final hits = <String>[];
        for (final entity in Directory('lib').listSync(recursive: true)) {
          if (entity is! File || !entity.path.endsWith('.dart')) continue;
          final source = entity.readAsStringSync();
          if (source.contains('.messages.listen') ||
              source.contains('connectionState.listen')) {
            hits.add(entity.path.replaceAll('\\', '/'));
          }
        }
        expect(hits, [
          'lib/core/realtime/realtime_coordinator.dart',
        ], reason: 'one raw message + connection-state subscriber');

        final app = File('lib/app.dart').readAsStringSync();
        expect(app.contains('ref.watch(realtimeCoordinatorProvider)'), isTrue);
        final main = File('lib/main.dart').readAsStringSync();
        expect(
          RegExp(r'WebSocketService\(').allMatches(main).length,
          1,
          reason: 'one WebSocketService instance',
        );
      },
    );

    test('notification timer and independent listeners are gone', () {
      final initializer = File(
        'lib/domains/system/notification/presentation/widgets/notification_initializer.dart',
      ).readAsStringSync();
      expect(initializer.contains('Timer.periodic'), isFalse);
      expect(initializer.contains('notificationRealtimeSyncProvider'), isFalse);
      expect(
        File(
          'lib/domains/system/notification/presentation/providers/notification_realtime_sync_provider.dart',
        ).existsSync(),
        isFalse,
      );

      // The auth flow must never own the transport again. A restored session
      // previously stayed realtime-dead because restore/login diverged here.
      final authController = File(
        'lib/domains/user/identity/authentication/presentation/providers/auth_controller.dart',
      ).readAsStringSync();
      expect(
        authController.contains('webSocketServiceProvider'),
        isFalse,
        reason: 'auth flows must not own the realtime transport',
      );
      expect(
        authController.contains('setHiShumiTokenProvider'),
        isFalse,
        reason: 'only the coordinator installs the WS token provider',
      );

      final coordinatorSource = File(
        'lib/core/realtime/realtime_coordinator.dart',
      ).readAsStringSync();
      expect(coordinatorSource.contains('_connectTransport'), isTrue);
      expect(coordinatorSource.contains('readHiShumiAccessToken'), isTrue);

      // ONE outbound contract per concept: per-transition WS vocabulary is
      // forbidden. Order and social business event names stay server-internal.
      for (final forbidden in const [
        'order.paid',
        'order.shipped',
        'order.completed',
        'post.liked',
        'post.unliked',
        'comment.created',
        'comment.reply',
        'user.followed',
        'user.unfollowed',
        'user.blocked',
        'chat.message.sent',
      ]) {
        expect(
          RealtimeEventType.known.contains(forbidden),
          isFalse,
          reason: 'per-transition type $forbidden must not be a WS contract',
        );
      }
      expect(RealtimeEventType.known, contains(RealtimeEventType.orderUpdated));
      expect(
        RealtimeEventType.known,
        contains(RealtimeEventType.postEngagementChanged),
      );
      expect(
        RealtimeEventType.known,
        contains(RealtimeEventType.userGraphChanged),
      );

      final chatRepo = File(
        'lib/domains/chat/chat/data/repositories/chat_repository_impl.dart',
      ).readAsStringSync();
      expect(chatRepo.contains('.messages.listen'), isFalse);
      expect(chatRepo.contains('watchChatRoomEvents'), isFalse);

      final orderRepo = File(
        'lib/domains/commerce/transaction/order/data/order_repository_impl.dart',
      ).readAsStringSync();
      expect(orderRepo.contains('Future.delayed'), isFalse);
      expect(orderRepo.contains('_orderPollingInterval'), isFalse);
      expect(orderRepo.contains('_ordersListPollingInterval'), isFalse);

    });
  });

  group('RealtimeCoordinator — account lifecycle', () {
    test(
      'account switch clears dedupe and scopes recovery to the new user',
      () async {
        final h = _harness();
        h.container.listen(unreadCountProvider(_userA), (_, _) {});
        h.socket.emit(_notificationCreated('evt-shared'));
        await pumpEventQueue();
        expect(h.notifications.countCalls, 2);

        h.auth.switchTo(_authFor(_userB));
        await pumpEventQueue();
        expect(h.coordinator.activeUserId, _userB);
        expect(h.coordinator.rememberedEventCount, 0);
        // The ONE transport authority tears down the old account's socket
        // before connecting the new one.
        expect(h.socket.disconnectCalls, 1);

        h.container.listen(unreadCountProvider(_userB), (_, _) {});
        await pumpEventQueue();
        final beforeB = h.notifications.countCalls;
        // Same event id is legal in the new session — dedupe was reset.
        h.socket.emit(_notificationCreated('evt-shared'));
        await pumpEventQueue();
        expect(h.notifications.countCalls, beforeB + 1);
      },
    );

    test(
      'logout disconnects the transport exactly once and leaves no session',
      () async {
        final h = _harness();
        expect(h.socket.disconnectCalls, 0);
        expect(h.coordinator.activeUserId, _userA);

        h.auth.switchTo(const AuthState.unauthenticated());
        await pumpEventQueue();

        expect(h.socket.disconnectCalls, 1);
        expect(h.coordinator.activeUserId, isEmpty);
      },
    );
  });
}

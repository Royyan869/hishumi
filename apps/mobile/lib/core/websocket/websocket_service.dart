import 'dart:async';
import 'dart:convert';
import 'dart:developer' as developer;

import 'package:web_socket_channel/io.dart';
import 'package:web_socket_channel/web_socket_channel.dart';
import 'package:web_socket_channel/status.dart' as status;

import 'websocket_message.dart';

enum ConnectionState { disconnected, connecting, connected, reconnecting }

class WebSocketService {
  WebSocketChannel? _channel;

  // Created eagerly at construction so the app-root RealtimeCoordinator can
  // subscribe before the first connect() without losing the first frames.
  // These are still create-once: connect()/reconnect() only swap the transport
  // channel, never the controllers. Only dispose() closes them.
  StreamController<WebSocketMessage>? _messageController =
      StreamController<WebSocketMessage>.broadcast();
  StreamController<ConnectionState>? _stateController =
      StreamController<ConnectionState>.broadcast();

  Timer? _reconnectTimer;
  Timer? _pingTimer;

  final String baseUrl;
  bool _isConnecting = false;
  int _reconnectAttempts = 0;
  ConnectionState _state = ConnectionState.disconnected;

  // Phase 5: HiShumi canonical — token provider and connect generation for race safety.
  Future<String?> Function()? _hishumiTokenProvider;
  int _connectGeneration = 0;

  // REALTIME RESUME CONTRACT: reconnect NEVER gives up while the session is
  // alive. A backgrounded app exhausts any finite attempt budget (timers
  // suspended, network flapping), the socket then stays dead until the next
  // login — exactly the backend's "No connections for user" when a
  // chat.room.updated event has nowhere to land. Backoff stays capped so
  // recovery remains prompt.
  static const Duration reconnectDelay = Duration(seconds: 5);
  static const Duration maxReconnectDelay = Duration(seconds: 30);
  static const Duration pingInterval = Duration(seconds: 30);

  WebSocketService({required this.baseUrl});

  Stream<WebSocketMessage> get messages =>
      _messageController?.stream ?? const Stream.empty();

  Stream<ConnectionState> get connectionState =>
      _stateController?.stream ?? const Stream.empty();

  bool get isConnected => _state == ConnectionState.connected;
  ConnectionState get state => _state;

  void setHiShumiTokenProvider(Future<String?> Function()? provider) {
    _hishumiTokenProvider = provider;
  }

  // Test-only accessor for provider
  Future<String?> Function()? get hishumiTokenProviderForTest =>
      _hishumiTokenProvider;
  int get connectGenerationForTest => _connectGeneration;

  // STABLE STREAM CONTRACT (Phase 4.1):
  //
  // `_messageController` and `_stateController` are created ONCE for the
  // lifetime of this service instance and are NEVER replaced by
  // connect/reconnect/disconnect. Consumers (chat repository, notification
  // realtime sync) hold a single subscription for the session; reconnect
  // only swaps the TRANSPORT channel feeding these controllers, so it is
  // fully transparent to them. Replacement here was the proven root cause of
  // consumers going silent after every reconnect (runtime proof: Phase 4.1).
  //
  // Ownership of closing: ONLY `dispose()` may close these controllers.
  // `disconnect()` (logout) tears down the transport but keeps the streams
  // alive so a later login on the same service instance reuses the SAME
  // streams.
  Future<void> connect(String authToken) async {
    if (_isConnecting || isConnected) return;

    final int generation = ++_connectGeneration;
    _isConnecting = true;
    _updateState(ConnectionState.connecting);

    try {
      final wsUri = Uri.parse(baseUrl);
      developer.log(
        'Connecting to WebSocket: $wsUri',
        name: 'WebSocketService',
      );

      // Auth via Authorization header — never embed token in the URL.
      // Backend HiShumiAuthMiddleware reads only the Authorization header;
      // a ?token= query param would be silently ignored → 401.
      _channel = IOWebSocketChannel.connect(
        wsUri,
        headers: {'Authorization': 'Bearer $authToken'},
      );

      // Create-once: a reconnect must not orphan existing consumers.
      _messageController ??= StreamController<WebSocketMessage>.broadcast();
      _stateController ??= StreamController<ConnectionState>.broadcast();

      _channel!.stream.listen(
        _handleMessage,
        onError: _handleError,
        onDone: _handleDisconnect,
      );

      // Await the ready future so handshake failures (e.g. 401) are caught
      // here rather than leaking as uncaught async errors.
      await _channel!.ready;

      // Phase 5 race: if disconnect/logout happened while handshake was in flight,
      // the generation will have changed — abort stale handshake before marking connected.
      if (generation != _connectGeneration) {
        developer.log(
          'WebSocket handshake stale (generation $generation != $_connectGeneration) — aborting',
          name: 'WebSocketService',
        );
        try {
          await _channel?.sink.close(status.goingAway);
        } catch (_) {}
        _channel = null;
        _isConnecting = false;
        return;
      }

      _isConnecting = false;
      _reconnectAttempts = 0;

      // The transport has no room-subscription phase: every realtime event is
      // user-targeted and delivered by the backend, so the channel is usable
      // as soon as the handshake completes.
      _state = ConnectionState.connected;
      _startPingTimer();
      _stateController?.add(ConnectionState.connected);

      developer.log(
        'WebSocket fully ready (broadcast: connected)',
        name: 'WebSocketService',
      );
    } catch (e) {
      developer.log(
        'Failed to connect WebSocket: $e',
        name: 'WebSocketService',
        error: e,
      );
      _isConnecting = false;
      _updateState(ConnectionState.disconnected);
      _scheduleReconnect();
    }
  }

  void _handleMessage(dynamic message) {
    try {
      final data = jsonDecode(message as String) as Map<String, dynamic>;
      final wsMessage = WebSocketMessage.fromJson(data);

      // Handle errors
      if (wsMessage.type == MessageType.error) {
        developer.log(
          'Server error: ${wsMessage.data}',
          name: 'WebSocketService',
        );
      }

      // Handle pong
      if (wsMessage.type == MessageType.pong) {
        // Just keep connection alive
        return;
      }

      _messageController?.add(wsMessage);
      _reconnectAttempts = 0;
    } catch (e, stackTrace) {
      // Tier 4 (Runtime Honesty): parse errors used to be `developer.log`
      // only — listeners had no way to know an incoming frame was
      // malformed. Emit the error on the message stream so subscribers'
      // onError handlers can react. The stream itself stays open (we
      // do NOT close the controller), so subsequent valid frames still
      // flow through.
      developer.log(
        'Error parsing WebSocket message: $e',
        name: 'WebSocketService',
        error: e,
      );
      _messageController?.addError(
        FormatException('WebSocket frame parse failure: $e'),
        stackTrace,
      );
    }
  }

  void _handleError(Object error) {
    developer.log(
      'WebSocket error: $error',
      name: 'WebSocketService',
      error: error,
    );
    _handleDisconnect();
  }

  void _handleDisconnect() {
    developer.log('WebSocket connection closed', name: 'WebSocketService');
    _channel = null;
    _pingTimer?.cancel();
    _updateState(ConnectionState.disconnected);
    _scheduleReconnect();
  }

  void _updateState(ConnectionState newState) {
    _state = newState;
    _stateController?.add(newState);
  }

  void _scheduleReconnect() {
    // Phase 5: do not reconnect if HiShumi credential has been cleared (logout).
    // Canonical reconnect uses HiShumi token provider (HiShumi storage). No _authToken fallback,
    // no Firebase fallback, no stale pre-logout reuse.
    final provider = _hishumiTokenProvider;
    if (provider == null) {
      developer.log(
        'WebSocket reconnect stopped — no HiShumi token provider (no _authToken fallback)',
        name: 'WebSocketService',
      );
      _updateState(ConnectionState.disconnected);
      return;
    }

    _updateState(ConnectionState.reconnecting);
    _reconnectTimer?.cancel();
    _reconnectAttempts++;
    final delay = _reconnectDelayFor(_reconnectAttempts);
    _reconnectTimer = Timer(delay, () async {
      developer.log(
        'Reconnect attempt $_reconnectAttempts (delay ${delay.inSeconds}s)',
        name: 'WebSocketService',
      );
      String? fresh;
      try {
        fresh = await provider();
        fresh = fresh?.trim();
      } catch (e) {
        developer.log(
          'WebSocket token provider error: $e',
          name: 'WebSocketService',
        );
        _scheduleReconnect();
        return;
      }
      if (fresh == null || fresh.isEmpty) {
        // TRANSIENT (token refresh in flight) — never a terminal state.
        // Returning silently here is what used to leave the socket dead.
        developer.log(
          'WebSocket reconnect deferred — HiShumi access missing (retrying)',
          name: 'WebSocketService',
        );
        _scheduleReconnect();
        return;
      }
      // Use fresh HiShumi JWT
      connect(fresh);
    });
  }

  /// 5s → 10s → 20s → capped 30s. Never terminal: retries stop only on a
  /// successful connect (attempts reset) or logout (no token provider).
  Duration _reconnectDelayFor(int attempt) {
    if (attempt <= 1) return reconnectDelay;
    final exponent = attempt - 1 > 2 ? 2 : attempt - 1;
    final backoff = reconnectDelay * (1 << exponent);
    return backoff > maxReconnectDelay ? maxReconnectDelay : backoff;
  }

  /// Foreground/resume entry point: drop any pending backoff and reconnect
  /// NOW using the installed HiShumi token provider. Wired to the
  /// app-lifecycle observer so a socket killed while backgrounded recovers
  /// on resume instead of waiting for the next login.
  void reconnectNow() {
    if (_isConnecting || isConnected) return;
    final provider = _hishumiTokenProvider;
    if (provider == null) return;
    _reconnectTimer?.cancel();
    _reconnectAttempts = 0;
    _updateState(ConnectionState.reconnecting);
    Future<void>(() async {
      try {
        final token = (await provider())?.trim();
        if (token == null || token.isEmpty) {
          _scheduleReconnect();
          return;
        }
        await connect(token);
      } catch (e) {
        developer.log(
          'WebSocket resume reconnect failed: $e',
          name: 'WebSocketService',
        );
        _scheduleReconnect();
      }
    });
  }

  void _startPingTimer() {
    _pingTimer?.cancel();
    _pingTimer = Timer.periodic(pingInterval, (timer) {
      if (isConnected) {
        final pingMessage = WebSocketMessage(
          type: MessageType.ping,
          from: '',
          data: {},
        );
        _sendMessage(pingMessage);
      }
    });
  }

  void _sendMessage(WebSocketMessage message) {
    _channel?.sink.add(jsonEncode(message.toJson()));
  }

  /// Test-only seam to construct the message controller without
  /// opening a real WebSocket. Required before driving
  /// [handleMessageForTest] so the controller can `addError` on parse
  /// failures. Create-once like the production lifecycle — never replaces
  /// an existing stream.
  void primeMessageControllerForTest() {
    _messageController ??= StreamController<WebSocketMessage>.broadcast();
  }

  /// Test-only seam to drive [_handleMessage] directly with a raw
  /// frame payload. Used to verify that parse failures emit a stream
  /// error rather than being silently swallowed.
  void handleMessageForTest(dynamic frame) => _handleMessage(frame);

  /// Tears down the transport WITHOUT closing the stable streams.
  ///
  /// Logout semantics: kill the connection, cancel timers, clear session
  /// bookkeeping — but keep `messages`/`connectionState` alive so a later
  /// login on this same service instance reuses the SAME streams and every
  /// existing consumer subscription stays valid (reconnect transparency).
  Future<void> disconnect() async {
    // Phase 5: bump generation to invalidate any in-flight handshake and
    // prevent stale reconnect (reconnect resolves fresh tokens via the
    // HiShumi token provider — there is no stored-token fallback).
    _connectGeneration++;
    _isConnecting = false;
    _reconnectTimer?.cancel();
    _pingTimer?.cancel();

    await _channel?.sink.close(status.goingAway);
    _channel = null;

    _reconnectAttempts = 0;
    // _state already disconnected but ensure controller handles closed state gracefully.
    try {
      _updateState(ConnectionState.disconnected);
    } catch (_) {}
    developer.log('WebSocket disconnected', name: 'WebSocketService');
  }

  /// Permanently finishes this service instance: no further reconnects and
  /// the stable streams are CLOSED (this is the ONLY place that closes them).
  /// After dispose, consumers receive no further events and [messages]
  /// degrades to an empty stream.
  Future<void> dispose() async {
    _connectGeneration++;
    _isConnecting = false;
    _reconnectTimer?.cancel();
    _pingTimer?.cancel();

    await _channel?.sink.close(status.goingAway);
    _channel = null;

    final messageController = _messageController;
    _messageController = null;
    await messageController?.close();

    final stateController = _stateController;
    _stateController = null;
    await stateController?.close();

    _reconnectAttempts = 0;
    developer.log('WebSocket service disposed', name: 'WebSocketService');
  }
}

import 'dart:math';

class WebSocketMessage {
  final String id;
  final String type;
  final DateTime timestamp;
  final String from;
  final String? to;
  final String? roomId;
  final Map<String, dynamic> data;

  WebSocketMessage({
    String? id,
    required this.type,
    DateTime? timestamp,
    required this.from,
    this.to,
    this.roomId,
    required this.data,
  }) : id = id ?? _generateId(),
       timestamp = timestamp ?? DateTime.now();

  factory WebSocketMessage.fromJson(Map<String, dynamic> json) {
    return WebSocketMessage(
      id: json['id'] as String,
      type: json['type'] as String,
      timestamp: DateTime.parse(json['timestamp'] as String),
      from: json['from'] as String,
      to: json['to'] as String?,
      roomId: json['room_id'] as String?,
      data: json['data'] as Map<String, dynamic>,
    );
  }

  Map<String, dynamic> toJson() {
    return {
      'id': id,
      'type': type,
      'timestamp': timestamp.toIso8601String(),
      'from': from,
      if (to != null) 'to': to,
      if (roomId != null) 'room_id': roomId,
      'data': data,
    };
  }

  static String _generateId() {
    final random = Random();
    return '${DateTime.now().millisecondsSinceEpoch}_${random.nextInt(99999)}';
  }
}

// Protocol frame types. The dead room-subscription/ACK vocabulary
// (subscribe, unsubscribe, ack) and the unused auctionBid/notification
// constants are gone: the raw socket only carries protocol frames plus the
// user-targeted realtime events consumed by RealtimeCoordinator.
class MessageType {
  static const String error = 'error';
  static const String ping = 'ping';
  static const String pong = 'pong';
}

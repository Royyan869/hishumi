import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

String _read(String relativePath) {
  return File(relativePath).readAsStringSync();
}

void main() {
  test('order chat entry points use the canonical helper and no legacy query', () {
    final orderDetail = _read(
      'lib/domains/commerce/transaction/order/presentation/screens/order_detail_screen.dart',
    );
    final widgetImpl = _read(
      'lib/domains/commerce/transaction/order/presentation/widgets/order_widgets_impl.dart',
    );

    expect(orderDetail.contains('openOrderCommerceChat('), isTrue);
    expect(orderDetail.contains('onChatSeller:'), isTrue);
    expect(widgetImpl.contains('class _ChatButton'), isFalse);
    // LIFECYCLE CONTRACT: the order entry navigates into the PENDING DIRECT
    // thread (user-id addressed) and carries the order id for non-fatal
    // linking once a room is adopted — it never resolves or creates a room
    // at open time.
    expect(widgetImpl.contains('context.push('), isTrue);
    expect(widgetImpl.contains('context.go('), isFalse);
    expect(
      widgetImpl.contains('RoutePaths.chatDirectWith(otherUserId)'),
      isTrue,
    );
    expect(widgetImpl.contains(r"'orderId': order.id"), isTrue);
    expect(widgetImpl.contains('getOrCreateChat'), isFalse);
    expect(
      widgetImpl.contains('getOrCreateCommerceChatUseCaseProvider'),
      isFalse,
    );

    final orderLib = Directory(
      'lib/domains/commerce/transaction/order',
    ).listSync(recursive: true).whereType<File>();
    for (final file in orderLib) {
      final text = file.readAsStringSync();
      expect(
        text.contains('/chat?userId='),
        isFalse,
        reason: 'legacy direct chat query still present in ${file.path}',
      );
    }
  });
}

// Stage 3A — auction settlement failure / commerce restriction notification
// type + display metadata.
//
// Verifies:
//   1. The three existing backend wire types have canonical enum values.
//   2. fromString resolves each to its own type, never the announcement fallback.
//   3. NotificationDisplayService returns the intended icon/color.

import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/core/interfaces/i_notification_trigger.dart';
import 'package:hishumi/domains/system/notification/domain/services/notification_display_service.dart';

void main() {
  group('NotificationType — settlement failure enum values', () {
    test('seller default wire string', () {
      expect(
        NotificationType.auctionSettlementFailedSellerDefault.value,
        'auction.settlement_failed.seller_default',
      );
    });

    test('buyer wire string', () {
      expect(
        NotificationType.auctionSettlementFailedBuyer.value,
        'auction.settlement_failed.buyer',
      );
    });

    test('relistable wire string', () {
      expect(
        NotificationType.auctionSettlementFailedRelistable.value,
        'auction.settlement_failed.relistable',
      );
    });
  });

  group('NotificationType.fromString — settlement failure wire strings', () {
    for (final entry in <String, NotificationType>{
      'auction.settlement_failed.seller_default':
          NotificationType.auctionSettlementFailedSellerDefault,
      'auction.settlement_failed.buyer':
          NotificationType.auctionSettlementFailedBuyer,
      'auction.settlement_failed.relistable':
          NotificationType.auctionSettlementFailedRelistable,
    }.entries) {
      test('${entry.key} → ${entry.value.name}', () {
        final resolved = NotificationType.fromString(entry.key);
        expect(resolved, entry.value);
        expect(
          resolved,
          isNot(NotificationType.announcement),
          reason: 'must not fall back to the generic announcement type',
        );
      });
    }
  });

  group('NotificationDisplayService — settlement failure metadata', () {
    const service = NotificationDisplayService();

    test('seller default → warning + orange', () {
      final meta = service.getDisplayMetadata(
        NotificationType.auctionSettlementFailedSellerDefault,
      );
      expect(meta.icon, NotificationDisplayIcon.warning);
      expect(meta.color, NotificationDisplayColor.orange);
    });

    test('buyer → warning + orange', () {
      final meta = service.getDisplayMetadata(
        NotificationType.auctionSettlementFailedBuyer,
      );
      expect(meta.icon, NotificationDisplayIcon.warning);
      expect(meta.color, NotificationDisplayColor.orange);
    });

    test('relistable → gavel + blue', () {
      final meta = service.getDisplayMetadata(
        NotificationType.auctionSettlementFailedRelistable,
      );
      expect(meta.icon, NotificationDisplayIcon.gavel);
      expect(meta.color, NotificationDisplayColor.blue);
    });
  });
}

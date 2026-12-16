import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test(
    'CreateAuctionScreen delegates creation through the shared CreationLifecycleManager and avoids direct analytics coupling',
    () {
      final source = File(
        'lib/domains/commerce/catalog/auction/presentation/screens/create_auction_screen.dart',
      ).readAsStringSync();

      expect(source, contains('creationLifecycleProvider'));
      expect(source, contains('CreationKind.auction'));
      // The form never talks to the auction notifier/repository directly —
      // creation is owned by the shared lifecycle manager.
      expect(source, isNot(contains('auctionNotifierProvider')));
      expect(source, isNot(contains('coreAnalyticsRepositoryProvider')));
      expect(source, isNot(contains('analyticsTrackerProvider')));
      expect(source, isNot(contains("'content_created'")));
      expect(
        source,
        isNot(contains('domains/system/analytics/analytics.dart')),
      );
    },
  );
}

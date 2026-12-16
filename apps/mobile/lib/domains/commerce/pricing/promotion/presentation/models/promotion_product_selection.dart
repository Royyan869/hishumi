/// Promotion product selection primitives.
///
/// The maximum is the canonical queue capacity of an INTERNAL promotion, not a
/// UI invention. Every internal picker implementation and the create screen
/// read this one constant so the product ceiling can never drift between
/// surfaces. An EXTERNAL promotion has exactly ONE target and no queue
/// (owner decision D11), so this constant never applies to it.
library;

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Canonical maximum number of products in one INTERNAL promotion queue.
const int promotionMaxProducts = 10;

/// One product chosen for the promotion queue, with a display title.
class PromotionProductSelection {
  final String targetType; // for_sale | auction
  final String targetId;
  final String title;

  const PromotionProductSelection({
    required this.targetType,
    required this.targetId,
    required this.title,
  });
}

/// Single-select picker boundary for the existing INTERNAL queue refill flow.
typedef PromotionProductPicker =
    Future<PromotionProductSelection?> Function(
      BuildContext context,
      WidgetRef ref,
      String kind,
    );

/// Multi-select picker boundary for the INTERNAL create flow. Returning `null`
/// means the seller dismissed the sheet without confirming; returning a list is
/// the complete replacement selection applied atomically to the local queue.
typedef PromotionProductMultiPicker =
    Future<List<PromotionProductSelection>?> Function(
      BuildContext context,
      WidgetRef ref,
      String kind,
      List<PromotionProductSelection> initialSelection,
    );

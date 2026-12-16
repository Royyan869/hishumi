library;

/// Order Presentation Widgets
///
/// Compatibility barrel for the split order widget library.
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/common/presentation/labels/payment_status_label.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart'
    show ForSaleInventoryModel;
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_primitives.dart';
import 'package:hishumi/domains/commerce/transaction/order/order.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/models/seller_identity_data.dart';

export 'evidence_media_gallery.dart';

part 'order_status_timeline.dart';
part 'order_section_card.dart';
part 'order_info_card.dart';
part 'order_user_info_card.dart';
part 'order_items_card.dart';
part 'order_shipping_info_card.dart';
part 'order_payment_info_card.dart';
part 'order_pricing_cards.dart';
part 'order_overdue_cards.dart';
part 'order_help_section.dart';

/// Canonical Order → commerce chat entry point.
///
/// LIFECYCLE CONTRACT: navigation only — it NEVER creates a conversation.
/// The target thread opens in pending-direct mode (addressed by the
/// counterparty's user id) and resolves the EXISTING order-linked room
/// read-only on open (the order outbox consumer provisions that room at
/// order placement). The order id rides the route so the thread links it
/// (non-fatal) once a room is adopted — same continuity semantics as before,
/// without any create-on-open side effect. If the room does not exist yet,
/// the first accepted message creates a plain direct room and the screen
/// links the order to it.
///
/// Every Order surface that opens a chat MUST go through this helper so the
/// room-resolution authority for an order stays singular.
Future<void> openOrderCommerceChat({
  required BuildContext context,
  required WidgetRef ref,
  required Order order,
  required String currentUserId,
}) async {
  final String otherUserId;
  if (currentUserId == order.buyerId) {
    otherUserId = order.sellerId;
  } else if (currentUserId == order.sellerId) {
    otherUserId = order.buyerId;
  } else {
    AppSnackBar.showWarning(context, context.l10n.orderNotParticipant);
    return;
  }

  // Order CONTEXT is carried through the ONE canonical pending-attachment
  // mechanism (same as For Sale / Auction). The order ID still rides the route
  // for the backend `linked_order_id` continuity contract; the attachment is
  // what the conversation renders.
  final orderNumber = order.orderNumber?.trim();
  final title = (orderNumber != null && orderNumber.isNotEmpty)
      ? orderNumber
      : context.l10n.orderFallbackTitle;

  context.push(
    RoutePaths.chatDirectWith(otherUserId),
    extra: <String, dynamic>{
      'orderId': order.id,
      'pendingCommerce': PendingCommerceAttachment.order(
        orderId: order.id,
        title: title,
        imageUrl: order.mediaThumbnailUrl,
        price: order.pricing.totalPayableAmount?.round(),
      ),
    },
  );
}

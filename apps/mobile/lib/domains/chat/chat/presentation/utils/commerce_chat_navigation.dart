import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/shared/shared.dart';

/// Opens the canonical commerce chat with [sellerId] and navigates into it
/// with a pending product attachment.
///
/// LIFECYCLE CONTRACT: this navigation NEVER creates a conversation. The
/// target thread opens in pending-direct mode (addressed by user id): an
/// existing room is resolved read-only on open, and a new conversation becomes
/// persistent only when the first message is accepted (atomic server-side
/// unit). Returning without sending leaves no phantom row in Messages.
///
/// **GUEST BOUNDARY:** unauthenticated users are routed to the canonical
/// sign-in flow (Model B — affordance visible, auth boundary redirects to
/// login).
///
/// **COMMERCE CONTEXT:** [attachment] is carried as route extra and delivered
/// to [ChatDetailScreen] as the canonical pending composer attachment. It is
/// sent ONLY through the composer send icon (message-level resourceOccurrence:
/// `direct_commerce_insert_chat`) — there is no send CTA on the chip.
Future<void> openCommerceChat({
  required BuildContext context,
  required WidgetRef ref,
  required PendingCommerceAttachment attachment,
  required String sellerId,

  /// Optional composer DRAFT delivered to Chat as PRE-FILLED textarea content.
  ///
  /// Supplied ONLY by an entry point that already knows why the user is opening
  /// Chat — today that is the Checkout uncovered-shipping shortcut, which asks
  /// the seller about shipping. It is never auto-sent: the composer send icon
  /// remains the one send authority. Every other entry leaves this null so no
  /// shipping question is ever autofilled.
  String? draftMessage,
}) async {
  final router = GoRouter.of(context);
  final authState = ref.read(authControllerProvider);
  if (authState is! AuthStateAuthenticated) {
    // Canonical guest interception: affordance is visible on the detail
    // surface; the auth boundary redirects to the canonical login route.
    router.push(RoutePaths.signIn);
    return;
  }

  final currentUserId = authState.user.id;
  if (currentUserId == sellerId) {
    AppSnackBar.showWarning(context, context.l10n.chatCannotOpenOwnProduct);
    return;
  }

  final extra = <String, dynamic>{'pendingCommerce': attachment};
  if (draftMessage != null && draftMessage.isNotEmpty) {
    extra['draftMessage'] = draftMessage;
  }
  // Await the pushed thread so callers can refresh their surface when the
  // buyer returns (e.g. checkout shipping options after a seller edit).
  await router.push(RoutePaths.chatDirectWith(sellerId), extra: extra);
}

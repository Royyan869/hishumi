import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import '../labels/share_failure_labels.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_eligibility.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_destination.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_notifier.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_state.dart';
import 'package:hishumi/domains/social/share/presentation/utils/share_text.dart';
import 'share_destination_extensions.dart';
import 'share_projection_preview.dart';
import 'share_button_grid.dart';
import 'share_as_post_dialog.dart';
import 'chat_room_picker_sheet.dart';

/// Bottom sheet for sharing an object.
/// Shows a preview card, the canonical Share to Feed and Send to Chat
/// actions, and external destinations.
class ShareBottomSheet extends ConsumerWidget {
  final ShareTarget target;

  const ShareBottomSheet({super.key, required this.target});

  /// Show the share bottom sheet
  static Future<void> show({
    required BuildContext context,
    required ShareTarget target,
  }) {
    return ShareAsPostDialog.show(context: context, target: target);
  }

  static Future<void> showDestinations({
    required BuildContext context,
    required ShareTarget target,
  }) {
    return AppBottomSheetBase.show<void>(
      context: context,
      content: ShareBottomSheet(target: target),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // THE canonical rule for EVERY share channel. A non-public Post keeps the
    // sheet visible (with an explanation) but all share actions are disabled.
    final canSharePost = canShare(target);

    // Surface, shape, handle, scroll and safe area come from the base.
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        // Preview card - more compact
        ShareProjectionPreview(target: target),

        const SizedBox(height: 8),

        if (!canSharePost)
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
            child: Text(
              context.l10n.sharePostPublicOnlyNotice,
              style: context.typeRoles.labelMicro.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
          ),

        // All share options in grid
        Padding(
          padding: const EdgeInsets.only(bottom: AppMetrics.p24),
          child: ShareButtonGrid(
            destinations: _getShareDestinations(),
            disabledDestinations: canSharePost
                ? const {}
                : _allShareDestinationTypes,
            onTap: (destination) =>
                _handleDestinationTap(context, ref, destination),
          ),
        ),
      ],
    );
  }

  /// Every destination on this grid is a share channel; for a non-public Post
  /// none of them may be tappable.
  static const Set<ShareDestinationType> _allShareDestinationTypes = {
    ShareDestinationType.shareToFeed,
    ShareDestinationType.sendToChat,
    ShareDestinationType.whatsapp,
    ShareDestinationType.instagram,
    ShareDestinationType.telegram,
    ShareDestinationType.copyLink,
    ShareDestinationType.email,
    ShareDestinationType.more,
  };

  /// Get all share destinations.
  ///
  /// Canonical internal actions (Share to Feed, Send to Chat) for every
  /// object type, followed by external destinations.
  List<ShareDestination> _getShareDestinations() {
    final destinations = <ShareDestination>[];

    // Share to Feed (all object types, one action)
    destinations.add(
      const ShareDestination(
        type: ShareDestinationType.shareToFeed,
        iconName: 'home',
        colorHex: '#D32F2F', // primaryRed
        isInternal: true,
      ),
    );

    // Send to Chat (all object types, one action)
    destinations.add(ShareDestination.sendToChat);

    // Add external destinations
    destinations.addAll(ShareDestination.externalDestinations);

    return destinations;
  }

  /// Handle tap on any share destination
  void _handleDestinationTap(
    BuildContext context,
    WidgetRef ref,
    ShareDestination destination,
  ) {
    // Check if it's internal sharing
    if (destination.isInternal) {
      if (destination.type == ShareDestinationType.sendToChat) {
        handleSendToChat(context, ref);
      } else {
        _handleShareAsPost(context, ref);
      }
    } else {
      // External sharing
      handleExternalShare(context, ref, destination);
    }
  }

  Future<void> _handleShareAsPost(BuildContext context, WidgetRef ref) async {
    // The grid destination and the composer share ONE canonical rule. A
    // non-public original never opens the repost composer through this path;
    // the shared composer repeats the guard so there is no bypass.
    if (!canShareAsPost(target)) return;

    // Close bottom sheet
    Navigator.pop(context);

    // Show dialog for caption input
    await ShareAsPostDialog.show(context: context, target: target);
  }

  Future<void> handleSendToChat(BuildContext context, WidgetRef ref) async {
    // Defense in depth: the chat channel follows the SAME public-only rule.
    // The backend rejects non-public originals too (403 SHARE_ORIGINAL_NOT_PUBLIC).
    if (!canShareToChat(target)) return;

    // LIFECYCLE CONTRACT: this async flow OUTLIVES this bottom sheet. The
    // recipient pick and the backend send are awaited after the sheet is
    // popped, and this widget's element (context + WidgetRef) unmounts as
    // soon as the pop animation completes. Everything the post-pick flow
    // needs is captured BEFORE the pop:
    //  - hostContext: the navigator overlay's context — alive as long as
    //    the navigator itself; valid for pushing the picker and the loading
    //    dialog and for the canonical ScaffoldMessenger snackbar authority.
    //  - container: the ProviderContainer — container-scoped, never tied to
    //    this element (WidgetRef must not be read after unmount).
    //  - sender: resolved from the auth state while ref is still valid.
    final hostContext = Navigator.of(context).overlay?.context ?? context;
    final container = ref.container;
    final authState = ref.read(authControllerProvider);
    final sender = switch (authState) {
      AuthStateAuthenticated(:final user) => (id: user.id, name: user.username),
      _ => null,
    };

    // Close bottom sheet. From here on this widget's context and ref are
    // dead; only the host-anchored captures above may be used.
    Navigator.pop(context);

    // Pick the recipient (canonical room list + user search). A dismissed
    // picker returns null and sends nothing.
    final recipient = await ChatRoomPickerSheet.show(context: hostContext);
    if (recipient == null) return;
    // Host guard: only a full app teardown can unmount the navigator
    // overlay mid-operation — never the normal sheet→picker handoff.
    if (!hostContext.mounted) return;

    if (sender == null) {
      container.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    // Show loading on the host navigator — never on the dead sheet context.
    final loading = AppDialog.loading(context: hostContext);

    // Execute send — success is reported only after the backend persists.
    // A thrown failure is surfaced as error feedback below, never swallowed.
    //
    // Two canonical delivery paths:
    //  - an existing room → room-scoped send;
    //  - a search-selected user → atomic direct-message send, which creates
    //    the room (when absent) in the same transaction as the message.
    final notifier = container.read(shareNotifierProvider.notifier);
    final l10n = hostContext.l10n;
    var sent = false;
    var errorMessage = l10n.shareSendToChatFailed;
    try {
      switch (recipient) {
        case RoomChatRecipient(:final roomId):
          sent = await notifier.sendToChat(
            target: target,
            roomId: roomId,
            senderId: sender.id,
            senderName: sender.name,
          );
        case UserChatRecipient(:final userId):
          sent = await notifier.sendToChatDirect(
            target: target,
            userId: userId,
            senderId: sender.id,
            senderName: sender.name,
          );
      }
      if (!sent) {
        final shareState = container.read(shareNotifierProvider);
        if (shareState is ShareError) {
          errorMessage =
              shareFailureMessage(l10n, shareState.message) ??
              shareState.message;
        }
      }
    } catch (_) {
      sent = false;
      errorMessage = l10n.shareSendToChatFailed;
    }

    // Close loading through its owning handle — never a blind navigator pop.
    loading.close();

    // Show result on the host scaffold messenger.
    if (!hostContext.mounted) return;
    if (sent) {
      AppSnackBar.showSuccess(
        hostContext,
        hostContext.l10n.shareSendToChatSuccess,
        duration: const Duration(seconds: 3),
      );
    } else {
      AppSnackBar.showError(
        hostContext,
        errorMessage,
        duration: const Duration(seconds: 4),
      );
    }
  }

  Future<void> handleCopyLink(BuildContext context, WidgetRef ref) async {
    // Copy link is a share channel too: never mint a share URL for a
    // non-public Post.
    if (!canShareExternally(target)) return;

    final hostContext = Navigator.of(context).overlay?.context ?? context;
    final notifier = ref.read(shareNotifierProvider.notifier);
    await notifier.shareViaExternal(
      target: target,
      destination: ShareDestinationType.copyLink,
      shareText: shareTextFor(context.l10n, target),
    );

    if (!hostContext.mounted) return;
    final shareState = ref.read(shareNotifierProvider);
    if (shareState is ShareSuccess) {
      AppSnackBar.showSuccess(hostContext, hostContext.l10n.shareLinkCopied);
    } else if (shareState is ShareError) {
      AppSnackBar.showError(
        hostContext,
        shareFailureMessage(hostContext.l10n, shareState.message) ??
            shareState.message,
      );
    }
  }

  Future<void> handleExternalShare(
    BuildContext context,
    WidgetRef ref,
    ShareDestination destination,
  ) async {
    // Native/external share is a share channel too.
    if (!canShareExternally(target)) return;

    final hostContext = Navigator.of(context).overlay?.context ?? context;

    // Show loading
    final loading = hostContext.mounted
        ? AppDialog.loading(context: hostContext)
        : null;

    // Execute share
    final notifier = ref.read(shareNotifierProvider.notifier);
    try {
      await notifier.shareViaExternal(
        target: target,
        destination: destination.type,
        shareText: shareTextFor(context.l10n, target),
      );
    } finally {
      loading?.close();
    }

    if (hostContext.mounted) {
      Navigator.pop(hostContext);
    }

    if (!hostContext.mounted) return;
    final shareState = ref.read(shareNotifierProvider);
    if (shareState is ShareError) {
      AppSnackBar.showError(
        hostContext,
        shareFailureMessage(hostContext.l10n, shareState.message) ??
            shareState.message,
        duration: const Duration(seconds: 4),
      );
      return;
    }

    if (destination.type == ShareDestinationType.more) return;

    if (shareState is ShareSuccess) {
      AppSnackBar.showSuccess(
        hostContext,
        hostContext.l10n.shareExternalSuccess(
          destination.label(hostContext.l10n),
        ),
        duration: const Duration(seconds: 3),
      );
    } else {
      AppSnackBar.showError(
        hostContext,
        hostContext.l10n.shareFailed,
        duration: const Duration(seconds: 4),
      );
    }
  }
}

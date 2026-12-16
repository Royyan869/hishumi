import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import '../labels/share_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'share_bottom_sheet.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_eligibility.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_destination.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_notifier.dart';
import 'package:hishumi/domains/social/share/presentation/providers/share_state.dart';
import 'package:hishumi/features/home/home.dart';
import 'share_projection_preview.dart';

/// Bottom-sheet composer for sharing an object with optional caption.
/// Single canonical Share to Feed action for all object types.
class ShareAsPostDialog extends ConsumerStatefulWidget {
  final ShareTarget target;

  const ShareAsPostDialog({super.key, required this.target});

  static Future<void> show({
    required BuildContext context,
    required ShareTarget target,
  }) {
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.shareToFeedTitle,
      trailing: IconButton(
        icon: Icon(Icons.close, semanticLabel: context.l10n.close),
        onPressed: () => Navigator.of(context).pop(),
        padding: EdgeInsets.zero,
        constraints: const BoxConstraints(),
      ),
      content: ShareAsPostDialog(target: target),
    );
  }

  @override
  ConsumerState<ShareAsPostDialog> createState() => _ShareAsPostDialogState();
}

class _ShareActionButton extends StatelessWidget {
  final IconData icon;
  final String label;
  final VoidCallback? onPressed;

  const _ShareActionButton({
    required this.icon,
    required this.label,
    required this.onPressed,
  });

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: label,
      child: TextButton(
        onPressed: onPressed,
        style: TextButton.styleFrom(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
          minimumSize: const Size(0, 64),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon),
            const SizedBox(height: AppMetrics.p4),
            Text(label, maxLines: 1, overflow: TextOverflow.ellipsis),
          ],
        ),
      ),
    );
  }
}

class _ShareAsPostDialogState extends ConsumerState<ShareAsPostDialog> {
  final _captionController = TextEditingController();
  bool _isLoading = false;

  @override
  void dispose() {
    _captionController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final dividerColor = scheme.outlineVariant;

    // PUBLIC-ONLY SHARING. One canonical rule for EVERY channel in this sheet
    // (repost, chat, copy link, external). A non-public Post keeps the sheet
    // visible so the user sees WHY sharing is unavailable.
    final canSharePost = canShare(widget.target);

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        // Scrollable content
        Flexible(
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                // Preview card
                ShareProjectionPreview(target: widget.target),

                Divider(height: 1, color: dividerColor),

                Padding(
                  padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
                  child: AppTextField(
                    controller: _captionController,
                    labelText: context.l10n.shareCaptionLabel,
                    hintText: context.l10n.shareCaptionHint,
                    maxLines: 4,
                    maxLength: 500,
                  ),
                ),
              ],
            ),
          ),
        ),

        Divider(height: 1, color: dividerColor),

        if (!canSharePost)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppMetrics.p16,
              AppMetrics.p12,
              AppMetrics.p16,
              AppMetrics.p0,
            ),
            child: Text(
              context.l10n.sharePostPublicOnlyNotice,
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),

        Padding(
          padding: const EdgeInsets.fromLTRB(
            AppMetrics.p0,
            AppMetrics.p12,
            AppMetrics.p0,
            AppMetrics.p0,
          ),
          child: Row(
            children: [
              Expanded(
                child: _ShareActionButton(
                  icon: Icons.chat_bubble_outline,
                  label: context.l10n.chat,
                  onPressed: !canSharePost || _isLoading
                      ? null
                      : () => ShareBottomSheet(
                          target: widget.target,
                        ).handleSendToChat(context, ref),
                ),
              ),
              Expanded(
                child: _ShareActionButton(
                  icon: Icons.link,
                  label: context.l10n.shareDestinationCopyLink,
                  onPressed: !canSharePost || _isLoading
                      ? null
                      : () => ShareBottomSheet(
                          target: widget.target,
                        ).handleCopyLink(context, ref),
                ),
              ),
              Expanded(
                child: _ShareActionButton(
                  icon: Icons.more_horiz,
                  label: context.l10n.other,
                  onPressed: !canSharePost || _isLoading
                      ? null
                      : () => ShareBottomSheet(target: widget.target)
                            .handleExternalShare(
                              context,
                              ref,
                              ShareDestination.more,
                            ),
                ),
              ),
            ],
          ),
        ),

        Padding(
          padding: const EdgeInsets.fromLTRB(
            AppMetrics.p0,
            AppMetrics.p12,
            AppMetrics.p0,
            AppMetrics.p16,
          ),
          child: ElevatedButton(
            onPressed: !canSharePost || _isLoading ? null : _handlePost,
            style: ElevatedButton.styleFrom(
              minimumSize: const Size.fromHeight(48),
              padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
            ),
            child: _isLoading
                ? SizedBox(
                    width: 20,
                    height: 20,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      valueColor: AlwaysStoppedAnimation<Color>(
                        scheme.onPrimary,
                      ),
                    ),
                  )
                : Text(
                    context.l10n.shareToFeedTitle,
                    style: Theme.of(
                      context,
                    ).textTheme.labelLarge?.copyWith(color: scheme.onPrimary),
                  ),
          ),
        ),
      ],
    );
  }

  Future<void> _handlePost() async {
    // Defense in depth: the publish button is already disabled for this case,
    // but an ineligible original must never reach POST /shares via this dialog.
    if (!canShare(widget.target)) return;

    // Require an authenticated session before sharing. The backend
    // identifies the sharer from the auth token; no author ID is passed.
    final authState = ref.read(authControllerProvider);
    final isAuthenticated = switch (authState) {
      AuthStateAuthenticated() => true,
      _ => false,
    };

    if (!isAuthenticated) {
      if (mounted) {
        ref.read(navigationHandlerProvider).navigateToSignIn();
      }
      return;
    }

    // D2 HARD GATE (design scope v2): no client-side email-verification
    // preflight. Every authenticated user has already proven a verified
    // email before the exchange; the backend stays authoritative for any
    // EMAIL_VERIFICATION_REQUIRED rejection surfaced by the share notifier.
    setState(() => _isLoading = true);

    final notifier = ref.read(shareNotifierProvider.notifier);
    final caption = _captionController.text.trim();

    final postId = await notifier.shareAsPost(
      target: widget.target,
      caption: caption.isEmpty ? null : caption,
    );

    if (mounted) {
      setState(() => _isLoading = false);

      if (postId != null) {
        // Close dialog
        Navigator.pop(context);

        // Refresh feed to show the new shared post
        refreshFeedGlobally();

        // Show success message
        AppSnackBar.showSuccess(
          context,
          context.l10n.shareToFeedSuccess,
          duration: const Duration(seconds: 3),
        );
      } else {
        // Show error
        final shareState = ref.read(shareNotifierProvider);
        if (shareState is ShareError) {
          AppSnackBar.showError(
            context,
            shareFailureMessage(context.l10n, shareState.message) ??
                shareState.message,
            duration: const Duration(seconds: 4),
          );
        } else {
          AppSnackBar.showError(
            context,
            context.l10n.shareToFeedFailed,
            duration: const Duration(seconds: 4),
          );
        }
      }
    }
  }
}

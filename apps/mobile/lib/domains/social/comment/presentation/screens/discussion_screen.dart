/// Discussion Screen - Full screen comment list and composer
///
/// CONTRACT ALIGNMENT V1:
/// - Full screen discussion surface (NOT bottom sheet, NOT inline expansion)
/// - Reply max depth = 1 (top-level comments can be replied, replies cannot be replied)
/// - Seller responses get special visual treatment
///
/// DISCUSSION SURFACE V1:
/// - User can view all comments for a content
/// - User can create new comments
/// - User can reply to top-level comments only
/// - Sellers can attach a commerce resource to their comments
/// - Tap author navigates to profile
/// - Tap commerce reference navigates to For Sale/Auction detail
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/presentation/comment_widgets.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/widgets/mentions/mention_text_field.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_notifier.dart'
    show commentProvider;
import 'package:hishumi/domains/social/comment/presentation/providers/comment_failure_codes.dart';
import 'package:hishumi/domains/social/comment/presentation/providers/comment_state.dart';
import 'package:hishumi/domains/social/post/post.dart';

/// Discussion Screen - Full screen comment surface
///
/// Displays all comments for a content and allows creating new comments.
/// This is the canonical V1 discussion surface.
class DiscussionScreen extends ConsumerStatefulWidget {
  /// The content ID to show comments for
  final String postId;

  /// Optional content title for the app bar
  final String? contentTitle;

  const DiscussionScreen({super.key, required this.postId, this.contentTitle});

  @override
  ConsumerState<DiscussionScreen> createState() => _DiscussionScreenState();
}

class _DiscussionScreenState extends ConsumerState<DiscussionScreen> {
  final ScrollController _scrollController = ScrollController();
  bool _isLoadingMore = false;
  bool _canAttachCommerceResource = false;
  Comment? _replyingToComment; // Track which comment is being replied to

  @override
  void initState() {
    super.initState();
    // Load comments when screen initializes
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref
          .read(commentProvider.notifier)
          .loadComments(
            targetId: widget.postId,
            targetType: CommentTargetType.post,
          );
      _refreshAttachmentGuard();
    });

    // Set up scroll listener for pagination
    _scrollController.addListener(_onScroll);
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _refreshAttachmentGuard() async {
    try {
      final repository = ref.read(postRepositoryProvider);
      final result = await repository.getPostById(widget.postId);

      if (!mounted) return;

      setState(() {
        _canAttachCommerceResource = result.fold(
          (error) => false,
          (content) => content.canReceiveForSaleResponses,
        );
      });
    } catch (_) {
      if (!mounted) return;
      setState(() => _canAttachCommerceResource = false);
    }
  }

  void _onScroll() {
    if (_scrollController.position.pixels >=
        _scrollController.position.maxScrollExtent * 0.8) {
      _loadMoreComments();
    }
  }

  Future<void> _loadMoreComments() async {
    if (_isLoadingMore) return;

    // BATCH 3E — Defense-in-depth exhaustion guard. The notifier also
    // short-circuits when state.hasMore is false (so the same page is
    // not refetched indefinitely), but checking here avoids spinning up
    // the inline loader for a request we know will be a no-op.
    final commentState = ref.read(commentProvider);
    if (!commentState.hasMore) return;

    setState(() {
      _isLoadingMore = true;
    });

    // BATCH 3E — Page argument intentionally omitted; the notifier owns
    // the pagination cursor (state.nextCursor) and advances it on success.
    // The pre-Batch-3E call passed neither page nor a guard, which made
    // every scroll past 80% refetch page 1 and append duplicates.
    await ref
        .read(commentProvider.notifier)
        .loadComments(
          targetId: widget.postId,
          targetType: CommentTargetType.post,
          limit: 20,
          loadMore: true,
        );

    if (mounted) {
      setState(() {
        _isLoadingMore = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final commentState = ref.watch(commentProvider);
    final comments = commentState.comments
        .where((c) => c.postId == widget.postId)
        .toList();

    return Scaffold(
      appBar: _buildAppBar(context),
      body: Column(
        children: [
          // Comments list
          Expanded(child: _buildCommentsList(context, commentState, comments)),
          // Comment composer
          _buildCommentComposer(context),
        ],
      ),
    );
  }

  PreferredSizeWidget _buildAppBar(BuildContext context) {
    return AppBar(
      title: Text(_getAppBarTitle(context)),
      leading: IconButton(
        icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
        onPressed: () => context.pop(),
      ),
      actions: [
        // Refresh button
        IconButton(
          icon: Icon(
            Icons.refresh,
            semanticLabel: context.l10n.discussionReload,
          ),
          onPressed: () {
            ref
                .read(commentProvider.notifier)
                .loadComments(
                  targetId: widget.postId,
                  targetType: CommentTargetType.post,
                );
          },
        ),
      ],
    );
  }

  String _getAppBarTitle(BuildContext context) {
    if (widget.contentTitle != null && widget.contentTitle!.isNotEmpty) {
      return context.l10n.discussionTitleWithContent(widget.contentTitle!);
    }
    return context.l10n.discussionTitle;
  }

  Widget _buildCommentsList(
    BuildContext context,
    CommentState state,
    List<Comment> comments,
  ) {
    if (state.isLoading && comments.isEmpty) {
      return const Center(child: CircularProgressIndicator());
    }

    if (state.loadFailure != null && comments.isEmpty) {
      return _buildErrorState(context, state.serverMessage);
    }

    if (comments.isEmpty) {
      return _buildEmptyState(context);
    }

    // Group comments: top-level with their replies
    final groupedComments = _groupCommentsWithReplies(comments);
    final flatList = _flattenCommentGroups(groupedComments);

    // GROUPED: top-level comments with their replies
    return _CommentsBatchWidget(
      flatList: flatList,
      postId: widget.postId,
      scrollController: _scrollController,
      isLoadingMore: _isLoadingMore,
      onAuthorTap: (userId) {
        context.push('/user/$userId');
      },
      onReply: (comment) => _startReply(context, comment),
      onRefresh: () async {
        await ref
            .read(commentProvider.notifier)
            .loadComments(
              targetId: widget.postId,
              targetType: CommentTargetType.post,
            );
      },
    );
  }

  /// Group comments with their replies for 1-level threading
  List<_CommentGroup> _groupCommentsWithReplies(List<Comment> comments) {
    final Map<String, _CommentGroup> groups = {};
    final List<_CommentGroup> topLevelGroups = [];

    // First pass: create groups for all top-level comments
    for (final comment in comments) {
      if (comment.isTopLevel) {
        final group = _CommentGroup(parent: comment, replies: []);
        groups[comment.id] = group;
        topLevelGroups.add(group);
      }
    }

    // Second pass: add replies to their parent groups
    for (final comment in comments) {
      if (comment.isReply && comment.parentId != null) {
        final parentGroup = groups[comment.parentId];
        if (parentGroup != null) {
          parentGroup.replies.add(comment);
        }
      }
    }

    return topLevelGroups;
  }

  /// Flatten grouped comments into a list with markers for replies
  List<_CommentItem> _flattenCommentGroups(List<_CommentGroup> groups) {
    final result = <_CommentItem>[];
    for (final group in groups) {
      result.add(_CommentItem(comment: group.parent, isReply: false));
      for (final reply in group.replies) {
        result.add(_CommentItem(comment: reply, isReply: true));
      }
    }
    return result;
  }

  /// Start replying to a comment
  void _startReply(BuildContext context, Comment comment) {
    setState(() {
      _replyingToComment = comment;
    });
    // Scroll to bottom to show the input
    Future.delayed(AppMotion.settled, () {
      _scrollController.animateTo(
        _scrollController.position.maxScrollExtent,
        duration: AppMotion.settled,
        curve: Curves.easeOut,
      );
    });
  }

  /// Cancel reply mode
  void _cancelReply() {
    setState(() {
      _replyingToComment = null;
    });
  }

  Future<bool> _handleCommentSubmit(
    String body,
    ResourceIdentity? resource,
    List<String> mediaUrls,
    List<MentionOccurrence> mentions,
  ) async {
    final trimmed = body.trim();
    final hasMedia = mediaUrls.isNotEmpty;
    if (trimmed.isEmpty && resource == null && !hasMedia) return false;

    final isReplying = _replyingToComment != null;

    // One tap = one row: product + media ride the same commerce-reference
    // row (backend persists both atomically). Never split, never drop.
    if (resource != null) {
      final commerceResult = await ref
          .read(commentProvider.notifier)
          .createCommerceReferenceComment(
            postId: widget.postId,
            resourceType: resource.resourceType.wireValue,
            resourceId: resource.resourceId,
            pendingLabel: context.l10n.chatAttachmentProductCaption,
            body: trimmed.isEmpty ? null : trimmed,
            mediaUrls: mediaUrls,
            mentions: mentions,
          );
      if (!mounted) return commerceResult.isSuccess;
      if (commerceResult.isSuccess) {
        AppSnackBar.showSuccess(
          context,
          context.l10n.discussionSellerResponseSent,
        );
        return true;
      }
      _showCommentError(commerceResult);
      return false;
    }

    final result = await ref
        .read(commentProvider.notifier)
        .createComment(
          targetId: widget.postId,
          targetType: CommentTargetType.post,
          content: trimmed.isEmpty && hasMedia ? '' : body,
          parentId: isReplying ? _replyingToComment!.id : null,
          mediaUrls: mediaUrls,
          mentions: mentions,
        );

    if (!mounted) return result.isSuccess;

    if (result.isSuccess) {
      if (isReplying) _cancelReply();
      AppSnackBar.showSuccess(
        context,
        isReplying
            ? context.l10n.discussionReplySent
            : context.l10n.discussionCommentSent,
      );
      return true;
    }

    _showCommentError(result);
    return false;
  }

  void _showCommentError(Result<Comment> result) {
    if (result.errorCode == emailVerificationRequired) {
      AppSnackBar.showError(
        context,
        context.l10n.discussionEmailVerifyRequired,
        duration: const Duration(seconds: 3),
      );
      return;
    }
    AppSnackBar.showError(
      context,
      _commentFailureCopy(result, context.l10n),
      duration: const Duration(seconds: 3),
    );
  }

  Widget _buildEmptyState(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.comment_outlined,
            size: AppIconSize.display,
            color: scheme.outline,
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.discussionEmptyTitle,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.w500,
              color: scheme.onSurface,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.discussionEmptyBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildErrorState(BuildContext context, String? serverMessage) {
    final scheme = Theme.of(context).colorScheme;
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(
            Icons.error_outline,
            size: AppIconSize.display,
            color: scheme.error,
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.discussionLoadFailed,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.w500,
              color: scheme.onSurface,
            ),
          ),
          if (serverMessage != null && serverMessage.trim().isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              serverMessage,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
          ],
          const SizedBox(height: 16),
          ElevatedButton(
            onPressed: () {
              ref
                  .read(commentProvider.notifier)
                  .loadComments(
                    targetId: widget.postId,
                    targetType: CommentTargetType.post,
                  );
            },
            child: Text(context.l10n.tryAgain),
          ),
        ],
      ),
    );
  }

  Widget _buildCommentComposer(BuildContext context) {
    final authState = ref.watch(authControllerProvider);

    // Check if user is a seller - use PermissionHelper
    final isSeller =
        authState is AuthStateAuthenticated &&
        PermissionHelper.canAccessSellerFeatures(authState.user);

    // Reply mode - disable seller features when replying
    final isReplying = _replyingToComment != null;
    final replyHintText = isReplying
        ? context.l10n.discussionReplyHint(_replyingToComment!.authorUsername)
        : context.l10n.discussionComposerHint;

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        // Reply indicator bar
        if (isReplying)
          Builder(
            builder: (context) {
              final scheme = Theme.of(context).colorScheme;
              return Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: AppMetrics.p16,
                  vertical: AppMetrics.p8,
                ),
                decoration: BoxDecoration(
                  color: scheme.primary.withValues(alpha: 0.1),
                  border: Border(
                    top: BorderSide(color: scheme.outlineVariant, width: 1),
                  ),
                ),
                child: Row(
                  children: [
                    Icon(
                      Icons.reply,
                      size: AppIconSize.inlineGlyph,
                      color: scheme.primary,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        context.l10n.discussionReplyBanner(
                          _replyingToComment!.authorUsername,
                        ),
                        style: context.typeRoles.bodyDense.copyWith(
                          color: scheme.primary,
                          fontWeight: FontWeight.w500,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                    IconButton(
                      icon: Icon(
                        Icons.close,
                        size: AppIconSize.action,
                        semanticLabel: context.l10n.close,
                      ),
                      onPressed: _cancelReply,
                      padding: EdgeInsets.zero,
                      constraints: const BoxConstraints(),
                    ),
                  ],
                ),
              );
            },
          ),
        CommentInputWithCommerceReference(
          hintText: replyHintText,
          isSeller:
              isSeller &&
              !isReplying &&
              _canAttachCommerceResource, // Disable seller features when content is not active
          onSubmit: (body, resource, mentions) async =>
              _handleCommentSubmit(body, resource, const [], mentions),
          onSubmitWithMedia: (body, resource, mediaUrls, mentions) async =>
              _handleCommentSubmit(body, resource, mediaUrls, mentions),
        ),
      ],
    );
  }
}

/// Edit-comment dialog.
///
/// Owns its [TextEditingController] so disposal happens when the dialog element
/// is actually unmounted (after the pop transition) — disposing it from the
/// calling async method races the exit animation and throws
/// "A TextEditingController was used after being disposed".
class _EditCommentDialog extends StatefulWidget {
  const _EditCommentDialog({
    required this.initialText,
    required this.initialMentions,
  });

  final String initialText;
  final List<MentionOccurrence> initialMentions;

  @override
  State<_EditCommentDialog> createState() => _EditCommentDialogState();
}

class _EditCommentResult {
  const _EditCommentResult({required this.text, required this.mentions});

  final String text;
  final List<MentionOccurrence> mentions;
}

class _EditCommentDialogState extends State<_EditCommentDialog> {
  late final TextEditingController _controller;
  late List<MentionOccurrence> _mentions;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: widget.initialText);
    _mentions = List<MentionOccurrence>.of(widget.initialMentions);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AppDialog.form(
      title: context.l10n.discussionEditTitle,
      // The field carries the canonical hint only: the title already says
      // "Edit Komentar", so a second "Komentar" label would duplicate it.
      body: MentionTextField(
        controller: _controller,
        initialMentions: widget.initialMentions,
        onMentionsChanged: (mentions) {
          _mentions = List<MentionOccurrence>.of(mentions);
        },
        hintText: context.l10n.discussionComposerHint,
        maxLines: 4,
        maxLength: commentMaxBodyLength,
      ),
      actions: Row(
        mainAxisAlignment: MainAxisAlignment.end,
        children: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(context.l10n.cancel),
          ),
          const SizedBox(width: 8),
          // Inline validation: an empty comment cannot be saved, so the action
          // stays disabled instead of failing into a Snackbar. The length guard
          // counts Unicode code points — the same unit the backend enforces — so
          // multibyte text is never silently dropped.
          ValueListenableBuilder<TextEditingValue>(
            valueListenable: _controller,
            builder: (context, value, _) => FilledButton(
              onPressed:
                  value.text.trim().isEmpty ||
                      value.text.trim().runes.length > commentMaxBodyLength
                  ? null
                  : () => Navigator.of(context).pop(
                      _EditCommentResult(
                        text: value.text.trim(),
                        mentions: List<MentionOccurrence>.of(_mentions),
                      ),
                    ),
              child: Text(context.l10n.save),
            ),
          ),
        ],
      ),
    );
  }
}

/// Helper class for grouping comments with replies
class _CommentGroup {
  final Comment parent;
  final List<Comment> replies;

  _CommentGroup({required this.parent, required this.replies});
}

/// Helper class for flattening comment list
class _CommentItem {
  final Comment comment;
  final bool isReply;

  _CommentItem({required this.comment, required this.isReply});
}

/// Comments list widget.
///
/// Commerce attachments render from the canonical `resource_projection`
/// envelope carried by each comment — no client-side batch preview fetching.
class _CommentsBatchWidget extends ConsumerWidget {
  final List<_CommentItem> flatList;
  final String postId;
  final ScrollController scrollController;
  final bool isLoadingMore;
  final Function(String) onAuthorTap;
  final Function(Comment) onReply;
  final Future<void> Function() onRefresh;

  const _CommentsBatchWidget({
    required this.flatList,
    required this.postId,
    required this.scrollController,
    required this.isLoadingMore,
    required this.onAuthorTap,
    required this.onReply,
    required this.onRefresh,
  });

  /// A comment the composer is still sending.
  ///
  /// Styled as provisional, and when the send failed it carries its own retry:
  /// a failure is actionable instead of a snackbar the user has already missed.
  Widget _buildPendingRow(
    BuildContext context,
    WidgetRef ref,
    PendingComment row,
  ) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: AppMetrics.p16,
        vertical: AppMetrics.p12,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Media-only sends show the real attachment immediately; the
                // URLs are already uploaded before the create request starts.
                if (row.mediaUrls.isNotEmpty) ...[
                  Wrap(
                    spacing: AppMetrics.p8,
                    runSpacing: AppMetrics.p8,
                    children: [
                      for (final url in row.mediaUrls)
                        _buildPendingMediaTile(context, url),
                    ],
                  ),
                  if (row.content.trim().isNotEmpty)
                    const SizedBox(height: AppMetrics.p8),
                ],
                if (row.content.trim().isNotEmpty)
                  Text(
                    row.content,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: scheme.onSurface.withValues(alpha: 0.6),
                    ),
                  ),
              ],
            ),
          ),
          const SizedBox(width: AppMetrics.p8),
          if (row.failed)
            TextButton(
              onPressed: () => ref
                  .read(commentProvider.notifier)
                  .retryPendingComment(row.id),
              child: Text(context.l10n.discussionPendingRetry),
            )
          else
            const SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
        ],
      ),
    );
  }

  Widget _buildPendingMediaTile(BuildContext context, String url) {
    final isVideo = MediaUploadOrchestrator.isVideoUrl(url);
    return SizedBox(
      width: 72,
      height: 72,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(AppShape.r8),
        child: MediaTile(
          url: url,
          kind: isVideo ? MediaKind.video : MediaKind.image,
          thumbnailUrl: isVideo ? null : url,
          status: MediaProcessingStatus.ready,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    // Auth state for comment like functionality
    final authState = ref.watch(authControllerProvider);
    final currentUserId = authState is AuthStateAuthenticated
        ? authState.user.id
        : null;

    // Rows the composer is still sending. They are NOT server comments: the
    // domain list stays server truth, so a failed send can never masquerade as
    // a persisted comment — it stays here, marked, with its own retry.
    final commentState = ref.watch(commentProvider);
    final pending = commentState.pendingComments
        .where((row) => row.postId == postId)
        .toList();

    // Ids whose delete request is in flight — their menus render disabled so
    // the action cannot be dispatched twice (single state authority).
    final deletingIds = commentState.deletingCommentIds;

    return RefreshIndicator(
      onRefresh: onRefresh,
      child: ListView.separated(
        controller: scrollController,
        padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
        itemCount: flatList.length + pending.length + (isLoadingMore ? 1 : 0),
        separatorBuilder: (context, index) => const Divider(height: 1),
        itemBuilder: (context, index) {
          if (index >= flatList.length) {
            final pendingIndex = index - flatList.length;
            if (pendingIndex < pending.length) {
              return _buildPendingRow(context, ref, pending[pendingIndex]);
            }

            return const Center(
              child: Padding(
                padding: EdgeInsets.all(AppMetrics.p16),
                child: CircularProgressIndicator(),
              ),
            );
          }

          final item = flatList[index];
          final comment = item.comment;

          return CommentCard(
            comment: comment,
            userName: '@${comment.authorUsername}',
            userAvatar: comment.authorAvatarUrl,
            userId: comment.authorId,
            currentUserId: currentUserId,
            isReply: item.isReply,
            // Author navigation is identical for every row: the tap carries
            // the row's own authorId (never the comment / parent / post id).
            // Replies previously nulled this out, which silently disabled the
            // avatar + username profile affordance on replies only.
            onAuthorTap: onAuthorTap,
            onReply: item.isReply ? null : () => onReply(comment),
            // Delete is the canonical generic row delete (any row by its own
            // id); CommentCard composes the menu and filters by authorship.
            // Edit stays a top-level-only display decision owned by the card.
            onEdit: () => _showEditDialog(context, ref, comment),
            onDelete: () => _showDeleteConfirm(context, ref, comment),
            isDeleting: deletingIds.contains(comment.id),
          );
        },
      ),
    );
  }

  Future<void> _showEditDialog(
    BuildContext context,
    WidgetRef ref,
    Comment comment,
  ) async {
    final result = await AppDialog.showForm<_EditCommentResult>(
      context: context,
      builder: (_) => _EditCommentDialog(
        initialText: comment.body ?? '',
        initialMentions: comment.mentions,
      ),
    );
    if (result == null || result.text == comment.body) return;
    final res = await ref
        .read(commentProvider.notifier)
        .updateComment(
          commentId: comment.id,
          body: result.text,
          mentions: result.mentions,
        );
    if (!context.mounted) return;
    if (res.isSuccess) {
      AppSnackBar.showSuccess(context, context.l10n.discussionUpdated);
    } else {
      AppSnackBar.showError(
        context,
        _commentFailureCopy(
          res,
          context.l10n,
          fallback: context.l10n.discussionEditFailed,
        ),
      );
    }
  }

  Future<void> _showDeleteConfirm(
    BuildContext context,
    WidgetRef ref,
    Comment comment,
  ) async {
    final confirm = await AppDialog.confirm(
      context: context,
      title: context.l10n.discussionDeleteTitle,
      message: context.l10n.discussionDeleteMessage,
      confirmLabel: context.l10n.delete,
      cancelLabel: context.l10n.cancel,
      intent: AppDialogIntent.destructive,
    );
    if (!confirm) return;
    final res = await ref
        .read(commentProvider.notifier)
        .deleteComment(comment.id);
    if (!context.mounted) return;
    if (res.isSuccess) {
      AppSnackBar.showSuccess(context, context.l10n.discussionDeleted);
    } else {
      AppSnackBar.showError(
        context,
        _deleteCommentErrorCopy(res, AppLocalizations.of(context)!),
      );
    }
  }
}

/// User-facing copy for a failed comment delete — code-driven, never a
/// message-text match.
///
/// The notifier forwards the backend's machine-readable `errorCode` and
/// `statusCode` (repository `Result.map`), so the branch happens on the
/// canonical constants in `api_error_codes.dart`.
String _commentFailureCopy(
  Result<Object?> result,
  AppLocalizations l10n, {
  String? fallback,
}) {
  switch (result.errorCode) {
    case commentBodyEmptyCode:
      return l10n.discussionBodyEmpty;
    case commentBodyTooLongCode:
      return l10n.discussionBodyTooLong;
    case commentNothingToRetryCode:
      return l10n.discussionNothingToRetry;
    case commentValidationFailedCode:
      return l10n.discussionSendFailed;
    case commentDeleteFailedCode:
      return l10n.discussionDeleteFailed;
  }
  final message = result.error?.trim() ?? '';
  return message.isNotEmpty ? message : (fallback ?? l10n.discussionSendFailed);
}

String _deleteCommentErrorCopy(Result<bool> result, AppLocalizations l10n) {
  final code = result.errorCode;
  final status = result.statusCode;

  if (code == forbidden || status == 403) {
    return l10n.discussionDeleteOwnOnly;
  }
  if (code == notFound || status == 404) {
    return l10n.discussionCommentNotFound;
  }
  if (code == unauthorized || status == 401) {
    return l10n.discussionSessionExpired;
  }
  if (isTransportFailureCode(code)) {
    return l10n.discussionNoConnection;
  }
  if (status != null && status >= 500) {
    return l10n.discussionServerError;
  }
  return l10n.discussionDeleteFailed;
}

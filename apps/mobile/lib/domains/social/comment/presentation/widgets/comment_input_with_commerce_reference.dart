/// Comment Input with Commerce Reference capability.
///
/// Supports For Sale and Auction commerce references.
library;

import 'package:flutter/material.dart';
import 'package:hishumi/shared/widgets/pending_commerce_chip.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/composer_action_buttons.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/commerce_resource_picker.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/resource_identity.dart';
import 'package:hishumi/core/media/media_upload_config.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';
import 'package:hishumi/shared/widgets/mentions/mention_text_field.dart';
import 'package:hishumi/shared/widgets/pending_media_strip.dart';
export 'resource_identity.dart';

/// Canonical comment input with commerce reference capability.
///
/// onSubmit callback receives [ResourceIdentity] for commerce references
/// (For Sale or Auction). Uses GoRouter for Create navigation.
class CommentInputWithCommerceReference extends ConsumerStatefulWidget {
  final Future<bool> Function(
    String body,
    ResourceIdentity? resource,
    List<MentionOccurrence> mentions,
  )
  onSubmit;

  /// Optional media-aware callback — if provided, foto+video URLs are forwarded.
  /// When null, media is still pickable/uploadable and previewed (FE support).
  final Future<bool> Function(
    String body,
    ResourceIdentity? resource,
    List<String> mediaUrls,
    List<MentionOccurrence> mentions,
  )?
  onSubmitWithMedia;
  final ResourceIdentity? initialResource;
  final String? hintText;
  final bool isSeller;
  final String sellerId;

  const CommentInputWithCommerceReference({
    super.key,
    required this.onSubmit,
    this.onSubmitWithMedia,
    this.initialResource,
    this.hintText,
    this.isSeller = false,
    this.sellerId = '',
  });

  @override
  ConsumerState<CommentInputWithCommerceReference> createState() =>
      _CommentInputWithCommerceReferenceState();
}

class _CommentInputWithCommerceReferenceState
    extends ConsumerState<CommentInputWithCommerceReference> {
  late TextEditingController _controller;
  ResourceIdentity? _selectedResource;
  CommerceResourceSelection? _selection;

  /// Local, not-yet-uploaded media. Uploaded at Send (canonical deferred
  /// upload), so a cancelled comment leaves nothing behind in S3.
  final List<MediaPendingItem> _pending = [];
  bool _isSubmitting = false;
  List<MentionOccurrence> _mentions = const [];

  void _handleComposerChanged() {
    if (mounted) setState(() {});
  }

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController();
    _selectedResource = widget.initialResource;
    _controller.addListener(_handleComposerChanged);
  }

  @override
  void dispose() {
    _controller.removeListener(_handleComposerChanged);
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: scheme.surface,
        border: Border(top: BorderSide(color: scheme.outlineVariant)),
      ),
      child: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Selected commerce resource preview — canonical pre-send chip.
            if (_selection != null) ...[
              PendingCommerceChip(
                title: _selection!.title,
                imageUrl: _selection!.imageUrl,
                price: _selection!.price,
                onRemove: () => setState(() {
                  _selectedResource = null;
                  _selection = null;
                }),
              ),
              const SizedBox(height: 12),
            ],
            // Media strip — foto+video (1 mesin, orchestrator)
            if (_pending.isNotEmpty) ...[
              PendingMediaStrip(
                items: _pending,
                onRemove: (i) => setState(() => _pending.removeAt(i)),
                onRetry: _retryUploads,
              ),
              const SizedBox(height: 12),
            ],
            // Input row
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(
                  child: MentionTextField(
                    controller: _controller,
                    maxLines: null,
                    minLines: 1,
                    maxLength: 500,
                    onMentionsChanged: (mentions) {
                      _mentions = List<MentionOccurrence>.of(mentions);
                    },
                    decoration: AppTheme.composerDecoration(
                      scheme,
                      hintText:
                          widget.hintText ??
                          context.l10n.discussionComposerHint,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                // Canonical action row: ONE `+` entry for all attach flows
                // (foto/video + seller commerce menu). The two old right-side
                // icons cramped the pill — the sheet keeps both capabilities.
                ComposerAddButton(onPressed: _showAttachSheet),
                const SizedBox(width: 8),
                // Send always visible; disabled until the composer can submit.
                ComposerSendButton(
                  key: const ValueKey('comment-send-button'),
                  loading: _isSubmitting,
                  onPressed: (_canSubmit() && !_isSubmitting)
                      ? _handleSubmit
                      : null,
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  bool _canSubmit() =>
      _controller.text.trim().isNotEmpty ||
      _selectedResource != null ||
      _pending.isNotEmpty;

  Future<void> _handleSubmit() async {
    if (!_canSubmit() || _isSubmitting) return;
    final body = _controller.text.trim();
    final resource = _selectedResource;
    // SUBMISSION SNAPSHOT: capture the pending media before the upload await so
    // adding/removing attachments mid-flight cannot change the media that is
    // actually sent with the comment. Occurrences are snapshotted for the same
    // reason.
    final pending = List.of(_pending);
    final mentions = List<MentionOccurrence>.of(_mentions);
    setState(() => _isSubmitting = true);
    try {
      // Upload-at-Send (canonical): picking never uploads, so an abandoned
      // comment costs nothing. A failure stops BEFORE submit and keeps the
      // composer intact — the next Send resumes from the file that failed
      // instead of re-uploading the ones that already succeeded.
      final uploaded = await MediaUploadOrchestrator.uploadPending(
        context: context,
        config: MediaUploadConfig.forComment,
        items: pending,
        onChanged: () {
          if (mounted) setState(() {});
        },
      );
      // Nothing was sent: the strip still shows exactly which file failed, and
      // retrying re-runs ONLY that file.
      if (!uploaded) return;
      final mediaUrls = pending.map((e) => e.url!).toList();
      final success = widget.onSubmitWithMedia != null
          ? await widget.onSubmitWithMedia!(body, resource, mediaUrls, mentions)
          : await widget.onSubmit(body, resource, mentions);
      if (success && mounted) {
        _controller.clear();
        setState(() {
          _selectedResource = null;
          _selection = null;
          _pending.clear();
          _mentions = const [];
        });
      }
    } finally {
      if (mounted) setState(() => _isSubmitting = false);
    }
  }

  /// Re-runs the uploads the strip marks as failed. Only those files go again —
  /// anything already holding a URL is skipped by the loop.
  Future<void> _retryUploads() async {
    if (_pending.isEmpty) return;
    await MediaUploadOrchestrator.uploadPending(
      context: context,
      config: MediaUploadConfig.forComment,
      items: _pending,
      onChanged: () {
        if (mounted) setState(() {});
      },
    );
  }

  /// The canonical attachment sheet — no local copy. Entries: Galeri (foto &
  /// video, ONE system picker), Kamera, plus `Lampirkan Produk`, which is
  /// a SELLER-only capability (a non-seller must never see it). Picking only
  /// parks local files in the composer; upload happens at Send.
  void _showAttachSheet() {
    final config = MediaUploadConfig.forComment;
    final current = MediaUploadOrchestrator.countsOfFiles(
      _pending.map((e) => e.file),
    );
    if (config.remainingTotalFor(current) <= 0) {
      AppSnackBar.showError(
        context,
        context.l10n.commentMaxMedia(config.maxTotal),
      );
      return;
    }
    MediaUploadOrchestrator.showAttachSheet(
      context: context,
      config: config,
      current: current,
      extraActions: widget.isSeller
          ? [
              MediaSheetAction(
                icon: Icons.storefront,
                label: context.l10n.chatAttachProduct,
                subtitle: context.l10n.chatAttachProductSubtitle,
                onTap: _showCommercePicker,
              ),
            ]
          : const [],
      onPicked: (files) async {
        if (!mounted) return;
        setState(() => _pending.addAll(files.map(MediaPendingItem.new)));
      },
    );
  }

  void _showCommercePicker() async {
    final result = await CommerceResourcePicker.show(
      context,
      sellerId: widget.sellerId,
      selectedResourceId: _selectedResource?.resourceId,
      onCreateNewForSale: () async {
        Navigator.of(context).pop(); // close picker
        // Use GoRouter for canonical navigation. pushNamed takes a route NAME,
        // not a path — the canonical name is RouteNames.createForSale.
        final result = await context.pushNamed(RouteNames.createForSale);
        if (!mounted) return;
        if (result is ForSale) {
          // Create For Sale route returned a ForSale — set as selected resource
          setState(() {
            _selectedResource = ResourceIdentity(
              resourceType: ResourceType.forSale,
              resourceId: result.forSaleId,
            );
            _selection = CommerceResourceSelection(
              resource: _selectedResource!,
              title: result.title,
              price: result.price.toInt(),
              imageUrl: result.media.previewImageUrl,
            );
          });
        }
      },
    );
    if (result != null && mounted) {
      setState(() {
        _selectedResource = result.resource;
        _selection = result;
      });
    }
  }
}

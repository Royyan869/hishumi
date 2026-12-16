import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_resource_projection_card.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import '../../domain/entities/share_target.dart';
import '../providers/share_projection_providers.dart';

/// CANONICAL share-composer preview.
///
/// The composer shows the SAME [PostResourceProjectionCard] the Feed
/// renders after publication, fed by the SAME backend projection authority
/// (`GET /api/v1/resource-projections/:type/:id`). There is no second card and
/// no preview composed from [ShareTarget] metadata: title/image/description on
/// the target are transport hints for native/external share, never a display
/// authority.
///
/// STATE CONTRACT:
///   - loading  → fixed-height placeholder (no layout jump).
///   - data     → the canonical card, LIVE or TOMBSTONE. A TOMBSTONE is a
///                legitimate result: it renders the canonical unavailable card
///                and MUST NOT block publication.
///   - error    → a retryable failure state. A fetch failure is NEVER
///                disguised as a tombstone and never silently replaced by a
///                locally-built preview.
class ShareProjectionPreview extends ConsumerWidget {
  final ShareTarget target;

  const ShareProjectionPreview({super.key, required this.target});

  static const Key previewKey = Key('share_projection_preview');
  static const Key loadingKey = Key('share_projection_preview_loading');
  static const Key errorKey = Key('share_projection_preview_error');

  /// Reserved height for the loading/error placeholder. Deliberately COMPACT:
  /// the composer is a sheet with fixed footer actions, so the placeholder
  /// must never push those actions out of the viewport. It reserves enough
  /// space to avoid a jarring jump without inflating the sheet.
  static const double _placeholderHeight = 56;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final projectionAsync = ref.watch(shareProjectionProvider(target));

    return Padding(
      key: previewKey,
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: projectionAsync.when(
        loading: () => const _PreviewLoading(),
        error: (_, _) => _PreviewError(
          onRetry: () => ref.invalidate(shareProjectionProvider(target)),
        ),
        data: (ResourceProjection projection) =>
            PostResourceProjectionCard(resourceProjection: projection),
      ),
    );
  }
}

class _PreviewLoading extends StatelessWidget {
  const _PreviewLoading();

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      key: ShareProjectionPreview.loadingKey,
      height: ShareProjectionPreview._placeholderHeight,
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: scheme.outlineVariant),
      ),
      alignment: Alignment.center,
      child: const SizedBox(
        width: 20,
        height: 20,
        child: CircularProgressIndicator(strokeWidth: 2),
      ),
    );
  }
}

class _PreviewError extends StatelessWidget {
  const _PreviewError({required this.onRetry});

  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Container(
      key: ShareProjectionPreview.errorKey,
      height: ShareProjectionPreview._placeholderHeight,
      decoration: BoxDecoration(
        color: scheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: scheme.outlineVariant),
      ),
      alignment: Alignment.center,
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            Icons.cloud_off_outlined,
            size: AppIconSize.emphasis,
            color: scheme.onSurfaceVariant,
          ),
          const SizedBox(width: AppMetrics.p8),
          Text(
            context.l10n.sharePreviewLoadFailed,
            style: Theme.of(
              context,
            ).textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
          ),
          const SizedBox(width: AppMetrics.p4),
          TextButton(
            onPressed: onRetry,
            child: Text(context.l10n.sellerWizardRetry),
          ),
        ],
      ),
    );
  }
}

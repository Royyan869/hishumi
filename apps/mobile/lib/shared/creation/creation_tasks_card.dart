import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as codes;
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/creation/creation_failure_labels.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';

/// Status card for in-flight / completed / failed creation intents.
///
/// The ONE UI surface that reports Post, ForSale, and Auction creation
/// progress. Reads [creationLifecycleProvider] (root-scope) — independent of
/// any create form. Success copy is shown ONLY after the backend confirmed
/// the entity was created (intent phase succeeded).
///
/// A failed intent is NEVER a permanent banner: every failed task shows both
/// `Coba lagi` (retry under the SAME idempotency key) and an explicit hapus
/// affordance. Hapus removes only the LOCAL task record — it is not a server
/// cancel, and when the failure left the outcome unknown the confirm dialog
/// says so before the record is removed.
class CreationTasksCard extends ConsumerWidget {
  const CreationTasksCard({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(creationLifecycleProvider);
    if (state.isEmpty) return const SizedBox.shrink();

    final scheme = Theme.of(context).colorScheme;
    return Container(
      margin: const EdgeInsets.fromLTRB(
        AppMetrics.p12,
        AppMetrics.p8,
        AppMetrics.p12,
        AppMetrics.p0,
      ),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: scheme.outlineVariant, width: 1),
      ),
      child: Column(
        children: [
          for (final intent in state.intents)
            _CreationTaskTile(key: ValueKey(intent.id), intent: intent),
        ],
      ),
    );
  }
}

class _CreationTaskTile extends ConsumerWidget {
  const _CreationTaskTile({super.key, required this.intent});

  final CreationIntent intent;

  String _kindLabel(AppLocalizations l10n) => switch (intent.kind) {
    CreationKind.content => l10n.creationTaskKindPost,
    CreationKind.forSale => l10n.creationTaskKindForSale,
    CreationKind.auction => l10n.creationTaskKindAuction,
  };

  /// True when the failure left the server outcome unknown (2xx envelope
  /// without data, lost response): the entity may already exist under this
  /// intent's idempotency key, so dismissing must not claim it was never
  /// saved.
  bool get _outcomeUnknown => intent.errorCode == codes.createOutcomeUnknown;

  String? _failureText(AppLocalizations l10n) {
    final failure = intent.failure;
    return failure == null ? null : creationFailureMessage(l10n, failure);
  }

  String _phaseDescription(AppLocalizations l10n) => switch (intent.phase) {
    CreationPhase.uploading => l10n.creationTaskUploading(
      intent.uploadedCount,
      intent.totalMedia,
    ),
    CreationPhase.creating => l10n.creationTaskCreating,
    CreationPhase.succeeded => l10n.creationTaskSucceeded,
    CreationPhase.failed =>
      _outcomeUnknown
          ? l10n.creationTaskOutcomeUnknown(
              _failureText(l10n) ?? l10n.creationTaskOutcomeUnknownFallback,
            )
          : (_failureText(l10n) ?? l10n.creationTaskFailed),
  };

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = context.l10n;
    final scheme = Theme.of(context).colorScheme;
    final total = intent.totalMedia;
    final uploaded = intent.uploadedCount;
    // Determinate while uploading; indeterminate while the create request
    // itself is in flight (upload bar full, server confirming).
    final progress = switch (intent.phase) {
      CreationPhase.uploading => total == 0 ? 1.0 : uploaded / total,
      CreationPhase.creating => 1.0,
      CreationPhase.succeeded => 1.0,
      CreationPhase.failed => total == 0 ? 0.0 : uploaded / total,
    };

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                switch (intent.phase) {
                  CreationPhase.succeeded => Icons.check_circle,
                  CreationPhase.failed => Icons.error_outline,
                  _ => Icons.cloud_upload_outlined,
                },
                color: switch (intent.phase) {
                  CreationPhase.succeeded => scheme.primary,
                  CreationPhase.failed => scheme.error,
                  _ => scheme.secondary,
                },
                size: AppIconSize.action,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '${_kindLabel(l10n)} — ${intent.description}',
                      style: context.typeRoles.bodyDense.copyWith(
                        fontWeight: FontWeight.w600,
                      ),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    const SizedBox(height: 2),
                    Text(
                      _phaseDescription(l10n),
                      style: context.typeRoles.labelMicro.copyWith(
                        color: intent.phase == CreationPhase.failed
                            ? scheme.error
                            : scheme.onSurfaceVariant,
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  ],
                ),
              ),
              if (intent.phase == CreationPhase.failed && intent.canRetry) ...[
                TextButton(
                  onPressed: () => ref
                      .read(creationLifecycleProvider.notifier)
                      .retry(intent.id),
                  child: Text(l10n.creationTaskRetry),
                ),
              ],
              if (intent.canDismiss)
                GestureDetector(
                  onTap: () => _confirmDismiss(context, ref),
                  child: Icon(
                    Icons.close,
                    color: scheme.error,
                    size: AppIconSize.action,
                    semanticLabel: l10n.creationTaskDismissSemantic,
                  ),
                ),
            ],
          ),
          if (intent.phase == CreationPhase.uploading ||
              (intent.phase == CreationPhase.failed && total > 0)) ...[
            const SizedBox(height: 8),
            Row(
              children: [
                Expanded(
                  child: LinearProgressIndicator(
                    value: progress,
                    backgroundColor: scheme.surfaceContainerHighest,
                    valueColor: AlwaysStoppedAnimation<Color>(
                      intent.phase == CreationPhase.failed
                          ? scheme.error
                          : scheme.secondary,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Text(
                  '${(progress * 100).toInt()}%',
                  style: context.typeRoles.labelMicro.copyWith(
                    fontWeight: FontWeight.w500,
                    color: scheme.onSurface,
                  ),
                ),
              ],
            ),
          ],
          if (intent.phase == CreationPhase.creating) ...[
            const SizedBox(height: 8),
            const LinearProgressIndicator(),
          ],
        ],
      ),
    );
  }

  /// Confirms, then dismisses a failed task through the canonical
  /// [AppDialog.confirm] authority (same grammar as the feed delete-post
  /// flow). Active intents never reach here — the button is only built for
  /// failed tasks, and the manager re-checks [CreationIntent.canDismiss].
  Future<void> _confirmDismiss(BuildContext context, WidgetRef ref) async {
    final l10n = context.l10n;
    final kindLabel = _kindLabel(l10n);
    final kindLower = kindLabel.toLowerCase();
    final confirmed = await AppDialog.confirm(
      context: context,
      title: l10n.creationTaskDismissTitle(kindLabel),
      message: _outcomeUnknown
          ? l10n.creationTaskDismissUnknownBody(kindLower)
          : l10n.creationTaskDismissBody(kindLower),
      confirmLabel: l10n.delete,
      intent: AppDialogIntent.destructive,
    );
    if (!confirmed || !context.mounted) return;
    await ref.read(creationLifecycleProvider.notifier).dismiss(intent.id);
  }
}

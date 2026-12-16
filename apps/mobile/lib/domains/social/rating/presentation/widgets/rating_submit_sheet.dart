import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// CANONICAL rating submit form (buyer → seller, one per order).
///
/// Contract alignment with POST /api/v1/orders/{id}/ratings:
/// - rating_value: required integer 1-5 (submit disabled until a star is picked)
/// - comment: optional free text (no length cap in the backend contract;
///   empty input is sent as null, which the backend normalizes to nil)
///
/// Policy (locked):
/// - Ratings are IMMUTABLE after submission — the form says so up front.
/// - One rating per order: the backend rejects duplicates with 409
///   ALREADY_RATED; the caller surfaces that error and keeps the form open.
/// - Success is declared ONLY after the backend confirms (onSubmit returns
///   true); on any failure the form stays open with loading cleared.
///
/// Presentation idiom follows the refund dialog: submit-side errors are
/// surfaced by the caller via snackbar; this widget owns stars, comment,
/// loading, and double-submit prevention.
class RatingSubmitSheet extends StatefulWidget {
  /// Called on submit with the validated (1-5) star value and the trimmed
  /// optional comment (null when empty). Resolves true only on backend
  /// success — the sheet closes itself in that case.
  final Future<bool> Function(int ratingValue, String? comment) onSubmit;

  const RatingSubmitSheet({super.key, required this.onSubmit});

  @override
  State<RatingSubmitSheet> createState() => _RatingSubmitSheetState();

  /// Shows the sheet as a modal bottom sheet. Returns true when the rating
  /// was submitted successfully (sheet closed itself); false when submission
  /// failed (sheet stays open) or the sheet was dismissed.
  static Future<bool> show({
    required BuildContext context,
    required Future<bool> Function(int ratingValue, String? comment) onSubmit,
  }) async {
    final result = await AppBottomSheetBase.show<bool>(
      context: context,
      title: context.l10n.orderActionRateSeller,
      content: RatingSubmitSheet(onSubmit: onSubmit),
    );
    return result ?? false;
  }
}

class _RatingSubmitSheetState extends State<RatingSubmitSheet> {
  int _stars = 0;
  bool _isSubmitting = false;
  final _commentController = TextEditingController();

  @override
  void dispose() {
    _commentController.dispose();
    super.dispose();
  }

  bool get _canSubmit => _stars >= 1 && _stars <= 5 && !_isSubmitting;

  Future<void> _handleSubmit() async {
    if (!_canSubmit) return;

    setState(() => _isSubmitting = true);

    final comment = _commentController.text.trim();
    final success = await widget.onSubmit(
      _stars,
      comment.isEmpty ? null : comment,
    );

    if (!mounted) return;
    if (success) {
      // Backend confirmed — close the form. The caller refreshes the order
      // decision (rate action disappears) and affected rating providers.
      Navigator.of(context).pop(true);
      return;
    }
    // Failure: loading cleared, form stays open for retry. The caller has
    // already surfaced the error (snackbar).
    setState(() => _isSubmitting = false);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colorScheme = theme.colorScheme;

    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          context.l10n.ratingQuestion,
          style: context.typeRoles.bodyDense.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: AppMetrics.p16),

        // Star picker (1-5, required)
        Semantics(
          label: context.l10n.ratingStarsSemantics,
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: List.generate(5, (index) {
              final starValue = index + 1;
              final selected = starValue <= _stars;
              return IconButton(
                onPressed: _isSubmitting
                    ? null
                    : () => setState(() => _stars = starValue),
                icon: Icon(
                  selected ? Icons.star : Icons.star_border,
                  color: AppColors.koiGold,
                  // emphasis (32), not display (48): five IconButtons
                  // (icon + 8dp padding per side) must fit a 360dp
                  // screen inside the sheet's p24 gutters — 48dp stars
                  // measured 320dp against 312dp available.
                  size: AppIconSize.emphasis,
                ),
                tooltip: context.l10n.ratingStarTooltip(starValue),
              );
            }),
          ),
        ),
        const SizedBox(height: AppMetrics.p8),

        // Optional comment (backend contract has no length cap — do not
        // invent one here; the endpoint accepts free text as-is)
        AppTextField(
          controller: _commentController,
          labelText: context.l10n.reportTargetComment,
          hintText: context.l10n.ratingCommentHint,
          enabled: !_isSubmitting,
          maxLines: 3,
        ),
        const SizedBox(height: AppMetrics.p8),
        Text(
          context.l10n.ratingPermanentNote,
          style: context.typeRoles.labelMicro.copyWith(
            color: colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: AppMetrics.p16),

        ElevatedButton(
          onPressed: _canSubmit ? _handleSubmit : null,
          child: _isSubmitting
              ? const SizedBox(
                  height: 20,
                  width: 20,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : Text(context.l10n.ratingSubmit),
        ),
      ],
    );
  }
}

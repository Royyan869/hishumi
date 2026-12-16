part of '../screens/checkout_screen_impl.dart';

/// Notes Section
///
/// Notes travel to POST /orders (an order-creation input). They are NOT part of
/// the pricing contract, so editing them must not invalidate the applied
/// backend pricing preview.
class _NotesSection extends StatelessWidget {
  final TextEditingController notesController;

  const _NotesSection({required this.notesController});

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    return Container(
      key: const Key('checkout-notes-section'),
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.checkoutNotesLabel,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 12),
          AppTextField(
            controller: notesController,
            hintText: context.l10n.checkoutNotesHint,
            maxLines: 3,
          ),
        ],
      ),
    );
  }
}

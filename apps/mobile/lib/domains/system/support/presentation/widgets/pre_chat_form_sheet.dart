library;

/// Pre-Chat Form Sheet Widget (Refactored)
/// UI-only widget for collecting support ticket information
/// Presentation layer - delegates business logic to providers

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/src/router/route_paths.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_field_label.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/shared/widgets/bottom_action_bar.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';
import '../labels/support_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/domains/system/support/domain/domain.dart';
import 'package:hishumi/domains/system/support/presentation/providers/support_providers.dart';
import 'package:hishumi/domains/system/support/presentation/utils/support_category_label.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

// ============================================
// WIDGET
// ============================================

/// Pre-Chat Form Sheet
/// Shown before user starts support chat
/// Collects: category, description, priority, linked order
class PreChatFormSheetRefactored extends ConsumerStatefulWidget {
  final String userId;
  final String userName;
  final String? userAvatar;
  final String? linkedOrderId;
  final VoidCallback? onChatCreated;

  const PreChatFormSheetRefactored({
    super.key,
    required this.userId,
    required this.userName,
    this.userAvatar,
    this.linkedOrderId,
    this.onChatCreated,
  });

  @override
  ConsumerState<PreChatFormSheetRefactored> createState() =>
      _PreChatFormSheetRefactoredState();
}

class _PreChatFormSheetRefactoredState
    extends ConsumerState<PreChatFormSheetRefactored> {
  final _formKey = GlobalKey<FormState>();
  final _descriptionController = TextEditingController();

  SupportCategory? _selectedCategory;
  SupportPriority _selectedPriority = SupportPriority.medium;
  String? _linkedOrderId;
  bool _isLoading = false;

  @override
  void initState() {
    super.initState();
    _linkedOrderId = widget.linkedOrderId;
  }

  /// PHASE 3 HARDENING: Auto-priority mapping based on category
  /// Maps categories to appropriate priority levels
  SupportPriority _getPriorityForCategory(SupportCategory category) {
    return switch (category) {
      // Money-at-risk categories are high priority.
      SupportCategory.paymentIssue => SupportPriority.high,
      SupportCategory.refundRequest => SupportPriority.high,
      SupportCategory.dispute => SupportPriority.high,
      // Order and shipping issues affect fulfilment.
      SupportCategory.orderIssue => SupportPriority.medium,
      SupportCategory.shippingIssue => SupportPriority.medium,
      SupportCategory.accountIssue => SupportPriority.medium,
      // Product, technical and general inquiries are lower priority.
      SupportCategory.productIssue => SupportPriority.low,
      SupportCategory.technicalIssue => SupportPriority.low,
      SupportCategory.other => SupportPriority.low,
    };
  }

  /// Update priority when category changes
  void _onCategorySelected(SupportCategory? category) {
    setState(() {
      _selectedCategory = category;
      if (category != null) {
        _selectedPriority = _getPriorityForCategory(category);
      }
    });
  }

  @override
  void dispose() {
    _descriptionController.dispose();
    super.dispose();
  }

  Future<void> _submitForm() async {
    final l10n = context.l10n;
    if (_selectedCategory == null) return;

    setState(() => _isLoading = true);

    try {
      final repository = ref.read(supportRepositoryProvider);

      final result = await repository.createTicket(
        userId: widget.userId,
        userName: widget.userName,
        userAvatar: widget.userAvatar,
        category: _selectedCategory!,
        priority: _selectedPriority,
        description: _descriptionController.text.trim().isEmpty
            ? null
            : _descriptionController.text.trim(),
        linkedOrderId: _linkedOrderId,
      );

      if (!mounted) return;

      if (result.isSuccess) {
        final ticketId = result.data!;

        // Close bottom sheet
        Navigator.pop(context);

        // Callback
        widget.onChatCreated?.call();

        // Navigate to ticket thread screen (email-like, not chat)
        context.push(RoutePaths.supportTicketThreadPath(ticketId));

        // Show success message
        AppSnackBar.showSuccess(
          context,
          l10n.supportTicketCreateSuccess,
          duration: const Duration(seconds: 3),
        );
      } else {
        setState(() => _isLoading = false);

        AppSnackBar.showError(
          context,
          supportFailureMessage(l10n, result.error) ??
              apiFailureMessage(l10n, result.error) ??
              result.error ??
              l10n.supportTicketCreateFailed,
          duration: const Duration(seconds: 4),
        );
      }
    } catch (e) {
      if (!mounted) return;

      setState(() => _isLoading = false);

      AppSnackBar.showError(
        context,
        l10n.supportOpenChatFailed,
        duration: const Duration(seconds: 4),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);

    // Fixed-footer sheet (same pattern as AddressFormDialog): the body bound
    // is the sheet's LIVE content allocation — the form scrolls inside it
    // while the CTA footer stays pinned. The base owns the keyboard lift +
    // system spacer, so the embedded bar reserves neither again
    // (BOTTOMSHEET-03).
    return ConstrainedBox(
      constraints: BoxConstraints(
        maxHeight: AppBottomSheetBase.contentAllocationOf(context),
      ),
      child: Column(
        children: [
          Expanded(
            child: Form(
              key: _formKey,
              child: ListView(
                // Design spacing only: the base lift owns the keyboard inset,
                // so no `+ viewInsets.bottom` tail here (second reservation).
                // EDGE-TO-EDGE BODY: the fixed footer owns its own p16, so
                // the base is zero-padded and this body owns the one
                // horizontal gutter plus its top spacing.
                padding: const EdgeInsets.fromLTRB(
                  AppMetrics.p16,
                  AppMetrics.p16,
                  AppMetrics.p16,
                  AppMetrics.p0,
                ),
                children: [
                  Text(
                    context.l10n.supportPreChatIntro,
                    style: theme.textTheme.bodyMedium?.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 24),

                  // Category Selection
                  AppFieldLabel(
                    text: context.l10n.supportFormCategoryLabel,
                    isRequired: true,
                  ),
                  const SizedBox(height: 12),
                  _buildCategorySelection(),
                  const SizedBox(height: 24),

                  // Description (optional)
                  AppTextField(
                    controller: _descriptionController,
                    labelText: context.l10n.supportDescriptionLabel,
                    hintText: context.l10n.supportDescriptionHint,
                    maxLines: 3,
                    maxLength: 500,
                  ),
                  const SizedBox(height: 24),

                  // Linked Order (if any)
                  if (_linkedOrderId != null) ...[
                    Container(
                      padding: const EdgeInsets.all(AppMetrics.p12),
                      decoration: BoxDecoration(
                        color: Theme.of(
                          context,
                        ).colorScheme.secondary.withValues(alpha: 0.08),
                        borderRadius: BorderRadius.circular(AppShape.r12),
                        border: Border.all(
                          color: Theme.of(
                            context,
                          ).colorScheme.secondary.withValues(alpha: 0.35),
                        ),
                      ),
                      child: Row(
                        children: [
                          Icon(
                            Icons.link,
                            color: Theme.of(context).colorScheme.secondary,
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              context.l10n.supportLinkedOrder(
                                _linkedOrderId!.substring(0, 8),
                              ),
                              style: TextStyle(
                                color: Theme.of(context).colorScheme.secondary,
                                fontWeight: FontWeight.w500,
                              ),
                            ),
                          ),
                          IconButton(
                            icon: Icon(
                              Icons.close,
                              size: AppIconSize.action,
                              semanticLabel: context.l10n.close,
                            ),
                            onPressed: () {
                              setState(() => _linkedOrderId = null);
                            },
                            color: Theme.of(context).colorScheme.secondary,
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 24),
                  ],
                ],
              ),
            ),
          ),

          // Fixed footer: Cancel stays a secondary dismissal (same gate as
          // before — blocked while submitting), Create Ticket the primary
          // completion gated on category selection + submit lock.
          BottomActionBar(
            embeddedInLiftedSheet: true,
            secondary: BottomBarAction(
              label: context.l10n.chatDialogCancel,
              onPressed: _isLoading ? null : () => Navigator.pop(context),
            ),
            primary: BottomBarAction(
              label: context.l10n.supportCreateTicketAction,
              onPressed: (_isLoading || _selectedCategory == null)
                  ? null
                  : _submitForm,
              isLoading: _isLoading,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildCategorySelection() {
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: SupportCategory.values.map((category) {
        final config = CategoryConfig.get(category);
        final isSelected = _selectedCategory == category;

        return ChoiceChip(
          label: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(config.icon),
              const SizedBox(width: 6),
              Text(category.label(context.l10n)),
            ],
          ),
          selected: isSelected,
          onSelected: (selected) {
            // PHASE 3 HARDENING: Use priority mapping when category changes
            _onCategorySelected(selected ? category : null);
          },
          selectedColor: Color(config.colorValue).withValues(alpha: 0.2),
          backgroundColor: Theme.of(context).colorScheme.surfaceContainer,
          labelStyle: TextStyle(
            color: isSelected
                ? Color(config.colorValue)
                : Theme.of(context).textTheme.bodyMedium?.color,
            fontWeight: isSelected ? FontWeight.bold : FontWeight.normal,
          ),
          side: BorderSide(
            color: isSelected ? Color(config.colorValue) : Colors.transparent,
            width: 2,
          ),
        );
      }).toList(),
    );
  }
}

// ============================================
// HELPER FUNCTIONS
// ============================================

/// Helper to show the pre-chat form sheet
void showPreChatFormRefactored(
  BuildContext context, {
  required String userId,
  required String userName,
  String? userAvatar,
  String? linkedOrderId,
  VoidCallback? onChatCreated,
}) {
  AppBottomSheetBase.show<void>(
    context: context,
    title: context.l10n.supportCreateTicketTitle,
    // EDGE-TO-EDGE BODY: the embedded footer owns the horizontal gutter; the
    // body supplies its own top/vertical spacing so a short lifted viewport
    // never spends a second vertical wrap on the pinned footer.
    padding: EdgeInsets.zero,
    content: PreChatFormSheetRefactored(
      userId: userId,
      userName: userName,
      userAvatar: userAvatar,
      linkedOrderId: linkedOrderId,
      onChatCreated: onChatCreated,
    ),
  );
}

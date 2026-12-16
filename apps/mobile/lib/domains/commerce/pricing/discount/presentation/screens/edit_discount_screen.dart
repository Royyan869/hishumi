import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/shared.dart'
    show authenticatedUserProvider, BottomActionBar, BottomBarAction;
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/discount_usecase_providers.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/validate_discount_update_use_case.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/utils/discount_validation_labels.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/basic_info_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/discount_type_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/applies_to_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/validity_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/limits_section.dart';

/// Screen untuk edit discount dengan business rules validation
///
/// CANONICAL MODEL (DISCOUNT-003): Expiry-only validity, surface-type only.
/// No specific-item targeting.
class EditDiscountScreen extends ConsumerStatefulWidget {
  final Discount discount;

  const EditDiscountScreen({super.key, required this.discount});

  @override
  ConsumerState<EditDiscountScreen> createState() => _EditDiscountScreenState();
}

class _EditDiscountScreenState extends ConsumerState<EditDiscountScreen> {
  final _formKey = GlobalKey<FormState>();

  // Basic info
  late String _code;
  late String _description;

  // Type & value
  late DiscountType _type;
  late double _value;

  // Minimum purchase
  late double _minPurchase;

  // Applicability (surface type only)
  late DiscountAppliesTo _appliesTo;

  // Validity (expiry-only)
  late DateTime _validUntil;

  // Limits
  late int? _totalUsageLimit;

  // State
  bool _isLoading = false;
  bool _hasUnsavedChanges = false;

  /// Check if discount has been used
  bool get _isUsed => widget.discount.currentUsageCount > 0;

  /// Original discount for validation
  Discount get _original => widget.discount;

  @override
  void initState() {
    super.initState();
    _initializeFields();
  }

  void _initializeFields() {
    _code = _original.code;
    _description = _original.description;
    _type = _original.type;
    _value = _original.value;
    _minPurchase = _original.minPurchase;
    _appliesTo = _original.appliesTo;
    _validUntil = _original.validUntil;
    _totalUsageLimit = _original.totalUsageLimit;
  }

  void _markChanged() {
    if (!_hasUnsavedChanges) {
      setState(() => _hasUnsavedChanges = true);
    }
  }

  bool _validateForm() {
    if (!_formKey.currentState!.validate()) {
      return false;
    }

    // Use usecase for validation
    final validateDiscountUpdate = ref.read(
      validateDiscountUpdateUseCaseProvider,
    );
    final validationResult = validateDiscountUpdate(
      description: _description,
      validUntil: _validUntil,
      totalUsageLimit: _totalUsageLimit,
      originalDiscount: _original,
    );

    if (validationResult.isError) {
      final failure =
          discountUpdateFailureFromCode(validationResult.errorCode) ??
          DiscountUpdateFailure.unknown;
      AppSnackBar.showWarning(
        context,
        discountUpdateFailureMessage(context.l10n, failure),
      );
      return false;
    }

    return true;
  }

  Future<void> _submit() async {
    if (!_validateForm()) return;

    final l10n = context.l10n;
    final currentUser = ref.read(authenticatedUserProvider);
    if (currentUser == null) {
      AppSnackBar.showError(context, l10n.discountUserNotFound);
      return;
    }

    setState(() => _isLoading = true);

    try {
      // Create updated discount entity.
      //
      // The code is IMMUTABLE and its field is disabled in edit mode: send the
      // stored value verbatim. Never re-case it — the backend freezes the exact
      // stored code, so an uppercase transform would be a silent rename (and a
      // false "immutable field" rejection once the discount has been used).
      final updatedDiscount = Discount(
        id: _original.id,
        code: _code,
        description: _description.trim(),
        type: _type,
        value: _value,
        minPurchase: _minPurchase,
        totalUsageLimit: _totalUsageLimit,
        appliesTo: _appliesTo,
        sellerId: _original.sellerId,
        validUntil: _validUntil,
        // Status is not an edit-form attribute. This screen never sends
        // is_active; activation/deactivation is an explicit action on the
        // seller list, so the backend preserves the stored status.
        isActive: _original.isActive,
        currentUsageCount: _original.currentUsageCount,
        createdAt: _original.createdAt,
        createdBy: _original.createdBy,
      );

      // Call update use case
      final updateUseCase = ref.read(updateDiscountUseCaseProvider);
      final result = await updateUseCase(updatedDiscount, includeStatus: false);

      if (!mounted) return;

      result.fold(
        (_) {
          AppSnackBar.showError(context, l10n.discountGenericError);
        },
        (discount) {
          ref.invalidate(sellerDiscountsProvider(currentUser.id));

          AppSnackBar.showSuccess(context, l10n.discountUpdateSuccess);
          Navigator.of(context).pop(true);
        },
      );
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(context, l10n.discountGenericError);
      }
    } finally {
      if (mounted) {
        setState(() => _isLoading = false);
      }
    }
  }

  void _showDiscardDialog() {
    final l10n = context.l10n;
    AppDialog.confirm(
      context: context,
      title: l10n.discountDiscardTitle,
      message: l10n.discountDiscardBody,
      confirmLabel: l10n.discountDiscardAction,
      cancelLabel: l10n.cancel,
      intent: AppDialogIntent.destructive,
    ).then((discard) {
      if (!discard || !mounted) return;
      Navigator.of(context).pop();
    });
  }

  Widget _buildUsedDiscountBanner() {
    if (!_isUsed) return const SizedBox.shrink();
    final l10n = context.l10n;

    return Container(
      margin: const EdgeInsets.only(bottom: core.AppMetrics.p12),
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: context.statusColors.warning.withValues(alpha: 0.1),
        border: Border.all(color: context.statusColors.warning),
        borderRadius: BorderRadius.circular(core.AppShape.r12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.info_outline,
                color: context.statusColors.warning,
                size: AppIconSize.action,
              ),
              const SizedBox(width: 8),
              Text(
                l10n.discountUsedBannerTitle,
                style: TextStyle(
                  fontWeight: FontWeight.bold,
                  color: context.statusColors.warning,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            l10n.discountUsedBannerBody(_original.currentUsageCount),
            style: context.typeRoles.bodyDense.copyWith(
              color: context.statusColors.warning,
            ),
          ),
          const SizedBox(height: 12),
          Text(
            l10n.discountUsedBannerWhatChanges,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.w600,
              color: context.statusColors.warning,
            ),
          ),
          const SizedBox(height: 4),
          ...[
            l10n.discountUsedBannerRuleDescription,
            l10n.discountUsedBannerRuleExtend,
            l10n.discountUsedBannerRuleAddLimit,
          ].map(
            (text) => Padding(
              padding: const EdgeInsets.only(
                left: core.AppMetrics.p8,
                top: core.AppMetrics.p4,
              ),
              child: Text(
                text,
                style: context.typeRoles.bodyDense.copyWith(
                  color: context.statusColors.warning,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, result) {
        if (didPop) return;
        if (_hasUnsavedChanges) {
          _showDiscardDialog();
        } else {
          Navigator.of(context).pop();
        }
      },
      child: Scaffold(
        backgroundColor: Theme.of(context).colorScheme.surface,
        appBar: AppBar(
          title: Text(l10n.discountEditTitle),
          leading: IconButton(
            icon: Icon(Icons.close, semanticLabel: l10n.close),
            onPressed: () {
              if (_hasUnsavedChanges) {
                _showDiscardDialog();
              } else {
                Navigator.of(context).pop();
              }
            },
          ),
        ),
        body: Form(
          key: _formKey,
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(core.AppMetrics.p12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Info banner for used discounts
                _buildUsedDiscountBanner(),

                // Basic Info Section
                BasicInfoSection(
                  code: _code,
                  description: _description,
                  isEditMode: true,
                  onCodeChanged: (value) {
                    if (!_isUsed) {
                      setState(() {
                        _code = value;
                        _markChanged();
                      });
                    }
                  },
                  onDescriptionChanged: (value) {
                    setState(() {
                      _description = value;
                      _markChanged();
                    });
                  },
                ),
                const SizedBox(height: 12),

                // Type & Value Section
                IgnorePointer(
                  ignoring: _isUsed,
                  child: Opacity(
                    opacity: _isUsed ? 0.5 : 1.0,
                    child: DiscountTypeSection(
                      type: _type,
                      value: _value,
                      onTypeChanged: (value) {
                        setState(() {
                          _type = value;
                          _markChanged();
                        });
                      },
                      onValueChanged: (value) {
                        setState(() {
                          _value = value;
                          _markChanged();
                        });
                      },
                    ),
                  ),
                ),
                const SizedBox(height: 12),

                // Scope Section (dropdown only — no UUID inputs)
                IgnorePointer(
                  ignoring: _isUsed,
                  child: Opacity(
                    opacity: _isUsed ? 0.5 : 1.0,
                    child: AppliesToSection(
                      appliesTo: _appliesTo,
                      onAppliesToChanged: (value) {
                        setState(() {
                          _appliesTo = value;
                          _markChanged();
                        });
                      },
                    ),
                  ),
                ),
                const SizedBox(height: 12),

                // Validity Period Section (expiry-only)
                ValiditySection(
                  validUntil: _validUntil,
                  onValidUntilChanged: (value) {
                    setState(() {
                      _validUntil = value;
                      _markChanged();
                    });
                  },
                ),
                const SizedBox(height: 12),

                // Limits Section (minPurchase + totalUsageLimit). Status is
                // never edited here; the seller list owns explicit activation.
                LimitsSection(
                  totalUsageLimit: _totalUsageLimit,
                  minPurchase: _minPurchase,
                  // min_purchase is frozen once the discount has usage.
                  minPurchaseLocked: _isUsed,
                  onTotalUsageLimitChanged: (value) {
                    setState(() {
                      _totalUsageLimit = value;
                      _markChanged();
                    });
                  },
                  onMinPurchaseChanged: (value) {
                    setState(() {
                      _minPurchase = value;
                      _markChanged();
                    });
                  },
                ),
              ],
            ),
          ),
        ),
        bottomNavigationBar: BottomActionBar(
          primary: BottomBarAction(
            label: l10n.discountSaveChanges,
            onPressed: _isLoading ? null : _submit,
            isLoading: _isLoading,
          ),
        ),
      ),
    );
  }
}

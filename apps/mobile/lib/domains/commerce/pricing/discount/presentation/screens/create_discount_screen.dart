import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/shared.dart'
    show authenticatedUserProvider, BottomActionBar, BottomBarAction;
import 'package:hishumi/domains/commerce/pricing/discount/domain/discount_code_contract.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_entity.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/create_discount_use_case.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/utils/discount_create_failure_labels.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/basic_info_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/discount_type_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/applies_to_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/validity_section.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/create_discount_form/limits_section.dart';

/// Screen untuk membuat discount
///
/// CANONICAL MODEL (DISCOUNT-003): code, description, type, value,
/// minPurchase, applies_to (for_sale/auction/both), validUntil, totalUsageLimit.
/// No specific-item targeting.
class CreateDiscountScreen extends ConsumerStatefulWidget {
  const CreateDiscountScreen({super.key});

  @override
  ConsumerState<CreateDiscountScreen> createState() =>
      _CreateDiscountScreenState();
}

class _CreateDiscountScreenState extends ConsumerState<CreateDiscountScreen> {
  final _formKey = GlobalKey<FormState>();

  // Basic info
  String _code = '';
  String _description = '';

  // Type & value
  DiscountType _type = DiscountType.percentage;
  double _value = 0;

  // Applicability (surface type only)
  DiscountAppliesTo _appliesTo = DiscountAppliesTo.forSale;

  // Minimum purchase
  double _minPurchase = 0.0;

  // Validity (expiry-only)
  DateTime _validUntil = DateTime.now().add(const Duration(days: 30));

  // Limits
  int? _totalUsageLimit;

  // State
  bool _isLoading = false;
  bool _hasUnsavedChanges = false;

  bool get _isFormValid =>
      isValidDiscountCode(_code) &&
      _value > 0 &&
      (_type != DiscountType.percentage || _value <= 100) &&
      _validUntil.isAfter(DateTime.now()) &&
      _minPurchase >= 0 &&
      (_totalUsageLimit == null || _totalUsageLimit! >= 0);

  void _markChanged() {
    if (!_hasUnsavedChanges) {
      setState(() => _hasUnsavedChanges = true);
    }
  }

  bool _validateForm() {
    // Field-level validation is inline; the code field uses the shared
    // discount-code contract helper (the same one the readiness gate uses).
    return _formKey.currentState!.validate();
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
      final useCase = ref.read(createDiscountUseCaseProvider);

      final params = CreateDiscountParams(
        code: normalizeDiscountCode(_code),
        description: _description.trim(),
        type: _type,
        value: _value,
        minPurchase: _minPurchase,
        totalUsageLimit: _totalUsageLimit,
        appliesTo: _appliesTo,
        sellerId: currentUser.id,
        validUntil: _validUntil,
        createdBy: currentUser.id,
      );

      final result = await useCase(params);

      if (!mounted) return;

      result.fold(
        (_) {
          final failure =
              createDiscountFailureFromCode(result.errorCode) ??
              CreateDiscountFailure.unexpected;
          AppSnackBar.showError(
            context,
            createDiscountFailureMessage(l10n, failure),
          );
        },
        (discount) {
          ref.invalidate(sellerDiscountsProvider(currentUser.id));

          AppSnackBar.showSuccess(context, l10n.discountCreateSuccess);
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
          title: Text(l10n.discountCreateTitle),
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
                // Basic Info Section
                BasicInfoSection(
                  code: _code,
                  description: _description,
                  isEditMode: false,
                  onCodeChanged: (value) {
                    setState(() {
                      _code = value;
                      _markChanged();
                    });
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
                DiscountTypeSection(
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
                const SizedBox(height: 12),

                // Scope Section (dropdown only — no UUID inputs)
                AppliesToSection(
                  appliesTo: _appliesTo,
                  onAppliesToChanged: (value) {
                    setState(() {
                      _appliesTo = value;
                      _markChanged();
                    });
                  },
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

                // Limits Section (minPurchase + totalUsageLimit). Status is not
                // an edit-form attribute; the list owns explicit activation.
                LimitsSection(
                  totalUsageLimit: _totalUsageLimit,
                  minPurchase: _minPurchase,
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
            label: l10n.discountCreateAction,
            onPressed: _isLoading || !_isFormValid ? null : _submit,
            isLoading: _isLoading,
          ),
        ),
      ),
    );
  }
}

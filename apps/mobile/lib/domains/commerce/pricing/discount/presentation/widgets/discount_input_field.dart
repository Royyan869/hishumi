import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/discount_code_contract.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_validation_result.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/use_cases/validate_discount_use_case.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/providers/discount_provider.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/utils/discount_validation_labels.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

DiscountValidationFailure _contractFailure(DiscountCodeError error) {
  return switch (error) {
    DiscountCodeError.required => DiscountValidationFailure.codeRequired,
    DiscountCodeError.invalidCharacters =>
      DiscountValidationFailure.codeInvalidCharacters,
    DiscountCodeError.tooShort => DiscountValidationFailure.codeTooShort,
    DiscountCodeError.tooLong => DiscountValidationFailure.codeTooLong,
  };
}

/// Widget untuk input kode promo di checkout.
///
/// The field owns only input + validation state. Success rendering belongs to
/// the checkout promo section so there is exactly ONE success surface.
class DiscountInputField extends ConsumerStatefulWidget {
  final String sourceType;
  final String sourceId;
  final int quantity;

  /// Called with the new result on success/failure, and with `null` whenever the
  /// previously applied discount must be cleared (new request, quantity change,
  /// local contract violation, or system failure).
  final ValueChanged<DiscountValidationResult?>? onValidationChanged;

  const DiscountInputField({
    super.key,
    required this.sourceType,
    required this.sourceId,
    required this.quantity,
    this.onValidationChanged,
  });

  @override
  ConsumerState<DiscountInputField> createState() => _DiscountInputFieldState();
}

class _DiscountInputFieldState extends ConsumerState<DiscountInputField> {
  final TextEditingController _controller = TextEditingController();
  bool _isValidating = false;
  DiscountValidationResult? _validationResult;
  int _requestId = 0;

  @override
  void didUpdateWidget(covariant DiscountInputField oldWidget) {
    super.didUpdateWidget(oldWidget);
    final contextChanged =
        oldWidget.sourceType != widget.sourceType ||
        oldWidget.sourceId != widget.sourceId ||
        oldWidget.quantity != widget.quantity;
    if (!contextChanged || _controller.text.trim().isEmpty) return;
    // The applied quote belongs to the old quantity/context. Clear it now and
    // revalidate against the current authoritative product subtotal.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _validateDiscount();
    });
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _validateDiscount() async {
    final requestId = ++_requestId;
    if (_controller.text.trim().isEmpty) {
      setState(() => _validationResult = null);
      widget.onValidationChanged?.call(null);
      return;
    }

    // Reject a contract violation locally with the same rule the backend
    // enforces; never send an invalid code to the lookup endpoint.
    final contractError = discountCodeError(_controller.text);
    if (contractError != null) {
      final result = DiscountValidationResult.error(
        _contractFailure(contractError),
        code: contractError.name,
      );
      setState(() => _validationResult = result);
      widget.onValidationChanged?.call(null);
      return;
    }

    final code = normalizeDiscountCode(_controller.text);
    setState(() {
      _isValidating = true;
      _validationResult = null;
    });
    // A new request invalidates the old applied quote immediately.
    widget.onValidationChanged?.call(null);

    try {
      final useCase = ref.read(validateDiscountUseCaseProvider);
      final params = ValidateDiscountParams(
        code: code,
        sourceType: widget.sourceType,
        sourceId: widget.sourceId,
        quantity: widget.quantity,
      );

      final result = await useCase(params);
      if (!mounted || requestId != _requestId) return;

      result.fold(
        (_) {
          final failure = DiscountValidationResult.error(
            DiscountValidationFailure.system,
            isSystemError: true,
          );
          setState(() {
            _validationResult = failure;
            _isValidating = false;
          });
          widget.onValidationChanged?.call(null);
        },
        (validation) {
          setState(() {
            _validationResult = validation;
            _isValidating = false;
          });
          widget.onValidationChanged?.call(
            validation.isValid ? validation : null,
          );
        },
      );
    } catch (_) {
      if (!mounted || requestId != _requestId) return;
      setState(() {
        _validationResult = DiscountValidationResult.error(
          DiscountValidationFailure.network,
          isSystemError: true,
        );
        _isValidating = false;
      });
      widget.onValidationChanged?.call(null);
    }
  }

  void _clearDiscount() {
    _requestId++;
    _controller.clear();
    setState(() => _validationResult = null);
    widget.onValidationChanged?.call(null);
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Expanded(
              child: AppTextField(
                controller: _controller,
                hintText: context.l10n.discountCodeHint,
                textCapitalization: TextCapitalization.characters,
                onChanged: (_) {
                  if (_validationResult != null) {
                    setState(() => _validationResult = null);
                    // The text no longer describes the applied code.
                    widget.onValidationChanged?.call(null);
                  } else {
                    setState(() {});
                  }
                },
                suffixIcon: _controller.text.isNotEmpty
                    ? IconButton(
                        icon: Icon(
                          Icons.close,
                          semanticLabel: context.l10n.discountCodeClear,
                        ),
                        onPressed: _clearDiscount,
                      )
                    : null,
              ),
            ),
            const SizedBox(width: AppMetrics.p12),
            ElevatedButton(
              onPressed: _isValidating ? null : _validateDiscount,
              child: _isValidating
                  ? const SizedBox(
                      width: 20,
                      height: 20,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : Text(context.l10n.discountApplyAction),
            ),
          ],
        ),
        if (_isValidating) ...[
          const SizedBox(height: 12),
          Text(
            context.l10n.discountChecking,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        if (_validationResult != null && !_validationResult!.isValid) ...[
          const SizedBox(height: 12),
          _buildError(),
        ],
      ],
    );
  }

  Widget _buildError() {
    final result = _validationResult!;
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: context.statusColors.error.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: context.statusColors.error),
      ),
      child: Row(
        children: [
          Icon(
            result.isSystemError
                ? Icons.cloud_off_outlined
                : Icons.error_outline,
            color: context.statusColors.error,
            size: AppIconSize.action,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              discountValidationFailureMessage(
                context.l10n,
                result.failure ?? DiscountValidationFailure.system,
              ),
              style: context.typeRoles.bodyDense.copyWith(
                color: context.statusColors.error,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

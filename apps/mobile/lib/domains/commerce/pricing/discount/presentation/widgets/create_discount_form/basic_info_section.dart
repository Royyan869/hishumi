import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart' as core;
import 'package:hishumi/core/src/theme/app_theme.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/discount_code_contract.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/utils/discount_code_labels.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Section untuk basic info discount (kode & deskripsi)
class BasicInfoSection extends StatefulWidget {
  final String code;
  final String description;
  final bool isEditMode;
  final ValueChanged<String> onCodeChanged;
  final ValueChanged<String> onDescriptionChanged;

  const BasicInfoSection({
    super.key,
    required this.code,
    required this.description,
    required this.isEditMode,
    required this.onCodeChanged,
    required this.onDescriptionChanged,
  });

  @override
  State<BasicInfoSection> createState() => _BasicInfoSectionState();
}

class _BasicInfoSectionState extends State<BasicInfoSection> {
  late TextEditingController _codeController;
  late TextEditingController _descriptionController;

  @override
  void initState() {
    super.initState();
    _codeController = TextEditingController(text: widget.code);
    _descriptionController = TextEditingController(text: widget.description);
  }

  @override
  void dispose() {
    _codeController.dispose();
    _descriptionController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return Container(
      padding: const EdgeInsets.all(core.AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(core.AppShape.r12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l10n.discountBasicInfoTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 16),

          // Kode Diskon
          AppTextField(
            controller: _codeController,
            labelText: l10n.discountCodeLabel,
            isRequired: true,
            hintText: l10n.discountCodeHintExample,
            prefixIcon: Icons.discount,
            textCapitalization: TextCapitalization.characters,
            // The code is an immutable identity after creation: read-only
            // keeps it visible without the disabled look.
            readOnly: widget.isEditMode,
            onChanged: widget.onCodeChanged,
            // One authority: the shared ASCII contract helper. It mirrors the
            // backend exactly (A-Z/0-9, 3-20, ASCII trim only).
            validator: (value) {
              final error = discountCodeError(value);
              return error == null
                  ? null
                  : discountCodeErrorMessage(context.l10n, error);
            },
          ),
          const SizedBox(height: 16),

          // Deskripsi
          AppTextField(
            controller: _descriptionController,
            labelText: l10n.discountDescriptionLabel,
            hintText: l10n.discountDescriptionHintExample,
            prefixIcon: Icons.description,
            maxLines: 3,
            maxLength: 200,
            onChanged: widget.onDescriptionChanged,
            validator: (_) => null,
          ),

          if (widget.isEditMode) ...[
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.all(core.AppMetrics.p8),
              decoration: BoxDecoration(
                color: context.statusColors.info.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(core.AppShape.r8),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.info_outline,
                    size: AppIconSize.inlineGlyph,
                    color: context.statusColors.info,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      l10n.discountCodeImmutableNote,
                      style: context.typeRoles.bodyDense.copyWith(
                        color: context.statusColors.info,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}

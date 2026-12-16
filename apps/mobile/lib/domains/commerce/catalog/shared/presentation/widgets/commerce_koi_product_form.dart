import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/presentation/labels/koi_gender_label.dart';
import 'package:hishumi/shared/shared.dart';

import 'commerce_certificate_selector.dart';

/// Canonical product-data entry shared by the For Sale and Auction create
/// forms (owner decision: both are selling mechanisms over the SAME Product).
///
/// Variety contract (Owner canonical):
/// - Master options come from GET /api/v1/varieties (id/slug/display_name).
/// - Selecting a master sends variety_id (UUID).
/// - Selecting "Custom" opens a text field and sends variety_custom.
/// - The literal "Lainnya" is never stored as a product value.
class CommerceKoiCoreFields extends StatelessWidget {
  final String? varietyId;
  final String? varietyCustom;
  final ValueChanged<String?> onVarietyIdChanged;
  final ValueChanged<String?> onVarietyCustomChanged;
  final List<VarietyMasterOption> masterVarieties;
  final String? gender;
  final ValueChanged<String> onGenderChanged;
  final int? sizeInCm;
  final ValueChanged<int?> onSizeChanged;

  static const String customVarietyValue = '__custom__';

  const CommerceKoiCoreFields({
    super.key,
    required this.varietyId,
    required this.varietyCustom,
    required this.onVarietyIdChanged,
    required this.onVarietyCustomChanged,
    required this.masterVarieties,
    required this.gender,
    required this.onGenderChanged,
    required this.sizeInCm,
    required this.onSizeChanged,
  });

  @override
  Widget build(BuildContext context) {
    // Dropdown value: master UUID, or sentinel when custom is active.
    final String dropdownValue;
    if (varietyCustom != null) {
      dropdownValue = customVarietyValue;
    } else {
      dropdownValue = varietyId ?? '';
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        AppDropdownField<String>(
          value: dropdownValue.isEmpty ? null : dropdownValue,
          labelText: context.l10n.commerceKoiVarietyLabel,
          isRequired: true,
          hintText: context.l10n.commerceKoiVarietyHint,
          items: [
            for (final v in masterVarieties)
              DropdownMenuItem(value: v.id, child: Text(v.displayName)),
            DropdownMenuItem(
              value: customVarietyValue,
              child: Text(context.l10n.commerceKoiVarietyCustomOption),
            ),
          ],
          onChanged: (value) {
            if (value == null) return;
            if (value == customVarietyValue) {
              onVarietyIdChanged(null);
              onVarietyCustomChanged(varietyCustom ?? '');
            } else {
              onVarietyIdChanged(value);
              onVarietyCustomChanged(null);
            }
          },
          validator: (value) {
            if (value == null || value.isEmpty) {
              return context.l10n.commerceKoiVarietyRequired;
            }
            if (value == customVarietyValue &&
                (varietyCustom == null || varietyCustom!.trim().isEmpty)) {
              return context.l10n.commerceKoiVarietyCustomNameRequired;
            }
            return null;
          },
        ),
        if (varietyCustom != null) ...[
          const SizedBox(height: 8),
          AppTextField(
            initialValue: varietyCustom,
            labelText: context.l10n.commerceKoiVarietyCustomLabel,
            hintText: context.l10n.commerceKoiVarietyCustomHint,
            onChanged: (value) => onVarietyCustomChanged(value.trim()),
            validator: (value) {
              if (value == null || value.trim().isEmpty) {
                return context.l10n.commerceKoiVarietyCustomNameRequired;
              }
              return null;
            },
          ),
        ],
        const SizedBox(height: 16),
        _GenderSizeRow(
          gender: gender,
          onGenderChanged: onGenderChanged,
          sizeInCm: sizeInCm,
          onSizeChanged: onSizeChanged,
        ),
      ],
    );
  }
}

/// One master variety option from GET /api/v1/varieties.
class VarietyMasterOption {
  final String id;
  final String slug;
  final String displayName;

  const VarietyMasterOption({
    required this.id,
    required this.slug,
    required this.displayName,
  });

  factory VarietyMasterOption.fromJson(Map<String, dynamic> json) {
    return VarietyMasterOption(
      id: json['id'] as String,
      slug: json['slug'] as String,
      displayName: json['display_name'] as String,
    );
  }
}

/// Gender (≈60%) + Ukuran (≈40%) in one row.
///
/// Responsive on the available constraints (never hardcoded screen widths):
/// side-by-side when the row fits both controls, stacked otherwise so the
/// gender dropdown, its label/arrow, the size input, and the `cm` suffix
/// can never overflow on very narrow screens.
class _GenderSizeRow extends StatelessWidget {
  final String? gender;
  final ValueChanged<String> onGenderChanged;
  final int? sizeInCm;
  final ValueChanged<int?> onSizeChanged;

  const _GenderSizeRow({
    required this.gender,
    required this.onGenderChanged,
    required this.sizeInCm,
    required this.onSizeChanged,
  });

  @override
  Widget build(BuildContext context) {
    final genderField = AppDropdownField<String>(
      value: gender,
      labelText: context.l10n.commerceKoiGenderLabel,
      isRequired: true,
      hintText: context.l10n.commerceKoiGenderHint,
      items: KoiGender.values
          .map(
            (g) => DropdownMenuItem(
              value: g.name,
              child: Text(koiGenderLabel(context.l10n, g)),
            ),
          )
          .toList(),
      onChanged: (value) {
        if (value != null) onGenderChanged(value);
      },
      validator: (value) => value == null || value.isEmpty
          ? context.l10n.commerceKoiGenderRequired
          : null,
    );

    final sizeField = AppTextField(
      initialValue: sizeInCm?.toString(),
      keyboardType: TextInputType.number,
      labelText: context.l10n.commerceKoiSizeLabel,
      isRequired: true,
      hintText: context.l10n.commerceKoiSizeHint,
      suffixText: 'cm',
      validator: (value) {
        if (value == null || value.trim().isEmpty) {
          return context.l10n.commerceKoiSizeRequired;
        }
        // Whole cm only: canonical storage is integer cm. Decimals are
        // rejected with a message instead of being silently rounded.
        final size = int.tryParse(value.trim());
        if (size == null) {
          return context.l10n.commerceKoiSizeWholeNumber;
        }
        if (size <= 0) {
          return context.l10n.commerceKoiSizePositive;
        }
        return null;
      },
      onChanged: (value) {
        final trimmed = value.trim();
        onSizeChanged(trimmed.isEmpty ? null : int.tryParse(trimmed));
      },
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        // Two controls side by side need room for the dropdown arrow, the
        // size input, and the `cm` suffix — stack below this width.
        if (constraints.maxWidth < 360) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [genderField, const SizedBox(height: 16), sizeField],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(flex: 3, child: genderField),
            const SizedBox(width: 12),
            Expanded(flex: 2, child: sizeField),
          ],
        );
      },
    );
  }
}

/// "Informasi tambahan" — optional product content, collapsed by default.
///
/// Uses the framework [ExpansionTile] (no new abstraction): chevron down
/// when closed, chevron up when open, summary line, inline expansion (no
/// dialog/page). All state lives in the parent screen, so values survive
/// collapse/expand; validators still run while collapsed (children stay
/// mounted). Required product fields (gender/variety/size), media, pricing,
/// duration, and shipping are NEVER placed here.
class CommerceAdditionalInfoSection extends StatelessWidget {
  final int? ageInMonths;
  final ValueChanged<int?> onAgeChanged;
  final String? breeder;
  final ValueChanged<String> onBreederChanged;
  final String? bloodline;
  final ValueChanged<String> onBloodlineChanged;
  final List<String> certificates;
  final ValueChanged<List<String>> onCertificatesChanged;

  const CommerceAdditionalInfoSection({
    super.key,
    required this.ageInMonths,
    required this.onAgeChanged,
    required this.breeder,
    required this.onBreederChanged,
    required this.bloodline,
    required this.onBloodlineChanged,
    required this.certificates,
    required this.onCertificatesChanged,
  });

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      title: Text(context.l10n.commerceKoiAdditionalTitle),
      subtitle: Text(context.l10n.commerceKoiAdditionalSubtitle),
      initiallyExpanded: false,
      childrenPadding: const EdgeInsets.only(
        top: AppMetrics.p4,
        bottom: AppMetrics.p8,
      ),
      children: [
        AppTextField(
          initialValue: ageInMonths?.toString(),
          keyboardType: TextInputType.number,
          labelText: context.l10n.commerceKoiAgeLabel,
          hintText: context.l10n.commerceKoiAgeHint,
          suffixText: context.l10n.commerceKoiAgeSuffix,
          validator: (value) {
            // Optional: empty = unknown (stays null downstream). A filled
            // value must be a valid whole number of months, 0 allowed
            // (0 = newborn, distinct from unknown).
            if (value == null || value.trim().isEmpty) return null;
            final age = int.tryParse(value.trim());
            if (age == null || age < 0) {
              return context.l10n.commerceKoiAgeInvalid;
            }
            return null;
          },
          onChanged: (value) {
            final trimmed = value.trim();
            onAgeChanged(trimmed.isEmpty ? null : int.tryParse(trimmed));
          },
        ),
        const SizedBox(height: 16),
        AppTextField(
          initialValue: breeder,
          labelText: context.l10n.commerceKoiBreederLabel,
          hintText: context.l10n.commerceKoiBreederHint,
          onChanged: (value) => onBreederChanged(value.trim()),
        ),
        const SizedBox(height: 16),
        AppTextField(
          initialValue: bloodline,
          labelText: context.l10n.commerceKoiBloodlineLabel,
          hintText: context.l10n.commerceKoiBloodlineHint,
          onChanged: (value) => onBloodlineChanged(value.trim()),
        ),
        const SizedBox(height: 16),
        CommerceCertificateSelector(
          selectedCertificates: certificates,
          onChanged: onCertificatesChanged,
          helperText: context.l10n.commerceKoiCertificateHelper,
        ),
      ],
    );
  }
}

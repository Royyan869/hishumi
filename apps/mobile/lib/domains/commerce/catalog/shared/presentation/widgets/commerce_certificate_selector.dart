import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Locale-aware label for a canonical certificate wire value.
String commerceCertificateLabel(AppLocalizations l10n, String value) {
  switch (value) {
    case 'breeder':
      return l10n.commerceKoiCertificateBreeder;
    case 'contest':
      return l10n.commerceKoiCertificateContest;
    case 'import':
      return l10n.commerceKoiCertificateImport;
    case 'health':
      return l10n.commerceKoiCertificateHealth;
    default:
      return value;
  }
}

/// Canonical certificate vocabulary for commerce products (ForSale & Auction).
///
/// This list is the ONE mobile authority. It mirrors the backend vocabulary
/// (`product/entity.CanonicalCertificateOrder`, ordered breeder → contest →
/// import → health); the product detail section renders its labels through
/// this same list, so a value can never exist in one place and be missing in
/// the other.
///
/// Business truth (owner): a certificate is a plain statement the seller makes
/// about the fish — contest, breeder, import, or health — so buyers know the
/// fish is certified. It is product text like breeder/bloodline, never a
/// document upload.
const List<CommerceCertificateOption> commerceCertificateOptions = [
  CommerceCertificateOption('breeder'),
  CommerceCertificateOption('contest'),
  CommerceCertificateOption('import'),
  CommerceCertificateOption('health'),
];

class CommerceCertificateSelector extends StatelessWidget {
  final List<String> selectedCertificates;
  final ValueChanged<List<String>> onChanged;
  final String? helperText;

  const CommerceCertificateSelector({
    super.key,
    required this.selectedCertificates,
    required this.onChanged,
    this.helperText,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final selected = selectedCertificates.toSet();

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.commerceKoiCertificateTitle,
          style: theme.textTheme.titleSmall?.copyWith(
            fontWeight: FontWeight.w700,
          ),
        ),
        if (helperText != null) ...[
          const SizedBox(height: 4),
          Text(
            helperText!,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        const SizedBox(height: 4),
        Text(
          context.l10n.commerceKoiCertificateDisclaimer,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
            fontStyle: FontStyle.italic,
          ),
        ),
        const SizedBox(height: 12),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: commerceCertificateOptions
              .map((option) {
                final isSelected = selected.contains(option.value);
                return FilterChip(
                  label: Text(
                    commerceCertificateLabel(context.l10n, option.value),
                  ),
                  selected: isSelected,
                  onSelected: (isSelected) {
                    final next = <String>{...selected};
                    if (isSelected) {
                      next.add(option.value);
                    } else {
                      next.remove(option.value);
                    }
                    onChanged(next.toList(growable: false));
                  },
                );
              })
              .toList(growable: false),
        ),
      ],
    );
  }
}

class CommerceCertificateOption {
  final String value;

  const CommerceCertificateOption(this.value);
}

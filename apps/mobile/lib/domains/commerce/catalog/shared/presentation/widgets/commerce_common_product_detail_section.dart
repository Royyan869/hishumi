library;

import 'package:flutter/material.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/common/presentation/labels/preparation_time_label.dart';
import 'package:hishumi/core/common/presentation/labels/koi_gender_label.dart';
import 'package:hishumi/core/src/enums/koi_gender.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_certificate_selector.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_primitives.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

class CommerceCommonProductDetailsData {
  final String? variety;
  final double? sizeCm;
  final int? ageMonths;
  final String? gender;
  final String? breeder;
  final String? bloodline;
  final List<String> certificates;
  final PreparationTime? preparationTime;
  final String? description;

  const CommerceCommonProductDetailsData({
    this.variety,
    this.sizeCm,
    this.ageMonths,
    this.gender,
    this.breeder,
    this.bloodline,
    this.certificates = const [],
    this.preparationTime,
    this.description,
  });

  factory CommerceCommonProductDetailsData.fromForSale(ForSale forSale) {
    return CommerceCommonProductDetailsData(
      variety: forSale.variety,
      sizeCm: forSale.sizeCm,
      ageMonths: forSale.ageMonths,
      gender: forSale.gender,
      breeder: forSale.breeder,
      bloodline: forSale.bloodline,
      // Certificates are canonical Product content on the forSale read model —
      // never hardcoded empty, otherwise seller-declared certificates would be
      // stored on the backend and permanently invisible to buyers.
      certificates: forSale.certificates,
      preparationTime: forSale.preparationTime,
      description: forSale.description,
    );
  }

  factory CommerceCommonProductDetailsData.fromAuction(Auction auction) {
    return CommerceCommonProductDetailsData(
      variety: auction.koiDetails.variety,
      sizeCm: auction.koiDetails.sizeInCm,
      ageMonths: auction.koiDetails.ageInMonths,
      gender: auction.koiDetails.gender,
      breeder: auction.koiDetails.breeder,
      bloodline: auction.koiDetails.bloodline,
      certificates: auction.koiDetails.certificates,
      // Shipping readiness is canonical Product content on the auction detail
      // wire (preparation_time) and is preserved on the
      // Auction read model — never dropped here.
      preparationTime: auction.preparationTime,
      description: auction.description,
    );
  }

  bool get hasPreparationInfo => preparationTime != null;
}

class CommerceCommonProductDetailSection extends StatelessWidget {
  final String title;
  final CommerceCommonProductDetailsData data;

  const CommerceCommonProductDetailSection({
    super.key,
    required this.title,
    required this.data,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final variety = _isNotBlank(data.variety) ? data.variety! : null;
    final size = _formatSize(data.sizeCm);
    final age = _formatAge(context.l10n, data.ageMonths);
    final gender = _formatGender(context.l10n, data.gender);
    final certificates = _formatCertificates(context.l10n, data.certificates);
    final rows = <Widget>[
      if (variety != null)
        _buildRow(
          context,
          label: context.l10n.commerceDetailVariety,
          value: variety,
        ),
      if (size != null)
        _buildRow(context, label: context.l10n.commerceDetailSize, value: size),
      if (age != null)
        _buildRow(context, label: context.l10n.commerceDetailAge, value: age),
      if (gender != null)
        _buildRow(
          context,
          label: context.l10n.commerceDetailGender,
          value: gender,
        ),
      if (_isNotBlank(data.breeder))
        _buildRow(
          context,
          label: context.l10n.commerceKoiBreederLabel,
          value: data.breeder!,
          layout: CommerceDetailValueLayout.horizontal,
        ),
      if (_isNotBlank(data.bloodline))
        _buildRow(
          context,
          label: context.l10n.commerceKoiBloodlineLabel,
          value: data.bloodline!,
          layout: CommerceDetailValueLayout.horizontal,
        ),
      if (certificates != null)
        _buildRow(
          context,
          label: context.l10n.commerceKoiCertificateTitle,
          value: certificates,
          layout: CommerceDetailValueLayout.vertical,
        ),
    ];

    final hasDescription = _isNotBlank(data.description);
    final hasRows = rows.isNotEmpty;

    if (!data.hasPreparationInfo && !hasRows && !hasDescription) {
      return const SizedBox.shrink();
    }

    return CommerceDetailSectionCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: theme.textTheme.titleMedium?.copyWith(
              fontWeight: FontWeight.w700,
            ),
          ),
          if (hasDescription) ...[
            const SizedBox(height: 12),
            Text(
              context.l10n.catalogCreateDescriptionLabel,
              style: theme.textTheme.titleSmall?.copyWith(
                fontWeight: FontWeight.w700,
                color: theme.colorScheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              data.description!,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.onSurface,
              ),
            ),
          ],
          if (hasRows) ...[const SizedBox(height: 12), ...rows],
          if (data.hasPreparationInfo) ...[
            const SizedBox(height: 12),
            _PreparationInfoBanner(data: data),
          ],
        ],
      ),
    );
  }

  Widget _buildRow(
    BuildContext context, {
    required String label,
    required String value,
    CommerceDetailValueLayout layout = CommerceDetailValueLayout.auto,
  }) {
    return CommerceDetailLabelValue(label: label, value: value, layout: layout);
  }
}

class _PreparationInfoBanner extends StatelessWidget {
  final CommerceCommonProductDetailsData data;

  const _PreparationInfoBanner({required this.data});

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final preparationTime = data.preparationTime;
    final resolvedTitle = preparationTime == null
        ? context.l10n.commerceDetailPreparationTime
        : context.l10n.commerceDetailReadyEstimate(
            preparationTimeLabel(context.l10n, preparationTime).toLowerCase(),
          );
    final resolvedDescription = preparationTime == null
        ? ''
        : preparationTimeDescription(context.l10n, preparationTime);
    final resolvedIcon = Icons.schedule_outlined;

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: theme.colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                resolvedIcon,
                size: AppIconSize.inlineGlyph,
                color: theme.colorScheme.onSurfaceVariant,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  resolvedTitle,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    fontWeight: FontWeight.w600,
                    color: theme.colorScheme.onSurface,
                  ),
                ),
              ),
            ],
          ),
          if (resolvedDescription.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              resolvedDescription,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
                height: 1.4,
              ),
            ),
          ],
          const SizedBox(height: 4),
          Text(
            context.l10n.commerceDetailReadyNote,
            style: theme.textTheme.bodySmall?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
              fontStyle: FontStyle.italic,
            ),
          ),
        ],
      ),
    );
  }
}

String? _formatSize(double? sizeCm) {
  if (sizeCm == null || sizeCm <= 0) {
    return null;
  }
  return '${sizeCm.toStringAsFixed(sizeCm % 1 == 0 ? 0 : 1)} cm';
}

String? _formatAge(AppLocalizations l10n, int? ageMonths) {
  if (ageMonths == null || ageMonths <= 0) {
    return null;
  }
  return '$ageMonths ${l10n.commerceKoiAgeSuffix}';
}

String? _formatGender(AppLocalizations l10n, String? value) {
  if (!_isNotBlank(value)) {
    return null;
  }

  final normalized = value!.trim().toLowerCase();
  switch (normalized) {
    case 'male':
      return koiGenderLabel(l10n, KoiGender.male);
    case 'female':
      return koiGenderLabel(l10n, KoiGender.female);
    case 'unknown':
      return null;
    default:
      return _titleCase(normalized);
  }
}

String? _formatCertificates(AppLocalizations l10n, List<String> certificates) {
  final labels = certificates
      .map((value) => _formatCertificate(l10n, value))
      .whereType<String>()
      .toList(growable: false);
  if (labels.isEmpty) {
    return null;
  }
  return labels.join(', ');
}

String? _formatCertificate(AppLocalizations l10n, String value) {
  // Label authority lives in [commerceCertificateOptions]; this function only
  // resolves a wire value to that list's localized label.
  final normalized = value.trim().toLowerCase();
  for (final option in commerceCertificateOptions) {
    if (option.value == normalized) {
      return commerceCertificateLabel(l10n, option.value);
    }
  }
  return null;
}

String _titleCase(String value) {
  return value
      .split(RegExp(r'\s+'))
      .where((part) => part.isNotEmpty)
      .map((part) => part[0].toUpperCase() + part.substring(1))
      .join(' ');
}

bool _isNotBlank(String? value) => value != null && value.trim().isNotEmpty;

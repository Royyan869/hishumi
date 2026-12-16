import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/current_seller_provider.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_state.dart';
import 'package:hishumi/shared/shared.dart';

/// Marketing & Promotion Section — two honest doors: Diskon (product price
/// reductions) and Promosi (canonical campaign budget). Each label names
/// exactly what its destination holds; the old single tile promising
/// "Promotions & Discounts" opened only discounts.
class SettingsMarketingSection extends ConsumerWidget {
  final Function(String) onNavigate;

  const SettingsMarketingSection({super.key, required this.onNavigate});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final sellerCapabilityStatus = ref.watch(sellerCapabilityStatusProvider);
    final isSeller = sellerCapabilityStatus == SellerCapabilityStatus.active;

    // Honest UI: entire section hidden unless hasMarketAuthority.
    // Prevents ghost header for non-seller / pending / expired.
    if (!isSeller) return const SizedBox.shrink();

    return Column(
      children: [
        AppSectionHeader(
          icon: Icons.campaign,
          title: context.l10n.settingsMarketingTitle,
        ),
        AppListRow(
          icon: Icons.discount_outlined,
          title: context.l10n.settingsDiscountTitle,
          subtitle: context.l10n.settingsDiscountSubtitle,
          onTap: () => onNavigate('discount'),
        ),
        AppListRow(
          // Canonical Promotion icon (same as the Promotion feature,
          // wizard, feed badge, and NotificationDisplayIcon.campaign).
          icon: Icons.campaign_outlined,
          title: context.l10n.settingsPromotionTitle,
          subtitle: context.l10n.settingsPromotionSubtitle,
          onTap: () => onNavigate('promotion'),
        ),
      ],
    );
  }
}

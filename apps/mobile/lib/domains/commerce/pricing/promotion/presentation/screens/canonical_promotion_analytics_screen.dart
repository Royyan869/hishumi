/// Canonical Promotion Analytics Screen
///
/// Displays canonical promotion delivery analytics for seller-owned promotion
/// contracts. Consumes GET /api/v1/promotions/contracts/:id/analytics
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/canonical_promotion_analytics_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_analytics_providers.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';

/// Screen that displays canonical promotion delivery analytics.
///
/// This screen is analytics-ONLY: it shows the truthful canonical metrics
/// (included_count / impression_count / click_count) for one canonical
/// promotion contract identified by its canonical contract ID. It is NOT a
/// promotion detail screen — there is no promotion lifecycle/management
/// surface here.
///
/// Authorization is handled by the backend - only the contract owner can
/// view analytics. A foreign/missing contract ID returns the same error (no
/// existence oracle).
class CanonicalPromotionAnalyticsScreen extends ConsumerWidget {
  /// The canonical promotion contract ID to fetch analytics for.
  final String contractId;

  const CanonicalPromotionAnalyticsScreen({
    super.key,
    required this.contractId,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final analyticsAsync = ref.watch(
      canonicalPromotionDeliveryAnalyticsProvider(contractId),
    );

    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.promotionAnalyticsTitle)),
      // SAFE-AREA-39: the body owns the LIVE system bottom inset exactly
      // once — /seller/promotions/:contractId/analytics is a FLAT
      // top-level GoRoute (SellerModule), so no shell bar owns it. The
      // populated branch is a `SingleChildScrollView` with an EXPLICIT
      // `padding` (design p16); the generic ScrollView performs NO
      // automatic window-padding consumption, so no other widget in the
      // body can own the bottom region. `top: false`: the Scaffold AppBar
      // owns the status-bar region (the body slot's top is already below the
      // bar). The screen owns no FAB/bottom bar — no sibling inset authority.
      body: SafeArea(
        top: false,
        child: analyticsAsync.when(
          data: (result) {
            if (result.isSuccess) {
              return _buildAnalyticsPost(context, result.data!);
            } else {
              return _buildErrorState(
                context,
                ref,
                apiFailureMessage(context.l10n, result.error) ??
                    result.error ??
                    context.l10n.promotionAnalyticsLoadFailed,
              );
            }
          },
          loading: () => _buildLoadingState(context),
          error: (error, _) => _buildErrorState(
            context,
            ref,
            context.l10n.promotionAnalyticsLoadFailed,
          ),
        ),
      ),
    );
  }

  Widget _buildLoadingState(BuildContext context) {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const CircularProgressIndicator(),
          const SizedBox(height: 16),
          Text(context.l10n.promotionAnalyticsLoading),
        ],
      ),
    );
  }

  Widget _buildErrorState(BuildContext context, WidgetRef ref, String message) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(
              Icons.error_outline,
              size: AppIconSize.display,
              color: Theme.of(context).colorScheme.primary,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.promotionAnalyticsLoadFailedTitle,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
                color: Theme.of(context).colorScheme.onSurface,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              message,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 24),
            ElevatedButton(
              onPressed: () => ref.invalidate(
                canonicalPromotionDeliveryAnalyticsProvider(contractId),
              ),
              child: Text(context.l10n.promotionAnalyticsRetry),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildAnalyticsPost(
    BuildContext context,
    CanonicalPromotionAnalyticsDto analytics,
  ) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header
          Text(
            context.l10n.promotionAnalyticsDeliveryTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.promotionAnalyticsDeliveryBody,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 24),

          // Metrics Cards
          _MetricsCard(
            title: context.l10n.promotionAnalyticsIncludedTitle,
            value: analytics.includedCount,
            description: context.l10n.promotionAnalyticsIncludedBody,
            icon: Icons.visibility_outlined,
            color: context.statusColors.info,
          ),
          const SizedBox(height: 16),
          _MetricsCard(
            title: context.l10n.promotionAnalyticsImpressionsTitle,
            value: analytics.impressionCount,
            description: context.l10n.promotionAnalyticsImpressionsBody,
            icon: Icons.check_circle_outline,
            color: context.statusColors.success,
          ),
          const SizedBox(height: 16),
          _MetricsCard(
            title: context.l10n.promotionAnalyticsClicksTitle,
            value: analytics.clickCount,
            description: context.l10n.promotionAnalyticsClicksBody,
            icon: Icons.touch_app_outlined,
            color: Theme.of(context).colorScheme.primary,
          ),
          const SizedBox(height: 24),

          // Info Section
          Container(
            padding: const EdgeInsets.all(AppMetrics.p16),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.surfaceContainer,
              borderRadius: BorderRadius.circular(AppShape.r12),
              border: Border.all(
                color: Theme.of(context).colorScheme.outlineVariant,
              ),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.promotionAnalyticsAboutTitle,
                  style: context.typeRoles.titleSection.copyWith(
                    fontWeight: FontWeight.w600,
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  context.l10n.promotionAnalyticsAboutBody,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Card widget for displaying a single metric.
class _MetricsCard extends StatelessWidget {
  final String title;
  final int value;
  final String description;
  final IconData icon;
  final Color color;

  const _MetricsCard({
    required this.title,
    required this.value,
    required this.description,
    required this.icon,
    required this.color,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
        boxShadow: [
          BoxShadow(
            color: Theme.of(
              context,
            ).colorScheme.outlineVariant.withValues(alpha: 0.5),
            blurRadius: 8,
            offset: const Offset(0, 2),
          ),
        ],
      ),
      child: Row(
        children: [
          Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: color.withValues(alpha: 0.1),
              shape: BoxShape.circle,
            ),
            child: Icon(icon, color: color, size: AppIconSize.header),
          ),
          const SizedBox(width: 16),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  value.toString(),
                  style: context.typeRoles.titleProminent.copyWith(
                    fontWeight: FontWeight.bold,
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  description,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

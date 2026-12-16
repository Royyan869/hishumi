library;

/// Domain Entities for Support Configuration
/// Pure Dart - bebas dari Firebase, Flutter, dan external dependencies

import 'support_ticket.dart';

// ============================================
// CONFIGURATION ENTITIES
// ============================================

/// SLA (Service Level Agreement) Targets
class SLATargets {
  /// Target first response time: 30 minutes
  static const Duration firstResponseTime = Duration(minutes: 30);

  /// Target resolution time: 24 hours
  static const Duration resolutionTime = Duration(hours: 24);

  /// Urgent ticket first response: 10 minutes
  static const Duration urgentFirstResponse = Duration(minutes: 10);

  const SLATargets._();

  /// Check if first response time met SLA
  static bool isFirstResponseOnTime(DateTime created, DateTime responded) {
    return responded.difference(created) <= firstResponseTime;
  }

  /// Check if resolution time met SLA
  static bool isResolutionOnTime(DateTime created, DateTime resolved) {
    return resolved.difference(created) <= resolutionTime;
  }
}

/// Category presentation Configuration (icon + colour only).
///
/// Category *identity* is `SupportCategory.wireValue`; the category display
/// label is user-facing content owned by the canonical `AppLocalizations`
/// authority (see the `SupportCategoryLabel` extension in the presentation
/// layer). CategoryConfig intentionally carries no label/name string.
class CategoryConfig {
  final String icon;
  final String emoji;
  final int colorValue;

  const CategoryConfig({
    required this.icon,
    required this.emoji,
    required this.colorValue,
  });

  /// Presentation config keyed by the canonical category taxonomy. The keys are
  /// exactly the nine canonical values — no legacy category exists.
  static const Map<SupportCategory, CategoryConfig> configs = {
    SupportCategory.orderIssue: CategoryConfig(
      icon: '📦',
      emoji: '📦',
      colorValue: 0xFF3B82F6, // Blue
    ),
    SupportCategory.paymentIssue: CategoryConfig(
      icon: '💳',
      emoji: '💰',
      colorValue: 0xFF10B981, // Green
    ),
    SupportCategory.accountIssue: CategoryConfig(
      icon: '👤',
      emoji: '🔐',
      colorValue: 0xFFF59E0B, // Orange
    ),
    SupportCategory.productIssue: CategoryConfig(
      icon: '🏷️',
      emoji: '🏷️',
      colorValue: 0xFF14B8A6, // Teal
    ),
    SupportCategory.shippingIssue: CategoryConfig(
      icon: '🚚',
      emoji: '🚚',
      colorValue: 0xFF0EA5E9, // Sky
    ),
    SupportCategory.refundRequest: CategoryConfig(
      icon: '💸',
      emoji: '💸',
      colorValue: 0xFF22C55E, // Green
    ),
    SupportCategory.dispute: CategoryConfig(
      icon: '⚖️',
      emoji: '⚖️',
      colorValue: 0xFFEF4444, // Red
    ),
    SupportCategory.technicalIssue: CategoryConfig(
      icon: '🔧',
      emoji: '⚙️',
      colorValue: 0xFF8B5CF6, // Purple
    ),
    SupportCategory.other: CategoryConfig(
      icon: '❓',
      emoji: '💬',
      colorValue: 0xFF6B7280, // Gray
    ),
  };

  static CategoryConfig get(SupportCategory category) {
    return configs[category] ??
        const CategoryConfig(icon: '❓', emoji: '💬', colorValue: 0xFF6B7280);
  }
}

/// Priority Configuration (icon + colour only).
///
/// Priority *identity* is the enum itself (`SupportPriority.name`, the
/// backend / API contract); the priority display label is user-facing content
/// owned by the canonical `AppLocalizations` authority (see the
/// `SupportPriorityLabel` extension in the presentation layer). PriorityConfig
/// intentionally carries no label/name string.
class PriorityConfig {
  final String icon;
  final int colorValue;

  const PriorityConfig({required this.icon, required this.colorValue});

  static const Map<SupportPriority, PriorityConfig> configs = {
    SupportPriority.urgent: PriorityConfig(
      icon: '🔴',
      colorValue: 0xFFEF4444, // Red
    ),
    SupportPriority.high: PriorityConfig(
      icon: '🟠',
      colorValue: 0xFFF97316, // Orange
    ),
    SupportPriority.medium: PriorityConfig(
      icon: '🟡',
      colorValue: 0xFFF59E0B, // Yellow
    ),
    SupportPriority.low: PriorityConfig(
      icon: '🟢',
      colorValue: 0xFF10B981, // Green
    ),
  };

  static PriorityConfig get(SupportPriority priority) {
    return configs[priority] ??
        const PriorityConfig(icon: '⚪', colorValue: 0xFF6B7280);
  }

  /// Get priority order untuk sorting (lower = higher priority)
  static int getOrder(SupportPriority priority) {
    switch (priority) {
      case SupportPriority.urgent:
        return 0;
      case SupportPriority.high:
        return 1;
      case SupportPriority.medium:
        return 2;
      case SupportPriority.low:
        return 3;
    }
  }
}

/// Status Configuration (icon + colour only).
///
/// Status *identity* is `SupportStatus.wireValue`; the status display label is
/// user-facing content owned by the canonical `AppLocalizations` authority (see
/// the `SupportStatusLabel` extension in the presentation layer). StatusConfig
/// intentionally carries no label/name string.
class StatusConfig {
  final String icon;
  final int colorValue;

  const StatusConfig({required this.icon, required this.colorValue});

  static const Map<SupportStatus, StatusConfig> configs = {
    SupportStatus.open: StatusConfig(
      icon: '🆕',
      colorValue: 0xFF3B82F6, // Blue
    ),
    SupportStatus.inProgress: StatusConfig(
      icon: '⏳',
      colorValue: 0xFFF59E0B, // Orange
    ),
    SupportStatus.waitingUser: StatusConfig(
      icon: '⏰',
      colorValue: 0xFF8B5CF6, // Purple
    ),
    SupportStatus.resolved: StatusConfig(
      icon: '✅',
      colorValue: 0xFF10B981, // Green
    ),
    SupportStatus.closed: StatusConfig(
      icon: '🔒',
      colorValue: 0xFF6B7280, // Gray
    ),
  };

  static StatusConfig get(SupportStatus status) {
    return configs[status] ??
        const StatusConfig(icon: '❓', colorValue: 0xFF6B7280);
  }
}

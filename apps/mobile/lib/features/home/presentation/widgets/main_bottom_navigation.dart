import 'package:flutter/material.dart';
import 'package:hishumi/features/home/presentation/models/main_tab.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Main bottom navigation widget
///
/// Bottom navigation dengan Create button di posisi tengah.
/// Juga ada tombol Orders dan Settings di posisi terakhir.
class MainBottomNavigation extends StatelessWidget {
  final int currentIndex;
  final bool showMultiFAB;
  final List<MainTab> tabs;
  final Function(int) onTap;

  const MainBottomNavigation({
    super.key,
    required this.currentIndex,
    required this.showMultiFAB,
    required this.tabs,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return BottomNavigationBar(
      type: BottomNavigationBarType.fixed,
      backgroundColor: scheme.surface,
      selectedItemColor: scheme.primary,
      unselectedItemColor: scheme.onSurfaceVariant,
      selectedLabelStyle: Theme.of(context).textTheme.labelMedium?.copyWith(
        fontWeight: FontWeight.w600,
        color: scheme.primary,
      ),
      unselectedLabelStyle: Theme.of(context).textTheme.labelMedium?.copyWith(
        fontWeight: FontWeight.w400,
        color: scheme.onSurfaceVariant,
      ),
      currentIndex: (currentIndex >= 0 && currentIndex < tabs.length)
          ? (currentIndex >= 2 ? currentIndex + 1 : currentIndex)
          : 0,
      onTap: onTap,
      elevation: AppElevation.overlay,
      items: _buildBottomNavItems(context),
    );
  }

  List<BottomNavigationBarItem> _buildBottomNavItems(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final items = <BottomNavigationBarItem>[];

    // Add tabs before position 2 (before create button)
    for (int i = 0; i < 2 && i < tabs.length; i++) {
      items.add(
        BottomNavigationBarItem(
          icon: Icon(tabs[i].icon),
          activeIcon: Icon(tabs[i].selectedIcon),
          label: _shortTabLabel(context, tabs[i].label),
          tooltip: _fullTabLabel(context, tabs[i].label),
        ),
      );
    }

    // Center Create tab (always at position 2)
    items.add(
      BottomNavigationBarItem(
        icon: Icon(
          showMultiFAB ? Icons.close : Icons.add,
          color: Theme.of(context).colorScheme.primary,
        ),
        activeIcon: Icon(
          showMultiFAB ? Icons.close : Icons.add,
          color: Theme.of(context).colorScheme.primary,
        ),
        label: l10n.navCreate,
        tooltip: l10n.navCreate,
      ),
    );

    // Add remaining tabs after Create button
    // tabs[2] onwards become nav positions 3, 4, etc.
    for (int i = 2; i < tabs.length; i++) {
      items.add(
        BottomNavigationBarItem(
          icon: Icon(tabs[i].icon),
          activeIcon: Icon(tabs[i].selectedIcon),
          label: _shortTabLabel(context, tabs[i].label),
          tooltip: _fullTabLabel(context, tabs[i].label),
        ),
      );
    }

    // Hardcoded Orders button (navigate to separate screen)
    items.add(
      BottomNavigationBarItem(
        icon: const Icon(Icons.shopping_bag_outlined),
        activeIcon: const Icon(Icons.shopping_bag),
        label: l10n.navOrders,
        tooltip: l10n.orders,
      ),
    );

    // Hardcoded Settings button (navigate to separate screen)
    items.add(
      BottomNavigationBarItem(
        icon: const Icon(Icons.settings_outlined),
        activeIcon: const Icon(Icons.settings),
        label: l10n.navSettings,
        tooltip: l10n.settings,
      ),
    );

    return items;
  }

  /// The bottom bar is a DESTINATION INDEX, not a page title. Keep the visible
  /// label short enough to never ellipsize; the full name lives in the
  /// tooltip/semantic label and on the destination's AppBar.
  String _shortTabLabel(BuildContext context, String identity) {
    final l10n = AppLocalizations.of(context)!;
    switch (identity.toLowerCase()) {
      case 'home':
        return l10n.navHome;
      case 'marketplace':
        return l10n.navMarketplace;
      default:
        return identity;
    }
  }

  String _fullTabLabel(BuildContext context, String identity) {
    final l10n = AppLocalizations.of(context)!;
    switch (identity.toLowerCase()) {
      case 'home':
        return l10n.navHome;
      case 'marketplace':
        // Brand destination name — the same word on every surface.
        return 'Marketplace';
      default:
        return identity;
    }
  }
}

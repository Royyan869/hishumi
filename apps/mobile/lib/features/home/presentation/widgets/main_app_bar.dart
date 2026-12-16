import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/system/notification/notification.dart';
import 'package:hishumi/domains/chat/chat/presentation/widgets/chat_badge_widget.dart';
import 'package:hishumi/domains/user/preference/saved_item/saved_item.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/my_bids_provider.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';

class MainAppBar extends ConsumerWidget implements PreferredSizeWidget {
  const MainAppBar({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final navigation = ref.read(navigationHandlerProvider);
    final authState = ref.watch(authControllerProvider);
    final userId = authState is AuthStateAuthenticated ? authState.user.id : '';
    final isGuest = userId.isEmpty;

    void guarded(VoidCallback action) {
      if (isGuest) {
        navigation.navigateToSignIn();
      } else {
        action();
      }
    }

    Widget action({
      required VoidCallback onPressed,
      required Widget icon,
      required String tooltip,
    }) => SizedBox.square(
      dimension: kToolbarHeight,
      child: IconButton(onPressed: onPressed, icon: icon, tooltip: tooltip),
    );

    return AppBar(
      // Menu is drawn explicitly as the first title slot; do NOT let AppBar
      // auto-insert another DrawerButton for the Scaffold drawer. Without this,
      // a Scaffold with a drawer injects a second hamburger forced into the
      // zero-width leading slot (leadingWidth: 0), which paints a squeezed,
      // overlapping glyph at the left edge.
      automaticallyImplyLeading: false,
      leadingWidth: 0,
      titleSpacing: 0,
      title: SizedBox(
        height: kToolbarHeight,
        child: Row(
          children: [
            action(
              onPressed: () => Scaffold.of(context).openDrawer(),
              icon: const Icon(Icons.menu),
              tooltip: context.l10n.appBarMenuTooltip,
            ),
            const Spacer(),
            action(
              onPressed: () => guarded(navigation.navigateToSavedItems),
              icon: isGuest
                  ? Icon(
                      Icons.bookmark_border_outlined,
                      color: scheme.onSurface,
                    )
                  : SavedItemBadgeWidget(
                      child: Icon(
                        Icons.bookmark_border_outlined,
                        color: scheme.onSurface,
                      ),
                    ),
              tooltip: context.l10n.appBarSavedTooltip,
            ),
            const Spacer(),
            action(
              onPressed: () => guarded(navigation.navigateToMyBids),
              icon: isGuest
                  ? Icon(Icons.gavel_outlined, color: scheme.onSurface)
                  : CountBadgeOverlay(
                      count:
                          ref
                              .watch(myBidsProvider(userId))
                              .asData
                              ?.value
                              .activeCount ??
                          0,
                      child: Icon(
                        Icons.gavel_outlined,
                        color: scheme.onSurface,
                      ),
                    ),
              tooltip: context.l10n.appBarMyBidsTooltip,
            ),
            const Spacer(),
            action(
              onPressed: () => guarded(navigation.navigateToChat),
              icon: isGuest
                  ? Icon(Icons.chat_bubble_outline, color: scheme.onSurface)
                  : ChatBadgeWidget(
                      child: Icon(
                        Icons.chat_bubble_outline,
                        color: scheme.onSurface,
                      ),
                    ),
              tooltip: context.l10n.appBarMessagesTooltip,
            ),
            const Spacer(),
            action(
              onPressed: () => guarded(navigation.navigateToNotifications),
              icon: isGuest
                  ? Icon(Icons.notifications_outlined, color: scheme.onSurface)
                  : NotificationBadgeWidget(
                      userId: userId,
                      child: Icon(
                        Icons.notifications_outlined,
                        color: scheme.onSurface,
                      ),
                    ),
              tooltip: context.l10n.appBarNotificationsTooltip,
            ),
          ],
        ),
      ),
      actions: const [SizedBox(width: 8)],
    );
  }

  @override
  Size get preferredSize => const Size.fromHeight(kToolbarHeight);
}

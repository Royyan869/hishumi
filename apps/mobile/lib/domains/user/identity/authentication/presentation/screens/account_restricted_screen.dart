import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

import '../../domain/entities/account_status.dart';
import '../providers/auth_controller.dart';
import '../providers/auth_state.dart';

/// Screen shown when user's account is suspended or banned.
///
/// ID1D: Prevents normal app navigation. Only actions available:
/// - View restriction reason
/// - Logout
/// - Contact support info
class AccountRestrictedScreen extends ConsumerWidget {
  const AccountRestrictedScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final authState = ref.watch(authControllerProvider);

    // Extract restriction type from auth state
    final AccountStatus restrictionType;
    if (authState is AuthStateAccountRestricted) {
      restrictionType = authState.restrictionType;
    } else {
      // Fallback — should not happen since router gates this screen
      restrictionType = AccountStatus.suspended;
    }

    final isBanned = restrictionType == AccountStatus.banned;
    final theme = Theme.of(context);

    return Scaffold(
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p32),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              const Spacer(flex: 2),

              // Icon
              Icon(
                isBanned ? Icons.block : Icons.pause_circle_outline,
                size: AppIconSize.display,
                color: isBanned
                    ? theme.colorScheme.error
                    : theme.colorScheme.tertiary,
              ),
              const SizedBox(height: 24),

              // Title
              Text(
                isBanned
                    ? context.l10n.accountBannedTitle
                    : context.l10n.accountSuspendedTitle,
                style: theme.textTheme.headlineSmall?.copyWith(
                  fontWeight: FontWeight.bold,
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 16),

              // Body message
              Text(
                isBanned
                    ? context.l10n.accountBannedBody
                    : context.l10n.accountSuspendedBody,
                style: theme.textTheme.bodyLarge?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                  height: 1.5,
                ),
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: 24),

              // Support info
              Container(
                padding: const EdgeInsets.all(AppMetrics.p16),
                decoration: BoxDecoration(
                  color: theme.colorScheme.surfaceContainerHighest,
                  borderRadius: BorderRadius.circular(AppShape.r12),
                ),
                child: Row(
                  children: [
                    Icon(Icons.support_agent, color: theme.colorScheme.primary),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        context.l10n.accountRestrictionSupportHint,
                        style: theme.textTheme.bodyMedium,
                      ),
                    ),
                  ],
                ),
              ),

              const Spacer(flex: 3),

              // Logout button
              SizedBox(
                width: double.infinity,
                child: OutlinedButton.icon(
                  onPressed: () {
                    ref.read(authControllerProvider.notifier).signOut();
                  },
                  icon: const Icon(Icons.logout),
                  label: Text(context.l10n.signOut),
                  style: OutlinedButton.styleFrom(
                    padding: const EdgeInsets.symmetric(
                      vertical: AppMetrics.p16,
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 32),
            ],
          ),
        ),
      ),
    );
  }
}

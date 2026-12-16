import 'package:flutter/material.dart';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'package:hishumi/domains/user/preference/saved_item/data/providers/saved_item_query_providers.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';
import 'package:hishumi/shared/widgets/count_badge.dart';

/// Saved-items count badge for the app bar.
///
/// Driven by [savedItemsCountProvider] — the canonical count seam that
/// CommerceSavedItemActionButton invalidates after every save/unsave — so the
/// badge updates live instead of freezing a value fetched once in initState,
/// and the repository always arrives through the DI provider instead of a
/// private ApiClient(). Layout belongs to the one renderer
/// [CountBadgeOverlay]; this file used to carry its own copy of the whole
/// Stack, and that copy is dead.
class SavedItemBadgeWidget extends ConsumerWidget {
  const SavedItemBadgeWidget({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final userId = ref.watch(currentUserIdProvider);
    // Honest badge: a number renders only from Result.success. Loading,
    // unexpected provider errors, and Result.error all render the plain
    // child (CountBadgeOverlay hides on count <= 0) — an error is never
    // displayed as a valid `0`. Stateless by construction, so no count can
    // leak across account switches: the family key changes with userId.
    final count = ref.watch(savedItemsCountProvider(userId));
    // Honest badge: a number renders only from Result.success. Loading,
    // unexpected provider errors, and Result.error all render the plain
    // child (CountBadgeOverlay hides on count <= 0) — an error is never
    // displayed as a valid `0`. Stateless by construction, so no count can
    // leak across account switches: the family key changes with userId.
    final value = switch (count) {
      AsyncData(:final value) when value.isSuccess => value.data!,
      _ => 0,
    };
    return CountBadgeOverlay(count: value, child: child);
  }
}

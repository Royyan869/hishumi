import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/features/search/search/domain/entities/search_history.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Widget to display search history
class SearchHistoryList extends StatelessWidget {
  final List<SearchHistory> history;
  final ValueChanged<String> onHistoryTap;
  final ValueChanged<String> onDeleteTap;
  final VoidCallback onClearAll;

  const SearchHistoryList({
    super.key,
    required this.history,
    required this.onHistoryTap,
    required this.onDeleteTap,
    required this.onClearAll,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    if (history.isEmpty) {
      return const SizedBox.shrink();
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppMetrics.p16,
            vertical: AppMetrics.p8,
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                context.l10n.searchHistoryTitle,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurface,
                ),
              ),
              TextButton(
                onPressed: onClearAll,
                child: Text(
                  context.l10n.searchHistoryClearAll,
                  style: Theme.of(
                    context,
                  ).textTheme.labelLarge?.copyWith(color: scheme.primary),
                ),
              ),
            ],
          ),
        ),
        ListView.separated(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          itemCount: history.length,
          separatorBuilder: (_, _) =>
              Divider(height: 1, color: scheme.outlineVariant),
          itemBuilder: (context, index) {
            final item = history[index];
            return ListTile(
              leading: Icon(
                Icons.history,
                color: scheme.onSurfaceVariant,
                size: AppIconSize.action,
              ),
              title: Text(
                item.query,
                style: TextStyle(color: scheme.onSurface),
              ),
              trailing: IconButton(
                icon: Icon(
                  Icons.close,
                  size: AppIconSize.action,
                  color: scheme.onSurfaceVariant,
                  semanticLabel: context.l10n.delete,
                ),
                onPressed: () => onDeleteTap(item.id),
              ),
              onTap: () => onHistoryTap(item.query),
            );
          },
        ),
      ],
    );
  }
}

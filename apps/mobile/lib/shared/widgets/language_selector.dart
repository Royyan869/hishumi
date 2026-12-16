import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/authenticated_account_provider.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_list_selection.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'app_list_row.dart';

/// Language selector untuk Settings page dan drawer.
///
/// The row itself is the shared [AppListRow] authority: one glyph, one
/// padding, one title/subtitle style. [trailing] is the only surface
/// difference — the drawer is a destination index and shows no chevron.
class LanguageSelectorTile extends ConsumerWidget {
  final AppListRowTrailing trailing;

  const LanguageSelectorTile({
    super.key,
    this.trailing = AppListRowTrailing.chevron,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l10n = context.l10n;
    final currentLocale = ref.watch(localizationControllerProvider);

    return AppListRow(
      icon: Icons.language,
      title: l10n.language,
      subtitle:
          '${_flagFor(currentLocale)} ${_displayName(l10n, currentLocale)}',
      trailing: trailing,
      onTap: () => _showLanguageBottomSheet(context, ref),
    );
  }

  void _showLanguageBottomSheet(BuildContext context, WidgetRef ref) {
    final l10n = context.l10n;
    final currentLocale = ref.read(localizationControllerProvider);
    final locales = _orderedLocales();

    AppBottomSheetListSelection.showListSelection<Locale>(
      context: context,
      title: l10n.language,
      selectedValue: currentLocale,
      items: locales
          .map(
            (locale) => ListSelectionItem<Locale>(
              title: '${_flagFor(locale)}  ${_displayName(l10n, locale)}',
              value: locale,
            ),
          )
          .toList(),
    ).then((locale) async {
      if (locale == null || locale == currentLocale || !context.mounted) {
        return;
      }
      // Explicit change (B5.1-B T4, Stage 3B): guests record single-use anon
      // intent; authenticated users record their own pending entry FIRST,
      // then one best-effort CAS PATCH flush for that same account. The flush
      // re-reads the persisted pending entry, so it must be awaited first —
      // otherwise the flush could observe no pending entry and do nothing.
      final userId = ref.read(authenticatedUserProvider)?.id;
      await ref
          .read(localizationControllerProvider.notifier)
          .setExplicitLocale(locale, userId: userId);
      if (userId != null && context.mounted) {
        final binding = ref.read(sessionBindingProvider);
        if (binding != null && binding.userId == userId) {
          ref.read(authControllerProvider.notifier).flushPendingLocale(
                binding: binding,
              );
        }
      }
      if (!context.mounted) return;
      AppSnackBar.showSuccess(
        context,
        l10n.languageChanged,
        duration: const Duration(seconds: 2),
      );
    });
  }

  List<Locale> _orderedLocales() {
    final locales = [...AppLocalizations.supportedLocales];
    final defaultLocale = defaultAppLocale();
    locales.sort((a, b) {
      if (a == defaultLocale) return -1;
      if (b == defaultLocale) return 1;
      return a.languageCode.compareTo(b.languageCode);
    });
    return locales;
  }
}

String _displayName(AppLocalizations l10n, Locale locale) {
  switch (locale.languageCode) {
    case 'id':
      return l10n.indonesian;
    case 'en':
      return l10n.english;
    default:
      return locale.languageCode.toUpperCase();
  }
}

String _flagFor(Locale locale) {
  switch (locale.languageCode) {
    case 'id':
      return '🇮🇩';
    case 'en':
      return '🇺🇸';
    default:
      return '🌐';
  }
}

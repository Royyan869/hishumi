import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:hishumi/generated/app_localizations.dart';

import 'locale_pending_store.dart';

/// SharedPreferences key that stores the user's explicit language choice.
const String kLocalePreferenceKey = 'app_locale';

/// The product is Indonesian-first: Indonesian is both the copy authority and
/// the first-run default, regardless of the device locale.
Locale defaultAppLocale() {
  for (final locale in AppLocalizations.supportedLocales) {
    if (locale.languageCode == 'id') return locale;
  }
  return AppLocalizations.supportedLocales.first;
}

/// Single authority for the active locale.
///
/// The supported locale list is owned by [AppLocalizations.supportedLocales];
/// this controller only persists and exposes the current selection.
class LocalizationController extends Notifier<Locale> {
  @override
  Locale build() {
    _restorePersistedLocale();
    return defaultAppLocale();
  }

  Future<void> _restorePersistedLocale() async {
    final prefs = await SharedPreferences.getInstance();
    final languageCode = prefs.getString(kLocalePreferenceKey);
    if (languageCode == null) return;
    final locale = _supportedLocale(languageCode);
    if (locale != null) state = locale;
  }

  Locale? _supportedLocale(String languageCode) {
    for (final locale in AppLocalizations.supportedLocales) {
      if (locale.languageCode == languageCode) return locale;
    }
    return null;
  }

  Future<void> setLocale(Locale locale) async {
    if (!AppLocalizations.supportedLocales.contains(locale)) return;
    if (locale == state) return;
    state = locale;

    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(kLocalePreferenceKey, locale.languageCode);
  }

  /// Explicit user-initiated language change (B5.1-B T4, Stage 3A).
  ///
  /// Pending-first: the intent is persisted BEFORE the active locale
  /// changes, so a crash, kill, or offline gap can never lose it.
  /// - guest (`userId` null/empty) → single-use [anonLocale] + active;
  /// - authenticated → that account's `pendingMap` entry + active.
  ///
  /// Never reads another account's entry; never deletes anything (logout
  /// included). Server sync is a later stage and is not performed here.
  Future<void> setExplicitLocale(Locale locale, {String? userId}) async {
    if (!AppLocalizations.supportedLocales.contains(locale)) return;
    final code = locale.languageCode;
    final store = ref.read(localePendingStoreProvider);
    if (userId == null || userId.isEmpty) {
      await store.saveAnonymous(code);
    } else {
      await store.savePending(userId, code);
    }
    if (locale != state) {
      state = locale;
    }
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(kLocalePreferenceKey, code);
  }
}

final localizationControllerProvider =
    NotifierProvider<LocalizationController, Locale>(
      LocalizationController.new,
    );

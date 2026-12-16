library;

import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import 'package:hishumi/shared/utils/currency_utils.dart';

/// Locale-scoped date/time formatting authority.
///
/// Dates and times follow the active application locale. Obtain an instance
/// through [AppFormatters.of] / [AppFormatters.forLanguageCode], or from a
/// widget through the `context.formatters` extension. Instances are cached per
/// language code, so repeated calls do not rebuild the underlying
/// [DateFormat]s.
///
/// Money is deliberately NOT locale-aware. IDR grouping is a business display
/// contract owned by [CurrencyUtils] (see
/// `currency_utils_single_engine_test.dart`), so the currency/number helpers
/// remain static pass-throughs.
class AppFormatters {
  AppFormatters._(this.languageCode)
    : _dateFormat = DateFormat('dd MMM yyyy', languageCode),
      _dateTimeFormat = DateFormat('dd MMM yyyy, HH:mm', languageCode),
      _shortDateFormat = DateFormat('dd/MM/yyyy', languageCode),
      _timeFormat = DateFormat('HH:mm', languageCode);

  /// Canonical intl language code this instance formats with (e.g. `id`, `en`).
  final String languageCode;

  final DateFormat _dateFormat;
  final DateFormat _dateTimeFormat;
  final DateFormat _shortDateFormat;
  final DateFormat _timeFormat;

  static final Map<String, AppFormatters> _cache = <String, AppFormatters>{};

  /// Formatter for the locale carried by the localizations tree.
  factory AppFormatters.of(Locale locale) =>
      AppFormatters.forLanguageCode(locale.toString());

  /// Formatter for an explicit intl language code.
  factory AppFormatters.forLanguageCode(String languageCode) =>
      _cache.putIfAbsent(languageCode, () => AppFormatters._(languageCode));

  /// Example: DateTime(2024, 1, 15) -> "15 Jan 2024"
  String formatDate(DateTime date) => _dateFormat.format(date);

  /// Example: DateTime(2024, 1, 15, 14, 30) -> "15 Jan 2024, 14:30"
  String formatDateTime(DateTime dateTime) => _dateTimeFormat.format(dateTime);

  /// Example: DateTime(2024, 1, 15) -> "15/01/2024"
  String formatShortDate(DateTime date) => _shortDateFormat.format(date);

  /// Example: DateTime(2024, 1, 15, 14, 30) -> "14:30"
  String formatTime(DateTime dateTime) => _timeFormat.format(dateTime);

  /// Format currency with Rupiah symbol.
  ///
  /// Example: 1000000 -> "Rp 1.000.000"
  static String formatCurrency(double amount) {
    return CurrencyUtils.format(amount);
  }

  /// Format currency from int with Rupiah symbol.
  static String formatCurrencyInt(int amount) {
    return CurrencyUtils.formatInt(amount);
  }

  /// Shorthand compact currency (Rp 2.3M, Rp 1.5Jt, Rp 500K).
  static String formatCurrencyShorthand(double amount) {
    return CurrencyUtils.formatShorthand(amount);
  }

  /// Number with thousand separator, no currency symbol.
  static String formatNumber(double number) {
    return CurrencyUtils.formatNumber(number);
  }

  /// Integer number with thousand separator, no currency symbol.
  static String formatNumberInt(int number) {
    return CurrencyUtils.formatNumberInt(number);
  }

  /// Parse formatted currency string back to double.
  static double? parseCurrency(String formatted) {
    return CurrencyUtils.parse(formatted);
  }

  /// Parse formatted currency string back to int.
  static int? parseCurrencyInt(String formatted) {
    return CurrencyUtils.parse(formatted)?.toInt();
  }
}

/// Locale-aware formatter bound to the current [Localizations] locale.
extension AppFormattersContext on BuildContext {
  AppFormatters get formatters =>
      AppFormatters.of(Localizations.localeOf(this));
}

/// Canonical Google Maps & Places client configuration.
///
/// PROVISIONING (Owner Action Required — see docs/GEOGRAPHY_MAPS_CONFIG.md):
///   * Android native Maps SDK key: `local.properties` → `MAPS_API_KEY`
///     (injected into the manifest placeholder; never committed).
///   * iOS native Maps SDK key: build setting `GMS_API_KEY`
///     (injected into Info.plist `GMSApiKey`; never committed).
///   * Places / Geocoding / Static Maps REST key used by Dart: `--dart-define
///     GOOGLE_MAPS_API_KEY=<key>` at build time.
///
/// This file is tracked in Git so clean clones keep the import target. It holds
/// NO secret: the const is an explicit placeholder, and a real key is supplied
/// by the build. Restrict the key in Google Cloud by app package / bundle id
/// and by API (Maps SDK for Android, Maps SDK for iOS, Places API (New),
/// Geocoding API, Maps Static API).
class GoogleConfig {
  GoogleConfig._();

  /// Build-time injected key (`--dart-define=GOOGLE_MAPS_API_KEY=...`).
  /// Empty when the build supplied nothing.
  static const String _injectedKey = String.fromEnvironment(
    'GOOGLE_MAPS_API_KEY',
  );

  /// Explicit placeholder used when no key is provisioned. Tracked on purpose
  /// so a clean clone compiles; it is NEVER a valid configuration.
  static const String placeholder = 'PASTE_YOUR_API_KEY_HERE';

  /// Google Maps API key for Android (native SDK, manifest placeholder).
  static const String androidApiKey = placeholder;

  /// Google Maps API key for iOS (native SDK, Info.plist `GMSApiKey`).
  static const String iosApiKey = placeholder;

  /// Google Places/Maps REST key used by the shared map widgets.
  ///
  /// Resolution: build-time `--dart-define` wins; otherwise the tracked
  /// placeholder (which fails [isConfigured]). No fallback ever fabricates a
  /// working key.
  static const String placesApiKey = _injectedKey == ''
      ? placeholder
      : _injectedKey;

  /// Returns the key used by the shared map widgets.
  static String get apiKey => placesApiKey;

  /// A key is usable ONLY when it is non-empty, long enough, and not one of the
  /// known placeholders. Every check is explicit so a placeholder can never be
  /// mistaken for real configuration.
  static bool get isConfigured => _looksProvisioned(placesApiKey);

  /// True only for a provisioned key; false for empty / placeholder / stub.
  static bool _looksProvisioned(String key) {
    final trimmed = key.trim();
    if (trimmed.isEmpty) return false;
    if (trimmed == placeholder) return false;
    // Any residual template marker (YOUR_, $(), <...>) is not a real key.
    if (trimmed.contains('YOUR_') ||
        trimmed.contains(r'$(') ||
        trimmed.contains('<') ||
        trimmed.contains('>')) {
      return false;
    }
    // Google API keys are ~39 chars; require a realistic minimum.
    return trimmed.length > 20;
  }

  /// Returns a user-friendly error message for missing client config.
  static String get configurationError {
    if (!isConfigured) {
      return 'Google Maps API key belum dikonfigurasi.\n'
          'Build dengan --dart-define=GOOGLE_MAPS_API_KEY=<client key> yang '
          'sudah dibatasi di Google Cloud (package/bundle id + API).';
    }
    return '';
  }
}

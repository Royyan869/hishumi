import 'package:timezone/data/latest.dart' as tz_data;
import 'package:timezone/timezone.dart' as tz;

/// Canonical WIB (Asia/Jakarta) time authority for auction timing.
///
/// The UI presents and accepts wall-clock time in WIB. The wire and persistence
/// layers use absolute UTC instants. This class is the ONLY place in the app
/// that converts between the two, so a WIB -> UTC conversion can never be
/// applied twice or skipped.
abstract final class WibTime {
  static bool _initialized = false;

  static tz.Location get _jakarta {
    if (!_initialized) {
      tz_data.initializeTimeZones();
      _initialized = true;
    }
    return tz.getLocation('Asia/Jakarta');
  }

  /// Converts a WIB wall-clock selection into an absolute UTC instant.
  static DateTime toUtc({
    required int year,
    required int month,
    required int day,
    required int hour,
    required int minute,
  }) {
    return tz.TZDateTime(_jakarta, year, month, day, hour, minute).toUtc();
  }

  /// The WIB representation of an absolute instant (wire/DB value).
  static tz.TZDateTime fromInstant(DateTime instant) {
    return tz.TZDateTime.from(instant, _jakarta);
  }

  /// `dd/MM/yyyy HH:mm WIB` — the canonical auction timing display.
  static String formatDateTime(DateTime instant) {
    final wib = fromInstant(instant);
    String two(int value) => value.toString().padLeft(2, '0');
    return '${two(wib.day)}/${two(wib.month)}/${wib.year} '
        '${two(wib.hour)}:${two(wib.minute)} WIB';
  }
}

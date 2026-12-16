import 'dart:convert';

import 'package:shared_preferences/shared_preferences.dart';

/// Durable record of in-flight / retryable creation intents.
///
/// Backs app-kill recovery: every intent (id, kind, payload snapshot, per-file
/// upload progress) is written to SharedPreferences so a process restart can
/// resume upload+create under the SAME idempotency key. Local media files are
/// staged under an app-owned directory keyed by intent id (see the lifecycle
/// manager); this store only holds the JSON records.
class CreationIntentStore {
  static const _prefsKey = 'creation_intents_v1';

  Future<List<Map<String, dynamic>>> loadAll() async {
    final prefs = await SharedPreferences.getInstance();
    final raw = prefs.getString(_prefsKey);
    if (raw == null || raw.isEmpty) return const [];
    try {
      final decoded = jsonDecode(raw);
      if (decoded is List) {
        return [
          for (final e in decoded)
            if (e is Map<String, dynamic>) e,
        ];
      }
      return const [];
    } catch (_) {
      // Corrupt store must not brick startup — drop and start clean.
      await prefs.remove(_prefsKey);
      return const [];
    }
  }

  Future<void> saveAll(List<Map<String, dynamic>> records) async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_prefsKey, jsonEncode(records));
  }
}

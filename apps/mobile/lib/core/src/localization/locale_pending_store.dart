import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Single-use device-level locale chosen before any account exists.
///
/// Written by guest language selection. Only the FIRST account whose server
/// preference is still NULL may adopt it (a later boot stage owns that
/// decision); an established server preference discards it instead. Never
/// shared between accounts.
///
/// Stored under this unchanged key as a JSON envelope
/// `{"v":2,"code":"en","intent":"<id>"}`. A legacy raw code is migrated on
/// first read without losing the intent.
const String kAnonLocalePreferenceKey = 'anon_locale_v1';

/// Per-account explicit locale intents not yet confirmed on the server.
///
/// JSON object of `{userId: languageCode}`. Each account owns only its own
/// entry; logout never deletes entries. Survives app kill and offline gaps.
const String kPendingLocaleMapKey = 'pending_locale_map_v1';

/// Canonical account locale codes. Anything else falls back to `id` at the
/// call site and is never persisted here.
bool isCanonicalLocaleCode(String code) => code == 'id' || code == 'en';

/// A guest locale value plus the identity of that exact write.
///
/// The code alone is not enough: the same guest may choose `en` twice, and the
/// later write is a new intent that an older boot request must not consume.
typedef AnonymousLocaleIntent = ({String code, String intentId});

/// A per-account pending locale value plus the identity of that exact write.
///
/// Pending values live in the existing per-user map. The identity is what lets
/// a confirmed PATCH clear only the intent it actually sent, even when the
/// user re-selects the same language code while the request is in flight.
typedef PendingLocaleIntent = ({String code, String intentId});

/// Durable store for explicit locale intents (B5.1-B T4, Stage 3A).
///
/// Two concepts, two keys, no cross-reads:
/// - anonymous (guest) intent: [saveAnonymous] / [consumeAnonymous];
/// - authenticated per-account intent: [savePending] / [readPending].
///
/// All mutations run serialized through this instance's async mutex so
/// concurrent read-modify-write cycles cannot drop another account's entry.
/// Production code MUST resolve the single app-scoped instance via
/// [localePendingStoreProvider] — a privately constructed instance does not
/// share the mutex. (A static mutex was rejected: widget tests run each
/// case in its own FakeAsync zone, so process-wide static chain state leaks
/// across tests; provider scoping gives each test a fresh chain while the
/// app keeps exactly one.)
/// Corrupt payloads are dropped (fail closed to "no intent") instead of
/// bricking startup.
class LocalePendingStore {
  /// Serializes every read-modify-write cycle in this instance.
  ///
  /// Dart runs one isolate here, but awaits between read and write still let
  /// two callers interleave. Chaining onto [_tail] makes each cycle atomic
  /// against the others. Failures never break the chain.
  Future<void> _tail = Future<void>.value();

  Future<T> _serialized<T>(Future<T> Function() fn) {
    final next = _tail.then((_) => fn());
    _tail = next.then((_) {}, onError: (_) {});
    return next;
  }

  int _anonIntentSequence = 0;
  int _pendingIntentSequence = 0;

  String _newAnonIntentId() {
    _anonIntentSequence++;
    return '${DateTime.now().microsecondsSinceEpoch}-a$_anonIntentSequence';
  }

  String _newPendingIntentId() {
    _pendingIntentSequence++;
    return '${DateTime.now().microsecondsSinceEpoch}-p$_pendingIntentSequence';
  }

  String _encodeAnonymousIntent(AnonymousLocaleIntent intent) =>
      jsonEncode({'v': 2, 'code': intent.code, 'intent': intent.intentId});

  /// Parses the current envelope or the legacy raw-code format.
  ///
  /// A parsed value without an identity is legacy (or an older envelope) and
  /// is migrated by [readAnonymousIntent] without deleting the intent.
  ({String code, String? intentId})? _parseAnonymousRaw(String? raw) {
    if (raw == null) return null;
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return null;

    Object? decoded;
    try {
      decoded = jsonDecode(trimmed);
    } catch (_) {
      decoded = null;
    }
    if (decoded is Map) {
      final rawCode = decoded['code'];
      if (rawCode is! String) return null;
      final code = rawCode.trim().toLowerCase();
      if (!isCanonicalLocaleCode(code)) return null;
      final rawIntent = decoded['intent'];
      final intentId = rawIntent is String ? rawIntent.trim() : '';
      return (code: code, intentId: intentId.isEmpty ? null : intentId);
    }

    // Legacy flat value (`en`) or a JSON string. Preserve the intent; the
    // identity is minted and persisted by readAnonymousIntent.
    final legacyCode = decoded is String
        ? decoded.trim().toLowerCase()
        : trimmed.toLowerCase();
    if (!isCanonicalLocaleCode(legacyCode)) return null;
    return (code: legacyCode, intentId: null);
  }

  /// Stores a guest (pre-login) choice. Single-use; overwritten by the next
  /// guest choice. Every write gets a fresh intent identity, even when the
  /// language code is unchanged. Invalid codes are ignored.
  Future<void> saveAnonymous(String languageCode) {
    final code = languageCode.trim().toLowerCase();
    if (!isCanonicalLocaleCode(code)) return Future<void>.value();
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(
        kAnonLocalePreferenceKey,
        _encodeAnonymousIntent((code: code, intentId: _newAnonIntentId())),
      );
    });
  }

  /// Reads the guest choice plus the identity of that exact write.
  ///
  /// A legacy raw-code payload is migrated in place to the envelope format
  /// (same key, same code) so later conditional consumption can distinguish
  /// it from a subsequent guest write. Null when absent/invalid.
  Future<AnonymousLocaleIntent?> readAnonymousIntent() {
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final parsed = _parseAnonymousRaw(
        prefs.getString(kAnonLocalePreferenceKey),
      );
      if (parsed == null) return null;
      final existing = parsed.intentId;
      if (existing != null) {
        return (code: parsed.code, intentId: existing);
      }
      final intent = (code: parsed.code, intentId: _newAnonIntentId());
      await prefs.setString(
        kAnonLocalePreferenceKey,
        _encodeAnonymousIntent(intent),
      );
      return intent;
    });
  }

  /// Reads the guest choice without consuming it. Null when absent/invalid.
  Future<String?> readAnonymous() async => (await readAnonymousIntent())?.code;

  /// Atomically reads and deletes the guest choice. The second call always
  /// yields null: anonymous intent can be adopted at most once and never
  /// leaks to a second account.
  Future<String?> consumeAnonymous() {
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final raw = prefs.getString(kAnonLocalePreferenceKey);
      await prefs.remove(kAnonLocalePreferenceKey);
      return _parseAnonymousRaw(raw)?.code;
    });
  }

  /// Atomically consumes the guest choice only when BOTH its code and its
  /// exact write identity still match [expected].
  ///
  /// A newer guest write with the same code has a different identity and is
  /// deliberately retained. A legacy payload without an identity is never
  /// consumed here (readAnonymousIntent migrates it first).
  Future<bool> consumeAnonymousIfIntent(AnonymousLocaleIntent expected) {
    final code = expected.code.trim().toLowerCase();
    final intentId = expected.intentId.trim();
    if (!isCanonicalLocaleCode(code) || intentId.isEmpty) {
      return Future<bool>.value(false);
    }
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final current = _parseAnonymousRaw(
        prefs.getString(kAnonLocalePreferenceKey),
      );
      if (current == null || current.intentId == null) return false;
      if (current.code != code || current.intentId != intentId) return false;
      await prefs.remove(kAnonLocalePreferenceKey);
      return true;
    });
  }

  /// Records an explicit choice for [userId], preserving every other
  /// account's entry. Every write gets a fresh pending identity, even when the
  /// language code is unchanged. Invalid codes are ignored.
  Future<void> savePending(String userId, String languageCode) {
    final code = languageCode.trim().toLowerCase();
    if (userId.isEmpty || !isCanonicalLocaleCode(code)) {
      return Future<void>.value();
    }
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final map = _readMap(prefs);
      map[userId] = _encodeAnonymousIntent((
        code: code,
        intentId: _newPendingIntentId(),
      ));
      await prefs.setString(kPendingLocaleMapKey, jsonEncode(map));
    });
  }

  /// Returns only [userId]'s pending choice. Never exposes another account.
  Future<String?> readPending(String userId) async =>
      (await readPendingIntent(userId))?.code;

  /// Returns the pending code plus the identity of that exact write.
  ///
  /// Legacy `{userId: code}` entries are migrated in place on first read. The
  /// per-user ownership key and the pending value are preserved.
  Future<PendingLocaleIntent?> readPendingIntent(String userId) {
    if (userId.isEmpty) return Future<PendingLocaleIntent?>.value();
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final map = _readMap(prefs);
      final parsed = _parseAnonymousRaw(map[userId]);
      if (parsed == null) return null;
      final existing = parsed.intentId;
      if (existing != null) {
        return (code: parsed.code, intentId: existing);
      }
      final intent = (
        code: parsed.code,
        intentId: _newPendingIntentId(),
      );
      map[userId] = _encodeAnonymousIntent(intent);
      await prefs.setString(kPendingLocaleMapKey, jsonEncode(map));
      return intent;
    });
  }

  /// Deletes only [userId]'s entry. Never touches other accounts; never called
  /// on logout.
  Future<void> clearPending(String userId) {
    if (userId.isEmpty) return Future<void>.value();
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final map = _readMap(prefs);
      if (map.remove(userId) == null) return;
      await prefs.setString(kPendingLocaleMapKey, jsonEncode(map));
    });
  }

  /// Atomically removes [userId]'s pending entry only when its code and exact
  /// write identity still match [expected].
  ///
  /// This is the only clear used after a confirmed PATCH. A newer selection
  /// with the same code has a different identity and is retained.
  Future<bool> clearPendingIfIntent(
    String userId,
    PendingLocaleIntent expected,
  ) {
    final code = expected.code.trim().toLowerCase();
    final intentId = expected.intentId.trim();
    if (userId.isEmpty ||
        !isCanonicalLocaleCode(code) ||
        intentId.isEmpty) {
      return Future<bool>.value(false);
    }
    return _serialized(() async {
      final prefs = await SharedPreferences.getInstance();
      final map = _readMap(prefs);
      final current = _parseAnonymousRaw(map[userId]);
      if (current == null || current.intentId == null) return false;
      if (current.code != code || current.intentId != intentId) return false;
      map.remove(userId);
      await prefs.setString(kPendingLocaleMapKey, jsonEncode(map));
      return true;
    });
  }

  /// Decodes the pending map, preserving legacy codes and envelope values.
  /// Invalid entries and corrupt payloads fail closed.
  Map<String, String> _readMap(SharedPreferences prefs) {
    final raw = prefs.getString(kPendingLocaleMapKey);
    if (raw == null || raw.isEmpty) return <String, String>{};
    try {
      final decoded = jsonDecode(raw);
      if (decoded is! Map) {
        unawaited(prefs.remove(kPendingLocaleMapKey));
        return <String, String>{};
      }
      final out = <String, String>{};
      decoded.forEach((key, value) {
        if (key is String && key.isNotEmpty && value is String) {
          if (_parseAnonymousRaw(value) != null) out[key] = value;
        }
      });
      return out;
    } catch (_) {
      unawaited(prefs.remove(kPendingLocaleMapKey));
      return <String, String>{};
    }
  }
}

/// Single app-scoped [LocalePendingStore].
///
/// The instance (and therefore its serialization mutex) lives as long as
/// the provider scope: exactly one for the running app, a fresh one per
/// widget test. All production locale-intent reads/writes go through here.
final localePendingStoreProvider = Provider<LocalePendingStore>((ref) {
  return LocalePendingStore();
});

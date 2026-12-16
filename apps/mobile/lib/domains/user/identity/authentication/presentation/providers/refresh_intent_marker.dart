import 'dart:convert';

import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_local_storage_service.dart';

/// Explicit inspection outcome for the refresh-intent marker (R2-a).
///
/// The marker answers exactly one question: does the currently stored
/// refresh token still carry an unresolved refresh intent? It never
/// authorizes, identifies, or publishes anything — the caller decides.
enum RefreshIntentInspection {
  /// A decodable marker exists and its snapshot is exactly the currently
  /// stored refresh token. The token's consumption status is unknown and
  /// it must not be POSTed again.
  match,

  /// A decodable marker exists but its snapshot differs from the currently
  /// stored refresh token (including when no refresh token is stored).
  /// The marker refers to a superseded value and triggers nothing.
  mismatch,

  /// No marker value is stored. This proves nothing about any token:
  /// absence is not evidence of safety, only of no recorded intent.
  markerAbsent,

  /// A marker value is stored but cannot be decoded. Treated as suspect
  /// material, never as absent.
  corrupt,

  /// Reading the marker or the current refresh token failed (storage
  /// error or unexpected throw). Deliberately distinct from [markerAbsent]:
  /// an unreadable store must fail closed, never be read as empty.
  storageReadFailure,
}

/// Durable refresh-intent marker (R2-a foundation).
///
/// A single opaque secure-storage key holding a JSON snapshot of the exact
/// refresh token a refresh POST is about to consume. Its only purpose is
/// crash recovery: after process death, boot inspection can tell whether
/// the stored token may already have been consumed server-side.
///
/// Lifecycle contract (enforced by construction, not by convention):
/// - The ONLY mutation is [recordIntent] (overwrite), called by the refresh
///   lease holder immediately before POST dispatch. There is deliberately
///   NO delete/clear API on this type: cleanup decisions (never on
///   quarantine completion, never at `beginTransition`) belong to a later
///   integration slice that can reason about cross-era ownership. A missing
///   marker proves nothing; a matching marker forces fail-closed handling.
/// - No readback verification is performed after the write: a same-process
///   readback cannot prove crash durability, so asserting it would be a
///   false guarantee. Correctness comes from fail-closed inspection, not
///   from acknowledged writes.
/// - No logging: this type never logs, so token material can never leak
///   into logs. Error results carry fixed generic messages only.
/// - No fuzzy comparison: byte-exact equality or nothing.
class RefreshIntentMarker {
  /// Creates a marker over [storage] using only the generic secure-string
  /// boundary. No credential keys are touched directly and no new storage
  /// keys are introduced outside this module's single key.
  RefreshIntentMarker({required ILocalStorageService storage})
    : _storage = storage;

  /// The single global marker slot. A distinct key from every credential
  /// key; holding at most one snapshot is sufficient because only the
  /// currently stored refresh token can ever be POSTed again.
  static const String markerKey = 'refresh_intent_marker';

  /// Envelope version for forward-compatible decoding. Unknown versions
  /// decode as corrupt (fail closed) rather than guessed.
  static const int _envelopeVersion = 1;

  final ILocalStorageService _storage;

  /// Records the intent to POST [refreshToken] by overwriting the marker
  /// slot with its exact snapshot.
  ///
  /// The token is treated as an opaque exact string: leading/trailing
  /// whitespace is rejected as invalid input instead of being silently
  /// normalized, so the marker can never diverge from the bytes actually
  /// sent to the backend. Empty input is likewise rejected.
  /// The caller MUST NOT dispatch the refresh POST when this returns an
  /// error: without a recorded intent a crash would leave consumption
  /// status unknowable with no recovery signal.
  Future<Result<void>> recordIntent({required String refreshToken}) async {
    if (refreshToken.isEmpty || refreshToken != refreshToken.trim()) {
      return Result<void>.error('Refresh intent input is invalid');
    }
    final payload = jsonEncode({'v': _envelopeVersion, 'token': refreshToken});
    try {
      final result = await _storage.setSecureString(markerKey, payload);
      // Fixed generic message: the token must never appear in errors.
      if (result.isError) {
        return Result<void>.error('Refresh intent could not be recorded');
      }
      return Result<void>.success(null);
    } catch (_) {
      return Result<void>.error('Refresh intent could not be recorded');
    }
  }

  /// Inspects the marker against the currently stored refresh token.
  ///
  /// Boot-recovery entry point: answers whether the live credential still
  /// carries an unresolved refresh intent. Preserved unchanged for the
  /// R2-b boot quarantine path.
  ///
  /// Read-only: never mutates storage, never converts a storage failure
  /// into an outcome that would permit reuse. Comparison is exact: no
  /// trimming or normalization is applied to either side.
  Future<RefreshIntentInspection> inspect() async {
    final String? raw;
    try {
      final markerRes = await _storage.getSecureString(markerKey);
      if (markerRes.isError) {
        return RefreshIntentInspection.storageReadFailure;
      }
      raw = markerRes.data;
    } catch (_) {
      return RefreshIntentInspection.storageReadFailure;
    }
    if (raw == null || raw.isEmpty) {
      return RefreshIntentInspection.markerAbsent;
    }
    final snapshot = _decodeSnapshot(raw);
    if (snapshot == null) {
      return RefreshIntentInspection.corrupt;
    }
    String? current;
    try {
      final currentRes = await _storage.readHiShumiRefreshToken();
      if (currentRes.isError) {
        return RefreshIntentInspection.storageReadFailure;
      }
      current = currentRes.data;
    } catch (_) {
      return RefreshIntentInspection.storageReadFailure;
    }
    if (current == null || current.isEmpty) {
      // No stored token to be suspect: nothing can be replayed.
      // Mismatch (not absent): a marker was recorded, it just matches
      // nothing live.
      return RefreshIntentInspection.mismatch;
    }
    return current == snapshot
        ? RefreshIntentInspection.match
        : RefreshIntentInspection.mismatch;
  }

  /// Inspects the marker against an explicit candidate token (R2-c).
  ///
  /// Runtime entry point: answers whether [refreshToken] itself — the exact
  /// bytes the caller is about to record and POST — already carries an
  /// unresolved refresh intent. Unlike [inspect], which re-reads the live
  /// credential from storage, this never touches credential storage: the
  /// decision is made on the bytes actually sent, so it cannot observe a
  /// different value than the POST input.
  ///
  /// The caller must pass the identical value to [recordIntent] and to the
  /// POST dispatch, with no credential re-read in between.
  ///
  /// Read-only: reads only the marker slot, never mutates anything.
  /// Input validity mirrors [recordIntent] (empty or whitespace-padded
  /// input is refused without normalization); a refused candidate fails
  /// closed as [RefreshIntentInspection.corrupt] so it can never be POSTed.
  /// Comparison is byte-exact.
  Future<RefreshIntentInspection> inspectToken({
    required String refreshToken,
  }) async {
    if (refreshToken.isEmpty || refreshToken != refreshToken.trim()) {
      return RefreshIntentInspection.corrupt;
    }
    final String? raw;
    try {
      final markerRes = await _storage.getSecureString(markerKey);
      if (markerRes.isError) {
        return RefreshIntentInspection.storageReadFailure;
      }
      raw = markerRes.data;
    } catch (_) {
      return RefreshIntentInspection.storageReadFailure;
    }
    if (raw == null || raw.isEmpty) {
      return RefreshIntentInspection.markerAbsent;
    }
    final snapshot = _decodeSnapshot(raw);
    if (snapshot == null) {
      return RefreshIntentInspection.corrupt;
    }
    return snapshot == refreshToken
        ? RefreshIntentInspection.match
        : RefreshIntentInspection.mismatch;
  }

  /// Decodes a marker envelope to its token snapshot, or null when the
  /// value is missing, malformed, versioned unknown, or token-less.
  /// Never throws.
  static String? _decodeSnapshot(String raw) {
    try {
      final decoded = jsonDecode(raw);
      if (decoded is! Map<String, dynamic>) return null;
      if (decoded['v'] != _envelopeVersion) return null;
      final token = decoded['token'];
      if (token is! String || token.isEmpty) return null;
      return token;
    } catch (_) {
      return null;
    }
  }
}

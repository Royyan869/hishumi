/// Global User Verification (KYC) Provider
///
/// One user-scoped status authority backed by the canonical verification API.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/verification/data/remote/verification_datasource.dart';
import 'package:hishumi/domains/user/identity/verification/data/repositories/user_verification_repository.dart';
import 'package:hishumi/domains/user/identity/verification/domain/entities/user_verification_status.dart';

// =============================================================================
// STATE
// =============================================================================

/// Fetch lifecycle of the canonical verification status.
///
/// This is deliberately separate from [UserVerificationStatus]: the
/// backend lifecycle has eight business states, while the client also needs
/// to represent "not checked yet", "checking", and "request failed".
enum UserVerificationFetchState { unknown, loading, success, failure }

/// Global user verification state.
///
/// One canonical representation:
/// - [fetchState] answers "do we know the status?"
/// - [status] is authoritative only when [fetchState] is success; a
///   loading/failure state may retain the last known status for display.
/// - [isVerified] is derived from success + approved; it is never an
///   independently mutable flag.
class UserVerificationState {
  final UserVerificationFetchState fetchState;
  final UserVerificationStatus? status;
  final String? rejectionReason;
  final String? errorMessage;
  final String? errorCode;
  final List<Map<String, dynamic>> documents;

  const UserVerificationState._({
    required this.fetchState,
    this.status,
    this.rejectionReason,
    this.errorMessage,
    this.errorCode,
    this.documents = const [],
  });

  /// Not checked yet, or the authenticated identity changed.
  const UserVerificationState.unknown()
    : this._(fetchState: UserVerificationFetchState.unknown);

  /// A status request is in flight and no successful status is known yet.
  const UserVerificationState.loading({
    UserVerificationStatus? status,
    String? rejectionReason,
    List<Map<String, dynamic>> documents = const [],
  }) : this._(
         fetchState: UserVerificationFetchState.loading,
         status: status,
         rejectionReason: rejectionReason,
         documents: documents,
       );

  /// The backend returned an authoritative lifecycle status.
  const UserVerificationState.success({
    required UserVerificationStatus status,
    String? rejectionReason,
    List<Map<String, dynamic>> documents = const [],
    String? errorMessage,
    String? errorCode,
  }) : this._(
         fetchState: UserVerificationFetchState.success,
         status: status,
         rejectionReason: rejectionReason,
         documents: documents,
         errorMessage: errorMessage,
         errorCode: errorCode,
       );

  /// The status request failed and no authoritative status is known.
  const UserVerificationState.failure({
    UserVerificationStatus? status,
    String? rejectionReason,
    List<Map<String, dynamic>> documents = const [],
    String? errorMessage,
    String? errorCode,
  }) : this._(
         fetchState: UserVerificationFetchState.failure,
         status: status,
         rejectionReason: rejectionReason,
         documents: documents,
         errorMessage: errorMessage,
         errorCode: errorCode,
       );

  bool get isLoading => fetchState == UserVerificationFetchState.loading;

  /// True only when the backend status was fetched successfully.
  bool get isResolved => fetchState == UserVerificationFetchState.success;

  bool get isFailure => fetchState == UserVerificationFetchState.failure;

  /// Payout authority comes from the canonical lifecycle status, not from a
  /// second mutable boolean.
  bool get isVerified =>
      isResolved && status == UserVerificationStatus.approved;

  /// Ends a loading operation while preserving the last known status.
  UserVerificationState withError(String? message, {String? code}) {
    final currentStatus = status;
    if (currentStatus == null) {
      return UserVerificationState.failure(
        rejectionReason: rejectionReason,
        documents: documents,
        errorMessage: message,
        errorCode: code,
      );
    }
    return UserVerificationState.success(
      status: currentStatus,
      rejectionReason: rejectionReason,
      documents: documents,
      errorMessage: message,
      errorCode: code,
    );
  }

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is UserVerificationState &&
          runtimeType == other.runtimeType &&
          fetchState == other.fetchState &&
          status == other.status &&
          rejectionReason == other.rejectionReason &&
          errorMessage == other.errorMessage &&
          errorCode == other.errorCode &&
          documents.length == other.documents.length;

  @override
  int get hashCode =>
      fetchState.hashCode ^
      status.hashCode ^
      rejectionReason.hashCode ^
      errorMessage.hashCode ^
      errorCode.hashCode ^
      documents.length.hashCode;
}

// =============================================================================
// NOTIFIER
// =============================================================================

/// Global user verification notifier.
///
/// The status endpoint is the single client source of truth. The notifier:
/// - resets to [UserVerificationState.unknown] when the authenticated
///   identity changes;
/// - single-flights status requests (no concurrent duplicate GETs);
/// - ignores responses from an older identity/request generation;
/// - preserves a previously resolved status when a refresh fails.
class UserVerificationNotifier extends Notifier<UserVerificationState> {
  int _generation = 0;
  Future<void>? _inFlight;

  @override
  UserVerificationState build() {
    // Identity-scoped authority: the canonical session binding (user +
    // generation) is the single session decision. An account switch, a
    // same-user relogin (new generation), or a logout must never inherit
    // the previous user's verification state.
    ref.watch(sessionBindingProvider);
    _generation++;
    _inFlight = null;
    return const UserVerificationState.unknown();
  }

  /// Loads the status only when it is not already known.
  Future<void> ensureLoaded() {
    if (state.isResolved && state.status != null) {
      return Future.value();
    }
    return loadStatus();
  }

  /// Explicit retry after an unresolved request failure.
  Future<void> retry() => loadStatus(force: true);

  /// Load the canonical global user verification status.
  ///
  /// [force] bypasses the "already resolved" short-circuit for an explicit
  /// refresh. A failed forced refresh never overwrites a previously resolved
  /// status.
  Future<void> loadStatus({bool force = false}) {
    final inFlight = _inFlight;
    if (inFlight != null) {
      return inFlight;
    }
    if (!force && state.isResolved && state.status != null) {
      return Future.value();
    }

    final generation = _generation;
    final future = _loadStatus(generation);
    _inFlight = future;
    return future.whenComplete(() {
      if (identical(_inFlight, future)) {
        _inFlight = null;
      }
    });
  }

  Future<void> _loadStatus(int generation) async {
    final previous = state;

    // Session not ready: never send a protected KYC request without a
    // committed binding. Fails closed without touching the network, so no
    // anonymous 401 can be mistaken for a business status and no wrong
    // identity token can be attached.
    final binding = ref.read(sessionBindingProvider);
    if (binding == null) {
      state = UserVerificationState.failure(
        status: previous.status,
        rejectionReason: previous.rejectionReason,
        documents: previous.documents,
        errorMessage: 'Session not ready',
        errorCode: 'SESSION_NOT_READY',
      );
      return;
    }

    // Only show the neutral loading state when there is no known status to
    // keep displaying. A background refresh keeps the resolved state.
    if (previous.status == null) {
      state = UserVerificationState.loading(
        rejectionReason: previous.rejectionReason,
        documents: previous.documents,
      );
    }

    final repository = ref.read(userVerificationRepositoryProvider);
    final result = await repository.getVerificationStatus();

    // A response from an older identity (or an older generation) is stale.
    if (generation != _generation) {
      return;
    }

    result.fold(
      (error) {
        if (previous.isResolved && previous.status != null) {
          // Preserve the last known status for display, but mark it stale:
          // a failed refresh must never be presented as a fresh result.
          state = UserVerificationState.success(
            status: previous.status!,
            rejectionReason: previous.rejectionReason,
            documents: previous.documents,
            errorMessage: error,
            errorCode: result.errorCode,
          );
          return;
        }
        state = UserVerificationState.failure(
          status: previous.status,
          rejectionReason: previous.rejectionReason,
          documents: previous.documents,
          errorMessage: error,
          errorCode: result.errorCode,
        );
      },
      (data) {
        state = UserVerificationState.success(
          status: data.status,
          rejectionReason: data.rejectionReason,
          documents: data.documents,
        );
      },
    );
  }

  /// Submit KYC documents (KTP + selfie atomically).
  Future<bool> submitKYC({
    required String fullName,
    required String nationalId,
    required String ktpStorageKey,
    required String selfieStorageKey,
  }) async {
    // Session not ready: never send a protected KYC request without a
    // committed binding.
    final binding = ref.read(sessionBindingProvider);
    if (binding == null) {
      state = state.withError(
        'Session not ready',
        code: 'SESSION_NOT_READY',
      );
      return false;
    }

    state = UserVerificationState.loading(
      status: state.status,
      rejectionReason: state.rejectionReason,
      documents: state.documents,
    );

    final repository = ref.read(userVerificationRepositoryProvider);
    final result = await repository.submitKYC(
      fullName: fullName,
      nationalId: nationalId,
      ktpStorageKey: ktpStorageKey,
      selfieStorageKey: selfieStorageKey,
    );

    if (result.isError) {
      // Preserve the backend's machine-readable code (e.g.
      // EMAIL_VERIFICATION_REQUIRED, ACCOUNT_SUSPENDED, ACCOUNT_BANNED) so
      // the screen can branch to the existing email-verification gate or a
      // blocking dialog instead of falling back to a generic snackbar.
      state = state.withError(result.error, code: result.errorCode);
      return false;
    }

    // Refresh status after submission. The result is a real lifecycle change
    // (pending_review), so the previous resolved value must be replaced.
    await loadStatus(force: true);
    return true;
  }

  /// Delete document (unsupported by the backend contract).
  Future<bool> deleteDocument(String documentId) async {
    state = UserVerificationState.loading(
      status: state.status,
      rejectionReason: state.rejectionReason,
      documents: state.documents,
    );
    Result<void> result;
    try {
      final repository = ref.read(userVerificationRepositoryProvider);
      result = await repository.deleteDocument(documentId);
    } on UnsupportedError catch (e) {
      state = state.withError(e.message?.toString() ?? e.toString());
      return false;
    }

    return result.fold(
      (error) {
        state = state.withError(error);
        return false;
      },
      (_) {
        loadStatus(force: true);
        return true;
      },
    );
  }

  /// Reset state (identity change safety / explicit teardown).
  void reset() {
    _generation++;
    _inFlight = null;
    state = const UserVerificationState.unknown();
  }
}

// =============================================================================
// PROVIDERS
// =============================================================================

/// V2 Datasource provider.
final verificationDatasourceProvider = Provider<VerificationDatasource>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  return VerificationDatasource(apiClient);
});

/// V2 Repository provider.
final userVerificationRepositoryProvider = Provider<UserVerificationRepository>(
  (ref) {
    final datasource = ref.watch(verificationDatasourceProvider);
    final logger = ref.watch(loggerServiceProvider);
    return UserVerificationRepository(datasource: datasource, logger: logger);
  },
);

/// V2 Notifier provider. The status is fetched by the screens/dialog that
/// need it via `ensureLoaded()`; no hidden auto-load provider exists.
final userVerificationNotifierProvider =
    NotifierProvider<UserVerificationNotifier, UserVerificationState>(
      UserVerificationNotifier.new,
      dependencies: [userVerificationRepositoryProvider, sessionBindingProvider],
    );

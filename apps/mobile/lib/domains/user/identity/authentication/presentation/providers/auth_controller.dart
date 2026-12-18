import 'dart:async';
import 'dart:convert';
import 'dart:ui' show Locale;
import 'package:flutter/foundation.dart' show visibleForTesting;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:firebase_auth/firebase_auth.dart';
import 'package:hishumi/core/core.dart';
import '../../domain/entities/account_status.dart';
import '../../domain/entities/auth_failure.dart';
import '../../domain/entities/firebase_principal.dart';
// R4.3: Import data layer providers instead of constructing inline
import 'package:hishumi/domains/user/identity/authentication/data/auth_providers.dart'
    as auth_data
    show authRepositoryProvider, authApiDatasourceProvider;import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show avatarCacheServiceProvider, userSyncServiceProvider;
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show profileViewDataProvider;
import 'package:hishumi/domains/user/profile/data/services/user_sync_service.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart'
    show LocalePatchResult, kTermsDocumentVersion;
import 'package:hishumi/domains/system/notification/data/notification_providers.dart'
    show fcmServiceProvider;
import 'credential_gate.dart';
import 'interceptor_refresh_handler.dart';
import 'refresh_coordinator.dart';
import 'refresh_intent_marker.dart';
import 'request_ownership.dart';

/// Origin of a backend sync.
///
/// Product analytics treats these differently: `login` is reserved for an
/// authentication the USER explicitly performed. A session restored from
/// storage or re-read on resume is NOT a login — it is reported through a
/// distinct lifecycle event so login counts stay truthful.
enum AuthSyncOrigin {
  /// Explicit user authentication (email/password or Google).
  userLogin,

  /// Explicit user registration exchange.
  userSignup,

  /// An existing session was restored without an explicit user login.
  sessionRestore,

  /// The live session was re-read/refreshed without a new user login.
  sessionRefresh,
}

/// PASS 2A / F1 — structured classification of a failed backend auth-sync
/// call (POST /api/v1/auth/firebase/exchange, GET /users/me).
///
/// Free-text message matching drifts silently whenever the backend's
/// wording changes and was already wrong on day one: the backend's actual
/// messages ("Invalid or expired Firebase token", "Account has been
/// deleted") never matched the Firebase-SDK-shaped substrings the old
/// matcher looked for ('invalid token', 'user deleted'), so both cases fell
/// through to a generic, indefinitely-retryable [AuthSyncErrorKind.backendFailure].
///
/// The backend's machine-readable `errorCode`/`statusCode` (see
/// backend/internal/identity/auth/delivery/http/auth_handler.go) are the
/// PRIMARY signal here and take priority whenever present.
enum AuthSyncErrorKind {
  /// Firebase ID token itself is invalid/expired (backend `INVALID_TOKEN`,
  /// HTTP 401). The client-side Firebase session can no longer be trusted
  /// — force signOut.
  identityInvalid,

  /// The account no longer exists (backend `ACCOUNT_DELETED`, HTTP 403).
  /// Force signOut — there is nothing left to sync against.
  accountDeleted,

  /// The account exists but is suspended/banned/inactive (backend
  /// `ACCOUNT_INACTIVE`, HTTP 403). This is NOT a transient backend outage
  /// and must not be auto-retried; it also does not force a Firebase
  /// signOut (mirrors the mid-session [AuthStateAccountRestricted] gate
  /// elsewhere, which likewise never signs the user out).
  accountInactive,

  /// D2 HARD GATE: backend rejected the exchange because the presented
  /// Firebase identity's email is not verified (`EMAIL_NOT_VERIFIED`,
  /// HTTP 403). This is a business-flow decision with its own UI (the
  /// verify-email screen) — NOT a degraded backend state (INV-7: splash
  /// degraded is reserved for infrastructure failures only).
  pendingEmailVerification,

  /// D4: backend rejected the exchange because the email's account row is
  /// already bound to a DIFFERENT Firebase UID (`IDENTITY_CONFLICT`,
  /// HTTP 409). Two Firebase identities claiming one account is a canonical
  /// anomaly — terminal for this session; forces a clean sign-out. Never
  /// auto-retried and never silently re-bound (no fallback exists).
  identityConflict,

  /// 3A: backend rejected the exchange because the presented Terms
  /// acceptance is missing or stale while an active version is configured
  /// (`TERMS_ACCEPTANCE_REQUIRED` / `TERMS_VERSION_MISMATCH`, HTTP 422).
  /// Terminal business rejection with its own UI — never a degraded
  /// backend state, never a sign-out (the Firebase identity stays so the
  /// user can retry after accepting the current Terms).
  termsAcceptanceRequired,

  /// Transient network/server issue (timeout, 5xx, no connection) — terminal
  /// degraded state. Recovery is explicit via manual retryBackendSync().
  backendUnavailable,

  /// Backend rejected the request for another reason (validation, business
  /// rule, etc). Terminal degraded state, not an identity or availability
  /// problem.
  backendFailure,
}

/// D2-A — Minimal explicit operation intent for listener coordination.
/// _isGoogleSigningIn remains separate (UI re-entrancy).
sealed class AuthIntent {
  const AuthIntent();
}

class EmailLoginIntent extends AuthIntent {
  const EmailLoginIntent();
}

class EmailSignupIntent extends AuthIntent {
  const EmailSignupIntent(this.username);
  final String username;
}

class GoogleLoginIntent extends AuthIntent {
  const GoogleLoginIntent();
}

/// D1/D2 — Intent stored while the session is parked in the
/// pending-email-verification state. It carries everything the SINGLE
/// post-verification exchange needs:
/// - signup: the pending registration username (USERNAME_TAKEN retry path)
/// - mixed-provider (D1): the Google credential that hit
///   `account-exists-with-different-credential`, to be linked into the
///   verified identity after verification (one Firebase UID per human).
/// It is scoped to the Firebase UID + email it was created for, so a stale
/// intent can never attach to a different identity.
class PendingEmailVerificationIntent {
  const PendingEmailVerificationIntent({
    required this.email,
    required this.firebaseUid,
    this.username,
    this.googleCredential,
  });

  final String email;
  final String firebaseUid;
  final String? username;
  final AuthCredential? googleCredential;

  /// Whether this intent provably belongs to [user] (same UID AND same email).
  bool matches(User user) =>
      user.uid == firebaseUid &&
      (user.email ?? '').trim().toLowerCase() == email.trim().toLowerCase();
}

/// Outcome of [AuthController.completeProfile] — carries the backend's
/// canonical rejection back to the completion SURFACE instead of mutating the
/// global auth state, so the user corrects the username on the same screen
/// (backend = the single username authority, inline feedback, one language
/// shared with the registration form through the presentation resolver).
class ProfileCompletionOutcome {
  final bool success;

  /// Backend rejected the chosen username (USERNAME_TAKEN / RESERVED /
  /// INVALID_FORMAT / 409 race). Presentational — show inline, stay on the
  /// completion screen.
  final RegistrationUsernameFailure? usernameError;

  /// Transient/generic failure (unreachable backend, unexpected 4xx).
  /// State is preserved; the surface shows the message and the user may
  /// retry or use the Sign Out escape hatch.
  final AuthFailure? failureError;

  const ProfileCompletionOutcome.success()
    : success = true,
      usernameError = null,
      failureError = null;

  const ProfileCompletionOutcome.usernameRejected(this.usernameError)
    : success = false,
      failureError = null;

  const ProfileCompletionOutcome.failure(this.failureError)
    : success = false,
      usernameError = null;
}

/// Structured-first classification. See [AuthSyncErrorKind] for the
/// semantics of each outcome.
///
/// [errorCode]/[statusCode] should be threaded straight from the failing
/// [Result] (`result.errorCode`, `result.statusCode`) wherever one is
/// available. They will be `null` for raw Dart/Firebase-SDK exceptions
/// caught outside of an HTTP response, in which case this falls back to
/// free-text matching on [error].
///
/// Transport failures (the request never reached the backend) DO carry a
/// structured code — the mobile API layer's own, see
/// [isTransportFailureCode] — so they are classified structurally too, not by
/// looking for the word "network" in copy that is free to change.
AuthSyncErrorKind classifyAuthSyncError(
  String? error, {
  String? errorCode,
  int? statusCode,
}) {
  switch (errorCode) {
    case 'INVALID_TOKEN':
      return AuthSyncErrorKind.identityInvalid;
    case 'ACCOUNT_DELETED':
      return AuthSyncErrorKind.accountDeleted;
    case 'ACCOUNT_INACTIVE':
      return AuthSyncErrorKind.accountInactive;
    // D2 hard gate: the presented identity's email is not verified. Business
    // flow with its own screen — never a degraded backend state (INV-7).
    case 'EMAIL_NOT_VERIFIED':
      return AuthSyncErrorKind.pendingEmailVerification;
    // D4: the account row for this email is bound to a different Firebase
    // UID. Canonical anomaly — terminal, clean sign-out, no re-bind.
    case 'IDENTITY_CONFLICT':
      return AuthSyncErrorKind.identityConflict;
    // 3A: the backend (the acceptance authority) refused the exchange
    // because no/incompatible Terms acceptance was presented while an
    // active version is configured (`TERMS_ACCEPTANCE_REQUIRED` /
    // `TERMS_VERSION_MISMATCH`, HTTP 422). Terminal business rejection:
    // never auto-retried, never signed out — the user must accept the
    // current Terms (usually by updating the app) and retry explicitly.
    case 'TERMS_ACCEPTANCE_REQUIRED':
    case 'TERMS_VERSION_MISMATCH':
      return AuthSyncErrorKind.termsAcceptanceRequired;
  }

  // Transport failures: no HTTP response was ever produced, so there is no
  // backend code and no status code — the only machine-readable identity is
  // the transport code the API layer assigned.
  if (isTransportFailureCode(errorCode)) {
    return AuthSyncErrorKind.backendUnavailable;
  }

  // A 5xx with no matching structured code above is always a backend
  // outage, regardless of message wording.
  if (statusCode != null && statusCode >= 500) {
    return AuthSyncErrorKind.backendUnavailable;
  }

  // FALLBACK (legacy free-text matching): raw Firebase SDK exceptions and
  // transport-level failures never carry errorCode/statusCode since they
  // aren't HTTP responses.
  if (isIdentityErrorMessage(error)) return AuthSyncErrorKind.identityInvalid;
  if (isBackendUnavailableErrorMessage(error)) {
    return AuthSyncErrorKind.backendUnavailable;
  }
  return AuthSyncErrorKind.backendFailure;
}

/// 🔒 ERROR CLASSIFICATION (fallback, free-text): Determine if error is
/// identity-related. Used only when no structured `errorCode` is available
/// — see [classifyAuthSyncError] for the structured-first classification.
bool isIdentityErrorMessage(String? error) {
  if (error == null) return false;
  final lower = error.toLowerCase();

  // Identity errors - user's Firebase session is invalid
  // `no-current-user` / `no user currently signed in`: the User object's
  // underlying session is gone (account deleted out-of-band, token revoked
  // mid-flow). Recovery via "Coba Lagi" is impossible — the honest state is
  // a clean sign-out back to the welcome flow, NOT a degraded retry screen.
  return lower.contains('invalid token') ||
      lower.contains('token_expired') ||
      lower.contains('no user record') ||
      lower.contains('firebase_auth/unknown') ||
      lower.contains('user-not-found') ||
      lower.contains('user deleted') ||
      lower.contains('no-current-user') ||
      lower.contains('no user currently signed in') ||
      lower.contains('auth/invalid-credential');
}

/// 🔒 ERROR CLASSIFICATION (fallback, free-text): Determine if error is
/// backend unavailable. Used only when no structured `errorCode`/
/// `statusCode` is available — see [classifyAuthSyncError].
bool isBackendUnavailableErrorMessage(String? error) {
  if (error == null) return false;
  final lower = error.toLowerCase();

  // Backend unavailable errors - temporary issues
  return lower.contains('timeout') ||
      lower.contains('connection') ||
      lower.contains('network') ||
      lower.contains('500') ||
      lower.contains('502') ||
      lower.contains('503') ||
      lower.contains('504') ||
      lower.contains('socket') ||
      lower.contains('host lookup') ||
      lower.contains('connection refused');
}

/// Maps a backend-sync classification to the typed failure surfaced when the
/// failing operation has no more specific code of its own.
AuthFailure authFailureForSyncKind(AuthSyncErrorKind kind) {
  return switch (kind) {
    AuthSyncErrorKind.identityInvalid ||
    AuthSyncErrorKind.accountDeleted ||
    AuthSyncErrorKind.pendingEmailVerification => AuthFailure.sessionExpired,
    AuthSyncErrorKind.accountInactive => AuthFailure.accountNotActive,
    AuthSyncErrorKind.identityConflict => AuthFailure.identityConflict,
    AuthSyncErrorKind.backendUnavailable => AuthFailure.networkUnavailable,
    AuthSyncErrorKind.backendFailure => AuthFailure.backendSyncFailed,
    AuthSyncErrorKind.termsAcceptanceRequired =>
      AuthFailure.termsAcceptanceRequired,
  };
}

/// Authentication Controller - Owner of Auth State & Session
///
/// **PRIMARY RESPONSIBILITIES (BOUNDARIES):**
/// 1. AUTH: Firebase login/signup/signout, OAuth, provider linking (D1)
/// 2. SESSION: Backend sync, periodic validation, FCM cleanup
/// 3. STATE MACHINE: Emits states that router uses for decisions
///
/// **NOT THIS CONTROLLER'S RESPONSIBILITY:**
/// - ROUTE DECISIONS: Owned by goRouterProvider redirect logic
/// - PROFILE UI: Owned by profile feature
/// - APP ENTRY UI: Owned by onboarding feature (splash/welcome screens)
///
/// **DOMAIN SEPARATION:**
/// - Auth feature: Authentication state, session management
/// - Onboarding feature: Splash screen, welcome screen (app entry UI only)
/// - Profile feature: User profile data, settings UI
///
/// **SOURCE OF TRUTH (Single Source):**
/// - Identity (email, password, emailVerified): Firebase Auth (PRIMARY)
/// - Profile Data (username, bio, avatarUrl): PostgreSQL via Backend API /users/me
/// - Roles & Permissions: PostgreSQL via Backend API /users/me
///
/// **EMAIL VERIFICATION (D2 HARD GATE, design scope v2):**
/// - Signup → createUser + sendEmailVerification → AuthStatePendingEmailVerification
/// - Login with unverified email → AuthStatePendingEmailVerification
/// - The backend exchange happens ONLY after Firebase reports emailVerified
///   (INV-8: verify → exchange; there is no second path)
/// - EMAIL_NOT_VERIFIED from the backend routes to the verify-email screen —
///   it is a business decision, not a degraded server state (INV-7)
///
/// **STATE MACHINE FLOW (Prevents Premature Routing):**
/// 1. AuthStateInitial → Initial state
/// 2. AuthStateFirebaseAuthenticated → Firebase login succeeded (internal transition)
/// 3. AuthStateSyncingWithBackend → Backend sync in progress (NO redirect)
/// 4. AuthStateAuthenticated → Backend data loaded, router can NOW evaluate redirects
/// 5. AuthStateUnauthenticated → User logged out
/// 6. AuthStateError → Error occurred
/// 7. AuthStateRequiresProfileCompletion → Profile completion needed (router → /auth/complete-profile)
/// 8. AuthStatePendingEmailVerification → Email unverified (router → /auth/verify-email)
/// 9. AuthStateBackendFailure/BackendUnavailable → Degraded mode (router: no redirect)
///
/// **APP ENTRY ROUTING OWNER: goRouterProvider**
/// - Router watches authControllerProvider state
/// - Router's _handleAuthenticationRedirect() decides route based on state
/// - AuthController ONLY emits state, NEVER decides routes
///
/// Mengikuti DEVELOPMENT_STANDARDS_V1_ID.md:
/// - Interface-first design dengan dependency injection ✅
/// - Result pattern untuk error handling ✅
/// - Proper state management ✅
class AuthController extends Notifier<AuthState> {
  late final IAuthRepository _authRepository;
  late final ILoggerService _logger;
  late final IAnalyticsRepository _analytics;
  late final ILocalStorageService _localStorage;
  UserSyncService? _userSyncService; // Backend sync service for roles

  // 🔒 SECURITY FIX: Periodic session validation timer
  Timer? _sessionValidationTimer;

  // 🔐 AUTH PERSISTENCE FIX: Stream subscription for Firebase Auth state changes
  StreamSubscription<User?>? _authStateSubscription;

  // 🔧 SYNC FIX: Track if backend sync has been completed for current user
  // This prevents race condition where /users/me is called before /users/sync completes
  String? _syncedUserId;
  // 🔒 MUTEX: Prevent concurrent sync operations
  // Use Completable as a simple mutex lock
  Future<void>? _ongoingSync;

  // Phase 2A: Single credential gate for all HiShumi credential mutations.
  // Created once in [build] and never replaced: every gate operation shares
  // the same serial queue for the lifetime of this controller. The gate
  // owns no generation of its own — it observes the canonical session
  // generation owned by this controller.
  late final CredentialGate _credentialGate;

  /// The single credential gate owned by this controller.
  ///
  /// All future credential writers must go through this instance; no
  /// operation may construct its own gate.
  CredentialGate get credentialGate => _credentialGate;

  // Phase R1.1: Single app-wide refresh-consumption coordinator, owned by
  // this controller's lifecycle (same ownership shape as the credential
  // gate). Created once in [build] and never replaced. The coordinator
  // owns no session authority and no credentials — it only serializes
  // refresh-token consumption across owners (session bindings and the
  // boot-hydration owner). No operation may construct its own coordinator.
  late final RefreshCoordinator _refreshCoordinator;

  /// The single refresh-intent marker owned by this controller.
  ///
  /// Written only by refresh lease holders immediately before POST dispatch
  /// (interceptor-owned and boot-owned refreshes); read only by boot
  /// recovery inspection. No deletion API exists anywhere: a matching
  /// marker means the stored token may already be consumed and must be
  /// quarantined instead of replayed.
  late final RefreshIntentMarker _refreshIntentMarker;

  /// The single refresh-consumption coordinator owned by this controller.
  RefreshCoordinator get refreshCoordinator => _refreshCoordinator;

  // 🛡️ RE-ENTRANCY GUARD: Prevent multiple rapid taps on Google sign-in button
  bool _isGoogleSigningIn = false;

  // D2-A — Single explicit intent carrying signup username.
  // _isGoogleSigningIn remains separate (UI re-entrancy).
  AuthIntent? _authIntent;

  // D1/D2 — Intent parked while the session waits for email verification.
  // Flushed into the single post-verification exchange by
  // [checkPendingEmailVerification].
  PendingEmailVerificationIntent? _pendingVerificationIntent;

  // Canonical username-rejection message from the LATEST backend rejection of
  // the registration exchange. Consumed by the sign-up screen to render the
  // SAME message the complete-profile surface shows inline — one language,
  // one authority (backend). Cleared whenever a new signup/retry begins.
  RegistrationUsernameFailure? _lastRegistrationUsernameError;
  RegistrationUsernameFailure? get lastRegistrationUsernameError =>
      _lastRegistrationUsernameError;

  int _authHydrationGeneration = 0;

  // B5.1-B T4 Stage 3B: per-account flush-attempt ordering for explicit
  // locale PATCH. Each flush captures a monotonic attempt number; a response
  // only clears the pending entry when it is still the latest attempt for
  // that account AND the pending value still equals what was sent. This
  // pairs with the value-equality check to close the ABA case (pending
  // cleared and re-set to the same value by a newer attempt).
  int _localeFlushCounter = 0;
  final Map<String, int> _localeFlushAttempt = {};
  final Map<SessionBinding, Future<void>> _localeFlushInFlight = {};
  final Map<SessionBinding, Future<void>> _postAuthLocaleInFlight = {};

  // Phase 3D: HiShumi startup single-flight
  Future<bool>? _hishumiRestoreFuture;
  bool _initialFirebaseEventPending = true;

  // Single-flight slots — ONE PER OPERATION. signOut() and signOutAll()
  // have different backend obligations (POST /auth/logout vs
  // POST /auth/logout-all); sharing one slot would let the second caller
  // silently join the first future and skip its own backend revocation.
  // Same-type concurrent calls (e.g. user logout racing a session-expiry
  // signal) still join the in-flight future — that is the intended use.
  Future<bool>? _ongoingSignOut;
  Future<bool>? _ongoingSignOutAll;

  /// Set new state with logging for all transitions (debug-mode verbosity).
  void _setState(AuthState newState) {
    final oldState = state;
    state = newState;

    _logger.log(
      '[AUTH] State: ${oldState.runtimeType} → ${newState.runtimeType}',
      level: LogLevel.info,
    );
  }

  /// Begins a canonical session transition (Phase 1: Session Authority).
  ///
  /// Synchronously invalidates the previous session binding: the generation
  /// is bumped monotonically and the transition phase becomes
  /// [SessionTransitionPhase.transitioning], which immediately projects the
  /// session binding as null. Returns the [SessionTransitionTicket] that
  /// owns this transition; only that ticket can commit or abort it.
  /// Read-only projection of the active session binding for controller use.
  ///
  /// Mirrors [sessionBindingProvider] without reading it: a notifier must
  /// never read a provider that watches its own provider (Riverpod circular
  /// dependency). Uses the notifier's own [state] plus the authority
  /// snapshot, so the semantics are identical (idle phase, committed user
  /// matches the live authenticated user).
  SessionBinding? _currentSessionBinding() {
    return resolveSessionBinding(
      ref.read(sessionAuthorityProvider),
      state,
    );
  }

  /// Boot-refresh currency check (R1.2-C / R2-b).
  ///
  /// The boot owner is current only while no session is committed and no
  /// transition is in flight. Any login, logout, or logout-all transition
  /// invalidates it, so boot work can neither consume for nor disturb a
  /// newer era.
  bool _isBootRefreshOwnerCurrent(RefreshOwner owner) {
    return owner is BootRefreshOwner &&
        ref.read(sessionAuthorityProvider).phase ==
            SessionTransitionPhase.idle &&
        _currentSessionBinding() == null;
  }

  SessionTransitionTicket beginTransition() =>
      ref.read(sessionAuthorityProvider.notifier)._begin();

  /// Commits the transition owned by [ticket] for [userId].
  ///
  /// Succeeds only when ALL hold: [ticket] is still the active one,
  /// [userId] is non-empty, AND [userId] matches the currently
  /// authenticated user. A commit for a different user than the live
  /// auth state is rejected without touching the transition, so a
  /// transition can never publish the wrong session.
  bool commitTransition(
    SessionTransitionTicket ticket, {
    required String userId,
  }) {
    final liveUserId =
        state is AuthStateAuthenticated
            ? (state as AuthStateAuthenticated).user.id
            : null;
    if (liveUserId == null || liveUserId != userId) return false;
    return ref
        .read(sessionAuthorityProvider.notifier)
        ._commit(ticket, userId: userId);
  }

  /// Aborts the transition owned by [ticket] without publishing a session.
  ///
  /// Succeeds only when [ticket] is still the active one. The generation
  /// is never rolled back and the previous binding is never restored: the
  /// aborted generation simply ends with no session. A stale ticket is
  /// rejected without touching the newer transition.
  bool abortTransition(SessionTransitionTicket ticket) =>
      ref.read(sessionAuthorityProvider.notifier)._abort(ticket);

  /// Adopts a startup-restored identity into the session authority (R2-e).
  ///
  /// Thin wrapper over the file-private adoption: succeeds only for a
  /// verified non-empty [userId] when the authority is still idle, still
  /// at [expectedGeneration], and has no committed session. Never opens a
  /// transition and never changes the generation.
  bool adoptBootSession({
    required String userId,
    required int expectedGeneration,
  }) => ref
      .read(sessionAuthorityProvider.notifier)
      ._adoptBootSession(userId: userId, expectedGeneration: expectedGeneration);

  /// Adopts a verified restored identity and publishes it, atomically
  /// bracketed (R2-e).
  ///
  /// The verified [user] (from `/users/me`, never inferred from AuthState)
  /// is adopted under [bootTicketGeneration], then the existing
  /// authenticated-publication helper runs immediately. There is no await,
  /// callback, or unrelated operation between adoption and publication, and
  /// the hydration ticket is rechecked synchronously in between; the
  /// existing binding projections require both the committed identity and
  /// the matching live authenticated state, so no observable intermediate
  /// can authorize requests. Returns false (no adopt, no publish) when any
  /// precondition fails — a newer transition always wins.
  bool _adoptAndPublishRestoredSession({
    required int hydrationTicket,
    required int bootTicketGeneration,
    required AuthUser user,
    required bool emailVerified,
  }) {
    if (!_isCurrentHydrationRequest(hydrationTicket)) return false;
    final authority = ref.read(sessionAuthorityProvider);
    if (authority.phase != SessionTransitionPhase.idle) return false;
    if (authority.generation != bootTicketGeneration) return false;
    final committed = authority.committedUserId;
    if (committed != null && committed.isNotEmpty) return false;
    if (user.id.isEmpty) return false;
    final adopted = ref
        .read(sessionAuthorityProvider.notifier)
        ._adoptBootSession(
          userId: user.id,
          expectedGeneration: bootTicketGeneration,
        );
    if (!adopted) return false;
    // Defensive re-check: no await or call sits between adoption and
    // publication, and no production listener mutates authority or
    // hydration synchronously, so this cannot observe a change — but a
    // stale publication must never follow a successful adoption.
    if (!_isCurrentHydrationRequest(hydrationTicket)) return false;
    _publishAuthenticatedIfCurrent(
      hydrationTicket,
      user,
      emailVerified: emailVerified,
    );
    return true;
  }

  /// B5.1-B T3.1 — server-authoritative locale reconciliation after boot
  /// adopt, with account-owned initial-locale sources.
  ///
  /// The server is the account locale authority. `app_locale` is active/device
  /// state only and is NEVER consulted to decide the initial account locale.
  ///
  /// - Server non-NULL (including a malformed value) is established:
  ///   canonical `id`/`en` is applied, malformed fails closed to `id`, the
  ///   guest anon slot is discarded, pending is untouched, and no initial
  ///   sync POST is sent.
  /// - Server NULL offers, in order: this account's pending value, the
  ///   single-use guest anon value, then `id`.
  /// - Anon is consumed only after a trustworthy successful response whose
  ///   effective value was processed; failures/timeouts keep it.
  /// - When pending wins while anon also exists, anon is discarded only after
  ///   that account decision is successfully processed, so it cannot leak to
  ///   the next account.
  /// - Pending is read-only here: Stage 3B/3C own its clearing lifecycle.
  ///
  /// A logout or account switch after adoption aborts the sync before any
  /// POST or anon mutation (the committed account must still be the adopted
  /// one).
  Future<bool> _synchronizeRestoredLocale({
    required int hydrationTicket,
    required int bootTicketGeneration,
    required String userId,
    required String? serverPreferredLang,
  }) async {
    bool stillCurrentAccount() {
      if (!_isCurrentHydrationRequest(hydrationTicket)) return false;
      final authority = ref.read(sessionAuthorityProvider);
      if (authority.generation != bootTicketGeneration) return false;
      return authority.committedUserId == userId;
    }

    Future<void> applyLocale(String code) async {
      final current = ref.read(localizationControllerProvider);
      if (current.languageCode == code) return;
      await ref.read(localizationControllerProvider.notifier).setLocale(
        Locale(code),
      );
    }

    final store = ref.read(localePendingStoreProvider);

    Future<String?> readPendingSafely() async {
      try {
        return await store.readPending(userId);
      } catch (_) {
        return null;
      }
    }

    Future<AnonymousLocaleIntent?> readAnonIntentSafely() async {
      try {
        return await store.readAnonymousIntent();
      } catch (_) {
        return null;
      }
    }

    /// Discards the CURRENT guest anon slot without consuming a newer choice
    /// written while an awaited operation was in flight. Best-effort: a
    /// local-store failure must never abort the server-established apply.
    Future<void> discardAnonIfCurrent() async {
      final anon = await readAnonIntentSafely();
      if (anon == null || !stillCurrentAccount()) return;
      try {
        await store.consumeAnonymousIfIntent(anon);
      } catch (_) {
        // Best-effort discard; the server locale is already authoritative.
      }
    }

    if (serverPreferredLang == 'id' || serverPreferredLang == 'en') {
      if (stillCurrentAccount()) {
        await applyLocale(serverPreferredLang!);
        await discardAnonIfCurrent();
        return true;
      }
      return false;
    }
    if (serverPreferredLang != null) {
      // Server non-NULL is established even when malformed: fail closed to id.
      if (stillCurrentAccount()) {
        await applyLocale('id');
        await discardAnonIfCurrent();
        return true;
      }
      return false;
    }

    // Server NULL: account intent first, then the single-use guest intent,
    // then the canonical fallback. `app_locale` is deliberately not read.
    final pending = await readPendingSafely();
    if (!stillCurrentAccount()) return false;

    AnonymousLocaleIntent? anonToDiscard;
    late String local;
    if (pending != null && isCanonicalLocaleCode(pending)) {
      local = pending;
      // Capture (but do not yet consume) any guest intent so it can be
      // discarded only after this account's decision is processed.
      anonToDiscard = await readAnonIntentSafely();
      if (!stillCurrentAccount()) return false;
    } else {
      final anon = await readAnonIntentSafely();
      if (!stillCurrentAccount()) return false;
      if (anon != null && isCanonicalLocaleCode(anon.code)) {
        local = anon.code;
        anonToDiscard = anon;
      } else {
        local = 'id';
      }
    }

    if (!stillCurrentAccount()) return false;
    Result<String>? result;
    try {
      result = await _userSyncService
          ?.syncLocalePreference(languageCode: local)
          .timeout(const Duration(seconds: 10));
    } catch (_) {
      result = null;
    }
    final effective = result?.data;
    if (result?.isSuccess == true &&
        (effective == 'id' || effective == 'en') &&
        stillCurrentAccount()) {
      await applyLocale(effective!);
      if (anonToDiscard != null && stillCurrentAccount()) {
        try {
          await store.consumeAnonymousIfIntent(anonToDiscard);
        } catch (_) {
          // Best-effort single-use consumption; the server already owns the
          // effective preference and the next boot can retry the discard.
        }
      }
      return true;
    }
    return false;
  }

  /// Post-auth locale convergence for one committed session binding.
  ///
  /// This is the single post-authentication entry point used by explicit
  /// login/signup/complete-profile. It:
  /// 1. reads the server baseline through the committed binding;
  /// 2. runs the existing T3 initial/established-locale logic;
  /// 3. only after T3 succeeds, runs the existing session-bound Stage 3B flush.
  ///
  /// Best-effort by contract: every failure leaves login success untouched,
  /// pending intact, and the session binding unchanged.
  Future<void> _runPostAuthLocale(SessionBinding binding) async {
    bool bindingCurrent() => _currentSessionBinding() == binding;

    try {
      if (!bindingCurrent()) return;
      final svc = _userSyncService;
      if (svc == null) return;

      Result<LocaleBaseline> baseRes;
      try {
        baseRes = await svc
            .getLocaleBaseline()
            .timeout(const Duration(seconds: 10));
      } catch (_) {
        return;
      }
      if (!bindingCurrent() || baseRes.isError || baseRes.data == null) {
        return;
      }
      final base = baseRes.data!;
      if (base.userId != binding.userId) return;

      final hydrationTicket = _authHydrationGeneration;
      final initial = await _synchronizeRestoredLocale(
        hydrationTicket: hydrationTicket,
        bootTicketGeneration: binding.generation,
        userId: binding.userId,
        serverPreferredLang: base.serverLang,
      );
      if (!initial || !bindingCurrent()) return;

      await flushPendingLocale(binding: binding);
    } catch (e) {
      _logger.warning(
        'Post-auth locale processing failed; authentication remains committed',
        extra: {'error': e.toString(), 'userId': binding.userId},
      );
    }
  }

  void _schedulePostAuthLocale(SessionBinding binding) {
    if (_postAuthLocaleInFlight.containsKey(binding)) return;
    final future = _runPostAuthLocale(binding);
    _postAuthLocaleInFlight[binding] = future;
    unawaited(future.whenComplete(() {
      if (identical(_postAuthLocaleInFlight[binding], future)) {
        _postAuthLocaleInFlight.remove(binding);
      }
    }));
  }

  @visibleForTesting
  Future<void>? debugPostAuthLocaleFuture(SessionBinding binding) =>
      _postAuthLocaleInFlight[binding];

  /// B5.1-B Stage 3C — schedule boot reconciliation AFTER T3 without making
  /// boot await the GET/PATCH round trip.
  ///
  /// The immutable [SessionBinding] captured here must still be the live one
  /// when the scheduled work actually runs; [_runLocaleFlush] re-checks it
  /// before every mutation and network call, so a logout or account switch
  /// (including a same-user re-login with a new generation) drops the work.
  void _scheduleBootLocaleReconciliation({
    required int hydrationTicket,
    required int bootTicketGeneration,
    required String userId,
  }) {
    if (!_isCurrentHydrationRequest(hydrationTicket)) return;
    final binding = _currentSessionBinding();
    if (binding == null ||
        binding.userId != userId ||
        binding.generation != bootTicketGeneration) {
      return;
    }
    unawaited(
      reconcilePendingLocaleAfterRestore(binding: binding).catchError((
        Object error,
      ) {
        _logger.warning(
          'Boot stage 3C locale reconciliation failed; authentication and '
          'pending intent remain intact',
          extra: {'error': error.toString(), 'userId': userId},
        );
      }),
    );
  }

  /// Test-only handle on the single-flight locale operation for [binding].
  ///
  /// Shared by Stage 3B selector flushes and Stage 3C boot reconciliation.
  @visibleForTesting
  Future<void>? debugLocaleFlushFuture(SessionBinding binding) =>
      _localeFlushInFlight[binding];

  /// B5.1-B T4 Stage 3B — flush one account's explicit pending locale via
  /// CAS PATCH. Best-effort and never throws: any failure keeps the pending
  /// entry for a later trigger (Stage 3C/3D own retry; this stage performs
  /// exactly one attempt per call and never retries, not even on 409).
  ///
  /// Safety contract (all must hold to clear the pending entry):
  /// - the live session is still [userId] (logout/switch aborts; entries of
  ///   other accounts are never read or written);
  /// - the value sent is still the pending value at PATCH time (a newer
  ///   explicit change aborts the stale send);
  /// - the response belongs to the latest attempt for [userId] (monotonic
  ///   per-account attempt number closes stale-response and ABA races);
  /// - the response is a success whose pending value is unchanged since.
  /// 409 LOCALE_CONFLICT, transport/timeout/ambiguous outcomes, and account
  /// mismatch all keep the pending entry untouched.
  ///
  /// Boot reconciliation ([reconcilePendingLocaleAfterRestore]) enters the
  /// SAME per-binding single-flight slot, so a boot trigger and a language
  /// selector trigger can never issue duplicate GET/PATCH requests.
  Future<void> flushPendingLocale({required SessionBinding binding}) =>
      _runLocaleFlush(binding, reconcileAfterRestore: false);

  /// B5.1-B Stage 3C — reconcile one restored account's pending locale with
  /// the server preference after T3 has completed.
  ///
  /// Canonical order (pending-first):
  /// 1. read the account's pending intent through the immutable binding;
  /// 2. apply it to the active locale immediately (never wait for network);
  /// 3. read a FRESH GET baseline (never the pre-T3 snapshot);
  /// 4. validate user id, server locale and `locale_version`;
  /// 5. re-read pending and require the exact same intent identity;
  /// 6. server locale == pending → no PATCH, conditional identity clear;
  ///    otherwise one CAS PATCH with strict response confirmation.
  ///
  /// Best-effort: any failure leaves the pending entry, performs no retry,
  /// applies no stale result, and never affects authentication.
  Future<void> reconcilePendingLocaleAfterRestore({
    required SessionBinding binding,
  }) => _runLocaleFlush(binding, reconcileAfterRestore: true);

  Future<void> _runLocaleFlush(
    SessionBinding binding, {
    required bool reconcileAfterRestore,
  }) {
    if (binding.userId.isEmpty) return Future<void>.value();
    final inFlight = _localeFlushInFlight[binding];
    if (inFlight != null) return inFlight;

    final future = _flushPendingLocaleForBinding(
      binding,
      reconcileAfterRestore: reconcileAfterRestore,
    );
    _localeFlushInFlight[binding] = future;
    return future.whenComplete(() {
      if (identical(_localeFlushInFlight[binding], future)) {
        _localeFlushInFlight.remove(binding);
      }
    });
  }

  Future<void> _flushPendingLocaleForBinding(
    SessionBinding binding, {
    required bool reconcileAfterRestore,
  }) async {
    final userId = binding.userId;
    final attempt = ++_localeFlushCounter;
    _localeFlushAttempt[userId] = attempt;

    bool bindingCurrent() => _currentSessionBinding() == binding;

    if (!bindingCurrent()) return;
    final svc = _userSyncService;
    if (svc == null) return;

    final store = ref.read(localePendingStoreProvider);

    Future<PendingLocaleIntent?> readPendingSafely() async {
      try {
        return await store.readPendingIntent(userId);
      } catch (_) {
        return null;
      }
    }

    final pending = await readPendingSafely();
    if (!bindingCurrent()) return;
    if (pending == null || !isCanonicalLocaleCode(pending.code)) return;

    if (reconcileAfterRestore) {
      // Pending-first (Stage 3C): the explicit user choice must survive the
      // boot as the active locale even when the network is unavailable.
      // T3 has already applied the server-authoritative value; this step is
      // the only one allowed to overwrite it with the account's own intent.
      try {
        final active = ref.read(localizationControllerProvider);
        if (active.languageCode != pending.code) {
          await ref
              .read(localizationControllerProvider.notifier)
              .setLocale(Locale(pending.code));
        }
      } catch (_) {
        // The active locale could not be updated: keep the pending entry and
        // do not attempt any mutation that would clear it.
        return;
      }
      if (!bindingCurrent()) return;
    }

    // Read-only baseline for the CAS token. Any failure (including an
    // ambiguous timeout where the server may still process the request)
    // keeps the pending entry.
    Result<LocaleBaseline> baseRes;
    try {
      baseRes = await svc
          .getLocaleBaseline()
          .timeout(const Duration(seconds: 10));
    } catch (_) {
      return;
    }
    if (!bindingCurrent()) return;
    if (baseRes.isError || baseRes.data == null) return;
    final base = baseRes.data!;
    if (base.userId != userId) return;
    final serverLang = base.serverLang;
    if (reconcileAfterRestore &&
        serverLang != null &&
        !isCanonicalLocaleCode(serverLang)) {
      // Malformed account preference is not a trustworthy equality input:
      // keep the pending intent and issue no CAS against it.
      return;
    }
    // Strict baseline (B5.1-B Stage 3B.1): a missing/null/mistyped/negative
    // version is untrusted — never PATCH against it. The pending entry stays
    // and the active locale is left untouched.
    final version = base.serverVersion;
    if (version == null || version < 0) return;

    // Abort the send when a newer explicit change already superseded this
    // attempt: the newer intent owns the next PATCH, never this stale one.
    final fresh = await readPendingSafely();
    if (!bindingCurrent()) return;
    if (fresh == null || fresh != pending) return;

    if (reconcileAfterRestore && serverLang == pending.code) {
      // Equality path: the server already stores this exact account locale,
      // so no PATCH is needed. The pending-first apply above already made it
      // active; clear only the exact intent identity that was validated.
      if (!bindingCurrent()) return;
      try {
        await store.clearPendingIfIntent(userId, pending);
      } catch (_) {
        // Best-effort: the pending entry remains for a later trigger.
      }
      return;
    }

    Result<LocalePatchResult> patchRes;
    try {
      patchRes = await svc
          .updatePreferredLocale(
            languageCode: pending.code,
            expectedVersion: version,
          )
          .timeout(const Duration(seconds: 10));
    } catch (_) {
      return;
    }
    if (!bindingCurrent()) return;
    if (patchRes.isError || patchRes.data == null) return;
    final patch = patchRes.data!;

    // Strict confirmation: the response must prove the same account and the
    // exact code that was sent. No parser defaults may satisfy this.
    if (patch.userId != userId) return;
    if (patch.lang != pending.code) return;
    if (patch.version != version && patch.version != version + 1) return;
    if (_localeFlushAttempt[userId] != attempt) return;

    // The user may have selected a new intent while PATCH was in flight. Do
    // not apply the old value and do not clear the new intent.
    final afterPatch = await readPendingSafely();
    if (!bindingCurrent()) return;
    if (afterPatch == null || afterPatch != pending) return;

    // Apply the confirmed value first: if this local write fails, pending is
    // retained for a later attempt. No await sits between the final pending
    // check and setLocale's synchronous state write.
    try {
      final currentLocale = ref.read(localizationControllerProvider);
      if (currentLocale.languageCode != pending.code) {
        await ref.read(localizationControllerProvider.notifier).setLocale(
          Locale(pending.code),
        );
      }
    } catch (_) {
      return;
    }
    if (!bindingCurrent()) return;

    // Conditional clear: only the exact intent confirmed above may disappear.
    try {
      await store.clearPendingIfIntent(userId, pending);
    } catch (_) {
      // Best-effort: the pending entry remains for a later trigger.
    }
  }

  User? get activeFirebaseUser => FirebaseAuth.instance.currentUser;

  Future<void> performFirebaseSignOut() => FirebaseAuth.instance.signOut();

  bool get shouldInitializeAuthListener => true;

  int _beginHydrationRequest() => ++_authHydrationGeneration;

  bool _isCurrentHydrationRequest(int requestGeneration) =>
      requestGeneration == _authHydrationGeneration;

  void _publishIfCurrent(int requestGeneration, AuthState newState) {
    if (!_isCurrentHydrationRequest(requestGeneration)) return;
    _setState(newState);
  }

  void _publishAuthenticatedIfCurrent(
    int requestGeneration,
    AuthUser user, {
    required bool emailVerified,
  }) {
    _publishIfCurrent(
      requestGeneration,
      AuthState.authenticated(user, emailVerified: emailVerified),
    );
  }

  /// Atomically establishes the canonical session for [user].
  ///
  /// Commits [ticket] and publishes the authenticated state with no await
  /// between them, so observers never see an authenticated state without
  /// its committed binding. Returns false — touching neither — when the
  /// hydration is stale, the user id is empty, or the ticket is no longer
  /// the active transition. Callers must treat false as "no session was
  /// established" and must not fall back to publishing authenticated alone.
  bool _commitSessionAuthenticated(
    SessionTransitionTicket ticket, {
    required int hydrationTicket,
    required AuthUser user,
    required bool emailVerified,
  }) {
    if (!_isCurrentHydrationRequest(hydrationTicket)) return false;
    if (user.id.isEmpty) return false;
    final committed = ref
        .read(sessionAuthorityProvider.notifier)
        ._commit(ticket, userId: user.id);
    if (!committed) return false;
    _setState(AuthState.authenticated(user, emailVerified: emailVerified));
    return true;
  }

  /// Router-level authentication status - simplified for redirect logic
  ///
  /// Router hanya membaca status ini, bukan AuthState secara langsung.
  /// State machine internal AuthState tetap kompleks, tapi router
  /// hanya melihat status final ini.
  AppAuthStatus get appAuthStatus {
    final currentState = state;

    // Initializing states - show splash
    if (currentState is AuthStateInitial ||
        currentState is AuthStateLoading ||
        currentState is AuthStateFirebaseAuthenticated ||
        currentState is AuthStateSyncingWithBackend) {
      return AppAuthStatus.initializing;
    }

    // Profile completion required - show complete profile screen
    if (currentState is AuthStateRequiresProfileCompletion) {
      return AppAuthStatus.initializing;
    }

    // D2 hard gate: pending email verification is an explicit business-flow
    // state. The router maps the AuthState directly to /auth/verify-email
    // (same pattern as RequiresProfileCompletion); status-wise it parks on
    // splash like the other pre-authenticated states.
    if (currentState is AuthStatePendingEmailVerification) {
      return AppAuthStatus.initializing;
    }

    // Degraded states - backend issues but Firebase session valid
    // Router will NOT redirect automatically - stay on current route
    if (currentState is AuthStateBackendFailure ||
        currentState is AuthStateBackendUnavailable) {
      return AppAuthStatus.degraded;
    }

    // Unauthenticated states - show welcome/login
    if (currentState is AuthStateUnauthenticated ||
        currentState is AuthStateError) {
      return AppAuthStatus.unauthenticated;
    }

    // Account restricted - show restriction screen
    if (currentState is AuthStateAccountRestricted) {
      return AppAuthStatus.accountRestricted;
    }

    // Authenticated state - show home
    if (currentState is AuthStateAuthenticated) {
      return AppAuthStatus.authenticated;
    }

    // Fallback - treat as initializing
    return AppAuthStatus.initializing;
  }

  @override
  AuthState build() {
    // Get auth repository from Riverpod provider
    _authRepository = ref.read(authRepositoryProvider);

    // R4.3: Use provider instead of singleton instance
    _logger = ref.read(loggerServiceProvider);

    // R4.3: Use core provider instead of GetIt
    _analytics = ref.read(coreAnalyticsRepositoryProvider);

    // R4.3: Use provider instead of GetIt for UserSyncService
    try {
      _userSyncService = ref.read(userSyncServiceProvider);
    } catch (e) {
      // UserSyncService not initialized yet, skip
      // Backend sync will be skipped until API layer is configured
    }

    _localStorage = ref.read(localStorageServiceProvider);

    _credentialGate = CredentialGate(
      storage: _localStorage,
      currentGeneration: () => ref.read(sessionAuthorityProvider).generation,
    );

    _refreshCoordinator = RefreshCoordinator();

    _refreshIntentMarker = RefreshIntentMarker(storage: _localStorage);

    // R1.2: centralized request-ownership capture + owned refresh handling.
    // The stamper runs at request-creation time inside ApiClient (before
    // dispatch), so every ordinary request carries its originating binding;
    // the handler routes owned 401s through the shared coordinator. Both
    // close over the canonical session binding — no second authority.
    // Static seams (not instance members) on purpose: accepted
    // `implements ApiClient` test fakes must keep compiling untouched.
    // Best-effort: without an apiClientProvider override (unit tests) the
    // wiring is skipped. The catch swallows deliberately and logs nothing —
    // logger fakes in those same tests are minimal and even logging here
    // must never break controller init.
    try {
      final apiClient = ref.read(apiClientProvider);
      final stamper = buildRequestOwnershipStamper(
        () => _currentSessionBinding(),
      );
      ApiClient.ownershipStamper = stamper;
      bool ownerValidator(Object owner) =>
          owner is SessionBinding && _currentSessionBinding() == owner;
      AuthInterceptor.ownerValidator = ownerValidator;
      final ownedHandler = InterceptorRefreshHandler(
        dio: apiClient.dio,
        storage: _localStorage,
        coordinator: _refreshCoordinator,
        gate: _credentialGate,
        refreshMarker: _refreshIntentMarker,
        isSessionOwnerCurrent:
            (owner) => _currentSessionBinding() == owner.binding,
        onDefinitiveExpiry:
            (owner) => handleSessionExpiredForOwner(owner.binding),
        logger: _logger,
      );
      AuthInterceptor.ownedRefreshHandler = ownedHandler;
      ref.onDispose(() {
        if (identical(ApiClient.ownershipStamper, stamper)) {
          ApiClient.ownershipStamper = null;
        }
        if (identical(
          AuthInterceptor.ownerValidator,
          ownerValidator,
        )) {
          AuthInterceptor.ownerValidator = null;
        }
        if (identical(
          AuthInterceptor.ownedRefreshHandler,
          ownedHandler,
        )) {
          AuthInterceptor.ownedRefreshHandler = null;
        }
      });
    } catch (_) {
      // No apiClientProvider override — unit-test configuration. The
      // interceptor keeps its legacy path; nothing else changes.
    }

    // SESSION HONESTY (Tier 2, R1.2-C1): no unconditional legacy
    // session-expired wiring. The legacy static signal carried no owner and
    // could sign out a newer session, so production no longer installs it.
    // Owned failures signal through InterceptorRefreshHandler with the
    // originating binding (handleSessionExpiredForOwner); owner-less 401s
    // fail closed without any signal.

    // Initialize auth state asynchronously (don't wait)
    if (shouldInitializeAuthListener) {
      _initializeAuthState();
    }

    return const AuthState.initial();
  }

  /// R1.2 owned expiry signal (H1 fix).
  ///
  /// Carries the ORIGINAL request's binding: the signal acts only when that
  /// binding is still the live session binding. A stale refresh failure
  /// (e.g. refresh A failing after account B logged in) is dropped instead
  /// of signing out the newer account.
  Future<void> handleSessionExpiredForOwner(SessionBinding owner) async {
    if (state is AuthStateUnauthenticated) {
      _logger.log(
        '[AUTH] handleSessionExpiredForOwner: already AuthStateUnauthenticated, '
        'no-op',
        level: LogLevel.debug,
      );
      return;
    }
    // Owner-aware expiry (H1): a stale signal (e.g. refresh A failing after
    // account B logged in) must not sign out the newer session.
    if (_currentSessionBinding() != owner) {
      _logger.log(
        '[AUTH] handleSessionExpiredForOwner: stale owner $owner — '
        'not signing out the current session',
        level: LogLevel.warning,
      );
      return;
    }
    _logger.warning(
      'handleSessionExpiredForOwner: forcing signOut — '
      'refresh definitively rejected for the current session',
    );
    await signOut();
  }

  // Phase 3D: HiShumi-first startup — Firebase must NOT resurrect HiShumi session.
  bool _isHiShumiAccessTokenExpired(String token) {
    try {
      final parts = token.split('.');
      if (parts.length != 3) return true;
      final payload = parts[1];
      final normalized = base64Url.normalize(payload);
      final decoded = utf8.decode(base64Url.decode(normalized));
      final map = jsonDecode(decoded) as Map<String, dynamic>;
      final exp = map['exp'];
      int? expSec;
      if (exp is int) expSec = exp;
      if (exp is double) expSec = exp.toInt();
      if (expSec == null) return true;
      final expDate = DateTime.fromMillisecondsSinceEpoch(expSec * 1000);
      return DateTime.now().isAfter(
        expDate.subtract(const Duration(seconds: 30)),
      );
    } catch (_) {
      return true;
    }
  }

  Future<bool> _restoreHiShumiSession() async {
    if (_hishumiRestoreFuture != null) return _hishumiRestoreFuture!;
    final completer = Completer<bool>();
    _hishumiRestoreFuture = completer.future;
    bool result = false;
    try {
      result = await _doRestoreHiShumiSession();
      completer.complete(result);
    } catch (_) {
      if (!completer.isCompleted) completer.complete(false);
      result = false;
    } finally {
      _hishumiRestoreFuture = null;
    }
    return result;
  }

  Future<bool> _doRestoreHiShumiSession() async {
    // R2-d: pin the boot mutation ticket once per restore attempt. The
    // restore never opens a transition of its own, so this generation is
    // the era the boot pair belongs to; a concurrent transition bumps the
    // generation and makes the ticket stale, refusing the gated save. The
    // ticket is captured here — never re-read at save time — so a
    // superseded restore can never adopt a newer era.
    final bootTicketGeneration = ref.read(sessionAuthorityProvider).generation;
    final accessRes = await _localStorage.readHiShumiAccessToken();
    final access = accessRes.data?.trim();
    if (access != null &&
        access.isNotEmpty &&
        !_isHiShumiAccessTokenExpired(access)) {
      try {
        final svc = _userSyncService;
        if (svc != null) {
          final userRes = await svc
              .getCurrentUserForBoot()
              .timeout(const Duration(seconds: 10));
          if (userRes.isSuccess && userRes.data != null) {
            final user = userRes.data!.user;
            final gen = _beginHydrationRequest();
            // R2-e: adopt the verified identity under the entry generation
            // before publishing; a stale restore adopts and publishes
            // nothing.
            if (!_adoptAndPublishRestoredSession(
              hydrationTicket: gen,
              bootTicketGeneration: bootTicketGeneration,
              user: user,
              emailVerified: user.isEmailVerified,
            )) {
              return false;
            }
            await _synchronizeRestoredLocale(
              hydrationTicket: gen,
              bootTicketGeneration: bootTicketGeneration,
              userId: user.id,
              serverPreferredLang: userRes.data!.serverPreferredLang,
            );
            _scheduleBootLocaleReconciliation(
              hydrationTicket: gen,
              bootTicketGeneration: bootTicketGeneration,
              userId: user.id,
            );
            _startSessionValidation();
            _logger.info(
              '[AUTH] HiShumi startup restore via valid access token',
            );
            return true;
          }
        }
      } catch (e) {
        _logger.warning(
          '[AUTH] HiShumi access validation failed, trying refresh',
          extra: {'error': e.toString()},
        );
      }
    }
    // Try refresh if access missing/expired or validation failed.
    //
    // R1.2-C: the boot refresh POST runs under BootRefreshOwner through the
    // shared coordinator, so it serializes against interceptor refreshes and
    // no two parties can concurrently consume the single-use token
    // (double-spend revokes the whole family server-side). The
    // R2-d boot pair save goes through the shared credential gate under the
    // generation captured at restore entry (same serial queue as every
    // login/logout mutation): the lease releases only after the gated save
    // and verification, so a waiter can never observe incomplete refresh
    // persistence.
    //
    // R2-b: before touching the stored refresh token, inspect the permanent
    // intent marker. A match means this exact token may already have been
    // consumed by an unknowable outcome (e.g. a crashed refresh): quarantine
    // it through the credential gate (refresh-only clear, access preserved)
    // and continue with access-token hydration instead of POSTing it.
    // A corrupt/unreadable marker fails closed without any POST. Mismatch or
    // absent marker keeps the existing behavior. Existing timeout/failure
    // behavior is preserved (a non-verified settlement returns false).
    final bootInspection = await _refreshIntentMarker.inspect();
    var skipRefreshPost = false;
    switch (bootInspection) {
      case RefreshIntentInspection.match:
        if (!_isBootRefreshOwnerCurrent(const BootRefreshOwner())) {
          _logger.warning(
            '[AUTH] Boot marker matched but boot owner is stale — '
            'failing closed without touching credentials',
          );
          return false;
        }
        final quarantine = await credentialGate.clearRefreshTokenOnly(
          ticketGeneration: ref.read(sessionAuthorityProvider).generation,
        );
        if (quarantine.isError) {
          _logger.warning(
            '[AUTH] Boot quarantine failed; not posting suspect refresh token',
            extra: {'error': quarantine.error},
          );
          return false;
        }
        _logger.info(
          '[AUTH] Boot quarantined suspect refresh token; '
          'continuing with access-token hydration',
        );
        skipRefreshPost = true;
      case RefreshIntentInspection.mismatch:
      case RefreshIntentInspection.markerAbsent:
        break;
      case RefreshIntentInspection.corrupt:
      case RefreshIntentInspection.storageReadFailure:
        _logger.warning(
          '[AUTH] Boot marker unreadable; failing closed without refresh POST',
          extra: {'inspection': bootInspection.name},
        );
        return false;
    }
    if (!skipRefreshPost) {
      final settlement = await runBootRefresh(
        coordinator: _refreshCoordinator,
        isBootCurrent: _isBootRefreshOwnerCurrent,
        storage: _localStorage,
        credentialGate: _credentialGate,
        bootTicketGeneration: bootTicketGeneration,
        refreshMarker: _refreshIntentMarker,
        postRefresh: (token) async {
          try {
            final apiDs = ref.read(auth_data.authApiDatasourceProvider);
            final refreshResult = await apiDs
                .refreshPlatformToken(token)
                .timeout(const Duration(seconds: 10));
            if (refreshResult.isError || refreshResult.data == null) {
              _logger.warning(
                '[AUTH] HiShumi refresh failed at startup',
                extra: {'error': refreshResult.error},
              );
              return null;
            }
            final pair = refreshResult.data!;
            if (pair.accessToken.trim().isEmpty ||
                pair.refreshToken.trim().isEmpty) {
              _logger.warning(
                '[AUTH] HiShumi refresh payload empty at startup',
              );
              return null;
            }
            return (
              accessToken: pair.accessToken.trim(),
              refreshToken: pair.refreshToken.trim(),
            );
          } catch (e) {
            // Timeout/transport: consumption is unknowable, never retry the
            // same token.
            _logger.warning(
              '[AUTH] HiShumi refresh exception at startup',
              extra: {'error': e.toString()},
            );
            return null;
          }
        },
        logger: _logger,
      );
      if (settlement != RefreshSettlement.completedAndVerified) {
        _logger.warning(
          '[AUTH] HiShumi startup refresh did not complete',
          extra: {'settlement': settlement.name},
        );
        return false;
      }
    }
    try {
      final svc = _userSyncService;
      if (svc != null) {
        final userRes = await svc
            .getCurrentUserForBoot()
            .timeout(const Duration(seconds: 10));
        if (userRes.isSuccess && userRes.data != null) {
          final user = userRes.data!.user;
          final gen = _beginHydrationRequest();
          // R2-e: same adoption invariant as the access-token branch.
          if (!_adoptAndPublishRestoredSession(
            hydrationTicket: gen,
            bootTicketGeneration: bootTicketGeneration,
            user: user,
            emailVerified: user.isEmailVerified,
          )) {
            return false;
          }
          await _synchronizeRestoredLocale(
            hydrationTicket: gen,
            bootTicketGeneration: bootTicketGeneration,
            userId: user.id,
            serverPreferredLang: userRes.data!.serverPreferredLang,
          );
          _scheduleBootLocaleReconciliation(
            hydrationTicket: gen,
            bootTicketGeneration: bootTicketGeneration,
            userId: user.id,
          );
          _startSessionValidation();
          _logger.info('[AUTH] HiShumi startup restore via refresh succeeded');
          return true;
        }
      }
      return false;
    } catch (e) {
      _logger.warning(
        '[AUTH] HiShumi refresh exception at startup',
        extra: {'error': e.toString()},
      );
      return false;
    }
  }

  /// Test-only entry point for the startup restore path.
  ///
  /// Production calls [_doRestoreHiShumiSession] exclusively from
  /// [_initializeAuthState]; this hook lets focused tests drive the same
  /// code (including R2-b boot inspection and quarantine) without Firebase.
  @visibleForTesting
  Future<bool> debugRunStartupRestore() => _doRestoreHiShumiSession();

  /// Listener-side routing after a Firebase identity event for a NON-explicit
  /// flow (external session changes, token refresh). Explicit flows own their
  /// own completion (AUTH-2). Applies the D2 hard gate so an unverified
  /// session never reaches the exchange (INV-8), then delegates to the
  /// canonical backend sync.
  void _routeAfterFirebaseEvent(User firebaseUser) {
    if (!firebaseUser.emailVerified) {
      _logger.info(
        '[AUTH] Firebase event with unverified email — entering pending '
        'verification (hard gate, no exchange)',
        extra: {'uid': firebaseUser.uid},
      );
      _publishIfCurrent(
        _beginHydrationRequest(),
        AuthState.pendingEmailVerification(email: firebaseUser.email ?? ''),
      );
      return;
    }
    // Restore a matching parked signup intent as the exchange intent so the
    // post-verification exchange carries the registration username.
    final intent = _pendingVerificationIntent;
    if (intent != null && intent.matches(firebaseUser)) {
      final username = intent.username?.trim() ?? '';
      if (username.isNotEmpty) _authIntent = EmailSignupIntent(username);
    }
    _syncWithBackend(
      firebaseUser.uid,
      firebaseUser,
      isEmailSignup: false,
      origin: AuthSyncOrigin.sessionRestore,
      // Post-verification email signup carries the registration intent:
      // its exchange creates the user, so the in-session acceptance
      // travels with it. Every other restore path sends nothing.
      termsAcceptedVersion:
          _authIntent is EmailSignupIntent ? kTermsDocumentVersion : null,
    );
  }

  void _setupFirebaseAuthListener() {
    _initialFirebaseEventPending = true;
    _authStateSubscription = FirebaseAuth.instance.authStateChanges().listen(
      debugHandleFirebaseAuthEvent,
      onError: (e) {
        _logger.error(
          'Firebase Auth state error',
          extra: {'error': e.toString()},
        );
        // Do not clear HiShumi authenticated state on Firebase stream error
        if (state is AuthStateAuthenticated) return;
        _setState(const AuthState.unauthenticated());
      },
    );
  }

  /// Single owner of Firebase identity events (the authStateChanges
  /// callback).
  ///
  /// LISTENER CONTRACT (canonical): the listener handles SESSION LIFECYCLE /
  /// EXTERNAL auth changes only. The initial emission is the pre-existing
  /// Firebase snapshot, not an external change.
  @visibleForTesting
  Future<void> debugHandleFirebaseAuthEvent(User? user) async {
    _logger.log(
      '[AUTH] Firebase Auth listener fired → ${user != null ? "User(${user.uid})" : "None"}',
      level: LogLevel.info,
    );
    final isInitial = _initialFirebaseEventPending;
    if (isInitial) _initialFirebaseEventPending = false;

    // STARTUP EMISSION IS NOT A SESSION EVENT (double-splash fix):
    // the listener is attached only AFTER _restoreHiShumiSession() has
    // completed, so an initial emission arriving on an already-Authenticated
    // session carries zero new information — the HiShumi session was restored
    // from storage. Handling it as an identity event regressed the state
    // (Authenticated → FirebaseAuthenticated → SyncingWithBackend →
    // Authenticated): the router rendered that regression as a SECOND splash
    // on every restart, and the backend received duplicate /users/sync +
    // /users/me calls. The existing non-initial guard below cannot catch
    // this — it is explicitly skipped for the initial event.
    if (isInitial && user != null && state is AuthStateAuthenticated) {
      _logger.info(
        '[AUTH] Initial Firebase emission with restored HiShumi session — ignoring (no state regression, no re-sync)',
      );
      return;
    }
    // Phase 3D: Firebase must NOT resurrect HiShumi when HiShumi missing at startup.
    // The initial emission reflects pre-existing Firebase session, not explicit login.
    if (isInitial &&
        user != null &&
        _authIntent == null &&
        _pendingVerificationIntent == null) {
      bool hasHiShumi = false;
      try {
        final r = await _localStorage.hasHiShumiCredential();
        hasHiShumi = r.data == true;
      } catch (_) {
        hasHiShumi = false;
      }
      if (!hasHiShumi && state is AuthStateUnauthenticated) {
        _logger.info(
          '[AUTH] Initial Firebase user present but no HiShumi session — staying unauthenticated (no exchange fallback)',
        );
        return;
      }
    }
    if (user != null) {
      if (_authIntent == null &&
          _pendingVerificationIntent == null &&
          !isInitial) {
        bool hasHiShumi2 = false;
        try {
          final r2 = await _localStorage.hasHiShumiCredential();
          hasHiShumi2 = r2.data == true;
        } catch (_) {
          hasHiShumi2 = false;
        }
        final hasHiShumi = hasHiShumi2;
        if (!hasHiShumi && state is AuthStateUnauthenticated) {
          _logger.info(
            '[AUTH] Firebase user present but no HiShumi session — staying unauthenticated (no exchange fallback)',
          );
          return;
        }
        if (state is AuthStateAuthenticated) {
          _logger.debug(
            '[AUTH] Firebase event while HiShumi authenticated — ignoring',
          );
          return;
        }
      }
      final principal = FirebasePrincipal.fromFirebaseUser(user);
      try {
        _logger.log('[AUTH] user.reload() start', level: LogLevel.debug);
        await user.reload().timeout(const Duration(seconds: 5));
        _logger.log('[AUTH] user.reload() done', level: LogLevel.debug);
        final refreshedUser = activeFirebaseUser;
        if (refreshedUser == null) {
          _setState(const AuthState.unauthenticated());
          return;
        }
        // AUTH-2 (CANONICAL COMPLETION): During an EXPLICIT login the
        // initiating method owns the backend sync and its deterministic
        // completion (login must not depend on listener timing). The listener
        // is used for session lifecycle / external auth changes only. When an
        // explicit flow (login or pending verification) is in progress,
        // defer to it so we never produce a duplicate exchange or a
        // conflicting terminal state.
        //
        // The deferral MUST run BEFORE any state publication: publishing
        // AuthStateFirebaseAuthenticated first stomped an already-parked
        // AuthStatePendingEmailVerification. The router's isSyncingWithBackend
        // block then force-redirected /auth/verify-email → /splash, disposing
        // the verify screen — the only driver of
        // checkPendingEmailVerification — and left the machine wedged on
        // splash with nothing in flight (email/password login stuck on
        // splash). A deferred emission publishes nothing, ever.
        if (_authIntent != null || _pendingVerificationIntent != null) {
          _logger.log(
            '[AUTH] Firebase Auth listener deferred — explicit flow owns state '
            '(${_authIntent != null ? "intent" : "pending-verification"})',
            level: LogLevel.info,
          );
          return;
        }
        _setState(
          AuthState.firebaseAuthenticated(
            refreshedUser.uid,
            principal: FirebasePrincipal.fromFirebaseUser(refreshedUser),
          ),
        );
        _routeAfterFirebaseEvent(refreshedUser);
      } catch (e) {
        _logger.error(
          'Failed to reload Firebase user',
          extra: {'error': e.toString()},
        );
        // Same deferral-first rule as the success path: a reload failure
        // during an explicit flow must not publish a conflicting state.
        if (_authIntent != null || _pendingVerificationIntent != null) {
          _logger.log(
            '[AUTH] Firebase Auth listener deferred after reload failure — '
            'explicit flow owns state',
            level: LogLevel.info,
          );
          return;
        }
        _setState(
          AuthState.firebaseAuthenticated(user.uid, principal: principal),
        );
        _routeAfterFirebaseEvent(user);
      }
    } else {
      // Firebase signed out — but if HiShumi still authenticated, keep HiShumi (step 7)
      bool hasHiShumi3 = false;
      try {
        final r3 = await _localStorage.hasHiShumiCredential();
        hasHiShumi3 = r3.data == true;
      } catch (_) {
        hasHiShumi3 = false;
      }
      final hasHiShumi = hasHiShumi3;
      if (hasHiShumi && state is AuthStateAuthenticated) {
        _logger.info(
          '[AUTH] Firebase null but HiShumi authenticated — keeping HiShumi session',
        );
        return;
      }
      // D4 / AUTH-2: an explicit terminal backend failure (e.g. the
      // identityConflict forced sign-out) owns the AuthStateError it
      // published — downgrading it to plain unauthenticated would silence the
      // only user-visible outcome of the failure.
      if (state is AuthStateError) {
        _stopSessionValidation();
        return;
      }
      _setState(const AuthState.unauthenticated());
      _stopSessionValidation();
    }
  }

  void _initializeAuthState() {
    _logger.log('[AUTH] _initializeAuthState() called', level: LogLevel.info);
    _authStateSubscription?.cancel();
    Future.delayed(const Duration(seconds: 15), () {
      if (state is AuthStateInitial) {
        _logger.log(
          '[AUTH] STARTUP TIMEOUT: still AuthStateInitial after 15s — forcing unauthenticated',
          level: LogLevel.error,
        );
        _setState(const AuthState.unauthenticated());
      }
    });
    // HiShumi-first startup authority
    _restoreHiShumiSession().then((restored) {
      if (restored) {
        _logger.info('[AUTH] Startup HiShumi restore succeeded');
      } else {
        _logger.info(
          '[AUTH] Startup HiShumi restore not available — unauthenticated',
        );
        if (state is AuthStateInitial) {
          _setState(const AuthState.unauthenticated());
        }
      }
      _setupFirebaseAuthListener();
    });
  }

  /// 🔧 BACKEND SYNC: Sync user with backend and get complete user data
  /// This is the PRIMARY method that handles the full sync flow:
  /// 1. Call /users/sync to ensure user exists in PostgreSQL
  /// 2. Call /users/me to get complete user data including roles
  /// 3. Only then set AuthStateAuthenticated (router can NOW evaluate redirects)
  ///
  /// 🔐 D2 HARD GATE (defense-in-depth): signup exchanges are only reached
  /// after verification. The explicit login/Google paths check
  /// [_mayExchangeVerifiedEmail] BEFORE calling this method; an unverified
  /// signup identity here is routed to the pending-verification state.
  ///
  /// 🔒 MUTEX GUARD: Only one sync operation can run at a time per user session.
  /// Multiple calls for the same userId will be deduplicated.
  ///
  /// 🔐 FLOW AWARENESS: username handling differs by authentication flow:
  /// - Email signup (isEmailSignup=true): Requires the pending username; only username is collected at signup
  /// - Email login (isEmailSignup=false): Does NOT use pending values, does NOT generate new username
  /// - Google login (isEmailSignup=false): Generates username from email for new users
  Future<void> _syncWithBackend(
    String userId,
    User firebaseUser, {
    required bool isEmailSignup,
    required AuthSyncOrigin origin,
    String? termsAcceptedVersion,
    void Function(int generation)? onTransitionStarted,
  }) async {
    final principal = FirebasePrincipal.fromFirebaseUser(firebaseUser);
    _logger.log(
      '[SYNC] Starting backend sync for userId: $userId',
      level: LogLevel.debug,
    );

    // 🔒 GUARD 1: Skip if already in a valid post-sync state
    // RequiresProfileCompletion is a valid completed state (sync succeeded, profile needs username)
    // Re-syncing from this state on token refresh causes splash loop
    if (_syncedUserId == userId) {
      if (state is AuthStateAuthenticated ||
          state is AuthStateRequiresProfileCompletion ||
          state is AuthStateAccountRestricted) {
        _logger.log(
          '[SYNC] Skip sync - already in valid post-sync state',
          level: LogLevel.debug,
        );
        return;
      }
      _logger.log(
        '[SYNC] State mismatch - forcing re-sync',
        level: LogLevel.warning,
      );
      _syncedUserId = null;
    }

    // 🔒 GUARD 2: Wait for ongoing sync if any, then skip
    if (_ongoingSync != null) {
      await _logger.info(
        'Sync already in progress, waiting',
        extra: {'userId': userId},
      );
      await _ongoingSync;
      if (_syncedUserId == userId) {
        await _logger.info(
          'User synced during concurrent call, skipping',
          extra: {'userId': userId},
        );
        return;
      }
    }

    // 🔒 GUARD 3: Mark sync as in progress
    final syncCompleter = Completer<void>();
    _ongoingSync = syncCompleter.future;
    final requestGeneration = _beginHydrationRequest();

    // Phase 2B: session transition ownership for this login attempt. The
    // ticket is pinned before any credential is written; only its commit
    // may activate the binding. Stale tickets fail closed via the gate
    // (no save) and via commit/abort guards (no publish, no cross-talk).
    SessionTransitionTicket? sessionTicket;
    var sessionCommitted = false;

    try {
      // 🔐 D2 HARD GATE (INV-4/INV-8, defense-in-depth): a signup exchange is
      // only reachable after verification. An unverified signup identity here
      // means a caller bypassed the pending-verification state — park it
      // there instead of exchanging. Login/Google unverified sessions are
      // gated before this call and, if the backend still rejects, the
      // EMAIL_NOT_VERIFIED classification below routes them to the same
      // verify screen.
      if (isEmailSignup && !firebaseUser.emailVerified) {
        _logger.warning(
          '[SYNC] Signup exchange blocked: Firebase email not verified (hard gate)',
          extra: {'uid': firebaseUser.uid},
        );
        _pendingVerificationIntent = PendingEmailVerificationIntent(
          email: firebaseUser.email ?? '',
          firebaseUid: firebaseUser.uid,
          username: _authIntent is EmailSignupIntent
              ? (_authIntent as EmailSignupIntent).username
              : null,
        );
        _publishIfCurrent(
          requestGeneration,
          AuthState.pendingEmailVerification(
            email: firebaseUser.email ?? '',
            username: _pendingVerificationIntent!.username,
          ),
        );
        return;
      }

      _publishIfCurrent(
        requestGeneration,
        AuthState.syncingWithBackend(userId, principal: principal),
      );

      if (_userSyncService == null) {
        _logger.log(
          '[SYNC] Backend service not configured — userSyncService is null',
          level: LogLevel.error,
        );
        _setState(const AuthState.unauthenticated());
        return;
      }
      _logger.log('[SYNC] Calling /users/sync...', level: LogLevel.info);

      // 🔐 FLOW AWARENESS: Determine username based on explicit flow type
      String syncUsername;

      if (isEmailSignup) {
        // 📧 EMAIL SIGNUP: Require pending username
        if (_authIntent is! EmailSignupIntent) {
          _logger.error('[SYNC] Email signup missing username');
          _setState(const AuthState.error(AuthFailure.signUpDataMissing));
          return;
        }

        syncUsername = (_authIntent as EmailSignupIntent).username.trim();

        if (syncUsername.isEmpty) {
          _logger.error('[SYNC] Email signup has empty username');
          _setState(const AuthState.error(AuthFailure.usernameRequired));
          return;
        }

        _logger.log(
          '[SYNC] Email signup using pending username: $syncUsername',
          level: LogLevel.debug,
        );
      } else {
        // 🔐 EMAIL LOGIN or GOOGLE: Send empty username — backend decides profileComplete
        syncUsername = '';
        _logger.log(
          '[SYNC] Login/Google - empty username, backend decides profileComplete',
          level: LogLevel.debug,
        );
      }

      // Step 1: Sync user to backend (call /users/sync)
      // Phase 2B: begin the session transition BEFORE any credential is
      // written. The gate refuses stale tickets without touching storage,
      // so a superseded login can never overwrite a newer session.
      sessionTicket = beginTransition();
      onTransitionStarted?.call(sessionTicket.generation);
      final syncResult = await _userSyncService!
          .syncUser(
            username: syncUsername,
            phoneNumber: firebaseUser.phoneNumber,
            credentialGate: credentialGate,
            ticketGeneration: sessionTicket.generation,
            termsAcceptedVersion: termsAcceptedVersion,
          )
          .timeout(
            const Duration(seconds: 15),
            onTimeout: () {
              throw Exception('SYNC TIMEOUT');
            },
          );

      if (syncResult.isError) {
        await _logger.debugSyncFailed(userId, syncResult.error);
        final error = syncResult.error;
        if (syncResult.errorCode == 'SESSION_USER_MISMATCH') {
          _setState(const AuthState.error(AuthFailure.sessionUserMismatch));
          return;
        }

        // 🛡️ SIGN-OUT GUARD: Do not overwrite state if user already signed out
        if (activeFirebaseUser == null || state is AuthStateUnauthenticated) {
          _logger.log(
            '[SYNC] User signed out during sync, preserving Unauthenticated state',
            level: LogLevel.debug,
          );
          return;
        }

        // REGISTRATION USERNAME REJECTION (Stage 1B contract):
        // When the authenticated exchange rejects the registration username,
        // the canonical surface for the correction is the registration form:
        // the session returns to the unauthenticated state (the Firebase
        // identity and the pending signup intent are KEPT, so the sign-up
        // screen retries via retryRegistrationUsername without recreating
        // the account), and the router's exclusive-surface rule moves the
        // user off the verify screen to /welcome. These are terminal
        // business rejections — NOT identity errors: no signOut, no
        // identityInvalid classification.
        final usernameError = registrationUsernameFailureFromCode(
          syncResult.errorCode,
        );
        if (usernameError != null) {
          _logger.warning(
            'Registration username rejected by backend — returning to the '
            'registration flow',
            extra: {'error': error, 'errorCode': syncResult.errorCode},
          );
          _pendingVerificationIntent = null;
          _lastRegistrationUsernameError = usernameError;
          _setState(const AuthState.unauthenticated());
          return;
        }

        // PASS 2A / F1: structured-first classification using the backend's
        // errorCode/statusCode (INVALID_TOKEN, ACCOUNT_DELETED,
        // ACCOUNT_INACTIVE, EMAIL_NOT_VERIFIED, IDENTITY_CONFLICT), falling
        // back to free-text matching only when no structured code is present.
        final errorKind = classifyAuthSyncError(
          error,
          errorCode: syncResult.errorCode,
          statusCode: syncResult.statusCode,
        );

        if (!_isCurrentHydrationRequest(requestGeneration)) {
          return;
        }

        // 🔒 IDENTITY INVALID / ACCOUNT DELETED: Firebase token rejected or
        // account no longer exists - MUST signOut. Leaving the Firebase
        // session alive here would keep the user in an indefinite retry
        // loop against a token/account the backend has already rejected.
        if (errorKind == AuthSyncErrorKind.identityInvalid ||
            errorKind == AuthSyncErrorKind.accountDeleted) {
          _logger.warning(
            'Identity error detected ($errorKind), signing out',
            extra: {'error': error, 'errorCode': syncResult.errorCode},
          );
          await performFirebaseSignOut();
          _setState(const AuthState.unauthenticated());
          return;
        }

        // 🔐 D2: business-flow state — route to the verify-email screen.
        // The backend refused the exchange because the email is unverified.
        // This is NOT degraded (INV-7); no username is known here, so the
        // pending intent is dropped (the user re-authenticates after
        // verifying).
        if (errorKind == AuthSyncErrorKind.pendingEmailVerification) {
          _logger.warning(
            '[SYNC] Backend rejected exchange: email not verified — routing to verify screen',
            extra: {'errorCode': syncResult.errorCode},
          );
          _pendingVerificationIntent = null;
          _publishIfCurrent(
            requestGeneration,
            AuthState.pendingEmailVerification(email: firebaseUser.email ?? ''),
          );
          return;
        }

        // 🔒 D4: canonical identity anomaly — the account row for this email
        // is bound to a different Firebase UID. Terminal: sign out cleanly.
        // Never auto-retried, never silently re-bound. D4 requires the clean
        // sign-out, but AUTH-2 failure visibility means the user must see an
        // explicit outcome instead of a silent kick to /welcome.
        if (errorKind == AuthSyncErrorKind.identityConflict) {
          _logger.warning(
            '[SYNC] Backend rejected exchange: IDENTITY_CONFLICT — signing out cleanly',
            extra: {'errorCode': syncResult.errorCode},
          );
          _pendingVerificationIntent = null;
          _authIntent = null;
          await performFirebaseSignOut();
          _setState(const AuthState.error(AuthFailure.identityConflict));
          return;
        }

        // Account inactive sessions return a terminal auth error.
        // This path returns a terminal auth error when the backend exchange
        // cannot complete. We do not publish an authenticated state until
        // the backend session is fully established.
        if (errorKind == AuthSyncErrorKind.accountInactive) {
          _logger.warning(
            'Account inactive detected during sync',
            extra: {'error': error, 'errorCode': syncResult.errorCode},
          );
          _setState(const AuthState.error(AuthFailure.accountNotActive));
          return;
        }
        // 3A: the backend refused the exchange over Terms acceptance. The
        // Firebase session is KEPT (no sign-out): the user accepts the
        // current Terms (usually via an app update) and retries. The
        // pending signup intent is preserved so a gated retry can reuse it.
        if (errorKind == AuthSyncErrorKind.termsAcceptanceRequired) {
          _logger.warning(
            '[SYNC] Backend rejected exchange: Terms acceptance required — explicit error, no sign-out',
            extra: {'error': error, 'errorCode': syncResult.errorCode},
          );
          _publishIfCurrent(
            requestGeneration,
            const AuthState.error(AuthFailure.termsAcceptanceRequired),
          );
          return;
        }
        // Backend unavailable: timeout, network, and 5xx errors — terminal
        // degraded state. Do not sign out; recovery is explicit via
        // retryBackendSync() (current Firebase identity → _syncWithBackend).
        if (errorKind == AuthSyncErrorKind.backendUnavailable) {
          _logger.warning(
            'Backend unavailable - keeping Firebase session',
            extra: {'error': error},
          );
          _publishIfCurrent(
            requestGeneration,
            const AuthState.backendUnavailable(),
          );
          return;
        }

        // 🔒 BACKEND FAILURE: 4xx validation errors - do NOT signOut
        _logger.warning(
          'Backend sync failed - validation/business error',
          extra: {'error': error},
        );
        _publishIfCurrent(requestGeneration, const AuthState.backendFailure());
        return;
      }

      await _logger.debugSyncSuccess(userId);
      _syncedUserId = userId;

      // 🔐 BACKEND-AUTHORITATIVE PROFILE COMPLETION: Check backend profile_complete flag
      // Profile completion is determined by backend, not by created flag or provider type
      // Backend returns profile_complete = true ONLY if username is set and not empty
      final syncData = syncResult.data!;
      final profileComplete = syncData.profileComplete;

      if (activeFirebaseUser == null || state is AuthStateUnauthenticated) {
        _logger.log(
          '[SYNC] User signed out during sync, preserving Unauthenticated state',
          level: LogLevel.debug,
        );
        return;
      }

      if (!profileComplete) {
        _authIntent = null;
        _publishIfCurrent(
          requestGeneration,
          AuthState.requiresProfileCompletion(
            userId: syncData.userId,
            email: syncData.email ?? firebaseUser.email ?? '',
          ),
        );
        return;
      }

      final backendUserData = syncData.user;
      if (backendUserData == null) {
        _logger.error('[SYNC] Complete exchange response missing backend user');
        _publishIfCurrent(requestGeneration, const AuthState.backendFailure());
        return;
      }

      final backendUser = backendUserData;

      final accountStatus = backendUser.accountStatus ?? AccountStatus.active;
      if (!_isCurrentHydrationRequest(requestGeneration)) {
        return;
      }
      if (accountStatus.isRestricted) {
        _logger.warning('[SYNC] Account restricted: ${accountStatus.apiValue}');
        _publishIfCurrent(
          requestGeneration,
          AuthState.accountRestricted(
            backendUser,
            restrictionType: accountStatus,
          ),
        );
        return;
      }
      _authIntent = null;

      // State A: verify credential material while this ticket is still
      // active, before publishing anything derived from it. A superseded
      // transition fails closed here and never reaches publish or commit.
      final verified = await credentialGate.verifyMaterialPresent(
        ticketGeneration: sessionTicket.generation,
      );
      if (verified.isError) {
        await _logger.warning(
          'Credential verification failed; not publishing session',
          extra: {'error': verified.error, 'code': verified.errorCode},
        );
        return;
      }

      // Canonical session establishment: commit and publish atomically so
      // observers never see an authenticated state without its committed
      // binding. A stale ticket/era establishes nothing and leaves the
      // previous state untouched.
      final commitTicket = sessionTicket;
      if (_commitSessionAuthenticated(
        commitTicket,
        hydrationTicket: requestGeneration,
        user: backendUser,
        emailVerified: firebaseUser.emailVerified,
      )) {
        sessionCommitted = true;
        if (origin == AuthSyncOrigin.userLogin ||
            origin == AuthSyncOrigin.userSignup) {
          _schedulePostAuthLocale(
            SessionBinding(
              userId: backendUser.id,
              generation: commitTicket.generation,
            ),
          );
        }
      }

      // The session is committed above. Validation and analytics are
      // non-critical side effects: their failure must not overwrite the
      // committed AuthState or be classified as an authentication failure.
      try {
        _startSessionValidation();
      } catch (e) {
        _logger.warning(
          'Session validation could not start after authentication',
          extra: {'error': e.toString()},
        );
      }
      try {
        await _emitAuthenticationLifecycleEvent(origin, backendUser.id);
      } catch (e) {
        _logger.warning(
          'Authentication lifecycle analytics failed after commit',
          extra: {'error': e.toString()},
        );
      }
    } catch (e, stackTrace) {
      final errorStr = e.toString();
      _logger.error(
        '[SYNC ERROR] $e',
        extra: {'stackTrace': stackTrace.toString()},
      );
      await _logger.debugSyncException(userId, errorStr, stackTrace.toString());

      // 🛡️ SIGN-OUT GUARD: Do not overwrite state if user already signed out
      if (activeFirebaseUser == null || state is AuthStateUnauthenticated) {
        _logger.log(
          '[SYNC] User signed out during exception, preserving Unauthenticated state',
          level: LogLevel.debug,
        );
        return;
      }

      // PASS 2A / F1: no Result is available in a caught exception (it's a
      // raw Dart/Firebase-SDK throw, not an HTTP response), so this always
      // falls back to free-text matching inside classifyAuthSyncError.
      final errorKind = classifyAuthSyncError(errorStr);

      // 🔒 IDENTITY ERROR in catch - MUST signOut
      if (errorKind == AuthSyncErrorKind.identityInvalid ||
          errorKind == AuthSyncErrorKind.accountDeleted) {
        await performFirebaseSignOut();
        _setState(const AuthState.unauthenticated());
        return;
      }

      // 🔒 ACCOUNT INACTIVE in catch - unreachable in practice (no
      // structured code is ever available here), kept for consistency.
      if (errorKind == AuthSyncErrorKind.accountInactive) {
        _setState(const AuthState.error(AuthFailure.accountNotActive));
        return;
      }

      // 🔒 BACKEND UNAVAILABLE in catch - do NOT signOut
      if (errorKind == AuthSyncErrorKind.backendUnavailable) {
        _publishIfCurrent(
          requestGeneration,
          const AuthState.backendUnavailable(),
        );
        return;
      }

      // 🔒 BACKEND FAILURE in catch - do NOT signOut
      _publishIfCurrent(requestGeneration, const AuthState.backendFailure());
    } finally {
      _ongoingSync = null;
      // Phase 2B: a login that never committed must not leave a dangling
      // transition. Aborting a stale ticket is a harmless no-op, so this
      // also covers the case where a newer transition already took over.
      final pendingTicket = sessionTicket;
      if (!sessionCommitted && pendingTicket != null) {
        abortTransition(pendingTicket);
      }
      // D2-A: clear login intents, keep EmailSignupIntent for retry (USERNAME_TAKEN)
      if (_authIntent is! EmailSignupIntent) {
        _authIntent = null;
      }
      syncCompleter.complete();
      _logger.log('[SYNC] Backend sync complete', level: LogLevel.debug);
    }
  }

  /// Emit the analytics lifecycle event for a successful backend sync.
  ///
  /// `login` is emitted ONLY for an authentication the user explicitly
  /// performed. Session restore/refresh get their own distinct events, so a
  /// single successful login yields exactly one `login`.
  Future<void> _emitAuthenticationLifecycleEvent(
    AuthSyncOrigin origin,
    String userId,
  ) async {
    switch (origin) {
      case AuthSyncOrigin.userLogin:
        await _analytics.logEvent(
          AnalyticsEvents.login,
          parameters: {AnalyticsParams.method: _loginMethod()},
          userId: userId,
        );
      case AuthSyncOrigin.userSignup:
        // `sign_up` is emitted by the registration flow. A signup exchange is
        // not a user login and must not inflate login counts.
        break;
      case AuthSyncOrigin.sessionRestore:
        await _analytics.logEvent(
          AnalyticsEvents.sessionRestored,
          parameters: {
            AnalyticsParams.method: AnalyticsAuthMethods.sessionRestore,
          },
          userId: userId,
        );
      case AuthSyncOrigin.sessionRefresh:
        await _analytics.logEvent(
          AnalyticsEvents.sessionRefreshed,
          parameters: {
            AnalyticsParams.method: AnalyticsAuthMethods.sessionRefresh,
          },
          userId: userId,
        );
    }
  }

  String _loginMethod() {
    final intent = _authIntent;
    if (intent is GoogleLoginIntent) return AnalyticsAuthMethods.google;
    return AnalyticsAuthMethods.email;
  }

  /// D2 HARD GATE (INV-8): the backend exchange is single-path and
  /// verified-only. Returns true when the CURRENT Firebase identity's email
  /// is verified and the caller may proceed; otherwise parks the session in
  /// [AuthStatePendingEmailVerification] (router → /auth/verify-email) and
  /// returns false. There is no "exchange dulu, gating belakangan" path.
  bool _mayExchangeVerifiedEmail(User firebaseUser) {
    if (firebaseUser.emailVerified) return true;
    _logger.warning(
      '[AUTH] Exchange blocked: Firebase email not verified (hard gate)',
      extra: {'uid': firebaseUser.uid},
    );
    _publishIfCurrent(
      _beginHydrationRequest(),
      AuthState.pendingEmailVerification(email: firebaseUser.email ?? ''),
    );
    return false;
  }

  /// Consumes the stored pending Google credential when it provably belongs
  /// to the CURRENT Firebase session (same UID + email). A stale/mismatched
  /// intent (and its credential) is discarded — it must never be linked to
  /// the wrong account.
  AuthCredential? _takePendingGoogleCredentialFor(User firebaseUser) {
    final intent = _pendingVerificationIntent;
    if (intent == null) return null;
    _pendingVerificationIntent = null;
    if (intent.googleCredential != null && intent.matches(firebaseUser)) {
      return intent.googleCredential;
    }
    return null;
  }

  /// Verify-screen "continue" authority (D2): runs once Firebase reports the
  /// email as verified. This is the ONLY bridge from the
  /// pending-verification state back into the canonical exchange
  /// (INV-8: verify → exchange, one path, no "coba exchange dulu").
  ///
  /// - Signup intent → exchange carries the pending username
  /// - Mixed-provider intent (D1) → the stored Google credential is linked
  ///   into this identity first (one Firebase UID per human); on link
  ///   failure the intent is KEPT so the user can retry from the screen
  /// - Plain login intent → normal login exchange
  Future<void> checkPendingEmailVerification() async {
    final firebaseUser = activeFirebaseUser;
    if (firebaseUser == null) {
      _pendingVerificationIntent = null;
      _setState(const AuthState.unauthenticated());
      return;
    }

    try {
      await firebaseUser.reload();
    } catch (e) {
      _logger.warning(
        '[AUTH] reload() failed while checking verification',
        extra: {'error': e.toString()},
      );
    }
    final current = activeFirebaseUser;
    if (current == null) {
      _pendingVerificationIntent = null;
      _setState(const AuthState.unauthenticated());
      return;
    }

    if (!current.emailVerified) {
      // Still unverified — stay parked on the verify screen.
      _publishIfCurrent(
        _beginHydrationRequest(),
        AuthState.pendingEmailVerification(email: current.email ?? ''),
      );
      return;
    }

    // Stale intent for a different identity is discarded; a matching intent
    // hands its Google credential to the D1 linking step below.
    final intent = _pendingVerificationIntent;
    if (intent != null && !intent.matches(current)) {
      _logger.warning(
        '[AUTH] Pending verification intent belongs to a different Firebase '
        'identity — discarding',
        extra: {'intentUid': intent.firebaseUid, 'sessionUid': current.uid},
      );
      _pendingVerificationIntent = null;
    }

    final matchingIntent = _pendingVerificationIntent;
    final credential = matchingIntent?.googleCredential;
    if (credential != null) {
      // D1: unify the Google identity into THIS Firebase user before the
      // exchange. Failure keeps the intent so the user can retry from the
      // verify screen — no silent retry, no lost credential.
      final linkResult = await _authRepository.signInWithGoogle(
        pendingGoogleCredential: credential,
      );
      if (linkResult.isError) {
        _logger.warning(
          '[AUTH] Linking pending Google credential failed',
          extra: {'error': linkResult.error},
        );
        _setState(AuthState.error(authFailureFromCode(linkResult.error)));
        return;
      }
    }

    // POST-VERIFICATION CLAIM FRESHNESS (D2 bridge authority): verification
    // just landed OUT-OF-BAND (user clicked the email link). The Firebase
    // user PROFILE now reports emailVerified=true after reload(), but the
    // cached ID token can still carry the stale `email_verified: false`
    // claim — and the backend exchange reads the CLAIM, not the profile.
    // A stale claim makes the backend snapshot email_verified_at=NULL on
    // account creation (profile never meets the verified requirement) or
    // reject with EMAIL_NOT_VERIFIED for unbound rows (verify-screen loop).
    // Force-refresh HERE — the single bridge from verification to exchange —
    // so the exchange always carries fresh claims. Best-effort: a failed
    // refresh leaves the cached token; the exchange then either succeeds or
    // classifies to the visible verify/degraded surfaces (never silent).
    try {
      await current.getIdToken(true);
    } catch (e) {
      _logger.warning(
        '[AUTH] Post-verification ID token refresh failed — exchange will use '
        'the cached token',
        extra: {'error': e.toString()},
      );
    }

    // Consume the intent: carry the signup username into the exchange.
    _pendingVerificationIntent = null;
    final username = matchingIntent?.username?.trim() ?? '';
    if (username.isNotEmpty) {
      _authIntent = EmailSignupIntent(username);
    }
    _syncedUserId = null;
    await _syncWithBackend(
      current.uid,
      current,
      isEmailSignup: _authIntent is EmailSignupIntent,
      origin: _authIntent is EmailSignupIntent
          ? AuthSyncOrigin.userSignup
          : AuthSyncOrigin.userLogin,
      // Post-verification email signup: the exchange creates the user, so
      // the acceptance obtained on the signup form travels with it.
      termsAcceptedVersion:
          _authIntent is EmailSignupIntent ? kTermsDocumentVersion : null,
    );
  }

  /// Sign in dengan email dan password
  ///
  /// 🔒 DETERMINISTIC FLOW (AUTH-2): Explicit login CANONICAL COMPLETION.
  ///
  /// This is the SINGLE canonical login-completion authority for email.
  /// The explicit success path runs the D2 hard gate, completes the D1
  /// mixed-provider link when a pending Google credential exists, and then
  /// calls the canonical backend sync directly. The Firebase listener is
  /// still used for session lifecycle / external auth changes, but it
  /// DEDUPES against the same `_syncedUserId` / `in-flight` guards, so:
  ///   - explicit completion + listener event  → single backend exchange
  ///   - no double credential write
  ///   - no stale state overwrite
  ///   - no stranded login
  ///
  /// Terminal failure (backendFailure / backendUnavailable) is surfaced as an
  /// explicit AuthState so the UI can render a visible error + retry instead
  /// of silently stopping on the Login screen.
  Future<void> signInWithEmail({
    required String email,
    required String password,
  }) async {
    _authIntent = const EmailLoginIntent();
    _setState(const AuthState.loading());

    final result = await _authRepository.signInWithEmail(
      email: email,
      password: password,
    );

    if (result.isError) {
      _authIntent = null;
      _setState(AuthState.error(authFailureFromCode(result.error)));
      return;
    }

    // Success: complete login through the canonical backend sync authority.
    // Do NOT navigate manually — the router reacts to the resulting AuthState.
    final firebaseUser = activeFirebaseUser;
    if (firebaseUser == null) {
      _authIntent = null;
      _setState(const AuthState.unauthenticated());
      return;
    }

    // D1 mixed-provider: a previously stored Google credential for THIS
    // identity is unified into it — after verification when the email is
    // still unverified (credential travels with the parked intent), or
    // immediately before the exchange when already verified.
    final pendingCredential = _takePendingGoogleCredentialFor(firebaseUser);

    // D2 HARD GATE: unverified email NEVER reaches the exchange — the
    // session parks on the verify-email screen, carrying the pending Google
    // credential so the D1 link happens once verification lands.
    if (!firebaseUser.emailVerified) {
      _pendingVerificationIntent = PendingEmailVerificationIntent(
        email: firebaseUser.email ?? '',
        firebaseUid: firebaseUser.uid,
        googleCredential: pendingCredential,
      );
      _publishIfCurrent(
        _beginHydrationRequest(),
        AuthState.pendingEmailVerification(email: firebaseUser.email ?? ''),
      );
      _authIntent = null;
      return;
    }

    if (pendingCredential != null) {
      final linkResult = await _authRepository.signInWithGoogle(
        pendingGoogleCredential: pendingCredential,
      );
      if (linkResult.isError) {
        _authIntent = null;
        _setState(AuthState.error(authFailureFromCode(linkResult.error)));
        return;
      }
    }

    await _syncWithBackend(
      firebaseUser.uid,
      firebaseUser,
      isEmailSignup: false,
      origin: AuthSyncOrigin.userLogin,
    );
    // _authIntent cleared in _syncWithBackend finally.
  }

  /// Sign in dengan Google
  ///
  /// 🔒 DETERMINISTIC FLOW: explicit canonical completion (same as email).
  ///
  /// 🛡️ RE-ENTRANCY GUARD: Prevent multiple rapid taps from triggering
  /// multiple flows.
  /// Sign in dengan Google.
  ///
  /// [termsAcceptedVersion] carries the Terms acceptance obtained in-session
  /// on the SIGNUP screen (see [kTermsDocumentVersion]). The LOGIN screen
  /// passes nothing: signing in must never imply acceptance.
  Future<void> signInWithGoogle({String? termsAcceptedVersion}) async {
    // 🛡️ GUARD: Ignore if already signing in (user double-tapped button)
    if (_isGoogleSigningIn) {
      await _logger.debug('Google sign-in already in progress, ignoring tap');
      return;
    }

    _isGoogleSigningIn = true;
    _authIntent = const GoogleLoginIntent();
    try {
      final userBefore = activeFirebaseUser;
      final pendingCredential = userBefore == null
          ? null
          : _takePendingGoogleCredentialFor(userBefore);

      final result = await _authRepository.signInWithGoogle(
        pendingGoogleCredential: pendingCredential,
      );

      if (result.isError) {
        _authIntent = null;
        _setState(AuthState.error(authFailureFromCode(result.error)));
        return;
      }

      // Success: complete login through the canonical backend sync authority.
      // Do NOT navigate manually - the router reacts to the resulting AuthState.
      final firebaseUser = activeFirebaseUser;
      if (firebaseUser == null) {
        _authIntent = null;
        _setState(const AuthState.unauthenticated());
        return;
      }

      // D2 HARD GATE: unverified email NEVER reaches the exchange — the
      // session parks on the verify-email screen. A consumed pending Google
      // credential travels with the parked intent so the D1 link runs after
      // verification (the repository re-parked its own copy on conflict).
      if (!firebaseUser.emailVerified) {
        _pendingVerificationIntent = PendingEmailVerificationIntent(
          email: firebaseUser.email ?? '',
          firebaseUid: firebaseUser.uid,
          googleCredential: pendingCredential,
        );
        _publishIfCurrent(
          _beginHydrationRequest(),
          AuthState.pendingEmailVerification(email: firebaseUser.email ?? ''),
        );
        _authIntent = null;
        return;
      }

      // Verified: unify the pending Google credential (if any) into this
      // identity right before the exchange.
      if (pendingCredential != null) {
        final linkResult = await _authRepository.signInWithGoogle(
          pendingGoogleCredential: pendingCredential,
        );
        if (linkResult.isError) {
          _authIntent = null;
          _setState(AuthState.error(authFailureFromCode(linkResult.error)));
          return;
        }
      }

      await _syncWithBackend(
        firebaseUser.uid,
        firebaseUser,
        isEmailSignup: false,
        origin: AuthSyncOrigin.userLogin,
        // Google signup (new user) carries the acceptance gated on the
        // signup screen; Google login carries nothing and is never blocked.
        termsAcceptedVersion: termsAcceptedVersion,
      );
      // _authIntent cleared in _syncWithBackend finally.
    } finally {
      _isGoogleSigningIn = false;
    }
  }

  /// Sign up dengan Google (same as sign in for Google).
  ///
  /// [termsAcceptedVersion] must be the version the user accepted on the
  /// signup screen (gated by the checkbox there). Without it, a new Google
  /// user cannot be created once an active Terms version is configured —
  /// by backend design, never bypassed client-side.
  Future<void> signUpWithGoogle({String? termsAcceptedVersion}) async {
    // Google sign up is the same as sign in - it auto-creates user if not exists
    await signInWithGoogle(termsAcceptedVersion: termsAcceptedVersion);
  }

  /// Sign up dengan email dan password
  ///
  /// 🔐 D2 HARD GATE: signup NEVER exchanges before verification.
  /// Flow: create Firebase account → sendEmailVerification (repository) →
  /// park in [AuthStatePendingEmailVerification] (router → verify screen)
  /// → user verifies → [checkPendingEmailVerification] runs the single
  /// exchange with the pending username (INV-8).
  Future<void> signUpWithEmail({
    required String email,
    required String password,
    required String username,
  }) async {
    final trimmedUsername = username.trim();

    if (trimmedUsername.isEmpty) {
      _setState(const AuthState.error(AuthFailure.usernameRequired));
      return;
    }

    _lastRegistrationUsernameError = null;
    _setState(const AuthState.loading());

    final result = await _authRepository.signUpWithEmail(
      email: email,
      password: password,
    );

    if (result.isError) {
      _setState(AuthState.error(authFailureFromCode(result.error)));
      return;
    }

    final firebaseUser = activeFirebaseUser;
    if (firebaseUser == null) {
      _setState(const AuthState.unauthenticated());
      return;
    }

    await _analytics.logEvent(
      AnalyticsEvents.signUp,
      parameters: {AnalyticsParams.method: AnalyticsAuthMethods.email},
      userId: firebaseUser.uid,
    );

    if (!firebaseUser.emailVerified) {
      // D2 HARD GATE: park in the explicit verification state. The pending
      // username travels with the intent so the post-verification exchange
      // completes registration without asking again.
      _pendingVerificationIntent = PendingEmailVerificationIntent(
        email: firebaseUser.email ?? '',
        firebaseUid: firebaseUser.uid,
        username: trimmedUsername,
      );
      _logger.info(
        '[AUTH] Signup verification email sent — waiting for verification '
        'before exchange',
        extra: {'uid': firebaseUser.uid},
      );
      _publishIfCurrent(
        _beginHydrationRequest(),
        AuthState.pendingEmailVerification(
          email: firebaseUser.email ?? '',
          username: trimmedUsername,
        ),
      );
      return;
    }

    // Already verified (e.g. re-provisioned identity): go straight to the
    // canonical exchange. The checkbox on the signup form gated this call,
    // so the in-session acceptance travels with the user-creating exchange.
    _authIntent = EmailSignupIntent(trimmedUsername);
    await _syncWithBackend(
      firebaseUser.uid,
      firebaseUser,
      isEmailSignup: true,
      origin: AuthSyncOrigin.userSignup,
      termsAcceptedVersion: kTermsDocumentVersion,
    );
    // _authIntent cleared in _syncWithBackend (keep for retry on USERNAME_TAKEN)
  }

  /// True while an email signup exchange is mid-flight with a pending
  /// registration username.
  bool get hasPendingRegistration => _authIntent is EmailSignupIntent;

  /// Retry the authenticated exchange with a corrected registration username.
  ///
  /// Stage 1C — Part B recovery. When the backend rejects the first username
  /// choice (USERNAME_TAKEN / USERNAME_RESERVED), the Firebase account already
  /// exists, so re-running `signUpWithEmail` would hit EMAIL_ALREADY_IN_USE.
  /// Instead this re-runs ONLY the authenticated exchange with the corrected
  /// username — the Firebase account is never recreated and no session is
  /// broken. The canonical backend assigns the corrected username exactly once
  /// (Stage 1A), then a full session / authenticated state is emitted.
  ///
  /// D2: if the email is somehow still unverified, the corrected username is
  /// parked into the pending-verification intent instead of being exchanged.
  Future<void> retryRegistrationUsername(String normalizedUsername) async {
    final trimmed = normalizedUsername.trim();
    if (trimmed.isEmpty) {
      _setState(const AuthState.error(AuthFailure.usernameRequired));
      return;
    }

    _lastRegistrationUsernameError = null;

    final firebaseUser = activeFirebaseUser;
    if (firebaseUser == null) {
      _setState(const AuthState.unauthenticated());
      return;
    }

    if (!firebaseUser.emailVerified) {
      _pendingVerificationIntent = PendingEmailVerificationIntent(
        email: firebaseUser.email ?? '',
        firebaseUid: firebaseUser.uid,
        username: trimmed,
      );
      _publishIfCurrent(
        _beginHydrationRequest(),
        AuthState.pendingEmailVerification(
          email: firebaseUser.email ?? '',
          username: trimmed,
        ),
      );
      return;
    }

    _authIntent = EmailSignupIntent(trimmed);
    _syncedUserId = null;

    _logger.log(
      '[AUTH] Retrying registration username: $trimmed',
      level: LogLevel.debug,
    );

    await _syncWithBackend(
      firebaseUser.uid,
      firebaseUser,
      isEmailSignup: true,
      origin: AuthSyncOrigin.userSignup,
      // Retry inherits the acceptance obtained on the signup form: reaching
      // this path required passing its checkbox gate.
      termsAcceptedVersion: kTermsDocumentVersion,
    );
  }

  /// Sign out user — the canonical manual + forced logout.
  ///
  /// RESULT CONTRACT:
  /// - `true`  — the HiShumi session is TERMINATED. Local credential cleared,
  ///     auth state reached [AuthStateUnauthenticated]. Backend revocation
  ///   and Firebase/Google sign-out are best-effort; their failures are
  ///   logged but do NOT un-terminate the session.
  /// - `false` — defensive only: an unexpected error prevented the session
  ///   from reaching a signed-out state. Callers must treat this as "the
  ///   session may still be alive" and NOT navigate to /welcome.
  ///
  /// IMPORTANT: FCM cleanup is done BEFORE Firebase Auth sign out
  /// to ensure we can delete the token from Firestore while user is authenticated.
  /// This prevents notifications from going to wrong user after account switch.
  ///
  /// 🔒 DETERMINISTIC FIX: Reset sync locks on logout to ensure
  /// next login session starts fresh without stale sync state.
  ///
  /// SINGLE-FLIGHT: concurrent signOut() calls (e.g. a user-initiated
  /// logout racing a session-expiry signal from the AuthInterceptor) join
  /// the in-flight future instead of starting a second concurrent cleanup.
  /// signOutAll() uses a SEPARATE slot — it must always run its own
  /// logout-all obligation.
  Future<bool> signOut() {
    final ongoing = _ongoingSignOut;
    if (ongoing != null) return ongoing;
    final future = _doSignOut();
    _ongoingSignOut = future;
    return future.whenComplete(() {
      _ongoingSignOut = null;
    });
  }

  Future<bool> _doSignOut() async {
    _stopSessionValidation();

    // Phase 2C: logout owns a session transition so its credential
    // mutations are ticket-checked; a superseded logout can never clear
    // another session's credentials.
    final logoutTicket = beginTransition();
    try {
      final currentState = state;
      // 1. Attempt backend logout BEFORE any credential mutation, snapshotting
      // the token first so later cleanup cannot strip it mid-flight.
      if (currentState is AuthStateAuthenticated) {
        try {
          // AUTH-2 (CREDENTIAL AUTHORITY): read via the canonical credential
          // boundary (readHiShumiRefreshToken), not the legacy getRefreshToken().
          final refreshResult = await _localStorage.readHiShumiRefreshToken();
          final refreshToken = refreshResult.data?.trim();
          final fcmService = ref.read(fcmServiceProvider);
          final fcmToken = fcmService.fcmToken?.trim();
          String? deviceId;
          if (fcmToken == null || fcmToken.isEmpty) {
            final deviceIdResult = await _localStorage.getString(
              StorageKeys.deviceId,
            );
            deviceId = deviceIdResult.data?.trim();
          }

          if (refreshToken != null && refreshToken.isNotEmpty) {
            final result = await _authRepository.logoutCurrentSession(
              refreshToken: refreshToken,
              fcmToken: fcmToken != null && fcmToken.isNotEmpty ? fcmToken : null,
              deviceId: deviceId != null && deviceId.isNotEmpty ? deviceId : null,
            );

            if (result.isError) {
              await _logger.warning(
                'Backend logout failed; local logout will continue',
                extra: {'error': result.error},
              );
            }
          } else {
            await _logger.warning(
              'Backend logout skipped because refresh token was unavailable',
              extra: {'userId': currentState.user.id},
            );
          }
        } catch (e) {
          await _logger.warning(
            'Backend logout failed; local logout will continue',
            extra: {'error': e.toString()},
          );
        }
      }

      // Gated credential removal: fails closed on a stale ticket (a newer
      // transition owns the future) or on a storage error, without ever
      // claiming a logout that was not verified.
      final clearResult = await credentialGate.clearCredentials(
        ticketGeneration: logoutTicket.generation,
      );
      if (clearResult.isError) {
        await _logger.warning(
          'Logout credential clear failed; not claiming logout',
          extra: {'error': clearResult.error},
        );
        return false;
      }
      final clearRestrictedResult =
          await credentialGate.clearRestrictedCredential(
            ticketGeneration: logoutTicket.generation,
          );
      if (clearRestrictedResult.isError) {
        await _logger.warning(
          'Logout restricted credential clear failed; not claiming logout',
          extra: {'error': clearRestrictedResult.error},
        );
        return false;
      }
      final verified = await credentialGate.verifyMaterialAbsent(
        ticketGeneration: logoutTicket.generation,
      );
      if (verified.isError) {
        await _logger.warning(
          'Logout could not verify credential removal; not claiming logout',
          extra: {'error': verified.error},
        );
        return false;
      }

    // 2. Cleanup FCM BEFORE sign out (while user is still authenticated)
    if (currentState is AuthStateAuthenticated) {
      try {
        final fcmService = ref.read(fcmServiceProvider);
        await fcmService.cleanup(userId: currentState.user.id);
      } catch (e) {
        // Log but don't block sign out
        await _logger.warning(
          'FCM cleanup failed during sign out',
          extra: {'error': e.toString()},
        );
      }
    }

    // Presence is server-derived via WS lease; no mobile writer needed.

    // Realtime transport lifecycle is owned by RealtimeCoordinator, which
    // reacts to this auth-state transition. AuthController must not be a
    // second connection owner.

    // 3. Track logout event (before auth state changes)
    if (currentState is AuthStateAuthenticated) {
      await _analytics.logEvent(
        AnalyticsEvents.logout,
        userId: currentState.user.id,
      );
    }

    // 4. Reset sync locks - critical for deterministic flow on next login
    _syncedUserId = null;
    _ongoingSync = null;
    _pendingVerificationIntent = null;
    // INTENT IS A SYNC LOCK TOO: a login/signup intent that outlives the
    // session would make the next session's listener emissions defer to a
    // flow that no longer exists (competing authority across sessions).
    _authIntent = null;

    // 5. Firebase Auth sign-out — best-effort external cleanup.
    //    The HiShumi session is already terminated at this point (backend
    //    revoked, local credential cleared, sync locks reset). A Firebase/
    //    Google failure does NOT resurrect the session (the G7 guard blocks
    //    it on next startup because the HiShumi credential is gone) and
    //    must NOT be reported as a logout failure — the session IS over.
    final result = await _authRepository.signOut();
    if (result.isError) {
      await _logger.warning(
        'Firebase/Google sign-out failed; HiShumi session is already terminated',
        extra: {'error': result.error},
      );
    }

    _setState(const AuthState.unauthenticated());
    return true;
    } finally {
      // A superseded logout must not disturb the newer transition; an
      // active ticket is retired here so no dangling transition remains.
      abortTransition(logoutTicket);
    }
  }

  /// Sign out from all devices (logout-all).
  ///
  /// Uses a DEDICATED single-flight slot (not shared with [signOut]) so
  /// that a concurrent signOut() can never cause this method to skip its
  /// logout-all backend obligation.
  Future<bool> signOutAll() {
    final ongoing = _ongoingSignOutAll;
    if (ongoing != null) return ongoing;
    final future = _doSignOutAll();
    _ongoingSignOutAll = future;
    return future.whenComplete(() {
      _ongoingSignOutAll = null;
    });
  }

  Future<bool> _doSignOutAll() async {
    _stopSessionValidation();
    // Phase 2C: logout-all owns a session transition so its credential
    // mutations are ticket-checked; a superseded logout-all can never
    // clear another session's credentials.
    final logoutAllTicket = beginTransition();
    try {
      final currentState = state;
      if (currentState is AuthStateAuthenticated) {
        try {
          final result = await _authRepository.logoutAllSessions();
          if (result.isError) {
            await _logger.warning(
              'Backend logout-all failed; local logout will continue',
              extra: {'error': result.error},
            );
          }
        } catch (e) {
          await _logger.warning(
            'Backend logout-all failed; local logout will continue',
            extra: {'error': e.toString()},
          );
        }
      }
      // Gated credential removal: fails closed on a stale ticket or a
      // storage error instead of claiming an unverified logout.
      final clearResult = await credentialGate.clearCredentials(
        ticketGeneration: logoutAllTicket.generation,
      );
      if (clearResult.isError) {
        await _logger.warning(
          'Logout-all credential clear failed; not claiming logout',
          extra: {'error': clearResult.error},
        );
        return false;
      }
      final clearRestrictedResult =
          await credentialGate.clearRestrictedCredential(
            ticketGeneration: logoutAllTicket.generation,
          );
      if (clearRestrictedResult.isError) {
        await _logger.warning(
          'Logout-all restricted credential clear failed; not claiming logout',
          extra: {'error': clearRestrictedResult.error},
        );
        return false;
      }
      final verified = await credentialGate.verifyMaterialAbsent(
        ticketGeneration: logoutAllTicket.generation,
      );
      if (verified.isError) {
        await _logger.warning(
          'Logout-all could not verify credential removal; not claiming logout',
          extra: {'error': verified.error},
        );
        return false;
      }
      // Realtime transport lifecycle is owned by RealtimeCoordinator (auth-state
      // reaction), not by the auth flow.
      if (currentState is AuthStateAuthenticated) {
        await _analytics.logEvent(
          AnalyticsEvents.logout,
          parameters: {AnalyticsParams.allDevices: true},
          userId: currentState.user.id,
        );
      }
      _syncedUserId = null;
      _ongoingSync = null;
      _pendingVerificationIntent = null;
      // Firebase Auth sign-out — best-effort external cleanup. Same contract
      // as _doSignOut: the HiShumi session is already terminated; a failure
      // is logged, not reported as a logout failure.
      final result = await _authRepository.signOut();
      if (result.isError) {
        await _logger.warning(
          'Firebase/Google sign-out failed during logout-all; '
          'HiShumi session is already terminated',
          extra: {'error': result.error},
        );
      }
      _setState(const AuthState.unauthenticated());
      return true;
    } finally {
      abortTransition(logoutAllTicket);
    }
  }

  /// Degraded manual recovery: retry backend sync using the current
  /// Firebase identity. This is the sole recovery producer for
  /// AuthStateBackendUnavailable / AuthStateBackendFailure (no automatic
  /// timer). Called by the Splash degraded UI "Coba Lagi".
  ///
  /// D2: an unverified session is routed to the verify-email screen by the
  /// hard gate — never to the exchange.
  Future<void> retryBackendSync() async {
    final firebaseUser = activeFirebaseUser;
    if (firebaseUser == null) {
      _setState(const AuthState.unauthenticated());
      return;
    }

    _logger.info('Manual retry triggered for backend sync');

    if (!_mayExchangeVerifiedEmail(firebaseUser)) return;

    // Clear sync flag to force fresh sync
    _syncedUserId = null;

    // Trigger backend sync
    _syncWithBackend(
      firebaseUser.uid,
      firebaseUser,
      isEmailSignup: false,
      origin: AuthSyncOrigin.sessionRestore,
      // Manual retry preserves an in-flight email-signup intent: its
      // exchange creates the user, so the acceptance travels with it.
      // Pure restores send nothing and can never imply acceptance.
      termsAcceptedVersion:
          _authIntent is EmailSignupIntent ? kTermsDocumentVersion : null,
    );
  }

  /// Verify-screen resend authority (D2): sends the verification email for
  /// the CURRENT pending-verification session. Returns true when Firebase
  /// accepted the send; false otherwise (error state is set for display).
  /// This is the ONLY resend path in the app — the profile resend path is
  /// dead under the hard gate (an authenticated user is always verified).
  Future<bool> resendVerificationEmail() async {
    final result = await _authRepository.sendEmailVerification();
    if (result.isError) {
      _logger.warning(
        '[AUTH] Resend verification email failed',
        extra: {'error': result.error},
      );
      return false;
    }
    return true;
  }

  /// Change password for the CURRENT session — local outcome only.
  ///
  /// SESSION INTEGRITY (AUTH-H2 G3): a wrong current password or a failed
  /// `updatePassword` is a PER-FORM failure while the session itself is
  /// still valid. It must NOT mutate the global AuthState —
  /// `AuthState.error` maps to AppAuthStatus.unauthenticated, which the
  /// router turns into a forced /welcome kick that discards a live session
  /// and hides the real error from the security surface. The surface
  /// renders the returned message inline — the same presentational-only
  /// contract as the complete-profile username rejections.
  ///
  /// Returns null on success, or the error message to show inline.
  Future<String?> changePassword({
    required String currentPassword,
    required String newPassword,
  }) async {
    final result = await _authRepository.changePassword(
      currentPassword: currentPassword,
      newPassword: newPassword,
    );

    if (result.isError) {
      return result.error ?? ApiFailure.unknown.name;
    }

    return null;
  }

  /// Update user profile
  Future<bool> updateProfile({
    String? photoUrl,
    String? username,
    String? bio,
    String? phoneNumber,
    String? coverPhotoUrl,
    String? instagramHandle,
    String? facebookHandle,
    String? tiktokHandle,
    String? twitterHandle,
    DateTime? phoneVerifiedAt,
  }) async {
    final result = await _authRepository.updateProfile(
      photoUrl: photoUrl,
      username: username,
      bio: bio,
      phoneNumber: phoneNumber,
      coverPhotoUrl: coverPhotoUrl,
      instagramHandle: instagramHandle,
      facebookHandle: facebookHandle,
      tiktokHandle: tiktokHandle,
      twitterHandle: twitterHandle,
      phoneVerifiedAt: phoneVerifiedAt,
    );

    if (result.isSuccess) {
      // Preserve current emailVerified flag — profile update does not affect
      // email-verification status.
      await forceRefreshAuthState();
      // EVENT-DRIVEN FRESHNESS — a saved edit must invalidate the canonical
      // profile cache. It re-fetches on its next read (one GET for the
      // profile page + About tab). Without this the UI would keep showing the
      // pre-edit cover until the app restarted.
      // REMOVED 4E-5B: the legacy profileStreamProvider invalidation died
      // with the provider (zero consumers).
      ref.invalidate(profileViewDataProvider);
      // AVATAR CACHE LIFECYCLE: feed cards read avatar URLs through
      // AvatarCacheService (static 5-minute cache). A saved avatar change must
      // evict the initiating user's entry or the feed keeps rendering the
      // pre-edit avatar until TTL. Non-fatal: a cache-clear failure never
      // turns a successful save into an error.
      try {
        final current = state;
        if (current is AuthStateAuthenticated) {
          ref.read(avatarCacheServiceProvider).clearUserCache(current.user.id);
        }
      } catch (e) {
        _logger.warning(
          'Avatar cache clear after profile update failed (non-fatal)',
          extra: {'error': e.toString()},
        );
      }
      return true;
    } else {
      // PER-FORM FAILURE (same contract as changePassword): a rejected
      // profile PATCH must NOT mutate the global auth state.
      // AuthState.error maps to AppAuthStatus.unauthenticated, which the
      // router turns into a forced /welcome kick — a transient save failure
      // would discard the edit surface and the user's drafts. The caller
      // renders the inline error and the session stays intact.
      _logger.error(
        'Profile update rejected by backend',
        extra: {'error': result.error},
      );
      return false;
    }
  }

  /// Complete the profile after restricted Firebase exchange.
  ///
  /// CANONICAL USERNAME AUTHORITY: backend rejections of the chosen username
  /// (USERNAME_TAKEN / USERNAME_RESERVED / USERNAME_INVALID_FORMAT / 409 race)
  /// are returned as [ProfileCompletionOutcome.usernameRejected] so the
  /// completion surface renders them INLINE without mutating the global auth
  /// state — the user stays on the correction screen instead of being routed
  /// away to the login flow.
  bool _isCompleteProfileTicketCurrent(SessionTransitionTicket ticket) {
    final authority = ref.read(sessionAuthorityProvider);
    return authority.phase == SessionTransitionPhase.transitioning &&
        authority.generation == ticket.generation;
  }

  Future<ProfileCompletionOutcome> completeProfile({
    required String username,
  }) async {
    final currentState = state;
    if (currentState is! AuthStateRequiresProfileCompletion) {
      _setState(const AuthState.error(AuthFailure.invalidAuthState));
      return const ProfileCompletionOutcome.failure(
        AuthFailure.invalidAuthState,
      );
    }

    final completeProfileTicket = beginTransition();
    var sessionCommitted = false;
    try {
      final result = await _authRepository.completeProfile(
        username: username,
        credentialGate: credentialGate,
        ticketGeneration: completeProfileTicket.generation,
      );

      // A late repository result (success or failure) belongs only to its
      // exact transition ticket. Never mutate AuthState, hydration, or
      // credentials for a superseded generation.
      if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
        _logger.warning(
          '[AUTH] completeProfile result ignored for stale ticket '
          '${completeProfileTicket.generation}',
        );
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }

    if (result.isSuccess && result.data != null) {
      final firebaseUser = activeFirebaseUser;
      if (firebaseUser == null) {
        if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
          return const ProfileCompletionOutcome.failure(
            AuthFailure.completeProfileFailed,
          );
        }
        _setState(const AuthState.unauthenticated());
        return const ProfileCompletionOutcome.failure(
          AuthFailure.sessionExpired,
        );
      }

      final completedUser = result.data!;

      final completedStatus =
          completedUser.accountStatus ?? AccountStatus.active;
      if (completedStatus.isRestricted) {
        if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
          return const ProfileCompletionOutcome.failure(
            AuthFailure.completeProfileFailed,
          );
        }
        // Restricted accounts never receive a committed authenticated
        // authority. The transition is aborted by the finally below.
        _setState(
          AuthState.accountRestricted(
            completedUser,
            restrictionType: completedStatus,
          ),
        );
        return const ProfileCompletionOutcome.success();
      }
      if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      _authIntent = null;
      _pendingVerificationIntent = null;
      _syncedUserId = firebaseUser.uid;

      // Canonical session establishment: commit and publish atomically so
      // observers never see an authenticated state without its committed
      // binding. A stale ticket/era establishes nothing; the state stays
      // RequiresProfileCompletion and the caller surfaces the failure.
      if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      final hydrationTicket = _beginHydrationRequest();
      if (!_commitSessionAuthenticated(
        completeProfileTicket,
        hydrationTicket: hydrationTicket,
        user: completedUser,
        emailVerified: firebaseUser.emailVerified,
      )) {
        // The ticket is stale or the hydration moved on. Do not claim a
        // committed session and do not disturb a newer generation.
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      sessionCommitted = true;
      _schedulePostAuthLocale(
        SessionBinding(
          userId: completedUser.id,
          generation: completeProfileTicket.generation,
        ),
      );

      // Post-commit side effects are non-critical: they must never turn a
      // successfully committed authentication into a caller-visible failure.
      try {
        _startSessionValidation();
      } catch (e) {
        _logger.warning(
          'Session validation could not start after profile completion',
          extra: {'error': e.toString()},
        );
      }
      try {
        await _analytics.logEvent(
          AnalyticsEvents.login,
          parameters: {
            AnalyticsParams.method: AnalyticsAuthMethods.profileCompletion,
          },
          userId: completedUser.id,
        );
      } catch (e) {
        _logger.warning(
          'Profile-completion analytics failed after commit',
          extra: {'error': e.toString()},
        );
      }

      return const ProfileCompletionOutcome.success();
    }

    final errorCode = result.errorCode;
    final error = result.error;

    if (errorCode == 'SESSION_USER_MISMATCH') {
      if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      _setState(const AuthState.error(AuthFailure.sessionUserMismatch));
      return const ProfileCompletionOutcome.failure(
        AuthFailure.sessionUserMismatch,
      );
    }

    if (errorCode == 'PROFILE_ALREADY_COMPLETED' ||
        errorCode == 'INVALID_TOKEN' ||
        errorCode == 'INVALID_SCOPE' ||
        errorCode == 'TOKEN_EXPIRED') {
      if (!_isCompleteProfileTicketCurrent(completeProfileTicket)) {
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      int? refreshGeneration;
      final refreshed = await refreshAuthState(
        onTransitionStarted: (generation) {
          refreshGeneration = generation;
        },
      );
      if (!refreshed) {
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      // The continuation belongs to the refresh transition started here, not
      // to any newer transition that may have taken over while refresh ran.
      final authorityAfterRefresh = ref.read(sessionAuthorityProvider);
      final binding = _currentSessionBinding();
      if (binding == null ||
          refreshGeneration == null ||
          authorityAfterRefresh.phase != SessionTransitionPhase.idle ||
          authorityAfterRefresh.generation != refreshGeneration ||
          binding.generation != refreshGeneration) {
        return const ProfileCompletionOutcome.failure(
          AuthFailure.completeProfileFailed,
        );
      }
      _schedulePostAuthLocale(binding);
      return const ProfileCompletionOutcome.success();
    }

    // CANONICAL USERNAME AUTHORITY — backend rejected the chosen username.
    // Presentational only: same typed failure as the registration form,
    // no global state mutation — the user stays here to correct it.
    final usernameError = registrationUsernameFailureFromCode(errorCode);
    if (usernameError != null) {
      _logger.warning(
        'Complete-profile username rejected by backend',
        extra: {'errorCode': errorCode},
      );
      return ProfileCompletionOutcome.usernameRejected(usernameError);
    }

    // 409 race fallback: the username passed pre-checks but lost the unique
    // race between check and commit. Same inline surface as above.
    if (result.statusCode == 409) {
      return const ProfileCompletionOutcome.usernameRejected(
        RegistrationUsernameFailure.raceLost,
      );
    }

    final errorKind = classifyAuthSyncError(
      error,
      errorCode: errorCode,
      statusCode: result.statusCode,
    );
    if (errorKind == AuthSyncErrorKind.backendUnavailable) {
      _logger.log(
        '[AUTH] Preserving RequiresProfileCompletion state after transient failure',
        level: LogLevel.warning,
      );
      return const ProfileCompletionOutcome.failure(
        AuthFailure.networkUnavailable,
      );
    }

    // Generic unexpected failure (restricted token invalid/expired, etc.):
    // state preserved — the surface shows the message and keeps the Sign Out
    // escape hatch. Never a global error kick to the login flow.
    _logger.warning(
      'Complete-profile failed without state change',
      extra: {'error': error, 'errorCode': errorCode},
    );
    return const ProfileCompletionOutcome.failure(
      AuthFailure.completeProfileFailed,
    );
    } finally {
      if (!sessionCommitted) {
        abortTransition(completeProfileTicket);
      }
    }
  }

  /// Reset password via email
  Future<bool> resetPassword({required String email}) async {
    final result = await _authRepository.resetPassword(email: email);

    if (result.isError) {
      _setState(AuthState.error(authFailureFromCode(result.error)));
    }

    return result.isSuccess;
  }

  /// Clear error state
  void clearError() {
    if (state is AuthStateError) {
      _setState(const AuthState.unauthenticated());
    }
  }

  /// Refresh auth state after a Firebase user change that requires a full
  /// backend resync.
  ///
  /// 🔐 CRITICAL: RELOAD Firebase user to get fresh data
  /// This ensures external verification (e.g., email link) is detected.
  ///
  /// D2: an unverified session is routed to the verify-email screen by the
  /// hard gate — never to the exchange.
  Future<bool> refreshAuthState({
    void Function(int generation)? onTransitionStarted,
  }) async {
    try {
      // 🔐 CRITICAL: RELOAD Firebase user before checking status
      await activeFirebaseUser?.reload();
    } catch (e) {
      _logger.error(
        'Failed to refresh auth state',
        extra: {'error': e.toString()},
      );
      // Continue with the cached Firebase user on reload failure.
    }

    final firebaseUser = activeFirebaseUser;
    if (firebaseUser == null) {
      _setState(const AuthState.unauthenticated());
      return false;
    }

    // Clear sync flag to force fresh sync
    _syncedUserId = null;

    if (!_mayExchangeVerifiedEmail(firebaseUser)) return false;

    try {
      // Trigger full backend sync with refreshed user. Complete-profile uses
      // this return only after the canonical sync has settled and a binding
      // exists; unrelated callers may still fire-and-forget this future.
      await _syncWithBackend(
        firebaseUser.uid,
        firebaseUser,
        isEmailSignup: false,
        origin: AuthSyncOrigin.sessionRefresh,
        onTransitionStarted: onTransitionStarted,
      );
    } catch (e) {
      _logger.error(
        'Failed to refresh auth state',
        extra: {'error': e.toString()},
      );
      return false;
    }

    final binding = _currentSessionBinding();
    return binding != null && _syncedUserId == firebaseUser.uid;
  }

  /// THE single mid-session refresh authority.
  ///
  /// SOURCE OF TRUTH: PostgreSQL (Backend API /users/me).
  ///
  /// COMPLEXITY CONVERGENCE (cara-kerja.md §Complexity): this method absorbed
  /// its former twin refreshUserData() — two ~90-line authorities for the
  /// same concept ("re-read backend truth for the live session") that had
  /// drifted apart. One authority remains, carrying the union of behaviors:
  /// in-place refresh (no AuthState.loading), the ID1F restriction gate,
  /// publish-only-if-changed, resume-grade error classification, realtime
  /// activation, and the hydration-generation guard.
  ///
  /// IN-PLACE REFRESH — never downgrades a live session to
  /// [AuthState.loading]: that state maps to AppAuthStatus.initializing,
  /// which the router turns into a forced /splash, and it nulls
  /// authenticatedUserProvider (auth surfaces flicker to empty state).
  /// A refresh runs at any time (resume, settings, renewal, profile update)
  /// without ever parking a signed-in user.
  ///
  /// FIREBASE IS OPTIONAL: a HiShumi-only session (Firebase signed out
  /// mid-session — Phase 3D doctrine keeps HiShumi alive) must still be able
  /// to re-read backend truth. A missing Firebase user therefore does NOT
  /// end the session here; only an explicit sign-out flow may.
  ///
  /// 🔧 FIX: Allow refresh from RequiresProfileCompletion state
  /// This enables navigation after profile completion.
  Future<void> forceRefreshAuthState() async {
    await forceRefreshAuthStateWithResult();
  }

  /// Same refresh authority as [forceRefreshAuthState], but reports whether a
  /// FRESH backend snapshot was successfully read and applied. A swallowed
  /// failure that leaves the previous snapshot untouched returns false, so a
  /// caller can never mistake stale cached verification for new proof.
  Future<bool> forceRefreshAuthStateWithResult() {
    return _forceRefreshAuthStateWithResult();
  }

  Future<bool> _forceRefreshAuthStateWithResult() async {
    final currentState = state;

    // Allow refresh from Authenticated or RequiresProfileCompletion states
    final canRefresh =
        currentState is AuthStateAuthenticated ||
        currentState is AuthStateRequiresProfileCompletion;

    if (!canRefresh) {
      _logger.log(
        '[AUTH] forceRefreshAuthState skipped - invalid state: ${currentState.runtimeType}',
        level: LogLevel.warning,
      );
      return false;
    }

    // HYDRATION-GENERATION AUTHORITY: only a refresh that will actually RUN
    // may invalidate in-flight publishes. Bumping the generation before the
    // state guard let a no-op call swallow the terminal publish of an
    // in-flight _syncWithBackend (its _publishAuthenticatedIfCurrent was
    // dropped, leaving AuthStateSyncingWithBackend → eternal splash).
    final requestGeneration = _beginHydrationRequest();

    // Clear sync flag to force fresh data fetch
    _syncedUserId = null;

    try {
      // SOURCE OF TRUTH: Get fresh user data from backend API (PostgreSQL)
      final result = await _userSyncService!.getCurrentUser().timeout(
        const Duration(seconds: 15),
        onTimeout: () {
          throw Exception('GET USER TIMEOUT');
        },
      );

      if (result.isSuccess && result.data != null) {
        final completeUser = result.data!;
        await _logger.debugGetCurrentUserSuccess(
          completeUser.id,
          completeUser.isEmailVerified,
        );

        if (!_isCurrentHydrationRequest(requestGeneration)) {
          return false;
        }

        // ID1F: Account restriction gate — a refresh is the natural moment
        // to learn about a mid-session suspension/ban. Priority over the
        // equality check: a restricted account must leave the authenticated
        // shell immediately.
        final freshStatus = completeUser.accountStatus ?? AccountStatus.active;
        if (freshStatus.isRestricted) {
          _logger.warning(
            '[AUTH] Account restricted during refresh: ${freshStatus.apiValue}',
          );
          _stopSessionValidation();
          _publishIfCurrent(
            requestGeneration,
            AuthState.accountRestricted(
              completeUser,
              restrictionType: freshStatus,
            ),
          );
          return true;
        }

        // SESSION INVARIANT: a stable authenticated state always carries
        // its committed binding. Never publish a different identity than
        // the committed session; never publish authenticated without one.
        final bindingUserId = _currentSessionBinding()?.userId;
        if (bindingUserId != null && bindingUserId != completeUser.id) {
          // Identity anomaly: the backend returned a different user than
          // the committed session. Never adopt it — sign out fail-closed
          // so no protected request can run under the wrong identity.
          _logger.warning(
            '[AUTH] Refresh identity mismatch: committed session is not the refreshed user — signing out',
            extra: {'committedUserId': bindingUserId},
          );
          await signOut();
          return false;
        }

        // PUBLISH-ONLY-IF-CHANGED: AuthStateAuthenticated is Equatable over
        // every backend-authoritative field (PASS 2A / F2), so re-publishing
        // an identical user is pure churn. When nothing changed this refresh
        // is a silent confirmation — no state transition, no router
        // re-evaluation, no rebuild anywhere.
        final shouldPublish =
            currentState is! AuthStateAuthenticated ||
            completeUser != currentState.user;
        if (bindingUserId == null) {
          // No committed session (e.g. completion picked up via refresh or
          // legacy residue): establish one atomically instead of publishing
          // an uncommitted authenticated state.
          final ticket = beginTransition();
          final established = _commitSessionAuthenticated(
            ticket,
            hydrationTicket: requestGeneration,
            user: completeUser,
            emailVerified: currentState is AuthStateAuthenticated
                ? currentState.emailVerified
                : completeUser.isEmailVerified,
          );
          if (!established) {
            abortTransition(ticket);
            return false;
          }
          await _logger.log(
            '[AUTH] State → Authenticated (after profile completion)',
            level: LogLevel.info,
          );
        } else if (shouldPublish) {
          // Emit Authenticated state - router will navigate to Home.
          // emailVerified authority: keep the LIVE session's own flag when
          // refreshing an authenticated session (a mid-session re-read must
          // not flip it from a stale Firebase snapshot); fall back to the
          // backend's canonical value when coming from
          // RequiresProfileCompletion (the backend knows the verified email
          // — the exchange already happened there).
          _publishAuthenticatedIfCurrent(
            requestGeneration,
            completeUser,
            emailVerified: currentState is AuthStateAuthenticated
                ? currentState.emailVerified
                : completeUser.isEmailVerified,
          );
          await _logger.log(
            '[AUTH] State → Authenticated (after profile completion)',
            level: LogLevel.info,
          );
        }
        // _syncedUserId KEY AUTHORITY: _syncWithBackend's guard 1 compares
        // this key against the FIREBASE uid its callers pass — storing the
        // backend user id here gave the dedupe key two competing authorities
        // (a later same-user sync always took the "State mismatch - forcing
        // re-sync" branch and minted a duplicate backend session). Key by
        // the Firebase uid when a Firebase identity exists; fall back to the
        // backend id only for HiShumi-only sessions (Firebase optional).
        _syncedUserId = activeFirebaseUser?.uid ?? completeUser.id;

        return true;
      } else {
        // Backend API error - preserve current state for profile completion flow
        final error = result.error ?? ApiFailure.unknown.name;
        await _logger.error('[AUTH] Refresh failed: $error');
        final errorKind = classifyAuthSyncError(
          error,
          errorCode: result.errorCode,
          statusCode: result.statusCode,
        );

        // For RequiresProfileCompletion, stay in that state (don't show error)
        // For Authenticated, classify the refresh failure so degraded
        // backend issues do not blow away the cached seller/user state.
        if (errorKind == AuthSyncErrorKind.identityInvalid ||
            errorKind == AuthSyncErrorKind.accountDeleted) {
          if (!_isCurrentHydrationRequest(requestGeneration)) {
            return false;
          }
          await performFirebaseSignOut();
          _setState(const AuthState.unauthenticated());
        } else if (currentState is AuthStateRequiresProfileCompletion &&
            (errorKind == AuthSyncErrorKind.backendUnavailable ||
                errorKind == AuthSyncErrorKind.backendFailure)) {
          _logger.log(
            '[AUTH] Preserving RequiresProfileCompletion state after refresh failure',
            level: LogLevel.warning,
          );
          // State already RequiresProfileCompletion, no change needed
        } else if (errorKind == AuthSyncErrorKind.backendUnavailable) {
          _publishIfCurrent(
            requestGeneration,
            const AuthState.backendUnavailable(),
          );
        } else if (errorKind == AuthSyncErrorKind.backendFailure) {
          _publishIfCurrent(
            requestGeneration,
            const AuthState.backendFailure(),
          );
        } else {
          _publishIfCurrent(
            requestGeneration,
            AuthState.error(authFailureForSyncKind(errorKind)),
          );
        }
        return false;
      }
    } catch (e, stackTrace) {
      await _logger.error(
        '[AUTH] forceRefreshAuthState error: $e',
        extra: {'stackTrace': stackTrace.toString()},
      );

      // Fallback to previous state on error
      if (!_isCurrentHydrationRequest(requestGeneration)) {
        return false;
      }
      _setState(currentState);
      return false;
    }
  }

  /// Deactivate user account with reason
  Future<bool> deactivateAccount({
    required String userId,
    required String reason,
  }) async {
    final result = await _authRepository.deactivateAccount(
      userId: userId,
      reason: reason,
    );

    if (result.isSuccess) {
      // Track account deactivation
      await _analytics.logEvent(
        AnalyticsEvents.accountDeactivated,
        parameters: {AnalyticsParams.reason: reason},
        userId: userId,
      );

      // Sign out after deactivation
      await signOut();
      return true;
    } else {
      _setState(AuthState.error(authFailureFromCode(result.error)));
      return false;
    }
  }

  /// Permanently delete the authenticated user's account.
  ///
  /// Calls backend soft-delete → Firebase credential delete → local signOut.
  /// Returns the typed failure on error (null on success).
  Future<AuthFailure?> deleteAccount() async {
    final result = await _authRepository.deleteAccount();
    if (result.isSuccess) {
      await signOut();
      return null;
    }
    final failure = authFailureFromCode(result.error);
    return failure == AuthFailure.requiresRecentLogin
        ? failure
        : AuthFailure.deleteAccountFailed;
  }

  /// 🔒 SECURITY FIX: Start periodic session validation
  void _startSessionValidation() {
    // Cancel existing timer if any
    _sessionValidationTimer?.cancel();

    // Start new timer - validate every 5 minutes
    _sessionValidationTimer = Timer.periodic(const Duration(minutes: 5), (
      _,
    ) async {
      await _validateSession();
    });
  }

  /// 🔒 SECURITY FIX: Stop periodic session validation
  void _stopSessionValidation() {
    _sessionValidationTimer?.cancel();
    _sessionValidationTimer = null;
  }

  /// W14-B2: Public method to refresh user data (including roles) on app resume
  /// Can be called from app lifecycle handlers to ensure role changes are reflected
  /// 🔒 SECURITY FIX: Validate current session and refresh roles
  /// W14-B2: Enhanced to also refresh user data which includes role changes
  Future<void> _validateSession() async {
    try {
      final currentState = state;
      if (currentState is! AuthStateAuthenticated) {
        // Not authenticated, stop validation
        _stopSessionValidation();
        return;
      }

      final requestGeneration = _beginHydrationRequest();

      // 🔐 CRITICAL: RELOAD Firebase user to get fresh data
      final firebaseUser = activeFirebaseUser;
      if (firebaseUser == null) {
        // Firebase session lost, sign out
        _logger.warning('Firebase session lost during validation');
        if (_isCurrentHydrationRequest(requestGeneration)) {
          await signOut();
        }
        return;
      }

      try {
        await firebaseUser.reload();
      } catch (e) {
        _logger.error(
          'Failed to reload Firebase user during session validation',
          extra: {'error': e.toString()},
        );
        // Continue validation even if reload fails
      }

      // Check if user still exists and refresh user data (including roles)
      final result = await _userSyncService!.getCurrentUser();

      if (result.isError || result.data == null) {
        final error = result.error ?? 'Session validation failed';
        final errorKind = classifyAuthSyncError(
          error,
          errorCode: result.errorCode,
          statusCode: result.statusCode,
        );

        if (!_isCurrentHydrationRequest(requestGeneration)) {
          return;
        }

        if (errorKind == AuthSyncErrorKind.identityInvalid ||
            errorKind == AuthSyncErrorKind.accountDeleted) {
          _logger.warning('Session validation failed, signing out user');
          if (_isCurrentHydrationRequest(requestGeneration)) {
            await signOut();
          }
        } else if (errorKind == AuthSyncErrorKind.backendUnavailable) {
          _publishIfCurrent(
            requestGeneration,
            const AuthState.backendUnavailable(),
          );
        } else if (errorKind == AuthSyncErrorKind.backendFailure) {
          _publishIfCurrent(
            requestGeneration,
            const AuthState.backendFailure(),
          );
        }
      } else {
        final freshUser = result.data!;

        // ID1F: Account restriction gate — mid-session suspension/ban
        // Priority over role change: restricted user must be redirected
        // regardless of any other state changes.
        final freshStatus = freshUser.accountStatus ?? AccountStatus.active;
        if (freshStatus.isRestricted) {
          _logger.warning(
            '[VALIDATE] Account restricted mid-session: ${freshStatus.apiValue}',
          );
          _stopSessionValidation();
          _publishIfCurrent(
            requestGeneration,
            AuthState.accountRestricted(
              freshUser,
              restrictionType: freshStatus,
            ),
          );
          return;
        }

        // W14-B2: Session valid - update state with fresh user data
        // This ensures role changes are reflected without requiring re-login
        //
        // PASS 2A / F2: compare the WHOLE fresh user (Equatable over every
        // backend-authoritative field), not just `.role` — otherwise a
        // seller subscription expiring mid-session flips
        // hasMarketAuthority/sellerSubscriptionStatus without ever
        // changing role, and the stale cached AuthUser (still
        // hasMarketAuthority=true) keeps being read by the router's seller
        // guard for up to the full 5-minute period between
        // validations. See forceRefreshAuthState() above for the identical
        // fix
        // on the resume path.
        // SESSION INVARIANT: never publish a different identity than the
        // committed session. A mismatch means the live token no longer
        // belongs to this session — sign out fail-closed like the
        // identity-invalid path instead of adopting the wrong user.
        final bindingUserId = _currentSessionBinding()?.userId;
        if (bindingUserId == null ||
            bindingUserId != currentState.user.id ||
            freshUser.id != currentState.user.id) {
          _logger.warning(
            '[VALIDATE] Session/user skew during validation — signing out',
          );
          if (_isCurrentHydrationRequest(requestGeneration)) {
            await signOut();
          }
          return;
        }

        if (freshUser != currentState.user) {
          _logger.info(
            'Authority-relevant user data changed during periodic '
            'validation: role ${currentState.user.role} → ${freshUser.role}, '
            'hasMarketAuthority ${currentState.user.hasMarketAuthority} → '
            '${freshUser.hasMarketAuthority}',
          );
          // Refresh emailVerified from Firebase — the periodic validation is
          // also a natural place to pick up an out-of-band verification.
          final freshEmailVerified =
              firebaseUser.emailVerified || currentState.emailVerified;
          _publishAuthenticatedIfCurrent(
            requestGeneration,
            freshUser,
            emailVerified: freshEmailVerified,
          );
        }
      }
    } catch (e) {
      // ✅ FIXED: Don't force sign out on validation error
      // Could be network issue or temporary problem
      _logger.error('Session validation error', extra: {'error': e.toString()});
      // Just log the error and continue - Firebase will handle auth state
    }
  }
}

/// Phase of the canonical session transition (Phase 1: Session Authority).
///
/// [idle] means no transition is running; the session binding (if any) is
/// observable. [transitioning] means a transition has begun: the previous
/// binding is immediately invalid and the new binding is not published yet.
enum SessionTransitionPhase {
  /// No transition is running.
  idle,

  /// A transition has begun; the binding is withheld until commit or abort.
  transitioning,
}

/// Opaque ticket for one session transition.
///
/// Issued by [AuthController.beginTransition]. Only the ticket whose
/// generation matches the controller's current generation is active; a
/// stale ticket can neither commit nor abort a newer transition.
class SessionTransitionTicket {
  /// Creates a ticket for the given session generation.
  const SessionTransitionTicket(this.generation);

  /// The session generation this ticket owns.
  final int generation;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is SessionTransitionTicket &&
          other.generation == generation);

  @override
  int get hashCode => generation.hashCode;

  @override
  String toString() => 'SessionTransitionTicket(generation: $generation)';
}

/// Read-only projection of the active session binding.
///
/// Carries the owning [userId] together with the [generation] that proves
/// the session era. A user id alone never proves session sameness across
/// consecutive logins; only the (userId, generation) pair does.
class SessionBinding {
  /// Creates an immutable session binding projection.
  const SessionBinding({required this.userId, required this.generation});

  /// The authenticated user's id.
  final String userId;

  /// The session generation that proves the session era.
  final int generation;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is SessionBinding &&
          other.userId == userId &&
          other.generation == generation);

  @override
  int get hashCode => Object.hash(userId, generation);

  @override
  String toString() =>
      'SessionBinding(userId: $userId, generation: $generation)';
}

/// Canonical session-binding resolver (single authority logic).
///
/// A binding is active only when ALL hold: the transition phase is idle, a
/// session was explicitly committed (or adopted at startup), and the live
/// auth state still authenticates that same user. Used by both
/// [sessionBindingProvider] and `AuthController._currentSessionBinding` so
/// the controller projection and the provider projection can never drift.
SessionBinding? resolveSessionBinding(
  SessionAuthoritySnapshot authority,
  AuthState authState,
) {
  if (authority.phase != SessionTransitionPhase.idle) return null;
  final committedUserId = authority.committedUserId;
  if (committedUserId == null || committedUserId.isEmpty) return null;
  final liveUserId =
      authState is AuthStateAuthenticated ? authState.user.id : null;
  if (liveUserId != committedUserId) return null;
  return SessionBinding(
    userId: committedUserId,
    generation: authority.generation,
  );
}

/// Immutable snapshot of the canonical session authority state.
///
/// Held by [SessionAuthority]; mutated only through its file-private
/// transition methods, which only [AuthController] may call.
///
/// [committedUserId] is the user id pinned by the last successful commit
/// (or adopted once at initialization from an already-authenticated
/// session). It is the ONLY source for an active binding — a merely
/// authenticated [AuthState] never activates the binding by itself, so an
/// abort can never resurrect a previous session.
class SessionAuthoritySnapshot {
  /// Creates an immutable authority snapshot.
  const SessionAuthoritySnapshot({
    required this.phase,
    required this.generation,
    this.committedUserId,
  });

  /// The current transition phase.
  final SessionTransitionPhase phase;

  /// The current session generation (monotonic, in-memory, never decreases).
  final int generation;

  /// The user id pinned by the last commit (or by an explicit startup
  /// adoption). Null means no committed session: the binding is withheld.
  final String? committedUserId;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is SessionAuthoritySnapshot &&
          other.phase == phase &&
          other.generation == generation &&
          other.committedUserId == committedUserId);

  @override
  int get hashCode => Object.hash(phase, generation, committedUserId);
}

/// Canonical session authority (Phase 1).
///
/// Owns the session [generation] and transition [phase]. The mutating
/// methods are file-private so that only [AuthController] — the single
/// session-generation owner — can drive transitions. Everyone else observes
/// through [sessionAuthorityProvider] (read-only state) and
/// [sessionBindingProvider] (read-only binding projection).
class SessionAuthority extends Notifier<SessionAuthoritySnapshot> {
  @override
  SessionAuthoritySnapshot build() {
    // No build-time adoption. Reading authControllerProvider here would
    // create a circular dependency: AuthController.build() starts the
    // startup restore synchronously, and the restore reads this provider
    // for its boot generation ticket. Startup adoption is therefore an
    // explicit step owned by AuthController: the restored identity is
    // adopted through _adoptAndPublishRestoredSession/_adoptBootSession
    // after /users/me verifies it. Login and logout activate a binding only
    // through an explicit commit. Provider construction never reads auth.
    return const SessionAuthoritySnapshot(
      phase: SessionTransitionPhase.idle,
      generation: 0,
      committedUserId: null,
    );
  }

  /// Begins a transition: bumps the generation monotonically, enters the
  /// transitioning phase, and drops any committed session. Never fails;
  /// never reuses a generation.
  SessionTransitionTicket _begin() {
    final next = SessionAuthoritySnapshot(
      phase: SessionTransitionPhase.transitioning,
      generation: state.generation + 1,
      committedUserId: null,
    );
    state = next;
    return SessionTransitionTicket(next.generation);
  }

  /// Commits the transition owned by [ticket] for [userId].
  ///
  /// Returns true only when [ticket] is still active and [userId] is
  /// non-empty. Returns the phase to idle and pins [userId] as the
  /// committed session — the only path that can activate a binding.
  bool _commit(SessionTransitionTicket ticket, {required String userId}) {
    if (userId.isEmpty ||
        state.phase != SessionTransitionPhase.transitioning ||
        state.generation != ticket.generation) {
      return false;
    }
    state = SessionAuthoritySnapshot(
      phase: SessionTransitionPhase.idle,
      generation: state.generation,
      committedUserId: userId,
    );
    return true;
  }

  /// Aborts the transition owned by [ticket] without publishing a session.
  ///
  /// Returns true only when [ticket] is still active. The generation is
  /// never rolled back, no session is pinned, and no previous binding is
  /// restored: the aborted generation simply ends with no session.
  bool _abort(SessionTransitionTicket ticket) {
    if (state.phase != SessionTransitionPhase.transitioning ||
        state.generation != ticket.generation) {
      return false;
    }
    state = SessionAuthoritySnapshot(
      phase: SessionTransitionPhase.idle,
      generation: state.generation,
      committedUserId: null,
    );
    return true;
  }

  /// Adopts a startup-restored identity without opening a transition (R2-e).
  ///
  /// Succeeds only when ALL hold: [userId] is non-empty, the phase is idle,
  /// [state.generation] still equals [expectedGeneration], and no session
  /// is committed yet. Pins [userId] as the committed session; generation
  /// and phase are left unchanged, so a newer transition (which always
  /// bumps the generation first) can never be adopted over or overwritten
  /// by this call. All checks and the mutation are synchronous.
  bool _adoptBootSession({
    required String userId,
    required int expectedGeneration,
  }) {
    if (userId.isEmpty) return false;
    if (state.phase != SessionTransitionPhase.idle) return false;
    if (state.generation != expectedGeneration) return false;
    final committed = state.committedUserId;
    if (committed != null && committed.isNotEmpty) return false;
    state = SessionAuthoritySnapshot(
      phase: SessionTransitionPhase.idle,
      generation: state.generation,
      committedUserId: userId,
    );
    return true;
  }
}

/// Provider for the canonical session authority state (read-only snapshot).
///
/// The [SessionAuthority] notifier's mutating methods are file-private;
/// production code drives transitions exclusively through
/// [AuthController.beginTransition]/[commitTransition]/[abortTransition].
final sessionAuthorityProvider =
    NotifierProvider<SessionAuthority, SessionAuthoritySnapshot>(
      SessionAuthority.new,
    );

/// Read-only projection of the active session binding.
///
/// A binding is active only when ALL hold: the transition phase is idle,
/// a session was explicitly committed (or adopted once at initialization),
/// and the live auth state still authenticates that same user. In
/// particular, a stale authenticated [AuthState] left behind by an aborted
/// transition never reactivates the binding on its own.
final sessionBindingProvider = Provider<SessionBinding?>((ref) {
  return resolveSessionBinding(
    ref.watch(sessionAuthorityProvider),
    ref.watch(authControllerProvider),
  );
});

/// Provider untuk AuthController dengan dependency injection
final authControllerProvider = NotifierProvider<AuthController, AuthState>(
  AuthController.new,
);

/// Provider untuk IAuthRepository
/// Digunakan untuk operasi user lookup seperti getUserById
///
/// R4.3: Now delegates to data layer provider instead of constructing datasource inline.
/// Data layer placement is the canonical source for repository construction.
final authRepositoryProvider = Provider<IAuthRepository>((ref) {
  return ref.watch(auth_data.authRepositoryProvider);
});

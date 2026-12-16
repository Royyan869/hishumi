import 'package:firebase_auth/firebase_auth.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/credential_gate.dart';
import 'package:hishumi/domains/user/profile/data/datasources/user_api_datasource.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';

/// Result of user sync operation - includes user data, creation flag, and profile completion
class SyncUserResult {
  final AuthUser? user;
  final String userId;
  final String? email;
  final bool created;
  final bool
  profileComplete; // Backend-authoritative: true if username is set and not empty
  final String username; // Current username from profile

  const SyncUserResult({
    required this.user,
    required this.userId,
    this.email,
    required this.created,
    required this.profileComplete,
    required this.username,
  });
}

/// Boot hydration result: the adopted identity plus the raw server locale.
///
/// `serverPreferredLang` is the unmapped `preferred_lang` (`null` when the
/// server has no preference). It travels alongside — never inside —
/// [AuthUser] so boot restore can apply the server-authoritative locale
/// without widening domain entities.
typedef BootHydratedUser = ({AuthUser user, String? serverPreferredLang});

/// Read-only locale baseline for one account (B5.1-B T4, Stage 3B/3B.1).
///
/// [serverLang] is the raw `preferred_lang` (null = not established);
/// [serverVersion] is the raw `locale_version`, or null when the baseline is
/// UNTRUSTED (absent/null/mistyped/negative — never a silent 0). Both travel
/// alongside — never inside — [AuthUser] so the explicit-change path can
/// build a CAS PATCH without widening domain entities.
typedef LocaleBaseline = ({
  String userId,
  String? serverLang,
  int? serverVersion,
});

/// Service to sync user data between Firebase Auth and Go Backend
///
/// **SOURCE OF TRUTH (Single Source):**
/// - Identity (email, password, provider): Firebase Auth
/// - Profile Data (username, bio, avatarUrl): PostgreSQL via Backend API
/// - Roles & Permissions: PostgreSQL via Backend API
///
/// This service ensures that:
/// 1. After Firebase sign-in/sign-up, user exists in PostgreSQL
/// 2. Profile updates are persisted to PostgreSQL via Backend API
/// 3. User data is fetched from PostgreSQL (NOT from Firestore)
///
/// Usage:
/// ```dart
/// // After successful Firebase auth
/// final syncResult = await userSyncService.syncUser(username: username);
/// ```
class UserSyncService {
  final FirebaseAuth _firebaseAuth;
  final UserApiDatasource _datasource;
  final ILoggerService? _logger;
  // Retained for call-site compatibility only; all credential writes on the
  // login path go through the injected [credentialGate] instead.
  // ignore: unused_field
  final ILocalStorageService? _localStorage;

  UserSyncService({
    FirebaseAuth? firebaseAuth,
    required UserApiDatasource datasource,
    ILoggerService? logger,
    ILocalStorageService? localStorage,
  }) : _firebaseAuth = firebaseAuth ?? FirebaseAuth.instance,
       _datasource = datasource,
       _logger = logger,
       _localStorage = localStorage;

  /// Sync user to backend after Firebase authentication
  ///
  /// This should be called after:
  /// - Successful sign-in (to ensure user exists in backend)
  /// - Successful sign-up (to create user in backend)
  /// - Profile updates that need to be persisted
  ///
  /// This method NOW uses the new /users/sync endpoint which:
  /// - Verifies Firebase ID token from the API client
  /// - Extracts UID and email from the verified token
  /// - Creates user if not exists, or returns existing user (idempotent)
  ///
  /// IMPORTANT: This will fail if sync fails - NOT silent!
  /// Caller should handle the error appropriately.
  ///
  /// Returns SyncUserResult containing the synced AuthUser and a flag indicating
  /// if the user was just created (true) or already existed (false)
  ///
  /// Credential writes on this flow go exclusively through [credentialGate]
  /// (Phase 2B login integration): the pair and the restricted credential
  /// are saved with [ticketGeneration], and any storage failure is an
  /// explicit sync error — never a session that looks established.
  Future<Result<SyncUserResult>> syncUser({
    required String username,
    String? phoneNumber,
    required CredentialGate credentialGate,
    required int ticketGeneration,
    String? termsAcceptedVersion,
  }) async {
    // ðŸ” COLD START AUDIT: Sync started

    // ðŸ”Ž BAGIAN 1: Log Firebase ID Token
    final firebaseUser = _firebaseAuth.currentUser;

    final idToken = await firebaseUser?.getIdToken();

    // Security: Firebase ID token obtained - NOT logged for security
    // Security: Token null/empty - NOT logged for security

    if (idToken == null || idToken.isEmpty) {
      // Security: Firebase token error - NOT logged for security
      return Result.error('Firebase ID token is null - user not authenticated');
    }

    // ðŸ”Ž BAGIAN 2: Log username being sent
    _logger?.log(
      '[SYNC] Syncing user: username length=${username.length}',
      level: LogLevel.debug,
    );
    _logger?.log(
      '[SYNC] Username bytes: ${username.codeUnits.length}',
      level: LogLevel.debug,
    );
    _logger?.log(
      '[SYNC] Username trimmed: "${username.trim()}"',
      level: LogLevel.debug,
    );
    _logger?.info('Syncing user to backend: username=$username');

    _logger?.info('Syncing user to backend via Firebase exchange');

    final result = await _datasource.exchangeFirebaseSession(
      firebaseIdToken: idToken,
      username: username,
      termsAcceptedVersion: termsAcceptedVersion,
    );

    // Log error for debugging
    if (result.isError) {
      _logger?.error('[SYNC] Failed: ${result.error}');
      _logger?.error(
        'Backend sync failed: ${result.error}',
        extra: {'username': username},
      );
      // PASS 2A: forward errorCode/statusCode from the datasource result â€”
      // AuthController's classifyAuthSyncError needs the backend's
      // structured code (INVALID_TOKEN/ACCOUNT_DELETED/ACCOUNT_INACTIVE) to
      // classify this failure correctly instead of guessing from text.
      return Result.error(
        result.error ?? 'Backend sync failed',
        code: result.errorCode,
        statusCode: result.statusCode,
        details: result.errorDetails,
      );
    }

    // Persist platform tokens through the canonical credential gate (the
    // single authority for secure credential storage). This happens
    // IMMEDIATELY after the exchange returns a token pair, BEFORE the
    // /users/me fetch, so a transient profile failure does not lose the
    // freshly issued credentials (session stays restorable/retry). A stale
    // ticket turns the save into an error instead of touching storage.
    _logger?.info('[SYNC] Success');
    _logger?.info(
      'User synced successfully: ${result.data?.userId}, created: ${result.data?.created}, profileComplete: ${!(result.data?.requiresProfileCompletion ?? false)}',
    );

    final response = result.data!;
    if (result.isSuccess) {
      if (response.accessToken.isNotEmpty) {
          if (response.refreshToken != null &&
              response.refreshToken!.isNotEmpty) {
            final saveResult = await credentialGate.saveCredentials(
              ticketGeneration: ticketGeneration,
              accessToken: response.accessToken,
              refreshToken: response.refreshToken!,
            );
            if (saveResult.isError) {
              return Result.error(
                saveResult.error ?? 'Credential save failed',
                code: saveResult.errorCode,
                statusCode: saveResult.statusCode,
                details: saveResult.errorDetails,
              );
            }
          } else {
            // Access token only (incomplete profile) — store as restricted credential
            final restrictedResult =
                await credentialGate.saveRestrictedCredential(
                  ticketGeneration: ticketGeneration,
                  token: response.accessToken,
                );
            if (restrictedResult.isError) {
              return Result.error(
                restrictedResult.error ?? 'Restricted credential save failed',
                code: restrictedResult.errorCode,
                statusCode: restrictedResult.statusCode,
                details: restrictedResult.errorDetails,
              );
            }
          }
      }
    }

    if (response.requiresProfileCompletion) {
      return Result.success(
        SyncUserResult(
          user: null,
          userId: response.userId,
          email: response.email,
          created: response.created,
          profileComplete: false,
          username: '',
        ),
      );
    }

    // POST-EXCHANGE SELF SNAPSHOT DURING THE SESSION TRANSITION.
    //
    // This read happens while the login/signup transition opened by
    // `beginTransition()` is still in flight: the session binding is
    // deliberately withheld until the identity is verified and the state is
    // published. An ordinary AUTH_REQUIRED request created in that window has
    // no owner, so the ownership interceptor would (correctly) refuse to
    // borrow the live token and send it anonymously — `/users/me` then 401s.
    //
    // The bootstrap read is the existing no-binding path that attaches the
    // credential just persisted through the credential gate (no fabricated
    // SessionBinding). It does NOT relax identity verification: the response
    // id is still compared with the exchange userId below.
    final currentUserResult = await _fetchCurrentUser(bootstrap: true);
    if (currentUserResult.isError || currentUserResult.data == null) {
      return Result.error(
        currentUserResult.error ?? ApiFailure.unknown.name,
        code: currentUserResult.errorCode,
        statusCode: currentUserResult.statusCode,
        details: currentUserResult.errorDetails,
      );
    }

    final currentUser = currentUserResult.data!;
    if (currentUser.id != response.userId) {
      await _clearStoredSessionTokens(
        credentialGate: credentialGate,
        ticketGeneration: ticketGeneration,
      );
      return Result.error(
        'Backend session user mismatch',
        code: 'SESSION_USER_MISMATCH',
        statusCode: 409,
        details: {
          'exchange_user_id': response.userId,
          'current_user_id': currentUser.id,
        },
      );
    }

    return Result.success(
      SyncUserResult(
        user: currentUser,
        userId: response.userId,
        email: response.email,
        created: response.created,
        profileComplete: true,
        username: currentUser.username,
      ),
    );
  }

  /// Get current user from backend
  ///
  /// Use this to fetch the most up-to-date user data from PostgreSQL
  Future<Result<AuthUser>> getCurrentUser() async {
    return _fetchCurrentUser(bootstrap: false);
  }

  /// Boot-hydration variant of [getCurrentUser] for startup restore.
  ///
  /// The underlying request carries the bootstrap marker so the R1.2
  /// ownership stamper treats it as AUTH_BOOTSTRAP (no fabricated
  /// SessionBinding). Ordinary callers use [getCurrentUser].
  ///
  /// Unlike [getCurrentUser], the adopted identity is returned together with
  /// the raw server locale so the restore path can apply the
  /// server-authoritative language without widening [AuthUser].
  Future<Result<BootHydratedUser>> getCurrentUserForBoot() async {
    final result = await _datasource.getCurrentUserForBoot();
    if (result.isError || result.data == null) {
      return Result.error(
        result.error ?? 'unknown',
        code: result.errorCode,
        statusCode: result.statusCode,
      );
    }
    final response = result.data!;
    final user = UserApiMapper.toAuthUser(
      response,
      includeCommerceRestriction: true,
    );
    return Result.success((
      user: user,
      serverPreferredLang: response.profile?.serverPreferredLang,
    ));
  }

  Future<Result<AuthUser>> _fetchCurrentUser({
    required bool bootstrap,
  }) async {
    // ðŸ” LANGKAH 2: Di awal method
    _logger?.log('[SYNC] getCurrentUser called', level: LogLevel.debug);

    final result =
        bootstrap
            ? await _datasource.getCurrentUserForBoot()
            : await _datasource.getCurrentUser();

    // ðŸ” LANGKAH 2: Setelah API call
    _logger?.log(
      '[SYNC] getCurrentUser: response received',
      level: LogLevel.debug,
    );
    _logger?.log(
      '[SYNC] getCurrentUser: isSuccess=${result.isSuccess}',
      level: LogLevel.debug,
    );
    _logger?.log(
      '[SYNC] getCurrentUser: error=${result.error}',
      level: LogLevel.debug,
    );

    if (result.isSuccess && result.data != null) {
      _logger?.info('[SYNC] getCurrentUser: success');
      _logger?.log(
        '[SYNC] getCurrentUser: user.id=${result.data!.id}',
        level: LogLevel.debug,
      );
      _logger?.log(
        '[SYNC] getCurrentUser: emailVerified=${result.data!.isEmailVerified}',
        level: LogLevel.debug,
      );
    } else {
      _logger?.error('[SYNC] getCurrentUser: failed');
    }

    // This is the canonical SELF snapshot (GET /users/me): it owns the
    // self-only commerce restriction status.
    return result.map(
      (response) =>
          UserApiMapper.toAuthUser(response, includeCommerceRestriction: true),
    );
  }

  /// Offer the device locale for initial server adoption (B5.1-B T2 seam).
  ///
  /// Only the canonical account locales are accepted (`id`, `en`,
  /// case/whitespace-insensitive); anything else is rejected locally with
  /// `INVALID_LOCALE` and no network call is made. Returns the effective
  /// server preference, which the caller must treat as authoritative.
  /// Datasource/API failures propagate unchanged through the existing
  /// `Result` mechanism. No retry, no boot wiring, no state mutation here.
  Future<Result<String>> syncLocalePreference({
    required String languageCode,
  }) async {
    final normalized = languageCode.trim().toLowerCase();
    if (normalized != 'id' && normalized != 'en') {
      return Result.error(
        'Unsupported locale: $languageCode (expected id or en)',
        code: 'INVALID_LOCALE',
      );
    }
    return _datasource.syncPreferredLocale(languageCode: normalized);
  }

  /// Read-only locale baseline for [LocaleBaseline] consumers (B5.1-B T4).
  ///
  /// Plain GET /users/me with no bootstrap marker, no state mutation, and
  /// no locale application. Transport/API failures propagate unchanged.
  Future<Result<LocaleBaseline>> getLocaleBaseline() async {
    final result = await _datasource.getCurrentUser();
    if (result.isError || result.data == null) {
      return Result.error(
        result.error ?? 'unknown',
        code: result.errorCode,
        statusCode: result.statusCode,
      );
    }
    final response = result.data!;
    return Result.success((
      userId: response.id,
      serverLang: response.profile?.serverPreferredLang,
      serverVersion: response.profile?.localeVersion,
    ));
  }

  /// Explicit account-locale change with Compare-And-Swap (B5.1-B T4 seam).
  ///
  /// Only the canonical account locales are accepted (`id`, `en`,
  /// case/whitespace-insensitive); anything else is rejected locally with
  /// `INVALID_LOCALE` and no network call is made. Returns the effective
  /// stored locale and version, which the caller must treat as authoritative.
  /// A stale `expectedVersion` surfaces as HTTP 409 `LOCALE_CONFLICT`.
  /// Datasource/API failures propagate unchanged through the existing
  /// `Result` mechanism. No retry, no boot wiring, no state mutation here.
  Future<Result<LocalePatchResult>> updatePreferredLocale({
    required String languageCode,
    required int expectedVersion,
  }) async {
    final normalized = languageCode.trim().toLowerCase();
    if (normalized != 'id' && normalized != 'en') {
      return Result.error(
        'Unsupported locale: $languageCode (expected id or en)',
        code: 'INVALID_LOCALE',
      );
    }
    return _datasource.updatePreferredLocale(
      languageCode: normalized,
      expectedVersion: expectedVersion,
    );
  }

  Future<void> _clearStoredSessionTokens({
    required CredentialGate credentialGate,
    required int ticketGeneration,
  }) async {
    final result = await credentialGate.clearCredentials(
      ticketGeneration: ticketGeneration,
    );
    if (result.isError) {
      // Best-effort poisoned-credential cleanup: a stale ticket means a
      // newer transition owns the future state, so there is nothing to do;
      // any other failure is logged without changing the caller's outcome.
      _logger?.warning(
        'Credential clear failed during user mismatch handling',
        extra: {'error': result.error, 'code': result.errorCode},
      );
    }
  }
}

// PASS 2A / F1: structured auth-sync error classification.
//
// Verifies classifyAuthSyncError() classifies failed backend responses from
// POST /api/v1/auth/firebase/exchange and GET /users/me using the backend's
// structured errorCode/statusCode (see
// backend/internal/identity/auth/delivery/http/auth_handler.go) as the
// PRIMARY signal, rather than free-text message matching — which silently
// misclassified the backend's actual messages before this fix:
//   - 401 INVALID_TOKEN:   "Invalid or expired Firebase token"
//   - 403 ACCOUNT_DELETED: "Account has been deleted"
//   - 403 ACCOUNT_INACTIVE: "Account is {status}"
// None of these contained the old matcher's substrings ('invalid token',
// 'user deleted'), so all three fell through to a generic, indefinitely-
// retryable AuthSyncErrorKind.backendFailure.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';

void main() {
  group('classifyAuthSyncError — structured codes (primary)', () {
    test('INVALID_TOKEN (401) classifies as identityInvalid', () {
      final kind = classifyAuthSyncError(
        'Invalid or expired Firebase token',
        errorCode: 'INVALID_TOKEN',
        statusCode: 401,
      );
      expect(kind, AuthSyncErrorKind.identityInvalid);
    });

    test('ACCOUNT_DELETED (403) classifies as accountDeleted', () {
      final kind = classifyAuthSyncError(
        'Account has been deleted',
        errorCode: 'ACCOUNT_DELETED',
        statusCode: 403,
      );
      expect(kind, AuthSyncErrorKind.accountDeleted);
    });

    test('ACCOUNT_INACTIVE (403) classifies as accountInactive', () {
      final kind = classifyAuthSyncError(
        'Account is suspended',
        errorCode: 'ACCOUNT_INACTIVE',
        statusCode: 403,
      );
      expect(kind, AuthSyncErrorKind.accountInactive);
    });

    test('ACCOUNT_INACTIVE (403) classifies as accountInactive regardless of '
        'the specific status word in the message (banned variant)', () {
      final kind = classifyAuthSyncError(
        'Account is banned',
        errorCode: 'ACCOUNT_INACTIVE',
        statusCode: 403,
      );
      expect(kind, AuthSyncErrorKind.accountInactive);
    });

    test('EMAIL_NOT_VERIFIED (403) classifies as pendingEmailVerification '
        '(D2 hard gate: a business-flow state routed to the verify screen, '
        'never a degraded backend state — INV-7)', () {
      final kind = classifyAuthSyncError(
        'Verify this email address before using it to sign in to an existing account.',
        errorCode: 'EMAIL_NOT_VERIFIED',
        statusCode: 403,
      );
      expect(kind, AuthSyncErrorKind.pendingEmailVerification);
    });

    test(
      'IDENTITY_CONFLICT (409) classifies as identityConflict '
      '(D4: bound row + different UID is a terminal anomaly — no re-bind)',
      () {
        final kind = classifyAuthSyncError(
          'This email is already linked to a different sign-in method.',
          errorCode: 'IDENTITY_CONFLICT',
          statusCode: 409,
        );
        expect(kind, AuthSyncErrorKind.identityConflict);
      },
    );

    test('structured code wins even if the message text would otherwise '
        'match a different fallback bucket', () {
      // Message contains "connection" (a backendUnavailable keyword) but
      // the structured code must still win.
      final kind = classifyAuthSyncError(
        'connection rejected: invalid or expired firebase token',
        errorCode: 'INVALID_TOKEN',
        statusCode: 401,
      );
      expect(kind, AuthSyncErrorKind.identityInvalid);
    });
  });

  group('classifyAuthSyncError — backend unavailable', () {
    test('a bare 5xx status with no matching code is backendUnavailable', () {
      final kind = classifyAuthSyncError(
        'Internal Server Error',
        errorCode: null,
        statusCode: 500,
      );
      expect(kind, AuthSyncErrorKind.backendUnavailable);
    });

    test('every transport code classifies as backendUnavailable from the '
        'code alone — the message is never inspected', () {
      const transportCodes = [
        api_codes.backendUnreachable,
        api_codes.requestTimeout,
        api_codes.networkError,
        api_codes.sslError,
      ];

      for (final code in transportCodes) {
        // Message deliberately free of every legacy keyword ('network',
        // 'timeout', 'connection', 'socket'): only the code can produce this
        // outcome.
        final kind = classifyAuthSyncError('boom', errorCode: code);
        expect(
          kind,
          AuthSyncErrorKind.backendUnavailable,
          reason: 'transport code $code must classify structurally',
        );
      }
    });

    test('a transport failure with NO message at all is still '
        'backendUnavailable (nothing left to match on)', () {
      final kind = classifyAuthSyncError(
        null,
        errorCode: api_codes.backendUnreachable,
      );
      expect(kind, AuthSyncErrorKind.backendUnavailable);
    });
  });

  group('classifyAuthSyncError — raw exceptions with no HTTP layer', () {
    // These never had an `errorCode`: they are raw Dart/Firebase-SDK throws
    // caught outside of a response. Free-text matching is the only signal
    // available, and it stays scoped to exactly this group.
    test('a raw timeout exception string is backendUnavailable', () {
      final kind = classifyAuthSyncError('SYNC TIMEOUT');
      expect(kind, AuthSyncErrorKind.backendUnavailable);
    });

    test('a raw socket exception string is backendUnavailable', () {
      final kind = classifyAuthSyncError('SocketException: Connection refused');
      expect(kind, AuthSyncErrorKind.backendUnavailable);
    });
  });

  group('classifyAuthSyncError — generic backend failure', () {
    test(
      'a generic 4xx validation error with no matching code is backendFailure',
      () {
        final kind = classifyAuthSyncError(
          'Username already taken',
          errorCode: 'USERNAME_TAKEN',
          statusCode: 409,
        );
        expect(kind, AuthSyncErrorKind.backendFailure);
      },
    );

    test(
      'an unrecognized error with no code/status/keywords is backendFailure',
      () {
        final kind = classifyAuthSyncError('Something went wrong');
        expect(kind, AuthSyncErrorKind.backendFailure);
      },
    );

    test('null error message with no code is backendFailure', () {
      final kind = classifyAuthSyncError(null);
      expect(kind, AuthSyncErrorKind.backendFailure);
    });
  });

  group(
    'classifyAuthSyncError — legacy free-text fallback (no structured code)',
    () {
      test(
        'raw Firebase SDK "user-not-found" still classifies as identityInvalid',
        () {
          final kind = classifyAuthSyncError('firebase_auth/user-not-found');
          expect(kind, AuthSyncErrorKind.identityInvalid);
        },
      );

      test(
        'raw Firebase SDK "auth/invalid-credential" still classifies as identityInvalid',
        () {
          final kind = classifyAuthSyncError('auth/invalid-credential');
          expect(kind, AuthSyncErrorKind.identityInvalid);
        },
      );

      test(
        'dead Firebase session "no-current-user" classifies as identityInvalid, '
        'not a degraded backend state',
        () {
          // Regression: a User object whose underlying session is gone
          // (account deleted out-of-band, token revoked mid-flow) throws
          // firebase_auth/no-current-user from getIdToken(). Recovery via a
          // degraded retry screen is impossible — the honest outcome is a
          // clean sign-out (identityInvalid), not "Gagal Memuat Data".
          final kind = classifyAuthSyncError(
            'Sync error: [firebase_auth/no-current-user] No user currently '
            'signed in.',
          );
          expect(kind, AuthSyncErrorKind.identityInvalid);
        },
      );
    },
  );
}

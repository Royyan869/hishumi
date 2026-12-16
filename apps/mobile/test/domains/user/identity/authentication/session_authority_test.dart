import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

class _FixedAuth extends AuthController {
  _FixedAuth(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

/// Mimics the real startup path: `AuthController.build()` synchronously
/// enters `_initializeAuthState()` and the restore reads the authority
/// generation before its first await. The authority must be buildable at
/// that moment without reading `authControllerProvider` back.
class _RestoreMimickingAuth extends AuthController {
  @override
  AuthState build() {
    ref.read(sessionAuthorityProvider).generation;
    return const AuthState.initial();
  }
}

AuthUser _user({required String id}) {
  final now = DateTime.utc(2026, 1, 1);
  return AuthUser(
    id: id,
    createdAt: now,
    updatedAt: now,
    email: '$id@example.com',
    username: id,
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
    lifecycle: ContentLifecycle.active,
  );
}

ProviderContainer _containerWith(AuthState state) {
  final container = ProviderContainer(
    overrides: [authControllerProvider.overrideWith(() => _FixedAuth(state))],
  );
  addTearDown(container.dispose);
  return container;
}

AuthController _controller(ProviderContainer container) =>
    container.read(authControllerProvider.notifier);

void main() {
  group('Session Authority (Phase 1)', () {
    test('1. generation increases on every begin', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      final t1 = controller.beginTransition();
      expect(t1.generation, 1);
      expect(controller.abortTransition(t1), isTrue);

      final t2 = controller.beginTransition();
      expect(t2.generation, 2);
      expect(controller.abortTransition(t2), isTrue);

      final t3 = controller.beginTransition();
      expect(t3.generation, 3);
      expect(controller.abortTransition(t3), isTrue);
    });

    test('2. abort does not restore generation', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      final ticket = controller.beginTransition();
      expect(container.read(sessionAuthorityProvider).generation, 1);
      expect(controller.abortTransition(ticket), isTrue);
      // Generation stays bumped; nothing is restored.
      expect(container.read(sessionAuthorityProvider).generation, 1);
      expect(container.read(sessionBindingProvider), isNull);
      expect(controller.beginTransition().generation, 2);
    });

    test(
        '3. stale authenticated state + begin + abort keeps binding null '
        '(abort never resurrects)', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      // Startup adoption is explicit; it is not performed during provider
      // construction. Once adopted, the established session is the initial
      // binding source.
      expect(
        controller.adoptBootSession(userId: 'buyer-1', expectedGeneration: 0),
        isTrue,
      );
      expect(
        container.read(sessionBindingProvider),
        const SessionBinding(userId: 'buyer-1', generation: 0),
      );

      final ticket = controller.beginTransition();
      expect(container.read(sessionBindingProvider), isNull);

      expect(controller.abortTransition(ticket), isTrue);
      // The old authenticated AuthState is still there, but the binding
      // must NOT come back: abort ends with no session.
      expect(container.read(sessionBindingProvider), isNull);
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.idle);
    });

    test('abort then fresh begin keeps binding null', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      final first = controller.beginTransition();
      expect(controller.abortTransition(first), isTrue);
      expect(container.read(sessionBindingProvider), isNull);

      final second = controller.beginTransition();
      expect(container.read(sessionBindingProvider), isNull);

      expect(controller.abortTransition(second), isTrue);
      expect(container.read(sessionBindingProvider), isNull);
    });

    test('stale abort does not change the binding', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      final stale = controller.beginTransition();
      final current = controller.beginTransition();

      expect(controller.abortTransition(stale), isFalse);
      // Newer transition untouched: still transitioning, binding null.
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.transitioning);
      expect(container.read(sessionAuthorityProvider).generation,
          current.generation);
      expect(container.read(sessionBindingProvider), isNull);

      expect(controller.commitTransition(current, userId: 'buyer-1'), isTrue);
      expect(
        container.read(sessionBindingProvider),
        SessionBinding(userId: 'buyer-1', generation: current.generation),
      );
    });

    test('4. active ticket commit succeeds', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      final ticket = controller.beginTransition();
      expect(controller.commitTransition(ticket, userId: 'buyer-1'), isTrue);
      expect(
        container.read(sessionBindingProvider),
        SessionBinding(userId: 'buyer-1', generation: ticket.generation),
      );
    });

    test('commit after a previous abort activates the new session', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-2'), emailVerified: true),
      );
      final controller = _controller(container);

      final first = controller.beginTransition();
      expect(controller.abortTransition(first), isTrue);
      expect(container.read(sessionBindingProvider), isNull);

      final second = controller.beginTransition();
      expect(controller.commitTransition(second, userId: 'buyer-2'), isTrue);
      expect(
        container.read(sessionBindingProvider),
        SessionBinding(userId: 'buyer-2', generation: second.generation),
      );
    });

    test('5. stale ticket commit is rejected', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      final stale = controller.beginTransition();
      final current = controller.beginTransition();
      expect(current.generation, stale.generation + 1);

      expect(controller.commitTransition(stale, userId: 'buyer-1'), isFalse);
      // Still transitioning on the newer generation; binding stays null.
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.transitioning);
      expect(container.read(sessionBindingProvider), isNull);

      expect(controller.commitTransition(current, userId: 'buyer-1'), isTrue);
      expect(
        container.read(sessionBindingProvider),
        SessionBinding(userId: 'buyer-1', generation: current.generation),
      );
    });

    test('6. stale abort does not affect the newer transition', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      final stale = controller.beginTransition();
      final current = controller.beginTransition();

      expect(controller.abortTransition(stale), isFalse);
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.transitioning);
      expect(container.read(sessionAuthorityProvider).generation,
          current.generation);

      expect(controller.abortTransition(current), isTrue);
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.idle);
      expect(container.read(sessionBindingProvider), isNull);
    });

    test('7. same-user re-login yields a different generation', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      final first = controller.beginTransition();
      expect(controller.commitTransition(first, userId: 'buyer-1'), isTrue);
      final firstBinding = container.read(sessionBindingProvider);

      final second = controller.beginTransition();
      expect(controller.commitTransition(second, userId: 'buyer-1'), isTrue);
      final secondBinding = container.read(sessionBindingProvider);

      expect(second.generation, isNot(first.generation));
      expect(firstBinding, isNot(secondBinding));
      expect(secondBinding?.userId, 'buyer-1');
    });

    test('commit with empty userId is rejected', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      final ticket = controller.beginTransition();
      expect(controller.commitTransition(ticket, userId: ''), isFalse);
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.transitioning);
      expect(controller.abortTransition(ticket), isTrue);
    });

    test('commit with mismatched userId is rejected', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-A'), emailVerified: true),
      );
      final controller = _controller(container);

      final ticket = controller.beginTransition();
      // AuthState holds A; committing for B must fail and change nothing.
      expect(controller.commitTransition(ticket, userId: 'buyer-B'), isFalse);
      expect(container.read(sessionBindingProvider), isNull);
      expect(container.read(sessionAuthorityProvider).phase,
          SessionTransitionPhase.transitioning);
      expect(
        container.read(sessionBindingProvider),
        isNot(const SessionBinding(userId: 'buyer-A', generation: 1)),
      );
      expect(
        container.read(sessionBindingProvider),
        isNot(const SessionBinding(userId: 'buyer-B', generation: 1)),
      );

      // The owned transition is still alive and committable for the right user.
      expect(controller.commitTransition(ticket, userId: 'buyer-A'), isTrue);
      expect(
        container.read(sessionBindingProvider),
        SessionBinding(userId: 'buyer-A', generation: ticket.generation),
      );
    });

    test('8. unauthenticated always yields null binding', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      expect(container.read(sessionBindingProvider), isNull);
      final ticket = controller.beginTransition();
      expect(container.read(sessionBindingProvider), isNull);
      expect(controller.abortTransition(ticket), isTrue);
      expect(container.read(sessionBindingProvider), isNull);
    });
  });

  group('R2-e boot session adoption', () {
    test('adopts the verified user at the entry generation', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      expect(
        controller.adoptBootSession(userId: 'user-b', expectedGeneration: 0),
        isTrue,
      );
      expect(container.read(sessionAuthorityProvider).generation, 0);
      expect(
        container.read(sessionAuthorityProvider).phase,
        SessionTransitionPhase.idle,
      );
    });

    test('adoption refuses a stale generation', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      final ticket = controller.beginTransition();
      expect(
        controller.adoptBootSession(userId: 'user-b', expectedGeneration: 0),
        isFalse,
      );
      expect(controller.abortTransition(ticket), isTrue);
      // Nothing was pinned by the refused adoption.
      expect(
        container.read(sessionAuthorityProvider).committedUserId,
        isNull,
      );
    });

    test('adoption refuses a non-idle phase', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      final ticket = controller.beginTransition();
      // Expected generation matches the live one, but the phase is
      // transitioning: adoption must still refuse.
      final live = container.read(sessionAuthorityProvider).generation;
      expect(
        controller.adoptBootSession(
          userId: 'user-b',
          expectedGeneration: live,
        ),
        isFalse,
      );
      expect(controller.abortTransition(ticket), isTrue);
    });

    test('adoption refuses an already committed user', () {
      final container = _containerWith(
        AuthState.authenticated(_user(id: 'buyer-1'), emailVerified: true),
      );
      final controller = _controller(container);

      // Provider construction no longer adopts; the initial binding is null.
      expect(
        container.read(sessionAuthorityProvider).committedUserId,
        isNull,
      );

      // Startup adoption is explicit after provider construction.
      expect(
        controller.adoptBootSession(userId: 'buyer-1', expectedGeneration: 0),
        isTrue,
      );
      expect(
        container.read(sessionAuthorityProvider).committedUserId,
        'buyer-1',
      );
      expect(
        controller.adoptBootSession(userId: 'user-b', expectedGeneration: 0),
        isFalse,
      );
      expect(
        container.read(sessionAuthorityProvider).committedUserId,
        'buyer-1',
      );
      expect(container.read(sessionAuthorityProvider).generation, 0);
      expect(
        container.read(sessionAuthorityProvider).phase,
        SessionTransitionPhase.idle,
      );
    });

    test('adoption refuses an empty user ID', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      expect(
        controller.adoptBootSession(userId: '', expectedGeneration: 0),
        isFalse,
      );
      expect(
        container.read(sessionAuthorityProvider).committedUserId,
        isNull,
      );
    });

    test('adoption leaves generation and phase unchanged', () {
      final container = _containerWith(const AuthState.unauthenticated());
      final controller = _controller(container);

      final before = container.read(sessionAuthorityProvider);
      expect(
        controller.adoptBootSession(userId: 'user-b', expectedGeneration: 0),
        isTrue,
      );
      final after = container.read(sessionAuthorityProvider);
      expect(after.generation, before.generation);
      expect(after.phase, SessionTransitionPhase.idle);
      expect(after.committedUserId, 'user-b');
    });
  });

  group('startup dependency direction', () {
    test('authority resolves during AuthController startup without a cycle', () {
      final container = ProviderContainer(
        overrides: [
          authControllerProvider.overrideWith(_RestoreMimickingAuth.new),
        ],
      );
      addTearDown(container.dispose);

      late final AuthState authState;
      expect(
        () => authState = container.read(authControllerProvider),
        returnsNormally,
      );
      expect(authState, isA<AuthStateInitial>());

      final authority = container.read(sessionAuthorityProvider);
      expect(authority.generation, 0);
      expect(authority.phase, SessionTransitionPhase.idle);
      expect(authority.committedUserId, isNull);
    });
  });

  group('canonical session-binding resolver', () {
    SessionAuthoritySnapshot authority({
      required SessionTransitionPhase phase,
      required int generation,
      String? committedUserId,
    }) => SessionAuthoritySnapshot(
      phase: phase,
      generation: generation,
      committedUserId: committedUserId,
    );

    test('idle + committed + matching live auth resolves the binding', () {
      final binding = resolveSessionBinding(
        authority(
          phase: SessionTransitionPhase.idle,
          generation: 3,
          committedUserId: 'user-1',
        ),
        AuthState.authenticated(_user(id: 'user-1'), emailVerified: true),
      );
      expect(
        binding,
        const SessionBinding(userId: 'user-1', generation: 3),
      );
    });

    test('transitioning phase withholds the binding', () {
      expect(
        resolveSessionBinding(
          authority(
            phase: SessionTransitionPhase.transitioning,
            generation: 4,
          ),
          AuthState.authenticated(_user(id: 'user-1'), emailVerified: true),
        ),
        isNull,
      );
    });

    test('missing committed session resolves to null', () {
      expect(
        resolveSessionBinding(
          authority(phase: SessionTransitionPhase.idle, generation: 0),
          AuthState.authenticated(_user(id: 'user-1'), emailVerified: true),
        ),
        isNull,
      );
    });

    test('live authenticated mismatch resolves to null', () {
      expect(
        resolveSessionBinding(
          authority(
            phase: SessionTransitionPhase.idle,
            generation: 2,
            committedUserId: 'user-A',
          ),
          AuthState.authenticated(_user(id: 'user-B'), emailVerified: true),
        ),
        isNull,
      );
    });

    test('non-authenticated live state resolves to null', () {
      expect(
        resolveSessionBinding(
          authority(
            phase: SessionTransitionPhase.idle,
            generation: 2,
            committedUserId: 'user-A',
          ),
          const AuthState.unauthenticated(),
        ),
        isNull,
      );
    });
  });
}

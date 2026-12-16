import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart'
    show SessionBinding;
import 'package:hishumi/domains/user/identity/authentication/presentation/providers/refresh_coordinator.dart';

SessionRefreshOwner _owner(String user, int generation) =>
    SessionRefreshOwner(SessionBinding(userId: user, generation: generation));

bool _alwaysCurrent(RefreshOwner _) => true;

Future<void> _pump() async {
  await Future<void>.delayed(Duration.zero);
  await Future<void>.delayed(Duration.zero);
}

void main() {
  group('RefreshCoordinator foundation (R1.1)', () {
    test('1. same-owner callers share one operation', () async {
      final coordinator = RefreshCoordinator();
      final owner = _owner('user-1', 1);

      final first = await coordinator.acquire(
        owner: owner,
        isOwnerCurrent: _alwaysCurrent,
      );
      final second = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      );

      expect(first, isA<OwnLease>());
      expect(second, isA<JoinedOperation>());
      // One lease total: the joiner holds no lease of its own.
      expect((first as OwnLease).lease.isSettled, isFalse);
      expect(first.lease.settle(RefreshSettlement.completedAndVerified),
          isTrue);
    });

    test('2. same-owner joiner receives settlement, not credential values',
        () async {
      final coordinator = RefreshCoordinator();
      final owner = _owner('user-1', 1);

      final first = await coordinator.acquire(
        owner: owner,
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      final second = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as JoinedOperation;

      first.lease.settle(RefreshSettlement.postConsumedButPersistenceFailed);
      final observed = await second.settlement;

      // The settlement is a bare enum: no token strings cross the boundary.
      // (Compile-time: RefreshSettlement carries no data fields at all.)
      expect(observed,
          RefreshSettlement.postConsumedButPersistenceFailed);
      expect('$observed', isNot(contains('token')));
    });

    test('3. different owners cannot execute concurrently', () async {
      final coordinator = RefreshCoordinator();

      final claimA = await coordinator.acquire(
        owner: _owner('user-a', 1),
        isOwnerCurrent: _alwaysCurrent,
      );
      expect(claimA, isA<OwnLease>());

      var claimBResolved = false;
      final futureB = coordinator
          .acquire(
            owner: _owner('user-b', 2),
            isOwnerCurrent: _alwaysCurrent,
          )
          .then((claim) {
        claimBResolved = true;
        return claim;
      });
      await _pump();
      await _pump();

      // B is still parked: no lease, no join, no denial while A is active.
      expect(claimBResolved, isFalse);

      (claimA as OwnLease).lease.settle(RefreshSettlement.completedAndVerified);
      final claimB = await futureB;
      expect(claimB, isA<OwnLease>());
    });

    test('4. different owner proceeds only after previous lease releases',
        () async {
      final coordinator = RefreshCoordinator();
      final order = <String>[];

      final claimA = await coordinator.acquire(
        owner: _owner('user-a', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      final futureB = coordinator.acquire(
        owner: _owner('user-b', 2),
        isOwnerCurrent: _alwaysCurrent,
      );
      await _pump();
      order.add('b-parked');

      claimA.lease.settle(RefreshSettlement.failedBeforePost);
      final claimB = await futureB;
      order.add('b-granted');

      expect(claimB, isA<OwnLease>());
      expect(order, ['b-parked', 'b-granted']);
      (claimB as OwnLease).lease.settle(RefreshSettlement.completedAndVerified);
    });

    test('5. wait timeout does not acquire an active lease', () async {
      final coordinator = RefreshCoordinator();

      final claimA = await coordinator.acquire(
        owner: _owner('user-a', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;

      final claimB = await coordinator.acquire(
        owner: _owner('user-b', 2),
        isOwnerCurrent: _alwaysCurrent,
        waitTimeout: const Duration(milliseconds: 5),
      );

      expect(claimB, isA<RefreshDenied>());
      expect((claimB as RefreshDenied).denial, RefreshDenial.waitTimeout);
      // The active lease is untouched and still usable by its owner.
      expect(claimA.lease.isSettled, isFalse);
      expect(claimA.lease.settle(RefreshSettlement.completedAndVerified),
          isTrue);
    });

    test('6. wait timeout does not cause another POST (single consumer)',
        () async {
      final coordinator = RefreshCoordinator();
      var grants = 0;

      final claimA = await coordinator.acquire(
        owner: _owner('user-a', 1),
        isOwnerCurrent: _alwaysCurrent,
      );
      if (claimA is OwnLease) grants++;

      final claimB = await coordinator.acquire(
        owner: _owner('user-b', 2),
        isOwnerCurrent: _alwaysCurrent,
        waitTimeout: const Duration(milliseconds: 5),
      );
      if (claimB is OwnLease) grants++;

      // Only the first owner ever held a lease: no second consumption path.
      expect(grants, 1);
      expect(claimB, isA<RefreshDenied>());
      (claimA as OwnLease).lease.settle(RefreshSettlement.failedBeforePost);
      // After release, a new acquisition grants exactly one new lease.
      final claimC = await coordinator.acquire(
        owner: _owner('user-b', 2),
        isOwnerCurrent: _alwaysCurrent,
      );
      expect(claimC, isA<OwnLease>());
      (claimC as OwnLease).lease.settle(RefreshSettlement.completedAndVerified);
    });

    test('7. exception releases lease (scoped runner maps + releases)',
        () async {
      final coordinator = RefreshCoordinator();
      final owner = _owner('user-1', 1);

      final outcome = await coordinator.runOwned(
        owner: owner,
        isOwnerCurrent: _alwaysCurrent,
        work: (_) async {
          throw StateError('POST socket died mid-flight');
        },
        onError: (error, _) =>
            RefreshSettlement.postOutcomeUnknown,
      );

      expect(outcome, isA<RefreshCompleted>());
      expect((outcome as RefreshCompleted).settlement,
          RefreshSettlement.postOutcomeUnknown);

      // The lease was released despite the throw: the next owner proceeds.
      final next = await coordinator.acquire(
        owner: _owner('user-2', 2),
        isOwnerCurrent: _alwaysCurrent,
      );
      expect(next, isA<OwnLease>());
      (next as OwnLease).lease.settle(RefreshSettlement.failedBeforePost);
    });

    test('7b. primitive acquire + throw in owner body still releases via '
        'finally', () async {
      final coordinator = RefreshCoordinator();

      final claim = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      try {
        throw StateError('owner crashed before settling');
      } catch (_) {
        claim.lease.settle(RefreshSettlement.postOutcomeUnknown);
      }

      final next = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      );
      expect(next, isA<OwnLease>());
      (next as OwnLease).lease.settle(RefreshSettlement.completedAndVerified);
    });

    test('8. failed-before-POST settlement is distinguishable', () async {
      final coordinator = RefreshCoordinator();
      final owner = _owner('user-1', 1);

      final first = await coordinator.acquire(
        owner: owner,
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      final second = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as JoinedOperation;

      first.lease.settle(RefreshSettlement.failedBeforePost);
      expect(await second.settlement, RefreshSettlement.failedBeforePost);
      // failedBeforePost ≠ unknown/needs-retry semantics: asserted distinct.
      expect(RefreshSettlement.failedBeforePost,
          isNot(RefreshSettlement.postOutcomeUnknown));
      expect(RefreshSettlement.failedBeforePost,
          isNot(RefreshSettlement.postConsumedButPersistenceFailed));
    });

    test('9. unknown POST outcome is distinguishable', () async {
      final coordinator = RefreshCoordinator();

      final first = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      final second = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as JoinedOperation;

      first.lease.settle(RefreshSettlement.postOutcomeUnknown);
      expect(
          await second.settlement, RefreshSettlement.postOutcomeUnknown);
    });

    test('10. consumed-but-persistence-failed settlement is distinguishable',
        () async {
      final coordinator = RefreshCoordinator();

      final first = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      final second = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as JoinedOperation;

      first.lease.settle(RefreshSettlement.postConsumedButPersistenceFailed);
      expect(await second.settlement,
          RefreshSettlement.postConsumedButPersistenceFailed);
    });

    test('11. stale owner cannot use another owner\'s settlement', () async {
      final coordinator = RefreshCoordinator();
      var currentGeneration = 1;
      bool isCurrent(RefreshOwner presented) {
        if (presented is! SessionRefreshOwner) return true;
        return presented.binding.generation == currentGeneration;
      }

      final active = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: isCurrent,
      ) as OwnLease;

      // Ownership moves while the lease is active.
      currentGeneration = 2;
      final staleJoin = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: isCurrent,
      );

      // Refused outright: no join, no settlement future to misuse.
      expect(staleJoin, isA<RefreshDenied>());
      expect(
          (staleJoin as RefreshDenied).denial, RefreshDenial.staleOwner);

      active.lease.settle(RefreshSettlement.completedAndVerified);

      // The newer generation is a different owner and proceeds cleanly.
      final fresh = await coordinator.acquire(
        owner: _owner('user-1', 2),
        isOwnerCurrent: isCurrent,
      );
      expect(fresh, isA<OwnLease>());
      (fresh as OwnLease).lease.settle(RefreshSettlement.completedAndVerified);
    });

    test('12. boot owner is distinct from every SessionBinding', () async {
      const boot = BootRefreshOwner();
      expect(boot == const BootRefreshOwner(), isTrue);
      expect(boot == _owner('user-1', 0), isFalse);
      expect(boot == _owner('user-1', 1), isFalse);
      // ...and never equal across user/generation values:
      expect(_owner('user-1', 1) == _owner('user-1', 2), isFalse);
      expect(_owner('user-1', 1) == _owner('user-2', 1), isFalse);
      expect(_owner('user-1', 1) == _owner('user-1', 1), isTrue);

      // A boot owner and a session owner serialize (different owners).
      final coordinator = RefreshCoordinator();
      final bootClaim = await coordinator.acquire(
        owner: const BootRefreshOwner(),
        isOwnerCurrent: _alwaysCurrent,
      );
      expect(bootClaim, isA<OwnLease>());

      var sessionResolved = false;
      final sessionFuture = coordinator
          .acquire(
            owner: _owner('user-1', 1),
            isOwnerCurrent: _alwaysCurrent,
          )
          .then((claim) {
        sessionResolved = true;
        return claim;
      });
      await _pump();
      expect(sessionResolved, isFalse);

      (bootClaim as OwnLease).lease.settle(RefreshSettlement.failedBeforePost);
      final sessionClaim = await sessionFuture;
      expect(sessionClaim, isA<OwnLease>());
      (sessionClaim as OwnLease)
          .lease
          .settle(RefreshSettlement.completedAndVerified);
    });

    test('13. multiple concurrent waiters preserve single-consumer ordering',
        () async {
      final coordinator = RefreshCoordinator();
      final grantedOrder = <String>[];

      RefreshOwner ownerOf(String name) =>
          SessionRefreshOwner(SessionBinding(userId: name, generation: 1));

      final claimA = await coordinator.acquire(
        owner: ownerOf('a'),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;

      final futures = <String, Future<RefreshClaim>>{};
      for (final name in ['b', 'c', 'd']) {
        futures[name] = coordinator.acquire(
          owner: ownerOf(name),
          isOwnerCurrent: _alwaysCurrent,
        );
      }
      await _pump();

      // Exactly one active consumer; all others still parked.
      claimA.lease.settle(RefreshSettlement.completedAndVerified);
      for (final name in ['b', 'c', 'd']) {
        final claim = await futures[name]!;
        expect(claim, isA<OwnLease>(), reason: 'waiter $name');
        grantedOrder.add(name);
        (claim as OwnLease).lease.settle(RefreshSettlement.failedBeforePost);
        await _pump();
      }

      // FIFO across different owners.
      expect(grantedOrder, ['b', 'c', 'd']);
    });

    test('14. lease cannot be released twice', () async {
      final coordinator = RefreshCoordinator();

      final claim = await coordinator.acquire(
        owner: _owner('user-1', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;

      expect(claim.lease.settle(RefreshSettlement.completedAndVerified),
          isTrue);
      // Second release changes nothing and reports failure.
      expect(claim.lease.settle(RefreshSettlement.postOutcomeUnknown),
          isFalse);
      expect(claim.lease.isSettled, isTrue);

      // The recorded (first) settlement is what joiners observed; the
      // coordinator is free for the next owner.
      final next = await coordinator.acquire(
        owner: _owner('user-2', 2),
        isOwnerCurrent: _alwaysCurrent,
      );
      expect(next, isA<OwnLease>());
      (next as OwnLease).lease.settle(RefreshSettlement.failedBeforePost);
    });

    test('15. coordinator remains usable after every failure path', () async {
      final coordinator = RefreshCoordinator();

      // Timeout refusal leaves no residue.
      final held = await coordinator.acquire(
        owner: _owner('holder', 1),
        isOwnerCurrent: _alwaysCurrent,
      ) as OwnLease;
      final timedOut = await coordinator.acquire(
        owner: _owner('waiter', 2),
        isOwnerCurrent: _alwaysCurrent,
        waitTimeout: const Duration(milliseconds: 5),
      );
      expect(timedOut, isA<RefreshDenied>());
      held.lease.settle(RefreshSettlement.postOutcomeUnknown);

      // Stale refusal leaves no residue.
      final stale = await coordinator.acquire(
        owner: _owner('ghost', 9),
        isOwnerCurrent: (_) => false,
      );
      expect(stale, isA<RefreshDenied>());

      // Exception path leaves no residue.
      await coordinator.runOwned(
        owner: _owner('crash', 3),
        isOwnerCurrent: _alwaysCurrent,
        work: (_) async => throw StateError('boom'),
        onError: (error, _) => RefreshSettlement.postOutcomeUnknown,
      );

      // Normal operation resumes for old and new owners alike.
      for (final settlement in RefreshSettlement.values) {
        final claim = await coordinator.acquire(
          owner: _owner('user-x', 7),
          isOwnerCurrent: _alwaysCurrent,
        );
        expect(claim, isA<OwnLease>());
        expect((claim as OwnLease).lease.settle(settlement), isTrue);
      }
    });
  });
}

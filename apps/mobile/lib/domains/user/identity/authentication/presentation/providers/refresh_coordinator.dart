import 'dart:async';
import 'dart:collection';

import 'package:hishumi/domains/user/identity/authentication/presentation/providers/auth_controller.dart';

/// Owner identity for one refresh-consumption lease (R1.1).
///
/// Value-compared. Two owners are the same owner only when they are equal
/// by value; equality never consults live session state (currency is
/// decided by the caller-supplied [RefreshCoordinator] validity callback).
sealed class RefreshOwner {
  const RefreshOwner();
}

/// Refresh ownership bound to the session that created the request.
///
/// Carries the original [SessionBinding] (userId + generation). A binding
/// from a superseded generation is a *different* owner from the current
/// one even for the same user — identity alone never proves ownership.
class SessionRefreshOwner extends RefreshOwner {
  const SessionRefreshOwner(this.binding);

  final SessionBinding binding;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      (other is SessionRefreshOwner && other.binding == binding);

  @override
  int get hashCode => binding.hashCode;

  @override
  String toString() => 'SessionRefreshOwner($binding)';
}

/// Boot-hydration refresh ownership.
///
/// A distinct owner for startup restore, which runs before any session is
/// committed. Deliberately NOT a [SessionBinding] and never generation 0
/// masquerading as a session: it is equal only to itself. One boot per
/// isolate, so a single const instance is the canonical value.
class BootRefreshOwner extends RefreshOwner {
  const BootRefreshOwner();

  @override
  bool operator ==(Object other) => identical(this, other);

  @override
  int get hashCode => 0;

  @override
  String toString() => 'BootRefreshOwner()';
}

/// How a refresh-consumption lease settled.
///
/// Kept distinct on purpose: a POST that may have consumed the single-use
/// refresh token without a verified replacement ([postConsumedButPersistenceFailed],
/// [postOutcomeUnknown]) forces era-sharers to fail closed instead of
/// retrying a dead token. Never collapsed to a boolean.
enum RefreshSettlement {
  /// POST succeeded and the replacement pair was persisted + read back.
  completedAndVerified,

  /// No POST was issued (validation/selection refused up front).
  failedBeforePost,

  /// An error occurred after the POST may have been dispatched;
  /// consumption is unknowable from here.
  postOutcomeUnknown,

  /// The POST consumed the token but no verified replacement was persisted.
  postConsumedButPersistenceFailed,

  /// The owner lost authority mid-lease (superseded/transitioning).
  ownerBecameStale,
}

/// Why an acquisition was refused without granting a lease or a join.
enum RefreshDenial {
  /// The presented owner is not current (stale, transitioning, or missing).
  staleOwner,

  /// A different owner still holds the active lease when the wait deadline
  /// expired. Never grants, never consumes, never observes credentials.
  waitTimeout,
}

/// Outcome of [RefreshCoordinator.acquire].
///
/// Exactly one case holds. Joiners receive settlement enums only — never
/// credential values (the type carries none).
sealed class RefreshClaim {
  const RefreshClaim();
}

/// The caller holds the active lease and may perform exactly one refresh
/// consumption. It must settle the lease exactly once ([RefreshLease.settle],
/// first call wins); the coordinator releases on settlement, including via
/// the [RefreshCoordinator.runOwned] scoped runner on exceptions.
class OwnLease extends RefreshClaim {
  const OwnLease(this.lease);

  final RefreshLease lease;
}

/// The caller joins an in-flight operation owned by [owner] (same value).
/// [sameOwner] is true when the joined operation belongs to an equal owner.
/// Await [settlement], then independently revalidate and re-read — never
/// adopt values (none are carried).
class JoinedOperation extends RefreshClaim {
  JoinedOperation(this.owner, this.settlement);

  final RefreshOwner owner;
  final Future<RefreshSettlement> settlement;
}

/// No lease, no join. The caller must fail closed (or, for a current owner
/// after [RefreshDenial.waitTimeout], acquire a new lease and POST itself).
class RefreshDenied extends RefreshClaim {
  const RefreshDenied(this.denial);

  final RefreshDenial denial;
}

/// The active side of one refresh-consumption lease.
///
/// Obtained only from [RefreshCoordinator.acquire]. [settle] records the
/// outcome, wakes joiners, and releases the lease exactly once: the first
/// call returns true and performs the release; later calls return false
/// and change nothing.
class RefreshLease {
  RefreshLease._(this.owner);

  final RefreshOwner owner;
  bool _settled = false;
  bool Function(RefreshSettlement settlement)? _release;

  bool get isSettled => _settled;

  /// Records [settlement], wakes joiners, and releases the lease.
  ///
  /// The first call performs the release and returns true. Later calls
  /// return false and change nothing — a lease can never be released twice.
  bool settle(RefreshSettlement settlement) {
    final release = _release;
    if (_settled || release == null) return false;
    return release(settlement);
  }
}

/// App-wide refresh-consumption coordinator (R1.1 foundation).
///
/// Owns NO session authority and NO generation: owner currency is decided
/// exclusively by the caller-supplied validity callback, so this type never
/// reads storage, SessionAuthority, AuthState, the network, or the clock
/// beyond wait deadlines. It only manages ownership, serialization,
/// joining, and settlement — at most one active lease at a time.
///
/// FIFO fairness across different owners: waiters are granted in arrival
/// order as the active lease settles. Same-owner waiters behind a newly
/// granted head are converted to joiners of that head.
class RefreshCoordinator {
  /// Validity callbacks are synchronous so grant decisions are atomic
  /// with respect to the event loop (no await between check and grant).
  RefreshCoordinator();

  _ActiveLease? _active;
  final Queue<_Pending> _queue = Queue<_Pending>();

  /// Requests the refresh-consumption lease for [owner].
  ///
  /// - [isOwnerCurrent] must synchronously report whether [owner] is still
  ///   the rightful owner. Evaluated at acquire time and again when a
  ///   waiter's turn arrives. A false result refuses immediately with
  ///   [RefreshDenial.staleOwner] — never queues, never joins.
  /// - Same value as the active lease's owner joins it ([JoinedOperation]).
  /// - Otherwise queues behind the active lease (or grants immediately
  ///   when idle) and waits up to [waitTimeout]. On expiry the waiter is
  ///   dequeued and refused with [RefreshDenial.waitTimeout] — the active
  ///   lease is untouched and no POST may be issued on its behalf.
  Future<RefreshClaim> acquire({
    required RefreshOwner owner,
    required bool Function(RefreshOwner owner) isOwnerCurrent,
    Duration waitTimeout = const Duration(seconds: 30),
  }) {
    if (!isOwnerCurrent(owner)) {
      return Future.value(const RefreshDenied(RefreshDenial.staleOwner));
    }
    final active = _active;
    if (active == null && _queue.isEmpty) {
      return Future.value(OwnLease(_grant(owner)));
    }
    if (active != null && active.owner == owner) {
      return Future.value(JoinedOperation(owner, active.settlementFuture));
    }
    final pending = _Pending(owner, isOwnerCurrent);
    _queue.add(pending);
    pending.armTimeout(waitTimeout, () => _onWaitTimeout(pending));
    _pump();
    return pending.claimFuture;
  }

  /// Scoped runner: acquires, runs [work], and guarantees exactly-once
  /// settlement + release, including when [work] throws (mapped through
  /// [onError], which the caller — the protocol owner — classifies; the
  /// coordinator never guesses POST-consumption state).
  ///
  /// Joiners do not run [work]; denials propagate as-is.
  Future<RefreshRunOutcome> runOwned({
    required RefreshOwner owner,
    required bool Function(RefreshOwner owner) isOwnerCurrent,
    Duration waitTimeout = const Duration(seconds: 30),
    required Future<RefreshSettlement> Function(RefreshLease lease) work,
    required RefreshSettlement Function(Object error, StackTrace stackTrace)
    onError,
  }) async {
    final claim = await acquire(
      owner: owner,
      isOwnerCurrent: isOwnerCurrent,
      waitTimeout: waitTimeout,
    );
    switch (claim) {
      case OwnLease(:final lease):
        try {
          final settlement = await work(lease);
          lease.settle(settlement);
          return RefreshCompleted(settlement);
        } catch (error, stackTrace) {
          final settlement = onError(error, stackTrace);
          lease.settle(settlement);
          return RefreshCompleted(settlement);
        }
      case JoinedOperation(:final settlement):
        return RefreshJoined(await settlement);
      case RefreshDenied(:final denial):
        return RefreshRefused(denial);
    }
  }

  RefreshLease _grant(RefreshOwner owner) {
    final lease = RefreshLease._(owner);
    final completer = Completer<RefreshSettlement>();
    _active = _ActiveLease(owner: owner, lease: lease, completer: completer);
    lease._release = (settlement) {
      if (lease._settled) return false;
      lease._settled = true;
      _active = null;
      if (!completer.isCompleted) completer.complete(settlement);
      _pump();
      return true;
    };
    return lease;
  }

  void _onWaitTimeout(_Pending pending) {
    // A grant that won the race keeps its lease: removal only succeeds
    // while still queued.
    if (_queue.remove(pending)) {
      pending.deny(RefreshDenial.waitTimeout);
      _pump();
    }
  }

  void _pump() {
    if (_active != null) return;
    while (_queue.isNotEmpty) {
      final head = _queue.removeFirst();
      if (head.timedOut) {
        head.deny(RefreshDenial.waitTimeout);
        continue;
      }
      if (!head.isOwnerCurrent(head.owner)) {
        head.deny(RefreshDenial.staleOwner);
        continue;
      }
      final lease = _grant(head.owner);
      head.grant(lease);
      // Same-owner waiters behind the new head join it instead of
      // queueing a redundant second operation.
      for (final other in _queue.toList()) {
        if (other.owner == head.owner) {
          _queue.remove(other);
          if (other.timedOut) {
            other.deny(RefreshDenial.waitTimeout);
          } else if (!other.isOwnerCurrent(other.owner)) {
            other.deny(RefreshDenial.staleOwner);
          } else {
            other.join(_active!.settlementFuture);
          }
        }
      }
      return;
    }
  }
}

/// Outcome of [RefreshCoordinator.runOwned].
sealed class RefreshRunOutcome {
  const RefreshRunOutcome();
}

/// The caller owned the lease; [settlement] is its recorded outcome.
class RefreshCompleted extends RefreshRunOutcome {
  const RefreshCompleted(this.settlement);

  final RefreshSettlement settlement;
}

/// The caller joined an in-flight operation; [settlement] is its outcome.
class RefreshJoined extends RefreshRunOutcome {
  const RefreshJoined(this.settlement);

  final RefreshSettlement settlement;
}

/// The caller was refused; no lease, no join, no consumption.
class RefreshRefused extends RefreshRunOutcome {
  const RefreshRefused(this.denial);

  final RefreshDenial denial;
}

class _ActiveLease {
  _ActiveLease({
    required this.owner,
    required this.lease,
    required this.completer,
  });

  final RefreshOwner owner;
  final RefreshLease lease;
  final Completer<RefreshSettlement> completer;

  Future<RefreshSettlement> get settlementFuture => completer.future;
}

class _Pending {
  _Pending(this.owner, this.isOwnerCurrent);

  final RefreshOwner owner;
  final bool Function(RefreshOwner owner) isOwnerCurrent;
  final Completer<RefreshClaim> _claim = Completer<RefreshClaim>();
  Timer? _timer;
  bool timedOut = false;

  Future<RefreshClaim> get claimFuture => _claim.future;

  void armTimeout(Duration waitTimeout, void Function() onTimeout) {
    _timer = Timer(waitTimeout, () {
      timedOut = true;
      onTimeout();
    });
  }

  void _settleClaim(RefreshClaim claim) {
    _timer?.cancel();
    if (!_claim.isCompleted) _claim.complete(claim);
  }

  void grant(RefreshLease lease) => _settleClaim(OwnLease(lease));

  void join(Future<RefreshSettlement> settlement) =>
      _settleClaim(JoinedOperation(owner, settlement));

  void deny(RefreshDenial denial) =>
      _settleClaim(RefreshDenied(denial));
}

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:uuid/uuid.dart';
import 'package:visibility_detector/visibility_detector.dart';

/// Tickets that already produced a QVI (or a final non-retryable rejection).
/// This is a client-side memo only; the backend is the idempotency authority.
final Set<String> _settledPromotionTickets = <String>{};

/// Clears client-side QVI settlement memos on placement refresh. New responses
/// carry new ticket ids, so stale ids are safe to drop.
void resetPromotionViewabilityState() {
  _settledPromotionTickets.clear();
}

/// One reusable viewability tracker for promoted placements (Feed + Commerce).
///
/// It owns BOTH measurements:
///   - analytics impression (first time >= 50% visible), delegated to the card
///   - QVI evidence (>= 50% continuously for >= 1 second)
///
/// The 1-second timer is NOT evidence by itself. The tracker observes every
/// visibility callback during the interval and resets on any sub-threshold
/// callback, route change, app background, or dispose.
class PromotionViewabilityTracker extends ConsumerStatefulWidget {
  const PromotionViewabilityTracker({
    super.key,
    required this.ticketId,
    required this.detectorKey,
    required this.onAnalyticsImpression,
    required this.child,
    this.stopwatchFactory,
  });

  /// Server-issued Delivery Ticket. Empty means the card cannot produce QVI.
  final String ticketId;

  /// Key is kept on the VisibilityDetector so existing layout/tests keep the
  /// canonical `promo_imp_*` identity.
  final Key detectorKey;

  /// Existing analytics acknowledgement (projection only). It is deliberately
  /// separate from QVI and may fire before the 1-second interval completes.
  final VoidCallback onAnalyticsImpression;

  /// Monotonic stopwatch factory. Production uses the default `Stopwatch.new`;
  /// tests inject a controllable monotonic clock.
  final Stopwatch Function()? stopwatchFactory;

  final Widget child;

  @override
  ConsumerState<PromotionViewabilityTracker> createState() =>
      _PromotionViewabilityTrackerState();
}

class _PromotionViewabilityTrackerState
    extends ConsumerState<PromotionViewabilityTracker>
    with WidgetsBindingObserver {
  static const Duration _minimumDwell = Duration(seconds: 1);
  static const double _minimumVisibleFraction = 0.5;

  Stopwatch? _interval;
  Timer? _intervalTimer;
  Timer? _retryTimer;
  double _minVisibleFraction = 0;
  int _sampleCount = 0;
  bool _analyticsSent = false;
  bool _submitted = false;
  bool _submitting = false;
  bool _submitQueued = false;
  bool _appActive = true;
  int _retryAttempt = 0;

  String? _evidenceId;
  double _evidenceMinFraction = 0;
  int _evidenceContinuousMs = 0;
  int _evidenceSampleCount = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_isCurrentRoute) {
      _resetInterval();
    }
  }

  @override
  void didUpdateWidget(covariant PromotionViewabilityTracker oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.ticketId != widget.ticketId) {
      _resetForNewTicket();
    }
  }

  void _resetForNewTicket() {
    _intervalTimer?.cancel();
    _retryTimer?.cancel();
    _interval?.stop();
    _interval = null;
    _intervalTimer = null;
    _retryTimer = null;
    _minVisibleFraction = 0;
    _sampleCount = 0;
    _analyticsSent = false;
    _submitted = false;
    _submitting = false;
    _submitQueued = false;
    _retryAttempt = 0;
    _evidenceId = null;
    _evidenceMinFraction = 0;
    _evidenceContinuousMs = 0;
    _evidenceSampleCount = 0;
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _appActive = state == AppLifecycleState.resumed;
    if (!_appActive) {
      _resetInterval();
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _intervalTimer?.cancel();
    _retryTimer?.cancel();
    _interval?.stop();
    super.dispose();
  }

  bool get _isCurrentRoute => ModalRoute.of(context)?.isCurrent ?? true;

  void _onVisibilityChanged(VisibilityInfo info) {
    if (!mounted) return;

    // Tracking evidence is only valid while this card's route is the active
    // route and the app is in the foreground. A covered/backgrounded card
    // neither acknowledges an impression nor accumulates dwell time.
    if (!_appActive || !_isCurrentRoute) {
      _resetInterval();
      return;
    }

    if (_submitted) return;

    if (info.visibleFraction < _minimumVisibleFraction) {
      _resetInterval();
      return;
    }

    if (!_analyticsSent) {
      _analyticsSent = true;
      widget.onAnalyticsImpression();
    }

    if (_interval == null) {
      _interval = (widget.stopwatchFactory ?? Stopwatch.new)()..start();
      _minVisibleFraction = info.visibleFraction;
      _sampleCount = 1;
      _scheduleIntervalCompletion();
      return;
    }

    // Still visible: observe the interval, but NEVER restart the timer.
    if (info.visibleFraction < _minVisibleFraction) {
      _minVisibleFraction = info.visibleFraction;
    }
    _sampleCount++;
  }

  void _scheduleIntervalCompletion() {
    final elapsed = _interval?.elapsedMilliseconds ?? 0;
    final remaining = _minimumDwell.inMilliseconds - elapsed;
    _intervalTimer?.cancel();
    _intervalTimer = Timer(
      Duration(milliseconds: remaining <= 0 ? 1 : remaining),
      _completeInterval,
    );
  }

  void _completeInterval() {
    if (!mounted || !_appActive || !_isCurrentRoute) {
      _resetInterval();
      return;
    }
    final interval = _interval;
    if (interval == null || _minVisibleFraction < _minimumVisibleFraction) {
      _resetInterval();
      return;
    }
    if (interval.elapsedMilliseconds < _minimumDwell.inMilliseconds) {
      _scheduleIntervalCompletion();
      return;
    }
    if (_sampleCount < 2) {
      // Completion is the terminal observation: the interval opened with a
      // real >=50% visibility callback and no sub-threshold callback, route
      // change, background, or dispose occurred for the whole dwell. Count
      // that terminal check as the second sample. A card that never became
      // visible never opened an interval and can never reach this branch.
      _sampleCount = 2;
    }

    _evidenceMinFraction = _minVisibleFraction;
    _evidenceContinuousMs = interval.elapsedMilliseconds;
    _evidenceSampleCount = _sampleCount;
    _evidenceId ??= const Uuid().v4();

    interval.stop();
    _intervalTimer?.cancel();
    _submitEvidence();
  }

  Future<void> _submitEvidence() async {
    if (!mounted || _submitted) return;
    if (_submitting) {
      // A second completion while the first request is in flight must not be
      // dropped, but it also must not open a parallel submission.
      _submitQueued = true;
      return;
    }
    if (widget.ticketId.isEmpty || _evidenceId == null) return;
    if (_settledPromotionTickets.contains(widget.ticketId)) {
      _submitted = true;
      return;
    }

    _submitting = true;
    final ticketID = widget.ticketId;
    final evidenceID = _evidenceId!;
    try {
      final response = await ref
          .read(apiClientProvider)
          .post(
            '/promotions/qualifications',
            data: {
              'ticket_id': ticketID,
              'evidence_id': evidenceID,
              'min_visible_fraction': _evidenceMinFraction,
              'continuous_ms': _evidenceContinuousMs,
              'sample_count': _evidenceSampleCount,
            },
          );
      if (!mounted || widget.ticketId != ticketID) return;
      final status = response.statusCode ?? 0;
      if (status >= 200 && status < 300) {
        _settledPromotionTickets.add(ticketID);
        _submitted = true;
        return;
      }

      // 4xx (except 401/408/429) is final: the evidence/ticket cannot qualify.
      // Never retry an invalid evidence claim.
      if (status >= 400 &&
          status < 500 &&
          status != 401 &&
          status != 408 &&
          status != 429) {
        _settledPromotionTickets.add(ticketID);
        _submitted = true;
        return;
      }

      _scheduleRetry(ticketID);
    } catch (_) {
      // Network/timeout/5xx: safe to retry the SAME ticket + evidence id.
      if (!mounted || widget.ticketId != ticketID) return;
      _scheduleRetry(ticketID);
    } finally {
      _submitting = false;
      if (_submitQueued) {
        _submitQueued = false;
        if (mounted && !_submitted) {
          _submitEvidence();
        }
      }
    }
  }

  void _scheduleRetry(String ticketID) {
    if (!mounted || widget.ticketId != ticketID || _submitted) return;
    if (_retryAttempt >= 3) {
      _submitted = true;
      return;
    }
    _retryAttempt++;
    final delay = Duration(seconds: _retryAttempt * 2);
    _retryTimer?.cancel();
    _retryTimer = Timer(delay, () {
      if (!mounted ||
          widget.ticketId != ticketID ||
          !_appActive ||
          !_isCurrentRoute ||
          _submitted) {
        return;
      }
      _submitEvidence();
    });
  }

  void _resetInterval() {
    _intervalTimer?.cancel();
    _interval?.stop();
    _interval = null;
    _intervalTimer = null;
    _minVisibleFraction = 0;
    _sampleCount = 0;
  }

  @override
  Widget build(BuildContext context) {
    return VisibilityDetector(
      key: widget.detectorKey,
      onVisibilityChanged: _onVisibilityChanged,
      child: widget.child,
    );
  }
}

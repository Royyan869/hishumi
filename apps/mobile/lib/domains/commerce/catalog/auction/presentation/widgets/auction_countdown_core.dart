/// Canonical auction countdown core.
///
/// One duration rule, one display format, one ticker, one zero rule:
/// - Display format is always `DD:HH:MM:SS` (four padded segments).
/// - Remaining time is recomputed from `target.difference(now)` on every tick,
///   never a decremented counter, so delayed ticks self-correct.
/// - At zero the value clamps to `00:00:00:00`, the label becomes the
///   configured zero label (the catalog's localized "ended" label when the
///   caller does not supply one), the ticker stops, and
///   [AuctionCountdown.onReachedZero] fires at most once per countdown cycle.
/// - Time is presentation only. Auction status and bid validity remain backend
///   authority; reaching zero never mutates business state.
///
/// The widget owns no layout: [AuctionCountdown.builder] receives the canonical
/// snapshot so every surface renders the same facts without re-deriving them.
library;

import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';

/// Canonical urgency buckets for auction countdowns.
enum AuctionCountdownUrgency { normal, warning, critical }

/// Formats a remaining duration as `DD:HH:MM:SS`.
///
/// Days are the total elapsed days (`padLeft(2)` is a minimum, so runs longer
/// than 99 days keep growing). Hours are the remainder inside a day (00-23);
/// minutes and seconds are 00-59. Zero and negative durations clamp to
/// `00:00:00:00`.
String formatAuctionCountdown(Duration remaining) {
  final safe = remaining.isNegative ? Duration.zero : remaining;
  final days = safe.inDays;
  final hours = safe.inHours.remainder(24);
  final minutes = safe.inMinutes.remainder(60);
  final seconds = safe.inSeconds.remainder(60);
  return '${_twoDigits(days)}:${_twoDigits(hours)}:'
      '${_twoDigits(minutes)}:${_twoDigits(seconds)}';
}

String _twoDigits(int value) => value.toString().padLeft(2, '0');

/// Canonical urgency thresholds (Owner decision):
/// `< 1 hour` critical, `< 6 hours` warning, otherwise normal.
///
/// Zero and negative durations are critical; the terminal fact itself is
/// carried separately by [AuctionCountdownSnapshot.hasEnded].
AuctionCountdownUrgency auctionCountdownUrgency(Duration remaining) {
  if (remaining < const Duration(hours: 1)) {
    return AuctionCountdownUrgency.critical;
  }
  if (remaining < const Duration(hours: 6)) {
    return AuctionCountdownUrgency.warning;
  }
  return AuctionCountdownUrgency.normal;
}

/// Canonical facts produced by [AuctionCountdown] for one build.
@immutable
class AuctionCountdownSnapshot {
  const AuctionCountdownSnapshot({
    required this.remaining,
    required this.time,
    required this.label,
    required this.hasEnded,
    required this.urgency,
  });

  /// Clamped remaining duration. Never negative.
  final Duration remaining;

  /// Canonical `DD:HH:MM:SS` text.
  final String time;

  /// Context label while running; the configured zero label once [hasEnded]
  /// is true (default `Berakhir`).
  final String label;

  /// True when the target has been reached. Presentation only — it is not an
  /// auction status and must never gate business actions.
  final bool hasEnded;

  /// Urgency bucket derived from the clamped remaining duration.
  final AuctionCountdownUrgency urgency;
}

/// Builds the surface-specific presentation from the canonical snapshot.
typedef AuctionCountdownBuilder =
    Widget Function(BuildContext context, AuctionCountdownSnapshot snapshot);

/// The single auction countdown ticker.
///
/// Ticks every second, recomputing the remaining duration from the injected
/// clock. Cancels its timer on dispose and once the target is reached.
class AuctionCountdown extends StatefulWidget {
  const AuctionCountdown({
    super.key,
    required this.target,
    required this.label,
    this.endedLabel,
    required this.builder,
    this.onReachedZero,
    this.now,
  });

  /// Absolute deadline (auction `end_at`, `start_at` for scheduled runs, or
  /// the settlement deadline). Backend timestamps are absolute instants.
  final DateTime target;

  /// Context label while the countdown runs (e.g. `Berakhir dalam`).
  final String label;

  /// Label shown once the target is reached. When omitted, the canonical
  /// localized "ended" label is resolved at build time; a start-time countdown
  /// passes its own label (`Dimulai`).
  final String? endedLabel;

  /// Renders the canonical snapshot.
  final AuctionCountdownBuilder builder;

  /// Fired at most once per countdown cycle when the target is reached.
  ///
  /// This is a presentation refresh trigger only: consumers use it to re-fetch
  /// authoritative status. It never mutates auction state by itself.
  final VoidCallback? onReachedZero;

  /// Injectable clock for deterministic tests. Defaults to [DateTime.now] and
  /// should stay stable across rebuilds.
  final DateTime Function()? now;

  @override
  State<AuctionCountdown> createState() => _AuctionCountdownState();
}

class _AuctionCountdownState extends State<AuctionCountdown> {
  Timer? _timer;
  bool _reachedZero = false;

  DateTime get _now => (widget.now ?? DateTime.now)();

  @override
  void initState() {
    super.initState();
    _synchronize();
  }

  @override
  void didUpdateWidget(AuctionCountdown oldWidget) {
    super.didUpdateWidget(oldWidget);
    // A new target is a new countdown cycle (e.g. an anti-snipe extension
    // after the first deadline already elapsed). Reset the one-shot guard and
    // re-evaluate; a still-elapsed target fires the callback once more.
    if (oldWidget.target != widget.target) {
      _reachedZero = false;
      _timer?.cancel();
      _timer = null;
      _synchronize();
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    _timer = null;
    super.dispose();
  }

  void _synchronize() {
    if (widget.target.difference(_now) <= Duration.zero) {
      _stopAtZero();
      return;
    }
    _timer ??= Timer.periodic(const Duration(seconds: 1), (_) => _tick());
  }

  void _tick() {
    if (!mounted) return;
    if (widget.target.difference(_now) <= Duration.zero) {
      _stopAtZero();
      setState(() {});
      return;
    }
    setState(() {});
  }

  void _stopAtZero() {
    _timer?.cancel();
    _timer = null;
    if (_reachedZero) return;
    _reachedZero = true;
    final callback = widget.onReachedZero;
    if (callback == null) return;
    // Deferred so a countdown that starts already elapsed never triggers a
    // parent setState during initState/build.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) callback();
    });
  }

  @override
  Widget build(BuildContext context) {
    final rawRemaining = widget.target.difference(_now);
    final hasEnded = rawRemaining <= Duration.zero;
    final remaining = hasEnded ? Duration.zero : rawRemaining;
    return widget.builder(
      context,
      AuctionCountdownSnapshot(
        remaining: remaining,
        time: formatAuctionCountdown(remaining),
        label: hasEnded
            ? (widget.endedLabel ?? context.l10n.auctionStatusEnded)
            : widget.label,
        hasEnded: hasEnded,
        urgency: auctionCountdownUrgency(remaining),
      ),
    );
  }
}

import 'package:flutter/material.dart';

import 'package:hishumi/core/src/theme/app_theme.dart';

/// THE count badge renderer — one authority for every numeric count badge.
///
/// LAYOUT lives here (extent, horizontal growth, full-round shape, digit style);
/// the COUNT belongs to the caller's domain seam (chat unread, notification
/// unread, saved items, bid count, …). Before this widget the same Stack and
/// the same box were copy-pasted across app bars, list rows and drawers — the
/// definition of two spellings of one design drifting into two truths.
///
/// SHAPE CONTRACT (owner decision 2026-10-17, completed 2026-11-03, tightened
/// 2026-11-03):
/// - the box is one fixed extent tall ([extent]) with NO vertical padding, so
///   height never depends on the text line box, text scale or a parent's
///   height;
/// - a single-digit count is exactly square and renders a CIRCLE;
/// - a multi-digit count (including `99+`) grows horizontally with an explicit
///   width floor and SHRINK-WRAPS its label, so it is a PILL sized by the
///   character count — never by the font's glyph advance or a parent's width;
/// - the label is centered on both axes for every count length;
/// - [plusThreshold] is the only `99+` decision in the app.
///
/// Digit style: the SIZE is the enshrined role `labelMicro`; the semibold
/// weight, the tight 1.1 line height and the colour role stay the renderer's
/// own decisions (a role is the size, not the voice).
///
/// COLOUR is the caller's semantic decision: [backgroundColor] and
/// [foregroundColor] exist so a consumer can keep an intentional tone (for
/// example `primary` on a chat row, `error` on an app-bar counter). They are
/// the only visual seam; shape, padding, height, line-height, alignment and
/// the count threshold are not configurable.
class CountBadge extends StatelessWidget {
  const CountBadge({
    super.key,
    required this.count,
    this.backgroundColor,
    this.foregroundColor,
    this.border,
  });

  /// The count beyond which the label turns into `99+`. A SEMANTIC threshold,
  /// not geometry — it is defined here once and nowhere else.
  static const int plusThreshold = 99;

  /// The one badge extent: 18 px, a 25% reduction from the 24 px micro slot
  /// this used to borrow. The count badge owns its own component geometry —
  /// [AppPostSize.badge] stays the numbered step-badge slot, so shrinking the
  /// counter cannot drag unrelated layouts down with it.
  static const double extent = 18;

  /// Horizontal breathing room of a multi-digit pill: half the old `p8`. The
  /// pill stays compact while no glyph touches the rounded edge.
  static const double _pillPadding = AppMetrics.p4;

  /// Current count. Zero or negative renders nothing.
  final int count;

  /// Semantic fill. Defaults to the app's status-error tone.
  final Color? backgroundColor;

  /// Semantic ink. Defaults to the colour scheme's on-error ink.
  final Color? foregroundColor;

  /// Optional decorative border (for a badge sitting on a busy surface). It
  /// paints inside the box and therefore cannot change the geometry.
  final BoxBorder? border;

  @override
  Widget build(BuildContext context) {
    if (count <= 0) {
      return const SizedBox.shrink();
    }

    final colorScheme = Theme.of(context).colorScheme;
    final isSingleDigit = count < 10;
    final label = count > plusThreshold ? '99+' : count.toString();

    // NO `alignment:` here: a Container with an alignment expands to its
    // parent's bounded max width, which would stretch a pill across the row.
    // The FittedBox centres the label on both axes AND lets the box shrink-wrap
    // the label, so width follows the character count, never the parent.
    return Container(
      constraints: isSingleDigit
          ? const BoxConstraints.tightFor(width: extent, height: extent)
          : const BoxConstraints(
              minWidth: extent + _pillPadding,
              minHeight: extent,
              maxHeight: extent,
            ),
      padding: isSingleDigit
          ? EdgeInsets.zero
          : const EdgeInsets.symmetric(horizontal: _pillPadding),
      decoration: BoxDecoration(
        color: backgroundColor ?? context.statusColors.error,
        borderRadius: const BorderRadius.all(Radius.circular(AppShape.pill)),
        border: border,
      ),
      child: FittedBox(
        fit: BoxFit.scaleDown,
        child: Text(
          label,
          maxLines: 1,
          softWrap: false,
          style: context.typeRoles.labelMicro.copyWith(
            color: foregroundColor ?? colorScheme.onError,
            fontWeight: FontWeight.w600,
            height: 1.1,
          ),
        ),
      ),
    );
  }
}

/// Composition helper: places [CountBadge] on the top-right corner of [child].
///
/// The overlay owns the POSITION, never the geometry. Both this overlay and
/// every inline consumer render the same [CountBadge] box.
class CountBadgeOverlay extends StatelessWidget {
  const CountBadgeOverlay({
    super.key,
    required this.count,
    required this.child,
    this.backgroundColor,
    this.foregroundColor,
    this.border,
  });

  /// Current count. Zero or negative renders the plain child, no badge.
  final int count;

  /// The icon/label the badge sits on.
  final Widget child;

  final Color? backgroundColor;
  final Color? foregroundColor;
  final BoxBorder? border;

  @override
  Widget build(BuildContext context) {
    if (count <= 0) {
      return child;
    }

    return Stack(
      clipBehavior: Clip.none,
      children: [
        child,
        Positioned(
          right: -6,
          top: -6,
          child: CountBadge(
            count: count,
            backgroundColor: backgroundColor,
            foregroundColor: foregroundColor,
            border: border,
          ),
        ),
      ],
    );
  }
}

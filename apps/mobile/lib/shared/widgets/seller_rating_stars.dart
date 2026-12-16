import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// CANONICAL five-star rating display — always exactly five star slots, gold
/// fill driven by the backend's average rating with TRUE partial fill (e.g.
/// 4.8 fills the fifth star to 80%, never rounded to a full or half star).
///
/// Pure presentation: the average comes from the canonical rating authority
/// (`order_ratings` via `getUserRatingSummaryProvider`); this widget never
/// recomputes or fabricates a rating. Unfilled portions use the neutral
/// design-system outline colour. Consumers pair it with the numeric line
/// (`4.8 (125)`) and own the loading/error gating.
class SellerRatingStars extends StatelessWidget {
  /// Backend average rating (1–5). 0 renders five grey stars.
  final double average;

  /// Per-star icon size.
  final double size;

  const SellerRatingStars({
    super.key,
    required this.average,
    this.size = AppIconSize.inlineGlyph,
  });

  /// Fill fraction per star slot (index 0..4): how much of slot [i] is gold.
  /// Exposed for structure tests; the widget renders from the same values.
  static List<double> starFractions(double average) =>
      List.generate(5, (i) => (average - i).clamp(0.0, 1.0));

  @override
  Widget build(BuildContext context) {
    final fractions = starFractions(average);
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        for (var i = 0; i < fractions.length; i++)
          KeyedSubtree(
            key: ValueKey('seller-rating-star-$i'),
            child: _star(context, fractions[i]),
          ),
      ],
    );
  }

  Widget _star(BuildContext context, double fraction) {
    final scheme = Theme.of(context).colorScheme;
    final gold = Icon(Icons.star, size: size, color: AppColors.koiGold);
    final empty = Icon(Icons.star, size: size, color: scheme.outline);

    if (fraction <= 0) return empty;
    if (fraction >= 1) return gold;

    // Partial fill: neutral star underneath, gold star clipped to the fill
    // fraction on top.
    return Stack(
      children: [
        empty,
        ClipRect(
          child: Align(
            alignment: Alignment.centerLeft,
            widthFactor: fraction,
            child: gold,
          ),
        ),
      ],
    );
  }
}

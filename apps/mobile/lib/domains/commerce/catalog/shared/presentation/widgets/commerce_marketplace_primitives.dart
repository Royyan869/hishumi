import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_marketplace_metrics.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/domain/media_status.dart';
import 'package:hishumi/shared/widgets/media_tile.dart';
import 'package:hishumi/shared/widgets/empty_state.dart';
import 'package:hishumi/shared/widgets/loading_indicator.dart';
import 'package:hishumi/shared/widgets/page_error_state.dart';

/// CANONICAL public commerce grid: every marketplace surface renders through
/// this widget with the shared empty/error vocabulary.
///
/// ROWS ARE NATURAL HEIGHT (owner decision 2026-11-05): each row is a plain
/// two-or-more column `Row`, so a card hugs its own content at every text
/// scale. A fixed cell aspect ratio was removed because it forced a blank band
/// inside the card under the price.
///
/// COLUMNS ARE RESPONSIVE: the count is derived from the available width
/// ([CommerceMarketplaceMetrics.columnsForWidth]) — 2 on phones, 3 on tablets,
/// 4–6 on desktop/wide screens — and content is capped/centered beyond
/// [CommerceMarketplaceMetrics.maxContentWidth].
///
/// INSET AUTHORITY (SAFE-AREA-02/03): this grid owns only content/layout
/// spacing — the token [CommerceMarketplaceMetrics.gridBottomPadding] under
/// the last row. The bottom SYSTEM inset belongs to the parent screen
/// boundary (a `Scaffold.bottomNavigationBar` or a body-level `SafeArea`),
/// never to the grid; the grid therefore reads no inset out of the ambient
/// window metrics at all. Mounting it in a bar-less, SafeArea-less body is a
/// caller bug, not a fallback this widget silently compensates for.
class CommerceMarketplaceGrid extends StatelessWidget {
  final int itemCount;
  final IndexedWidgetBuilder itemBuilder;
  final EdgeInsets padding;
  final double crossAxisSpacing;
  final double mainAxisSpacing;
  final bool isLoading;
  final Object? error;
  final StackTrace? errorStackTrace;
  final WidgetBuilder loadingBuilder;
  final WidgetBuilder emptyBuilder;
  final Widget Function(
    BuildContext context,
    Object error,
    StackTrace? stackTrace,
  )
  errorBuilder;
  final Key Function(int index)? itemKeyBuilder;

  const CommerceMarketplaceGrid({
    super.key,
    required this.itemCount,
    required this.itemBuilder,
    this.padding = const EdgeInsets.fromLTRB(
      CommerceMarketplaceMetrics.gridEdgePadding,
      CommerceMarketplaceMetrics.gridEdgePadding,
      CommerceMarketplaceMetrics.gridEdgePadding,
      CommerceMarketplaceMetrics.gridBottomPadding,
    ),
    this.crossAxisSpacing = CommerceMarketplaceMetrics.gridGap,
    this.mainAxisSpacing = CommerceMarketplaceMetrics.gridGap,
    this.isLoading = false,
    this.error,
    this.errorStackTrace,
    this.loadingBuilder = _defaultLoadingBuilder,
    this.emptyBuilder = _defaultEmptyBuilder,
    this.errorBuilder = _defaultErrorBuilder,
    this.itemKeyBuilder,
  });

  @override
  Widget build(BuildContext context) {
    if (isLoading && itemCount == 0) {
      return SliverFillRemaining(
        hasScrollBody: false,
        child: loadingBuilder(context),
      );
    }

    if (error != null && itemCount == 0) {
      return SliverFillRemaining(
        hasScrollBody: false,
        child: errorBuilder(context, error!, errorStackTrace),
      );
    }

    if (itemCount == 0) {
      return SliverFillRemaining(
        hasScrollBody: false,
        child: emptyBuilder(context),
      );
    }

    if (itemCount <= 0) return const SliverToBoxAdapter();
    return SliverLayoutBuilder(
      builder: (context, constraints) {
        final available = constraints.crossAxisExtent;
        final columns = CommerceMarketplaceMetrics.columnsForWidth(available);
        final horizontalBase = padding.left + padding.right;
        final maxInnerWidth = math.max(
          0.0,
          CommerceMarketplaceMetrics.maxContentWidth - horizontalBase,
        );
        final innerWidth = math.min(
          math.max(0.0, available - horizontalBase),
          maxInnerWidth,
        );
        final sideInset = math.max(
          0.0,
          (available - horizontalBase - innerWidth) / 2,
        );
        final resolvedPadding = EdgeInsets.fromLTRB(
          padding.left + sideInset,
          padding.top,
          padding.right + sideInset,
          padding.bottom,
        );

        final rows = (itemCount + columns - 1) ~/ columns;
        return SliverPadding(
          padding: resolvedPadding,
          sliver: SliverList(
            delegate: SliverChildBuilderDelegate((context, row) {
              final start = row * columns;
              final isLastRow = row == rows - 1;
              return Padding(
                padding: EdgeInsets.only(
                  bottom: isLastRow ? AppMetrics.p0 : mainAxisSpacing,
                ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    for (var column = 0; column < columns; column++) ...[
                      if (column > 0) SizedBox(width: crossAxisSpacing),
                      Expanded(
                        child: start + column < itemCount
                            ? _buildItem(context, start + column)
                            : const SizedBox.shrink(),
                      ),
                    ],
                  ],
                ),
              );
            }, childCount: rows),
          ),
        );
      },
    );
  }

  Widget _buildItem(BuildContext context, int index) {
    final child = itemBuilder(context, index);
    final key = itemKeyBuilder?.call(index);
    return key == null ? child : KeyedSubtree(key: key, child: child);
  }

  /// CANONICAL first-load loading fallback: the shared [LoadingIndicator].
  /// Only rendered when there are no items yet (see [build]); refresh keeps
  /// existing items visible and never swaps to this state.
  static Widget _defaultLoadingBuilder(BuildContext context) {
    return const Center(child: LoadingIndicator());
  }

  /// CANONICAL collection-empty fallback: the shared [EmptyState] with
  /// localized copy. A surface that owns domain wording supplies its own
  /// emptyBuilder.
  static Widget _defaultEmptyBuilder(BuildContext context) {
    final l10n = context.l10n;
    return EmptyState(
      title: l10n.emptyCollectionTitle,
      subtitle: l10n.emptyCollectionMessage,
    );
  }

  /// CANONICAL page-level load error fallback (PageErrorState): safe
  /// localized copy only — the raw [error] object never reaches the screen.
  /// A caller that owns a retry signal supplies its own errorBuilder.
  static Widget _defaultErrorBuilder(
    BuildContext context,
    Object error,
    StackTrace? stackTrace,
  ) {
    return const PageErrorState();
  }
}

/// CANONICAL card frame for every public commerce grid (owner-locked).
///
/// Structure: media (4:5, contain — chips such as video, auction countdown or
/// `Dipromosikan` are OVERLAYS on the media) → title (one line) → value (one
/// line). Geometry comes from [CommerceMarketplaceMetrics], never literals.
///
/// For Sale, Auction and the promotion grid that reuses both must render an
/// IDENTICAL frame; a channel only fills slot data.
///
/// `media` is nullable so a card can legitimately carry NO media section
/// (a source object that genuinely has no media, e.g. a text-only Post
/// share). Commerce cards always pass media; only the resource projection
/// card omits it, and only for the media-optional Post type.
class CommerceMarketplaceCardShell extends StatelessWidget {
  final Widget? media;
  final String title;
  final Widget value;
  final Widget? metadata;

  /// Optional action row rendered under [metadata], inside the card frame.
  /// Reserved for navigation CTAs (the owning domain keeps transaction
  /// authority; the card itself carries no business logic).
  final Widget? footer;
  final List<Widget> badges;
  final VoidCallback? onTap;
  final EdgeInsetsGeometry padding;
  final EdgeInsetsGeometry contentPadding;
  final BorderRadiusGeometry borderRadius;
  final bool compact;
  final int titleMaxLines;
  final String? semanticLabel;

  const CommerceMarketplaceCardShell({
    super.key,
    required this.media,
    required this.title,
    required this.value,
    this.metadata,
    this.footer,
    this.badges = const [],
    this.onTap,
    this.padding = EdgeInsets.zero,
    this.contentPadding = const EdgeInsets.all(
      CommerceMarketplaceMetrics.contentPadding,
    ),
    this.borderRadius = const BorderRadius.all(
      Radius.circular(CommerceMarketplaceMetrics.cardRadius),
    ),
    this.compact = false,
    this.titleMaxLines = CommerceMarketplaceMetrics.titleMaxLines,
    this.semanticLabel,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final resolvedPadding = contentPadding;
    final titleStyle =
        (compact ? theme.textTheme.titleSmall : theme.textTheme.titleMedium)
            ?.copyWith(
              color: scheme.onSurface,
              fontWeight: FontWeight.w700,
              height: 1.15,
            );

    return Semantics(
      container: true,
      button: onTap != null,
      label: semanticLabel ?? title,
      child: Padding(
        padding: padding,
        child: Material(
          color: scheme.surface,
          shape: RoundedRectangleBorder(
            borderRadius: borderRadius,
            side: BorderSide(color: scheme.outlineVariant),
          ),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: onTap,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                media ?? const SizedBox.shrink(),
                Padding(
                  padding: resolvedPadding,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (badges.isNotEmpty) ...[
                        Wrap(
                          spacing: CommerceMarketplaceMetrics.contentGap,
                          runSpacing: CommerceMarketplaceMetrics.contentGap,
                          children: badges,
                        ),
                        const SizedBox(
                          height: CommerceMarketplaceMetrics.contentGap,
                        ),
                      ],
                      Text(
                        title,
                        style: titleStyle,
                        maxLines: titleMaxLines,
                        overflow: TextOverflow.ellipsis,
                      ),
                      const SizedBox(
                        height: CommerceMarketplaceMetrics.contentGap,
                      ),
                      value,
                      if (metadata != null) ...[
                        const SizedBox(
                          height: CommerceMarketplaceMetrics.contentGap,
                        ),
                        metadata!,
                      ],
                      if (footer != null) ...[
                        const SizedBox(
                          height: CommerceMarketplaceMetrics.contentGap,
                        ),
                        footer!,
                      ],
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class CommerceMarketplaceCardMedia extends StatelessWidget {
  final String? imageUrl;
  final Widget fallback;

  /// Visual shown when a NON-EMPTY url fails to load. Defaults to [fallback]
  /// so existing callers keep the single-fallback behaviour; callers that
  /// must distinguish "no media" from "failed to load" (the resource
  /// projection card) pass a distinct failed-state widget. An empty/missing
  /// url always renders [fallback] and never reaches the image decoder.
  final Widget? errorWidget;
  final double aspectRatio;
  final BoxFit fit;
  final Alignment alignment;
  final BorderRadius? borderRadius;
  final MediaType? mediaType;
  final MediaProcessingStatus status;
  final String? videoBadgeLabel;

  /// Chip rendered ON the media (bottom-left), e.g. the auction countdown or
  /// the `Dipromosikan` disclosure. Overlay chips live here — never in a row
  /// under the media — so every channel keeps the same card rhythm.
  final Widget? overlay;

  /// Chip rendered at the media's bottom-RIGHT (negotiable `Nego`, auction
  /// countdown). Channels fill this slot instead of building their own
  /// Stack/Positioned overlay, so the media primitive stays the ONE overlay
  /// authority.
  final Widget? endOverlay;

  const CommerceMarketplaceCardMedia({
    super.key,
    required this.imageUrl,
    required this.fallback,
    this.errorWidget,
    this.aspectRatio = CommerceMarketplaceMetrics.mediaAspectRatio,
    this.fit = BoxFit.contain,
    this.alignment = Alignment.center,
    this.borderRadius,
    this.mediaType,
    this.status = MediaProcessingStatus.ready,
    this.videoBadgeLabel,
    this.overlay,
    this.endOverlay,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final trimmed = imageUrl?.trim() ?? '';
    final isVideo = mediaType == MediaType.video;

    // `fit: contain` (token-locked) keeps portrait AND landscape koi photos
    // fully visible; the tinted mat absorbs the letterbox bars so the 4:5
    // frame stays uniform across cards. Backend CloudFront URL is used as-is.
    final media = ColoredBox(
      color: scheme.surfaceContainerHighest,
      child: Stack(
        fit: StackFit.expand,
        children: [
          if (trimmed.isEmpty && !isVideo)
            fallback
          else
            MediaTile(
              key: ValueKey('marketplace-media:$trimmed'),
              url: trimmed,
              kind: isVideo ? MediaKind.video : MediaKind.image,
              thumbnailUrl: trimmed.isEmpty ? null : trimmed,
              status: status,
              fit: fit,
              errorWidget: errorWidget ?? fallback,
            ),
          if (isVideo)
            Positioned(
              top: 8,
              right: 8,
              child: CommerceMarketplaceCardBadge(
                label: videoBadgeLabel ?? context.l10n.mediaTypeVideo,
                icon: Icons.videocam_outlined,
                compact: true,
              ),
            ),
          if (overlay != null) Positioned(left: 8, bottom: 8, child: overlay!),
          if (endOverlay != null)
            Positioned(right: 8, bottom: 8, child: endOverlay!),
        ],
      ),
    );

    final clipped = borderRadius == null
        ? media
        : ClipRRect(borderRadius: borderRadius!, child: media);

    return AspectRatio(aspectRatio: aspectRatio, child: clipped);
  }
}

/// Product identity line shared by every marketplace product card:
/// `variety · size` in ONE horizontal row.
///
/// Variety owns the flexible width and ellipsizes; size keeps its intrinsic
/// width on the right and never truncates because the variety is long. Absent
/// variety renders nothing (never a synthetic label), and a null/non-positive
/// size is omitted rather than fabricated.
class CommerceMarketplaceCardProductIdentity extends StatelessWidget {
  final String? variety;
  final double? sizeCm;

  const CommerceMarketplaceCardProductIdentity({
    super.key,
    required this.variety,
    required this.sizeCm,
  });

  @override
  Widget build(BuildContext context) {
    final resolvedVariety = (variety ?? '').trim();
    if (resolvedVariety.isEmpty) return const SizedBox.shrink();

    final resolvedSize = (sizeCm != null && sizeCm! > 0)
        ? '${sizeCm!.toStringAsFixed(sizeCm! % 1 == 0 ? 0 : 1)} cm'
        : null;
    final style = Theme.of(context).textTheme.bodySmall?.copyWith(
      color: Theme.of(context).colorScheme.onSurfaceVariant,
      height: 1.1,
    );

    if (resolvedSize == null) {
      return Text(
        resolvedVariety,
        style: style,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
      );
    }

    return Row(
      children: [
        Expanded(
          child: Text(
            resolvedVariety,
            style: style,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          ),
        ),
        const SizedBox(width: 4),
        // Size keeps its intrinsic width: long variety shrinks first and can
        // never push this value out of the card or onto a second line.
        Text(resolvedSize, style: style, maxLines: 1, softWrap: false),
      ],
    );
  }
}

class CommerceMarketplaceCardValue extends StatelessWidget {
  final String value;
  final String? caption;

  /// Optional Product identity line rendered above the price (variety · size).
  /// Null means the product has no identity line to show.
  final Widget? identity;

  /// Optional compact widget on the value line (auction gavel + bid count).
  /// The value text keeps the flexible width; this keeps the card's text
  /// rhythm identical to the channels that have no trailing widget.
  final Widget? trailing;
  final TextAlign textAlign;
  final bool compact;
  final Color? valueColor;
  final Color? captionColor;

  const CommerceMarketplaceCardValue({
    super.key,
    required this.value,
    this.caption,
    this.identity,
    this.trailing,
    this.textAlign = TextAlign.start,
    this.compact = false,
    this.valueColor,
    this.captionColor,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final valueStyle =
        (compact ? theme.textTheme.titleSmall : theme.textTheme.titleMedium)
            ?.copyWith(
              color: valueColor ?? scheme.primary,
              fontWeight: FontWeight.w700,
              height: 1.1,
            );
    final captionStyle = theme.textTheme.bodySmall?.copyWith(
      color: captionColor ?? scheme.onSurfaceVariant,
      height: 1.1,
    );

    return Column(
      crossAxisAlignment: textAlign == TextAlign.end
          ? CrossAxisAlignment.end
          : CrossAxisAlignment.start,
      children: [
        if (identity != null) ...[
          identity!,
          const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
        ],
        if (caption != null) ...[
          Text(
            caption!,
            style: captionStyle,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: textAlign,
          ),
          const SizedBox(height: CommerceMarketplaceMetrics.contentGap),
        ],
        if (trailing == null)
          _valueText(value, valueStyle)
        else
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(child: _valueText(value, valueStyle)),
              const SizedBox(width: 6),
              // The trailing affordance may never grow the value line: it is
              // scaled into the SAME line box the value text occupies, so a
              // channel with a trailing widget keeps identical card geometry.
              SizedBox(
                height: _valueLineExtent(context, valueStyle),
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  alignment: Alignment.centerLeft,
                  child: trailing!,
                ),
              ),
            ],
          ),
      ],
    );
  }

  /// The ACTUAL laid-out height of the value line.
  ///
  /// Measured with the same `TextStyle`/`TextScaler` the value `Text` uses, so
  /// the trailing widget cannot make one channel's card a fraction taller than
  /// the other (arithmetic `fontSize * height` does not match the paragraph's
  /// laid-out height).
  double _valueLineExtent(BuildContext context, TextStyle? style) {
    final painter = TextPainter(
      text: TextSpan(text: '0', style: style),
      textDirection: TextDirection.ltr,
      textScaler: MediaQuery.textScalerOf(context),
    )..layout();
    final extent = painter.height;
    painter.dispose();
    return extent;
  }

  Widget _valueText(String value, TextStyle? style) {
    return Text(
      value,
      style: style,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      textAlign: textAlign,
    );
  }
}

class CommerceMarketplaceCardBadge extends StatelessWidget {
  final String label;
  final IconData? icon;
  final Color? backgroundColor;
  final Color? foregroundColor;
  final EdgeInsetsGeometry padding;
  final bool compact;

  const CommerceMarketplaceCardBadge({
    super.key,
    required this.label,
    this.icon,
    this.backgroundColor,
    this.foregroundColor,
    this.padding = const EdgeInsets.symmetric(
      horizontal: AppMetrics.p8,
      vertical: AppMetrics.p4,
    ),
    this.compact = false,
  });

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    final bg = backgroundColor ?? scheme.surfaceContainerHighest;
    final fg = foregroundColor ?? scheme.onSurfaceVariant;

    return Container(
      padding: compact
          ? const EdgeInsets.symmetric(
              horizontal: AppMetrics.p8,
              vertical: AppMetrics.p4,
            )
          : padding,
      decoration: BoxDecoration(
        color: bg,
        borderRadius: BorderRadius.circular(AppShape.pill),
        border: Border.all(color: scheme.outlineVariant),
      ),
      child: icon == null
          ? Text(
              label,
              style:
                  (compact
                          ? theme.textTheme.labelSmall
                          : theme.textTheme.labelMedium)
                      ?.copyWith(color: fg, fontWeight: FontWeight.w600),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              softWrap: false,
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  icon,
                  size: compact
                      ? AppIconSize.inlineGlyph
                      : AppIconSize.inlineGlyph,
                  color: fg,
                ),
                const SizedBox(width: 4),
                Flexible(
                  child: Text(
                    label,
                    style:
                        (compact
                                ? theme.textTheme.labelSmall
                                : theme.textTheme.labelMedium)
                            ?.copyWith(color: fg, fontWeight: FontWeight.w600),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    softWrap: false,
                  ),
                ),
              ],
            ),
    );
  }
}

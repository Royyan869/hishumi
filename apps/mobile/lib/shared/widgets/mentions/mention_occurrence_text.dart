import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/utils/mention_occurrence_segmenter.dart';

/// One canonical Mention renderer used by Post caption and Comment body.
///
/// - Mention text is the exact substring from the original caption.
/// - Offsets are Unicode code points converted safely to UTF-16 indices.
/// - Active mentions navigate with the stored `user_id` only.
/// - Unavailable / removed / unknown-lifecycle mentions are muted and
///   non-clickable but remain visible.
/// - Repeated occurrences remain independent.
class MentionOccurrenceText extends ConsumerWidget {
  const MentionOccurrenceText({
    super.key,
    required this.text,
    required this.mentions,
    this.style,
    this.mentionStyle,
    this.mutedMentionStyle,
    this.maxLines,
    this.overflow,
    this.textAlign,
  });

  final String text;
  final List<MentionOccurrence> mentions;
  final TextStyle? style;
  final TextStyle? mentionStyle;
  final TextStyle? mutedMentionStyle;
  final int? maxLines;
  final TextOverflow? overflow;
  final TextAlign? textAlign;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final baseStyle = style ?? DefaultTextStyle.of(context).style;
    final activeStyle =
        mentionStyle ??
        baseStyle.copyWith(
          color: scheme.secondary,
          fontWeight: FontWeight.w600,
        );
    final inactiveStyle =
        mutedMentionStyle ??
        baseStyle.copyWith(
          color: scheme.onSurfaceVariant,
          fontWeight: FontWeight.w600,
        );

    final segments = MentionTextSegmenter.build(text, mentions);
    if (segments.isEmpty) {
      return Text.rich(
        TextSpan(text: text, style: baseStyle),
        maxLines: maxLines,
        overflow: overflow ?? TextOverflow.clip,
        textAlign: textAlign ?? TextAlign.start,
      );
    }

    return Text.rich(
      TextSpan(
        style: baseStyle,
        children: [
          for (final segment in segments)
            if (!segment.isMention)
              TextSpan(text: segment.text)
            else
              _mentionSpan(context, ref, segment, activeStyle, inactiveStyle),
        ],
      ),
      maxLines: maxLines,
      overflow: overflow ?? TextOverflow.clip,
      textAlign: textAlign ?? TextAlign.start,
    );
  }

  TextSpan _mentionSpan(
    BuildContext context,
    WidgetRef ref,
    MentionTextSegment segment,
    TextStyle activeStyle,
    TextStyle inactiveStyle,
  ) {
    final userId = segment.userId;
    final isActive =
        segment.lifecycle == 'active' && userId != null && userId.isNotEmpty;

    if (!isActive) {
      return TextSpan(text: segment.text, style: inactiveStyle);
    }

    return TextSpan(
      text: segment.text,
      style: activeStyle,
      recognizer: TapGestureRecognizer()
        ..onTap = () {
          ref.read(navigationHandlerProvider).navigateToUserProfile(userId);
        },
    );
  }
}

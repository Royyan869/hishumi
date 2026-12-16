import 'package:hishumi/shared/entities/mention_occurrence.dart';

/// One display segment of a Post caption.
///
/// Mention segments carry the stored [userId] identity and raw backend
/// [lifecycle]. Plain segments carry only [text].
class MentionTextSegment {
  const MentionTextSegment.plain(this.text)
    : isMention = false,
      userId = null,
      lifecycle = null;

  const MentionTextSegment.mention({
    required this.text,
    required this.userId,
    required this.lifecycle,
  }) : isMention = true;

  final String text;
  final bool isMention;

  /// Identity authority for navigation. Never a username.
  final String? userId;

  /// Raw backend lifecycle: active / unavailable / removed.
  final String? lifecycle;
}

class _Candidate {
  const _Candidate({
    required this.startUtf16,
    required this.endUtf16,
    required this.occurrence,
  });

  final int startUtf16;
  final int endUtf16;
  final MentionOccurrence occurrence;
}

/// Builds caption segments from canonical occurrence offsets.
///
/// Offsets are Unicode code points and half-open `[start, end)`. They are
/// converted to UTF-16 indices only at slicing time. Invalid and overlapping
/// occurrences are deterministically omitted (their text stays plain), so no
/// incorrect user can be highlighted or navigated.
class MentionTextSegmenter {
  const MentionTextSegmenter._();

  static List<MentionTextSegment> build(
    String text,
    List<MentionOccurrence> mentions,
  ) {
    if (text.isEmpty) return const [];

    final totalCodePoints = text.runes.length;
    final candidates = <_Candidate>[];
    for (final mention in mentions) {
      if (mention.startOffset < 0 ||
          mention.endOffset <= mention.startOffset ||
          mention.endOffset > totalCodePoints) {
        continue;
      }
      final start = utf16IndexForCodePoint(text, mention.startOffset);
      final end = utf16IndexForCodePoint(text, mention.endOffset);
      if (start < 0 || end <= start || end > text.length) continue;
      candidates.add(
        _Candidate(startUtf16: start, endUtf16: end, occurrence: mention),
      );
    }

    // Deterministic safe behavior: any overlapping candidates are all
    // discarded. Adjacent ranges (previous.end == next.start) are valid.
    final accepted = <_Candidate>[];
    for (final candidate in candidates) {
      final overlaps = candidates.any(
        (other) =>
            !identical(other, candidate) &&
            candidate.startUtf16 < other.endUtf16 &&
            other.startUtf16 < candidate.endUtf16,
      );
      if (!overlaps) accepted.add(candidate);
    }
    accepted.sort((a, b) {
      final byStart = a.startUtf16.compareTo(b.startUtf16);
      if (byStart != 0) return byStart;
      return a.endUtf16.compareTo(b.endUtf16);
    });

    final segments = <MentionTextSegment>[];
    var cursor = 0;
    for (final candidate in accepted) {
      if (candidate.startUtf16 < cursor) continue;
      if (candidate.startUtf16 > cursor) {
        segments.add(
          MentionTextSegment.plain(
            text.substring(cursor, candidate.startUtf16),
          ),
        );
      }
      segments.add(
        MentionTextSegment.mention(
          text: text.substring(candidate.startUtf16, candidate.endUtf16),
          userId: candidate.occurrence.userId,
          lifecycle: candidate.occurrence.lifecycle,
        ),
      );
      cursor = candidate.endUtf16;
    }
    if (cursor < text.length) {
      segments.add(MentionTextSegment.plain(text.substring(cursor)));
    }
    return segments;
  }

  /// Converts a Unicode code point offset into a Flutter UTF-16 index.
  ///
  /// Supplementary-plane runes (emoji, etc.) count as one code point but two
  /// UTF-16 code units.
  static int utf16IndexForCodePoint(String text, int codePointOffset) {
    if (codePointOffset <= 0) return 0;
    var codePoints = 0;
    var index = 0;
    while (index < text.length && codePoints < codePointOffset) {
      final unit = text.codeUnitAt(index);
      final isHighSurrogate = unit >= 0xD800 && unit <= 0xDBFF;
      final hasLowSurrogate =
          index + 1 < text.length &&
          text.codeUnitAt(index + 1) >= 0xDC00 &&
          text.codeUnitAt(index + 1) <= 0xDFFF;
      index += isHighSurrogate && hasLowSurrogate ? 2 : 1;
      codePoints++;
    }
    return index;
  }
}

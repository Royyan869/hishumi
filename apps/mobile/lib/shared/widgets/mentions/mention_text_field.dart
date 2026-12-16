import 'dart:math' as math;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/widgets/mentions/mention_suggestion_overlay.dart';
import 'package:hishumi/features/search/search/search.dart'; // **R2.2 MIGRATED**: Import from search domain
import 'package:hishumi/core/src/theme/app_theme.dart';

/// TextField dengan mention support (@username autocomplete).
///
/// A Mention occurrence is created ONLY when the user explicitly selects a
/// result from the autocomplete overlay. Typing `@username` without selecting
/// is plain text and never produces an occurrence.
///
/// Callback offsets are Unicode code point offsets (never UTF-16 code units)
/// using the half-open interval `[startOffset, endOffset)`.
///
/// Usage:
/// ```dart
/// MentionTextField(
///   controller: _controller,
///   hintText: 'Type a message...',
///   onMentionsChanged: (occurrences) {
///     // Each occurrence carries user_id + code point offsets
///   },
/// )
/// ```
class MentionTextField extends ConsumerStatefulWidget {
  final TextEditingController controller;
  final FocusNode? focusNode;
  final String? hintText;
  final List<String>? allowedUserIds;
  final ValueChanged<List<MentionOccurrence>>? onMentionsChanged;

  /// Occurrences already present in [controller] (edit flows). Offsets are
  /// Unicode code points and are converted to UTF-16 ranges internally.
  final List<MentionOccurrence> initialMentions;
  final InputDecoration? decoration;
  final int? maxLines;
  final int? minLines;
  final int? maxLength;
  final TextStyle? style;
  final bool showSpecialMentions;
  final VoidCallback? onChanged;

  const MentionTextField({
    super.key,
    required this.controller,
    this.focusNode,
    this.hintText,
    this.allowedUserIds,
    this.onMentionsChanged,
    this.initialMentions = const [],
    this.decoration,
    this.maxLines = 1,
    this.minLines,
    this.maxLength,
    this.style,
    this.showSpecialMentions = false,
    this.onChanged,
  });

  @override
  ConsumerState<MentionTextField> createState() => _MentionTextFieldState();
}

/// Selected occurrence tracked with UTF-16 ranges while editing, converted to
/// Unicode code points only at the public callback boundary.
class _SelectedMention {
  const _SelectedMention({
    required this.userId,
    required this.displayToken,
    required this.startUtf16,
    required this.endUtf16,
  });

  final String userId;

  /// The exact text currently occupying the occurrence (`@username`). For an
  /// existing occurrence this is captured from the stored body, so a renamed
  /// user keeps their historical text valid during an edit.
  final String displayToken;
  final int startUtf16;
  final int endUtf16;

  String get token => displayToken;

  _SelectedMention copyWith({int? startUtf16, int? endUtf16}) {
    return _SelectedMention(
      userId: userId,
      displayToken: displayToken,
      startUtf16: startUtf16 ?? this.startUtf16,
      endUtf16: endUtf16 ?? this.endUtf16,
    );
  }
}

class _MentionTextFieldState extends ConsumerState<MentionTextField>
    with WidgetsBindingObserver {
  late FocusNode _focusNode;
  OverlayEntry? _overlayEntry;
  String _currentMentionQuery = '';
  int _mentionStartPos = -1;

  /// Stable anchors for the autocomplete popup. The popup follows the text
  /// field layer (scroll, keyboard resize, cursor-line growth) instead of
  /// being re-positioned from the changing result list.
  final GlobalKey _fieldKey = GlobalKey();
  final LayerLink _fieldLink = LayerLink();

  String _lastText = '';
  final List<_SelectedMention> _mentions = [];
  bool _suppressMentionNotify = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _focusNode = widget.focusNode ?? FocusNode();
    _lastText = widget.controller.text;
    _seedInitialMentions();
    widget.controller.addListener(_onTextChanged);
    _focusNode.addListener(_onFocusChanged);
  }

  /// Seeds occurrences that already exist in the body (edit flow). The wire
  /// offsets are Unicode code points; the internal tracker uses UTF-16 ranges.
  /// Invalid ranges are dropped rather than guessed.
  void _seedInitialMentions() {
    if (widget.initialMentions.isEmpty) return;
    final text = widget.controller.text;
    for (final mention in widget.initialMentions) {
      final start = _utf16OffsetFromCodePoint(text, mention.startOffset);
      final end = _utf16OffsetFromCodePoint(text, mention.endOffset);
      if (start < 0 ||
          end > text.length ||
          end <= start ||
          mention.userId.isEmpty) {
        continue;
      }
      _mentions.add(
        _SelectedMention(
          userId: mention.userId,
          displayToken: text.substring(start, end),
          startUtf16: start,
          endUtf16: end,
        ),
      );
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    widget.controller.removeListener(_onTextChanged);
    _focusNode.removeListener(_onFocusChanged);
    if (widget.focusNode == null) {
      _focusNode.dispose();
    }
    _hideMentionSuggestions();
    super.dispose();
  }

  @override
  void didChangeMetrics() {
    if (_overlayEntry == null) return;
    _overlayEntry!.markNeedsBuild();
  }

  void _onFocusChanged() {
    if (!_focusNode.hasFocus) {
      _hideMentionSuggestions();
    }
  }

  void _onTextChanged() {
    final text = widget.controller.text;
    final cursorPos = widget.controller.selection.baseOffset;

    // Check if we're typing a mention.
    if (cursorPos >= 0 && cursorPos <= text.length) {
      _checkForMention(text, cursorPos);
    }

    if (text != _lastText) {
      _reconcileMentions(_lastText, text);
      _lastText = text;
      if (!_suppressMentionNotify) {
        _notifyMentions();
      }
    }

    widget.onChanged?.call();
  }

  /// Reconciles selected occurrences against a text edit.
  ///
  /// - edits strictly before an occurrence shift its range;
  /// - edits strictly after an occurrence leave it untouched;
  /// - any edit that overlaps an occurrence invalidates it;
  /// - the remaining range must still contain exactly `@username`.
  void _reconcileMentions(String oldText, String newText) {
    if (_mentions.isEmpty) return;

    final prefix = _commonPrefix(oldText, newText);
    final suffix = _commonSuffix(oldText, newText, prefix);
    final oldChangeEnd = oldText.length - suffix;
    final newChangeEnd = newText.length - suffix;
    final delta = newChangeEnd - oldChangeEnd;

    final reconciled = <_SelectedMention>[];
    for (final mention in _mentions) {
      _SelectedMention? adjusted;
      if (oldChangeEnd <= mention.startUtf16) {
        // Edit is entirely before the occurrence: shift it.
        final shifted = mention.copyWith(
          startUtf16: mention.startUtf16 + delta,
          endUtf16: mention.endUtf16 + delta,
        );
        if (_isStillValid(newText, shifted)) {
          adjusted = shifted;
        }
      } else if (prefix >= mention.endUtf16) {
        // Edit is entirely after the occurrence: leave it untouched.
        if (_isStillValid(newText, mention)) {
          adjusted = mention;
        }
      }
      if (adjusted != null) {
        reconciled.add(adjusted);
      }
    }

    _mentions
      ..clear()
      ..addAll(reconciled);
  }

  bool _isStillValid(String text, _SelectedMention mention) {
    if (mention.startUtf16 < 0 ||
        mention.endUtf16 > text.length ||
        mention.endUtf16 <= mention.startUtf16) {
      return false;
    }
    return text.substring(mention.startUtf16, mention.endUtf16) ==
        mention.token;
  }

  int _commonPrefix(String a, String b) {
    final max = a.length < b.length ? a.length : b.length;
    var i = 0;
    while (i < max && a.codeUnitAt(i) == b.codeUnitAt(i)) {
      i++;
    }
    return i;
  }

  int _commonSuffix(String a, String b, int prefix) {
    var i = 0;
    while (i < a.length - prefix &&
        i < b.length - prefix &&
        a.codeUnitAt(a.length - 1 - i) == b.codeUnitAt(b.length - 1 - i)) {
      i++;
    }
    return i;
  }

  /// Converts a UTF-16 code unit offset into a Unicode code point offset.
  int _codePointOffset(String text, int utf16Offset) {
    if (utf16Offset <= 0) return 0;
    if (utf16Offset >= text.length) return text.runes.length;
    return text.substring(0, utf16Offset).runes.length;
  }

  /// Converts a Unicode code point offset into a UTF-16 code unit offset.
  int _utf16OffsetFromCodePoint(String text, int codePointOffset) {
    if (codePointOffset <= 0) return 0;
    var codePoints = 0;
    var utf16 = 0;
    for (final rune in text.runes) {
      if (codePoints == codePointOffset) return utf16;
      utf16 += rune > 0xFFFF ? 2 : 1;
      codePoints++;
    }
    return text.length;
  }

  void _notifyMentions() {
    final callback = widget.onMentionsChanged;
    if (callback == null) return;

    final text = widget.controller.text;
    final ordered = [..._mentions]
      ..sort((a, b) => a.startUtf16.compareTo(b.startUtf16));

    callback([
      for (final mention in ordered)
        MentionOccurrence(
          userId: mention.userId,
          startOffset: _codePointOffset(text, mention.startUtf16),
          endOffset: _codePointOffset(text, mention.endUtf16),
        ),
    ]);
  }

  void _checkForMention(String text, int cursorPos) {
    // Find the last @ before cursor.
    int atPos = -1;
    for (int i = cursorPos - 1; i >= 0; i--) {
      if (text[i] == '@') {
        atPos = i;
        break;
      } else if (text[i] == ' ' || text[i] == '\n') {
        // Space or newline breaks the mention.
        break;
      }
    }

    if (atPos >= 0) {
      // We're in a mention.
      final query = text.substring(atPos + 1, cursorPos);

      // Only show if query doesn't contain spaces.
      if (!query.contains(' ') && !query.contains('\n')) {
        _mentionStartPos = atPos;
        _currentMentionQuery = query;
        _showMentionSuggestions();
        return;
      }
    }

    // Not in a mention, hide suggestions.
    _hideMentionSuggestions();
  }

  void _showMentionSuggestions() {
    if (_overlayEntry != null) {
      // Already showing, just rebuild.
      _overlayEntry!.markNeedsBuild();
      return;
    }

    _overlayEntry = _createOverlayEntry();
    Overlay.of(context).insert(_overlayEntry!);
  }

  void _hideMentionSuggestions() {
    _overlayEntry?.remove();
    _overlayEntry = null;
    _mentionStartPos = -1;
    _currentMentionQuery = '';
  }

  OverlayEntry _createOverlayEntry() {
    return OverlayEntry(
      builder: (context) {
        // This context sits in the root Overlay, above the Scaffold, so
        // viewInsets still reports the real keyboard height. Measuring the
        // field here (not the result list) keeps the anchor stable while the
        // query changes.
        final media = MediaQuery.of(context);
        final fallbackWidth = media.size.width - AppMetrics.p32;
        final renderObject = _fieldKey.currentContext?.findRenderObject();

        var popupAbove = false;
        var popupWidth = fallbackWidth;
        var popupMaxHeight = math.max(
          96.0,
          math.min(280.0, media.size.height * 0.3),
        );

        if (renderObject is RenderBox && renderObject.hasSize) {
          final fieldSize = renderObject.size;
          final fieldTopLeft = renderObject.localToGlobal(Offset.zero);
          final screenHeight = media.size.height;

          // viewInsets.bottom is the keyboard height, so the visible bottom
          // edge is the keyboard top when it is open.
          final visibleTop = media.padding.top + AppMetrics.p8;
          final visibleBottom =
              screenHeight - media.viewInsets.bottom - AppMetrics.p8;
          final spaceAbove = math.max(0.0, fieldTopLeft.dy - visibleTop);
          final spaceBelow = math.max(
            0.0,
            visibleBottom - (fieldTopLeft.dy + fieldSize.height),
          );

          // A composer at the bottom (Comment) prefers the space above the
          // field; a composer high on the screen (Post) prefers the space
          // below. The threshold prevents flipping for tiny layout jitter.
          const minimumUsefulSpace = 132.0;
          popupAbove =
              spaceBelow < minimumUsefulSpace && spaceAbove > spaceBelow;

          popupWidth = fieldSize.width > 0 ? fieldSize.width : fallbackWidth;
          popupMaxHeight = math.max(
            88.0,
            math.min(280.0, popupAbove ? spaceAbove : spaceBelow),
          );
        }

        return Positioned(
          width: popupWidth > 0 ? popupWidth : 240,
          child: CompositedTransformFollower(
            link: _fieldLink,
            showWhenUnlinked: false,
            targetAnchor: popupAbove ? Alignment.topLeft : Alignment.bottomLeft,
            followerAnchor: popupAbove
                ? Alignment.bottomLeft
                : Alignment.topLeft,
            offset: Offset(0, popupAbove ? -AppMetrics.p8 : AppMetrics.p8),
            child: MentionSuggestionOverlay(
              query: _currentMentionQuery,
              allowedUserIds: widget.allowedUserIds,
              showSpecialMentions: widget.showSpecialMentions,
              maxHeight: popupMaxHeight,
              onUserSelected: _onUserSelected,
              onDismiss: _hideMentionSuggestions,
            ),
          ),
        );
      },
    );
  }

  void _onUserSelected(UserSearch user) {
    final text = widget.controller.text;
    final cursorPos = widget.controller.selection.baseOffset;

    if (_mentionStartPos < 0) return;
    if (user.username.isEmpty) {
      _hideMentionSuggestions();
      return;
    }

    final mentionStart = _mentionStartPos;
    final mentionEnd = cursorPos >= mentionStart ? cursorPos : text.length;
    final token = '@${user.username}';
    final newText =
        '${text.substring(0, mentionStart)}$token ${text.substring(mentionEnd)}';
    final newCursorPos = mentionStart + token.length + 1;

    // The controller listener reconciles existing occurrences during this
    // assignment. Suppress the intermediate callback until the newly selected
    // occurrence is registered below.
    _suppressMentionNotify = true;
    widget.controller.value = TextEditingValue(
      text: newText,
      selection: TextSelection.collapsed(offset: newCursorPos),
    );
    _suppressMentionNotify = false;

    // Special mentions (group chat) are text-only and never produce a
    // canonical user occurrence.
    final isSpecialMention =
        user.userId == 'everyone' || user.username == 'everyone';
    if (!isSpecialMention && user.userId.isNotEmpty) {
      _mentions.add(
        _SelectedMention(
          userId: user.userId,
          displayToken: token,
          startUtf16: mentionStart,
          endUtf16: mentionStart + token.length,
        ),
      );
    }

    _hideMentionSuggestions();
    _notifyMentions();
  }

  @override
  Widget build(BuildContext context) {
    return CompositedTransformTarget(
      link: _fieldLink,
      child: TextField(
        key: _fieldKey,
        controller: widget.controller,
        focusNode: _focusNode,
        decoration:
            widget.decoration ??
            AppTheme.composerDecoration(
              Theme.of(context).colorScheme,
              hintText: widget.hintText ?? '',
            ),
        maxLines: widget.maxLines,
        minLines: widget.minLines,
        maxLength: widget.maxLength,
        style: widget.style,
      ),
    );
  }
}

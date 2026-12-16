import 'package:flutter/material.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/widgets/mentions/mention_text_field.dart';

/// Widget for post post text input area with mention support
///
/// Features:
/// - Multi-line text input with @ mention autocomplete
/// - Character counter (0/2000)
/// - Auto-detect hashtags and mentions
/// - Warning color when approaching limit
class PostPostInput extends StatelessWidget {
  final TextEditingController controller;
  final ValueChanged<String> onChanged;
  final ValueChanged<List<MentionOccurrence>>? onMentionsChanged;

  const PostPostInput({
    super.key,
    required this.controller,
    required this.onChanged,
    this.onMentionsChanged,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final hintText = context.l10n.postComposerHint;

    return MentionTextField(
      controller: controller,
      maxLines: null,
      minLines: 5,
      hintText: hintText,
      style: Theme.of(
        context,
      ).textTheme.bodyLarge?.copyWith(color: scheme.onSurface, height: 1.5),
      decoration: InputDecoration(
        hintText: hintText,
        hintStyle: Theme.of(
          context,
        ).textTheme.bodyLarge?.copyWith(color: scheme.onSurfaceVariant),
        border: InputBorder.none,
        enabledBorder: InputBorder.none,
        focusedBorder: InputBorder.none,
        contentPadding: EdgeInsets.zero,
        counterText: '',
      ),
      onMentionsChanged: onMentionsChanged,
      onChanged: () => onChanged(controller.text),
    );
  }
}

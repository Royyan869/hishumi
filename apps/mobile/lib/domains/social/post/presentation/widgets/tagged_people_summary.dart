import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/tagged_people_sheet.dart';

/// Shared published Tag People summary.
///
/// Order is owned by the published post composition: Content -> Tag People ->
/// Location -> Media. This widget only renders the independent Tag relation.
class TaggedPeopleSummary extends StatelessWidget {
  final String postId;
  final List<TaggedUser> users;
  final int totalCount;

  const TaggedPeopleSummary({
    super.key,
    required this.postId,
    required this.users,
    required this.totalCount,
  });

  @override
  Widget build(BuildContext context) {
    if (users.isEmpty) return const SizedBox.shrink();

    final scheme = Theme.of(context).colorScheme;
    final visible = users.take(3).toList();
    final total = totalCount > 0 ? totalCount : users.length;
    final spans = _buildSpans(context, visible, total);

    return Padding(
      padding: const EdgeInsets.only(top: AppMetrics.p12),
      child: InkWell(
        onTap: () => TaggedPeopleSheet.show(
          context,
          postId: postId,
          initialUsers: users,
          totalCount: total,
        ),
        borderRadius: BorderRadius.circular(AppShape.r8),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: AppMetrics.p4),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                Icons.people_outline,
                size: AppIconSize.inlineGlyph,
                color: scheme.onSurfaceVariant,
              ),
              const SizedBox(width: 6),
              Expanded(
                child: Text.rich(
                  TextSpan(
                    style: context.typeRoles.bodyDense.copyWith(
                      color: scheme.onSurfaceVariant,
                    ),
                    children: spans,
                  ),
                ),
              ),
              Icon(
                Icons.chevron_right,
                size: AppIconSize.inlineGlyph,
                color: scheme.onSurfaceVariant,
              ),
            ],
          ),
        ),
      ),
    );
  }

  List<TextSpan> _buildSpans(
    BuildContext context,
    List<TaggedUser> visible,
    int total,
  ) {
    final scheme = Theme.of(context).colorScheme;
    final activeStyle = TextStyle(
      color: scheme.onSurface,
      fontWeight: FontWeight.w500,
    );
    final mutedStyle = TextStyle(
      color: scheme.onSurfaceVariant,
      fontStyle: FontStyle.italic,
    );

    final l10n = context.l10n;
    final spans = <TextSpan>[TextSpan(text: l10n.postTaggedWith)];
    for (var i = 0; i < visible.length; i++) {
      final user = visible[i];
      if (i > 0) {
        final isLast = i == visible.length - 1;
        if (total > visible.length) {
          spans.add(const TextSpan(text: ', '));
        } else if (isLast && visible.length == 2) {
          spans.add(TextSpan(text: l10n.postTaggedAnd));
        } else if (isLast) {
          spans.add(TextSpan(text: l10n.postTaggedAndList));
        } else {
          spans.add(const TextSpan(text: ', '));
        }
      }
      spans.add(
        TextSpan(
          text: _displayName(context, user),
          style: user.isNavigable ? activeStyle : mutedStyle,
        ),
      );
    }
    if (total > visible.length) {
      spans.add(TextSpan(text: l10n.postTaggedOthers(total - visible.length)));
    }
    return spans;
  }

  String _displayName(BuildContext context, TaggedUser user) {
    if (user.username.trim().isEmpty) {
      return context.l10n.identityUnavailable;
    }
    return user.username;
  }
}

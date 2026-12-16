import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/features/search/search/search.dart' show UserSearch;
import 'package:hishumi/shared/shared.dart';

/// Composer preview for the independent Tag People selection.
/// Selection/removal remains owned by the Tag People sheet.
class TaggedPeoplePreview extends StatelessWidget {
  final List<UserSearch> users;

  const TaggedPeoplePreview({super.key, required this.users});

  @override
  Widget build(BuildContext context) {
    if (users.isEmpty) return const SizedBox.shrink();
    final scheme = Theme.of(context).colorScheme;

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p12),
      decoration: BoxDecoration(
        color: scheme.surfaceContainerLow,
        borderRadius: BorderRadius.circular(AppShape.r12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.person_add,
                size: AppIconSize.action,
                color: scheme.primary,
              ),
              const SizedBox(width: AppMetrics.p8),
              Text(
                context.l10n.postTagPeople,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurface,
                ),
              ),
              const Spacer(),
              Text(
                '${users.length}',
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
          const SizedBox(height: AppMetrics.p8),
          Wrap(
            spacing: AppMetrics.p8,
            runSpacing: AppMetrics.p8,
            children: users
                .map(
                  (user) => Chip(
                    avatar: ProfileAvatar(
                      userId: user.userId,
                      size: 20,
                      imageUrl: user.avatarUrl,
                    ),
                    label: Text('@${user.username}'),
                    labelStyle: context.typeRoles.labelMicro.copyWith(
                      color: scheme.onSurface,
                    ),
                    backgroundColor: scheme.surface,
                    side: BorderSide(color: scheme.outlineVariant),
                    materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  ),
                )
                .toList(),
          ),
        ],
      ),
    );
  }
}

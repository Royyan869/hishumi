import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/data/post_providers.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';
import 'package:hishumi/shared/shared.dart';

/// Full Tag People list. Feed passes the 3-user preview + total count, so this
/// sheet fetches the complete list; Post Detail can pass the full list and skip
/// the request. Tag People never reads Mention state.
class TaggedPeopleSheet extends ConsumerStatefulWidget {
  final String postId;
  final List<TaggedUser> initialUsers;
  final int totalCount;

  const TaggedPeopleSheet({
    super.key,
    required this.postId,
    required this.initialUsers,
    required this.totalCount,
  });

  static Future<void> show(
    BuildContext context, {
    required String postId,
    required List<TaggedUser> initialUsers,
    required int totalCount,
  }) {
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.postTagPeople,
      content: TaggedPeopleSheet(
        postId: postId,
        initialUsers: initialUsers,
        totalCount: totalCount,
      ),
    );
  }

  @override
  ConsumerState<TaggedPeopleSheet> createState() => _TaggedPeopleSheetState();
}

class _TaggedPeopleSheetState extends ConsumerState<TaggedPeopleSheet> {
  late List<TaggedUser> _users = List<TaggedUser>.of(widget.initialUsers);
  bool _isLoading = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    if (widget.totalCount > _users.length) {
      _load();
    }
  }

  Future<void> _load() async {
    setState(() {
      _isLoading = true;
      _error = null;
    });
    final result = await ref
        .read(postRepositoryProvider)
        .getPostTaggedUsers(widget.postId);
    if (!mounted) return;
    if (result.isSuccess) {
      setState(() {
        _users = result.data ?? const [];
        _isLoading = false;
      });
    } else {
      setState(() {
        _isLoading = false;
        _error = result.error ?? context.l10n.postTagPeopleLoadFailed;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_isLoading) {
      return const Padding(
        padding: EdgeInsets.all(AppMetrics.p24),
        child: Center(child: CircularProgressIndicator()),
      );
    }
    if (_error != null) {
      return Padding(
        padding: const EdgeInsets.all(AppMetrics.p16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              _error!,
              textAlign: TextAlign.center,
              style: Theme.of(context).textTheme.bodyMedium,
            ),
            const SizedBox(height: AppMetrics.p12),
            TextButton(
              onPressed: _load,
              child: Text(context.l10n.sellerWizardRetry),
            ),
          ],
        ),
      );
    }
    if (_users.isEmpty) {
      return Padding(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Center(child: Text(context.l10n.postTagPeopleEmpty)),
      );
    }

    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        ListView.separated(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          itemCount: _users.length,
          separatorBuilder: (_, _) => const Divider(height: 1),
          itemBuilder: (context, index) => _buildTile(context, _users[index]),
        ),
      ],
    );
  }

  Widget _buildTile(BuildContext context, TaggedUser user) {
    final scheme = Theme.of(context).colorScheme;
    final unavailable = user.isNavigable == false;
    final name = user.username.trim().isEmpty
        ? context.l10n.identityUnavailable
        : user.username;

    return ListTile(
      enabled: !unavailable,
      leading: ProfileAvatar(
        userId: user.userId,
        size: 44,
        imageUrl: unavailable ? null : user.avatarUrl,
      ),
      title: Text(
        name,
        style: context.typeRoles.bodyDense.copyWith(
          color: unavailable ? scheme.onSurfaceVariant : scheme.onSurface,
          fontStyle: unavailable ? FontStyle.italic : FontStyle.normal,
          fontWeight: FontWeight.w600,
        ),
        overflow: TextOverflow.ellipsis,
      ),
      subtitle: Text(
        unavailable ? context.l10n.commerceStatusUnavailable : '@$name',
        style: context.typeRoles.labelMicro.copyWith(
          color: scheme.onSurfaceVariant,
        ),
        overflow: TextOverflow.ellipsis,
      ),
      trailing: unavailable
          ? null
          : Icon(
              Icons.chevron_right,
              size: AppIconSize.inlineGlyph,
              color: scheme.onSurfaceVariant,
            ),
      onTap: unavailable ? null : () => context.push('/user/${user.userId}'),
    );
  }
}

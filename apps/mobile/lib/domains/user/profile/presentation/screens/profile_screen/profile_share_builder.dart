import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/helpers/user_identity_formatter.dart';

bool canShareProfileIdentity({
  required String? username,
  required ContentLifecycle lifecycle,
}) {
  return lifecycle.isActive &&
      UserIdentityFormatter.formatHandle(username) != null;
}

ShareTarget? buildProfileShareTarget({
  required String userId,
  String? defaultDescription,
  required String? username,
  required String? bio,
  required String? avatarUrl,
  required ContentLifecycle lifecycle,
}) {
  if (!canShareProfileIdentity(username: username, lifecycle: lifecycle)) {
    return null;
  }

  final handle = UserIdentityFormatter.formatHandle(username)!;
  final description = bio != null && bio.trim().isNotEmpty
      ? bio.trim()
      : (defaultDescription ?? '');
  final resolvedAvatarUrl = avatarUrl != null && avatarUrl.trim().isNotEmpty
      ? avatarUrl
      : null;

  return ShareTarget(
    id: userId,
    type: ExternalShareType.profile,
    title: handle,
    description: description,
    imageUrl: resolvedAvatarUrl,
  );
}

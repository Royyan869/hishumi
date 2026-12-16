import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';

/// Contact & Social Media Fields for Edit Profile.
///
/// Social media has NO visibility toggle: presence of a value is the
/// visibility authority (empty = not displayed, filled = publicly displayed).
class EditProfileContactSection extends StatelessWidget {
  final TextEditingController instagramController;
  final TextEditingController facebookController;
  final TextEditingController tiktokController;
  final TextEditingController twitterController;

  const EditProfileContactSection({
    super.key,
    required this.instagramController,
    required this.facebookController,
    required this.tiktokController,
    required this.twitterController,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final scheme = Theme.of(context).colorScheme;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          l10n.editProfileSocialSection,
          style: context.typeRoles.bodyDense.copyWith(
            fontWeight: FontWeight.w600,
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: AppMetrics.titleGap),
        Text(
          l10n.editProfileSocialSectionBody,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: AppMetrics.fieldGap),

        // ONE field-gap owner: the stack reads AppMetrics.fieldGap.
        AppFormColumn(
          children: [
            AppTextField(
              controller: instagramController,
              labelText: 'Instagram',
              hintText: l10n.editProfileSocialHandleHint,
              prefixIcon: Icons.camera_alt,
            ),
            AppTextField(
              controller: facebookController,
              labelText: 'Facebook',
              hintText: l10n.editProfileSocialPageHint,
              prefixIcon: Icons.facebook,
            ),
            AppTextField(
              controller: tiktokController,
              labelText: 'TikTok',
              hintText: l10n.editProfileSocialHandleHint,
              prefixIcon: Icons.play_circle_outline,
            ),
            AppTextField(
              controller: twitterController,
              labelText: 'Twitter',
              hintText: l10n.editProfileSocialHandleHint,
              prefixIcon: Icons.chat_bubble_outline,
            ),
          ],
        ),
      ],
    );
  }
}

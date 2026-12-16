import 'package:flutter/material.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';
import 'package:hishumi/shared/entities/post_location.dart' as loc;
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/post_metadata_sections.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_post_input.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_media_section.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/tagged_people_preview.dart';
import 'package:hishumi/features/search/search/search.dart' show UserSearch;
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Scrollable post section for create post screen
class PostScrollablePost extends StatelessWidget {
  final TextEditingController postController;
  final List<SelectedPostMedia> selectedMedia;
  final List<UserSearch> taggedUsers;
  final loc.PostLocation? selectedLocation;
  final List<String> hashtags;
  final Function(String) onPostChanged;
  final ValueChanged<List<MentionOccurrence>>? onMentionsChanged;
  final Function(int, int) onMediaReorder;
  final Function(int) onMediaRemove;
  final VoidCallback onLocationEdit;
  final VoidCallback onHashtagEdit;
  final VoidCallback onLocationRemove;
  final Function(String) onHashtagRemove;

  const PostScrollablePost({
    super.key,
    required this.postController,
    required this.selectedMedia,
    required this.taggedUsers,
    required this.selectedLocation,
    required this.hashtags,
    required this.onPostChanged,
    this.onMentionsChanged,
    required this.onMediaReorder,
    required this.onMediaRemove,
    required this.onLocationEdit,
    required this.onHashtagEdit,
    required this.onLocationRemove,
    required this.onHashtagRemove,
  });

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      padding: const EdgeInsets.symmetric(horizontal: AppMetrics.p16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Text input area
          PostPostInput(
            controller: postController,
            onChanged: onPostChanged,
            onMentionsChanged: onMentionsChanged,
          ),

          if (taggedUsers.isNotEmpty) ...[
            const SizedBox(height: 12),
            TaggedPeoplePreview(users: taggedUsers),
          ],

          const SizedBox(height: 16),

          // Media preview section (ordered selection)
          PostMediaSection(
            selectedMedia: selectedMedia,
            onMediaReorder: onMediaReorder,
            onMediaRemove: onMediaRemove,
          ),

          // Metadata Sections
          PostMetadataSections.buildLocationSection(
            context: context,
            location: selectedLocation?.address,
            onEdit: onLocationEdit,
            onRemove: onLocationRemove,
          ),
          PostMetadataSections.buildHashtagsSection(
            context: context,
            hashtags: hashtags
                .map((tag) => tag.startsWith('#') ? tag : '#$tag')
                .toList(),
            onEdit: onHashtagEdit,
            onRemove: onHashtagRemove,
          ),

          // Bottom spacing for better UX
          const SizedBox(height: 16),
        ],
      ),
    );
  }
}

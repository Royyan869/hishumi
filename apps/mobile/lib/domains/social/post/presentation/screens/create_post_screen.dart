import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/domains/social/post/presentation/models/selected_post_media.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_app_bar.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_event_handlers.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_modals.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_scrollable_post.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_toolbar_section.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_type_visibility_header.dart';
import 'package:hishumi/shared/entities/post_location.dart' as loc;
import 'package:hishumi/shared/widgets/user_search_bottom_sheet.dart';
import 'package:hishumi/features/search/search/search.dart' show UserSearch;

class CreatePostScreen extends ConsumerStatefulWidget {
  const CreatePostScreen({super.key});

  @override
  ConsumerState<CreatePostScreen> createState() => _CreatePostScreenState();
}

class _CreatePostScreenState extends ConsumerState<CreatePostScreen> {
  final _postController = TextEditingController();
  final _formKey = GlobalKey<FormState>();

  /// Canonical ordered selection — strip order == published media order.
  final List<SelectedPostMedia> _selectedMedia = [];
  int _mediaIdSeq = 0;

  final List<String> _hashtags = [];
  final List<UserSearch> _taggedUsers = [];
  List<MentionOccurrence> _captionMentions = [];
  loc.PostLocation? _selectedLocation;
  String _postVisibility = 'Public';
  bool _isSubmitting = false;
  bool _hasUnsavedChanges = false;

  @override
  void initState() {
    super.initState();
    _postController.addListener(_onPostChanged);
  }

  void _onPostChanged() {
    final hasPost =
        _postController.text.trim().isNotEmpty ||
        _selectedMedia.isNotEmpty ||
        _selectedLocation != null ||
        _taggedUsers.isNotEmpty;
    if (_hasUnsavedChanges != hasPost) {
      setState(() => _hasUnsavedChanges = hasPost);
    }
  }

  @override
  void dispose() {
    _postController.dispose();
    super.dispose();
  }

  /// Appends picked files in picker order — no image/video rebucket.
  void _appendPickedFiles(List<File> files) {
    for (final file in files) {
      _selectedMedia.add(
        SelectedPostMedia(
          id: 'media-${_mediaIdSeq++}',
          file: file,
          isVideo: MediaUploadOrchestrator.isVideoFile(file),
        ),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final authenticatedUser = ref.watch(authenticatedUserProvider);

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, result) {
        if (didPop) return;
        _handleClose();
      },
      child: Scaffold(
        resizeToAvoidBottomInset: true,
        appBar: PostAppBar(
          isSubmitting: _isSubmitting,
          canSubmit: _canSubmit(),
          onClose: _handleClose,
          onSubmit: _handleSubmit,
        ),
        body: Form(
          key: _formKey,
          child: Column(
            children: [
              PostVisibilityHeader(
                authenticatedUser: authenticatedUser,
                postVisibility: _postVisibility,
                onVisibilityChanged: (value) =>
                    setState(() => _postVisibility = value),
              ),
              Expanded(
                child: PostScrollablePost(
                  postController: _postController,
                  selectedMedia: _selectedMedia,
                  taggedUsers: _taggedUsers,
                  selectedLocation: _selectedLocation,
                  hashtags: _hashtags,
                  onPostChanged: _handlePostChanged,
                  onMentionsChanged: (mentions) {
                    setState(() => _captionMentions = mentions);
                  },
                  onMediaReorder: _handleMediaReorder,
                  onMediaRemove: (index) =>
                      setState(() => _selectedMedia.removeAt(index)),
                  onLocationEdit: _handleAddLocation,
                  onHashtagEdit: _handleAddHashtag,
                  onLocationRemove: () =>
                      setState(() => _selectedLocation = null),
                  onHashtagRemove: (h) =>
                      setState(() => _hashtags.remove(h.replaceFirst('#', ''))),
                ),
              ),
              PostToolbarSection(
                selectedMedia: _selectedMedia,
                taggedPeopleCount: _taggedUsers.length,
                hasLocation: _selectedLocation != null,
                onMediaAdded: (files) {
                  setState(() => _appendPickedFiles(files));
                  _onPostChanged();
                },
                onTagPeople: _handleTagPeople,
                onAddLocation: _handleAddLocation,
              ),
            ],
          ),
        ),
      ),
    );
  }

  void _handlePostChanged(String value) {
    setState(() => _hasUnsavedChanges = true);
    final RegExp hashtagRegex = RegExp(r'#[a-zA-Z0-9_]+');
    final matches = hashtagRegex.allMatches(value);
    setState(() {
      _hashtags.clear();
      _hashtags.addAll(matches.map((match) => match.group(0)!.substring(1)));
    });
  }

  void _handleMediaReorder(int oldIndex, int newIndex) {
    setState(() {
      if (newIndex > oldIndex) newIndex -= 1;
      final item = _selectedMedia.removeAt(oldIndex);
      _selectedMedia.insert(newIndex, item);
    });
  }

  void _handleClose() =>
      _hasUnsavedChanges ? _showExitModal() : _navigateBack();

  void _navigateBack() {
    if (Navigator.of(context).canPop()) {
      Navigator.of(context).pop();
    }
  }

  void _handleAddLocation() async {
    final loc = await PostEventHandlers.handleAddLocation(
      context: context,
      currentLocation: _selectedLocation,
    );
    if (loc != null) {
      setState(() => _selectedLocation = loc);
      _onPostChanged();
    }
  }

  void _handleTagPeople() async {
    final users = await UserSearchBottomSheet.show(
      context: context,
      alreadyTaggedUsers: _taggedUsers,
      maxSelections: 50,
    );
    if (users != null) {
      setState(() {
        _taggedUsers
          ..clear()
          ..addAll(users);
      });
      _onPostChanged();
    }
  }

  void _handleAddHashtag() => PostModals.showInputModal(
    context: context,
    title: context.l10n.postCreateAddHashtag,
    hintText: context.l10n.postCreateHashtagHint,
    onAdd: (h) {
      if (h.isNotEmpty && !_hashtags.contains(h)) {
        setState(() => _hashtags.add(h));
      }
    },
  );

  bool _canSubmit() =>
      _postController.text.trim().isNotEmpty || _selectedMedia.isNotEmpty;

  Future<void> _handleSubmit() async {
    if (_isSubmitting) return;
    if (!_formKey.currentState!.validate()) return;

    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      AppSnackBar.showError(context, context.l10n.postUploadFailed);
      return;
    }

    setState(() => _isSubmitting = true);

    // SUBMISSION SNAPSHOT: copy the ordered selection so mid-flight edits
    // cannot change what is uploaded / published.
    final mediaSnapshot = List<SelectedPostMedia>.of(_selectedMedia);
    final postText = _postController.text;
    final hashtagsSnapshot = List<String>.of(_hashtags);
    final mentionsSnapshot = List<MentionOccurrence>.of(_captionMentions);
    final taggedUserIdsSnapshot = _taggedUsers
        .map((user) => user.userId)
        .toList();
    final visibilitySnapshot = _postVisibility;
    final locationSnapshot = _selectedLocation;

    // ONE creation intent = ONE idempotency key. submit() stages the source
    // files and persists the intent BEFORE returning, so app kill cannot
    // lose it. The form leaves immediately after.
    await ref
        .read(creationLifecycleProvider.notifier)
        .submit(
          kind: CreationKind.content,
          description: postText.trim().isEmpty
              ? context.l10n.postNewPostDescription
              : postText.trim(),
          files: [for (final m in mediaSnapshot) m.file],
          isVideo: (f) => MediaUploadOrchestrator.isVideoFile(f),
          payload: PostCreationPayload(
            authorId: authState.user.id,
            authorUsername: authState.user.username,
            authorAvatarUrl: authState.user.avatarUrl,
            content: postText,
            hashtags: hashtagsSnapshot,
            mentions: mentionsSnapshot,
            taggedUserIds: taggedUserIdsSnapshot,
            visibility: visibilitySnapshot,
            location: locationSnapshot,
          ),
        );

    if (!mounted) return;
    AppSnackBar.showInfo(context, context.l10n.postQueued);
    ref.read(navigationHandlerProvider).navigateToHome();

    if (mounted) setState(() => _isSubmitting = false);
  }

  void _showExitModal() {
    AppDialog.confirm(
      context: context,
      title: context.l10n.postCreateDiscardTitle,
      message: context.l10n.postCreateDiscardMessage,
      confirmLabel: context.l10n.postCreateDiscardConfirm,
      cancelLabel: context.l10n.postCreateDiscardCancel,
    ).then((confirmed) {
      if (!confirmed || !mounted) return;
      _hasUnsavedChanges = false;
      _navigateBack();
    });
  }
}

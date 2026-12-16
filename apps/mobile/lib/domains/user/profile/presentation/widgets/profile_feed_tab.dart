import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/social/post/post.dart';
import 'package:hishumi/features/home/domain/domain.dart'; // R3.1: Import FeedItem from home domain
import 'package:hishumi/features/home/presentation/providers/feed_renderers.dart';

/// Feed Tab untuk User Profile dengan real content dan reposts
///
/// CONTRACT ALIGNMENT V1:
/// - Display user's content and reposts
/// - Repost attribution shown for reposted content
/// - Real data dari database
/// - Loading states dan empty states
/// - Proper error handling
class ProfileFeedTab extends ConsumerStatefulWidget {
  final String userId;

  const ProfileFeedTab({super.key, required this.userId});

  @override
  ConsumerState<ProfileFeedTab> createState() => _ProfileFeedTabState();
}

class _ProfileFeedTabState extends ConsumerState<ProfileFeedTab> {
  bool _isLoading = false;
  bool _isLoadingMore = false;
  String? _loadErrorMessage;
  List<FeedItem> _allFeedItems = [];

  // C3B — cursor pagination state
  String? _nextCursor;
  bool _hasMore = false;

  final ScrollController _scrollController = ScrollController();

  @override
  void initState() {
    super.initState();
    _scrollController.addListener(_onScroll);
    _loadUserPost();
  }

  @override
  void didUpdateWidget(ProfileFeedTab oldWidget) {
    super.didUpdateWidget(oldWidget);
    // LOOP CLOSURE PASS V1: Reset list state when navigating to different profile
    if (oldWidget.userId != widget.userId) {
      setState(() {
        _allFeedItems = [];
        _nextCursor = null;
        _hasMore = false;
        _loadErrorMessage = null;
      });
      _loadUserPost();
    }
  }

  @override
  void dispose() {
    _scrollController
      ..removeListener(_onScroll)
      ..dispose();
    super.dispose();
  }

  void _onScroll() {
    if (!_scrollController.hasClients) return;
    final threshold = _scrollController.position.maxScrollExtent - 200;
    if (_scrollController.offset >= threshold &&
        _hasMore &&
        !_isLoadingMore &&
        !_isLoading) {
      _loadMore();
    }
  }

  FeedItem _contentToFeedItem(Post content) {
    const feedItemType = FeedItemType.content;

    final additionalData = <String, dynamic>{};
    if (content.isRepost) {
      additionalData['isRepost'] = true;
      additionalData['originalAuthorId'] = content.originalAuthorId;
    }
    if (content.resourceProjection != null) {
      additionalData['resourceProjection'] = content.resourceProjection;
    }

    return FeedItem(
      id: content.id,
      content: content.post,
      authorId: content.authorId,
      authorUsername: content.authorUsername,
      authorAvatarUrl: content.authorAvatarUrl,
      visibility: content.settings.visibility.wireValue,
      type: feedItemType,
      createdAt: content.createdAt,
      media: content.media,
      taggedUsersPreview: content.taggedUsers.take(3).toList(),
      taggedUsersCount: content.taggedUserCount,
      isLiked: content.isLiked,
      engagement: content.engagement,
      additionalData: additionalData,
      lifecycle: content.lifecycle,
      authorLifecycle: content.authorLifecycle,
    );
  }

  Future<void> _loadUserPost() async {
    setState(() {
      _isLoading = true;
      _loadErrorMessage = null;
    });

    try {
      final contentRepository = ref.read(postRepositoryProvider);
      final logger = ref.read(loggerServiceProvider);

      logger.info(
        '📱 ProfileFeedTab: Loading content for userId: ${widget.userId}',
      );

      final result = await contentRepository.getPostsByAuthorPaged(
        widget.userId,
        limit: 20,
      );

      result.fold(
        (error) {
          logger.error('❌ ProfileFeedTab: Failed to load content - $error');
          if (mounted) {
            setState(() {
              _loadErrorMessage = _toUserFacingError(error);
            });
          }
        },
        (page) {
          logger.info(
            '✅ ProfileFeedTab: Loaded ${page.items.length} content items'
            ' (hasMore=${page.hasMore})',
          );
        },
      );

      if (result.isSuccess) {
        final page = result.data!;
        final items = page.items.map(_contentToFeedItem).toList();
        setState(() {
          _allFeedItems = items;
          _nextCursor = page.nextCursor;
          _hasMore = page.hasMore;
        });
      }
    } catch (e) {
      await ref
          .read(loggerServiceProvider)
          .error(
            'ProfileFeedTab unexpected load failure',
            extra: {'error': e.toString()},
          );
      if (mounted) {
        setState(() {
          _loadErrorMessage = _toUserFacingError(e.toString());
        });
      }
    } finally {
      if (mounted) setState(() => _isLoading = false);
    }
  }

  Future<void> _loadMore() async {
    if (_isLoadingMore || !_hasMore || _nextCursor == null) return;
    setState(() => _isLoadingMore = true);

    try {
      final contentRepository = ref.read(postRepositoryProvider);
      final result = await contentRepository.getPostsByAuthorPaged(
        widget.userId,
        limit: 20,
        cursor: _nextCursor,
      );

      if (!mounted) return;

      result.fold(
        (error) => AppSnackBar.showError(
          context,
          context.l10n.postTrashLoadMoreFailed,
        ),
        (page) {
          final newItems = page.items.map(_contentToFeedItem).toList();
          setState(() {
            _allFeedItems = [..._allFeedItems, ...newItems];
            _nextCursor = page.nextCursor;
            _hasMore = page.hasMore;
          });
        },
      );
    } catch (e) {
      debugPrint('ProfileFeedTab: load-more failed - $e');
      if (mounted) {
        AppSnackBar.showError(context, context.l10n.postTrashLoadMoreFailed);
      }
    } finally {
      if (mounted) setState(() => _isLoadingMore = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    // Use CustomScrollView for NestedScrollView compatibility
    return CustomScrollView(
      controller: _scrollController,
      slivers: [
        // Post list. Loading / error / empty are non-scrollable semantic
        // states inside this tab-cell CustomScrollView, so they use the
        // canonical bounded-tab-cell rule: hasScrollBody:false → the sliver
        // grows to max(remaining, intrinsic) and the scroll view scrolls,
        // instead of clamping the state to the leftover viewport.
        if (_isLoading)
          const SliverFillRemaining(
            hasScrollBody: false,
            child: Center(child: LoadingIndicator()),
          )
        else if (_loadErrorMessage != null)
          SliverFillRemaining(hasScrollBody: false, child: _buildErrorState())
        else if (_allFeedItems.isEmpty)
          SliverFillRemaining(
            hasScrollBody: false,
            child: _buildEmptyState(context),
          )
        else
          SliverPadding(
            padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
            sliver: SliverList(
              delegate: SliverChildBuilderDelegate((context, index) {
                final feedItem = _allFeedItems[index];
                return Consumer(
                  builder: (context, ref, _) {
                    return FeedCard(
                      item: feedItem,
                      onDeleted: () {
                        if (!mounted) return;
                        setState(() {
                          _allFeedItems = _allFeedItems
                              .where((item) => item.id != feedItem.id)
                              .toList();
                        });
                      },
                    );
                  },
                );
              }, childCount: _allFeedItems.length),
            ),
          ),
        // Load-more footer: spinner while fetching next page.
        if (_isLoadingMore)
          const SliverToBoxAdapter(
            child: Padding(
              padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
              child: Center(child: LoadingIndicator()),
            ),
          ),
      ],
    );
  }

  // Post feed now stays on the universal card renderer only.

  /// CANONICAL page-level load error (PageErrorState): safe localized copy
  /// only. `_loadErrorMessage` stays the branch signal — the text itself
  /// never reaches the screen.
  Widget _buildErrorState() {
    return PageErrorState(onRetry: () => _loadUserPost());
  }

  String _toUserFacingError(String error) {
    final trimmed = error.trim();
    if (trimmed.isEmpty) {
      return context.l10n.profileFeedRetryLater;
    }

    const safeFragments = [
      'Connection timed out',
      'Cannot reach HiShumi server',
      'Network error',
      'Please try again',
      'not found',
      '404',
    ];

    final lower = trimmed.toLowerCase();
    for (final fragment in safeFragments) {
      if (lower.contains(fragment.toLowerCase())) {
        return trimmed;
      }
    }

    return context.l10n.profileFeedRetryLater;
  }

  Widget _buildEmptyState(BuildContext context) {
    // CANONICAL collection empty: the profile published nothing yet — no
    // meaningful next action for a viewer, so no CTA.
    return EmptyState(
      icon: Icons.photo_library_outlined,
      title: context.l10n.emptyProfilePostTitle,
      subtitle: context.l10n.emptyProfilePostMessage,
    );
  }

  // OLD _viewPost removed - navigation handled by FeedCardBuilders
  // OLD like helpers removed - unified content reactions now live elsewhere.
}

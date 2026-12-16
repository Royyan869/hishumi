// Post State
// Application layer state untuk Riverpod Notifier

import 'package:freezed_annotation/freezed_annotation.dart';
import 'package:hishumi/domains/social/post/domain/entities/post.dart';

part 'post_state.freezed.dart';

// FEED OWNERSHIP LOCK (BATCH C2):
// PostState.feed removed - Post domain does not provide social timeline.
// For social timeline feed, use Home/Feed domain's feedProvider.
// For post forSale, use PostState.list with specific methods.

/// Base state untuk Post operations
@freezed
class PostState with _$PostState {
  const factory PostState.initial() = PostInitial;
  const factory PostState.loading() = PostLoading;
  const factory PostState.data(Post post) = PostData;
  const factory PostState.list(List<Post> posts) = PostList;
  const factory PostState.error(String message) = PostError;
}

/// Specific states untuk different operations
@freezed
class PostDetailState with _$PostDetailState {
  const factory PostDetailState.initial() = PostDetailInitial;
  const factory PostDetailState.loading() = PostDetailLoading;
  const factory PostDetailState.loaded(Post post) = PostDetailLoaded;
  const factory PostDetailState.error(String message) = PostDetailError;
}

@freezed
class PostListState with _$PostListState {
  const factory PostListState.initial() = PostListInitial;
  const factory PostListState.loading() = PostListLoading;
  const factory PostListState.loaded(
    List<Post> posts, {
    int? total,
    @Default(false) bool hasMore,
  }) = PostListLoaded;
  const factory PostListState.error(String message) = PostListError;
}

@freezed
class PostFormState with _$PostFormState {
  const factory PostFormState.initial() = PostFormInitial;
  const factory PostFormState.creating() = PostFormCreating;
  const factory PostFormState.updating() = PostFormUpdating;
  const factory PostFormState.success(Post post) = PostFormSuccess;
  const factory PostFormState.error(String message) = PostFormError;
}

// FeedState removed (BATCH C2): Post domain no longer provides feed state.
// For social timeline, use Home/Feed domain's FeedState from feed_state.dart.

// SearchState removed: post-domain search is served by the unified
// Search feature (features/search).

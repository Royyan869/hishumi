// Post Refactor Providers
// Presentation layer - Riverpod DI exports

// Export all application layer providers
export 'package:hishumi/domains/social/post/presentation/providers/post_notifier.dart';

// Export state classes (hide PostList to avoid conflict with Notifier)
// FEED OWNERSHIP LOCK (BATCH C2): FeedState removed - Post domain no longer provides feed
export 'package:hishumi/domains/social/post/presentation/providers/post_state.dart'
    show PostState, PostDetailState, PostListState, PostFormState;

// Re-export domain entities for convenience
export 'package:hishumi/domains/social/post/domain/entities/post.dart';

// Re-export repository interface
export 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';

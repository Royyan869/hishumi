// Post Refactor Module
// Main barrel file for post_refactor feature

// Domain Layer
export 'domain/entities/post.dart';
export 'domain/repositories/post_repository.dart';

// Data Layer - Providers (exported for cross-feature use)
// Exported via data/post_providers.dart - the clean Riverpod providers
export 'data/post_providers.dart';

// Presentation Layer - Notifier (main entry point for providers)
export 'presentation/providers/post_notifier.dart';

// Presentation Layer - State (hide PostList to avoid conflict with Notifier)
// FEED OWNERSHIP LOCK (BATCH C2): FeedState removed - Post domain no longer provides feed
export 'presentation/providers/post_state.dart'
    show PostState, PostDetailState, PostListState, PostFormState;

// Presentation Layer - Screens
export 'presentation/screens/post_detail_screen.dart' show PostDetailScreen;
export 'presentation/screens/post_trash_screen.dart' show PostTrashScreen;
export 'presentation/screens/create_post_screen.dart' show CreatePostScreen;

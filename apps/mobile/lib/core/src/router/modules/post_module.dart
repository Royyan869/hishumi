import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/domains/social/comment/comment.dart';
import 'package:hishumi/domains/social/post/post.dart';

import 'base_module.dart';

/// PostModule untuk universal Post creation and detail surfaces
///
/// Module ini mengelola routes untuk:
/// - Post detail view
/// - Discussion/Comment surface (full screen)
/// - Post creation (universal composer)
/// - Post management
class PostModule extends BaseModule {
  @override
  String get moduleName => 'PostModule';

  @override
  List<GoRoute> get routes => [
    // Post detail route (works for universal content rows)
    GoRoute(
      path: '/post/:postId',
      name: 'post-detail',
      builder: (context, state) {
        final postId = state.pathParameters['postId'] ?? '';
        return PostDetailScreen(postId: postId);
      },
    ),

    // Discussion/Comment route - full screen comment surface
    // This is the canonical V1 discussion surface for all content
    GoRoute(
      path: '/comment/post/:postId',
      name: 'post-discussion',
      builder: (context, state) {
        final postId = state.pathParameters['postId'] ?? '';
        // Optional query parameters for context
        final postTitle = state.uri.queryParameters['title'];
        return DiscussionScreen(postId: postId, contentTitle: postTitle);
      },
    ),

    // Create content route
    GoRoute(
      path: '/create/post',
      name: 'create-post',
      pageBuilder: (context, state) {
        return MaterialPage(
          key: state.pageKey,
          name: 'create-post',
          child: const CreatePostScreen(),
        );
      },
    ),
  ];

  @override
  Future<void> initialize() async {
    try {
      // TODO: Register repositories dan use cases ketika sudah ready
      // For now, just mark as initialized
    } catch (e) {
      rethrow;
    }
  }

  @override
  void registerRoutes(List<GoRoute> mainRoutes) {
    mainRoutes.addAll(routes);
  }

  @override
  void dispose() {
    // Cleanup resources if needed
  }
}

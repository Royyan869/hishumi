/// Post Data Providers - Riverpod providers for post data layer
///
/// This file provides all data dependencies for the post feature using pure Riverpod.
/// Replaces the GetIt-based PostApiDI dependency injection.
///
/// MIGRATION STATUS: Migrated from post_api_di.dart (GetIt) to Riverpod
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/data/post_repository_impl.dart';
import 'package:hishumi/domains/social/post/data/remote/post_api_datasource.dart';
import 'package:hishumi/domains/social/post/domain/repositories/post_repository.dart';

// =============================================================================
// DATASOURCE PROVIDERS
// =============================================================================

/// Post API Datasource Provider
final postApiDatasourceProvider = Provider<PostApiDatasource>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  return PostApiDatasource(apiClient);
});

// =============================================================================
// REPOSITORY PROVIDERS
// =============================================================================

/// Post Repository Provider
///
/// Provides the API implementation of PostRepository.
/// This replaces the GetIt-based PostApiDI.postRepository.
///
/// MIGRATION: Previously accessed via `PostApiDI.postRepository` or `sl<PostRepository>()`
final postRepositoryProvider = Provider<PostRepository>((ref) {
  final datasource = ref.watch(postApiDatasourceProvider);
  final apiClient = ref.watch(apiClientProvider);
  return PostRepositoryImpl(datasource, apiClient);
});

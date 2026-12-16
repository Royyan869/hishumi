/// Follow Use Case Providers - Riverpod providers for follow domain use cases
///
/// This file provides the active follow/unfollow use case dependencies for
/// the follow feature using pure Riverpod.
///
/// MIGRATION STATUS: Migrated from GetIt ServiceLocator to Riverpod.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/use_cases/follow_user_use_case.dart';
import 'package:hishumi/domains/social/follow/domain/use_cases/unfollow_user_use_case.dart';

// Re-exports for use cases and their parameter classes
export 'package:hishumi/domains/social/follow/domain/use_cases/follow_user_use_case.dart'
    show FollowUserUseCase, FollowUserParams;
export 'package:hishumi/domains/social/follow/domain/use_cases/unfollow_user_use_case.dart'
    show UnfollowUserUseCase, UnfollowUserParams;
export 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart'
    show IFollowRepository;

// =============================================================================
// USE CASE PROVIDERS
// =============================================================================

/// Follow User Use Case Provider
///
/// Provides the use case for following users.
/// BATCH N2: Notification trigger removed - follow notifications are backend-only.
final followUserUseCaseProvider = Provider<FollowUserUseCase>((ref) {
  final repository = ref.watch(followRepositoryProvider);
  return FollowUserUseCase(repository);
});

/// Unfollow Use Case Provider
final unfollowUserUseCaseProvider = Provider<UnfollowUserUseCase>((ref) {
  final repository = ref.watch(followRepositoryProvider);
  return UnfollowUserUseCase(repository);
});

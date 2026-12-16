/// Follow Stream Providers - Riverpod stream providers for real-time follow data
///
/// This file provides stream providers for real-time follow data using pure Riverpod.
/// Replaces the GetIt-based ServiceLocator pattern.
///
/// MIGRATION STATUS: Migrated from ServiceLocator to followRepositoryProvider
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/social/follow/data/follow_providers.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_entity.dart';

/// Stream provider untuk followers real-time.
///
/// LIFETIME: the consuming screen's `ref.watch` owns the entry. `autoDispose`
/// tears the underlying stream down (which closes the repository's broadcast
/// controller via its `onCancel`) the moment no surface listens.
///
/// MENGAPA `ref.keepAlive()` DIBUNUH: an unconditional keepAlive on a
/// `StreamProvider.autoDispose.family` with no `close()` makes EVERY profile
/// ever opened a permanently-subscribed key. The repository then holds one
/// broadcast controller per `followers_<userId>` for the whole session, and
/// realtime `user.graph.changed` reconciliation re-reads all of them — so the
/// cost of one follow event grows with how many profiles the user has visited.
final followersStreamProvider = StreamProvider.autoDispose
    .family<List<FollowableUser>, String>((ref, userId) {
      final repository = ref.watch(followRepositoryProvider);
      return repository.watchFollowers(userId);
    });

/// Stream provider untuk following real-time. Same lifetime rule as
/// [followersStreamProvider].
final followingStreamProvider = StreamProvider.autoDispose
    .family<List<FollowableUser>, String>((ref, userId) {
      final repository = ref.watch(followRepositoryProvider);
      return repository.watchFollowing(userId);
    });

/// Stream provider untuk follow stats real-time (profile header).
/// Same lifetime rule as [followersStreamProvider].
final followStatsStreamProvider = StreamProvider.autoDispose
    .family<FollowStats, String>((ref, userId) {
      final repository = ref.watch(followRepositoryProvider);
      return repository.watchFollowStats(userId);
    });

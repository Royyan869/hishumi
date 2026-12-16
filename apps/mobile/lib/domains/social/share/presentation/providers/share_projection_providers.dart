/// Providers for the canonical share-composer projection preview.
///
/// The composer's preview is NOT composed locally: it is the backend's
/// canonical `ResourceProjection` envelope for the target identity, fetched
/// with the authenticated viewer. This is the same envelope Feed, chat and
/// comments render, so the preview and the published card cannot disagree.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';
import '../../domain/entities/share_target.dart';
import 'share_providers.dart';

/// Fetches the canonical projection for a share target.
///
/// A fetch FAILURE surfaces as an [AsyncError] (the widget renders a retryable
/// error state); a TOMBSTONE arrives as normal data, because an unavailable
/// target is a valid answer, not an error. The two must never be conflated.
final shareProjectionProvider = FutureProvider.autoDispose
    .family<ResourceProjection, ShareTarget>((ref, target) async {
      final repository = ref.watch(shareRepositoryProvider);
      final result = await repository.fetchResourceProjection(target: target);
      return result.fold(
        (error) => throw Exception(error),
        (projection) => projection,
      );
    });

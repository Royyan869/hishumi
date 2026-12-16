import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/user/preference/saved_item/data/repositories/saved_item_repository_provider.dart';
import 'package:hishumi/domains/user/preference/saved_item/models/saved_item_model.dart';

/// List seam. Returns [Result]: [Result.success] carries the backend list,
/// [Result.error] carries HTTP/envelope/parse failures with code + status.
/// Callers must branch on all four states (loading / AsyncValue.error /
/// data-success / data-error) — an error is never folded into an empty list.
final savedItemsProvider =
    FutureProvider.family<Result<List<SavedItemModel>>, String>((
      ref,
      userId,
    ) async {
      if (userId.isEmpty) return Result.success(const <SavedItemModel>[]);
      final repository = ref.watch(savedItemRepositoryProvider);
      return repository.getSavedItems();
    });

/// Count seam. Same [Result] contract: an error is never folded into `0`.
final savedItemsCountProvider = FutureProvider.family<Result<int>, String>((
  ref,
  userId,
) async {
  if (userId.isEmpty) return Result.success(0);
  final repository = ref.watch(savedItemRepositoryProvider);
  return repository.getSavedItemsCount();
});

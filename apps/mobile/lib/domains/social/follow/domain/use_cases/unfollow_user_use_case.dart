import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/follow/domain/entities/follow_failure.dart';
import 'package:hishumi/domains/social/follow/domain/repositories/i_follow_repository.dart';

class UnfollowUserParams {
  final String followerId;
  final String followingId;

  const UnfollowUserParams({
    required this.followerId,
    required this.followingId,
  });
}

class UnfollowUserUseCase {
  final IFollowRepository _repository;

  const UnfollowUserUseCase(this._repository);

  Future<Result<bool>> execute(UnfollowUserParams params) async {
    if (params.followerId == params.followingId) {
      return Result.error(FollowFailure.cannotUnfollowSelf.name);
    }

    final result = await _repository.unfollowUser(
      followerId: params.followerId,
      followingId: params.followingId,
    );

    return result;
  }
}

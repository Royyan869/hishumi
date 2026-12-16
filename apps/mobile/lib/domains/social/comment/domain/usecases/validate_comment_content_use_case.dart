import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';

/// Validate Comment Post Use Case
///
/// **DOMAIN:** Social - Comment domain
/// **RESPONSIBILITY:** Validate comment content before creation
/// **BOUNDARY:** Encapsulates all comment validation business rules
class ValidateCommentPostUseCase {
  final CommentRepository _repository;

  ValidateCommentPostUseCase(this._repository);

  /// Execute the use case.
  ///
  /// Validates comment content: must not be empty, must pass length check.
  Future<Result<void>> call({required String content}) async {
    if (content.trim().isEmpty) {
      return Result.error('Comment must have content');
    }

    final validationResult = await _repository.validatePost(content);
    if (validationResult.isError) {
      return Result.error(validationResult.error ?? 'Post validation failed');
    }

    return Result.success(null);
  }
}

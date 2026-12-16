import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';

/// Remote Data Source for Comment API operations
///
/// Handles HTTP calls to Go backend API.
/// All Firebase/HTTP calls isolated to this layer.
class CommentApiDatasource extends BaseApiRepository {
  static const String _contentBasePath = '/posts';

  CommentApiDatasource(super.apiClient, {super.logger});

  /// Create a commerce reference comment on a content
  /// POST /posts/{postId}/comments/reference
  ///
  /// Requires Idempotency-Key header for safe retries.
  Future<Result<CommentDto>> createCommerceReferenceComment({
    required String postId,
    required CreateCommerceReferenceCommentDto request,
    required String idempotencyKey,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '$_contentBasePath/$postId/comments/reference',
        data: request.toJson(),
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (data) => CommentDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Create a new normal comment.
  /// POST /posts/{postId}/comments
  ///
  /// [idempotencyKey] identifies the logical creation attempt and is reused
  /// verbatim for any retry of that attempt (C-IPC). The target lives in the
  /// route, not in the payload.
  Future<Result<CommentDto>> createComment(
    String postId,
    CreateCommentDto request, {
    required String idempotencyKey,
  }) async {
    return executeRequest(
      () => apiClient.post(
        '$_contentBasePath/$postId/comments',
        data: request.toJson(),
        options: Options(headers: {'Idempotency-Key': idempotencyKey}),
      ),
      parser: (data) => CommentDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// List comments for a content with cursor-based pagination
  /// GET /posts/{postId}/comments
  Future<Result<ListCommentsDto>> listPostComments({
    required String postId,
    int limit = 20,
    String? cursor,
  }) async {
    final queryParams = <String, dynamic>{'limit': limit};
    if (cursor != null) {
      queryParams['cursor'] = cursor;
    }

    return executeRequest(
      () => apiClient.get(
        '$_contentBasePath/$postId/comments',
        queryParameters: queryParams,
      ),
      parser: (data) => ListCommentsDto.fromJson(data as Map<String, dynamic>),
    );
  }

  /// Delete a comment
  /// DELETE /comments/{commentId}
  ///
  /// Void request: the backend answers `{success:true,data:null}` on purpose
  /// (`SuccessWithMessage` with nil data), so this MUST go through
  /// [executeVoidRequest]. Routing it through `executeRequest` treats that
  /// canonical void shape as an `EMPTY_DATA` contract violation and reports
  /// a successful delete as a failure.
  Future<Result<void>> deleteComment(String commentId) async {
    return executeVoidRequest(() => apiClient.delete('/comments/$commentId'));
  }

  /// Update a comment body and its full occurrence set.
  /// PUT /comments/{commentId}
  ///
  /// `mentions` is always serialized (possibly empty) because the backend
  /// treats an explicit empty array as "clear every occurrence".
  Future<Result<CommentDto>> updateComment({
    required String commentId,
    required UpdateCommentDto request,
  }) async {
    return executeRequest(
      () => apiClient.put('/comments/$commentId', data: request.toJson()),
      parser: (data) => CommentDto.fromJson(data as Map<String, dynamic>),
    );
  }
}

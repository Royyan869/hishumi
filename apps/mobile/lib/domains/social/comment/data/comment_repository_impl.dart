import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/core/src/interfaces/services/i_logger_service.dart';
import 'package:hishumi/domains/social/comment/data/dto/comment_dto.dart';
import 'package:hishumi/domains/social/comment/data/mappers/comment_mapper.dart';
import 'package:hishumi/domains/social/comment/data/remote/comment_api_datasource.dart';
import 'package:hishumi/domains/social/comment/domain/entities/comment.dart';
import 'package:hishumi/domains/social/comment/domain/repositories/comment_repository.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/core/services/blurhash_cache_service.dart';
import 'package:hishumi/shared/entities/mention_occurrence.dart';

/// API-based implementation of CommentRepository
///
/// All external API/Firebase calls isolated to this layer.
/// Consumes the canonical cursor endpoint GET /posts/:id/comments.
class CommentRepositoryImpl implements CommentRepository {
  final CommentApiDatasource _datasource;
  final ILoggerService? _logger;

  CommentRepositoryImpl(this._datasource, {ILoggerService? logger})
    : _logger = logger;

  @override
  Future<Result<CommentPage>> getComments({
    required String targetId,
    required CommentTargetType targetType,
    String? cursor,
    int limit = 20,
  }) async {
    _logger?.info(
      'Getting comments for $targetType: $targetId (cursor: ${cursor ?? 'null'})',
    );

    // C-CURSOR — canonical GET /posts/:id/comments (created_at ASC).
    final result = await _datasource.listPostComments(
      postId: targetId,
      limit: limit,
      cursor: cursor,
    );

    return result.fold(
      (error) => Result.error(error),
      (response) => Result.success(
        CommentPage(
          comments: CommentMapper.toEntityList(response.comments),
          nextCursor: response.nextCursor,
        ),
      ),
    );
  }

  @override
  Future<Result<Comment>> createComment({
    required String targetId,
    required CommentTargetType targetType,
    required String content,
    required String idempotencyKey,
    String? parentId,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) async {
    _logger?.info('Creating comment on $targetType: $targetId');

    final mediaDtos = await _mapMediaUrlsToDtos(mediaUrls);

    final request = CreateCommentDto(
      content: content,
      parentId: parentId,
      media: mediaDtos.isEmpty ? null : mediaDtos,
      mentions: mentions,
    );

    final result = await _datasource.createComment(
      targetId,
      request,
      idempotencyKey: idempotencyKey,
    );

    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(CommentMapper.toEntity(dto)),
    );
  }

  @override
  Future<Result<Comment>> createCommerceReferenceComment({
    required String postId,
    required String resourceType,
    required String resourceId,
    required String idempotencyKey,
    String? body,
    List<String> mediaUrls = const [],
    List<MentionOccurrence> mentions = const [],
  }) async {
    _logger?.info(
      'Creating commerce reference comment on content: $postId, resourceType: $resourceType, resourceId: $resourceId',
    );

    final mediaDtos = await _mapMediaUrlsToDtos(mediaUrls);

    final request = CreateCommerceReferenceCommentDto(
      resourceReference: ResourceReferenceRequest(
        resourceType: resourceType,
        resourceId: resourceId,
      ),
      body: body,
      media: mediaDtos.isEmpty ? null : mediaDtos,
      mentions: mentions,
    );

    final result = await _datasource.createCommerceReferenceComment(
      postId: postId,
      request: request,
      idempotencyKey: idempotencyKey,
    );

    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(CommentMapper.toEntity(dto)),
    );
  }

  @override
  Future<Result<bool>> deleteComment(String commentId) async {
    _logger?.info('Deleting comment: $commentId');

    final result = await _datasource.deleteComment(commentId);

    // map (not fold): the error branch must forward the backend's
    // errorCode/statusCode/errorDetails so call sites can branch on the
    // machine-readable code instead of free-text message matching.
    return result.map((_) => true);
  }

  @override
  Future<Result<Comment>> updateComment({
    required String commentId,
    required String body,
    List<MentionOccurrence> mentions = const [],
  }) async {
    _logger?.info('Updating comment: $commentId');
    final result = await _datasource.updateComment(
      commentId: commentId,
      request: UpdateCommentDto(body: body, mentions: mentions),
    );
    return result.fold(
      (error) => Result.error(error),
      (dto) => Result.success(CommentMapper.toEntity(dto)),
    );
  }

  @override
  Future<Result<bool>> validatePost(String content) async {
    try {
      if (content.trim().isEmpty) {
        return Result.error('Post cannot be empty');
      }

      if (content.length > 2000) {
        return Result.error('Post is too long (max 2000 characters)');
      }

      return Result.success(true);
    } catch (e) {
      _logger?.error('Error validating content: $e');
      return Result.error(ApiFailure.unknown.name);
    }
  }

  Future<List<CommentCreateMediaDto>> _mapMediaUrlsToDtos(
    List<String> urls,
  ) async {
    final dtos = <CommentCreateMediaDto>[];
    for (int i = 0; i < urls.length; i++) {
      final url = urls[i].trim();
      if (url.isEmpty) continue;
      final isVideo = MediaUploadOrchestrator.isVideoUrl(url);
      // Derive storageKey from URL last segment; fallback to url
      final uri = Uri.tryParse(url);
      final storageKey = uri != null && uri.pathSegments.isNotEmpty
          ? uri.pathSegments.last
          : url;
      // Blurhash rides from the upload-time client cache (readUrl-keyed);
      // absent (video/legacy) stays null and renders the static mat.
      final blurhash = isVideo
          ? null
          : await BlurhashCacheService.instance.getBlurhash(url);
      dtos.add(
        CommentCreateMediaDto(
          storageKey: storageKey,
          mediaUrl: url,
          mediaType: isVideo ? 'video' : 'image',
          position: i,
          blurhash: blurhash,
        ),
      );
    }
    return dtos;
  }
}

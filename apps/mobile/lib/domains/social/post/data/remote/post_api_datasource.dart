// Post API Datasource
// HTTP operations for Post domain - isolasi ApiClient

import 'package:dio/dio.dart';
import 'package:hishumi/core/api/api.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';

/// Post API Datasource
///
/// Menangani semua HTTP operations ke backend API.
/// Isolasi dari domain logic - hanya handle request/response.
class PostApiDatasource {
  final ApiClient _apiClient;

  PostApiDatasource(this._apiClient);

  // ==========================================================================
  // Post CRUD Operations
  // ==========================================================================

  /// Create new post.
  ///
  /// [idempotencyKey] is the stable creation-intent identity — the SAME key
  /// is reused on every retry of one intent. The backend requires this header
  /// and deduplicates creates on it.
  ///
  /// Envelope handling (ApiClient treats non-401 4xx as success):
  /// - `success:false` + `error` → throw [StructuredApiException] carrying
  ///   the machine-readable `error.code` (e.g. MEDIA_STAGING_EXPIRED,
  ///   IDEMPOTENCY_CONFLICT). This is a PROVEN server rejection — the caller
  ///   knows the post was NOT created.
  /// - 2xx `success:true` WITHOUT `data` (empty body, intermediary response,
  ///   version skew) → throw FormatException: the wire gave no post and the
  ///   outcome is UNKNOWN. Callers treat this throw as "unknown server
  ///   outcome": the post may already exist (same idempotency key replays,
  ///   never forks), so the failure must never be misread as proof the post
  ///   was not saved.
  ///
  /// The old behaviour folded both cases into one FormatException, which is
  /// what made real backend rejections (400 BAD_REQUEST, missing caption,
  /// staging expiry) look like mysterious `create ...` parse anomalies.
  Future<PostDto> createPost(
    CreatePostDto request, {
    String? idempotencyKey,
  }) async {
    final response = await _apiClient.post(
      '/posts',
      data: request.toJson(),
      options: Options(headers: {'Idempotency-Key': idempotencyKey}),
    );
    final body = response.data;
    final envelope = body is Map<String, dynamic> ? body : null;
    final success = envelope?['success'] as bool? ?? true;
    if (!success) {
      final error = envelope?['error'];
      final code = error is Map<String, dynamic>
          ? error['code'] as String?
          : null;
      final message = error is Map<String, dynamic>
          ? (error['message'] as String? ?? 'POST_CREATE_FAILED')
          : (envelope?['message'] as String? ?? 'POST_CREATE_FAILED');
      throw StructuredApiException(
        message: message,
        code: code,
        details:
            error is Map<String, dynamic> &&
                error['details'] is Map<String, dynamic>
            ? Map<String, dynamic>.from(error['details'] as Map)
            : null,
      );
    }
    final data = envelope?['data'];
    if (data is! Map<String, dynamic>) {
      throw FormatException(
        'POST_CREATE_INVALID_RESPONSE (status=${response.statusCode})',
      );
    }
    return PostDto.fromJson(data);
  }

  /// Get single post by ID
  Future<PostDto> getPostById(String postId) async {
    final response = await _apiClient.get('/posts/$postId');
    return PostDto.fromJson(response.data['data']);
  }

  /// Get the full independent Tag People list for one Post.
  Future<List<TaggedUserDto>> getPostTaggedUsers(String postId) async {
    final response = await _apiClient.get('/posts/$postId/tagged-users');
    final payload = response.data['data'];
    if (payload is! Map<String, dynamic>) {
      return const [];
    }
    final raw = payload['data'];
    if (raw is! List) {
      return const [];
    }
    return raw
        .whereType<Map<String, dynamic>>()
        .map(TaggedUserDto.fromJson)
        .toList();
  }

  /// Get list of posts with filters
  Future<List<PostDto>> getPosts({
    String? status,
    String? visibility,
    String? city,
    String? province,
    int? limit,
    int? offset,
  }) async {
    final params = <String, dynamic>{};
    if (status != null) params['status'] = status;
    if (visibility != null) params['visibility'] = visibility;
    if (city != null) params['city'] = city;
    if (province != null) params['province'] = province;
    if (limit != null) params['limit'] = limit;
    if (offset != null) params['offset'] = offset;

    final response = await _apiClient.get('/posts', queryParameters: params);

    final List<dynamic> data = response.data['data'] ?? [];
    return data.map((json) => PostDto.fromJson(json)).toList();
  }

  /// Get user's posts — cursor-paginated (C3A canonical route).
  ///
  /// Calls GET /users/:id/posts with cursor-based pagination.
  /// [cursor] is opaque; pass the [UserPostPageDto.nextCursor] from the
  /// prior response verbatim. Omit on the first fetch.
  Future<UserPostPageDto> getUserPosts(
    String userId, {
    int limit = 20,
    String? cursor,
  }) async {
    final params = <String, dynamic>{'limit': limit};
    if (cursor != null) params['cursor'] = cursor;

    final response = await _apiClient.get(
      '/users/$userId/posts',
      queryParameters: params,
    );

    return UserPostPageDto.fromJson(
      response.data['data'] as Map<String, dynamic>,
    );
  }

  /// Update post
  Future<PostDto> updatePost(String postId, UpdatePostDto request) async {
    final response = await _apiClient.put(
      '/posts/$postId',
      data: request.toJson(),
    );
    return PostDto.fromJson(response.data['data']);
  }

  /// Delete post (moves it to the owner's Trash)
  Future<void> deletePost(String postId) async {
    await _apiClient.delete('/posts/$postId');
  }

  // ==========================================================================
  // Owner Trash
  // ==========================================================================

  /// Get the authenticated user's Trash (owner-scoped by the backend token).
  Future<TrashPostPageDto> getTrashPosts({
    int limit = 20,
    String? cursor,
  }) async {
    final params = <String, dynamic>{'limit': limit};
    if (cursor != null) params['cursor'] = cursor;

    final response = await _apiClient.get(
      '/me/posts/trash',
      queryParameters: params,
    );

    return TrashPostPageDto.fromJson(
      response.data['data'] as Map<String, dynamic>,
    );
  }

  /// Restore one owner-deleted Post within the 30-day window.
  Future<void> restorePost(String postId) async {
    await _apiClient.post('/posts/$postId/restore');
  }

  /// Permanently delete one Post from the owner's Trash.
  Future<void> deletePostPermanently(String postId) async {
    await _apiClient.delete('/posts/$postId/permanent');
  }

  // ==========================================================================
  // Feed & Discovery
  // ==========================================================================

  /// Get trending posts
  Future<PostPageDto> getTrendingPosts({int limit = 20, String? cursor}) async {
    final params = <String, dynamic>{'limit': limit};
    if (cursor != null) params['cursor'] = cursor;
    final response = await _apiClient.get(
      '/posts/trending',
      queryParameters: params,
    );
    return PostPageDto.fromJson(response.data['data'] as Map<String, dynamic>);
  }

  // ==========================================================================
  // Engagement Operations
  // ==========================================================================

  // Note: View tracking is handled by backend automatically via GET /posts/:id
  // No explicit incrementViewCount needed
}

// Share Repository API Implementation
// Implements ShareRepository using Go Backend API

import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/chat/chat/data/dto/chat_resource_occurrence_request.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';
import 'package:hishumi/domains/social/share/data/datasources/share_api_datasource.dart';
import 'package:hishumi/domains/social/share/data/remote/native_share_service.dart';
import 'package:hishumi/domains/social/share/domain/domain.dart';
import 'package:hishumi/domains/social/share/domain/entities/share_eligibility.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

/// Share Repository API Implementation
///
/// Menggunakan ShareApiDatasource untuk Go Backend API operations.
/// Native share tetap menggunakan NativeShareService (OS-level).
/// Share to Chat dikirim melalui [ChatRepository] canonical dengan
/// `share_to_chat` resource occurrence (identity only).
class ShareRepositoryApi implements ShareRepository {
  final ShareApiDatasource _datasource;
  final NativeShareService _nativeShareService;
  final ChatRepository _chatRepository;

  ShareRepositoryApi({
    required ShareApiDatasource datasource,
    required NativeShareService nativeShareService,
    required ChatRepository chatRepository,
  }) : _datasource = datasource,
       _nativeShareService = nativeShareService,
       _chatRepository = chatRepository;

  // ==========================================================================
  // Error Handling Helper
  // ==========================================================================

  String _mapApiError(Object error) {
    if (error is ApiException) {
      return error.message;
    }
    return ShareFailure.unknown.name;
  }

  // ==========================================================================
  // Repository Interface Implementation
  // ==========================================================================

  @override
  Future<Result<ShareResult>> shareViaExternal({
    required ShareTarget target,
    required ShareDestinationType destination,
    required String shareText,
  }) async {
    // Validate destination
    if (_isInternalDestination(destination)) {
      return Result.error(ShareFailure.internalDestination.name);
    }

    // Public-only distribution rule at the repository authority: covers copy
    // link, native share sheet and every external destination. The backend is
    // still authoritative; this prevents ever minting a share URL/text for a
    // non-public Post. Non-Post targets (For Sale/Auction/Profile) are exempt.
    if (!canShare(target)) {
      return Result.error(ShareFailure.shareOriginalNotPublic.name);
    }

    // Route to appropriate native share method
    final result = await _routeToNativeService(target, destination, shareText);

    return result.fold(
      (error) => Result.error(error),
      (success) => success
          ? Result.success(ShareResult.success(destination))
          : Result.success(
              ShareResult.failure(destination, ShareFailure.shareFailed.name),
            ),
    );
  }

  @override
  Future<Result<String>> shareAsPost({
    required ShareTarget target,
    String? caption,
  }) async {
    // THE public-only distribution rule, enforced at the repository authority
    // for every channel. The backend remains the final authority.
    if (!canShareAsPost(target)) {
      return Result.error(ShareFailure.repostOriginalNotPublic.name);
    }

    // Validation
    if (caption != null && caption.trim().isEmpty) {
      return Result.error(ShareFailure.captionEmpty.name);
    }

    if (caption != null && caption.length > 5000) {
      return Result.error(ShareFailure.captionTooLong.name);
    }

    try {
      // Single canonical path for ALL share types.
      // All shares go through POST /shares with target_type + target_id.
      // Attribution and preview data are server-derived, never client-supplied.
      final content = caption?.trim().isEmpty ?? true ? '' : caption!.trim();

      // Map ExternalShareType to backend ShareTargetType
      final backendTargetType = _mapToBackendTargetType(target.type);

      final response = await _datasource.createShare(
        targetType: backendTargetType,
        targetId: target.id,
        caption: content.isEmpty ? null : content,
      );

      final postId = response['id'] as String?;
      if (postId == null || postId.isEmpty) {
        return Result.error(ShareFailure.postIdMissing.name);
      }

      return Result.success(postId);
    } on ApiException catch (e) {
      // Backend is authoritative. The specific Public-only rejection gets a
      // typed, localizable identity; EVERY other error (including other 403s
      // such as EMAIL_VERIFICATION_REQUIRED or a generic FORBIDDEN) keeps its
      // existing handling and message. Never collapse all 403s into this one.
      if (e.code == repostOriginalNotPublic) {
        return Result.error(
          ShareFailure.repostOriginalNotPublic.name,
          code: e.code,
          statusCode: e.statusCode,
        );
      }
      return Result.error(
        e.message,
        code: e.code,
        statusCode: e.statusCode,
      );
    } catch (e) {
      return Result.error(_mapApiError(e));
    }
  }

  @override
  Future<Result<ShareResult>> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    // Same public-only rule for the chat channel (backend enforces it too).
    if (!canShareToChat(target)) {
      return Result.error(ShareFailure.shareOriginalNotPublic.name);
    }

    // Single shared flow for all four object types: the wire type mapping
    // lives on ExternalShareType, so content/for_sale/auction/profile share
    // one implementation. Identity only — no title, image, price or preview
    // is ever sent; the server builds display data from the source domain.
    final ChatResourceOccurrenceRequest occurrence;
    try {
      occurrence = _buildShareOccurrence(target);
    } on FormatException {
      return Result.error(ShareFailure.invalidTarget.name);
    }

    try {
      final result = await _chatRepository.sendMessage(
        chatId: roomId,
        senderId: senderId,
        senderName: senderName,
        content: message ?? '',
        resourceOccurrence: occurrence,
      );

      return result.fold(
        (error) => _mapChatSendError(error, result.errorCode),
        (_) => Result.success(
          ShareResult.success(ShareDestinationType.sendToChat),
        ),
      );
    } catch (e) {
      return Result.error(_mapApiError(e));
    }
  }

  /// Chat-send error mapping. ONLY the canonical public-only rejection gets a
  /// typed, localizable failure; every other error (including other 403s)
  /// keeps its existing message and handling.
  Result<ShareResult> _mapChatSendError(String error, String? code) {
    if (code == shareOriginalNotPublic) {
      return Result.error(ShareFailure.shareOriginalNotPublic.name);
    }
    return Result.error(error);
  }

  @override
  Future<Result<ShareResult>> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    // Same public-only rule for the atomic direct-message chat path.
    if (!canShareToChat(target)) {
      return Result.error(ShareFailure.shareOriginalNotPublic.name);
    }

    // Same identity-only share_to_chat occurrence as the room path. The
    // atomic direct-message endpoint resolves (or creates in the same
    // transaction as the message) the pair room server-side — selecting a
    // recipient never eagerly persists an empty room.
    final ChatResourceOccurrenceRequest occurrence;
    try {
      occurrence = _buildShareOccurrence(target);
    } on FormatException {
      return Result.error(ShareFailure.invalidTarget.name);
    }

    try {
      final result = await _chatRepository.sendDirectMessage(
        otherUserId: userId,
        senderId: senderId,
        senderName: senderName,
        content: message ?? '',
        resourceOccurrence: occurrence,
      );

      // The response carries the canonical sent-message plus the room the
      // share landed in. The room surfaces in the Messages list through the
      // canonical chat-list authorities (room-created WS event merge /
      // next list load) — same contract treatment as the room path, which
      // also folds the wire response into ShareResult.
      return result.fold(
        (error) => _mapChatSendError(error, result.errorCode),
        (_) => Result.success(
          ShareResult.success(ShareDestinationType.sendToChat),
        ),
      );
    } catch (e) {
      return Result.error(_mapApiError(e));
    }
  }

  @override
  Future<Result<ResourceProjection>> fetchResourceProjection({
    required ShareTarget target,
  }) async {
    try {
      final payload = await _datasource.fetchResourceProjection(
        targetType: _mapToBackendTargetType(target.type),
        targetId: target.id,
      );
      return Result.success(ResourceProjection.fromJson(payload));
    } on ApiException catch (e) {
      return Result.error(e.message);
    } catch (e) {
      return Result.error(_mapApiError(e));
    }
  }

  /// Build the identity-only `share_to_chat` resource occurrence for [target].
  ///
  /// Throws [FormatException] when the target id is not a canonical UUID;
  /// callers surface that as an 'Invalid share target' failure before any
  /// network call.
  ChatResourceOccurrenceRequest _buildShareOccurrence(ShareTarget target) {
    return ChatResourceOccurrenceRequest(
      operation: ChatResourceOccurrenceOperation.shareToChat,
      resourceType: ChatResourceOccurrenceResourceType.fromWire(
        target.type.wireTargetType,
      ),
      resourceId: target.id,
    );
  }

  // ==========================================================================
  // Private Helpers
  // ==========================================================================

  bool _isInternalDestination(ShareDestinationType destination) {
    return destination == ShareDestinationType.shareToFeed ||
        destination == ShareDestinationType.sendToChat;
  }

  Future<Result<bool>> _routeToNativeService(
    ShareTarget target,
    ShareDestinationType destination,
    String shareText,
  ) async {
    switch (destination) {
      case ShareDestinationType.whatsapp:
        return _nativeShareService.shareToWhatsApp(text: shareText);

      case ShareDestinationType.telegram:
        return _nativeShareService.shareToTelegram(text: shareText);

      case ShareDestinationType.instagram:
        if (target.imageUrl == null) {
          return Result.error(ShareFailure.imageRequired.name);
        }
        return _nativeShareService.shareToInstagramStory(
          imageUrl: target.imageUrl!,
        );

      case ShareDestinationType.copyLink:
        return _nativeShareService.copyToClipboard(text: target.publicShareUrl);

      case ShareDestinationType.email:
        return _nativeShareService.shareViaEmail(
          subject: target.title,
          body: shareText,
        );

      case ShareDestinationType.more:
        return _nativeShareService.shareViaDialog(
          text: shareText,
          subject: target.title,
        );

      case ShareDestinationType.shareToFeed:
        return Result.error(ShareFailure.internalDestination.name);

      case ShareDestinationType.sendToChat:
        return Result.error(ShareFailure.internalDestination.name);
    }
  }

  /// Map mobile ExternalShareType to backend ShareTargetType.
  String _mapToBackendTargetType(ExternalShareType type) {
    switch (type) {
      case ExternalShareType.post:
        return 'post';
      case ExternalShareType.forSale:
        return 'for_sale';
      case ExternalShareType.auction:
        return 'auction';
      case ExternalShareType.profile:
        return 'profile';
    }
  }
}

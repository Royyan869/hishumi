// Share Notifier

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import '../../domain/domain.dart';
import 'share_state.dart';
import 'share_providers.dart'; // Import shareRepositoryProvider

/// Notifier for share operations
/// Presentation layer - orchestrates use cases, replaces UseCase classes
class ShareNotifier extends Notifier<ShareState> {
  @override
  ShareState build() {
    return const ShareInitial();
  }

  /// Reset state to initial
  void reset() {
    state = const ShareInitial();
  }

  /// Share content via external platform (WhatsApp, Telegram, etc.)
  Future<void> shareViaExternal({
    required ShareTarget target,
    required ShareDestinationType destination,
    required String shareText,
  }) async {
    state = const ShareLoading();

    final repository = ref.read(shareRepositoryProvider);

    final result = await repository.shareViaExternal(
      target: target,
      destination: destination,
      shareText: shareText,
    );

    result.fold(
      (error) => state = ShareError(error),
      (shareResult) => state = ShareSuccess(result: shareResult),
    );
  }

  /// Share an object to the feed (Share to Feed)
  /// Returns the created post ID or null if failed
  /// The caller is authenticated via token; no author ID is passed.
  Future<String?> shareAsPost({
    required ShareTarget target,
    String? caption,
  }) async {
    state = const ShareLoading();

    final repository = ref.read(shareRepositoryProvider);

    final result = await repository.shareAsPost(
      target: target,
      caption: caption,
    );

    String? postId;

    result.fold((error) => state = ShareError(error), (createdPostId) {
      postId = createdPostId;
      state = ShareSuccess(
        result: ShareResult.success(ShareDestinationType.shareToFeed),
      );
    });

    return postId;
  }

  /// Send an object to a HISHUMI chat room (Share to Chat).
  /// Returns true only after the backend persists the message.
  Future<bool> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    state = const ShareLoading();

    final repository = ref.read(shareRepositoryProvider);

    final result = await repository.sendToChat(
      target: target,
      roomId: roomId,
      senderId: senderId,
      senderName: senderName,
      message: message,
    );

    return _reportSendOutcome(result);
  }

  /// Send an object to a user through the atomic direct-message path —
  /// for recipients without an existing room. Returns true only after the
  /// backend persists the message; a failed send leaves no empty room.
  Future<bool> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  }) async {
    state = const ShareLoading();

    final repository = ref.read(shareRepositoryProvider);

    final result = await repository.sendToChatDirect(
      target: target,
      userId: userId,
      senderId: senderId,
      senderName: senderName,
      message: message,
    );

    return _reportSendOutcome(result);
  }

  bool _reportSendOutcome(Result<ShareResult> result) {
    var sent = false;
    result.fold((error) => state = ShareError(error), (shareResult) {
      sent = shareResult.success;
      state = ShareSuccess(result: shareResult);
    });
    return sent;
  }
}

/// Provider for ShareNotifier
///
/// Usage in UI:
/// ```dart
/// final shareState = ref.watch(shareNotifierProvider);
/// final notifier = ref.read(shareNotifierProvider.notifier);
///
/// // Share via external
/// await notifier.shareViaExternal(
///   target: shareTarget,
///   destination: ShareDestinationType.whatsapp,
/// );
///
/// // Share to feed
/// final postId = await notifier.shareAsPost(
///   target: shareTarget,
///   caption: 'Check this out!',
/// );
/// ```
final shareNotifierProvider = NotifierProvider<ShareNotifier, ShareState>(
  ShareNotifier.new,
);

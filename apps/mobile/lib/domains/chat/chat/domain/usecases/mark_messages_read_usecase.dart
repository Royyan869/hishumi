import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/common/result.dart';
import 'package:hishumi/domains/chat/chat/domain/entities/chat_entities.dart';
import 'package:hishumi/domains/chat/chat/domain/repositories/chat_repository.dart';

/// Use Case: Mark Messages as Read
///
/// Marks all messages in a chat as read for a user. The returned receipt is
/// the server's canonical read state (timestamp + unread count).
class MarkMessagesAsReadUseCase {
  final ChatRepository _repository;

  MarkMessagesAsReadUseCase(this._repository);

  Future<Result<ChatReadReceipt>> call({
    required String chatId,
    required String userId,
    String? lastMessageId,
  }) async {
    try {
      final result = await _repository.markMessagesAsRead(
        chatId: chatId,
        userId: userId,
        lastMessageId: lastMessageId,
      );
      return result;
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }
}

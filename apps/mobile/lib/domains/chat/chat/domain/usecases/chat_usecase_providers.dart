import 'package:hishumi/domains/chat/chat/data/chat_providers.dart';
import 'package:hishumi/domains/chat/chat/domain/usecases/get_chat_usecase.dart';
import 'package:hishumi/domains/chat/chat/domain/usecases/get_messages_usecase.dart';
import 'package:hishumi/domains/chat/chat/domain/usecases/send_message_usecase.dart';
import 'package:hishumi/domains/chat/chat/domain/usecases/mark_messages_read_usecase.dart';
import 'package:hishumi/domains/chat/chat/domain/usecases/link_order_to_chat_usecase.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Chat UseCase Providers
///
/// Provides usecase instances with repository injection.

// Get Chat UseCase Provider
final getChatUseCaseProvider = Provider<GetChatUseCase>((ref) {
  final repository = ref.watch(chatRepositoryProvider);
  return GetChatUseCase(repository);
});

// Get Messages UseCase Provider
final getMessagesUseCaseProvider = Provider<GetMessagesUseCase>((ref) {
  final repository = ref.watch(chatRepositoryProvider);
  return GetMessagesUseCase(repository);
});

// Send Message UseCase Provider
final sendMessageUseCaseProvider = Provider<SendMessageUseCase>((ref) {
  final repository = ref.watch(chatRepositoryProvider);
  return SendMessageUseCase(repository);
});

// Mark Messages Read UseCase Provider
final markMessagesReadUseCaseProvider = Provider<MarkMessagesAsReadUseCase>((
  ref,
) {
  final repository = ref.watch(chatRepositoryProvider);
  return MarkMessagesAsReadUseCase(repository);
});

// Link Order to Chat UseCase Provider
final linkOrderToChatUseCaseProvider = Provider<LinkOrderToChatUseCase>((ref) {
  final repository = ref.watch(chatRepositoryProvider);
  return LinkOrderToChatUseCase(repository);
});

// NOTE: GetOrCreateCommerceChatUseCase was REMOVED with the direct-conversation
// lifecycle refactor: opening a chat (including from order surfaces) never
// creates a room. Order surfaces navigate into the pending-direct thread with
// the order id; the room is resolved read-only on open and the order link is
// applied non-fatally once a room is adopted (ChatDetail.ensureOrderLinked).

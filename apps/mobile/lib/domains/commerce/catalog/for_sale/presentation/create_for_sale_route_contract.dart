/// Typed contract for the canonical Create ForSale route.
///
/// The route carries BUSINESS CONTEXT, not just a return shape:
/// - [OutsideChatCreateContext] — no Chat context; visibility is forced public.
/// - [PersistedDirectChatCreateContext] — a persisted direct seller–buyer room.
///   Only this context may offer Private visibility and send `chat_room_id`.
///
/// A non-direct or pending Chat is deliberately NOT representable as a direct
/// context. Callers downgrade it to [OutsideChatCreateContext] so it can never
/// create a Private listing or leak a context the backend could misread.
library;

enum CreateForSaleReturnMode { forSale, forSaleId }

/// Explicit business context of one Create ForSale entry point.
sealed class CreateForSaleRouteContext {
  const CreateForSaleRouteContext();

  /// Persisted direct room id, or null when the entry point has no direct Chat
  /// context. This is the ONLY source of `chat_room_id` for Create.
  String? get chatRoomId;

  bool get isPersistedDirectChat => chatRoomId != null;
}

/// Create outside Chat: always Public, no recipient, no room id.
final class OutsideChatCreateContext extends CreateForSaleRouteContext {
  const OutsideChatCreateContext();

  @override
  String? get chatRoomId => null;
}

/// Create from a persisted direct seller–buyer Chat.
///
/// The client sends only the room id. The backend resolves the exact recipient
/// from persisted room membership; the client never supplies a buyer id.
final class PersistedDirectChatCreateContext extends CreateForSaleRouteContext {
  const PersistedDirectChatCreateContext(this.chatRoomId);

  @override
  final String chatRoomId;
}

class CreateForSaleRouteArgs {
  final CreateForSaleRouteContext context;
  final CreateForSaleReturnMode returnMode;

  const CreateForSaleRouteArgs({
    this.context = const OutsideChatCreateContext(),
    this.returnMode = CreateForSaleReturnMode.forSale,
  });

  /// Canonical Chat direct-commerce entry: persisted direct room + id return.
  factory CreateForSaleRouteArgs.chatDirectCommerce({
    required String chatRoomId,
  }) {
    return CreateForSaleRouteArgs(
      context: PersistedDirectChatCreateContext(chatRoomId),
      returnMode: CreateForSaleReturnMode.forSaleId,
    );
  }

  /// Chat entry that is NOT a persisted direct room (pending/non-direct).
  /// It keeps the Chat id-return shape but has NO direct Chat context, so the
  /// form renders the outside-Chat Public path.
  const CreateForSaleRouteArgs.chatNonDirectCommerce()
    : context = const OutsideChatCreateContext(),
      returnMode = CreateForSaleReturnMode.forSaleId;

  String? get chatRoomId => context.chatRoomId;
}

class CreatedForSaleResult {
  final String forSaleId;

  const CreatedForSaleResult({required this.forSaleId});
}

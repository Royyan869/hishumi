// Share Repository Interface

import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/domain/entities/resource_projection.dart';

import '../entities/share_target.dart';
import '../entities/share_destination.dart';
import '../entities/share_result.dart';

/// Repository interface for share operations
/// Following Clean Architecture principles
/// Domain layer - pure interface, no implementation details
abstract class ShareRepository {
  /// Share content via external platforms (WhatsApp, Instagram, etc.)
  /// Uses native OS share dialog or platform-specific APIs
  Future<Result<ShareResult>> shareViaExternal({
    required ShareTarget target,
    required ShareDestinationType destination,
    required String shareText,
  });

  /// Share an object to the feed (Share to Feed)
  /// Creates a new feed entry owned by the sharer that references the source
  /// object. Caption is optional. Returns the created Post ID or failure.
  Future<Result<String>> shareAsPost({
    required ShareTarget target,
    String? caption,
  });

  /// Send an object to a HISHUMI chat room (Share to Chat).
  ///
  /// The object travels as a canonical `share_to_chat` resource occurrence
  /// (identity only — never a copy of the source object). Returns success
  /// only after the backend persists the message.
  Future<Result<ShareResult>> sendToChat({
    required ShareTarget target,
    required String roomId,
    required String senderId,
    required String senderName,
    String? message,
  });

  /// Send an object to a user through the atomic direct-message path
  /// (`POST /chat/direct/:user_id/messages`) — for recipients without an
  /// existing room.
  ///
  /// The server creates the room (when absent) and persists the message as
  /// ONE transaction — a failed or cancelled send never leaves an empty
  /// room behind. The object travels as the same canonical `share_to_chat`
  /// resource occurrence as the room path. Returns success only after the
  /// backend persists the message.
  Future<Result<ShareResult>> sendToChatDirect({
    required ShareTarget target,
    required String userId,
    required String senderId,
    required String senderName,
    String? message,
  });

  /// Fetch the canonical resource projection for [target]'s identity.
  ///
  /// ONE read-only authority shared with Feed / chat / comment: the composer
  /// previews exactly the card the Feed will render after publication. The
  /// viewer is the authenticated session — never passed by the client — so a
  /// private/invisible/deleted target resolves to a TOMBSTONE envelope rather
  /// than leaking existence.
  Future<Result<ResourceProjection>> fetchResourceProjection({
    required ShareTarget target,
  });
}

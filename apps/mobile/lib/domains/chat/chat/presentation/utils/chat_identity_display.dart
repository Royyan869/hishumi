import 'package:hishumi/domains/chat/chat/presentation/utils/chat_lifecycle_redaction.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Canonical chat peer-identity presentation helpers.
///
/// ONE semantic authority for every chat surface that displays the OTHER
/// participant (ChatCard, room picker, AppBar, info sheet, blocked banner).
/// Internal identifiers (userId / participantId / UUID) stay on routing,
/// authorization, report, block, presence and selection paths — they are
/// NEVER display identity.
///
/// Layering:
/// - [resolveChatPeerHandle] reports raw name availability: a handle or ''.
///   It fabricates nothing and performs no localization.
/// - [resolveChatPeerDisplayName] composes the final label:
///   degraded lifecycle → canonical redaction; otherwise the handle when
///   present, else the neutral missing-identity label. It never returns a
///   UUID, a UUID prefix, or a synthetic name.
String formatChatHandle(String username) {
  final trimmed = username.trim();
  if (trimmed.isEmpty) return '';
  if (trimmed.startsWith('@')) return trimmed;
  return '@$trimmed';
}

/// Raw peer-handle availability from the denormalized chat-room envelope.
///
/// Returns '' when the name is absent, null, or blank. Callers map '' to
/// the neutral missing-identity label — never to an identifier-derived
/// fallback. Genuine stored names (including `user_...`-shaped ones from
/// the backend) pass through verbatim; this layer never judges authenticity.
String resolveChatPeerHandle(
  Map<String, String> participantNames,
  String otherUserId,
) {
  final raw = participantNames[otherUserId]?.trim() ?? '';
  if (raw.isEmpty) return '';
  return formatChatHandle(raw);
}

/// Canonical peer display label.
///
/// | Condition | Result |
/// | Active + valid username | Named handle |
/// | Active + null/empty/whitespace username | Missing ([identityUnavailable]) |
/// | Degraded lifecycle (± username) | Lifecycle redaction label |
/// | Missing/invalid lifecycle | Fail-closed missing label |
String resolveChatPeerDisplayName({
  required AppLocalizations l10n,
  required Map<String, String> participantNames,
  required String otherUserId,
  required ContentLifecycle lifecycle,
}) {
  if (lifecycle.isDegraded) {
    return chatLifecycleRedactionLabel(l10n, lifecycle);
  }
  final handle = resolveChatPeerHandle(participantNames, otherUserId);
  if (handle.isEmpty) {
    return chatLifecycleRedactionLabel(l10n, ContentLifecycle.unavailable);
  }
  return handle;
}

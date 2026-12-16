/// Chat-side governance lifecycle redaction helper.
///
/// Thin delegate over the canonical [contentLifecycleRedactionLabel] resolver.
/// Empty-string-on-active is the chat-domain contract so callers can write:
///
///     final label = lifecycle.isDegraded
///         ? chatLifecycleRedactionLabel(l10n, lifecycle)
///         : actualName;
///
/// without nullability juggling.
///
/// Doctrine reminder: slot-persistence is preserved at the rendering layer
/// too — chat rooms and messages remain visible for degraded identities; only
/// the participant/sender display switches to the redaction placeholder +
/// neutral avatar.
library;

import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/shared/presentation/labels/content_lifecycle_labels.dart';

/// Returns the user-facing redaction label for a degraded chat identity.
/// Active → empty string (caller falls back to the real name). Never throws.
String chatLifecycleRedactionLabel(
  AppLocalizations l10n,
  ContentLifecycle lifecycle,
) => contentLifecycleRedactionLabel(l10n, lifecycle);

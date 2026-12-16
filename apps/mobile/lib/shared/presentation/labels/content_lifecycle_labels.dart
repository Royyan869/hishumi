import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';

/// Canonical user-facing redaction label for a degraded identity.
///
/// Active → empty string: the caller renders the real identity. This resolver
/// is the only place the two redaction strings are localized; the lifecycle
/// enum itself carries no language.
String contentLifecycleRedactionLabel(
  AppLocalizations l10n,
  ContentLifecycle lifecycle,
) {
  switch (lifecycle) {
    case ContentLifecycle.removed:
      return l10n.identityRemoved;
    case ContentLifecycle.unavailable:
      return l10n.identityUnavailable;
    case ContentLifecycle.active:
      return '';
  }
}

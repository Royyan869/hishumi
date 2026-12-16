import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/shared/providers/block_action_state.dart';

/// Presentation resolver for [BlockActionFailure]. The provider owns codes;
/// this is the single place that turns them into user-facing copy.
String blockActionFailureMessage(
  AppLocalizations l10n,
  BlockActionFailure failure,
) {
  switch (failure) {
    case BlockActionFailure.loginRequired:
      return l10n.blockActionLoginRequired;
    case BlockActionFailure.cannotBlockSelf:
      return l10n.blockActionCannotBlockSelf;
    case BlockActionFailure.blockFailed:
      return l10n.chatBlockFailed;
    case BlockActionFailure.unblockLoginRequired:
      return l10n.blockActionUnblockLoginRequired;
    case BlockActionFailure.unblockFailed:
      return l10n.chatUnblockFailed;
  }
}

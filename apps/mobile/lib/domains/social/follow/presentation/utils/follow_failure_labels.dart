import 'package:hishumi/generated/app_localizations.dart';

import '../../domain/entities/follow_failure.dart';

/// The single place a follow failure becomes language.
String followFailureMessage(AppLocalizations l10n, FollowFailure failure) {
  return switch (failure) {
    FollowFailure.cannotFollowSelf => l10n.followCannotFollowSelf,
    FollowFailure.cannotUnfollowSelf => l10n.followCannotUnfollowSelf,
  };
}

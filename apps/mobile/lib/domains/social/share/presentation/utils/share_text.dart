import 'package:hishumi/domains/social/share/domain/entities/share_target.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Presentation composition of the external share message.
///
/// The share *text* is UI copy, so it is built here (with the active locale)
/// and handed to the repository as data. The domain entity no longer owns it.
String shareTextFor(AppLocalizations l10n, ShareTarget target) {
  final buffer = StringBuffer();
  buffer.writeln(target.title);
  if (target.description.isNotEmpty) {
    buffer.writeln();
    buffer.writeln(target.description);
  }
  buffer.writeln();
  buffer.writeln(l10n.shareExternalMore);
  buffer.writeln(target.publicShareUrl);
  return buffer.toString();
}

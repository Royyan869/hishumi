/// Canonical in-app notification banner action identity.
///
/// The action is data (resolved from the FCM type), never copy: the label is
/// owned by the canonical [AppLocalizations] catalog and rendered where the
/// banner has a BuildContext.
library;

enum NotificationBannerAction {
  view,
  viewPost,
  reply,
  viewAuction,
  payNow,
  viewOrder,
  trackPackage,
  confirmReceipt,
  viewDetail,
}

/// Canonical UI-side distribution rule for Posts, shared by EVERY share
/// channel: Share to Post, Share to Chat, external share, and copy link.
///
/// Owner decision (final): a Post may be shared through ANY channel only when
/// its original visibility is exactly `public`. Followers-only and private
/// Posts are ineligible everywhere — including for their own author. Being
/// allowed to READ a Post (`CanViewPost`) is NOT permission to distribute it.
///
/// The backend is the final authority for every channel (`POST /api/v1/shares`
/// and chat `share_to_chat` both reject non-public originals). This rule exists
/// so the UI disables actions the backend would reject anyway.
///
/// Scope: the rule applies to POST targets only. For Sale and Auction are
/// currently public by definition and stay shareable through every channel;
/// Profile has no Post visibility concept. Those types are unaffected.
library;

import 'share_target.dart';

/// Wire value of a public Post. Mirrors `PostVisibility.public.wireValue` and
/// `FeedItem.visibility`; kept as a literal here so the share domain stays free
/// of a dependency on the post/home domains.
const String kPublicPostVisibility = 'public';

/// THE single distribution eligibility predicate. Use it for every channel.
///
/// Fail-closed: a Post with missing/unknown visibility returns `false`.
/// Non-Post targets are always eligible (For Sale / Auction / Profile).
bool canShare(ShareTarget target) {
  if (target.type != ExternalShareType.post) {
    // For Sale / Auction / Profile are outside the public-only Post rule.
    return true;
  }
  return target.originalVisibility == kPublicPostVisibility;
}

/// Channel-specific aliases — all delegate to [canShare] so there is exactly
/// one rule and no channel can drift from the others.
bool canShareAsPost(ShareTarget target) => canShare(target);
bool canShareToChat(ShareTarget target) => canShare(target);
bool canShareExternally(ShareTarget target) => canShare(target);

/// Canonical Mobile parser for the backend public KYC projection.
///
/// BACKEND AUTHORITY: `is_kyc_verified` is derived server-side from
/// `user_verifications.status == approved`. It is the ONLY public KYC fact.
///
/// This parser only reads `is_kyc_verified`. The legacy `users.*` KYC boolean
/// columns were removed backend-side (Batch 2); no other verification flag
/// is consulted. Missing, null, or non-boolean values fail closed to
/// `false`.
library;

/// Reads `is_kyc_verified` from a public user-card map.
///
/// Used for `publiccard.UserCard`-shaped objects: profile `identity`, post
/// `card.author`, comment `author`, chat `other_user`, seller `user`,
/// auction `bidder`, follow-list cards, and search user previews.
bool publicKycVerifiedFromUserCard(Object? card) {
  if (card is Map) {
    final value = card['is_kyc_verified'];
    return value is bool ? value : false;
  }
  return false;
}

/// Reads the public KYC boolean from a public-profile envelope.
///
/// Preference:
///   1. top-level `is_kyc_verified` (PublicUserResponse)
///   2. nested `identity.is_kyc_verified` (publiccard.UserCard)
///
/// Anything else fails closed to false.
bool publicKycVerifiedFromProfileEnvelope(Map<String, dynamic> json) {
  final direct = json['is_kyc_verified'];
  if (direct is bool) return direct;
  return publicKycVerifiedFromUserCard(json['identity']);
}

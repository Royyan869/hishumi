import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart'; // For AuthUser and extensions (isSeller, etc.)
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/address_book_revision_provider.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show profileViewDataProvider;

/// Combined data class for Profile About tab
/// Merges AuthUser (core identity) + ProfileEntity (extended social features)
class ProfileAboutData {
  final AuthUser user;
  final ProfileEntity? profile;
  final String? location;

  const ProfileAboutData({required this.user, this.profile, this.location});

  // Convenience getters for About tab sections

  // Section 1: About
  String get bio => user.bio ?? '';
  DateTime get joinedAt => profile?.joinedAt ?? user.createdAt;
  DateTime? get lastActiveAt => profile?.lastActiveAt;

  // Section 2: Farm Info (seller only) — store name + photo only.
  FarmInfo? get farmInfo => profile?.farmInfo;
  String? get farmName => farmInfo?.farmName;

  // Section 3: Verification Badges (REAL data only)
  // REMOVED: Achievements section - NO backend support, deleted in PROFILE PURGE
  UserVerificationInfo? get verification => profile?.verification;

  // Section 4: Performance (seller only)
  ProfileStats? get stats => profile?.stats;

  // Section 5: Contact Information
  ContactInfo? get contactInfo => profile?.contactInfo;
  String? get maskedEmail => contactInfo?.maskedEmail;
  String? get maskedPhone => contactInfo?.maskedPhone;

  // Social Media — presence of a handle is the visibility authority.
  String? get instagramHandle => contactInfo?.instagramHandle;
  String? get facebookHandle => contactInfo?.facebookHandle;
  String? get tiktokHandle => contactInfo?.tiktokHandle;
  String? get twitterHandle => contactInfo?.twitterHandle;

  // Helper: Check if user is seller
  bool get isSeller => user.hasCreatedSellerProfile;

  // Helper: Check if any social media is set
  bool get hasSocialMedia => contactInfo?.hasSocialMedia ?? false;
}

/// Provider for Profile About tab data
/// Single canonical source: profileViewDataProvider (one GET per userId).
/// Rating, follow, block, and presence stay on their own domain providers —
/// this provider carries identity + profile extension only.
final profileAboutDataProvider =
    FutureProvider.family<ProfileAboutData, String>((ref, userId) async {
      // Address-derived location: invalidate together with the address book.
      // profileViewDataProvider watches the revision as well; this explicit
      // watch documents that About output is address-derived.
      ref.watch(addressBookRevisionProvider);
      // Canonical snapshot: AuthUser (identity) + ProfileEntity (extension)
      // parsed from the same backend response — no second user-detail fetch.
      final view = await ref.watch(profileViewDataProvider(userId).future);

      if (view == null) {
        throw Exception('User not found');
      }

      // ONE location rule for every profile surface: the backend's public
      // origin line (city, province of the primary address). There is no
      // free-text fallback, so the About tab and header cannot disagree.
      return ProfileAboutData(
        user: view.user,
        profile: view.profile,
        location: normalizeProfileLocation(view.profile.publicOriginLine),
      );
    });

String? normalizeProfileLocation(String? location) {
  final normalized = location?.trim();
  if (normalized == null || normalized.isEmpty) return null;
  return normalized;
}

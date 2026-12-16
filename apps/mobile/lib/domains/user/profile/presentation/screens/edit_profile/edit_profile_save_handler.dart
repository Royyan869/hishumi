import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';
// R4.2: Import StorePhotoUploadService directly from owner (seller domain)
import 'package:hishumi/domains/user/preference/seller/data/data.dart'
    show StorePhotoUploadService;
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show profileViewDataProvider;
import 'package:hishumi/domains/user/profile/data/services/cover_photo_upload_service.dart';
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show sellerRemoteDatasourceProvider;
import 'package:hishumi/domains/user/profile/data/services/avatar_upload_service.dart';

/// Mixin for handling save operations in edit profile screen.
///
/// CANONICAL SAVE AUTHORITY: this mixin is the *only* client save
/// orchestrator for Edit Profile. It performs exactly one profile update
/// (via [AuthController.updateProfile] → `PATCH /users/me/profile`) and, for
/// sellers, one seller update (`PATCH /seller/profile`). No other writer
/// touches the profile endpoint from this surface.
///
/// SAVE ORDER CONTRACT (sellers): the seller PATCH runs BEFORE the profile
/// PATCH. The seller write is the only one that can fail with a 409 version
/// conflict; running it first means a conflict aborts the whole save with
/// nothing persisted, instead of leaving a half-saved profile behind. On
/// seller success the canonical profile caches are invalidated so the store
/// name/photo is visible immediately even if the profile PATCH below then
/// fails.
mixin EditProfileSaveHandler<T extends ConsumerStatefulWidget>
    on ConsumerState<T> {
  // Required getters - must be implemented by mixing class
  GlobalKey<FormState> get formKey;
  @override
  WidgetRef get ref;
  String get actualUserId;
  bool get isSeller;

  // Controllers
  TextEditingController get usernameController;
  TextEditingController get bioController;
  TextEditingController get farmNameController;
  TextEditingController get instagramController;
  TextEditingController get facebookController;
  TextEditingController get tiktokController;
  TextEditingController get twitterController;

  // State
  String? get avatarUrl;
  String? get selectedAvatarPath;
  bool get isAvatarMarkedForRemoval;
  String? get coverPhotoUrl;
  String? get selectedCoverPath;
  bool get isCoverMarkedForRemoval;
  String? get farmPhotoUrl;
  String? get selectedStorePhotoPath;
  bool get isStorePhotoMarkedForRemoval;

  /// Optimistic-concurrency token for store-photo changes
  /// (`store_image_version` from GET /seller/profile). Hydrated by the
  /// screen when it loads; updated from PATCH responses and refreshed after
  /// a 409. Null means "not yet known" — photo changes fetch it lazily.
  int? get storeImageVersion;
  void setStoreImageVersion(int? version);

  // Services
  CoverPhotoUploadService get coverPhotoUploadService;
  AvatarUploadService get avatarUploadService;
  StorePhotoUploadService get storePhotoUploadService;

  // Setters for loading state
  void setLoading(bool loading);

  /// Reads the direct profile response after a write and returns the avatar,
  /// cover, and cover-updated-at as persisted by the backend.
  ProfileEntity? get cachedProfile;

  Future<void> save() async {
    // Validate all fields at once. Field-level errors render next to the
    // offending field; do not blanket the whole form.
    if (!formKey.currentState!.validate()) {
      return;
    }

    final l10n = context.l10n;

    // SUBMISSION SNAPSHOT: capture the text/social/store intent BEFORE the
    // upload sequence begins. The uploads await, and the PATCH payload is built
    // afterwards; reading the live controllers there would let an edit during
    // upload silently change the in-flight save.
    final bioSnapshot = bioController.text.trim();
    final socials = (
      instagram: _socialValue(instagramController),
      facebook: _socialValue(facebookController),
      tiktok: _socialValue(tiktokController),
      twitter: _socialValue(twitterController),
    );
    final storeNameSnapshot = farmNameController.text.trim();

    // Fail fast on an empty store name BEFORE any upload — otherwise the S3
    // bytes would be overwritten for a save that cannot complete anyway.
    if (isSeller && storeNameSnapshot.isEmpty) {
      AppSnackBar.showError(context, l10n.storeNameRequired);
      return;
    }

    setLoading(true);

    try {
      // 1. Avatar upload (new selection or removal) — produce the reference.
      final avatarResolution = await _resolveAvatarReference();
      if (avatarResolution.isError) {
        if (mounted) {
          AppSnackBar.showError(context, avatarResolution.error!);
          setLoading(false);
        }
        return;
      }
      final avatarChanged = avatarResolution.hasUpdate;
      final avatarReference = avatarResolution.data;

      // 2. Cover upload (new selection or removal) — produce the reference.
      final coverResolution = await _resolveCoverReference();
      if (coverResolution.isError) {
        if (mounted) {
          AppSnackBar.showError(context, coverResolution.error!);
          setLoading(false);
        }
        return;
      }
      final coverChanged = coverResolution.hasUpdate;
      final coverReference = coverResolution.data;

      // 3. Seller store photo: resolve the version token, then upload (if any).
      String? storeImageReference;
      var storeImageChanged = false;
      int? storeImageVersion;
      if (isSeller) {
        final storeResolution = await _resolveStoreImageReference(
          storeNameSnapshot,
        );
        if (storeResolution.isError) {
          if (mounted) {
            AppSnackBar.showError(context, storeResolution.error!);
            setLoading(false);
          }
          return;
        }
        storeImageReference = storeResolution.data;
        storeImageChanged = storeResolution.hasUpdate;
        storeImageVersion = storeResolution.version;
      }

      // 4. Seller store identity update FIRST (see the save-order contract
      // above). The version token is sent whenever the photo field is
      // present — the backend requires it for any photo change or removal.
      if (isSeller && storeImageChanged) {
        try {
          final sellerResponse = await ref
              .read(sellerRemoteDatasourceProvider)
              .updateSellerProfile(
                storeName: storeNameSnapshot,
                storeImageUrl: storeImageReference,
                expectedStoreImageVersion: storeImageVersion,
              );
          // Adopt the server-issued version so a later retry in this screen
          // session (e.g. the profile PATCH below failed) sends a fresh
          // token instead of self-conflicting with our own bump.
          final newVersion = sellerResponse['store_image_version'];
          if (newVersion is num) {
            setStoreImageVersion(newVersion.toInt());
          }
        } on ApiException catch (e) {
          final isVersionConflict =
              e.statusCode == 409 || e.code == 'STORE_IMAGE_CONFLICT';
          _logUploadFailure(
            isVersionConflict
                ? 'store image version conflict'
                : 'seller profile update',
            e,
          );
          if (isVersionConflict) {
            // VERSION CONFLICT: another device changed the store photo after
            // this screen hydrated. Never auto-retry with a fresh token —
            // that would silently overwrite the other device's change. Keep
            // the user's draft untouched, refresh the baseline token so an
            // explicit second Save can succeed, and let the user decide.
            await _refreshStoreImageVersion();
            ref.invalidate(profileViewDataProvider);
            if (mounted) {
              AppSnackBar.showError(
                context,
                l10n.editProfileStorePhotoConflict,
              );
              setLoading(false);
            }
            return;
          }
          if (mounted) {
            AppSnackBar.showError(context, l10n.editProfileStoreSaveFailed);
            setLoading(false);
          }
          return;
        } catch (_) {
          if (mounted) {
            AppSnackBar.showError(context, l10n.editProfileStoreSaveFailed);
            setLoading(false);
          }
          return;
        }
        // The store name/photo is now persisted — keep the canonical
        // profile caches honest even if the profile PATCH below fails, so
        // the saved value is visible immediately after returning.
        ref.invalidate(profileViewDataProvider);
      }

      // 5. ONE profile update — the single writer for /users/me/profile.
      final profileSuccess = await _saveProfile(
        bio: bioSnapshot,
        socials: socials,
        avatarReference: avatarReference,
        avatarChanged: avatarChanged,
        coverReference: coverChanged ? coverReference : null,
        includeCover: coverChanged,
      );
      if (!profileSuccess) {
        if (mounted) setLoading(false);
        return;
      }

      // 6. Success — clear dirty state and return to the previous screen.
      if (mounted) {
        AppSnackBar.showSuccess(context, l10n.editProfileSaved);
        Navigator.of(context).pop(true);
      }
    } finally {
      if (mounted) setLoading(false);
    }
  }

  /// Resolves the avatar reference to persist, using the canonical clear
  /// contract shared with the cover: removal persists the empty-string clear
  /// signal (backend → NULL), a new upload persists the canonical STORAGE
  /// KEY (the backend resolves it fresh on every read — a read URL captured
  /// at upload time can never go stale), and an untouched avatar is omitted
  /// from the request entirely ([hasUpdate] false) so an unrelated save can
  /// never rewrite the avatar reference.
  Future<({bool isError, bool hasUpdate, String? data, String? error})>
  _resolveAvatarReference() async {
    final l10n = context.l10n;
    if (isAvatarMarkedForRemoval) {
      await avatarUploadService.deleteAvatar(actualUserId);
      return (isError: false, hasUpdate: true, data: '', error: null);
    }
    if (selectedAvatarPath != null) {
      final result = await avatarUploadService.uploadAvatar(
        userId: actualUserId,
        imagePath: selectedAvatarPath!,
      );
      if (!result.isSuccess) {
        _logUploadFailure('avatar', result.error);
        return (
          isError: true,
          hasUpdate: false,
          data: null,
          error: l10n.editProfileAvatarUploadFailed,
        );
      }
      return (isError: false, hasUpdate: true, data: result.data, error: null);
    }
    return (isError: false, hasUpdate: false, data: null, error: null);
  }

  /// Resolves the cover reference to persist, using the canonical storage key
  /// contract: a new upload persists the STORAGE KEY; removal persists the
  /// empty-string clear signal (backend → NULL). [hasUpdate] is false when the
  /// cover was untouched, so the field is omitted from the request entirely.
  Future<({bool isError, bool hasUpdate, String? data, String? error})>
  _resolveCoverReference() async {
    final l10n = context.l10n;
    if (isCoverMarkedForRemoval) {
      return (isError: false, hasUpdate: true, data: '', error: null);
    }
    if (selectedCoverPath != null) {
      final result = await coverPhotoUploadService.uploadCoverPhoto(
        userId: actualUserId,
        imagePath: selectedCoverPath!,
      );
      if (!result.isSuccess) {
        _logUploadFailure('cover', result.error);
        return (
          isError: true,
          hasUpdate: false,
          data: null,
          error: l10n.editProfileCoverUploadFailed,
        );
      }
      return (
        isError: false,
        hasUpdate: true,
        data: result.data!.storageKey,
        error: null,
      );
    }
    return (isError: false, hasUpdate: false, data: null, error: null);
  }

  /// Resolves the seller store-image reference together with the
  /// optimistic-concurrency token the backend requires for photo changes.
  ///
  /// Photo changes (upload or removal) need `expected_store_image_version`:
  /// the token is the screen's hydrated baseline ([storeImageVersion]) or,
  /// when hydration is still in flight, a fresh GET /seller/profile read.
  /// The token is resolved BEFORE the S3 upload so a save that cannot even
  /// obtain a token never overwrites the existing bytes.
  ///
  /// [hasUpdate]=true with data=null means store-name-only (no token needed).
  /// Removal persists the empty-string clear signal (backend → NULL).
  Future<
    ({bool isError, bool hasUpdate, String? data, String? error, int? version})
  >
  _resolveStoreImageReference(String storeName) async {
    final l10n = context.l10n;
    final storeNameChanged =
        cachedProfile?.farmInfo?.farmName.trim() != storeName;

    if (isStorePhotoMarkedForRemoval) {
      final version = await _currentStoreImageVersion();
      if (version == null) {
        return (
          isError: true,
          hasUpdate: false,
          data: null,
          error: l10n.editProfileStorePhotoSaveFailed,
          version: null,
        );
      }
      return (
        isError: false,
        hasUpdate: true,
        data: '',
        error: null,
        version: version,
      );
    }
    if (selectedStorePhotoPath != null) {
      final version = await _currentStoreImageVersion();
      if (version == null) {
        return (
          isError: true,
          hasUpdate: false,
          data: null,
          error: l10n.editProfileStorePhotoSaveFailed,
          version: null,
        );
      }
      final result = await storePhotoUploadService.uploadStorePhoto(
        userId: actualUserId,
        imagePath: selectedStorePhotoPath!,
      );
      if (!result.isSuccess) {
        _logUploadFailure('store photo', result.error);
        return (
          isError: true,
          hasUpdate: false,
          data: null,
          error: l10n.editProfileStorePhotoUploadFailed,
          version: null,
        );
      }
      return (
        isError: false,
        hasUpdate: true,
        data: result.data!.storageKey,
        error: null,
        version: version,
      );
    }
    // No new image → only send the store_name change (if any). The backend
    // does not require a version token for name-only updates.
    if (storeNameChanged) {
      return (
        isError: false,
        hasUpdate: true,
        data: null,
        error: null,
        version: null,
      );
    }
    return (
      isError: false,
      hasUpdate: false,
      data: null,
      error: null,
      version: null,
    );
  }

  /// Returns the store-image version token to send with a photo change: the
  /// screen-hydrated baseline when present, otherwise a fresh
  /// GET /seller/profile read (hydration may still be in flight). Null means
  /// the token could not be obtained and the photo change must not proceed.
  Future<int?> _currentStoreImageVersion() async {
    final baseline = storeImageVersion;
    if (baseline != null) return baseline;
    try {
      final profile = await ref
          .read(sellerRemoteDatasourceProvider)
          .getSellerProfile();
      final version = profile['store_image_version'];
      if (version is num) {
        setStoreImageVersion(version.toInt());
        return version.toInt();
      }
    } catch (e) {
      _logUploadFailure('store image version fetch', e);
    }
    return null;
  }

  /// Re-reads the canonical store-image version after a 409 so the baseline
  /// the screen holds is no longer stale. The user's draft stays untouched —
  /// an explicit Save after the conflict notice can then succeed.
  Future<void> _refreshStoreImageVersion() async {
    try {
      final profile = await ref
          .read(sellerRemoteDatasourceProvider)
          .getSellerProfile();
      final version = profile['store_image_version'];
      setStoreImageVersion(version is num ? version.toInt() : null);
    } catch (e) {
      _logUploadFailure('store image version refresh', e);
    }
  }

  /// The single profile writer. Sends bio, avatar, cover (only when changed)
  /// and social handles in one `PATCH /users/me/profile`.
  ///
  /// Avatar/cover inclusions are driven by their hasUpdate flags: removal is
  /// the explicit empty-string clear signal (backend → NULL); untouched
  /// fields are omitted so a save of unrelated data can never rewrite a
  /// photo reference.
  Future<bool> _saveProfile({
    required String bio,
    required ({
      String? instagram,
      String? facebook,
      String? tiktok,
      String? twitter,
    })
    socials,
    required String? avatarReference,
    required bool avatarChanged,
    required String? coverReference,
    required bool includeCover,
  }) async {
    final l10n = context.l10n;
    final authController = ref.read(authControllerProvider.notifier);

    // Username is IMMUTABLE after registration (canonical identity) and is
    // never sent. Social handles: empty clears the handle; presence = visible.
    final success = await authController.updateProfile(
      photoUrl: avatarChanged ? avatarReference : null,
      bio: bio.isEmpty ? null : bio,
      coverPhotoUrl: includeCover ? coverReference : null,
      instagramHandle: socials.instagram,
      facebookHandle: socials.facebook,
      tiktokHandle: socials.tiktok,
      twitterHandle: socials.twitter,
    );

    if (!success && mounted) {
      AppSnackBar.showError(context, l10n.editProfileSaveFailed);
    }
    return success;
  }

  /// Empty text becomes an explicit empty string so the backend clears the
  /// handle; non-empty is sent as-is (trimmed).
  String _socialValue(TextEditingController controller) =>
      controller.text.trim();

  /// Logs the technical upload failure for diagnostics while the UI shows a
  /// fixed user-facing message. Technical detail must never reach the user.
  void _logUploadFailure(String asset, Object? technicalError) {
    ref
        .read(loggerServiceProvider)
        .error(
          'Edit Profile upload failed ($asset)',
          extra: {'error': technicalError?.toString()},
        );
  }
}

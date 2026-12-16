// =============================================================================
// ARCHITECTURE GUARDRAIL (R5) - FEATURE MODULE BARREL FILE
// =============================================================================
//
// **CANONICAL PATTERN for Feature Barrel Files:**
// - Export domain entities (public API)
// - Export domain repository interfaces (i_*.dart)
// - Export domain use cases
// - Export presentation/providers (application layer)
// - Export presentation/screens and widgets
//
// **DO NOT EXPORT:**
// - data/models/* (internal implementation)
// - data/datasources/* (internal implementation)
// - data/repositories/*_impl.dart (internal implementation)
// - data/mappers/* (internal implementation)
// - data/services/* (unless explicitly shared)
//
// **USAGE:**
// ```dart
// import 'package:hishumi/domains/user/profile/profile_feature.dart';
// // Now you have access to: ProfileEntity, IAddressRepository, etc.
// ```
//
// **IMPORT FROM OTHER FEATURES:**
// Use direct imports to specific files, NOT re-exports:
// ```dart
// import 'package:hishumi/domains/user/identity/verification/verification.dart';  // ✅
// import 'package:hishumi/domains/user/preference/seller/seller.dart';              // ✅
// ```
// =============================================================================

// Profile Feature - Barrel File
//
// Following RESTRUCTURE.md guidelines for modular architecture
//
// Exports:
// - Domain: entities, repository interfaces, use cases
// - Application: notifiers, state, validators
// - Presentation: providers, screens, widgets
//
// Usage in other features:
// ```dart
// import 'package:hishumi/domains/user/profile/profile_feature.dart';
// ```

// ========================================
// DOMAIN LAYER
// ========================================
export 'domain/domain.dart';

// Data Layer - Providers (Riverpod)
export 'data/profile_providers.dart';

// Domain use cases: none. GetProfileUseCase was purged in 4E-3A (dead;
// canonical reads go through profileViewDataProvider).

// ========================================
// APPLICATION LAYER
// ========================================
// Notifier exports are now in presentation/providers
// REMOVED 4E-3A: presentation/providers/notifiers/profile_notifier.dart — DEAD
// (zero consumers; alias profileNotifierProvider removed with it).
export 'presentation/providers/notifiers/address_notifier.dart';
// REMOVED 4E-3A: presentation/providers/state/profile_state.dart — DEAD
// (only consumed by the purged ProfileNotifier).
export 'presentation/providers/state/address_state.dart';

// ========================================
// PRESENTATION LAYER
// ========================================
export 'presentation/presentation.dart';

// ========================================
// LEGACY PROVIDERS (backward compatibility)
// ========================================
// These will be migrated to presentation/providers eventually
// MIGRATION: Bootstrap pattern removed - now using data layer providers directly
export 'presentation/providers/profile_about_provider.dart';
// REMOVED 4E-3A: presentation/providers/profile_core_provider.dart — DEAD
// (getProfileUseCaseProvider + profileProvider had zero consumers).
// REMOVED 4E-5B: presentation/providers/profile_search_provider.dart,
// profile_stream_provider.dart, user_data_provider.dart — DEAD (zero
// production consumers; canonical reads use profileViewDataProvider).
export 'presentation/providers/phone_verification_provider.dart';
export 'presentation/providers/bank_account_provider.dart';
export 'presentation/providers/blocked_users_provider.dart';

// Services exposed for other modules
export 'data/services/phone_verification_service.dart'
    show PhoneVerificationService;

// ========================================
// SCREENS (direct exports until barrel is created)
// ========================================
export 'presentation/screens/profile_screen.dart';
export 'presentation/screens/unified_edit_profile_screen.dart';
export 'presentation/screens/settings_screen.dart';
export 'presentation/screens/address_list_screen.dart';
export 'presentation/screens/security_screen.dart';
export 'presentation/screens/account_management_screen.dart';
export 'presentation/screens/bank_account_screen.dart';
export 'presentation/screens/profile_qr_screen.dart';
export 'presentation/screens/ktp_camera_screen.dart';
export 'presentation/screens/selfie_camera_screen.dart';
export 'presentation/screens/privacy_policy_screen.dart';
export 'presentation/screens/terms_of_service_screen.dart';
export 'presentation/screens/blocked_users_screen.dart';
export 'presentation/screens/personal_information_screen.dart';

// ========================================
// WIDGETS (direct exports until barrel is created)
// ========================================
export 'presentation/widgets/profile_feed_tab.dart';
export 'presentation/widgets/profile_reviews_tab.dart';
// REMOVED: presentation/widgets/address_card_widget.dart — DEAD (zero callers;
// AddressListScreen renders its own _buildAddressCard).
export 'presentation/widgets/address_form_dialog.dart';
export 'presentation/widgets/bank_account_card_widget.dart';
export 'presentation/widgets/bank_account_empty_state_widget.dart';
export 'presentation/widgets/personal_information_section.dart';
// REMOVED: presentation/widgets/ktp_upload_section.dart + ktp_preview_section.dart +
// seller_wizard_step1/3_widget.dart + selfie_verification_section.dart — DEAD
// (zero callers). The seller wizard's 5 live steps are Paket/Akun/Toko-Farm/
// Preview/Pembayaran; global identity verification lives in
// domains/user/identity/verification (own KTP + camera UI).
// REMOVED: achievement_badge.dart - NO backend support, deleted in PROFILE PURGE
// REMOVED: presentation/widgets/profile_avatar.dart - duplicate authority; canonical ProfileAvatar lives in shared/widgets/profile_avatar.dart
export 'presentation/widgets/profile_cover.dart';
export 'presentation/widgets/profile_actions.dart';

// ========================================
// RE-EXPORTS FROM OTHER MODULES - REMOVED
// ========================================
// MIGRATION: Re-exports removed per CLIENT_MIGRATION_STANDARD.md
// - Verification: Import directly from domains/user/identity/verification/verification.dart
// - Seller: Import directly from domains/user/preference/seller/seller.dart
// This prevents tight coupling between features.

// ========================================
// NOTES
// ========================================
// ❌ NOT exported (data layer - internal only):
// - data/models/*
// - data/datasources/*
// - data/mappers/*
// - data/repositories/*_impl.dart
// - data/services/*
//
// ✅ Exported (public API):
// - domain/entities/*
// - domain/repositories/i_*.dart (interfaces only)
// - domain/use_cases/*
// - application/*
// - presentation/*

// =============================================================================
// ARCHITECTURE GUARDRAIL (R5) - DO NOT VIOLATE LAYER BOUNDARIES
// =============================================================================
//
// **DILARANG (FORBIDDEN):**
// - Importing data layer internals from other features
// - Directly accessing datasources or repositories_impl
// - Circumventing the provider pattern for service access
//
// **Use the barrel file import to access public API:**
// ```dart
// import 'package:hishumi/domains/user/profile/profile_feature.dart';
// ```
// Canonical profile reads live in
// presentation/providers/profile_view_provider.dart
// (profileViewDataProvider) — not in this barrel.
// =============================================================================

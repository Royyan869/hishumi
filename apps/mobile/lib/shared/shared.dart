// =============================================================================
// ARCHITECTURE GUARDRAIL (R5) - THIS IS NOT A DUMPING GROUND
// =============================================================================
//
// **WHAT BELONGS HERE:**
// - Platform-level primitives (models, enums, entities)
// - Truly reusable UI components (buttons, cards, inputs, etc.)
// - Infrastructure services (localStorage, validation, logger, etc.)
//
// **WHAT DOES NOT BELONG HERE:**
// - Feature-specific business logic
// - Domain services that belong to a specific feature
// - Cross-domain shortcuts that bypass ownership
//
// **RULE OF THUMB:** If it has "business logic" or belongs to a specific domain,
// it should live in `features/<domain>/` NOT here.
//
// Before adding exports here, ask:
// 1. Is this truly reusable across ALL features?
// 2. Does this have domain-specific business logic?
// 3. Is there a clear owner feature that should manage this?
//
// If unsure, keep it in the feature module.
// =============================================================================

library;

// ⭐ Unified Attachment System (entities, mappers, type aliases)
export 'attachment/attachment.dart';

// Domain enums exports
// HARD CLEANUP BATCH: RequestStatus removed - use PostStatus from domains/social/post/domain/entities/post.dart

// Widget exports
export 'widgets/profile_avatar.dart'; // ⭐ Avatar component
export 'widgets/hybrid_avatar.dart'; // ⭐ Hybrid avatar with smart caching
export 'widgets/seller_dual_avatar.dart'; // ⭐ Dual seller avatar (store + personal)
export 'widgets/seller_identity_view.dart'; // ⭐ Seller identity composite (profile/drawer/detail)
export 'widgets/seller_avatar.dart'; // ⭐ Seller-aware avatar composite + online badge
export 'widgets/follow_button.dart'; // ⭐ Follow button component
export 'widgets/seller_rating_stars.dart'; // ⭐ CANONICAL five-star rating display (partial fill)
export 'widgets/profile_source_card.dart'; // ⭐ CANONICAL profile-source card (Post + Chat LIVE profile projections)
export 'widgets/app_field_label.dart'; // ⭐ THE field label authority (above)
export 'widgets/app_text_field.dart'; // ⭐ Modern text fields
export 'widgets/app_form_column.dart'; // ⭐ Form-field stack (one field gap)
export 'widgets/app_dropdown_field.dart'; // ⭐ THE dropdown form-field producer
export 'widgets/count_badge.dart'; // ⭐ THE count badge renderer (all counters)
export 'widgets/password_strength_indicator.dart'; // ⭐ Password validation
export 'widgets/shipping_address_card.dart'; // ⭐ Canonical shipping-address card + empty prompt
export 'widgets/pending_commerce_chip.dart'; // ⭐ Canonical pre-send product chip (comment + chat composers)
export 'widgets/app_logo.dart'; // ⭐ Logo component
export 'widgets/app_back_button.dart'; // ⭐ Navigation
export 'widgets/app_bar_custom.dart'; // ⭐ Custom AppBar
export 'widgets/app_snackbar.dart'; // ⭐ Notifications
export 'widgets/loading_indicator.dart'; // ⭐ Loading states
export 'widgets/page_error_state.dart'; // ⭐ Canonical page-level error state (the dead error widget is purged)
export 'widgets/app_image.dart'; // ⭐ Image component
export 'widgets/keyboard_dismiss_wrapper.dart'; // ⭐ Global keyboard dismiss
// export 'widgets/presence_auth_sync.dart';    // ✅ Removed - migrated to API-based presence
// export 'widgets/online_avatar_widget.dart'; // ✅ Removed - obsolete presence (Slice-5)
// export 'widgets/quick_create_bar.dart';     // ✅ Removed - using bottom nav + icon instead
export 'widgets/app_list_row.dart'; // ⭐ THE list-row authority (Settings + drawer)
export 'widgets/app_section_header.dart'; // ⭐ THE section-header authority
export 'widgets/language_selector.dart'; // ⭐ Language selection
export 'widgets/theme_selector.dart'; // ⭐ Theme selection
export 'widgets/bottom_action_bar.dart'; // ⭐ THE bottom action bar authority
export 'payment/payment_method_trigger.dart'; // THE canonical payment-method selection trigger/field
export 'payment/payment_method_visuals.dart'; // ⭐ THE canonical payment-method visual authority
export 'payment/payment_method_icon.dart'; // ⭐ THE canonical payment-method icon renderer
export 'payment/payment_method_fee_text.dart'; // ⭐ THE canonical payment-method fee presentation
export 'payment/payment_method_handoff.dart'; // ⭐ THE canonical external-app handoff classifier
export 'widgets/avatar_editor_widget.dart'; // ⭐ Avatar editor
export 'widgets/app_dialog.dart'; // ⭐ THE dialog authority (confirm/info)
export 'widgets/sign_out_flow.dart'; // ⭐ THE canonical manual sign-out UX flow
export 'widgets/app_bottom_sheet.dart'; // ⭐ Professional bottom sheets
// export 'widgets/media_picker_modal.dart';     // ⭐ Professional media picker
// export 'widgets/user_selection_modal.dart';   // ⭐ User selection with search
// export 'widgets/creation_modals.dart'; // ✅ Removed - creation module deleted
export 'widgets/wilayah_dropdown.dart'; // ⭐ Wilayah dropdown
export 'widgets/village_dropdown.dart'; // ⭐ Village dropdown
// export 'widgets/area_search_field.dart';       // ❌ Removed - too complex
// export 'widgets/universal_feed_card.dart';    // ❌ Removed - use modular cards from respective modules
// export 'widgets/home_screen.dart';        // ❌ Removed - home logic belongs to features/home module
// export 'widgets/firebase_test_widget.dart'; // ❌ Removed - Firebase debug widget deleted
export 'widgets/create_post_bottom_sheet.dart'; // ⭐ Create content modal
export 'widgets/attachment_widget.dart'; // ⭐ Universal attachment widget
export 'widgets/repost_attribution_bar.dart'; // ⭐ SHARE CONTRACT V1: Repost attribution widget
export 'widgets/media_carousel_widget.dart'; // ⭐ Media carousel component
export 'widgets/media_viewer_widget.dart'; // ⭐ Media fullscreen viewer
export 'widgets/media_preview.dart'; // ⭐ Media preview for creation forms (moved from creation module)
export 'widgets/time_ago_widget.dart'; // ⭐ Time ago component
export 'widgets/wizard_progress_indicator.dart'; // ⭐ Reusable wizard progress indicator
export 'widgets/interactive_map_picker_bottom_sheet.dart'; // ⭐ Interactive map picker with draggable pin
export 'widgets/address_location_view.dart'; // ⭐ THE Address/Location horizontal composition authority (compact/detail)
export 'widgets/metadata_view.dart'; // ⭐ THE Metadata horizontal composition authority (compact/detail)
export 'widgets/location_map_link.dart'; // ⭐ THE clickable shared-map-location affordance + canonical viewer sheet
export 'widgets/coordinate_preview_modal.dart'; // ⭐ Coordinate preview modal with Edit & View Maps options
// PURGED: permission_guard.dart — zero consumers; router redirect is the guard authority
// ⭐ Auth & Role guard widgets
export 'widgets/blocked_user_banner.dart'; // ⭐ Blocked user banner widget
export 'widgets/external_link_interstitial.dart'; // ⭐ External link safety interstitial

// Mention system exports
export 'entities/mention_occurrence.dart'; // ⭐ Canonical Mention occurrence (user_id + code point offsets)
export 'entities/map_location.dart'; // ⭐ THE shared map location (explicitly published pin)
export 'utils/mention_occurrence_segmenter.dart'; // ⭐ Canonical code-point occurrence segmenter
export 'widgets/mentions/mention_occurrence_text.dart'; // ⭐ Canonical Mention renderer (Post caption + Comment body)
export 'widgets/mentions/mention_text_field.dart'; // ⭐ TextField with mention autocomplete (R2.2 MIGRATED: now imports from search domain)
export 'widgets/mentions/mention_suggestion_overlay.dart'; // ⭐ Mention suggestion dropdown (R2.2 MIGRATED: now imports from search domain)
// ✅ R2.2 REMOVED: mention_search_api_provider.dart - MIGRATED to features/search/presentation/providers/mention_providers.dart
// ✅ R2.2 REMOVED: mention_resolver_api_provider.dart - MIGRATED to features/search/presentation/providers/mention_providers.dart
// Import from search domain instead: import 'package:hishumi/features/search/search/search.dart' show mentionUserSearchProvider, mentionResolverProvider;
export 'providers/core_providers.dart'; // ⭐ Core providers (ApiClient, ILoggerService)
export 'widgets/detail_chip_widget.dart'; // ⭐ Detail chip component
export 'widgets/user_header_widget.dart'; // ⭐ Reusable user header component
export 'widgets/custom_rp_icon.dart'; // ⭐ Custom Rupiah icon
export 'widgets/popup_more_options_button.dart'; // ⭐ Popup 3 dots menu
export 'src/widgets/expandable_text_widget.dart'; // ⭐ Expandable text widget like Facebook
// ✅ PURGED: expandable_mention_text_widget.dart — username-parsing Mention renderer, zero consumers
// export 'ui/src/widgets/action_button_widget.dart'; // ✅ Removed - using PostCardActions in respective modules

export 'ui/src/helpers/media_picker_helper.dart'; // ⭐ Media picker helper for gallery selection
export 'helpers/address_line_formatter.dart';
export 'ui/src/screens/custom_camera_screen.dart'; // ⭐ Custom camera screen
// upload_progress_widget / upload_task_utils REMOVED — creation status is
// owned by shared/creation/creation_lifecycle.dart + creation_tasks_card.dart
export 'widgets/empty_state.dart'; // ⭐ Reusable empty state component (canonical; EmptyStateWidget purged)
// export 'widgets/common_text_field.dart';    // ✅ Removed - use AppTextField
// export 'widgets/image_picker_widget.dart';

// Model exports
export 'models/wilayah_models.dart'; // ⭐ Wilayah models
// export 'models/api_response.dart';
// export 'models/pagination_model.dart';

// Provider exports
export 'providers/wilayah_provider_simple.dart'; // ⭐ Wilayah state management
export 'providers/authenticated_account_provider.dart'; // ⭐ Hydrated account authority
export 'providers/auth_status_providers.dart'; // ⭐ Auth status / guard providers
// Upload progress: superseded by shared/creation/creation_lifecycle.dart

// Helper exports — user_initials_helper removed (converged to user_identity_formatter)

// Utils exports
export 'utils/currency_utils.dart'; // ⭐ Centralized currency formatting utility
export 'utils/money_input_formatter.dart'; // ⭐ Canonical money-input mask (Rupiah grouping while typing)
export 'utils/app_formatters.dart'; // ⭐ Centralized formatting utility (currency + date)
export 'presentation/labels/api_failure_labels.dart'; // ⭐ Typed API failure resolver

// ============================================================================
// SHARED INFRASTRUCTURE SERVICES
// ============================================================================
// These are platform-level infrastructure services that are genuinely reusable
// across all features. NOT domain-specific business logic.
export 'services/local_storage_service.dart';
export 'services/logger_service.dart';
// Geography is served exclusively by the canonical Geography API
// (services/geography_api_service.dart); no local wilayah/postal dataset
// exists.
export 'services/geography_api_service.dart';
export 'services/places_autocomplete_service.dart'; // Google Places autocomplete
export 'services/location_service.dart'; // GPS location service with accuracy tracking

// ============================================================================
// REMOVED EXPORTS - Migrated to Domain Owners
// ============================================================================
// ✅ REMOVED: visibility_filter_api_service.dart
//    -> Belongs in features/follow/data/ (follow relationship management)
//    -> No active consumers in app code
//
// ✅ REMOVED: StorePhotoUploadService re-export
//    -> Owner: domains/user/preference/seller/data/services/store_photo_upload_service.dart
//    -> Import from: domains/user/preference/seller/data/data.dart
//
// ✅ REMOVED (R2.1): feed_aggregation_service.dart
//    -> Use FeedApiDatasource in features/home/data/ instead
//
// ✅ REMOVED (R2.3): user_avatar_api_service.dart
//    -> Migrated to domains/user/profile/data/services/avatar_cache_service.dart
//
// ✅ REMOVED (R2.3): user_search_api_service.dart
//    -> Migrated to domains/user/profile/data/services/user_lookup_service.dart
//

/// Create ForSale Screen
///
/// Creates a For Sale (ForSale) — a sibling of Auction over Product,
/// never its parent. Follows clean architecture:
/// - UI renders form state
/// - UI submits a creation INTENT to the shared CreationLifecycleManager
/// - Media is picked LOCALLY; upload + backend create run outside this form
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/creation/creation_failure.dart';
import 'package:hishumi/shared/creation/creation_failure_labels.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/create_for_sale_route_contract.dart';
import 'package:hishumi/features/home/home.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_access_gate.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_koi_product_form.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_preparation_time_selector.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_states.dart';
import 'package:hishumi/shared/widgets/media_grid_uploader.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_shipping_options_selector.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/current_seller_provider.dart';

/// Create ForSale Screen
///
/// UI only - delegates all logic to forSale application layer.
class CreateForSaleScreen extends ConsumerStatefulWidget {
  /// Canonical route args. When the pusher requested the forSaleId return
  /// mode (chat direct-commerce attach), the screen pops a
  /// [CreatedForSaleResult] instead of the raw ForSale entity. Callers that
  /// push without args keep receiving the ForSale entity.
  final CreateForSaleRouteArgs? routeArgs;

  const CreateForSaleScreen({super.key, this.routeArgs});

  @override
  ConsumerState<CreateForSaleScreen> createState() =>
      _CreateForSaleScreenState();
}

class _CreateForSaleScreenState extends ConsumerState<CreateForSaleScreen> {
  final _formKey = GlobalKey<FormState>();
  final _titleController = TextEditingController();
  final _descriptionController = TextEditingController();

  // Form state (UI only)
  /// Owner default: FOR SALE TANPA NEGO — nego hanya aktif bila seller
  /// mengaktifkannya sendiri saat membuat listing.
  bool _isNegotiable = false;
  bool _hasStock = false;
  double? _price;
  int _quantity = 1;

  /// Create visibility. Outside Chat is forced Public; only a persisted direct
  /// Chat route may offer the Private/Public choice (default Private).
  late ForSaleVisibility _visibility;

  /// Persisted direct room id from the typed route context, or null.
  String? get _directChatRoomId => widget.routeArgs?.chatRoomId;

  bool get _isDirectChatCreate => _directChatRoomId != null;

  /// Canonical ordered LOCAL selection — no S3 upload until Create is pressed.
  /// List order == publish media order.
  final List<File> _localMedia = [];

  // Koi details — canonical product content shared with Auction.
  // Variety source: varietyId (master UUID) XOR varietyCustom (free name).
  // Size is whole cm (int): canonical storage is integer cm.
  String? _varietyId;
  String? _varietyCustom;
  int? _sizeInCm;
  int? _ageInMonths;
  String? _gender;
  String? _breeder;
  String? _bloodline;

  /// Seller-declared certificates (canonical values: breeder, contest, import,
  /// health). Optional product content — a certificate states that the fish is
  /// certified, it never asks the seller to upload a document.
  List<String> _certificates = const [];

  // Shipping readiness
  PreparationTime _preparationTime = PreparationTime.days1_3;

  // Shipping option IDs the seller selects to apply to this forSale. They
  // travel INSIDE the create request — create = publish, no separate linking.
  List<String> _selectedShippingSetupIds = const [];

  bool _isSubmitting = false;
  String? _errorMessage;

  /// Controllers feeding the pre-submit completeness gate — the CTA must
  /// re-evaluate on every keystroke (a gate reading only setState-driven state
  /// would never enable while the seller types). Twin of CreateAuctionScreen.
  Iterable<TextEditingController> get _gatedControllers => [
    _titleController,
    _descriptionController,
  ];

  void _onFormFieldsChanged() {
    // Re-evaluates the publish-CTA completeness gate after each keystroke.
    setState(() {});
  }

  @override
  void initState() {
    super.initState();
    // Route context is the ONLY visibility authority on entry. Outside Chat
    // (and non-direct Chat) starts Public; persisted direct Chat starts Private.
    _visibility = _isDirectChatCreate
        ? ForSaleVisibility.private
        : ForSaleVisibility.public;
    for (final controller in _gatedControllers) {
      controller.addListener(_onFormFieldsChanged);
    }
  }

  @override
  void didUpdateWidget(covariant CreateForSaleScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    // A reused screen must never carry visibility from a different entry
    // context. Re-derive only when the Chat context actually changed.
    if (oldWidget.routeArgs?.chatRoomId != widget.routeArgs?.chatRoomId) {
      _visibility = _isDirectChatCreate
          ? ForSaleVisibility.private
          : ForSaleVisibility.public;
    }
  }

  @override
  void dispose() {
    for (final controller in _gatedControllers) {
      controller.removeListener(_onFormFieldsChanged);
    }
    _titleController.dispose();
    _descriptionController.dispose();
    super.dispose();
  }

  /// CREATE = PUBLISH (twin of CreateAuctionScreen's gate): the publish CTA
  /// stays disabled until every required field carries a usable value.
  /// Shipping is OPTIONAL (owner canonical): a seller without shipping
  /// options publishes anyway and covers delivery via a manual shipping
  /// quote. Format rules stay with the Form validators — this gate only
  /// answers "is everything filled in", never "is everything valid".
  ///
  /// Description is OPTIONAL (always visible, never collapsed) so it is
  /// deliberately absent here; gender is REQUIRED so it is present.
  bool get _isFormComplete {
    final hasVarietySource =
        _varietyId != null ||
        (_varietyCustom != null && _varietyCustom!.trim().isNotEmpty);
    return _titleController.text.trim().isNotEmpty &&
        _localMedia.isNotEmpty &&
        _price != null &&
        hasVarietySource &&
        _sizeInCm != null &&
        _gender != null;
  }

  Future<void> _submitForm() async {
    // Re-entry fence: the disabled CTA only lands on the next rebuild, so a
    // rapid double-tap could otherwise start two publishes.
    if (_isSubmitting) return;

    final authState = ref.read(authControllerProvider);
    final controller = ref.read(forSaleControllerProvider);

    if (!controller.canCreateForSale(authState)) {
      setState(() {
        _errorMessage = _createForSaleAccessMessage(context.l10n, authState);
      });
      return;
    }

    if (!_formKey.currentState!.validate()) {
      return;
    }

    // Validate media
    if (_localMedia.isEmpty) {
      setState(() => _errorMessage = context.l10n.catalogCreateMediaRequired);
      return;
    }

    // Validate required fields for forSale
    if (_price == null) {
      setState(
        () => _errorMessage = context.l10n.catalogCreateForSalePriceRequired,
      );
      return;
    }
    final hasVarietySource =
        _varietyId != null ||
        (_varietyCustom != null && _varietyCustom!.trim().isNotEmpty);
    if (!hasVarietySource || _sizeInCm == null || _gender == null) {
      setState(
        () => _errorMessage = context.l10n.catalogCreateForSaleKoiRequired,
      );
      return;
    }

    // VISIBILITY VALIDATION — the client never decides a recipient, but it
    // must never send a context the backend could misread as direct either.
    // Outside Chat is always Public. Private requires a persisted direct room.
    final directChatRoomId = _directChatRoomId;
    if (directChatRoomId != null && !_isPersistedRoomId(directChatRoomId)) {
      setState(
        () =>
            _errorMessage = context.l10n.catalogCreateForSaleChatContextInvalid,
      );
      return;
    }
    final visibility = directChatRoomId == null
        ? ForSaleVisibility.public
        : _visibility;
    if (visibility == ForSaleVisibility.private && directChatRoomId == null) {
      // Defense-in-depth: no route can reach this state, but never submit a
      // recipient-less Private.
      setState(
        () =>
            _errorMessage = context.l10n.catalogCreateForSaleChatContextInvalid,
      );
      return;
    }

    // CREATE = PUBLISH: shipping selection is OPTIONAL — an empty selection
    // publishes anyway; delivery is covered later via a manual shipping
    // quote. A non-empty selection is still validated server-side.
    // (No empty-selection rejection here.)

    setState(() {
      _isSubmitting = true;
      _errorMessage = null;
    });

    // SUBMISSION SNAPSHOT: the intent owns immutable copies of every field.
    // submit() stages source files + persists the intent before returning.
    final intent = await ref
        .read(creationLifecycleProvider.notifier)
        .submit(
          kind: CreationKind.forSale,
          description: _titleController.text.trim(),
          files: List<File>.of(_localMedia),
          isVideo: MediaUploadOrchestrator.isVideoFile,
          payload: ForSaleCreationPayload(
            title: _titleController.text.trim(),
            description: _descriptionController.text.trim(),
            price: _price!,
            quantity: _hasStock ? _quantity : 1,
            inventoryModel: _hasStock
                ? ForSaleInventoryModel.inventory
                : ForSaleInventoryModel.unique,
            negotiationEnabled: _isNegotiable,
            varietyId: _varietyId,
            varietyCustom: _varietyCustom,
            // Whole-cm int → double widening is exact (no silent rounding).
            sizeCm: _sizeInCm!.toDouble(),
            // Null = unknown age (never coerced to 0 downstream).
            ageMonths: _ageInMonths,
            // Required: guarded non-null above, never auto-filled.
            gender: _gender,
            // Empty (cleared field) normalizes to null = unknown, same as Auction.
            breeder: (_breeder == null || _breeder!.isEmpty) ? null : _breeder,
            bloodline: (_bloodline == null || _bloodline!.isEmpty)
                ? null
                : _bloodline,
            certificates: List<String>.of(_certificates),
            shippingSetupIds: List<String>.of(_selectedShippingSetupIds),
            preparationTime: _preparationTime,
            visibility: visibility,
            chatRoomId: directChatRoomId,
          ),
        );

    // Chat direct-commerce attach: the caller needs the created forSaleId as
    // the pop result, so THIS entry waits for backend confirmation. The
    // global create entry leaves immediately — upload + create continue in
    // the shared manager, status lives on the destination card.
    final returnMode = widget.routeArgs?.returnMode;
    if (returnMode == CreateForSaleReturnMode.forSaleId) {
      await intent.done.future;
      if (!mounted) return;
      setState(() => _isSubmitting = false);
      if (intent.phase == CreationPhase.succeeded &&
          intent.createdEntityId != null) {
        Navigator.of(
          context,
        ).pop(CreatedForSaleResult(forSaleId: intent.createdEntityId!));
      } else {
        final failure = intent.failure;
        setState(
          () => _errorMessage = failure == null
              ? context.l10n.catalogCreateForSaleFailed
              : _directChatCreateFailureMessage(failure, intent.errorCode),
        );
      }
      return;
    }

    if (!mounted) return;

    // OWNER CANONICAL LANDING: move the user to the Marketplace For Sale tab.
    ref
        .read(pendingTabSwitchProvider.notifier)
        .setSwitch('marketplace', subTab: 0);
    AppSnackBar.showSuccess(
      context,
      context.l10n.catalogCreateForSaleSuccess,
      duration: const Duration(seconds: 3),
    );
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);

    switch (authState) {
      case AuthStateInitial():
      case AuthStateLoading():
      case AuthStateFirebaseAuthenticated():
      case AuthStateSyncingWithBackend():
      case AuthStateBackendFailure():
      case AuthStateBackendUnavailable():
      case AuthStateError():
        return CommerceDetailStates.loading(
          title: context.l10n.catalogCreateForSaleAppBar,
        );

      case AuthStateUnauthenticated():
        return CommerceAccessGate(
          screenTitle: context.l10n.catalogCreateForSaleAppBar,
          headline: context.l10n.catalogCreateLoginHeadline,
          message: context.l10n.catalogCreateLoginBody,
          buttonLabel: context.l10n.catalogCreateSignIn,
          onAction: () => context.push('/auth/sign-in'),
        );

      // D2 hard gate: unverified sessions never reach an authenticated
      // surface; the router parks them on the verify-email screen.
      case AuthStatePendingEmailVerification():
        return CommerceDetailStates.loading(
          title: context.l10n.catalogCreateForSaleAppBar,
        );

      case AuthStateRequiresProfileCompletion():
        // The app router owns the single profile-completion route and redirects
        // this state there. Keep this protected surface inert during the
        // redirect instead of constructing a second completion screen here.
        return CommerceDetailStates.loading(
          title: context.l10n.catalogCreateForSaleAppBar,
        );

      case AuthStateAccountRestricted():
        return const AccountRestrictedScreen();

      case AuthStateAuthenticated(:final user):
        if (user.hasSellerProfile != true) {
          return CommerceAccessGate(
            screenTitle: context.l10n.catalogCreateForSaleAppBar,
            headline: context.l10n.catalogCreateSellerFirstHeadline,
            message: context.l10n.catalogCreateForSaleSellerProfileBody,
            buttonLabel: context.l10n.catalogCreateStartSelling,
            onAction: () => context.push(RoutePaths.sellerUpgrade),
          );
        }

        // CREATE = PUBLISH: an expired seller cannot create at all. Same
        // gate and same renewal CTA as the auction create screen.
        if (user.hasMarketAuthority != true) {
          final isExpired = ref.watch(isSellerSubscriptionExpiredProvider);
          return CommerceAccessGate(
            screenTitle: context.l10n.catalogCreateForSaleAppBar,
            headline: isExpired
                ? context.l10n.catalogCreateSubscriptionExpiredHeadline
                : context.l10n.catalogCreateSubscriptionInactiveHeadline,
            message: isExpired
                ? context.l10n.catalogCreateForSaleSubscriptionExpiredBody
                : context.l10n.catalogCreateForSaleSubscriptionInactiveBody,
            buttonLabel: isExpired
                ? context.l10n.catalogCreateRenewSubscription
                : context.l10n.catalogCreateActivateSubscription,
            onAction: () => context.push(RoutePaths.sellerRenewal),
          );
        }

        return _buildFormScaffold(context);
    }
  }

  Widget _buildFormScaffold(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Scaffold(
      backgroundColor: scheme.surfaceContainerLowest,
      appBar: AppBar(
        title: Text(context.l10n.catalogCreateForSaleAppBar),
        leading: IconButton(
          icon: Icon(
            Icons.arrow_back,
            semanticLabel: context.l10n.catalogCreateBackSemantic,
          ),
          onPressed: () => Navigator.of(context).pop(),
        ),
      ),
      // Twin authority with CreateAuctionScreen: the body SafeArea consumes
      // the live system bottom inset exactly once for the form surface (the
      // ListView's explicit padding below does NOT consume it).
      body: SafeArea(
        child: Form(
          key: _formKey,
          child: ListView(
            padding: const EdgeInsets.all(AppMetrics.p16),
            children: [
              // Visibility is intentionally the first form section. It is only
              // shown for a persisted direct Chat; all other contexts are
              // always Public and do not expose a Private choice.
              if (_isDirectChatCreate) ...[
                _SectionTitle(
                  context.l10n.catalogCreateForSaleVisibilitySection,
                ),
                const SizedBox(height: 12),
                _VisibilitySelector(
                  value: _visibility,
                  onChanged: (value) => setState(() => _visibility = value),
                ),
                const SizedBox(height: 24),
              ],

              // Media Produk — LOCAL deferred selection (upload at Create via
              // the CreationLifecycleManager); order == publish order.
              _SectionTitle(context.l10n.catalogCreateMediaSection),
              const SizedBox(height: 12),
              MediaGridUploader(
                localFiles: _localMedia,
                isVideo: MediaUploadOrchestrator.isVideoFile,
                onMediaAdded: (file) => setState(() => _localMedia.add(file)),
                onMediaRemoved: (index) =>
                    setState(() => _localMedia.removeAt(index)),
                onMediaReordered: (oldIndex, newIndex) => setState(() {
                  final item = _localMedia.removeAt(oldIndex);
                  _localMedia.insert(newIndex, item);
                }),
              ),

              const SizedBox(height: 24),

              // 2. Informasi Produk — canonical product content shared with
              // Auction (title, description, variety, gender+size row).
              _SectionTitle(context.l10n.catalogCreateProductInfoSection),
              const SizedBox(height: 12),
              _TitleField(controller: _titleController),
              const SizedBox(height: 16),
              _DescriptionField(controller: _descriptionController),
              const SizedBox(height: 16),
              // Master Variety catalog from GET /api/v1/varieties.
              // Loading and error are surfaced honestly — never an empty
              // dropdown treated as a valid master catalog.
              ref
                  .watch(masterVarietiesProvider)
                  .when(
                    loading: () => const Center(
                      child: Padding(
                        padding: EdgeInsets.symmetric(vertical: AppMetrics.p16),
                        child: CircularProgressIndicator(),
                      ),
                    ),
                    error: (error, _) => Padding(
                      padding: const EdgeInsets.symmetric(
                        vertical: AppMetrics.p8,
                      ),
                      child: Text(
                        context.l10n.catalogCreateVarietiesLoadFailed,
                        style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                          color: Theme.of(context).colorScheme.error,
                        ),
                      ),
                    ),
                    data: (varieties) => CommerceKoiCoreFields(
                      varietyId: _varietyId,
                      varietyCustom: _varietyCustom,
                      onVarietyIdChanged: (value) =>
                          setState(() => _varietyId = value),
                      onVarietyCustomChanged: (value) =>
                          setState(() => _varietyCustom = value),
                      masterVarieties: [
                        for (final v in varieties)
                          VarietyMasterOption(
                            id: v.id,
                            slug: v.slug,
                            displayName: v.displayName,
                          ),
                      ],
                      gender: _gender,
                      onGenderChanged: (value) =>
                          setState(() => _gender = value),
                      sizeInCm: _sizeInCm,
                      onSizeChanged: (value) =>
                          setState(() => _sizeInCm = value),
                    ),
                  ),

              const SizedBox(height: 8),

              // 3. Informasi tambahan — optional content, collapsed default.
              CommerceAdditionalInfoSection(
                ageInMonths: _ageInMonths,
                onAgeChanged: (value) => setState(() => _ageInMonths = value),
                breeder: _breeder,
                onBreederChanged: (value) => setState(() => _breeder = value),
                bloodline: _bloodline,
                onBloodlineChanged: (value) =>
                    setState(() => _bloodline = value),
                certificates: _certificates,
                onCertificatesChanged: (value) =>
                    setState(() => _certificates = value),
              ),

              const SizedBox(height: 24),

              // 4. Harga — For Sale mechanism (price, nego, stock).
              _SectionTitle(context.l10n.catalogCreatePriceSection),
              const SizedBox(height: 12),
              _PriceField(
                initialValue: _price,
                onChanged: (value) => setState(() => _price = value),
              ),
              const SizedBox(height: 16),
              _NegotiableToggle(
                initialValue: _isNegotiable,
                onChanged: (value) => setState(() => _isNegotiable = value),
              ),
              const SizedBox(height: 16),
              _StockToggle(
                value: _hasStock,
                onChanged: (value) => setState(() => _hasStock = value),
              ),
              if (_hasStock) ...[
                const SizedBox(height: 16),
                _StockField(
                  initialValue: _quantity,
                  onChanged: (value) => setState(() => _quantity = value),
                ),
              ],

              const SizedBox(height: 24),

              // 5. Pengiriman — readiness + optional options (owner canonical:
              // shipping optional, quote covers delivery when empty).
              _SectionTitle(context.l10n.catalogCreateShippingSection),
              const SizedBox(height: 8),
              Padding(
                padding: const EdgeInsets.only(bottom: AppMetrics.p12),
                child: Text(
                  context.l10n.catalogCreateShippingReadinessBody,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: scheme.onSurfaceVariant,
                  ),
                ),
              ),
              CommercePreparationTimeSelector(
                selected: _preparationTime,
                onChanged: (value) => setState(() => _preparationTime = value),
              ),

              const SizedBox(height: 16),

              // ForSale-level shipping option subset (optional; empty publishes
              // anyway and delivery is covered via a manual shipping quote).
              _SectionTitle(
                context.l10n.catalogCreateForSaleShippingOptionsTitle,
              ),
              const SizedBox(height: 8),
              SellerShippingSetupsSelector(
                helperText:
                    context.l10n.catalogCreateForSaleShippingOptionsHelper,
                onSelectionChanged: (ids) =>
                    setState(() => _selectedShippingSetupIds = ids),
              ),

              const SizedBox(height: 32),

              // Error message
              if (_errorMessage != null)
                Container(
                  padding: const EdgeInsets.all(AppMetrics.p12),
                  decoration: BoxDecoration(
                    color: scheme.error.withValues(alpha: 0.12),
                    borderRadius: BorderRadius.circular(AppShape.r8),
                    border: Border.all(
                      color: scheme.error.withValues(alpha: 0.3),
                    ),
                  ),
                  child: Text(
                    _errorMessage!,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: scheme.onSurface,
                    ),
                  ),
                ),

              const SizedBox(height: 16),

              // Submit button — disabled until the form is complete (twin of
              // CreateAuctionScreen: same gate spelling, same helper copy).
              ElevatedButton(
                onPressed: _isSubmitting || !_isFormComplete
                    ? null
                    : _submitForm,
                style: ElevatedButton.styleFrom(
                  minimumSize: const Size.fromHeight(50),
                ),
                child: _isSubmitting
                    ? SizedBox(
                        height: 20,
                        width: 20,
                        child: CircularProgressIndicator(
                          strokeWidth: 2,
                          valueColor: AlwaysStoppedAnimation<Color>(
                            scheme.onSurfaceVariant,
                          ),
                        ),
                      )
                    : Text(
                        context.l10n.catalogCreateForSalePublish,
                        style: Theme.of(context).textTheme.labelLarge?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                      ),
              ),
              const SizedBox(height: 24),
            ],
          ),
        ),
      ),
    );
  }

  /// Blocked-action message for a failed [ForSaleController.canCreateForSale].
  ///
  /// Reaching this means the principal lacks market authority — no usable
  /// session, no seller profile, or no active seller subscription.
  ///
  /// Canonical expiry axis (RF-02): only an ENDED subscription may say
  /// "Perpanjang". Status 'none' / never-paid is activation, not renewal.
  String _directChatCreateFailureMessage(
    CreationFailure failure,
    String? errorCode,
  ) {
    // The backend rejects an invalid/non-direct/unpersisted room or a
    // non-participant seller as BAD_REQUEST. That is a meaningful, actionable
    // difference from a generic create failure; keep it without leaking the
    // backend's internal text.
    if (_isDirectChatCreate && errorCode == 'BAD_REQUEST') {
      return context.l10n.catalogCreateForSaleChatContextInvalid;
    }
    return creationFailureMessage(context.l10n, failure);
  }

  String _createForSaleAccessMessage(
    AppLocalizations l10n,
    AuthState authState,
  ) {
    return switch (authState) {
      AuthStateAuthenticated(:final user) when user.hasSellerProfile != true =>
        l10n.catalogCreateForSaleAccessSellerProfile,
      AuthStateAuthenticated(:final user)
          when user.hasMarketAuthority != true =>
        user.isSellerSubscriptionExpired
            ? l10n.catalogCreateForSaleAccessExpired
            : l10n.catalogCreateForSaleAccessInactive,
      _ => l10n.catalogCreateForSaleAccessNotReady,
    };
  }
}

// ========================================================================
// INTERNAL WIDGETS (UI only components)
// ========================================================================

final _persistedRoomIdPattern = RegExp(
  r'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$',
);

bool _isPersistedRoomId(String value) =>
    _persistedRoomIdPattern.hasMatch(value.trim());

class _VisibilitySelector extends StatelessWidget {
  final ForSaleVisibility value;
  final ValueChanged<ForSaleVisibility> onChanged;

  const _VisibilitySelector({required this.value, required this.onChanged});

  @override
  Widget build(BuildContext context) {
    return IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(
            child: _VisibilityCard(
              key: const Key('for_sale_visibility_private'),
              value: ForSaleVisibility.private,
              selected: value == ForSaleVisibility.private,
              icon: Icons.lock_outline,
              title: context.l10n.forSaleVisibilityPrivate,
              description:
                  context.l10n.catalogCreateForSaleVisibilityPrivateDescription,
              onTap: () => onChanged(ForSaleVisibility.private),
            ),
          ),
          const SizedBox(width: AppMetrics.p8),
          Expanded(
            child: _VisibilityCard(
              key: const Key('for_sale_visibility_public'),
              value: ForSaleVisibility.public,
              selected: value == ForSaleVisibility.public,
              icon: Icons.public,
              title: context.l10n.forSaleVisibilityPublic,
              description:
                  context.l10n.catalogCreateForSaleVisibilityPublicDescription,
              onTap: () => onChanged(ForSaleVisibility.public),
            ),
          ),
        ],
      ),
    );
  }
}

class _VisibilityCard extends StatelessWidget {
  final ForSaleVisibility value;
  final bool selected;
  final IconData icon;
  final String title;
  final String description;
  final VoidCallback onTap;

  const _VisibilityCard({
    super.key,
    required this.value,
    required this.selected,
    required this.icon,
    required this.title,
    required this.description,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final accent = selected ? scheme.primary : scheme.outlineVariant;
    return Semantics(
      button: true,
      selected: selected,
      label: '$title. $description',
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(AppShape.r12),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 160),
          padding: const EdgeInsets.all(AppMetrics.p12),
          decoration: BoxDecoration(
            color: selected
                ? scheme.primaryContainer.withValues(alpha: 0.35)
                : scheme.surface,
            borderRadius: BorderRadius.circular(AppShape.r12),
            border: Border.all(color: accent, width: selected ? 2 : 1),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(
                    icon,
                    color: selected ? scheme.primary : scheme.onSurfaceVariant,
                  ),
                  const Spacer(),
                  if (selected)
                    Icon(Icons.check_circle, size: 18, color: scheme.primary),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                title,
                style: Theme.of(
                  context,
                ).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700),
              ),
              const SizedBox(height: 4),
              Text(
                description,
                style: Theme.of(
                  context,
                ).textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SectionTitle extends StatelessWidget {
  final String title;

  const _SectionTitle(this.title);

  @override
  Widget build(BuildContext context) {
    return Text(
      title,
      style: context.typeRoles.titleSection.copyWith(
        fontWeight: FontWeight.bold,
      ),
    );
  }
}

class _TitleField extends StatelessWidget {
  final TextEditingController controller;

  const _TitleField({required this.controller});

  @override
  Widget build(BuildContext context) {
    return AppTextField(
      controller: controller,
      labelText: context.l10n.catalogCreateTitleLabel,
      isRequired: true,
      hintText: context.l10n.catalogCreateTitleHint,
      validator: (value) {
        if (value == null || value.trim().isEmpty) {
          return context.l10n.catalogCreateTitleRequired;
        }
        // Canonical bound shared with Auction + backend (title 1..200).
        if (value.trim().length > 200) {
          return context.l10n.catalogCreateTitleMaxLength;
        }
        return null;
      },
    );
  }
}

class _DescriptionField extends StatelessWidget {
  final TextEditingController controller;

  const _DescriptionField({required this.controller});

  @override
  Widget build(BuildContext context) {
    return AppTextField(
      controller: controller,
      maxLines: 4,
      labelText: context.l10n.catalogCreateDescriptionLabel,
      hintText: context.l10n.catalogCreateDescriptionHint,
      validator: (value) {
        // Optional (empty accepted everywhere) with the canonical max 5000
        // shared with Auction + backend.
        if (value != null && value.length > 5000) {
          return context.l10n.catalogCreateDescriptionMaxLength;
        }
        return null;
      },
    );
  }
}

class _NegotiableToggle extends StatelessWidget {
  final bool initialValue;
  final void Function(bool) onChanged;

  const _NegotiableToggle({
    required this.initialValue,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    return SwitchListTile(
      title: Text(context.l10n.catalogCreateNegotiableTitle),
      subtitle: Text(context.l10n.catalogCreateNegotiableSubtitle),
      value: initialValue,
      onChanged: onChanged,
    );
  }
}

class _StockToggle extends StatelessWidget {
  final bool value;
  final ValueChanged<bool> onChanged;

  const _StockToggle({required this.value, required this.onChanged});

  @override
  Widget build(BuildContext context) {
    return SwitchListTile(
      title: Text(context.l10n.catalogCreateStockTitle),
      value: value,
      onChanged: onChanged,
    );
  }
}

class _StockField extends StatefulWidget {
  final int initialValue;
  final void Function(int) onChanged;

  const _StockField({required this.initialValue, required this.onChanged});

  @override
  State<_StockField> createState() => _StockFieldState();
}

class _StockFieldState extends State<_StockField> {
  late final TextEditingController _controller;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: widget.initialValue.toString());
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AppTextField(
      controller: _controller,
      keyboardType: TextInputType.number,
      labelText: context.l10n.catalogCreateStockLabel,
      isRequired: true,
      hintText: context.l10n.catalogCreateStockHint,
      helperText: context.l10n.catalogCreateStockHelper,
      validator: (value) {
        if (value == null || value.trim().isEmpty) {
          return context.l10n.catalogCreateStockRequired;
        }
        final stock = int.tryParse(value);
        if (stock == null || stock < 1) {
          return context.l10n.catalogCreateStockMinimum;
        }
        return null;
      },
      onChanged: (value) {
        final stock = int.tryParse(value);
        if (stock != null && stock >= 1) {
          widget.onChanged(stock);
        }
      },
    );
  }
}

class _PriceField extends StatefulWidget {
  final double? initialValue;
  final void Function(double?) onChanged;

  const _PriceField({required this.initialValue, required this.onChanged});

  @override
  State<_PriceField> createState() => _PriceFieldState();
}

class _PriceFieldState extends State<_PriceField> {
  static const int _minimumPrice = 10000;

  final _controller = TextEditingController();

  @override
  void initState() {
    super.initState();
    if (widget.initialValue != null) {
      // Canonical money-input display: grouped while the business value stays
      // a plain number (parse below).
      _controller.text = MoneyInputFormatter.display(
        widget.initialValue!.round(),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    return AppTextField(
      controller: _controller,
      keyboardType: TextInputType.number,
      inputFormatters: const [MoneyInputFormatter()],
      labelText: context.l10n.catalogCreatePriceLabel,
      isRequired: true,
      hintText: context.l10n.catalogCreatePriceHint,
      prefixText: CurrencyUtils.prefix,
      validator: (value) {
        if (value == null || value.isEmpty) {
          return context.l10n.catalogCreatePriceRequired;
        }
        final price = MoneyInputFormatter.parseAmount(value);
        if (price == null || price < _minimumPrice) {
          return context.l10n.catalogCreatePriceMinimum(
            CurrencyUtils.formatInt(_minimumPrice),
          );
        }
        return null;
      },
      onChanged: (value) {
        // Punctuation-free business value; the display grouping never leaves
        // the input.
        widget.onChanged(MoneyInputFormatter.parseAmount(value)?.toDouble());
      },
    );
  }
}

// Product-data entry (variety, gender+size, age, breeder, bloodline,
// certificates) lives in the shared CommerceKoiCoreFields /
// CommerceAdditionalInfoSection — never duplicated per screen. Variety
// options: KoiVarieties.all; gender options: KoiGender.

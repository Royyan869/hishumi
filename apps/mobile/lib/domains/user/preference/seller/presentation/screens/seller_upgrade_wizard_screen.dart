import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/config/seller_upgrade_config_entity.dart';
import 'package:hishumi/core/config/seller_upgrade_config_provider.dart'
    as config;
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart'
    show PaymentMethodOption;
import 'package:hishumi/domains/finance/transaction/payment/presentation/screens/payment_webview_screen.dart'
    show PaymentWebviewOutcome;
import 'package:hishumi/domains/finance/transaction/payment/presentation/widgets/payment_method_picker_sheet.dart';
import 'package:hishumi/domains/user/preference/seller/data/seller_providers.dart'
    show
        sellerRemoteDatasourceProvider,
        sellerRepositoryProvider,
        storePhotoUploadServiceProvider;
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_state.dart';
import 'package:hishumi/domains/user/preference/seller/domain/entities/seller_subscription_payment_methods.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/seller_payment_confirmation.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/seller_pending_payment_dialog.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_helpers.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_navigation_buttons.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_preview_widget.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/widgets/wizard/seller_wizard_step2_widget.dart';
import 'package:hishumi/domains/user/profile/profile.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/profile_view_provider.dart'
    show ProfileViewData, profileViewDataProvider;
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/helpers/canonical_phone_validator.dart';
import 'package:hishumi/shared/presentation/labels/validation_failure_labels.dart';
import 'package:hishumi/shared/helpers/canonical_username_validator.dart';
import 'package:go_router/go_router.dart';

/// Seller Upgrade Wizard
///
/// **REGISTRATION LIFECYCLE ONLY** — for users who are NOT yet sellers.
/// Renewal is a separate payment-only lifecycle owned by `SellerRenewalScreen`
/// (`/seller/renewal`). This wizard never runs onboarding, seller profile
/// mutation, or registration terms for an existing seller: it fails closed
/// with the `existingSeller` gate.
///
/// Flow:
/// 1. Package & seller terms
/// 2. Account prerequisites
/// 3. Store/farm information
/// 4. Preview & terms
/// 5. Payment
enum _SellerUpgradeWizardMode {
  unhydrated,
  unauthenticated,
  registration,
  existingSeller,
  restricted,
}

class _SellerPaymentOperationContext {
  final String initiatingUserId;
  final int requestEpoch;

  /// Payment id returned by the initiate call (POST /seller/subscription/initiate).
  /// Non-null once the Snap session exists; drives the on-demand status sync.
  final String? paymentId;

  const _SellerPaymentOperationContext({
    required this.initiatingUserId,
    required this.requestEpoch,
    this.paymentId,
  });

  _SellerPaymentOperationContext withPaymentId(String paymentId) {
    return _SellerPaymentOperationContext(
      initiatingUserId: initiatingUserId,
      requestEpoch: requestEpoch,
      paymentId: paymentId,
    );
  }
}

class SellerUpgradeWizardScreen extends ConsumerStatefulWidget {
  const SellerUpgradeWizardScreen({super.key});

  @override
  ConsumerState<SellerUpgradeWizardScreen> createState() =>
      _SellerUpgradeWizardScreenState();
}

class _SellerUpgradeWizardScreenState
    extends ConsumerState<SellerUpgradeWizardScreen> {
  final PageController _pageController = PageController();
  int _currentStep = 0;
  final int _totalSteps = 5;

  final _accountFormKey = GlobalKey<FormState>();
  final _storeFormKey = GlobalKey<FormState>();

  final _usernameController = TextEditingController();
  final _phoneController = TextEditingController();
  final _farmNameController = TextEditingController();

  String _initialUsername = '';
  String _initialPhone = '';
  String? _initialPrimaryAddressId;
  String _initialFarmName = '';
  String? _initialFarmPhotoDisplayUrl;
  String? _initialSelectedStorePhotoPath;
  final bool _initialAgreeToTerms = false;

  /// Canonical store-identity save state (option B): the store name and photo
  /// are persisted when the Store step completes — never from the payment
  /// path. `_isStoreIdentitySaved` is true only after the server confirms the
  /// write; `_storeSavedName` is the confirmed name. A later edit or a new
  /// photo draft invalidates the save (checked in [_canSubmit]) so the user
  /// must pass the Store step again before paying.
  bool _isStoreIdentitySaved = false;
  String? _storeSavedName;
  bool _isSavingStore = false;

  /// The account's primary address, read from the canonical address
  /// authority. This is deliberately a getter: the wizard must not keep its
  /// own copy that could drift from the address book.
  AddressEntity? get _primaryAddress => ref.read(primaryAddressProvider).value;

  /// UI state only — never an address copy.
  String? _primaryAddressError;
  bool _isLoadingPrimaryAddress = false;

  // Store photo draft state. Selecting a photo only records the LOCAL file
  // path for preview and later Store-step save — no bytes reach storage
  // until the Store step is completed. The storage key is produced by that
  // save-time upload and persisted through the canonical identity save; it
  // is never held as pre-save state. `_farmPhotoDisplayUrl` is the
  // previously-known server photo (preview fallback) and is cleared when a
  // new local draft is picked so the draft renders. Saving consumes the
  // draft (reset to null) so it can never be uploaded twice.
  String? _farmPhotoDisplayUrl;
  String? _selectedStorePhotoPath;
  bool _agreeToTerms = false;
  bool _isSubmitting = false;

  // PMF-02: the seller must explicitly choose a payment method, and the backend
  // is the sole fee authority. The methods payload carries the canonical
  // principal A plus, per method, the fee F and the gross A + F.
  SellerSubscriptionPaymentMethods? _subscriptionPaymentMethods;
  SellerSubscriptionPaymentMethod? _selectedSubscriptionMethod;
  bool _isLoadingSubscriptionMethods = false;
  String? _subscriptionMethodsError;

  /// Canonical payment-confirmation state: the id of the in-flight
  /// subscription payment awaiting backend activation. Non-null from the
  /// moment initiate returns until activation is confirmed. While set, the
  /// payment step renders a confirmation panel (never a fresh pay CTA) and
  /// the auth listener navigates to the Seller Dashboard the moment the
  /// canonical snapshot proves capability — background webhook or
  /// reconciliation completion must never require a cold start.
  String? _pendingPaymentId;

  ProviderSubscription<AuthState>? _authSubscription;
  ProviderSubscription<AsyncValue<ProfileViewData?>>? _profileSubscription;

  @override
  void initState() {
    super.initState();
    _authSubscription = ref.listenManual<AuthState>(
      authControllerProvider,
      _handleAuthStateChanged,
      fireImmediately: true,
    );

    for (final controller in [
      _usernameController,
      _phoneController,
      _farmNameController,
    ]) {
      controller.addListener(_markDirty);
    }
  }

  void _markDirty() {
    if (mounted) setState(() {});
  }

  String? _principalIdForState(AuthState state) {
    return switch (state) {
      AuthStateAuthenticated(:final user) => user.id,
      AuthStateLoading(:final principal) => principal?.uid,
      AuthStateFirebaseAuthenticated(:final userId) => userId,
      AuthStateSyncingWithBackend(:final userId) => userId,
      AuthStateRequiresProfileCompletion(:final userId) => userId,
      AuthStateAccountRestricted(:final user) => user.id,
      _ => null,
    };
  }

  _SellerUpgradeWizardMode _wizardModeFrom(
    AuthState authState,
    AuthUser? authenticatedUser,
  ) {
    if (authState is AuthStateAuthenticated) {
      return authenticatedUser?.hasSellerProfile == true
          ? _SellerUpgradeWizardMode.existingSeller
          : _SellerUpgradeWizardMode.registration;
    }

    if (authState is AuthStateAccountRestricted) {
      return _SellerUpgradeWizardMode.restricted;
    }

    if (authState is AuthStateUnauthenticated || authState is AuthStateError) {
      return _SellerUpgradeWizardMode.unauthenticated;
    }

    return _SellerUpgradeWizardMode.unhydrated;
  }

  String? _currentAuthenticatedUserId() {
    final authState = ref.read(authControllerProvider);
    if (authState is AuthStateAuthenticated) {
      return authState.user.id;
    }
    return null;
  }

  void _clearPrincipalBoundState() {
    if (!mounted) return;

    setState(() {
      _currentStep = 0;
      _usernameController.clear();
      _phoneController.clear();
      _farmNameController.clear();
      _initialUsername = '';
      _initialPhone = '';
      _initialPrimaryAddressId = null;
      _initialFarmName = '';
      _initialFarmPhotoDisplayUrl = null;
      _initialSelectedStorePhotoPath = null;
      _isStoreIdentitySaved = false;
      _storeSavedName = null;
      _isSavingStore = false;
      _primaryAddressError = null;
      _farmPhotoDisplayUrl = null;
      _selectedStorePhotoPath = null;
      _agreeToTerms = false;
      _isLoadingPrimaryAddress = false;
      _isSubmitting = false;
      _pendingPaymentId = null;
    });

    if (_pageController.hasClients) {
      _pageController.jumpToPage(0);
    }
  }

  void _bindProfileListener(String userId) {
    _profileSubscription?.close();
    // Canonical farm hydration: the public snapshot carries the store
    // projection; session identity (username/phone) is hydrated separately
    // from the authenticated snapshot and never from this read.
    _profileSubscription = ref.listenManual(profileViewDataProvider(userId), (
      previous,
      next,
    ) {
      if (next.hasValue) {
        _updateFromProfile(next.value?.profile);
      }
    }, fireImmediately: true);
  }

  void _hydrateAuthenticatedPrincipal(AuthUser user) {
    if (!mounted) return;

    setState(() {
      _usernameController.text = user.username;
      _phoneController.text = user.phoneNumber ?? '';
      _initialUsername = _usernameController.text.trim();
      _initialPhone = _phoneController.text.trim();
    });

    _bindProfileListener(user.id);
    unawaited(_loadPrimaryAddress());
  }

  void _handleAuthStateChanged(AuthState? previous, AuthState next) {
    final previousPrincipalId = previous == null
        ? null
        : _principalIdForState(previous);
    final nextPrincipalId = _principalIdForState(next);

    final principalChanged = previousPrincipalId != nextPrincipalId;
    if (principalChanged) {
      _principalEpoch++;
      _profileSubscription?.close();
      _profileSubscription = null;
      _clearPrincipalBoundState();
    }

    if (next is AuthStateAuthenticated) {
      _hydrateAuthenticatedPrincipal(next.user);
      // FIRST-ACTIVATION NAVIGATION: while a subscription payment is awaiting
      // confirmation, the moment the canonical auth snapshot reports both the
      // seller profile and market authority, activation is proven — navigate
      // to the Seller Dashboard immediately (background webhook or
      // reconciliation completion must not require a cold start). Clearing
      // _pendingPaymentId first makes this path idempotent against a
      // concurrent dialog confirmation.
      if (_pendingPaymentId != null &&
          next.user.hasSellerProfile == true &&
          next.user.hasMarketAuthority == true) {
        _handleRegistrationSuccess();
      }
      return;
    }

    if (next is AuthStateAccountRestricted ||
        next is AuthStateUnauthenticated ||
        next is AuthStateError) {
      _profileSubscription?.close();
      _profileSubscription = null;
      _clearPrincipalBoundState();
    }
  }

  int _principalEpoch = 0;

  bool _isCurrentPrincipalRequest(int requestEpoch, String? userId) {
    if (!mounted) return false;
    if (requestEpoch != _principalEpoch) return false;
    return _currentAuthenticatedUserId() == userId;
  }

  void _updateFromProfile(ProfileEntity? profile) {
    if (!mounted || profile == null) return;

    setState(() {
      final farm = profile.farmInfo;
      if (farm != null) {
        _farmNameController.text = _farmNameController.text.isEmpty
            ? farm.farmName
            : _farmNameController.text;
        _farmPhotoDisplayUrl ??= farm.farmPhotoUrl;
      }

      if (_initialFarmName.isEmpty &&
          _farmNameController.text.trim().isNotEmpty) {
        _initialFarmName = _farmNameController.text.trim();
      }
      _initialFarmPhotoDisplayUrl ??= _farmPhotoDisplayUrl;
    });
  }

  Future<void> _loadPrimaryAddress() async {
    final requestEpoch = _principalEpoch;
    final userId = _currentAuthenticatedUserId();
    if (userId == null) return;

    if (mounted) {
      setState(() {
        _isLoadingPrimaryAddress = true;
        _primaryAddressError = null;
      });
    }

    try {
      // This method can be invoked from the auth listener during initState.
      // Provider writes are illegal while the tree is building, so defer the
      // canonical load to the next event-loop turn.
      await Future<void>.delayed(Duration.zero);

      // ONE authority: the account address book. The wizard reads the primary
      // through `primaryAddressProvider`; it never performs its own
      // independent primary read.
      await ref.read(addressProvider.notifier).loadAddresses(userId);

      if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
        return;
      }

      _syncPrimaryAddressFromAuthority();
    } finally {
      if (mounted && _isCurrentPrincipalRequest(requestEpoch, userId)) {
        setState(() => _isLoadingPrimaryAddress = false);
      }
    }
  }

  /// Reflects the canonical provider into the wizard's UI-only error state.
  /// No network call and no local address copy.
  void _syncPrimaryAddressFromAuthority() {
    if (!mounted) return;
    final addressState = ref.read(addressProvider);
    final primary = ref.read(primaryAddressProvider).value;

    setState(() {
      if (addressState.addresses.hasError ||
          addressState.refreshError != null) {
        _primaryAddressError = context.l10n.sellerWizardLoadAddressFailed;
        return;
      }
      _primaryAddressError = primary == null
          ? context.l10n.sellerWizardAddPrimaryAddressFirst
          : null;
      if (primary != null) {
        _initialPrimaryAddressId ??= primary.id;
      }
    });
  }

  Widget _buildReadOnlyStatusCard({
    required String title,
    required IconData icon,
    required String value,
    String? note,
  }) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            icon,
            size: AppIconSize.action,
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  value,
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
                if (note != null) ...[
                  const SizedBox(height: 4),
                  Text(
                    note,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildPrimaryAddressSection() {
    final address = _primaryAddress;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                context.l10n.sellerWizardPrimaryAddressLabelRequired,
                style: context.typeRoles.bodyDense.copyWith(
                  fontWeight: FontWeight.w600,
                  color: Theme.of(context).colorScheme.onSurface,
                ),
              ),
            ),
            TextButton.icon(
              onPressed: _isLoadingPrimaryAddress
                  ? null
                  : _showPrimaryAddressDialog,
              icon: Icon(
                address == null ? Icons.add_location_alt_outlined : Icons.edit,
                size: AppIconSize.action,
              ),
              label: Text(
                address == null
                    ? context.l10n.sellerWizardAddAddress
                    : context.l10n.sellerWizardEditAddress,
              ),
            ),
          ],
        ),
        const SizedBox(height: 12),
        if (_isLoadingPrimaryAddress)
          const LinearProgressIndicator(minHeight: 2),
        if (_isLoadingPrimaryAddress) const SizedBox(height: 12),
        if (address != null)
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(AppMetrics.p16),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.surface,
              borderRadius: BorderRadius.circular(AppShape.r12),
              border: Border.all(
                color: Theme.of(context).colorScheme.outlineVariant,
              ),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(
                      Icons.warehouse_outlined,
                      size: AppIconSize.action,
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        (address.nickname?.trim().isNotEmpty ?? false)
                            ? address.nickname!.trim()
                            : address.city.name,
                        style: context.typeRoles.bodyDense.copyWith(
                          fontWeight: FontWeight.w600,
                          color: Theme.of(context).colorScheme.onSurface,
                        ),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                AddressLocationText(
                  location: address.fullAddress,
                  mode: AddressLocationMode.detail,
                  style: context.typeRoles.bodyDense.copyWith(
                    height: 1.5,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          )
        else
          Container(
            width: double.infinity,
            padding: const EdgeInsets.all(AppMetrics.p16),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.surfaceContainerLow,
              borderRadius: BorderRadius.circular(AppShape.r12),
              border: Border.all(
                color: Theme.of(context).colorScheme.outlineVariant,
              ),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  context.l10n.sellerWizardNoPrimaryAddress,
                  style: context.typeRoles.bodyDense.copyWith(
                    fontWeight: FontWeight.w600,
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  context.l10n.sellerWizardNoPrimaryAddressBody,
                  style: context.typeRoles.labelMicro.copyWith(
                    height: 1.4,
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        if (_primaryAddressError != null) ...[
          const SizedBox(height: 8),
          Text(
            _primaryAddressError!,
            style: context.typeRoles.labelMicro.copyWith(
              color: context.statusColors.error,
            ),
          ),
        ],
      ],
    );
  }

  Future<void> _showPrimaryAddressDialog() async {
    final userId = _currentAuthenticatedUserId();
    if (userId == null) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    FocusManager.instance.primaryFocus?.unfocus();

    final saved = await AddressFormDialog.show(
      context,
      addressToEdit: _primaryAddress,
    );

    if (saved == true) {
      // The form writes through the canonical notifier, which already
      // reloaded the book. Reflect that state; do not fetch a second copy.
      _syncPrimaryAddressFromAuthority();
    }
  }

  @override
  void dispose() {
    _authSubscription?.close();
    _profileSubscription?.close();
    for (final controller in [
      _usernameController,
      _phoneController,
      _farmNameController,
    ]) {
      controller.removeListener(_markDirty);
      controller.dispose();
    }
    _pageController.dispose();
    super.dispose();
  }

  bool get _isAccountStepValid {
    return SellerWizardHelpers.isAccountStepValid(
      username: _usernameController.text.trim(),
      phoneNumber: _phoneController.text.trim(),
      primaryAddress: _primaryAddress?.fullAddress.trim() ?? '',
    );
  }

  bool get _isStoreStepValid => SellerWizardHelpers.isStoreStepValid(
    storeName: _farmNameController.text.trim(),
  );

  bool get _canSubmit =>
      _isAccountStepValid &&
      _isStoreStepValid &&
      _agreeToTerms &&
      _isStoreIdentitySaved &&
      _selectedStorePhotoPath == null &&
      _farmNameController.text.trim() == _storeSavedName;

  bool get _hasAnyChanges {
    return _usernameController.text.trim() != _initialUsername ||
        _phoneController.text.trim() != _initialPhone ||
        _primaryAddress?.id != _initialPrimaryAddressId ||
        _farmNameController.text.trim() != _initialFarmName ||
        _farmPhotoDisplayUrl != _initialFarmPhotoDisplayUrl ||
        _selectedStorePhotoPath != _initialSelectedStorePhotoPath ||
        _agreeToTerms != _initialAgreeToTerms;
  }

  @override
  Widget build(BuildContext context) {
    // Keep the canonical address book alive and rebuild when it changes.
    ref.watch(primaryAddressProvider);
    final configAsync = ref.watch(config.sellerUpgradeConfigProvider);
    final packageConfig = configAsync.asData?.value;
    final packageStepWidget = configAsync.when(
      data: (data) => _buildPackageDisclosureStep(data),
      loading: () => _buildPackageLoadingStep(),
      error: (error, _) => _buildPackageErrorStep(error.toString()),
    );
    final authState = ref.watch(authControllerProvider);
    final authenticatedUser = ref.watch(authenticatedUserProvider);
    final wizardMode = _wizardModeFrom(authState, authenticatedUser);
    // Canonical seller lifecycle: identity is defined by ACTIVATION
    // (hasSellerProfile mirrors seller_subscription_status != 'none'). Expiry /
    // renewal copy is owned by sellerSubscriptionStatus via SellerState.
    final sellerState = SellerState.fromAuthUser(authenticatedUser);
    final isEmailVerified = authState is AuthStateAuthenticated
        ? authState.user.isEmailVerified
        : false;
    final previewStepWidget = packageConfig == null
        ? _buildPackagePendingStep(
            context.l10n.sellerWizardPreviewPackagePending,
          )
        : SellerWizardPreviewWidget(
            username: _usernameController.text.trim(),
            phoneNumber: _phoneController.text.trim(),
            primaryAddress: _primaryAddress?.fullAddress.trim() ?? '',
            emailVerified: isEmailVerified,
            farmName: _farmNameController.text.trim(),
            farmPhotoUrl: _farmPhotoDisplayUrl,
            selectedStorePhotoPath: _selectedStorePhotoPath,
            packageFee: packageConfig.yearlyFee,
            packageDurationDays: packageConfig.durationDays,
            agreeToTerms: _agreeToTerms,
            onAgreeToTermsChanged: (value) =>
                setState(() => _agreeToTerms = value),
          );
    final paymentStepWidget = packageConfig == null
        ? _buildPackagePendingStep(
            context.l10n.sellerWizardPaymentPackagePending,
          )
        : _buildPaymentStep(packageConfig);
    final canAdvanceFromPackage =
        packageConfig != null && packageConfig.isEnabled;
    // Registration wizard is only for first-time sellers; renewal uses SellerRenewalScreen.
    final isOperationalMode =
        wizardMode == _SellerUpgradeWizardMode.registration;

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, result) async {
        if (didPop) return;

        if (_currentStep > 0) {
          _previousStep();
          return;
        }

        final shouldPop = await SellerWizardHelpers.showExitConfirmation(
          context,
          _hasAnyChanges,
        );
        if (shouldPop && context.mounted) {
          Navigator.of(context).pop();
        }
      },
      child: Scaffold(
        appBar: AppBarCustom(
          title: switch (wizardMode) {
            _SellerUpgradeWizardMode.registration =>
              context.l10n.sellerWizardTitleRegistration,
            _SellerUpgradeWizardMode.existingSeller =>
              context.l10n.sellerWizardTitleUpgrade,
            _SellerUpgradeWizardMode.restricted =>
              context.l10n.sellerWizardTitleRestricted,
            _SellerUpgradeWizardMode.unauthenticated =>
              context.l10n.sellerLoginRequiredTitle,
            _SellerUpgradeWizardMode.unhydrated =>
              context.l10n.sellerWizardTitleUnhydrated,
          },
          leading: IconButton(
            icon: Icon(Icons.close, semanticLabel: context.l10n.close),
            onPressed: () async {
              final shouldPop = await SellerWizardHelpers.showExitConfirmation(
                context,
                _hasAnyChanges,
              );
              if (shouldPop && context.mounted) {
                Navigator.of(context).pop();
              }
            },
          ),
          // Canonical Page Info trigger: the page owns the action, the surface
          // is the shared AppDialog.info authority.
          actions: [
            IconButton(
              icon: const Icon(Icons.help_outline),
              tooltip: context.l10n.sellerHelpTooltip,
              onPressed: _showSellerInfo,
            ),
          ],
        ),
        body: isOperationalMode
            ? Column(
                children: [
                  WizardProgressIndicator(
                    currentStep: _currentStep,
                    totalSteps: _totalSteps,
                    stepLabels: [
                      context.l10n.sellerWizardStepPackage,
                      context.l10n.sellerWizardStepAccount,
                      context.l10n.sellerWizardStepStore,
                      context.l10n.sellerWizardStepPreview,
                      context.l10n.sellerWizardStepPayment,
                    ],
                  ),
                  Expanded(
                    child: PageView(
                      controller: _pageController,
                      physics: const NeverScrollableScrollPhysics(),
                      onPageChanged: (index) =>
                          setState(() => _currentStep = index),
                      children: [
                        packageStepWidget,
                        _buildAccountStep(
                          isEmailVerified,
                          authState is AuthStateAuthenticated
                              ? authState.user.email
                              : '',
                        ),
                        SellerWizardStep2Widget(
                          formKey: _storeFormKey,
                          farmNameController: _farmNameController,
                          onStorePhotoUpload: _handleStorePhotoUpload,
                          farmPhotoUrl: _farmPhotoDisplayUrl,
                          selectedStorePhotoPath: _selectedStorePhotoPath,
                          isStorePhotoUploading: _isSavingStore,
                        ),
                        previewStepWidget,
                        paymentStepWidget,
                      ],
                    ),
                  ),
                  SellerWizardNavigationButtons(
                    currentStep: _currentStep,
                    totalSteps: _totalSteps,
                    isCurrentStepValid: switch (_currentStep) {
                      0 => canAdvanceFromPackage,
                      1 => _isAccountStepValid,
                      2 => _isStoreStepValid,
                      3 => _agreeToTerms,
                      4 =>
                        _canSubmit &&
                            canAdvanceFromPackage &&
                            _selectedSubscriptionMethod != null,
                      _ => false,
                    },
                    // CONFIRMATION-PENDING: the primary action re-checks the
                    // in-flight payment — it never re-presents "Bayar
                    // Sekarang" as if the payment did not happen.
                    primaryLabel: _currentStep == 4 && _pendingPaymentId != null
                        ? context.l10n.sellerWizardCheckPaymentStatus
                        : null,
                    canSubmit: _currentStep == 4 && _pendingPaymentId != null
                        ? true
                        : _canSubmit && canAdvanceFromPackage,
                    onPrevious: _previousStep,
                    onNext: _nextStep,
                    onSubmit: _currentStep == 4 && _pendingPaymentId != null
                        ? _checkPendingPaymentConfirmation
                        : _submitUpgrade,
                  ),
                ],
              )
            : _buildWizardGate(
                icon: switch (wizardMode) {
                  _SellerUpgradeWizardMode.restricted => Icons.block,
                  _SellerUpgradeWizardMode.unauthenticated => Icons.login,
                  _SellerUpgradeWizardMode.existingSeller => Icons.storefront,
                  _SellerUpgradeWizardMode.unhydrated => Icons.hourglass_bottom,
                  _SellerUpgradeWizardMode.registration =>
                    Icons.hourglass_bottom,
                },
                title: switch (wizardMode) {
                  _SellerUpgradeWizardMode.restricted =>
                    context.l10n.sellerWizardGateRestrictedTitle,
                  _SellerUpgradeWizardMode.unauthenticated =>
                    context.l10n.sellerWizardGateLoginTitle,
                  _SellerUpgradeWizardMode.unhydrated =>
                    context.l10n.sellerWizardGateLoadingTitle,
                  _SellerUpgradeWizardMode.existingSeller =>
                    context.l10n.sellerWizardGateExistingTitle,
                  _SellerUpgradeWizardMode.registration =>
                    context.l10n.sellerWizardGateRegistrationTitle,
                },
                message: switch (wizardMode) {
                  _SellerUpgradeWizardMode.restricted =>
                    context.l10n.sellerWizardGateRestrictedBody,
                  _SellerUpgradeWizardMode.unauthenticated =>
                    context.l10n.sellerWizardGateLoginBody,
                  _SellerUpgradeWizardMode.unhydrated =>
                    context.l10n.sellerWizardGateLoadingBody,
                  _SellerUpgradeWizardMode.existingSeller =>
                    sellerState.isExpired
                        ? context.l10n.sellerWizardGateExistingExpiredBody
                        : context.l10n.sellerWizardGateExistingActiveBody,
                  _SellerUpgradeWizardMode.registration =>
                    context.l10n.sellerWizardGateRegistrationBody,
                },
                // Existing sellers cannot re-register. The payment-only
                // lifecycle hand-off uses canonical SellerState copy:
                // expired → Perpanjang. Active sellers get no renewal CTA.
                actionLabel:
                    wizardMode == _SellerUpgradeWizardMode.existingSeller
                    ? sellerState.isExpired
                          ? context.l10n.sellerWizardOpenRenewal
                          : null
                    : null,
                onAction: wizardMode == _SellerUpgradeWizardMode.existingSeller
                    ? sellerState.isExpired
                          ? () => context.push(RoutePaths.sellerRenewal)
                          : null
                    : null,
              ),
      ),
    );
  }

  Widget _buildWizardGate({
    required IconData icon,
    required String title,
    required String message,
    String? actionLabel,
    VoidCallback? onAction,
  }) {
    return Center(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(AppMetrics.p24),
        child: Container(
          width: double.infinity,
          padding: const EdgeInsets.all(AppMetrics.p24),
          margin: const EdgeInsets.symmetric(horizontal: AppMetrics.p8),
          decoration: BoxDecoration(
            color: Theme.of(context).colorScheme.surface,
            borderRadius: BorderRadius.circular(AppShape.r16),
            border: Border.all(
              color: Theme.of(context).colorScheme.outlineVariant,
            ),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                icon,
                size: AppIconSize.display,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
              const SizedBox(height: 16),
              Text(
                title,
                textAlign: TextAlign.center,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                  color: Theme.of(context).colorScheme.onSurface,
                ),
              ),
              const SizedBox(height: 12),
              Text(
                message,
                textAlign: TextAlign.center,
                style: context.typeRoles.bodyDense.copyWith(
                  height: 1.5,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
              if (actionLabel != null && onAction != null) ...[
                const SizedBox(height: 20),
                SizedBox(
                  width: double.infinity,
                  child: ElevatedButton(
                    onPressed: onAction,
                    child: Text(actionLabel),
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildAccountStep(bool isEmailVerified, String email) {
    return Form(
      key: _accountFormKey,
      child: ListView(
        padding: const EdgeInsets.all(AppMetrics.p24),
        children: [
          Text(
            context.l10n.sellerWizardAccountStepTitle,
            style: context.typeRoles.titleSection.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 16),
          _buildReadOnlyStatusCard(
            title: context.l10n.sellerWizardEmailLabel,
            icon: Icons.email_outlined,
            value: email.isNotEmpty ? email : '-',
            note: isEmailVerified
                ? context.l10n.sellerWizardVerified
                : context.l10n.sellerWizardNotVerified,
          ),
          const SizedBox(height: 24),
          if (_usernameController.text.trim().isNotEmpty)
            _buildReadOnlyStatusCard(
              title: context.l10n.sellerWizardUsernameLabel,
              icon: Icons.alternate_email,
              value: _usernameController.text.trim(),
            )
          else
            AppTextField(
              controller: _usernameController,
              labelText: context.l10n.sellerWizardUsernameLabel,
              isRequired: true,
              hintText: context.l10n.sellerWizardUsernameHint,
              prefixIcon: Icons.alternate_email,
              // Canonical username rule (same authority as sign-up /
              // complete-profile): no surface may accept a username the
              // backend identityusername contract would reject.
              validator: (value) =>
                  CanonicalUsernameValidator.normalizeAndValidate(value),
            ),
          const SizedBox(height: 16),
          AppTextField(
            controller: _phoneController,
            labelText: context.l10n.sellerWizardPhoneFieldLabel,
            isRequired: true,
            hintText: context.l10n.sellerWizardPhoneHint,
            prefixIcon: Icons.phone_outlined,
            keyboardType: TextInputType.phone,
            validator: (value) {
              final failure = CanonicalPhoneValidator.failure(value);
              if (failure == null) return null;
              return validationFailureMessage(context.l10n, failure);
            },
          ),
          const SizedBox(height: 16),
          _buildPrimaryAddressSection(),
        ],
      ),
    );
  }

  Widget _buildPackageDisclosureStep(SellerUpgradeConfigEntity upgradeConfig) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.sellerWizardPackageTitle,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            context.l10n.sellerWizardPackageIntro,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 24),
          _buildPaidPlanCard(upgradeConfig),
          if (!upgradeConfig.isEnabled) ...[
            const SizedBox(height: 16),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.all(AppMetrics.p16),
              decoration: BoxDecoration(
                color: context.statusColors.error.withValues(alpha: 0.08),
                borderRadius: BorderRadius.circular(AppShape.r12),
                border: Border.all(
                  color: context.statusColors.error.withValues(alpha: 0.2),
                ),
              ),
              child: Text(
                context.l10n.sellerWizardRegistrationDisabled,
                style: context.typeRoles.bodyDense.copyWith(
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ),
            ),
          ],
          const SizedBox(height: 24),
          _buildFeaturesList(),
        ],
      ),
    );
  }

  Widget _buildPaymentStep(SellerUpgradeConfigEntity upgradeConfig) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.sellerWizardStepPayment,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 16),
          _buildPaymentSection(upgradeConfig),
        ],
      ),
    );
  }

  Widget _buildPackageLoadingStep() {
    return _buildPackageStateCard(
      title: context.l10n.sellerWizardPackageTitle,
      message: context.l10n.sellerWizardPackageLoading,
      leading: const CircularProgressIndicator(strokeWidth: 2),
    );
  }

  Widget _buildPackageErrorStep(String error) {
    return _buildPackageStateCard(
      title: context.l10n.sellerWizardPackageTitle,
      message: context.l10n.sellerWizardPackageLoadFailed(error),
      leading: Icon(
        Icons.error_outline,
        color: context.statusColors.error,
        size: AppIconSize.emphasis,
      ),
      actionLabel: context.l10n.sellerWizardRetry,
      onAction: () => ref.invalidate(config.sellerUpgradeConfigProvider),
    );
  }

  Widget _buildPackagePendingStep(String message) {
    return _buildPackageStateCard(
      title: context.l10n.sellerWizardPackageTitle,
      message: message,
      leading: Icon(
        Icons.info_outline,
        color: Theme.of(context).colorScheme.secondary,
        size: AppIconSize.emphasis,
      ),
    );
  }

  Widget _buildPackageStateCard({
    required String title,
    required String message,
    Widget? leading,
    String? actionLabel,
    VoidCallback? onAction,
  }) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(AppMetrics.p16),
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.all(AppMetrics.p24),
        decoration: BoxDecoration(
          color: Theme.of(context).colorScheme.surface,
          borderRadius: BorderRadius.circular(AppShape.r16),
          border: Border.all(
            color: Theme.of(context).colorScheme.outlineVariant,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              title,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
                color: Theme.of(context).colorScheme.onSurface,
              ),
            ),
            const SizedBox(height: 16),
            if (leading != null) ...[leading, const SizedBox(height: 16)],
            Text(
              message,
              style: context.typeRoles.bodyDense.copyWith(
                height: 1.5,
                color: Theme.of(context).colorScheme.onSurfaceVariant,
              ),
            ),
            if (actionLabel != null && onAction != null) ...[
              const SizedBox(height: 16),
              SizedBox(
                width: double.infinity,
                child: ElevatedButton(
                  onPressed: onAction,
                  child: Text(actionLabel),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildPaidPlanCard(SellerUpgradeConfigEntity upgradeConfig) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p24),
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            Theme.of(context).colorScheme.secondary.withValues(alpha: 0.12),
            Theme.of(context).colorScheme.secondary.withValues(alpha: 0.06),
          ],
        ),
        borderRadius: BorderRadius.circular(AppShape.r16),
        border: Border.all(
          color: Theme.of(context).colorScheme.secondary.withValues(alpha: 0.5),
          width: 2,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.symmetric(
              horizontal: AppMetrics.p12,
              vertical: AppMetrics.p8,
            ),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.secondary,
              borderRadius: BorderRadius.circular(AppShape.r20),
            ),
            child: Text(
              context.l10n.sellerWizardActivationBadge,
              style: context.typeRoles.labelMicro.copyWith(
                color: Theme.of(context).colorScheme.onSecondary,
                fontWeight: FontWeight.bold,
              ),
            ),
          ),
          const SizedBox(height: 16),
          Text(
            context.l10n.sellerWizardActivationTitle,
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Text(
                AppFormatters.formatCurrency(upgradeConfig.yearlyFee),
                style: context.typeRoles.titleProminent.copyWith(
                  fontWeight: FontWeight.bold,
                  color: Theme.of(context).colorScheme.secondary,
                ),
              ),
              const SizedBox(width: 8),
              Padding(
                padding: const EdgeInsets.only(bottom: AppMetrics.p8),
                child: Text(
                  context.l10n.sellerWizardPerDuration(
                    upgradeConfig.durationDays,
                  ),
                  style: context.typeRoles.bodyDense.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _buildFeaturesList() {
    final features = [
      (context.l10n.sellerWizardFeatureForSale, Icons.inventory_2_outlined),
      (context.l10n.sellerWizardFeatureAuction, Icons.gavel),
      (context.l10n.sellerWizardFeaturePromotion, Icons.campaign_outlined),
      (context.l10n.sellerWizardFeatureValidity, Icons.verified_outlined),
    ];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.sellerWizardFeaturesTitle,
          style: context.typeRoles.titleCompact.copyWith(
            fontWeight: FontWeight.bold,
            color: Theme.of(context).colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 16),
        ...features.map(
          (feature) => Padding(
            padding: const EdgeInsets.only(bottom: AppMetrics.p12),
            child: Row(
              children: [
                Container(
                  width: 24,
                  height: 24,
                  decoration: BoxDecoration(
                    color: context.statusColors.success.withValues(alpha: 0.1),
                    shape: BoxShape.circle,
                  ),
                  child: Icon(
                    Icons.check,
                    color: context.statusColors.success,
                    size: AppIconSize.inlineGlyph,
                  ),
                ),
                const SizedBox(width: 12),
                Icon(
                  feature.$2,
                  size: AppIconSize.action,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    feature.$1,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 4),
        // Business truth (Owner decision A): the Seller status does not expire;
        // only the For Sale / Auction / Promotion capability is unavailable
        // while the subscription is expired.
        Text(
          context.l10n.sellerWizardExpiryNote,
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }

  Widget _buildPaymentSection(SellerUpgradeConfigEntity upgradeConfig) {
    // CONFIRMATION-PENDING STATE: once a payment has been initiated, this
    // step never re-presents a pay CTA as if the payment did not happen. It
    // shows a confirmation panel until the backend proves activation.
    if (_pendingPaymentId != null) {
      return _buildPaymentConfirmationPanel();
    }
    // PMF-02: once the canonical methods payload is loaded it is the money
    // authority for the whole summary — principal A, fee F per method, and the
    // gross A + F. The config disclosure value is only a placeholder while the
    // methods are still loading.
    final methods = _subscriptionPaymentMethods;
    final availableMethods = methods?.methods ?? const [];
    final principalAmount =
        (methods?.principalAmount ?? upgradeConfig.yearlyFee.round())
            .toDouble();
    final selectedMethod = _selectedSubscriptionMethod;
    final feeAmount = (selectedMethod?.serviceFeeAmount ?? 0).toDouble();

    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.sellerWizardPaymentSummaryTitle,
            style: context.typeRoles.titleCompact.copyWith(
              fontWeight: FontWeight.bold,
              color: Theme.of(context).colorScheme.onSurface,
            ),
          ),
          const SizedBox(height: 16),
          _buildPaymentRow(
            context.l10n.sellerWizardYearlySubscription,
            principalAmount,
          ),
          const SizedBox(height: 12),
          PaymentMethodTrigger(
            selectedMethodCode: selectedMethod?.methodCode,
            selectedMethodDisplayName: selectedMethod?.displayName,
            isLoading: _isLoadingSubscriptionMethods,
            hasMethods: availableMethods.isNotEmpty,
            errorMessage: _subscriptionMethodsError,
            onTap: availableMethods.isEmpty
                ? () => unawaited(
                    _ensureSubscriptionPaymentMethodsLoaded(force: true),
                  )
                : () => unawaited(_selectSubscriptionPaymentMethod()),
            onRetry: () =>
                unawaited(_ensureSubscriptionPaymentMethodsLoaded(force: true)),
          ),
          if (selectedMethod != null) ...[
            const SizedBox(height: 12),
            _buildPaymentRow(context.l10n.sellerWizardServiceFee, feeAmount),
          ],
          const Divider(height: 24),
          _buildPaymentRowText(
            context.l10n.sellerWizardTotal,
            selectedMethod == null
                ? context.l10n.sellerWizardNotSelected
                : AppFormatters.formatCurrency(
                    selectedMethod.grossAmount.toDouble(),
                  ),
            isBold: true,
          ),
          if (_isStoreIdentitySaved && _storeSavedName != null) ...[
            const SizedBox(height: 12),
            Row(
              children: [
                Icon(
                  Icons.check_circle,
                  size: AppIconSize.inlineGlyph,
                  color: context.statusColors.success,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    context.l10n.sellerWizardStoreIdentitySaved(
                      _storeSavedName!,
                    ),
                    style: context.typeRoles.labelMicro.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ],
          const SizedBox(height: 12),
          Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: context.statusColors.info.withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(AppShape.r8),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.info_outline,
                  size: AppIconSize.inlineGlyph,
                  color: Theme.of(context).colorScheme.secondary,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    context.l10n.sellerWizardRedirectNotice,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  /// Confirmation-pending panel: replaces the payment summary + pay CTA once
  /// a payment has been initiated. States that the payment is being confirmed
  /// (never "failed", never "pay again") and offers the ONE explicit recheck
  /// action, which reopens the canonical pending dialog.
  Widget _buildPaymentConfirmationPanel() {
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surface,
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const SizedBox(
                height: 20,
                width: 20,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  context.l10n.sellerWizardPaymentConfirming,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.bold,
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          Text(
            context.l10n.sellerWizardPaymentConfirmingBody,
            style: context.typeRoles.bodyDense.copyWith(
              height: 1.5,
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 16),
          SizedBox(
            width: double.infinity,
            child: OutlinedButton.icon(
              onPressed: _checkPendingPaymentConfirmation,
              icon: const Icon(Icons.refresh),
              label: Text(context.l10n.sellerWizardCheckPaymentStatus),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildPaymentRowText(
    String label,
    String amountText, {
    bool isBold = false,
  }) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: Text(
            label,
            style: context.typeRoles.bodyDense.copyWith(
              fontWeight: isBold ? FontWeight.bold : FontWeight.normal,
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
        ),
        const SizedBox(width: 8),
        Text(
          amountText,
          style:
              (isBold
                      ? context.typeRoles.titleCompact
                      : context.typeRoles.bodyDense)
                  .copyWith(
                    fontWeight: isBold ? FontWeight.bold : FontWeight.w600,
                    color: Theme.of(context).colorScheme.onSurface,
                  ),
        ),
      ],
    );
  }

  Widget _buildPaymentRow(String label, double amount, {bool isBold = false}) {
    return _buildPaymentRowText(
      label,
      AppFormatters.formatCurrency(amount),
      isBold: isBold,
    );
  }

  Future<void> _nextStep() async {
    if (_currentStep == 0) {
      final configAsync = ref.read(config.sellerUpgradeConfigProvider);
      final packageConfig = configAsync.asData?.value;
      if (packageConfig == null) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardPackageStillLoading,
        );
        return;
      }
      if (!packageConfig.isEnabled) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardRegistrationDisabled,
        );
        return;
      }
      await _goToStep(_currentStep + 1);
      return;
    } else if (_currentStep == 1) {
      final valid = _accountFormKey.currentState?.validate() ?? false;
      if (!valid) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardCompleteAccountData,
        );
        return;
      }

      if (_primaryAddress == null) {
        setState(() {
          _primaryAddressError =
              context.l10n.sellerWizardPrimaryAddressRequired;
        });
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardPrimaryAddressRequiredSnack,
        );
        return;
      }

      final saved = await _saveAccountPrerequisites();
      if (!saved || !mounted) return;
    } else if (_currentStep == 2) {
      final valid = _storeFormKey.currentState?.validate() ?? false;
      if (!valid || !_isStoreStepValid) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardCompleteStoreInfo,
        );
        return;
      }
      if (_isSavingStore) return;

      // Canonical store-identity save (option B): the name and photo are
      // persisted HERE, on the Store step. The user advances only after the
      // server confirms the write — never with an unsaved identity.
      final saved = await _saveStoreIdentity();
      if (!saved || !mounted) return;
    } else if (_currentStep == 3) {
      if (!_agreeToTerms) {
        AppSnackBar.showError(context, context.l10n.sellerWizardAcceptTerms);
        return;
      }
    }

    await _goToStep(_currentStep + 1);
  }

  void _previousStep() {
    if (_currentStep > 0) {
      unawaited(_goToStep(_currentStep - 1));
    }
  }

  Future<void> _goToStep(int step) async {
    if (!mounted) return;

    setState(() => _currentStep = step);
    await _pageController.animateToPage(
      _currentStep,
      duration: AppMotion.settled,
      curve: Curves.easeInOut,
    );

    if (step == _totalSteps - 1) {
      // PMF-02: the payment step cannot render without the canonical methods
      // (each carries the backend fee and gross), so load them on entry.
      unawaited(_ensureSubscriptionPaymentMethodsLoaded());
    }
  }

  Future<bool> _saveAccountPrerequisites() async {
    final requestEpoch = _principalEpoch;
    final userId = _currentAuthenticatedUserId();
    if (userId == null) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return false;
    }

    // D2 HARD GATE (design scope v2): no client-side email-verification
    // preflight — every authenticated user is already verified. The backend
    // stays authoritative (EMAIL_VERIFICATION_REQUIRED handler on submit).

    final primaryAddress = _primaryAddress?.fullAddress.trim();
    if (primaryAddress == null || primaryAddress.isEmpty) {
      if (mounted) {
        setState(() {
          _primaryAddressError =
              context.l10n.sellerWizardPrimaryAddressRequired;
        });
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardPrimaryAddressRequiredSnack,
        );
      }
      return false;
    }

    final result = await ref
        .read(authRepositoryProvider)
        .updateProfile(
          username: _usernameController.text.trim(),
          phoneNumber: _phoneController.text.trim(),
        );

    if (result.isError) {
      if (mounted) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardSaveAccountFailed,
        );
      }
      return false;
    }

    if (!_isCurrentPrincipalRequest(requestEpoch, userId)) {
      return false;
    }

    // 4E-2 P2-B: updateProfile returns a patch, not a session snapshot, so
    // the live session still carries the pre-save username/phone. Re-read
    // the canonical GET /users/me snapshot so the session never goes stale.
    // Safe mid-wizard: forceRefreshAuthState is in-place and
    // publish-only-if-changed, and the router never redirects an
    // Authenticated session off /seller/upgrade (only /auth*, /welcome and
    // /splash redirect to /home). A no-op refresh publishes nothing.
    await ref.read(authControllerProvider.notifier).forceRefreshAuthState();

    if (!_isCurrentPrincipalRequest(requestEpoch, userId)) {
      return false;
    }
    // The canonical snapshot changed identity-relevant data: refetch it.
    // (The seller PATCH path invalidates the same provider on success, so
    // the store extension cannot go stale whichever write landed last.)
    ref.invalidate(profileViewDataProvider(userId));
    if (mounted) {
      setState(() {
        _primaryAddressError = null;
      });
    }
    return true;
  }

  /// Canonical store-identity save — the SINGLE authority that persists the
  /// store name and photo during registration.
  ///
  /// Business truth (option B): identity is saved when the Store step
  /// completes. The payment path never writes identity.
  ///
  /// Contract sequence, each step authoritative:
  /// 1. Snapshot the name and photo draft (single-flight).
  /// 2. Upload a photo draft to the fixed key `images/stores/{userId}.jpg`.
  /// 3. `POST /seller/onboarding` — create-once: creates the profile when
  ///    missing, returns the existing row untouched when present.
  /// 4. `GET /seller/profile` — read the server truth, including the
  ///    `store_image_version` token required for photo writes.
  /// 5. `PATCH /seller/profile` — only for fields that actually differ from
  ///    the server truth, with the fresh version token when the photo is
  ///    part of the write. Name-only writes carry no token (backend ignores
  ///    it); photo writes without it are rejected with 409.
  ///
  /// Returns true only after the server confirms the write. The UI state
  /// (display photo, saved snapshot) is adopted from the server response,
  /// never from unconfirmed local values, and the photo draft is consumed so
  /// it cannot be uploaded twice.
  Future<bool> _saveStoreIdentity() async {
    final requestEpoch = _principalEpoch;
    final userId = _currentAuthenticatedUserId();
    if (userId == null) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return false;
    }

    // Submission snapshot: the name and draft that are actually saved.
    final storeName = _farmNameController.text.trim();
    final draftPath = _selectedStorePhotoPath;
    if (storeName.isEmpty) {
      if (mounted) {
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardCompleteStoreInfo,
        );
      }
      return false;
    }

    // Fast path: already saved and nothing changed since — no redundant
    // upload or writes.
    if (_isStoreIdentitySaved &&
        draftPath == null &&
        storeName == _storeSavedName) {
      return true;
    }

    if (mounted) setState(() => _isSavingStore = true);
    final loading = AppDialog.loading(context: context);

    try {
      // 2. Photo upload (only when a new draft was picked).
      String? storeImageKey;
      String? uploadedDisplayUrl;
      if (draftPath != null) {
        final uploadResult = await ref
            .read(storePhotoUploadServiceProvider)
            .uploadStorePhoto(userId: userId, imagePath: draftPath);

        if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
          return false;
        }
        if (uploadResult.isError || uploadResult.data == null) {
          if (mounted) {
            AppSnackBar.showError(
              context,
              context.l10n.sellerWizardUploadStorePhotoFailed,
            );
          }
          return false;
        }
        // Persist the canonical storage key; render the upload's read URL.
        // The server profile carries the key only, never a displayable URL.
        storeImageKey = uploadResult.data!.storageKey;
        uploadedDisplayUrl = uploadResult.data!.displayUrl;
      }

      // 3. Ensure the seller profile exists (create-once).
      try {
        await ref
            .read(sellerRemoteDatasourceProvider)
            .performOnboarding(storeName, storeImageUrl: storeImageKey);
      } on ApiException catch (e) {
        if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
          return false;
        }
        await _handleStoreSaveApiException(e);
        return false;
      } catch (_) {
        // Non-API failure (transport decode, unexpected throw): the save did
        // not confirm, so fail closed with identity wording instead of
        // letting an unhandled error escape the step.
        if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
          return false;
        }
        if (mounted) {
          AppSnackBar.showError(
            context,
            context.l10n.sellerWizardStoreNotSaved,
          );
        }
        return false;
      }

      if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
        return false;
      }

      // 4. Read the server truth (name, image key, version token).
      late final Map<String, dynamic> serverProfile;
      try {
        serverProfile = await ref
            .read(sellerRemoteDatasourceProvider)
            .getSellerProfile();
      } catch (_) {
        if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
          return false;
        }
        if (mounted) {
          AppSnackBar.showError(
            context,
            context.l10n.sellerWizardLoadStoreIdentityFailed,
          );
        }
        return false;
      }

      if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
        return false;
      }

      final serverName = (serverProfile['store_name'] as String?)?.trim();
      final serverImage = serverProfile['store_image_url'] as String?;
      final serverVersion = serverProfile['store_image_version'];
      final versionToken = serverVersion is num ? serverVersion.toInt() : null;

      final nameDiffers = serverName != storeName;
      final photoDiffers =
          storeImageKey != null && storeImageKey != serverImage;

      // 5. Correct only what differs. A first-time onboarding already
      // persisted both values, so this PATCH is skipped and no redundant
      // write (or version consumption) happens.
      var confirmedName = serverName ?? storeName;
      if (nameDiffers || photoDiffers) {
        if (photoDiffers && versionToken == null) {
          if (mounted) {
            AppSnackBar.showError(
              context,
              context.l10n.sellerWizardLoadStoreIdentityFailed,
            );
          }
          return false;
        }
        try {
          final updated = await ref
              .read(sellerRemoteDatasourceProvider)
              .updateSellerProfile(
                storeName: nameDiffers ? storeName : null,
                storeImageUrl: photoDiffers ? storeImageKey : null,
                expectedStoreImageVersion: photoDiffers ? versionToken : null,
              );
          final updatedName = (updated['store_name'] as String?)?.trim();
          if (updatedName != null && updatedName.isNotEmpty) {
            confirmedName = updatedName;
          } else if (nameDiffers) {
            confirmedName = storeName;
          }
        } on ApiException catch (e) {
          if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
            return false;
          }
          await _handleStoreSaveApiException(e);
          return false;
        } catch (_) {
          if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
            return false;
          }
          if (mounted) {
            AppSnackBar.showError(
              context,
              context.l10n.sellerWizardStoreNotSaved,
            );
          }
          return false;
        }

        if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
          return false;
        }
      }

      if (mounted) {
        setState(() {
          // Adopt the server-confirmed identity; consume the draft.
          // Preview uses the upload's read URL, never the persisted storage
          // key. When this save uploaded nothing, keep the previous valid URL.
          _farmPhotoDisplayUrl = uploadedDisplayUrl ?? _farmPhotoDisplayUrl;
          _selectedStorePhotoPath = null;
          _isStoreIdentitySaved = true;
          _storeSavedName = confirmedName;
          if (_farmNameController.text.trim() != confirmedName) {
            _farmNameController.text = confirmedName;
          }
        });
        AppSnackBar.showSuccess(
          context,
          context.l10n.sellerWizardStoreIdentitySavedSnack,
        );
      }
      // 4E-2 P2-A: the canonical profile snapshot carries the store
      // projection (farm name/photo). Refetch it now that the server has
      // confirmed the write, so consumer profile surfaces never read a stale
      // farm. Every failure path above returns false before reaching here,
      // so a failed save never triggers a success invalidation.
      if (_isCurrentPrincipalRequest(requestEpoch, userId)) {
        ref.invalidate(profileViewDataProvider(userId));
      }
      return true;
    } finally {
      loading.close();
      if (mounted) setState(() => _isSavingStore = false);
    }
  }

  /// Identity-save failures surface on the Store step with identity wording.
  /// Payment-initiation failures never reach this handler, so a payment
  /// problem can no longer be disguised as an identity problem (or vice
  /// versa). Version conflicts (409) get their own message instead of the
  /// generic save error.
  Future<void> _handleStoreSaveApiException(ApiException e) async {
    if (!mounted) return;
    if (e.code == 'STORE_IMAGE_CONFLICT' || e.statusCode == 409) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardStorePhotoChanged,
      );
      return;
    }
    switch (e.code) {
      case 'MISSING_REQUIREMENTS':
        final missing = _extractMissingRequirements(e.details);
        final labels = missing.isEmpty
            ? [context.l10n.sellerWizardDefaultPrereq]
            : missing.map(_formatRequirement).toList();
        await AppDialog.info(
          context: context,
          title: context.l10n.sellerWizardCompleteSellerPrereqTitle,
          message: context.l10n.sellerWizardPrereqStoreBody(
            labels.map((item) => '- $item').join('\n'),
          ),
          closeLabel: context.l10n.ok,
        );
        return;
      case 'EMAIL_VERIFICATION_REQUIRED':
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardEmailVerificationRequired,
        );
        return;
      case 'ACCOUNT_SUSPENDED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountSuspendedTitle,
          message: context.l10n.verificationAccountSuspendedBody,
          closeLabel: context.l10n.ok,
        );
        return;
      case 'ACCOUNT_BANNED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountBannedTitle,
          message: context.l10n.sellerWizardAccountBannedBody,
          closeLabel: context.l10n.ok,
        );
        return;
      default:
        AppSnackBar.showError(context, e.message);
    }
  }

  /// D1 deferral: picking a photo records ONLY the local draft. No bytes
  /// reach storage here — the single upload happens in [_saveStoreIdentity]
  /// when the Store step is completed. Re-picking replaces the draft, so
  /// only the last selection is ever uploaded.
  void _handleStorePhotoUpload() {
    // AUTHORITY: the store-photo owner is the HiShumi user ID from the
    // canonical auth state. Backend fixed-key validation
    // (images/stores/{user_id}.jpg) checks ownership against the JWT user ID —
    // a Firebase UID would always be rejected with INVALID_STORAGE_KEY.
    final requestEpoch = _principalEpoch;
    final userId = _currentAuthenticatedUserId();
    if (userId == null) {
      ref.read(navigationHandlerProvider).navigateToSignIn();
      return;
    }

    AvatarEditorWidget.showEditModal(
      context: context,
      cropTitle: context.l10n.sellerWizardCropStorePhotoTitle,
      onAvatarUpdated: (localPath) {
        if (!mounted || !_isCurrentPrincipalRequest(requestEpoch, userId)) {
          return;
        }
        _applyStorePhotoDraft(localPath);
      },
    );
  }

  /// Records the picked local path as the save-time draft. Pure local
  /// state: preview renders it, nothing is uploaded, and the previously
  /// stored photo reference is untouched until the Store step save succeeds.
  void _applyStorePhotoDraft(String? localPath) {
    setState(() {
      _selectedStorePhotoPath = localPath;
      if (localPath != null) {
        // Draft wins the preview over any previously known server photo.
        _farmPhotoDisplayUrl = null;
      } else {
        _selectedStorePhotoPath = null;
        _farmPhotoDisplayUrl = null;
      }
    });
  }

  /// Test seam for the draft step: drives exactly what the crop modal's
  /// callback drives ([_applyStorePhotoDraft]), without touching the native
  /// gallery. The modal→draft wiring above stays one line and untested by
  /// necessity (native picker); everything after the draft — no-upload
  /// until the Store step is saved, single save-time upload, ordering,
  /// retry — is proven behaviorally through this seam.
  @visibleForTesting
  void applyStorePhotoDraftForTest(String? localPath) {
    _applyStorePhotoDraft(localPath);
  }

  Future<void> _submitUpgrade() async {
    if (_isSubmitting) {
      return;
    }
    if (!_canSubmit) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardCompleteOnboardingSteps,
      );
      return;
    }

    // PMF-02: every payment flow carries a payment-method fee, so an explicit
    // method choice is a prerequisite, not a defaulted detail.
    if (_selectedSubscriptionMethod == null) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardSelectPaymentMethod,
      );
      return;
    }

    // Option B: identity is saved on the Store step. Payment never writes
    // identity — reaching here without a confirmed save means the flow was
    // bypassed, so fail closed with payment wording, not identity wording.
    if (!_isStoreIdentitySaved) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardFinishStoreStepFirst,
      );
      return;
    }

    final authState = ref.read(authControllerProvider);
    final authenticatedUser = ref.read(authenticatedUserProvider);
    final wizardMode = _wizardModeFrom(authState, authenticatedUser);
    if (wizardMode != _SellerUpgradeWizardMode.registration) {
      AppSnackBar.showError(context, context.l10n.sellerWizardAccountNotReady);
      return;
    }

    final configAsync = ref.read(config.sellerUpgradeConfigProvider);
    final upgradeConfig = configAsync.asData?.value;
    if (upgradeConfig == null) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardPackageStillLoading,
      );
      return;
    }
    if (!upgradeConfig.isEnabled) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardRegistrationDisabled,
      );
      return;
    }

    if (!mounted) return;
    setState(() => _isSubmitting = true);
    try {
      await _proceedToPayment(upgradeConfig);
    } finally {
      if (mounted) {
        setState(() => _isSubmitting = false);
      }
    }
  }

  Future<void> _proceedToPayment(
    SellerUpgradeConfigEntity upgradeConfig,
  ) async {
    if (!mounted) return;

    if (!upgradeConfig.isEnabled) {
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardRegistrationDisabled,
      );
      return;
    }

    final loading = AppDialog.loading(context: context);

    try {
      final requestEpoch = _principalEpoch;
      final userId = _currentAuthenticatedUserId();
      if (userId == null) {
        loading.close();
        ref.read(navigationHandlerProvider).navigateToSignIn();
        return;
      }

      final operationContext = _SellerPaymentOperationContext(
        initiatingUserId: userId,
        requestEpoch: requestEpoch,
      );

      // SUBMISSION SNAPSHOT: capture the chosen subscription method BEFORE
      // the first await so a step/selection change mid-flight cannot switch
      // the method that is actually paid.
      final selectedMethod = _selectedSubscriptionMethod;
      if (selectedMethod == null) {
        loading.close();
        if (!mounted) return;
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardSelectPaymentMethodFirst,
        );
        return;
      }

      // The seller profile (name + photo) was persisted when the Store step
      // completed. This path performs no upload, onboarding, or profile
      // update — payment initiation only.
      final paymentData = await ref
          .read(sellerRepositoryProvider)
          .initiateSubscriptionPayment(
            paymentMethodCode: selectedMethod.methodCode,
          );

      loading.close();

      final paymentUrl = paymentData['payment_url'] as String?;
      if (paymentUrl == null || paymentUrl.isEmpty) {
        _showError(context.l10n.sellerWizardPaymentUrlFailed);
        return;
      }
      // Thread the canonical payment id into the awaiting flow so every
      // subsequent "Cek status" actively syncs gateway truth instead of only
      // re-reading the local auth snapshot. Recording it also flips the
      // payment step into its confirmation-pending state — from here on the
      // UI never re-presents a fresh pay CTA for this attempt.
      final paymentId = paymentData['payment_id']?.toString();
      if (paymentId != null && paymentId.isNotEmpty) {
        setState(() => _pendingPaymentId = paymentId);
      }
      final paymentOperationContext = paymentId == null || paymentId.isEmpty
          ? operationContext
          : operationContext.withPaymentId(paymentId);

      if (!mounted) return;
      // Payment URLs are presented exclusively inside HiShumi's internal WebView.
      // External-browser payment navigation is obsolete and must not be reintroduced.
      // The WebView pop result is ONLY a return signal (finish redirect or
      // manual close) — never proof of activation. The canonical confirmation
      // below owns the outcome. The method code is passed only so the WebView
      // can show the external-app guidance for wallet methods.
      await context.push<PaymentWebviewOutcome>(
        '/payment-webview?url=${Uri.encodeComponent(paymentUrl)}'
        '&paymentMethodCode=${Uri.encodeComponent(selectedMethod.methodCode)}',
      );

      if (!mounted) return;
      await _showPaymentPendingDialog(
        operationContext: paymentOperationContext,
      );
    } on ApiException catch (e) {
      loading.close();
      if (!mounted) return;
      await _handleSubscriptionApiException(e);
    } catch (e) {
      loading.close();
      if (!mounted) return;
      AppSnackBar.showError(
        context,
        context.l10n.sellerWizardPaymentProcessFailed,
      );
    }
  }

  void _showError(String message) {
    if (!mounted) return;
    AppSnackBar.showError(context, message);
  }

  /// PMF-02: loads the canonical enabled subscription payment methods for the
  /// payment step. Each option carries the backend-calculated fee F and the
  /// resulting gross A + F — this client never computes either value.
  ///
  /// Idempotent: safe to call on every entry to the payment step, and used as
  /// the retry path when the first load failed.
  Future<void> _ensureSubscriptionPaymentMethodsLoaded({
    bool force = false,
  }) async {
    // Called fire-and-forget from _goToStep, which may resolve after the wizard
    // has been torn down (e.g. the principal switched mid-flow).
    if (!mounted) return;
    // Idempotent for automatic entry (force=false), but a RETRY must actually
    // re-fetch: a successful-but-empty response previously latched forever, so
    // tapping the empty state was a silent no-op that could never recover.
    if (_isLoadingSubscriptionMethods) return;
    if (!force && _subscriptionPaymentMethods != null) return;

    setState(() {
      _isLoadingSubscriptionMethods = true;
      _subscriptionMethodsError = null;
    });

    try {
      final methods = await ref
          .read(sellerRepositoryProvider)
          .getSubscriptionPaymentMethods();
      if (!mounted) return;

      // Drop a selection whose method is no longer enabled at the backend.
      final current = _selectedSubscriptionMethod;
      final stillAvailable =
          current != null &&
          methods.methods.any((m) => m.methodCode == current.methodCode);

      setState(() {
        _subscriptionPaymentMethods = methods;
        _selectedSubscriptionMethod = stillAvailable ? current : null;
        _isLoadingSubscriptionMethods = false;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _isLoadingSubscriptionMethods = false;
        _subscriptionMethodsError = e.code == 'NO_ACTIVE_CONFIG'
            ? context.l10n.sellerWizardSubscriptionConfigUnavailable
            : context.l10n.sellerWizardPaymentMethodsLoadFailed;
      });
    } catch (_) {
      if (!mounted) return;
      setState(() {
        _isLoadingSubscriptionMethods = false;
        _subscriptionMethodsError =
            context.l10n.sellerWizardPaymentMethodsLoadFailed;
      });
    }
  }

  /// Opens the canonical payment-method picker and records the seller's
  /// explicit choice. The picker renders backend-calculated fee and total only.
  Future<void> _selectSubscriptionPaymentMethod() async {
    final available = _subscriptionPaymentMethods?.methods ?? const [];
    if (available.isEmpty) return;

    final options = available
        .map(
          (m) => PaymentMethodOption(
            methodCode: m.methodCode,
            displayName: m.displayName,
            // The canonical option entity predates PMF-02 and names these
            // fields for the buyer checkout flow. For a subscription payment
            // they carry the seller subscription fee F and gross A + F exactly
            // as the backend calculated them.
            buyerPaymentFeeAmount: m.serviceFeeAmount,
            totalPayableAmount: m.grossAmount,
            feeDisclosure: m.feeDisclosure,
          ),
        )
        .toList();

    final selectedCode = await PaymentMethodPickerSheet.show(
      context,
      methods: options,
      selectedMethodCode: _selectedSubscriptionMethod?.methodCode,
    );
    if (!mounted || selectedCode == null) return;

    for (final method in available) {
      if (method.methodCode == selectedCode) {
        setState(() => _selectedSubscriptionMethod = method);
        return;
      }
    }
  }

  /// SINGLE canonical confirmation surface after the WebView returns (or when
  /// the user re-checks from the confirmation panel). The dialog owns the
  /// bounded 60-second poll plus the app-resume recheck; once it closes
  /// without confirmation the wizard STAYS in the pending-confirmation state
  /// (_pendingPaymentId != null) — the payment step renders a confirmation
  /// panel with an explicit recheck action, never a fresh pay CTA.
  Future<void> _showPaymentPendingDialog({
    required _SellerPaymentOperationContext operationContext,
  }) async {
    bool isCurrentPrincipal() => _isCurrentPrincipalRequest(
      operationContext.requestEpoch,
      operationContext.initiatingUserId,
    );
    await showSellerPendingPaymentDialog(
      context: context,
      content: _PaymentPendingContent(
        operationContext: operationContext,
        isCurrentOperationPrincipal: isCurrentPrincipal,
        onSuccess: () async {
          _handleRegistrationSuccess();
        },
      ),
    );
  }

  /// Explicit recheck from the confirmation panel and the bottom bar: reopen
  /// the canonical pending dialog (sync → canonical read → decide → navigate
  /// on confirm). Never initiates a new payment.
  Future<void> _checkPendingPaymentConfirmation() async {
    final paymentId = _pendingPaymentId;
    if (paymentId == null) return;
    final userId = _currentAuthenticatedUserId();
    if (userId == null) return;
    await _showPaymentPendingDialog(
      operationContext: _SellerPaymentOperationContext(
        initiatingUserId: userId,
        requestEpoch: _principalEpoch,
        paymentId: paymentId,
      ),
    );
  }

  /// Canonical destination for first-time activation: the fresh seller lands
  /// on the Seller Dashboard with the marketplace Home directly beneath it.
  ///
  /// Home is installed as the new root first (dropping this finished wizard and
  /// the payment WebView from the stack), then the dashboard is pushed on top
  /// of that root. The resulting stack is exactly `[/home, /seller/dashboard]`,
  /// so BOTH the automatic AppBar Back button and the device Back button return
  /// to Home — never out of the app, and never back into the wizard. The
  /// dashboard entry itself stays a normal `push`: callers that open it from
  /// Settings, the drawer, or a notification keep their own stack beneath it.
  ///
  /// `go` re-normalizes the stack, so a concurrent auth-listener / dialog
  /// confirmation re-running this handler still ends at the same two-page
  /// stack (idempotent; no origin flag is needed).
  ///
  /// Runs only after the canonical confirmation reported capability OR the
  /// auth listener observed capability appear while a payment was pending.
  void _handleRegistrationSuccess() {
    if (!mounted) return;
    // Clear first so a concurrent auth-listener cannot re-enter through the
    // pending-payment branch.
    setState(() => _pendingPaymentId = null);
    AppSnackBar.showSuccess(
      context,
      context.l10n.sellerWizardRegistrationSuccess,
    );
    final router = GoRouter.of(context);
    router.go(RoutePaths.home);
    unawaited(router.push(RoutePaths.sellerDashboard));
  }

  Future<void> _handleSubscriptionApiException(ApiException e) async {
    switch (e.code) {
      case 'NO_ACTIVE_CONFIG':
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardConfigUnavailableContactAdmin,
        );
        return;
      case 'MISSING_REQUIREMENTS':
        final missing = _extractMissingRequirements(e.details);
        final labels = missing.isEmpty
            ? [context.l10n.sellerWizardDefaultPrereq]
            : missing.map(_formatRequirement).toList();
        await AppDialog.info(
          context: context,
          title: context.l10n.sellerWizardCompleteSellerPrereqTitle,
          message: context.l10n.sellerWizardPrereqPaymentBody(
            labels.map((item) => '- $item').join('\n'),
          ),
          closeLabel: context.l10n.ok,
        );
        return;
      case 'EMAIL_VERIFICATION_REQUIRED':
        // Backend-rejection handler (defense-in-depth): the backend stays
        // the single authority for EMAIL_VERIFICATION_REQUIRED.
        AppSnackBar.showError(
          context,
          context.l10n.sellerWizardEmailVerificationRequired,
        );
        return;
      case 'ACCOUNT_SUSPENDED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountSuspendedTitle,
          message: context.l10n.verificationAccountSuspendedBody,
          closeLabel: context.l10n.ok,
        );
        return;
      case 'ACCOUNT_BANNED':
        await AppDialog.info(
          context: context,
          title: context.l10n.verificationAccountBannedTitle,
          message: context.l10n.sellerWizardAccountBannedBody,
          closeLabel: context.l10n.ok,
        );
        return;
      default:
        AppSnackBar.showError(context, e.message);
    }
  }

  List<String> _extractMissingRequirements(dynamic details) {
    if (details is Map<String, dynamic>) {
      final raw =
          details['missing_requirements'] ?? details['requires_verification'];
      if (raw is List) {
        return raw.map((item) => item.toString()).toList();
      }
    }
    return const [];
  }

  String _formatRequirement(String requirement) {
    final l10n = context.l10n;
    switch (requirement) {
      case 'email_verified':
        return l10n.sellerWizardRequirementEmailVerified;
      case 'username':
        return l10n.sellerWizardUsernameLabel;
      case 'phone_number':
        return l10n.sellerWizardRequirementPhone;
      case 'primary_address':
      case 'location':
        return l10n.sellerWizardRequirementPrimaryAddress;
      case 'seller_profile':
        return l10n.sellerWizardRequirementSellerProfile;
      default:
        return requirement.replaceAll('_', ' ');
    }
  }

  /// Canonical Page Info / Help surface for the registration wizard.
  ///
  /// The page owns the trigger; the surface is the shared `AppDialog.info`.
  /// This consolidates the secondary explanations that used to occupy wizard
  /// steps (registration mode, KYC/payout, account guidance, payment and
  /// activation).
  void _showSellerInfo() {
    AppDialog.info(
      context: context,
      title: context.l10n.sellerWizardInfoTitle,
      content: _buildSellerInfoPost(context),
      closeLabel: context.l10n.close,
    );
  }

  Widget _buildSellerInfoPost(BuildContext context) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _buildSellerInfoSection(
          context,
          title: context.l10n.sellerWizardInfoRegistrationTitle,
          body: context.l10n.sellerWizardInfoRegistrationBody,
        ),
        const SizedBox(height: 16),
        _buildSellerInfoSection(
          context,
          title: context.l10n.sellerWizardInfoPackageTitle,
          body: context.l10n.sellerWizardInfoPackageBody,
        ),
        const SizedBox(height: 16),
        _buildSellerInfoSection(
          context,
          title: context.l10n.sellerWizardInfoAccountTitle,
          body: context.l10n.sellerWizardInfoAccountBody,
        ),
        const SizedBox(height: 16),
        _buildSellerInfoSection(
          context,
          title: context.l10n.sellerWizardInfoPaymentTitle,
          body: context.l10n.sellerWizardInfoPaymentBody,
        ),
      ],
    );
  }

  Widget _buildSellerInfoSection(
    BuildContext context, {
    required String title,
    required String body,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: context.typeRoles.titleCompact.copyWith(
            fontWeight: FontWeight.bold,
            color: Theme.of(context).colorScheme.onSurface,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          body,
          style: context.typeRoles.bodyDense.copyWith(
            height: 1.5,
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

class _PaymentPendingContent extends ConsumerStatefulWidget {
  final _SellerPaymentOperationContext operationContext;
  final bool Function() isCurrentOperationPrincipal;
  final Future<void> Function() onSuccess;

  const _PaymentPendingContent({
    required this.operationContext,
    required this.isCurrentOperationPrincipal,
    required this.onSuccess,
  });

  @override
  ConsumerState<_PaymentPendingContent> createState() =>
      _PaymentPendingContentState();
}

class _PaymentPendingContentState extends ConsumerState<_PaymentPendingContent>
    with WidgetsBindingObserver {
  Timer? _timer;
  bool _timedOut = false;
  int _attempts = 0;
  String? _notice;
  bool _completing = false;

  Future<void> _closeAndSucceed() async {
    if (_completing) return;
    _completing = true;
    _timer?.cancel();
    if (mounted) Navigator.of(context).pop();
    await widget.onSuccess();
  }

  /// The ONE canonical confirmation (sync → canonical read → decide),
  /// shared by the polling tick and the app-resume path. Loop-free.
  Future<SellerActivationConfirmation> _runCanonicalCheck() {
    return confirmSellerRegistrationPayment(
      ref: ref,
      paymentId: widget.operationContext.paymentId,
    );
  }

  void _noteOutcome(SellerActivationConfirmation confirmation) {
    final subtext = sellerPaymentPendingSubtext(context.l10n, confirmation);
    if (subtext != null && mounted) setState(() => _notice = subtext);
  }

  @override
  void initState() {
    super.initState();
    // Batch 2: settlement can land while the dialog is backgrounded (user
    // switches to m-banking / wallet app). Resume is the natural moment the
    // truth changed — refresh immediately instead of waiting for the next 3s
    // tick or the 60s timeout.
    WidgetsBinding.instance.addObserver(this);
    _startPolling();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _timer?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed) return;
    if (!widget.isCurrentOperationPrincipal()) return;
    // SAME canonical flow as the polling tick: settlement can land while the
    // dialog is backgrounded (m-banking / wallet switch), so resume syncs
    // the gateway truth and re-reads the canonical snapshot immediately.
    () async {
      final confirmation = await _runCanonicalCheck();
      if (!mounted || !widget.isCurrentOperationPrincipal()) return;
      if (confirmation == SellerActivationConfirmation.confirmed) {
        await _closeAndSucceed();
      } else {
        _noteOutcome(confirmation);
      }
    }();
  }

  Future<void> _startPolling() async {
    _timer = Timer.periodic(const Duration(seconds: 3), (timer) async {
      if (!mounted) {
        timer.cancel();
        return;
      }

      if (_attempts >= 20) {
        timer.cancel();
        setState(() => _timedOut = true);
        return;
      }

      if (!widget.isCurrentOperationPrincipal()) {
        timer.cancel();
        if (mounted && Navigator.of(context).canPop()) {
          Navigator.of(context).pop();
        }
        return;
      }

      _attempts++;
      final confirmation = await _runCanonicalCheck();
      if (!mounted) {
        timer.cancel();
        return;
      }

      if (!widget.isCurrentOperationPrincipal()) {
        timer.cancel();
        if (mounted && Navigator.of(context).canPop()) {
          Navigator.of(context).pop();
        }
        return;
      }

      // Registration success signal only: the seller profile now exists AND
      // market authority is active. Renewal success (subscription expiry
      // extension) belongs to SellerRenewalScreen and is never detected here.
      if (confirmation == SellerActivationConfirmation.confirmed) {
        timer.cancel();
        await _closeAndSucceed();
        return;
      }
      _noteOutcome(confirmation);
    });
  }

  @override
  Widget build(BuildContext context) {
    return SellerPendingPaymentDialogBody(timedOut: _timedOut, notice: _notice);
  }
}

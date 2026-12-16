/// Create Auction Screen
///
/// PASS_21B: auction creation no longer picks an existing ForSale as its
/// source. Product/koi fields are entered directly in this form — the
/// backend creates the Product inline from them, exactly like
/// CreateForSaleRequest already does for For Sale.
/// Auction must never be sourced from a ForSale (rejected design).
///
/// CREATION LIFECYCLE: media is picked LOCALLY; Create submits a creation
/// intent to the shared CreationLifecycleManager and the form leaves
/// immediately. Upload + backend create continue outside this widget.
library;

import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/common/types/preparation_time.dart';
import 'package:hishumi/core/media/media_upload_orchestrator.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/create_auction_route_contract.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/utils/auction_timing_label.dart';
import 'package:hishumi/features/home/home.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_access_gate.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_koi_product_form.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show masterVarietiesProvider;
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_preparation_time_selector.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_detail_states.dart';
import 'package:hishumi/shared/utils/wib_time.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/widgets/auction_wheel_time_picker.dart';
import 'package:hishumi/shared/widgets/media_grid_uploader.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/creation/creation_lifecycle.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/widgets/seller_shipping_options_selector.dart';
import 'package:hishumi/domains/user/preference/seller/presentation/providers/current_seller_provider.dart';

/// Create Auction Screen
///
/// PASS_21C: edit-mode support (auctionToEdit) was removed. It was dead
/// code end-to-end — no route ever constructed this screen with an auction
/// to edit, and neither AuctionNotifier.updateAuction nor
/// AuctionRepository.updateAuction had any other caller either. Sellers
/// manage an existing auction via cancelAuction only; a real edit flow can
/// be added later as a deliberate feature, not resurrected from this stub.
class CreateAuctionScreen extends ConsumerStatefulWidget {
  /// Optional caller intent. `null` (the global create entry) keeps the
  /// canonical Marketplace landing; a management-page caller passes
  /// [CreateAuctionRouteArgs.stay].
  final CreateAuctionRouteArgs? routeArgs;

  const CreateAuctionScreen({super.key, this.routeArgs});

  @override
  ConsumerState<CreateAuctionScreen> createState() =>
      _CreateAuctionScreenState();
}

/// Wire values for the `start_mode` field the backend expects (PASS_18C).
abstract final class _AuctionStartMode {
  static const String now = 'now';
  static const String scheduled = 'scheduled';
}

// Product-data entry (variety, gender+size, age, breeder, bloodline,
// certificates) lives in the shared CommerceKoiCoreFields /
// CommerceAdditionalInfoSection — never duplicated per screen. Variety
// options: KoiVarieties.all; gender options: KoiGender.

class _CreateAuctionScreenState extends ConsumerState<CreateAuctionScreen> {
  final _formKey = GlobalKey<FormState>();
  final _titleController = TextEditingController();
  final _descriptionController = TextEditingController();
  final _openingBidController = TextEditingController();
  final _bidIncrementController = TextEditingController();
  final _buyNowPriceController = TextEditingController();

  // Product/koi fields entered directly — the backend creates the Product
  // inline from these, same as fixed-price forSale creation.

  /// Canonical ordered LOCAL selection — no S3 upload until Publish is pressed.
  final List<File> _localMedia = [];
  // Canonical product content shared with For Sale: variety source is
  // varietyId (master UUID) XOR varietyCustom (free name). Size is whole cm.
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

  /// "now" (immediate start, default) or "scheduled" (custom future start).
  /// Backend enforces this — the picker below is a convenience only.
  String _startMode = _AuctionStartMode.now;

  /// Scheduled start instant (WIB wall-clock converted to UTC).
  DateTime? _scheduledStartTime;

  /// Seller-chosen absolute end instant (WIB wall-clock converted to UTC).
  /// Duration is DERIVED by the backend from start -> end.
  DateTime? _endAt;

  /// Shipping options this auction can be fulfilled through. OPTIONAL
  /// (owner canonical): an empty selection publishes anyway and delivery is
  /// covered later via a manual shipping quote.
  List<String> _selectedShippingSetupIds = const [];

  /// Preparation-time range this auction promises after checkout (owner:
  /// exactly 3 ranges, default 1–3 days).
  PreparationTime _preparationTime = PreparationTime.days1_3;

  bool _isSubmitting = false;
  String? _errorMessage;

  /// Controllers feeding the pre-submit completeness gate — the CTA must
  /// re-evaluate on every keystroke (a gate reading only setState-driven state
  /// would never enable while the seller types).
  Iterable<TextEditingController> get _gatedControllers => [
    _titleController,
    _descriptionController,
    _openingBidController,
    _bidIncrementController,
    _buyNowPriceController,
  ];

  void _onFormFieldsChanged() {
    // Re-evaluates the publish-CTA completeness gate after each keystroke.
    setState(() {});
  }

  @override
  void initState() {
    super.initState();
    for (final controller in _gatedControllers) {
      controller.addListener(_onFormFieldsChanged);
    }
  }

  @override
  void dispose() {
    for (final controller in _gatedControllers) {
      controller.removeListener(_onFormFieldsChanged);
    }
    _titleController.dispose();
    _descriptionController.dispose();
    _openingBidController.dispose();
    _bidIncrementController.dispose();
    _buyNowPriceController.dispose();
    super.dispose();
  }

  /// Picks the custom scheduled start time in WIB. Backend requires it to be
  /// strictly in the future and no later than 30 days from server time
  /// (MaxScheduledStartHorizon). Mobile mirrors the 30-day UX limit; backend
  /// remains authoritative and rejects manipulated/stale client input.
  ///
  /// The date comes from the calendar; hour/minute come from the alarm-style
  /// scroll wheel, bounded to [now, now + 30 days] so the wheels cannot offer a
  /// past day or a day beyond the horizon.
  Future<void> _pickScheduledStartTime() async {
    final nowUtc = DateTime.now().toUtc();
    final minStart = nowUtc;
    final maxStart = nowUtc.add(AuctionTimingRules.maxScheduledStartHorizon);
    final minWib = WibTime.fromInstant(minStart);
    final maxWib = WibTime.fromInstant(maxStart);
    final firstDate = DateTime(minWib.year, minWib.month, minWib.day);
    final lastDate = DateTime(maxWib.year, maxWib.month, maxWib.day);

    final currentWib = _scheduledStartTime == null
        ? WibTime.fromInstant(nowUtc.add(const Duration(hours: 1)))
        : WibTime.fromInstant(_scheduledStartTime!);
    var initial = DateTime(currentWib.year, currentWib.month, currentWib.day);
    if (initial.isBefore(firstDate)) initial = firstDate;
    if (initial.isAfter(lastDate)) initial = lastDate;

    final date = await showDatePicker(
      context: context,
      initialDate: initial,
      firstDate: firstDate,
      lastDate: lastDate,
    );
    if (date == null) return;
    if (!mounted) return;

    final picked = await showAuctionWheelTimePicker(
      context,
      year: date.year,
      month: date.month,
      day: date.day,
      initialHour: currentWib.hour,
      initialMinute: currentWib.minute,
      minUtc: minStart,
      maxUtc: maxStart,
    );
    if (picked == null) return;

    setState(() {
      _scheduledStartTime = picked;
    });
  }

  /// Picks the absolute end time in WIB. Duration is derived (start -> end),
  /// never selected from a preset.
  ///
  /// The calendar offers the start date through start + 3 calendar days (WIB).
  /// The wheel enforces the absolute start + 96 hour cap, so on the last date
  /// every hour/minute that still fits (up to 23:59) can be dialed in, while
  /// anything past the cap stays disabled. The minimum stays start + 1 minute.
  Future<void> _pickEndTime() async {
    final nowUtc = DateTime.now().toUtc();
    final startUtc = _startMode == _AuctionStartMode.scheduled
        ? _scheduledStartTime
        : null;
    final basisUtc = startUtc ?? nowUtc;
    final minEnd = basisUtc.add(AuctionTimingRules.minDuration);
    final maxEnd = basisUtc.add(AuctionTimingRules.maxDuration);

    final basisWib = WibTime.fromInstant(basisUtc);
    final minWib = WibTime.fromInstant(minEnd);
    final firstDate = DateTime(minWib.year, minWib.month, minWib.day);
    final lastDate = AuctionTimingRules.maxCalendarDate(
      year: basisWib.year,
      month: basisWib.month,
      day: basisWib.day,
    );

    final suggestedWib = WibTime.fromInstant(
      basisUtc.add(const Duration(hours: 1)),
    );
    final selectedWib = _endAt == null ? null : WibTime.fromInstant(_endAt!);
    final seedWib = selectedWib ?? suggestedWib;
    var initial = DateTime(seedWib.year, seedWib.month, seedWib.day);
    if (initial.isBefore(firstDate)) initial = firstDate;
    if (initial.isAfter(lastDate)) initial = lastDate;

    final date = await showDatePicker(
      context: context,
      initialDate: initial,
      firstDate: firstDate,
      lastDate: lastDate,
    );
    if (date == null) return;
    if (!mounted) return;

    final picked = await showAuctionWheelTimePicker(
      context,
      year: date.year,
      month: date.month,
      day: date.day,
      initialHour: seedWib.hour,
      initialMinute: seedWib.minute,
      minUtc: minEnd,
      maxUtc: maxEnd,
      durationBasisUtc: basisUtc,
    );
    if (picked == null) return;

    setState(() {
      _endAt = picked;
    });
  }

  String _formatDateTime(AppLocalizations l10n, DateTime? value) {
    if (value == null) return l10n.catalogCreateAuctionDateTimePlaceholder;
    return WibTime.formatDateTime(value);
  }

  /// PRE-SUBMIT COMPLETENESS GATE (owner decision): the publish CTA stays
  /// disabled until every required field carries a usable value. Shipping is
  /// OPTIONAL (owner canonical): an empty shipping selection publishes
  /// anyway; delivery is covered later via a manual shipping quote. Format
  /// rules (title length, numeric format, future start time) stay with the
  /// Form validators and the guards inside _submitForm — this gate only
  /// answers "is everything filled in", never "is everything valid".
  ///
  /// Description is OPTIONAL (always visible, never collapsed) so it is
  /// deliberately absent here; gender is REQUIRED so it is present. Buy Now
  /// mirrors the backend floor (ErrBuyNowBelowFloor): empty or
  /// >= openingBid + bidIncrement.
  bool get _isFormComplete {
    final title = _titleController.text.trim();
    // Canonical money parse: the field displays grouped (`1.000.000`) while
    // the business value stays an int.
    final openingBid = MoneyInputFormatter.parseAmount(
      _openingBidController.text,
    );
    final bidIncrement = MoneyInputFormatter.parseAmount(
      _bidIncrementController.text,
    );
    final buyNowText = _buyNowPriceController.text.trim();
    final buyNowPrice = MoneyInputFormatter.parseAmount(buyNowText);

    final hasVarietySource =
        _varietyId != null ||
        (_varietyCustom != null && _varietyCustom!.trim().isNotEmpty);
    return title.isNotEmpty &&
        _localMedia.isNotEmpty &&
        hasVarietySource &&
        _sizeInCm != null &&
        _sizeInCm! > 0 &&
        _gender != null &&
        openingBid != null &&
        openingBid >= 0 &&
        bidIncrement != null &&
        bidIncrement > 0 &&
        (buyNowText.isEmpty ||
            (buyNowPrice != null &&
                buyNowPrice >= openingBid + bidIncrement)) &&
        _endAt != null &&
        (_startMode == _AuctionStartMode.now || _scheduledStartTime != null);
  }

  /// The ONE timing verdict for the current start mode + end time. The duration
  /// preview, the inline end-time error, the submit-CTA gate, and [_submitForm]
  /// all read this, so changing the start mode can never leave them disagreeing.
  AuctionTimingFeedback _timing() => AuctionTimingRules.feedback(
    startMode: _startMode,
    scheduledStartAt: _scheduledStartTime,
    endAt: _endAt,
  );

  /// The default end length offered by `Atur ulang waktu akhir`: a sensible
  /// value well inside the canonical 1 minute .. 96 hour window.
  static const Duration _resetEndDuration = Duration(hours: 1);

  /// EXPLICIT recovery for an invalid end time — only ever runs when the user
  /// presses the action, and never overwrites an already-valid end.
  ///
  /// The new end is derived from a trustworthy basis for the CURRENT mode:
  ///   - scheduled: the seller's chosen scheduled start;
  ///   - now: the device clock (a UX estimate — the backend remains the
  ///     authority for the real start).
  /// If no trustworthy basis exists (e.g. scheduled mode with no valid start),
  /// the end is NOT fabricated: the user is told to fix the start first.
  void _resetEndTime() {
    // Never touch a valid end: this action exists only to repair an invalid one.
    if (_timing().endIssue == null) return;

    final DateTime? basis;
    if (_startMode == _AuctionStartMode.scheduled) {
      basis =
          (_scheduledStartTime != null &&
              AuctionTimingRules.validateScheduledStart(_scheduledStartTime) ==
                  null)
          ? _scheduledStartTime
          : null;
    } else {
      basis = DateTime.now().toUtc();
    }

    if (basis == null) {
      // Cannot guarantee a valid end from incomplete state — direct the user
      // back to the prerequisite rather than inventing a time.
      setState(() {
        _errorMessage = context.l10n.catalogCreateAuctionResetEndInvalidStart;
      });
      return;
    }

    final candidate = basis.add(_resetEndDuration);
    if (AuctionTimingRules.validateEnd(candidate, basis) != null) {
      // Defensive: if the default cannot be proven valid, hand off to the
      // picker instead of committing an unverified time.
      setState(
        () =>
            _errorMessage = context.l10n.catalogCreateAuctionResetEndUsePicker,
      );
      _pickEndTime();
      return;
    }

    setState(() {
      _endAt = candidate;
      _errorMessage = null;
    });
  }

  Future<void> _submitForm() async {
    // Re-entry fence: the disabled CTA only lands on the next rebuild, so a
    // rapid double-tap could otherwise start two publishes.
    if (_isSubmitting) return;

    final authState = ref.read(authControllerProvider);
    if (authState is! AuthStateAuthenticated) {
      return;
    }

    final currentUser = authState.user;
    final hasSellerProfile = currentUser.hasCreatedSellerProfile;
    final hasMarketAuthority = currentUser.hasMarketAuthority == true;
    // Canonical expiry axis (RF-02): capability blocks the mutation, but only
    // an ENDED subscription may claim expiry. Status 'none' = not active yet.
    final isSubscriptionExpired = ref.read(isSellerSubscriptionExpiredProvider);

    if (!hasSellerProfile || !hasMarketAuthority) {
      setState(() {
        _errorMessage = !hasSellerProfile
            ? context.l10n.catalogCreateAuctionAccessSellerProfile
            : isSubscriptionExpired
            ? context.l10n.catalogCreateAuctionAccessExpired
            : context.l10n.catalogCreateAuctionAccessInactive;
      });
      return;
    }

    if (!_formKey.currentState!.validate()) {
      return;
    }

    if (_localMedia.isEmpty) {
      setState(() => _errorMessage = context.l10n.catalogCreateMediaRequired);
      return;
    }

    final hasVarietySource =
        _varietyId != null ||
        (_varietyCustom != null && _varietyCustom!.trim().isNotEmpty);
    if (!hasVarietySource || _sizeInCm == null || _gender == null) {
      setState(
        () => _errorMessage = context.l10n.catalogCreateAuctionKoiRequired,
      );
      return;
    }

    // Canonical money parse: the field displays grouped (`1.000.000`) while
    // the business value stays an int.
    final openingBid = MoneyInputFormatter.parseAmount(
      _openingBidController.text,
    );
    final bidIncrement = MoneyInputFormatter.parseAmount(
      _bidIncrementController.text,
    );
    final buyNowText = _buyNowPriceController.text.trim();
    final buyNowPrice = MoneyInputFormatter.parseAmount(buyNowText);

    // Owner decision: a Rp0 start is allowed (backend binding min=0); only
    // an unparseable/negative value is rejected.
    if (openingBid == null || openingBid < 0) {
      setState(
        () =>
            _errorMessage = context.l10n.catalogCreateAuctionOpeningBidNegative,
      );
      return;
    }
    if (bidIncrement == null || bidIncrement <= 0) {
      setState(
        () => _errorMessage =
            context.l10n.catalogCreateAuctionBidIncrementInvalid,
      );
      return;
    }
    // Backend floor (ErrBuyNowBelowFloor): buy-now must cover at least
    // openingBid + one increment — mirroring the service rule so a
    // UI-valid value is never rejected by the service.
    if (buyNowText.isNotEmpty &&
        (buyNowPrice == null || buyNowPrice < openingBid + bidIncrement)) {
      setState(() {
        _errorMessage = context.l10n.catalogCreateAuctionBuyNowFloor;
      });
      return;
    }

    // SINGLE timing authority: the same verdict the duration preview, the
    // inline end-time error, and the submit-CTA gate consume. An invalid timing
    // is blocked HERE too, so a submit reached from any other path still cannot
    // produce a request with an out-of-bounds end.
    final scheduledStartAt = _startMode == _AuctionStartMode.scheduled
        ? _scheduledStartTime
        : null;
    final timing = _timing();
    if (timing.startIssue != null) {
      setState(
        () => _errorMessage = auctionTimingIssueLabel(
          context.l10n,
          timing.startIssue!,
        ),
      );
      return;
    }
    final endAt = _endAt;
    if (endAt == null) {
      setState(
        () => _errorMessage = context.l10n.catalogCreateAuctionEndMissing,
      );
      return;
    }
    if (timing.endIssue != null) {
      setState(
        () => _errorMessage = auctionTimingIssueLabel(
          context.l10n,
          timing.endIssue!,
        ),
      );
      return;
    }

    // Shipping is OPTIONAL (owner canonical): an empty selection publishes
    // anyway; delivery is covered later via a manual shipping quote.
    // (No empty-selection rejection here.)

    setState(() {
      _isSubmitting = true;
      _errorMessage = null;
    });

    final koiDetails = KoiDetails(
      varietyId: _varietyId,
      // Display / custom name: master display is resolved server-side;
      // custom is the seller-entered free text.
      variety: _varietyCustom ?? '',
      // Whole-cm int → double widening is exact (no silent rounding).
      sizeInCm: _sizeInCm!.toDouble(),
      // Null = unknown age (never coerced to 0 downstream).
      ageInMonths: _ageInMonths,
      // Required: guarded non-null above, never auto-filled with 'unknown'.
      gender: _gender!,
      certificates: List<String>.of(_certificates),
      // Empty (cleared field) normalizes to null = unknown, same as For Sale.
      breeder: (_breeder == null || _breeder!.isEmpty) ? null : _breeder,
      bloodline: (_bloodline == null || _bloodline!.isEmpty)
          ? null
          : _bloodline,
    );

    // ONE creation intent = ONE idempotency key. submit() stages source
    // files + persists the intent before returning; the manager owns
    // upload + backend create; this form leaves for the marketplace next.
    await ref
        .read(creationLifecycleProvider.notifier)
        .submit(
          kind: CreationKind.auction,
          description: _titleController.text.trim(),
          files: List<File>.of(_localMedia),
          isVideo: MediaUploadOrchestrator.isVideoFile,
          payload: AuctionCreationPayload(
            sellerId: currentUser.id,
            sellerUsername: currentUser.username,
            sellerAvatar: currentUser.avatarUrl,
            title: _titleController.text.trim(),
            description: _descriptionController.text.trim(),
            koiDetails: koiDetails,
            openingBid: openingBid,
            bidIncrement: bidIncrement,
            buyNowPrice: buyNowPrice,
            startMode: _startMode,
            scheduledStartAt: scheduledStartAt,
            endAt: endAt,
            preparationTime: _preparationTime,
            shippingSetupIds: List<String>.of(_selectedShippingSetupIds),
          ),
        );

    if (!mounted) return;

    AppSnackBar.showSuccess(context, context.l10n.catalogCreateAuctionSuccess);

    // CALLER-AWARE LANDING: only the global create entry (no route args)
    // retargets the shell to Marketplace → Auction. A management-page caller
    // opts out via [CreateAuctionRouteArgs.stay].
    if (widget.routeArgs?.landsOnMarketplace ?? true) {
      ref
          .read(pendingTabSwitchProvider.notifier)
          .setSwitch('marketplace', subTab: 1);
    }

    Navigator.of(context).pop(true);
  }

  @override
  Widget build(BuildContext context) {
    final authState = ref.watch(authControllerProvider);
    final scheme = Theme.of(context).colorScheme;
    // Canonical expiry axis (RF-02). Capability gates access to selling; only
    // an ENDED subscription period may produce expiry/renewal copy.
    final isSubscriptionExpired = ref.watch(
      isSellerSubscriptionExpiredProvider,
    );

    // CHANNEL PARITY with the for-sale create screen: only a RESOLVED
    // "not signed in" session gets the login gate. Hydration and a restricted
    // account never claim "please login" — they fail closed on the canonical
    // loading surface / the canonical restricted screen.
    if (authState is AuthStateAccountRestricted) {
      return const AccountRestrictedScreen();
    }

    if (authState is AuthStateUnauthenticated) {
      return CommerceAccessGate(
        screenTitle: context.l10n.catalogCreateAuctionAppBar,
        headline: context.l10n.catalogCreateLoginHeadline,
        message: context.l10n.catalogCreateLoginBody,
        buttonLabel: context.l10n.catalogCreateSignIn,
        onAction: () => context.push('/auth/sign-in'),
      );
    }

    if (authState is! AuthStateAuthenticated) {
      return CommerceDetailStates.loading(
        title: context.l10n.catalogCreateAuctionAppBar,
      );
    }

    final currentUser = authState.user;

    if (!currentUser.hasCreatedSellerProfile) {
      return CommerceAccessGate(
        screenTitle: context.l10n.catalogCreateAuctionAppBar,
        headline: context.l10n.catalogCreateSellerFirstHeadline,
        message: context.l10n.catalogCreateAuctionSellerProfileBody,
        buttonLabel: context.l10n.catalogCreateStartSelling,
        onAction: () => context.push(RoutePaths.sellerUpgrade),
      );
    }

    if (currentUser.hasMarketAuthority != true) {
      // Capability gate unchanged; only its COPY follows the expiry axis.
      return CommerceAccessGate(
        screenTitle: context.l10n.catalogCreateAuctionAppBar,
        headline: isSubscriptionExpired
            ? context.l10n.catalogCreateSubscriptionExpiredHeadline
            : context.l10n.catalogCreateSubscriptionInactiveHeadline,
        message: isSubscriptionExpired
            ? context.l10n.catalogCreateAuctionSubscriptionExpiredBody
            : context.l10n.catalogCreateAuctionSubscriptionInactiveBody,
        buttonLabel: isSubscriptionExpired
            ? context.l10n.catalogCreateRenewSubscription
            : context.l10n.catalogCreateActivateSubscription,
        onAction: () => context.push(RoutePaths.sellerRenewal),
      );
    }

    // The ONE timing verdict this build renders: it drives the duration
    // preview, the inline end-time error, the reset action, and the submit
    // gate. A start-mode change rebuilds this method, so validity is
    // re-derived immediately with no separate "on mode change" path.
    final timing = _timing();

    return Scaffold(
      appBar: AppBar(
        title: Text(context.l10n.catalogCreateAuctionAppBar),
        centerTitle: true,
      ),
      body: SafeArea(
        child: Form(
          key: _formKey,
          child: ListView(
            padding: const EdgeInsets.all(AppMetrics.p16),
            children: [
              // 1. Media Produk — FIRST, before Informasi Produk. LOCAL
              // deferred selection (upload at Create via the shared
              // CreationLifecycleManager); order == publish order.
              Text(
                context.l10n.catalogCreateMediaSection,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                ),
              ),
              const SizedBox(height: 12),
              _buildMediaSection(),
              const SizedBox(height: 24),
              // 2. Informasi Produk — canonical product content shared with
              // For Sale (title, description, variety, gender+size row).
              Text(
                context.l10n.catalogCreateProductInfoSection,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                ),
              ),
              const SizedBox(height: 12),
              AppTextField(
                controller: _titleController,
                labelText: context.l10n.catalogCreateTitleLabel,
                isRequired: true,
                validator: (value) {
                  if (value == null || value.trim().isEmpty) {
                    return context.l10n.catalogCreateTitleRequired;
                  }
                  // Canonical bound shared with For Sale + backend
                  // (title 1..200).
                  if (value.trim().length > 200) {
                    return context.l10n.catalogCreateTitleMaxLength;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 16),
              AppTextField(
                controller: _descriptionController,
                maxLines: 4,
                labelText: context.l10n.catalogCreateDescriptionLabel,
                validator: (value) {
                  // Optional (empty accepted everywhere) with the canonical
                  // max 5000 shared with For Sale + backend.
                  if (value != null && value.length > 5000) {
                    return context.l10n.catalogCreateDescriptionMaxLength;
                  }
                  return null;
                },
              ),
              const SizedBox(height: 16),
              // Master Variety catalog from GET /api/v1/varieties — same
              // provider as Create For Sale. Loading/error surfaced honestly.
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
              // 4. Harga — Auction mechanism.
              Text(
                context.l10n.catalogCreatePriceSection,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                ),
              ),
              const SizedBox(height: 12),
              Row(
                children: [
                  Expanded(
                    child: AppTextField(
                      controller: _openingBidController,
                      keyboardType: TextInputType.number,
                      inputFormatters: const [MoneyInputFormatter()],
                      labelText:
                          context.l10n.catalogCreateAuctionOpeningBidLabel,
                      isRequired: true,
                      validator: (value) {
                        if (value == null || value.trim().isEmpty) {
                          return context
                              .l10n
                              .catalogCreateAuctionOpeningBidRequired;
                        }
                        if (MoneyInputFormatter.parseAmount(value) == null) {
                          return context.l10n.catalogCreateAuctionNumberInvalid;
                        }
                        return null;
                      },
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: AppTextField(
                      controller: _bidIncrementController,
                      keyboardType: TextInputType.number,
                      inputFormatters: const [MoneyInputFormatter()],
                      labelText:
                          context.l10n.catalogCreateAuctionBidIncrementLabel,
                      isRequired: true,
                      validator: (value) {
                        if (value == null || value.trim().isEmpty) {
                          return context
                              .l10n
                              .catalogCreateAuctionBidIncrementRequired;
                        }
                        if (MoneyInputFormatter.parseAmount(value) == null) {
                          return context.l10n.catalogCreateAuctionNumberInvalid;
                        }
                        return null;
                      },
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 16),
              AppTextField(
                controller: _buyNowPriceController,
                keyboardType: TextInputType.number,
                inputFormatters: const [MoneyInputFormatter()],
                labelText: context.l10n.catalogCreateAuctionBuyNowLabel,
              ),
              const SizedBox(height: 20),
              _buildStartModeSection(context),
              const SizedBox(height: 20),
              _buildEndTimeSection(context, timing),
              const SizedBox(height: 20),
              // 5. Pengiriman — readiness + optional options (owner canonical:
              // shipping optional, quote covers delivery when empty).
              Text(
                context.l10n.catalogCreateShippingSection,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.bold,
                ),
              ),
              const SizedBox(height: 12),
              CommercePreparationTimeSelector(
                selected: _preparationTime,
                onChanged: (value) => setState(() => _preparationTime = value),
              ),
              const SizedBox(height: 20),
              Text(
                context.l10n.catalogCreateAuctionShippingOptionsTitle,
                style: context.typeRoles.titleSection.copyWith(
                  fontWeight: FontWeight.w600,
                ),
              ),
              const SizedBox(height: 8),
              SellerShippingSetupsSelector(
                initialSelectedIds: _selectedShippingSetupIds,
                helperText:
                    context.l10n.catalogCreateAuctionShippingOptionsHelper,
                onSelectionChanged: (ids) =>
                    setState(() => _selectedShippingSetupIds = ids),
              ),
              const SizedBox(height: 24),
              if (_errorMessage != null) ...[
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
              ],
              ElevatedButton(
                onPressed: _isSubmitting || !_isFormComplete || timing.isInvalid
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
                        context.l10n.catalogCreateAuctionSubmit,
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

  /// Start-mode selector: "Mulai sekarang" (default) vs "Jadwalkan".
  /// Backend is the source of truth — this UI is a convenience only.
  Widget _buildStartModeSection(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.catalogCreateAuctionStartTimeTitle,
          style: context.typeRoles.titleSection.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 8),
        SegmentedButton<String>(
          segments: [
            ButtonSegment(
              value: _AuctionStartMode.now,
              label: Text(context.l10n.catalogCreateAuctionStartNow),
              icon: const Icon(Icons.flash_on_outlined),
            ),
            ButtonSegment(
              value: _AuctionStartMode.scheduled,
              label: Text(context.l10n.catalogCreateAuctionSchedule),
              icon: const Icon(Icons.schedule_outlined),
            ),
          ],
          selected: {_startMode},
          onSelectionChanged: (selection) {
            setState(() => _startMode = selection.first);
          },
        ),
        if (_startMode == _AuctionStartMode.scheduled) ...[
          const SizedBox(height: 12),
          _DateTimeField(
            label: context.l10n.catalogCreateAuctionScheduledStartLabel,
            value: _formatDateTime(context.l10n, _scheduledStartTime),
            onTap: _pickScheduledStartTime,
          ),
        ],
      ],
    );
  }

  /// Absolute end-time selector in WIB. Duration is DERIVED from
  /// start -> end; there are no duration presets. The backend enforces the
  /// 1 minute .. 96 hour bound regardless of what this UI allows.
  /// The `Waktu Berakhir` block. Renders the duration preview from the SHARED
  /// [timing] verdict, and — when the end is invalid for the current start mode
  /// (e.g. the seller switched scheduled -> now) — shows the error in place
  /// next to the preview plus an explicit recovery. The seller's end instant is
  /// never silently changed; it is only replaced when they press the action.
  Widget _buildEndTimeSection(
    BuildContext context,
    AuctionTimingFeedback timing,
  ) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          context.l10n.catalogCreateAuctionEndTimeTitle,
          style: context.typeRoles.titleSection.copyWith(
            fontWeight: FontWeight.w600,
          ),
        ),
        const SizedBox(height: 8),
        Text(
          context.l10n.auctionEndTimeHint,
          style: context.typeRoles.bodyDense.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 8),
        _DateTimeField(
          label: context.l10n.catalogCreateAuctionEndTimeLabel,
          value: _endAt == null
              ? context.l10n.catalogCreateAuctionEndTimePlaceholder
              : WibTime.formatDateTime(_endAt!),
          onTap: _pickEndTime,
        ),
        if (timing.startIssue == null && timing.duration != null) ...[
          const SizedBox(height: 8),
          Text(
            context.l10n.auctionDurationPreview(
              formatAuctionDuration(context.l10n, timing.duration!),
            ),
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
        ],
        if (timing.endIssue != null) ...[
          const SizedBox(height: 8),
          Text(
            auctionTimingIssueLabel(context.l10n, timing.endIssue!),
            style: context.typeRoles.bodyDense.copyWith(color: scheme.error),
          ),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              onPressed: _resetEndTime,
              icon: const Icon(Icons.schedule_outlined),
              label: Text(context.l10n.catalogCreateAuctionResetEndAction),
            ),
          ),
        ],
      ],
    );
  }

  Widget _buildMediaSection() {
    return MediaGridUploader(
      localFiles: _localMedia,
      isVideo: MediaUploadOrchestrator.isVideoFile,
      onMediaAdded: (file) => setState(() => _localMedia.add(file)),
      onMediaRemoved: (index) => setState(() => _localMedia.removeAt(index)),
      onMediaReordered: (oldIndex, newIndex) => setState(() {
        final item = _localMedia.removeAt(oldIndex);
        _localMedia.insert(newIndex, item);
      }),
    );
  }

  // Product-data entry (variety, gender+size, age, breeder, bloodline,
  // certificates) lives in the shared CommerceKoiCoreFields /
  // CommerceAdditionalInfoSection — never duplicated per screen. Variety
  // options: KoiVarieties.all; gender options: KoiGender.
}

class _DateTimeField extends StatelessWidget {
  final String label;
  final String value;
  final VoidCallback onTap;

  const _DateTimeField({
    required this.label,
    required this.value,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        AppFieldLabel(text: label),
        const SizedBox(height: AppMetrics.p8),
        InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(AppShape.r12),
          child: InputDecorator(
            // Border/fill/geometry come from `inputDecorationTheme`
            // (AppTheme) — the one form-field authority. The label lives
            // ABOVE the field (AppFieldLabel), never in this decoration.
            decoration: const InputDecoration(),
            child: Row(
              children: [
                const Icon(
                  Icons.calendar_month_outlined,
                  size: AppIconSize.action,
                ),
                const SizedBox(width: AppMetrics.p12),
                Expanded(child: Text(value)),
              ],
            ),
          ),
        ),
      ],
    );
  }
}

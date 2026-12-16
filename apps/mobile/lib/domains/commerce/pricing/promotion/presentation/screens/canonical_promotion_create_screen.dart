library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/providers/canonical_promotion_providers.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/utils/promotion_lifecycle_labels.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/widgets/promotion_creative_media_section.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/widgets/promotion_funding_payment_sheet.dart';
import 'package:hishumi/shared/ui/src/helpers/media_picker_helper.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/utils/app_formatters.dart';
import 'package:hishumi/shared/utils/money_input_formatter.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/presentation/labels/api_failure_labels.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';

/// Canonical "Buat Promosi" screen.
///
/// AUTHORITY BOUNDARY:
/// - Kredit Promosi comes from GET /promotions/credit; the client never
///   computes a balance.
/// - POST /promotions/contracts computes credit applied and amount due and
///   creates the contract (`prepared` or `active`).
/// - GET /promotions/contracts/:id/funding discloses the immutable amount due,
///   billing id, deadline, and backend-computed payment methods.
/// - Payment uses POST /payments/billing with the existing billing obligation.
/// - The client never activates a contract; it refreshes backend status.
class CanonicalPromotionCreateScreen extends ConsumerStatefulWidget {
  const CanonicalPromotionCreateScreen({
    super.key,
    this.pickPhotos,
    this.pickVideos,
  });

  /// Injectable gallery pickers for the external creative media section.
  /// Production uses the device gallery via [MediaPickerHelper]; tests inject
  /// fakes that return local temp-file paths (no native picker involved).
  final PromotionCreativeMediaPicker? pickPhotos;
  final PromotionCreativeMediaPicker? pickVideos;

  @override
  ConsumerState<CanonicalPromotionCreateScreen> createState() =>
      _CanonicalPromotionCreateScreenState();
}

class _CanonicalPromotionCreateScreenState
    extends ConsumerState<CanonicalPromotionCreateScreen> {
  final _formKey = GlobalKey<FormState>();
  String _kind = 'internal';
  // Seeded in the canonical money-input display form.
  final _budgetController = TextEditingController(
    text: MoneyInputFormatter.display(30000),
  );
  final _durationController = TextEditingController(text: '3');
  // External campaign-owned creative fields.
  final _objectNameController = TextEditingController();
  final _headlineController = TextEditingController();
  final _descriptionController = TextEditingController();
  final _destinationUrlController = TextEditingController();
  // Campaign-owned creative media: picked from the device and uploaded
  // through the canonical media infrastructure. Only successfully uploaded
  // items expose storage keys; hand-typed keys are never accepted.
  final _mediaSectionKey = GlobalKey<PromotionCreativeMediaSectionState>();
  String _ctaType = 'LEARN_MORE';
  // Canonical geographic targeting: an explicit city/regency selection from
  // the ONE Geography Master, OR the explicit `Seluruh Indonesia` option.
  // An empty selection is invalid Ã¢â‚¬â€ it never silently means nationwide
  // (canonical Ã‚Â§8.4). Free-text entry is forbidden.
  final List<City> _selectedCities = [];
  bool _nationwide = false;
  // Initial product queue (part of the promotion configuration, BEFORE
  // funding/payment). Selection order IS queue order. The backend owns every
  // queue rule (minimum 1, maximum 10, duplicates, kind, eligibility); this
  // list is transport only.
  final List<_SelectedTarget> _selectedTargets = [];
  bool _isLoading = false;

  // Submission idempotency (canonical §14): one UUID v4 per submission
  // intent, sent as the `Idempotency-Key` header. The key is minted once per
  // intent and reused across retries of the same payload ([_lastSubmitFingerprint]
  // guards the reuse); a changed payload mints a new key. The key is cleared
  // after a successful submission so the next campaign always starts a new
  // intent.
  String? _submitIdempotencyKey;
  String? _lastSubmitFingerprint;

  // Live funding projection. Every figure comes from the canonical
  // POST /promotions/contracts/preview-funding endpoint; the client never
  // computes credit applied or direct payment itself.
  Timer? _previewDebounce;
  int _previewGeneration = 0;
  PromotionFundingPreviewDto? _preview;
  String? _previewError;
  bool _isPreviewLoading = false;

  /// Canonical INTERNAL product queue capacity. Kept as the screen's UX mirror;
  /// the backend remains the authority. An EXTERNAL promotion has exactly one
  /// target and no queue, so this ceiling never applies to it.
  static const int _maxTargets = promotionMaxProducts;

  List<PromotionTargetDto> _targetDtos() =>
      _selectedTargets.map((e) => e.target).toList();

  bool get _isExternal => _kind == 'external';

  void _removeTarget(String targetId) {
    setState(
      () => _selectedTargets.removeWhere((e) => e.target.targetId == targetId),
    );
    _schedulePreview();
  }

  /// Opens the INTERNAL multi-select product picker once. The complete
  /// selection is applied atomically on confirm; dismissing the sheet returns
  /// null and leaves the queue untouched.
  Future<void> _pickTargets() async {
    final pick = ref.read(promotionProductMultiPickerProvider);
    final picked = await pick(
      context,
      ref,
      _kind,
      _selectedTargets
          .map(
            (e) => PromotionProductSelection(
              targetType: e.target.targetType,
              targetId: e.target.targetId,
              title: e.title,
            ),
          )
          .toList(growable: false),
    );
    if (!mounted || picked == null) return;

    final applied = <_SelectedTarget>[];
    final seen = <String>{};
    for (final product in picked) {
      if (!seen.add(product.targetId)) continue;
      applied.add(
        _SelectedTarget(
          target: PromotionTargetDto(
            targetType: product.targetType,
            targetId: product.targetId,
          ),
          title: product.title,
        ),
      );
    }
    setState(() {
      _selectedTargets
        ..clear()
        ..addAll(applied);
    });
    _schedulePreview();
  }

  @override
  void dispose() {
    _previewDebounce?.cancel();
    _budgetController.dispose();
    _durationController.dispose();
    _objectNameController.dispose();
    _headlineController.dispose();
    _descriptionController.dispose();
    _destinationUrlController.dispose();
    super.dispose();
  }

  List<String> _parsedCityIds() => _selectedCities.map((c) => c.id).toList();

  /// True once the core funding decisions exist: a product queue, a positive
  /// duration, and a positive total budget. Backend rules (minimum daily
  /// budget, duration bounds, queue rules) still own the final verdict.
  bool get _hasCoreFundingInputs {
    final duration = int.tryParse(_durationController.text) ?? 0;
    final budget = MoneyInputFormatter.parseAmount(_budgetController.text) ?? 0;
    final hasTarget = _isExternal ? _hasExternalCreativeInput : _selectedTargets.isNotEmpty;
    return duration > 0 && budget > 0 && hasTarget;
  }

  List<PromotionCreativeMediaInputDto> _uploadedMediaInputs() =>
      _mediaSectionKey.currentState?.uploadedInputs() ??
      const <PromotionCreativeMediaInputDto>[];

  bool get _hasUploadedMedia =>
      _mediaSectionKey.currentState?.hasUploadedMedia ?? false;

  bool get _hasPendingUploads =>
      _mediaSectionKey.currentState?.hasPendingUploads ?? false;

  bool get _hasExternalCreativeInput =>
      _objectNameController.text.trim().isNotEmpty &&
      _headlineController.text.trim().isNotEmpty &&
      _destinationUrlController.text.trim().isNotEmpty &&
      _hasUploadedMedia &&
      promotionSelectableCtas.contains(_ctaType);

  PromotionCreativeInputDto? _creativeInput() {
    if (!_isExternal) return null;
    return PromotionCreativeInputDto(
      objectName: _objectNameController.text.trim(),
      headline: _headlineController.text.trim(),
      description: _descriptionController.text.trim().isEmpty
          ? null
          : _descriptionController.text.trim(),
      ctaType: _ctaType,
      destinationUrl: _destinationUrlController.text.trim(),
      media: _uploadedMediaInputs(),
    );
  }

  /// Deterministic fingerprint of one submission payload. Two submissions
  /// with the same fingerprint are retries of the same intent and must share
  /// one idempotency key; a different fingerprint is a new intent and mints a
  /// new key.
  String _submitFingerprint({
    required String kind,
    required int budgetRupiah,
    required int durationDays,
    required List<String> cityIds,
    required bool nationwide,
    required List<PromotionTargetDto> targets,
    required PromotionCreativeInputDto? creative,
  }) {
    final targetPart = targets
        .map((t) => '${t.targetType}:${t.targetId}')
        .join(',');
    final creativePart = creative == null
        ? ''
        : [
            creative.objectName,
            creative.headline,
            creative.description ?? '',
            creative.ctaType,
            creative.destinationUrl,
            creative.media.map((m) => m.storageKey).join(','),
          ].join('|');
    return '$kind|$budgetRupiah|$durationDays|$nationwide|${cityIds.join(',')}'
        '|$targetPart|$creativePart';
  }

  /// Geography must be explicit (canonical Ã‚Â§8.4): at least one city/regency OR
  /// the explicit `Seluruh Indonesia` selection.
  bool get _hasValidGeography => _nationwide || _selectedCities.isNotEmpty;

  /// Re-runs the canonical preview after any input that can change the
  /// projection. Invalid/incomplete input never produces a request, and every
  /// call bumps a generation so an older response can never overwrite a newer
  /// one.
  void _schedulePreview() {
    _previewDebounce?.cancel();
    final generation = ++_previewGeneration;
    if (!_hasCoreFundingInputs || !_hasValidGeography) {
      if (_preview != null || _previewError != null || _isPreviewLoading) {
        setState(() {
          _preview = null;
          _previewError = null;
          _isPreviewLoading = false;
        });
      }
      return;
    }
    setState(() {
      _isPreviewLoading = true;
      _previewError = null;
    });
    _previewDebounce = Timer(
      AppMotion.relaxed,
      () => _fetchPreview(generation),
    );
  }

  Future<void> _fetchPreview(int generation) async {
    final l10n = context.l10n;
    final budget = MoneyInputFormatter.parseAmount(_budgetController.text) ?? 0;
    final duration = int.tryParse(_durationController.text) ?? 0;
    if (budget <= 0 || duration <= 0) return;
    if (_isExternal) {
      if (!_hasExternalCreativeInput) return;
    } else if (_selectedTargets.isEmpty) {
      return;
    }
    if (!_nationwide && _selectedCities.isEmpty) return;

    final result = await ref
        .read(promotionContractRepositoryProvider)
        .previewFunding(
          kind: _kind,
          budgetRupiah: budget,
          durationDays: duration,
          cityIds: _nationwide ? const <String>[] : _parsedCityIds(),
          nationwide: _nationwide,
          targets: _isExternal ? const <PromotionTargetDto>[] : _targetDtos(),
          creative: _creativeInput(),
        );
    if (!mounted || generation != _previewGeneration) return;
    setState(() {
      _isPreviewLoading = false;
      if (result.isError || result.data == null) {
        _preview = null;
        _previewError = result.error ?? l10n.promotionFundingPreviewFailed;
      } else {
        _preview = result.data;
        _previewError = null;
      }
    });
  }

  /// Explicit `Seluruh Indonesia` selection. Choosing nationwide clears any
  /// selected cities so the two states can never be combined.
  void _setNationwide(bool value) {
    setState(() {
      _nationwide = value;
      if (value) _selectedCities.clear();
    });
    _schedulePreview();
  }

  String _targetTypeLabel(String type) {
    switch (type) {
      case 'for_sale':
        return context.l10n.resourceTypeForSale;
      case 'auction':
        return context.l10n.resourceTypeAuction;
      case 'external_creative':
        return context.l10n.promotionTargetTypeExternal;
      default:
        return type;
    }
  }

  /// Opens the ONE canonical multi-select region picker. The seller checks any
  /// number of cities/regencies across provinces in a single session;
  /// there is no repeated one-city-at-a-time flow.
  Future<void> _pickRegions() async {
    if (_nationwide) return;
    final picked = await _PromotionRegionPickerSheet.show(
      context,
      initialSelection: List<City>.unmodifiable(_selectedCities),
    );
    if (!mounted || picked == null) return;
    // Selecting cities deactivates the nationwide option (mutually exclusive).
    setState(() {
      _nationwide = false;
      _selectedCities
        ..clear()
        ..addAll(picked);
    });
    _schedulePreview();
  }

  void _removeCity(City city) {
    setState(() => _selectedCities.removeWhere((c) => c.id == city.id));
    _schedulePreview();
  }

  Future<void> _submit() async {
    // A submission is already in flight: a duplicate tap must not mint a new
    // intent or send a second request for the same intent.
    if (_isLoading) return;
    final l10n = context.l10n;
    if (!_formKey.currentState!.validate()) return;
    if (_isExternal) {
      // Uploads in flight are never submitted: only backend-confirmed
      // storage keys may enter the creative payload.
      if (_hasPendingUploads) {
        AppSnackBar.showError(
          context,
          l10n.promotionCreativeUploadWaiting,
        );
        return;
      }
      if (!_hasExternalCreativeInput) {
        AppSnackBar.showError(context, l10n.promotionExternalObjectBody);
        return;
      }
    } else if (_selectedTargets.isEmpty) {
      AppSnackBar.showError(context, l10n.promotionSelectProductRequired);
      return;
    }
    // Geography is explicit: either at least one city/regency or the explicit
    // `Seluruh Indonesia` option. An empty selection is invalid (canonical
    // Ã‚Â§8.4); the backend enforces the same rule.
    if (!_nationwide && _selectedCities.isEmpty) {
      AppSnackBar.showError(context, l10n.promotionSelectRegionRequired);
      return;
    }
    final budget = MoneyInputFormatter.parseAmount(_budgetController.text) ?? 0;
    final duration = int.tryParse(_durationController.text) ?? 0;
    // Capture the selection ONCE so preview and create send identical
    // geography state.
    final nationwide = _nationwide;
    final cityIds = nationwide ? const <String>[] : _parsedCityIds();
    final kind = _kind;
    final targets = _isExternal ? const <PromotionTargetDto>[] : _targetDtos();
    final creative = _creativeInput();
    final repo = ref.read(promotionContractRepositoryProvider);

    // Resolve the idempotency key for this intent BEFORE any request: the
    // same payload reuses the stored key (retry of the same intent), a
    // changed payload mints a new key (new intent).
    final fingerprint = _submitFingerprint(
      kind: kind,
      budgetRupiah: budget,
      durationDays: duration,
      cityIds: cityIds,
      nationwide: nationwide,
      targets: targets,
      creative: creative,
    );
    final String idempotencyKey;
    if (_submitIdempotencyKey != null &&
        _lastSubmitFingerprint == fingerprint) {
      idempotencyKey = _submitIdempotencyKey!;
    } else {
      idempotencyKey = PromotionContractRepository.newIdempotencyKey();
      _submitIdempotencyKey = idempotencyKey;
      _lastSubmitFingerprint = fingerprint;
    }

    // The submit path performs its own canonical preview immediately before
    // creation; retire any pending live projection so it can neither land while
    // the confirmation sheet is open nor leave a confirmed-looking figure.
    _previewDebounce?.cancel();
    _previewGeneration++;

    setState(() {
      _preview = null;
      _previewError = null;
      _isPreviewLoading = false;
      _isLoading = true;
    });

    final previewResult = await repo.previewFunding(
      kind: kind,
      budgetRupiah: budget,
      durationDays: duration,
      cityIds: cityIds,
      nationwide: nationwide,
      targets: targets,
      creative: creative,
    );
    if (!mounted) return;
    if (previewResult.isError || previewResult.data == null) {
      setState(() {
        _isLoading = false;
        _preview = null;
        _previewError = previewResult.error ?? l10n.promotionFundingCostFailed;
      });
      AppSnackBar.showError(
        context,
        apiFailureMessage(l10n, previewResult.error) ??
            previewResult.error ??
            l10n.promotionFundingCostFailed,
      );
      return;
    }
    final preview = previewResult.data!;
    setState(() => _isLoading = false);

    final confirmed = await AppBottomSheetBase.show<bool>(
      context: context,
      title: l10n.promotionReviewTitle,
      content: _FundingReviewSheet(preview: preview, durationDays: duration),
    );
    if (!mounted) return;
    if (confirmed != true) {
      _schedulePreview();
      return;
    }

    setState(() => _isLoading = true);
    final createResult = await repo.createContract(
      kind: kind,
      budgetRupiah: budget,
      durationDays: duration,
      cityIds: cityIds,
      nationwide: nationwide,
      targets: targets,
      creative: creative,
      idempotencyKey: idempotencyKey,
    );
    if (!mounted) return;
    if (createResult.isError || createResult.data == null) {
      setState(() => _isLoading = false);
      // Explicit conflict handling: the same key was already used with a
      // different payload. This is never a network error — the stored key is
      // discarded so the next attempt mints a fresh intent key, and the
      // backend's explicit message is preserved instead of being mapped to a
      // generic transport failure.
      if (createResult.errorCode == 'IDEMPOTENCY_CONFLICT') {
        _submitIdempotencyKey = null;
        _lastSubmitFingerprint = null;
        AppSnackBar.showError(
          context,
          createResult.error ?? l10n.promotionCreateFailed,
        );
        return;
      }
      AppSnackBar.showError(
        context,
        apiFailureMessage(l10n, createResult.error) ??
            createResult.error ??
            l10n.promotionCreateFailed,
      );
      return;
    }

    final contract = createResult.data!;
    // The intent completed: discard its key so the next campaign mints a new
    // intent key even if its payload happens to match.
    _submitIdempotencyKey = null;
    _lastSubmitFingerprint = null;
    ref.invalidate(myPromotionContractsProvider);
    ref.invalidate(promotionCreditProvider);

    if (contract.isPendingReview) {
      // Review-before-payment: the submit succeeded and the campaign is
      // waiting for the Admin decision. This is a terminal UI outcome for
      // this screen — never a payment flow and never an activation claim.
      // The snackbar is shown on the app-level messenger so it survives the
      // pop back to the contract list, where the pending campaign is listed.
      setState(() => _isLoading = false);
      AppSnackBar.showSuccess(context, l10n.promotionSubmittedForReview);
      context.pop();
      return;
    }

    if (contract.isActive) {
      setState(() => _isLoading = false);
      AppSnackBar.showSuccess(context, l10n.promotionActivated);
      context.pop();
      return;
    }

    if (!contract.isPrepared) {
      setState(() => _isLoading = false);
      context.pop();
      return;
    }

    final fundingResult = await repo.getFunding(contract.id);
    if (!mounted) return;
    final funding = fundingResult.data;
    if (fundingResult.isError ||
        funding == null ||
        funding.billing == null ||
        funding.billing!.status != 'pending') {
      setState(() => _isLoading = false);
      AppSnackBar.showWarning(context, l10n.promotionSavedPreparedListBody);
      context.pop();
      return;
    }

    setState(() => _isLoading = false);
    final paid = await showPromotionFundingPaymentSheet(
      context,
      ref,
      funding,
      durationDays: duration,
    );
    if (!mounted) return;
    if (paid) {
      final activated = await _refreshUntilActive(contract.id);
      if (!mounted) return;
      if (activated) {
        AppSnackBar.showSuccess(context, l10n.promotionPaymentSuccess);
      } else {
        AppSnackBar.showWarning(context, l10n.promotionPaymentConfirming);
      }
    } else {
      AppSnackBar.showWarning(context, l10n.promotionSavedPreparedListFinish);
    }
    ref.invalidate(myPromotionContractsProvider);
    ref.invalidate(promotionCreditProvider);
    if (mounted) context.pop();
  }

  Future<bool> _refreshUntilActive(String contractId) async {
    final repo = ref.read(promotionContractRepositoryProvider);
    for (var attempt = 0; attempt < 5; attempt++) {
      if (attempt > 0) {
        await Future<void>.delayed(const Duration(seconds: 2));
      }
      final result = await repo.getContract(contractId);
      if (result.isSuccess && result.data?.isActive == true) {
        return true;
      }
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: Text(context.l10n.promotionCreateTitle)),
      // Canonical body-level bottom-inset authority (SAFE-AREA-19): the ONE
      // `SafeArea` consumes the live system bottom inset for the whole body.
      // The scroll view's explicit `p16` padding below is DESIGN spacing only
      // Ã¢â‚¬â€ an explicit `ScrollView.padding` never inherits MediaQuery padding.
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Form(
            key: _formKey,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                AppDropdownField<String>(
                  value: _kind,
                  labelText: context.l10n.promotionKindLabel,
                  hintText: context.l10n.promotionKindHint,
                  items: [
                    DropdownMenuItem(
                      value: 'internal',
                      child: Text(context.l10n.promotionKindInternal),
                    ),
                    DropdownMenuItem(
                      value: 'external',
                      child: Text(context.l10n.promotionKindExternal),
                    ),
                  ],
                  onChanged: (v) {
                    setState(() {
                      _kind = v!;
                      // Switching kind changes the allowed target types; the
                      // queue must be rebuilt from scratch (one queue
                      // authority).
                      _selectedTargets.clear();
                    });
                    _schedulePreview();
                  },
                ),
                const SizedBox(height: 12),
                Text(
                  _isExternal
                      ? context.l10n.promotionExternalObjectTitle
                      : context.l10n.promotionProductsLabel,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 6),
                if (_isExternal) ...[
                  TextFormField(
                    controller: _objectNameController,
                    decoration: InputDecoration(
                      labelText:
                          context.l10n.promotionExternalObjectNameLabel,
                    ),
                    onChanged: (_) => _schedulePreview(),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    controller: _headlineController,
                    decoration: InputDecoration(
                      labelText: context.l10n.promotionExternalHeadlineLabel,
                    ),
                    onChanged: (_) => _schedulePreview(),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    controller: _descriptionController,
                    decoration: InputDecoration(
                      labelText:
                          context.l10n.promotionExternalDescriptionLabel,
                    ),
                  ),
                  const SizedBox(height: 8),
                  DropdownButtonFormField<String>(
                    initialValue: _ctaType,
                    decoration: InputDecoration(
                      labelText: context.l10n.promotionExternalCtaLabel,
                    ),
                    items: promotionSelectableCtas
                        .map(
                          (v) => DropdownMenuItem(
                            value: v,
                            child: Text(promotionCtaLabel(context.l10n, v)),
                          ),
                        )
                        .toList(),
                    onChanged: (v) => setState(() => _ctaType = v ?? 'LEARN_MORE'),
                  ),
                  const SizedBox(height: 8),
                  TextFormField(
                    controller: _destinationUrlController,
                    decoration: InputDecoration(
                      labelText:
                          context.l10n.promotionExternalDestinationUrlLabel,
                    ),
                    keyboardType: TextInputType.url,
                    onChanged: (_) => _schedulePreview(),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    context.l10n.promotionCreativeMediaTitle,
                    style: context.typeRoles.bodyDense.copyWith(
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 6),
                  // Campaign-owned creative media: picked from the device
                  // and uploaded through the canonical media infrastructure.
                  // Only successfully uploaded items become submit payload;
                  // hand-typed storage keys are never accepted. While a
                  // submission is in flight the section is inert.
                  IgnorePointer(
                    ignoring: _isLoading,
                    child: PromotionCreativeMediaSection(
                      key: _mediaSectionKey,
                      onChanged: () {
                        if (!_isLoading) _schedulePreview();
                      },
                      pickPhotos:
                          widget.pickPhotos ?? MediaPickerHelper.pickPhotos,
                      pickVideos:
                          widget.pickVideos ?? MediaPickerHelper.pickVideos,
                    ),
                  ),
                ] else ...[
                  if (_selectedTargets.isEmpty)
                    Text(
                      context.l10n.promotionProductsEmptyHint(_maxTargets),
                      style: context.typeRoles.bodyDense.copyWith(
                        color: Theme.of(context).colorScheme.onSurfaceVariant,
                      ),
                    )
                  else
                    Column(
                      children: [
                        for (var i = 0; i < _selectedTargets.length; i++)
                          ListTile(
                            contentPadding: EdgeInsets.zero,
                            dense: true,
                            leading: CircleAvatar(
                              radius: 12,
                              child: Text('${i + 1}'),
                            ),
                            title: Text(
                              _selectedTargets[i].title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                            ),
                            subtitle: Text(
                              _targetTypeLabel(
                                _selectedTargets[i].target.targetType,
                              ),
                            ),
                            trailing: IconButton(
                              icon: const Icon(Icons.close),
                              onPressed: _isLoading
                                  ? null
                                  : () => _removeTarget(
                                      _selectedTargets[i].target.targetId,
                                    ),
                            ),
                          ),
                      ],
                    ),
                  const SizedBox(height: 8),
                  OutlinedButton.icon(
                    onPressed: _isLoading ? null : _pickTargets,
                    icon: const Icon(Icons.add),
                    label: Text(context.l10n.promotionAddProduct),
                  ),
                ],
                const SizedBox(height: 12),
                // Seller flow (budget first): product Ã¢â€ â€™ duration Ã¢â€ â€™ total
                // budget Ã¢â€ â€™ funding projection Ã¢â€ â€™ geography Ã¢â€ â€™ review/submit.
                // Duration and total budget are deliberately consecutive: no
                // credit or geography section interrupts the two decisions
                // that determine the funding projection.
                AppTextField(
                  controller: _durationController,
                  labelText: context.l10n.promotionDurationLabel,
                  hintText: context.l10n.promotionDurationHint,
                  keyboardType: TextInputType.number,
                  onChanged: (_) => _schedulePreview(),
                  validator: (v) => (int.tryParse(v ?? '') ?? 0) <= 0
                      ? context.l10n.promotionDurationPositive
                      : null,
                ),
                const SizedBox(height: 12),
                // The seller enters the TOTAL promotion budget, before any
                // Kredit Promosi is applied. This value is sent unchanged as
                // `budget_rupiah`; it is never replaced by the direct payment
                // due. Minimum-daily-budget x duration stays a backend rule,
                // surfaced through the canonical preview below.
                AppTextField(
                  controller: _budgetController,
                  labelText: context.l10n.promotionBudgetLabel,
                  hintText: context.l10n.promotionBudgetHint,
                  keyboardType: TextInputType.number,
                  inputFormatters: const [MoneyInputFormatter()],
                  helperText: context.l10n.promotionBudgetHelper,
                  onChanged: (_) => _schedulePreview(),
                  validator: (v) =>
                      (MoneyInputFormatter.parseAmount(v ?? '') ?? 0) <= 0
                      ? context.l10n.promotionBudgetPositive
                      : null,
                ),
                const SizedBox(height: 12),
                // Funding projection: every displayed figure is the backend
                // PreviewFunding response. No local credit math exists here.
                _FundingPreviewPanel(
                  baselineReady: _hasCoreFundingInputs,
                  geographyReady: _hasValidGeography,
                  loading: _isPreviewLoading,
                  preview: _preview,
                  error: _previewError,
                ),
                const SizedBox(height: 12),
                Text(
                  context.l10n.promotionRegionTargetLabel,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 6),
                SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  value: _nationwide,
                  onChanged: _isLoading ? null : _setNationwide,
                  title: Text(context.l10n.promotionNationwide),
                  subtitle: Text(context.l10n.promotionNationwideSubtitle),
                ),
                if (_nationwide)
                  Text(
                    context.l10n.promotionNationwideBody,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  )
                else if (_selectedCities.isEmpty)
                  Text(
                    context.l10n.promotionRegionRequiredBody,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  )
                else
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: _selectedCities
                        .map(
                          (city) => Chip(
                            label: Text(city.name),
                            onDeleted: _isLoading
                                ? null
                                : () => _removeCity(city),
                          ),
                        )
                        .toList(),
                  ),
                const SizedBox(height: 8),
                OutlinedButton.icon(
                  onPressed: (_isLoading || _nationwide) ? null : _pickRegions,
                  icon: const Icon(Icons.add_location_alt_outlined),
                  label: Text(
                    _selectedCities.isEmpty
                        ? context.l10n.promotionPickRegion
                        : context.l10n.promotionPickRegionCount(
                            _selectedCities.length,
                          ),
                  ),
                ),
                const SizedBox(height: 24),
                SizedBox(
                  width: double.infinity,
                  child: ElevatedButton(
                    onPressed: _isLoading ? null : _submit,
                    child: _isLoading
                        ? const CircularProgressIndicator()
                        : Text(context.l10n.promotionCreateTitle),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// One selected queue entry (transport DTO + display title) held by the create
/// screen. Order in the list IS the promotion queue order.
class _SelectedTarget {
  final PromotionTargetDto target;
  final String title;

  const _SelectedTarget({required this.target, required this.title});
}

/// Canonical multi-select region picker for promotion targeting.
///
/// Data comes ONLY from the ONE canonical Geography API through
/// [provincesProvider] and [citiesProvider]. A province expands to its
/// regencies/cities; the seller checks any number of them in a single session.
/// No local mastery, hardcoded list, or second geography authority exists here.
class _PromotionRegionPickerSheet extends ConsumerStatefulWidget {
  const _PromotionRegionPickerSheet({
    super.key,
    required this.initialSelection,
  });

  final List<City> initialSelection;

  /// Opens the picker. Returns the committed selection, or null on dismiss.
  static Future<List<City>?> show(
    BuildContext context, {
    required List<City> initialSelection,
  }) {
    final key = GlobalKey<_PromotionRegionPickerSheetState>();
    return AppBottomSheetBase.show<List<City>>(
      context: context,
      title: context.l10n.promotionPickRegion,
      // AppBottomSheetBase caps the sheet at 90% of the available height and
      // owns the fixed save CTA, so the picker scrolls inside it.
      showSaveButton: true,
      saveButtonText: context.l10n.save,
      onSave: () => key.currentState?.save(),
      content: _PromotionRegionPickerSheet(
        key: key,
        initialSelection: initialSelection,
      ),
    );
  }

  @override
  ConsumerState<_PromotionRegionPickerSheet> createState() =>
      _PromotionRegionPickerSheetState();
}

class _PromotionRegionPickerSheetState
    extends ConsumerState<_PromotionRegionPickerSheet> {
  final Map<String, City> _selected = <String, City>{};

  @override
  void initState() {
    super.initState();
    for (final city in widget.initialSelection) {
      _selected[city.id] = city;
    }
  }

  void _toggle(City city) {
    if (_selected.containsKey(city.id)) {
      setState(() => _selected.remove(city.id));
      return;
    }
    setState(() => _selected[city.id] = city);
  }

  void save() {
    Navigator.of(context).pop<List<City>>(_selected.values.toList());
  }

  @override
  Widget build(BuildContext context) {
    final provincesAsync = ref.watch(provincesProvider);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          context.l10n.promotionRegionSelectedCount(_selected.length),
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 8),
        provincesAsync.when(
          data: (provinces) => Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final province in provinces)
                _ProvinceRegencyExpansion(
                  key: ValueKey<String>(province.id),
                  province: province,
                  selected: _selected,
                  onToggle: _toggle,
                  initiallyExpanded: _selected.values.any(
                    (city) => city.provinceId == province.id,
                  ),
                ),
            ],
          ),
          loading: () => const Padding(
            padding: EdgeInsets.symmetric(vertical: AppMetrics.p24),
            child: Center(child: CircularProgressIndicator()),
          ),
          error: (_, _) => Text(
            context.l10n.promotionRegionLoadFailed,
            style: context.typeRoles.bodyDense.copyWith(
              color: Theme.of(context).colorScheme.primary,
            ),
          ),
        ),
      ],
    );
  }
}

/// One expandable province. The regency list is fetched lazily the first time
/// the province is expanded, so opening the picker never fans out one request
/// per province.
class _ProvinceRegencyExpansion extends ConsumerStatefulWidget {
  const _ProvinceRegencyExpansion({
    super.key,
    required this.province,
    required this.selected,
    required this.onToggle,
    required this.initiallyExpanded,
  });

  final Province province;
  final Map<String, City> selected;
  final ValueChanged<City> onToggle;
  final bool initiallyExpanded;

  @override
  ConsumerState<_ProvinceRegencyExpansion> createState() =>
      _ProvinceRegencyExpansionState();
}

class _ProvinceRegencyExpansionState
    extends ConsumerState<_ProvinceRegencyExpansion> {
  late bool _expanded;

  @override
  void initState() {
    super.initState();
    _expanded = widget.initiallyExpanded;
  }

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      key: PageStorageKey<String>('promotion-region-${widget.province.id}'),
      initiallyExpanded: _expanded,
      onExpansionChanged: (value) => setState(() => _expanded = value),
      tilePadding: EdgeInsets.zero,
      childrenPadding: const EdgeInsets.only(left: AppMetrics.p16),
      title: Text(widget.province.name),
      children: [
        if (_expanded)
          Consumer(
            builder: (context, ref, _) {
              final citiesAsync = ref.watch(citiesProvider(widget.province.id));
              return citiesAsync.when(
                data: (cities) => cities.isEmpty
                    ? Padding(
                        padding: EdgeInsets.symmetric(vertical: AppMetrics.p12),
                        child: Text(context.l10n.promotionRegionEmpty),
                      )
                    : Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          for (final city in cities)
                            CheckboxListTile(
                              contentPadding: EdgeInsets.zero,
                              dense: true,
                              controlAffinity: ListTileControlAffinity.leading,
                              value: widget.selected.containsKey(city.id),
                              onChanged: (_) => widget.onToggle(city),
                              title: Text(city.name),
                            ),
                        ],
                      ),
                loading: () => const Padding(
                  padding: EdgeInsets.symmetric(vertical: AppMetrics.p12),
                  child: Center(child: CircularProgressIndicator()),
                ),
                error: (_, _) => Padding(
                  padding: EdgeInsets.symmetric(vertical: AppMetrics.p12),
                  child: Text(context.l10n.promotionCityLoadFailed),
                ),
              );
            },
          ),
      ],
    );
  }
}

/// Live, backend-authoritative funding projection shown immediately after the
/// duration + total budget decision.
///
/// It NEVER computes credit applied or direct payment locally: every figure is
/// the canonical POST /promotions/contracts/preview-funding response. While the
/// projection is unavailable (incomplete inputs, missing geography, loading, or
/// a backend error) no payment figure is presented as confirmed.
class _FundingPreviewPanel extends StatelessWidget {
  final bool baselineReady;
  final bool geographyReady;
  final bool loading;
  final PromotionFundingPreviewDto? preview;
  final String? error;

  const _FundingPreviewPanel({
    required this.baselineReady,
    required this.geographyReady,
    required this.loading,
    required this.preview,
    required this.error,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(AppMetrics.p16),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(AppShape.r12),
        border: Border.all(color: Theme.of(context).colorScheme.outlineVariant),
        color: Theme.of(context).colorScheme.surface,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.promotionFundingTitle,
            style: context.typeRoles.labelMicro.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 6),
          if (!baselineReady)
            _hint(context, context.l10n.promotionFundingBaselineHint)
          else if (!geographyReady)
            _hint(context, context.l10n.promotionFundingGeographyHint)
          else if (loading)
            const SizedBox(
              height: 20,
              width: 20,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          else if (error != null)
            Text(
              error!,
              style: context.typeRoles.bodyDense.copyWith(
                color: Theme.of(context).colorScheme.error,
              ),
            )
          else if (preview == null)
            _hint(context, context.l10n.promotionFundingUnavailable)
          else ...[
            _row(
              context,
              context.l10n.promotionTotalBudget,
              preview!.requiredCost,
            ),
            _row(
              context,
              context.l10n.promotionCreditAvailable,
              preview!.availableFunding,
            ),
            _row(
              context,
              context.l10n.promotionCreditApplied,
              preview!.creditApplied,
            ),
            _row(
              context,
              context.l10n.promotionDirectPayment,
              preview!.shortage,
              bold: true,
            ),
            const SizedBox(height: 4),
            _hint(
              context,
              preview!.shortage == 0
                  ? context.l10n.promotionFundingCoveredByCredit
                  : context.l10n.promotionFundingDirectPaymentBody,
            ),
          ],
        ],
      ),
    );
  }

  Widget _hint(BuildContext context, String text) => Text(
    text,
    style: context.typeRoles.labelMicro.copyWith(
      color: Theme.of(context).colorScheme.outline,
    ),
  );

  Widget _row(
    BuildContext context,
    String label,
    int amount, {
    bool bold = false,
  }) {
    final style = context.typeRoles.bodyDense.copyWith(
      fontWeight: bold ? FontWeight.w700 : FontWeight.w400,
    );
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p4),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: style),
          Text(AppFormatters.formatCurrencyInt(amount), style: style),
        ],
      ),
    );
  }
}

/// Server-authoritative cost review shown before contract creation.
class _FundingReviewSheet extends StatelessWidget {
  final PromotionFundingPreviewDto preview;
  final int durationDays;

  const _FundingReviewSheet({
    required this.preview,
    required this.durationDays,
  });

  @override
  Widget build(BuildContext context) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _summaryRow(
          context,
          context.l10n.promotionDurationRow,
          context.l10n.promotionDurationDays(durationDays),
        ),
        _summaryRow(
          context,
          context.l10n.promotionTotalBudget,
          AppFormatters.formatCurrencyInt(preview.requiredCost),
        ),
        _summaryRow(
          context,
          context.l10n.promotionCreditAvailable,
          AppFormatters.formatCurrencyInt(preview.availableFunding),
        ),
        _summaryRow(
          context,
          context.l10n.promotionCreditUsed,
          AppFormatters.formatCurrencyInt(preview.creditApplied),
        ),
        _summaryRow(
          context,
          context.l10n.promotionAmountDue,
          AppFormatters.formatCurrencyInt(preview.shortage),
          bold: true,
        ),
        _summaryRow(
          context,
          context.l10n.promotionEstimatedImpressions,
          context.l10n.promotionEstimatedImpressionsValue(
            AppFormatters.formatNumberInt(preview.estimatedImpressions),
          ),
        ),
        const SizedBox(height: 12),
        Text(
          preview.shortage == 0
              ? context.l10n.promotionReviewActiveNote
              : context.l10n.promotionReviewPreparedNote,
          style: context.typeRoles.labelMicro.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 20),
        SizedBox(
          width: double.infinity,
          child: ElevatedButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: Text(context.l10n.promotionCreateTitle),
          ),
        ),
      ],
    );
  }

  Widget _summaryRow(
    BuildContext context,
    String label,
    String value, {
    bool bold = false,
  }) {
    final style = context.typeRoles.bodyDense.copyWith(
      fontWeight: bold ? FontWeight.w700 : FontWeight.w400,
    );
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p4),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Text(label, style: style),
          Text(value, style: style),
        ],
      ),
    );
  }
}

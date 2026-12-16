library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/utils/transport_label.dart';
import 'package:hishumi/shared/shared.dart';

class ShippingSetupScreen extends ConsumerStatefulWidget {
  /// Canonical edit mode: the screen fetches the full package (option +
  /// coverages + city qualifications) by this ID and hydrates the form.
  /// Hydrating from a client-side object is forbidden — only the backend
  /// detail endpoint guarantees complete destinations.
  final String? editOptionId;

  const ShippingSetupScreen({super.key, this.editOptionId});

  /// Opens the setup page in create mode.
  static Future<ShippingSetup?> open(BuildContext context) {
    return context.push<ShippingSetup>(RoutePaths.sellerShippingSetup);
  }

  /// Opens the setup page in edit mode by fetching the canonical detail
  /// for [optionId]. This is the ONLY edit path.
  static Future<ShippingSetup?> openEditById(
    BuildContext context,
    String optionId,
  ) {
    return context.push<ShippingSetup>(
      RoutePaths.sellerShippingSetup,
      extra: optionId,
    );
  }

  bool get isEditMode => editOptionId != null;

  @override
  ConsumerState<ShippingSetupScreen> createState() =>
      _ShippingSetupScreenState();
}

class _ShippingSetupScreenState extends ConsumerState<ShippingSetupScreen> {
  final _nameController = TextEditingController();
  final _internalNoteController = TextEditingController();

  /// One draft per province, keyed by the canonical province code. A draft
  /// survives the province toggle being switched off, so city exclusions and
  /// custom rates are restored when the province is switched back on.
  final Map<String, _ProvinceDraft> _drafts = {};

  ShippingType? _type;
  bool _isSubmitting = false;
  String? _errorMessage;

  /// Signature of the draft at the last trusted checkpoint (initState, or
  /// after backend-detail hydration / successful submit). Dirty-state is a
  /// live comparison against this — never a sticky flag.
  String _baselineSignature = '';

  // ID-based detail fetching state
  bool _detailLoading = false;
  String? _detailError;

  bool get _isEditMode => widget.isEditMode;

  @override
  void initState() {
    super.initState();
    _baselineSignature = _draftSignature();
    if (widget.editOptionId != null) {
      _detailLoading = true;
      WidgetsBinding.instance.addPostFrameCallback((_) => _fetchDetail());
    }
  }

  void _clearDrafts() {
    for (final draft in _drafts.values) {
      draft.dispose();
    }
    _drafts.clear();
  }

  /// Hydrates the editor from the canonical backend detail (full package:
  /// option + destinations + city qualifications). There is no client-side
  /// hydration path — edit always goes through the backend detail endpoint.
  void _hydrateFromOption(ShippingSetup option) {
    _clearDrafts();
    _type = option.type;
    _nameController.text = option.name;
    _internalNoteController.text = option.internalNote ?? '';

    for (final cov in option.coverageAreas) {
      final draft = _ProvinceDraft(
        province: Province(id: cov.provinceId, name: cov.provinceName),
        enabled: true,
        isAvailable: cov.isAvailable,
      );
      // Money field: seeded in the canonical grouped display form.
      draft.tariffController.text = MoneyInputFormatter.display(
        (cov.provinceRate ?? 0).toInt(),
      );
      final provinceRate = (cov.provinceRate ?? 0).toInt();
      for (final city in cov.cityOverrides) {
        final cityRate = city.rate > 0 ? city.rate.toInt() : null;
        draft.cityRules[city.cityId] = _CityDraft(
          cityId: city.cityId,
          cityName: city.cityName,
          // A stored rate equal to the province rate is inheritance; it must
          // never be presented or re-saved as a separate custom tariff.
          customRate: cityRate != null && cityRate != provinceRate
              ? cityRate
              : null,
          excluded: city.excluded == true,
        );
      }
      _drafts[cov.provinceId] = draft;
    }
  }

  Future<void> _fetchDetail() async {
    final optionId = widget.editOptionId!;
    final result = await ref
        .read(shippingRepositoryProvider)
        .getShippingSetupById(optionId);

    if (!mounted) return;

    if (result.isSuccess && result.data != null) {
      setState(() {
        _detailLoading = false;
        _detailError = null;
        _hydrateFromOption(result.data!);
        // Hydration is not a user edit — the hydrated form IS the new
        // trusted baseline for dirty-state.
        _baselineSignature = _draftSignature();
      });
    } else {
      setState(() {
        _detailLoading = false;
        _detailError = context.l10n.shippingDetailLoadFailedBody;
      });
    }
  }

  @override
  void dispose() {
    _nameController.dispose();
    _internalNoteController.dispose();
    _clearDrafts();
    super.dispose();
  }

  /// Business-value signature of the current draft: type + trimmed name +
  /// trimmed note, then every province draft as
  /// `provinceId:enabled:isAvailable:tariff`, followed by its ordered city
  /// rules as `cityId:excludedFlag:customRate`.
  ///
  /// Free-text fields (name, note) are length-prefixed so separator
  /// characters inside them can never shift segment boundaries and collide
  /// with a different (name, note) pair. Province/city ids are canonical
  /// digit codes and amounts are ints — both separator-free.
  ///
  /// Formatting-only edits (grouping separators) collapse to the same digit
  /// value, so editing a value back to its original leaves the page clean.
  String _draftSignature() {
    String field(String value) => '${value.length}:$value';
    final buffer = StringBuffer()
      ..write(_type?.name ?? '')
      ..write('|')
      ..write(field(_nameController.text.trim()))
      ..write('|')
      ..write(field(_internalNoteController.text.trim()));

    // Disabled provinces without any saved-in-draft configuration are
    // ignored, so toggling an empty province on and off again returns the
    // form to a clean state. A disabled province WITH configuration stays in
    // the signature: its draft is still meaningful and must be preserved.
    final drafts =
        _drafts.values
            .where((draft) => draft.enabled || draft.hasConfig)
            .toList(growable: false)
          ..sort((a, b) => a.province.id.compareTo(b.province.id));

    for (final draft in drafts) {
      buffer
        ..write('|')
        ..write(draft.province.id)
        ..write(':')
        ..write(draft.enabled ? '1' : '0')
        ..write(':')
        ..write(draft.isAvailable ? '1' : '0')
        ..write(':')
        ..write(
          MoneyInputFormatter.parseAmount(draft.tariffController.text.trim()) ??
              0,
        );

      final cities = draft.cityRules.values.toList(growable: false)
        ..sort((a, b) => a.cityId.compareTo(b.cityId));
      for (final city in cities) {
        buffer
          ..write('~')
          ..write(city.cityId)
          ..write(':')
          ..write(city.excluded ? 'x' : 'a')
          ..write(':')
          ..write(city.customRate ?? 0);
      }
    }
    return buffer.toString();
  }

  /// Unsaved-changes gate: live signature comparison, not a sticky flag.
  bool get _hasUnsavedChanges => _draftSignature() != _baselineSignature;

  void _toggleProvince(Province province, bool enabled) {
    setState(() {
      if (enabled) {
        final draft = _drafts.putIfAbsent(
          province.id,
          () => _ProvinceDraft(province: province),
        );
        draft.enabled = true;
      } else {
        // Keep the draft (tariff, exclusions, custom city rates) so
        // re-enabling the province restores the seller's configuration.
        _drafts[province.id]?.enabled = false;
      }
      _errorMessage = null;
    });
  }

  void _onDraftChanged() {
    if (!mounted) return;
    setState(() => _errorMessage = null);
  }

  Future<void> _openCitySheet(Province province, _ProvinceDraft draft) async {
    final tariff = MoneyInputFormatter.parseAmount(
      draft.tariffController.text.trim(),
    );
    if (tariff == null || tariff <= 0) {
      setState(() {
        _errorMessage = context.l10n.shippingValidationProvinceTariffRequired;
      });
      return;
    }

    FocusScope.of(context).unfocus();
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.transparent,
      builder: (_) => _CityCoverageSheet(
        province: province,
        provinceTariff: tariff,
        provinceAvailable: draft.isAvailable,
        cityRules: draft.cityRules,
        onChanged: _onDraftChanged,
      ),
    );
    if (!mounted) return;
    // Selesai only closes the sheet; the live draft mutations above are the
    // single source of truth. Rebuild so the province summary reflects them.
    setState(() {});
  }

  Future<bool> _confirmDiscardChanges() async {
    if (!_hasUnsavedChanges) return true;
    if (_isSubmitting) return false;

    final shouldDiscard = await AppDialog.confirm(
      context: context,
      title: context.l10n.shippingDiscardTitle,
      message: context.l10n.shippingDiscardBody,
      confirmLabel: context.l10n.shippingDiscardConfirm,
      cancelLabel: context.l10n.shippingDiscardCancel,
      intent: AppDialogIntent.destructive,
    );
    return shouldDiscard;
  }

  Future<void> _handleBack() async {
    if (await _confirmDiscardChanges() && mounted) {
      Navigator.of(context).pop();
    }
  }

  String? _validate() {
    if (_type == null) {
      return context.l10n.shippingValidationTypeRequired;
    }

    final name = _nameController.text.trim();
    if (name.isEmpty) {
      return context.l10n.shippingValidationNameRequired;
    }

    final enabled = _drafts.values.where((draft) => draft.enabled).toList();
    if (enabled.isEmpty) {
      return context.l10n.shippingValidationNoProvince;
    }

    for (final draft in enabled) {
      final tariff = MoneyInputFormatter.parseAmount(
        draft.tariffController.text.trim(),
      );
      if (tariff == null || tariff <= 0) {
        return context.l10n.shippingValidationProvinceRate(draft.province.name);
      }
      for (final city in draft.cityRules.values) {
        if (!city.cityId.startsWith(draft.province.id)) {
          return context.l10n.shippingValidationCityProvinceMismatch(
            city.cityName,
            draft.province.name,
          );
        }
        if (city.customRate != null && city.customRate! <= 0) {
          return context.l10n.shippingValidationCityRate(city.cityName);
        }
      }
    }

    return null;
  }

  /// Save-gate for the action bar: enabled only when the package is
  /// complete — type + name + at least one enabled province with a rate.
  bool get _canSave {
    if (_type == null) return false;
    if (_nameController.text.trim().isEmpty) return false;
    return _drafts.values.any(
      (draft) =>
          draft.enabled &&
          (MoneyInputFormatter.parseAmount(
                    draft.tariffController.text.trim(),
                  ) ??
                  0) >
              0,
    );
  }

  List<ShippingDestinationRequest> _buildDestinations() {
    final enabled =
        _drafts.values.where((draft) => draft.enabled).toList(growable: false)
          ..sort((a, b) => a.province.id.compareTo(b.province.id));

    return enabled
        .map((draft) {
          final tariff =
              MoneyInputFormatter.parseAmount(
                draft.tariffController.text.trim(),
              ) ??
              0;
          final cities =
              draft.cityRules.values
                  .where(
                    (city) =>
                        city.excluded ||
                        (city.customRate != null && city.customRate != tariff),
                  )
                  .toList(growable: false)
                ..sort((a, b) => a.cityId.compareTo(b.cityId));

          return ShippingDestinationRequest(
            provinceCode: draft.province.id,
            provinceName: draft.province.name,
            rate: tariff,
            isAvailable: draft.isAvailable,
            cityQualifications: cities
                .map(
                  (city) => CityQualificationRequest(
                    cityCode: city.cityId,
                    cityName: city.cityName,
                    // An excluded city is persisted as unavailable only; its
                    // custom rate stays in the local draft so re-enabling the
                    // city before the final save restores it.
                    rateOverride: city.excluded ? null : city.customRate,
                    excluded: city.excluded,
                  ),
                )
                .toList(growable: false),
          );
        })
        .toList(growable: false);
  }

  Future<void> _submit() async {
    final validationError = _validate();
    if (validationError != null) {
      setState(() => _errorMessage = validationError);
      return;
    }

    setState(() {
      _isSubmitting = true;
      _errorMessage = null;
    });

    final destinations = _buildDestinations();
    final noteText = _internalNoteController.text.trim();

    if (_isEditMode) {
      final optionId = widget.editOptionId!;
      final result = await ref
          .read(shippingRepositoryProvider)
          .updateShippingSetup(
            optionId,
            UpdateShippingSetupRequest(
              name: _nameController.text.trim(),
              type: _type!,
              internalNote: noteText.isEmpty ? null : noteText,
              destinations: destinations,
            ),
          );

      if (!mounted) return;

      if (result.isSuccess && result.data != null) {
        // Submit success is the saved checkpoint — refresh the baseline so
        // the (already clean) draft can never re-surface as dirty.
        _baselineSignature = _draftSignature();
        Navigator.of(context).pop(result.data);
        return;
      }
      setState(() {
        _isSubmitting = false;
        _errorMessage = _mapError(result.error);
      });
      return;
    }

    // Create mode — ONE package: identity + destinations in one request.
    final request = CreateShippingSetupRequest(
      name: _nameController.text.trim(),
      type: _type!,
      internalNote: noteText.isEmpty ? null : noteText,
      destinations: destinations,
    );

    final result = await ref
        .read(shippingRepositoryProvider)
        .createShippingSetup(request);

    if (!mounted) return;

    if (result.isSuccess && result.data != null) {
      _baselineSignature = _draftSignature();
      Navigator.of(context).pop(result.data);
      return;
    }

    setState(() {
      _isSubmitting = false;
      _errorMessage = _mapError(result.error);
    });
  }

  String _mapError(String? error) {
    if (error == null || error.isEmpty) {
      return context.l10n.shippingCreateFailed;
    }
    // Go/JSON serialization errors
    if (error.contains('json:') ||
        error.contains('unmarshal') ||
        error.contains('struct field') ||
        error.contains('int64') ||
        error.contains('cannot unmarshal')) {
      return context.l10n.shippingInvalidRateFormat;
    }
    // Raw SQL/persistence errors — must never reach production UI
    if (error.contains('SQLSTATE') ||
        error.contains('null value in column') ||
        error.contains('violates not-null constraint') ||
        (error.contains('relation') && error.contains('does not exist')) ||
        error.contains('create city override failed') ||
        error.contains('failed to create city rule')) {
      return context.l10n.shippingCityRuleSaveFailed;
    }
    return error;
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;

    // ID-based detail fetch loading / error states
    if (_detailLoading) {
      return Scaffold(
        appBar: AppBar(title: Text(context.l10n.shippingSetupTitle)),
        body: const Center(child: CircularProgressIndicator()),
      );
    }

    if (_detailError != null) {
      return Scaffold(
        appBar: AppBar(
          title: Text(context.l10n.shippingSetupTitle),
          leading: IconButton(
            icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
            onPressed: () => Navigator.of(context).pop(),
          ),
        ),
        body: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(AppMetrics.p24),
          children: [
            const SizedBox(height: 80),
            Icon(
              Icons.error_outline,
              size: AppIconSize.display,
              color: colorScheme.error,
            ),
            const SizedBox(height: 16),
            Text(
              context.l10n.shippingDetailLoadFailedTitle,
              textAlign: TextAlign.center,
              style: context.typeRoles.titleProminent.copyWith(
                fontWeight: FontWeight.bold,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              _detailError!,
              textAlign: TextAlign.center,
              style: context.typeRoles.bodyDense.copyWith(
                color: colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: 24),
            ElevatedButton(
              onPressed: () {
                setState(() {
                  _detailLoading = true;
                  _detailError = null;
                });
                _fetchDetail();
              },
              child: Text(context.l10n.tryAgain),
            ),
          ],
        ),
      );
    }

    final provincesAsync = ref.watch(provincesProvider);

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, result) async {
        if (didPop || _isSubmitting) return;
        final navigator = Navigator.of(context);
        if (await _confirmDiscardChanges() && mounted) {
          navigator.pop();
        }
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(context.l10n.shippingSetupTitle),
          leading: IconButton(
            icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
            onPressed: _handleBack,
          ),
          // Canonical Page Info trigger (same pattern as the Addresses page):
          // the page owns only the action; the surface is the shared
          // AppDialog.info authority.
          actions: [
            IconButton(
              icon: Icon(
                Icons.info_outline,
                color: colorScheme.onSurfaceVariant,
              ),
              tooltip: context.l10n.infoLabel,
              onPressed: () => AppDialog.info(
                context: context,
                title: context.l10n.shippingSetupTitle,
                content: _buildInfoPost(context),
                closeLabel: context.l10n.close,
              ),
            ),
          ],
        ),
        bottomNavigationBar: provincesAsync.maybeWhen(
          data: (_) => _buildActionBar(),
          orElse: () => null,
        ),
        body: provincesAsync.when(
          loading: () => const Center(child: CircularProgressIndicator()),
          error: (error, stack) => ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.all(AppMetrics.p24),
            children: [
              const SizedBox(height: 80),
              Icon(
                Icons.error_outline,
                size: AppIconSize.display,
                color: colorScheme.error,
              ),
              const SizedBox(height: 16),
              Text(
                context.l10n.shippingProvincesLoadFailed,
                textAlign: TextAlign.center,
                style: context.typeRoles.titleProminent.copyWith(
                  fontWeight: FontWeight.bold,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                '$error',
                textAlign: TextAlign.center,
                style: context.typeRoles.bodyDense.copyWith(
                  color: colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 24),
              ElevatedButton(
                onPressed: () => setState(() {}),
                child: Text(context.l10n.tryAgain),
              ),
            ],
          ),
          data: (provinces) => SingleChildScrollView(
            keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
            // No bottom clearance here: `Scaffold.bottomNavigationBar` already
            // reserves the region this scrollable ends at, and the
            // `BottomActionBar` mounted there owns the system bottom inset.
            padding: const EdgeInsets.all(AppMetrics.p16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                AppDropdownField<ShippingType>(
                  value: _type,
                  labelText: context.l10n.shippingTypeLabel,
                  isRequired: true,
                  hintText: context.l10n.shippingTypeHint,
                  items: ShippingType.values
                      .map(
                        (type) => DropdownMenuItem<ShippingType>(
                          value: type,
                          child: Row(
                            mainAxisSize: MainAxisSize.min,
                            children: [
                              Text(type.emoji),
                              const SizedBox(width: AppMetrics.p8),
                              Text(transportLabel(context.l10n, type.name)),
                            ],
                          ),
                        ),
                      )
                      .toList(growable: false),
                  onChanged: (value) {
                    setState(() {
                      _type = value;
                      _errorMessage = null;
                    });
                  },
                ),
                const SizedBox(height: AppMetrics.p16),
                AppTextField(
                  controller: _nameController,
                  labelText: context.l10n.shippingNameLabel,
                  isRequired: true,
                  hintText: context.l10n.shippingNameHint,
                  onChanged: (_) => setState(() => _errorMessage = null),
                ),
                const SizedBox(height: AppMetrics.p16),
                AppFieldLabel(
                  text: context.l10n.shippingPersonalNote,
                  trailing: _InfoTooltip(
                    message: context.l10n.shippingPersonalNoteTooltip,
                  ),
                ),
                const SizedBox(height: AppMetrics.p8),
                AppTextField(
                  controller: _internalNoteController,
                  hintText: context.l10n.shippingPersonalNoteHint,
                  onChanged: (_) => setState(() => _errorMessage = null),
                ),
                const SizedBox(height: 20),
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        context.l10n.shippingDestinationsAndRates,
                        style: context.typeRoles.titleSection.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    // BUSINESS TRUTH: the tariff is ALL-IN (shipping +
                    // packing). There is no separate packing field by design.
                    _InfoTooltip(message: context.l10n.shippingAllInTooltip),
                  ],
                ),
                const SizedBox(height: 12),
                if (provinces.isEmpty)
                  Text(
                    context.l10n.shippingNoProvinceData,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: colorScheme.error,
                    ),
                  )
                else
                  ...provinces.map((province) {
                    final draft = _drafts[province.id];
                    return _ProvinceToggleCard(
                      key: ValueKey('shipping-province-${province.id}'),
                      province: province,
                      draft: draft,
                      onToggle: (value) => _toggleProvince(province, value),
                      onTariffChanged: _onDraftChanged,
                      onOpenCities: draft == null
                          ? null
                          : () => _openCitySheet(province, draft),
                    );
                  }),
                if (_errorMessage != null) ...[
                  const SizedBox(height: 8),
                  Text(
                    _errorMessage!,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: colorScheme.error,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                  const SizedBox(height: 12),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildActionBar() {
    // Chrome owned by [BottomActionBar]. Simpan Ekspedisi is the ONLY
    // backend submit; city/province edits live in the local draft.
    return BottomActionBar(
      primary: BottomBarAction(
        label: context.l10n.saveShippingSetup,
        onPressed: (_isSubmitting || !_canSave) ? null : _submit,
        isLoading: _isSubmitting,
      ),
    );
  }

  /// Content for the canonical Page Info surface ([AppDialog.info]).
  ///
  /// Carries the coverage rules and the one-package save truth that used to
  /// sit inline on the page. Every statement matches the behavior this screen
  /// actually enforces: destinations are inherited by city by default, and
  /// nothing persists until Simpan Ekspedisi.
  Widget _buildInfoPost(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _buildInfoRow(
          Icons.inventory_2_outlined,
          context.l10n.shippingInfoPackageTitle,
          context.l10n.shippingInfoPackageBody,
          scheme,
        ),
        const SizedBox(height: AppMetrics.p12),
        _buildInfoRow(
          Icons.location_city_outlined,
          context.l10n.shippingInfoCoverageTitle,
          context.l10n.shippingInfoCoverageBody,
          scheme,
        ),
        const SizedBox(height: AppMetrics.p12),
        _buildInfoRow(
          Icons.save_outlined,
          context.l10n.shippingInfoSaveTitle,
          context.l10n.shippingInfoSaveBody,
          scheme,
        ),
      ],
    );
  }

  Widget _buildInfoRow(
    IconData icon,
    String title,
    String desc,
    ColorScheme scheme,
  ) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, size: AppIconSize.action, color: scheme.onSurfaceVariant),
        const SizedBox(width: AppMetrics.p12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: context.typeRoles.bodyDense.copyWith(
                  fontWeight: FontWeight.w600,
                  color: scheme.onSurface,
                ),
              ),
              Text(
                desc,
                style: context.typeRoles.labelMicro.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

// =============================================================================
// DRAFT MODEL
// =============================================================================

class _ProvinceDraft {
  final Province province;
  bool enabled;
  bool isAvailable;
  final TextEditingController tariffController = TextEditingController();
  final Map<String, _CityDraft> cityRules = {};

  _ProvinceDraft({
    required this.province,
    this.enabled = false,
    this.isAvailable = true,
  });

  bool get hasConfig =>
      tariffController.text.trim().isNotEmpty || cityRules.isNotEmpty;

  void dispose() {
    tariffController.dispose();
  }
}

class _CityDraft {
  final String cityId;
  final String cityName;

  /// Explicit custom rate. `null` means the city inherits the province rate
  /// (nothing is persisted for an inherited city).
  int? customRate;

  /// Excluded from delivery even when the province is served.
  bool excluded;

  _CityDraft({
    required this.cityId,
    required this.cityName,
    this.customRate,
    this.excluded = false,
  });
}

// =============================================================================
// PROVINCE ROW
// =============================================================================

class _ProvinceToggleCard extends StatelessWidget {
  final Province province;
  final _ProvinceDraft? draft;
  final ValueChanged<bool> onToggle;
  final VoidCallback onTariffChanged;
  final VoidCallback? onOpenCities;

  const _ProvinceToggleCard({
    super.key,
    required this.province,
    required this.draft,
    required this.onToggle,
    required this.onTariffChanged,
    required this.onOpenCities,
  });

  String _summary(BuildContext context, _ProvinceDraft draft, int tariff) {
    final special = draft.cityRules.values
        .where(
          (city) =>
              !city.excluded &&
              city.customRate != null &&
              city.customRate != tariff,
        )
        .length;
    final excluded = draft.cityRules.values
        .where((city) => city.excluded)
        .length;
    if (special == 0 && excluded == 0) {
      return context.l10n.shippingAllCitiesInherit;
    }
    return context.l10n.shippingProvinceSummary(special, excluded);
  }

  @override
  Widget build(BuildContext context) {
    final colorScheme = Theme.of(context).colorScheme;
    final current = draft;
    final enabled = current?.enabled ?? false;
    final tariff = current == null
        ? 0
        : (MoneyInputFormatter.parseAmount(
                current.tariffController.text.trim(),
              ) ??
              0);

    return Container(
      margin: const EdgeInsets.only(bottom: AppMetrics.p8),
      decoration: BoxDecoration(
        border: Border.all(color: colorScheme.outlineVariant),
        borderRadius: BorderRadius.circular(AppShape.r16),
        color: colorScheme.surface,
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SwitchListTile(
            contentPadding: const EdgeInsets.symmetric(
              horizontal: AppMetrics.p12,
            ),
            title: Text(
              province.name,
              style: context.typeRoles.titleCompact.copyWith(
                fontWeight: FontWeight.w600,
              ),
            ),
            subtitle: enabled && current?.isAvailable == false
                ? Text(
                    context.l10n.shippingProvinceUnavailable,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: colorScheme.error,
                    ),
                  )
                : null,
            value: enabled,
            onChanged: onToggle,
          ),
          if (enabled && current != null) ...[
            Padding(
              padding: const EdgeInsets.fromLTRB(
                AppMetrics.p12,
                AppMetrics.p0,
                AppMetrics.p12,
                AppMetrics.p12,
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  AppTextField(
                    controller: current.tariffController,
                    keyboardType: TextInputType.number,
                    inputFormatters: const [MoneyInputFormatter()],
                    onChanged: (_) => onTariffChanged(),
                    labelText: context.l10n.shippingProvinceRateLabel,
                    isRequired: true,
                    hintText: '0',
                    prefixText: CurrencyUtils.prefix,
                  ),
                  const SizedBox(height: 8),
                  Text(
                    _summary(context, current, tariff),
                    style: context.typeRoles.labelMicro.copyWith(
                      color: colorScheme.onSurfaceVariant,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: TextButton.icon(
                      // The city sheet needs the province tariff for its
                      // header and inheritance labels, so it unlocks once a
                      // valid base rate is present.
                      onPressed: tariff > 0 ? onOpenCities : null,
                      icon: const Icon(Icons.location_city_outlined),
                      label: Text(context.l10n.shippingManageCities),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}

// =============================================================================
// CITY BOTTOM SHEET
// =============================================================================

class _CityCoverageSheet extends ConsumerStatefulWidget {
  final Province province;
  final int provinceTariff;
  final bool provinceAvailable;

  /// The SAME draft map owned by the setup screen. Mutating it here keeps
  /// every change in the page draft; the sheet never calls the backend.
  final Map<String, _CityDraft> cityRules;
  final VoidCallback onChanged;

  const _CityCoverageSheet({
    required this.province,
    required this.provinceTariff,
    required this.provinceAvailable,
    required this.cityRules,
    required this.onChanged,
  });

  @override
  ConsumerState<_CityCoverageSheet> createState() => _CityCoverageSheetState();
}

class _CityCoverageSheetState extends ConsumerState<_CityCoverageSheet> {
  final _searchController = TextEditingController();
  String _query = '';

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  int get _specialCount => widget.cityRules.values
      .where(
        (city) =>
            !city.excluded &&
            city.customRate != null &&
            city.customRate != widget.provinceTariff,
      )
      .length;

  int get _excludedCount =>
      widget.cityRules.values.where((city) => city.excluded).length;

  _CityDraft _ruleFor(City city) {
    return widget.cityRules.putIfAbsent(
      city.id,
      () => _CityDraft(cityId: city.id, cityName: city.name),
    );
  }

  void _setExcluded(City city, bool excluded) {
    if (excluded) {
      _ruleFor(city).excluded = true;
    } else {
      final rule = widget.cityRules[city.id];
      if (rule != null) {
        rule.excluded = false;
        // Re-enabling a city with no custom rate leaves it fully inherited;
        // remove the redundant qualification row from the draft/payload.
        if (rule.customRate == null) {
          widget.cityRules.remove(city.id);
        }
      }
    }
    widget.onChanged();
    setState(() {});
  }

  Future<void> _editTariff(City city) async {
    final rule = widget.cityRules[city.id];
    final result = await AppDialog.showForm<_CityTariffResult>(
      context: context,
      builder: (_) => _CityTariffDialog(
        cityName: city.name,
        provinceTariff: widget.provinceTariff,
        initialRate: rule?.customRate,
      ),
    );
    if (result == null || !mounted) return;

    // A rate equal to the province rate is inheritance, not a custom rate.
    if (result.rate == null || result.rate == widget.provinceTariff) {
      rule?.customRate = null;
      if (rule != null && !rule.excluded) {
        widget.cityRules.remove(city.id);
      }
    } else {
      final target = _ruleFor(city);
      target.customRate = result.rate;
    }
    widget.onChanged();
    setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final citiesAsync = ref.watch(citiesProvider(widget.province.id));
    final cities = citiesAsync.asData?.value ?? const <City>[];
    final query = _query.trim().toLowerCase();
    final visible = query.isEmpty
        ? cities
        : cities
              .where((city) => city.name.toLowerCase().contains(query))
              .toList(growable: false);

    return AnimatedPadding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      duration: AppMotion.fast,
      curve: AppMotion.curve,
      child: FractionallySizedBox(
        heightFactor: 0.88,
        child: Material(
          color:
              Theme.of(context).bottomSheetTheme.backgroundColor ??
              scheme.surface,
          borderRadius: const BorderRadius.vertical(
            top: Radius.circular(AppShape.r20),
          ),
          clipBehavior: Clip.antiAlias,
          child: SafeArea(
            top: false,
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    AppMetrics.p16,
                    AppMetrics.p12,
                    AppMetrics.p16,
                    AppMetrics.p8,
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              widget.province.name,
                              style: context.typeRoles.titleSection.copyWith(
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                          ),
                          IconButton(
                            icon: Icon(
                              Icons.close,
                              semanticLabel: context.l10n.close,
                            ),
                            tooltip: context.l10n.close,
                            onPressed: () => Navigator.of(context).pop(),
                          ),
                        ],
                      ),
                      Text(
                        context.l10n.shippingProvinceBaseRate(
                          AppFormatters.formatCurrencyInt(
                            widget.provinceTariff,
                          ),
                        ),
                        style: context.typeRoles.bodyDense.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                      const SizedBox(height: 8),
                      Wrap(
                        spacing: 12,
                        runSpacing: 4,
                        children: [
                          _SheetMetric(
                            icon: Icons.location_city_outlined,
                            label: context.l10n.shippingCitiesCount(
                              citiesAsync.asData?.value.length.toString() ??
                                  '—',
                            ),
                          ),
                          _SheetMetric(
                            icon: Icons.price_change_outlined,
                            label: context.l10n.shippingSpecialRatesCount(
                              _specialCount,
                            ),
                          ),
                          _SheetMetric(
                            icon: Icons.block_outlined,
                            label: context.l10n.shippingInactiveCount(
                              _excludedCount,
                            ),
                          ),
                        ],
                      ),
                      if (!widget.provinceAvailable) ...[
                        const SizedBox(height: 8),
                        _InlineNotice(
                          icon: Icons.lock_outline,
                          text: context.l10n.shippingProvinceUnavailableNotice,
                          color: scheme.error,
                        ),
                      ],
                      const SizedBox(height: 8),
                      TextField(
                        key: const ValueKey('city-search'),
                        controller: _searchController,
                        onChanged: (value) => setState(() => _query = value),
                        decoration:
                            AppTheme.searchDecoration(
                              scheme,
                              hintText: context.l10n.searchCitiesHint,
                            ).copyWith(
                              prefixIcon: const Icon(Icons.search),
                              suffixIcon: _query.isEmpty
                                  ? null
                                  : IconButton(
                                      icon: const Icon(Icons.clear),
                                      tooltip: context.l10n.clearSearch,
                                      onPressed: () {
                                        _searchController.clear();
                                        setState(() => _query = '');
                                      },
                                    ),
                            ),
                      ),
                    ],
                  ),
                ),
                const Divider(height: 1),
                Expanded(
                  child: citiesAsync.when(
                    loading: () =>
                        const Center(child: CircularProgressIndicator()),
                    error: (error, stack) => Center(
                      child: Padding(
                        padding: const EdgeInsets.all(AppMetrics.p16),
                        child: Text(
                          context.l10n.shippingCitiesLoadFailed,
                          textAlign: TextAlign.center,
                          style: context.typeRoles.bodyDense.copyWith(
                            color: scheme.error,
                          ),
                        ),
                      ),
                    ),
                    data: (_) {
                      if (visible.isEmpty) {
                        return Center(
                          child: Padding(
                            padding: const EdgeInsets.all(AppMetrics.p16),
                            child: Text(
                              query.isEmpty
                                  ? context.l10n.shippingNoCityData
                                  : context.l10n.shippingNoCityFound,
                              textAlign: TextAlign.center,
                              style: context.typeRoles.bodyDense.copyWith(
                                color: scheme.onSurfaceVariant,
                              ),
                            ),
                          ),
                        );
                      }
                      return ListView.separated(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppMetrics.p16,
                          vertical: AppMetrics.p8,
                        ),
                        itemCount: visible.length,
                        separatorBuilder: (_, _) => const Divider(height: 1),
                        itemBuilder: (context, index) {
                          final city = visible[index];
                          final rule = widget.cityRules[city.id];
                          return _CityCoverageRow(
                            key: ValueKey('city-row-${city.id}'),
                            city: city,
                            rule: rule,
                            provinceTariff: widget.provinceTariff,
                            provinceAvailable: widget.provinceAvailable,
                            onAvailabilityChanged: (available) =>
                                _setExcluded(city, !available),
                            onEditTariff: () => _editTariff(city),
                          );
                        },
                      );
                    },
                  ),
                ),
                const Divider(height: 1),
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    AppMetrics.p16,
                    AppMetrics.p8,
                    AppMetrics.p16,
                    AppMetrics.p8,
                  ),
                  child: SizedBox(
                    width: double.infinity,
                    child: FilledButton(
                      onPressed: () => Navigator.of(context).pop(),
                      child: Text(context.l10n.doneLabel),
                    ),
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

class _CityCoverageRow extends StatelessWidget {
  final City city;
  final _CityDraft? rule;
  final int provinceTariff;
  final bool provinceAvailable;
  final ValueChanged<bool> onAvailabilityChanged;
  final VoidCallback onEditTariff;

  const _CityCoverageRow({
    super.key,
    required this.city,
    required this.rule,
    required this.provinceTariff,
    required this.provinceAvailable,
    required this.onAvailabilityChanged,
    required this.onEditTariff,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final excluded = rule?.excluded == true;
    final customRate = rule?.customRate;

    final String rateText;
    if (excluded) {
      rateText = customRate == null
          ? context.l10n.shippingNotServed
          : context.l10n.shippingNotServedWithRate(
              AppFormatters.formatCurrencyInt(customRate),
            );
    } else if (customRate != null) {
      rateText = context.l10n.shippingSpecialRate(
        AppFormatters.formatCurrencyInt(customRate),
      );
    } else {
      rateText = context.l10n.shippingInheritsProvinceRate(
        AppFormatters.formatCurrencyInt(provinceTariff),
      );
    }

    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p8),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  city.name,
                  style: context.typeRoles.titleCompact.copyWith(
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  rateText,
                  style: context.typeRoles.labelMicro.copyWith(
                    color: excluded
                        ? scheme.error
                        : customRate != null
                        ? scheme.primary
                        : scheme.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
          IconButton(
            icon: Icon(
              Icons.edit_outlined,
              semanticLabel: context.l10n.shippingSetRate,
            ),
            tooltip: context.l10n.shippingSetRateForCity(city.name),
            onPressed: onEditTariff,
          ),
          Switch(
            value: !excluded,
            onChanged: provinceAvailable ? onAvailabilityChanged : null,
          ),
        ],
      ),
    );
  }
}

class _CityTariffResult {
  /// `null` means "use the province tariff" (inherit).
  final int? rate;

  const _CityTariffResult.inherit() : rate = null;

  const _CityTariffResult.rate(this.rate);
}

class _CityTariffDialog extends StatefulWidget {
  final String cityName;
  final int provinceTariff;
  final int? initialRate;

  const _CityTariffDialog({
    required this.cityName,
    required this.provinceTariff,
    required this.initialRate,
  });

  @override
  State<_CityTariffDialog> createState() => _CityTariffDialogState();
}

class _CityTariffDialogState extends State<_CityTariffDialog> {
  late final TextEditingController _controller;
  String? _error;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(
      text: widget.initialRate == null
          ? ''
          : MoneyInputFormatter.display(widget.initialRate!),
    );
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _save() {
    final parsed = MoneyInputFormatter.parseAmount(_controller.text.trim());
    if (parsed == null || parsed <= 0) {
      setState(() => _error = context.l10n.shippingSpecialRateInvalid);
      return;
    }
    if (parsed == widget.provinceTariff) {
      Navigator.of(context).pop(const _CityTariffResult.inherit());
      return;
    }
    Navigator.of(context).pop(_CityTariffResult.rate(parsed));
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return AppDialog.form(
      title: context.l10n.shippingCityRateTitle(widget.cityName),
      body: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            context.l10n.shippingCurrentProvinceRate(
              AppFormatters.formatCurrencyInt(widget.provinceTariff),
            ),
            style: context.typeRoles.bodyDense.copyWith(
              color: scheme.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 8),
          AppTextField(
            controller: _controller,
            keyboardType: TextInputType.number,
            inputFormatters: const [MoneyInputFormatter()],
            labelText: context.l10n.shippingSpecialRateLabel,
            hintText: '0',
            prefixText: CurrencyUtils.prefix,
            helperText: context.l10n.shippingSpecialRateHelper,
            errorText: _error,
          ),
        ],
      ),
      actions: OverflowBar(
        alignment: MainAxisAlignment.end,
        overflowAlignment: OverflowBarAlignment.end,
        spacing: AppMetrics.p8,
        children: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: Text(context.l10n.cancel),
          ),
          TextButton(
            onPressed: () =>
                Navigator.of(context).pop(const _CityTariffResult.inherit()),
            child: Text(context.l10n.shippingUseProvinceRate),
          ),
          ElevatedButton(onPressed: _save, child: Text(context.l10n.save)),
        ],
      ),
    );
  }
}

class _SheetMetric extends StatelessWidget {
  final IconData icon;
  final String label;

  const _SheetMetric({required this.icon, required this.label});

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          icon,
          size: AppIconSize.inlineGlyph,
          color: scheme.onSurfaceVariant,
        ),
        const SizedBox(width: 4),
        Text(
          label,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

class _InlineNotice extends StatelessWidget {
  final IconData icon;
  final String text;
  final Color color;

  const _InlineNotice({
    required this.icon,
    required this.text,
    required this.color,
  });

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(AppMetrics.p8),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(AppShape.r8),
        border: Border.all(color: color.withValues(alpha: 0.3)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: AppIconSize.inlineGlyph, color: color),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              text,
              style: context.typeRoles.labelMicro.copyWith(color: color),
            ),
          ),
        ],
      ),
    );
  }
}

/// Canonical contextual help: the existing Flutter [Tooltip] pattern, tapped
/// to reveal on mobile. No new tooltip component or overlay is introduced.
class _InfoTooltip extends StatelessWidget {
  final String message;

  const _InfoTooltip({required this.message});

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: message,
      triggerMode: TooltipTriggerMode.tap,
      child: Padding(
        padding: const EdgeInsets.all(AppMetrics.p4),
        child: Icon(
          Icons.info_outline,
          size: AppIconSize.inlineGlyph,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
          semanticLabel: context.l10n.informationLabel,
        ),
      ),
    );
  }
}

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/common/presentation/labels/koi_gender_label.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart'
    show masterVarietiesProvider;
import 'package:hishumi/features/search/search/domain/entities/search_filters.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/shared/widgets/wilayah_dropdown.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Commerce domain a filter sheet is editing. `null` domain = the legacy
/// Global Search sheet (price + single variety + location only).
enum SearchFilterDomain { forSale, auction }

/// Search filter bottom sheet (canonical, ONE implementation).
///
/// Two presentations of the SAME widget:
/// - Legacy/Global Search: price bounds, single variety, location.
/// - Commerce (`SearchFilterDomain` set): all owner-approved Stage 2 filters —
///   multi-select exact variety, size/age ranges, gender/breeder/bloodline
///   exact multi-select, certificate presence, location, plus the active
///   domain's `negotiation_enabled` / Buy Now / ending-window filters.
///
/// STAGED EDITOR: every edit is a LOCAL draft. Nothing reaches the active
/// filters until the canonical bottom CTA "Terapkan" is pressed. Dismissing
/// discards the draft whole. Reopening re-seeds the draft from the applied
/// filters.
///
/// The backend is the filter authority for every field. Nothing is filtered
/// locally.
class SearchFilterSheet extends ConsumerStatefulWidget {
  final int? initialMinPrice;
  final int? initialMaxPrice;
  final String? initialVariety;
  final String? initialProvinceId;
  final String? initialCityId;

  /// Commerce mode inputs. When [domain] is non-null the sheet renders the
  /// commerce sections and commits a full [SearchFilters] through
  /// [onApplyCommerce].
  final SearchFilterDomain? domain;
  final SearchFilters? initialFilters;

  final void Function({
    required int? minPrice,
    required int? maxPrice,
    required String? variety,
    String? provinceId,
    String? cityId,
  })?
  onApply;

  final void Function(SearchFilters filters)? onApplyCommerce;

  const SearchFilterSheet({
    super.key,
    this.initialMinPrice,
    this.initialMaxPrice,
    this.initialVariety,
    this.initialProvinceId,
    this.initialCityId,
    this.domain,
    this.initialFilters,
    this.onApply,
    this.onApplyCommerce,
  });

  /// Open the canonical Legacy/Global Search filter sheet.
  static Future<void> show({
    required BuildContext context,
    required int? minPrice,
    required int? maxPrice,
    required String? variety,
    String? provinceId,
    String? cityId,
    required void Function({
      required int? minPrice,
      required int? maxPrice,
      required String? variety,
      String? provinceId,
      String? cityId,
    })
    onApply,
  }) {
    final sheetKey = GlobalKey<SearchFilterSheetState>();
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.searchFilterTitle,
      showSaveButton: true,
      saveButtonText: context.l10n.searchFilterApply,
      onSave: () => sheetKey.currentState?.tryApply(),
      content: SearchFilterSheet(
        key: sheetKey,
        initialMinPrice: minPrice,
        initialMaxPrice: maxPrice,
        initialVariety: variety,
        initialProvinceId: provinceId,
        initialCityId: cityId,
        onApply: onApply,
      ),
    );
  }

  /// Open the Commerce filter sheet for the ACTIVE marketplace domain. The
  /// caller receives the full filtered set and applies it to that domain only.
  static Future<void> showCommerce({
    required BuildContext context,
    required SearchFilterDomain domain,
    required SearchFilters initialFilters,
    required void Function(SearchFilters filters) onApply,
  }) {
    final sheetKey = GlobalKey<SearchFilterSheetState>();
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.searchFilterTitle,
      showSaveButton: true,
      saveButtonText: context.l10n.searchFilterApply,
      onSave: () => sheetKey.currentState?.tryApply(),
      content: SearchFilterSheet(
        key: sheetKey,
        domain: domain,
        initialFilters: initialFilters,
        initialMinPrice: initialFilters.minPrice,
        initialMaxPrice: initialFilters.maxPrice,
        initialVariety: initialFilters.variety,
        initialProvinceId: initialFilters.provinceId,
        initialCityId: initialFilters.cityId,
        onApplyCommerce: onApply,
      ),
    );
  }

  @override
  ConsumerState<SearchFilterSheet> createState() => SearchFilterSheetState();
}

class SearchFilterSheetState extends ConsumerState<SearchFilterSheet> {
  late final TextEditingController _minController;
  late final TextEditingController _maxController;

  /// Stage 2 range editors (commerce only).
  late final TextEditingController _minSizeController;
  late final TextEditingController _maxSizeController;
  late final TextEditingController _minAgeController;
  late final TextEditingController _maxAgeController;

  /// Staged variety drafts — never the active filter until [tryApply].
  late String? _draftVariety;
  late List<String> _draftVarieties;
  late List<String> _draftGenders;
  late List<String> _draftBreeders;
  late List<String> _draftBloodlines;
  bool _draftHasCertificates = false;
  bool _draftNegotiation = false;
  bool _draftHasBuyNow = false;
  int? _draftEndingHours;

  String? _errorText;
  String? _sizeErrorText;
  String? _ageErrorText;

  /// Staged location drafts — never the active filter until [tryApply].
  Province? _draftProvince;
  City? _draftCity;

  /// Dropdown sentinel for the empty option ("Semua" = no variety filter).
  static const String _allVarieties = '';

  bool get _isCommerce => widget.domain != null;

  @override
  void initState() {
    super.initState();
    final filters = widget.initialFilters;
    _minController = TextEditingController(
      text: widget.initialMinPrice?.toString() ?? '',
    );
    _maxController = TextEditingController(
      text: widget.initialMaxPrice?.toString() ?? '',
    );
    _minSizeController = TextEditingController(
      text: filters?.minSizeCm?.toString() ?? '',
    );
    _maxSizeController = TextEditingController(
      text: filters?.maxSizeCm?.toString() ?? '',
    );
    _minAgeController = TextEditingController(
      text: filters?.minAgeMonths?.toString() ?? '',
    );
    _maxAgeController = TextEditingController(
      text: filters?.maxAgeMonths?.toString() ?? '',
    );
    _draftVariety = widget.initialVariety;
    _draftVarieties = List<String>.of(filters?.varieties ?? const []);
    _draftGenders = List<String>.of(filters?.genders ?? const []);
    _draftBreeders = List<String>.of(filters?.breeders ?? const []);
    _draftBloodlines = List<String>.of(filters?.bloodlines ?? const []);
    _draftHasCertificates = filters?.hasCertificates ?? false;
    _draftNegotiation = filters?.negotiationEnabled ?? false;
    _draftHasBuyNow = filters?.hasBuyNow ?? false;
    _draftEndingHours = filters?.endingWithinHours;

    if (_isCommerce && widget.initialProvinceId != null) {
      _seedLocationFromMaster();
    }
  }

  /// Resolve applied province/city IDs back to master objects so a reopened
  /// sheet shows the current selection (never a blank location).
  Future<void> _seedLocationFromMaster() async {
    final provinceId = widget.initialProvinceId;
    if (provinceId == null) return;
    try {
      final provinces = await ref.read(provincesProvider.future);
      Province? province;
      for (final p in provinces) {
        if (p.id == provinceId) {
          province = p;
          break;
        }
      }
      if (!mounted) return;
      if (province == null) return;
      setState(() => _draftProvince = province);

      final cityId = widget.initialCityId;
      if (cityId == null) return;
      final cities = await ref.read(citiesProvider(provinceId).future);
      City? city;
      for (final c in cities) {
        if (c.id == cityId) {
          city = c;
          break;
        }
      }
      if (!mounted || city == null) return;
      setState(() => _draftCity = city);
    } catch (_) {
      // Master unavailable: the selection stays unresolved rather than
      // fabricated. Applying any new province still works.
    }
  }

  @override
  void dispose() {
    _minController.dispose();
    _maxController.dispose();
    _minSizeController.dispose();
    _maxSizeController.dispose();
    _minAgeController.dispose();
    _maxAgeController.dispose();
    super.dispose();
  }

  /// Validate the staged draft and — only when valid — commit it and close.
  void tryApply() {
    final l10n = context.l10n;
    setState(() {
      _errorText = null;
      _sizeErrorText = null;
      _ageErrorText = null;
    });

    int? minPrice;
    int? maxPrice;
    try {
      minPrice = SearchFilters.parsePriceBound(_minController.text);
      maxPrice = SearchFilters.parsePriceBound(_maxController.text);
    } on FormatException {
      setState(() => _errorText = l10n.searchFilterPriceInvalid);
      return;
    }
    if (SearchFilters.isInvalidPriceRange(minPrice, maxPrice)) {
      setState(() => _errorText = l10n.searchFilterPriceRangeInvalid);
      return;
    }

    int? minSize;
    int? maxSize;
    int? minAge;
    int? maxAge;
    if (_isCommerce) {
      try {
        minSize = SearchFilters.parsePriceBound(_minSizeController.text);
        maxSize = SearchFilters.parsePriceBound(_maxSizeController.text);
      } on FormatException {
        setState(() => _sizeErrorText = l10n.searchFilterValueInvalid);
        return;
      }
      if (SearchFilters.isInvalidPriceRange(minSize, maxSize)) {
        setState(() => _sizeErrorText = l10n.searchFilterRangeInvalid);
        return;
      }
      try {
        minAge = SearchFilters.parsePriceBound(_minAgeController.text);
        maxAge = SearchFilters.parsePriceBound(_maxAgeController.text);
      } on FormatException {
        setState(() => _ageErrorText = l10n.searchFilterValueInvalid);
        return;
      }
      if (SearchFilters.isInvalidPriceRange(minAge, maxAge)) {
        setState(() => _ageErrorText = l10n.searchFilterRangeInvalid);
        return;
      }
    }

    if (_isCommerce) {
      final provinceId = _draftProvince?.id;
      final cityId = _draftCity?.id;
      final base = widget.initialFilters ?? SearchFilters.empty;
      final filters = base
          .withPriceBounds(minPrice: minPrice, maxPrice: maxPrice)
          .withVarieties(_draftVarieties)
          .withSize(minSizeCm: minSize, maxSizeCm: maxSize)
          .withAge(minAgeMonths: minAge, maxAgeMonths: maxAge)
          .withGenders(_draftGenders)
          .withBreeders(_draftBreeders)
          .withBloodlines(_draftBloodlines)
          .withCertificates(
            _draftHasCertificates ? true : null,
          )
          .withLocation(
            provinceId: (provinceId?.trim().isNotEmpty ?? false)
                ? provinceId!.trim()
                : null,
            cityId: (cityId?.trim().isNotEmpty ?? false) ? cityId!.trim() : null,
          );
      final domain = widget.domain!;
      final domainFilters = domain == SearchFilterDomain.forSale
          ? filters.withNegotiation(
              _draftNegotiation ? true : null,
            )
          : filters
                .withBuyNow(_draftHasBuyNow ? true : null)
                .withEndingWithin(_draftEndingHours);
      widget.onApplyCommerce?.call(domainFilters);
    } else {
      widget.onApply?.call(
        minPrice: minPrice,
        maxPrice: maxPrice,
        variety: _draftVariety,
        provinceId: _draftProvince?.id,
        cityId: _draftCity?.id,
      );
    }
    Navigator.of(context).pop();
  }

  void _resetDrafts() {
    setState(() {
      _minController.clear();
      _maxController.clear();
      _minSizeController.clear();
      _maxSizeController.clear();
      _minAgeController.clear();
      _maxAgeController.clear();
      _draftVariety = null;
      _draftVarieties = [];
      _draftGenders = [];
      _draftBreeders = [];
      _draftBloodlines = [];
      _draftHasCertificates = false;
      _draftNegotiation = false;
      _draftHasBuyNow = false;
      _draftEndingHours = null;
      _draftProvince = null;
      _draftCity = null;
      _errorText = null;
      _sizeErrorText = null;
      _ageErrorText = null;
    });
  }

  void _selectVariety(String? displayName) {
    setState(() {
      _draftVariety = displayName;
    });
  }

  void _selectProvince(Province? province) {
    setState(() {
      _draftProvince = province;
      _draftCity = null;
    });
  }

  void _selectCity(City? city) {
    setState(() {
      _draftCity = city;
    });
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _PriceSection(
          minController: _minController,
          maxController: _maxController,
          errorText: _errorText,
        ),
        if (_isCommerce) ...[
          const SizedBox(height: AppMetrics.p24),
          _MultiVarietySection(
            selected: _draftVarieties,
            onChanged: (next) => setState(() => _draftVarieties = next),
          ),
          const SizedBox(height: AppMetrics.p24),
          _RangeSection(
            title: context.l10n.searchFilterSize,
            minKey: const ValueKey('sizeFilterMin'),
            maxKey: const ValueKey('sizeFilterMax'),
            minController: _minSizeController,
            maxController: _maxSizeController,
            minLabel: context.l10n.searchFilterMinSizeLabel,
            maxLabel: context.l10n.searchFilterMaxSizeLabel,
            errorText: _sizeErrorText,
          ),
          const SizedBox(height: AppMetrics.p24),
          _RangeSection(
            title: context.l10n.searchFilterAge,
            minKey: const ValueKey('ageFilterMin'),
            maxKey: const ValueKey('ageFilterMax'),
            minController: _minAgeController,
            maxController: _maxAgeController,
            minLabel: context.l10n.searchFilterMinAgeLabel,
            maxLabel: context.l10n.searchFilterMaxAgeLabel,
            errorText: _ageErrorText,
          ),
          const SizedBox(height: AppMetrics.p24),
          _GenderSection(
            selected: _draftGenders,
            onChanged: (next) => setState(() => _draftGenders = next),
          ),
          const SizedBox(height: AppMetrics.p24),
          _ExactMultiValueSection(
            title: context.l10n.searchFilterBreeder,
            hint: context.l10n.searchFilterExactValueHint,
            inputKey: const ValueKey('breederFilterInput'),
            addKey: const ValueKey('breederFilterAdd'),
            values: _draftBreeders,
            onChanged: (next) => setState(() => _draftBreeders = next),
          ),
          const SizedBox(height: AppMetrics.p24),
          _ExactMultiValueSection(
            title: context.l10n.searchFilterBloodline,
            hint: context.l10n.searchFilterExactValueHint,
            inputKey: const ValueKey('bloodlineFilterInput'),
            addKey: const ValueKey('bloodlineFilterAdd'),
            values: _draftBloodlines,
            onChanged: (next) => setState(() => _draftBloodlines = next),
          ),
          const SizedBox(height: AppMetrics.p24),
          _ToggleChip(
            key: const ValueKey('certificateFilterChip'),
            label: context.l10n.searchFilterHasCertificates,
            selected: _draftHasCertificates,
            onChanged: (v) => setState(() => _draftHasCertificates = v),
          ),
        ],
        const SizedBox(height: AppMetrics.p24),
        if (!_isCommerce)
          _VarietyDropdown(
            selected: _draftVariety,
            allValue: _allVarieties,
            onSelected: _selectVariety,
          ),
        if (!_isCommerce) const SizedBox(height: AppMetrics.p24),
        _LocationSection(
          selectedProvince: _draftProvince,
          selectedCity: _draftCity,
          onProvinceChanged: _selectProvince,
          onCityChanged: _selectCity,
        ),
        if (_isCommerce) ...[
          const SizedBox(height: AppMetrics.p24),
          if (widget.domain == SearchFilterDomain.forSale)
            _ToggleChip(
              key: const ValueKey('negotiationFilterChip'),
              label: context.l10n.searchFilterNegotiable,
              selected: _draftNegotiation,
              onChanged: (v) => setState(() => _draftNegotiation = v),
            ),
          if (widget.domain == SearchFilterDomain.auction) ...[
            _ToggleChip(
              key: const ValueKey('buyNowFilterChip'),
              label: context.l10n.searchFilterHasBuyNow,
              selected: _draftHasBuyNow,
              onChanged: (v) => setState(() => _draftHasBuyNow = v),
            ),
            const SizedBox(height: AppMetrics.p24),
            _EndingWindowSection(
              selectedHours: _draftEndingHours,
              onChanged: (hours) => setState(() => _draftEndingHours = hours),
            ),
          ],
          const SizedBox(height: AppMetrics.p16),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
              key: const ValueKey('filterResetButton'),
              onPressed: _resetDrafts,
              icon: const Icon(Icons.restart_alt, size: AppIconSize.action),
              label: Text(context.l10n.searchFilterReset),
            ),
          ),
        ],
      ],
    );
  }
}

/// Inclusive price bounds for commerce search.
class _PriceSection extends StatelessWidget {
  final TextEditingController minController;
  final TextEditingController maxController;
  final String? errorText;

  const _PriceSection({
    required this.minController,
    required this.maxController,
    required this.errorText,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      container: true,
      label: context.l10n.searchFilterPrice,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: AppTextField(
                  key: const ValueKey('priceFilterMin'),
                  controller: minController,
                  keyboardType: TextInputType.number,
                  labelText: context.l10n.searchFilterMinPriceLabel,
                  hintText: '0',
                  prefixText: CurrencyUtils.prefix,
                ),
              ),
              const SizedBox(width: AppMetrics.p8),
              Expanded(
                child: AppTextField(
                  key: const ValueKey('priceFilterMax'),
                  controller: maxController,
                  keyboardType: TextInputType.number,
                  labelText: context.l10n.searchFilterMaxPriceLabel,
                  hintText: '0',
                  prefixText: CurrencyUtils.prefix,
                ),
              ),
            ],
          ),
          if (errorText != null)
            Padding(
              padding: const EdgeInsets.only(top: AppMetrics.p4),
              child: Text(
                errorText!,
                key: const ValueKey('priceFilterError'),
                style: Theme.of(
                  context,
                ).textTheme.bodySmall?.copyWith(color: scheme.error),
              ),
            ),
        ],
      ),
    );
  }
}

/// Two numeric inputs for an inclusive range.
class _RangeSection extends StatelessWidget {
  final String title;
  final Key minKey;
  final Key maxKey;
  final TextEditingController minController;
  final TextEditingController maxController;
  final String minLabel;
  final String maxLabel;
  final String? errorText;

  const _RangeSection({
    required this.title,
    required this.minKey,
    required this.maxKey,
    required this.minController,
    required this.maxController,
    required this.minLabel,
    required this.maxLabel,
    this.errorText,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      container: true,
      label: title,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(title, style: Theme.of(context).textTheme.titleSmall),
          const SizedBox(height: AppMetrics.p8),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: AppTextField(
                  key: minKey,
                  controller: minController,
                  keyboardType: TextInputType.number,
                  labelText: minLabel,
                  hintText: '0',
                ),
              ),
              const SizedBox(width: AppMetrics.p8),
              Expanded(
                child: AppTextField(
                  key: maxKey,
                  controller: maxController,
                  keyboardType: TextInputType.number,
                  labelText: maxLabel,
                  hintText: '0',
                ),
              ),
            ],
          ),
          if (errorText != null)
            Padding(
              padding: const EdgeInsets.only(top: AppMetrics.p4),
              child: Text(
                errorText!,
                style: Theme.of(
                  context,
                ).textTheme.bodySmall?.copyWith(color: scheme.error),
              ),
            ),
        ],
      ),
    );
  }
}

/// Multi-select exact variety picker from the canonical master.
class _MultiVarietySection extends ConsumerWidget {
  final List<String> selected;
  final ValueChanged<List<String>> onChanged;

  const _MultiVarietySection({
    required this.selected,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      container: true,
      label: context.l10n.searchFilterVariety,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.searchFilterVariety,
            style: Theme.of(context).textTheme.titleSmall,
          ),
          const SizedBox(height: AppMetrics.p8),
          ref
              .watch(masterVarietiesProvider)
              .when(
                loading: () => const Padding(
                  padding: EdgeInsets.symmetric(vertical: AppMetrics.p4),
                  child: LinearProgressIndicator(minHeight: 2),
                ),
                error: (error, _) => Text(
                  context.l10n.searchFilterVarietyLoadFailed,
                  style: Theme.of(
                    context,
                  ).textTheme.bodySmall?.copyWith(color: scheme.error),
                ),
                data: (varieties) {
                  final selectedSet = selected.toSet();
                  return Wrap(
                    spacing: AppMetrics.p8,
                    runSpacing: AppMetrics.p8,
                    children: [
                      for (final v in varieties)
                        FilterChip(
                          key: ValueKey('varietyFilterChip-${v.displayName}'),
                          label: Text(v.displayName),
                          selected: selectedSet.contains(v.displayName),
                          onSelected: (isSelected) {
                            final next = <String>{...selectedSet};
                            if (isSelected) {
                              next.add(v.displayName);
                            } else {
                              next.remove(v.displayName);
                            }
                            onChanged(next.toList(growable: false));
                          },
                        ),
                    ],
                  );
                },
              ),
        ],
      ),
    );
  }
}

/// Canonical gender multi-select (male/female/unknown).
class _GenderSection extends StatelessWidget {
  final List<String> selected;
  final ValueChanged<List<String>> onChanged;

  const _GenderSection({required this.selected, required this.onChanged});

  @override
  Widget build(BuildContext context) {
    final selectedSet = selected.toSet();
    return Semantics(
      container: true,
      label: context.l10n.searchFilterGender,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            context.l10n.searchFilterGender,
            style: Theme.of(context).textTheme.titleSmall,
          ),
          const SizedBox(height: AppMetrics.p8),
          Wrap(
            spacing: AppMetrics.p8,
            runSpacing: AppMetrics.p8,
            children: [
              for (final gender in KoiGender.values)
                FilterChip(
                  key: ValueKey('genderFilterChip-${gender.name}'),
                  label: Text(koiGenderLabel(context.l10n, gender)),
                  selected: selectedSet.contains(gender.name),
                  onSelected: (isSelected) {
                    final next = <String>{...selectedSet};
                    if (isSelected) {
                      next.add(gender.name);
                    } else {
                      next.remove(gender.name);
                    }
                    onChanged(next.toList(growable: false));
                  },
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// Exact multi-value free-entry field (breeder/bloodline — canonical data has
/// no master catalogue, so no values are invented; the seller-entered exact
/// string is added as a chip).
class _ExactMultiValueSection extends StatefulWidget {
  final String title;
  final String hint;
  final Key inputKey;
  final Key addKey;
  final List<String> values;
  final ValueChanged<List<String>> onChanged;

  const _ExactMultiValueSection({
    required this.title,
    required this.hint,
    required this.inputKey,
    required this.addKey,
    required this.values,
    required this.onChanged,
  });

  @override
  State<_ExactMultiValueSection> createState() =>
      _ExactMultiValueSectionState();
}

class _ExactMultiValueSectionState extends State<_ExactMultiValueSection> {
  late final TextEditingController _controller;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _add() {
    final value = _controller.text.trim();
    if (value.isEmpty || widget.values.contains(value)) return;
    widget.onChanged([...widget.values, value]);
    _controller.clear();
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(widget.title, style: Theme.of(context).textTheme.titleSmall),
        const SizedBox(height: AppMetrics.p8),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: AppTextField(
                key: widget.inputKey,
                controller: _controller,
                labelText: widget.title,
                hintText: widget.hint,
              ),
            ),
            const SizedBox(width: AppMetrics.p8),
            IconButton(
              key: widget.addKey,
              onPressed: _add,
              icon: const Icon(Icons.add),
              tooltip: context.l10n.searchFilterAddValue,
            ),
          ],
        ),
        if (widget.values.isNotEmpty) ...[
          const SizedBox(height: AppMetrics.p8),
          Wrap(
            spacing: AppMetrics.p8,
            runSpacing: AppMetrics.p8,
            children: [
              for (final value in widget.values)
                InputChip(
                  key: ValueKey('${widget.title}-value-$value'),
                  label: Text(value),
                  onDeleted: () {
                    widget.onChanged(
                      widget.values.where((v) => v != value).toList(
                        growable: false,
                      ),
                    );
                  },
                ),
            ],
          ),
        ],
      ],
    );
  }
}

/// Single on/off canonical filter chip.
class _ToggleChip extends StatelessWidget {
  final String label;
  final bool selected;
  final ValueChanged<bool> onChanged;

  const _ToggleChip({
    super.key,
    required this.label,
    required this.selected,
    required this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: FilterChip(
        label: Text(label),
        selected: selected,
        onSelected: onChanged,
      ),
    );
  }
}

/// Owner-approved auction ending windows: 24h / 3d / 7d. Selecting the active
/// window clears it (no window = all eligible auctions).
class _EndingWindowSection extends StatelessWidget {
  final int? selectedHours;
  final ValueChanged<int?> onChanged;

  const _EndingWindowSection({
    required this.selectedHours,
    required this.onChanged,
  });

  static const Map<int, String Function(AppLocalizations)> _labels = {
    24: _ending24h,
    72: _ending3d,
    168: _ending7d,
  };

  static String _ending24h(AppLocalizations l10n) => l10n.searchFilterEnding24h;
  static String _ending3d(AppLocalizations l10n) => l10n.searchFilterEnding3d;
  static String _ending7d(AppLocalizations l10n) => l10n.searchFilterEnding7d;

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return Semantics(
      container: true,
      label: l10n.searchFilterEndingWindow,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l10n.searchFilterEndingWindow,
            style: Theme.of(context).textTheme.titleSmall,
          ),
          const SizedBox(height: AppMetrics.p8),
          Wrap(
            spacing: AppMetrics.p8,
            runSpacing: AppMetrics.p8,
            children: [
              for (final entry in _labels.entries)
                ChoiceChip(
                  key: ValueKey('endingFilterChip-${entry.key}'),
                  label: Text(entry.value(l10n)),
                  selected: selectedHours == entry.key,
                  onSelected: (isSelected) =>
                      onChanged(isSelected ? entry.key : null),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

/// Variety master picker (legacy single-select, Global Search sheet).
class _VarietyDropdown extends StatelessWidget {
  final String? selected;
  final String allValue;
  final ValueChanged<String?> onSelected;

  const _VarietyDropdown({
    required this.selected,
    required this.allValue,
    required this.onSelected,
  });

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      container: true,
      label: context.l10n.searchFilterVariety,
      child: Consumer(
        builder: (context, ref, _) {
          return ref
              .watch(masterVarietiesProvider)
              .when(
                loading: () => const Padding(
                  padding: EdgeInsets.symmetric(vertical: AppMetrics.p4),
                  child: LinearProgressIndicator(minHeight: 2),
                ),
                error: (error, _) => Padding(
                  padding: const EdgeInsets.only(top: AppMetrics.p4),
                  child: Text(
                    context.l10n.searchFilterVarietyLoadFailed,
                    style: Theme.of(
                      context,
                    ).textTheme.bodySmall?.copyWith(color: scheme.error),
                  ),
                ),
                data: (varieties) => AppDropdownField<String>(
                  key: const ValueKey('varietyFilterDropdown'),
                  value: selected ?? allValue,
                  labelText: context.l10n.searchFilterVarietyLabel,
                  hintText: context.l10n.commonAll,
                  items: [
                    DropdownMenuItem<String>(
                      value: allValue,
                      child: Text(context.l10n.commonAll),
                    ),
                    for (final v in varieties)
                      DropdownMenuItem<String>(
                        value: v.displayName,
                        child: Text(v.displayName),
                      ),
                  ],
                  onChanged: onSelected,
                ),
              );
        },
      ),
    );
  }
}

/// Location picker: province → city cascading dropdown using the canonical
/// Geography Master.
class _LocationSection extends ConsumerWidget {
  final Province? selectedProvince;
  final City? selectedCity;
  final ValueChanged<Province?> onProvinceChanged;
  final ValueChanged<City?> onCityChanged;

  const _LocationSection({
    required this.selectedProvince,
    required this.selectedCity,
    required this.onProvinceChanged,
    required this.onCityChanged,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Semantics(
      container: true,
      label: context.l10n.searchFilterLocation,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ProvinceDropdown(
            key: const ValueKey('locationProvinceDropdown'),
            selectedProvince: selectedProvince,
            onChanged: onProvinceChanged,
            labelText: context.l10n.searchFilterProvinceLabel,
            hintText: context.l10n.commonAll,
            emptyLabel: context.l10n.commonAll,
          ),
          if (selectedProvince != null) ...[
            const SizedBox(height: AppMetrics.p12),
            CityDropdown(
              key: const ValueKey('locationCityDropdown'),
              selectedCity: selectedCity,
              selectedProvince: selectedProvince,
              onChanged: onCityChanged,
              labelText: context.l10n.searchFilterCityLabel,
              hintText: context.l10n.commonAll,
              emptyLabel: context.l10n.commonAll,
            ),
          ],
        ],
      ),
    );
  }
}

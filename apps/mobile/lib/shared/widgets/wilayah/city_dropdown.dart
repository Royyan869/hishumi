/// City Dropdown Widget
///
/// Dropdown untuk memilih kota/kabupaten berdasarkan provinsi
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/wilayah/dropdown_state_builders.dart';
import 'package:hishumi/shared/widgets/wilayah/wilayah_field_frame.dart';

class CityDropdown extends ConsumerWidget {
  final City? selectedCity;
  final Province? selectedProvince;
  final ValueChanged<City?> onChanged;
  final String? labelText;
  final bool isRequired;
  final String? hintText;
  final IconData? prefixIcon;
  final String? Function(City?)? validator;

  /// When set, an explicit "no city" choice is prepended. Used by filters
  /// where an empty selection means "all cities".
  final String? emptyLabel;

  const CityDropdown({
    super.key,
    required this.selectedCity,
    required this.selectedProvince,
    required this.onChanged,
    this.labelText,
    this.isRequired = false,
    this.hintText,
    this.prefixIcon,
    this.validator,
    this.emptyLabel,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final citiesAsync = ref.watch(citiesProvider(selectedProvince?.id));

    return WilayahFieldFrame(
      labelText: labelText,
      isRequired: isRequired,
      child: selectedProvince == null
          ? DropdownStateBuilders.buildDisabled(
              context: context,
              text: context.l10n.wilayahSelectProvinceFirst,
              prefixIcon: prefixIcon,
            )
          : citiesAsync.when(
              data: (cities) => cities.isEmpty
                  ? DropdownStateBuilders.buildEmpty(
                      context: context,
                      text: context.l10n.wilayahNoCity,
                      prefixIcon: prefixIcon,
                    )
                  : _buildDropdown(context, cities),
              loading: () => DropdownStateBuilders.buildLoading(
                context: context,
                text: context.l10n.wilayahLoadingCity,
                prefixIcon: prefixIcon,
              ),
              error: (error, stack) => DropdownStateBuilders.buildError(
                context: context,
                text: context.l10n.wilayahLoadCityFailed,
                prefixIcon: prefixIcon,
              ),
            ),
    );
  }

  Widget _buildDropdown(BuildContext context, List<City> cities) {
    return AppDropdownField<City>(
      value: selectedCity,
      onChanged: onChanged,
      validator: validator,
      hintText: hintText ?? context.l10n.wilayahSelectCity,
      prefixIcon: prefixIcon,
      selectedItemBuilder: (context) {
        return [
          if (emptyLabel != null) Text(emptyLabel!),
          ...cities.map(
            (city) =>
                Text(city.name, overflow: TextOverflow.ellipsis, maxLines: 1),
          ),
        ];
      },
      items: [
        if (emptyLabel != null)
          DropdownMenuItem<City>(value: null, child: Text(emptyLabel!)),
        ...cities.map(
          (city) => DropdownMenuItem<City>(
            value: city,
            child: Text(
              city.name,
              overflow: TextOverflow.ellipsis,
              maxLines: 1,
            ),
          ),
        ),
      ],
    );
  }
}

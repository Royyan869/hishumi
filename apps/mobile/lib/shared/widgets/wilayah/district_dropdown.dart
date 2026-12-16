/// District Dropdown Widget
///
/// Dropdown untuk memilih kecamatan berdasarkan kota
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/wilayah/dropdown_state_builders.dart';
import 'package:hishumi/shared/widgets/wilayah/wilayah_field_frame.dart';

class DistrictDropdown extends ConsumerWidget {
  final District? selectedDistrict;
  final City? selectedCity;
  final ValueChanged<District?> onChanged;
  final String? labelText;
  final bool isRequired;
  final String? hintText;
  final IconData? prefixIcon;
  final String? Function(District?)? validator;

  const DistrictDropdown({
    super.key,
    required this.selectedDistrict,
    required this.selectedCity,
    required this.onChanged,
    this.labelText,
    this.isRequired = false,
    this.hintText,
    this.prefixIcon,
    this.validator,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final districtsAsync = ref.watch(districtsProvider(selectedCity?.id));

    return WilayahFieldFrame(
      labelText: labelText,
      isRequired: isRequired,
      child: selectedCity == null
          ? DropdownStateBuilders.buildDisabled(
              context: context,
              text: context.l10n.wilayahSelectCityFirst,
              prefixIcon: prefixIcon,
            )
          : districtsAsync.when(
              data: (districts) => districts.isEmpty
                  ? DropdownStateBuilders.buildEmpty(
                      context: context,
                      text: context.l10n.wilayahNoDistrict,
                      prefixIcon: prefixIcon,
                    )
                  : _buildDropdown(context, districts),
              loading: () => DropdownStateBuilders.buildLoading(
                context: context,
                text: context.l10n.wilayahLoadingDistrict,
                prefixIcon: prefixIcon,
              ),
              error: (error, stack) => DropdownStateBuilders.buildError(
                context: context,
                text: context.l10n.wilayahLoadDistrictFailed,
                prefixIcon: prefixIcon,
              ),
            ),
    );
  }

  Widget _buildDropdown(BuildContext context, List<District> districts) {
    return AppDropdownField<District>(
      value: selectedDistrict,
      onChanged: onChanged,
      validator: validator,
      hintText: hintText ?? context.l10n.wilayahSelectDistrict,
      prefixIcon: prefixIcon,
      selectedItemBuilder: (context) {
        return districts
            .map(
              (district) => Text(
                district.name,
                overflow: TextOverflow.ellipsis,
                maxLines: 1,
              ),
            )
            .toList();
      },
      items: districts.map<DropdownMenuItem<District>>((district) {
        return DropdownMenuItem<District>(
          value: district,
          child: Text(
            district.name,
            overflow: TextOverflow.ellipsis,
            maxLines: 1,
          ),
        );
      }).toList(),
    );
  }
}

/// Province Dropdown Widget
///
/// Dropdown untuk memilih provinsi
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/wilayah/dropdown_state_builders.dart';
import 'package:hishumi/shared/widgets/wilayah/wilayah_field_frame.dart';

class ProvinceDropdown extends ConsumerWidget {
  final Province? selectedProvince;
  final ValueChanged<Province?> onChanged;
  final String? labelText;
  final bool isRequired;
  final String? hintText;
  final IconData? prefixIcon;
  final String? Function(Province?)? validator;

  /// When set, an explicit "no province" choice is prepended. Used by filters
  /// where an empty selection means "all provinces".
  final String? emptyLabel;

  const ProvinceDropdown({
    super.key,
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
    final provincesAsync = ref.watch(provincesProvider);

    return WilayahFieldFrame(
      labelText: labelText,
      isRequired: isRequired,
      child: provincesAsync.when(
        data: (provinces) => _buildDropdown(context, provinces),
        loading: () => DropdownStateBuilders.buildLoading(
          context: context,
          text: context.l10n.wilayahLoadingProvince,
          prefixIcon: prefixIcon,
        ),
        error: (error, stack) => DropdownStateBuilders.buildError(
          context: context,
          text: context.l10n.wilayahLoadProvinceFailed,
          prefixIcon: prefixIcon,
        ),
      ),
    );
  }

  Widget _buildDropdown(BuildContext context, List<Province> provinces) {
    return AppDropdownField<Province>(
      value: selectedProvince,
      onChanged: onChanged,
      validator: validator,
      hintText: hintText ?? context.l10n.wilayahSelectProvince,
      prefixIcon: prefixIcon,
      selectedItemBuilder: (context) {
        return [
          if (emptyLabel != null) Text(emptyLabel!),
          ...provinces.map(
            (province) => Text(
              province.name,
              overflow: TextOverflow.ellipsis,
              maxLines: 1,
            ),
          ),
        ];
      },
      items: [
        if (emptyLabel != null)
          DropdownMenuItem<Province>(value: null, child: Text(emptyLabel!)),
        ...provinces.map(
          (province) => DropdownMenuItem<Province>(
            value: province,
            child: Text(
              province.name,
              overflow: TextOverflow.ellipsis,
              maxLines: 1,
            ),
          ),
        ),
      ],
    );
  }
}

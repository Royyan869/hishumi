import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';
import 'package:hishumi/shared/providers/wilayah_provider_simple.dart';
import 'package:hishumi/shared/widgets/app_dropdown_field.dart';
import 'package:hishumi/shared/widgets/wilayah/dropdown_state_builders.dart';
import 'package:hishumi/shared/widgets/wilayah/wilayah_field_frame.dart';

class VillageDropdown extends ConsumerWidget {
  final Village? selectedVillage;
  final District? selectedDistrict;
  final ValueChanged<Village?> onChanged;
  final String? labelText;
  final bool isRequired;
  final String? hintText;
  final IconData? prefixIcon;
  final String? Function(Village?)? validator;

  const VillageDropdown({
    super.key,
    required this.selectedVillage,
    required this.selectedDistrict,
    required this.onChanged,
    this.labelText,
    this.isRequired = false,
    this.hintText,
    this.prefixIcon,
    this.validator,
  });

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final villagesAsync = ref.watch(villagesProvider(selectedDistrict?.id));

    return WilayahFieldFrame(
      labelText: labelText,
      isRequired: isRequired,
      child: selectedDistrict == null
          ? DropdownStateBuilders.buildDisabled(
              context: context,
              text: context.l10n.wilayahSelectDistrictFirst,
              prefixIcon: prefixIcon,
            )
          : villagesAsync.when(
              data: (villages) => villages.isEmpty
                  ? DropdownStateBuilders.buildEmpty(
                      context: context,
                      text: context.l10n.wilayahNoVillage,
                      prefixIcon: prefixIcon,
                    )
                  : _buildDropdown(context, villages),
              loading: () => DropdownStateBuilders.buildLoading(
                context: context,
                text: context.l10n.wilayahLoadingVillage,
                prefixIcon: prefixIcon,
              ),
              error: (error, stack) => DropdownStateBuilders.buildError(
                context: context,
                text: context.l10n.wilayahLoadVillageFailed,
                prefixIcon: prefixIcon,
              ),
            ),
    );
  }

  Widget _buildDropdown(BuildContext context, List<Village> villages) {
    return AppDropdownField<Village>(
      value: selectedVillage,
      onChanged: onChanged,
      validator: validator,
      hintText: hintText ?? context.l10n.wilayahSelectVillage,
      prefixIcon: prefixIcon,
      selectedItemBuilder: (context) {
        return villages
            .map(
              (village) => Text(
                village.name,
                overflow: TextOverflow.ellipsis,
                maxLines: 1,
              ),
            )
            .toList();
      },
      items: villages.map((village) {
        return DropdownMenuItem<Village>(
          value: village,
          child: Text(
            village.name,
            overflow: TextOverflow.ellipsis,
            maxLines: 1,
          ),
        );
      }).toList(),
    );
  }
}

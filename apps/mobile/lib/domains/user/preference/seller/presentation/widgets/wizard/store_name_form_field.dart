import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/shared.dart';

/// SINGLE AUTHORITY (client-side) for the seller store/farm name input.
///
/// Canonical copy and validation for the seller identity name live here and
/// are shared by BOTH writers of `seller_profiles.store_name`:
/// - Seller registration wizard (`SellerWizardStep2Widget`)
/// - Edit profile (`EditProfileFarmSection` / `EditProfileStoreSection`)
///
/// Backend remains the sole write authority via
/// POST /seller/onboarding and PATCH /seller/profile; this widget only keeps
/// the input contract (label, hint, non-empty validation) consistent.
class StoreNameFormField extends StatelessWidget {
  final TextEditingController controller;
  final ValueChanged<String>? onChanged;

  const StoreNameFormField({
    super.key,
    required this.controller,
    this.onChanged,
  });

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    return AppTextField(
      controller: controller,
      labelText: l10n.storeNameLabel,
      isRequired: true,
      hintText: l10n.storeNameHint,
      prefixIcon: Icons.store_outlined,
      textCapitalization: TextCapitalization.sentences,
      validator: (value) {
        if (value == null || value.trim().isEmpty) {
          return l10n.storeNameRequired;
        }
        return null;
      },
      onChanged: onChanged,
    );
  }
}

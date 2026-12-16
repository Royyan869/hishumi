import 'package:flutter/material.dart';
import 'package:hishumi/domains/user/profile/presentation/utils/address_labels.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/config/google_config.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/shared/entities/post_location.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/notifiers/address_notifier.dart';
import 'package:hishumi/generated/app_localizations.dart';

/// Address Form Bottom Sheet - Modal for adding/editing a location.
///
/// LOCATION ONLY (contact purge): this form collects geography plus delivery
/// notes. It carries NO recipient name and NO phone — contact authority is
/// user_profiles.username / users.phone_number; per-order recipient data
/// lives on the order snapshot.
///
/// This is the ONE address form in the app (Settings list, checkout CTA and
/// the seller wizard all open it).
class AddressFormDialog extends ConsumerStatefulWidget {
  final AddressEntity? addressToEdit;

  /// Save-in-flight flag shared with the base header's close action: the base
  /// owns the header, so the body publishes its submission state instead of
  /// rendering a second header.
  final ValueNotifier<bool> isLoading;

  const AddressFormDialog({
    super.key,
    this.addressToEdit,
    required this.isLoading,
  });

  @override
  ConsumerState<AddressFormDialog> createState() => _AddressFormDialogState();

  /// Present the canonical address form in a bottom sheet.
  ///
  /// Owns the full sheet lifecycle. The sheet is NOT dismissible by swipe or
  /// barrier tap — the user closes it via the header X button or after a
  /// successful save. This prevents the sheet from being swiped away mid-save,
  /// which would silently discard the success/error feedback and leave the
  /// user thinking the Save button did nothing.
  static Future<bool?> show(
    BuildContext context, {
    AddressEntity? addressToEdit,
  }) {
    final isLoading = ValueNotifier<bool>(false);
    final future = AppBottomSheetBase.show<bool>(
      context: context,
      title: addressToEdit != null
          ? context.l10n.addressEditTitle
          : context.l10n.addressAddTitle,
      leading: Icon(
        addressToEdit != null ? Icons.edit : Icons.add_location,
        color: Theme.of(context).colorScheme.primary,
      ),
      trailing: ValueListenableBuilder<bool>(
        valueListenable: isLoading,
        builder: (sheetContext, loading, _) => IconButton(
          onPressed: loading ? null : () => Navigator.of(sheetContext).pop(),
          icon: const Icon(Icons.close),
          tooltip: context.l10n.close,
        ),
      ),
      // EDGE-TO-EDGE BODY: this body's ListView and the fixed footer
      // (`BottomActionBar`) are the two sibling owners of the ONE p16 gutter;
      // the base contributes only vertical spacing here. No third horizontal
      // padding may be inserted between them.
      padding: const EdgeInsets.symmetric(vertical: AppMetrics.p24),
      isDismissible: false,
      enableDrag: false,
      content: AddressFormDialog(
        addressToEdit: addressToEdit,
        isLoading: isLoading,
      ),
    );
    future.whenComplete(isLoading.dispose);
    return future;
  }
}

class _AddressFormDialogState extends ConsumerState<AddressFormDialog> {
  final _formKey = GlobalKey<FormState>();

  // Controllers (location only)
  final _streetAddressController = TextEditingController();
  final _postalCodeController = TextEditingController();
  final _customNicknameController = TextEditingController();

  // Label dropdown options — recognition only, never a business role.
  static const List<String> _nicknameOptions = [
    'Rumah',
    'Kantor',
    'Apartemen',
    'Gudang',
    'Kost',
    'Lainnya',
  ];
  String? _selectedNickname;
  bool get _isCustomNickname => _selectedNickname == 'Lainnya';

  // Wilayah selection
  Province? _selectedProvince;
  City? _selectedCity;
  District? _selectedDistrict;
  Village? _selectedVillage;

  // Address fields
  bool _isLoading = false;

  /// Publishes the submission lock to the base-owned header close action.
  void _setLoading(bool value) {
    setState(() => _isLoading = value);
    widget.isLoading.value = value;
  }

  // Map coordinates
  double? _latitude;
  double? _longitude;

  /// EXPLICIT publication opt-in. Adding a pinpoint for delivery does NOT
  /// publish it; only this switch does. It is off by default and cleared when
  /// the pinpoint is removed.
  bool _shareMapLocation = false;

  bool get hasCoordinates => _latitude != null && _longitude != null;

  @override
  void initState() {
    super.initState();
    if (widget.addressToEdit != null) {
      _loadAddressData(widget.addressToEdit!);
    }
  }

  @override
  void dispose() {
    _streetAddressController.dispose();
    _postalCodeController.dispose();
    _customNicknameController.dispose();
    super.dispose();
  }

  void _loadAddressData(AddressEntity address) {
    setState(() {
      _selectedProvince = address.province;
      _selectedCity = address.city;
      _selectedDistrict = address.district;
      _selectedVillage = address.village;
      _streetAddressController.text = address.streetAddress;
      _postalCodeController.text = address.postalCode;
      // Map coordinates
      _latitude = address.latitude;
      _longitude = address.longitude;
      _shareMapLocation = address.isMapLocationShared;

      // Load label
      if (address.nickname != null) {
        if (_nicknameOptions.contains(address.nickname)) {
          _selectedNickname = address.nickname;
        } else {
          // Custom label
          _selectedNickname = 'Lainnya';
          _customNicknameController.text = address.nickname!;
        }
      }
    });
  }

  /// Auto-fill postal code when a village is selected. The postal code is an
  /// attribute of the canonical village, so no separate lookup authority is
  /// involved.
  Future<void> _autoFillPostalCode() async {
    final village = _selectedVillage;
    if (village == null) {
      return;
    }
    final postalCode = village.postalCode;
    if (postalCode != null && postalCode.isNotEmpty && mounted) {
      setState(() {
        _postalCodeController.text = postalCode;
      });
    }
  }

  Future<void> _handleSave() async {
    // Submission lock at the handler (not only on the button). The rebuild
    // that applies `onPressed: null` happens a frame later, so a second tap
    // dispatched before it must be rejected here: one save intent must never
    // start a second mutation.
    if (_isLoading) return;

    if (!_formKey.currentState!.validate()) {
      AppSnackBar.showError(context, context.l10n.addressFixFormErrors);
      return;
    }

    if (_selectedProvince == null ||
        _selectedCity == null ||
        _selectedDistrict == null ||
        _selectedVillage == null) {
      AppSnackBar.showError(context, context.l10n.addressCompleteAllFields);
      return;
    }

    _setLoading(true);

    try {
      final currentUser = ref.read(authenticatedUserProvider);
      if (currentUser == null) {
        throw Exception('User not authenticated');
      }

      final now = DateTime.now();

      // Label is free recognition text for every address — never a role.
      String? nickname;
      if (_selectedNickname != null) {
        if (_isCustomNickname) {
          nickname = _customNicknameController.text.trim().isEmpty
              ? null
              : _customNicknameController.text.trim();
        } else {
          nickname = _selectedNickname;
        }
      }

      final address = AddressEntity(
        id: widget.addressToEdit?.id ?? '',
        userId: currentUser.id,
        nickname: nickname,
        province: _selectedProvince!,
        city: _selectedCity!,
        district: _selectedDistrict!,
        village: _selectedVillage!,
        streetAddress: _streetAddressController.text.trim(),
        postalCode: _postalCodeController.text.trim(),
        notes: widget.addressToEdit?.notes, // Preserve existing notes
        isPrimary:
            widget.addressToEdit?.isPrimary ??
            false, // Preserve existing isPrimary
        latitude: _latitude,
        longitude: _longitude,
        isMapLocationShared: _shareMapLocation && hasCoordinates,
        createdAt: widget.addressToEdit?.createdAt ?? now,
        updatedAt: now,
      );

      // Persist through the canonical Address Book authority (shared with
      // Address List and checkout), which reloads its own collection.
      final notifier = ref.read(addressProvider.notifier);
      final saved = widget.addressToEdit != null
          ? await notifier.updateAddress(address)
          : await notifier.addAddress(address);

      // The sheet is non-dismissable during save (isDismissible: false,
      // enableDrag: false, PopScope blocks system back), so the widget is
      // guaranteed to still be mounted here. Feedback always reaches the user.
      if (!mounted) return;
      _setLoading(false);

      if (saved) {
        AppSnackBar.showSuccess(
          context,
          widget.addressToEdit != null
              ? context.l10n.addressUpdated
              : context.l10n.addressAdded,
        );
        Navigator.of(context).pop(true); // Return true to indicate success
      } else {
        AppSnackBar.showError(context, context.l10n.addressSaveFailed);
      }
    } catch (e) {
      if (mounted) {
        _setLoading(false);
        AppSnackBar.showError(context, context.l10n.addressSaveFailed);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return PopScope(
      // Block system back during save so the sheet cannot be dismissed
      // mid-operation (the save result would silently vanish and the user
      // would see no feedback).
      canPop: !_isLoading,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: AppBottomSheetBase.contentAllocationOf(context),
        ),
        child: Column(
          children: [
            // Form Post — location only, no contact fields. The header lives
            // in AppBottomSheetBase (title + leading + trailing close).
            Expanded(
              child: Form(
                key: _formKey,
                child: ListView(
                  padding: const EdgeInsets.fromLTRB(
                    AppMetrics.p16,
                    AppMetrics.p0,
                    AppMetrics.p16,
                    AppMetrics.p24,
                  ),
                  children: [
                    // Label (recognition only)
                    _buildNicknameDropdown(),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // Province
                    ProvinceDropdown(
                      selectedProvince: _selectedProvince,
                      onChanged: (province) {
                        setState(() {
                          _selectedProvince = province;
                          _selectedCity = null;
                          _selectedDistrict = null;
                          _selectedVillage = null;
                        });
                      },
                      labelText: context.l10n.addressProvinceLabel,
                      isRequired: true,
                      hintText: context.l10n.addressProvinceHint,
                      prefixIcon: Icons.map_outlined,
                      validator: (value) => value == null
                          ? context.l10n.addressProvinceRequired
                          : null,
                    ),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // City
                    CityDropdown(
                      selectedCity: _selectedCity,
                      selectedProvince: _selectedProvince,
                      onChanged: (city) {
                        setState(() {
                          _selectedCity = city;
                          _selectedDistrict = null;
                          _selectedVillage = null;
                        });
                      },
                      labelText: context.l10n.addressCityLabel,
                      isRequired: true,
                      hintText: context.l10n.addressCityHint,
                      prefixIcon: Icons.location_city_outlined,
                      validator: (value) => value == null
                          ? context.l10n.addressCityRequired
                          : null,
                    ),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // District
                    DistrictDropdown(
                      selectedDistrict: _selectedDistrict,
                      selectedCity: _selectedCity,
                      onChanged: (district) {
                        setState(() {
                          _selectedDistrict = district;
                          _selectedVillage = null;
                        });
                      },
                      labelText: context.l10n.addressDistrictLabel,
                      isRequired: true,
                      hintText: context.l10n.addressDistrictHint,
                      prefixIcon: Icons.location_on_outlined,
                      validator: (value) => value == null
                          ? context.l10n.addressDistrictRequired
                          : null,
                    ),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // Village
                    VillageDropdown(
                      selectedVillage: _selectedVillage,
                      selectedDistrict: _selectedDistrict,
                      onChanged: (village) {
                        setState(() => _selectedVillage = village);
                        // Auto-fill postal code after village is selected
                        _autoFillPostalCode();
                      },
                      labelText: context.l10n.addressVillageLabel,
                      isRequired: true,
                      hintText: context.l10n.addressVillageHint,
                      prefixIcon: Icons.home_work_outlined,
                      validator: (value) => value == null
                          ? context.l10n.addressVillageRequired
                          : null,
                    ),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // Street Address
                    AppTextField(
                      controller: _streetAddressController,
                      labelText: context.l10n.addressStreetLabel,
                      isRequired: true,
                      hintText: context.l10n.addressStreetHint,
                      prefixIcon: Icons.home_outlined,
                      maxLines: 3,
                      validator: (value) {
                        if (value == null || value.trim().isEmpty) {
                          return context.l10n.addressStreetRequired;
                        }
                        return null;
                      },
                    ),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // Map Picker Button
                    _buildMapPickerButton(scheme),
                    const SizedBox(height: AppMetrics.fieldGap),

                    // Postal Code
                    AppTextField(
                      controller: _postalCodeController,
                      labelText: AppLocalizations.of(context)!.postalCode,
                      hintText: AppLocalizations.of(context)!.enterPostalCode,
                      prefixIcon: Icons.local_post_office_outlined,
                      keyboardType: TextInputType.number,
                      // The postal code is an attribute of the canonical
                      // village and is derived by the server from the master.
                      // The user cannot override it with a free value.
                      readOnly: true,
                      helperText: context.l10n.addressPostalHelper,
                      validator: (value) {
                        final postal = value?.trim() ?? '';
                        if (postal.isEmpty) {
                          // The master may have no postal code for a village;
                          // that is an explicit data condition, not an error.
                          return null;
                        }
                        if (postal.length != 5) {
                          return context.l10n.addressPostalInvalid;
                        }
                        return null;
                      },
                    ),
                  ],
                ),
              ),
            ),

            // Footer actions
            BottomActionBar(
              embeddedInLiftedSheet: true,
              primary: BottomBarAction(
                label: widget.addressToEdit != null
                    ? context.l10n.addressUpdateSubmit
                    : context.l10n.addressSaveSubmit,
                onPressed: _isLoading ? null : _handleSave,
                isLoading: _isLoading,
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// Build the recognition-label dropdown. The label is optional and carries
  /// no business meaning.
  Widget _buildNicknameDropdown() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        AppDropdownField<String>(
          value: _selectedNickname,
          labelText: context.l10n.addressLabelField,
          hintText: context.l10n.addressLabelHint,
          prefixIcon: Icons.label_outline,
          items: _nicknameOptions.map((option) {
            return DropdownMenuItem<String>(
              value: option,
              child: Text(addressNicknameLabel(context, option)),
            );
          }).toList(),
          onChanged: (value) {
            setState(() {
              _selectedNickname = value;
              if (value != 'Lainnya') {
                _customNicknameController.clear();
              }
            });
          },
        ),
        // Show custom input field when "Lainnya" is selected
        if (_isCustomNickname) ...[
          const SizedBox(height: AppMetrics.fieldGap),
          AppTextField(
            controller: _customNicknameController,
            labelText: context.l10n.addressCustomLabel,
            hintText: context.l10n.addressCustomLabelHint,
            prefixIcon: Icons.edit_outlined,
          ),
        ],
      ],
    );
  }

  /// Build map picker button with coordinate indicator
  Widget _buildMapPickerButton(ColorScheme scheme) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        InkWell(
          onTap: _showLocationPicker,
          borderRadius: BorderRadius.circular(AppShape.r12),
          child: Container(
            padding: const EdgeInsets.symmetric(
              vertical: AppMetrics.p12,
              horizontal: AppMetrics.p16,
            ),
            decoration: BoxDecoration(
              color: scheme.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(AppShape.r12),
              border: Border.all(
                color: hasCoordinates
                    ? context.statusColors.success
                    : scheme.outlineVariant,
                width: hasCoordinates ? 2 : 1,
              ),
            ),
            child: Row(
              children: [
                Icon(
                  hasCoordinates ? Icons.check_circle : Icons.map_outlined,
                  size: AppIconSize.action,
                  color: hasCoordinates
                      ? context.statusColors.success
                      : scheme.onSurfaceVariant,
                ),
                const SizedBox(width: AppMetrics.p12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        hasCoordinates
                            ? context.l10n.addressPinSaved
                            : context.l10n.addressPinSelect,
                        style: context.typeRoles.bodyDense.copyWith(
                          fontWeight: FontWeight.w500,
                          color: hasCoordinates
                              ? context.statusColors.success
                              : scheme.onSurface,
                        ),
                      ),
                      if (hasCoordinates)
                        Text(
                          '${_latitude!.toStringAsFixed(6)}, ${_longitude!.toStringAsFixed(6)}',
                          style: context.typeRoles.labelMicro.copyWith(
                            fontFamily: 'monospace',
                            color: scheme.onSurfaceVariant,
                          ),
                        ),
                    ],
                  ),
                ),
                Icon(
                  Icons.chevron_right,
                  size: AppIconSize.action,
                  color: scheme.onSurfaceVariant,
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: AppMetrics.p4),
        Text(
          context.l10n.addressPinHint,
          style: context.typeRoles.labelMicro.copyWith(
            color: scheme.onSurfaceVariant,
          ),
        ),
        // EXPLICIT publication decision. Only a real pinpoint can be shared;
        // with no pinpoint the switch is irrelevant and hidden.
        if (hasCoordinates) ...[
          const SizedBox(height: AppMetrics.p8),
          SwitchListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            value: _shareMapLocation,
            onChanged: (value) => setState(() => _shareMapLocation = value),
            title: Text(
              context.l10n.addressShareMapTitle,
              style: context.typeRoles.bodyDense.copyWith(
                color: scheme.onSurface,
              ),
            ),
            subtitle: Text(
              context.l10n.addressShareMapSubtitle,
              style: context.typeRoles.labelMicro.copyWith(
                color: scheme.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ],
    );
  }

  /// Show interactive map picker bottom sheet
  Future<void> _showLocationPicker() async {
    FocusManager.instance.primaryFocus?.unfocus();

    final location = await InteractiveMapPickerBottomSheet.show(
      context: context,
      initialLocation: hasCoordinates
          ? PostLocation(
              address: _streetAddressController.text,
              latitude: _latitude,
              longitude: _longitude,
            )
          : null,
      googleApiKey: GoogleConfig.apiKey,
    );

    if (location != null && location.hasCoordinates) {
      setState(() {
        _latitude = location.latitude;
        _longitude = location.longitude;
        // A NEW pin is not the previously approved one: the publication
        // decision must be made again, so it never rides along an old opt-in.
        _shareMapLocation = false;
      });
    }
  }
}

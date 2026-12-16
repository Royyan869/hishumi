import 'package:flutter/material.dart';
import 'package:google_maps_flutter/google_maps_flutter.dart' as gmaps;
import 'package:geocoding/geocoding.dart';
import 'package:hishumi/shared/services/places_autocomplete_service.dart';
import 'package:hishumi/shared/services/location_service.dart';
import 'package:hishumi/shared/widgets/map_picker/address_formatter.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Handler mixin untuk Map Picker logic.
///
/// COORDINATE ACCURACY CONTRACT (owner-locked):
///   * The confirmed coordinate is the camera CENTER at rest — never a value
///     sampled mid-flight during a programmatic animation (initial location,
///     search select, re-center) or a drag.
///   * A coordinate is therefore committed ONLY on `onCameraIdle`. Moves are
///     buffered as a pending target and promoted to the selection when the map
///     settles, so a confirm taken while the camera is still gliding can never
///     capture an intermediate point.
///   * A fallback (Jakarta default) or a last-known fix is NOT treated as a
///     real, high-accuracy current location: the UI flags it, and confirm is
///     blocked for the default.
mixin MapPickerHandlers<T extends StatefulWidget> on State<T> {
  /// Getters untuk state (harus di-override)
  gmaps.GoogleMapController? get mapController;
  TextEditingController get searchController;
  PlacesAutocompleteService? get placesService;
  LocationService? get locationService;
  List<PlacePrediction> get searchResults;
  bool get isSearching;
  bool get addressFromSearch;
  String? get googleApiKey;
  gmaps.LatLng? get selectedLocation;

  /// Setters untuk state (harus di-override)
  void setSearchResults(List<PlacePrediction> results);
  void setSearching(bool searching);
  void setSelectedLocation(gmaps.LatLng? location);
  void setSelectedAddress(String? address);
  void setAddressFromSearch(bool value);
  void setIsLoadingAddress(bool loading);

  /// Default location setter (optional untuk tracking)
  void setIsDefaultLocation(bool value) {}

  /// Camera-settled flag (optional; the picker renders confirm gating from it).
  bool get isCameraSettled => _cameraSettled;
  void setCameraSettled(bool value) => _cameraSettled = value;

  /// Approximate-location flag: a fallback or last-known fix, not a live fix.
  bool get isApproximateLocation => _approximate;
  void setApproximateLocation(bool value) => _approximate = value;

  bool _cameraSettled = true;
  bool _approximate = false;

  /// The camera target buffered while the map is moving. Promoted to the
  /// selection only on idle, so intermediate positions never reach the result.
  gmaps.LatLng? _pendingCameraTarget;

  /// Handle search input change
  void onSearchChanged() {
    final query = searchController.text.trim();

    // Clear results if empty
    if (query.isEmpty) {
      setSearchResults([]);
      setSearching(false);
      return;
    }

    // Minimum 3 characters untuk search
    if (query.length < 3) {
      setSearchResults([]);
      setSearching(false);
      return;
    }

    setSearching(true);

    placesService?.searchWithDebounce(query, (results) {
      if (mounted) {
        setSearchResults(results);
        setSearching(false);
      }
    });
  }

  /// Handle reverse geocoding. This produces the SUGGESTED place text only; it
  /// never rewrites the user's own place name/address on its own.
  Future<void> getAddressFromLatLng(gmaps.LatLng position) async {
    setIsLoadingAddress(true);

    try {
      final placemarks = await placemarkFromCoordinates(
        position.latitude,
        position.longitude,
      );

      if (placemarks.isNotEmpty && mounted) {
        final place = placemarks.first;
        final address = AddressFormatter.formatFromPlacemark(place);

        setSelectedAddress(
          address.isNotEmpty
              ? address
              : 'Lat: ${position.latitude.toStringAsFixed(6)}, Lng: ${position.longitude.toStringAsFixed(6)}',
        );
        setIsLoadingAddress(false);
      }
    } catch (e) {
      if (mounted) {
        setSelectedAddress(
          'Lat: ${position.latitude.toStringAsFixed(6)}, '
          'Lng: ${position.longitude.toStringAsFixed(6)}',
        );
        setIsLoadingAddress(false);
      }
    }
  }

  /// Handle search place selected.
  ///
  /// The place is a chosen point, so it is NOT approximate: it may be
  /// confirmed immediately even before the camera finishes animating to it.
  Future<void> onSearchPlaceSelected(PlacePrediction prediction) async {
    if (googleApiKey == null || googleApiKey!.isEmpty) return;

    // Get place details
    final details = await placesService?.getPlaceDetails(prediction.placeId);
    if (details == null || mounted == false) return;

    final location = gmaps.LatLng(details.latitude, details.longitude);

    final address = AddressFormatter.formatFromPlaceDetails(details);

    setSelectedLocation(location);
    setSelectedAddress(address);
    searchController.clear();
    setSearchResults([]);
    setAddressFromSearch(true);
    setApproximateLocation(false);
    setIsDefaultLocation(false);
    // A search result is an explicit point: the pin equals it, not the
    // in-flight camera target.
    _pendingCameraTarget = location;
    setCameraSettled(true);

    mapController?.animateCamera(
      gmaps.CameraUpdate.newLatLngZoom(location, 16),
    );
  }

  /// Handle camera move.
  ///
  /// The target is BUFFERED, never committed: committing here is exactly the
  /// bug that let a mid-animation coordinate be confirmed.
  void onCameraMove(gmaps.CameraPosition position) {
    _pendingCameraTarget = position.target;
    if (_cameraSettled) setCameraSettled(false);
  }

  /// Handle camera idle.
  ///
  /// This is the ONLY place a camera-driven coordinate is committed: the map
  /// has stopped, so the center is the point the user actually sees.
  void onCameraIdle() {
    final target = _pendingCameraTarget;
    if (target != null) {
      setSelectedLocation(target);
    }
    setCameraSettled(true);

    if (addressFromSearch) {
      // Skip reverse geocoding jika address dari search
      // Reset flag setelah delay
      Future.delayed(AppMotion.slow, () {
        if (mounted) {
          setAddressFromSearch(false);
        }
      });
      return;
    }

    if (target != null) {
      getAddressFromLatLng(target);
    }
  }

  /// Handle re-center to current location
  Future<void> recenterToCurrentLocation() async {
    if (locationService == null) return;

    try {
      // Gunakan getInitialLocationForMap untuk dapat location
      final locationWithAccuracy = await locationService!
          .getInitialLocationForMap();

      if (locationWithAccuracy != null && mounted) {
        final location = gmaps.LatLng(
          locationWithAccuracy.latitude,
          locationWithAccuracy.longitude,
        );

        setSelectedLocation(location);
        setAddressFromSearch(false);
        setIsDefaultLocation(locationWithAccuracy.isDefault);
        // A fallback (Jakarta) or a stale last-known fix is NOT a live fix.
        setApproximateLocation(
          locationWithAccuracy.isDefault || locationWithAccuracy.isLastKnown,
        );
        _pendingCameraTarget = location;
        setCameraSettled(true);

        mapController?.animateCamera(
          gmaps.CameraUpdate.newLatLngZoom(location, 16),
        );

        await getAddressFromLatLng(location);

        // Show warning jika menggunakan default location
        if (locationWithAccuracy.isDefault && mounted) {
          AppSnackBar.showWarning(
            context,
            context.l10n.mapGpsFallbackWarning,
            duration: const Duration(seconds: 3),
          );
        }
      } else if (mounted) {
        AppSnackBar.showError(context, context.l10n.mapCurrentLocationFailed);
      }
    } catch (e) {
      if (mounted) {
        AppSnackBar.showError(
          context,
          context.l10n.mapCurrentLocationFailedDetail,
        );
      }
    }
  }
}

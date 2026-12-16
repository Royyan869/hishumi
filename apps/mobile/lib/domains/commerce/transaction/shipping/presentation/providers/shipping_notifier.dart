import 'package:hishumi/core/api/api_failure.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'shipping_state.dart';
import 'providers.dart';
import '../../domain/domain.dart';

/// Notifier untuk Shipping Options Management
/// Menggunakan Riverpod Notifier (bukan StateNotifier untuk menghindari masalah compatibility)
class ShippingNotifier extends Notifier<ShippingSetupsListState> {
  ShippingRepository get _repository => ref.read(shippingRepositoryProvider);

  @override
  ShippingSetupsListState build() {
    return const ShippingSetupsListInitial();
  }

  /// Load every saved shipping option for the seller.
  ///
  /// The list endpoint carries option identity only. The seller card also
  /// shows the coverage summary, so each option is hydrated from the
  /// canonical detail endpoint (the same source the edit screen uses). A
  /// failed detail read degrades to the identity-only option instead of
  /// failing the whole list.
  Future<void> loadShippingSetups() async {
    state = const ShippingSetupsListLoading();
    final result = await _repository.listMyShippingSetups();

    if (!result.isSuccess || result.data == null) {
      state = ShippingSetupsListError(result.error ?? ApiFailure.unknown.name);
      return;
    }

    final options = await Future.wait(
      result.data!.map(_withCoverage).toList(growable: false),
    );
    state = ShippingSetupsListLoaded(options);
  }

  Future<ShippingSetup> _withCoverage(ShippingSetup option) async {
    if (option.coverageAreas.isNotEmpty) return option;
    final detail = await _repository.getShippingSetupById(option.id);
    if (detail.isSuccess && detail.data != null) return detail.data!;
    return option;
  }

  /// Create a shipping option as ONE package (identity + destinations).
  /// Bare options without destinations are rejected by the backend gate.
  Future<String?> createShippingSetup(
    CreateShippingSetupRequest request,
  ) async {
    final result = await _repository.createShippingSetup(request);

    if (result.isSuccess && result.data != null) {
      return result.data!.id;
    } else {
      final newState = ShippingSetupsListError(
        result.error ?? ApiFailure.unknown.name,
      );
      state = newState;
      return null;
    }
  }

  /// Update a shipping option as ONE package (full destination replace when
  /// destinations are provided). Editing is allowed at any time — orders keep
  /// their checkout snapshot.
  Future<bool> updateShippingSetup(
    String optionId,
    UpdateShippingSetupRequest request,
  ) async {
    final result = await _repository.updateShippingSetup(optionId, request);

    if (result.isSuccess) {
      return true;
    } else {
      final newState = ShippingSetupsListError(
        result.error ?? ApiFailure.unknown.name,
      );
      state = newState;
      return false;
    }
  }

  /// Delete shipping option. Refused by the backend while the option is
  /// linked to any listing.
  Future<bool> deleteShippingSetup(String optionId) async {
    final result = await _repository.deleteShippingSetup(optionId);

    if (result.isSuccess) {
      return true;
    }
    // Do NOT replace loaded state on delete failure — the list is still valid.
    return false;
  }
}

// KILLED DESIGN: ShippingSetupDetailNotifier (add/update/delete coverage)
// removed with the per-coverage CRUD contract. Destinations are authored
// inside the one-package setup screen and saved via create/update package.
//
// KILLED DESIGN: the active/inactive toggle path (loadActiveShippingSetups,
// toggleActiveStatus) is removed. Saved options are always selectable when a
// seller creates a ForSale/Auction; the product chooses its own subset.

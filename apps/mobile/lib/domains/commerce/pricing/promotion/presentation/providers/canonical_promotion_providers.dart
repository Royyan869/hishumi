/// Canonical Promotion Providers
///
/// Riverpod providers for the canonical seller promotion management list.
/// The single list authority is promotion_contracts via GET /promotions/contracts.
/// The legacy /promotions/my surface is purged.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/dto/promotion_contract_dto.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/data/repositories/promotion_contract_repository.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/models/promotion_product_selection.dart';
import 'package:hishumi/domains/commerce/pricing/promotion/presentation/widgets/promotion_product_multi_picker.dart';
import 'package:hishumi/domains/social/comment/presentation/widgets/commerce_resource_picker.dart';
import 'package:hishumi/shared/providers/auth_status_providers.dart';

export 'package:hishumi/domains/commerce/pricing/promotion/presentation/models/promotion_product_selection.dart';

/// Promotion Contract repository provider — canonical authority promotion_contracts.
final promotionContractRepositoryProvider =
    Provider<PromotionContractRepository>((ref) {
      final apiClient = ref.watch(apiClientProvider);
      return PromotionContractRepositoryImpl(apiClient);
    });

/// My promotion contracts provider — canonical list via GET /promotions/contracts.
final myPromotionContractsProvider =
    FutureProvider.autoDispose<Result<PromotionContractListDto>>((ref) async {
      final repo = ref.watch(promotionContractRepositoryProvider);
      return repo.listMyContracts();
    });

/// Canonical persisted rolling queue for one promotion contract.
final promotionTargetsProvider = FutureProvider.autoDispose
    .family<Result<PromotionTargetListDto>, String>((ref, contractId) async {
      final repo = ref.watch(promotionContractRepositoryProvider);
      return repo.listTargets(contractId);
    });

/// Kredit Promosi projection via GET /promotions/credit.
final promotionCreditProvider =
    FutureProvider.autoDispose<Result<PromotionCreditDto>>((ref) async {
      final repo = ref.watch(promotionContractRepositoryProvider);
      return repo.getCredit();
    });

/// Single-select product picker boundary for the INTERNAL queue refill flow.
final promotionProductPickerProvider = Provider<PromotionProductPicker>((ref) {
  return (context, ref, kind) async {
    final selection = await CommerceResourcePicker.show(
      context,
      sellerId: ref.read(currentUserIdProvider),
    );
    if (selection == null) return null;
    return PromotionProductSelection(
      targetType: selection.resource.resourceType.wireValue,
      targetId: selection.resource.resourceId,
      title: selection.title,
    );
  };
});

/// Multi-select product picker boundary for the INTERNAL create flow.
final promotionProductMultiPickerProvider =
    Provider<PromotionProductMultiPicker>((ref) {
      return (context, ref, kind, initialSelection) {
        return PromotionProductMultiPickerSheet.show(
          context,
          initialSelection: initialSelection,
        );
      };
    });

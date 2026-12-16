/// Canonical client-explicit promotion measurement acknowledgements.
///
/// Shared by every promoted placement (Feed and Commerce Marketplace). The
/// backend owns impression/click truth and idempotency; these memos only avoid
/// pointless repeats within one client session. They are NOT billing/QVI
/// authority.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/providers/core_providers.dart';

final Set<String> _canonicalClickAcks = <String>{};
final Set<String> _canonicalImpressionAcks = <String>{};

/// Clears both acknowledgement memos. Called when a placement refreshes and
/// the server issues new exposure identities.
void resetCanonicalPromotionAcks() {
  _canonicalClickAcks.clear();
  _canonicalImpressionAcks.clear();
}

/// Test/debug helper for click-only memo reset.
void resetCanonicalClickAcks() {
  _canonicalClickAcks.clear();
}

/// Test/debug helper for impression-only memo reset.
void resetCanonicalImpressionAcks() {
  _canonicalImpressionAcks.clear();
}

/// Records a canonical impression acknowledgement for a promoted card.
///
/// Contract: `POST /promotions/impressions` with the server-issued
/// `exposure_id` and the canonical `contract_id`. A card without either
/// identity acknowledges nothing. Fire-and-forget: transport failure resets the
/// memo so the next visibility event may retry.
void recordCanonicalPromotionImpression(
  WidgetRef ref,
  String contractId,
  String? exposureId,
) {
  if (contractId.isEmpty || exposureId == null || exposureId.isEmpty) return;
  if (_canonicalImpressionAcks.contains(exposureId)) return;
  _canonicalImpressionAcks.add(exposureId);
  () async {
    try {
      await ref
          .read(apiClientProvider)
          .post(
            '/promotions/impressions',
            data: {'exposure_id': exposureId, 'contract_id': contractId},
          );
    } catch (_) {
      _canonicalImpressionAcks.remove(exposureId);
    }
  }();
}

/// Records a canonical click acknowledgement for a promoted card.
///
/// Contract: `POST /promotions/clicks` with ONLY the server-issued
/// `exposure_id`; the backend derives the contract. Fire-and-forget: transport
/// failure resets the memo so the next tap may retry.
void recordCanonicalPromotionClick(WidgetRef ref, String? exposureId) {
  if (exposureId == null || exposureId.isEmpty) return;
  if (_canonicalClickAcks.contains(exposureId)) return;
  _canonicalClickAcks.add(exposureId);
  () async {
    try {
      await ref
          .read(apiClientProvider)
          .post('/promotions/clicks', data: {'exposure_id': exposureId});
    } catch (_) {
      _canonicalClickAcks.remove(exposureId);
    }
  }();
}

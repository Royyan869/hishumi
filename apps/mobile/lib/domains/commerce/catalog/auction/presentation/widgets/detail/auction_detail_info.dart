/// Auction Detail Info
///
/// Shows auction detailed information
library;

import 'package:flutter/material.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/shared/presentation/widgets/commerce_common_product_detail_section.dart';
import 'package:hishumi/core/src/localization/l10n_extension.dart';
import 'package:hishumi/core/src/theme/app_theme.dart';

/// Detail info widget for auction — the shared Product content card, consumed
/// through [CommerceCommonProductDetailSection]; the SAME section the ForSale
/// sibling uses, so no canonical value preserved in the Auction read model is
/// left dead.
///
/// Price presentation lives solely in [AuctionBidSection] (one canonical price
/// card); this widget carries no channel explanation and no price rows.
class AuctionDetailInfo extends StatelessWidget {
  final Auction auction;

  const AuctionDetailInfo({super.key, required this.auction});

  @override
  Widget build(BuildContext context) {
    // Shared Product content card (identical to the ForSale surface).
    // Renders only the rows whose canonical value is present; when the
    // payload carries none of them it collapses to nothing.
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        AppMetrics.p16,
        AppMetrics.p0,
        AppMetrics.p16,
        AppMetrics.p16,
      ),
      child: CommerceCommonProductDetailSection(
        title: context.l10n.commerceProductDetailTitle,
        data: CommerceCommonProductDetailsData.fromAuction(auction),
      ),
    );
  }
}

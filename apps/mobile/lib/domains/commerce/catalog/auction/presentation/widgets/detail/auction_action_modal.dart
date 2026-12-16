/// Auction Action Modal
///
/// Modal for placing bid or using Buy Now feature
/// Buy Now is an auction feature that ends the auction immediately
library;

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/shared/utils/money_input_formatter.dart';
import 'package:hishumi/shared/widgets/app_bottom_sheet_base.dart';
import 'package:hishumi/shared/widgets/app_text_field.dart';
import 'package:hishumi/shared/widgets/app_dialog.dart';
import 'package:hishumi/shared/widgets/app_snackbar.dart';
import 'package:hishumi/shared/utils/currency_utils.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';

/// Canonical Place Bid amount representation is integer (backend binds
/// `amount` to int64 and persists to PostgreSQL bigint; a JSON literal like
/// `1000000.0` is rejected at the binding). The whole live write chain emits
/// int only — no double alias, no silent coercion.
typedef BidCallback = void Function(int amount);
typedef BuyNowCallback = void Function();

/// Pre-bid KYC gate run BEFORE the confirmation dialog.
///
/// Returns `true` when the flow may continue to `AppDialog.confirm`,
/// `false` when the caller already presented a blocking decision
/// (KYC warning) and the modal must stay open without confirming.
typedef BidPreflightCheck = Future<bool> Function(int amount);

/// Canonical parse for the Place Bid amount input.
///
/// Integer is the single numeric representation of the live Place Bid write
/// chain (backend binds `amount` to int64, persists to PostgreSQL bigint).
/// Fractional or malformed input parses to null and MUST be rejected
/// explicitly by the caller — no round/floor/ceil/truncation ever happens
/// here: "1000000.9" never becomes 1000000 silently.
int? parseCanonicalBidAmount(String rawInput) {
  final input = rawInput.trim();
  if (input.isEmpty) return null;
  // Thousands-grouped form: strip separators only for strictly valid
  // grouping — the canonical mask emits `1.000.000`; the legacy comma form
  // (`1,000,000`) stays accepted so already-typed values keep parsing. Any
  // other placement (e.g. `12,5`, which in id-ID locale means 12.5) is
  // REJECTED explicitly — never silently reinterpreted. Fractional and
  // malformed input likewise return null so the caller rejects the bid
  // instead of coercing the nominal.
  final grouped = RegExp(r'^\d{1,3}([.,]\d{3})+$');
  final normalized = grouped.hasMatch(input)
      ? input.replaceAll(RegExp(r'[.,]'), '')
      : input;
  if (normalized.contains(',') || normalized.contains('.')) return null;
  // Strict digit shape (an optional sign only): "12a" must stay rejected
  // instead of being silently coerced by a lenient digit stripper.
  final negative = normalized.startsWith('-');
  final unsigned = negative ? normalized.substring(1) : normalized;
  if (!RegExp(r'^\d+$').hasMatch(unsigned)) return null;
  // The digit-to-int step is the canonical money parse (no second parse
  // engine; the strict separator/shape rejection above is the bid rule).
  final parsed = MoneyInputFormatter.parseAmount(unsigned);
  if (parsed == null) return null;
  return negative ? -parsed : parsed;
}

/// Action modal for auction detail
class AuctionActionModal extends ConsumerStatefulWidget {
  final Auction auction;
  final BidCallback onPlaceBid;
  final BidPreflightCheck onBidPreflightCheck;
  final BuyNowCallback onBuyNow;

  const AuctionActionModal({
    super.key,
    required this.auction,
    required this.onPlaceBid,
    required this.onBidPreflightCheck,
    required this.onBuyNow,
  });

  /// Show the action modal
  static Future<void> show(
    BuildContext context, {
    required Auction auction,
    required BidCallback onPlaceBid,
    required BidPreflightCheck onBidPreflightCheck,
    required BuyNowCallback onBuyNow,
  }) {
    return AppBottomSheetBase.show<void>(
      context: context,
      title: context.l10n.auctionActionModalTitle,
      content: AuctionActionModal(
        auction: auction,
        onPlaceBid: onPlaceBid,
        onBidPreflightCheck: onBidPreflightCheck,
        onBuyNow: onBuyNow,
      ),
    );
  }

  @override
  ConsumerState<AuctionActionModal> createState() => _AuctionActionModalState();
}

class _AuctionActionModalState extends ConsumerState<AuctionActionModal> {
  late TextEditingController _bidController;
  late int _minimumBid;
  bool _isPreflightChecking = false;

  @override
  void initState() {
    super.initState();
    _minimumBid = _minimumFor(widget.auction);
    _bidController = TextEditingController(
      text: MoneyInputFormatter.display(_minimumBid),
    )..addListener(_onBidChanged);
  }

  @override
  void didUpdateWidget(AuctionActionModal oldWidget) {
    super.didUpdateWidget(oldWidget);
    final minimumBid = _minimumFor(widget.auction);
    if (minimumBid != _minimumBid) {
      setState(() => _minimumBid = minimumBid);
    }
  }

  int _minimumFor(Auction auction) => auction.currentBid + auction.bidIncrement;

  void _onBidChanged() {
    if (mounted) setState(() {});
  }

  String? get _bidValidationMessage {
    final amount = parseCanonicalBidAmount(_bidController.text);
    if (amount == null) {
      return _bidController.text.trim().isEmpty
          ? null
          : context.l10n.auctionBidAmountIntegerError;
    }
    if (amount < _minimumBid) {
      return context.l10n.auctionBidBelowMinimum(
        CurrencyUtils.formatInt(_minimumBid),
      );
    }
    return null;
  }

  bool get _canSubmitBid =>
      widget.auction.viewerCapabilities?.canBid == true &&
      parseCanonicalBidAmount(_bidController.text) != null &&
      _bidValidationMessage == null;

  @override
  void dispose() {
    _bidController.removeListener(_onBidChanged);
    _bidController.dispose();
    super.dispose();
  }

  Future<void> _handlePlaceBid() async {
    // Canonical integer parsing — fractional or malformed input is rejected
    // explicitly at this boundary. "1000000.9" never reaches the chain as a
    // coerced 1000000; there is no round/floor/ceil and no double detour
    // anywhere below this parse.
    final amount = parseCanonicalBidAmount(_bidController.text);
    if (amount == null) {
      AppSnackBar.showError(context, context.l10n.auctionBidAmountIntegerError);
      return;
    }
    if (amount < _minimumBid) {
      AppSnackBar.showError(
        context,
        context.l10n.auctionBidMinimumInfo(
          CurrencyUtils.formatInt(_minimumBid),
        ),
      );
      return;
    }

    // KYC preflight runs BEFORE the confirmation dialog. A `false` result
    // means the caller already presented the blocking KYC warning: the sheet
    // stays open, the typed nominal is preserved, and no confirmation or
    // mutation follows.
    if (_isPreflightChecking) return;
    setState(() => _isPreflightChecking = true);
    bool proceed;
    try {
      proceed = await widget.onBidPreflightCheck(amount);
    } finally {
      if (mounted) setState(() => _isPreflightChecking = false);
    }
    if (!proceed) return;
    if (!mounted) return;

    // Show confirmation dialog before placing bid.
    // F9(a) convergence: pure place-bid yes/no decision consumes the
    // canonical AppDialog.confirm grammar (same order and meaning). The
    // side effects stay caller-side: confirm only resolves the decision.
    final confirmed = await AppDialog.confirm(
      context: context,
      title: context.l10n.auctionBidConfirmTitle,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(context.l10n.auctionBidConfirmIntro),
          const SizedBox(height: 12),
          Text(
            CurrencyUtils.formatInt(amount),
            style: context.typeRoles.titleProminent.copyWith(
              fontWeight: FontWeight.bold,
              // Money reads as the brand price role — same authority the
              // ForSale detail price and the checkout totals use.
              color: Theme.of(context).colorScheme.primary,
            ),
          ),
          const SizedBox(height: 16),
          // TRANSACTION CLARITY: Consequence warning for auction inaction
          Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: context.statusColors.warning.withValues(alpha: 0.1),
              borderRadius: BorderRadius.circular(AppShape.r8),
              border: Border.all(
                color: context.statusColors.warning.withValues(alpha: 0.3),
              ),
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  Icons.info_outline,
                  size: AppIconSize.inlineGlyph,
                  color: context.statusColors.warning,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    context.l10n.auctionBidConsequence,
                    style: context.typeRoles.labelMicro.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      confirmLabel: context.l10n.auctionBidConfirmAction,
      cancelLabel: context.l10n.cancel,
    );
    if (!confirmed) return;
    if (!mounted) return;
    Navigator.of(context).pop();
    widget.onPlaceBid(amount);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final currentBid = widget.auction.currentBid;
    final caps = widget.auction.viewerCapabilities;
    final canBid = caps?.canBid ?? false;
    final showBuyNow = caps?.canBuyNow ?? false;

    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // Current bid info
        Container(
          padding: const EdgeInsets.all(AppMetrics.p12),
          decoration: BoxDecoration(
            color: scheme.surfaceContainerHighest,
            borderRadius: BorderRadius.circular(AppShape.r8),
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(context.l10n.auctionCurrentBidLabel),
              Text(
                CurrencyUtils.formatInt(currentBid),
                style: TextStyle(
                  fontWeight: FontWeight.bold,
                  color: scheme.primary,
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 8),
        // Next bid info
        Container(
          padding: const EdgeInsets.all(AppMetrics.p12),
          decoration: BoxDecoration(
            color: scheme.secondary.withValues(alpha: 0.12),
            borderRadius: BorderRadius.circular(AppShape.r8),
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(context.l10n.auctionBidMinimumLabel),
              Text(
                CurrencyUtils.formatInt(_minimumBid),
                style: TextStyle(
                  fontWeight: FontWeight.bold,
                  color: scheme.secondary,
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),

        // Bid amount input
        AppTextField(
          controller: _bidController,
          labelText: context.l10n.auctionBidAmountLabel,
          isRequired: true,
          hintText: MoneyInputFormatter.display(_minimumBid),
          prefixText: CurrencyUtils.prefix,
          errorText: _bidValidationMessage,
          // Canonical integer amount: digits-only, grouped with the one
          // money-input mask while typing (`1000000` → `1.000.000`). The
          // business value stays an int — fractions cannot be typed,
          // pasted, or silently coerced anywhere on the Place Bid path.
          keyboardType: const TextInputType.numberWithOptions(decimal: false),
          inputFormatters: const [MoneyInputFormatter()],
        ),
        const SizedBox(height: 16),
        // Expired-seller badge — render above CTAs when seller-trust is
        // degraded so the user understands why the buttons are disabled.
        // Place bid button
        ElevatedButton(
          onPressed: canBid && _canSubmitBid && !_isPreflightChecking
              ? _handlePlaceBid
              : null,
          // CTA fill comes from the button theme (scheme.primary).
          style: ElevatedButton.styleFrom(
            padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
          ),
          child: Text(
            context.l10n.auctionPlaceBid,
            style: const TextStyle(fontWeight: FontWeight.bold),
          ),
        ),
        // Buy now button — canonical capability (can_buy_now) when present.
        if (showBuyNow) ...[
          const SizedBox(height: 12),
          OutlinedButton(
            onPressed: () {
              Navigator.of(context).pop();
              widget.onBuyNow();
            },
            style: OutlinedButton.styleFrom(
              padding: const EdgeInsets.symmetric(vertical: AppMetrics.p16),
            ),
            child: Text(
              context.l10n.auctionBuyNowAction(
                CurrencyUtils.formatInt(widget.auction.buyNowPrice!.round()),
              ),
              style: const TextStyle(fontWeight: FontWeight.bold),
            ),
          ),
        ],
      ],
    );
  }
}

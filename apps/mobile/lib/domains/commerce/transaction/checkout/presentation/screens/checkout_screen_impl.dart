/// Checkout Screen
///
/// Real Transaction Flow - Supports Direct Buy, Negotiation, and Auction
///
/// Flow:
/// 1. User views forSale details OR negotiates price OR wins auction
/// 2. User clicks "Beli Sekarang" (Buy Now) or "Lanjut Beli" (Continue Purchase) or "Klaim Kemenangan" (Claim Victory)
/// 3. Navigate to this CheckoutScreen with forSaleId + productId + optional commerce context
/// 4. Call preview API to get backend-calculated pricing
/// 5. Review order details with preview pricing
/// 6. Click "Buat Pesanan" (Create Order) or "Amankan Kemenangan" (Secure Victory)
/// 7. Create order via API with product_id+source_type+source_id (+ negotiation_id or auction_id)
/// 8. Navigate to the canonical Order Detail surface.
///
/// Checkout owns ORDER CREATION ONLY. It never initiates a payment: the created
/// order (`pending_payment`) is payable from Order Detail's canonical
/// "Bayar Sekarang" action, which is also the recovery surface.
///
/// **IMPORTANT:** Pricing is sourced from backend preview API, NOT from forSale.price
///
/// **ONE PURCHASE FUNNEL:**
/// - Direct forSale purchase: provide sale surface ID + productId
/// - Negotiation purchase: provide sale surface ID + productId + negotiationId
/// - Auction BUY-NOW: provide sale surface ID + productId + auctionId (auction active)
/// - Auction BID-WIN: provide sale surface ID + productId + auctionId + bidWin
///
/// **AUCTION BID-WIN (winner checkout):**
/// - Green winner banner + "Amankan Kemenangan" CTA
/// - NO payment-method selection here (Owner canonical): the order is created
///   without a method; the winner picks one at Order Detail's PaymentMethodPicker
///   and the first POST /payments binds it. The checkout shows the escrow base
///   honestly and never fakes a fee-inclusive final total.
///
/// **TOKEN EXPIRY:**
/// - Pricing tokens have limited lifetime (typically 10 minutes)
/// - Screen shows countdown to expiry
/// - User can manually refresh pricing when needed
///
/// **DISCOUNT HONESTY:**
/// - Promo discounts apply to forSale and auction (buy-now + bid-win); negotiation excluded
/// - Discount codes are validated by backend, frontend only displays result
/// - Applied discount shows clear description and amount from backend
/// - No fake pricing or misleading savings - all numbers come from backend preview
library;

import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/api/api_error_codes.dart' as api_codes;
import 'package:hishumi/domains/commerce/transaction/checkout/checkout.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/models/checkout_readiness.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/utils/checkout_failure_labels.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/utils/checkout_readiness_labels.dart';
import 'package:hishumi/domains/commerce/pricing/discount/domain/entities/discount_validation_result.dart';
import 'package:hishumi/domains/commerce/pricing/discount/presentation/widgets/discount_input_field.dart';
import 'package:hishumi/domains/chat/chat/presentation/utils/commerce_chat_navigation.dart';
import 'package:hishumi/domains/chat/chat/presentation/models/pending_commerce_attachment.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction.dart';
import 'package:hishumi/domains/commerce/catalog/auction/domain/entities/auction_status.dart';
import 'package:hishumi/domains/commerce/catalog/auction/presentation/providers/auction_providers.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/entities/for_sale.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';
import 'package:hishumi/shared/governance/content_lifecycle.dart';
import 'package:hishumi/domains/commerce/transaction/order/data/order_providers.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/domain.dart';
import 'package:hishumi/domains/commerce/transaction/order/presentation/providers/order_providers.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/presentation.dart'
    show
        PaymentMethodOption,
        PaymentMethodPickerSheet,
        paymentRepositoryProvider,
        PreOrderPaymentMethodOption,
        PreOrderPaymentPricing;
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/widgets/address_selection_summary.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/domain/entities/shipping.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/utils/transport_label.dart';
import 'package:hishumi/domains/commerce/transaction/shipping/presentation/providers/providers.dart'
    show shippingRepositoryProvider;
import 'package:hishumi/shared/helpers/canonical_phone_validator.dart';
import 'package:hishumi/shared/utils/media_extensions.dart';

part '../widgets/checkout_order_summary_section.dart';
part '../widgets/checkout_notes_section.dart';
part '../widgets/checkout_action_bar.dart';
part '../widgets/checkout_discount_section.dart';
part '../widgets/checkout_warning_banners.dart';
part '../widgets/checkout_shipping_section.dart';
part 'checkout_screen_logic.dart';

/// Inventory-only stock fact. Shown when the listing is inventory but only one
/// unit remains, so there is nothing to select — never shown for unique
/// listings or Auction transactions.
class _CheckoutStockInfo extends StatelessWidget {
  final int stock;

  const _CheckoutStockInfo({required this.stock});

  @override
  Widget build(BuildContext context) {
    return Row(
      key: const Key('checkout-stock-remaining'),
      mainAxisAlignment: MainAxisAlignment.end,
      children: [
        Icon(
          Icons.inventory_2_outlined,
          size: AppIconSize.inlineGlyph,
          color: Theme.of(context).colorScheme.onSurfaceVariant,
        ),
        const SizedBox(width: 6),
        Text(
          context.l10n.forSaleStockRemaining(stock),
          style: context.typeRoles.bodyDense.copyWith(
            color: Theme.of(context).colorScheme.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

class _CheckoutQuantitySelector extends StatelessWidget {
  final int quantity;
  final int maximum;
  final VoidCallback onMinus;
  final VoidCallback onPlus;

  const _CheckoutQuantitySelector({
    required this.quantity,
    required this.maximum,
    required this.onMinus,
    required this.onPlus,
  });

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.end,
      children: [
        IconButton(
          onPressed: quantity > 1 ? onMinus : null,
          icon: const Icon(Icons.remove),
          tooltip: context.l10n.checkoutDecreaseQuantity,
        ),
        Text('$quantity'),
        IconButton(
          onPressed: quantity < maximum ? onPlus : null,
          icon: const Icon(Icons.add),
          tooltip: context.l10n.checkoutIncreaseQuantity,
        ),
      ],
    );
  }
}

/// Checkout Screen
///
/// Checkout screen for transaction flow
/// Supports direct buy, negotiation, and auction commerce contexts
///
/// **CANONICAL PRICING FLOW:**
/// All pricing comes from backend preview API with pricing token.
/// Private agreement pricing is validated by backend - frontend cannot inject price.
class CheckoutScreen extends ConsumerStatefulWidget {
  final String? productId;
  final String forSaleId;

  /// Chat commerce context
  final String? negotiationId;

  /// Auction checkout context - buy-now or bid-win
  final String? auctionId;

  /// True when this is an auction BID-WIN checkout (the winner completing the
  /// settlement window). Bid-win orders are created WITHOUT a payment method
  /// — the winner chooses one at Order Detail and the first payment binds it.
  final bool bidWin;

  /// **SHIPPING QUOTE FIX:** Shipping quote ID from seller's manual quote
  /// When provided, the checkout will use the seller's quoted shipping price
  final String? shippingQuoteId;

  /// Conversation (chat room) the checkout was initiated from. Required when
  /// shippingQuoteId is set — the quote is scoped to the conversation that
  /// produced it and the backend rejects checkout from any other conversation.
  final String? chatId;

  const CheckoutScreen({
    super.key,
    this.productId,
    required this.forSaleId,
    this.negotiationId,
    this.auctionId,
    this.bidWin = false,
    this.shippingQuoteId,
    this.chatId,
  });

  @override
  ConsumerState<CheckoutScreen> createState() => _CheckoutScreenState();
}

class _CheckoutScreenState extends ConsumerState<CheckoutScreen> {
  // Form controllers
  final _notesController = TextEditingController();

  // Per-order recipient contact (Owner canonical): the NAME starts empty on
  // every checkout; the PHONE is seeded from the buyer profile when available.
  // Editing these fields only freezes the value on the order — it never writes
  // back to the profile or address book. The Form key exists so field-level
  // validators actually run (a validator outside a Form is inert).
  final _contactFormKey = GlobalKey<FormState>();
  final _recipientNameController = TextEditingController();
  final _recipientPhoneController = TextEditingController();

  // State
  // Saved address selection Ã¢â‚¬â€ backend expects address_id (UUID)
  String? _selectedAddressId;
  AddressEntity? _selectedAddress;

  // Shipping option state Ã¢â‚¬â€ for standard checkout (not negotiation)
  String? _selectedShippingOptionId;
  List<DeliveryOption> _deliveryOptions = [];
  bool _productShippingConfigured = true;
  bool _isLoadingDeliveryOptions = false;

  // Truthful failure of the delivery check. A non-null value means the
  // request failed (network/server) — NOT that the seller offers no shipping.
  // Kept apart from an empty result so the UI never presents a failure as a
  // legitimate business empty state.
  String? _deliveryOptionsError;

  // Stock warning state - tracks if user has been warned about limited stock
  bool _hasShownStockWarning = false;
  int _selectedQuantity = 1;
  ForSale? _forSale;

  // Auction context - any auction-sourced checkout (buy-now or bid-win).
  bool get _isAuctionContext =>
      widget.auctionId != null && widget.auctionId!.isNotEmpty;

  // Auction BID-WIN context - the winner completing the settlement window.
  // Winner messaging + unbound-order creation apply here only; buy-now is a
  // regular purchase of an active auction.
  bool get _isBidWin => _isAuctionContext && widget.bidWin;

  // Negotiation checkout context - used to display negotiation-specific messaging
  bool get _isNegotiationCheckout =>
      widget.negotiationId != null && widget.negotiationId!.isNotEmpty;

  // Preview state - stores the backend-calculated pricing
  PreviewOrderResult? _previewResult;

  // R1.1: IDENTITY OF THE APPLIED PREVIEW.
  //
  // Signature of the preview inputs that produced `_previewResult`. A preview
  // is only current while this equals the signature of the CURRENT inputs, so
  // a preview computed for other inputs can never be rendered as current nor
  // submitted as the pricing token for an order.
  String? _previewSignature;

  // R1.1: a preview input changed while a request was in flight. The refresh is
  // queued (never silently dropped) and re-issued when the in-flight request
  // completes, so the latest inputs always win.
  bool _previewRefreshQueued = false;

  // DISCOUNT HONESTY: Backend-validated promo application.
  // - Holds the authoritative product-price facts returned by the backend.
  // - Used for display only; order pricing remains the pricing token's job.
  DiscountValidationResult? _appliedDiscountResult;

  // CONCURRENCY GUARD: Preview fetch state to prevent overlapping calls
  bool _isFetchingPreview = false;
  String? _previewError;

  // BUY KYC PREFLIGHT (exact authoritative amount).
  // The token that has already been evaluated, and whether this checkout is
  // blocked because the backend says KYC is required. The client never derives
  // the decision from local amounts or cached KYC.
  String? _kycPreflightToken;
  bool _kycBlocked = false;

  // Auto-refresh guard to prevent multiple refresh calls during near-expiry
  bool _hasAutoRefreshed = false;

  // Debouncer for preview API calls
  Timer? _previewDebounceTimer;

  // Immediate submit lock - set synchronously to prevent double-tap
  bool _isSubmitting = false;

  // CANONICAL PRE-ORDER PAYMENT STATE (Phase 2).
  //
  // One selection authority for the whole screen: the pre-order pricing (with
  // every method's backend-computed fee + FINAL payable) and the selected
  // method code. The canonical trigger/picker are only consumers/editors of
  // this state.
  PreOrderPaymentPricing? _preOrderPricing;
  String? _selectedPaymentMethodCode;
  bool _isLoadingPaymentMethods = false;
  String? _paymentMethodsError;

  // Monotonic identity of the pre-order method request. Only the latest
  // request may commit its result: a response for a superseded token/request
  // must never overwrite the pricing of the current preview.
  int _paymentMethodsRequestId = 0;

  Timer? _expiryCountdownTimer;

  @override
  void initState() {
    super.initState();
    // RECIPIENT CONTACT — OWNER CANONICAL:
    // - NAME starts EMPTY on every checkout (never seeded from username, the
    //   account name, or the address). The buyer must fill it each time.
    // - PHONE is seeded from the buyer profile when available; otherwise it
    //   starts empty and the buyer must fill it.
    // The resolved values are frozen on the order only; nothing writes back to
    // the profile or the address book.
    final user = ref.read(authenticatedUserProvider);
    if (user != null) {
      _recipientPhoneController.text = user.phoneNumber ?? '';
    }
    // The contact requirements gate the CTA: every edit must re-evaluate
    // readiness, so the action bar cannot stay enabled on invalid input.
    _recipientNameController.addListener(_onRecipientContactChanged);
    _recipientPhoneController.addListener(_onRecipientContactChanged);
  }

  void _onRecipientContactChanged() {
    if (mounted) setState(() {});
  }

  void _updateState(VoidCallback callback) => setState(callback);

  void _changeQuantity(int delta) {
    final stock = _forSale?.stock ?? 1;
    final next = (_selectedQuantity + delta).clamp(1, stock > 0 ? stock : 1);
    if (next == _selectedQuantity) return;
    setState(() => _selectedQuantity = next);
    _schedulePreview();
  }

  // ==========================================================================
  // PREVIEW INPUTS + READINESS PROJECTION (R1 / R1.1 / R1.2)
  // ==========================================================================

  /// Whether this checkout is driven by a seller shipping quote instead of a
  /// buyer-selected shipping option.
  bool get _isShippingQuoteCheckout =>
      widget.shippingQuoteId != null && widget.shippingQuoteId!.isNotEmpty;

  /// Standard checkout where the delivery check COMPLETED with no selectable
  /// option: either a legitimate empty result (seller configured nothing / the
  /// address is outside coverage) OR a failed request. In both cases the
  /// shipping picker owns the explanation (empty state or error + retry), so
  /// the pricing indicator must not repeat a "select shipping" instruction.
  /// False while the check is in flight or no address is selected yet.
  bool get _shippingSelectionUnavailable =>
      !_isShippingQuoteCheckout &&
      _selectedAddressId != null &&
      !_isLoadingDeliveryOptions &&
      _deliveryOptions.isEmpty;

  /// The APPLIED preview is quote mode. This is read from the backend token
  /// snapshot (`shipping_mode` + `shipping_quote`), never from the route param
  /// alone.
  bool get _isQuoteModePreview =>
      _hasFreshPreview &&
      _previewResult?.shippingMode == 'quote' &&
      _previewResult?.shippingQuote != null;

  /// Server-owned buyer-usability of the token-bound quote.
  bool get _shippingQuoteUsable =>
      _previewResult?.shippingQuote?.checkoutUsable ?? true;

  /// Compare the selected address's canonical province/city IDs with the
  /// quote's destination lock. The quote is never rewritten to follow the
  /// buyer; the buyer must pick a matching address or request a new quote.
  bool get _shippingQuoteAddressMatches {
    final quote = _previewResult?.shippingQuote;
    final address = _selectedAddress;
    if (quote == null || address == null) return true;
    final lockedProvince = quote.destinationProvinceId;
    if (lockedProvince != null &&
        lockedProvince.isNotEmpty &&
        lockedProvince != address.province.id) {
      return false;
    }
    final lockedCity = quote.destinationCityId;
    if (lockedCity != null &&
        lockedCity.isNotEmpty &&
        lockedCity != address.city.id) {
      return false;
    }
    return true;
  }

  /// The CURRENT preview inputs.
  ///
  /// This is the single builder used both to issue the preview request and to
  /// compute the request signature, so "what we asked for" and "what is
  /// current" can never drift.
  ///
  /// ONLY fields that determine backend pricing are included. Notes are an
  /// order-creation input — the preview endpoint cannot consume them — so
  /// they must not invalidate a preview.
  PreviewOrderParams _buildPreviewParams() {
    final isAuction = widget.auctionId != null && widget.auctionId!.isNotEmpty;
    return PreviewOrderParams(
      productId: widget.productId,
      quantity: _selectedQuantity,
      addressId: _selectedAddressId,
      discountCode: _appliedDiscountResult?.discount?.code,
      negotiationId: widget.negotiationId,
      auctionId: widget.auctionId,
      // Backend GeneratePreviewRequest requires both fields (binding:"required").
      sourceType: isAuction ? 'auction' : 'for_sale',
      sourceId: isAuction ? widget.auctionId! : widget.forSaleId,
      shippingQuoteId: widget.shippingQuoteId,
      // Conversation scope carried from the chat that produced the quote.
      chatId: widget.chatId,
      // Order-owned PreviewOrderParams field stays `shippingSetupId`; Checkout
      // only supplies its own `_selectedShippingOptionId` value into it.
      shippingSetupId: _isShippingQuoteCheckout
          ? null
          : _selectedShippingOptionId,
    );
  }

  /// Identity of the CURRENT preview inputs.
  ///
  /// It mirrors exactly the fields that reach POST /pricing/preview (see
  /// OrderRepository.previewOrder), so a result whose signature differs from
  /// the current one describes a DIFFERENT buyer intent and can never be
  /// applied or submitted.
  String _buildCheckoutSignature() {
    final params = _buildPreviewParams();
    return <String>[
      params.productId ?? '',
      params.sourceType ?? '',
      params.sourceId ?? '',
      '${params.quantity}',
      params.addressId ?? '',
      params.shippingSetupId ?? '',
      params.shippingQuoteId ?? '',
      params.chatId ?? '',
      params.negotiationId ?? '',
      params.discountCode ?? '',
    ].join('|');
  }

  /// Whether an applied preview exists AND still describes the current inputs.
  bool get _hasFreshPreview =>
      _previewResult != null &&
      _previewSignature != null &&
      _previewSignature == _buildCheckoutSignature();

  /// The single truthful readiness of the pricing step.
  ///
  /// `forSale.price` is never an input: a local price can never make checkout
  /// ready. The action bar and the create-order guard both read THIS value, so
  /// the button and the guard can never disagree.
  CheckoutReadiness get _readiness => evaluateCheckoutReadiness(
    CheckoutReadinessInputs(
      hasProductId: widget.productId != null && widget.productId!.isNotEmpty,
      hasAddress: _selectedAddressId != null && _selectedAddressId!.isNotEmpty,
      // Recipient contact is REQUIRED and explicit (Owner canonical): the
      // backend rejects a blank name/phone. The projection consumes the facts;
      // it never derives a contact value.
      hasRecipientName: _recipientNameController.text.trim().isNotEmpty,
      hasRecipientPhone: _recipientPhoneController.text.trim().isNotEmpty,
      isRecipientPhoneValid: CanonicalPhoneValidator.isValid(
        _recipientPhoneController.text,
      ),
      requiresShippingSelection: !_isShippingQuoteCheckout,
      hasShippingSelection:
          _selectedShippingOptionId != null &&
          _selectedShippingOptionId!.isNotEmpty,
      hasPreview: _previewResult != null,
      isPreviewCurrent: _hasFreshPreview,
      isPreviewExpired: _previewResult != null && _isTokenExpired(),
      hasPricingToken: (_previewResult?.pricingToken ?? '').isNotEmpty,
      isLoadingPreview: _isFetchingPreview,
      hasPreviewError: _previewError != null,
      isLoadingPaymentMethods: _isLoadingPaymentMethods,
      hasPaymentMethodsError: _paymentMethodsError != null,
      hasPaymentMethods: _hasPreOrderPaymentMethods,
      // A selection only counts while the CURRENT method list offers it and
      // its backend fee/total is known. A stale code with no option is not a
      // selection the buyer can be charged for.
      hasSelectedPaymentMethod: _selectedPaymentOption != null,
      // Bid-win never binds a method at creation (chosen at Order Detail),
      // so the payment-method states never gate its readiness.
      requiresPaymentMethodSelection: !_isBidWin,
      // Quote lifecycle + destination lock come from the token-bound
      // projection, not from client-side quote rules.
      isShippingQuoteCheckout: _isQuoteModePreview,
      shippingQuoteUsable: _shippingQuoteUsable,
      shippingQuoteAddressMatches: _shippingQuoteAddressMatches,
    ),
  );

  @override
  Widget build(BuildContext context) {
    // Theme is read ONCE from the canonical colour scheme. Checkout keeps no
    // dark/light branch of its own: the app-wide AppBarTheme/ColorScheme decides
    // every surface, so checkout can never drift from the rest of the app.
    final colorScheme = Theme.of(context).colorScheme;
    final checkoutState = ref.watch(checkoutNotifierProvider);
    // ForSale detail drives quantity/stock/trust facts on for-sale checkouts
    // only; auction contexts resolve their sale-surface data from the auction
    // authority (see the order summary section).
    if (!_isAuctionContext) {
      ref.watch(forSaleDetailProvider(widget.forSaleId));
    }

    // READINESS: the only authority for "may the buyer press Buat Pesanan".
    // Pricing availability is read from the backend preview, never from
    // forSale.price.
    final readiness = _readiness;
    final isPricingAvailable = readiness.isReady && !_kycBlocked;
    final displayPreview = _hasFreshPreview ? _previewResult : null;
    final selectedPaymentOption = _selectedPaymentOption;
    // ONE total authority for the summary and the bottom bar (see
    // checkoutFinalPayableAmount): unavailable components keep the label but
    // never produce a fabricated amount.
    final finalPayableAmount = checkoutFinalPayableAmount(
      previewResult: displayPreview,
      selectedOption: selectedPaymentOption,
      bindsPaymentMethodAtCreation: !_isBidWin,
    );

    // Listen to response state
    ref.listen<CheckoutState>(checkoutNotifierProvider, (previous, next) {
      final failure = next.failure;
      if (failure != null && mounted) {
        // Backend Buy KYC gate at order creation (final safety net when a
        // preflight was skipped/raced). The presenter owns the dialog and the
        // canonical Identity Verification route; no retry is automatic.
        if (KycRequiredPresenter.isKycRequired(next.errorCode)) {
          ref.read(checkoutNotifierProvider.notifier).clearError();
          _kycBlocked = true;
          unawaited(
            KycRequiredPresenter.handle(
              context,
              errorCode: next.errorCode,
              action: KycRequiredAction.buy,
            ),
          );
          return;
        }
        // Backend-rejection handler (defense-in-depth): the backend stays
        // the single authority for EMAIL_VERIFICATION_REQUIRED. Buy-now and
        // direct checkout funnel through this same notifier.
        if (next.errorCode == api_codes.emailVerificationRequired) {
          ref.read(checkoutNotifierProvider.notifier).clearError();
          AppSnackBar.showError(
            context,
            context.l10n.checkoutEmailVerificationRequired,
          );
          return;
        }
        // SHIPPING QUOTE ORDER-TIME REJECTION: the quote died between preview
        // and submit. The recovery is a new quote from the seller, not a
        // pricing refresh, and never "product sold".
        if (_isShippingQuoteRejectionCode(next.errorCode)) {
          ref.read(checkoutNotifierProvider.notifier).clearError();
          _showShippingQuoteRejection(next.errorCode!);
          return;
        }
        // DISCOUNT ORDER-TIME REJECTION: the promo stopped being usable between
        // preview and order creation. The backend has rolled back the order;
        // clear the local success state and explain the business reason.
        if (api_codes.isDiscountRejectionCode(next.errorCode) ||
            failure == CheckoutFailure.discountRejected) {
          ref.read(checkoutNotifierProvider.notifier).clearError();
          setState(() => _appliedDiscountResult = null);
          _showOrderError(
            context.l10n.checkoutPromoInvalidTitle,
            suggestion: context.l10n.checkoutPromoInvalidBody,
          );
          return;
        }
        // Commerce restriction family — canonical backend rejection.
        // Dispatch is by error CODE inside the canonical presenter:
        // COMMERCE_RESTRICTED → restriction snackbar,
        // MARKET_AUTHORITY_REQUIRED → canonical seller renewal. This screen
        // only clears its own notifier error first (same ordering as the
        // email-verification gate above) so it is never re-presented.
        if (CommerceRestrictionPresenter.isRestrictionPresented(
          next.errorCode,
        )) {
          ref.read(checkoutNotifierProvider.notifier).clearError();
        }
        if (CommerceRestrictionPresenter.handle(
          context,
          errorCode: next.errorCode,
          actionDescription: context.l10n.commerceRestrictionActionCheckout,
        )) {
          return;
        }
        // QUOTE CHANGE: the backend refused the order because the disclosed
        // fee formula changed. Reload the current method list and let the buyer
        // review the new nominal; never re-submit automatically.
        if (next.errorCode == 'PAYMENT_METHOD_QUOTE_CHANGED') {
          ref.read(checkoutNotifierProvider.notifier).clearError();
          unawaited(_handlePaymentMethodQuoteChanged());
          return;
        }
        switch (failure) {
          case CheckoutFailure.pricingTokenExpired:
            _showTokenExpiredDialog();
          case CheckoutFailure.invalidPricingToken:
            _showOrderError(
              context.l10n.checkoutHonestyTokenInvalidTitle,
              suggestion: context.l10n.checkoutHonestyTokenInvalidBody,
            );
          case CheckoutFailure.productUnavailable:
            _showAvailabilityError(
              isOutOfStock: next.errorCode == 'OUT_OF_STOCK',
            );
          case CheckoutFailure.shippingInvalid:
          case CheckoutFailure.addressInvalid:
            _showOrderError(
              context.l10n.checkoutHonestyShippingAddressInvalidTitle,
              suggestion:
                  context.l10n.checkoutHonestyShippingAddressInvalidBody,
            );
          default:
            if (next.errorCode == 'NEGOTIATION_UNAVAILABLE') {
              _showOrderError(
                context.l10n.checkoutHonestyNegotiationUnavailableTitle,
                suggestion:
                    context.l10n.checkoutHonestyNegotiationUnavailableBody,
              );
            } else if (next.errorCode == 'AUCTION_UNAVAILABLE') {
              _showOrderError(
                context.l10n.checkoutHonestyAuctionUnavailableTitle,
                suggestion: context.l10n.checkoutHonestyAuctionUnavailableBody,
              );
            } else if (next.errorCode == 'NO_SHIPPING_OPTIONS') {
              // Phase 0 honesty: seller has not configured any shipping options
              // for this forSale. Canonical message + Hubungi Penjual CTA.
              _showShippingUnavailableError(code: 'NO_SHIPPING_OPTIONS');
            } else if (next.errorCode == 'SHIPPING_OPTION_UNAVAILABLE') {
              _showShippingUnavailableError(
                code: 'SHIPPING_OPTION_UNAVAILABLE',
              );
            } else {
              AppSnackBar.showError(
                context,
                checkoutFailureMessage(context.l10n, failure),
              );
            }
        }
        ref.read(checkoutNotifierProvider.notifier).clearError();
      }
    });

    // NAVIGATION GUARD: Prevent accidental back during order submission
    return PopScope(
      canPop: !_isSubmitting && !checkoutState.isCreatingOrder,
      child: Scaffold(
        // Lowest surface tone: the app palette equals this to the current
        // light/dark checkout background without any local branch.
        backgroundColor: colorScheme.surfaceContainerLowest,
        appBar: AppBar(
          title: Text(context.l10n.checkoutTitle),
          leading: IconButton(
            icon: Icon(Icons.arrow_back, semanticLabel: context.l10n.back),
            onPressed: () => Navigator.of(context).pop(),
          ),
        ),
        body: SingleChildScrollView(
          padding: const EdgeInsets.all(AppMetrics.p16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // AUCTION BID-WIN CONTEXT: winner-specific messaging — this is
              // the settlement-window completion of a won auction, framed as
              // "securing your victory".
              if (_isBidWin) _AuctionWinnerBanner(),

              // NEGOTIATION UX FIX: Show warning when checking out from negotiation
              // Negotiation acceptance does NOT reserve the product - checkout is required
              if (_isNegotiationCheckout) _NegotiationWarningBanner(),

              // STOCK WARNING: only an inventory listing has a stock pool to
              // warn about. Unique listings and Auction are individual items.
              if (_previewResult != null &&
                  !_hasShownStockWarning &&
                  _forSale?.inventoryModel == ForSaleInventoryModel.inventory)
                Padding(
                  padding: const EdgeInsets.only(bottom: AppMetrics.p16),
                  child: _StockWarningBanner(),
                ),

              // QUANTITY: the persistent inventory model — never the stock
              // value alone — decides whether the buyer may select a quantity.
              // Unique and Auction transactions stay internally quantity 1.
              if (!_isAuctionContext &&
                  _forSale?.inventoryModel ==
                      ForSaleInventoryModel.inventory) ...[
                if (_forSale!.stock > 1) ...[
                  _CheckoutQuantitySelector(
                    quantity: _selectedQuantity,
                    maximum: _forSale!.stock,
                    onMinus: () => _changeQuantity(-1),
                    onPlus: () => _changeQuantity(1),
                  ),
                  const SizedBox(height: 24),
                ] else if (_forSale!.stock == 1) ...[
                  _CheckoutStockInfo(stock: _forSale!.stock),
                  const SizedBox(height: 24),
                ],
              ],

              // 1. Product + quantity. Pricing readiness and the full
              //    calculation live in the bottom summary; this section only
              //    establishes WHAT is being bought plus the product facts
              //    (unit price / quantity / pre-discount subtotal).
              _ProductSummarySection(
                forSaleId: widget.forSaleId,
                isAuctionCheckout: _isAuctionContext,
                quantity: _selectedQuantity,
                previewResult: displayPreview,
                isNegotiationCheckout: _isNegotiationCheckout,
              ),

              const SizedBox(height: 24),

              // 2. Shipping Address Summary — canonical ONE-address summary
              // (caller-selected or primary); the full list only lives in
              // the AddressPickerSheet. The per-order recipient name + phone
              // are injected INSIDE this group (above the address card) so the
              // destination reads as one block.
              AddressSelectionSummary(
                key: const Key('checkout-address-section'),
                selectedAddressId: _selectedAddressId,
                onAddressSelected: _onAddressSelected,
                betweenHeaderAndAddress: [
                  // Per-order recipient contact: REQUIRED and explicit. The
                  // Form is the execution authority for the field validators;
                  // readiness (fed by the same controllers) is the CTA gate.
                  Form(
                    key: _contactFormKey,
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        AppTextField(
                          controller: _recipientNameController,
                          labelText: context.l10n.checkoutRecipientNameLabel,
                          isRequired: true,
                          hintText: context.l10n.checkoutRecipientNameHint,
                          prefixIcon: Icons.person_outline,
                          textCapitalization: TextCapitalization.words,
                          validator: (value) {
                            if (value == null || value.trim().isEmpty) {
                              return context.l10n.checkoutRecipientNameRequired;
                            }
                            return null;
                          },
                        ),
                        const SizedBox(height: 16),
                        AppTextField(
                          controller: _recipientPhoneController,
                          labelText: context.l10n.checkoutRecipientPhoneLabel,
                          isRequired: true,
                          hintText: context.l10n.checkoutRecipientPhoneHint,
                          prefixIcon: Icons.phone_outlined,
                          keyboardType: TextInputType.phone,
                          // Format authority stays the shared canonical phone
                          // contract; only the user-facing copy is Indonesian.
                          validator: (value) {
                            final violation = CanonicalPhoneValidator.failure(
                              value,
                            );
                            if (violation == null) return null;
                            return value == null || value.trim().isEmpty
                                ? context.l10n.checkoutRecipientPhoneRequired
                                : context.l10n.checkoutRecipientPhoneInvalid;
                          },
                        ),
                      ],
                    ),
                  ),
                ],
              ),

              const SizedBox(height: 24),

              // 3. Shipping options (address remains the prerequisite).
              // Shipping Option Picker — only for standard checkout (not negotiation)
              if (widget.shippingQuoteId == null)
                _ShippingSetupPickerSection(
                  key: const Key('checkout-shipping-section'),
                  deliveryOptions: _deliveryOptions,
                  productConfigured: _productShippingConfigured,
                  selectedOptionId: _selectedShippingOptionId,
                  isLoading: _isLoadingDeliveryOptions,
                  hasAddress: _selectedAddressId != null,
                  onSelected: _onShippingOptionSelected,
                  // Single chat channel: the picker CTA and the uncovered-area
                  // dialog both go through `_openChatWithSeller`.
                  onContactSeller: _openChatWithSeller,
                  errorMessage: _deliveryOptionsError,
                  onRetry: _loadDeliveryOptions,
                )
              else if (_isQuoteModePreview)
                _ShippingQuoteSection(
                  quote: _previewResult!.shippingQuote!,
                  addressMatches: _shippingQuoteAddressMatches,
                  selectedAddressLabel: _selectedAddress == null
                      ? null
                      : '${_selectedAddress!.city.name}, '
                            '${_selectedAddress!.province.name}',
                ),
              if (widget.shippingQuoteId == null || _isQuoteModePreview)
                const SizedBox(height: 24),

              // 4. Kode Promo — product-price authority, never waits for an
              //    address or shipping option. Placed after shipping options
              //    and immediately before the payment method.
              if (_supportsDiscounts())
                _DiscountSection(
                  sourceType: _isAuctionContext ? 'auction' : 'for_sale',
                  sourceId: _isAuctionContext
                      ? widget.auctionId!
                      : widget.forSaleId,
                  quantity: _selectedQuantity,
                  appliedResult: _appliedDiscountResult,
                  onValidationChanged: _handleDiscountValidation,
                ),
              if (_supportsDiscounts()) const SizedBox(height: 24),

              // 5. Metode pembayaran — creation-time binding checkouts only
              // (for_sale + auction buy-now). Bid-win orders are created
              // WITHOUT a method (Owner canonical).
              if (displayPreview != null && !_isBidWin)
                PaymentMethodTrigger(
                  label: context.l10n.checkoutPaymentMethodLabel,
                  selectedMethodCode: _selectedPaymentMethodCode,
                  selectedMethodDisplayName: selectedPaymentOption?.displayName,
                  isLoading: _isLoadingPaymentMethods,
                  hasMethods: _hasPreOrderPaymentMethods,
                  errorMessage: _paymentMethodsError,
                  onTap: _pickPaymentMethod,
                  onRetry: _loadPreOrderPaymentMethods,
                ),
              if (displayPreview != null && !_isBidWin)
                const SizedBox(height: 24),
              if (displayPreview != null && _isBidWin)
                _BidWinPaymentMethodNote(),
              if (displayPreview != null && _isBidWin)
                const SizedBox(height: 24),

              // 6. Notes for the seller — order input, never a pricing input.
              _NotesSection(notesController: _notesController),

              const SizedBox(height: 24),

              // 7. Ringkasan pembayaran lengkap — moved to the bottom so no
              //    total is presented before its components are known.
              _PaymentSummarySection(
                forSaleId: widget.forSaleId,
                isAuctionCheckout: _isAuctionContext,
                previewResult: displayPreview,
                readiness: readiness,
                onRefreshPricing: () => _fetchPreview(isManualRefresh: true),
                preOrderPricing: _hasFreshPreview && !_isBidWin
                    ? _preOrderPricing
                    : null,
                selectedMethodCode: _selectedPaymentMethodCode,
                bindsPaymentMethodAtCreation: !_isBidWin,
                quantity: _selectedQuantity,
                isNegotiationCheckout: _isNegotiationCheckout,
                suppressShippingPrerequisite: _shippingSelectionUnavailable,
                appliedDiscount: _appliedDiscountResult,
              ),
            ],
          ),
        ),
        bottomNavigationBar: _CheckoutBottomBar(
          isCreatingOrder: checkoutState.isCreatingOrder,
          isSubmitting: _isSubmitting,
          isReady: isPricingAvailable,
          finalPayableAmount: finalPayableAmount,
          onCreateOrder: _handleCreateOrder,
          isBidWin: _isBidWin,
        ),
      ),
    );
  }

  /// Schedules a preview refresh (debounced) for a REAL pricing-input change.
  ///
  /// Prerequisites are gated here: a preview can only be requested once the
  /// request could actually produce canonical pricing.
  void _schedulePreview() {
    // Cancel previous timer
    _previewDebounceTimer?.cancel();

    // Only preview if address is selected
    if (_selectedAddressId == null || _selectedAddressId!.isEmpty) {
      return;
    }

    // For standard checkout, also require shipping option selection
    if (widget.shippingQuoteId == null &&
        (_selectedShippingOptionId == null ||
            _selectedShippingOptionId!.isEmpty)) {
      return;
    }

    // Schedule preview after debounce
    _previewDebounceTimer = Timer(AppMotion.slow, () {
      _fetchPreview();
    });
  }

  /// Trigger preview when address selection changes
  void _onAddressSelected(AddressEntity address) {
    setState(() {
      _selectedAddress = address;
      _selectedAddressId = address.id;
      _selectedShippingOptionId = null;
      _deliveryOptions = [];
      _productShippingConfigured = true;
    });
    if (widget.shippingQuoteId == null) {
      _loadDeliveryOptions();
    } else {
      _schedulePreview();
    }
  }

  Future<void> _loadDeliveryOptions() async {
    if (_selectedAddress == null) return;
    final l10n = context.l10n;

    // Resolve the product ID for the delivery availability check.
    //
    // Auction path: productId is already in widget.productId (passed explicitly
    // from the auction detail buy-now CTA). Never use forSaleDetailProvider
    // with auction.id — that lookup returns null, blocking delivery options.
    //
    // For Sale path: productId is extracted from the forSale detail (existing behaviour).
    final String? productId;
    if (widget.auctionId != null && widget.auctionId!.isNotEmpty) {
      productId = widget.productId;
    } else {
      // The product detail may still be in flight on first open. Awaiting the
      // canonical future keeps the shipping/preview pipeline from dying on a
      // transient miss (previously: silent early return, no retry, no preview).
      ForSale? forSale;
      try {
        forSale = await ref.read(
          forSaleDetailProvider(widget.forSaleId).future,
        );
      } catch (_) {
        forSale = null;
      }
      if (!mounted) return;
      if (forSale == null) return;
      productId = forSale.productId;
    }

    setState(() {
      _isLoadingDeliveryOptions = true;
      _deliveryOptionsError = null;
    });
    try {
      final repo = ref.read(shippingRepositoryProvider);
      if (productId == null || productId.isEmpty) {
        if (!mounted) return;
        setState(() {
          _isLoadingDeliveryOptions = false;
          _deliveryOptions = [];
          _deliveryOptionsError = l10n.checkoutProductIdMissing;
        });
        AppSnackBar.showError(context, l10n.checkoutProductIdMissingShipping);
        return;
      }
      final result = await repo.checkDeliveryAvailability(
        CheckDeliveryRequest(
          productId: productId,
          // 2-digit / 4-digit BPS codes (address `Province.id` / `City.id`).
          provinceId: _selectedAddress!.province.id,
          cityId: _selectedAddress!.city.id,
        ),
      );
      if (!mounted) return;
      // A failed request is NOT an empty business result: keep the error so the
      // picker renders a retry affordance instead of the empty state.
      if (result.isError) {
        setState(() {
          _isLoadingDeliveryOptions = false;
          _deliveryOptions = [];
          _deliveryOptionsError =
              apiFailureMessage(context.l10n, result.error) ??
              result.error ??
              context.l10n.shippingOptionsLoadFailed;
        });
        return;
      }
      setState(() {
        final availability = result.data;
        _deliveryOptions = availability?.options ?? [];
        _productShippingConfigured = availability?.productConfigured ?? true;
        _deliveryOptionsError = null;
        _isLoadingDeliveryOptions = false;
        if (_deliveryOptions.length == 1) {
          _selectedShippingOptionId = _deliveryOptions.first.shippingSetupId;
          _schedulePreview();
        }
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _isLoadingDeliveryOptions = false;
        _deliveryOptions = [];
        _deliveryOptionsError = e.toString();
      });
    }
  }

  void _onShippingOptionSelected(String shippingOptionId) {
    setState(() {
      _selectedShippingOptionId = shippingOptionId;
    });
    _schedulePreview();
  }

  Future<void> _fetchPreview({bool isManualRefresh = false}) =>
      _checkoutFetchPreview(this, isManualRefresh: isManualRefresh);

  Future<void> _loadPreOrderPaymentMethods() =>
      _checkoutLoadPreOrderPaymentMethods(this);

  /// The selected method's option, from the canonical pre-order pricing.
  ///
  /// Gated on a CURRENT preview: a method list (and its final total) computed
  /// for a different/stale input set must never be displayed or submitted.
  PreOrderPaymentMethodOption? get _selectedPaymentOption =>
      _hasFreshPreview && !_isLoadingPaymentMethods
      ? _preOrderPricing?.optionFor(_selectedPaymentMethodCode)
      : null;

  /// Whether the loaded pre-order pricing offers at least one method.
  bool get _hasPreOrderPaymentMethods =>
      (_preOrderPricing?.methods ?? const []).isNotEmpty;

  /// Opens the canonical payment-method picker for the pre-order methods and
  /// stores the buyer's choice. Selection state stays owned by this screen —
  /// the picker only returns a `methodCode` (or null on dismissal).
  Future<void> _pickPaymentMethod() async {
    final l10n = context.l10n;
    final pricing = _preOrderPricing;
    if (pricing == null || pricing.methods.isEmpty) return;
    final code = await PaymentMethodPickerSheet.show(
      context,
      selectedMethodCode: _selectedPaymentMethodCode,
      methods: [
        for (final m in pricing.methods)
          PaymentMethodOption(
            methodCode: m.methodCode,
            displayName: m.displayName,
            buyerPaymentFeeAmount: m.buyerPaymentFeeAmount,
            totalPayableAmount: m.finalPayableAmount,
            feeDisclosure: m.feeDisclosure,
          ),
      ],
    );
    if (!mounted || code == null) return;

    // The picker was opened against a particular method list. If that list was
    // replaced while the sheet was open (preview input change / token refresh),
    // the returned code may no longer be offered. Never store a selection whose
    // fee/total is unknown: the buyer must choose from the CURRENT list.
    final currentPricing = _preOrderPricing;
    if (currentPricing == null || currentPricing.optionFor(code) == null) {
      setState(() => _selectedPaymentMethodCode = null);
      AppSnackBar.showError(
        context,
        l10n.checkoutSelectedPaymentMethodUnavailable,
      );
      return;
    }

    setState(() => _selectedPaymentMethodCode = code);
  }

  /// Starts the countdown timer for token expiry
  ///
  /// Also handles auto-refresh when token is near expiry to prevent
  /// disruption during checkout flow.
  void _startExpiryCountdown() {
    _expiryCountdownTimer?.cancel();
    // Token expiry authority is the SERVER `expires_at`, never a client
    // created_at + fixed-duration guess. A 30s tick is enough to drive
    // auto-regeneration and the (optional) countdown without rebuilding the
    // whole screen every second.
    _expiryCountdownTimer = Timer.periodic(const Duration(seconds: 30), (
      timer,
    ) {
      if (_previewResult?.expiresAt == null) {
        timer.cancel();
        return;
      }

      if (mounted) {
        setState(() {
          // Refresh countdown/expiry projection.
        });

        // AUTO REGENERATION: silently re-preview when the token is near expiry.
        // Only once per near-expiry cycle, and never during submission.
        if (isTokenNearExpiry &&
            !_isSubmitting &&
            !_isFetchingPreview &&
            !_hasAutoRefreshed) {
          _hasAutoRefreshed = true;
          _fetchPreview(isManualRefresh: false);
        }
      }
    });
  }

  /// Checks if the current pricing token is expired (server `expires_at`).
  bool _isTokenExpired() {
    final expiresAt = _previewResult?.expiresAt;
    if (expiresAt == null) return true;
    return DateTime.now().isAfter(expiresAt);
  }

  /// Checks if the pricing token is near expiry (less than 2 minutes remaining)
  ///
  /// When true, auto-refresh will be triggered to prevent token expiry
  /// during checkout flow.
  bool get isTokenNearExpiry {
    final remaining = _getTokenRemainingTime();
    if (remaining == null) return false;
    return remaining.inSeconds < 120;
  }

  /// Checks if promo discounts are supported for this checkout
  ///
  /// SOURCE GUARD: Promo discounts apply to forSale and auction checkout.
  /// Negotiation (private agreement) remains excluded.
  bool _supportsDiscounts() {
    return widget.negotiationId == null;
  }

  /// DISCOUNT HONESTY: Handler for the backend validation result.
  ///
  /// - Stores the backend-resolved product-price facts for display.
  /// - Re-requests preview so the pricing token carries the same discount code.
  /// - Clears the applied quote when validation failed/was cleared.
  void _handleDiscountValidation(DiscountValidationResult? result) {
    setState(() {
      _appliedDiscountResult = result;
    });

    // The discount code is a real pricing input: a new preview is required.
    _schedulePreview();
  }

  /// Gets remaining time until token expiry (server `expires_at`).
  Duration? _getTokenRemainingTime() {
    final expiresAt = _previewResult?.expiresAt;
    if (expiresAt == null) return null;
    if (DateTime.now().isAfter(expiresAt)) return Duration.zero;
    return expiresAt.difference(DateTime.now());
  }

  @override
  void dispose() {
    _previewDebounceTimer?.cancel();
    _expiryCountdownTimer?.cancel();
    _notesController.dispose();
    _recipientNameController.removeListener(_onRecipientContactChanged);
    _recipientPhoneController.removeListener(_onRecipientContactChanged);
    _recipientNameController.dispose();
    _recipientPhoneController.dispose();
    super.dispose();
  }

  Future<void> _handleCreateOrder() => _checkoutHandleCreateOrder(this);

  /// Backend rejected the order because the payment-fee quote changed after
  /// disclosure. Reload the CURRENT methods/total, tell the buyer to review the
  /// new nominal, and leave the CTA in their hands. Never resubmit the order.
  Future<void> _handlePaymentMethodQuoteChanged() async {
    final l10n = context.l10n;
    final previousMethodCode = _selectedPaymentMethodCode;
    await AppDialog.info(
      context: context,
      title: l10n.checkoutPaymentFeeChangedTitle,
      message: l10n.checkoutPaymentFeeChangedBody,
      closeLabel: l10n.checkoutReloadAction,
    );
    if (!mounted) return;

    await _loadPreOrderPaymentMethods();
    if (!mounted) return;

    if (_paymentMethodsError != null) {
      AppSnackBar.showError(context, l10n.checkoutPaymentMethodsReloadFailed);
      return;
    }
    if (previousMethodCode != null && _selectedPaymentMethodCode == null) {
      AppSnackBar.showInfo(
        context,
        l10n.checkoutSelectedPaymentMethodUnavailableShort,
      );
    }
  }

  /// Whether the backend rejected the order because the Shipping Quote is no
  /// longer usable. The family is owned by Shipping; checkout only forwards.
  bool _isShippingQuoteRejectionCode(String? code) =>
      code != null && code.startsWith('SHIPPING_QUOTE_');

  /// Honest recovery for an order-time Shipping Quote rejection.
  ///
  /// Expired/unavailable/not-found/mismatch → return to Chat and ask for a new
  /// quote. Address mismatch → pick a matching address (the quote is never
  /// rewritten to follow the buyer). Never offers a pricing refresh as the
  /// primary recovery, because a dead quote cannot be revived by refreshing.
  void _showShippingQuoteRejection(String code) {
    final l10n = context.l10n;
    final isAddressMismatch = code == api_codes.shippingQuoteAddressMismatch;
    final isExpired = code == api_codes.shippingQuoteExpired;
    final isNotFound = code == api_codes.shippingQuoteNotFound;
    final isMismatch = code == api_codes.shippingQuoteMismatch;

    final String title;
    final String message;
    if (isAddressMismatch) {
      title = l10n.checkoutQuoteAddressMismatchTitle;
      message = l10n.checkoutQuoteAddressMismatchBody;
    } else if (isExpired) {
      title = l10n.checkoutQuoteExpiredTitle;
      message = l10n.checkoutQuoteExpiredBody;
    } else if (isNotFound) {
      title = l10n.checkoutQuoteNotFoundTitle;
      message = l10n.checkoutQuoteNotFoundBody;
    } else if (isMismatch) {
      title = l10n.checkoutQuoteMismatchTitle;
      message = l10n.checkoutQuoteMismatchBody;
    } else {
      title = l10n.checkoutQuoteInvalidTitle;
      message = l10n.checkoutQuoteInvalidBody;
    }

    AppDialog.info(
      context: context,
      title: title,
      message: message,
      closeLabel: isAddressMismatch
          ? l10n.checkoutUnderstandAction
          : l10n.checkoutStayInCheckout,
      secondaryLabel: isAddressMismatch ? null : l10n.checkoutBackToChat,
      onSecondary: isAddressMismatch
          ? null
          : () => Navigator.of(context).maybePop(),
    );
  }

  /// Shows an error dialog with detailed error message and suggestion
  void _showOrderError(String title, {String? suggestion}) {
    if (!mounted) return;
    final l10n = context.l10n;
    AppDialog.info(
      context: context,
      title: title,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (suggestion != null) ...[
            Text(suggestion),
            const SizedBox(height: 16),
          ],
          Text(
            l10n.checkoutTryAgainPrompt,
            style: Theme.of(context).textTheme.bodyMedium,
          ),
        ],
      ),
      closeLabel: l10n.back,
      secondaryLabel: l10n.checkoutRefreshPrice,
      onSecondary: () => _fetchPreview(isManualRefresh: true),
    );
  }

  /// Shows an availability error dialog with UX honesty about first-come-first-served
  void _showAvailabilityError({required bool isOutOfStock}) {
    if (!mounted) return;
    final l10n = context.l10n;

    final title = isOutOfStock
        ? l10n.checkoutHonestyOutOfStockTitle
        : l10n.checkoutHonestyForSaleUnavailableTitle;

    final message = isOutOfStock
        ? l10n.checkoutHonestyOutOfStockBody
        : l10n.checkoutHonestyForSaleUnavailableBody;

    AppDialog.info(
      context: context,
      title: title,
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(message),
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.all(AppMetrics.p12),
            decoration: BoxDecoration(
              color: Theme.of(context).colorScheme.surfaceContainerHighest,
              borderRadius: BorderRadius.circular(AppShape.r8),
            ),
            child: Row(
              children: [
                Icon(
                  Icons.info_outline,
                  size: AppIconSize.inlineGlyph,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    l10n.checkoutHonestyFirstComeFirstServed,
                    style: context.typeRoles.bodyDense.copyWith(
                      color: Theme.of(context).colorScheme.onSurfaceVariant,
                      fontStyle: FontStyle.italic,
                    ),
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          Text(
            l10n.checkoutHonestyBrowseProducts,
            style: Theme.of(context).textTheme.bodyMedium,
          ),
        ],
      ),
      closeLabel: l10n.close,
      secondaryLabel: l10n.checkoutBackToForSale,
      onSecondary: () => Navigator.of(context).pop(),
    );
  }

  /// Phase 0: shows the uncovered-area / seller-not-configured dialog with a
  /// working "Hubungi Penjual" CTA. Title + body vary by [code]:
  ///   - SHIPPING_OPTION_UNAVAILABLE ? buyer address outside coverage.
  ///   - NO_SHIPPING_OPTIONS         ? seller never linked any options.
  void _showShippingUnavailableError({
    String code = 'SHIPPING_OPTION_UNAVAILABLE',
  }) {
    if (!mounted) return;

    final l10n = context.l10n;
    final isNoOptions = code == 'NO_SHIPPING_OPTIONS';
    final title = isNoOptions
        ? l10n.checkoutShippingNotConfiguredTitle
        : l10n.checkoutShippingOutOfCoverageTitle;
    final body = isNoOptions
        ? l10n.checkoutShippingNotConfiguredBody
        : l10n.checkoutShippingOutOfCoverageBody;

    AppDialog.info(
      context: context,
      title: title,
      message: body,
      closeLabel: l10n.close,
      secondaryLabel: l10n.checkoutContactSeller,
      onSecondary: _openChatWithSeller,
    );
  }

  /// Opens the canonical pre-order commerce chat with this forSale's seller.
  /// Used by the uncovered-area / seller-not-configured dialog CTA.
  ///
  /// Checkout is PRE-ORDER at this point, so `openOrderCommerceChat` (which
  /// links an order into the room) does not apply. The canonical pre-order
  /// authority is the Chat domain's `openCommerceChat`: it navigates into the
  /// pending-direct thread (addressed by seller id — opening never creates a
  /// room), carries this forSale as the canonical pending product attachment
  /// (sent only through the composer send icon) so the seller knows what the
  /// buyer is asking about, and enforces the guest boundary and the self-chat
  /// guard.
  ///
  /// Checkout MUST NOT resolve chat rooms or build chat routes itself: it owns
  /// no chat authority. Room-resolution failure at open time no longer exists
  /// (the conversation is created by the first accepted message); send-time
  /// failures surface inside the chat thread through the canonical error
  /// handling.
  Future<void> _openChatWithSeller() async {
    final l10n = context.l10n;
    // AUCTION CONTEXT: the checkout route carries the auction id in the
    // For Sale path slot. Chat must receive the Auction attachment, never a
    // For Sale lookup keyed by the auction id.
    if (_isAuctionContext) {
      Auction? auction;
      try {
        auction = await ref.read(
          auctionDetailProvider(widget.auctionId!).future,
        );
      } catch (_) {
        auction = null;
      }
      if (!mounted) return;
      if (auction == null || auction.sellerId.isEmpty) {
        AppSnackBar.showError(context, l10n.checkoutChatOpenFailed);
        return;
      }
      await openCommerceChat(
        context: context,
        ref: ref,
        attachment: PendingCommerceAttachment.auction(
          auctionId: auction.id,
          title: auction.title,
          imageUrl: auction.media.previewImageUrl,
          price: auction.currentBid,
        ),
        sellerId: auction.sellerId,
        draftMessage: l10n.checkoutUncoveredShippingDraft,
      );
      if (!mounted) return;
      await _loadDeliveryOptions();
      if (mounted) _schedulePreview();
      return;
    }

    final forSale = ref
        .read(forSaleDetailProvider(widget.forSaleId))
        .asData
        ?.value;
    final sellerId = forSale?.sellerId;

    if (forSale == null || sellerId == null || sellerId.isEmpty) {
      if (mounted) {
        AppSnackBar.showError(context, l10n.checkoutChatOpenFailed);
      }
      return;
    }

    await openCommerceChat(
      context: context,
      ref: ref,
      attachment: PendingCommerceAttachment.forSale(
        forSaleId: forSale.forSaleId,
        title: forSale.title,
        imageUrl: forSale.media.previewImageUrl,
        price: forSale.price.toInt(),
      ),
      sellerId: sellerId,
      // This entry point alone knows WHY the buyer is opening Chat (normal
      // shipping is unavailable for this destination), so it is the only one
      // allowed to pre-fill the shipping question. It is a draft, not a send.
      draftMessage: l10n.checkoutUncoveredShippingDraft,
    );
    if (!mounted) return;
    await _loadDeliveryOptions();
    if (mounted) _schedulePreview();
  }

  /// Shows dialog when pricing token has expired
  void _showTokenExpiredDialog() {
    if (!mounted) return;
    final l10n = context.l10n;
    AppDialog.info(
      context: context,
      title: l10n.checkoutTokenExpiredTitle,
      message: l10n.checkoutTokenExpiredBody,
      closeLabel: l10n.cancel,
      secondaryLabel: l10n.checkoutRefreshPrice,
      onSecondary: () => _fetchPreview(isManualRefresh: true),
      barrierDismissible: false,
    );
  }
}

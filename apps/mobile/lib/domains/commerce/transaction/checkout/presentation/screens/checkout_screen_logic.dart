part of 'checkout_screen_impl.dart';

Future<void> _checkoutFetchPreview(
  _CheckoutScreenState state, {
  bool isManualRefresh = false,
}) async {
  final productId = state.widget.productId;

  // Validate address is selected
  if (state._selectedAddressId == null || state._selectedAddressId!.isEmpty) {
    if (isManualRefresh && state.mounted) {
      AppSnackBar.showError(
        state.context,
        state.context.l10n.checkoutSelectAddressFirst,
      );
    }
    return;
  }

  if (productId == null || productId.isEmpty) {
    if (state.mounted) {
      state._updateState(() {
        state._previewError = state.context.l10n.checkoutProductIdUnavailable;
      });
    }
    if (isManualRefresh && state.mounted) {
      AppSnackBar.showError(
        state.context,
        state.context.l10n.checkoutProductIdUnavailable,
      );
    }
    return;
  }

  // CONCURRENCY GUARD: never run two preview requests at once, but never drop
  // an input change either. A request that arrives while one is in flight is
  // QUEUED and re-issued with the latest inputs when the current one completes
  // — the latest inputs always win.
  if (state._isFetchingPreview) {
    state._previewRefreshQueued = true;
    return;
  }

  // ForSale availability check applies only to the for-sale path.
  // For auction checkout (auctionId != null), the backend validates auction state.
  if (state.widget.auctionId == null) {
    // Await the canonical detail future: a transient cache miss must not kill
    // the preview pipeline silently (that produced an endless spinner).
    ForSale? forSale;
    try {
      forSale = await state.ref.read(
        forSaleDetailProvider(state.widget.forSaleId).future,
      );
    } catch (_) {
      forSale = null;
    }
    if (!state.mounted) return;

    if (forSale == null) {
      // No product authority → pricing cannot be computed. Fail closed into a
      // retryable readiness state instead of a permanent loading state.
      state._updateState(() {
        state._previewError = state.context.l10n.checkoutProductNotFound;
      });
      if (isManualRefresh) {
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutProductNotFound,
        );
      }
      return;
    }

    state._forSale = forSale;
    // QUANTITY AUTHORITY: only the persistent inventory model carries a
    // buyer-selected quantity. A unique listing is always one item, even if a
    // caller left a stale quantity value behind.
    if (forSale.inventoryModel != ForSaleInventoryModel.inventory) {
      state._selectedQuantity = 1;
    } else if (state._selectedQuantity > forSale.stock) {
      state._selectedQuantity = forSale.stock > 0 ? forSale.stock : 1;
    }

    if (!forSale.isAvailable) {
      state._updateState(() {
        state._previewError = state.context.l10n.checkoutProductUnavailable;
      });
      if (isManualRefresh) {
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutProductUnavailable,
        );
      }
      return;
    }
  }

  // CONCURRENCY GUARD: Set fetching flag
  state._isFetchingPreview = true;
  // Clear previous error when starting new fetch
  if (state.mounted) {
    state._updateState(() {
      state._previewError = null;
    });
  }

  // Canonical preview inputs. This is the SAME builder that produces the
  // request signature, so "what was requested" and "what is current" can never
  // drift apart. Only fields that actually determine backend pricing are
  // carried: notes are an ORDER-CREATION input (they never reach
  // POST /pricing/preview), so they must not invalidate a preview.
  final previewParams = state._buildPreviewParams();

  // R1 — CANONICAL PREVIEW RESOLUTION.
  //
  // Two defects lived here and both had the same symptom (checkout stuck on
  // "Memuat harga", `_previewResult` never populated, "Buat Pesanan"
  // permanently disabled):
  //
  // 1. The provider family KEY IS BUILT FROM THE CURRENT INPUTS, so a request
  //    starts in AsyncLoading. Reading it without awaiting returned AsyncLoading
  //    forever and `hasValue` stayed false.
  // 2. `provider.future` must never be awaited on a provider that Riverpod may
  //    auto-retry: the retry loop keeps the future pending, so a real backend
  //    failure was indistinguishable from a slow request. The preview boundary
  //    therefore disables auto-retry (see `orderPreviewProvider`), which makes
  //    the awaited future settle on both outcomes — data OR a real error.
  //
  // The request is also issued via `refresh`: a preview is a backend price
  // SNAPSHOT, not a cached answer, so every fetch must reach the canonical
  // boundary. (Re-reading a cached result would keep an expired token alive and
  // would reset the expiry countdown without a new token behind it.)
  final requestSignature = state._buildCheckoutSignature();

  try {
    final previewResult = await state.ref.refresh(
      orderPreviewProvider(previewParams).future,
    );
    if (!state.mounted) return;

    // R1.1 — STALE / OUT-OF-ORDER PROTECTION.
    //
    // If the preview inputs changed while this request was in flight, this
    // result no longer describes what the buyer is looking at. It MUST be
    // discarded (never applied, never submitted) and a refresh must be
    // queued so the latest inputs win — no silently dropped refresh.
    if (requestSignature != state._buildCheckoutSignature()) {
      state._previewRefreshQueued = true;
      return;
    }

    state._updateState(() {
      state._previewResult = previewResult;
      state._previewSignature = requestSignature;
      // The previous token's method list must never survive into this token:
      // its fee/total belonged to a different pricing snapshot. Clearing it
      // here closes the window between "new preview applied" and "new methods
      // loaded" where a stale total could be rendered.
      state._preOrderPricing = null;
      // SYNC / CLEAR THE APPLIED PROMO. The preview is the authoritative money
      // snapshot: if it no longer applies a discount, the old success card must
      // not survive; if it does, its P/D/PD values replace the validation-time
      // numbers so the promo card and the payment summary agree.
      final applied = state._appliedDiscountResult;
      if (applied != null) {
        if (previewResult.discountAmount > 0) {
          state._appliedDiscountResult = applied.withPricing(
            unitPrice: applied.unitPrice,
            quantity: state._selectedQuantity,
            subtotal: previewResult.pricing.subtotal.round(),
            discountAmount: previewResult.discountAmount.round(),
            discountedProductAmount: previewResult.discountedProductAmount
                .round(),
          );
        } else {
          state._appliedDiscountResult = null;
        }
      }
      // Reset auto-refresh flag since we have a fresh token
      state._hasAutoRefreshed = false;
      // **STOCK WARNING UX FIX 2:** Mark stock warning as shown after first successful preview
      state._hasShownStockWarning = true;
    });

    // EXACT BUY KYC PREFLIGHT: the pricing token is the authoritative
    // buyer_funded_base_amount (PD + S, fee excluded). Evaluate it immediately
    // so a buyer who cannot continue is told before filling the order form.
    await _checkoutEvaluatePurchaseKYC(state, previewResult.pricingToken);

    // Start countdown timer
    state._startExpiryCountdown();

    // Canonical pre-order payment pricing for the fresh token: the buyer must
    // be able to choose a method and see the final total BEFORE "Buat Pesanan".
    await _checkoutLoadPreOrderPaymentMethods(state);

    if (isManualRefresh && state.mounted) {
      AppSnackBar.showSuccess(
        state.context,
        state.context.l10n.checkoutPriceUpdated,
      );
    }
  } catch (e) {
    // TRUTHFUL FAILURE: the readiness projection turns this into an
    // actionable retry state instead of a permanent spinner.
    if (state.mounted) {
      state._updateState(() {
        state._previewError = e.toString();
        // A failed authoritative calculation cannot keep a promo success state.
        state._appliedDiscountResult = null;
      });
      // Show error only on manual refresh
      if (isManualRefresh) {
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutPriceRefreshFailed,
        );
      }
    }
  } finally {
    // CONCURRENCY GUARD: always release the in-flight lock, then honor a
    // queued refresh so no input change is silently dropped.
    if (state.mounted) {
      state._updateState(() {
        state._isFetchingPreview = false;
      });
    }
    final shouldRefreshQueued = state._previewRefreshQueued;
    state._previewRefreshQueued = false;
    if (shouldRefreshQueued &&
        state.mounted &&
        state._previewSignature != state._buildCheckoutSignature()) {
      // The queued refresh came from a real pricing-input change, so re-issue
      // the request with the latest inputs. The latest result wins.
      await _checkoutFetchPreview(state);
    }
  }
}

/// Loads the canonical PRE-ORDER payment pricing for the currently applied
/// pricing token. Backend is the sole fee authority; the client only stores the
/// options and the buyer's selection.
///
/// INVARIANT: this only runs for a CURRENT preview (matching inputs, unexpired
/// token). Any input change clears it, so a stale token's method list can never
/// be shown or submitted.
Future<void> _checkoutLoadPreOrderPaymentMethods(
  _CheckoutScreenState state,
) async {
  // Every call supersedes every earlier in-flight request. Only the latest
  // request may commit, so an out-of-order response can never overwrite the
  // pricing of a newer token.
  final requestId = ++state._paymentMethodsRequestId;

  // BID-WIN: no pre-order method selection exists (Owner canonical — the
  // winner binds a method at Order Detail via the first payment). Nothing to
  // load, no fee to fold in.
  if (state._isBidWin) {
    if (state.mounted) {
      state._updateState(() {
        state._preOrderPricing = null;
        state._selectedPaymentMethodCode = null;
        state._paymentMethodsError = null;
        state._isLoadingPaymentMethods = false;
      });
    }
    return;
  }

  final token = state._previewResult?.pricingToken;

  if (token == null || token.isEmpty || !state._hasFreshPreview) {
    if (state.mounted) {
      state._updateState(() {
        state._preOrderPricing = null;
        state._selectedPaymentMethodCode = null;
        state._paymentMethodsError = null;
        state._isLoadingPaymentMethods = false;
      });
    }
    return;
  }

  state._updateState(() {
    state._isLoadingPaymentMethods = true;
    state._paymentMethodsError = null;
  });

  // A response applies only while it is the latest request AND belongs to the
  // token currently applied to the screen. This closes the race where methods
  // for preview A resolve after preview B has already been applied.
  bool isCurrent() =>
      requestId == state._paymentMethodsRequestId &&
      token == state._previewResult?.pricingToken &&
      state._hasFreshPreview;

  try {
    final repo = state.ref.read(paymentRepositoryProvider);
    final result = await repo.getPreOrderPaymentPricing(token);
    if (!state.mounted || !isCurrent()) return;

    result.fold(
      (error) {
        state._updateState(() {
          state._isLoadingPaymentMethods = false;
          state._preOrderPricing = null;
          state._selectedPaymentMethodCode = null;
          state._paymentMethodsError = error;
        });
      },
      (pricing) {
        // Keep the buyer's selection only while the CURRENT list still offers
        // it. There is NO silent "first method" default: choosing a payment
        // method is the buyer's decision, and until they choose, the final
        // payable is unknown and the CTA stays gated by readiness.
        final stillValid = pricing.methods.any(
          (m) => m.methodCode == state._selectedPaymentMethodCode,
        );
        final selected = stillValid ? state._selectedPaymentMethodCode : null;
        state._updateState(() {
          state._isLoadingPaymentMethods = false;
          state._paymentMethodsError = null;
          state._preOrderPricing = pricing;
          state._selectedPaymentMethodCode = selected;
        });
      },
    );
  } catch (e) {
    if (!state.mounted || !isCurrent()) return;
    state._updateState(() {
      state._isLoadingPaymentMethods = false;
      state._preOrderPricing = null;
      state._selectedPaymentMethodCode = null;
      state._paymentMethodsError = e.toString();
    });
  }
}

/// Read-only Buy KYC preflight for the EXACT preview amount.
///
/// The backend is the only authority. The client sends source identity, quantity
/// and the pricing token — never a price, threshold, or cached KYC status. If
/// the backend says KYC is required, the checkout action is blocked until the
/// user explicitly retries after verification. Transport/infrastructure
/// failures are never treated as KYC; the order-creation and completion gates
/// remain the final authority.
Future<void> _checkoutEvaluatePurchaseKYC(
  _CheckoutScreenState state,
  String? token,
) async {
  if (token == null || token.isEmpty) return;
  if (state._kycPreflightToken == token) return;
  state._kycPreflightToken = token;

  final isAuction =
      state.widget.auctionId != null && state.widget.auctionId!.isNotEmpty;
  try {
    final result = await state.ref
        .read(orderRepositoryProvider)
        .purchasePreflight(
          PurchasePreflightParams(
            sourceType: isAuction ? 'auction' : 'for_sale',
            sourceId: isAuction
                ? state.widget.auctionId!
                : state.widget.forSaleId,
            quantity: state._selectedQuantity,
            negotiationId: state.widget.negotiationId,
            pricingToken: token,
          ),
        );
    if (!state.mounted) return;
    if (result.isError || result.data == null) return;

    final required = result.data!.kycRequired;
    if (state._kycBlocked != required) {
      state._updateState(() => state._kycBlocked = required);
    }
    if (required) {
      await KycRequiredPresenter.presentRequired(
        state.context,
        action: KycRequiredAction.buy,
      );
    }
  } catch (_) {
    // Advisory only: the mutation gates still decide.
  }
}

Future<void> _checkoutHandleCreateOrder(_CheckoutScreenState state) async {
  final productId = state.widget.productId;

  // IMMEDIATE SUBMIT LOCK: Prevent double-tap synchronously
  if (state._isSubmitting) return;

  // BACKEND PREFLIGHT BLOCK: the exact authoritative amount requires KYC.
  if (state._kycBlocked) {
    await KycRequiredPresenter.presentRequired(
      state.context,
      action: KycRequiredAction.buy,
    );
    return;
  }

  // RECIPIENT CONTACT: REQUIRED and explicit. The CTA is already disabled by
  // readiness while either value is missing/invalid; this guard is the
  // defense-in-depth that also PAINTS the field errors (the Form is the only
  // execution authority for validators).
  if (!(state._contactFormKey.currentState?.validate() ?? false)) return;

  state._isSubmitting = true;

  try {
    // ForSale validation applies only to the for-sale path.
    // For auction checkout (auctionId != null), backend validates auction state
    // and seller authority — Guard 6 still rejects inactive sellers.
    if (state.widget.auctionId == null) {
      ForSale? forSale;
      try {
        forSale = await state.ref.read(
          forSaleDetailProvider(state.widget.forSaleId).future,
        );
      } catch (_) {
        forSale = null;
      }
      if (!state.mounted) return;

      if (forSale == null) {
        state._showOrderError(
          state.context.l10n.checkoutProductNotFound,
          suggestion: state.context.l10n.checkoutSelectAnotherProduct,
        );
        return;
      }

      if (!forSale.isAvailable) {
        state._showOrderError(
          state.context.l10n.checkoutProductUnavailable,
          suggestion: state.context.l10n.checkoutProductUnavailableBody,
        );
        return;
      }

      // SELLER TRUST GATE: Block checkout when seller subscription expired.
      // Backend Guard 6 also rejects, but this gives a specific user-facing message
      // instead of a generic "order creation failed" error.
      if (forSale.sellerTrustLifecycle != ContentLifecycle.active) {
        state._showOrderError(
          state.context.l10n.checkoutSellerInactive,
          suggestion: state.context.l10n.checkoutSellerInactiveBody,
        );
        return;
      }
    }

    // STRICT VALIDATION: Validate forSaleId first
    if (state.widget.forSaleId.isEmpty) {
      state._showOrderError(
        state.context.l10n.checkoutForSaleInvalid,
        suggestion: state.context.l10n.checkoutSelectAnotherProduct,
      );
      return;
    }

    // READINESS GATE — the single authority for "may this order be created?".
    //
    // This replaces the ad-hoc product/address/shipping/preview/token checks
    // with one truthful projection: prerequisites, preview presence, preview
    // IDENTITY (current inputs), token expiry and token usability. A pricing
    // token from a preview that no longer matches the current inputs can never
    // be submitted, and a permanently loading preview can never masquerade as
    // "almost ready".
    final readiness = state._readiness;
    switch (readiness) {
      case CheckoutReadiness.ready:
        break;
      case CheckoutReadiness.missingProduct:
        state._showOrderError(
          state.context.l10n.checkoutProductIdUnavailableTitle,
          suggestion: state.context.l10n.checkoutProductIdUnavailableBody,
        );
        return;
      case CheckoutReadiness.missingAddress:
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutSelectAddressFirst,
        );
        return;
      case CheckoutReadiness.missingRecipientName:
      case CheckoutReadiness.missingRecipientPhone:
      case CheckoutReadiness.invalidRecipientPhone:
        AppSnackBar.showError(
          state.context,
          checkoutReadinessMessage(state.context.l10n, readiness),
        );
        return;
      case CheckoutReadiness.missingShipping:
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutSelectShippingFirst,
        );
        return;
      case CheckoutReadiness.loading:
        state._showOrderError(
          state.context.l10n.checkoutPriceNotLoadedTitle,
          suggestion: state.context.l10n.checkoutPriceNotLoadedBody,
        );
        return;
      case CheckoutReadiness.error:
      case CheckoutReadiness.stale:
      case CheckoutReadiness.paymentMethodsError:
      case CheckoutReadiness.paymentMethodsUnavailable:
        state._showOrderError(
          checkoutReadinessTitle(state.context.l10n, readiness),
          suggestion: checkoutReadinessMessage(state.context.l10n, readiness),
        );
        return;
      case CheckoutReadiness.expired:
        state._showTokenExpiredDialog();
        return;
      case CheckoutReadiness.loadingPaymentMethods:
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutPaymentMethodLoading,
        );
        return;
      case CheckoutReadiness.missingPaymentMethod:
        AppSnackBar.showError(
          state.context,
          state.context.l10n.checkoutSelectPaymentMethod,
        );
        return;
      case CheckoutReadiness.shippingQuoteUnavailable:
      case CheckoutReadiness.shippingQuoteAddressMismatch:
        state._showOrderError(
          checkoutReadinessTitle(state.context.l10n, readiness),
          suggestion: checkoutReadinessMessage(state.context.l10n, readiness),
        );
        return;
    }

    final notifier = state.ref.read(checkoutNotifierProvider.notifier);

    // SUBMISSION SNAPSHOT: capture the buyer's financial intent ONCE, before
    // the order is built. Method-binding checkouts guarantee a CURRENTLY
    // offered method is selected (readiness resolves the option from the
    // applied pricing), so the submitted code is exactly the one whose fee and
    // final total are displayed. Bid-win submits NO method — the backend
    // rejects one on bid-win creation; Order Detail binds the first payment's
    // method.
    final submittedPaymentOption = state._isBidWin
        ? null
        : state._selectedPaymentOption;
    final submittedPaymentMethodCode = submittedPaymentOption?.methodCode;
    final submittedPaymentMethodQuoteVersion =
        submittedPaymentOption?.quoteVersion;

    final request = CheckoutRequest(
      productId: productId,
      forSaleId: state.widget.forSaleId,
      quantity: state._selectedQuantity,
      notes: state._notesController.text.trim().isEmpty
          ? null
          : state._notesController.text.trim(),
      addressId: state._selectedAddressId!,
      // Guaranteed by readiness == ready (current + unexpired + usable token).
      pricingToken: state._previewResult!.pricingToken!,
      // Guaranteed by readiness == ready: a method is selected and its final
      // amount is known. The backend binds this method to the order.
      paymentMethodCode: submittedPaymentMethodCode,
      // Binds the order to the exact fee-configuration version disclosed by
      // the picker. If admin changed the fee after disclosure, backend rejects.
      paymentMethodQuoteVersion: submittedPaymentMethodQuoteVersion,
      // Pass commerce context through to order creation
      auctionId: state.widget.auctionId,
      negotiationId: state.widget.negotiationId,
      shippingQuoteId: state.widget.shippingQuoteId,
      shippingOptionId: state.widget.shippingQuoteId == null
          ? state._selectedShippingOptionId
          : null,
      // Recipient contact: REQUIRED and explicit (Owner canonical). Both
      // values are guaranteed non-empty by readiness + Form validation; they
      // are sent on every order-creation path (For Sale, auction buy-now,
      // auction bid-win, negotiation) — the backend has no fallback.
      recipientName: state._recipientNameController.text.trim(),
      recipientPhone: state._recipientPhoneController.text.trim(),
    );

    // -----------------------------------------------------------
    // CREATE ORDER (POST /orders → returns the created Order)
    // -----------------------------------------------------------
    final orderResponse = await notifier.createOrder(request);

    if (orderResponse == null || !state.mounted) return;

    // MUTATION BOUNDARY: the buyer's order lists were read before this order
    // existed. Invalidate the canonical order surfaces so the new order is
    // visible when they are shown again instead of a pre-checkout snapshot.
    reconcileOrderStateFromWidget(state.ref, orderId: orderResponse.orderId);

    // ORDER CREATED. Order creation and payment initiation are SEPARATE
    // lifecycles: Checkout owns ONLY the order and NEVER auto-initiates a
    // payment. The created order is handed to the canonical Order Detail
    // surface, which shows the order status and owns the "Bayar Sekarang"
    // action (the backend decision action) plus its own recovery.
    //
    // `pushReplacement` swaps Checkout for Order Detail so Back returns to the
    // origin (forSale / chat), never to a spent Checkout.
    state.context.pushReplacement(
      RoutePaths.orderDetailPath(orderResponse.orderId),
    );
  } finally {
    // Always reset submit lock, even on error
    if (state.mounted) {
      state._isSubmitting = false;
    }
  }
}

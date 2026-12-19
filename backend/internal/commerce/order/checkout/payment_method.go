package checkout

import (
	"context"
	"fmt"

	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	paymentmethodEntity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodRepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	pricingTokenEntity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ResolvePaymentMethodForToken resolves the buyer-selected canonical payment
// method and writes the backend-computed fee + method class onto the snapshot.
// It is used inside a caller-owned local read transaction; it never accepts
// client-supplied amounts.
func ResolvePaymentMethodForToken(
	ctx context.Context,
	tx db.Tx,
	repo *paymentmethodRepo.PaymentMethodRepository,
	methodCode, quoteVersion string,
	token *pricingTokenEntity.PricingToken,
	snapshot *orderApp.PricingSnapshot,
) error {
	if repo == nil {
		return fmt.Errorf("payment method repository not configured")
	}
	if methodCode == "" {
		return fmt.Errorf("payment_method_code is required")
	}
	if quoteVersion == "" {
		return ErrPaymentMethodQuoteVersionRequired
	}
	method, err := repo.GetByCode(ctx, tx, methodCode)
	if err != nil {
		return fmt.Errorf("invalid payment method %q: %w", methodCode, err)
	}
	if !method.Enabled {
		return fmt.Errorf("payment method is disabled: %s", methodCode)
	}
	if method.ConfigVersion() != quoteVersion {
		return ErrPaymentMethodQuoteChanged
	}
	fee, err := paymentmethodEntity.CalculateFee(token.EscrowAmount, *method)
	if err != nil {
		return fmt.Errorf("failed to calculate payment fee for %q: %w", methodCode, err)
	}
	snapshot.ServiceFeeAmount = fee
	snapshot.TotalPayableAmount = token.EscrowAmount.Add(fee)
	snapshot.PaymentMethod = orderApp.PaymentMethodClassForCode(method.Code)
	return nil
}

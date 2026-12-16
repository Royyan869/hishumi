package shared

import (
	"context"

	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepo "github.com/hishumi/backend/internal/identity/address/repository"
	"github.com/hishumi/backend/pkg/db"
)

// PublicSellerOrigin resolves the buyer-facing origin summary ("City,
// Province") for one commerce detail.
//
// DELEGATION: the resolution rule itself lives ONCE, on the address domain
// (identity/address/repository.ResolvePublicOrigin) — the same function the
// public profile calls — so a seller's commerce detail card and that seller's
// profile can never show different origins. The detail carries no origin
// address of its own: every product uses the seller account's primary address.
//
// Missing truth degrades to "" (the line is HIDDEN, never fabricated) and an
// unresolvable address never fails the read that carries it.
func PublicSellerOrigin(
	ctx context.Context,
	tx db.Tx,
	repos addressRepo.AddressRepository,
	product *productEntity.Product,
) string {
	if repos == nil || product == nil {
		return ""
	}

	return addressRepo.ResolvePublicOrigin(ctx, tx, repos, product.SellerID)
}

// PublicSellerMapLocation resolves the map location the seller EXPLICITLY
// chose to share, or nil.
//
// DELEGATION: the rule lives ONCE on the address domain
// (identity/address/repository.ResolvePublicMapLocation) — the same resolver the
// public profile uses — so a seller card and that seller's profile can never
// expose different pins. It is a DIFFERENT concept from the origin line: the
// origin is redacted text, this is a clickable pin that exists only on opt-in.
func PublicSellerMapLocation(
	ctx context.Context,
	tx db.Tx,
	repos addressRepo.AddressRepository,
	product *productEntity.Product,
) *addressEntity.PublicMapLocation {
	if repos == nil || product == nil {
		return nil
	}

	return addressRepo.ResolvePublicMapLocation(ctx, tx, repos, product.SellerID)
}

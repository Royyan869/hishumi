package http

import (
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	identityusername "github.com/hishumi/backend/internal/identity/username"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// forSaleSellerProjection is the For Sale-local seller identity
// projection.
//
// It keeps the user-identity axis and seller-business axis separate while
// avoiding any synthetic username fallback.
type forSaleSellerProjection struct {
	Author   publiccard.UserCard
	Seller   publiccard.SellerCard
	FarmName string
}

func buildForSaleSellerProjection(
	sellerID uuid.UUID,
	username string,
	avatarURL string,
	farmName string,
	accountStatus string,
	isDeleted bool,
	subscriptionStatus string,
	tier string,
) (forSaleSellerProjection, bool) {
	if sellerID == uuid.Nil {
		return forSaleSellerProjection{}, false
	}

	normalizedUsername := identityusername.Normalize(username)
	normalizedFarmName := strings.TrimSpace(farmName)
	var normalizedAvatar *string
	if a := strings.TrimSpace(avatarURL); a != "" {
		normalizedAvatar = mediaresolve.ResolveOptional(&a)
	}

	userLifecycle := string(viewercontext.PublicLifecycleStateUnavailable)
	sellerLifecycle := string(viewercontext.CoarsenSellerTrust(subscriptionStatus))

	if normalizedUsername != "" && identityusername.ValidateFormat(normalizedUsername) == nil {
		coarsenedLifecycle := viewercontext.CoarsenLifecycle(accountStatus, isDeleted)
		if coarsenedLifecycle == viewercontext.PublicLifecycleStateActive {
			userLifecycle = string(coarsenedLifecycle)

			user := publiccard.UserCard{
				ID:       sellerID,
				Username: normalizedUsername,
			}
			if normalizedAvatar != nil {
				user.AvatarURL = normalizedAvatar
			}
			user.Lifecycle = lifecyclePtr(userLifecycle)

			seller := publiccard.SellerCard{
				User: user,
			}
			if normalizedAvatar != nil {
				seller.AvatarURL = normalizedAvatar
			}
			if normalizedFarmName != "" {
				seller.FarmName = &normalizedFarmName
			}
			seller.Lifecycle = lifecyclePtr(sellerLifecycle)
			seller.Tier = publiccard.GatedSellerTier(tier, userLifecycle, sellerLifecycle)

			return forSaleSellerProjection{
				Author:   user,
				Seller:   seller,
				FarmName: normalizedFarmName,
			}, true
		}
	}

	unavailable := string(viewercontext.PublicLifecycleStateUnavailable)
	user := publiccard.UserCard{
		ID:        sellerID,
		Username:  "",
		Lifecycle: &unavailable,
	}
	seller := publiccard.SellerCard{
		User: user,
	}
	if normalizedFarmName != "" {
		seller.FarmName = &normalizedFarmName
		seller.Lifecycle = lifecyclePtr(sellerLifecycle)
	} else {
		seller.Lifecycle = &unavailable
	}
	seller.Tier = publiccard.GatedSellerTier(tier, unavailable, sellerLifecycle)

	return forSaleSellerProjection{
		Author:   user,
		Seller:   seller,
		FarmName: normalizedFarmName,
	}, true
}

func lifecyclePtr(lifecycle string) *string {
	if lifecycle == "" {
		return nil
	}
	v := lifecycle
	return &v
}

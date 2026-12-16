package application

import (
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
)

// wireTestBlockGuard attaches the canonical (real, stateless) social block
// authority to a test AuctionService, exactly as production wires it. Tests
// that place no blocks observe no behavior change; block-enforcement tests
// insert real user_blocks rows. Unit tests that must not depend on the
// relationship authority use allowBlockAuthorityStub instead.
func wireTestBlockGuard(svc *AuctionService) *AuctionService {
	svc.SetBlockGuard(socialRepo.NewSocialRepository())
	return svc
}

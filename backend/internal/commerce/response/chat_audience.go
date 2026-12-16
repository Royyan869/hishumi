package response

import (
	"github.com/google/uuid"
	forSaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
)

// ChatAudienceInput contains persisted room and For Sale identity facts only.
type ChatAudienceInput struct {
	ViewerID         uuid.UUID
	RoomType         string
	ParticipantA     uuid.UUID
	ParticipantB     uuid.UUID
	SellerID         uuid.UUID
	RecipientBuyerID *uuid.UUID
	Visibility       forSaleEntity.ForSaleVisibility
}

// EvaluateChatAudience is the single Chat room-audience policy for For Sale.
// It deliberately evaluates no protected listing projection.
func EvaluateChatAudience(in ChatAudienceInput) bool {
	if in.ViewerID == uuid.Nil || (in.ViewerID != in.ParticipantA && in.ViewerID != in.ParticipantB) {
		return false
	}
	if in.Visibility == forSaleEntity.ForSaleVisibilityPublic {
		return true
	}
	if in.Visibility != forSaleEntity.ForSaleVisibilityPrivate || in.RoomType != "direct" || in.RecipientBuyerID == nil {
		return false
	}
	return (in.ParticipantA == in.SellerID && in.ParticipantB == *in.RecipientBuyerID) ||
		(in.ParticipantB == in.SellerID && in.ParticipantA == *in.RecipientBuyerID)
}

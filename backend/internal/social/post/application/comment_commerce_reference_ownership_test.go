package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/internal/social/post/entity"
	commentrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
)

type commerceRefOwnershipAuctionValidator struct {
	auction *auctionEntity.Auction
}

func (v commerceRefOwnershipAuctionValidator) GetAuction(context.Context, db.Tx, uuid.UUID) (*auctionEntity.Auction, error) {
	return v.auction, nil
}

type commerceRefOwnershipVisibility struct {
	post *entity.Post
}

func (v commerceRefOwnershipVisibility) GetPostVisibleToViewer(context.Context, db.Tx, uuid.UUID, uuid.UUID) (*entity.Post, error) {
	return v.post, nil
}

type commerceRefOwnershipValidator struct{}

func (commerceRefOwnershipValidator) ValidatePublicReference(context.Context, db.Tx, commerceResponse.ResourceType, uuid.UUID) error {
	return nil
}

type commerceRefOwnershipCommentRepo struct {
	commentrepo.CommentRepository
	created []*entity.Comment
}

func (r *commerceRefOwnershipCommentRepo) Create(_ context.Context, _ db.Tx, comment *entity.Comment) error {
	r.created = append(r.created, comment)
	return nil
}

func newCommerceRefOwnershipService(
	repo *commerceRefOwnershipCommentRepo,
	post *entity.Post,
	auction *auctionEntity.Auction,
) *CommentService {
	svc := NewCommentService(
		nil,
		repo,
		nil,
		commerceRefOwnershipAuctionValidator{auction: auction},
		commerceRefOwnershipVisibility{post: post},
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	svc.SetCommerceReferenceValidator(commerceRefOwnershipValidator{})
	return svc
}

func TestAddCommerceReferenceComment_AuctionOwner_IsPersisted(t *testing.T) {
	callerID := uuid.New()
	auctionID := uuid.New()
	postID := uuid.New()
	repo := &commerceRefOwnershipCommentRepo{}
	svc := newCommerceRefOwnershipService(
		repo,
		&entity.Post{ID: postID, AuthorID: uuid.New(), Status: entity.StatusActive},
		&auctionEntity.Auction{ID: auctionID, SellerID: callerID},
	)

	comment, err := svc.AddCommerceReferenceComment(context.Background(), nil, callerID, CommerceReferenceInput{
		TargetID:     postID,
		ResourceType: entity.ResourceTypeAuction,
		ResourceID:   auctionID,
	}, "")
	require.NoError(t, err)
	require.NotNil(t, comment)
	require.Equal(t, entity.CommentTypeCommerceReference, comment.Type)
	require.NotNil(t, comment.Reference)
	require.Equal(t, auctionID.String(), comment.Reference.TargetID)
	require.Len(t, repo.created, 1)
}

func TestAddCommerceReferenceComment_AuctionNotOwned_IsRejectedBeforePersist(t *testing.T) {
	callerID := uuid.New()
	ownerID := uuid.New()
	auctionID := uuid.New()
	postID := uuid.New()
	repo := &commerceRefOwnershipCommentRepo{}
	svc := newCommerceRefOwnershipService(
		repo,
		&entity.Post{ID: postID, AuthorID: uuid.New(), Status: entity.StatusActive},
		&auctionEntity.Auction{ID: auctionID, SellerID: ownerID},
	)

	comment, err := svc.AddCommerceReferenceComment(context.Background(), nil, callerID, CommerceReferenceInput{
		TargetID:     postID,
		ResourceType: entity.ResourceTypeAuction,
		ResourceID:   auctionID,
	}, "")
	require.Error(t, err)
	require.True(t, errors.Is(err, entity.ErrResourceNotOwned))
	require.Nil(t, comment)
	require.Empty(t, repo.created)
}

func TestNormalCommentOperationFingerprint_IncludesMedia(t *testing.T) {
	svc := &CommentService{}
	actorID := uuid.New()
	postID := uuid.New()
	mediaA := []CommentMediaInput{{
		StorageKey: "images/content/a.jpg",
		MediaURL:   "https://cdn.example.test/a.jpg",
		MediaType:  entity.MediaTypeImage,
	}}
	mediaB := []CommentMediaInput{{
		StorageKey: "images/content/b.jpg",
		MediaURL:   "https://cdn.example.test/b.jpg",
		MediaType:  entity.MediaTypeImage,
	}}

	noMedia := svc.normalCommentOperationFingerprint(actorID, postID, "body", nil, nil, nil)
	withA := svc.normalCommentOperationFingerprint(actorID, postID, "body", nil, mediaA, nil)
	withAReplay := svc.normalCommentOperationFingerprint(actorID, postID, "body", nil, mediaA, nil)
	withB := svc.normalCommentOperationFingerprint(actorID, postID, "body", nil, mediaB, nil)

	require.NotEqual(t, noMedia, withA, "media must be part of the logical operation")
	require.Equal(t, withA, withAReplay, "same operation must replay the same fingerprint")
	require.NotEqual(t, withA, withB, "different media must be a different operation")
}

func TestAddCommerceReferenceComment_NilResourceID_Rejected(t *testing.T) {
	svc := NewCommentService(nil, &commerceRefOwnershipCommentRepo{}, nil)

	comment, err := svc.AddCommerceReferenceComment(context.Background(), nil, uuid.New(), CommerceReferenceInput{
		TargetID:     uuid.New(),
		ResourceType: entity.ResourceTypeForSale,
		ResourceID:   uuid.Nil,
	}, "")
	require.Error(t, err)
	var invalid *entity.ErrInvalidComment
	require.True(t, errors.As(err, &invalid))
	require.Nil(t, comment)
}

func TestAddCommerceReferenceComment_AuctionWithoutValidator_FailsClosed(t *testing.T) {
	callerID := uuid.New()
	auctionID := uuid.New()
	postID := uuid.New()
	repo := &commerceRefOwnershipCommentRepo{}
	svc := NewCommentService(
		nil,
		repo,
		nil,
		nil, // auctionValidator deliberately nil
		commerceRefOwnershipVisibility{post: &entity.Post{ID: postID, AuthorID: uuid.New(), Status: entity.StatusActive}},
		nil,
		nil,
		nil,
		nil,
		nil,
	)
	svc.SetCommerceReferenceValidator(commerceRefOwnershipValidator{})

	comment, err := svc.AddCommerceReferenceComment(context.Background(), nil, callerID, CommerceReferenceInput{
		TargetID:     postID,
		ResourceType: entity.ResourceTypeAuction,
		ResourceID:   auctionID,
	}, "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "auction validator is required")
	require.Nil(t, comment)
	require.Empty(t, repo.created)
}

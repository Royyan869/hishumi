package application

import (
	"context"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/platform/events"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// BlockChecker defines the interface for checking block relationships.
type BlockChecker interface {
	ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
}

// AuctionValidator validates and loads auction state for commerce references.
type AuctionValidator interface {
	GetAuction(ctx context.Context, tx db.Tx, auctionID uuid.UUID) (*auctionEntity.Auction, error)
}

// PostVisibilityChecker resolves content visibility for commerce references.
type PostVisibilityChecker interface {
	GetPostVisibleToViewer(ctx context.Context, tx db.Tx, viewerID uuid.UUID, postID uuid.UUID) (*entity.Post, error)
}

// CommentService handles comment business logic.
//
// BOUNDARY RULES:
// - Does NOT create Offer (OfferService is the only entry point)
// - Does NOT modify offer state
// - Does NOT create forSale (forSale references are read-only)
// - ForSale validation only (fetches forSale data for reference)
type CommentService struct {
	postRepo             postrepo.PostRepository
	commentRepo          repository.CommentRepository
	commentMediaRepo     repository.CommentMediaRepository
	mentionRepo          repository.MentionRepository
	forSaleService       *forSaleApp.ForSaleService
	auctionValidator     AuctionValidator
	visibilityChecker    PostVisibilityChecker
	outboxRepo           OutboxInserter
	idempotencyRepo      *idempotencyRepo.Repository
	blockChecker         BlockChecker                              // For filtering comments from blocked users
	invariantLogger      InvariantLogger                           // Logs invariant violations for monitoring
	commerceRefValidator commerceResponse.PublicReferenceValidator // Enforces public-surface commerce reference policy
}

// CommentMediaInput carries foto+video presign result for a comment.
type CommentMediaInput struct {
	StorageKey string
	MediaURL   string
	MediaType  entity.MediaType
	Position   int
	ByteSize   *int64
	Blurhash   *string
	DurationMs *int
	Width      *int
	Height     *int
}

// OutboxInserter defines the interface for inserting outbox events.
type OutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// NewCommentService creates a new CommentService.
// blockChecker can be nil - if nil, no block filtering will be performed.
// invariantLogger is optional - if nil, no invariant violation logging will occur.
func NewCommentService(
	postRepo postrepo.PostRepository,
	commentRepo repository.CommentRepository,
	forSaleService *forSaleApp.ForSaleService,
	extra ...any,
) *CommentService {
	svc := &CommentService{
		postRepo:       postRepo,
		commentRepo:    commentRepo,
		forSaleService: forSaleService,
	}

	switch len(extra) {
	case 0:
		// Allow nil wiring in tests that only exercise constructor retention.
	case 3:
		svc.outboxRepo, _ = extra[0].(OutboxInserter)
		svc.blockChecker, _ = extra[1].(BlockChecker)
		svc.invariantLogger, _ = extra[2].(InvariantLogger)
	case 4:
		svc.outboxRepo, _ = extra[0].(OutboxInserter)
		svc.blockChecker, _ = extra[1].(BlockChecker)
		svc.invariantLogger, _ = extra[2].(InvariantLogger)
		svc.idempotencyRepo, _ = extra[3].(*idempotencyRepo.Repository)
	case 7:
		svc.auctionValidator, _ = extra[0].(AuctionValidator)
		svc.visibilityChecker, _ = extra[1].(PostVisibilityChecker)
		svc.outboxRepo, _ = extra[2].(OutboxInserter)
		svc.idempotencyRepo, _ = extra[3].(*idempotencyRepo.Repository)
		svc.blockChecker, _ = extra[4].(BlockChecker)
		svc.invariantLogger, _ = extra[5].(InvariantLogger)
	default:
		// Best-effort compatibility: interpret the legacy six-argument wiring
		// or the newer ten-argument wiring when call sites drift.
		if len(extra) > 0 {
			if v, ok := extra[0].(AuctionValidator); ok {
				svc.auctionValidator = v
			}
		}
		if len(extra) > 1 {
			if v, ok := extra[1].(PostVisibilityChecker); ok {
				svc.visibilityChecker = v
			}
		}
		if len(extra) > 2 {
			svc.outboxRepo, _ = extra[2].(OutboxInserter)
		}
		if len(extra) > 3 {
			svc.idempotencyRepo, _ = extra[3].(*idempotencyRepo.Repository)
		}
		if len(extra) > 4 {
			svc.blockChecker, _ = extra[4].(BlockChecker)
		}
		if len(extra) > 5 {
			svc.invariantLogger, _ = extra[5].(InvariantLogger)
		}
	}

	return svc
}

// SetCommerceReferenceValidator injects the canonical Commerce Response resource
// reference validator. Must be called before any AddCommerceReferenceComment requests.
func (s *CommentService) SetCommerceReferenceValidator(v commerceResponse.PublicReferenceValidator) {
	s.commerceRefValidator = v
}

// SetCommentMediaRepository wires foto+video persistence for comments.
func (s *CommentService) SetCommentMediaRepository(r repository.CommentMediaRepository) {
	s.commentMediaRepo = r
}

// SetMentionRepository injects the canonical Mention occurrence persistence
// authority for Comments. Mention and Tag People must never share storage.
func (s *CommentService) SetMentionRepository(r repository.MentionRepository) {
	s.mentionRepo = r
}

// CommerceReferenceInput carries the canonical commerce-reference payload.
// Media is optional: a product share may carry foto+video on the same row
// (one tap = one comment), persisted atomically with the reference.
type CommerceReferenceInput struct {
	TargetID     uuid.UUID
	ResourceType entity.ResourceType
	ResourceID   uuid.UUID
	Body         *string
	Media        []CommentMediaInput
	// Mentions carries explicit autocomplete selections only, with the same
	// occurrence contract as normal Comments.
	Mentions []MentionOccurrenceInput
}

// AddComment adds a normal comment to content.
// AUTHORIZATION: Any active user can comment.
// ENFORCES:
//   - Cannot comment on deleted content
//   - Reply max depth = 1 (top-level comments can be replied, replies cannot be replied)
//   - Idempotency-Key: when idempotencyRepo is wired and a key is supplied,
//     the same key + same operation replays the existing comment (no new row);
//     the same key + different operation returns ErrIdempotencyConflict.
func (s *CommentService) AddComment(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
	body string,
	parentID *uuid.UUID,
	idempotencyKey string,
	mentions []MentionOccurrenceInput,
) (*entity.Comment, error) {
	return s.AddCommentWithMedia(ctx, tx, callerID, postID, body, parentID, idempotencyKey, mentions, nil)
}

// AddCommentWithMedia adds a comment with optional foto+video attachments (max 5: 4 image +1 video).
func (s *CommentService) AddCommentWithMedia(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
	body string,
	parentID *uuid.UUID,
	idempotencyKey string,
	mentions []MentionOccurrenceInput,
	media []CommentMediaInput,
) (*entity.Comment, error) {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}

	// Media validation — foto+video 5 max (4 image +1 video)
	if len(media) > 5 {
		return nil, &entity.ErrInvalidComment{Reason: "max 5 media per comment"}
	}
	if len(media) > 0 {
		img, vid := 0, 0
		for _, m := range media {
			if m.MediaType == entity.MediaTypeVideo {
				vid++
			} else {
				img++
			}
			if m.StorageKey == "" || m.MediaURL == "" {
				return nil, &entity.ErrInvalidComment{Reason: "media storage_key and url required"}
			}
			if m.MediaType != entity.MediaTypeImage && m.MediaType != entity.MediaTypeVideo {
				return nil, &entity.ErrInvalidComment{Reason: "invalid media type"}
			}
		}
		if img > 4 || vid > 1 {
			return nil, &entity.ErrInvalidComment{Reason: "max 4 images + 1 video per comment"}
		}
	}

	// body can be empty when media present
	if body == "" && len(media) == 0 {
		return nil, &entity.ErrInvalidComment{Reason: "body cannot be empty"}
	}

	// Canonical: viewer must be able to access parent content — same authority as detail/ list.
	// Fail-closed: hidden/deleted/author-lifecycle/visibility/block all deny.
	if _, visErr := s.loadVisiblePostForComment(ctx, tx, callerID, postID); visErr != nil {
		// Normalize all visibility/access failures to the same public message to avoid leaking reason.
		return nil, &entity.ErrInvalidComment{Reason: "cannot comment on this content"}
	}
	post, err := s.postRepo.GetByID(ctx, tx, postID)
	if err != nil {
		return nil, fmt.Errorf("get content failed: %w", err)
	}

	// Defensive: also reject if repository row is deleted (belt-and-suspenders with visibility check).
	if post.Status == entity.StatusDeleted {
		return nil, &entity.ErrInvalidComment{Reason: "cannot comment on deleted content"}
	}

	// BLOCK FILTERING: Check if caller is blocked before allowing comment
	// Determine the target user to check against (content owner or parent comment author)
	var targetUserID uuid.UUID
	if parentID != nil {
		// For replies, get parent comment author
		parentComment, err := s.commentRepo.GetByID(ctx, tx, *parentID)
		if err != nil {
			return nil, &entity.ErrInvalidComment{Reason: "parent comment not found"}
		}
		targetUserID = parentComment.AuthorID
	} else {
		// For top-level comments, use content owner
		targetUserID = post.AuthorID
	}

	// Check for block relationship (if blockChecker is available)
	if s.blockChecker != nil && callerID != targetUserID {
		blocked, err := s.blockChecker.ExistsBlock(ctx, tx, callerID, targetUserID)
		if err != nil {
			return nil, fmt.Errorf("failed to check block status: %w", err)
		}
		if blocked {
			return nil, &entity.ErrInvalidComment{Reason: "cannot comment: block exists between users"}
		}
	}

	// Validate reply rules if parent_id is provided
	if parentID != nil {
		// Get parent comment (we may have already fetched it above, but need to validate all rules)
		parentComment, err := s.commentRepo.GetByID(ctx, tx, *parentID)
		if err != nil {
			return nil, &entity.ErrInvalidComment{Reason: "parent comment not found"}
		}

		// Validate: Parent must belong to the same content
		if parentComment.TargetID != postID {
			return nil, &entity.ErrInvalidComment{Reason: "parent comment belongs to different content"}
		}

		// Validate: Parent must not be deleted
		if parentComment.DeletedAt != nil {
			return nil, &entity.ErrInvalidComment{Reason: "cannot reply to deleted comment"}
		}

		// VALIDATE MAX DEPTH = 1: Parent must be top-level (no parent_id)
		if parentComment.ParentID != nil {
			return nil, &entity.ErrInvalidComment{Reason: "replies can only be one level deep"}
		}
	}

	// Mention occurrence validation runs before the idempotency claim so an
	// invalid payload never poisons the key. Repeated occurrences for the same
	// user are allowed; each occurrence keeps its own offsets.
	if err := validateMentionInputs(ctx, tx, mentions); err != nil {
		return nil, err
	}

	// IDEMPOTENCY ENFORCEMENT (comment wire contract C-IPC): the
	// Idempotency-Key header is mandatory on POST /posts/:id/comments.
	// Same key + same operation must replay the existing comment instead of
	// inserting another row; same key + different operation (actor, target,
	// body, or parent) must return ErrIdempotencyConflict. The enforcement is
	// transactional: the idempotency record and the comment row are written in
	// the same tx, so a conflict can never be half-applied.
	commentID := uuid.New()
	if s.idempotencyRepo != nil && idempotencyKey != "" {
		op := s.normalCommentOperationFingerprint(callerID, postID, body, parentID, media, mentions)
		rec, created, idemErr := s.idempotencyRepo.GetOrCreate(ctx, tx, idempotencyKey, op, commentID)
		if idemErr != nil {
			if isIdempotencyOperationConflict(idemErr) {
				return nil, fmt.Errorf("%w: %v", entity.ErrIdempotencyConflict, idemErr)
			}
			return nil, fmt.Errorf("idempotency lookup failed: %w", idemErr)
		}
		commentID = rec.EntityID
		if !created {
			return s.commentRepo.GetByID(ctx, tx, rec.EntityID)
		}
	}

	// Create comment — allow body empty when media present (foto+video)
	var comment *entity.Comment
	if body == "" && len(media) > 0 {
		empty := ""
		comment = &entity.Comment{
			ID:         commentID,
			AuthorID:   callerID,
			Body:       &empty,
			Type:       entity.CommentTypeNormal,
			TargetID:   postID,
			TargetType: entity.TargetPost,
			ParentID:   parentID,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		}
	} else {
		var err error
		comment, err = entity.NewComment(postID, callerID, body)
		if err != nil {
			return nil, err
		}
		comment.ID = commentID
		if parentID != nil {
			comment.ParentID = parentID
		}
	}

	// Persist using repository
	if err := s.commentRepo.Create(ctx, tx, comment); err != nil {
		return nil, fmt.Errorf("create comment failed: %w", err)
	}

	// Persist foto+video attachments
	if len(media) > 0 && s.commentMediaRepo != nil {
		items := make([]*entity.CommentMedia, 0, len(media))
		for i, m := range media {
			var bs *int64
			if m.ByteSize != nil {
				bs = m.ByteSize
			}
			item := entity.NewCommentMedia(comment.ID, m.StorageKey, m.MediaURL, m.MediaType, i, bs)
			item.Blurhash = m.Blurhash
			item.DurationMs = m.DurationMs
			item.Width = m.Width
			item.Height = m.Height
			item.Status = string(mediaref.StatusForNewRow(string(m.MediaType)))
			items = append(items, item)
		}
		if err := s.commentMediaRepo.CreateBatch(ctx, tx, items); err != nil {
			return nil, fmt.Errorf("create comment media failed: %w", err)
		}
	} else if len(media) > 0 && s.commentMediaRepo == nil {
		// Media requested but repo not wired — fail closed to avoid silent drop
		return nil, fmt.Errorf("comment media repository not configured")
	}

	// Persist the canonical Mention occurrences inside the same transaction.
	// A failure here (or in any downstream outbox insert) rolls the whole
	// comment back: the comment and its mentions are one atomic unit.
	mentionedRecipients := make(map[uuid.UUID]struct{}, len(mentions))
	if len(mentions) > 0 {
		if s.mentionRepo == nil {
			return nil, fmt.Errorf("mention repository not configured")
		}
		occurrences := buildCommentMentionOccurrences(comment.ID, mentions)
		if err := s.mentionRepo.ReplaceForComment(ctx, tx, comment.ID, occurrences); err != nil {
			return nil, fmt.Errorf("mention persistence failed: %w", err)
		}
		if err := s.insertCommentMentionEvents(ctx, tx, comment.ID, postID, callerID, occurrences, nil, comment.CreatedAt); err != nil {
			return nil, err
		}
		for _, occurrence := range occurrences {
			if occurrence.UserID == callerID {
				continue
			}
			mentionedRecipients[occurrence.UserID] = struct{}{}
		}
	}

	// Emit notification events. Mention precedence: a recipient that is
	// explicitly mentioned in this comment must not also receive the generic
	// comment/reply notification for the same action, so the generic insert is
	// suppressed for every mentioned recipient.
	if parentID != nil {
		// This is a reply - notify parent comment author
		// Get parent comment author (we already fetched it above)
		parentComment, err := s.commentRepo.GetByID(ctx, tx, *parentID)
		if err == nil {
			// Don't notify if replying to own comment
			if parentComment.AuthorID != callerID {
				if _, mentioned := mentionedRecipients[parentComment.AuthorID]; !mentioned {
					payload := map[string]any{
						"comment_id":       comment.ID.String(),
						"post_id":          postID.String(),
						"author_id":        callerID.String(),
						"recipient_id":     parentComment.AuthorID.String(),
						"parent_author_id": parentComment.AuthorID.String(),
						"parent_id":        parentID.String(),
						"created_at":       comment.CreatedAt.UTC().Format(time.RFC3339),
					}
					idempotencyKey := fmt.Sprintf("comment.reply.%s", comment.ID.String())
					if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventCommentReply, uuid.Nil, payload, idempotencyKey)); err != nil {
						return nil, fmt.Errorf("insert outbox event failed: %w", err)
					}
				}
			}

			// Also notify content owner if different from parent comment author
			// This ensures the content owner is aware of replies on their content
			if post.AuthorID != callerID && post.AuthorID != parentComment.AuthorID {
				if _, mentioned := mentionedRecipients[post.AuthorID]; !mentioned {
					payload := map[string]any{
						"comment_id":   comment.ID.String(),
						"post_id":      postID.String(),
						"author_id":    callerID.String(),
						"recipient_id": post.AuthorID.String(),
						"parent_id":    parentID.String(),
						"created_at":   comment.CreatedAt.UTC().Format(time.RFC3339),
					}
					idempotencyKey := fmt.Sprintf("comment.created.%s.%s", comment.ID.String(), post.AuthorID.String())
					if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventCommentCreated, uuid.Nil, payload, idempotencyKey)); err != nil {
						return nil, fmt.Errorf("insert outbox event failed: %w", err)
					}
				}
			}
		}
	} else {
		// This is a top-level comment - notify content owner
		// Don't notify if commenting on own content
		if post.AuthorID != callerID {
			if _, mentioned := mentionedRecipients[post.AuthorID]; !mentioned {
				payload := map[string]any{
					"comment_id":   comment.ID.String(),
					"post_id":      postID.String(),
					"author_id":    callerID.String(),
					"recipient_id": post.AuthorID.String(),
					"created_at":   comment.CreatedAt.UTC().Format(time.RFC3339),
				}
				idempotencyKey := fmt.Sprintf("comment.created.%s", comment.ID.String())
				if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventCommentCreated, uuid.Nil, payload, idempotencyKey)); err != nil {
					return nil, fmt.Errorf("insert outbox event failed: %w", err)
				}
			}
		}
	}

	return comment, nil
}

// insertCommentMentionEvents emits exactly one comment.mentioned event per
// distinct mentioned target user. Self-mentions never produce an event.
// alreadyNotified carries the distinct users that were mentioned before an
// edit; those users are not notified again. The key is stable per
// (comment, user) so the outbox and notification layers cannot duplicate it.
func (s *CommentService) insertCommentMentionEvents(
	ctx context.Context,
	tx db.Tx,
	commentID, postID, callerID uuid.UUID,
	occurrences []*entity.MentionOccurrence,
	alreadyNotified map[uuid.UUID]struct{},
	occurredAt time.Time,
) error {
	if len(occurrences) == 0 || s.outboxRepo == nil {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(occurrences))
	for _, occurrence := range occurrences {
		targetUserID := occurrence.UserID
		if targetUserID == callerID {
			continue
		}
		if _, skip := alreadyNotified[targetUserID]; skip {
			continue
		}
		if _, duplicate := seen[targetUserID]; duplicate {
			continue
		}
		seen[targetUserID] = struct{}{}
		payload := map[string]any{
			"comment_id":        commentID.String(),
			"post_id":           postID.String(),
			"author_id":         callerID.String(),
			"mentioned_user_id": targetUserID.String(),
			"created_at":        occurredAt.UTC().Format(time.RFC3339Nano),
		}
		key := fmt.Sprintf("comment.mentioned.%s.%s", commentID.String(), targetUserID.String())
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventCommentMentioned, uuid.Nil, payload, key)); err != nil {
			return fmt.Errorf("insert mention outbox event failed: %w", err)
		}
	}
	return nil
}

// ListComments retrieves comments for a content with cursor-based pagination.
// No authorization required - comments are public.
func (s *CommentService) ListComments(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
	limit int,
	cursor string,
) ([]*entity.Comment, string, error) {
	if limit <= 0 {
		limit = 20 // Default limit
	}
	if limit > 100 {
		limit = 100 // Max limit
	}

	comments, nextCursor, err := s.commentRepo.ListByTarget(ctx, tx, entity.TargetPost, postID, limit, cursor)
	if err != nil {
		return nil, "", fmt.Errorf("list comments failed: %w", err)
	}

	// Comments are already entities from repository
	return comments, nextCursor, nil
}

// GetCommentMediaBatch hydrates foto+video for a set of comment IDs.
func (s *CommentService) GetCommentMediaBatch(ctx context.Context, tx db.Tx, commentIDs []uuid.UUID) (map[uuid.UUID][]*entity.CommentMedia, error) {
	if s.commentMediaRepo == nil || len(commentIDs) == 0 {
		return map[uuid.UUID][]*entity.CommentMedia{}, nil
	}
	return s.commentMediaRepo.GetByCommentIDs(ctx, tx, commentIDs)
}

// GetCommentMentionBatch hydrates Comment Mention projections for a set of
// comment IDs in one batch query (no per-comment query).
func (s *CommentService) GetCommentMentionBatch(ctx context.Context, tx db.Tx, commentIDs []uuid.UUID) (map[uuid.UUID][]MentionOccurrenceView, error) {
	if len(commentIDs) == 0 {
		return map[uuid.UUID][]MentionOccurrenceView{}, nil
	}
	return LoadCommentMentionOccurrenceViews(ctx, tx, s.mentionRepo, commentIDs)
}

// AddCommerceReferenceComment adds a commerce-reference comment to a content.
// AUTHORIZATION: The caller must own the referenced commerce resource.
// Seller capability is enforced at the HTTP boundary by the canonical
// auth.RoleChecker; ownership is enforced here against the owning domain's
// aggregate (ForSale.SellerID / Auction.SellerID), never against client data.
// ENFORCES:
// - Cannot comment on deleted content
// - Commerce resource must exist and be displayable (active for sale, scheduled/active auction)
// - The referenced resource must belong to the caller (ErrResourceNotOwned)
func (s *CommentService) AddCommerceReferenceComment(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	input CommerceReferenceInput,
	idempotencyKey string,
) (*entity.Comment, error) {
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}

	if input.TargetID == uuid.Nil || input.ResourceID == uuid.Nil {
		return nil, &entity.ErrInvalidComment{Reason: "target_id and resource_id are required"}
	}

	// Media validation — same foto+video 5 max (4 image +1 video) as normal comments.
	if len(input.Media) > 5 {
		return nil, &entity.ErrInvalidComment{Reason: "max 5 media per comment"}
	}
	if len(input.Media) > 0 {
		img, vid := 0, 0
		for _, m := range input.Media {
			if m.MediaType == entity.MediaTypeVideo {
				vid++
			} else {
				img++
			}
			if m.StorageKey == "" || m.MediaURL == "" {
				return nil, &entity.ErrInvalidComment{Reason: "media storage_key and url required"}
			}
			if m.MediaType != entity.MediaTypeImage && m.MediaType != entity.MediaTypeVideo {
				return nil, &entity.ErrInvalidComment{Reason: "invalid media type"}
			}
		}
		if img > 4 || vid > 1 {
			return nil, &entity.ErrInvalidComment{Reason: "max 4 images + 1 video per comment"}
		}
	}

	post, err := s.loadVisiblePostForComment(ctx, tx, callerID, input.TargetID)
	if err != nil {
		return nil, err
	}
	if post.Status == entity.StatusDeleted {
		return nil, &entity.ErrInvalidComment{Reason: "cannot comment on deleted content"}
	}

	// Mention validation runs before the idempotency claim so an invalid
	// payload never poisons the key, exactly like the normal Comment path.
	if err := validateMentionInputs(ctx, tx, input.Mentions); err != nil {
		return nil, err
	}

	commentID := uuid.New()
	if s.idempotencyRepo != nil && idempotencyKey != "" {
		op := s.commerceReferenceOperationFingerprint(callerID, input)
		rec, created, idemErr := s.idempotencyRepo.GetOrCreate(ctx, tx, idempotencyKey, op, commentID)
		if idemErr != nil {
			if isIdempotencyOperationConflict(idemErr) {
				return nil, fmt.Errorf("%w: %v", entity.ErrIdempotencyConflict, idemErr)
			}
			return nil, fmt.Errorf("idempotency lookup failed: %w", idemErr)
		}
		commentID = rec.EntityID
		if !created {
			return s.commentRepo.GetByID(ctx, tx, rec.EntityID)
		}
	}

	// Canonical Commerce Response validation: existence + displayability only.
	// Any user may reference any displayable commerce resource.
	// Ownership and capability authority remain in the commerce domain.
	if err := s.validateCommerceReference(ctx, tx, input); err != nil {
		return nil, err
	}

	// Load the full entity for building the ShareReference response data.
	// The canonical authority already validated; this is for response hydration.
	var shareReference *entity.ShareReference
	switch input.ResourceType {
	case entity.ResourceTypeForSale:
		if s.forSaleService == nil {
			return nil, fmt.Errorf("For Sale service is required")
		}
		forSale, err := s.forSaleService.GetByID(ctx, tx, input.ResourceID)
		if err != nil {
			return nil, &entity.ErrInvalidComment{Reason: "For Sale not found"}
		}
		// Ownership comes from the commerce aggregate, not from the payload.
		if forSale.SellerID != callerID {
			return nil, entity.ErrResourceNotOwned
		}

		// Reference carries identity only. Display data is resolved from the
		// canonical resource_projection authority, never copied here.
		shareReference = entity.NewShareReference(
			entity.ShareTargetTypeForSale,
			forSale.ID.String(),
			entity.SharePreview{},
		)
	case entity.ResourceTypeAuction:
		if s.auctionValidator == nil {
			return nil, fmt.Errorf("auction validator is required")
		}
		auction, err := s.auctionValidator.GetAuction(ctx, tx, input.ResourceID)
		if err != nil {
			return nil, &entity.ErrInvalidComment{Reason: "auction not found"}
		}
		// Ownership comes from the commerce aggregate, not from the payload.
		if auction.SellerID != callerID {
			return nil, entity.ErrResourceNotOwned
		}
		// Reference carries identity only. Display data is resolved from the
		// canonical resource_projection authority, never copied here.
		shareReference = entity.NewShareReference(
			entity.ShareTargetTypeAuction,
			auction.ID.String(),
			entity.SharePreview{},
		)
	default:
		return nil, &entity.ErrInvalidComment{Reason: "unsupported commerce resource type"}
	}

	comment, err := entity.NewCommerceReferenceComment(input.TargetID, callerID, shareReference, input.Body)
	if err != nil {
		return nil, err
	}
	comment.ID = commentID

	if err := s.commentRepo.Create(ctx, tx, comment); err != nil {
		return nil, fmt.Errorf("create commerce reference comment failed: %w", err)
	}

	// Persist foto+video on the same row: one tap = one comment, either the
	// row exists with all of its media or neither. Mirrors the normal path.
	if len(input.Media) > 0 && s.commentMediaRepo != nil {
		items := make([]*entity.CommentMedia, 0, len(input.Media))
		for i, m := range input.Media {
			var bs *int64
			if m.ByteSize != nil {
				bs = m.ByteSize
			}
			item := entity.NewCommentMedia(comment.ID, m.StorageKey, m.MediaURL, m.MediaType, i, bs)
			item.Blurhash = m.Blurhash
			item.DurationMs = m.DurationMs
			item.Width = m.Width
			item.Height = m.Height
			item.Status = string(mediaref.StatusForNewRow(string(m.MediaType)))
			items = append(items, item)
		}
		if err := s.commentMediaRepo.CreateBatch(ctx, tx, items); err != nil {
			return nil, fmt.Errorf("create comment media failed: %w", err)
		}
	} else if len(input.Media) > 0 && s.commentMediaRepo == nil {
		// Media requested but repo not wired — fail closed to avoid silent drop
		return nil, fmt.Errorf("comment media repository not configured")
	}

	// Persist Mention occurrences in the same transaction as the Comment,
	// reference, media, and outbox. A failure here rolls the whole creation
	// back — no Comment can exist with a partially written Mention relation.
	mentionedRecipients := make(map[uuid.UUID]struct{}, len(input.Mentions))
	if len(input.Mentions) > 0 {
		if s.mentionRepo == nil {
			return nil, fmt.Errorf("mention repository not configured")
		}
		occurrences := buildCommentMentionOccurrences(comment.ID, input.Mentions)
		if err := s.mentionRepo.ReplaceForComment(ctx, tx, comment.ID, occurrences); err != nil {
			return nil, fmt.Errorf("mention persistence failed: %w", err)
		}
		if err := s.insertCommentMentionEvents(ctx, tx, comment.ID, input.TargetID, callerID, occurrences, nil, comment.CreatedAt); err != nil {
			return nil, err
		}
		for _, occurrence := range occurrences {
			if occurrence.UserID == callerID {
				continue
			}
			mentionedRecipients[occurrence.UserID] = struct{}{}
		}
	}

	if post.AuthorID != callerID && s.outboxRepo != nil {
		// Mention precedence: the Post owner receives the generic
		// seller.response unless they were explicitly mentioned; in that case
		// comment.mentioned is the one notification kept for that recipient.
		if _, mentioned := mentionedRecipients[post.AuthorID]; !mentioned {
			eventType := events.EventSellerResponse
			if input.ResourceType == entity.ResourceTypeAuction {
				eventType = events.EventAuctionResponse
			}
			payload := map[string]any{
				"comment_id":         comment.ID.String(),
				"post_id":            input.TargetID.String(),
				"seller_id":          callerID.String(),
				"request_creator_id": post.AuthorID.String(),
				"resource_id":        input.ResourceID.String(),
				"resource_type":      string(input.ResourceType),
				"created_at":         comment.CreatedAt.UTC().Format(time.RFC3339),
			}
			outboxKey := fmt.Sprintf("%s.%s", eventType, comment.ID.String())
			if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(eventType, uuid.Nil, payload, outboxKey)); err != nil {
				return nil, fmt.Errorf("insert outbox event failed: %w", err)
			}
		}
	}

	return comment, nil
}

func (s *CommentService) loadVisiblePostForComment(ctx context.Context, tx db.Tx, viewerID, postID uuid.UUID) (*entity.Post, error) {
	if s.visibilityChecker != nil {
		post, err := s.visibilityChecker.GetPostVisibleToViewer(ctx, tx, viewerID, postID)
		if err != nil {
			return nil, fmt.Errorf("get content failed: %w", err)
		}
		return post, nil
	}
	// Fail-closed: visibility checker must be wired. Permissive fallback would expose private/followers_only content.
	return nil, fmt.Errorf("content visibility checker not configured")
}

// validateCommerceReference validates that the referenced commerce resource
// exists and is in a valid state for display/reference. This is displayability
// validation only. Seller capability is enforced by the HTTP boundary
// (auth.RoleChecker) and ownership by AddCommerceReferenceComment against the
// commerce aggregate; neither is delegated to this validator.
func (s *CommentService) validateCommerceReference(
	ctx context.Context,
	tx db.Tx,
	input CommerceReferenceInput,
) error {
	if s.commerceRefValidator == nil {
		return fmt.Errorf("commerce resource validator not configured")
	}

	var resourceType commerceResponse.ResourceType
	switch input.ResourceType {
	case entity.ResourceTypeForSale:
		resourceType = commerceResponse.ResourceTypeForSale
	case entity.ResourceTypeAuction:
		resourceType = commerceResponse.ResourceTypeAuction
	default:
		return &entity.ErrInvalidComment{Reason: "unsupported commerce resource type"}
	}

	err := s.commerceRefValidator.ValidatePublicReference(ctx, tx, resourceType, input.ResourceID)
	if err != nil {
		switch err {
		case commerceResponse.ErrResourceNotFound:
			return &entity.ErrInvalidComment{Reason: "commerce resource not found"}
		case commerceResponse.ErrResourceNotDisplayable:
			return &entity.ErrInvalidComment{Reason: "commerce resource is not valid for response"}
		default:
			return err
		}
	}
	return nil
}

func (s *CommentService) commerceReferenceOperationFingerprint(actorID uuid.UUID, input CommerceReferenceInput) string {
	bodyToken := "<nil>"
	if input.Body != nil {
		bodyToken = *input.Body
	}
	return fmt.Sprintf(
		"comment.commerce:%s:%s:%s:%s:%s:%s:%s",
		actorID.String(),
		input.TargetID.String(),
		string(input.ResourceType),
		input.ResourceID.String(),
		bodyToken,
		commentMediaFingerprintToken(input.Media),
		commentMentionFingerprintToken(input.Mentions),
	)
}

// commentMediaFingerprintToken is the ONE media identity used by the
// idempotency fingerprints. A replay must match the same media, otherwise the
// same key would silently answer a different logical operation.
func commentMediaFingerprintToken(media []CommentMediaInput) string {
	if len(media) == 0 {
		return "<no-media>"
	}
	keys := make([]string, 0, len(media))
	for _, m := range media {
		keys = append(keys, m.StorageKey+"|"+m.MediaURL+"|"+string(m.MediaType))
	}
	return strings.Join(keys, ",")
}

// normalCommentOperationFingerprint derives the idempotency operation key for
// a normal comment create. It uniquely identifies the logical operation so a
// replayed key with a different actor / target / body / parent / media is
// rejected as a conflict rather than silently replayed.
func (s *CommentService) normalCommentOperationFingerprint(actorID, targetID uuid.UUID, body string, parentID *uuid.UUID, media []CommentMediaInput, mentions []MentionOccurrenceInput) string {
	parentToken := "<nil>"
	if parentID != nil {
		parentToken = parentID.String()
	}
	return fmt.Sprintf(
		"comment.normal:%s:%s:%s:%s:%s:%s",
		actorID.String(),
		targetID.String(),
		body,
		parentToken,
		commentMediaFingerprintToken(media),
		commentMentionFingerprintToken(mentions),
	)
}

// commentMentionFingerprintToken keeps occurrence order and offsets in the
// logical operation identity. Repeated occurrences of the same user at
// different offsets must not read as the same request.
func commentMentionFingerprintToken(mentions []MentionOccurrenceInput) string {
	if len(mentions) == 0 {
		return "<no-mentions>"
	}
	tokens := make([]string, 0, len(mentions))
	for _, mention := range mentions {
		tokens = append(tokens, fmt.Sprintf("%s:%d:%d", mention.UserID.String(), mention.StartOffset, mention.EndOffset))
	}
	return strings.Join(tokens, ",")
}

func isIdempotencyOperationConflict(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "different operation")
}

// DeleteComment soft deletes a comment.
// AUTHORIZATION: Only comment author can delete — signalled with the
// canonical auth.ErrOwnerRequired sentinel (classified via errors.Is in
// delivery, mapped to 403), never with a matching string literal. A missing
// row is entity.ErrCommentNotFound (→ 404); anything else is infrastructure
// and stays 5xx.
func (s *CommentService) DeleteComment(
	ctx context.Context,
	tx db.Tx,
	commentID, callerID uuid.UUID,
) error {
	// Get comment to validate ownership
	model, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("get comment failed: %w", entity.ErrCommentNotFound)
		}
		return fmt.Errorf("get comment failed: %w", err)
	}

	// Validate: Only author can delete
	if model.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}

	// Soft delete by setting deleted_at
	now := time.Now()
	if err := s.commentRepo.SoftDelete(ctx, tx, commentID, now); err != nil {
		return fmt.Errorf("delete comment failed: %w", err)
	}

	return nil
}

// UpdateComment edits a comment body.
//
// AUTHORIZATION: Only the comment author can edit. Domain outcomes are
// signalled with stable identities — never free-text that delivery must
// string-match:
//   - invalid body (empty / too long) → *entity.ErrInvalidComment (→ 400)
//   - caller is not the author        → auth.ErrOwnerRequired (→ 403)
//   - row missing / already deleted    → entity.ErrCommentNotFound (→ 404),
//     the canonical comment not-found sentinel (never a message like
//     "record not found")
//
// Anything else (repository/transaction failure) is wrapped as ordinary
// infrastructure error and stays 5xx. A deleted comment is never restored or
// edited: the not-found identity and the repository's
// `WHERE deleted_at IS NULL` guard both refuse it.
func (s *CommentService) UpdateComment(
	ctx context.Context,
	tx db.Tx,
	commentID, callerID uuid.UUID,
	body string,
	mentions []MentionOccurrenceInput,
) (*entity.Comment, error) {
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, &entity.ErrInvalidComment{Reason: "body cannot be empty"}
	}
	// Length is measured in Unicode code points so a valid multilingual body
	// is never rejected merely because its UTF-8 encoding is wider. Mobile
	// enforces the same rune rule.
	if utf8.RuneCountInString(trimmed) > entity.MaxCommentBodyLength {
		return nil, &entity.ErrInvalidComment{Reason: "body too long"}
	}
	model, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("get comment failed: %w", entity.ErrCommentNotFound)
		}
		return nil, fmt.Errorf("get comment failed: %w", err)
	}
	if model.DeletedAt != nil {
		// Deleted comments are not available for edit — the canonical
		// not-found outcome, consistent with the read paths.
		return nil, fmt.Errorf("cannot edit deleted comment: %w", entity.ErrCommentNotFound)
	}
	if model.AuthorID != callerID {
		return nil, auth.ErrOwnerRequired
	}
	// Commerce reference comments keep reference immutable; only body is editable
	if err := s.commentRepo.UpdateBody(ctx, tx, commentID, trimmed); err != nil {
		return nil, fmt.Errorf("update comment failed: %w", err)
	}

	// Mention replacement is atomic with the body write. A nil slice means the
	// request did not carry mentions (body-only edit); a non-nil empty slice
	// clears every occurrence. Only users newly introduced by this edit receive
	// comment.mentioned — retained mentions are never re-notified.
	if mentions != nil {
		if s.mentionRepo == nil {
			return nil, fmt.Errorf("mention repository not configured")
		}
		if err := validateMentionInputs(ctx, tx, mentions); err != nil {
			return nil, err
		}
		previous, err := s.mentionRepo.ListByCommentID(ctx, tx, commentID)
		if err != nil {
			return nil, fmt.Errorf("load comment mentions failed: %w", err)
		}
		alreadyNotified := make(map[uuid.UUID]struct{}, len(previous))
		for _, occurrence := range previous {
			alreadyNotified[occurrence.UserID] = struct{}{}
		}
		occurrences := buildCommentMentionOccurrences(commentID, mentions)
		if err := s.mentionRepo.ReplaceForComment(ctx, tx, commentID, occurrences); err != nil {
			return nil, fmt.Errorf("mention persistence failed: %w", err)
		}
		if err := s.insertCommentMentionEvents(ctx, tx, commentID, model.TargetID, callerID, occurrences, alreadyNotified, time.Now()); err != nil {
			return nil, err
		}
	}

	updated, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		return nil, fmt.Errorf("get updated comment failed: %w", err)
	}
	return updated, nil
}

// SoftDeleteForModeration soft deletes a comment due to moderation action.
//
// STRICT BOUNDARY RULES:
// - NO ownership check (moderation overrides ownership)
// - NO auth check (called from outbox worker)
// - Idempotent: safe to call on already-deleted comments
//
// This method is called by the moderation event handler when a comment
// is removed via moderation.case with decision=removed.
func (s *CommentService) SoftDeleteForModeration(
	ctx context.Context,
	tx db.Tx,
	commentID uuid.UUID,
) error {
	// Get comment to check if already deleted
	model, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		// If comment not found, treat as success (idempotent)
		// This can happen if comment was already deleted
		return nil
	}

	// Already deleted? Idempotent - return success
	if model.DeletedAt != nil {
		return nil
	}

	// Soft delete by setting deleted_at
	now := time.Now()
	if err := s.commentRepo.SoftDelete(ctx, tx, commentID, now); err != nil {
		return fmt.Errorf("moderation soft delete comment failed: %w", err)
	}

	return nil
}

// RestoreFromModeration restores a comment that was soft-deleted due to moderation.
//
// STRICT BOUNDARY RULES:
// - NO ownership check (moderation overrides ownership)
// - NO auth check (called from outbox worker)
// - Idempotent: safe to call on already-restored comments
//
// This method is called by the moderation event handler when an appeal
// is approved, restoring a comment that was previously removed.
func (s *CommentService) RestoreFromModeration(
	ctx context.Context,
	tx db.Tx,
	commentID uuid.UUID,
) error {
	// Get comment to check if already restored
	model, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		// If comment not found, treat as success (idempotent)
		return nil
	}

	// Already restored (deleted_at is NULL)? Idempotent - return success
	if model.DeletedAt == nil {
		return nil
	}

	// Restore by setting deleted_at to NULL
	if err := s.commentRepo.Restore(ctx, tx, commentID); err != nil {
		return fmt.Errorf("moderation restore comment failed: %w", err)
	}

	return nil
}

package application

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/platform/events"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	likedomain "github.com/hishumi/backend/internal/social/like"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	postdomainrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// PostOutboxInserter inserts outbox events for content lifecycle (mention etc.) within the same Tx.
type PostOutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// MentionOccurrenceInput is the canonical Mention payload for Post creation.
// Offsets are Unicode code points and the interval is half-open
// [start_offset, end_offset). The same user may appear more than once.
type MentionOccurrenceInput struct {
	UserID      uuid.UUID
	StartOffset int
	EndOffset   int
}

// PostService handles content business logic and state transitions.
type PostService struct {
	postRepo             postrepo.PostRepository
	likeRepo             likedomain.Repository // For read-only queries - canonical like domain
	roleChecker          auth.RoleChecker
	accountStatusChecker auth.AccountStatusChecker
	ownership            *auth.OwnershipValidator
	invariantLogger      InvariantLogger                           // Logs invariant violations for monitoring
	commerceRefValidator commerceResponse.PublicReferenceValidator // Enforces public-surface commerce reference policy
	outboxRepo           PostOutboxInserter
	idempotencyRepo      *idempotencyRepo.Repository
	blockChecker         BlockChecker
	taggedUserRepo       postdomainrepo.TaggedUserRepository
	mentionRepo          postdomainrepo.MentionRepository
}

type postResourceOccurrenceWriter interface {
	CreateResourceOccurrence(ctx context.Context, tx interface{}, occurrence *entity.PostResourceOccurrence) error
}

type postResourceOccurrenceReader interface {
	GetResourceOccurrenceByPostID(ctx context.Context, tx interface{}, postID uuid.UUID) (*entity.PostResourceOccurrence, error)
}

// NewPostService creates a new PostService.
// invariantLogger is optional - if nil, no invariant violation logging will occur.
func NewPostService(
	postRepo postrepo.PostRepository,
	likeRepo likedomain.Repository,
	roleChecker auth.RoleChecker,
	accountStatusChecker auth.AccountStatusChecker,
	invariantLogger InvariantLogger,
) *PostService {
	svc := &PostService{
		postRepo:             postRepo,
		likeRepo:             likeRepo,
		roleChecker:          roleChecker,
		accountStatusChecker: accountStatusChecker,
		ownership:            auth.NewOwnershipValidator(),
		invariantLogger:      invariantLogger,
		taggedUserRepo:       postrepo.NewTaggedUserRepository(),
		mentionRepo:          postrepo.NewMentionRepository(),
	}
	return svc
}

// SetCommerceReferenceValidator injects the canonical Commerce Response resource
// reference validator. Must be called before any CreatePostWithResourceOccurrence
// requests that reference ForSale or Auction resources.
func (s *PostService) SetCommerceReferenceValidator(v commerceResponse.PublicReferenceValidator) {
	s.commerceRefValidator = v
}

// SetOutboxInserter injects the outbox inserter for content lifecycle events (mention).
func (s *PostService) SetOutboxInserter(o PostOutboxInserter) {
	s.outboxRepo = o
}

// SetIdempotencyRepository injects the idempotency repository for content creation idempotency.
func (s *PostService) SetIdempotencyRepository(r *idempotencyRepo.Repository) {
	s.idempotencyRepo = r
}

// SetBlockChecker injects the canonical block checker (SocialRepository.ExistsBlock).
func (s *PostService) SetBlockChecker(b BlockChecker) {
	s.blockChecker = b
}

// SetTaggedUserRepository injects the independent Tag People persistence
// authority. Mention and Tag People must never share storage.
func (s *PostService) SetTaggedUserRepository(r postdomainrepo.TaggedUserRepository) {
	s.taggedUserRepo = r
}

// SetMentionRepository injects the canonical Mention occurrence persistence
// authority. Mention and Tag People must never share storage.
func (s *PostService) SetMentionRepository(r postdomainrepo.MentionRepository) {
	s.mentionRepo = r
}

// validateMentionInputs validates the canonical occurrence payload before the
// idempotency claim so an invalid payload never poisons the key. Repeated
// occurrences for the same user are allowed; each occurrence keeps its own
// offsets.
func validateMentionInputs(
	ctx context.Context,
	tx db.Tx,
	mentions []MentionOccurrenceInput,
) error {
	if len(mentions) == 0 {
		return nil
	}

	seenStarts := make(map[int]struct{}, len(mentions))
	for _, mention := range mentions {
		if mention.UserID == uuid.Nil {
			return fmt.Errorf("%w: user_id is required", entity.ErrInvalidMentionOccurrence)
		}
		if mention.StartOffset < 0 {
			return fmt.Errorf("%w: start_offset must be non-negative", entity.ErrInvalidMentionOccurrence)
		}
		if mention.EndOffset <= mention.StartOffset {
			return fmt.Errorf("%w: end_offset must be greater than start_offset", entity.ErrInvalidMentionOccurrence)
		}
		if _, duplicate := seenStarts[mention.StartOffset]; duplicate {
			return fmt.Errorf("%w: duplicate start_offset %d", entity.ErrInvalidMentionOccurrence, mention.StartOffset)
		}
		seenStarts[mention.StartOffset] = struct{}{}

		if tx == nil {
			continue
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, mention.UserID).Scan(&exists); err != nil {
			return fmt.Errorf("mention validation failed for user %s: %w", mention.UserID, err)
		}
		if !exists {
			return fmt.Errorf("%w: user %s does not exist", entity.ErrInvalidMentionOccurrence, mention.UserID)
		}
	}
	return nil
}

// buildPostMentionOccurrences converts validated create inputs into canonical
// Post occurrences. Order and offsets are preserved exactly; no user dedup is
// performed.
func buildPostMentionOccurrences(
	postID uuid.UUID,
	mentions []MentionOccurrenceInput,
) []*entity.MentionOccurrence {
	if len(mentions) == 0 {
		return nil
	}
	occurrences := make([]*entity.MentionOccurrence, 0, len(mentions))
	for _, mention := range mentions {
		occurrences = append(occurrences, entity.NewPostMentionOccurrence(
			postID,
			mention.UserID,
			mention.StartOffset,
			mention.EndOffset,
		))
	}
	return occurrences
}

// buildCommentMentionOccurrences converts validated create/update inputs into
// canonical Comment occurrences. Order and offsets are preserved exactly; no
// user dedup is performed.
func buildCommentMentionOccurrences(
	commentID uuid.UUID,
	mentions []MentionOccurrenceInput,
) []*entity.MentionOccurrence {
	if len(mentions) == 0 {
		return nil
	}
	occurrences := make([]*entity.MentionOccurrence, 0, len(mentions))
	for _, mention := range mentions {
		occurrences = append(occurrences, entity.NewCommentMentionOccurrence(
			commentID,
			mention.UserID,
			mention.StartOffset,
			mention.EndOffset,
		))
	}
	return occurrences
}

// persistMentions persists every canonical occurrence inside the Post creation
// transaction, then emits exactly one post.mentioned event per distinct target
// user (excluding self-mention). A persistence failure must roll back the whole
// Post creation.
func (s *PostService) persistMentions(
	ctx context.Context,
	tx db.Tx,
	post *entity.Post,
	callerID uuid.UUID,
	mentions []MentionOccurrenceInput,
) error {
	if len(mentions) == 0 {
		return nil
	}
	if s.mentionRepo == nil {
		return fmt.Errorf("mention repository not configured")
	}

	occurrences := buildPostMentionOccurrences(post.ID, mentions)
	if err := s.mentionRepo.ReplaceForPost(ctx, tx, post.ID, occurrences); err != nil {
		return fmt.Errorf("mention persistence failed: %w", err)
	}

	if s.outboxRepo == nil {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(occurrences))
	for _, occurrence := range occurrences {
		targetUserID := occurrence.UserID
		if targetUserID == callerID {
			continue
		}
		if _, duplicate := seen[targetUserID]; duplicate {
			continue
		}
		seen[targetUserID] = struct{}{}
		payload := map[string]any{
			"post_id":           post.ID.String(),
			"author_id":         callerID.String(),
			"mentioned_user_id": targetUserID.String(),
			"created_at":        post.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
		key := fmt.Sprintf("post.mentioned.%s.%s", post.ID.String(), targetUserID.String())
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventPostMentioned, uuid.Nil, payload, key)); err != nil {
			return fmt.Errorf("insert mention outbox event failed: %w", err)
		}
	}
	return nil
}

// validateTaggedUserIDs normalises the ordered Tag People selection before the
// idempotency claim so an invalid payload never poisons the key.
func (s *PostService) validateTaggedUserIDs(
	ctx context.Context,
	tx db.Tx,
	taggedUserIDs []uuid.UUID,
) ([]uuid.UUID, error) {
	if len(taggedUserIDs) == 0 {
		return []uuid.UUID{}, nil
	}
	if len(taggedUserIDs) > entity.MaxTaggedUsersPerPost {
		return nil, fmt.Errorf("%w: maximum %d users", entity.ErrTooManyTaggedUsers, entity.MaxTaggedUsersPerPost)
	}

	seen := make(map[uuid.UUID]struct{}, len(taggedUserIDs))
	out := make([]uuid.UUID, 0, len(taggedUserIDs))
	for _, userID := range taggedUserIDs {
		if userID == uuid.Nil {
			return nil, fmt.Errorf("%w: user id is required", entity.ErrInvalidTaggedUser)
		}
		if _, duplicate := seen[userID]; duplicate {
			return nil, fmt.Errorf("%w: duplicate user %s", entity.ErrInvalidTaggedUser, userID)
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists); err != nil {
			return nil, fmt.Errorf("tagged user validation failed for %s: %w", userID, err)
		}
		if !exists {
			return nil, fmt.Errorf("%w: user %s does not exist", entity.ErrInvalidTaggedUser, userID)
		}
		seen[userID] = struct{}{}
		out = append(out, userID)
	}
	return out, nil
}

// persistTaggedUsers persists the independent Tag People relation inside the
// Post creation transaction and emits one post.tagged event per tagged user.
// A persistence failure must roll back the whole Post creation.
func (s *PostService) persistTaggedUsers(
	ctx context.Context,
	tx db.Tx,
	post *entity.Post,
	callerID uuid.UUID,
	taggedUserIDs []uuid.UUID,
) error {
	if len(taggedUserIDs) == 0 {
		return nil
	}
	if s.taggedUserRepo == nil {
		return fmt.Errorf("tagged user repository not configured")
	}

	tagged := make([]*entity.PostTaggedUser, 0, len(taggedUserIDs))
	for position, userID := range taggedUserIDs {
		tagged = append(tagged, entity.NewPostTaggedUser(post.ID, userID, position))
	}
	if err := s.taggedUserRepo.ReplaceForPost(ctx, tx, post.ID, tagged); err != nil {
		return fmt.Errorf("tagged user persistence failed: %w", err)
	}

	if s.outboxRepo == nil {
		return nil
	}
	for _, userID := range taggedUserIDs {
		if userID == callerID {
			continue
		}
		payload := map[string]any{
			"post_id":        post.ID.String(),
			"author_id":      callerID.String(),
			"tagged_user_id": userID.String(),
			"created_at":     post.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
		key := fmt.Sprintf("post.tagged.%s.%s", post.ID.String(), userID.String())
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventPostTagged, uuid.Nil, payload, key)); err != nil {
			return fmt.Errorf("insert tagged outbox event failed: %w", err)
		}
	}
	return nil
}

// CreatePostWithResourceOccurrence creates content and persists the
// canonical resource occurrence in the same transaction.
func (s *PostService) CreatePostWithResourceOccurrence(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	caption string,
	visibility entity.Visibility,
	locationLabel *string,
	latitude *float64,
	longitude *float64,
	occurrence *entity.PostResourceOccurrenceIdentity,
	tags []string,
	mentions []MentionOccurrenceInput,
) (*entity.Post, error) {
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}
	if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(caption) == "" && (occurrence == nil || occurrence.Operation != entity.PostResourceOccurrenceOperationShareToFeed) {
		return nil, fmt.Errorf("post must contain text or media")
	}
	if !visibility.IsValid() {
		visibility = entity.VisibilityPublic
	}
	if occurrence != nil && !occurrence.Operation.IsValid() {
		return nil, fmt.Errorf("invalid operation: %s", occurrence.Operation)
	}
	if occurrence != nil && occurrence.Operation == entity.PostResourceOccurrenceOperationDirectCommerceInsertPost && !occurrence.ResourceType.CanDirectCommerceInsert() {
		return nil, fmt.Errorf("invalid resource type for direct commerce insert: %s", occurrence.ResourceType)
	}
	if occurrence != nil && !occurrence.ResourceType.IsValid() {
		return nil, fmt.Errorf("invalid resource type: %s", occurrence.ResourceType)
	}
	if occurrence != nil && occurrence.ResourceID == uuid.Nil {
		return nil, fmt.Errorf("resource id is required")
	}
	if occurrence != nil {
		// Commerce Response authorization (ForSale / Auction) is delegated to
		// the canonical Commerce Response boundary for direct_commerce_insert_post
		// operations. Non-commerce resource types and share_to_feed operations
		// retain their own validation.
		if occurrence.Operation == entity.PostResourceOccurrenceOperationDirectCommerceInsertPost {
			switch occurrence.ResourceType {
			case entity.PostResourceOccurrenceResourceTypeForSale:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeForSale, occurrence.ResourceID); err != nil {
					return nil, err
				}
			case entity.PostResourceOccurrenceResourceTypeAuction:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeAuction, occurrence.ResourceID); err != nil {
					return nil, err
				}
			case entity.PostResourceOccurrenceResourceTypePost:
				if err := s.validatePostTarget(ctx, tx, callerID, occurrence.ResourceID.String()); err != nil {
					return nil, err
				}
			case entity.PostResourceOccurrenceResourceTypeProfile:
				if err := s.validateProfileTarget(ctx, tx, occurrence.ResourceID.String()); err != nil {
					return nil, err
				}
			default:
				return nil, fmt.Errorf("invalid resource type for direct commerce insert: %s", occurrence.ResourceType)
			}
		} else {
			// share_to_feed and other non-commerce operations: validate resource
			// existence and displayability. Commerce resource types (ForSale, Auction)
			// route through the canonical Commerce Response validator. Non-commerce
			// types use their own validation.
			switch occurrence.ResourceType {
			case entity.PostResourceOccurrenceResourceTypePost:
				if err := s.validatePostTarget(ctx, tx, callerID, occurrence.ResourceID.String()); err != nil {
					return nil, err
				}
				// Canonical public-only repost rule. Viewer access above only
				// decides who may read the original; it never grants the right
				// to redistribute it through a public carrier.
				if isShareToFeedOfPost(occurrence) {
					if err := s.validatePublicOnlyRepostTarget(ctx, tx, occurrence.ResourceID); err != nil {
						return nil, err
					}
				}
			case entity.PostResourceOccurrenceResourceTypeForSale:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeForSale, occurrence.ResourceID); err != nil {
					return nil, err
				}
			case entity.PostResourceOccurrenceResourceTypeAuction:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeAuction, occurrence.ResourceID); err != nil {
					return nil, err
				}
			case entity.PostResourceOccurrenceResourceTypeProfile:
				if err := s.validateProfileTarget(ctx, tx, occurrence.ResourceID.String()); err != nil {
					return nil, err
				}
			default:
				return nil, fmt.Errorf("invalid resource type: %s", occurrence.ResourceType)
			}
		}
	}

	if err := validateMentionInputs(ctx, tx, mentions); err != nil {
		return nil, err
	}

	post := entity.NewPost(callerID, caption)
	post.Visibility = visibility
	post.LocationLabel = locationLabel
	post.Latitude = latitude
	post.Longitude = longitude
	// Repost attribution: share_to_feed of content must carry original_author_id for feed governance.
	if occurrence != nil && occurrence.Operation == entity.PostResourceOccurrenceOperationShareToFeed && occurrence.ResourceType == entity.PostResourceOccurrenceResourceTypePost {
		orig, err := s.postRepo.GetByID(ctx, tx, occurrence.ResourceID)
		if err == nil && orig != nil {
			oa := orig.AuthorID
			post.OriginalAuthorID = &oa
		}
	}

	if err := s.postRepo.Create(ctx, tx, post); err != nil {
		return nil, fmt.Errorf("create content failed: %w", err)
	}

	if occurrence != nil {
		occ := entity.NewPostResourceOccurrence(post.ID, callerID, occurrence)
		if err := createPostResourceOccurrence(ctx, tx, s.postRepo, occ); err != nil {
			return nil, err
		}
	}

	if len(tags) > 0 {
		if err := s.postRepo.InsertTags(ctx, tx, post.ID, tags); err != nil {
			_ = err
		} else {
			post.Tags = tags
		}
	}

	// Persist canonical Mention occurrences — same deterministic contract as
	// every other Post creation path.
	if err := s.persistMentions(ctx, tx, post, callerID, mentions); err != nil {
		return nil, err
	}

	return post, nil
}

// validatePostTarget validates that the caller's viewer is authorized to ACCESS the source content.
// Viewer-aware: follows canonical access authority (visibility + hidden/deleted + author lifecycle + block).
// YOU CANNOT CREATE A REFERENCE TO A CONTENT RESOURCE YOU CANNOT ACCESS.
func (s *PostService) validatePostTarget(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	postID string,
) error {
	targetID, err := uuid.Parse(postID)
	if err != nil {
		return fmt.Errorf("invalid target_id for content: %w", err)
	}

	// Viewer-aware check: reuse canonical visibility gate.
	if _, err := s.GetPostVisibleToViewer(ctx, tx, viewerID, targetID); err != nil {
		return fmt.Errorf("content not found: %w", err)
	}
	// Block parity: if viewer blocked source author or vice versa, deny reference creation.
	// Canonical: SocialRepository.ExistsBlock (bidirectional, transaction-aware).
	if viewerID != uuid.Nil && s.blockChecker != nil && tx != nil {
		if src, sErr := s.postRepo.GetByID(ctx, tx, targetID); sErr == nil && src != nil && src.AuthorID != viewerID {
			blocked, err := s.blockChecker.ExistsBlock(ctx, tx, viewerID, src.AuthorID)
			if err != nil {
				return fmt.Errorf("content not found: %w", err)
			}
			if blocked {
				return fmt.Errorf("content not found: blocked")
			}
		}
	}

	return nil
}

// validateCommerceReference validates that the referenced commerce resource
// exists and is in a valid state for display/reference. This is displayability
// validation, NOT ownership authorization — any user may reference any displayable
// commerce resource. Ownership and capability authority remain in the commerce domain.
func (s *PostService) validateCommerceReference(
	ctx context.Context,
	tx db.Tx,
	resourceType commerceResponse.ResourceType,
	resourceID uuid.UUID,
) error {
	if s.commerceRefValidator == nil {
		// Fallback: canonical validator not wired. Return an explicit error
		// rather than silently passing.
		return fmt.Errorf("commerce resource validator not configured")
	}
	if err := s.commerceRefValidator.ValidatePublicReference(ctx, tx, resourceType, resourceID); err != nil {
		switch {
		case errors.Is(err, commerceResponse.ErrResourceNotFound):
			return &ShareTargetNotFoundError{TargetKind: string(resourceType), TargetID: resourceID.String()}
		case errors.Is(err, commerceResponse.ErrResourceNotDisplayable):
			return shareTargetStatusError(string(resourceType), "invalid", resourceID.String())
		default:
			return err
		}
	}
	return nil
}

// validateProfileTarget validates that a user profile exists and is in a shareable state
func (s *PostService) validateProfileTarget(
	ctx context.Context,
	tx db.Tx,
	profileID string,
) error {
	query := `
		SELECT id, account_status, deleted_at
		FROM users
		WHERE id = $1
	`

	var id uuid.UUID
	var accountStatus string
	var deletedAt sql.NullTime

	err := tx.QueryRow(ctx, query, profileID).Scan(&id, &accountStatus, &deletedAt)
	if err != nil {
		return shareTargetNotFoundError("user profile", profileID, err)
	}

	// Reject if deleted
	if deletedAt.Valid {
		return shareTargetDeletedError("user profile", profileID)
	}

	// Reject if banned
	if accountStatus == "banned" {
		return fmt.Errorf("cannot share banned user profile: %s", profileID)
	}

	return nil
}

// DeletePost soft-deletes content.
// AUTHORIZATION: Owner-only. There is no admin override path on content
// mutation; privileged content-state changes flow through the governance
// moderation pipeline (Case → Decision → Enforcement), never this service.
// ENFORCES: Deleted content cannot transition back (terminal state).
func (s *PostService) DeletePost(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
) error {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Lock content for update
	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		return err
	}

	// AUTHORIZATION: Owner-only (system caller aside). No admin override
	// exists on content mutation.
	if !auth.IsSystemCaller(callerID) && post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}

	// Transition state (owner deletion -> Trash)
	if err := post.DeleteByUser(); err != nil {
		return fmt.Errorf("delete content failed: %w", err)
	}

	// Persist changes
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("update content failed: %w", err)
	}

	return nil
}

// HidePost marks content as hidden without changing status.
// AUTHORIZATION: Owner-only (same canonical rule as DeletePost).
func (s *PostService) HidePost(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
) error {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Lock content for update
	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		return err
	}

	// AUTHORIZATION: Owner-only (system caller aside). No admin override
	// exists on content mutation.
	if !auth.IsSystemCaller(callerID) && post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}

	// Hide content
	if err := post.Hide(); err != nil {
		return fmt.Errorf("hide content failed: %w", err)
	}

	// Persist changes
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("update content failed: %w", err)
	}

	return nil
}

// UnhidePost marks content as visible without changing status.
// AUTHORIZATION: Owner-only (same canonical rule as DeletePost).
func (s *PostService) UnhidePost(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
) error {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Lock content for update
	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		return err
	}

	// AUTHORIZATION: Owner-only (system caller aside). No admin override
	// exists on content mutation.
	if !auth.IsSystemCaller(callerID) && post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}

	// Unhide content
	if err := post.Unhide(); err != nil {
		return fmt.Errorf("unhide content failed: %w", err)
	}

	// Persist changes
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("update content failed: %w", err)
	}

	return nil
}

// GetPost retrieves content without locking.
func (s *PostService) GetPost(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) (*entity.Post, error) {
	return s.postRepo.GetByID(ctx, tx, postID)
}

// GetPostPublic retrieves content for public-facing reads with visibility hardening.
//
// VISIBILITY INTEGRITY V1:
// - Returns "not found" error for deleted content (status = 'deleted')
// - This ensures public-facing reads don't leak deleted/moderated content
// - Internal/admin flows should use GetPost() directly for full access
//
// Use this method for:
// - Public API endpoints where users read content
// - Feed generation and content discovery
// - Cross-domain references where visibility should be enforced
func (s *PostService) GetPostPublic(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) (*entity.Post, error) {
	if s == nil || s.postRepo == nil {
		// A missing repository is a wiring/configuration defect, not a
		// not-found: it must surface as an infrastructure error (5xx), never as
		// a non-leaking 404.
		return nil, fmt.Errorf("content repository not configured")
	}

	post, err := s.postRepo.GetByID(ctx, tx, postID)
	if err != nil {
		return nil, err
	}

	if err := s.validatePublicPostVisibility(ctx, tx, post); err != nil {
		return nil, err
	}

	return post, nil
}

// validatePublicPostVisibility enforces the public-read boundary for a
// content row. The caller decides whether to surface the content or hide it as
// "not found".
//
// Rules:
//   - hide deleted or hidden content
//   - hide content whose own author is not active
//   - if the content is a content-type repost, also validate the repost target
//     content, its author lifecycle, and that the original is still public
//     (a non-public original stops the carrier from being a public repost)
func (s *PostService) validatePublicPostVisibility(
	ctx context.Context,
	tx db.Tx,
	post *entity.Post,
) error {
	if post == nil {
		return entity.ErrPostNotFound
	}

	if post.Status == entity.StatusDeleted || post.IsHidden {
		return entity.ErrPostNotFound
	}

	if err := s.ensurePublicAuthorActive(ctx, tx, post.AuthorID); err != nil {
		return err
	}

	if !post.IsRepost() {
		return nil
	}

	occurrence, err := getPostResourceOccurrenceByPostID(ctx, tx, s.postRepo, post.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// A repost whose resource-occurrence row is gone is malformed and
			// therefore undisplayable — the same non-leaking not-found as any
			// other undisplayable content. A genuine query failure is NOT a
			// not-found and is returned as an infrastructure error (5xx).
			return entity.ErrPostNotFound
		}
		return fmt.Errorf("content resource occurrence lookup failed: %w", err)
	}
	if occurrence == nil || occurrence.ResourceType() != entity.PostResourceOccurrenceResourceTypePost {
		return nil
	}

	targetID := occurrence.SourceID()
	targetPost, err := s.postRepo.GetByID(ctx, tx, targetID)
	if err != nil {
		return err
	}

	if targetPost.Status == entity.StatusDeleted || targetPost.IsHidden || targetPost.DeletedAt != nil {
		return entity.ErrPostNotFound
	}

	// Repost lifecycle: a public carrier may only be distributed while its
	// original stays public. CanViewPost answers who may READ the original;
	// it does not authorize a public repost of a followers_only/private source.
	if !isPublicRepostOriginal(targetPost) {
		return entity.ErrPostNotFound
	}

	return s.validatePublicPostVisibility(ctx, tx, targetPost)
}

// ensurePublicAuthorActive returns "content not found" unless the author row
// exists, is not soft-deleted, and is active.
func (s *PostService) ensurePublicAuthorActive(ctx context.Context, tx db.Tx, authorID uuid.UUID) error {
	if authorID == uuid.Nil {
		return entity.ErrPostNotFound
	}

	var status string
	var deleted bool
	err := tx.QueryRow(ctx, `
		SELECT account_status, (deleted_at IS NOT NULL)
		FROM users
		WHERE id = $1
	`, authorID).Scan(&status, &deleted)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// The author row does not exist — the content is undisplayable.
			return entity.ErrPostNotFound
		}
		// A genuine lookup failure must never masquerade as not-found.
		return fmt.Errorf("author lifecycle lookup failed: %w", err)
	}

	if status != "active" || deleted {
		return entity.ErrPostNotFound
	}

	return nil
}

// GetPostVisibleToViewer retrieves content for viewer-aware comment gating (V-VISIBILITY).
// Owner sees all (public/followers_only/private already filtered by GetPostPublic for public, but private ownership bypasses follower check).
// Followers see public+followers_only, strangers see public only. Private is owner-only.
// Deleted/hidden/banned handled by GetPostPublic (fail-closed to "not found").
func (s *PostService) GetPostVisibleToViewer(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	postID uuid.UUID,
) (*entity.Post, error) {
	post, err := s.GetPostPublic(ctx, tx, postID)
	if err != nil {
		return nil, err
	}

	// The viewer-visibility DECISION is the ONE domain rule
	// (entity.CanViewPost) that the projection surfaces also apply, so the
	// detail/comment-write gate and the Feed/Chat/Share projections can never
	// drift apart. The lifecycle facts in the input are the POST-GATE truth:
	// GetPostPublic has already denied deleted/hidden/inactive-author content
	// (including to the owner), so only the relationship fact still needs a
	// query. Block is NOT evaluated here — it is a handler-level concern and the
	// service deliberately does not own it (see adversarial_access_test).
	followsAuthor := false
	if viewerID != uuid.Nil && viewerID != post.AuthorID &&
		post.Visibility.Normalize() == entity.VisibilityFollowersOnly {
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_follows WHERE follower_id = $1 AND following_id = $2)`, viewerID, post.AuthorID).Scan(&followsAuthor); err != nil {
			return nil, fmt.Errorf("visibility follower check failed: %w", err)
		}
	}

	if !entity.CanViewPost(entity.PostAccessInput{
		ViewerID:      viewerID,
		AuthorID:      post.AuthorID,
		Status:        post.Status,
		Visibility:    post.Visibility,
		IsHidden:      post.IsHidden,
		Deleted:       post.DeletedAt != nil,
		AuthorActive:  true, // enforced by GetPostPublic above
		FollowsAuthor: followsAuthor,
	}) {
		return nil, entity.ErrPostNotFound
	}

	return post, nil
}

// ListByAuthor retrieves content by author ID with cursor-based pagination.
// Returns active, non-deleted content by the author.
func (s *PostService) ListTrending(ctx context.Context, tx db.Tx, viewerID uuid.UUID, limit int, cursor string) ([]postrepo.TrendingPost, string, error) {
	r, ok := s.postRepo.(postrepo.TrendingRepository)
	if !ok {
		return nil, "", fmt.Errorf("trending repository unavailable")
	}
	return r.ListTrending(ctx, tx, viewerID, limit, cursor, time.Now().Add(-7*24*time.Hour))
}

func (s *PostService) ListByAuthor(
	ctx context.Context,
	tx db.Tx,
	authorID uuid.UUID,
	viewerID uuid.UUID,
	limit int,
	cursor string,
) ([]*entity.Post, string, error) {
	return s.postRepo.ListByAuthor(ctx, tx, authorID, viewerID, limit, cursor)
}

// ListTrash returns the authenticated owner's own Trash. Ownership is derived
// from callerID (the token identity), never from a client-supplied author ID.
func (s *PostService) ListTrash(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	limit int,
	cursor string,
) ([]*entity.Post, string, error) {
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, "", err
	}
	repo, ok := s.postRepo.(postrepo.TrashRepository)
	if !ok {
		return nil, "", fmt.Errorf("trash repository unavailable")
	}
	return repo.ListDeletedByAuthor(ctx, tx, callerID, limit, cursor)
}

// RestorePost restores an owner-deleted Post within the retention window.
// Moderation deletions are never restorable through this owner path.
func (s *PostService) RestorePost(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
) error {
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		return err
	}
	if post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}
	if err := post.Restore(time.Now()); err != nil {
		return err
	}
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("restore content failed: %w", err)
	}
	return nil
}

// PermanentlyDeletePost removes an owner-deleted Post immediately.
// The Post must still belong to the caller's Trash: moderation deletions and
// active Posts are never accepted here.
func (s *PostService) PermanentlyDeletePost(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
) error {
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		return err
	}
	if post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}
	if post.Status != entity.StatusDeleted || post.DeletedAt == nil {
		return entity.ErrPostNotDeleted
	}
	if post.DeletionSource != entity.DeletionSourceUser {
		return entity.ErrPostDeletedByModeration
	}

	repo, ok := s.postRepo.(postrepo.TrashRepository)
	if !ok {
		return fmt.Errorf("trash repository unavailable")
	}
	deleted, err := repo.HardDelete(ctx, tx, postID, time.Time{})
	if err != nil {
		return err
	}
	if !deleted {
		return entity.ErrPostNotDeleted
	}
	return nil
}

// GetPostMedia retrieves all media for a content.
func (s *PostService) GetPostMedia(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) ([]*entity.PostMedia, error) {
	return s.postRepo.GetMedia(ctx, tx, postID)
}

// AddMedia adds media attachments to content.
// AUTHORIZATION: Only the author can add media to their content.
func (s *PostService) AddMedia(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
	mediaItems []struct {
		MediaURL   string
		MediaType  entity.MediaType
		Position   int
		Blurhash   *string
		DurationMs *int
		Width      *int
		Height     *int
	},
) error {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Get content to verify ownership
	post, err := s.postRepo.GetByID(ctx, tx, postID)
	if err != nil {
		return err
	}

	// AUTHORIZATION: Only author can add media
	if !auth.IsSystemCaller(callerID) && post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}

	// Build media entities
	media := make([]*entity.PostMedia, len(mediaItems))
	for i, item := range mediaItems {
		media[i] = entity.NewPostMedia(postID, item.MediaURL, item.MediaType, item.Position)
		media[i].Blurhash = item.Blurhash
		media[i].DurationMs = item.DurationMs
		media[i].Width = item.Width
		media[i].Height = item.Height
		media[i].Status = string(mediaref.StatusForNewRow(string(item.MediaType)))
	}

	// Persist media
	if err := s.postRepo.CreateMedia(ctx, tx, media); err != nil {
		return fmt.Errorf("create media failed: %w", err)
	}

	return nil
}

// GetLikeCount returns the number of likes for a content.
func (s *PostService) GetLikeCount(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) (int, error) {
	return s.likeRepo.CountLikes(ctx, tx, postID)
}

// GetCommentCount returns the number of non-deleted top-level comments for a content.
//
// C7C — canonical CommentCount source for EngagementResponse.
// Delegates to CommentRepositoryImpl.CountTopLevelCommentsByPost.
// CommentRepositoryImpl is stateless (zero-value struct); constructing it
// here is zero-cost and avoids adding a commentRepo field to PostService.
func (s *PostService) GetCommentCount(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) (int, error) {
	repo := postrepo.NewCommentRepository()
	return repo.CountTopLevelCommentsByPost(ctx, tx, postID)
}

// IsLiked checks if a user has liked a content.
func (s *PostService) IsLiked(
	ctx context.Context,
	tx db.Tx,
	userID, postID uuid.UUID,
) (bool, error) {
	return s.likeRepo.ExistsLike(ctx, tx, postID, userID)
}

// ============================================================================
// MODERATION INTEGRATION
// ============================================================================

// SoftDeleteForModeration soft-deletes content due to moderation removal.
//
// STRICT BOUNDARY RULES:
// - NO ownership check (moderation overrides ownership)
// - NO auth check (called from outbox worker)
// - Idempotent: safe to call on already-deleted content
//
// This method is called by the moderation event handler when a content
// is removed via moderation.case with decision=removed.
func (s *PostService) SoftDeleteForModeration(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) error {
	// Lock content for update
	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		// If content not found, treat as success (idempotent)
		// This can happen if content was already deleted
		return nil
	}

	// Transition to deleted state (bypasses ownership check). The entity
	// method is idempotent; if the Post was already owner-deleted, moderation
	// provenance overrides it so the owner can no longer restore it.
	if err := post.DeleteForModeration(); err != nil {
		return fmt.Errorf("moderation delete content failed: %w", err)
	}

	// Persist changes
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("moderation update content failed: %w", err)
	}

	return nil
}

// RestoreFromModeration restores content that was soft-deleted due to moderation.
//
// STRICT BOUNDARY RULES:
// - NO ownership check (moderation overrides ownership)
// - NO auth check (called from outbox worker)
// - Idempotent: safe to call on already-restored content
//
// This method is called by the moderation event handler when an appeal
// is approved, restoring content that was previously removed.
func (s *PostService) RestoreFromModeration(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) error {
	// Lock content for update
	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		// If content not found, treat as success (idempotent)
		return nil
	}

	// Already restored? Idempotent - return success.
	//
	// We key idempotency off the deletion marker rather than status alone so
	// a partially restored row (status flipped but deleted_at still set) can
	// be repaired by the moderation restore path.
	if post.DeletedAt == nil && post.Status != entity.StatusDeleted {
		return nil
	}

	// Restore content to the active public state.
	post.Status = entity.StatusActive

	// Clear the moderation delete marker so public repositories can surface
	// the row again. Preserve hidden state and all ownership/content fields.
	post.DeletedAt = nil
	post.DeletionSource = ""
	post.UpdatedAt = time.Now()

	// Persist changes
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("moderation restore content failed: %w", err)
	}

	return nil
}

// ============================================================================
// SHARE TO FEED: canonical internal share writer
// ============================================================================

// CreateShareToFeedRequest holds the parameters for sharing any supported
// object (content, for_sale, auction, profile) to the feed.
//
// The request carries identity only: target type + target ID + optional
// caption. There is no client preview, no client attribution, and no
// entrypoint metadata. Attribution (original_author_id) is server-derived
// inside CreatePostWithResourceOccurrence for content-type shares.
type CreateShareToFeedRequest struct {
	// TargetType is the canonical type of the object being shared
	TargetType entity.ShareTargetType

	// TargetID is the canonical ID of the object being shared
	TargetID uuid.UUID

	// Caption is the optional caption from the sharer
	// If empty, the share entry will have no caption
	Caption string
}

// CreateShareToFeed shares any supported object to the feed.
//
// - Creates a NEW Post row owned by the sharer (the feed entry)
// - Persists one share_to_feed occurrence identifying the source object
// - Source object is NOT mutated and its internals are NOT copied
// - Post-type shares carry server-derived original_author_id attribution
//
// AUTHORIZATION: Any active user can share any displayable object, except
// that a content (post) original must be public — followers_only and private
// originals are never eligible for Share to Post, regardless of caller.
// ENFORCES: The source object must exist and be referenceable, and the
// canonical public-only repost rule is applied by CreatePostWithResourceOccurrence.
func (s *PostService) CreateShareToFeed(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	req *CreateShareToFeedRequest,
) (*entity.Post, error) {
	if req == nil {
		return nil, fmt.Errorf("share to feed input is required")
	}

	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}

	// ACCOUNT STATUS: Check if caller's account is active
	if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
		return nil, err
	}

	if err := validateShareTargetType(req.TargetType); err != nil {
		return nil, err
	}
	if req.TargetID == uuid.Nil {
		return nil, fmt.Errorf("share target id is required")
	}

	var occurrence *entity.PostResourceOccurrenceIdentity
	switch req.TargetType {
	case entity.ShareTargetTypePost:
		// Target validation is owned by the single canonical writer below
		// (validatePostTarget + validatePublicOnlyRepostTarget). No separate
		// "shareable" loader: two target resolvers would be two authorities.
		occurrence = &entity.PostResourceOccurrenceIdentity{
			Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: entity.PostResourceOccurrenceResourceTypePost,
			ResourceID:   req.TargetID,
		}
	case entity.ShareTargetTypeForSale, entity.ShareTargetTypeAuction, entity.ShareTargetTypeProfile:
		occurrence = &entity.PostResourceOccurrenceIdentity{
			Operation:    entity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: shareTargetTypeToOccurrenceType(req.TargetType),
			ResourceID:   req.TargetID,
		}
	default:
		return nil, fmt.Errorf("invalid share target type: %s", req.TargetType)
	}

	// Single canonical writer for share_to_feed (validation + server-derived
	// attribution inside CreatePostWithResourceOccurrence). A repost names no
	// place of its own and carries no pin.
	return s.CreatePostWithResourceOccurrence(ctx, tx, callerID, req.Caption, entity.VisibilityPublic, nil, nil, nil, occurrence, nil, nil)
}

// shareTargetTypeToOccurrenceType maps the canonical share target vocabulary
// to the occurrence resource vocabulary.
func shareTargetTypeToOccurrenceType(targetType entity.ShareTargetType) entity.PostResourceOccurrenceResourceType {
	switch targetType {
	case entity.ShareTargetTypePost:
		return entity.PostResourceOccurrenceResourceTypePost
	case entity.ShareTargetTypeForSale:
		return entity.PostResourceOccurrenceResourceTypeForSale
	case entity.ShareTargetTypeAuction:
		return entity.PostResourceOccurrenceResourceTypeAuction
	case entity.ShareTargetTypeProfile:
		return entity.PostResourceOccurrenceResourceTypeProfile
	default:
		return ""
	}
}

// UpdateCaptionAndVisibility updates content caption and visibility.
// AUTHORIZATION: Only the author can update their content.
// ENFORCES: Post must exist and caller must be the author.
func (s *PostService) UpdateCaptionAndVisibility(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	postID uuid.UUID,
	caption *string,
	visibility *string,
) error {
	// Validate caller
	if err := auth.ValidateCaller(callerID); err != nil {
		return err
	}

	// Get content with lock for update
	post, err := s.postRepo.GetForUpdate(ctx, tx, postID)
	if err != nil {
		return fmt.Errorf("get content for update failed: %w", err)
	}

	// AUTHORIZATION: Only author can update
	if !auth.IsSystemCaller(callerID) && post.AuthorID != callerID {
		return auth.ErrOwnerRequired
	}

	// Update caption if provided
	if caption != nil {
		post.Caption = caption
	}

	// Update visibility only — is_hidden is pure moderation authority, never synced with visibility.
	if visibility != nil {
		post.Visibility = entity.Visibility(*visibility).Normalize()
	}

	// Persist changes
	if err := s.postRepo.Update(ctx, tx, post); err != nil {
		return fmt.Errorf("update content failed: %w", err)
	}

	return nil
}

// ============================================================================
// CONTENT CREATE IDEMPOTENCY — actor-scoped, transaction-atomik, fingerprint
// ============================================================================

// PostCreateMediaInput is the canonical media shape for idempotency fingerprint.
// Blurhash and the client-provisional video metadata ride along for
// persistence but are NEVER part of identity.
type PostCreateMediaInput struct {
	URL        string
	Type       entity.MediaType
	Blurhash   *string
	DurationMs *int
	Width      *int
	Height     *int
}

// contentIdempotencyKey derives the actor-scoped idempotency key.
// Different actors with same raw key must not collide (task §3.A, §8.E).
func postIdempotencyKey(actorID uuid.UUID, rawKey string) string {
	return fmt.Sprintf("post.create:%s:%s", actorID.String(), rawKey)
}

// contentCreateFingerprint encodes the logical operation for mismatch detection.
// Same actor + same key + different payload → ErrIdempotencyConflict (task §3.C).
func postCreateFingerprint(
	callerID uuid.UUID,
	caption string,
	visibility entity.Visibility,
	locationLabel *string,
	latitude *float64,
	longitude *float64,
	tags []string,
	mentions []MentionOccurrenceInput,
	taggedUserIDs []uuid.UUID,
	occurrence *entity.PostResourceOccurrenceIdentity,
	media []PostCreateMediaInput,
) string {
	labelStr := "<nil>"
	if locationLabel != nil {
		labelStr = *locationLabel
	}
	latStr := "<nil>"
	if latitude != nil {
		latStr = fmt.Sprintf("%.8f", *latitude)
	}
	lngStr := "<nil>"
	if longitude != nil {
		lngStr = fmt.Sprintf("%.8f", *longitude)
	}
	tagsCopy := append([]string(nil), tags...)
	sort.Strings(tagsCopy)
	tagsToken := strings.Join(tagsCopy, ",")

	// Mention occurrence order and offsets are business truth — preserve the
	// exact sequence. No user-ID sort/dedup: the same user may appear more
	// than once at different offsets, and payloads that differ only in
	// occurrence order must not be treated as the same request.
	mentionTokens := make([]string, len(mentions))
	for i, mention := range mentions {
		mentionTokens[i] = fmt.Sprintf("%s:%d:%d", mention.UserID.String(), mention.StartOffset, mention.EndOffset)
	}
	mentionToken := strings.Join(mentionTokens, ",")

	// Tag People order is business truth (selection order) — preserve it.
	taggedTokens := make([]string, len(taggedUserIDs))
	for i, id := range taggedUserIDs {
		taggedTokens[i] = id.String()
	}
	taggedToken := strings.Join(taggedTokens, ",")

	occToken := "<nil>"
	if occurrence != nil {
		occToken = fmt.Sprintf("%s:%s:%s", occurrence.Operation, occurrence.ResourceType, occurrence.ResourceID.String())
	}

	mediaTokens := make([]string, len(media))
	for i, m := range media {
		mediaTokens[i] = fmt.Sprintf("%s:%s", m.URL, string(m.Type))
	}
	// Media order is business truth (canonical photos→videos, position matters) — preserve sequence, do NOT sort.
	mediaToken := strings.Join(mediaTokens, ",")

	return fmt.Sprintf(
		"post.create:%s:%s:%s:%s:%s:%s:%s:%s:%s:%s:%s",
		callerID.String(),
		caption,
		string(visibility.Normalize()),
		labelStr,
		latStr,
		lngStr,
		tagsToken,
		mentionToken,
		taggedToken,
		occToken,
		mediaToken,
	)
}

func isPostIdempotencyOperationConflict(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "different operation")
}

// CreatePostIdempotent is the canonical idempotent entry for plain content creation.
// It claims the actor-scoped idempotency key inside the same tx as the content row,
// so concurrent same-key requests cannot create two rows (DB UNIQUE).
// On replay (created==false) it returns the original content without re-executing side-effects.
func (s *PostService) CreatePostIdempotent(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	idempotencyKey string,
	caption string,
	visibility entity.Visibility,
	locationLabel *string,
	latitude *float64,
	longitude *float64,
	tags []string,
	mentions []MentionOccurrenceInput,
	taggedUserIDs []uuid.UUID,
	media []PostCreateMediaInput,
) (*entity.Post, bool, error) {
	if idempotencyKey == "" {
		return nil, false, fmt.Errorf("idempotency key is required")
	}
	if s.idempotencyRepo == nil {
		return nil, false, fmt.Errorf("idempotency repository not configured")
	}
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, false, err
	}
	if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
		return nil, false, err
	}
	if strings.TrimSpace(caption) == "" && len(media) == 0 {
		return nil, false, fmt.Errorf("post must contain text or media")
	}
	if !visibility.IsValid() {
		visibility = entity.VisibilityPublic
	}
	if err := validateMentionInputs(ctx, tx, mentions); err != nil {
		return nil, false, err
	}
	fingerprint := postCreateFingerprint(callerID, caption, visibility, locationLabel, latitude, longitude, tags, mentions, taggedUserIDs, nil, media)
	compositeKey := postIdempotencyKey(callerID, idempotencyKey)
	claimedID := uuid.New()
	rec, created, err := s.idempotencyRepo.GetOrCreate(ctx, tx, compositeKey, fingerprint, claimedID)
	if err != nil {
		if isPostIdempotencyOperationConflict(err) {
			return nil, false, fmt.Errorf("%w: %v", entity.ErrIdempotencyConflict, err)
		}
		return nil, false, fmt.Errorf("idempotency claim failed: %w", err)
	}
	if !created {
		existing, err := s.postRepo.GetByID(ctx, tx, rec.EntityID)
		if err != nil {
			return nil, false, fmt.Errorf("idempotency replay fetch failed: %w", err)
		}
		return existing, false, nil
	}
	validTaggedUserIDs, err := s.validateTaggedUserIDs(ctx, tx, taggedUserIDs)
	if err != nil {
		return nil, false, err
	}
	postID := rec.EntityID
	// Create content with the claimed ID so the idempotency record and content row share identity.
	post := entity.NewPost(callerID, caption)
	post.ID = postID
	post.Visibility = visibility.Normalize()
	post.LocationLabel = locationLabel
	post.Latitude = latitude
	post.Longitude = longitude
	if err := s.postRepo.Create(ctx, tx, post); err != nil {
		return nil, false, fmt.Errorf("create content failed: %w", err)
	}
	if len(tags) > 0 {
		if err := s.postRepo.InsertTags(ctx, tx, post.ID, tags); err != nil {
			_ = err
		} else {
			post.Tags = tags
		}
	}
	if err := s.persistMentions(ctx, tx, post, callerID, mentions); err != nil {
		return nil, false, err
	}
	if err := s.persistTaggedUsers(ctx, tx, post, callerID, validTaggedUserIDs); err != nil {
		return nil, false, err
	}
	if len(media) > 0 {
		mediaEntities := make([]*entity.PostMedia, len(media))
		for i, m := range media {
			mediaEntities[i] = entity.NewPostMedia(post.ID, m.URL, m.Type, i)
			mediaEntities[i].Blurhash = m.Blurhash
			mediaEntities[i].DurationMs = m.DurationMs
			mediaEntities[i].Width = m.Width
			mediaEntities[i].Height = m.Height
			mediaEntities[i].Status = string(mediaref.StatusForNewRow(string(m.Type)))
		}
		if err := s.postRepo.CreateMedia(ctx, tx, mediaEntities); err != nil {
			return nil, false, fmt.Errorf("create media failed: %w", err)
		}
	}
	return post, true, nil
}

// CreatePostWithResourceOccurrenceIdempotent is the idempotent variant for creation with a canonical occurrence.
// Occurrence validation runs before the idempotency claim so invalid payloads do not poison the key.
func (s *PostService) CreatePostWithResourceOccurrenceIdempotent(
	ctx context.Context,
	tx db.Tx,
	callerID uuid.UUID,
	idempotencyKey string,
	caption string,
	visibility entity.Visibility,
	locationLabel *string,
	latitude *float64,
	longitude *float64,
	occurrence *entity.PostResourceOccurrenceIdentity,
	tags []string,
	mentions []MentionOccurrenceInput,
	taggedUserIDs []uuid.UUID,
	media []PostCreateMediaInput,
) (*entity.Post, bool, error) {
	if idempotencyKey == "" {
		return nil, false, fmt.Errorf("idempotency key is required")
	}
	if s.idempotencyRepo == nil {
		return nil, false, fmt.Errorf("idempotency repository not configured")
	}
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, false, err
	}
	if err := s.accountStatusChecker.EnsureActive(ctx, callerID); err != nil {
		return nil, false, err
	}
	if strings.TrimSpace(caption) == "" && len(media) == 0 {
		return nil, false, fmt.Errorf("post must contain text or media")
	}
	if !visibility.IsValid() {
		visibility = entity.VisibilityPublic
	}
	if occurrence != nil && !occurrence.Operation.IsValid() {
		return nil, false, fmt.Errorf("invalid operation: %s", occurrence.Operation)
	}
	if occurrence != nil && occurrence.Operation == entity.PostResourceOccurrenceOperationDirectCommerceInsertPost && !occurrence.ResourceType.CanDirectCommerceInsert() {
		return nil, false, fmt.Errorf("invalid resource type for direct commerce insert: %s", occurrence.ResourceType)
	}
	if occurrence != nil && !occurrence.ResourceType.IsValid() {
		return nil, false, fmt.Errorf("invalid resource type: %s", occurrence.ResourceType)
	}
	if occurrence != nil && occurrence.ResourceID == uuid.Nil {
		return nil, false, fmt.Errorf("resource id is required")
	}
	// Validate occurrence target before claiming idempotency (avoid poisoning on invalid target).
	if occurrence != nil {
		if occurrence.Operation == entity.PostResourceOccurrenceOperationDirectCommerceInsertPost {
			switch occurrence.ResourceType {
			case entity.PostResourceOccurrenceResourceTypeForSale:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeForSale, occurrence.ResourceID); err != nil {
					return nil, false, err
				}
			case entity.PostResourceOccurrenceResourceTypeAuction:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeAuction, occurrence.ResourceID); err != nil {
					return nil, false, err
				}
			case entity.PostResourceOccurrenceResourceTypePost:
				if err := s.validatePostTarget(ctx, tx, callerID, occurrence.ResourceID.String()); err != nil {
					return nil, false, err
				}
			case entity.PostResourceOccurrenceResourceTypeProfile:
				if err := s.validateProfileTarget(ctx, tx, occurrence.ResourceID.String()); err != nil {
					return nil, false, err
				}
			}
		} else {
			switch occurrence.ResourceType {
			case entity.PostResourceOccurrenceResourceTypePost:
				if err := s.validatePostTarget(ctx, tx, callerID, occurrence.ResourceID.String()); err != nil {
					return nil, false, err
				}
				// Same canonical rule as the non-idempotent writer: no
				// alternative creation path may emit a non-public repost.
				if isShareToFeedOfPost(occurrence) {
					if err := s.validatePublicOnlyRepostTarget(ctx, tx, occurrence.ResourceID); err != nil {
						return nil, false, err
					}
				}
			case entity.PostResourceOccurrenceResourceTypeForSale:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeForSale, occurrence.ResourceID); err != nil {
					return nil, false, err
				}
			case entity.PostResourceOccurrenceResourceTypeAuction:
				if err := s.validateCommerceReference(ctx, tx, commerceResponse.ResourceTypeAuction, occurrence.ResourceID); err != nil {
					return nil, false, err
				}
			case entity.PostResourceOccurrenceResourceTypeProfile:
				if err := s.validateProfileTarget(ctx, tx, occurrence.ResourceID.String()); err != nil {
					return nil, false, err
				}
			}
		}
	}

	if err := validateMentionInputs(ctx, tx, mentions); err != nil {
		return nil, false, err
	}
	fingerprint := postCreateFingerprint(callerID, caption, visibility, locationLabel, latitude, longitude, tags, mentions, taggedUserIDs, occurrence, media)
	compositeKey := postIdempotencyKey(callerID, idempotencyKey)
	claimedID := uuid.New()
	rec, created, err := s.idempotencyRepo.GetOrCreate(ctx, tx, compositeKey, fingerprint, claimedID)
	if err != nil {
		if isPostIdempotencyOperationConflict(err) {
			return nil, false, fmt.Errorf("%w: %v", entity.ErrIdempotencyConflict, err)
		}
		return nil, false, fmt.Errorf("idempotency claim failed: %w", err)
	}
	if !created {
		existing, err := s.postRepo.GetByID(ctx, tx, rec.EntityID)
		if err != nil {
			return nil, false, fmt.Errorf("idempotency replay fetch failed: %w", err)
		}
		return existing, false, nil
	}
	validTaggedUserIDs, err := s.validateTaggedUserIDs(ctx, tx, taggedUserIDs)
	if err != nil {
		return nil, false, err
	}
	postID := rec.EntityID
	post := entity.NewPost(callerID, caption)
	post.ID = postID
	post.Visibility = visibility
	post.LocationLabel = locationLabel
	post.Latitude = latitude
	post.Longitude = longitude
	if occurrence != nil && occurrence.Operation == entity.PostResourceOccurrenceOperationShareToFeed && occurrence.ResourceType == entity.PostResourceOccurrenceResourceTypePost {
		orig, err := s.postRepo.GetByID(ctx, tx, occurrence.ResourceID)
		if err == nil && orig != nil {
			oa := orig.AuthorID
			post.OriginalAuthorID = &oa
		}
	}
	if err := s.postRepo.Create(ctx, tx, post); err != nil {
		return nil, false, fmt.Errorf("create content failed: %w", err)
	}
	if occurrence != nil {
		occ := entity.NewPostResourceOccurrence(post.ID, callerID, occurrence)
		if err := createPostResourceOccurrence(ctx, tx, s.postRepo, occ); err != nil {
			return nil, false, err
		}
	}
	if len(tags) > 0 {
		if err := s.postRepo.InsertTags(ctx, tx, post.ID, tags); err != nil {
			_ = err
		} else {
			post.Tags = tags
		}
	}
	if err := s.persistMentions(ctx, tx, post, callerID, mentions); err != nil {
		return nil, false, err
	}
	if err := s.persistTaggedUsers(ctx, tx, post, callerID, validTaggedUserIDs); err != nil {
		return nil, false, err
	}
	if len(media) > 0 {
		mediaEntities := make([]*entity.PostMedia, len(media))
		for i, m := range media {
			mediaEntities[i] = entity.NewPostMedia(post.ID, m.URL, m.Type, i)
			mediaEntities[i].Blurhash = m.Blurhash
			mediaEntities[i].DurationMs = m.DurationMs
			mediaEntities[i].Width = m.Width
			mediaEntities[i].Height = m.Height
			mediaEntities[i].Status = string(mediaref.StatusForNewRow(string(m.Type)))
		}
		if err := s.postRepo.CreateMedia(ctx, tx, mediaEntities); err != nil {
			return nil, false, fmt.Errorf("create media failed: %w", err)
		}
	}
	return post, true, nil
}

func createPostResourceOccurrence(
	ctx context.Context,
	tx interface{},
	repo any,
	occurrence *entity.PostResourceOccurrence,
) error {
	if repo == nil {
		return fmt.Errorf("content repository does not support resource occurrences")
	}
	writer, ok := repo.(postResourceOccurrenceWriter)
	if !ok {
		return fmt.Errorf("content repository does not support resource occurrences")
	}
	return writer.CreateResourceOccurrence(ctx, tx, occurrence)
}

func getPostResourceOccurrenceByPostID(
	ctx context.Context,
	tx interface{},
	repo any,
	postID uuid.UUID,
) (*entity.PostResourceOccurrence, error) {
	if repo == nil {
		return nil, fmt.Errorf("content repository does not support resource occurrences")
	}
	reader, ok := repo.(postResourceOccurrenceReader)
	if !ok {
		return nil, fmt.Errorf("content repository does not support resource occurrences")
	}
	return reader.GetResourceOccurrenceByPostID(ctx, tx, postID)
}

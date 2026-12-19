package repository

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// PostRepositoryImpl handles content persistence using pgx-based DB layer.
type PostRepositoryImpl struct{}

// NewPostRepository creates a new PostRepository.
func NewPostRepository() *PostRepositoryImpl {
	return &PostRepositoryImpl{}
}

// Create persists a new content within a transaction.
func (r *PostRepositoryImpl) Create(
	ctx context.Context,
	tx interface{},
	post *entity.Post,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		INSERT INTO posts (
			id, author_id, status, caption,
			location_label, latitude, longitude,
			is_hidden,
			original_author_id,
			visibility,
			created_at, updated_at, deleted_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`,
		post.ID,
		post.AuthorID,
		string(post.Status),
		post.Caption,
		post.LocationLabel,
		post.Latitude,
		post.Longitude,
		post.IsHidden,
		post.OriginalAuthorID,
		string(post.Visibility.Normalize()),
		post.CreatedAt,
		post.UpdatedAt,
		post.DeletedAt,
	)

	if err != nil {
		return fmt.Errorf("create content failed: %w", err)
	}

	return nil
}

// CreateMedia persists media attachments within a transaction.
func (r *PostRepositoryImpl) CreateMedia(
	ctx context.Context,
	tx interface{},
	media []*entity.PostMedia,
) error {
	if len(media) == 0 {
		return nil
	}

	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	for _, m := range media {
		_, err := dbTx.Exec(ctx, `
			INSERT INTO post_media (id, post_id, media_url, media_type, position, blurhash, duration_ms, width, height, status, created_at, thumbnail_url)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		`,
			m.ID,
			m.PostID,
			m.MediaURL,
			string(m.MediaType),
			m.Position,
			m.Blurhash,
			m.DurationMs,
			m.Width,
			m.Height,
			m.Status,
			m.CreatedAt,
			m.ThumbnailURL,
		)
		if err != nil {
			return fmt.Errorf("create content media failed: %w", err)
		}
	}

	return nil
}

// GetByID retrieves content without locking (for read-only operations).
func (r *PostRepositoryImpl) GetByID(
	ctx context.Context,
	tx interface{},
	id uuid.UUID,
) (*entity.Post, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	var authorID uuid.UUID
	var status string
	var caption *string
	var locationLabel *string
	var latitude, longitude *float64
	var isHidden bool
	var createdAt, updatedAt time.Time
	var deletedAt *time.Time
	var originalAuthorIDPtr *uuid.UUID
	var visibility string
	var deletionSource *string

	err := dbTx.QueryRow(ctx, `
		SELECT id, author_id, status, caption,
		       location_label, latitude, longitude,
		       is_hidden,
		       original_author_id, visibility,
		       created_at, updated_at, deleted_at, deletion_source
		FROM posts
		WHERE id = $1
	`, id).Scan(
		&id, &authorID, &status, &caption,
		&locationLabel, &latitude, &longitude,
		&isHidden,
		&originalAuthorIDPtr, &visibility,
		&createdAt, &updatedAt, &deletedAt, &deletionSource,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", entity.ErrPostNotFound, id)
		}
		return nil, fmt.Errorf("get content failed: %w", err)
	}

	post := &entity.Post{
		ID:               id,
		AuthorID:         authorID,
		Status:           entity.Status(status),
		Caption:          caption,
		LocationLabel:    locationLabel,
		Latitude:         latitude,
		Longitude:        longitude,
		IsHidden:         isHidden,
		OriginalAuthorID: originalAuthorIDPtr,
		Visibility:       entity.Visibility(visibility).Normalize(),
		CreatedAt:        createdAt,
		UpdatedAt:        updatedAt,
		DeletedAt:        deletedAt,
		DeletionSource:   deletionSourceFromDB(deletionSource),
	}

	// Fetch tags in the same transaction (fail-open: missing tags are non-fatal).
	if tags, err := r.GetTagsByPostID(ctx, tx, post.ID); err == nil {
		post.Tags = tags
	}

	return post, nil
}

// GetForUpdate retrieves content with FOR UPDATE lock.
func (r *PostRepositoryImpl) GetForUpdate(
	ctx context.Context,
	tx interface{},
	id uuid.UUID,
) (*entity.Post, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	var authorID uuid.UUID
	var status string
	var caption *string
	var locationLabel *string
	var latitude, longitude *float64
	var isHidden bool
	var createdAt, updatedAt time.Time
	var deletedAt *time.Time
	var originalAuthorIDPtr *uuid.UUID
	var visibility string
	var deletionSource *string

	err := dbTx.QueryRow(ctx, `
		SELECT id, author_id, status, caption,
		       location_label, latitude, longitude,
		       is_hidden,
		       original_author_id, visibility,
		       created_at, updated_at, deleted_at, deletion_source
		FROM posts
		WHERE id = $1
		FOR UPDATE
	`, id).Scan(
		&id, &authorID, &status, &caption,
		&locationLabel, &latitude, &longitude,
		&isHidden,
		&originalAuthorIDPtr, &visibility,
		&createdAt, &updatedAt, &deletedAt, &deletionSource,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", entity.ErrPostNotFound, id)
		}
		return nil, fmt.Errorf("get content for update failed: %w", err)
	}

	return &entity.Post{
		ID:               id,
		AuthorID:         authorID,
		Status:           entity.Status(status),
		Caption:          caption,
		LocationLabel:    locationLabel,
		Latitude:         latitude,
		Longitude:        longitude,
		IsHidden:         isHidden,
		OriginalAuthorID: originalAuthorIDPtr,
		Visibility:       entity.Visibility(visibility).Normalize(),
		CreatedAt:        createdAt,
		UpdatedAt:        updatedAt,
		DeletedAt:        deletedAt,
		DeletionSource:   deletionSourceFromDB(deletionSource),
	}, nil
}

// Update persists content changes within a transaction.
func (r *PostRepositoryImpl) Update(
	ctx context.Context,
	tx interface{},
	post *entity.Post,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		UPDATE posts
		SET caption = $2, location_label = $3,
		    latitude = $4, longitude = $5,
		    status = $6, is_hidden = $7,
		    original_author_id = $8, visibility = $9,
		    updated_at = $10, deleted_at = $11, deletion_source = $12
		WHERE id = $1
	`,
		post.ID,
		post.Caption,
		post.LocationLabel,
		post.Latitude,
		post.Longitude,
		string(post.Status),
		post.IsHidden,
		post.OriginalAuthorID,
		string(post.Visibility.Normalize()),
		post.UpdatedAt,
		post.DeletedAt,
		deletionSourceToDB(post.DeletionSource),
	)

	if err != nil {
		return fmt.Errorf("update content failed: %w", err)
	}

	return nil
}

// ListByAuthor retrieves content by author ID with cursor-based pagination.
// Viewer-aware visibility filtering:
//   - Owner sees all own content (public, followers_only, private)
//   - Followers see public + followers_only
//   - Strangers/anonymous see public only
func (r *PostRepositoryImpl) ListByAuthor(
	ctx context.Context,
	tx interface{},
	authorID uuid.UUID,
	viewerID uuid.UUID,
	limit int,
	cursor string,
) ([]*entity.Post, string, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, "", fmt.Errorf("invalid transaction type")
	}

	// F1-B1 (2026-06-14): JOIN users to exclude content from suspended/banned/deleted authors.
	// Profile feed is a public discovery surface; accounts with non-active status or deleted_at
	// set must not expose their content to other viewers.
	// V-VISIBILITY: Viewer-aware visibility filtering.
	//   - Owner sees all own content.
	//   - Followers see public + followers_only.
	//   - Strangers/anonymous see public only.
	// REPOST GOVERNANCE: a content repost is excluded once its original is no
	// longer public, regardless of who is viewing the sharer's profile.
	query := `
		SELECT c.id, c.author_id, c.status, c.caption,
		       c.location_label, c.latitude, c.longitude,
		       c.is_hidden,
		       c.original_author_id, c.visibility,
		       c.created_at, c.updated_at, c.deleted_at, c.deletion_source
		FROM posts c
		JOIN users u ON u.id = c.author_id
		LEFT JOIN user_follows f ON f.follower_id = $2 AND f.following_id = c.author_id
		WHERE c.author_id = $1 AND c.deleted_at IS NULL AND c.status = 'active' AND c.is_hidden = false
		  AND u.account_status = 'active' AND u.deleted_at IS NULL
		  AND (
		      c.author_id = $2
		      OR (f.follower_id IS NOT NULL AND c.visibility IN ('public', 'followers_only'))
		      OR (f.follower_id IS NULL AND c.visibility = 'public')
		  )
		  AND NOT (
		    c.original_author_id IS NOT NULL
		    AND EXISTS (
		      SELECT 1 FROM post_resource_occurrences occ
		      WHERE occ.post_id = c.id
		        AND occ.operation = 'share_to_feed'
		        AND occ.post_source_id IS NOT NULL
		    )
		    AND (SELECT occ.post_source_id FROM post_resource_occurrences occ WHERE occ.post_id = c.id) IS NOT NULL
		    AND EXISTS (
		      SELECT 1 FROM posts orig
		      LEFT JOIN users orig_u ON orig_u.id = orig.author_id
		      WHERE orig.id = (SELECT occ.post_source_id FROM post_resource_occurrences occ WHERE occ.post_id = c.id)
		        AND (
		          orig.is_hidden = true
		          OR orig.deleted_at IS NOT NULL
		          OR orig.status != 'active'
		          OR orig.visibility <> 'public'
		          OR orig_u.id IS NULL
		          OR orig_u.account_status != 'active'
		          OR orig_u.deleted_at IS NOT NULL
		        )
		    )
		  )
	`
	args := []interface{}{authorID, viewerID}
	argIdx := 3

	// Cursor-based pagination (composite: created_at|id)
	if cursor != "" {
		parts := strings.SplitN(cursor, "|", 2)
		if len(parts) == 2 {
			cursorCreatedAt, parseErr := time.Parse(time.RFC3339Nano, parts[0])
			cursorID, idErr := uuid.Parse(parts[1])
			if parseErr == nil && idErr == nil {
				query += fmt.Sprintf(
					" AND (c.created_at < $%d OR (c.created_at = $%d AND c.id < $%d))",
					argIdx, argIdx+1, argIdx+2,
				)
				args = append(args, cursorCreatedAt, cursorCreatedAt, cursorID)
				argIdx += 3
			}
		}
	}

	query += " ORDER BY c.created_at DESC, c.id DESC"
	query += fmt.Sprintf(" LIMIT $%d", argIdx)
	args = append(args, limit+1) // Fetch one extra to determine if there's a next page

	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list by author failed: %w", err)
	}
	defer rows.Close()

	var posts []*entity.Post
	var nextCursor string
	fetched := 0

	for rows.Next() {
		var id uuid.UUID
		var status string
		var caption *string
		var locationLabel *string
		var latitude, longitude *float64
		var isHidden bool
		var createdAt, updatedAt time.Time
		var deletedAt *time.Time
		var originalAuthorIDPtr *uuid.UUID
		var visibility string
		var deletionSource *string

		err := rows.Scan(
			&id, &authorID, &status, &caption,
			&locationLabel, &latitude, &longitude,
			&isHidden,
			&originalAuthorIDPtr, &visibility,
			&createdAt, &updatedAt, &deletedAt, &deletionSource,
		)
		if err != nil {
			return nil, "", fmt.Errorf("scan content failed: %w", err)
		}

		// If we have an extra row (probe row), there are more pages.
		// Cursor comes from the last RETURNED row, not the probe row,
		// so the next page's composite boundary starts correctly.
		if fetched == limit {
			if len(posts) > 0 {
				last := posts[len(posts)-1]
				nextCursor = last.CreatedAt.Format(time.RFC3339Nano) + "|" + last.ID.String()
			}
			break
		}

		posts = append(posts, &entity.Post{
			ID:               id,
			AuthorID:         authorID,
			Status:           entity.Status(status),
			Caption:          caption,
			LocationLabel:    locationLabel,
			Latitude:         latitude,
			Longitude:        longitude,
			IsHidden:         isHidden,
			OriginalAuthorID: originalAuthorIDPtr,
			Visibility:       entity.Visibility(visibility).Normalize(),
			CreatedAt:        createdAt,
			UpdatedAt:        updatedAt,
			DeletedAt:        deletedAt,
			DeletionSource:   deletionSourceFromDB(deletionSource),
		})
		fetched++
	}

	return posts, nextCursor, nil
}

// ListDeletedByAuthor returns owner-deleted Posts for one author, newest
// deletion first. Only DeletionSourceUser rows are visible in owner Trash.
func (r *PostRepositoryImpl) ListDeletedByAuthor(
	ctx context.Context,
	tx interface{},
	authorID uuid.UUID,
	limit int,
	cursor string,
) ([]*entity.Post, string, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, "", fmt.Errorf("invalid transaction type")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	query := `
		SELECT c.id, c.author_id, c.status, c.caption,
		       c.location_label, c.latitude, c.longitude,
		       c.is_hidden,
		       c.original_author_id, c.visibility,
		       c.created_at, c.updated_at, c.deleted_at, c.deletion_source
		FROM posts c
		WHERE c.author_id = $1
		  AND c.status = 'deleted'
		  AND c.deletion_source = 'user'
		  AND c.deleted_at IS NOT NULL
	`
	args := []interface{}{authorID}
	argIdx := 2

	if cursor != "" {
		parts := strings.SplitN(cursor, "|", 2)
		if len(parts) == 2 {
			cursorDeletedAt, parseErr := time.Parse(time.RFC3339Nano, parts[0])
			cursorID, idErr := uuid.Parse(parts[1])
			if parseErr == nil && idErr == nil {
				query += fmt.Sprintf(
					" AND (c.deleted_at < $%d OR (c.deleted_at = $%d AND c.id < $%d))",
					argIdx, argIdx+1, argIdx+2,
				)
				args = append(args, cursorDeletedAt, cursorDeletedAt, cursorID)
				argIdx += 3
			}
		}
	}

	query += " ORDER BY c.deleted_at DESC, c.id DESC"
	query += fmt.Sprintf(" LIMIT $%d", argIdx)
	args = append(args, limit+1)

	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, "", fmt.Errorf("list deleted by author failed: %w", err)
	}
	defer rows.Close()

	posts := make([]*entity.Post, 0, limit)
	var nextCursor string
	fetched := 0

	for rows.Next() {
		var id uuid.UUID
		var rowAuthorID uuid.UUID
		var status string
		var caption *string
		var locationLabel *string
		var latitude, longitude *float64
		var isHidden bool
		var createdAt, updatedAt time.Time
		var deletedAt *time.Time
		var originalAuthorIDPtr *uuid.UUID
		var visibility string
		var deletionSource *string

		if err := rows.Scan(
			&id, &rowAuthorID, &status, &caption,
			&locationLabel, &latitude, &longitude,
			&isHidden,
			&originalAuthorIDPtr, &visibility,
			&createdAt, &updatedAt, &deletedAt, &deletionSource,
		); err != nil {
			return nil, "", fmt.Errorf("scan deleted content failed: %w", err)
		}

		if fetched == limit {
			if len(posts) > 0 {
				last := posts[len(posts)-1]
				if last.DeletedAt != nil {
					nextCursor = last.DeletedAt.Format(time.RFC3339Nano) + "|" + last.ID.String()
				}
			}
			break
		}

		posts = append(posts, &entity.Post{
			ID:               id,
			AuthorID:         rowAuthorID,
			Status:           entity.Status(status),
			Caption:          caption,
			LocationLabel:    locationLabel,
			Latitude:         latitude,
			Longitude:        longitude,
			IsHidden:         isHidden,
			OriginalAuthorID: originalAuthorIDPtr,
			Visibility:       entity.Visibility(visibility).Normalize(),
			CreatedAt:        createdAt,
			UpdatedAt:        updatedAt,
			DeletedAt:        deletedAt,
			DeletionSource:   deletionSourceFromDB(deletionSource),
		})
		fetched++
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("deleted content rows error: %w", err)
	}

	return posts, nextCursor, nil
}

// ListPurgeableIDs returns owner-deleted Post IDs whose retention window has
// elapsed. FOR UPDATE SKIP LOCKED lets concurrent worker instances split the
// batch without contention; the per-row transaction re-verifies eligibility.
func (r *PostRepositoryImpl) ListPurgeableIDs(
	ctx context.Context,
	tx interface{},
	cutoff time.Time,
	limit int,
) ([]uuid.UUID, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}
	if limit <= 0 {
		limit = 100
	}

	rows, err := dbTx.Query(ctx, `
		SELECT id
		FROM posts
		WHERE status = 'deleted'
		  AND deletion_source = 'user'
		  AND deleted_at IS NOT NULL
		  AND deleted_at <= $1
		ORDER BY deleted_at ASC
		LIMIT $2
		FOR UPDATE SKIP LOCKED
	`, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("list purgeable posts failed: %w", err)
	}
	defer rows.Close()

	ids := make([]uuid.UUID, 0, limit)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan purgeable post id failed: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("purgeable post rows error: %w", err)
	}
	return ids, nil
}

// HardDelete permanently removes an owner-deleted Post.
//
// Data handling:
//   - Feed shares whose source is this Post are tombstoned (soft-deleted as
//     moderation-owned) so they never surface a dangling preview.
//   - Chat occurrences that reference the Post are removed (their FK is
//     ON DELETE RESTRICT and the chat message keeps its own fallback).
//   - Post occurrences pointing at this Post are removed before the Post row
//     (same RESTRICT constraint).
//   - Comments on the Post are deleted; their likes/media/references cascade.
//   - User-facing notifications that point at the Post or its comments are
//     removed.
//   - reports / moderation_cases / audit_records are deliberately PRESERVED as
//     historical moderation evidence (they carry generic IDs, no FK).
//   - S3 objects are deliberately NOT deleted here. The canonical
//     MediaOrphanReconciliationWorker reclaims only objects no entity row
//     references, so a storage key shared with another entity is safe.
//
// Idempotent: an absent row, or a row that is no longer an owner deletion,
// returns (false, nil).
func (r *PostRepositoryImpl) HardDelete(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
	cutoff time.Time,
) (bool, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return false, fmt.Errorf("invalid transaction type")
	}

	var status string
	var deletionSource *string
	var deletedAt *time.Time
	err := dbTx.QueryRow(ctx, `
		SELECT status, deletion_source, deleted_at
		FROM posts
		WHERE id = $1
		FOR UPDATE
	`, postID).Scan(&status, &deletionSource, &deletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("lock post for permanent delete failed: %w", err)
	}

	if entity.Status(status) != entity.StatusDeleted ||
		deletionSourceFromDB(deletionSource) != entity.DeletionSourceUser ||
		deletedAt == nil {
		return false, nil
	}
	if !cutoff.IsZero() && deletedAt.After(cutoff) {
		return false, nil
	}

	steps := []struct {
		name string
		sql  string
	}{
		{
			// A feed share of a permanently removed Post becomes a hidden
			// tombstone rather than a dangling card.
			name: "tombstone feed shares",
			sql: `
				UPDATE posts
				SET status = 'deleted', deleted_at = NOW(), updated_at = NOW(),
				    deletion_source = 'moderation'
				WHERE status <> 'deleted'
				  AND id IN (
				      SELECT post_id FROM post_resource_occurrences
				      WHERE post_source_id = $1 AND operation = 'share_to_feed'
				  )
			`,
		},
		{
			name: "delete chat occurrences",
			sql:  `DELETE FROM chat_message_resource_occurrences WHERE post_source_id = $1`,
		},
		{
			name: "delete post occurrences pointing to post",
			sql:  `DELETE FROM post_resource_occurrences WHERE post_source_id = $1`,
		},
		{
			name: "delete post notifications",
			sql:  `DELETE FROM notifications WHERE entity_id = $1`,
		},
		{
			name: "delete comment notifications",
			sql: `
				DELETE FROM notifications
				WHERE entity_id IN (
				    SELECT id FROM comments
				    WHERE target_type = 'post' AND target_id = $1
				)
			`,
		},
		{
			// Comment likes/media/references cascade from this delete.
			name: "delete comments",
			sql:  `DELETE FROM comments WHERE target_type = 'post' AND target_id = $1`,
		},
		{
			// post_media/post_hashtags/post_likes/mention_occurrences and the
			// post's own occurrence row cascade from this delete.
			name: "delete post",
			sql:  `DELETE FROM posts WHERE id = $1`,
		},
	}

	for _, step := range steps {
		if _, err := dbTx.Exec(ctx, step.sql, postID); err != nil {
			return false, fmt.Errorf("%s failed: %w", step.name, err)
		}
	}

	return true, nil
}

func deletionSourceToDB(source entity.DeletionSource) interface{} {
	if source == "" {
		return nil
	}
	return string(source)
}

func deletionSourceFromDB(source *string) entity.DeletionSource {
	if source == nil {
		return ""
	}
	return entity.DeletionSource(*source)
}

func (r *PostRepositoryImpl) ListTrending(ctx context.Context, tx interface{}, viewerID uuid.UUID, limit int, cursor string, since time.Time) ([]TrendingPost, string, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, "", fmt.Errorf("invalid transaction type")
	}
	query := `SELECT c.id, c.author_id, c.status, c.caption, c.location_label, c.latitude, c.longitude, c.is_hidden, c.original_author_id, c.visibility, c.created_at, c.updated_at, c.deleted_at,
		(SELECT count(*) FROM post_likes l WHERE l.post_id = c.id AND l.created_at >= $1) +
		(SELECT count(*) FROM comments m WHERE m.target_type = 'post' AND m.target_id = c.id AND m.deleted_at IS NULL AND m.created_at >= $1) AS score
		FROM posts c JOIN users u ON u.id = c.author_id
		WHERE c.deleted_at IS NULL AND c.status = 'active' AND c.is_hidden = false AND u.account_status = 'active' AND u.deleted_at IS NULL
		AND (c.author_id = $2 OR c.visibility = 'public' OR (c.visibility = 'followers_only' AND EXISTS (SELECT 1 FROM user_follows f WHERE f.follower_id = $2 AND f.following_id = c.author_id)))`
	args := []interface{}{since, viewerID}
	idx := 3
	if viewerID == uuid.Nil {
		query = strings.Replace(query, "c.author_id = $2 OR ", "", 1)
		args[1] = uuid.Nil
	}
	if cursor != "" {
		parts := strings.Split(cursor, "|")
		if len(parts) != 3 {
			return nil, "", fmt.Errorf("invalid cursor")
		}
		score, e1 := strconv.Atoi(parts[0])
		created, e2 := time.Parse(time.RFC3339Nano, parts[1])
		id, e3 := uuid.Parse(parts[2])
		if e1 != nil || e2 != nil || e3 != nil {
			return nil, "", fmt.Errorf("invalid cursor")
		}
		query += fmt.Sprintf(" AND ((SELECT count(*) FROM post_likes l WHERE l.post_id = c.id AND l.created_at >= $1) + (SELECT count(*) FROM comments m WHERE m.target_type = 'post' AND m.target_id = c.id AND m.deleted_at IS NULL AND m.created_at >= $1)) < $%d OR (((SELECT count(*) FROM post_likes l WHERE l.post_id = c.id AND l.created_at >= $1) + (SELECT count(*) FROM comments m WHERE m.target_type = 'post' AND m.target_id = c.id AND m.deleted_at IS NULL AND m.created_at >= $1)) = $%d AND (c.created_at < $%d OR (c.created_at = $%d AND c.id < $%d))))", idx, idx, idx+1, idx+1, idx+2)
		args = append(args, score, created, id)
		idx += 3
	}
	query += fmt.Sprintf(" ORDER BY score DESC, c.created_at DESC, c.id DESC LIMIT $%d", idx)
	args = append(args, limit+1)
	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := make([]TrendingPost, 0, limit)
	var next string
	for len(out) < limit+1 && rows.Next() {
		var p entity.Post
		var caption *string
		var hidden bool
		var deleted *time.Time
		var original *uuid.UUID
		var visibility string
		var score int
		if err := rows.Scan(&p.ID, &p.AuthorID, &p.Status, &caption, &p.LocationLabel, &p.Latitude, &p.Longitude, &hidden, &original, &visibility, &p.CreatedAt, &p.UpdatedAt, &deleted, &score); err != nil {
			return nil, "", err
		}
		p.Caption = caption
		p.IsHidden = hidden
		p.DeletedAt = deleted
		p.OriginalAuthorID = original
		p.Visibility = entity.Visibility(visibility)
		out = append(out, TrendingPost{Post: &p, Score: score})
	}
	if len(out) > limit {
		last := out[limit-1]
		next = fmt.Sprintf("%d|%s|%s", last.Score, last.Post.CreatedAt.Format(time.RFC3339Nano), last.Post.ID)
		out = out[:limit]
	}
	return out, next, rows.Err()
}

// GetMedia retrieves all media for a content.
func (r *PostRepositoryImpl) GetMedia(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
) ([]*entity.PostMedia, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	query := `
		SELECT id, post_id, media_url, media_type, position, blurhash, duration_ms, width, height, status, created_at, thumbnail_url
		FROM post_media
		WHERE post_id = $1
		ORDER BY position
	`

	rows, err := dbTx.Query(ctx, query, postID)
	if err != nil {
		return nil, fmt.Errorf("get media failed: %w", err)
	}
	defer rows.Close()

	var media []*entity.PostMedia
	for rows.Next() {
		var id, postID uuid.UUID
		var mediaURL string
		var mediaType string
		var position int
		var blurhash *string
		var durationMs, width, height *int
		var status string
		var createdAt time.Time
		var thumbnailURL *string

		err := rows.Scan(&id, &postID, &mediaURL, &mediaType, &position, &blurhash, &durationMs, &width, &height, &status, &createdAt, &thumbnailURL)
		if err != nil {
			return nil, fmt.Errorf("scan media failed: %w", err)
		}

		media = append(media, &entity.PostMedia{
			ID:           id,
			PostID:       postID,
			MediaURL:     mediaURL,
			ThumbnailURL: thumbnailURL,
			Blurhash:     blurhash,
			MediaType:    entity.MediaType(mediaType),
			Position:     position,
			DurationMs:   durationMs,
			Width:        width,
			Height:       height,
			Status:       status,
			CreatedAt:    createdAt,
		})
	}

	return media, nil
}

// CreateResourceOccurrence persists the canonical occurrence row for content.
func (r *PostRepositoryImpl) CreateResourceOccurrence(
	ctx context.Context,
	tx interface{},
	occurrence *entity.PostResourceOccurrence,
) error {
	if occurrence == nil {
		return fmt.Errorf("occurrence is required")
	}
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	var profileSourceID, postSourceID, fpsSourceID, auctionSourceID *uuid.UUID
	switch {
	case occurrence.ProfileSourceID != nil:
		profileSourceID = occurrence.ProfileSourceID
	case occurrence.PostSourceID != nil:
		postSourceID = occurrence.PostSourceID
	case occurrence.ForSaleSourceID != nil:
		fpsSourceID = occurrence.ForSaleSourceID
	case occurrence.AuctionSourceID != nil:
		auctionSourceID = occurrence.AuctionSourceID
	default:
		return fmt.Errorf("occurrence source is required")
	}

	_, err := dbTx.Exec(ctx, `
		INSERT INTO post_resource_occurrences (
			post_id, actor_id, operation,
			profile_source_id, post_source_id, for_sale_source_id, auction_source_id,
			created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`,
		occurrence.PostID,
		occurrence.ActorID,
		string(occurrence.Operation),
		profileSourceID,
		postSourceID,
		fpsSourceID,
		auctionSourceID,
		occurrence.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicatePostResourceOccurrence
		}
		return fmt.Errorf("create content resource occurrence failed: %w", err)
	}

	return nil
}

// GetResourceOccurrenceByPostID retrieves the canonical occurrence row.
func (r *PostRepositoryImpl) GetResourceOccurrenceByPostID(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
) (*entity.PostResourceOccurrence, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	var (
		actorID         uuid.UUID
		operation       string
		profileSourceID *uuid.UUID
		postSourceID    *uuid.UUID
		fpsSourceID     *uuid.UUID
		auctionSourceID *uuid.UUID
		createdAt       time.Time
	)

	err := dbTx.QueryRow(ctx, `
		SELECT post_id, actor_id, operation,
		       profile_source_id, post_source_id,
		       for_sale_source_id, auction_source_id,
		       created_at
		FROM post_resource_occurrences
		WHERE post_id = $1
	`, postID).Scan(
		&postID, &actorID, &operation,
		&profileSourceID, &postSourceID,
		&fpsSourceID, &auctionSourceID,
		&createdAt,
	)
	if err != nil {
		return nil, fmt.Errorf("get content resource occurrence failed: %w", err)
	}

	return &entity.PostResourceOccurrence{
		PostID:          postID,
		ActorID:         actorID,
		Operation:       entity.PostResourceOccurrenceOperation(operation),
		ProfileSourceID: profileSourceID,
		PostSourceID:    postSourceID,
		ForSaleSourceID: fpsSourceID,
		AuctionSourceID: auctionSourceID,
		CreatedAt:       createdAt,
	}, nil
}

// GetTagsByPostID retrieves hashtags for a content item from post_hashtags.
// Returns an empty (non-nil) slice when no tags exist.
func (r *PostRepositoryImpl) GetTagsByPostID(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
) ([]string, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return []string{}, fmt.Errorf("invalid transaction type")
	}

	rows, err := dbTx.Query(ctx, `
		SELECT hashtag
		FROM post_hashtags
		WHERE post_id = $1
		ORDER BY hashtag ASC
	`, postID)
	if err != nil {
		return []string{}, fmt.Errorf("get tags failed: %w", err)
	}
	defer rows.Close()

	tags := []string{}
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return []string{}, fmt.Errorf("scan tag failed: %w", err)
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return []string{}, fmt.Errorf("tags rows error: %w", err)
	}
	return tags, nil
}

// InsertTags persists hashtags for a content item within a transaction.
// Duplicate (post_id, hashtag) rows are silently ignored.
// No-op when tags is empty.
func (r *PostRepositoryImpl) InsertTags(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
	tags []string,
) error {
	if len(tags) == 0 {
		return nil
	}
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	for _, tag := range tags {
		if tag == "" {
			continue
		}
		_, err := dbTx.Exec(ctx, `
			INSERT INTO post_hashtags (post_id, hashtag)
			VALUES ($1, $2)
			ON CONFLICT (post_id, hashtag) DO NOTHING
		`, postID, tag)
		if err != nil {
			return fmt.Errorf("insert tag %q failed: %w", tag, err)
		}
	}
	return nil
}

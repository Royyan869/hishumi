//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func seedTrashUser(t *testing.T, ctx context.Context, tx db.Tx) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW())
	`, userID, userID.String(), userID.String()+"@test.invalid")
	require.NoError(t, err)
	return userID
}

func seedTrashPost(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	authorID uuid.UUID,
	status entity.Status,
	source entity.DeletionSource,
	deletedAt *time.Time,
) uuid.UUID {
	t.Helper()
	postID := uuid.New()
	var sourceArg interface{}
	if source != "" {
		sourceArg = string(source)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO posts (
			id, author_id, status, caption, is_hidden, visibility,
			created_at, updated_at, deleted_at, deletion_source
		)
		VALUES ($1, $2, $3, $4, false, 'public', NOW(), NOW(), $5, $6)
	`, postID, authorID, string(status), "trash-test-"+postID.String(), deletedAt, sourceArg)
	require.NoError(t, err)
	return postID
}

func TestIntegration_ListDeletedByAuthor_OwnerOnlyAndProvenance(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	ownerID := uuid.New()
	otherID := uuid.New()

	var ownerDeletedID, moderationDeletedID, activeID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		ownerID = seedTrashUser(t, ctx, tx)
		otherID = seedTrashUser(t, ctx, tx)

		deletedAt := time.Now().Add(-time.Hour)
		ownerDeletedID = seedTrashPost(t, ctx, tx, ownerID, entity.StatusDeleted, entity.DeletionSourceUser, &deletedAt)
		moderationDeletedID = seedTrashPost(t, ctx, tx, ownerID, entity.StatusDeleted, entity.DeletionSourceModeration, &deletedAt)
		activeID = seedTrashPost(t, ctx, tx, ownerID, entity.StatusActive, "", nil)
		return nil
	}))

	repo := NewPostRepository()

	var items []*entity.Post
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		items, _, err = repo.ListDeletedByAuthor(ctx, tx, ownerID, 20, "")
		return err
	}))

	require.Len(t, items, 1)
	require.Equal(t, ownerDeletedID, items[0].ID)
	require.Equal(t, entity.DeletionSourceUser, items[0].DeletionSource)
	require.NotEqual(t, moderationDeletedID, items[0].ID)
	require.NotEqual(t, activeID, items[0].ID)

	// Another account never sees this owner's Trash.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		otherItems, _, err := repo.ListDeletedByAuthor(ctx, tx, otherID, 20, "")
		require.NoError(t, err)
		require.Empty(t, otherItems)
		return nil
	}))
}

func TestIntegration_HardDelete_CleansRelatedDataAndPreservesEvidence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := NewPostRepository()

	var ownerID, actorID, targetID, sharePostID, commentID, otherPostID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		ownerID = seedTrashUser(t, ctx, tx)
		actorID = seedTrashUser(t, ctx, tx)

		deletedAt := time.Now().Add(-time.Hour)
		targetID = seedTrashPost(t, ctx, tx, ownerID, entity.StatusDeleted, entity.DeletionSourceUser, &deletedAt)

		sharedMediaURL := "images/content/" + targetID.String() + ".jpg"

		// Media / hashtags / likes / mentions on the target.
		_, err := tx.Exec(ctx, `
			INSERT INTO post_media (id, post_id, media_url, media_type, position, created_at)
			VALUES ($1, $2, $3, 'image', 0, NOW())
		`, uuid.New(), targetID, sharedMediaURL)
		require.NoError(t, err)

		// Another live Post references the same storage key. Permanent delete
		// must only remove the target's row; the shared reference survives so
		// the storage reconciler can see it is still in use.
		otherPostID = seedTrashPost(t, ctx, tx, actorID, entity.StatusActive, "", nil)
		_, err = tx.Exec(ctx, `
			INSERT INTO post_media (id, post_id, media_url, media_type, position, created_at)
			VALUES ($1, $2, $3, 'image', 0, NOW())
		`, uuid.New(), otherPostID, sharedMediaURL)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO post_hashtags (post_id, hashtag, created_at) VALUES ($1, 'trash', NOW())`, targetID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO post_likes (post_id, user_id, created_at) VALUES ($1, $2, NOW())`, targetID, actorID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO mention_occurrences (id, post_id, user_id, start_offset, end_offset, created_at)
			VALUES ($1, $2, $3, 0, 5, NOW())
		`, uuid.New(), targetID, actorID)
		require.NoError(t, err)

		// Comment + comment likes/media/mention on the target.
		commentID = uuid.New()
		_, err = tx.Exec(ctx, `
			INSERT INTO comments (id, author_id, body, target_id, target_type, created_at, updated_at)
			VALUES ($1, $2, 'comment', $3, 'post', NOW(), NOW())
		`, commentID, actorID, targetID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO mention_occurrences (id, comment_id, user_id, start_offset, end_offset, created_at)
			VALUES ($1, $2, $3, 0, 5, NOW())
		`, uuid.New(), commentID, ownerID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `INSERT INTO comment_likes (comment_id, user_id, created_at) VALUES ($1, $2, NOW())`, commentID, ownerID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO comment_media (id, comment_id, storage_key, media_url, media_type, position, created_at)
			VALUES ($1, $2, $3, $4, 'image', 0, NOW())
		`, uuid.New(), commentID, "images/content/comment.jpg", "images/content/comment.jpg")
		require.NoError(t, err)

		// User-facing references that must disappear with the Post.
		_, err = tx.Exec(ctx, `
			INSERT INTO notifications (id, recipient_id, actor_id, type, entity_id, data, is_read, created_at, actor_kind, actor_display)
			VALUES ($1, $2, $3, 'post.liked', $4, '{}'::jsonb, false, NOW(), 'user', 'actor')
		`, uuid.New(), ownerID, actorID, targetID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO notifications (id, recipient_id, actor_id, type, entity_id, data, is_read, created_at, actor_kind, actor_display)
			VALUES ($1, $2, $3, 'comment.created', $4, '{}'::jsonb, false, NOW(), 'user', 'actor')
		`, uuid.New(), ownerID, actorID, commentID)
		require.NoError(t, err)
		// Feed share of the target: occurrence + share Post.
		sharePostID = uuid.New()
		_, err = tx.Exec(ctx, `
			INSERT INTO posts (id, author_id, status, caption, is_hidden, visibility, original_author_id, created_at, updated_at)
			VALUES ($1, $2, 'active', 'shared', false, 'public', $3, NOW(), NOW())
		`, sharePostID, actorID, ownerID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO post_resource_occurrences (post_id, actor_id, operation, post_source_id, created_at)
			VALUES ($1, $2, 'share_to_feed', $3, NOW())
		`, sharePostID, actorID, targetID)
		require.NoError(t, err)

		// Chat occurrence: FK is ON DELETE RESTRICT, so purge must clear it.
		// chat_rooms enforces participant_a < participant_b.
		participantA, participantB := ownerID, actorID
		if participantA.String() > participantB.String() {
			participantA, participantB = participantB, participantA
		}
		roomID := uuid.New()
		_, err = tx.Exec(ctx, `
			INSERT INTO chat_rooms (id, room_type, participant_a, participant_b, created_at, updated_at)
			VALUES ($1, 'direct', $2, $3, NOW(), NOW())
		`, roomID, participantA, participantB)
		require.NoError(t, err)
		messageID := uuid.New()
		_, err = tx.Exec(ctx, `
			INSERT INTO chat_messages (id, room_id, sender_id, message_type, body, idempotency_key, command_fingerprint, created_at)
			VALUES ($1, $2, $3, 'text', 'shared a post', $4, $4, NOW())
		`, messageID, roomID, actorID, messageID.String())
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO chat_message_resource_occurrences (message_id, operation, post_source_id, fallback_snapshot, created_at)
			VALUES ($1, 'share_to_chat', $2, '{}'::jsonb, NOW())
		`, messageID, targetID)
		require.NoError(t, err)

		// Moderation evidence must survive permanent deletion.
		_, err = tx.Exec(ctx, `
			INSERT INTO reports (id, reporter_id, subject_type, subject_id, reason_code, created_at)
			VALUES ($1, $2, 'post', $3, 'other', NOW())
		`, uuid.New(), actorID, targetID)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `
			INSERT INTO audit_events (id, event_type, entity_type, entity_id, actor_type, actor_id, created_at)
			VALUES ($1, 'test.post.deleted', 'post', $2, 'user', $3, NOW())
		`, uuid.New(), targetID, actorID)
		require.NoError(t, err)
		return nil
	}))

	var deleted bool
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		deleted, err = repo.HardDelete(ctx, tx, targetID, time.Time{})
		return err
	}))
	require.True(t, deleted)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		assertCount := func(query string, args ...interface{}) {
			t.Helper()
			var count int
			require.NoError(t, tx.QueryRow(ctx, query, args...).Scan(&count))
			require.Zero(t, count, query)
		}

		assertCount(`SELECT count(*) FROM posts WHERE id = $1`, targetID)
		assertCount(`SELECT count(*) FROM post_media WHERE post_id = $1`, targetID)
		var sharedMediaCount int
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM post_media WHERE post_id = $1`, otherPostID).Scan(&sharedMediaCount))
		require.Equal(t, 1, sharedMediaCount, "media still referenced by another Post must survive")
		assertCount(`SELECT count(*) FROM post_hashtags WHERE post_id = $1`, targetID)
		assertCount(`SELECT count(*) FROM post_likes WHERE post_id = $1`, targetID)
		assertCount(`SELECT count(*) FROM mention_occurrences WHERE post_id = $1`, targetID)
		assertCount(`SELECT count(*) FROM comments WHERE target_id = $1`, targetID)
		assertCount(`SELECT count(*) FROM mention_occurrences WHERE comment_id = $1`, commentID)
		assertCount(`SELECT count(*) FROM comment_likes WHERE comment_id = $1`, commentID)
		assertCount(`SELECT count(*) FROM comment_media WHERE comment_id = $1`, commentID)
		assertCount(`SELECT count(*) FROM notifications WHERE entity_id = $1`, targetID)
		assertCount(`SELECT count(*) FROM notifications WHERE entity_id = $1`, commentID)
		assertCount(`SELECT count(*) FROM post_resource_occurrences WHERE post_source_id = $1`, targetID)
		assertCount(`SELECT count(*) FROM chat_message_resource_occurrences WHERE post_source_id = $1`, targetID)

		// The share survives as a hidden tombstone, never a dangling card.
		var shareStatus, shareSource string
		require.NoError(t, tx.QueryRow(ctx, `
			SELECT status, deletion_source FROM posts WHERE id = $1
		`, sharePostID).Scan(&shareStatus, &shareSource))
		require.Equal(t, string(entity.StatusDeleted), shareStatus)
		require.Equal(t, string(entity.DeletionSourceModeration), shareSource)

		// Evidence is preserved.
		var reportCount, auditCount int
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM reports WHERE subject_id = $1`, targetID).Scan(&reportCount))
		require.Equal(t, 1, reportCount)
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE entity_id = $1`, targetID).Scan(&auditCount))
		require.Equal(t, 1, auditCount)
		return nil
	}))
}

func TestIntegration_HardDelete_RejectsUnexpiredOrModeration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := NewPostRepository()

	var ownerID, recentID, moderationID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		ownerID = seedTrashUser(t, ctx, tx)
		recentDeletedAt := time.Now().Add(-time.Hour)
		recentID = seedTrashPost(t, ctx, tx, ownerID, entity.StatusDeleted, entity.DeletionSourceUser, &recentDeletedAt)
		oldDeletedAt := time.Now().Add(-31 * 24 * time.Hour)
		moderationID = seedTrashPost(t, ctx, tx, ownerID, entity.StatusDeleted, entity.DeletionSourceModeration, &oldDeletedAt)
		return nil
	}))

	cutoff := time.Now().Add(-entity.TrashRetention)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		deleted, err := repo.HardDelete(ctx, tx, recentID, cutoff)
		require.NoError(t, err)
		require.False(t, deleted, "unexpired owner deletion must not purge")
		return nil
	}))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		deleted, err := repo.HardDelete(ctx, tx, moderationID, cutoff)
		require.NoError(t, err)
		require.False(t, deleted, "moderation deletion must not purge from owner Trash")
		return nil
	}))
}

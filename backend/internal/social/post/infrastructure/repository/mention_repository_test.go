package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/social/post/entity"
)

func TestMentionRepository_ReplaceForPost(t *testing.T) {
	tx := &phase1RecordingTx{}
	repo := NewMentionRepository()
	postID := uuid.New()
	userID := uuid.New()

	occurrences := []*entity.MentionOccurrence{
		entity.NewPostMentionOccurrence(postID, userID, 6, 11),
	}
	if err := repo.ReplaceForPost(context.Background(), tx, postID, occurrences); err != nil {
		t.Fatalf("ReplaceForPost: %v", err)
	}

	if len(tx.execs) != 2 {
		t.Fatalf("expected delete + one insert, got %d exec calls", len(tx.execs))
	}
	if !strings.Contains(tx.execs[0].sql, "DELETE FROM mention_occurrences WHERE post_id = $1") {
		t.Fatalf("first statement must delete post mentions, got %q", tx.execs[0].sql)
	}
	if tx.execs[0].args[0] != postID {
		t.Fatalf("delete must target the requested post")
	}
	if !strings.Contains(tx.execs[1].sql, "INSERT INTO mention_occurrences") {
		t.Fatalf("second statement must insert a mention, got %q", tx.execs[1].sql)
	}
	if tx.execs[1].args[1] != postID || tx.execs[1].args[2] != userID {
		t.Fatalf("insert must carry post_id and user_id")
	}
	if tx.execs[1].args[3] != 6 || tx.execs[1].args[4] != 11 {
		t.Fatalf("insert must carry code point offsets 6..11")
	}
}

func TestMentionRepository_ReplaceForComment(t *testing.T) {
	tx := &phase1RecordingTx{}
	repo := NewMentionRepository()
	commentID := uuid.New()
	userID := uuid.New()

	occurrences := []*entity.MentionOccurrence{
		entity.NewCommentMentionOccurrence(commentID, userID, 0, 5),
	}
	if err := repo.ReplaceForComment(context.Background(), tx, commentID, occurrences); err != nil {
		t.Fatalf("ReplaceForComment: %v", err)
	}

	if len(tx.execs) != 2 {
		t.Fatalf("expected delete + one insert, got %d exec calls", len(tx.execs))
	}
	if !strings.Contains(tx.execs[0].sql, "DELETE FROM mention_occurrences WHERE comment_id = $1") {
		t.Fatalf("first statement must delete comment mentions, got %q", tx.execs[0].sql)
	}
	if tx.execs[0].args[0] != commentID {
		t.Fatalf("delete must target the requested comment")
	}
	if tx.execs[1].args[1] != commentID || tx.execs[1].args[2] != userID {
		t.Fatalf("insert must carry comment_id and user_id")
	}
}

func TestMentionRepository_RejectsInvalidParentsAndRanges(t *testing.T) {
	repo := NewMentionRepository()
	postID := uuid.New()
	commentID := uuid.New()
	userID := uuid.New()

	t.Run("post occurrence cannot carry a comment parent", func(t *testing.T) {
		occurrence := &entity.MentionOccurrence{
			PostID:      &postID,
			CommentID:   &commentID,
			UserID:      userID,
			StartOffset: 0,
			EndOffset:   1,
		}
		if err := repo.ReplaceForPost(context.Background(), &phase1RecordingTx{}, postID, []*entity.MentionOccurrence{occurrence}); err == nil {
			t.Fatal("expected dual-parent occurrence to fail")
		}
	})

	t.Run("post occurrence must target the requested post", func(t *testing.T) {
		occurrence := entity.NewPostMentionOccurrence(uuid.New(), userID, 0, 1)
		if err := repo.ReplaceForPost(context.Background(), &phase1RecordingTx{}, postID, []*entity.MentionOccurrence{occurrence}); err == nil {
			t.Fatal("expected mismatched post parent to fail")
		}
	})

	t.Run("comment occurrence must target the requested comment", func(t *testing.T) {
		occurrence := entity.NewCommentMentionOccurrence(uuid.New(), userID, 0, 1)
		if err := repo.ReplaceForComment(context.Background(), &phase1RecordingTx{}, commentID, []*entity.MentionOccurrence{occurrence}); err == nil {
			t.Fatal("expected mismatched comment parent to fail")
		}
	})

	t.Run("duplicate start offsets are rejected before persistence", func(t *testing.T) {
		occurrences := []*entity.MentionOccurrence{
			entity.NewPostMentionOccurrence(postID, userID, 6, 11),
			entity.NewPostMentionOccurrence(postID, uuid.New(), 6, 9),
		}
		if err := repo.ReplaceForPost(context.Background(), &phase1RecordingTx{}, postID, occurrences); err == nil {
			t.Fatal("expected duplicate start offsets to fail")
		}
	})
}

func TestMentionRepository_ListByPostID(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	created := time.Now().UTC()
	tx := &phase1RecordingTx{
		rows: &phase1ScriptedRows{data: [][]any{
			{uuid.New(), &postID, nil, userID, 6, 11, created},
		}},
	}

	occurrences, err := NewMentionRepository().ListByPostID(context.Background(), tx, postID)
	if err != nil {
		t.Fatalf("ListByPostID: %v", err)
	}
	if !strings.Contains(tx.querySQL, "WHERE post_id = $1") || !strings.Contains(tx.querySQL, "ORDER BY start_offset") {
		t.Fatalf("unexpected post mention query: %q", tx.querySQL)
	}
	if len(occurrences) != 1 {
		t.Fatalf("expected one occurrence, got %d", len(occurrences))
	}
	if occurrences[0].UserID != userID || occurrences[0].StartOffset != 6 || occurrences[0].EndOffset != 11 {
		t.Fatalf("unexpected occurrence: %+v", occurrences[0])
	}
}

func TestMentionRepository_ListProjectionsByPostIDs(t *testing.T) {
	postID := uuid.New()
	userA := uuid.New()
	userB := uuid.New()
	avatar := "https://cdn.example.test/a.jpg"
	tx := &phase1RecordingTx{
		rows: &phase1ScriptedRows{data: [][]any{
			{postID, userA, 0, 5, "alice", &avatar, "active", false},
			{postID, userA, 6, 11, "alice", &avatar, "active", false},
			{postID, userB, 12, 17, "bob", nil, "suspended", false},
		}},
	}

	rows, err := NewMentionRepository().ListProjectionsByPostIDs(context.Background(), tx, []uuid.UUID{postID})
	if err != nil {
		t.Fatalf("ListProjectionsByPostIDs: %v", err)
	}
	if !strings.Contains(tx.querySQL, "FROM mention_occurrences") {
		t.Fatalf("projection must read mention_occurrences, got %q", tx.querySQL)
	}
	if !strings.Contains(tx.querySQL, "JOIN users") || !strings.Contains(tx.querySQL, "user_profiles") {
		t.Fatalf("projection must carry user identity, got %q", tx.querySQL)
	}
	if !strings.Contains(tx.querySQL, "ORDER BY mo.post_id ASC, mo.start_offset ASC") {
		t.Fatalf("projection must preserve text order, got %q", tx.querySQL)
	}
	if len(rows) != 3 {
		t.Fatalf("expected every occurrence including repeated users, got %d", len(rows))
	}
	if rows[0].UserID != userA || rows[1].UserID != userA || rows[0].StartOffset != 0 || rows[1].StartOffset != 6 {
		t.Fatalf("repeated occurrence was not preserved: %+v", rows)
	}
	if rows[2].AccountStatus != "suspended" || rows[2].UserDeleted {
		t.Fatalf("unavailable user projection was not preserved: %+v", rows[2])
	}
}

func TestMentionRepository_ListByCommentID(t *testing.T) {
	commentID := uuid.New()
	userID := uuid.New()
	created := time.Now().UTC()
	tx := &phase1RecordingTx{
		rows: &phase1ScriptedRows{data: [][]any{
			{uuid.New(), nil, &commentID, userID, 0, 5, created},
		}},
	}

	occurrences, err := NewMentionRepository().ListByCommentID(context.Background(), tx, commentID)
	if err != nil {
		t.Fatalf("ListByCommentID: %v", err)
	}
	if !strings.Contains(tx.querySQL, "WHERE comment_id = $1") {
		t.Fatalf("unexpected comment mention query: %q", tx.querySQL)
	}
	if len(occurrences) != 1 || occurrences[0].CommentID == nil || *occurrences[0].CommentID != commentID {
		t.Fatalf("unexpected occurrences: %+v", occurrences)
	}
}

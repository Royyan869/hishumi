package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/internal/social/post/entity"
)

func TestTaggedUserRepository_ReplaceForPostPreservesOrder(t *testing.T) {
	tx := &phase1RecordingTx{}
	repo := NewTaggedUserRepository()
	postID := uuid.New()
	firstUser := uuid.New()
	secondUser := uuid.New()

	tagged := []*entity.PostTaggedUser{
		entity.NewPostTaggedUser(postID, firstUser, 0),
		entity.NewPostTaggedUser(postID, secondUser, 1),
	}
	if err := repo.ReplaceForPost(context.Background(), tx, postID, tagged); err != nil {
		t.Fatalf("ReplaceForPost: %v", err)
	}

	if len(tx.execs) != 3 {
		t.Fatalf("expected delete + two inserts, got %d exec calls", len(tx.execs))
	}
	if !strings.Contains(tx.execs[0].sql, "DELETE FROM post_tagged_users WHERE post_id = $1") {
		t.Fatalf("first statement must delete existing tags, got %q", tx.execs[0].sql)
	}
	if tx.execs[1].args[1] != firstUser || tx.execs[1].args[2] != 0 {
		t.Fatalf("first insert must preserve selection order 0")
	}
	if tx.execs[2].args[1] != secondUser || tx.execs[2].args[2] != 1 {
		t.Fatalf("second insert must preserve selection order 1")
	}
}

func TestTaggedUserRepository_RejectsDuplicateUserAndPosition(t *testing.T) {
	repo := NewTaggedUserRepository()
	postID := uuid.New()
	userID := uuid.New()

	t.Run("same user twice", func(t *testing.T) {
		tagged := []*entity.PostTaggedUser{
			entity.NewPostTaggedUser(postID, userID, 0),
			entity.NewPostTaggedUser(postID, userID, 1),
		}
		if err := repo.ReplaceForPost(context.Background(), &phase1RecordingTx{}, postID, tagged); err == nil {
			t.Fatal("expected duplicate user to fail")
		}
	})

	t.Run("same position twice", func(t *testing.T) {
		tagged := []*entity.PostTaggedUser{
			entity.NewPostTaggedUser(postID, uuid.New(), 0),
			entity.NewPostTaggedUser(postID, uuid.New(), 0),
		}
		if err := repo.ReplaceForPost(context.Background(), &phase1RecordingTx{}, postID, tagged); err == nil {
			t.Fatal("expected duplicate position to fail")
		}
	})

	t.Run("wrong post parent", func(t *testing.T) {
		tagged := []*entity.PostTaggedUser{
			entity.NewPostTaggedUser(uuid.New(), userID, 0),
		}
		if err := repo.ReplaceForPost(context.Background(), &phase1RecordingTx{}, postID, tagged); err == nil {
			t.Fatal("expected mismatched post parent to fail")
		}
	})
}

func TestTaggedUserRepository_ListByPostID(t *testing.T) {
	postID := uuid.New()
	firstUser := uuid.New()
	secondUser := uuid.New()
	created := time.Now().UTC()
	tx := &phase1RecordingTx{
		rows: &phase1ScriptedRows{data: [][]any{
			{postID, firstUser, 0, created},
			{postID, secondUser, 1, created},
		}},
	}

	tagged, err := NewTaggedUserRepository().ListByPostID(context.Background(), tx, postID)
	if err != nil {
		t.Fatalf("ListByPostID: %v", err)
	}
	if !strings.Contains(tx.querySQL, "WHERE post_id = $1") || !strings.Contains(tx.querySQL, "ORDER BY position") {
		t.Fatalf("unexpected tagged user query: %q", tx.querySQL)
	}
	if len(tagged) != 2 {
		t.Fatalf("expected two tagged users, got %d", len(tagged))
	}
	if tagged[0].UserID != firstUser || tagged[0].Position != 0 {
		t.Fatalf("unexpected first tagged user: %+v", tagged[0])
	}
	if tagged[1].UserID != secondUser || tagged[1].Position != 1 {
		t.Fatalf("unexpected second tagged user: %+v", tagged[1])
	}
}

func TestTaggedUserRepository_ListProjectionsByPostIDs(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	avatar := "avatar.jpg"
	tx := &phase1RecordingTx{
		rows: &phase1ScriptedRows{data: [][]any{
			{postID, userID, "gigi", &avatar, 0, "active", false, 4},
		}},
	}

	rows, err := NewTaggedUserRepository().ListProjectionsByPostIDs(
		context.Background(),
		tx,
		[]uuid.UUID{postID},
		3,
	)
	if err != nil {
		t.Fatalf("ListProjectionsByPostIDs: %v", err)
	}
	if !strings.Contains(tx.querySQL, "post_tagged_users") || !strings.Contains(tx.querySQL, "ROW_NUMBER()") || !strings.Contains(tx.querySQL, "row_number <= $2") {
		t.Fatalf("unexpected tagged projection query: %q", tx.querySQL)
	}
	if len(tx.queryArgs) != 2 || tx.queryArgs[1] != 3 {
		t.Fatalf("expected preview limit 3 to reach the query, got %#v", tx.queryArgs)
	}
	if len(rows) != 1 {
		t.Fatalf("expected one projection, got %d", len(rows))
	}
	if rows[0].Username != "gigi" || rows[0].Position != 0 || rows[0].TotalCount != 4 {
		t.Fatalf("unexpected projection: %+v", rows[0])
	}
}

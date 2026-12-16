package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/platform/logger"
	"github.com/hishumi/backend/pkg/database"
	hdb "github.com/hishumi/backend/pkg/db"
)

var cleanupTables = []string{
	"posts",
	"post_media",
	"post_hashtags",
	"post_likes",
	"post_resource_occurrences",
	"comments",
	"comment_likes",
	"comment_media",
	"comment_commerce_references",
	"chat_message_resource_occurrences",
}

func main() {
	fs := flag.NewFlagSet("cleanup-posts", flag.ExitOnError)
	execute := fs.Bool("execute", false, "delete Post-domain data")
	_ = fs.Parse(os.Args[1:])

	cfg, err := config.Load()
	if err != nil {
		fatal(err)
	}
	if cfg.Server.Env != "staging" || cfg.Database.Host != "postgres.railway.internal" || cfg.Database.Name != "railway" {
		fatal(fmt.Errorf("refusing target: expected staging Railway PostgreSQL"))
	}
	log, err := logger.New(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output)
	if err != nil {
		fatal(err)
	}
	defer log.Sync()
	db, err := database.NewPostgresDB(&cfg.Database, log)
	if err != nil {
		fatal(err)
	}
	defer database.CloseDB(db, log)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	counts, err := countCandidates(ctx, db)
	if err != nil {
		fatal(err)
	}
	fmt.Println("cleanup-posts target=staging Railway PostgreSQL")
	for _, table := range cleanupTables {
		fmt.Printf("%s=%d\n", table, counts[table])
	}
	if !*execute {
		fmt.Println("DRY-RUN only — no rows were written.")
		return
	}
	deleted, err := deleteCandidates(ctx, db)
	if err != nil {
		fatal(err)
	}
	for _, table := range cleanupTables {
		fmt.Printf("deleted_%s=%d\n", table, deleted[table])
	}
}

func countCandidates(ctx context.Context, db *database.DB) (map[string]int64, error) {
	counts := make(map[string]int64)
	return counts, db.Pgx().WithTx(ctx, func(tx hdb.Tx) error {
		if err := ensureSchema(ctx, tx); err != nil {
			return err
		}
		if err := createIDs(ctx, tx); err != nil {
			return err
		}
		queries := candidateQueries()
		for _, table := range cleanupTables {
			var n int64
			if err := tx.QueryRow(ctx, queries[table]).Scan(&n); err != nil {
				return fmt.Errorf("count %s: %w", table, err)
			}
			counts[table] = n
		}
		return nil
	})
}

func deleteCandidates(ctx context.Context, db *database.DB) (map[string]int64, error) {
	deleted := make(map[string]int64)
	err := db.Pgx().WithTx(ctx, func(tx hdb.Tx) error {
		if err := ensureSchema(ctx, tx); err != nil {
			return err
		}
		if err := createIDs(ctx, tx); err != nil {
			return err
		}
		for _, step := range deleteSteps() {
			result, err := tx.Exec(ctx, step.sql)
			if err != nil {
				return fmt.Errorf("delete %s: %w", step.table, err)
			}
			deleted[step.table] += result.RowsAffected()
		}
		return nil
	})
	return deleted, err
}

type deleteStep struct{ table, sql string }

func createIDs(ctx context.Context, tx hdb.Tx) error {
	_, err := tx.Exec(ctx, `
		CREATE TEMP TABLE cleanup_post_ids (id uuid PRIMARY KEY) ON COMMIT DROP;
		INSERT INTO cleanup_post_ids SELECT id FROM posts;
		CREATE TEMP TABLE cleanup_comment_ids (id uuid PRIMARY KEY) ON COMMIT DROP;
		INSERT INTO cleanup_comment_ids
		WITH RECURSIVE comment_tree AS (
			SELECT c.id FROM comments c
			WHERE c.target_type = 'post'
			  AND c.target_id IN (SELECT id FROM cleanup_post_ids)
			UNION
			SELECT c.id FROM comments c JOIN comment_tree p ON c.parent_id = p.id
		)
		SELECT id FROM comment_tree;
	`)
	return err
}

func ensureSchema(ctx context.Context, tx hdb.Tx) error {
	var missing string
	err := tx.QueryRow(ctx, `SELECT COALESCE(string_agg(required_name, ', ' ORDER BY required_name), '') FROM (SELECT unnest($1::text[]) AS required_name EXCEPT SELECT table_name FROM information_schema.tables WHERE table_schema='public') q`, cleanupTables).Scan(&missing)
	if err != nil {
		return err
	}
	if missing != "" {
		return fmt.Errorf("required tables missing: %s", missing)
	}
	return nil
}

func candidateQueries() map[string]string {
	return map[string]string{
		"posts":                             `SELECT count(*) FROM cleanup_post_ids`,
		"post_media":                        `SELECT count(*) FROM post_media WHERE post_id IN (SELECT id FROM cleanup_post_ids)`,
		"post_hashtags":                     `SELECT count(*) FROM post_hashtags WHERE post_id IN (SELECT id FROM cleanup_post_ids)`,
		"post_likes":                        `SELECT count(*) FROM post_likes WHERE post_id IN (SELECT id FROM cleanup_post_ids)`,
		"post_resource_occurrences":         `SELECT count(*) FROM post_resource_occurrences WHERE post_id IN (SELECT id FROM cleanup_post_ids) OR post_source_id IN (SELECT id FROM cleanup_post_ids)`,
		"comments":                          `SELECT count(*) FROM cleanup_comment_ids`,
		"comment_likes":                     `SELECT count(*) FROM comment_likes WHERE comment_id IN (SELECT id FROM cleanup_comment_ids)`,
		"comment_media":                     `SELECT count(*) FROM comment_media WHERE comment_id IN (SELECT id FROM cleanup_comment_ids)`,
		"comment_commerce_references":       `SELECT count(*) FROM comment_commerce_references WHERE comment_id IN (SELECT id FROM cleanup_comment_ids)`,
		"chat_message_resource_occurrences": `SELECT count(*) FROM chat_message_resource_occurrences WHERE post_source_id IN (SELECT id FROM cleanup_post_ids)`,
	}
}

func deleteSteps() []deleteStep {
	return []deleteStep{
		{"chat_message_resource_occurrences", `DELETE FROM chat_message_resource_occurrences WHERE post_source_id IN (SELECT id FROM cleanup_post_ids)`},
		{"post_resource_occurrences", `DELETE FROM post_resource_occurrences WHERE post_id IN (SELECT id FROM cleanup_post_ids) OR post_source_id IN (SELECT id FROM cleanup_post_ids)`},
		{"comment_likes", `DELETE FROM comment_likes WHERE comment_id IN (SELECT id FROM cleanup_comment_ids)`},
		{"comment_media", `DELETE FROM comment_media WHERE comment_id IN (SELECT id FROM cleanup_comment_ids)`},
		{"comment_commerce_references", `DELETE FROM comment_commerce_references WHERE comment_id IN (SELECT id FROM cleanup_comment_ids)`},
		{"comments", `DELETE FROM comments WHERE id IN (SELECT id FROM cleanup_comment_ids)`},
		{"post_hashtags", `DELETE FROM post_hashtags WHERE post_id IN (SELECT id FROM cleanup_post_ids)`},
		{"post_likes", `DELETE FROM post_likes WHERE post_id IN (SELECT id FROM cleanup_post_ids)`},
		{"post_media", `DELETE FROM post_media WHERE post_id IN (SELECT id FROM cleanup_post_ids)`},
		{"posts", `DELETE FROM posts WHERE id IN (SELECT id FROM cleanup_post_ids)`},
	}
}

func init() {
	_ = os.Setenv("PGAPPNAME", "hishumi-cleanup-posts")
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "cleanup-posts failed: %v\n", err)
	os.Exit(1)
}

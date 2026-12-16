// es_reindex rebuilds a Search logical index from PostgreSQL (the
// source of truth) into a fresh versioned physical index, validates the
// written document count against the canonical source count, atomically
// flips the alias, and removes the previous physical indexes.
//
// Usage (from backend/):
//
//	go run ./cmd/es_reindex -domain users
//	go run ./cmd/es_reindex -domain for-sale
//	go run ./cmd/es_reindex -domain auctions
//
// Safe to re-run at any time. The alias never points at a half-written
// index: it moves only after the fresh physical index is complete and
// count-validated. On validation failure the fresh index is discarded
// and the previous alias target keeps serving.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/config"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	"github.com/hishumi/backend/pkg/db"
)

const reindexPageSize = 500

func main() {
	domain := flag.String("domain", "", "search domain to rebuild (valid values: users, for-sale, auctions)")
	flag.Parse()

	log, _ := zap.NewDevelopment()
	var err error
	switch *domain {
	case "users":
		err = rebuild(context.Background(), log,
			searchES.UsersAlias, searchES.UsersIndexDefinition(),
			searchES.UserDocSourcePager, searchES.CountUserDocSourceLive)
	case "for-sale":
		err = rebuild(context.Background(), log,
			searchES.ForSaleAlias, searchES.ForSaleIndexDefinition(),
			searchES.ForSaleDocSourcePager, searchES.CountForSaleDocSourceLive)
	case "auctions":
		err = rebuild(context.Background(), log,
			searchES.AuctionsAlias, searchES.AuctionsIndexDefinition(),
			searchES.AuctionDocSourcePager, searchES.CountAuctionDocSourceLive)
	default:
		fmt.Fprintln(os.Stderr, "usage: es_reindex -domain users|for-sale|auctions")
		os.Exit(2)
	}
	if err != nil {
		log.Error("reindex failed", zap.Error(err))
		os.Exit(1)
	}
}

func rebuild(
	ctx context.Context,
	log *zap.Logger,
	alias string,
	definition map[string]interface{},
	pager searchES.SourcePager,
	countLive func(ctx context.Context, tx db.Tx) (int64, error),
) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	pool, err := pgxpool.New(ctx, cfg.Database.GetDatabaseURL())
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer pool.Close()
	database := db.NewFromPool(pool)

	esClient, err := searchES.NewClient(cfg.Elasticsearch.URL, cfg.Elasticsearch.Username, cfg.Elasticsearch.Password)
	if err != nil {
		return err
	}
	index := searchES.NewIndex(esClient, log)

	_, err = searchES.RebuildIndex(ctx, database, index, alias, definition, pager, countLive, reindexPageSize, log)
	return err
}

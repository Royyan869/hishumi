package elasticsearch

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// SweepStats reports one reconcile cycle's outcome.
type SweepStats struct {
	Upserted int
	Deleted  int
	Stale    int
}

// RunDocSweep is the SINGLE reconcile mechanism shared by every search
// domain (watermark-free full sweep — the locked consistency design):
//
//  1. upsert-sweep pages the canonical source in id order and rewrites
//     every live document idempotently at its entity revision;
//  2. orphan-sweep scans ALL document ids in the target and deletes the
//     ones whose keep-set says the source row is gone.
//
// No timestamps or watermarks are involved: equal timestamps,
// late-committing transactions, in-flight batches and mid-cycle crashes
// cannot permanently miss a change — the next cycle reads committed
// state again. A crash restarts the sweep from the beginning, which is
// safe because every operation is idempotent. Stale-version writes are
// rejected by Elasticsearch and counted; the following cycle rewrites
// current state.
//
// A source page failure aborts the sweep without touching later rows; a
// keep-set page failure deletes nothing for that page.
func RunDocSweep(
	ctx context.Context,
	runner TxRunner,
	idx *Index,
	target string,
	pager SourcePager,
	keep KeepSetFunc,
	pageSize int,
	log *zap.Logger,
) (SweepStats, error) {
	var stats SweepStats
	if pageSize <= 0 {
		pageSize = 500
	}
	if log == nil {
		log = zap.NewNop()
	}

	// ---- upsert sweep ----
	cursor := uuid.MustParse("00000000-0000-0000-0000-000000000000")
	for {
		var rows []SourceRow
		err := runner.WithTx(ctx, func(tx db.Tx) error {
			var err error
			rows, err = pager(ctx, tx, cursor, pageSize)
			return err
		})
		if err != nil {
			return stats, fmt.Errorf("upsert sweep page: %w", err)
		}

		var writes []DocWrite
		var removals []uuid.UUID
		for _, row := range rows {
			cursor = row.ID
			if row.Deleted {
				removals = append(removals, row.ID)
				continue
			}
			writes = append(writes, DocWrite{ID: row.ID, Doc: row.Doc, Rev: row.Rev})
		}
		if len(writes) > 0 {
			stale, err := idx.BulkUpsertDocs(ctx, target, writes)
			stats.Stale += stale
			if err != nil {
				return stats, fmt.Errorf("upsert sweep bulk: %w", err)
			}
			stats.Upserted += len(writes)
		}
		if len(removals) > 0 {
			if err := idx.BulkDeleteDocs(ctx, target, removals); err != nil {
				return stats, fmt.Errorf("upsert sweep delete: %w", err)
			}
			stats.Deleted += len(removals)
		}
		if len(rows) < pageSize {
			break
		}
	}

	// ---- orphan sweep ----
	after := ""
	for {
		docIDs, err := idx.ListDocIDs(ctx, target, after, pageSize)
		if err != nil {
			return stats, fmt.Errorf("orphan sweep scan: %w", err)
		}
		if len(docIDs) == 0 {
			return stats, nil
		}
		after = docIDs[len(docIDs)-1]

		parsed := make([]uuid.UUID, 0, len(docIDs))
		for _, raw := range docIDs {
			id, err := uuid.Parse(raw)
			if err != nil {
				continue // non-uuid doc ids are never deleted here — only
				// confirmed source-missing rows are.
			}
			parsed = append(parsed, id)
		}

		var orphans []uuid.UUID
		err = runner.WithTx(ctx, func(tx db.Tx) error {
			keepSet, err := keep(ctx, tx, parsed)
			if err != nil {
				return err
			}
			orphans = nil
			for _, id := range parsed {
				if !keepSet[id] {
					orphans = append(orphans, id)
				}
			}
			return nil
		})
		if err != nil {
			return stats, fmt.Errorf("orphan sweep keep-set: %w", err)
		}
		if len(orphans) > 0 {
			if err := idx.BulkDeleteDocs(ctx, target, orphans); err != nil {
				return stats, fmt.Errorf("orphan sweep delete: %w", err)
			}
			stats.Deleted += len(orphans)
		}
		if len(docIDs) < pageSize {
			return stats, nil
		}
	}
}

// RebuildIndex performs a full deterministic rebuild of one logical
// index: create the next physical index, write every live document from
// the canonical source, validate the document count against the source
// count, atomically flip the alias, then remove the previous physical
// indexes. On ANY failure before the flip the fresh physical index is
// discarded and the previous alias target keeps serving — the alias is
// never left pointing at a half-written index. Safe to re-run at any
// time.
func RebuildIndex(
	ctx context.Context,
	runner TxRunner,
	idx *Index,
	alias string,
	definition map[string]interface{},
	pager SourcePager,
	countLive func(ctx context.Context, tx db.Tx) (int64, error),
	pageSize int,
	log *zap.Logger,
) (int, error) {
	if pageSize <= 0 {
		pageSize = 500
	}
	if log == nil {
		log = zap.NewNop()
	}

	if err := idx.EnsureAlias(ctx, alias, definition); err != nil {
		return 0, fmt.Errorf("ensure alias: %w", err)
	}
	physical, oldPhysicals, err := idx.CreateFreshPhysical(ctx, alias, definition)
	if err != nil {
		return 0, fmt.Errorf("create fresh physical index: %w", err)
	}
	log.Info("fresh physical index created", zap.String("alias", alias), zap.String("physical", physical))

	discard := func() {
		if err := idx.DeleteIndex(ctx, physical); err != nil {
			log.Warn("fresh physical cleanup failed (alias unchanged)", zap.String("physical", physical), zap.Error(err))
		}
	}

	cursor := uuid.MustParse("00000000-0000-0000-0000-000000000000")
	written := 0
	for {
		var rows []SourceRow
		err := runner.WithTx(ctx, func(tx db.Tx) error {
			var err error
			rows, err = pager(ctx, tx, cursor, pageSize)
			return err
		})
		if err != nil {
			discard()
			return 0, fmt.Errorf("read source page: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		writes := make([]DocWrite, 0, len(rows))
		for _, row := range rows {
			cursor = row.ID
			if row.Deleted {
				continue // fresh index simply has no document for these
			}
			writes = append(writes, DocWrite{ID: row.ID, Doc: row.Doc, Rev: row.Rev})
		}
		stale, err := idx.BulkUpsertDocs(ctx, physical, writes)
		if err != nil {
			discard()
			return 0, fmt.Errorf("bulk upsert page at %s: %w", cursor, err)
		}
		if stale > 0 {
			// A fresh physical index cannot have version conflicts; any
			// stale item indicates a broken write path.
			discard()
			return 0, fmt.Errorf("unexpected %d stale-version items on a fresh index", stale)
		}
		written += len(writes)
		if len(rows) < pageSize {
			break
		}
	}

	var sourceN int64
	err = runner.WithTx(ctx, func(tx db.Tx) error {
		var err error
		sourceN, err = countLive(ctx, tx)
		return err
	})
	if err != nil {
		discard()
		return 0, fmt.Errorf("count live source: %w", err)
	}
	docN, err := idx.CountDocs(ctx, physical)
	if err != nil {
		discard()
		return 0, fmt.Errorf("count rebuilt docs: %w", err)
	}
	if docN != sourceN {
		discard()
		return 0, fmt.Errorf("validation failed: index has %d docs but source has %d live rows — fresh index discarded, alias unchanged", docN, sourceN)
	}
	log.Info("validation ok", zap.String("alias", alias), zap.Int64("documents", docN))

	if err := idx.AliasFlip(ctx, alias, physical, oldPhysicals); err != nil {
		return 0, fmt.Errorf("alias flip: %w", err)
	}
	for _, old := range oldPhysicals {
		if err := idx.DeleteIndex(ctx, old); err != nil {
			log.Warn("old physical index cleanup failed (alias already flipped)", zap.String("index", old), zap.Error(err))
		}
	}
	log.Info("reindex complete",
		zap.String("alias", alias),
		zap.String("physical", physical),
		zap.Int("documents_written", written),
		zap.Int("previous_indexes_removed", len(oldPhysicals)),
	)
	return written, nil
}

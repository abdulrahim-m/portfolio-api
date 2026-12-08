package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"portfolio-api/internal/model"
)

const blockCols = `id, project_id, position, type, draft, data, created_at, updated_at`

func scanBlock(sc scanner) (*model.Block, error) {
	var (
		b            model.Block
		data, cr, up string
	)
	if err := sc.Scan(&b.ID, &b.ProjectID, &b.Position, &b.Type, &b.Draft, &data, &cr, &up); err != nil {
		return nil, err
	}
	b.Data = json.RawMessage(data)
	b.CreatedAt, b.UpdatedAt = parseTime(cr), parseTime(up)
	return &b, nil
}

// ListBlocks returns a project's blocks in order. Unless includePrivate is
// set, drafts and todo reminders are left out.
func (s *Store) ListBlocks(ctx context.Context, projectID int64, includePrivate bool) ([]model.Block, error) {
	q := `SELECT ` + blockCols + ` FROM case_study_blocks WHERE project_id = ?`
	if !includePrivate {
		q += ` AND draft = 0 AND type <> 'todo'`
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY position ASC, id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Block{}
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

// ReplaceBlocks atomically swaps a project's whole case study.
func (s *Store) ReplaceBlocks(ctx context.Context, projectID int64, blocks []model.Block) ([]model.Block, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM case_study_blocks WHERE project_id = ?`, projectID); err != nil {
		return nil, err
	}
	now := nowUTC()
	for i, b := range blocks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO case_study_blocks
			(project_id, position, type, draft, data, created_at, updated_at) VALUES (?,?,?,?,?,?,?)`,
			projectID, i, string(b.Type), boolInt(b.Draft), string(b.Data), now, now); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListBlocks(ctx, projectID, true)
}

func blockIDs(ctx context.Context, tx *sql.Tx, projectID int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT id FROM case_study_blocks WHERE project_id = ? ORDER BY position ASC, id ASC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// writeOrder renumbers positions to 0..n-1 following ids.
func writeOrder(ctx context.Context, tx *sql.Tx, ids []int64) error {
	for i, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE case_study_blocks SET position = ? WHERE id = ?`, i, id); err != nil {
			return err
		}
	}
	return nil
}

func clampIndex(pos *int, n int) int {
	if pos == nil || *pos > n {
		return n
	}
	if *pos < 0 {
		return 0
	}
	return *pos
}

func insertAt(ids []int64, id int64, at int) []int64 {
	ids = append(ids, 0)
	copy(ids[at+1:], ids[at:])
	ids[at] = id
	return ids
}

// InsertBlock adds a block at position (nil or past the end = append) and
// shifts later blocks down.
func (s *Store) InsertBlock(ctx context.Context, projectID int64, b *model.Block, position *int) (*model.Block, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	ids, err := blockIDs(ctx, tx, projectID)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO case_study_blocks
		(project_id, position, type, draft, data, created_at, updated_at) VALUES (?,?,?,?,?,?,?) RETURNING id`,
		projectID, len(ids), string(b.Type), boolInt(b.Draft), string(b.Data), now, now).Scan(&id); err != nil {
		return nil, err
	}
	if err := writeOrder(ctx, tx, insertAt(ids, id, clampIndex(position, len(ids)))); err != nil {
		return nil, err
	}
	out, err := scanBlock(tx.QueryRowContext(ctx, `SELECT `+blockCols+` FROM case_study_blocks WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// UpdateBlock replaces a block's content and, when position is given, moves it.
func (s *Store) UpdateBlock(ctx context.Context, projectID, id int64, b *model.Block, position *int) (*model.Block, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := affected(tx.ExecContext(ctx, `UPDATE case_study_blocks
		SET type = ?, draft = ?, data = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		string(b.Type), boolInt(b.Draft), string(b.Data), nowUTC(), id, projectID)); err != nil {
		return nil, err
	}
	if position != nil {
		ids, err := blockIDs(ctx, tx, projectID)
		if err != nil {
			return nil, err
		}
		rest := make([]int64, 0, len(ids))
		for _, x := range ids {
			if x != id {
				rest = append(rest, x)
			}
		}
		if err := writeOrder(ctx, tx, insertAt(rest, id, clampIndex(position, len(rest)))); err != nil {
			return nil, err
		}
	}
	out, err := scanBlock(tx.QueryRowContext(ctx, `SELECT `+blockCols+` FROM case_study_blocks WHERE id = ?`, id))
	if err != nil {
		return nil, mapErr(err)
	}
	return out, tx.Commit()
}

// DeleteBlock removes a block and closes the gap in positions.
func (s *Store) DeleteBlock(ctx context.Context, projectID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := affected(tx.ExecContext(ctx,
		`DELETE FROM case_study_blocks WHERE id = ? AND project_id = ?`, id, projectID)); err != nil {
		return err
	}
	ids, err := blockIDs(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if err := writeOrder(ctx, tx, ids); err != nil {
		return err
	}
	return tx.Commit()
}

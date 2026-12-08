package store

import (
	"context"

	"portfolio-api/internal/model"
)

const connectionCols = `id, name, email, subject, message, status, ip_hash, user_agent, created_at, updated_at`

func scanConnection(sc scanner) (*model.Connection, error) {
	var c model.Connection
	var created, updated string
	if err := sc.Scan(&c.ID, &c.Name, &c.Email, &c.Subject, &c.Message, &c.Status,
		&c.IPHash, &c.UserAgent, &created, &updated); err != nil {
		return nil, err
	}
	c.CreatedAt, c.UpdatedAt = parseTime(created), parseTime(updated)
	return &c, nil
}

func (s *Store) CreateConnection(ctx context.Context, c *model.Connection) (*model.Connection, error) {
	now := nowUTC()
	out, err := scanConnection(s.db.QueryRowContext(ctx, `INSERT INTO connections
		(name, email, subject, message, status, ip_hash, user_agent, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?) RETURNING `+connectionCols,
		c.Name, c.Email, c.Subject, c.Message, string(model.ConnNew), c.IPHash, c.UserAgent, now, now))
	return out, mapErr(err)
}

type ConnectionFilter struct {
	Status        model.ConnectionStatus
	Limit, Offset int
}

// ListConnections returns newest first.
func (s *Store) ListConnections(ctx context.Context, f ConnectionFilter) ([]model.Connection, int, error) {
	where, args := "", []any{}
	if f.Status != "" {
		where, args = " WHERE status = ?", append(args, string(f.Status))
	}

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM connections`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT `+connectionCols+` FROM connections`+where+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []model.Connection{}
	for rows.Next() {
		c, err := scanConnection(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *c)
	}
	return items, total, rows.Err()
}

func (s *Store) GetConnection(ctx context.Context, id int64) (*model.Connection, error) {
	c, err := scanConnection(s.db.QueryRowContext(ctx,
		`SELECT `+connectionCols+` FROM connections WHERE id = ?`, id))
	return c, mapErr(err)
}

func (s *Store) UpdateConnectionStatus(ctx context.Context, id int64, status model.ConnectionStatus) (*model.Connection, error) {
	c, err := scanConnection(s.db.QueryRowContext(ctx,
		`UPDATE connections SET status = ?, updated_at = ? WHERE id = ? RETURNING `+connectionCols,
		string(status), nowUTC(), id))
	return c, mapErr(err)
}

func (s *Store) DeleteConnection(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM connections WHERE id = ?`, id))
}

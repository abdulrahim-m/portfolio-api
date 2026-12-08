package store

import (
	"context"

	"portfolio-api/internal/model"
)

// Stats returns headline counts for the admin dashboard. Every known status is
// present in the maps (zero-filled) so clients get a stable shape.
func (s *Store) Stats(ctx context.Context) (*model.Stats, error) {
	st := &model.Stats{
		Projects:    model.ProjectStats{ByStatus: map[string]int{}},
		Connections: model.ConnectionStats{ByStatus: map[string]int{}},
	}
	for _, v := range model.ProjectStatuses {
		st.Projects.ByStatus[string(v)] = 0
	}
	for _, v := range model.ConnectionStatuses {
		st.Connections.ByStatus[string(v)] = 0
	}

	if err := s.countBy(ctx, `SELECT status, COUNT(*) FROM projects GROUP BY status`, st.Projects.ByStatus); err != nil {
		return nil, err
	}
	if err := s.countBy(ctx, `SELECT status, COUNT(*) FROM connections GROUP BY status`, st.Connections.ByStatus); err != nil {
		return nil, err
	}
	for _, n := range st.Projects.ByStatus {
		st.Projects.Total += n
	}
	for _, n := range st.Connections.ByStatus {
		st.Connections.Total += n
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE visible = 1`).Scan(&st.Projects.Visible); err != nil {
		return nil, err
	}
	return st, nil
}

func (s *Store) countBy(ctx context.Context, query string, into map[string]int) error {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return err
		}
		into[key] = n
	}
	return rows.Err()
}

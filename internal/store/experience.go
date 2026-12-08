package store

import (
	"context"
	"database/sql"

	"portfolio-api/internal/model"
)

// ---- Experience ------------------------------------------------------------

const experienceCols = `id, kind, organization, title, location, start_date, end_date, description`

func scanExperience(sc scanner) (*model.Experience, error) {
	var e model.Experience
	var end sql.NullString
	if err := sc.Scan(&e.ID, &e.Kind, &e.Organization, &e.Title, &e.Location,
		&e.StartDate, &end, &e.Description); err != nil {
		return nil, err
	}
	if end.Valid {
		e.EndDate = &end.String
	}
	return &e, nil
}

// ListExperience returns the timeline, most recent first.
func (s *Store) ListExperience(ctx context.Context) ([]model.Experience, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+experienceCols+` FROM experience
		ORDER BY COALESCE(end_date, '9999-12-31') DESC, start_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Experience{}
	for rows.Next() {
		e, err := scanExperience(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *e)
	}
	return items, rows.Err()
}

func (s *Store) CreateExperience(ctx context.Context, e *model.Experience) (*model.Experience, error) {
	out, err := scanExperience(s.db.QueryRowContext(ctx, `INSERT INTO experience
		(kind, organization, title, location, start_date, end_date, description)
		VALUES (?,?,?,?,?,?,?) RETURNING `+experienceCols,
		string(e.Kind), e.Organization, e.Title, e.Location, e.StartDate, e.EndDate, e.Description))
	return out, mapErr(err)
}

func (s *Store) UpdateExperience(ctx context.Context, id int64, e *model.Experience) (*model.Experience, error) {
	out, err := scanExperience(s.db.QueryRowContext(ctx, `UPDATE experience SET
		kind=?, organization=?, title=?, location=?, start_date=?, end_date=?, description=?
		WHERE id = ? RETURNING `+experienceCols,
		string(e.Kind), e.Organization, e.Title, e.Location, e.StartDate, e.EndDate, e.Description, id))
	return out, mapErr(err)
}

func (s *Store) DeleteExperience(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM experience WHERE id = ?`, id))
}

// ---- Skills ----------------------------------------------------------------

const skillCols = `id, name, category, level, sort_order`

func scanSkill(sc scanner) (*model.Skill, error) {
	var k model.Skill
	if err := sc.Scan(&k.ID, &k.Name, &k.Category, &k.Level, &k.SortOrder); err != nil {
		return nil, err
	}
	return &k, nil
}

func (s *Store) ListSkills(ctx context.Context) ([]model.Skill, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+skillCols+` FROM skills ORDER BY category, sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.Skill{}
	for rows.Next() {
		k, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *k)
	}
	return items, rows.Err()
}

func (s *Store) CreateSkill(ctx context.Context, k *model.Skill) (*model.Skill, error) {
	out, err := scanSkill(s.db.QueryRowContext(ctx, `INSERT INTO skills (name, category, level, sort_order)
		VALUES (?,?,?,?) RETURNING `+skillCols, k.Name, k.Category, k.Level, k.SortOrder))
	return out, mapErr(err)
}

func (s *Store) UpdateSkill(ctx context.Context, id int64, k *model.Skill) (*model.Skill, error) {
	out, err := scanSkill(s.db.QueryRowContext(ctx, `UPDATE skills SET name=?, category=?, level=?, sort_order=?
		WHERE id = ? RETURNING `+skillCols, k.Name, k.Category, k.Level, k.SortOrder, id))
	return out, mapErr(err)
}

func (s *Store) DeleteSkill(ctx context.Context, id int64) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM skills WHERE id = ?`, id))
}

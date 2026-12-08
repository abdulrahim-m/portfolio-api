package store

import (
	"context"

	"portfolio-api/internal/model"
)

const cvCols = `id, original_name, stored_name, size_bytes, sha256, uploaded_at`

func scanCV(sc scanner) (*model.CVVersion, error) {
	var v model.CVVersion
	var up string
	if err := sc.Scan(&v.ID, &v.OriginalName, &v.StoredName, &v.SizeBytes, &v.SHA256, &up); err != nil {
		return nil, err
	}
	v.UploadedAt = parseTime(up)
	return &v, nil
}

// CurrentCV returns the newest CV version, or ErrNotFound when none was uploaded.
func (s *Store) CurrentCV(ctx context.Context) (*model.CVVersion, error) {
	v, err := scanCV(s.db.QueryRowContext(ctx, `SELECT `+cvCols+` FROM cv_versions ORDER BY id DESC LIMIT 1`))
	return v, mapErr(err)
}

func (s *Store) GetCV(ctx context.Context, id int64) (*model.CVVersion, error) {
	v, err := scanCV(s.db.QueryRowContext(ctx, `SELECT `+cvCols+` FROM cv_versions WHERE id = ?`, id))
	return v, mapErr(err)
}

// ListCVs returns every version, newest first.
func (s *Store) ListCVs(ctx context.Context) ([]model.CVVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+cvCols+` FROM cv_versions ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.CVVersion{}
	for rows.Next() {
		v, err := scanCV(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

// AddCV records a new version (the file must already be on disk).
func (s *Store) AddCV(ctx context.Context, v *model.CVVersion) (*model.CVVersion, error) {
	out, err := scanCV(s.db.QueryRowContext(ctx, `INSERT INTO cv_versions
		(original_name, stored_name, size_bytes, sha256, uploaded_at) VALUES (?,?,?,?,?) RETURNING `+cvCols,
		v.OriginalName, v.StoredName, v.SizeBytes, v.SHA256, nowUTC()))
	return out, mapErr(err)
}

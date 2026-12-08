package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"portfolio-api/internal/model"
)

const projectCols = `id, slug, name, summary, role, status, architecture, license, is_public,
	code_url, live_url, overview, featured, visible, sort_order, started_at, created_at, updated_at`

func scanProject(sc scanner) (*model.Project, error) {
	var (
		p                     model.Project
		arch, created, update string
		started               sql.NullString
	)
	if err := sc.Scan(&p.ID, &p.Slug, &p.Name, &p.Summary, &p.Role, &p.Status, &arch, &p.License,
		&p.IsPublic, &p.CodeURL, &p.LiveURL, &p.Overview, &p.Featured, &p.Visible, &p.SortOrder,
		&started, &created, &update); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(arch), &p.Architecture); err != nil || p.Architecture == nil {
		p.Architecture = []string{}
	}
	if started.Valid {
		p.StartedAt = &started.String
	}
	p.CreatedAt, p.UpdatedAt = parseTime(created), parseTime(update)
	return &p, nil
}

// ProjectFilter narrows ListProjects. Zero values mean "no filter".
type ProjectFilter struct {
	Status        model.ProjectStatus
	Tech          string // case-insensitive exact match against architecture entries
	Featured      *bool
	Query         string // substring match on name, summary, overview
	IncludeHidden bool   // include drafts (admin only)
	Limit, Offset int
}

func (f ProjectFilter) where() (string, []any) {
	var conds []string
	var args []any
	if !f.IncludeHidden {
		conds = append(conds, "visible = 1")
	}
	if f.Status != "" {
		conds = append(conds, "status = ?")
		args = append(args, string(f.Status))
	}
	if f.Tech != "" {
		conds = append(conds, "EXISTS (SELECT 1 FROM json_each(projects.architecture) WHERE lower(value) = lower(?))")
		args = append(args, f.Tech)
	}
	if f.Featured != nil {
		conds = append(conds, "featured = ?")
		args = append(args, boolInt(*f.Featured))
	}
	if f.Query != "" {
		conds = append(conds, `(name LIKE ? ESCAPE '\' OR summary LIKE ? ESCAPE '\' OR overview LIKE ? ESCAPE '\')`)
		p := likePattern(f.Query)
		args = append(args, p, p, p)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (s *Store) ListProjects(ctx context.Context, f ProjectFilter) ([]model.Project, int, error) {
	where, args := f.where()

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	q := `SELECT ` + projectCols + ` FROM projects` + where +
		` ORDER BY sort_order ASC, COALESCE(started_at, '') DESC, id DESC LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, q, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []model.Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *p)
	}
	return items, total, rows.Err()
}

func (s *Store) GetProject(ctx context.Context, slug string) (*model.Project, error) {
	p, err := scanProject(s.db.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE slug = ?`, slug))
	return p, mapErr(err)
}

func projectArgs(p *model.Project) []any {
	arch := p.Architecture
	if arch == nil {
		arch = []string{}
	}
	archJSON, _ := json.Marshal(arch)
	return []any{p.Slug, p.Name, p.Summary, p.Role, string(p.Status), string(archJSON), p.License,
		boolInt(p.IsPublic), p.CodeURL, p.LiveURL, p.Overview, boolInt(p.Featured), boolInt(p.Visible),
		p.SortOrder, p.StartedAt}
}

func (s *Store) CreateProject(ctx context.Context, p *model.Project) (*model.Project, error) {
	now := nowUTC()
	args := append(projectArgs(p), now, now)
	out, err := scanProject(s.db.QueryRowContext(ctx, `INSERT INTO projects
		(slug, name, summary, role, status, architecture, license, is_public, code_url, live_url,
		 overview, featured, visible, sort_order, started_at, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING `+projectCols, args...))
	return out, mapErr(err)
}

// UpdateProject replaces every mutable field of the project currently stored
// under slug. The new slug may differ (that renames its URL).
func (s *Store) UpdateProject(ctx context.Context, slug string, p *model.Project) (*model.Project, error) {
	args := append(projectArgs(p), nowUTC(), slug)
	out, err := scanProject(s.db.QueryRowContext(ctx, `UPDATE projects SET
		slug=?, name=?, summary=?, role=?, status=?, architecture=?, license=?, is_public=?, code_url=?,
		live_url=?, overview=?, featured=?, visible=?, sort_order=?, started_at=?, updated_at=?
		WHERE slug = ? RETURNING `+projectCols, args...))
	return out, mapErr(err)
}

func (s *Store) DeleteProject(ctx context.Context, slug string) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM projects WHERE slug = ?`, slug))
}

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"portfolio-api/internal/model"
)

const projectCols = `id, slug, name, summary, role, status, status_detail, architecture, license, is_public,
	code_url, live_url, release_url, overview, note, featured, visible, sort_order, started_at, ended_at,
	created_at, updated_at`

// studyExpr is a SELECT-only column (RETURNING cannot use subqueries): whether the
// project has at least one block the public can see.
const publicStudyExpr = `EXISTS (SELECT 1 FROM case_study_blocks b WHERE b.project_id = projects.id AND b.draft = 0 AND b.type <> 'todo')`
const anyStudyExpr = `EXISTS (SELECT 1 FROM case_study_blocks b WHERE b.project_id = projects.id)`

// scanProject reads projectCols plus any extra destinations (e.g. the study flag).
func scanProject(sc scanner, extra ...any) (*model.Project, error) {
	var (
		p                     model.Project
		arch, created, update string
		started, ended        sql.NullString
	)
	dest := append([]any{&p.ID, &p.Slug, &p.Name, &p.Summary, &p.Role, &p.Status, &p.StatusDetail, &arch,
		&p.License, &p.IsPublic, &p.CodeURL, &p.LiveURL, &p.ReleaseURL, &p.Overview, &p.Note,
		&p.Featured, &p.Visible, &p.SortOrder, &started, &ended, &created, &update}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(arch), &p.Architecture); err != nil || p.Architecture == nil {
		p.Architecture = []string{}
	}
	if started.Valid {
		p.StartedAt = &started.String
	}
	if ended.Valid {
		p.EndedAt = &ended.String
	}
	p.CreatedAt, p.UpdatedAt = parseTime(created), parseTime(update)
	return &p, nil
}

// ProjectSort selects the listing order.
type ProjectSort string

const (
	// SortManual is the owner's order: sort_order, then newest start date.
	SortManual ProjectSort = "manual"
	// SortLatest orders by start date, newest first. Projects without a start
	// date come last (dates are never guessed), ties broken by newest id.
	SortLatest ProjectSort = "latest"
)

// ProjectFilter narrows ListProjects. Zero values mean "no filter".
type ProjectFilter struct {
	Status        model.ProjectStatus
	Tech          []string // case-insensitive exact matches against architecture entries; all must match
	Featured      *bool
	Query         string // substring match on name, summary, overview, role, status detail and technologies
	Sort          ProjectSort
	IncludeHidden bool // include drafts (admin only)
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
	for _, t := range f.Tech {
		conds = append(conds, "EXISTS (SELECT 1 FROM json_each(projects.architecture) WHERE lower(value) = lower(?))")
		args = append(args, t)
	}
	if f.Featured != nil {
		conds = append(conds, "featured = ?")
		args = append(args, boolInt(*f.Featured))
	}
	if f.Query != "" {
		conds = append(conds, `(name LIKE ? ESCAPE '\' OR summary LIKE ? ESCAPE '\' OR overview LIKE ? ESCAPE '\'
			OR role LIKE ? ESCAPE '\' OR status_detail LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM json_each(projects.architecture) WHERE value LIKE ? ESCAPE '\'))`)
		p := likePattern(f.Query)
		args = append(args, p, p, p, p, p, p)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (f ProjectFilter) orderBy() string {
	if f.Sort == SortLatest {
		return ` ORDER BY (started_at IS NULL) ASC, started_at DESC, id DESC`
	}
	return ` ORDER BY sort_order ASC, COALESCE(started_at, '') DESC, id DESC`
}

func (s *Store) ListProjects(ctx context.Context, f ProjectFilter) ([]model.Project, int, error) {
	where, args := f.where()

	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	expr := publicStudyExpr
	if f.IncludeHidden {
		expr = anyStudyExpr
	}
	q := `SELECT ` + projectCols + `, ` + expr + ` FROM projects` + where + f.orderBy() + ` LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, q, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []model.Project{}
	for rows.Next() {
		var p *model.Project
		var has bool
		p, err := scanProject(rows, &has)
		if err != nil {
			return nil, 0, err
		}
		p.HasCaseStudy = has
		items = append(items, *p)
	}
	return items, total, rows.Err()
}

// FacetCount is one filter option with the number of projects it matches.
type FacetCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Facets are the values a filter UI can offer, counted over the listed projects.
type Facets struct {
	Statuses []FacetCount `json:"statuses"`
	Tech     []FacetCount `json:"tech"`
}

// ProjectFacets counts statuses (in lifecycle order) and technologies (most
// used first, then alphabetical). Technologies are merged case-insensitively
// and shown with the spelling used most recently.
func (s *Store) ProjectFacets(ctx context.Context, includeHidden bool) (*Facets, error) {
	vis := " WHERE visible = 1"
	if includeHidden {
		vis = ""
	}
	out := &Facets{Statuses: []FacetCount{}, Tech: []FacetCount{}}

	byStatus := map[string]int{}
	rows, err := s.db.QueryContext(ctx, `SELECT status, COUNT(*) FROM projects`+vis+` GROUP BY status`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			_ = rows.Close()
			return nil, err
		}
		byStatus[st] = n
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, st := range model.ProjectStatuses {
		if n := byStatus[string(st)]; n > 0 {
			out.Statuses = append(out.Statuses, FacetCount{string(st), n})
		}
	}

	trows, err := s.db.QueryContext(ctx, `SELECT je.value, COUNT(*) FROM projects, json_each(projects.architecture) je`+
		vis+` GROUP BY lower(je.value) ORDER BY COUNT(*) DESC, lower(je.value) ASC`)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var fc FacetCount
		if err := trows.Scan(&fc.Value, &fc.Count); err != nil {
			return nil, err
		}
		out.Tech = append(out.Tech, fc)
	}
	return out, trows.Err()
}

func (s *Store) GetProject(ctx context.Context, slug string) (*model.Project, error) {
	var has bool
	p, err := scanProject(s.db.QueryRowContext(ctx,
		`SELECT `+projectCols+`, `+publicStudyExpr+` FROM projects WHERE slug = ?`, slug), &has)
	if err != nil {
		return nil, mapErr(err)
	}
	p.HasCaseStudy = has
	return p, nil
}

func projectArgs(p *model.Project) []any {
	arch := p.Architecture
	if arch == nil {
		arch = []string{}
	}
	archJSON, _ := json.Marshal(arch)
	return []any{p.Slug, p.Name, p.Summary, p.Role, string(p.Status), p.StatusDetail, string(archJSON),
		p.License, boolInt(p.IsPublic), p.CodeURL, p.LiveURL, p.ReleaseURL, p.Overview, p.Note,
		boolInt(p.Featured), boolInt(p.Visible), p.SortOrder, p.StartedAt, p.EndedAt}
}

func (s *Store) CreateProject(ctx context.Context, p *model.Project) (*model.Project, error) {
	now := nowUTC()
	args := append(projectArgs(p), now, now)
	out, err := scanProject(s.db.QueryRowContext(ctx, `INSERT INTO projects
		(slug, name, summary, role, status, status_detail, architecture, license, is_public, code_url,
		 live_url, release_url, overview, note, featured, visible, sort_order, started_at, ended_at,
		 created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING `+projectCols, args...))
	return out, mapErr(err) // a new project has no case study yet
}

// UpdateProject replaces every mutable field of the project currently stored
// under slug. The new slug may differ (that renames its URL).
func (s *Store) UpdateProject(ctx context.Context, slug string, p *model.Project) (*model.Project, error) {
	args := append(projectArgs(p), nowUTC(), slug)
	out, err := scanProject(s.db.QueryRowContext(ctx, `UPDATE projects SET
		slug=?, name=?, summary=?, role=?, status=?, status_detail=?, architecture=?, license=?, is_public=?,
		code_url=?, live_url=?, release_url=?, overview=?, note=?, featured=?, visible=?, sort_order=?,
		started_at=?, ended_at=?, updated_at=?
		WHERE slug = ? RETURNING `+projectCols, args...))
	if err != nil {
		return nil, mapErr(err)
	}
	_ = s.db.QueryRowContext(ctx, `SELECT `+publicStudyExpr+` FROM projects WHERE id = ?`, out.ID).Scan(&out.HasCaseStudy)
	return out, nil
}

func (s *Store) DeleteProject(ctx context.Context, slug string) error {
	return affected(s.db.ExecContext(ctx, `DELETE FROM projects WHERE slug = ?`, slug))
}

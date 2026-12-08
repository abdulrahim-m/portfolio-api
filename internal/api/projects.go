package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"portfolio-api/internal/httpx"
	"portfolio-api/internal/model"
	"portfolio-api/internal/store"
)

// reservedSlugs would collide with fixed paths under /projects/.
var reservedSlugs = map[string]bool{"facets": true}

var (
	slugRe    = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// projectInput is the body of POST and PUT. Optional fields default to their zero value.
type projectInput struct {
	Slug         string              `json:"slug"`
	Name         string              `json:"name"`
	Summary      string              `json:"summary"`
	Role         string              `json:"role"`
	Status       model.ProjectStatus `json:"status"`
	StatusDetail string              `json:"status_detail"`
	Architecture []string            `json:"architecture"`
	License      string              `json:"license"`
	IsPublic     bool                `json:"is_public"`
	CodeURL      string              `json:"code_url"`
	LiveURL      string              `json:"live_url"`
	ReleaseURL   string              `json:"release_url"`
	Overview     string              `json:"overview"`
	Note         string              `json:"note"`
	Featured     bool                `json:"featured"`
	Visible      *bool               `json:"visible"` // default true
	SortOrder    int                 `json:"sort_order"`
	StartedAt    *string             `json:"started_at"`
	EndedAt      *string             `json:"ended_at"`
}

func (in projectInput) toModel() model.Project {
	visible := true
	if in.Visible != nil {
		visible = *in.Visible
	}
	return model.Project{
		Slug: in.Slug, Name: in.Name, Summary: in.Summary, Role: in.Role, Status: in.Status,
		StatusDetail: in.StatusDetail, Architecture: in.Architecture, License: in.License,
		IsPublic: in.IsPublic, CodeURL: in.CodeURL, LiveURL: in.LiveURL, ReleaseURL: in.ReleaseURL,
		Overview: in.Overview, Note: in.Note, Featured: in.Featured,
		Visible: visible, SortOrder: in.SortOrder, StartedAt: in.StartedAt, EndedAt: in.EndedAt,
	}
}

// projectPatch is the body of PATCH: only the fields present are changed.
type projectPatch struct {
	Slug         *string              `json:"slug"`
	Name         *string              `json:"name"`
	Summary      *string              `json:"summary"`
	Role         *string              `json:"role"`
	Status       *model.ProjectStatus `json:"status"`
	StatusDetail *string              `json:"status_detail"`
	Architecture *[]string            `json:"architecture"`
	License      *string              `json:"license"`
	IsPublic     *bool                `json:"is_public"`
	CodeURL      *string              `json:"code_url"`
	LiveURL      *string              `json:"live_url"`
	ReleaseURL   *string              `json:"release_url"`
	Overview     *string              `json:"overview"`
	Note         *string              `json:"note"`
	Featured     *bool                `json:"featured"`
	Visible      *bool                `json:"visible"`
	SortOrder    *int                 `json:"sort_order"`
	StartedAt    *string              `json:"started_at"` // "" clears it
	EndedAt      *string              `json:"ended_at"`   // "" clears it
}

func (pp projectPatch) apply(p *model.Project) {
	if pp.Slug != nil {
		p.Slug = *pp.Slug
	}
	if pp.Name != nil {
		p.Name = *pp.Name
	}
	if pp.Summary != nil {
		p.Summary = *pp.Summary
	}
	if pp.Role != nil {
		p.Role = *pp.Role
	}
	if pp.Status != nil {
		p.Status = *pp.Status
	}
	if pp.StatusDetail != nil {
		p.StatusDetail = *pp.StatusDetail
	}
	if pp.ReleaseURL != nil {
		p.ReleaseURL = *pp.ReleaseURL
	}
	if pp.Note != nil {
		p.Note = *pp.Note
	}
	if pp.EndedAt != nil {
		p.EndedAt = pp.EndedAt
	}
	if pp.Architecture != nil {
		p.Architecture = *pp.Architecture
	}
	if pp.License != nil {
		p.License = *pp.License
	}
	if pp.IsPublic != nil {
		p.IsPublic = *pp.IsPublic
	}
	if pp.CodeURL != nil {
		p.CodeURL = *pp.CodeURL
	}
	if pp.LiveURL != nil {
		p.LiveURL = *pp.LiveURL
	}
	if pp.Overview != nil {
		p.Overview = *pp.Overview
	}
	if pp.Featured != nil {
		p.Featured = *pp.Featured
	}
	if pp.Visible != nil {
		p.Visible = *pp.Visible
	}
	if pp.SortOrder != nil {
		p.SortOrder = *pp.SortOrder
	}
	if pp.StartedAt != nil {
		p.StartedAt = pp.StartedAt
	}
}

func slugify(s string) string {
	s = nonSlugRe.ReplaceAllString(strings.ToLower(s), "-")
	s = strings.Trim(s, "-")
	if len(s) > 64 {
		s = strings.Trim(s[:64], "-")
	}
	return s
}

// normalizeProject trims whitespace, lowercases the slug and de-duplicates tags.
func normalizeProject(p *model.Project) {
	p.Slug = strings.ToLower(strings.TrimSpace(p.Slug))
	p.Name = strings.TrimSpace(p.Name)
	p.Summary = strings.TrimSpace(p.Summary)
	p.Role = strings.TrimSpace(p.Role)
	p.License = strings.TrimSpace(p.License)
	p.CodeURL = strings.TrimSpace(p.CodeURL)
	p.LiveURL = strings.TrimSpace(p.LiveURL)
	p.ReleaseURL = strings.TrimSpace(p.ReleaseURL)
	p.StatusDetail = strings.TrimSpace(p.StatusDetail)
	p.Overview = strings.TrimSpace(p.Overview)
	p.Note = strings.TrimSpace(p.Note)
	p.StartedAt = trimPtr(p.StartedAt)
	p.EndedAt = trimPtr(p.EndedAt)

	seen := map[string]bool{}
	tags := make([]string, 0, len(p.Architecture))
	for _, t := range p.Architecture {
		t = strings.TrimSpace(t)
		if k := strings.ToLower(t); t != "" && !seen[k] {
			seen[k] = true
			tags = append(tags, t)
		}
	}
	p.Architecture = tags
}

func validateProject(p *model.Project) error {
	var v httpx.Validator
	checkLen(&v, "name", p.Name, 1, 120)
	checkLen(&v, "role", p.Role, 1, 120)
	checkLen(&v, "summary", p.Summary, 0, 500)
	checkLen(&v, "status_detail", p.StatusDetail, 0, 40)
	checkLen(&v, "note", p.Note, 0, 500)
	checkLen(&v, "overview", p.Overview, 0, 10000)
	checkLen(&v, "license", p.License, 0, 60)

	if !p.Status.Valid() {
		names := make([]string, len(model.ProjectStatuses))
		for i, s := range model.ProjectStatuses {
			names[i] = string(s)
		}
		v.Add("status", "must be one of: "+strings.Join(names, ", "))
	}

	switch {
	case p.Slug == "":
		v.Add("slug", "is required (none could be derived from the name, e.g. non-latin names)")
	case reservedSlugs[p.Slug]:
		v.Add("slug", "is reserved")
	case len(p.Slug) > 64 || !slugRe.MatchString(p.Slug):
		v.Add("slug", "must be 1-64 chars of lowercase letters, digits and single hyphens")
	}

	if len(p.Architecture) > 30 {
		v.Add("architecture", "must have at most 30 entries")
	}
	for i, t := range p.Architecture {
		checkLen(&v, fmt.Sprintf("architecture[%d]", i), t, 1, 40)
	}

	checkURL(&v, "code_url", p.CodeURL)
	checkURL(&v, "live_url", p.LiveURL)
	checkURL(&v, "release_url", p.ReleaseURL)
	if p.IsPublic && p.CodeURL == "" {
		v.Add("code_url", "is required when is_public is true")
	}
	startOK := p.StartedAt == nil || validMonthOrDate(*p.StartedAt)
	if !startOK {
		v.Add("started_at", "must be YYYY-MM or YYYY-MM-DD")
	}
	if p.EndedAt != nil {
		switch {
		case !validMonthOrDate(*p.EndedAt):
			v.Add("ended_at", "must be YYYY-MM or YYYY-MM-DD")
		case p.StartedAt == nil:
			v.Add("ended_at", "needs started_at to be set")
		case startOK && *p.EndedAt < *p.StartedAt:
			v.Add("ended_at", "must not be before started_at")
		}
	}
	return v.Err()
}

func projectStoreErr(err error, slug string) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound("project")
	case errors.Is(err, store.ErrConflict):
		return httpx.Conflict(fmt.Sprintf("a project with slug %q already exists", slug))
	default:
		return err
	}
}

// ---- handlers ---------------------------------------------------------------

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	page, err := httpx.ParsePage(r, 50, 100)
	if err != nil {
		return err
	}
	f := store.ProjectFilter{
		Query:         strings.TrimSpace(q.Get("q")),
		IncludeHidden: httpx.IsAdmin(r.Context()),
		Limit:         page.Limit,
		Offset:        page.Offset,
	}

	var v httpx.Validator
	for _, t := range q["tech"] {
		if t = strings.TrimSpace(t); t != "" {
			f.Tech = append(f.Tech, t)
		}
	}
	if len(f.Tech) > 5 {
		v.Add("tech", "at most 5 tech filters can be combined")
	}
	switch sort := q.Get("sort"); sort {
	case "", "manual":
		f.Sort = store.SortManual
	case "latest":
		f.Sort = store.SortLatest
	default:
		v.Add("sort", "must be manual or latest")
	}
	if st := q.Get("status"); st != "" {
		if !model.ProjectStatus(st).Valid() {
			v.Add("status", "unknown status")
		}
		f.Status = model.ProjectStatus(st)
	}
	if fv := q.Get("featured"); fv != "" {
		b, perr := strconv.ParseBool(fv)
		if perr != nil {
			v.Add("featured", "must be true or false")
		}
		f.Featured = &b
	}
	if err := v.Err(); err != nil {
		return err
	}

	items, total, err := s.store.ListProjects(r.Context(), f)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, httpx.List[model.Project]{
		Data: items, Meta: httpx.Meta{Total: total, Limit: page.Limit, Offset: page.Offset},
	})
}

// visibleProject loads a project, hiding drafts from anonymous callers.
func (s *Server) visibleProject(r *http.Request) (*model.Project, error) {
	p, err := s.store.GetProject(r.Context(), r.PathValue("slug"))
	if err != nil {
		return nil, projectStoreErr(err, "")
	}
	if !p.Visible && !httpx.IsAdmin(r.Context()) {
		return nil, httpx.NotFound("project")
	}
	return p, nil
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) error {
	p, err := s.visibleProject(r)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, p)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) error {
	var in projectInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	p := in.toModel()
	normalizeProject(&p)
	if p.Slug == "" {
		p.Slug = slugify(p.Name)
	}
	if err := validateProject(&p); err != nil {
		return err
	}
	created, err := s.store.CreateProject(r.Context(), &p)
	if err != nil {
		return projectStoreErr(err, p.Slug)
	}
	w.Header().Set("Location", "/api/v1/projects/"+url.PathEscape(created.Slug))
	return httpx.JSON(w, http.StatusCreated, created)
}

func (s *Server) replaceProject(w http.ResponseWriter, r *http.Request) error {
	slug := r.PathValue("slug")
	var in projectInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	p := in.toModel()
	normalizeProject(&p)
	if p.Slug == "" {
		p.Slug = slug // keep the current URL unless the client renames it
	}
	if err := validateProject(&p); err != nil {
		return err
	}
	updated, err := s.store.UpdateProject(r.Context(), slug, &p)
	if err != nil {
		return projectStoreErr(err, p.Slug)
	}
	return httpx.JSON(w, http.StatusOK, updated)
}

func (s *Server) patchProject(w http.ResponseWriter, r *http.Request) error {
	slug := r.PathValue("slug")
	var patch projectPatch
	if err := httpx.DecodeJSON(r, &patch); err != nil {
		return err
	}
	current, err := s.store.GetProject(r.Context(), slug)
	if err != nil {
		return projectStoreErr(err, slug)
	}
	patch.apply(current)
	normalizeProject(current)
	if err := validateProject(current); err != nil {
		return err
	}
	updated, err := s.store.UpdateProject(r.Context(), slug, current)
	if err != nil {
		return projectStoreErr(err, current.Slug)
	}
	return httpx.JSON(w, http.StatusOK, updated)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) error {
	if err := s.store.DeleteProject(r.Context(), r.PathValue("slug")); err != nil {
		return projectStoreErr(err, "")
	}
	return httpx.NoContent(w)
}

// getFacets lists the status and technology options (with counts) for filter UIs.
func (s *Server) getFacets(w http.ResponseWriter, r *http.Request) error {
	f, err := s.store.ProjectFacets(r.Context(), httpx.IsAdmin(r.Context()))
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, f)
}

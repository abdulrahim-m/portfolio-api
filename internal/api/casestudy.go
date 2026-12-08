package api

import (
	"encoding/json"
	"net/http"
	"net/url"

	"portfolio-api/internal/casestudy"
	"portfolio-api/internal/httpx"
	"portfolio-api/internal/model"
	"portfolio-api/internal/store"
)

// casePage is everything the project page needs in one response: the project
// header data plus its ordered blocks. AdminView tells the site whether drafts,
// todo reminders and unverified-diagram marks should be shown.
type casePage struct {
	Project   *model.Project `json:"project"`
	Blocks    []model.Block  `json:"blocks"`
	AdminView bool           `json:"admin_view"`
}

func (s *Server) casePage(r *http.Request, p *model.Project) (*casePage, error) {
	admin := httpx.IsAdmin(r.Context())
	blocks, err := s.store.ListBlocks(r.Context(), p.ID, admin)
	if err != nil {
		return nil, err
	}
	return &casePage{Project: p, Blocks: blocks, AdminView: admin}, nil
}

func (s *Server) getCaseStudy(w http.ResponseWriter, r *http.Request) error {
	p, err := s.visibleProject(r)
	if err != nil {
		return err
	}
	page, err := s.casePage(r, p)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, page)
}

// putCaseStudy replaces the whole case study. It is also how blocks are reordered.
func (s *Server) putCaseStudy(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Blocks []json.RawMessage `json:"blocks"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	var v httpx.Validator
	if in.Blocks == nil {
		v.Add("blocks", "is required (use [] to clear the case study)")
	}
	blocks := casestudy.ParseAll(in.Blocks, &v)
	if err := v.Err(); err != nil {
		return err
	}
	p, err := s.store.GetProject(r.Context(), r.PathValue("slug"))
	if err != nil {
		return projectStoreErr(err, "")
	}
	if _, err := s.store.ReplaceBlocks(r.Context(), p.ID, blocks); err != nil {
		return err
	}
	page, err := s.casePage(r, p)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, page)
}

// decodeBlock reads one block object plus its optional "position".
func decodeBlock(r *http.Request) (model.Block, *int, error) {
	var raw json.RawMessage
	if err := httpx.DecodeJSON(r, &raw); err != nil {
		return model.Block{}, nil, err
	}
	var pos struct {
		Position *int `json:"position"`
	}
	_ = json.Unmarshal(raw, &pos) // a non-object body is reported by Parse below

	var v httpx.Validator
	if pos.Position != nil && *pos.Position < 0 {
		v.Add("position", "must be 0 or greater")
	}
	b, ok := casestudy.Parse(raw, "", &v)
	if err := v.Err(); err != nil || !ok {
		if err == nil {
			err = httpx.BadRequest("invalid block")
		}
		return model.Block{}, nil, err
	}
	return b, pos.Position, nil
}

func (s *Server) createBlock(w http.ResponseWriter, r *http.Request) error {
	slug := r.PathValue("slug")
	b, pos, err := decodeBlock(r)
	if err != nil {
		return err
	}
	p, err := s.store.GetProject(r.Context(), slug)
	if err != nil {
		return projectStoreErr(err, slug)
	}
	existing, err := s.store.ListBlocks(r.Context(), p.ID, true)
	if err != nil {
		return err
	}
	if len(existing) >= casestudy.MaxBlocks {
		return httpx.Conflict("a case study can have at most 60 blocks")
	}
	created, err := s.store.InsertBlock(r.Context(), p.ID, &b, pos)
	if err != nil {
		return err
	}
	w.Header().Set("Location", "/api/v1/projects/"+url.PathEscape(p.Slug)+"/case-study")
	return httpx.JSON(w, http.StatusCreated, created)
}

func (s *Server) replaceBlock(w http.ResponseWriter, r *http.Request) error {
	slug := r.PathValue("slug")
	id, err := pathID(r, "block")
	if err != nil {
		return err
	}
	b, pos, err := decodeBlock(r)
	if err != nil {
		return err
	}
	p, err := s.store.GetProject(r.Context(), slug)
	if err != nil {
		return projectStoreErr(err, slug)
	}
	updated, err := s.store.UpdateBlock(r.Context(), p.ID, id, &b, pos)
	if err != nil {
		return blockStoreErr(err)
	}
	return httpx.JSON(w, http.StatusOK, updated)
}

func (s *Server) deleteBlock(w http.ResponseWriter, r *http.Request) error {
	slug := r.PathValue("slug")
	id, err := pathID(r, "block")
	if err != nil {
		return err
	}
	p, err := s.store.GetProject(r.Context(), slug)
	if err != nil {
		return projectStoreErr(err, slug)
	}
	if err := s.store.DeleteBlock(r.Context(), p.ID, id); err != nil {
		return blockStoreErr(err)
	}
	return httpx.NoContent(w)
}

func blockStoreErr(err error) error {
	if err == store.ErrNotFound {
		return httpx.NotFound("block")
	}
	return err
}

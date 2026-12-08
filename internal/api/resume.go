package api

import (
	"errors"
	"net/http"
	"strings"

	"portfolio-api/internal/httpx"
	"portfolio-api/internal/model"
	"portfolio-api/internal/store"
)

// ---- Experience --------------------------------------------------------------

type experienceInput struct {
	Kind         model.ExperienceKind `json:"kind"`
	Organization string               `json:"organization"`
	Title        string               `json:"title"`
	Location     string               `json:"location"`
	StartDate    string               `json:"start_date"`
	EndDate      *string              `json:"end_date"`
	Description  string               `json:"description"`
}

func (in experienceInput) toModel() model.Experience {
	return model.Experience{
		Kind:         in.Kind,
		Organization: strings.TrimSpace(in.Organization),
		Title:        strings.TrimSpace(in.Title),
		Location:     strings.TrimSpace(in.Location),
		StartDate:    strings.TrimSpace(in.StartDate),
		EndDate:      trimPtr(in.EndDate),
		Description:  strings.TrimSpace(in.Description),
	}
}

func validateExperience(e *model.Experience) error {
	var v httpx.Validator
	if !e.Kind.Valid() {
		v.Add("kind", "must be one of: work, education, volunteer, award")
	}
	checkLen(&v, "organization", e.Organization, 1, 120)
	checkLen(&v, "title", e.Title, 1, 120)
	checkLen(&v, "location", e.Location, 0, 100)
	checkLen(&v, "description", e.Description, 0, 5000)

	startOK := validDate(e.StartDate)
	if e.StartDate == "" {
		v.Add("start_date", "is required")
	} else if !startOK {
		v.Add("start_date", "must be a date in YYYY-MM-DD format")
	}
	if e.EndDate != nil {
		switch {
		case !validDate(*e.EndDate):
			v.Add("end_date", "must be a date in YYYY-MM-DD format")
		case startOK && *e.EndDate < e.StartDate: // ISO dates sort lexically
			v.Add("end_date", "must not be before start_date")
		}
	}
	return v.Err()
}

func resumeStoreErr(err error, what string) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return httpx.NotFound(what)
	case errors.Is(err, store.ErrConflict):
		return httpx.Conflict("a " + what + " with that name already exists")
	default:
		return err
	}
}

func (s *Server) listExperience(w http.ResponseWriter, r *http.Request) error {
	items, err := s.store.ListExperience(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, httpx.NewList(items))
}

func (s *Server) createExperience(w http.ResponseWriter, r *http.Request) error {
	var in experienceInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	e := in.toModel()
	if err := validateExperience(&e); err != nil {
		return err
	}
	created, err := s.store.CreateExperience(r.Context(), &e)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, created)
}

func (s *Server) replaceExperience(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "experience entry")
	if err != nil {
		return err
	}
	var in experienceInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	e := in.toModel()
	if err := validateExperience(&e); err != nil {
		return err
	}
	updated, err := s.store.UpdateExperience(r.Context(), id, &e)
	if err != nil {
		return resumeStoreErr(err, "experience entry")
	}
	return httpx.JSON(w, http.StatusOK, updated)
}

func (s *Server) deleteExperience(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "experience entry")
	if err != nil {
		return err
	}
	if err := s.store.DeleteExperience(r.Context(), id); err != nil {
		return resumeStoreErr(err, "experience entry")
	}
	return httpx.NoContent(w)
}

// ---- Skills --------------------------------------------------------------------

type skillInput struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	Level     int    `json:"level"`
	SortOrder int    `json:"sort_order"`
}

func (in skillInput) toModel() model.Skill {
	k := model.Skill{
		Name: strings.TrimSpace(in.Name), Category: strings.TrimSpace(in.Category),
		Level: in.Level, SortOrder: in.SortOrder,
	}
	if k.Category == "" {
		k.Category = "General"
	}
	return k
}

func validateSkill(k *model.Skill) error {
	var v httpx.Validator
	checkLen(&v, "name", k.Name, 1, 60)
	checkLen(&v, "category", k.Category, 1, 60)
	v.Check(k.Level >= 1 && k.Level <= 5, "level", "must be between 1 and 5")
	return v.Err()
}

func (s *Server) listSkills(w http.ResponseWriter, r *http.Request) error {
	items, err := s.store.ListSkills(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, httpx.NewList(items))
}

func (s *Server) createSkill(w http.ResponseWriter, r *http.Request) error {
	var in skillInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	k := in.toModel()
	if err := validateSkill(&k); err != nil {
		return err
	}
	created, err := s.store.CreateSkill(r.Context(), &k)
	if err != nil {
		return resumeStoreErr(err, "skill")
	}
	return httpx.JSON(w, http.StatusCreated, created)
}

func (s *Server) replaceSkill(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "skill")
	if err != nil {
		return err
	}
	var in skillInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	k := in.toModel()
	if err := validateSkill(&k); err != nil {
		return err
	}
	updated, err := s.store.UpdateSkill(r.Context(), id, &k)
	if err != nil {
		return resumeStoreErr(err, "skill")
	}
	return httpx.JSON(w, http.StatusOK, updated)
}

func (s *Server) deleteSkill(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "skill")
	if err != nil {
		return err
	}
	if err := s.store.DeleteSkill(r.Context(), id); err != nil {
		return resumeStoreErr(err, "skill")
	}
	return httpx.NoContent(w)
}

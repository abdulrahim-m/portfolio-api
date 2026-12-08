package api

import (
	"fmt"
	"net/http"
	"strings"

	"portfolio-api/internal/httpx"
	"portfolio-api/internal/model"
)

type profileInput struct {
	Name             string         `json:"name"`
	Headline         string         `json:"headline"`
	Bio              string         `json:"bio"`
	Location         string         `json:"location"`
	Email            string         `json:"email"`
	AvatarURL        string         `json:"avatar_url"`
	Intro            string         `json:"intro"`
	PrimaryTech      []string       `json:"primary_tech"`
	AvailableForWork bool           `json:"available_for_work"`
	Socials          []model.Social `json:"socials"`
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request) error {
	p, err := s.store.GetProfile(r.Context())
	if err != nil {
		return err
	}
	s.attachCV(r, p)
	return httpx.JSON(w, http.StatusOK, p)
}

func (s *Server) putProfile(w http.ResponseWriter, r *http.Request) error {
	var in profileInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		return err
	}
	p := model.Profile{
		Name:             strings.TrimSpace(in.Name),
		Headline:         strings.TrimSpace(in.Headline),
		Bio:              strings.TrimSpace(in.Bio),
		Location:         strings.TrimSpace(in.Location),
		Email:            strings.TrimSpace(in.Email),
		AvatarURL:        strings.TrimSpace(in.AvatarURL),
		Intro:            strings.TrimSpace(in.Intro),
		PrimaryTech:      cleanTags(in.PrimaryTech),
		AvailableForWork: in.AvailableForWork,
		Socials:          make([]model.Social, 0, len(in.Socials)),
	}
	for _, sc := range in.Socials {
		p.Socials = append(p.Socials, model.Social{
			Label: strings.TrimSpace(sc.Label), URL: strings.TrimSpace(sc.URL)})
	}

	var v httpx.Validator
	checkLen(&v, "name", p.Name, 1, 100)
	checkLen(&v, "headline", p.Headline, 0, 160)
	checkLen(&v, "bio", p.Bio, 0, 5000)
	checkLen(&v, "location", p.Location, 0, 100)
	if p.Email != "" {
		checkEmail(&v, "email", p.Email)
	}
	checkURL(&v, "avatar_url", p.AvatarURL)
	checkLen(&v, "intro", p.Intro, 0, 600)
	if len(p.PrimaryTech) > 12 {
		v.Add("primary_tech", "must have at most 12 entries")
	}
	for i, t := range p.PrimaryTech {
		checkLen(&v, fmt.Sprintf("primary_tech[%d]", i), t, 1, 40)
	}
	if len(p.Socials) > 12 {
		v.Add("socials", "must have at most 12 entries")
	}
	for i, sc := range p.Socials {
		checkLen(&v, fmt.Sprintf("socials[%d].label", i), sc.Label, 1, 40)
		if sc.URL == "" {
			v.Add(fmt.Sprintf("socials[%d].url", i), "is required")
		} else {
			checkURL(&v, fmt.Sprintf("socials[%d].url", i), sc.URL)
		}
	}
	if err := v.Err(); err != nil {
		return err
	}

	updated, err := s.store.UpdateProfile(r.Context(), &p)
	if err != nil {
		return err
	}
	s.attachCV(r, updated)
	return httpx.JSON(w, http.StatusOK, updated)
}

// cleanTags trims entries and drops blanks and case-insensitive duplicates.
func cleanTags(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.TrimSpace(t)
		if k := strings.ToLower(t); t != "" && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
	}
	return out
}

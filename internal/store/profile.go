package store

import (
	"context"
	"encoding/json"

	"portfolio-api/internal/model"
)

const profileCols = `name, headline, bio, location, email, avatar_url, intro, primary_tech, available_for_work, socials, updated_at`

func scanProfile(sc scanner) (*model.Profile, error) {
	var p model.Profile
	var socials, tech, updated string
	if err := sc.Scan(&p.Name, &p.Headline, &p.Bio, &p.Location, &p.Email, &p.AvatarURL,
		&p.Intro, &tech, &p.AvailableForWork, &socials, &updated); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(socials), &p.Socials); err != nil || p.Socials == nil {
		p.Socials = []model.Social{}
	}
	if err := json.Unmarshal([]byte(tech), &p.PrimaryTech); err != nil || p.PrimaryTech == nil {
		p.PrimaryTech = []string{}
	}
	p.UpdatedAt = parseTime(updated)
	return &p, nil
}

func (s *Store) GetProfile(ctx context.Context) (*model.Profile, error) {
	p, err := scanProfile(s.db.QueryRowContext(ctx, `SELECT `+profileCols+` FROM profile WHERE id = 1`))
	return p, mapErr(err)
}

func (s *Store) UpdateProfile(ctx context.Context, p *model.Profile) (*model.Profile, error) {
	socials := p.Socials
	if socials == nil {
		socials = []model.Social{}
	}
	socialsJSON, _ := json.Marshal(socials)
	tech := p.PrimaryTech
	if tech == nil {
		tech = []string{}
	}
	techJSON, _ := json.Marshal(tech)
	out, err := scanProfile(s.db.QueryRowContext(ctx, `UPDATE profile SET
		name=?, headline=?, bio=?, location=?, email=?, avatar_url=?, intro=?, primary_tech=?,
		available_for_work=?, socials=?, updated_at=? WHERE id = 1 RETURNING `+profileCols,
		p.Name, p.Headline, p.Bio, p.Location, p.Email, p.AvatarURL, p.Intro, string(techJSON),
		boolInt(p.AvailableForWork), string(socialsJSON), nowUTC()))
	return out, mapErr(err)
}
